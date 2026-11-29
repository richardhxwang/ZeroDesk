package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeCloudflared: ZD_FAKE_CF_MODE "ok" registers a connection and runs
// until stopped; "badtoken" fails like a revoked token; "crash" exits.
func fakeCloudflared(args []string) int {
	tok := os.Getenv("TUNNEL_TOKEN")
	appendLog(os.Getenv("ZD_FAKE_CF_LOG"), map[string]any{"args": args, "token": tok, "metrics": os.Getenv("TUNNEL_METRICS"), "pid": os.Getpid()})
	switch os.Getenv("ZD_FAKE_CF_MODE") {
	case "badtoken":
		fmt.Fprintln(os.Stderr, `2026-11-29T10:00:00Z ERR Register tunnel error from server side error="Unauthorized: Invalid tunnel secret" connIndex=0`)
		return 1
	case "crash":
		fmt.Fprintln(os.Stderr, "2026-11-29T10:00:00Z ERR failed to dial to edge with quic")
		return 1
	}
	if _, ok := parseCFToken(tok); !ok {
		fmt.Fprintln(os.Stderr, "Provided Tunnel token is not valid.")
		return 1
	}
	fmt.Fprintln(os.Stderr, "2026-11-29T10:00:00Z INF Starting tunnel tunnelID=6ff42ae2-765d-4adf-8112-31c55c1551ef")
	fmt.Fprintln(os.Stderr, "2026-11-29T10:00:01Z INF Registered tunnel connection connIndex=0 connection=abc event=0 ip=198.41.192.7 location=sin01 protocol=quic")
	fmt.Fprintln(os.Stderr, "2026-11-29T10:00:01Z INF Registered tunnel connection connIndex=1 connection=abd event=0 ip=198.41.200.7 location=sin02 protocol=quic")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	select {
	case <-sig:
		appendLog(os.Getenv("ZD_FAKE_CF_LOG"), map[string]any{"args": []string{"stopped"}})
		return 0
	case <-time.After(60 * time.Second):
		return 1
	}
}

func testCFToken(secret string) string {
	b, _ := json.Marshal(map[string]string{"a": "0123456789abcdef0123456789abcdef", "t": "6ff42ae2-765d-4adf-8112-31c55c1551ef", "s": secret})
	return base64.StdEncoding.EncodeToString(b)
}

type cfTestEnv struct {
	s   *server
	mux *http.ServeMux
	cf  *cfTunnel
	log string
}

func newCFTestEnv(t *testing.T, mode string) *cfTestEnv {
	t.Helper()
	installConnFakes(t, "cloudflared")
	dir := t.TempDir()
	e := &cfTestEnv{log: filepath.Join(dir, "cf.log")}
	t.Setenv("ZD_FAKE_CF_LOG", e.log)
	t.Setenv("ZD_FAKE_CF_MODE", mode)
	t.Setenv("TUNNEL_TOKEN", "the-agents-own-should-not-pass")
	t.Setenv("TUNNEL_METRICS", "0.0.0.0:2000") // nor any other cloudflared setting of the agent's
	e.cf = &cfTunnel{dir: filepath.Join(t.TempDir(), "connectors")}
	cfConnMu.Lock()
	prev := cfConn
	cfConn = e.cf
	cfConnMu.Unlock()
	oldB := cfBackoffStart
	cfBackoffStart = 30 * time.Millisecond
	t.Cleanup(func() {
		e.cf.stop()
		cfConnMu.Lock()
		cfConn = prev
		cfConnMu.Unlock()
		cfBackoffStart = oldB
	})
	e.s = gatewayWithPeers(t)
	e.mux = gatewayMux(e.s)
	return e
}

