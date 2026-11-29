package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Other devices on one desktop. The browser talks to one agent only (this
// one); every other device it shows is reached through /d/<id>/…, which this
// agent forwards with that device's access token. Each device keeps working
// on its own: removing a device here changes nothing on it.

type peer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Token    string `json:"token"`
	Platform string `json:"platform,omitempty"`
}

type peerStore struct {
	mu    sync.Mutex
	path  string
	peers []peer
}

var peerIDRe = regexp.MustCompile(`^[a-f0-9]{8}$`)

func newPeerStore() *peerStore {
	home, _ := os.UserHomeDir()
	ps := &peerStore{path: filepath.Join(home, ".config", "zerodesk", "peers.json")}
	if b, err := os.ReadFile(ps.path); err == nil {
		if err := json.Unmarshal(b, &ps.peers); err != nil {
			log.Printf("peers: %s: %v", ps.path, err)
			ps.peers = nil
		}
	}
	return ps
}

// replaceLocked writes list (tokens inside, readable by this user only) and
// only then makes it the current list, so a failed write changes nothing.
func (ps *peerStore) replaceLocked(list []peer) error {
	if err := os.MkdirAll(filepath.Dir(ps.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := ps.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, ps.path); err != nil {
		os.Remove(tmp)
		return err
	}
	ps.peers = list
	return nil
}

func (ps *peerStore) get(id string) (peer, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, p := range ps.peers {
		if p.ID == id {
			return p, true
		}
	}
	return peer{}, false
}

func (ps *peerStore) all() []peer {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return append([]peer(nil), ps.peers...)
}

// normalizePeerURL accepts "host", "host:port" or an http(s) URL and returns
// scheme://host[:port] with the default ZeroDesk port when none is given.
func normalizePeerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("address is empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("not a device address: %q", raw)
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("give only the device's address, like 192.168.1.20 or pi.local:8686")
	}
	host := u.Host
	if u.Port() == "" {
		host += ":8686"
	}
	return u.Scheme + "://" + host, nil
}

var peerClient = &http.Client{
	Timeout: 4 * time.Second,
	// the token goes in a header, which Go would carry along to wherever a
	// redirect points: a device that redirects is not answered at all
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// peerInfo is what a device tells about itself (its own /api/capabilities
// and /api/session).
type peerInfo struct {
	Platform     string          `json:"platform"`
	Arch         string          `json:"arch"`
	AgentVersion string          `json:"agent_version"`
	Capabilities map[string]bool `json:"capabilities"`
	Hostname     string          `json:"hostname,omitempty"`
}

// peerError carries a code the web UI turns into a sentence in the user's
// language; the message stays for logs and older pages.
type peerError struct {
	code string
	err  error
}

func (e *peerError) Error() string { return e.err.Error() }
func (e *peerError) Unwrap() error { return e.err }

// Codes of peerError (and of POST /api/peers refusals).
const (
	peerUnreachable = "unreachable" // no answer at that address
	peerBadToken    = "token"       // the device does not accept the token
	peerTooOld      = "old_version" // a ZeroDesk before 0.5 (no /api/capabilities)
	peerBadAnswer   = "bad_answer"  // something answered, but not like ZeroDesk
)

func peerErrCode(err error) string {
	var pe *peerError
	if errors.As(err, &pe) {
		return pe.code
	}
	return peerUnreachable
}

func peerGet(ctx context.Context, base, token, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return &peerError{peerUnreachable, err}
	}
	req.Header.Set("X-ZeroDesk-Token", token)
	res, err := peerClient.Do(req)
	if err != nil {
		return &peerError{peerUnreachable, err}
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return &peerError{peerBadToken, errors.New("the access token is not accepted by that device")}
	case res.StatusCode == http.StatusNotFound && path == "/api/capabilities":
		return &peerError{peerTooOld, errors.New("that device runs a ZeroDesk older than 0.5; update it first")}
	case res.StatusCode != http.StatusOK:
		return &peerError{peerBadAnswer, fmt.Errorf("that device answered %s", res.Status)}
	case path == "/api/capabilities" && strings.HasPrefix(res.Header.Get("Content-Type"), "text/html"):
		// before 0.5 an unknown path got the web page itself
		return &peerError{peerTooOld, errors.New("that device runs a ZeroDesk older than 0.5; update it first")}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v); err != nil {
		return &peerError{peerBadAnswer, err}
	}
	return nil
}

