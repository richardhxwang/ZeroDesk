package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const testDomain = "example.test"

// fakeDNS keeps records in memory and counts calls.
type fakeDNS struct {
	mu      sync.Mutex
	next    int
	records map[string]Record
	creates int
	deletes int
	fail    error
}

func newFakeDNS() *fakeDNS { return &fakeDNS{records: map[string]Record{}} }

func (f *fakeDNS) List(_ context.Context, apex string) ([]Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	var out []Record
	for _, r := range f.records {
		// Mimic Cloudflare's plain "endswith" filter; the caller must
		// not rely on it being label-aware.
		if strings.HasSuffix(r.Name, apex) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeDNS) Create(_ context.Context, r Record) (Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return Record{}, f.fail
	}
	f.next++
	r.ID = fmt.Sprintf("rec%03d", f.next)
	f.records[r.ID] = r
	f.creates++
	return r, nil
}

func (f *fakeDNS) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	if _, ok := f.records[id]; !ok {
		return errors.New("no such record")
	}
	delete(f.records, id)
	f.deletes++
	return nil
}

// add inserts a record directly, as if someone created it elsewhere.
func (f *fakeDNS) add(r Record) Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	r.ID = fmt.Sprintf("rec%03d", f.next)
	f.records[r.ID] = r
	return r
}

// under returns "TYPE name content" for every record below apex, sorted.
func (f *fakeDNS) under(apex string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.records {
		if r.Name == apex || strings.HasSuffix(r.Name, "."+apex) {
			out = append(out, r.Type+" "+r.Name+" "+r.Content)
		}
	}
	sort.Strings(out)
	return out
}

func (f *fakeDNS) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates, f.deletes
}

// fakeIssuer signs the CSR's key with a throwaway CA.
type fakeIssuer struct {
	mu       sync.Mutex
	caKey    *ecdsa.PrivateKey
	caCert   *x509.Certificate
	calls    int
	lifetime time.Duration
	delay    time.Duration
	fail     error
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "fake CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	return &fakeIssuer{caKey: key, caCert: ca, lifetime: 90 * 24 * time.Hour}
}

func (f *fakeIssuer) Issue(csr *x509.CertificateRequest) ([]byte, error) {
	f.mu.Lock()
	f.calls++
	delay, fail, life := f.delay, f.fail, f.lifetime
	f.mu.Unlock()
	time.Sleep(delay)
	if fail != nil {
		return nil, fail
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		DNSNames:     csr.DNSNames,
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(life),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, f.caCert, csr.PublicKey, f.caKey)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: f.caCert.Raw})
	return b.Bytes(), nil
}

func (f *fakeIssuer) setDelay(d time.Duration) {
	f.mu.Lock()
	f.delay = d
	f.mu.Unlock()
}

func (f *fakeIssuer) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type env struct {
	t      *testing.T
	srv    *Server
	dns    *fakeDNS
	issuer *fakeIssuer
	clock  *clock
	http   *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	store, err := openStore(filepath.Join(t.TempDir(), "devices.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	e := &env{t: t, dns: newFakeDNS(), issuer: newFakeIssuer(t), clock: &clock{t: time.Now()}}
	e.srv = &Server{
		Namer:        Namer{Domain: testDomain},
		Store:        store,
		DNS:          e.dns,
		Issuer:       e.issuer,
		IPHeader:     "CF-Connecting-IP",
		IssueTimeout: 5 * time.Second,
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:          func() time.Time { return e.clock.Now() },
	}
	e.srv.init()
	e.http = httptest.NewServer(e.srv)
	t.Cleanup(e.http.Close)
	return e
}

type resp struct {
	status int
	header http.Header
	body   []byte
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.body, &m); err != nil {
		t.Fatalf("body is not JSON: %q", r.body)
	}
	return m
}

func (e *env) do(method, path, secret, sourceIP string, body any) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.http.URL+path, rd)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	if sourceIP != "" {
		req.Header.Set("CF-Connecting-IP", sourceIP)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, res.Header, b}
}