func (e *cfTestEnv) do(t *testing.T, method, path, body string) (*httptest.ResponseRecorder, cfStatusOut) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out cfStatusOut
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func (e *cfTestEnv) waitStatus(t *testing.T, ok func(cfStatusOut) bool) cfStatusOut {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, out := e.do(t, "GET", "/api/connectors/cloudflare-tunnel", "")
		if ok(out) {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("status %+v", out)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type cfLogEntry struct {
	Args    []string `json:"args"`
	Token   string   `json:"token"`
	Metrics string   `json:"metrics"`
}

func cfLog(t *testing.T, path string) []cfLogEntry {
	t.Helper()
	b, _ := os.ReadFile(path)
	var out []cfLogEntry
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var e cfLogEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func TestParseCFToken(t *testing.T) {
	tok := testCFToken("c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0")
	info, ok := parseCFToken(tok)
	if !ok || info.Tunnel != "6ff42ae2-765d-4adf-8112-31c55c1551ef" {
		t.Fatalf("%+v %v", info, ok)
	}
	if _, ok := parseCFToken(strings.TrimRight(tok, "=")); !ok {
		t.Fatal("unpadded token refused")
	}
	for _, bad := range []string{"", "eyJhIjoiMSJ9", "not base64 at all !!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!",
		base64.StdEncoding.EncodeToString([]byte(`{"a":"x","t":"not-a-uuid","s":"y"}`)),
		base64.StdEncoding.EncodeToString([]byte(`{"a":"x","t":"6ff42ae2-765d-4adf-8112-31c55c1551ef"}`))} {
		if _, ok := parseCFToken(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

// The token reaches cloudflared only through TUNNEL_TOKEN, never its command
// line, and never comes back to the browser; the hostname joins the names.
func TestCFTokenHandling(t *testing.T) {
	e := newCFTestEnv(t, "ok")
	secret := "c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0"
	tok := testCFToken(secret)
	rec, out := e.do(t, "PUT", "/api/connectors/cloudflare-tunnel", `{"token":"`+tok+`","hostname":"Desk.Example.com."}`)
	if rec.Code != 200 || !out.Configured || out.Tunnel != "6ff42ae2-765d-4adf-8112-31c55c1551ef" || out.Hostname != "desk.example.com" || out.Service != "http://localhost:8686" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), tok) || strings.Contains(rec.Body.String(), secret) {
		t.Fatal("the token came back to the browser")
	}
	out = e.waitStatus(t, func(o cfStatusOut) bool { return o.Running && o.Connections == 2 })
	if out.Error != "" {
		t.Fatalf("%+v", out)
	}
	if !slices.Contains(e.s.hosts.list(), "desk.example.com") || !e.s.hosts.allowed("desk.example.com") {
		t.Fatalf("names %v", e.s.hosts.list())
	}
	logs := cfLog(t, e.log)
	if len(logs) == 0 || logs[0].Token != tok || logs[0].Metrics != "" {
		t.Fatalf("cloudflared got token %q, metrics %q", logs[0].Token, logs[0].Metrics)
	}
	if !slices.Equal(logs[0].Args, []string{"tunnel", "--no-autoupdate", "run"}) {
		t.Fatalf("args %v", logs[0].Args)
	}
	for _, l := range logs {
		for _, a := range l.Args {
			if strings.Contains(a, secret) || strings.Contains(a, tok) {
				t.Fatalf("token on argv: %v", l.Args)
			}
		}
	}
	st, _ := os.Stat(e.cf.path())
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("config mode %v", st.Mode())
	}

	// another hostname replaces the old one in the names
	rec, out = e.do(t, "PUT", "/api/connectors/cloudflare-tunnel/hostname", `{"hostname":"zd.example.org"}`)
	if rec.Code != 200 || out.Hostname != "zd.example.org" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if names := e.s.hosts.list(); slices.Contains(names, "desk.example.com") || !slices.Contains(names, "zd.example.org") {
		t.Fatalf("names %v", names)
	}
	if rec, _ := e.do(t, "PUT", "/api/connectors/cloudflare-tunnel/hostname", `{"hostname":"http://x/"}`); rec.Code != 400 {
		t.Fatalf("bad hostname: %d", rec.Code)
	}

	// removal stops cloudflared and takes the name out
	rec, out = e.do(t, "DELETE", "/api/connectors/cloudflare-tunnel", "")
	if rec.Code != 200 || out.Configured || out.Running {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if slices.Contains(e.s.hosts.list(), "zd.example.org") {
		t.Fatal("hostname left in the names")
	}
	if _, err := os.Stat(e.cf.path()); !os.IsNotExist(err) {
		t.Fatal("token file left")
	}
	waitUntil(t, "cloudflared to stop", func() bool {
		for _, l := range cfLog(t, e.log) {
			if len(l.Args) == 1 && l.Args[0] == "stopped" {
				return true
			}
		}
		return false
	})
}

func TestCFBadTokenRefused(t *testing.T) {
	e := newCFTestEnv(t, "badtoken")
	if rec, _ := e.do(t, "PUT", "/api/connectors/cloudflare-tunnel", `{"token":"eyJub3QiOiJhIHRva2VuIn0="}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), cfErrBadToken) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.do(t, "PUT", "/api/connectors/cloudflare-tunnel", `{"token":"`+testCFToken("revokedrevokedrevoked")+`"}`)
	e.waitStatus(t, func(o cfStatusOut) bool { return o.Error == cfErrToken })
}

// A cloudflared that keeps exiting is started again, with growing pauses.
func TestCFRestartedWithBackoff(t *testing.T) {
	e := newCFTestEnv(t, "crash")
	e.do(t, "PUT", "/api/connectors/cloudflare-tunnel", `{"token":"`+testCFToken("c2VjcmV0c2VjcmV0c2VjcmV0")+`"}`)
	waitUntil(t, "three runs", func() bool { return len(cfLog(t, e.log)) >= 3 })
	e.cf.mu.Lock()
	restarts, code := e.cf.restarts, e.cf.lastErr
	e.cf.mu.Unlock()
	if restarts < 2 || code != cfErrExited {
		t.Fatalf("restarts %d code %s", restarts, code)
	}
	e.cf.stop()
	n := len(cfLog(t, e.log))
	time.Sleep(200 * time.Millisecond)
	if len(cfLog(t, e.log)) != n {
		t.Fatal("restarted after stop")
	}
}

// The installer's file (only {"token"}) starts the tunnel at agent start.
func TestCFStartsFromInstallerFile(t *testing.T) {
	e := newCFTestEnv(t, "ok")
	_ = os.MkdirAll(e.cf.dir, 0o700)
	_ = os.WriteFile(e.cf.path(), []byte(`{"token":"`+testCFToken("c2VjcmV0c2VjcmV0c2VjcmV0")+`"}`), 0o600)
	e.cf.start(e.s)
	e.waitStatus(t, func(o cfStatusOut) bool { return o.Running && o.Connections == 2 && o.Hostname == "" })
	shutdownConnectors()
	waitUntil(t, "cloudflared to stop", func() bool {
		for _, l := range cfLog(t, e.log) {
			if len(l.Args) == 1 && l.Args[0] == "stopped" {
				return true
			}
		}
		return false
	})
}

func TestCFLineKinds(t *testing.T) {
	for line, want := range map[string]string{
		"INF Registered tunnel connection connIndex=0 connection=x":                              "connected",
		"WRN Unregistered tunnel connection connIndex=0 event=0":                                 "disconnected",
		`ERR Register tunnel error from server side error="Unauthorized: Invalid tunnel secret"`: "token",
		"Provided Tunnel token is not valid.":                                                    "token",
		`ERR Register tunnel error from server side error="Failed to get tunnel" connIndex=0`:    "token",
		"INF Starting metrics server on 127.0.0.1:20241/metrics":                                 "",
	} {
		if got := cfLineKind(line); got != want {
			t.Errorf("%q: %q", line, got)
		}
	}
}

func TestCFStaticAsset(t *testing.T) {
	sum := sha256.Sum256([]byte("binary"))
	rel := fmt.Sprintf(`{"tag_name":"2026.11.0","assets":[
		{"name":"cloudflared-linux-amd64","browser_download_url":"https://github.com/cloudflare/cloudflared/releases/download/2026.11.0/cloudflared-linux-amd64","digest":"sha256:%s"},
		{"name":"cloudflared-linux-arm64","browser_download_url":"https://evil.example/cloudflared-linux-arm64","digest":"sha256:%s"},
		{"name":"cloudflared-linux-arm","browser_download_url":"https://github.com/cloudflare/cloudflared/releases/download/2026.11.0/cloudflared-linux-arm","digest":null}]}`, hex.EncodeToString(sum[:]), hex.EncodeToString(sum[:]))
	dl, got, err := cfStaticAsset([]byte(rel), "amd64")
	if err != nil || got != hex.EncodeToString(sum[:]) || !strings.HasPrefix(dl, cfReleasePrefix) {
		t.Fatalf("%s %s %v", dl, got, err)
	}
	if _, _, err := cfStaticAsset([]byte(rel), "arm64"); err == nil {
		t.Fatal("accepted a download from elsewhere")
	}
	if _, _, err := cfStaticAsset([]byte(rel), "arm"); err == nil {
		t.Fatal("accepted an asset without a checksum")
	}
	if _, _, err := cfStaticAsset([]byte(rel), "386"); err == nil {
		t.Fatal("found a missing asset")
	}
}

// ---- the vendors' signing keys ----

func TestVendorKeyFingerprints(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "connectors", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	ts, cf := read("tailscale.noarmor.gpg"), read("cloudflare-public-v2.gpg")
	if fp, err := pgpKeyFingerprint(ts); err != nil || fp != tsKeyFingerprint {
		t.Fatalf("tailscale %s %v", fp, err)
	}
	if fp, err := pgpKeyFingerprint(cf); err != nil || fp != cfKeyFingerprint {
		t.Fatalf("cloudflare %s %v", fp, err)
	}
	armored, err := dearmorPGP(read("cloudflare-ascii-pubkey.gpg"))
	if err != nil {
		t.Fatal(err)
	}
	if fp, err := pgpKeyFingerprint(armored); err != nil || fp != cfKeyFingerprint {
		t.Fatalf("cloudflare armored %s %v", fp, err)
	}
	// a second key appended to the right one would be trusted too
	if _, err := pgpKeyFingerprint(append(append([]byte{}, ts...), cf...)); err == nil {
		t.Fatal("accepted two keys")
	}
	if _, err := pgpKeyFingerprint(ts[:len(ts)-10]); err == nil {
		t.Fatal("accepted a truncated key")
	}

	// fetchVendorKey: the right key passes, any other is refused before use
	old := opFetch
	t.Cleanup(func() { opFetch = old })
	opFetch = func(_ context.Context, url string, _ int64) ([]byte, error) {
		if strings.Contains(url, "tailscale") {
			return ts, nil
		}
		return cf, nil
	}
	if _, bin, err := fetchVendorKey(t.Context(), "https://pkgs.tailscale.com/stable/debian/bookworm.noarmor.gpg", tsKeyFingerprint); err != nil || !bytes.Equal(bin, ts) {
		t.Fatalf("%v", err)
	}
	if _, _, err := fetchVendorKey(t.Context(), "https://pkg.cloudflare.com/cloudflare-public-v2.gpg", tsKeyFingerprint); err == nil || !strings.Contains(err.Error(), "unexpected fingerprint") {
		t.Fatalf("wrong key accepted: %v", err)
	}
}
