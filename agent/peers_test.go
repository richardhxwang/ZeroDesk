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
	c := s.peerWins.open("abcd1234", "", &s.conns)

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
	// the device's own policy: looser (scripts with same-origin), on an SVG that could be opened in a tab
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-same-origin; frame-ancestors 'self'")
		_, _ = w.Write([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))
	})
	peerSrv := httptest.NewServer(mux)
	t.Cleanup(peerSrv.Close)
	s := gatewayWithPeers(t)
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "t"}}
	c := s.peerWins.open("abcd1234", "", &s.conns)
	rec := httptest.NewRecorder()
	gatewayMux(s).ServeHTTP(rec, httptest.NewRequest("GET", "/p/"+c+"/", nil))
	policies := rec.Header().Values("Content-Security-Policy")
	ours := false
	for _, p := range policies {
		if strings.Contains(p, "frame-ancestors") {
			t.Errorf("frame-ancestors kept: %q", p)
		}
		if p == peerWindowSandbox {
			ours = true
		}
	}
	// the device's policy may stay (browsers apply every policy), ours must be there too
	if !ours {
		t.Fatalf("this desktop's sandbox missing: %q", policies)
	}
}

// Windows are opened by a signed-in browser only: a script's token has no
// session the window could end with.
func TestPeerWindowNeedsABrowserSession(t *testing.T) {
	s := newTestServer(t)
	s.peers = &peerStore{path: filepath.Join(t.TempDir(), "peers.json")}
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: "http://127.0.0.1:1", Token: "t"}}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/peers/abcd1234/window", nil)
	r.SetPathValue("id", "abcd1234")
	r.Header.Set("X-ZeroDesk-Token", "devicetoken123")
	s.auth(s.handlePeerWindowOpen)(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("with the token: %d %s", rec.Code, rec.Body)
	}
}

// A window ends — with every connection it opened — when its session ends,
// when it is closed, when its device is removed, and when it expires.
func TestPeerWindowEnds(t *testing.T) {
	peerSrv, _ := fakePeer(t, "peertoken")
	s := newTestServer(t)
	s.peers = &peerStore{path: filepath.Join(t.TempDir(), "peers.json")}
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: peerSrv.URL, Token: "peertoken"}}
	s.sessions.onRevoke = func(id string) { s.conns.closeOwner(id) }
	gw := httptest.NewServer(gatewayMux(s))
	t.Cleanup(gw.Close)
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http")

	status := func(c string) int {
		res, err := http.Get(gw.URL + "/p/" + c + "/api/session")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	// a browser signed in here, and a window it opened through the real route
	browser := func() (string, string) {
		tok, _, _ := s.sessions.create(nil, "token")
		req, _ := http.NewRequest("POST", gw.URL+"/api/peers/abcd1234/window", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tok})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var v struct{ Cap string }
		_ = json.NewDecoder(res.Body).Decode(&v)
		if res.StatusCode != http.StatusOK || v.Cap == "" {
			t.Fatalf("opening a window: %d", res.StatusCode)
		}
		return tok, v.Cap
	}
	openWS := func(c string) *websocket.Conn {
		ws, _, err := websocket.Dial(context.Background(), wsURL+"/p/"+c+"/ws/echo", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.CloseNow() })
		return ws
	}
	closed := func(what string, ws *websocket.Conn) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, _, err := ws.Read(ctx); err == nil || ctx.Err() != nil {
			t.Errorf("the window's WebSocket stayed open after %s: %v", what, err)
		}
	}
	do := func(method, path, tok string) {
		req, _ := http.NewRequest(method, gw.URL+path, nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tok})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s %s: %d", method, path, res.StatusCode)
		}
	}

	// sign-out
	tok, c := browser()
	if got := status(c); got != http.StatusOK {
		t.Fatalf("open window: %d", got)
	}
	ws := openWS(c)
	do("POST", "/api/logout", tok)
	if got := status(c); got != http.StatusGone {
		t.Errorf("after sign-out: %d", got)
	}
	closed("sign-out", ws)

	// the window closes
	tok, c = browser()
	ws = openWS(c)
	do("DELETE", "/api/peers/windows/"+c, tok)
	if got := status(c); got != http.StatusGone {
		t.Errorf("after closing the window: %d", got)
	}
	closed("closing the window", ws)

	// expiry: the window's own timer ends it; an open terminal WebSocket
	// closes on time without another request coming to notice
	setTTL := func(d time.Duration) {
		s.peerWins.mu.Lock()
		s.peerWins.ttl = d
		s.peerWins.mu.Unlock()
	}
	setTTL(500 * time.Millisecond)
	tok, c = browser()
	ws = openWS(c)
	closed("expiry", ws)
	setTTL(0)
	if got := status(c); got != http.StatusGone {
		t.Errorf("after expiry: %d", got)
	}

	// the device leaves this desktop
	_, c = browser()
	ws = openWS(c)
	do("DELETE", "/api/peers/abcd1234", tok)
	if got := status(c); got != http.StatusGone {
		t.Errorf("after removing the device: %d", got)
	}
	closed("removing the device", ws)
}

