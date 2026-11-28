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

// saveLocked writes the list (tokens inside) readable by this user only.
func (ps *peerStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(ps.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(ps.peers, "", "  ")
	if err != nil {
		return err
	}
	tmp := ps.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, ps.path)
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

var peerClient = &http.Client{Timeout: 4 * time.Second}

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
	var sess struct {
		Hostname string `json:"hostname"`
	}
	if err := peerGet(ctx, base, token, "/api/session", &sess); err == nil {
		info.Hostname = sess.Hostname
	}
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
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	info, err := probePeer(ctx, base, token)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error(), "code": peerErrCode(err)})
		return
	}
	if s.validToken(token) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is this device", "code": "self"})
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
			s.peers.peers[i].Token, s.peers.peers[i].Name, s.peers.peers[i].Platform = token, name, info.Platform
			if err := s.peers.saveLocked(); err != nil {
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
	s.peers.peers = append(s.peers.peers, p)
	if err := s.peers.saveLocked(); err != nil {
		s.peers.peers = s.peers.peers[:len(s.peers.peers)-1]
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
			s.peers.peers[i].Name = name
			if err := s.peers.saveLocked(); err != nil {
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
			s.peers.peers = append(s.peers.peers[:i], s.peers.peers[i+1:]...)
			if err := s.peers.saveLocked(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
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

// handlePeerProxy forwards /d/<id>/<rest> to that device's /<rest>,
// WebSockets included.
func (s *server) handlePeerProxy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !peerIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	p, ok := s.peers.get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such device"})
		return
	}
	target, err := url.Parse(p.URL)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "bad device address"})
		return
	}
	prefix := "/d/" + id
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	if rest == "" {
		// /d/<id> → /d/<id>/ so relative asset paths resolve under the prefix
		http.Redirect(w, r, prefix+"/", http.StatusFound)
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
			res.Header.Del("Set-Cookie") // the other device's sign-in stays there
			if loc := res.Header.Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") {
				res.Header.Set("Location", prefix+loc)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("peers: %s: %v", p.Name, err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": p.Name + " is not reachable"})
		},
		FlushInterval: -1, // stream (WebSocket, event streams, downloads)
	}
	rp.ServeHTTP(w, r)
}
