package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Settings › General › Secure address (HTTPS).
//
// Modes:
//   - zerodesk (default): names under zerodesk.cc from https://cert.zerodesk.cc.
//     The device registers once, reports its addresses and asks for a
//     certificate with a CSR; the private key never leaves it.
//   - server: the same API on a server the user runs (services/cert).
//   - domain: the user's own domain on Cloudflare; the device manages its
//     records and runs ACME DNS-01 itself (https_domain.go).
//   - off: plain HTTP only; nothing is contacted.
//
// Everything lives in ~/.config/zerodesk/https/ (0700): settings.json,
// device.json ({id, secret}), key.pem, cert.pem, state.json (the last
// address report), cloudflare-token (own domain), codes.json and
// claim.json (signincode.go). HTTP keeps working in every mode.

const (
	httpsModeZeroDesk = "zerodesk"
	httpsModeServer   = "server"
	httpsModeDomain   = "domain"
	httpsModeOff      = "off"
	// httpsModeInvalid: settings.json exists but cannot be used. Nothing is
	// contacted and nothing is removed until a mode is chosen again: a
	// damaged file must not send a device that left the service back to it.
	httpsModeInvalid = "invalid"

	defaultCertServer = "https://cert.zerodesk.cc"
	defaultDomain     = "zerodesk.cc"
	defaultEntryPage  = "https://zerodesk.cc/"

	certRenewBefore = 30 * 24 * time.Hour
	reportEvery     = 6 * time.Hour
	addrPollEvery   = 30 * time.Second
	claimPostEvery  = 9 * time.Minute // the service keeps a code for 10
	maxBackoff      = time.Hour
)

func httpsDir() string { return filepath.Join(configDir(), "https") }

type httpsSettings struct {
	Mode   string `json:"mode"`
	Domain string `json:"domain,omitempty"` // own domain
	Server string `json:"server,omitempty"` // own issuing server
	// Version goes up with every save by Settings or `zerodesk -https`
	// (0 for a file written otherwise): the CLI's request to apply a change
	// and the running service's answer name the version they are about
	// (https_cleanup.go).
	Version int64 `json:"version,omitempty"`

	Problem string `json:"-"` // why the mode is httpsModeInvalid
}

// httpsIdentity is device.json: who this device is to the service (or, in
// own-domain mode, the id it chose itself).
type httpsIdentity struct {
	ID     string `json:"id"`
	Secret string `json:"secret,omitempty"`
	Server string `json:"server,omitempty"` // the API it registered with
	Domain string `json:"domain,omitempty"` // own domain mode
	// Token (own domain mode) is the Cloudflare token that last worked for
	// Domain. The removal of the device's records when it leaves the
	// domain uses it, whatever replaced the token file since (the
	// installer writes the file directly).
	Token string `json:"token,omitempty"`
	// Zone (own domain mode) is the ID of the DNS zone the device's records
	// were last written to; their removal checks that zone and no other.
	Zone string `json:"zone,omitempty"`
}

// httpsReport is state.json: the last address report and its answer.
type httpsReport struct {
	ID        string            `json:"id"`
	Domain    string            `json:"domain"`
	Names     map[string]string `json:"names"`
	Public    string            `json:"public"`
	Reachable *bool             `json:"reachable"`
	Seen      string            `json:"seen,omitempty"` // the source address the service saw (connectors read it)
	Addresses []string          `json:"addresses"`
	Port      int               `json:"port"`
	// PublicPort is the router's external port while it forwards ZeroDesk's
	// port to this device (portmap.go), 0 otherwise. Mapped is the router's
	// internet address it forwards from: that address (and the public name
	// while it points there) is reached at PublicPort, every other address
	// at Port.
	PublicPort int    `json:"public_port,omitempty"`
	Mapped     string `json:"mapped,omitempty"`
	// PublicAt is the address the public name points at ("" for none).
	PublicAt   string    `json:"public_at,omitempty"`
	ReportedAt time.Time `json:"reported_at"`
}

// portOf is the port the device is reached at on addr.
func (r httpsReport) portOf(addr string) int {
	if r.PublicPort != 0 && addr != "" && addr == r.Mapped {
		return r.PublicPort
	}
	return r.Port
}

// publicPort is the port of the public name: the one of the address it
// points at. A state.json from before PublicAt only knew one external port.
func (r httpsReport) publicPort() int {
	if r.PublicAt != "" {
		return r.portOf(r.PublicAt)
	}
	if r.PublicPort != 0 {
		return r.PublicPort
	}
	return r.Port
}

func readJSON(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

func saveJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	_ = os.Chmod(filepath.Dir(path), 0o700)
	return writeJSONFile(path, v)
}

