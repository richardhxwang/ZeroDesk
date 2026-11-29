package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- the shared code vectors (services/cert/testdata/code-vectors.json) ----

type codeVectors struct {
	Salt       string `json:"salt"`
	Iterations int    `json:"iterations"`
	Length     int    `json:"length"`
	Vectors    []struct {
		Input, Code, Lookup, EncKey, Proof string
	} `json:"vectors"`
	Blob struct {
		Input, Nonce, Plaintext, Blob, Target string
	} `json:"blob"`
}

func loadCodeVectors(t *testing.T) codeVectors {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "services", "cert", "testdata", "code-vectors.json"))
	if err != nil {
		t.Fatalf("shared test vectors: %v", err)
	}
	var v codeVectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	// the JSON uses enc_key; map it by hand
	var raw struct {
		Vectors []map[string]string `json:"vectors"`
	}
	_ = json.Unmarshal(b, &raw)
	for i := range v.Vectors {
		v.Vectors[i].EncKey = raw.Vectors[i]["enc_key"]
	}
	return v
}

func TestCodeDerivationMatchesSharedVectors(t *testing.T) {
	v := loadCodeVectors(t)
	if v.Salt != codeSalt || v.Iterations != codeIterations || v.Length != codeKeyLen {
		t.Fatalf("parameters differ: %+v", v)
	}
	if len(v.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, c := range v.Vectors {
		code, ok := normalizeCode(c.Input)
		if !ok || code != c.Code {
			t.Fatalf("normalize %q = %q %v, want %q", c.Input, code, ok, c.Code)
		}
		k := deriveCode(code)
		if k.Lookup != c.Lookup || hex.EncodeToString(k.EncKey) != c.EncKey || k.Proof != c.Proof {
			t.Fatalf("%s: got %s %x %s", c.Input, k.Lookup, k.EncKey, k.Proof)
		}
	}
	code, _ := normalizeCode(v.Blob.Input)
	k := deriveCode(code)
	nonce, _ := hex.DecodeString(v.Blob.Nonce)
	var msg struct{ URL string }
	_ = json.Unmarshal([]byte(v.Blob.Plaintext), &msg)
	blob, err := sealBlob(k.EncKey, msg.URL, nonce)
	if err != nil || blob != v.Blob.Blob {
		t.Fatalf("blob %q %v, want %q", blob, err, v.Blob.Blob)
	}
	if u, err := openBlob(k.EncKey, blob); err != nil || u+"q/code#p="+k.Proof != v.Blob.Target {
		t.Fatalf("open: %q %v", u, err)
	}
}

func TestNormalizeAndFormatCode(t *testing.T) {
	for in, want := range map[string]string{"7k3m-q2px": "7K3MQ2PX", " 7K3M Q2PX ": "7K3MQ2PX", "ILO0-0000": "11000000"} {
		if got, ok := normalizeCode(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "7K3M-Q2P", "7K3M-Q2PU", "7K3M-Q2PX-1", "!!!!-!!!!"} {
		if _, ok := normalizeCode(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	c := randomCodeChars(claimLength)
	if n, ok := normalizeCode(formatCode(c)); !ok || n != c || formatCode(c)[4] != '-' {
		t.Fatalf("%q / %q", c, formatCode(c))
	}
}

// ---- one port, both protocols ----

func selfSigned(t *testing.T, names ...string) tls.Certificate {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: names[0]}, DNSNames: names, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
}

func TestSniffListenerServesHTTPAndHTTPS(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cert := selfSigned(t, "x.abcdefghijkl.zerodesk.cc")
	var cur sync.Mutex
	certPtr := &cert
	cfg := &tls.Config{NextProtos: []string{"http/1.1"}, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		cur.Lock()
		defer cur.Unlock()
		return certPtr, nil
	}}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, requestScheme(r))
	})}
	sl := newSniffListener(ln, cfg)
	go srv.Serve(sl)
	defer srv.Close()
	addr := ln.Addr().String()

	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "http" {
		t.Fatalf("plain: %q", b)
	}

	pool := x509.NewCertPool()
	pool.AddCert(cert.Leaf)
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "x.abcdefghijkl.zerodesk.cc"}}}
	resp, err = hc.Get("https://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "https" || resp.TLS == nil {
		t.Fatalf("tls: %q %+v", b, resp.TLS)
	}
	// WebSockets need HTTP/1.1: h2 is never negotiated
	m := &httpsManager{}
	m.cert.Store(&cert)
	h2, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2", "http/1.1"}})
	if err != nil {
		t.Fatal(err)
	}
	if p := h2.ConnectionState().NegotiatedProtocol; p != "http/1.1" {
		t.Fatalf("negotiated %q", p)
	}
	h2.Close()
	if mc := m.tlsConfig(); len(mc.NextProtos) != 1 || mc.NextProtos[0] != "http/1.1" || mc.MinVersion != tls.VersionTLS12 {
		t.Fatalf("manager TLS config %+v", mc)
	}

	// a renewed certificate is served without restarting the listener
	next := selfSigned(t, "y.abcdefghijkl.zerodesk.cc")
	cur.Lock()
	certPtr = &next
	cur.Unlock()
	c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.ConnectionState().PeerCertificates[0].DNSNames[0]; got != "y.abcdefghijkl.zerodesk.cc" {
		t.Fatalf("served %s after the renewal", got)
	}
	c.Close()

	// a client that sends nothing does not hold up the others
	idle, _ := net.Dial("tcp", addr)
	defer idle.Close()
	done := make(chan error, 1)
	go func() {
		r, err := http.Get("http://" + addr + "/")
		if err == nil {
			r.Body.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("an idle connection blocked the listener")
	}
}

// ---- names and the Host guard ----

