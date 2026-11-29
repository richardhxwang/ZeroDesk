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
	"time"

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

func TestPeerWindowProxiesWithTheDevicesToken(t *testing.T) {
	peerSrv, got := fakePeer(t, "peertoken")
	s := gatewayWithPeers(t)
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "peertoken"}}
	gw := httptest.NewServer(gatewayMux(s))
	t.Cleanup(gw.Close)
	c := s.peerWins.open("abcd1234", "")

	req, _ := http.NewRequest("POST", gw.URL+"/p/"+c+"/echo/x?y=1", strings.NewReader("{}"))
	req.Header.Set("Cookie", "zd_session=gateway-secret")
	req.Header.Set("Origin", "null") // the sandboxed frame
	req.Header.Set("Sec-Fetch-Site", "cross-site")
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
	if loc := res.Header.Get("Location"); loc != "/p/"+c+"/api/zagent/handoff" {
		t.Errorf("Location = %q", loc)
	}
	// exactly one value: browsers refuse "*, *"
	if v := res.Header.Values("Access-Control-Allow-Origin"); len(v) != 1 || v[0] != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q: the sandboxed page could not read the answer", v)
	}

	// a made-up or closed window
	for _, path := range []string{"/p/" + strings.Repeat("0", 32) + "/api/session", "/p/nothex/api/session"} {
		r2, _ := http.Get(gw.URL + path)
		if r2.StatusCode != http.StatusGone {
			t.Errorf("%s: %d", path, r2.StatusCode)
		}
		r2.Body.Close()
	}
}

// The window's page is served sandboxed, so it never shares this desktop's origin.
func TestPeerWindowPageIsSandboxed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'self'")
		_, _ = w.Write([]byte("<!doctype html>"))
	})
	peerSrv := httptest.NewServer(mux)
	t.Cleanup(peerSrv.Close)
	s := gatewayWithPeers(t)
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "t"}}
	c := s.peerWins.open("abcd1234", "")
	rec := httptest.NewRecorder()
	gatewayMux(s).ServeHTTP(rec, httptest.NewRequest("GET", "/p/"+c+"/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") || strings.Contains(csp, "frame-ancestors") {
		t.Fatalf("CSP = %q", csp)
	}
}

// A window ends with the session that opened it, when it is closed, and when
// its device is removed; connections it had open close too.
func TestPeerWindowEnds(t *testing.T) {
	peerSrv, _ := fakePeer(t, "peertoken")
	s := newTestServer(t)
	s.peers = &peerStore{path: filepath.Join(t.TempDir(), "peers.json")}
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "peertoken"}}
	s.sessions.onRevoke = func(id string) { s.conns.closeOwner(id) }
	gw := httptest.NewServer(gatewayMux(s))
	t.Cleanup(gw.Close)

	status := func(c string) int {
		res, err := http.Get(gw.URL + "/p/" + c + "/api/session")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	_, rec, _ := s.sessions.create(nil, "token")
	c := s.peerWins.open("abcd1234", rec.ID)
	if got := status(c); got != http.StatusOK {
		t.Fatalf("open window: %d", got)
	}
	// a WebSocket of that window, open when the device is removed
	ws, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(gw.URL, "http")+"/p/"+c+"/ws/echo", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if _, err := s.sessions.revoke(rec.ID); err != nil {
		t.Fatal(err)
	}
	if got := status(c); got != http.StatusGone {
		t.Errorf("after sign-out: %d", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, _, err := ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("the window's WebSocket stayed open after sign-out: %v", err)
	}

	_, rec2, _ := s.sessions.create(nil, "token")
	c2 := s.peerWins.open("abcd1234", rec2.ID)
	s.peerWins.close(c2, &s.conns)
	if got := status(c2); got != http.StatusGone {
		t.Errorf("after closing the window: %d", got)
	}

	c3 := s.peerWins.open("abcd1234", rec2.ID)
	s.peerWins.closePeer("abcd1234", &s.conns)
	if got := status(c3); got != http.StatusGone {
		t.Errorf("after removing the device: %d", got)
	}
}

// The access token is handed out only to a browser signed in to this device.
func TestAccessTokenOnlyForABrowserSession(t *testing.T) {
	s := newTestServer(t)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/access-token", nil)
	r.Header.Set("X-ZeroDesk-Token", "devicetoken123")
	s.auth(s.handleAccessToken)(rec, r)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "devicetoken123") {
		t.Fatalf("with the token: %d %s", rec.Code, rec.Body)
	}
	tok, _, _ := s.sessions.create(nil, "token")
	rec = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/api/access-token", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: tok})
	s.auth(s.handleAccessToken)(rec, r)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "devicetoken123") {
		t.Fatalf("signed-in browser: %d %s", rec.Code, rec.Body)
	}
}