// loadHTTPSSettings reads settings.json. Only a device without the file
// (a new install) gets the default mode; a file that cannot be read or
// used gives httpsModeInvalid.
func loadHTTPSSettings(dir string) httpsSettings {
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return httpsSettings{Mode: httpsModeZeroDesk}
	}
	invalid := func(why string) httpsSettings {
		return httpsSettings{Mode: httpsModeInvalid, Problem: "The secure address setting " + why + ". ZeroDesk contacts no service until a mode is chosen again."}
	}
	if err != nil {
		return invalid("cannot be read (" + err.Error() + ")")
	}
	var s httpsSettings
	if json.Unmarshal(b, &s) != nil {
		return invalid("is damaged")
	}
	s.Problem = ""
	switch s.Mode {
	case httpsModeZeroDesk, httpsModeOff:
	case httpsModeServer:
		if _, err := validServerURL(s.Server); err != nil {
			return invalid("has no usable issuing server")
		}
	case httpsModeDomain:
		if !validDomain(s.Domain) {
			return invalid("has no usable domain")
		}
	default:
		return invalid("names an unknown mode")
	}
	return s
}

// apiBase is the issuing service the settings use, "" for none.
func (s httpsSettings) apiBase() string {
	switch s.Mode {
	case httpsModeZeroDesk:
		if v := os.Getenv("ZERODESK_CERT_SERVER"); v != "" { // test beds only
			return strings.TrimRight(v, "/")
		}
		return defaultCertServer
	case httpsModeServer:
		return strings.TrimRight(s.Server, "/")
	}
	return ""
}

// entryPage is where "Add to Your devices" returns to, "" for none.
func (s httpsSettings) entryPage() string {
	switch s.Mode {
	case httpsModeZeroDesk:
		if v := os.Getenv("ZERODESK_ENTRY_PAGE"); v != "" {
			return v
		}
		return defaultEntryPage
	case httpsModeServer:
		if u, err := url.Parse(s.Server); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Host + "/"
		}
	}
	return ""
}

// validServerURL: https, or http to this machine (a local test instance).
func validServerURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("enter the server's address, e.g. https://cert.example.com")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("the server must use https")
		}
	default:
		return "", errors.New("the server must use https")
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/"), nil
}

// ---- what is ready, computed from the files (the screen and the CLI are
// other processes and use the same function) ----

type httpsView struct {
	Mode        string            `json:"mode"`
	Ready       bool              `json:"ready"`
	ID          string            `json:"id"`
	Domain      string            `json:"domain"`
	Host        string            `json:"host"` // preferred name
	URL         string            `json:"url"`  // https://<host>:<port>/
	URLs        []string          `json:"urls"` // URL first, then the device's other HTTPS addresses
	Port        int               `json:"port"` // the port of URL
	Public      string            `json:"public"`
	Reachable   *bool             `json:"reachable"`
	Names       map[string]string `json:"names"`
	NotAfter    time.Time         `json:"not_after"`
	CodeService string            `json:"-"` // where codes are posted, "" for none
	Entry       string            `json:"entry"`
	CertProblem string            `json:"-"` // why cert.pem is not served (diskCert)
}

// diskCert is cert.pem with key.pem, checked the way the listener would
// serve them. The status, the renewal and the listener all use it, so a
// certificate that cannot be served is never reported as ready.
type diskCert struct {
	pair    *tls.Certificate // nil: nothing that can be served
	problem string           // why cert.pem cannot be used, "" when there is none or it is fine
}

func (d diskCert) leaf() *x509.Certificate {
	if d.pair == nil {
		return nil
	}
	return d.pair.Leaf
}

// acceptTestCerts: a test bed that expects certificates from a CA's
// staging environment, which browsers do not trust.
func acceptTestCerts() bool { return os.Getenv("ZERODESK_ACME_DIRECTORY") == "staging" }

// testCertificate reports a chain from a CA's test environment (Let's
// Encrypt staging names its CAs "(STAGING) …").
func testCertificate(certs [][]byte) bool {
	for _, der := range certs {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			continue
		}
		if strings.HasPrefix(c.Issuer.CommonName, "(STAGING)") || strings.HasPrefix(c.Subject.CommonName, "(STAGING)") {
			return true
		}
	}
	return false
}

// chainProblem is why a chain of certs is not served: "" when it can be.
func chainProblem(certs [][]byte) string {
	if testCertificate(certs) && !acceptTestCerts() {
		return "the certificate is from the issuing service's test environment, which browsers do not trust (a test bed sets ZERODESK_ACME_DIRECTORY=staging on the device too)"
	}
	return ""
}

func loadDiskCert(dir string) diskCert {
	certPEM, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err != nil {
		return diskCert{}
	}
	keyPEM, err := os.ReadFile(filepath.Join(dir, "key.pem"))
	if err != nil {
		return diskCert{problem: "cert.pem has no key.pem"}
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return diskCert{problem: "cert.pem does not match key.pem"}
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return diskCert{problem: "cert.pem is damaged"}
	}
	pair.Leaf = leaf
	if p := chainProblem(pair.Certificate); p != "" {
		return diskCert{problem: p}
	}
	return diskCert{pair: &pair}
}