func TestOwnHTTPSNames(t *testing.T) {
	id, d := "abcdefghijkl", "zerodesk.cc"
	for _, h := range []string{"abcdefghijkl.zerodesk.cc", "192-168-1-23.abcdefghijkl.zerodesk.cc", "2001-db8--1.abcdefghijkl.zerodesk.cc.", "X.ABCDEFGHIJKL.ZERODESK.CC"} {
		if !ownHTTPSName(h, id, d) {
			t.Errorf("%s refused", h)
		}
	}
	for _, h := range []string{"zerodesk.cc", "mnopqrstuvwx.zerodesk.cc", "a.b.abcdefghijkl.zerodesk.cc", "-x.abcdefghijkl.zerodesk.cc", "abcdefghijkl.zerodesk.cc.evil.com", "xabcdefghijkl.zerodesk.cc", "abcdefghijkl.zerodesk.ccx", ".abcdefghijkl.zerodesk.cc"} {
		if ownHTTPSName(h, id, d) {
			t.Errorf("%s accepted", h)
		}
	}
	if ownHTTPSName("abcdefghijkl.zerodesk.cc", "", d) || ownHTTPSName("abcdefghijkl.zerodesk.cc", id, "") {
		t.Fatal("accepted without an id or domain")
	}

	hp := &hostPolicy{name: "box"}
	httpsNames.set(id, d)
	defer httpsNames.set("", "")
	if !hp.allowed("192-168-1-23.abcdefghijkl.zerodesk.cc") || hp.allowed("192-168-1-23.mnopqrstuvwx.zerodesk.cc") {
		t.Fatal("guard does not follow the device's own id")
	}
	httpsNames.set("", "")
	if hp.allowed("192-168-1-23.abcdefghijkl.zerodesk.cc") {
		t.Fatal("guard accepts the names with the secure address off")
	}
}

func TestReportAddrs(t *testing.T) {
	ip := net.ParseIP
	got := reportAddrs([]ifaceIP{
		{"eth0", ip("2001:db8::5")}, // documentation range: global by bits, reported
		{"eth0", ip("fe80::1")},
		{"eth0", ip("fd00::5")},
		{"tailscale0", ip("100.101.102.103")},
		{"eth0", ip("203.0.113.9")},
		{"docker0", ip("172.17.0.1")},
		{"wlan0", ip("192.168.1.23")},
		{"wlan0", ip("169.254.3.4")},
		{"eth0", ip("2001:db8::")}, // label would end with '-'
		{"wlan0", ip("192.168.1.23")},
	})
	want := []string{"192.168.1.23", "100.101.102.103", "203.0.113.9", "2001:db8::5"}
	if strings.Join(addrStrings(got), ",") != strings.Join(want, ",") {
		t.Fatalf("got %v", got)
	}
	var many []ifaceIP
	for i := 1; i <= 12; i++ {
		many = append(many, ifaceIP{"eth0", net.IPv4(10, 0, 0, byte(i))})
	}
	if n := len(reportAddrs(many)); n != maxReportedAddrs {
		t.Fatalf("%d addresses", n)
	}
	if addrLabel(netip.MustParseAddr("2001:db8::1")) != "2001-db8--1" {
		t.Fatal(addrLabel(netip.MustParseAddr("2001:db8::1")))
	}
	if a, ok := labelAddr("2001-db8--1"); !ok || a.String() != "2001:db8::1" {
		t.Fatal(a, ok)
	}
}

// ---- the one-direction rule ----

func TestOneDirectionRule(t *testing.T) {
	home := []netip.Prefix{netip.MustParsePrefix("192.168.1.10/24")}
	vps := []netip.Prefix{netip.MustParsePrefix("203.0.113.9/24")}
	both := append([]netip.Prefix{netip.MustParsePrefix("100.64.1.2/32")}, home...)
	cases := []struct {
		local []netip.Prefix
		addr  string
		want  bool
	}{
		{home, "203.0.113.50", true},     // home → VPS: public
		{vps, "192.168.1.23", false},     // VPS → home: not without a relay
		{home, "192.168.1.23", true},     // same LAN
		{home, "192.168.2.23", false},    // another private network
		{home, "100.101.102.103", false}, // tailnet, but this device is not on it
		{both, "100.101.102.103", true},  // both on the tailnet
		{home, "2001:db8::5", true},      // global IPv6
	}
	for _, c := range cases {
		if got := reachableFrom([]netip.Addr{netip.MustParseAddr(c.addr)}, c.local); got != c.want {
			t.Errorf("%v → %s: %v", c.local, c.addr, got)
		}
	}
	ctx := context.Background()
	if !peerReachable(ctx, "https://abcdefghijkl.zerodesk.cc:8686/", vps) {
		t.Fatal("the apex is public")
	}
	if peerReachable(ctx, "https://192-168-1-23.abcdefghijkl.zerodesk.cc:8686/", vps) {
		t.Fatal("VPS reaches a home LAN name")
	}
	if !peerReachable(ctx, "https://192-168-1-23.abcdefghijkl.zerodesk.cc:8686/", home) {
		t.Fatal("same LAN refused (decoded without DNS)")
	}
}

// ---- fragments ----

