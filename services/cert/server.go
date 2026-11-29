package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Limits and times fixed by the contract.
const (
	registerPerHour   = 10
	addressesPerHour  = 30
	reissueMinAge     = 7 * 24 * time.Hour  // a newer certificate than this...
	reissueMinLeft    = 30 * 24 * time.Hour // ...with more than this left is not replaced
	idleRemoveAfter   = 180 * 24 * time.Hour
	maxBodyBytes      = 96 << 10 // a vault blob may be 64 KiB
	maxConcurrentACME = 4
	inFlightRetry     = 60 * time.Second
)

// Server implements the HTTP API. DNS and Issuer may be nil when the
// service has no Cloudflare token yet; routes that need them answer 503.
type Server struct {
	Namer        Namer
	Store        *Store
	DNS          DNSProvider
	Issuer       Issuer
	IPHeader     string // header holding the client address, e.g. "CF-Connecting-IP"; "" uses the TCP peer
	IssueTimeout time.Duration
	Log          *slog.Logger
	Now          func() time.Time
	InstallURL   string // target of GET /install; "" answers 404
	Site         string // the page's origin, e.g. https://zerodesk.cc; default https://<Namer.Domain>
	// Aliases: other origins the page may be opened at (CERT_RP_ORIGINS
	// after the first). Everything but the API is redirected from them to
	// Site, so the page, /install/agent.md and /llms.txt each name one
	// site, which is where devices set up from them send the browser back.
	Aliases  []string
	IssuerID string // the CA directory; a stored chain is re-delivered only from the same one
	// Probe reports whether a TLS server answers at addr (3 s). It
	// sends nothing beyond a TLS ClientHello and logs nothing.
	Probe func(ctx context.Context, addr netip.AddrPort, serverName string) bool

	regLimit      *limiter
	addrLimit     *limiter
	codePostLimit *limiter
	codeGetLimit  *limiter
	codes         *codeStore
	page          staticPage
	aliasHosts    map[string]bool
	agentDoc      []byte // /install/agent.md as this deployment serves it
	llmsDoc       []byte // /llms.txt

	// Vaults, passkeys and the relay (zerodesk.cc identity).
	WebAuthn           *webauthn.WebAuthn // nil disables passkeys
	vaultIPLimit       *limiter
	vaultWriteLimit    *limiter
	passkeyBeginLimit  *limiter
	passkeyFinishLimit *limiter
	passkeySessions    *passkeySessions
	relay              *relayStore
	relayPostLimit     *limiter
	relayPutLimit      *limiter
	relayGetLimit      *limiter
	locks              [64]sync.Mutex
	acmeSem            chan struct{}
	dummyHash          [32]byte

	inFlightMu sync.Mutex
	inFlight   map[string]bool
}

func (s *Server) init() {
	if s.Now == nil {
		s.Now = time.Now
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if s.Probe == nil {
		s.Probe = probeTLS
	}
	if s.IssueTimeout == 0 {
		s.IssueTimeout = 90 * time.Second
	}
	s.regLimit = newLimiter(registerPerHour, time.Hour)
	s.addrLimit = newLimiter(addressesPerHour, time.Hour)
	s.codePostLimit = newLimiter(codePostsPerHour, time.Hour)
	s.codeGetLimit = newLimiter(codeGetsPerHour, time.Hour)
	s.codes = newCodeStore()
	s.vaultIPLimit = newLimiter(vaultReadsPerIP, time.Hour)
	s.vaultWriteLimit = newLimiter(vaultWritesPerID, time.Hour)
	s.passkeyBeginLimit = newLimiter(passkeyBeginsPerHour, time.Hour)
	s.passkeyFinishLimit = newLimiter(passkeyFinishPerHour, time.Hour)
	s.passkeySessions = &passkeySessions{m: map[string]passkeySession{}}
	s.relay = newRelayStore()
	s.relayPostLimit = newLimiter(relayPostPerHour, time.Hour)
	s.relayPutLimit = newLimiter(relayPutPerHour, time.Hour)
	s.relayGetLimit = newLimiter(relayGetPerHour, time.Hour)
	s.page = loadPage(s.Namer.Domain)
	if s.Site == "" {
		s.Site = "https://" + s.Namer.Domain
	}
	s.agentDoc, s.llmsDoc = agentDocFor(s.Namer.Domain, s.Site)
	s.aliasHosts = map[string]bool{}
	site := originHost(s.Site)
	for _, o := range s.Aliases {
		if h := originHost(o); h != "" && h != site {
			s.aliasHosts[h] = true
		}
	}
	s.acmeSem = make(chan struct{}, maxConcurrentACME)
	s.inFlight = map[string]bool{}
	s.dummyHash = sha256.Sum256([]byte("zerodesk-cert: no such device"))
}

// originHost is the lower-case host[:port] of an origin such as
// https://certs.example.org, "" when it has none.
func originHost(origin string) string {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" {
		return ""
	}
	return normHost(u.Host)
}