// A terminal opened with the token while the token is being replaced is not
// left running: it is checked again once registered.
func TestTokenReplacedWhileConnecting(t *testing.T) {
	s := newTestServer(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".config", "zerodesk"), 0o700); err != nil {
		t.Fatal(err)
	}
	reached := false
	testHookAfterAuth = func() { _ = s.rotateToken() }
	defer func() { testHookAfterAuth = nil }()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/ws/term", nil)
	r.Header.Set("X-ZeroDesk-Token", "devicetoken123")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Connection", "Upgrade")
	s.auth(func(http.ResponseWriter, *http.Request) { reached = true })(rec, r)
	if reached || rec.Code != http.StatusUnauthorized {
		t.Fatalf("connection went through with the replaced token: %d", rec.Code)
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

// A web app framed in another device's window gets a path of its own that
// reaches only its /x/ session there: the window's own path, which reaches
// the whole device with its token, never appears in the app's URL.
func TestPeerWindowChildReachesOnlyItsApp(t *testing.T) {
	const app = "/x/0123456789abcdef0123456789abcdef/"
	var seen []string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path)
		switch r.URL.Path {
		case app + "go":
			w.Header().Set("Location", app+"next")
		case app + "away":
			w.Header().Set("Location", "/api/session")
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": r.URL.Path})
	})
	dev := httptest.NewServer(mux)
	t.Cleanup(dev.Close)
	s := gatewayWithPeers(t)
	s.peers.peers = []peer{{ID: "abcd1234", Name: "box", URL: dev.URL, Token: "peertoken"}}
	gw := httptest.NewServer(gatewayMux(s))
	t.Cleanup(gw.Close)
	c := s.peerWins.open("abcd1234", "", &s.conns)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, path, body string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, gw.URL+path, strings.NewReader(body))
		req.Header.Set("Origin", "null")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}

	for _, bad := range []string{"/api/", "/x/../api/", "/x/0123/", "/"} {
		if res := do("POST", "/p/"+c+"/.zerodesk/child", `{"path":"`+bad+`"}`); res.StatusCode != http.StatusBadRequest {
			t.Errorf("child for %q: %d", bad, res.StatusCode)
		}
	}
	res := do("POST", "/p/"+c+"/.zerodesk/child", `{"path":"`+app+`"}`)
	var got struct{ Base string }
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || !strings.HasPrefix(got.Base, "/p/") || strings.Contains(got.Base, c) {
		t.Fatalf("child: %d %+v %v", res.StatusCode, got, err)
	}
	if len(seen) != 0 {
		t.Fatalf("asking for a child reached the device: %v", seen)
	}
	child := strings.TrimSuffix(got.Base, "/")

	if res := do("GET", child+"/index.html?a=1", ""); res.StatusCode != http.StatusOK || seen[len(seen)-1] != app+"index.html" {
		t.Fatalf("child page: %d, device saw %v", res.StatusCode, seen)
	}
	if res := do("GET", child+"/go", ""); res.Header.Get("Location") != child+"/next" {
		t.Errorf("Location inside the app = %q", res.Header.Get("Location"))
	}
	if res := do("GET", child+"/away", ""); res.Header.Get("Location") != "" {
		t.Errorf("Location outside the app reached the page: %q", res.Header.Get("Location"))
	}
	for _, p := range []string{child + "/%2e%2e/%2e%2e/api/session", child + "/./x"} {
		do("GET", p, "")
	}
	for _, p := range seen {
		if !strings.HasPrefix(p, app) {
			t.Errorf("the app's path reached %q on the device", p)
		}
	}
	// a child cannot issue children of its own (that is sent to its app, under its scope)
	do("POST", child+"/.zerodesk/child", `{"path":"`+app+`"}`)
	if last := seen[len(seen)-1]; last != app+".zerodesk/child" {
		t.Errorf("child asking for a child: device saw %q", last)
	}

	// the window closes: so does every app framed in it
	// the router cleans "..", but the handler does not rely on it
	for _, p := range []string{child + "/../../api/session", child + "/a/./b"} {
		req := httptest.NewRequest("GET", "http://zerodesk"+p, nil)
		req.URL.Path = p
		req.SetPathValue("cap", strings.TrimPrefix(child, "/p/"))
		rec := httptest.NewRecorder()
		s.handlePeerWindow(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}

	s.peerWins.close(c, &s.conns)
	s.peerWins.mu.Lock()
	left := len(s.peerWins.m)
	s.peerWins.mu.Unlock()
	if left != 0 {
		t.Errorf("%d windows left after the only window closed", left)
	}
	if res := do("GET", child+"/index.html", ""); res.StatusCode != http.StatusGone {
		t.Errorf("child after its window closed: %d", res.StatusCode)
	}

	// however the window went, its child goes with it
	c2 := s.peerWins.open("abcd1234", "", &s.conns)
	k2, _ := s.peerWins.child(c2, app)
	s.peerWins.mu.Lock()
	delete(s.peerWins.m, c2)
	s.peerWins.mu.Unlock()
	if res := do("GET", "/p/"+k2+"/index.html", ""); res.StatusCode != http.StatusGone {
		t.Errorf("child of a window that is gone: %d", res.StatusCode)
	}
}