func TestConnectFragment(t *testing.T) {
	f := connectFragment{V: 1, Token: "tok", Return: "https://zerodesk.cc/", Peers: []vaultEntry{{ID: "mnopqrstuvwx", Name: "vps", URL: "https://mnopqrstuvwx.zerodesk.cc:8686/", Token: "t2", Public: true}}}
	enc := encodeFragment(f)
	for _, in := range []string{enc, "c=" + enc, "#c=" + enc} {
		got, err := parseConnectFragment(in)
		if err != nil || got.Token != "tok" || len(got.Peers) != 1 || got.Peers[0].URL != f.Peers[0].URL {
			t.Fatalf("%q: %+v %v", in, got, err)
		}
	}
	bad := []connectFragment{
		{V: 2, Token: "tok"},
		{V: 1},
		{V: 1, Token: "tok", Peers: []vaultEntry{{URL: "javascript:alert(1)", Token: "x"}}},
		{V: 1, Token: "tok", Peers: []vaultEntry{{URL: "https://a/"}}},
	}
	for _, b := range bad {
		if _, err := parseConnectFragment(encodeFragment(b)); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
	if _, err := parseConnectFragment("%%%"); err == nil {
		t.Fatal("garbage accepted")
	}

	if got := safeReturn("https://zerodesk.cc/devices#x", "https://zerodesk.cc/"); got != "https://zerodesk.cc/devices" {
		t.Fatal(got)
	}
	for _, r := range []string{"https://evil.example/", "http://zerodesk.cc/", "https://user@zerodesk.cc/", "https://zerodesk.cc.evil.example/"} {
		if safeReturn(r, "https://zerodesk.cc/") != "" {
			t.Errorf("%s allowed", r)
		}
	}

	u := addToDevicesURL("https://zerodesk.cc/", vaultEntry{ID: "abcdefghijkl", Name: "box", URL: "https://x/", Token: "tk"}, "")
	frag, ok := strings.CutPrefix(u, "https://zerodesk.cc/#add=")
	if !ok || strings.ContainsAny(u, "?") {
		t.Fatalf("url %s", u)
	}
	raw, _ := b64url.DecodeString(frag)
	var e vaultEntry
	if json.Unmarshal(raw, &e) != nil || e.V != 1 || e.Token != "tk" || e.ID != "abcdefghijkl" {
		t.Fatalf("%s", raw)
	}
}

// ---- hand-off ----

func TestHandoffKeyWorksOnceForItsSession(t *testing.T) {
	s := newTestServer(t)
	_, rec, _ := s.sessions.create(nil, "token")
	now := time.Now()
	const target = "192-168-1-23.abcdefghijkl.zerodesk.cc:8686"
	k := s.handoffs.mint(rec.ID, "https", target, now)
	if _, ok := s.handoffs.take("nope", now); ok {
		t.Fatal("unknown key accepted")
	}
	if hk, ok := s.handoffs.take(k, now); !ok || hk.parent != rec.ID {
		t.Fatal("key refused")
	}
	if _, ok := s.handoffs.take(k, now); ok {
		t.Fatal("key used twice")
	}
	old := s.handoffs.mint(rec.ID, "https", target, now)
	if _, ok := s.handoffs.take(old, now.Add(handoffLifetime)); ok {
		t.Fatal("expired key accepted")
	}

	// through /q/<key> on the secure address: signs in once, and not after
	// the parent signed out
	req := func(host string, secure bool) *http.Request {
		r := httptest.NewRequest("GET", "https://"+host+"/q/x", nil)
		r.Host = host
		if secure {
			r.TLS = &tls.ConnectionState{}
		} else {
			r.TLS = nil
		}
		return r
	}
	k = s.handoffs.mint(rec.ID, "https", target, time.Now())
	w := httptest.NewRecorder()
	if !s.signInWithHandoff(w, req(target, true), k) || !strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
		t.Fatal("hand-off did not sign in")
	}
	if s.signInWithHandoff(httptest.NewRecorder(), req(target, true), k) {
		t.Fatal("hand-off key worked twice")
	}
	k = s.handoffs.mint(rec.ID, "https", target, time.Now())
	s.sessions.revoke(rec.ID)
	if s.signInWithHandoff(httptest.NewRecorder(), req(target, true), k) {
		t.Fatal("hand-off worked after its session signed out")
	}
}

// The key is for the HTTPS address it was made for: not over plain HTTP,
// not on another name of this device.
func TestHandoffKeyOnlyOnItsSecureAddress(t *testing.T) {
	s := newTestServer(t)
	_, rec, _ := s.sessions.create(nil, "token")
	const target = "192-168-1-23.abcdefghijkl.zerodesk.cc:8686"
	try := func(host string, secure bool) bool {
		k := s.handoffs.mint(rec.ID, "https", target, time.Now())
		r := httptest.NewRequest("GET", "/q/"+k, nil)
		r.Host = host
		if secure {
			r.TLS = &tls.ConnectionState{}
		}
		w := httptest.NewRecorder()
		ok := s.signInWithHandoff(w, r, k)
		if !ok && strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
			t.Fatalf("refused but set a cookie on %s", host)
		}
		return ok
	}
	if try(target, false) {
		t.Fatal("hand-off accepted over plain HTTP")
	}
	if try("192.168.1.23:8686", true) {
		t.Fatal("hand-off accepted on another name")
	}
	if try("192-168-1-23.abcdefghijkl.zerodesk.cc:9999", true) {
		t.Fatal("hand-off accepted on another port")
	}
	if !try("192-168-1-23.ABCDEFGHIJKL.zerodesk.cc:8686", true) {
		t.Fatal("hand-off refused on its own address (any case)")
	}
	if len(s.sessions.list()) != 2 {
		t.Fatalf("sessions after the hand-off: %d", len(s.sessions.list()))
	}
	// the new session is signed out with the HTTP one
	if ok, err := s.sessions.revoke(rec.ID); !ok || err != nil {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	if n := len(s.sessions.list()); n != 0 {
		t.Fatalf("the HTTPS session outlived the HTTP one it came from: %d left", n)
	}
}

// createHandoff checks the prior session in the same step as the creation.
func TestCreateHandoffNeedsThePriorSession(t *testing.T) {
	s := newTestServer(t)
	_, rec, _ := s.sessions.create(nil, "token")
	s.sessions.revoke(rec.ID)
	if _, _, err := s.sessions.createHandoff(nil, rec.ID); !errors.Is(err, errNoParent) {
		t.Fatalf("created after a signed-out session: %v", err)
	}
	if _, _, err := s.sessions.createHandoff(nil, ""); err == nil {
		t.Fatal("created without a prior session")
	}
}