// probePeer reads a device's capabilities and host name with its token.
func probePeer(ctx context.Context, base, token string) (peerInfo, error) {
	var info peerInfo
	if err := peerGet(ctx, base, token, "/api/capabilities", &info); err != nil {
		return info, err
	}
	// a ZeroDesk names its platform; anything else that answers 200 is not one
	if info.Platform != platformCP0 && info.Platform != platformGeneric {
		return info, &peerError{peerBadAnswer, errors.New("that address does not answer like ZeroDesk")}
	}
	var sess struct {
		Hostname string `json:"hostname"`
	}
	if err := peerGet(ctx, base, token, "/api/session", &sess); err != nil {
		return info, err
	}
	info.Hostname = sess.Hostname
	return info, nil
}

type peerView struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	URL          string          `json:"url"`
	Platform     string          `json:"platform,omitempty"`
	Online       bool            `json:"online"`
	Error        string          `json:"error,omitempty"`
	AgentVersion string          `json:"agent_version,omitempty"`
	Capabilities map[string]bool `json:"capabilities,omitempty"`
}

// GET /api/peers: every connected device, asked in parallel whether it is
// reachable and what it offers. Tokens never leave this agent.
func (s *server) handlePeersList(w http.ResponseWriter, r *http.Request) {
	list := s.peers.all()
	out := make([]peerView, len(list))
	var wg sync.WaitGroup
	for i, p := range list {
		out[i] = peerView{ID: p.ID, Name: p.Name, URL: p.URL, Platform: p.Platform}
		wg.Add(1)
		go func(i int, p peer) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			var info peerInfo
			if err := peerGet(ctx, p.URL, p.Token, "/api/capabilities", &info); err != nil {
				out[i].Error = err.Error()
				return
			}
			out[i].Online = true
			out[i].Platform = info.Platform
			out[i].AgentVersion = info.AgentVersion
			out[i].Capabilities = info.Capabilities
		}(i, p)
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, out)
}

// POST /api/peers {url, token, name?}: connect a device after checking that
// it answers with that token.
func (s *server) handlePeersAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL   string `json:"url"`
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	base, err := normalizePeerURL(body.URL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "bad_address"})
		return
	}
	token := strings.TrimSpace(body.Token)
	if token == "" || len(token) > 256 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "enter that device's access token", "code": "no_token"})
		return
	}
	// this device's own token never leaves it, not even to find out where it was pasted
	if s.validToken(token) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is this device", "code": "self"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	info, err := probePeer(ctx, base, token)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error(), "code": peerErrCode(err)})
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = info.Hostname
	}
	if name == "" {
		name = strings.TrimPrefix(strings.TrimPrefix(base, "http://"), "https://")
	}
	if len([]rune(name)) > 64 {
		name = string([]rune(name)[:64])
	}
	s.peers.mu.Lock()
	defer s.peers.mu.Unlock()
	for i, p := range s.peers.peers {
		if p.URL == base {
			// connecting the same address again replaces its token and name
			list := append([]peer(nil), s.peers.peers...)
			list[i].Token, list[i].Name, list[i].Platform = token, name, info.Platform
			if err := s.peers.replaceLocked(list); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, peerView{ID: p.ID, Name: name, URL: base, Platform: info.Platform, Online: true, AgentVersion: info.AgentVersion, Capabilities: info.Capabilities})
			return
		}
	}
	if len(s.peers.peers) >= 32 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too many devices", "code": "too_many"})
		return
	}
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	p := peer{ID: hex.EncodeToString(buf), Name: name, URL: base, Token: token, Platform: info.Platform}
	if err := s.peers.replaceLocked(append(append([]peer(nil), s.peers.peers...), p)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("peers: connected %s (%s, %s)", p.Name, p.URL, p.Platform)
	writeJSON(w, http.StatusOK, peerView{ID: p.ID, Name: p.Name, URL: p.URL, Platform: p.Platform, Online: true, AgentVersion: info.AgentVersion, Capabilities: info.Capabilities})
}

// PATCH /api/peers/{id} {name}: rename a device on this desktop.
func (s *server) handlePeersRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "enter a name"})
		return
	}
	name := strings.TrimSpace(body.Name)
	if len([]rune(name)) > 64 {
		name = string([]rune(name)[:64])
	}
	id := r.PathValue("id")
	s.peers.mu.Lock()
	defer s.peers.mu.Unlock()
	for i := range s.peers.peers {
		if s.peers.peers[i].ID == id {
			list := append([]peer(nil), s.peers.peers...)
			list[i].Name = name
			if err := s.peers.replaceLocked(list); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such device"})
}

// DELETE /api/peers/{id}: forget a device (nothing changes on it).
func (s *server) handlePeersRemove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.peers.mu.Lock()
	defer s.peers.mu.Unlock()
	for i, p := range s.peers.peers {
		if p.ID == id {
			list := append(append([]peer(nil), s.peers.peers[:i]...), s.peers.peers[i+1:]...)
			if err := s.peers.replaceLocked(list); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			// its windows on this desktop close, with every connection they had open
			s.peerWins.closePeer(id, &s.conns)
			log.Printf("peers: removed %s (%s)", p.Name, p.URL)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such device"})
}

// GET /api/access-token: this device's access token, so the person signed in
// here can connect this device from another ZeroDesk desktop.
func (s *server) handleAccessToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// Only for a browser signed in to this device itself: a request with the
	// token (a script, or a window of this device on another desktop) does not
	// get it handed out again.
	if rec, _ := sessionFrom(r); rec.ID == "" && !s.noAuth {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "open this device's own page to see its access token", "code": "browser_only"})
		return
	}
	s.tokenMu.RLock()
	t := s.token
	s.tokenMu.RUnlock()
	if t == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this device runs without an access token"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": t})
}

