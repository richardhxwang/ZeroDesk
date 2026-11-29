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
	"net"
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

	tunMu   sync.Mutex
	tunnels *sshTunnels // devices reached over SSH (sshtunnel.go)
}

func (ps *peerStore) tun() *sshTunnels {
	ps.tunMu.Lock()
	defer ps.tunMu.Unlock()
	if ps.tunnels == nil {
		ps.tunnels = newSSHTunnels()
	}
	return ps.tunnels
}

// reach is the base URL requests to a device go to: its own address, or
// for an SSH link the local end of its tunnel (started when needed).
func (ps *peerStore) reach(ctx context.Context, addr string) (string, error) {
	if isSSHAddress(addr) {
		return ps.tun().ensure(ctx, addr)
	}
	return addr, nil
}

// hold is reach for a request that stays open (a terminal's WebSocket): an
// SSH tunnel counts as in use until done is called, so it is not stopped as
// idle under an active connection.
func (ps *peerStore) hold(ctx context.Context, addr string) (base string, done func(), err error) {
	if isSSHAddress(addr) {
		return ps.tun().hold(ctx, addr)
	}
	return addr, func() {}, nil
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
// scheme://host[:port] with the default ZeroDesk port when none is given,
// except for an https:// URL, which keeps the scheme's own port (443).
// "user@host[:port]" and ssh://[user@]host[:port] are SSH links
// (sshtunnel.go), returned as ssh://[user@]host:port[?zerodesk=<port>].
func normalizePeerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("address is empty")
	}
	if !strings.Contains(raw, "://") && strings.Contains(raw, "@") {
		raw = "ssh://" + raw
	}
	if isSSHAddress(raw) {
		t, err := parseSSHTarget(raw)
		if err != nil {
			return "", err
		}
		return t.String(), nil
	}
	explicit := strings.Contains(raw, "://")
	if !explicit {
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
	// a bare device name or an http:// address means ZeroDesk's port; an
	// https:// URL without one (a Cloudflare Tunnel, a reverse proxy) means
	// 443, and an explicit port is always kept
	if u.Port() == "" && !(explicit && u.Scheme == "https") {
		host += ":8686"
	}
	return u.Scheme + "://" + host, nil
}

// errPublicHTTP: a plain-HTTP connection would leave the local networks, and
// the access token would cross the Internet readable by anyone on the way.
var errPublicHTTP = errors.New("plain http:// works only on a local network, Tailscale or this machine; use https://, Tailscale or SSH for this device")

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// lanIP: addresses that stay on networks the user's devices share: private,
// link-local and loopback ranges, and 100.64/10 (Tailscale, CGNAT).
// Tailscale's IPv6 range (fd7a:115c:a1e0::/48) is inside the private fc00::/7.
func lanIP(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
}

// plainHTTPAllowed checks a host for an http:// address before connecting,
// so the page can say why instead of "not reachable". The connection itself
// is checked again (lanOnlyTransport): a name can resolve differently later.
func plainHTTPAllowed(ctx context.Context, host string) bool {
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		return lanIP(ip)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return true // not resolvable from here (mDNS): the connection decides
	}
	for _, a := range addrs {
		if !lanIP(a.IP) {
			return false
		}
	}
	return true
}

// lanOnlyTransport carries plain-HTTP requests to devices: only to local
// addresses, and never through a proxy from the environment (it would see
// the token).
var lanOnlyTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	d := &net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := d.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		if ta, ok := c.RemoteAddr().(*net.TCPAddr); !ok || !lanIP(ta.IP) {
			c.Close()
			return nil, errPublicHTTP
		}
		return c, nil
	}
	return t
}()

// tlsTransport carries https:// requests: certificates are verified as
// usual (http.DefaultTransport's settings).
var tlsTransport = http.DefaultTransport.(*http.Transport).Clone()

func peerTransport(base string) *http.Transport {
	if strings.HasPrefix(base, "https://") {
		return tlsTransport
	}
	return lanOnlyTransport
}

