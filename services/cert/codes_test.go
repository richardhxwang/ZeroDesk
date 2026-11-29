package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/code-vectors.json")

// ---- Derivation, as the device and the page do it ----

const (
	codeSalt       = "zerodesk.cc/v1/code"
	codeIterations = 600000
)

func normalizeCode(s string) string {
	s = strings.ToUpper(s)
	s = strings.NewReplacer("-", "", " ", "", "I", "1", "L", "1", "O", "0").Replace(s)
	return s
}

type derived struct {
	Lookup string
	EncKey []byte
	Proof  string
}

func deriveCode(code string) derived {
	m, err := pbkdf2.Key(sha256.New, normalizeCode(code), []byte(codeSalt), codeIterations, 64)
	if err != nil {
		panic(err)
	}
	return derived{
		Lookup: hex.EncodeToString(m[0:16]),
		EncKey: m[16:48],
		Proof:  base64.RawURLEncoding.EncodeToString(m[48:64]),
	}
}

func sealBlob(key, nonce, plaintext []byte) string {
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return base64.RawURLEncoding.EncodeToString(gcm.Seal(append([]byte{}, nonce...), nonce, plaintext, nil))
}

func openBlob(key []byte, blob string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(blob)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return gcm.Open(nil, raw[:12], raw[12:], nil)
}

// ---- Shared test vectors ----

type codeVector struct {
	Input  string `json:"input"`
	Code   string `json:"code"`
	Lookup string `json:"lookup"`
	EncKey string `json:"enc_key"` // hex
	Proof  string `json:"proof"`
}

type blobVector struct {
	Input     string `json:"input"`
	Nonce     string `json:"nonce"` // hex, 12 bytes
	Plaintext string `json:"plaintext"`
	Blob      string `json:"blob"`
	Target    string `json:"target"` // where the page navigates
}

type vectorFile struct {
	Comment    string       `json:"comment"`
	Salt       string       `json:"salt"`
	Iterations int          `json:"iterations"`
	Length     int          `json:"length"`
	Vectors    []codeVector `json:"vectors"`
	Blob       blobVector   `json:"blob"`
}

const vectorPath = "testdata/code-vectors.json"

func buildVectors() vectorFile {
	f := vectorFile{
		Comment:    "Sign-in code derivation shared by the service tests, the zerodesk.cc page (testdata/browser-check.mjs) and the device. m = PBKDF2-HMAC-SHA256(code, salt, iterations, 64); lookup = hex(m[0:16]); enc_key = m[16:48]; proof = base64url(m[48:64]) without padding. blob = base64url(nonce || AES-256-GCM(enc_key, nonce, plaintext)) without padding.",
		Salt:       codeSalt,
		Iterations: codeIterations,
		Length:     64,
	}
	for _, in := range []string{"7K3M-Q2PX", "7k3m q2px", "0000-0000", "ZZZZ-ZZZZ", "ilo1-LOI0", "7K3M-Q2PX-4ABC-DEFG"} {
		d := deriveCode(in)
		f.Vectors = append(f.Vectors, codeVector{
			Input: in, Code: normalizeCode(in), Lookup: d.Lookup, EncKey: hex.EncodeToString(d.EncKey), Proof: d.Proof,
		})
	}
	d := deriveCode("7K3M-Q2PX")
	nonce, _ := hex.DecodeString("000102030405060708090a0b")
	plain := `{"v":1,"url":"https://192-168-1-23.abcdefghijkl.zerodesk.cc:8686/"}`
	f.Blob = blobVector{
		Input: "7K3M-Q2PX", Nonce: hex.EncodeToString(nonce), Plaintext: plain,
		Blob:   sealBlob(d.EncKey, nonce, []byte(plain)),
		Target: "https://192-168-1-23.abcdefghijkl.zerodesk.cc:8686/q/code#p=" + d.Proof,
	}
	return f
}