// normHost is host[:port] in lower case, without a final dot on the name.
func normHost(hostport string) string {
	hostport = strings.ToLower(hostport)
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		return net.JoinHostPort(strings.TrimSuffix(h, "."), p)
	}
	return strings.TrimSuffix(hostport, ".")
}

// lock returns the mutex that serializes DNS changes for id.
func (s *Server) lock(id string) *sync.Mutex {
	h := fnv.New32a()
	h.Write([]byte(id))
	return &s.locks[h.Sum32()%uint32(len(s.locks))]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// ServeHTTP routes requests. Routing is done by hand so that every
// answer, including 404 and 405, is a JSON body.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := s.Now()
	sw := &statusWriter{ResponseWriter: w, status: 200}
	route := s.route(sw, r)
	// Access log: method, route template, status and time only. No
	// addresses, secrets or request bodies.
	s.Log.Info("request", "method", r.Method, "route", route, "status", sw.status, "ms", s.Now().Sub(start).Milliseconds())
}

func (s *Server) route(w http.ResponseWriter, r *http.Request) string {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	path := r.URL.Path
	if host := strings.ToLower(stripPort(r.Host)); host == "www."+s.Namer.Domain {
		http.Redirect(w, r, "https://"+s.Namer.Domain+"/", http.StatusMovedPermanently)
		return "www"
	}
	if s.aliasHosts[normHost(r.Host)] && !strings.HasPrefix(path, "/v1/") && path != "/healthz" {
		// The API answers at every origin (a device may have been set up
		// with this one); the page and its guides only at Site.
		http.Redirect(w, r, strings.TrimRight(s.Site, "/")+r.URL.RequestURI(), http.StatusPermanentRedirect)
		return "alias"
	}
	if pageRoutes[path] || strings.HasPrefix(path, "/assets/") || strings.HasPrefix(path, "/fonts/") {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return "page"
		}
		if pageRoutes[path] {
			s.page.serve(w)
		} else if !serveWebFile(w, path) {
			writeError(w, http.StatusNotFound, "not found")
		}
		return "page"
	}
	if path == "/favicon.ico" { // browsers ask for it on their own
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else {
			serveWebFile(w, "/assets/favicon.png")
		}
		return path
	}
	if path == "/install/vendor-data" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else {
			w.Header().Set("Content-Disposition", `attachment; filename="vendor-data"`)
			serveText(w, "text/plain; charset=utf-8", vendorData)
		}
		return path
	}
	if path == "/install/agent.md" || path == "/llms.txt" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else if path == "/llms.txt" {
			serveText(w, "text/plain; charset=utf-8", s.llmsDoc)
		} else {
			serveText(w, "text/markdown; charset=utf-8", s.agentDoc)
		}
		return path
	}
	if path == "/install" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else if s.InstallURL == "" {
			writeError(w, http.StatusNotFound, "not found")
		} else {
			http.Redirect(w, r, s.InstallURL, http.StatusFound)
		}
		return "/install"
	}
	if id, ok := strings.CutPrefix(path, "/v1/vaults/"); ok {
		s.handleVault(w, r, id)
		return "/v1/vaults/{id}"
	}
	if step, ok := strings.CutPrefix(path, "/v1/passkeys/"); ok {
		s.passkeyRoute(w, r, step)
		return "/v1/passkeys/" + map[bool]string{true: step, false: "other"}[passkeySteps[step]]
	}
	if path == "/v1/relay" {
		s.handleRelay(w, r, "")
		return "/v1/relay"
	}
	if slot, ok := strings.CutPrefix(path, "/v1/relay/"); ok {
		if slot == "" {
			writeError(w, http.StatusNotFound, "not found")
		} else {
			s.handleRelay(w, r, slot)
		}
		return "/v1/relay/{slot}"
	}
	if path == "/v1/codes" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else {
			s.postCode(w, r)
		}
		return "/v1/codes"
	}
	if lookup, ok := strings.CutPrefix(path, "/v1/codes/"); ok {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else {
			s.getCode(w, r, lookup)
		}
		return "/v1/codes/{lookup}"
	}
	if path == "/healthz" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else {
			s.healthz(w)
		}
		return "/healthz"
	}
	if path == "/v1/devices" {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		} else {
			s.register(w, r)
		}
		return "/v1/devices"
	}
	rest, ok := strings.CutPrefix(path, "/v1/devices/")
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return "other"
	}
	id, sub, _ := strings.Cut(rest, "/")
	type handler struct {
		method string
		fn     func(http.ResponseWriter, *http.Request, Device)
	}
	var h handler
	switch sub {
	case "":
		h = handler{http.MethodDelete, s.deleteDevice}
	case "addresses":
		h = handler{http.MethodPut, s.putAddresses}
	case "certificate":
		h = handler{http.MethodPost, s.postCertificate}
	default:
		writeError(w, http.StatusNotFound, "not found")
		return "other"
	}
	tmpl := "/v1/devices/{id}"
	if sub != "" {
		tmpl += "/" + sub
	}
	if r.Method != h.method {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return tmpl
	}
	d, ok := s.authenticate(w, r, id)
	if ok {
		h.fn(w, r, d)
	}
	return tmpl
}