// A hand-off session ends when the session it came from is signed out
// (directly or with its own parent), not when that one lapses unused; the
// browser's own sign-out ends both origins; Sign Out All from the moved
// browser keeps it.
func TestHandoffSessionEndsWithItsOrigin(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("HOME", t.TempDir()) // Sign Out All replaces the access token there
	os.MkdirAll(configDir(), 0o700)
	now := time.Now()
	s.sessions.now = func() time.Time { return now }
	alive := func(tok string) bool { _, ok, _ := s.sessions.lookup(tok); return ok }

	// signed out in Settings: the HTTPS session goes with the HTTP one,
	// and so does a move back to HTTP made from the HTTPS one
	_, plain, _ := s.sessions.create(nil, "pair")
	secTok, sec, err := s.sessions.createHandoff(nil, plain.ID)
	if err != nil || sec.ParentID != plain.ID || sec.Method != handoffMethod {
		t.Fatalf("hand-off: %v %+v", err, sec)
	}
	backTok, _, err := s.sessions.createHandoff(nil, sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.sessions.revoke(plain.ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if alive(secTok) || alive(backTok) {
		t.Fatal("a hand-off outlived the session it came from")
	}

	// the parent lapses unused (the browser moved on): the hand-off lives on
	_, plain, _ = s.sessions.create(nil, "pair")
	now = now.Add(sessionTTL / 2)
	secTok, _, _ = s.sessions.createHandoff(nil, plain.ID)
	now = now.Add(sessionTTL/2 + time.Minute) // plain expired; the hand-off is in use
	if !alive(secTok) {
		t.Fatal("hand-off not alive before the sweep")
	}
	s.sessions.sweepExpired()
	if !alive(secTok) {
		t.Fatal("the hand-off lapsed with the unused session it came from")
	}
	// a Zagent session still ends with its parent however that ends: made
	// later, it is still valid when its parent expires, and the sweep
	// removes it with the parent
	_, zp, _ := s.sessions.create(nil, "pair")
	now = now.Add(sessionTTL / 2)
	zTok, zc, _ := s.sessions.createWith(nil, "zagent", zp.ID)
	now = now.Add(sessionTTL/2 + time.Minute) // zp expired, zc not
	if s.sessions.has(zp.ID) || !s.sessions.has(zc.ID) {
		t.Fatal("the Zagent session should still be valid when its parent expires")
	}
	s.sessions.sweepExpired()
	if alive(zTok) || s.sessions.has(zc.ID) {
		t.Fatal("Zagent session outlived its expired parent")
	}

	// the browser signs itself out at the secure address: its plain
	// session (the same browser) is signed out too
	plainTok, plain, _ := s.sessions.create(nil, "pair")
	secTok, sec, _ = s.sessions.createHandoff(nil, plain.ID)
	_, other, _ := s.sessions.create(nil, "pair")
	if err := s.sessions.revokeToken(secTok); err != nil {
		t.Fatal(err)
	}
	if alive(secTok) || alive(plainTok) {
		t.Fatal("sign-out at the secure address left the plain session signed in")
	}
	if !s.sessions.has(other.ID) {
		t.Fatal("sign-out ended another browser")
	}

	// Sign Out All from the moved browser keeps it (and its own hand-offs)
	_, plain, _ = s.sessions.create(nil, "pair")
	secTok, sec, _ = s.sessions.createHandoff(nil, plain.ID)
	zTok, _, _ = s.sessions.createWith(nil, "zagent", sec.ID)
	r := httptest.NewRequest("POST", "/api/sessions/reset", nil)
	r = r.WithContext(withSession(r.Context(), sec))
	w := httptest.NewRecorder()
	s.handleSessionsReset(w, r)
	if w.Code != 200 {
		t.Fatalf("reset: %d %s", w.Code, w.Body.String())
	}
	if !alive(secTok) || !alive(zTok) {
		t.Fatal("Sign Out All signed out the browser that asked")
	}
	if s.sessions.has(plain.ID) || s.sessions.has(other.ID) || len(s.sessions.list()) != 2 {
		t.Fatalf("Sign Out All left others: %+v", s.sessions.list())
	}
}

// The /q/ path of a hand-off key signs the new session in tied to the old.
func TestHandoffSignInIsTiedToItsOrigin(t *testing.T) {
	s := newTestServer(t)
	_, rec, _ := s.sessions.create(nil, "token")
	const target = "192-168-1-23.abcdefghijkl.zerodesk.cc:8686"
	k := s.handoffs.mint(rec.ID, "https", target, time.Now())
	r := httptest.NewRequest("GET", "/q/"+k, nil)
	r.Host = target
	r.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	if !s.signInWithHandoff(w, r, k) {
		t.Fatal("hand-off refused")
	}
	var tok string
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			tok = c.Value
		}
	}
	got, ok, _ := s.sessions.lookup(tok)
	if !ok || got.ParentID != rec.ID {
		t.Fatalf("hand-off session not tied to its origin: %+v", got)
	}
}

// ---- code sign-in ----

func newHTTPSTestServer(t *testing.T) *server {
	s := newTestServer(t)
	s.https = newHTTPSManager(t.TempDir())
	s.codeLimit = newAttemptLimiter(3, time.Minute)
	return s
}

func codeSignin(s *server, proof, ip string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/code-signin", strings.NewReader(`{"proof":"`+proof+`"}`))
	r.RemoteAddr = ip + ":1234"
	s.handleCodeSignin(w, r)
	return w
}