func TestCodeVectors(t *testing.T) {
	want := buildVectors()
	if *update {
		b, _ := json.MarshalIndent(want, "", "  ")
		if err := os.WriteFile(vectorPath, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(vectorPath)
	if err != nil {
		t.Fatalf("%v (run go test -run TestCodeVectors -update)", err)
	}
	var got vectorFile
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Salt != codeSalt || got.Iterations != codeIterations || got.Length != 64 {
		t.Fatalf("parameters changed: %+v", got)
	}
	if len(got.Vectors) != len(want.Vectors) {
		t.Fatal("vector count changed")
	}
	for i, v := range got.Vectors {
		if v != want.Vectors[i] {
			t.Fatalf("vector %d:\n file %+v\n code %+v", i, v, want.Vectors[i])
		}
	}
	if got.Vectors[0].Lookup != got.Vectors[1].Lookup {
		t.Fatal("normalisation: case and separators must not matter")
	}
	key, _ := hex.DecodeString(got.Vectors[0].EncKey)
	plain, err := openBlob(key, got.Blob.Blob)
	if err != nil || string(plain) != got.Blob.Plaintext {
		t.Fatalf("blob does not decrypt: %v", err)
	}
	if got.Blob != want.Blob {
		t.Fatal("blob vector changed")
	}
}

// ---- Code relay endpoints ----

func postCode(e *env, ip, lookup, blob string) resp {
	return e.do("POST", "/v1/codes", "", ip, map[string]string{"lookup": lookup, "blob": blob})
}

var testBlob = strings.Repeat("A", 60)

func TestCodeRelay(t *testing.T) {
	e := newEnv(t)
	lookup := strings.Repeat("ab", 16)
	if r := postCode(e, "198.51.100.1", lookup, testBlob); r.status != 201 {
		t.Fatalf("post: %d %s", r.status, r.body)
	}
	r := e.do("GET", "/v1/codes/"+lookup, "", "203.0.113.9", nil)
	if r.status != 200 || r.json(t)["blob"] != testBlob {
		t.Fatalf("get: %d %s", r.status, r.body)
	}
	if r.header.Get("Cache-Control") != "no-store" {
		t.Fatal("code answer is cacheable")
	}
	// Deleted on first read; an unknown lookup looks the same.
	gone := e.do("GET", "/v1/codes/"+lookup, "", "203.0.113.9", nil)
	unknown := e.do("GET", "/v1/codes/"+strings.Repeat("cd", 16), "", "203.0.113.9", nil)
	malformed := e.do("GET", "/v1/codes/xyz", "", "203.0.113.9", nil)
	if gone.status != 404 || unknown.status != 404 || malformed.status != 404 ||
		!bytes.Equal(gone.body, unknown.body) || !bytes.Equal(gone.body, malformed.body) {
		t.Fatalf("after read: %d %s / %d %s / %d %s", gone.status, gone.body, unknown.status, unknown.body, malformed.status, malformed.body)
	}

	// Expires after 10 minutes.
	postCode(e, "198.51.100.1", lookup, testBlob)
	e.clock.Add(10*time.Minute + time.Second)
	if r := e.do("GET", "/v1/codes/"+lookup, "", "", nil); r.status != 404 {
		t.Fatalf("expired code: %d", r.status)
	}
	postCode(e, "198.51.100.1", strings.Repeat("ef", 16), testBlob)
	e.clock.Add(11 * time.Minute)
	e.srv.Cleanup(context.Background())
	if n := e.srv.codes.len(); n != 0 {
		t.Fatalf("expired codes kept in memory: %d", n)
	}

	for name, body := range map[string][2]string{
		"short lookup":    {"abcd", testBlob},
		"upper lookup":    {strings.Repeat("AB", 16), testBlob},
		"blob too long":   {lookup, strings.Repeat("A", 513)},
		"blob not base64": {lookup, strings.Repeat("A", 59) + "="},
		"blob too short":  {lookup, "AAAA"},
	} {
		if r := postCode(e, "198.51.100.1", body[0], body[1]); r.status != 400 {
			t.Errorf("%s: %d", name, r.status)
		}
	}
	if r := postCode(e, "198.51.100.1", lookup, strings.Repeat("A", 512)); r.status != 201 {
		t.Fatalf("512-character blob: %d", r.status)
	}

	// Claim codes: the device chooses a longer ttl, up to 24 h.
	claim := strings.Repeat("12", 16)
	r = e.do("POST", "/v1/codes", "", "198.51.100.1", map[string]any{"lookup": claim, "blob": testBlob, "ttl": 86400})
	if r.status != 201 || r.json(t)["expires_in"] != float64(86400) {
		t.Fatalf("claim code: %d %s", r.status, r.body)
	}
	e.clock.Add(23 * time.Hour)
	if r := e.do("GET", "/v1/codes/"+claim, "", "", nil); r.status != 200 {
		t.Fatalf("claim code after 23 h: %d", r.status)
	}
	e.do("POST", "/v1/codes", "", "198.51.100.1", map[string]any{"lookup": claim, "blob": testBlob, "ttl": 86400})
	e.clock.Add(24*time.Hour + time.Second)
	if r := e.do("GET", "/v1/codes/"+claim, "", "", nil); r.status != 404 {
		t.Fatalf("claim code after 24 h: %d", r.status)
	}
	for _, ttl := range []int{86401, 59, -5} {
		if r := e.do("POST", "/v1/codes", "", "198.51.100.1", map[string]any{"lookup": claim, "blob": testBlob, "ttl": ttl}); r.status != 400 {
			t.Errorf("ttl %d: %d", ttl, r.status)
		}
	}
}

func TestCodeRateLimits(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 20; i++ {
		if r := postCode(e, "198.51.100.7", strings.Repeat("ab", 16), testBlob); r.status != 201 {
			t.Fatalf("post %d: %d", i+1, r.status)
		}
	}
	if r := postCode(e, "198.51.100.7", strings.Repeat("ab", 16), testBlob); r.status != 429 {
		t.Fatalf("21st post: %d", r.status)
	}
	for i := 0; i < codeGetsPerHour; i++ {
		e.do("GET", "/v1/codes/"+strings.Repeat("cd", 16), "", "203.0.113.7", nil)
	}
	if r := e.do("GET", "/v1/codes/"+strings.Repeat("ab", 16), "", "203.0.113.7", nil); r.status != 429 {
		t.Fatalf("get over the limit: %d", r.status)
	}
	// Another address can still read the live code.
	if r := e.do("GET", "/v1/codes/"+strings.Repeat("ab", 16), "", "203.0.113.8", nil); r.status != 200 {
		t.Fatalf("other address: %d", r.status)
	}
}

// syncBuffer collects log output from concurrent handlers.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestLogsHoldNoAddressesOrSecrets(t *testing.T) {
	e := newEnv(t)
	var buf syncBuffer
	e.srv.Log = slog.New(slog.NewTextHandler(&buf, nil))
	id, secret := e.register("198.51.100.77")
	e.putAddresses(id, secret, "198.51.100.77", "192.168.44.55", "fd00::4455")
	e.requestCert(id, secret)
	lookup := strings.Repeat("9f", 16)
	postCode(e, "198.51.100.77", lookup, testBlob)
	e.do("GET", "/v1/codes/"+lookup, "", "198.51.100.77", nil)
	e.dns.fail = errorString("record 192.168.44.55 rejected for fd00::4455")
	e.putAddresses(id, secret, "198.51.100.77", "192.168.44.56")
	e.dns.fail = nil

	logs := buf.String()
	if !strings.Contains(logs, "route=/v1/codes/{lookup}") {
		t.Fatalf("access log missing: %s", logs)
	}
	for _, s := range []string{"198.51.100.77", "192.168.44.5", "fd00::4455", secret, lookup, testBlob, "CERTIFICATE"} {
		if strings.Contains(logs, s) {
			t.Fatalf("log contains %q:\n%s", s, logs)
		}
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

func TestApexPageAndRedirects(t *testing.T) {
	e := newEnv(t)
	e.srv.InstallURL = "https://example.org/releases/latest/download/install.sh"
	r := e.do("GET", "/", "", "", nil)
	if r.status != 200 || !strings.Contains(r.header.Get("Content-Type"), "text/html") {
		t.Fatalf("page: %d %v", r.status, r.header)
	}
	if cc := r.header.Get("Cache-Control"); !strings.Contains(cc, "no-transform") {
		t.Fatalf("page Cache-Control %q lacks no-transform: Cloudflare would inject its beacon", cc)
	}
	csp := r.header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self'", "style-src 'self'", "connect-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q lacks %q", csp, want)
		}
	}
	// The only other source: devices' own HTTPS names, for the check of
	// which address answers before a device is opened.
	devices := "connect-src 'self' https://*." + testDomain + ":*;"
	if !strings.Contains(csp, devices) {
		t.Fatalf("CSP %q lacks %q", csp, devices)
	}
	csp = strings.Replace(csp, devices, "", 1)
	if strings.Contains(csp, "unsafe") || strings.Contains(csp, "http") || strings.Contains(csp, "data:") || strings.Contains(csp, "*") {
		t.Fatalf("CSP too loose: %s", csp)
	}
	// No inline code at all, and nothing from another origin.
	if regexp.MustCompile(`(?s)<script>|<style|\sstyle=|\son[a-z]+=`).Match(r.body) {
		t.Fatal("page has inline script, style or event handlers")
	}
	if regexp.MustCompile(`(?i)<(script|link|img|iframe)[^>]+(src|href)=["']?(https?:)?//`).Match(r.body) {
		t.Fatal("page loads a third-party resource")
	}
	for _, m := range regexp.MustCompile(`(?:src|href)="(/[^"]+)"`).FindAllStringSubmatch(string(r.body), -1) {
		a := e.do("GET", m[1], "", "", nil)
		if a.status != 200 || a.header.Get("Content-Security-Policy") == "" || a.header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("asset %s: %d %v", m[1], a.status, a.header)
		}
	}
	for _, p := range []string{"/add", "/code", "/account", "/link"} {
		if a := e.do("GET", p, "", "", nil); a.status != 200 || !strings.Contains(a.header.Get("Content-Type"), "text/html") {
			t.Fatalf("app route %s: %d", p, a.status)
		}
	}
	for _, p := range []string{"/assets/../server.go", "/assets/nope.js", "/fonts/../../main.go", "/assets/app.go"} {
		if a := e.do("GET", p, "", "", nil); a.status != 404 {
			t.Fatalf("%s: %d", p, a.status)
		}
	}
	if r.header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("no Referrer-Policy")
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", e.http.URL+"/anything", nil)
	req.Host = "www." + testDomain
	res, err := client.Do(req)
	if err != nil || res.StatusCode != 301 || res.Header.Get("Location") != "https://"+testDomain+"/" {
		t.Fatalf("www redirect: %v %v", err, res)
	}
	res, err = client.Get(e.http.URL + "/install")
	if err != nil || res.StatusCode != 302 || res.Header.Get("Location") != e.srv.InstallURL {
		t.Fatalf("install redirect: %v %v", err, res)
	}
	e.srv.InstallURL = ""
	if r := e.do("GET", "/install", "", "", nil); r.status != 404 {
		t.Fatalf("install without URL: %d", r.status)
	}
}