func (e *env) register(ip string) (id, secret string) {
	e.t.Helper()
	r := e.do("POST", "/v1/devices", "", ip, nil)
	if r.status != 201 {
		e.t.Fatalf("register: %d %s", r.status, r.body)
	}
	m := r.json(e.t)
	return m["id"].(string), m["secret"].(string)
}

func (e *env) putAddresses(id, secret, ip string, addrs ...string) resp {
	e.t.Helper()
	if addrs == nil {
		addrs = []string{}
	}
	return e.do("PUT", "/v1/devices/"+id+"/addresses", secret, ip, map[string]any{"addresses": addrs})
}

func makeCSR(t *testing.T, key crypto.Signer, cn string, names ...string) string {
	t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: cn},
		DNSNames: names,
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func p256(t *testing.T) *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (e *env) requestCert(id, secret string) resp {
	e.t.Helper()
	csr := makeCSR(e.t, p256(e.t), "", "*."+id+"."+testDomain, id+"."+testDomain)
	return e.do("POST", "/v1/devices/"+id+"/certificate", secret, "198.51.100.1", map[string]string{"csr": csr})
}

var (
	idRe     = regexp.MustCompile(`^[a-z2-7]{12}$`)
	secretRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func TestFullFlow(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	if !idRe.MatchString(id) || !secretRe.MatchString(secret) {
		t.Fatalf("bad id/secret shape: %q %q", id, secret)
	}
	d, _ := e.srv.Store.Get(id)
	if d.SecretSHA256 == secret || strings.Contains(d.SecretSHA256, secret) {
		t.Fatal("secret stored in clear")
	}

	r := e.putAddresses(id, secret, "198.51.100.1", "192.168.1.23", "fd00::5")
	if r.status != 200 {
		t.Fatalf("addresses: %d %s", r.status, r.body)
	}
	var ar addressesResponse
	json.Unmarshal(r.body, &ar)
	apex := id + "." + testDomain
	if ar.Names["192.168.1.23"] != "192-168-1-23."+apex || ar.Names["fd00::5"] != "fd00--5."+apex {
		t.Fatalf("names: %v", ar.Names)
	}
	if ar.Public != "" || ar.Seen != "198.51.100.1" {
		t.Fatalf("public/seen: %+v", ar)
	}
	want := []string{"A 192-168-1-23." + apex + " 192.168.1.23", "AAAA fd00--5." + apex + " fd00::5"}
	if got := e.dns.under(apex); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("records: %v", got)
	}

	r = e.requestCert(id, secret)
	if r.status != 200 {
		t.Fatalf("certificate: %d %s", r.status, r.body)
	}
	m := r.json(t)
	chain := []byte(m["certificate"].(string))
	block, rest := pem.Decode(chain)
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !bytes.Contains(rest, []byte("CERTIFICATE")) {
		t.Fatalf("chain is not leaf + issuer: %v", err)
	}
	if na, _ := time.Parse(time.RFC3339, m["not_after"].(string)); !na.Equal(leaf.NotAfter.Truncate(time.Second)) {
		t.Fatalf("not_after %v vs %v", m["not_after"], leaf.NotAfter)
	}

	r = e.do("DELETE", "/v1/devices/"+id, secret, "", nil)
	if r.status != 204 {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	if got := e.dns.under(apex); len(got) != 0 {
		t.Fatalf("records left after delete: %v", got)
	}
	if r := e.putAddresses(id, secret, "", "192.168.1.23"); r.status != 401 {
		t.Fatalf("deleted device still authenticates: %d", r.status)
	}
}

func TestAuthFailuresLookTheSame(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	unknownID := "abcdefghijk2"
	if unknownID == id {
		unknownID = "abcdefghijk3"
	}
	cases := []struct{ name, id, secret string }{
		{"wrong secret", id, strings.Repeat("0", 64)},
		{"unknown id", unknownID, secret},
		{"unknown id, random secret", unknownID, strings.Repeat("a", 64)},
		{"malformed id", "NOT-AN-ID", secret},
		{"no secret", id, ""},
	}
	var first []byte
	for _, c := range cases {
		for _, route := range []struct{ method, path string }{
			{"PUT", "/v1/devices/" + c.id + "/addresses"},
			{"POST", "/v1/devices/" + c.id + "/certificate"},
			{"DELETE", "/v1/devices/" + c.id},
		} {
			r := e.do(route.method, route.path, c.secret, "", map[string]any{"addresses": []string{}})
			if r.status != 401 {
				t.Fatalf("%s %s: status %d", c.name, route.path, r.status)
			}
			if first == nil {
				first = r.body
			} else if !bytes.Equal(first, r.body) {
				t.Fatalf("%s: body %q differs from %q", c.name, r.body, first)
			}
		}
	}
	// The real secret still works and nothing was changed by the failures.
	if r := e.putAddresses(id, secret, "", "10.0.0.2"); r.status != 200 {
		t.Fatalf("valid request after failures: %d %s", r.status, r.body)
	}
}

func TestAddressValidation(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	bad := [][]string{
		{"127.0.0.1"}, {"::1"}, // loopback
		{"224.0.0.1"}, {"ff02::1"}, // multicast
		{"0.0.0.0"}, {"::"}, // unspecified
		{"169.254.1.2"}, {"fe80::1"}, // link-local
		{"fe80::1%eth0"}, {"::ffff:192.168.1.2"}, {"not-an-ip"},
		{"1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4", "1.1.1.5", "1.1.1.6", "1.1.1.7", "1.1.1.8", "1.1.1.9"}, // 9 > 8
	}
	for _, list := range bad {
		if r := e.putAddresses(id, secret, "", list...); r.status != 400 {
			t.Errorf("%v: status %d, want 400", list, r.status)
		} else if r.json(t)["error"] == nil {
			t.Errorf("%v: no error field", list)
		}
	}
	if c, _ := e.dns.counts(); c != 0 {
		t.Fatalf("refused lists created %d records", c)
	}
	r := e.putAddresses(id, secret, "", "2001:0DB8:0::1", "10.1.2.3", "10.1.2.3", "8.8.8.8", "1.2.3.4", "5.6.7.8", "fd00::1", "fd00::2")
	if r.status != 200 {
		t.Fatalf("eight entries with a duplicate: %d %s", r.status, r.body)
	}
	var ar addressesResponse
	json.Unmarshal(r.body, &ar)
	if ar.Names["2001:db8::1"] != "2001-db8--1."+id+"."+testDomain {
		t.Fatalf("ipv6 name: %v", ar.Names)
	}
}

func TestRecordReplacement(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	apex := id + "." + testDomain
	// Records the service must not touch: ACME TXT under the id, and a
	// name that merely ends with the same characters.
	e.dns.add(Record{Type: "TXT", Name: "_acme-challenge." + apex, Content: "token"})
	e.dns.add(Record{Type: "A", Name: "x" + apex, Content: "203.0.113.9"})
	// A stale record left from earlier, and a duplicate of a wanted one.
	e.dns.add(Record{Type: "A", Name: "10-9-9-9." + apex, Content: "10.9.9.9"})

	if r := e.putAddresses(id, secret, "", "10.0.0.1", "10.0.0.2"); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	e.dns.add(Record{Type: "A", Name: "10-0-0-2." + apex, Content: "10.0.0.2"}) // duplicate

	if r := e.putAddresses(id, secret, "", "10.0.0.2", "10.0.0.3"); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	want := []string{
		"A 10-0-0-2." + apex + " 10.0.0.2",
		"A 10-0-0-3." + apex + " 10.0.0.3",
		"TXT _acme-challenge." + apex + " token",
	}
	if got := e.dns.under(apex); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("after replace:\n got %v\nwant %v", got, want)
	}
	if _, ok := e.dns.records["rec002"]; !ok {
		t.Fatal("look-alike name outside the id was deleted")
	}

	// Same list again: nothing created or deleted.
	c0, d0 := e.dns.counts()
	if r := e.putAddresses(id, secret, "", "10.0.0.3", "10.0.0.2"); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	if c1, d1 := e.dns.counts(); c1 != c0 || d1 != d0 {
		t.Fatalf("idempotent PUT changed records: creates %d→%d deletes %d→%d", c0, c1, d0, d1)
	}
	d, _ := e.srv.Store.Get(id)
	if len(d.Records) != 2 {
		t.Fatalf("stored records: %+v", d.Records)
	}

	// Empty list removes every address record.
	if r := e.putAddresses(id, secret, ""); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.body)
	}
	if got := e.dns.under(apex); strings.Join(got, "|") != "TXT _acme-challenge."+apex+" token" {
		t.Fatalf("after empty list: %v", got)
	}
}