func (s *Server) healthz(w http.ResponseWriter) {
	if _, err := s.Store.Count(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "storage unavailable")
		return
	}
	if s.DNS == nil || s.Issuer == nil {
		writeError(w, http.StatusServiceUnavailable, "not configured: no DNS API token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// sourceIP returns the client address. With IPHeader set (the service
// sits behind Cloudflare and listens on loopback), the header is trusted;
// a request without it falls back to the TCP peer, which is then a local
// process. An unparsable header gives an invalid address.
func (s *Server) sourceIP(r *http.Request) netip.Addr {
	if s.IPHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(s.IPHeader)); v != "" {
			a, err := netip.ParseAddr(v)
			if err != nil {
				return netip.Addr{}
			}
			return a.Unmap()
		}
	}
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr().Unmap()
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	key := "unknown"
	if a := s.sourceIP(r); a.IsValid() {
		key = a.String()
	}
	if !s.regLimit.Allow(key, s.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many registrations from this address")
		return
	}
	secret, err := newSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	sum := sha256.Sum256([]byte(secret))
	now := s.Now().UTC().Truncate(24 * time.Hour) // day precision is enough
	for range 5 {
		id, err := newID()
		if err != nil {
			break
		}
		err = s.Store.Create(Device{ID: id, SecretSHA256: hex.EncodeToString(sum[:]), Created: now, LastSeen: now})
		if errors.Is(err, errIDTaken) {
			continue
		}
		if err != nil {
			s.Log.Error("register: store", "err", err)
			break
		}
		writeJSON(w, http.StatusCreated, map[string]string{"id": id, "secret": secret, "domain": s.Namer.Domain})
		return
	}
	writeError(w, http.StatusInternalServerError, "internal error")
}

// authenticate checks the bearer secret for id and updates last_seen.
// Unknown ids, malformed ids and wrong secrets all get the same 401, and
// a hash comparison runs in every case.
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, id string) (Device, bool) {
	secret, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	sum := sha256.Sum256([]byte(strings.TrimSpace(secret)))

	want := s.dummyHash[:]
	var d Device
	found := false
	if validID(id) {
		var err error
		d, err = s.Store.Get(id)
		switch {
		case err == nil:
			if h, err := hex.DecodeString(d.SecretSHA256); err == nil && len(h) == sha256.Size {
				want, found = h, true
			}
		case !errors.Is(err, errNotFound):
			s.Log.Error("auth: store", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return Device{}, false
		}
	}
	match := subtle.ConstantTimeCompare(sum[:], want) == 1
	if !found || !match || secret == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return Device{}, false
	}
	d, err := s.Store.Update(id, func(d *Device) { d.LastSeen = s.Now().UTC().Truncate(24 * time.Hour) })
	if err != nil {
		// Deleted between the read and the write: same answer as unknown.
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return Device{}, false
	}
	return d, true
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
		}
		return false
	}
	return true
}