// certServes is the one check of a certificate against this device's
// names: in force now (from NotBefore to NotAfter) and naming the wildcard
// *.<id>.<domain> and the apex <id>.<domain> as they are (checkNames). The
// status, the listener, the renewal and a newly issued chain all use it, so
// a certificate the listener would not serve is never ready.
func certServes(leaf *x509.Certificate, id, domain string, now time.Time) bool {
	return leaf != nil && id != "" && domain != "" && inForce(leaf, now) && checkNames(leaf, certNames(id, domain)) == nil
}

// inForce: now is within the certificate's validity period.
func inForce(leaf *x509.Certificate, now time.Time) bool {
	return !now.Before(leaf.NotBefore) && now.Before(leaf.NotAfter)
}

// preferredHost: the apex when the device is public, else the name of the
// first reported address (they are reported private IPv4 first); with the
// port it is reached at.
func preferredHost(rep httpsReport) (string, int) {
	if rep.Public != "" {
		return rep.Public, rep.publicPort()
	}
	for _, a := range rep.Addresses {
		if n := rep.Names[a]; n != "" {
			return n, rep.portOf(a)
		}
	}
	return "", 0
}

func loadHTTPSView(dir string, now time.Time) httpsView {
	set := loadHTTPSSettings(dir)
	v := httpsView{Mode: set.Mode}
	if set.Mode == httpsModeOff || set.Mode == httpsModeInvalid {
		return v
	}
	var id httpsIdentity
	var rep httpsReport
	if !readJSON(filepath.Join(dir, "device.json"), &id) || !readJSON(filepath.Join(dir, "state.json"), &rep) || rep.ID != id.ID {
		return v
	}
	v.ID, v.Domain, v.Names, v.Public, v.Reachable = id.ID, rep.Domain, rep.Names, rep.Public, rep.Reachable
	v.Host, v.Port = preferredHost(rep)
	if v.Port == 0 {
		v.Port = rep.Port
	}
	dc := loadDiskCert(dir)
	leaf := dc.leaf()
	v.CertProblem = dc.problem
	if leaf != nil {
		v.NotAfter = leaf.NotAfter
	}
	if v.Host != "" && certServes(leaf, id.ID, rep.Domain, now) && leaf.VerifyHostname(v.Host) == nil {
		v.Ready = true
		v.URL = "https://" + v.Host + portSuffixHTTPS(v.Port) + "/"
		v.URLs = []string{v.URL}
		for _, n := range append(slices.Clone(rep.Addresses), "") {
			host, port := rep.Names[n], rep.portOf(n)
			if n == "" { // the public name last, when it is not the preferred one
				host, port = rep.Public, rep.publicPort()
			}
			if host == "" || leaf.VerifyHostname(host) != nil {
				continue
			}
			if u := "https://" + host + portSuffixHTTPS(port) + "/"; !slices.Contains(v.URLs, u) {
				v.URLs = append(v.URLs, u)
			}
		}
		v.Entry = set.entryPage()
		if set.Mode != httpsModeDomain {
			v.CodeService = set.apiBase()
		}
	}
	return v
}

// codeSite is the site where a sign-in code is entered: the host of the
// entry page of the code service this device uses (zerodesk.cc, or the
// user's own issuing server), "" without one.
func (v httpsView) codeSite() string {
	if v.CodeService == "" {
		return ""
	}
	u, err := url.Parse(v.Entry)
	if err != nil {
		return ""
	}
	return u.Host
}

func portSuffixHTTPS(port int) string {
	if port == 0 || port == 443 {
		return ""
	}
	return ":" + strconv.Itoa(port)
}

// ---- certificates ----

func certNames(id, domain string) []string {
	return []string{"*." + id + "." + domain, id + "." + domain}
}

// needCert: none that serves (certServes), ending within 30 days, or for
// other names.
func needCert(leaf *x509.Certificate, id, domain string, now time.Time) bool {
	if !certServes(leaf, id, domain, now) || leaf.NotAfter.Sub(now) < certRenewBefore {
		return true
	}
	got := append([]string{}, leaf.DNSNames...)
	w := certNames(id, domain)
	slices.Sort(got)
	slices.Sort(w)
	return !slices.Equal(got, w)
}

func loadOrCreateKey(dir string) (*ecdsa.PrivateKey, []byte, error) {
	path := filepath.Join(dir, "key.pem")
	if b, err := os.ReadFile(path); err == nil {
		if block, _ := pem.Decode(b); block != nil {
			if k, err := x509.ParseECPrivateKey(block.Bytes); err == nil && k.Curve == elliptic.P256() {
				return k, b, nil
			}
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, nil, err
	}
	b := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	if err := writeFileAtomic(path, b); err != nil {
		return nil, nil, err
	}
	return k, b, nil
}

func makeCSR(key *ecdsa.PrivateKey, names []string) (string, error) {
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: names}, key)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), nil
}