func TestApexOnlyForReportedSourceIP(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	apex := id + "." + testDomain

	// Behind NAT: the source address is not one the device reported.
	r := e.putAddresses(id, secret, "203.0.113.50", "192.168.1.5")
	var ar addressesResponse
	json.Unmarshal(r.body, &ar)
	if r.status != 200 || ar.Public != "" || ar.Seen != "203.0.113.50" {
		t.Fatalf("NAT case: %d %s", r.status, r.body)
	}
	for _, rec := range e.dns.under(apex) {
		if strings.HasPrefix(rec, "A "+apex+" ") {
			t.Fatalf("apex record created behind NAT: %v", rec)
		}
	}

	// A VPS: the source address is one it reported.
	r = e.putAddresses(id, secret, "203.0.113.50", "203.0.113.50", "10.0.0.4")
	json.Unmarshal(r.body, &ar)
	if ar.Public != apex {
		t.Fatalf("public: %s", r.body)
	}
	if !contains(e.dns.under(apex), "A "+apex+" 203.0.113.50") {
		t.Fatalf("no apex record: %v", e.dns.under(apex))
	}

	// IPv6 source works the same way.
	r = e.putAddresses(id, secret, "2001:db8::7", "2001:db8::7")
	json.Unmarshal(r.body, &ar)
	if ar.Public != apex || !contains(e.dns.under(apex), "AAAA "+apex+" 2001:db8::7") {
		t.Fatalf("ipv6 apex: %s %v", r.body, e.dns.under(apex))
	}
	if contains(e.dns.under(apex), "A "+apex+" 203.0.113.50") {
		t.Fatal("old apex record kept")
	}

	// Moved behind NAT again: the apex record goes away.
	r = e.putAddresses(id, secret, "203.0.113.50", "192.168.1.5")
	json.Unmarshal(r.body, &ar)
	if ar.Public != "" {
		t.Fatalf("public after move: %s", r.body)
	}
	for _, rec := range e.dns.under(apex) {
		if strings.Contains(rec, " "+apex+" ") {
			t.Fatalf("apex record left: %v", rec)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestCSRValidation(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	other, _ := e.register("198.51.100.1")
	wild, apex := "*."+id+"."+testDomain, id+"."+testDomain
	rsa1024, _ := rsa.GenerateKey(rand.Reader, 1024)
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)

	ipCSR := func() string {
		der, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
			DNSNames: []string{apex}, IPAddresses: []net.IP{net.ParseIP("10.0.0.1")},
		}, p256(t))
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
	}
	tampered := func() string {
		s := makeCSR(t, p256(t), "", apex)
		block, _ := pem.Decode([]byte(s))
		block.Bytes[len(block.Bytes)-3] ^= 0xff // corrupt the signature
		return string(pem.EncodeToMemory(block))
	}

	bad := map[string]string{
		"another id's name":        makeCSR(t, p256(t), "", "*."+other+"."+testDomain),
		"another id's apex":        makeCSR(t, p256(t), "", wild, other+"."+testDomain),
		"extra name":               makeCSR(t, p256(t), "", wild, apex, "evil.example.com"),
		"extra address name":       makeCSR(t, p256(t), "", wild, "10-0-0-1."+apex),
		"name in common name only": makeCSR(t, p256(t), "evil.example.com", wild),
		"bare domain":              makeCSR(t, p256(t), "", testDomain),
		"upper case":               makeCSR(t, p256(t), "", strings.ToUpper(apex)),
		"no names":                 makeCSR(t, p256(t), ""),
		"ip address":               ipCSR(),
		"bad signature":            tampered(),
		"P-384 key":                makeCSR(t, p384, "", apex),
		"RSA 1024 key":             makeCSR(t, rsa1024, "", apex),
		"not PEM":                  "hello",
		"two blocks":               makeCSR(t, p256(t), "", apex) + makeCSR(t, p256(t), "", apex),
	}
	for name, csr := range bad {
		r := e.do("POST", "/v1/devices/"+id+"/certificate", secret, "", map[string]string{"csr": csr})
		if r.status != 400 {
			t.Errorf("%s: status %d %s, want 400", name, r.status, r.body)
		}
	}
	if n := e.issuer.callCount(); n != 0 {
		t.Fatalf("issuer called %d times for refused CSRs", n)
	}
	// Wildcard only, with the apex as common name, is accepted.
	if r := e.do("POST", "/v1/devices/"+id+"/certificate", secret, "", map[string]string{"csr": makeCSR(t, p256(t), apex, wild)}); r.status != 200 {
		t.Fatalf("valid CSR: %d %s", r.status, r.body)
	}
	// RSA 2048 passes the CSR check.
	rsa2048, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, err := (Namer{Domain: testDomain}).parseCSR(id, makeCSR(t, rsa2048, "", apex)); err != nil {
		t.Fatalf("RSA 2048: %v", err)
	}
}