func TestReachability(t *testing.T) {
	e := newEnv(t)
	var probed []netip.AddrPort
	var mu sync.Mutex
	e.srv.Probe = func(_ context.Context, a netip.AddrPort, _ string) bool {
		mu.Lock()
		probed = append(probed, a)
		mu.Unlock()
		return a.Port() == 8686
	}
	id, secret := e.register("198.51.100.1")
	put := func(src string, port int, addrs ...string) addressesResponse {
		r := e.do("PUT", "/v1/devices/"+id+"/addresses", secret, src, map[string]any{"addresses": addrs, "port": port})
		if r.status != 200 {
			t.Fatalf("%d %s", r.status, r.body)
		}
		var ar addressesResponse
		json.Unmarshal(r.body, &ar)
		return ar
	}
	if ar := put("203.0.113.5", 8686, "192.168.1.5"); ar.Reachable != nil {
		t.Fatal("probed a device behind NAT")
	}
	if ar := put("203.0.113.5", 0, "203.0.113.5"); ar.Reachable != nil {
		t.Fatal("probed without a port")
	}
	if ar := put("203.0.113.5", 8686, "203.0.113.5"); ar.Reachable == nil || !*ar.Reachable {
		t.Fatal("reachable not reported")
	}
	if ar := put("203.0.113.5", 9999, "203.0.113.5"); ar.Reachable == nil || *ar.Reachable {
		t.Fatal("unreachable not reported")
	}
	if len(probed) != 2 || probed[0].String() != "203.0.113.5:8686" {
		t.Fatalf("probes: %v", probed)
	}
	if r := e.do("PUT", "/v1/devices/"+id+"/addresses", secret, "", map[string]any{"addresses": []string{}, "port": 70000}); r.status != 400 {
		t.Fatalf("bad port: %d", r.status)
	}
}

func TestProbeTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	ap := netip.MustParseAddrPort(srv.Listener.Addr().String())
	if !probeTLS(context.Background(), ap, "x.example.test") {
		t.Fatal("TLS server not detected")
	}
	// A TLS server that refuses the handshake with an alert (a device
	// without its certificate yet) still answers in TLS.
	refusing := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	refusing.TLS = &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return nil, errors.New("no certificate yet") }}
	refusing.StartTLS()
	defer refusing.Close()
	if !probeTLS(context.Background(), netip.MustParseAddrPort(refusing.Listener.Addr().String()), "x.example.test") {
		t.Fatal("TLS server answering with an alert not detected")
	}
	// A plain HTTP server answers the ClientHello, but not in TLS: a
	// browser could not open the device there.
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer plain.Close()
	if probeTLS(context.Background(), netip.MustParseAddrPort(plain.Listener.Addr().String()), "x.example.test") {
		t.Fatal("plain HTTP server reported as TLS-reachable")
	}
	// A server that writes plain text at once, without reading.
	text, _ := net.Listen("tcp", "127.0.0.1:0")
	defer text.Close()
	go func() {
		for {
			c, err := text.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("SSH-2.0-OpenSSH_9.6\r\n"))
			c.Close()
		}
	}()
	if probeTLS(context.Background(), netip.MustParseAddrPort(text.Addr().String()), "x.example.test") {
		t.Fatal("plain-text banner reported as TLS-reachable")
	}
	// A closed port is not reachable.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := netip.MustParseAddrPort(l.Addr().String())
	l.Close()
	if probeTLS(context.Background(), closed, "x.example.test") {
		t.Fatal("closed port reported reachable")
	}
	// A port that accepts but never answers times out as unreachable.
	silent, _ := net.Listen("tcp", "127.0.0.1:0")
	defer silent.Close()
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	start := time.Now()
	if probeTLS(context.Background(), netip.MustParseAddrPort(silent.Addr().String()), "x") {
		t.Fatal("silent port reported reachable")
	}
	if d := time.Since(start); d > probeTimeout+time.Second {
		t.Fatalf("probe took %v", d)
	}
}