// checkChain makes sure the issued chain is for this key, names id's
// names under domain and is in force now: one that is not would be stored
// and then asked for again at every step.
func checkChain(chainPEM, keyPEM []byte, id, domain string, now time.Time) (tls.Certificate, error) {
	pair, err := tls.X509KeyPair(chainPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("the certificate does not match the key: %w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := checkNames(leaf, certNames(id, domain)); err != nil {
		return tls.Certificate{}, err
	}
	if !inForce(leaf, now) {
		return tls.Certificate{}, fmt.Errorf("the issued certificate is valid from %s to %s, not now (%s); check this device's clock", leaf.NotBefore.UTC().Format(time.RFC3339), leaf.NotAfter.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339))
	}
	if p := chainProblem(pair.Certificate); p != "" {
		// stored, it would be refused and asked for again at every step
		return tls.Certificate{}, errors.New("the issuing service sent a certificate this device does not use: " + p)
	}
	pair.Leaf = leaf
	return pair, nil
}

// checkNames: every name in names is a DNS name (SAN) of the certificate,
// as it is. A wildcard is only covered by the same wildcard: a certificate
// for one name under it (x.<id>.<domain>) does not serve the others, and the
// apex is only covered by itself.
func checkNames(leaf *x509.Certificate, names []string) error {
	have := map[string]bool{}
	for _, n := range leaf.DNSNames {
		have[strings.TrimSuffix(strings.ToLower(n), ".")] = true
	}
	for _, n := range names {
		if !have[strings.ToLower(n)] {
			return fmt.Errorf("the certificate does not cover %s", n)
		}
	}
	return nil
}

// ---- the manager ----

type httpsManager struct {
	dir        string
	now        func() time.Time
	addrs      func() []netip.Addr
	port       func() int
	mapped     func() (netip.Addr, int) // the router's forwarded address and port (portmap.go)
	newService func(base string) certService
	newDomain  func(domain, token string) (domainService, error)
	onChange   func()

	cert atomic.Pointer[tls.Certificate]
	kick chan struct{}

	stepMu sync.Mutex // one step (or mode switch) at a time

	mu              sync.Mutex
	set             httpsSettings
	lastErr         string
	failures        int
	nextTry         time.Time // after a failure
	nextCertTry     time.Time // after a 429 with retry_after
	lastClaimPost   time.Time
	lastClaimLookup string    // the claim posted last
	lastApply       string    // the CLI request answered last (https_cleanup.go)
	removed         []removal // removals since that answer
	claim           *claimState
}

func newHTTPSManager(dir string) *httpsManager {
	m := &httpsManager{
		dir:        dir,
		now:        time.Now,
		addrs:      func() []netip.Addr { return listenedAddrs(mainListenAddr(), reportAddrs(interfaceAddrs())) },
		port:       mainListenPort,
		mapped:     mappedAddrPort,
		newService: func(base string) certService { return newCertClient(base) },
		newDomain:  newCloudflareDomain,
		kick:       make(chan struct{}, 1),
		claim:      &claimState{dir: dir},
	}
	m.set = loadHTTPSSettings(dir)
	m.loadCert()
	return m
}

// mappedAddrPort is portMappedAddress as a netip.Addr.
func mappedAddrPort() (netip.Addr, int) {
	ip, port := portMappedAddress()
	a, ok := netip.AddrFromSlice(ip)
	if !ok || port <= 0 {
		return netip.Addr{}, 0
	}
	return a.Unmap(), port
}

// reportedAddrs is what the device reports: its own addresses, plus the
// router's internet address while the router forwards ZeroDesk's port here
// (in the same order, at most 8). publicPort is the router's external port
// then (0 otherwise): that address is reached there, the others at port.
func (m *httpsManager) reportedAddrs() (list []netip.Addr, port, publicPort int) {
	list, port, publicPort, _ = m.reportPlan()
	return list, port, publicPort
}

// reportPlan is reportedAddrs with the forwarded address (invalid when
// there is none).
func (m *httpsManager) reportPlan() (list []netip.Addr, port, publicPort int, wan netip.Addr) {
	list, port = m.addrs(), m.port()
	if m.mapped == nil {
		return list, port, 0, netip.Addr{}
	}
	wan, ext := m.mapped()
	if !wan.IsValid() || ext <= 0 || reportClass(wan) != 2 {
		return list, port, 0, netip.Addr{}
	}
	var out []netip.Addr
	placed := slices.Contains(list, wan)
	for _, a := range list {
		if !placed && reportClass(a) > 2 {
			out, placed = append(out, wan), true
		}
		out = append(out, a)
	}
	if !placed {
		out = append(out, wan)
	}
	if len(out) > maxReportedAddrs {
		// the forwarded address is what makes the device reachable from
		// the internet: it stays, and so does one address of every other
		// kind (diverseAddrs)
		out = diverseAddrs(out, maxReportedAddrs, wan)
	}
	return out, port, ext, wan
}