func TestRegisterRateLimit(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 10; i++ {
		e.register("198.51.100.1")
	}
	r := e.do("POST", "/v1/devices", "", "198.51.100.1", nil)
	if r.status != 429 || r.json(t)["error"] == nil {
		t.Fatalf("11th registration: %d %s", r.status, r.body)
	}
	e.register("198.51.100.2") // another address is not affected
	e.clock.Add(61 * time.Minute)
	e.register("198.51.100.1") // the window slides
}

func TestAddressesRateLimit(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	other, otherSecret := e.register("198.51.100.1")
	for i := 0; i < 30; i++ {
		if r := e.putAddresses(id, secret, "", "10.0.0.1"); r.status != 200 {
			t.Fatalf("update %d: %d", i+1, r.status)
		}
	}
	if r := e.putAddresses(id, secret, "", "10.0.0.1"); r.status != 429 {
		t.Fatalf("31st update: %d %s", r.status, r.body)
	}
	if r := e.putAddresses(other, otherSecret, "", "10.0.0.1"); r.status != 200 {
		t.Fatalf("other device limited: %d", r.status)
	}
	// Failed authentication does not use up the device's allowance.
	e.clock.Add(61 * time.Minute)
	for i := 0; i < 40; i++ {
		e.putAddresses(id, strings.Repeat("0", 64), "", "10.0.0.1")
	}
	if r := e.putAddresses(id, secret, "", "10.0.0.1"); r.status != 200 {
		t.Fatalf("after window and failed attempts: %d", r.status)
	}
}

