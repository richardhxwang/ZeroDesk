package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

func TestNormalizePeerURL(t *testing.T) {
	ok := map[string]string{
		"192.168.1.20":             "http://192.168.1.20:8686",
		"pi.local:9000":            "http://pi.local:9000",
		"http://pi.local":          "http://pi.local:8686",
		"https://box.example:8443": "https://box.example:8443",
		" http://10.0.0.5:8686/ ":  "http://10.0.0.5:8686",
	}
	for in, want := range ok {
		if got, err := normalizePeerURL(in); err != nil || got != want {
			t.Errorf("normalizePeerURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x", "http://user:pw@x", "http://x/path", "http://x/?q=1"} {
		if _, err := normalizePeerURL(bad); err == nil {
			t.Errorf("normalizePeerURL(%q) accepted", bad)
		}
	}
}

// fakePeer is another device: it answers with its token only and records
// what the gateway sent.
func fakePeer(t *testing.T, token string) (*httptest.Server, *http.Request) {
	t.Helper()
	got := &http.Request{}
	mux := http.NewServeMux()
	need := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-ZeroDesk-Token") != token {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("GET /api/capabilities", need(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"platform": "generic", "agent_version": "0.5.0", "capabilities": map[string]bool{"desktop_apps": true}})
	}))
	mux.HandleFunc("GET /api/session", need(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"hostname": "linuxbox"})
	}))
	mux.HandleFunc("/echo/", need(func(w http.ResponseWriter, r *http.Request) {
		*got = *r.Clone(context.Background())
		http.SetCookie(w, &http.Cookie{Name: "zd_session", Value: "peer-secret"})
		w.Header().Set("Location", "/api/zagent/handoff")
		writeJSON(w, http.StatusOK, map[string]string{"path": r.URL.Path, "query": r.URL.RawQuery})
	}))
	mux.HandleFunc("/ws/echo", need(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		typ, b, err := c.Read(context.Background())
		if err == nil {
			_ = c.Write(context.Background(), typ, append([]byte("peer:"), b...))
		}
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, got
}

func gatewayWithPeers(t *testing.T) *server {
	t.Helper()
	s := newTestServer(t)
	s.noAuth = true
	s.peers = &peerStore{path: filepath.Join(t.TempDir(), "peers.json")}
	return s
}

// gatewayMux is the agent's real route table, so these tests also catch a
// pattern that would not register.
func gatewayMux(s *server) *http.ServeMux { return s.routes() }

func TestPeerAddChecksTokenAndStoresPrivately(t *testing.T) {
	peerSrv, _ := fakePeer(t, "peertoken")
	s := gatewayWithPeers(t)
	mux := gatewayMux(s)

	bad := httptest.NewRecorder()
	mux.ServeHTTP(bad, httptest.NewRequest("POST", "/api/peers", strings.NewReader(`{"url":"`+peerSrv.URL+`","token":"wrong"}`)))
	if bad.Code != http.StatusBadGateway || !strings.Contains(bad.Body.String(), `"code":"token"`) {
		t.Fatalf("wrong token: %d %s", bad.Code, bad.Body)
	}
	// nothing listening there: the page says so in the user's language
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	gone := httptest.NewRecorder()
	mux.ServeHTTP(gone, httptest.NewRequest("POST", "/api/peers", strings.NewReader(`{"url":"`+deadURL+`","token":"peertoken"}`)))
	if gone.Code != http.StatusBadGateway || !strings.Contains(gone.Body.String(), `"code":"unreachable"`) {
		t.Fatalf("unreachable: %d %s", gone.Code, gone.Body)
	}
	if len(s.peers.all()) != 0 {
		t.Fatal("a device with a wrong token was saved")
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/peers", strings.NewReader(`{"url":"`+peerSrv.URL+`","token":"peertoken"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	var v peerView
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if v.Name != "linuxbox" || v.Platform != "generic" || !peerIDRe.MatchString(v.ID) {
		t.Fatalf("added device = %+v", v)
	}
	if strings.Contains(rec.Body.String(), "peertoken") {
		t.Fatal("the token came back to the browser")
	}
	st, err := os.Stat(s.peers.path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("peers.json mode: %v %v", st, err)
	}

	list := httptest.NewRecorder()
	mux.ServeHTTP(list, httptest.NewRequest("GET", "/api/peers", nil))
	if strings.Contains(list.Body.String(), "peertoken") || !strings.Contains(list.Body.String(), `"online":true`) {
		t.Fatalf("list: %s", list.Body)
	}
}

func TestPeerProxyRewritesHeaders(t *testing.T) {
	peerSrv, got := fakePeer(t, "peertoken")
	s := gatewayWithPeers(t)
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "peertoken"}}
	gw := httptest.NewServer(gatewayMux(s))
	t.Cleanup(gw.Close)

	req, _ := http.NewRequest("POST", gw.URL+"/d/abcd1234/echo/x?y=1", strings.NewReader("{}"))
	req.Header.Set("Cookie", "zd_session=gateway-secret")
	req.Header.Set("Origin", gw.URL)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-ZeroDesk-Token", "gateway-token")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if got.URL.Path != "/echo/x" || got.URL.RawQuery != "y=1" {
		t.Fatalf("peer saw %q ? %q", got.URL.Path, got.URL.RawQuery)
	}
	for _, h := range []string{"Cookie", "Origin", "Sec-Fetch-Site"} {
		if got.Header.Get(h) != "" {
			t.Errorf("%s reached the other device: %q", h, got.Header.Get(h))
		}
	}
	if got.Header.Get("X-ZeroDesk-Token") != "peertoken" {
		t.Errorf("token sent = %q", got.Header.Get("X-ZeroDesk-Token"))
	}
	if res.Header.Get("Set-Cookie") != "" {
		t.Errorf("the other device's cookie reached the browser: %q", res.Header.Get("Set-Cookie"))
	}
	if loc := res.Header.Get("Location"); loc != "/d/abcd1234/api/zagent/handoff" {
		t.Errorf("Location = %q", loc)
	}

	// unknown device
	r2, _ := http.Get(gw.URL + "/d/ffffffff/api/session")
	if r2.StatusCode != http.StatusNotFound {
		t.Errorf("unknown device: %d", r2.StatusCode)
	}
	r2.Body.Close()
}

func TestPeerProxyWebSocket(t *testing.T) {
	peerSrv, _ := fakePeer(t, "peertoken")
	s := gatewayWithPeers(t)
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "peertoken"}}
	gw := httptest.NewServer(gatewayMux(s))
	t.Cleanup(gw.Close)

	c, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(gw.URL, "http")+"/d/abcd1234/ws/echo", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err := c.Write(context.Background(), websocket.MessageText, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	_, b, err := c.Read(context.Background())
	if err != nil || string(b) != "peer:hi" {
		t.Fatalf("read %q, %v", b, err)
	}
}