// Pasting this device's own token sends it nowhere.
func TestPeerAddNeverSendsTheOwnToken(t *testing.T) {
	hits := 0
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	t.Cleanup(elsewhere.Close)
	s := newTestServer(t)
	s.peers = &peerStore{path: filepath.Join(t.TempDir(), "peers.json")}
	rec := httptest.NewRecorder()
	s.handlePeersAdd(rec, httptest.NewRequest("POST", "/api/peers", strings.NewReader(`{"url":"`+elsewhere.URL+`","token":"devicetoken123"}`)))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"self"`) || hits != 0 {
		t.Fatalf("%d %s, requests sent: %d", rec.Code, rec.Body, hits)
	}
}

// A redirect is not followed: the token would go along to wherever it points.
func TestPeerProbeDoesNotFollowRedirects(t *testing.T) {
	var leaked string
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = r.Header.Get("X-ZeroDesk-Token") }))
	t.Cleanup(collector.Close)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, collector.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)
	if _, err := probePeer(context.Background(), redirector.URL, "secret-token"); err == nil {
		t.Fatal("a redirecting address was accepted")
	}
	if leaked != "" {
		t.Fatalf("the token followed the redirect: %q", leaked)
	}
}

// Something that answers 200 is not yet a ZeroDesk; an old ZeroDesk answers with its page.
func TestPeerProbeRecognisesZeroDesk(t *testing.T) {
	notZD := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, map[string]any{}) }))
	t.Cleanup(notZD.Close)
	if _, err := probePeer(context.Background(), notZD.URL, "t"); peerErrCode(err) != peerBadAnswer {
		t.Errorf("an empty JSON service: %v", err)
	}
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><title>ZeroDesk</title>"))
	}))
	t.Cleanup(old.Close)
	if _, err := probePeer(context.Background(), old.URL, "t"); peerErrCode(err) != peerTooOld {
		t.Errorf("ZeroDesk 0.4: %v", err)
	}
}

// A list that could not be written changes nothing, now or after a restart.
func TestPeerListUnchangedWhenItCannotBeSaved(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t)
	s.peers = &peerStore{path: filepath.Join(dir, "sub", "peers.json")}
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: "http://x:8686", Token: "t"}}
	// a file where the directory should be: every write fails
	if err := os.WriteFile(filepath.Join(dir, "sub"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("DELETE", "/api/peers/abcd1234", nil)
	r.SetPathValue("id", "abcd1234")
	s.handlePeersRemove(rec, r)
	if rec.Code != http.StatusInternalServerError || len(s.peers.all()) != 1 {
		t.Fatalf("remove: %d, %d devices left in memory", rec.Code, len(s.peers.all()))
	}
	rec = httptest.NewRecorder()
	r = httptest.NewRequest("PATCH", "/api/peers/abcd1234", strings.NewReader(`{"name":"new"}`))
	r.SetPathValue("id", "abcd1234")
	s.handlePeersRename(rec, r)
	if p, _ := s.peers.get("abcd1234"); rec.Code != http.StatusInternalServerError || p.Name != "box" {
		t.Fatalf("rename: %d, name now %q", rec.Code, p.Name)
	}
}

// Connections opened with the access token (scripts, other desktops) close
// when the token is replaced.
func TestTokenConnectionsCloseOnTokenRotation(t *testing.T) {
	s := newTestServer(t)
	home := t.TempDir()
	t.Setenv("HOME", home) // the replaced token is written under $HOME
	if err := os.MkdirAll(filepath.Join(home, ".config", "zerodesk"), 0o700); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	srv := httptest.NewServer(s.auth(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer close(ended)
		for {
			if _, _, err := c.Read(context.Background()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	h := http.Header{}
	h.Set("X-ZeroDesk-Token", "devicetoken123")
	c, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http"), &websocket.DialOptions{HTTPHeader: h})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	time.Sleep(50 * time.Millisecond)
	rec := httptest.NewRecorder()
	s.handleSessionsReset(rec, httptest.NewRequest("POST", "/api/sessions/reset", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("reset: %d %s", rec.Code, rec.Body)
	}
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("a terminal opened with the old token stayed open")
	}
}