func TestCodeSigninOnceAndRateLimited(t *testing.T) {
	s := newHTTPSTestServer(t)
	dir := s.https.dir
	now := time.Now()
	if err := addCode(dir, liveCode{Code: "7K3MQ2PX", Proof: "HlEffHsYxa0bruJSAC0XoQ", Expires: now.Add(codeLifetime), Source: "cli"}, now); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(codesPath(dir)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("codes.json mode %v", fi.Mode().Perm())
	}
	if w := codeSignin(s, "wrong", "192.0.2.1"); w.Code != 401 {
		t.Fatalf("wrong proof: %d", w.Code)
	}
	w := codeSignin(s, "HlEffHsYxa0bruJSAC0XoQ", "192.0.2.2")
	if w.Code != 200 || !strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
		t.Fatalf("right proof: %d %s", w.Code, w.Body)
	}
	if len(s.sessions.list()) != 1 || s.sessions.list()[0].Method != "code" {
		t.Fatalf("sessions %+v", s.sessions.list())
	}
	if w := codeSignin(s, "HlEffHsYxa0bruJSAC0XoQ", "192.0.2.3"); w.Code != 401 {
		t.Fatalf("proof worked twice: %d", w.Code)
	}
	// an expired code does not sign in
	_ = addCode(dir, liveCode{Code: "ZZZZZZZZ", Proof: "MJHFESVs_ROEHU83Mnf9UQ", Expires: now.Add(-time.Second), Source: "cli"}, now.Add(-time.Minute))
	if w := codeSignin(s, "MJHFESVs_ROEHU83Mnf9UQ", "192.0.2.4"); w.Code != 401 {
		t.Fatalf("expired code: %d", w.Code)
	}
	// rate limit per address (3 in this test), counted for good and bad tries
	for i := 0; i < 2; i++ {
		codeSignin(s, "bad", "192.0.2.9")
	}
	if w := codeSignin(s, "bad", "192.0.2.9"); w.Code != 401 {
		t.Fatalf("third try: %d", w.Code)
	}
	if w := codeSignin(s, "bad", "192.0.2.9"); w.Code != 429 {
		t.Fatalf("fourth try not limited: %d", w.Code)
	}
}

func TestClaimWorksOnceAndExpires(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if err := writeClaim(dir, "short", now); err == nil {
		t.Fatal("8-character claim accepted")
	}
	claim := "7K3M-Q2PX-7K3M-Q2PX"
	if err := writeClaim(dir, claim, now); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(claimPath(dir)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("claim.json mode %v", fi.Mode().Perm())
	}
	c := &claimState{dir: dir}
	keys, ok := c.derived(now)
	if !ok || keys.Proof != deriveCode("7K3MQ2PX7K3MQ2PX").Proof {
		t.Fatal("claim not derived like a code")
	}
	if kind, ok := takeProof(dir, keys.Proof, now, c); !ok || kind != "claim" {
		t.Fatal("claim proof refused")
	}
	if _, ok := takeProof(dir, keys.Proof, now, c); ok {
		t.Fatal("claim used twice")
	}
	if _, err := os.Stat(claimPath(dir)); !os.IsNotExist(err) {
		t.Fatal("used claim still on disk")
	}
	_ = writeClaim(dir, claim, now)
	c2 := &claimState{dir: dir}
	if _, ok := c2.derived(now.Add(claimLifetime)); ok {
		t.Fatal("claim posted after 24 h")
	}
	if _, err := os.Stat(claimPath(dir)); !os.IsNotExist(err) {
		t.Fatal("expired claim not deleted")
	}
}

// ---- the manager: modes, renewal ----

type fakeCA struct {
	key  *ecdsa.PrivateKey
	cert *x509.Certificate
	life time.Duration
	now  func() time.Time
}

func newFakeCA(t *testing.T, now func() time.Time) *fakeCA {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now().Add(-time.Hour), NotAfter: now().Add(10 * 365 * 24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return &fakeCA{key: key, cert: c, life: 90 * 24 * time.Hour, now: now}
}

func (ca *fakeCA) sign(csrPEM string) ([]byte, time.Time, error) {
	b, _ := pem.Decode([]byte(csrPEM))
	csr, err := x509.ParseCertificateRequest(b.Bytes)
	if err != nil {
		return nil, time.Time{}, err
	}
	na := ca.now().Add(ca.life)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(ca.now().UnixNano()), DNSNames: csr.DNSNames, NotBefore: ca.now().Add(-time.Minute), NotAfter: na}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, csr.PublicKey, ca.key)
	if err != nil {
		return nil, time.Time{}, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), na, nil
}

type fakeService struct {
	mu        sync.Mutex
	ca        *fakeCA
	id        string
	registers int
	puts      int
	certs     int
	deletes   int
	codes     int
	lastPort  int
	certErr   error
	deleteErr error
	reachable *bool
	public    bool                  // answer with the apex name, as for a device holding a public address
	probe     func(puts int) *bool  // the reachability answer to the n-th report, when set
	seen      string                // the source address the service says it saw
	seenAt    func(puts int) string // the source address of the n-th report, when set
	ports     []int                 // the port of every report, in order
	onDelete  func()                // runs at every Delete
}

func (f *fakeService) Register(context.Context) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registers++
	f.id = newLocalHTTPSID()
	return f.id, strings.Repeat("ab", 32), nil
}

func (f *fakeService) PutAddresses(_ context.Context, id, _ string, addrs []string, port int) (addressReply, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	f.lastPort = port
	f.ports = append(f.ports, port)
	names := map[string]string{}
	for _, a := range addrs {
		names[a] = addrLabel(netip.MustParseAddr(a)) + "." + id + ".zerodesk.test"
	}
	ans := addressReply{Names: names, Reachable: f.reachable, Seen: f.seen}
	if f.seenAt != nil {
		ans.Seen = f.seenAt(f.puts)
	}
	if f.public {
		ans.Public = id + ".zerodesk.test"
	}
	if f.probe != nil {
		ans.Reachable = f.probe(f.puts)
	}
	return ans, nil
}

func (f *fakeService) Certificate(_ context.Context, _, _, csr string) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.certs++
	if f.certErr != nil {
		return "", time.Time{}, f.certErr
	}
	b, na, err := f.ca.sign(csr)
	return string(b), na, err
}

func (f *fakeService) Delete(context.Context, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes++
	if f.onDelete != nil {
		f.onDelete()
	}
	return f.deleteErr
}