// listenedAddrs keeps the addresses the listener at addr takes
// connections on: names for the others would lead nowhere.
func listenedAddrs(addr string, list []netip.Addr) []netip.Addr {
	var out []netip.Addr
	for _, a := range list {
		if _, ok := listensOn(addr, a.String()); ok {
			out = append(out, a)
		}
	}
	return out
}

func mainListenPort() int {
	_, p, _ := net.SplitHostPort(mainListenAddr())
	n, _ := strconv.Atoi(p)
	return n
}

func (m *httpsManager) settings() httpsSettings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set
}

// loadCert puts cert.pem (with key.pem) in service, and the names in the
// Host guard, when the mode is on.
func (m *httpsManager) loadCert() {
	var id httpsIdentity
	if m.settings().Mode == httpsModeOff || !readJSON(filepath.Join(m.dir, "device.json"), &id) {
		m.cert.Store(nil)
		httpsNames.set("", "")
		return
	}
	var rep httpsReport
	domain := ""
	if readJSON(filepath.Join(m.dir, "state.json"), &rep) && rep.ID == id.ID {
		domain = rep.Domain
	}
	httpsNames.set(id.ID, domain)
	dc := loadDiskCert(m.dir)
	if dc.pair == nil || !certServes(dc.pair.Leaf, id.ID, domain, m.now()) {
		m.cert.Store(nil)
		return
	}
	m.cert.Store(dc.pair)
}

// getCertificate serves the current certificate; renewals replace it
// without a restart.
func (m *httpsManager) getCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	if c := m.cert.Load(); c != nil {
		return c, nil
	}
	return nil, errors.New("no certificate yet")
}

func (m *httpsManager) tlsConfig() *tls.Config {
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"http/1.1"}, // WebSockets need HTTP/1.1
		GetCertificate: m.getCertificate,
	}
}

func (m *httpsManager) wake() {
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

func (m *httpsManager) changed() {
	m.loadCert()
	if m.onChange != nil {
		m.onChange()
	}
}

// run keeps the names and the certificate current until ctx ends.
func (m *httpsManager) run(ctx context.Context) {
	go m.watchApplyRequests(ctx)
	for {
		wait := m.step(ctx)
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-m.kick:
		case <-t.C:
		}
		t.Stop()
	}
}

// step does what is due now and returns how long to wait.
func (m *httpsManager) step(ctx context.Context) time.Duration {
	m.stepMu.Lock()
	defer m.stepMu.Unlock()
	set := m.reloadSettings()
	if set.Mode == httpsModeInvalid {
		m.setErr(errors.New(set.Problem))
		return addrPollEvery
	}
	set, err := m.reconcile(ctx, set)
	if err != nil {
		// the old identity stays until its removal is recorded: nothing of
		// the new mode is set up over it
		m.setErr(err)
		return addrPollEvery
	}
	_, _, _ = m.runCleanups(ctx, m.now(), false)
	m.answerApplyRequest(ctx)
	if loadHTTPSSettings(m.dir) != set {
		// a newer change was saved (and perhaps applied, removing this
		// round's identity): this round ends, the next one starts from it
		m.wake()
		return addrPollEvery
	}
	now := m.now()
	if set.Mode == httpsModeOff {
		m.setErr(nil)
		return addrPollEvery
	}
	m.mu.Lock()
	nextTry := m.nextTry
	m.mu.Unlock()
	if now.Before(nextTry) {
		return min(nextTry.Sub(now), addrPollEvery)
	}
	if set.Mode == httpsModeDomain {
		err = m.stepDomain(ctx, set, now)
	} else {
		err = m.stepService(ctx, set, now)
	}
	if errors.Is(err, errSuperseded) {
		m.wake()
		return addrPollEvery
	}
	m.setErr(err)
	if err != nil {
		log.Printf("https: %v", err)
		m.mu.Lock()
		m.failures++
		back := min(time.Minute<<min(m.failures-1, 6), maxBackoff)
		m.nextTry = now.Add(back)
		m.mu.Unlock()
		return back
	}
	m.mu.Lock()
	m.failures, m.nextTry = 0, time.Time{}
	m.mu.Unlock()
	if set.Mode != httpsModeDomain {
		m.postClaim(ctx, now)
	}
	return addrPollEvery
}

func (m *httpsManager) setErr(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil {
		m.lastErr = ""
	} else {
		m.lastErr = err.Error()
	}
}

func addrStrings(list []netip.Addr) []string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = a.String()
	}
	return out
}

// needReport: a new id, other addresses or ports, or 6 h since the last one.
func needReport(prev httpsReport, id string, addrs []string, port, publicPort int, mapped string, now time.Time) bool {
	return prev.ID != id || !slices.Equal(prev.Addresses, addrs) || prev.Port != port || prev.PublicPort != publicPort || prev.Mapped != mapped || now.Sub(prev.ReportedAt) >= reportEvery || now.Before(prev.ReportedAt)
}