func peerClientFor(base string) *http.Client {
	return &http.Client{
		Timeout:   4 * time.Second,
		Transport: peerTransport(base),
		// the token goes in a header, which Go would carry along to wherever a
		// redirect points: a device that redirects is not answered at all
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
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
	peerPublicHTTP  = "public_http" // plain http:// to an address outside the local networks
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
	res, err := peerClientFor(base).Do(req)
	if err != nil {
		if errors.Is(err, errPublicHTTP) {
			return &peerError{peerPublicHTTP, errPublicHTTP}
		}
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
	// and its session answer names the machine: a service that answers {} is not one either
	var sess struct {
		Hostname *string `json:"hostname"`
	}
	if err := peerGet(ctx, base, token, "/api/session", &sess); err != nil {
		return info, err
	}
	if sess.Hostname == nil {
		return info, &peerError{peerBadAnswer, errors.New("that address does not answer like ZeroDesk")}
	}
	info.Hostname = *sess.Hostname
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
			wait := 3 * time.Second
			if isSSHAddress(p.URL) {
				wait = 12 * time.Second // the tunnel may have to open first
			}
			ctx, cancel := context.WithTimeout(r.Context(), wait)
			defer cancel()
			// the same check as connecting it: an address now answered by something else is not online
			var info peerInfo
			base, err := s.peers.reach(ctx, p.URL)
			if err == nil {
				info, err = probePeer(ctx, base, p.Token)
			}
			if err != nil {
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

// peerAddRequest is what connecting a device needs: from the form in
// Settings › Devices, or from a 1Password item (onepassword.go).
type peerAddRequest struct {
	URL        string `json:"url"`
	Token      string `json:"token"`
	Name       string `json:"name"`
	Via        string `json:"via"`         // "ssh": url is user@host[:port]
	RemotePort int    `json:"remote_port"` // with ssh: ZeroDesk's port on that device
}

type peerAddFailure struct {
	status int
	code   string
	msg    string
}

func (f *peerAddFailure) write(w http.ResponseWriter) {
	body := map[string]string{"error": f.msg}
	if f.code != "" {
		body["code"] = f.code
	}
	writeJSON(w, f.status, body)
}

// POST /api/peers {url, token, name?, via?, remote_port?}: connect a device
// after checking that it answers with that token.
func (s *server) handlePeersAdd(w http.ResponseWriter, r *http.Request) {
	var body peerAddRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	v, f := s.addPeer(r.Context(), body)
	if f != nil {
		f.write(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// addPeer checks a device and adds it (or updates the one at that address).
func (s *server) addPeer(ctx context.Context, body peerAddRequest) (peerView, *peerAddFailure) {
	raw := strings.TrimSpace(body.URL)
	if body.Via == "ssh" && raw != "" && !strings.Contains(raw, "://") {
		raw = "ssh://" + raw
	}
	base, err := normalizePeerURL(raw)
	if err != nil {
		return peerView{}, &peerAddFailure{http.StatusBadRequest, "bad_address", err.Error()}
	}
	if isSSHAddress(base) && body.RemotePort != 0 {
		t, _ := parseSSHTarget(base)
		if body.RemotePort < 1 || body.RemotePort > 65535 {
			return peerView{}, &peerAddFailure{http.StatusBadRequest, "bad_address", "the ZeroDesk port is a number from 1 to 65535"}
		}
		t.Remote = body.RemotePort
		base = t.String()
	}
	token := strings.TrimSpace(body.Token)
	if token == "" && isSSHAddress(base) {
		// reached over SSH: the device's token is read there, with the same keys
		t, _ := parseSSHTarget(base)
		rctx, cancel := context.WithTimeout(ctx, sshReadyTimeout)
		tok, err := sshReadToken(rctx, t)
		cancel()
		if err != nil {
			return peerView{}, &peerAddFailure{http.StatusBadGateway, peerErrCode(err), err.Error()}
		}
		token = tok
	}
	if token == "" || len(token) > 256 {
		return peerView{}, &peerAddFailure{http.StatusBadRequest, "no_token", "enter that device's access token"}
	}
	// this device's own token never leaves it, not even to find out where it was pasted
	if s.validToken(token) {
		return peerView{}, &peerAddFailure{http.StatusBadRequest, "self", "that is this device"}
	}
	if u, err := url.Parse(base); err == nil && u.Scheme == "http" && !plainHTTPAllowed(ctx, u.Hostname()) {
		return peerView{}, &peerAddFailure{http.StatusBadRequest, peerPublicHTTP, errPublicHTTP.Error()}
	}
	wait := 6 * time.Second
	if isSSHAddress(base) {
		wait += sshReadyTimeout // the tunnel opens first
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	reach, err := s.peers.reach(ctx, base)
	var info peerInfo
	if err == nil {
		info, err = probePeer(ctx, reach, token)
	}
	if err != nil {
		if isSSHAddress(base) && !s.peers.hasURL(base) {
			s.peers.tun().stop(base) // not a device of this desktop after all
		}
		return peerView{}, &peerAddFailure{http.StatusBadGateway, peerErrCode(err), err.Error()}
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
				return peerView{}, &peerAddFailure{http.StatusInternalServerError, "", err.Error()}
			}
			return peerView{ID: p.ID, Name: name, URL: base, Platform: info.Platform, Online: true, AgentVersion: info.AgentVersion, Capabilities: info.Capabilities}, nil
		}
	}
	if len(s.peers.peers) >= 32 {
		return peerView{}, &peerAddFailure{http.StatusBadRequest, "too_many", "too many devices"}
	}
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	p := peer{ID: hex.EncodeToString(buf), Name: name, URL: base, Token: token, Platform: info.Platform}
	if err := s.peers.replaceLocked(append(append([]peer(nil), s.peers.peers...), p)); err != nil {
		return peerView{}, &peerAddFailure{http.StatusInternalServerError, "", err.Error()}
	}
	log.Printf("peers: connected %s (%s, %s)", p.Name, p.URL, p.Platform)
	return peerView{ID: p.ID, Name: p.Name, URL: p.URL, Platform: p.Platform, Online: true, AgentVersion: info.AgentVersion, Capabilities: info.Capabilities}, nil
}

func (ps *peerStore) hasURL(u string) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, p := range ps.peers {
		if p.URL == u {
			return true
		}
	}
	return false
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
			if isSSHAddress(p.URL) {
				s.peers.tun().stop(p.URL)
			}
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
// closes with it. The expiry is a timer of its own: an open terminal
// WebSocket ends on time even when no other request comes.

const peerWindowTTL = 12 * time.Hour

var peerCapRe = regexp.MustCompile(`^[a-f0-9]{32}$`)

type peerWindow struct {
	peer    string
	owner   string // the browser session that opened it
	created time.Time
	// A child window is a web app framed inside that window: its path reaches
	// only that app's /x/ session on the device (scope), never the device's
	// API, and it ends with its parent. The app's page cannot read the
	// parent's path from its own URL, so it never holds the parent's reach.
	parent string
	scope  string
}

// peerChildScopeRe: what a child window may reach, one web app session.
var peerChildScopeRe = regexp.MustCompile(`^/x/[a-f0-9]{16,64}/$`)

type peerWindows struct {
	mu     sync.Mutex
	m      map[string]peerWindow
	timers map[string]*time.Timer // each window's expiry (children end with it)
	ttl    time.Duration          // 0: peerWindowTTL (tests shorten it)
}

func (pw *peerWindows) lifetime() time.Duration {
	if pw.ttl > 0 {
		return pw.ttl
	}
	return peerWindowTTL
}

// forgetLocked drops window c's expiry timer (pw.mu held).
func (pw *peerWindows) forgetLocked(c string) {
	if t := pw.timers[c]; t != nil {
		t.Stop()
		delete(pw.timers, c)
	}
}

// open issues a capability. Windows past peerWindowTTL end here as well as on
// use, the same way a closed window does: their open connections close.
func (pw *peerWindows) open(peerID, owner string, conns *liveConns) string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	c := hex.EncodeToString(buf)
	pw.mu.Lock()
	if pw.m == nil {
		pw.m = map[string]peerWindow{}
	}
	if pw.timers == nil {
		pw.timers = map[string]*time.Timer{}
	}
	var expired []string
	for k, w := range pw.m {
		if time.Since(w.created) > pw.lifetime() {
			delete(pw.m, k)
			pw.forgetLocked(k)
			expired = append(expired, k)
		}
	}
	pw.m[c] = peerWindow{peer: peerID, owner: owner, created: time.Now()}
	// at the end of its time the window closes by itself, with what it opened
	pw.timers[c] = time.AfterFunc(pw.lifetime(), func() { pw.close(c, conns) })
	pw.mu.Unlock()
	for _, k := range expired {
		conns.closeOwner("pw:" + k)
	}
	return c
}

// child issues a capability for a web app framed in window c, reaching only scope.
func (pw *peerWindows) child(c, scope string) (string, bool) {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	k := hex.EncodeToString(buf)
	pw.mu.Lock()
	defer pw.mu.Unlock()
	parent, ok := pw.m[c]
	if !ok || parent.parent != "" || time.Since(parent.created) > pw.lifetime() {
		return "", false
	}
	pw.m[k] = peerWindow{peer: parent.peer, owner: parent.owner, created: parent.created, parent: c, scope: scope}
	return k, true
}

// get returns a live window; one past peerWindowTTL is closed, connections and
// all. A child lives only while its parent does.
func (pw *peerWindows) get(c string, conns *liveConns) (peerWindow, bool) {
	pw.mu.Lock()
	w, ok := pw.m[c]
	expired := ok && time.Since(w.created) > pw.lifetime()
	if ok && w.parent != "" {
		if _, alive := pw.m[w.parent]; !alive {
			expired = true
		}
	}
	if expired {
		delete(pw.m, c)
		pw.forgetLocked(c)
		ok = false
	}
	pw.mu.Unlock()
	if expired {
		conns.closeOwner("pw:" + c)
	}
	return w, ok
}

// close ends one window and the web apps framed in it: no new requests, and
// their open connections close.
func (pw *peerWindows) close(c string, conns *liveConns) bool {
	pw.mu.Lock()
	_, ok := pw.m[c]
	gone := []string{c}
	delete(pw.m, c)
	pw.forgetLocked(c)
	for k, w := range pw.m {
		if w.parent == c {
			delete(pw.m, k)
			gone = append(gone, k)
		}
	}
	pw.mu.Unlock()
	for _, k := range gone {
		conns.closeOwner("pw:" + k)
	}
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
			pw.forgetLocked(c)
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
	// Only a browser signed in here opens windows: a window lives as long as
	// that session, so signing out (or Sign Out All) ends it. A script with
	// the access token has no session to bind one to.
	rec, _ := sessionFrom(r)
	if rec.ID == "" && !s.noAuth {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "windows of other devices open from a signed-in browser", "code": "browser_only"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"cap": s.peerWins.open(id, rec.ID, &s.conns)})
}

// DELETE /api/peers/windows/{cap}: the window closed.
func (s *server) handlePeerWindowClose(w http.ResponseWriter, r *http.Request) {
	c := r.PathValue("cap")
	if pw, ok := s.peerWins.get(c, &s.conns); ok {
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
	pw, ok := s.peerWins.get(c, &s.conns)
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
	// what this window opens closes with it (a child's with its parent too),
	// with the session, or with the device's removal
	var done1, done2, done3 func()
	w, r, done1 = s.conns.trackAll(pw.owner, w, r)
	defer done1()
	w, r, done2 = s.conns.trackAll("pw:"+c, w, r)
	defer done2()
	if pw.parent != "" {
		w, r, done3 = s.conns.trackAll("pw:"+pw.parent, w, r)
		defer done3()
	}
	if _, still := s.peerWins.get(c, &s.conns); !still || (pw.owner != "" && s.sessions != nil && !s.sessions.has(pw.owner)) {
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
	if pw.parent == "" && rest == peerChildPath {
		cors()
		s.handlePeerWindowChild(w, r, c)
		return
	}
	scope := "/"
	if pw.parent != "" {
		// only below the app's own session: no way out of it
		for _, seg := range strings.Split(rest, "/") {
			if seg == ".." || seg == "." {
				cors()
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad path"})
				return
			}
		}
		scope = pw.scope
	}
	s.proxyToPeer(w, r, p, prefix, scope, rest)
}

// peerChildPath: asked for by the window's own page, never sent to the device.
const peerChildPath = "/.zerodesk/child"

// POST /p/<cap>/.zerodesk/child {"path":"/x/<app cap>/"}: the window frames a
// web app of its device; the app's frame gets {"base":"/p/<child>/"}.
func (s *server) handlePeerWindowChild(w http.ResponseWriter, r *http.Request, c string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST"})
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || !peerChildScopeRe.MatchString(body.Path) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path must be a web app session (/x/<cap>/)"})
		return
	}
	k, ok := s.peerWins.child(c, body.Path)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]string{"error": "window closed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"base": "/p/" + k + "/"})
}

// proxyToPeer forwards prefix+rest here to scope+rest on the device.
func (s *server) proxyToPeer(w http.ResponseWriter, r *http.Request, p peer, prefix, scope, rest string) {
	ctx, cancel := context.WithTimeout(r.Context(), sshReadyTimeout)
	base, release, err := s.peers.hold(ctx, p.URL)
	cancel()
	defer release() // after the proxied request, WebSocket or stream, ended
	if err != nil {
		log.Printf("peers: %s: %v", p.Name, err)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": p.Name + " is not reachable", "code": peerErrCode(err)})
		return
	}
	target, err := url.Parse(base)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "bad device address"})
		return
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path = scope + strings.TrimPrefix(rest, "/")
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
			if loc := h.Get("Location"); strings.HasPrefix(loc, scope) && !strings.HasPrefix(loc, "//") {
				h.Set("Location", prefix+"/"+strings.TrimPrefix(loc, scope))
			} else if strings.HasPrefix(loc, "/") {
				h.Del("Location") // outside what this window reaches
			}
			h.Set("Access-Control-Allow-Origin", "*")
			h.Set("Cross-Origin-Resource-Policy", "cross-origin")
			h.Set("Referrer-Policy", "no-referrer")
			h.Del("Access-Control-Allow-Credentials")
			// The window and anything it frames (a web app's /x/ page) sit
			// inside this desktop's opaque frame, which no frame-ancestors
			// source can name. Every answer, whatever its type (an SVG opened
			// in a tab runs scripts too), also carries this desktop's own
			// sandbox as a separate policy: browsers enforce every policy, so
			// the device's own (perhaps looser, perhaps stricter) one cannot
			// lift it, and a stricter one still applies.
			var policies []string
			for _, v := range h.Values("Content-Security-Policy") {
				if v = dropFrameAncestors(v); v != "" {
					policies = append(policies, v)
				}
			}
			h.Del("Content-Security-Policy")
			for _, v := range append(policies, peerWindowSandbox) {
				h.Add("Content-Security-Policy", v)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("peers: %s: %v", p.Name, err)
			w.Header().Set("Access-Control-Allow-Origin", "*")
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": p.Name + " is not reachable"})
		},
		FlushInterval: -1, // stream (WebSocket, event streams, downloads)
		Transport:     peerTransport(base),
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