// peerForwardHeaders are browser headers that must not reach the other
// device: its own Host/Origin rules treat a request without them as a
// script, and the token below is what authorises it there.
var peerForwardHeaders = []string{"Cookie", "Origin", "Referer", "Sec-Fetch-Site", "Sec-Fetch-Mode", "Sec-Fetch-Dest", "Sec-Fetch-User", "Authorization", "X-ZeroDesk-Token"}

// ---- windows of other devices: /p/<capability>/… ----
//
// A window of another device runs that device's own web page, which this
// desktop cannot vouch for: a device that was taken over could serve any
// script. So the page never shares this desktop's origin. The desktop asks
// for a capability (POST /api/peers/{id}/window) and loads /p/<capability>/
// in a frame sandboxed without allow-same-origin: the page gets an opaque
// origin, no cookies of this desktop, no storage, and cannot call this
// desktop's API (cross-origin, and the guard refuses changes from other
// origins). The path is its only credential, like a web app's /x/ window,
// and it reaches that one device only. It lasts as long as the browser
// session that asked (at most peerWindowTTL), the window, or the device's
// place on this desktop, whichever ends first; every connection it opened
// closes with it.

const peerWindowTTL = 12 * time.Hour

var peerCapRe = regexp.MustCompile(`^[a-f0-9]{32}$`)

type peerWindow struct {
	peer    string
	owner   string // the browser session that opened it
	created time.Time
}

type peerWindows struct {
	mu sync.Mutex
	m  map[string]peerWindow
}

func (pw *peerWindows) open(peerID, owner string) string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	c := hex.EncodeToString(buf)
	pw.mu.Lock()
	defer pw.mu.Unlock()
	if pw.m == nil {
		pw.m = map[string]peerWindow{}
	}
	// windows of sessions that are gone are dropped here as well as on use
	for k, w := range pw.m {
		if time.Since(w.created) > peerWindowTTL {
			delete(pw.m, k)
		}
	}
	pw.m[c] = peerWindow{peer: peerID, owner: owner, created: time.Now()}
	return c
}

func (pw *peerWindows) get(c string) (peerWindow, bool) {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	w, ok := pw.m[c]
	if ok && time.Since(w.created) > peerWindowTTL {
		delete(pw.m, c)
		ok = false
	}
	return w, ok
}

// close ends one window: no new requests, and its open connections close.
func (pw *peerWindows) close(c string, conns *liveConns) bool {
	pw.mu.Lock()
	_, ok := pw.m[c]
	delete(pw.m, c)
	pw.mu.Unlock()
	conns.closeOwner("pw:" + c)
	return ok
}

// closePeer ends every window of a device that left this desktop.
func (pw *peerWindows) closePeer(peerID string, conns *liveConns) {
	pw.mu.Lock()
	var gone []string
	for c, w := range pw.m {
		if w.peer == peerID {
			gone = append(gone, c)
			delete(pw.m, c)
		}
	}
	pw.mu.Unlock()
	for _, c := range gone {
		conns.closeOwner("pw:" + c)
	}
}

// POST /api/peers/{id}/window: a capability for one window of that device.
func (s *server) handlePeerWindowOpen(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.peers.get(id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such device"})
		return
	}
	rec, _ := sessionFrom(r)
	writeJSON(w, http.StatusOK, map[string]string{"cap": s.peerWins.open(id, rec.ID)})
}