// mappedString is the forwarded address as reported, "" for none.
func mappedString(wan netip.Addr, publicPort int) string {
	if !wan.IsValid() || publicPort == 0 {
		return ""
	}
	return wan.String()
}

func (m *httpsManager) identity() (httpsIdentity, bool) {
	var id httpsIdentity
	ok := readJSON(filepath.Join(m.dir, "device.json"), &id) && validHTTPSID(id.ID)
	return id, ok
}

func (m *httpsManager) report() httpsReport {
	var rep httpsReport
	readJSON(filepath.Join(m.dir, "state.json"), &rep)
	return rep
}

func (m *httpsManager) stepService(ctx context.Context, set httpsSettings, now time.Time) error {
	base := set.apiBase()
	svc := m.newService(base)
	id, ok := m.identity()
	if !ok || id.Server != base || id.Secret == "" {
		// registered only while set is still the saved setting, and stored
		// before a change can look for the identity to remove (https_round.go)
		err := m.whileCurrent(set, func() error {
			rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			devID, secret, err := svc.Register(rctx)
			cancel()
			if err != nil {
				return fmt.Errorf("register: %w", err)
			}
			id = httpsIdentity{ID: devID, Secret: secret, Server: base}
			if err := saveJSON(filepath.Join(m.dir, "device.json"), id); err != nil {
				return err
			}
			_ = os.Remove(filepath.Join(m.dir, "cert.pem")) // for the old id
			return nil
		})
		if err != nil {
			return err
		}
		log.Printf("https: registered with %s", base)
	}
	list, port, publicPort, wan := m.reportPlan()
	addrs := addrStrings(list)
	mapped := mappedString(wan, publicPort)
	rep := m.report()
	if needReport(rep, id.ID, addrs, port, publicPort, mapped, now) {
		var err error
		if rep, err = m.putAddresses(ctx, svc, set, id, addrs, port, publicPort, mapped, rep, now); err != nil {
			return err
		}
	}
	if rep.Domain == "" {
		return nil // no names yet: nothing to certify
	}
	before := m.cert.Load()
	err := m.ensureCert(set, now, id.ID, rep.Domain, func(csr string) ([]byte, error) {
		cctx, cancel := context.WithTimeout(ctx, 150*time.Second)
		defer cancel()
		chain, _, err := svc.Certificate(cctx, id.ID, id.Secret, csr)
		return []byte(chain), err
	})
	if err == nil && before == nil && m.cert.Load() != nil && rep.Public != "" {
		// the service's reachability check ran before there was a
		// certificate to answer it: report again so it checks the port
		// with TLS being served
		_, err = m.putAddresses(ctx, svc, set, id, addrs, port, publicPort, mapped, rep, now)
	}
	return err
}

// putAddresses reports addrs and stores the answer in state.json. The
// service checks the public name's port at the address the request came
// from (Seen): the router's external port for the forwarded address
// (mapped), ZeroDesk's own for the device's own addresses. Which one the
// request comes from is known once the service said so: the last answer's
// guides the first try, and an answer that shows the check ran at the
// other address's port is asked again with the right one, a few times
// while the device's way out keeps changing. A check that still ran at
// the wrong port is not kept: reachability stays unknown, it is never
// recorded for the URL of the address that was seen.
//
// It reports only while set is still the saved setting (https_round.go).
func (m *httpsManager) putAddresses(ctx context.Context, svc certService, set httpsSettings, id httpsIdentity, addrs []string, port, publicPort int, mapped string, prev httpsReport, now time.Time) (httpsReport, error) {
	plan := httpsReport{Port: port, PublicPort: publicPort, Mapped: mapped}
	checked := port
	if publicPort != 0 {
		checked = publicPort
	}
	if prev.Seen != "" && slices.Contains(addrs, prev.Seen) {
		checked = plan.portOf(prev.Seen)
	}
	var rep httpsReport
	err := m.whileCurrent(set, func() error {
		rctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		var ans addressReply
		var err error
		for try := 1; ; try++ {
			ans, err = svc.PutAddresses(rctx, id.ID, id.Secret, addrs, checked)
			if err != nil || !seenKnown(ans, addrs) || plan.portOf(ans.Seen) == checked || try == maxPortTries {
				break // checked stays the port this answer was checked at
			}
			checked = plan.portOf(ans.Seen)
		}
		if apiStatus(err) == 401 {
			// the service no longer knows this device (removed after 180
			// days, or its data was reset): register again next time
			_ = os.Remove(filepath.Join(m.dir, "device.json"))
			return errors.New("the issuing service no longer knows this device; registering again")
		}
		if err != nil {
			return fmt.Errorf("addresses: %w", err)
		}
		names := make([]string, 0, len(ans.Names)+1)
		for _, n := range ans.Names {
			names = append(names, n)
		}
		names = append(names, ans.Public)
		domain := domainFromNames(id.ID, names...)
		if domain == "" && set.Mode == httpsModeZeroDesk && set.apiBase() == defaultCertServer {
			domain = defaultDomain
		}
		if domain == "" {
			domain = prev.Domain
		}
		reachable := ans.Reachable
		switch {
		case m.cert.Load() == nil:
			// without a certificate the check cannot tell an open port from
			// a closed one: unknown until it runs again with TLS served
			reachable = nil
		case seenKnown(ans, addrs) && plan.portOf(ans.Seen) != checked:
			// checked at another address's port: says nothing about this one
			reachable = nil
		}
		publicAt := ""
		if seenKnown(ans, addrs) {
			publicAt = ans.Seen // the service points the public name at the address it saw
		}
		rep = httpsReport{ID: id.ID, Domain: domain, Names: ans.Names, Public: ans.Public, Reachable: reachable, Seen: ans.Seen, Addresses: addrs, Port: port, PublicPort: publicPort, Mapped: mapped, PublicAt: publicAt, ReportedAt: now}
		return saveJSON(filepath.Join(m.dir, "state.json"), rep)
	})
	if err != nil {
		return prev, err
	}
	m.changed()
	return rep, nil
}