func (f *fakeService) PostCode(context.Context, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes++
	return nil
}

func newTestManager(t *testing.T, svc *fakeService, clock *time.Time) *httpsManager {
	m := newHTTPSManager(t.TempDir())
	m.now = func() time.Time { return *clock }
	m.addrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.23")} }
	m.port = func() int { return 8686 }
	m.mapped = func() (netip.Addr, int) { return netip.Addr{}, 0 }
	m.newService = func(string) certService { return svc }
	t.Cleanup(func() { httpsNames.set("", "") })
	return m
}

func TestManagerRegistersReportsAndRenewsAt30Days(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	ctx := context.Background()

	m.step(ctx)
	if svc.registers != 1 || svc.puts != 1 || svc.certs != 1 || svc.lastPort != 8686 {
		t.Fatalf("first step: %+v", svc)
	}
	st := m.status()
	host := "192-168-1-23." + svc.id + ".zerodesk.test"
	if !st.Ready || st.Host != host || st.URL != "https://"+host+":8686/" || st.Domain != "zerodesk.test" {
		t.Fatalf("status %+v", st)
	}
	if c, err := m.getCertificate(nil); err != nil || c.Leaf.VerifyHostname(host) != nil {
		t.Fatalf("not serving the certificate: %v", err)
	}
	if !httpsNames.allows(host) {
		t.Fatal("guard does not know the new name")
	}
	for _, f := range []string{"device.json", "key.pem", "cert.pem", "state.json"} {
		fi, err := os.Stat(filepath.Join(m.dir, f))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v", f, fi, err)
		}
	}
	if fi, _ := os.Stat(m.dir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", fi.Mode().Perm())
	}
	key1, _ := os.ReadFile(filepath.Join(m.dir, "key.pem"))

	// nothing new: no report, no certificate
	clock = clock.Add(time.Hour)
	m.step(ctx)
	if svc.puts != 1 || svc.certs != 1 {
		t.Fatalf("idle step contacted the service: %+v", svc)
	}
	// 6 h later: reported again
	clock = clock.Add(reportEvery)
	m.step(ctx)
	if svc.puts != 2 || svc.certs != 1 {
		t.Fatalf("6 h: %+v", svc)
	}
	// an address change: reported at once
	m.addrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.24")} }
	m.step(ctx)
	if svc.puts != 3 || svc.certs != 1 || m.status().Host != "192-168-1-24."+svc.id+".zerodesk.test" {
		t.Fatalf("address change: %+v %s", svc, m.status().Host)
	}
	// 31 days left: kept; 29 days left: renewed with the same key
	clock = svc.ca.now().Add(90*24*time.Hour - 7*time.Hour - 31*24*time.Hour)
	m.step(ctx)
	if svc.certs != 1 {
		t.Fatalf("renewed with 31 days left: %d", svc.certs)
	}
	clock = clock.Add(2 * 24 * time.Hour)
	m.step(ctx)
	if svc.certs != 2 {
		t.Fatalf("not renewed with 29 days left: %d", svc.certs)
	}
	key2, _ := os.ReadFile(filepath.Join(m.dir, "key.pem"))
	if string(key1) != string(key2) {
		t.Fatal("the key changed on renewal")
	}
	if c, _ := m.getCertificate(nil); c.Leaf.NotAfter.Sub(clock) < 80*24*time.Hour {
		t.Fatal("the renewed certificate is not the one served")
	}
}

func TestManagerHonoursRetryAfter(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{certErr: &apiError{Status: 429, RetryAfter: 2 * time.Hour}}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	m.step(context.Background())
	if svc.certs != 1 {
		t.Fatalf("asked again before retry_after: %d", svc.certs)
	}
	svc.certErr = nil
	clock = clock.Add(2*time.Hour + time.Second)
	m.step(context.Background())
	if svc.certs != 2 || !m.status().Ready {
		t.Fatalf("after retry_after: %d", svc.certs)
	}
}

func TestManagerModeSwitching(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	ctx := context.Background()
	m.step(ctx)
	if !m.status().Ready {
		t.Fatal("not ready")
	}
	// own issuing server: refused without https, then a new registration there
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeServer, Server: "http://cert.example.com"}, ""); err == nil {
		t.Fatal("plain-HTTP server accepted")
	}
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeServer, Server: "https://cert.example.com/"}, ""); err != nil {
		t.Fatal(err)
	}
	if svc.deletes != 1 || m.status().Ready || m.cert.Load() != nil {
		t.Fatalf("switch did not remove the old device: %+v", svc)
	}
	if loadHTTPSSettings(m.dir).Server != "https://cert.example.com" {
		t.Fatal("setting not saved")
	}
	m.step(ctx)
	if svc.registers != 2 || !m.status().Ready {
		t.Fatalf("own server: %+v", svc)
	}
	if m.status().Entry != "https://cert.example.com/" {
		t.Fatalf("entry %q", m.status().Entry)
	}
	// off: removed once, then nothing is contacted and no TLS is served
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	calls := svc.registers + svc.puts + svc.certs + svc.deletes
	if svc.deletes != 2 {
		t.Fatal("off did not remove the device from the service")
	}
	clock = clock.Add(7 * time.Hour)
	m.step(ctx)
	if svc.registers+svc.puts+svc.certs+svc.deletes != calls {
		t.Fatal("off mode contacted the service")
	}
	if _, err := m.getCertificate(nil); err == nil || httpsNames.allows("x."+svc.id+".zerodesk.test") {
		t.Fatal("off mode still serves the certificate or names")
	}
	if st := m.status(); st.State != "off" || st.Ready {
		t.Fatalf("status %+v", st)
	}
	// own domain needs a valid domain and a token, kept 0600 and never shown
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeDomain, Domain: "not a domain"}, "t"); err == nil {
		t.Fatal("bad domain accepted")
	}
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeDomain, Domain: "home.example.com"}, ""); err == nil {
		t.Fatal("no token accepted")
	}
	fd := &fakeDomain{ca: svc.ca}
	m.newDomain = func(domain, token string) (domainService, error) {
		if token != "cf-token" {
			return nil, errors.New("wrong token")
		}
		return fd, nil
	}
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeDomain, Domain: "Home.Example.com."}, "cf-token"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Join(m.dir, "cloudflare-token")); fi.Mode().Perm() != 0o600 {
		t.Fatal("token file mode")
	}
	b, _ := json.Marshal(m.status())
	if strings.Contains(string(b), "cf-token") {
		t.Fatal("status shows the token")
	}
	m.step(ctx)
	st := m.status()
	if !st.Ready || !strings.HasSuffix(st.Host, ".home.example.com") || fd.syncs != 1 || fd.issued != 1 {
		t.Fatalf("own domain: %+v %+v", st, fd)
	}
	if len(fd.last) != 1 || fd.last[0].Content != "192.168.1.23" {
		t.Fatalf("records %+v", fd.last)
	}
	// leaving own domain removes its records
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeZeroDesk}, ""); err != nil {
		t.Fatal(err)
	}
	if fd.last != nil || fd.syncs != 2 {
		t.Fatalf("records left behind: %+v", fd.last)
	}
	if _, err := os.Stat(filepath.Join(m.dir, "cloudflare-token")); !os.IsNotExist(err) {
		t.Fatal("token kept after leaving own domain")
	}
}