// DELETE /api/peers/windows/{cap}: the window closed.
func (s *server) handlePeerWindowClose(w http.ResponseWriter, r *http.Request) {
	c := r.PathValue("cap")
	if pw, ok := s.peerWins.get(c); ok {
		if rec, _ := sessionFrom(r); pw.owner != "" && rec.ID != pw.owner {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such window"})
			return
		}
	}
	s.peerWins.close(c, &s.conns)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// peerWindowSandbox: the same flags as the frame PeerApp.svelte draws, so the
// page stays opaque-origin even when its URL is opened on its own.
const peerWindowSandbox = "sandbox allow-scripts allow-forms allow-modals allow-popups allow-downloads allow-pointer-lock"

// /p/<cap>/…: a window of another device (see above).
func (s *server) handlePeerWindow(w http.ResponseWriter, r *http.Request) {
	c := r.PathValue("cap")
	h := w.Header()
	// The page has an opaque origin: everything it loads is a cross-origin
	// request without credentials, readable because the path is the
	// credential. Set here for the answers this handler writes itself; the
	// proxy sets them on the device's answers (setting both would send two).
	cors := func() {
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Cross-Origin-Resource-Policy", "cross-origin")
		h.Set("Referrer-Policy", "no-referrer")
	}
	if r.Method == http.MethodOptions {
		cors()
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
		h.Set("Access-Control-Allow-Headers", r.Header.Get("Access-Control-Request-Headers"))
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	pw, ok := s.peerWins.get(c)
	if ok && pw.owner != "" && s.sessions != nil && !s.sessions.has(pw.owner) {
		s.peerWins.close(c, &s.conns)
		ok = false
	}
	if !peerCapRe.MatchString(c) || !ok {
		cors()
		writeJSON(w, http.StatusGone, map[string]string{"error": "window closed"})
		return
	}
	p, ok := s.peers.get(pw.peer)
	if !ok {
		cors()
		writeJSON(w, http.StatusGone, map[string]string{"error": "window closed"})
		return
	}
	// what this window opens closes with it, with the session, or with the device's removal
	var done1, done2 func()
	w, r, done1 = s.conns.trackAll(pw.owner, w, r)
	defer done1()
	w, r, done2 = s.conns.trackAll("pw:"+c, w, r)
	defer done2()
	if _, still := s.peerWins.get(c); !still || (pw.owner != "" && s.sessions != nil && !s.sessions.has(pw.owner)) {
		cors()
		writeJSON(w, http.StatusGone, map[string]string{"error": "window closed"})
		return
	}
	prefix := "/p/" + c
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	if rest == "" {
		// /p/<cap> → /p/<cap>/ so relative asset paths resolve under the prefix
		cors()
		http.Redirect(w, r, prefix+"/", http.StatusFound)
		return
	}
	s.proxyToPeer(w, r, p, prefix, rest)
}

func (s *server) proxyToPeer(w http.ResponseWriter, r *http.Request, p peer, prefix, rest string) {
	target, err := url.Parse(p.URL)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "bad device address"})
		return
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = rest
			pr.Out.URL.RawPath = ""
			pr.Out.URL.RawQuery = r.URL.RawQuery
			pr.Out.Host = target.Host
			for _, h := range peerForwardHeaders {
				pr.Out.Header.Del(h)
			}
			pr.Out.Header.Set("X-ZeroDesk-Token", p.Token)
		},
		ModifyResponse: func(res *http.Response) error {
			h := res.Header
			h.Del("Set-Cookie") // the other device's sign-in stays there
			if loc := h.Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") {
				h.Set("Location", prefix+loc)
			}
			h.Set("Access-Control-Allow-Origin", "*")
			h.Set("Cross-Origin-Resource-Policy", "cross-origin")
			h.Set("Referrer-Policy", "no-referrer")
			h.Del("Access-Control-Allow-Credentials")
			// The window and anything it frames (a web app's /x/ page) sit
			// inside this desktop's opaque frame, which no frame-ancestors
			// source can name; the sandbox below keeps them contained.
			csp := dropFrameAncestors(h.Get("Content-Security-Policy"))
			if strings.HasPrefix(h.Get("Content-Type"), "text/html") && !strings.Contains(csp, "sandbox") {
				csp = strings.TrimSpace(strings.Trim(csp+"; "+peerWindowSandbox, "; "))
			}
			if csp != "" {
				h.Set("Content-Security-Policy", csp)
			} else {
				h.Del("Content-Security-Policy")
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("peers: %s: %v", p.Name, err)
			w.Header().Set("Access-Control-Allow-Origin", "*")
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": p.Name + " is not reachable"})
		},
		FlushInterval: -1, // stream (WebSocket, event streams, downloads)
	}
	rp.ServeHTTP(w, r)
}

func dropFrameAncestors(csp string) string {
	var keep []string
	for _, d := range strings.Split(csp, ";") {
		if d = strings.TrimSpace(d); d != "" && !strings.HasPrefix(strings.ToLower(d), "frame-ancestors") {
			keep = append(keep, d)
		}
	}
	return strings.Join(keep, "; ")
}