// maxPortTries: reports in one go while the service keeps seeing an
// address other than the one whose port was checked.
const maxPortTries = 3

// seenKnown: the answer names the public name and the reported address the
// service saw (and checked).
func seenKnown(ans addressReply, addrs []string) bool {
	return ans.Public != "" && ans.Seen != "" && slices.Contains(addrs, ans.Seen)
}

// ensureCert asks for a certificate when needCert says so, through issue,
// and stores it while set is still the saved setting.
func (m *httpsManager) ensureCert(set httpsSettings, now time.Time, id, domain string, issue func(csrPEM string) ([]byte, error)) error {
	want := certNames(id, domain)
	if !needCert(loadDiskCert(m.dir).leaf(), id, domain, now) {
		if m.cert.Load() == nil {
			m.changed()
		}
		return nil
	}
	m.mu.Lock()
	wait := m.nextCertTry
	m.mu.Unlock()
	if now.Before(wait) {
		return nil
	}
	key, keyPEM, err := loadOrCreateKey(m.dir)
	if err != nil {
		return err
	}
	csr, err := makeCSR(key, want)
	if err != nil {
		return err
	}
	chain, err := issue(csr)
	var ae *apiError
	if errors.As(err, &ae) && ae.Status == 429 && ae.RetryAfter > 0 {
		m.mu.Lock()
		m.nextCertTry = now.Add(ae.RetryAfter)
		m.mu.Unlock()
		return nil // the current certificate is still good for a while
	}
	if err != nil {
		return fmt.Errorf("certificate: %w", err)
	}
	if _, err := checkChain(chain, keyPEM, id, domain, m.now()); err != nil {
		return err
	}
	if err := m.whileCurrent(set, func() error {
		if cur, ok := m.identity(); !ok || cur.ID != id {
			return errSuperseded // the identity was removed or replaced meanwhile
		}
		return writeFileAtomic(filepath.Join(m.dir, "cert.pem"), chain)
	}); err != nil {
		return err
	}
	log.Printf("https: certificate for *.%s.%s", id, domain)
	m.changed()
	return nil
}

// postClaim keeps the installer's claim code posted while it is unused; a
// new claim (`zerodesk -claim`) is posted at once.
func (m *httpsManager) postClaim(ctx context.Context, now time.Time) {
	v := loadHTTPSView(m.dir, now)
	if !v.Ready || v.CodeService == "" {
		return
	}
	keys, ok := m.claim.derived(now)
	if !ok {
		return
	}
	m.mu.Lock()
	due := keys.Lookup != m.lastClaimLookup || now.Sub(m.lastClaimPost) >= claimPostEvery || now.Before(m.lastClaimPost)
	m.mu.Unlock()
	if !due {
		return
	}
	blob, err := sealAddresses(keys.EncKey, v.URLs)
	if err == nil {
		pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err = m.newService(v.CodeService).PostCode(pctx, keys.Lookup, blob)
		cancel()
	}
	if err != nil {
		log.Printf("https: claim: %v", err)
		return
	}
	m.mu.Lock()
	m.lastClaimPost, m.lastClaimLookup = now, keys.Lookup
	m.mu.Unlock()
}