type fakeDomain struct {
	ca     *fakeCA
	syncs  int
	issued int
	last   []dnsRecord
}

func (f *fakeDomain) SyncRecords(_ context.Context, _, domain string, want []dnsRecord) (dnsZone, error) {
	f.syncs++
	f.last = want
	return fakeZone(domain), nil
}

func (f *fakeDomain) RemoveRecords(_ context.Context, zone, _, domain string) (dnsZone, int, error) {
	f.syncs++
	n := len(f.last)
	f.last = nil
	return fakeZone(domain), n, nil
}

// fakeZone is the zone a fake domain service keeps domain's records in.
func fakeZone(domain string) dnsZone {
	return dnsZone{ID: fmt.Sprintf("%032x", len(domain)), Name: domain}
}

func (f *fakeDomain) Issue(_ context.Context, csr string) ([]byte, error) {
	f.issued++
	b, _, err := f.ca.sign(csr)
	return b, err
}

func TestDomainRecordsApexOnlyForPublic(t *testing.T) {
	names, pub, _, recs := domainRecords("abcdefghijkl", "home.example.com", []netip.Addr{netip.MustParseAddr("192.168.1.2"), netip.MustParseAddr("203.0.113.9")}, netip.Addr{}, 8686, 0)
	if pub != "abcdefghijkl.home.example.com" || names["192.168.1.2"] != "192-168-1-2.abcdefghijkl.home.example.com" || len(recs) != 3 {
		t.Fatalf("%v %s %v", names, pub, recs)
	}
	_, pub, _, recs = domainRecords("abcdefghijkl", "home.example.com", []netip.Addr{netip.MustParseAddr("192.168.1.2")}, netip.Addr{}, 8686, 0)
	if pub != "" || len(recs) != 1 {
		t.Fatal("apex for a private-only device")
	}
}

func TestNeedCert(t *testing.T) {
	now := time.Now()
	leaf := &x509.Certificate{DNSNames: []string{"abcdefghijkl.zerodesk.cc", "*.abcdefghijkl.zerodesk.cc"}, NotAfter: now.Add(31 * 24 * time.Hour)}
	if needCert(leaf, "abcdefghijkl", "zerodesk.cc", now) {
		t.Fatal("31 days left")
	}
	if !needCert(leaf, "abcdefghijkl", "zerodesk.cc", now.Add(2*24*time.Hour)) {
		t.Fatal("29 days left")
	}
	if !needCert(leaf, "mnopqrstuvwx", "zerodesk.cc", now) {
		t.Fatal("other names")
	}
	if !needCert(nil, "abcdefghijkl", "zerodesk.cc", now) {
		t.Fatal("none")
	}
}

func TestClaimPostedEveryNineMinutesUntilUsed(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	_ = writeClaim(m.dir, "7K3MQ2PX7K3MQ2PX", clock)
	m.step(context.Background())
	if svc.codes != 1 {
		t.Fatalf("claim not posted once ready: %d", svc.codes)
	}
	clock = clock.Add(time.Minute)
	m.step(context.Background())
	clock = clock.Add(claimPostEvery)
	m.step(context.Background())
	if svc.codes != 2 {
		t.Fatalf("claim posts: %d", svc.codes)
	}
	keys, _ := m.claim.derived(clock)
	if _, ok := takeProof(m.dir, keys.Proof, clock, m.claim); !ok {
		t.Fatal("claim proof refused")
	}
	clock = clock.Add(claimPostEvery)
	m.step(context.Background())
	if svc.codes != 2 {
		t.Fatal("used claim still posted")
	}
}

func TestIssueSigninCodeNeedsHTTPS(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	newSvc := func(string) certService { return svc }
	if _, err := issueSigninCode(context.Background(), m.dir, "cli", newSvc); !errors.Is(err, errHTTPSNotReady) {
		t.Fatalf("before HTTPS: %v", err)
	}
	m.step(context.Background())
	lc, err := issueSigninCode(context.Background(), m.dir, "cli", newSvc)
	if err != nil || svc.codes != 1 || len(lc.Code) != codeLength {
		t.Fatalf("%+v %v", lc, err)
	}
	if got, ok := codeFor(m.dir, "cli", time.Now(), time.Minute); !ok || got.Code != lc.Code {
		t.Fatal("code not kept for the sign-in check")
	}
	if p := deriveCode(lc.Code).Proof; p != lc.Proof {
		t.Fatal("stored proof differs from the derivation")
	}
}