func TestReissueRule(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	if r := e.requestCert(id, secret); r.status != 200 {
		t.Fatalf("first: %d %s", r.status, r.body)
	}
	r := e.requestCert(id, secret)
	if r.status != 429 {
		t.Fatalf("second within 7 days: %d %s", r.status, r.body)
	}
	m := r.json(t)
	ra, ok := m["retry_after"].(float64)
	if !ok || m["error"] == nil || ra < 6*24*3600 || ra > 7*24*3600 {
		t.Fatalf("retry_after: %v", m)
	}
	if r.header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After header")
	}
	e.clock.Add(7*24*time.Hour + time.Minute)
	if r := e.requestCert(id, secret); r.status != 200 {
		t.Fatalf("after 7 days: %d %s", r.status, r.body)
	}

	// A certificate with 30 days or less left may be replaced at once.
	e.issuer.lifetime = 20 * 24 * time.Hour
	id2, secret2 := e.register("198.51.100.1")
	if r := e.requestCert(id2, secret2); r.status != 200 {
		t.Fatal(r.status)
	}
	if r := e.requestCert(id2, secret2); r.status != 200 {
		t.Fatalf("short-lived certificate not replaceable: %d %s", r.status, r.body)
	}
}

func TestIssuerFailureAndTimeout(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	e.issuer.fail = errors.New("urn:ietf:params:acme:error:rateLimited")
	r := e.requestCert(id, secret)
	if r.status != 502 || r.json(t)["error"] == nil {
		t.Fatalf("CA failure: %d %s", r.status, r.body)
	}
	e.issuer.fail = nil

	e.srv.IssueTimeout = 200 * time.Millisecond
	e.issuer.setDelay(600 * time.Millisecond)
	if r := e.requestCert(id, secret); r.status != 502 {
		t.Fatalf("timeout: %d %s", r.status, r.body)
	}
	// While that run is still going, a second request is told to wait.
	if r := e.requestCert(id, secret); r.status != 429 {
		t.Fatalf("in flight: %d %s", r.status, r.body)
	}
	time.Sleep(700 * time.Millisecond)
	// The late certificate was never delivered, so it does not count.
	e.srv.IssueTimeout = 5 * time.Second
	e.issuer.setDelay(0)
	if r := e.requestCert(id, secret); r.status != 200 {
		t.Fatalf("retry after timeout: %d %s", r.status, r.body)
	}
}