type addressesRequest struct {
	Addresses *[]string `json:"addresses"`
	Port      int       `json:"port,omitempty"` // optional: the HTTPS port to test when the device is public
}

type addressesResponse struct {
	Names     map[string]string `json:"names"`
	Public    string            `json:"public"`
	Seen      string            `json:"seen"`
	Reachable *bool             `json:"reachable,omitempty"` // only when public is set and a port was given
	Domain    string            `json:"domain"`
}

func (s *Server) putAddresses(w http.ResponseWriter, r *http.Request, d Device) {
	if !s.addrLimit.Allow(d.ID, s.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many address updates for this device")
		return
	}
	var req addressesRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Addresses == nil {
		writeError(w, http.StatusBadRequest, `missing "addresses"`)
		return
	}
	if req.Port < 0 || req.Port > 65535 {
		writeError(w, http.StatusBadRequest, `"port" must be 1 to 65535`)
		return
	}
	addrs, err := parseAddresses(*req.Addresses)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.DNS == nil {
		writeError(w, http.StatusServiceUnavailable, "not configured: no DNS API token")
		return
	}

	src := s.sourceIP(r)
	resp := addressesResponse{Names: map[string]string{}, Domain: s.Namer.Domain}
	if src.IsValid() {
		resp.Seen = src.String()
	}
	want := make([]Record, 0, len(addrs)+1)
	for _, a := range addrs {
		name := s.Namer.AddressName(d.ID, a)
		resp.Names[a.String()] = name
		want = append(want, Record{Type: recordType(a), Name: name, Content: a.String()})
		// The apex points at the source address only when the device
		// itself reported it, i.e. the device holds that public address.
		// A private or shared source (a self-hosted service on the same
		// LAN or tailnet) is not proof of a public address.
		if a == src && publicAddr(a) {
			resp.Public = s.Namer.Apex(d.ID)
			want = append(want, Record{Type: recordType(a), Name: resp.Public, Content: a.String()})
		}
	}

	mu := s.lock(d.ID)
	mu.Lock()
	locked := true
	defer func() {
		if locked {
			mu.Unlock()
		}
	}()
	// Authentication ran before the lock. A DELETE (or the idle cleanup)
	// that won the lock meanwhile has removed the device and its records;
	// writing records now would leave them with no owner.
	if !s.stillRegistered(d) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	final, err := s.replaceRecords(ctx, d.ID, want)
	if err != nil {
		s.Log.Error("addresses: dns update failed", "id", d.ID, "err", scrub(err))
		writeError(w, http.StatusBadGateway, "DNS update failed")
		return
	}
	if _, err := s.Store.Update(d.ID, func(d *Device) { d.Records = final }); err != nil {
		s.Log.Error("addresses: store", "id", d.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	mu.Unlock()
	locked = false
	if resp.Public != "" && req.Port > 0 {
		ok := s.Probe(r.Context(), netip.AddrPortFrom(src, uint16(req.Port)), resp.Public)
		resp.Reachable = &ok
	}
	writeJSON(w, http.StatusOK, resp)
}

// stillRegistered reports whether d is still stored with the same
// secret. Call it with the device's lock held.
func (s *Server) stillRegistered(d Device) bool {
	cur, err := s.Store.Get(d.ID)
	return err == nil && subtle.ConstantTimeCompare([]byte(cur.SecretSHA256), []byte(d.SecretSHA256)) == 1
}

// cgnat is the shared address space of RFC 6598 (carrier-grade NAT and
// Tailscale); like private ranges, it is not reachable from the internet.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// publicAddr reports whether a can be a public internet address.
func publicAddr(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
}

// replaceRecords makes the A/AAAA records under id exactly want: missing
// records are created, records not in want (and duplicates) are deleted,
// matching records are kept. Other types (the ACME TXT records) are left
// alone. Running it twice with the same input changes nothing.
func (s *Server) replaceRecords(ctx context.Context, id string, want []Record) ([]Record, error) {
	existing, err := s.listUnder(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	key := func(r Record) string { return r.Type + " " + r.Name + " " + r.Content }
	wanted := map[string]bool{}
	for _, r := range want {
		wanted[key(r)] = true
	}
	kept := map[string]Record{}
	var stale []Record
	for _, r := range existing {
		if r.Type != "A" && r.Type != "AAAA" {
			continue
		}
		k := key(r)
		if _, dup := kept[k]; wanted[k] && !dup {
			kept[k] = r
		} else {
			stale = append(stale, r)
		}
	}
	final := make([]Record, 0, len(want))
	for _, r := range want {
		if k, ok := kept[key(r)]; ok {
			final = append(final, k)
			continue
		}
		created, err := s.DNS.Create(ctx, r)
		if err != nil {
			return nil, fmt.Errorf("create: %w", err)
		}
		final = append(final, created)
	}
	for _, r := range stale {
		if err := s.DNS.Delete(ctx, r.ID); err != nil {
			return nil, fmt.Errorf("delete: %w", err)
		}
	}
	return final, nil
}

// listUnder returns the records named <id>.<domain> or below it. The
// provider's filter is a plain suffix match, so names such as
// "x<id>.<domain>" are dropped here.
func (s *Server) listUnder(ctx context.Context, id string) ([]Record, error) {
	all, err := s.DNS.List(ctx, s.Namer.Apex(id))
	if err != nil {
		return nil, err
	}
	out := all[:0:0]
	for _, r := range all {
		if s.Namer.UnderID(id, r.Name) {
			out = append(out, r)
		}
	}
	return out, nil
}

// removeAllRecords deletes every record (any type) under id.
func (s *Server) removeAllRecords(ctx context.Context, id string) error {
	existing, err := s.listUnder(ctx, id)
	if err != nil {
		return err
	}
	for _, r := range existing {
		if err := s.DNS.Delete(ctx, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request, d Device) {
	if s.DNS == nil {
		writeError(w, http.StatusServiceUnavailable, "not configured: no DNS API token")
		return
	}
	mu := s.lock(d.ID)
	mu.Lock()
	defer mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if err := s.removeAllRecords(ctx, d.ID); err != nil {
		s.Log.Error("delete: dns", "id", d.ID, "err", scrub(err))
		writeError(w, http.StatusBadGateway, "DNS update failed")
		return
	}
	if err := s.Store.Delete(d.ID); err != nil {
		s.Log.Error("delete: store", "id", d.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type certificateRequest struct {
	CSR string `json:"csr"`
}

// reissueBlockedFor returns how long d must wait before a new
// certificate from the CA directory issuerID: zero if it may have one
// now. A certificate is refused while the newest one is less than 7 days
// old and has more than 30 days left. A newest certificate from another
// directory (staging before a switch to production) does not count: the
// device holds a certificate browsers may not trust. Records written
// before LastCertCA was kept fall back to ChainCA; one that names no
// directory at all counts as another one and gets one certificate, which
// then records its directory. The one-request-per-device and ACME
// concurrency limits apply either way.
func reissueBlockedFor(d Device, issuerID string, now time.Time) time.Duration {
	ca := d.LastCertCA
	if ca == "" {
		ca = d.ChainCA
	}
	if d.LastCert.IsZero() || ca != issuerID {
		return 0
	}
	ageOK := d.LastCert.Add(reissueMinAge)
	leftOK := d.NotAfter.Add(-reissueMinLeft)
	if !now.Before(ageOK) || !now.Before(leftOK) {
		return 0
	}
	wait := ageOK.Sub(now)
	if l := leftOK.Sub(now); l < wait {
		wait = l
	}
	return wait
}

func writeRetry(w http.ResponseWriter, msg string, wait time.Duration) {
	secs := int64((wait + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.FormatInt(secs, 10))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": msg, "retry_after": secs})
}

type issueResult struct {
	chain    []byte
	notAfter time.Time
	err      error
}

// issueJob coordinates one ACME run with the waiting request. The run
// records the certificate only if the request is still waiting, so a
// certificate that no device received never blocks a retry.
type issueJob struct {
	mu       sync.Mutex
	gaveUp   bool
	recorded bool
	done     chan issueResult
	cancel   chan struct{} // closed when the request gives up
}

// giveUp marks the request as gone unless the certificate was already
// recorded; it reports whether it did. A job still waiting for an ACME
// slot is then dropped without calling the CA.
func (j *issueJob) giveUp() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.recorded {
		return false
	}
	if !j.gaveUp {
		j.gaveUp = true
		close(j.cancel)
	}
	return true
}

// csrNames returns the CSR's names (DNS SANs and CN), sorted, without
// duplicates.
func csrNames(csr *x509.CertificateRequest) []string {
	return sortedNames(csr.DNSNames, csr.Subject.CommonName)
}

func sortedNames(list []string, cn string) []string {
	set := map[string]bool{}
	for _, n := range list {
		set[strings.ToLower(n)] = true
	}
	if cn != "" {
		set[strings.ToLower(cn)] = true
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// reusableChain returns d's stored chain when it was issued by the
// current CA for the CSR's public key and exactly its names, and is not
// yet due for renewal.
func (s *Server) reusableChain(d Device, csr *x509.CertificateRequest) (string, time.Time, bool) {
	if d.Chain == "" || d.ChainCA != s.IssuerID {
		return "", time.Time{}, false
	}
	block, _ := pem.Decode([]byte(d.Chain))
	if block == nil || block.Type != "CERTIFICATE" {
		return "", time.Time{}, false
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !bytes.Equal(leaf.RawSubjectPublicKeyInfo, csr.RawSubjectPublicKeyInfo) ||
		!slices.Equal(sortedNames(leaf.DNSNames, leaf.Subject.CommonName), csrNames(csr)) ||
		leaf.NotAfter.Sub(s.Now()) <= reissueMinLeft {
		return "", time.Time{}, false
	}
	return d.Chain, leaf.NotAfter, true
}

func (s *Server) postCertificate(w http.ResponseWriter, r *http.Request, d Device) {
	var req certificateRequest
	if !decodeBody(w, r, &req) {
		return
	}
	csr, err := s.Namer.parseCSR(d.ID, req.CSR)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Issuer == nil {
		writeError(w, http.StatusServiceUnavailable, "not configured: no DNS API token")
		return
	}
	// The same key asking for the same names gets the chain it was
	// issued again: the device may have lost the answer (timeout, dropped
	// connection), and its CSR is new each time, so bytes cannot match.
	if chain, notAfter, ok := s.reusableChain(d, csr); ok {
		if !d.NotAfter.Equal(notAfter) {
			// Finished after its request gave up: it counts from now on.
			now := s.Now().UTC()
			if _, err := s.Store.Update(d.ID, func(d *Device) { d.LastCert, d.NotAfter, d.LastCertCA = now, notAfter, d.ChainCA }); err != nil {
				s.Log.Error("certificate: store", "id", d.ID, "err", err)
				writeError(w, http.StatusInternalServerError, "internal error")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"certificate": chain,
			"not_after":   notAfter.UTC().Format(time.RFC3339),
		})
		return
	}
	if wait := reissueBlockedFor(d, s.IssuerID, s.Now()); wait > 0 {
		writeRetry(w, "a recent certificate is still valid", wait)
		return
	}
	s.inFlightMu.Lock()
	if s.inFlight[d.ID] {
		s.inFlightMu.Unlock()
		writeRetry(w, "a certificate request for this device is in progress", inFlightRetry)
		return
	}
	s.inFlight[d.ID] = true
	s.inFlightMu.Unlock()

	job := &issueJob{done: make(chan issueResult, 1), cancel: make(chan struct{})}
	go s.runIssue(d.ID, csr, job)

	timer := time.NewTimer(s.IssueTimeout)
	defer timer.Stop()
	var res issueResult
	select {
	case res = <-job.done:
	case <-timer.C:
		if job.giveUp() {
			s.Log.Warn("certificate: timed out", "id", d.ID)
			writeError(w, http.StatusBadGateway, "certificate authority did not answer in time; try again later")
			return
		}
		res = <-job.done
	case <-r.Context().Done():
		if job.giveUp() {
			return // the device has gone; nobody reads an answer
		}
		res = <-job.done
	}
	if res.err != nil {
		s.Log.Warn("certificate: failed", "id", d.ID, "err", scrub(res.err))
		writeError(w, http.StatusBadGateway, "certificate authority error: "+truncate(res.err.Error(), 300))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"certificate": string(res.chain),
		"not_after":   res.notAfter.UTC().Format(time.RFC3339),
	})
}

func (s *Server) runIssue(id string, csr *x509.CertificateRequest, job *issueJob) {
	defer func() {
		s.inFlightMu.Lock()
		delete(s.inFlight, id)
		s.inFlightMu.Unlock()
	}()
	// Wait for an ACME slot, unless the request gives up first: a queued
	// job nobody waits for must not reach the CA.
	select {
	case s.acmeSem <- struct{}{}:
	case <-job.cancel:
		s.Log.Warn("certificate: request gave up while queued; not sent to the CA", "id", id)
		job.done <- issueResult{err: errors.New("cancelled")}
		return
	}
	select {
	case <-job.cancel:
		<-s.acmeSem
		job.done <- issueResult{err: errors.New("cancelled")}
		return
	default:
	}
	chain, err := s.Issuer.Issue(csr)
	<-s.acmeSem

	var notAfter time.Time
	if err == nil {
		notAfter, err = leafNotAfter(chain)
	}
	job.mu.Lock()
	if err == nil {
		now := s.Now().UTC()
		gaveUp := job.gaveUp
		// A late certificate is kept for re-delivery to the same key but
		// does not count for the 7-day rule until it is handed out.
		_, uerr := s.Store.Update(id, func(d *Device) {
			d.Chain, d.ChainCA = string(chain), s.IssuerID
			if !gaveUp {
				d.LastCert, d.NotAfter, d.LastCertCA = now, notAfter, s.IssuerID
			}
		})
		if uerr != nil {
			err = fmt.Errorf("store: %w", uerr)
		} else if !gaveUp {
			job.recorded = true
		}
	}
	late := job.gaveUp
	job.mu.Unlock()
	if late {
		s.Log.Warn("certificate: finished after the request gave up; kept for the same key", "id", id, "ok", err == nil)
	}
	job.done <- issueResult{chain: chain, notAfter: notAfter, err: err}
}

func leafNotAfter(chain []byte) (time.Time, error) {
	block, _ := pem.Decode(chain)
	if block == nil || block.Type != "CERTIFICATE" {
		return time.Time{}, errors.New("CA returned no certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, fmt.Errorf("CA returned a bad certificate: %w", err)
	}
	return leaf.NotAfter, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Cleanup removes devices not seen for 180 days, with their records. A
// device whose records cannot be removed now is kept for the next run.
func (s *Server) Cleanup(ctx context.Context) (removed int, err error) {
	now := s.Now()
	s.regLimit.Prune(now)
	s.addrLimit.Prune(now)
	s.codePostLimit.Prune(now)
	s.codeGetLimit.Prune(now)
	s.codes.sweep(now)
	s.relay.sweep(now)
	s.passkeySessions.sweep(now)
	s.vaultIPLimit.Prune(now)
	s.vaultWriteLimit.Prune(now)
	s.passkeyBeginLimit.Prune(now)
	s.passkeyFinishLimit.Prune(now)
	s.relayPostLimit.Prune(now)
	s.relayPutLimit.Prune(now)
	s.relayGetLimit.Prune(now)
	if n := s.cleanupVaults(now); n > 0 {
		s.Log.Info("cleanup: removed idle vaults", "count", n)
	}
	cutoff := now.Add(-idleRemoveAfter)
	ids, err := s.Store.IdleSince(cutoff)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return removed, ctx.Err()
		}
		if s.removeIdle(ctx, id, cutoff) {
			removed++
		}
	}
	return removed, nil
}

func (s *Server) removeIdle(ctx context.Context, id string, cutoff time.Time) bool {
	mu := s.lock(id)
	mu.Lock()
	defer mu.Unlock()
	d, err := s.Store.Get(id)
	if err != nil || !d.LastSeen.Before(cutoff) {
		return false // gone or seen again meanwhile
	}
	if s.DNS != nil {
		cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if err := s.removeAllRecords(cctx, id); err != nil {
			s.Log.Warn("cleanup: dns", "id", id, "err", scrub(err))
			return false
		}
	} else if len(d.Records) > 0 {
		return false // cannot remove its records without a DNS token
	}
	if err := s.Store.Delete(id); err != nil {
		s.Log.Warn("cleanup: store", "id", id, "err", err)
		return false
	}
	return true
}

var passkeySteps = map[string]bool{"register/begin": true, "register/finish": true, "login/begin": true, "login/finish": true}