func TestSigninCLIFallsBackToAPlainLink(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "zh_CN.UTF-8")
	var out strings.Builder
	if rc := runSigninCode(&out, 0); rc != 3 {
		t.Fatalf("rc %d", rc)
	}
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	sc.Scan()
	if sc.Text() != "HTTPS 尚未就绪。" || !sc.Scan() || !strings.Contains(sc.Text(), "一次性登录链接") {
		t.Fatalf("%s", out.String())
	}
	i := strings.Index(sc.Text(), "http")
	link := sc.Text()[i:]
	key := link[strings.LastIndex(link, "/q/")+3:]
	if !strings.HasPrefix(link, "http://") || !takeLinkKey(httpsDir(), key, time.Now()) {
		t.Fatalf("link %q does not sign in", link)
	}
	if takeLinkKey(httpsDir(), key, time.Now()) {
		t.Fatal("link worked twice")
	}
}

func TestSigninMachineLines(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "C")
	_ = saveHTTPSSettings(httpsDir(), httpsSettings{Mode: httpsModeOff}, "")
	var out strings.Builder
	runSigninCodeMachine(&out, 0, true)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	tail := lines[len(lines)-4:]
	if !strings.HasPrefix(tail[0], "ZERODESK_SIGNIN_URL=http://") || tail[1] != "ZERODESK_CODE=" || tail[2] != "ZERODESK_REACHABLE=unknown" || tail[3] != "ZERODESK_HTTPS=off" {
		t.Fatalf("%q", tail)
	}
	if !strings.HasPrefix(lines[0], "Open this one-time sign-in link") {
		t.Fatalf("off mode prints more than the link: %q", lines[0])
	}
}

func TestSigninLinkCommandAndKeys(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LANG", "en_US.UTF-8")
	var out strings.Builder
	if rc := runSigninLink(&out); rc != 0 || !strings.HasPrefix(out.String(), "Open this one-time sign-in link") {
		t.Fatalf("%d %q", rc, out.String())
	}
	dir := httpsDir()
	now := time.Now()
	k, _ := newLinkKey(dir, now)
	if _, ok := takeProof(dir, k, now, nil); ok {
		t.Fatal("a link key works as a code proof")
	}
	if takeLinkKey(dir, k, now.Add(codeLifetime)) {
		t.Fatal("expired link key accepted")
	}
	// the plain link names a private address first, a public one gets the warning
	priv := []netip.Addr{netip.MustParseAddr("203.0.113.9"), netip.MustParseAddr("192.168.1.5")}
	all := serving{Main: ":8686"}
	if got, public := plainLinkBase(all, priv); got != "http://192.168.1.5:8686/" || public {
		t.Fatal(got)
	}
	pub := []netip.Addr{netip.MustParseAddr("203.0.113.9")}
	if got, public := plainLinkBase(all, pub); got != "http://203.0.113.9:8686/" || !public {
		t.Fatal(got)
	}
}

func TestHTTPSCommandWritesWhatTheServiceFollows(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	wait := cliApplyWait
	cliApplyWait = 200 * time.Millisecond // no service runs in this test
	t.Cleanup(func() { cliApplyWait = wait })
	var out strings.Builder
	if rc := runHTTPSCommand(&out, nil, "server", "", "", "http://cert.example.com"); rc != 2 {
		t.Fatal("plain-HTTP server accepted")
	}
	if rc := runHTTPSCommand(&out, nil, "domain", "home.example.com", "", ""); rc != 2 {
		t.Fatal("own domain without a token accepted")
	}
	if rc := runHTTPSCommand(&out, strings.NewReader("cf-secret\n"), "domain", "home.example.com", "-", ""); rc != 0 {
		t.Fatal("own domain refused")
	}
	if strings.Contains(out.String(), "cf-secret") {
		t.Fatal("token echoed")
	}
	dir := httpsDir()
	if b, _ := os.ReadFile(filepath.Join(dir, "cloudflare-token")); strings.TrimSpace(string(b)) != "cf-secret" {
		t.Fatal("token not stored")
	}
	if fi, _ := os.Stat(filepath.Join(dir, "cloudflare-token")); fi.Mode().Perm() != 0o600 {
		t.Fatal("token mode")
	}
	if set := loadHTTPSSettings(dir); set.Mode != httpsModeDomain || set.Domain != "home.example.com" {
		t.Fatalf("%+v", set)
	}

	// a running service that registered with ZeroDesk follows a change on
	// disk: it removes itself there once and goes on in the new mode
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	if !m.status().Ready {
		t.Fatal("not ready")
	}
	if err := saveHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	m.step(context.Background())
	if svc.deletes != 1 || m.status().State != "off" || m.cert.Load() != nil {
		t.Fatalf("service did not follow the file: %+v %+v", svc, m.status())
	}
	if _, err := os.Stat(filepath.Join(m.dir, "device.json")); !os.IsNotExist(err) {
		t.Fatal("device.json kept in off mode")
	}
}

func TestHTTPSStatusAndPutHandlers(t *testing.T) {
	s := newHTTPSTestServer(t)
	w := httptest.NewRecorder()
	s.handleHTTPSPut(w, httptest.NewRequest("PUT", "/api/https", strings.NewReader(`{"mode":"bogus"}`)))
	if w.Code != 400 {
		t.Fatalf("bogus mode: %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleHTTPSPut(w, httptest.NewRequest("PUT", "/api/https", strings.NewReader(`{"mode":"off"}`)))
	var st httpsStatus
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &st) != nil || st.State != "off" {
		t.Fatalf("off: %d %s", w.Code, w.Body)
	}
	// hand-off needs a ready secure address and a browser session
	w = httptest.NewRecorder()
	s.handleHandoff(w, httptest.NewRequest("POST", "/api/https/handoff", nil))
	if w.Code != 403 {
		t.Fatalf("hand-off without a session: %d", w.Code)
	}
}