// normalizeHTTPSSettings checks a mode and its fields; token is the
// Cloudflare token for own-domain mode ("" keeps the saved one when the
// domain is unchanged).
func normalizeHTTPSSettings(next, cur httpsSettings, token string, hasToken bool) (httpsSettings, error) {
	switch next.Mode {
	case httpsModeZeroDesk, httpsModeOff:
		next.Domain, next.Server = "", ""
	case httpsModeServer:
		s, err := validServerURL(next.Server)
		if err != nil {
			return httpsSettings{}, err
		}
		next.Server, next.Domain = s, ""
	case httpsModeDomain:
		d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(next.Domain)), ".")
		if !validDomain(d) {
			return httpsSettings{}, errors.New("enter a domain such as home.example.com")
		}
		next.Domain, next.Server = d, ""
		if strings.TrimSpace(token) == "" && (cur.Mode != httpsModeDomain || cur.Domain != d || !hasToken) {
			return httpsSettings{}, errors.New("enter a Cloudflare API token for this domain")
		}
	default:
		return httpsSettings{}, errors.New("unknown mode")
	}
	return next, nil
}

// saveHTTPSSettings writes settings.json (and the token for own-domain
// mode). Used by Settings, `zerodesk -https` and, through the same files,
// the installer; the running service picks the change up (reconcile).
func saveHTTPSSettings(dir string, next httpsSettings, token string) error {
	_, err := storeHTTPSSettings(dir, next, token)
	return err
}

// storeHTTPSSettings is saveHTTPSSettings; it returns the settings as
// saved, with their new version.
func storeHTTPSSettings(dir string, next httpsSettings, token string) (httpsSettings, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return httpsSettings{}, err
	}
	unlock := lockHTTPS(dir)
	defer unlock()
	// what the device leaves is recorded with the credentials it needs
	// before a new token replaces the old zone's (https_cleanup.go)
	if _, err := queueStaleLocked(dir, next, time.Now()); err != nil {
		return httpsSettings{}, err
	}
	if token = strings.TrimSpace(token); next.Mode == httpsModeDomain && token != "" {
		if err := writeFileAtomic(filepath.Join(dir, "cloudflare-token"), []byte(token+"\n")); err != nil {
			return httpsSettings{}, err
		}
	}
	next.Problem = ""
	next.Version = max(loadHTTPSSettings(dir).Version, 0) + 1
	return next, saveJSON(filepath.Join(dir, "settings.json"), next)
}

// apply switches the mode (Settings › General).
func (m *httpsManager) apply(ctx context.Context, next httpsSettings, token string) error {
	m.stepMu.Lock()
	defer m.stepMu.Unlock()
	next, err := normalizeHTTPSSettings(next, m.settings(), token, m.hasToken())
	if err != nil {
		return err
	}
	next, err = storeHTTPSSettings(m.dir, next, token)
	if err != nil {
		return err
	}
	m.useSettings(next)
	if _, err := m.reconcile(ctx, next); err != nil {
		m.setErr(err)
	}
	m.wake()
	return nil
}

func (m *httpsManager) useSettings(next httpsSettings) {
	m.mu.Lock()
	m.set = next
	m.failures, m.nextTry, m.nextCertTry, m.lastErr = 0, time.Time{}, time.Time{}, ""
	m.mu.Unlock()
}

// reloadSettings follows settings.json when another process (the
// installer, `zerodesk -https`) changed it.
func (m *httpsManager) reloadSettings() httpsSettings {
	disk := loadHTTPSSettings(m.dir)
	if disk != m.settings() {
		log.Printf("https: mode %s (changed on disk)", disk.Mode)
		m.useSettings(disk)
	}
	return disk
}

func (m *httpsManager) readToken() string {
	b, err := os.ReadFile(filepath.Join(m.dir, "cloudflare-token"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (m *httpsManager) hasToken() bool { return m.readToken() != "" }

// status is the view plus what only the running service knows.
type httpsStatus struct {
	httpsView
	Server   string `json:"server"`
	OwnZone  string `json:"own_domain"`
	HasToken bool   `json:"has_token"`
	State    string `json:"state"` // off, working, ready, error
	Error    string `json:"error,omitempty"`
	// Cleanup: names this device left that could not be removed yet
	Cleanup []cleanupView `json:"cleanup"`
	// Move: after a change, where this browser keeps working (PUT only)
	Move *httpsMove `json:"move,omitempty"`
}

func (m *httpsManager) status() httpsStatus {
	set := m.settings()
	st := httpsStatus{httpsView: loadHTTPSView(m.dir, m.now()), Server: set.Server, OwnZone: set.Domain}
	st.HasToken = set.Mode == httpsModeDomain && m.hasToken()
	st.Cleanup = pendingCleanups(m.dir)
	m.mu.Lock()
	st.Error = m.lastErr
	m.mu.Unlock()
	switch {
	case set.Mode == httpsModeOff:
		st.State = "off"
	case set.Mode == httpsModeInvalid:
		st.State, st.Error = "error", set.Problem
	case st.Ready:
		st.State = "ready"
	case st.Error == "" && st.CertProblem != "":
		st.State, st.Error = "error", st.CertProblem
	case st.Error != "":
		st.State = "error"
	default:
		st.State = "working"
	}
	return st
}