func TestCleanup(t *testing.T) {
	e := newEnv(t)
	oldID, oldSecret := e.register("198.51.100.1")
	e.putAddresses(oldID, oldSecret, "", "10.0.0.1")
	e.dns.add(Record{Type: "TXT", Name: "_acme-challenge." + oldID + "." + testDomain, Content: "left over"})
	e.clock.Add(100 * 24 * time.Hour)
	newID, newSecret := e.register("198.51.100.1")
	e.putAddresses(newID, newSecret, "", "10.0.0.2")
	e.clock.Add(81 * 24 * time.Hour) // old: 181 days idle, new: 81

	n, err := e.srv.Cleanup(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("cleanup: %d %v", n, err)
	}
	if _, err := e.srv.Store.Get(oldID); !errors.Is(err, errNotFound) {
		t.Fatal("idle device kept")
	}
	if got := e.dns.under(oldID + "." + testDomain); len(got) != 0 {
		t.Fatalf("idle device records kept: %v", got)
	}
	if _, err := e.srv.Store.Get(newID); err != nil {
		t.Fatal("active device removed")
	}
	if len(e.dns.under(newID+"."+testDomain)) != 1 {
		t.Fatal("active device records removed")
	}

	// When DNS fails, the device stays for the next run.
	e.clock.Add(200 * 24 * time.Hour)
	e.dns.fail = errors.New("api down")
	if n, _ := e.srv.Cleanup(context.Background()); n != 0 {
		t.Fatal("removed a device whose records could not be deleted")
	}
	e.dns.fail = nil
	if n, _ := e.srv.Cleanup(context.Background()); n != 1 {
		t.Fatal("not removed on the next run")
	}
}

func TestErrorsAreJSON(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/nope", 404},
		{"GET", "/v1/devices", 405},
		{"GET", "/v1/devices/abcdefghijk2/addresses", 405},
		{"POST", "/v1/devices/abcdefghijk2/other", 404},
		{"POST", "/healthz", 405},
	} {
		r := e.do(c.method, c.path, "", "", nil)
		if r.status != c.status || r.json(t)["error"] == nil {
			t.Errorf("%s %s: %d %s", c.method, c.path, r.status, r.body)
		}
	}
	if r := e.do("GET", "/healthz", "", "", nil); r.status != 200 {
		t.Fatalf("healthz: %d", r.status)
	}
	e.srv.DNS, e.srv.Issuer = nil, nil
	if r := e.do("GET", "/healthz", "", "", nil); r.status != 503 || r.json(t)["error"] == nil {
		t.Fatalf("unconfigured healthz: %d %s", r.status, r.body)
	}
}

func TestReservedLabelsAreNeverIDs(t *testing.T) {
	for _, l := range []string{"cert", "www", "api", "status", "app", "admin", "mail", "_acme-challenge"} {
		if validID(l) {
			t.Fatalf("%q accepted as an id", l)
		}
	}
	for range 1000 {
		id, err := newID()
		if err != nil || !validID(id) {
			t.Fatalf("newID gave %q, %v", id, err)
		}
	}
}
