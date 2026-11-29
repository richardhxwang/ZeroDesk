package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Cloudflare Tunnel connector (Settings › Connectors). The user creates
// a tunnel in their own Cloudflare dashboard and pastes its token here (or
// gives it to the installer, which writes connectors/cloudflare-tunnel.json,
// {"token"}). The agent runs `cloudflared tunnel --no-autoupdate run` as its
// child with the token in TUNNEL_TOKEN (never on the command line),
// restarted with backoff, and stopped on removal or exit.
//
// The tunnel's public hostname is set in the dashboard to point at
// http://localhost:<port>; the user enters that hostname here too, and it is
// added to Settings › General › Names so ZeroDesk answers to it.
//
// Quick tunnels (trycloudflare.com) are not offered: they are blocked in
// some networks and have no fixed name.

const (
	cfFile       = "cloudflare-tunnel.json"
	cfMaxBackoff = 5 * time.Minute

	cfErrBadToken    = "cf_bad_token"   // not a tunnel token
	cfErrToken       = "cf_token"       // Cloudflare refused the token
	cfErrMissing     = "cf_missing"     // cloudflared is not installed
	cfErrExited      = "cf_exited"      // cloudflared stopped; restarting
	cfErrHostname    = "cf_hostname"    // not a host name
	cfErrUnsupported = "cf_unsupported" // no installer for this system
	cfErrSigningKey  = "cf_signing_key" // the repository key or checksum did not check out
	cfErrInstall     = "cf_install"     // the package manager failed
	cfErrNotSetUp    = "cf_not_set_up"  // no token yet
)

var (
	cfUUIDRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	cfHostnameRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

	// replaced in tests
	cfBackoffStart = 2 * time.Second
)

// cfConfig is connectors/cloudflare-tunnel.json. The installer writes only
// token.
type cfConfig struct {
	Token    string `json:"token"`
	Hostname string `json:"hostname,omitempty"`
}

// cfTokenInfo is what a tunnel token holds: base64 of
// {"a": account tag, "t": tunnel id, "s": secret}.
type cfTokenInfo struct {
	Account string `json:"a"`
	Tunnel  string `json:"t"`
	Secret  string `json:"s"`
}

func parseCFToken(tok string) (cfTokenInfo, bool) {
	tok = strings.TrimSpace(tok)
	if len(tok) < 40 || len(tok) > 4096 {
		return cfTokenInfo{}, false
	}
	var raw []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if raw, err = enc.DecodeString(tok); err == nil {
			break
		}
	}
	if err != nil {
		return cfTokenInfo{}, false
	}
	var info cfTokenInfo
	if json.Unmarshal(raw, &info) != nil || info.Account == "" || info.Secret == "" || !cfUUIDRe.MatchString(info.Tunnel) {
		return cfTokenInfo{}, false
	}
	return info, true
}

func validHostname(h string) bool {
	return len(h) <= 253 && cfHostnameRe.MatchString(h) && net.ParseIP(h) == nil
}

type cfTunnel struct {
	mu  sync.Mutex
	dir string
	s   *server // for Settings › General › Names

	cancel context.CancelFunc
	done   chan struct{}

	running     bool
	connections int
	since       time.Time
	restarts    int
	lastErr     string
}

var (
	cfConnMu sync.Mutex
	cfConn   *cfTunnel
)

func connectorCF() *cfTunnel {
	cfConnMu.Lock()
	defer cfConnMu.Unlock()
	if cfConn == nil {
		cfConn = &cfTunnel{dir: filepath.Join(configDir(), "connectors")}
	}
	return cfConn
}

func (c *cfTunnel) path() string { return filepath.Join(c.dir, cfFile) }

func (c *cfTunnel) load() (cfConfig, bool) {
	var cfg cfConfig
	b, err := os.ReadFile(c.path())
	if err != nil || json.Unmarshal(b, &cfg) != nil || cfg.Token == "" {
		return cfConfig{}, false
	}
	return cfg, true
}

func (c *cfTunnel) store(cfg cfConfig) error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	return writeJSONFile(c.path(), cfg)
}

func cfInstalled() bool { return onPath("cloudflared") }

// start runs cloudflared when a token is set (at agent start).
func (c *cfTunnel) start(s *server) {
	c.mu.Lock()
	c.s = s
	c.mu.Unlock()
	if cfg, ok := c.load(); ok {
		if _, valid := parseCFToken(cfg.Token); valid {
			if cfg.Hostname != "" && s != nil && s.hosts != nil {
				c.addName(cfg.Hostname) // the installer's file, or an older Names list
			}
			c.run()
		}
	}
}

func (c *cfTunnel) run() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel, c.done = cancel, make(chan struct{})
	c.restarts, c.lastErr = 0, ""
	go c.supervise(ctx, c.done)
}

func (c *cfTunnel) stop() {
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	c.cancel, c.done = nil, nil
	c.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// supervise keeps cloudflared running: restarted with backoff (2 s doubling
// to 5 min, back to 2 s after a run of a few minutes).
func (c *cfTunnel) supervise(ctx context.Context, done chan struct{}) {
	defer close(done)
	backoff := cfBackoffStart
	for ctx.Err() == nil {
		cfg, ok := c.load()
		if !ok {
			return
		}
		began := time.Now()
		code := c.runOnce(ctx, cfg.Token)
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		c.running, c.connections = false, 0
		c.restarts++
		c.lastErr = code
		c.mu.Unlock()
		if time.Since(began) > 3*time.Minute {
			backoff = cfBackoffStart
		}
		log.Printf("cloudflared: stopped (%s); again in %s", code, backoff)
		if !sleepCtx(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, cfMaxBackoff)
	}
}

// cfEnv: this agent's environment without TUNNEL_ settings of its own, plus
// the token.
func cfEnv(token string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TUNNEL_") {
			env = append(env, kv)
		}
	}
	return append(env, "TUNNEL_TOKEN="+token)
}

// runOnce runs cloudflared until it exits or ctx ends, and returns why it
// stopped as a code.
func (c *cfTunnel) runOnce(ctx context.Context, token string) string {
	path, err := exec.LookPath("cloudflared")
	if err != nil {
		return cfErrMissing
	}
	cmd := exec.CommandContext(ctx, path, "tunnel", "--no-autoupdate", "run")
	cmd.Env = cfEnv(token)
	cmd.Dir = c.dir
	sshProcAttr(cmd) // its own process group, SIGTERM when the agent dies
	cmd.Cancel = func() error {
		killProcessGroup(cmd.Process.Pid)
		return nil
	}
	cmd.WaitDelay = 5 * time.Second
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		return cfErrMissing
	}
	c.mu.Lock()
	c.running, c.connections, c.since = true, 0, time.Now()
	c.mu.Unlock()
	code := cfErrExited
	var codeMu sync.Mutex
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 64<<10)
		for sc.Scan() {
			line := redact(sc.Text(), token)
			switch cfLineKind(line) {
			case "connected":
				c.mu.Lock()
				c.connections++
				c.lastErr = ""
				c.mu.Unlock()
			case "disconnected":
				c.mu.Lock()
				if c.connections > 0 {
					c.connections--
				}
				c.mu.Unlock()
			case "token":
				codeMu.Lock()
				code = cfErrToken
				codeMu.Unlock()
				c.mu.Lock()
				c.lastErr = cfErrToken
				c.mu.Unlock()
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	_ = cmd.Wait()
	pw.Close()
	<-scanned
	codeMu.Lock()
	defer codeMu.Unlock()
	return code
}

// cfLineKind reads one line of cloudflared's log.
func cfLineKind(line string) string {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "unregistered tunnel connection") || strings.Contains(l, "connection terminated"):
		return "disconnected"
	case strings.Contains(l, "registered tunnel connection"):
		return "connected"
	case strings.Contains(l, "unauthorized") || strings.Contains(l, "invalid tunnel secret") || strings.Contains(l, "provided tunnel token is not valid") || strings.Contains(l, "tunnel not found") || strings.Contains(l, "failed to get tunnel"):
		return "token"
	}
	return ""
}

// addName / dropName keep the tunnel's hostname in Settings › General › Names.
func (c *cfTunnel) addName(h string) {
	c.mu.Lock()
	s := c.s
	c.mu.Unlock()
	if s == nil || s.hosts == nil || h == "" {
		return
	}
	list := s.hosts.list()
	if !slices.Contains(list, h) {
		if err := s.hosts.set(append(list, h)); err != nil {
			log.Printf("cloudflared: could not add %s to the names: %v", h, err)
		}
	}
}

func (c *cfTunnel) dropName(h string) {
	c.mu.Lock()
	s := c.s
	c.mu.Unlock()
	if s == nil || s.hosts == nil || h == "" {
		return
	}
	list := s.hosts.list()
	if i := slices.Index(list, h); i >= 0 {
		_ = s.hosts.set(slices.Delete(list, i, i+1))
	}
}

// ---- HTTP ----

type cfStatusOut struct {
	Installed   bool   `json:"installed"`
	Install     string `json:"install,omitempty"`
	Configured  bool   `json:"configured"`
	Tunnel      string `json:"tunnel,omitempty"` // the tunnel id (not secret)
	Hostname    string `json:"hostname,omitempty"`
	Service     string `json:"service"` // what the hostname points at in the dashboard
	Running     bool   `json:"running"`
	Connections int    `json:"connections"`
	Error       string `json:"error,omitempty"`
}

func (c *cfTunnel) status() cfStatusOut {
	out := cfStatusOut{Installed: cfInstalled(), Service: "http://localhost:" + strconv.Itoa(listenPort())}
	if !out.Installed {
		out.Install = cfInstallPlanFor().kind
	}
	if cfg, ok := c.load(); ok {
		out.Configured = true
		out.Hostname = cfg.Hostname
		if info, valid := parseCFToken(cfg.Token); valid {
			out.Tunnel = strings.ToLower(info.Tunnel)
		} else {
			out.Error = cfErrBadToken
		}
	}
	c.mu.Lock()
	out.Running, out.Connections = c.running && c.cancel != nil, c.connections
	if out.Error == "" {
		out.Error = c.lastErr
	}
	c.mu.Unlock()
	if !out.Installed && out.Configured && out.Error == "" {
		out.Error = cfErrMissing
	}
	return out
}

// GET /api/connectors/cloudflare-tunnel
func (s *server) handleCFStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, connectorCF().status())
}

// PUT /api/connectors/cloudflare-tunnel {token, hostname?}
func (s *server) handleCFConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	token := strings.TrimSpace(body.Token)
	if _, ok := parseCFToken(token); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a Cloudflare Tunnel token", "code": cfErrBadToken})
		return
	}
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(body.Hostname)), ".")
	if host != "" && !validHostname(host) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a host name", "code": cfErrHostname})
		return
	}
	c := connectorCF()
	c.mu.Lock()
	c.s = s
	c.mu.Unlock()
	c.stop()
	prev, _ := c.load()
	if host == "" {
		host = prev.Hostname
	}
	if err := c.store(cfConfig{Token: token, Hostname: host}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if prev.Hostname != "" && prev.Hostname != host {
		c.dropName(prev.Hostname)
	}
	c.addName(host)
	c.run()
	log.Printf("cloudflared: tunnel token set")
	writeJSON(w, http.StatusOK, c.status())
}

// PUT /api/connectors/cloudflare-tunnel/hostname {hostname}
func (s *server) handleCFHostname(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(body.Hostname)), ".")
	if host != "" && !validHostname(host) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a host name", "code": cfErrHostname})
		return
	}
	c := connectorCF()
	c.mu.Lock()
	c.s = s
	c.mu.Unlock()
	cfg, ok := c.load()
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "add a tunnel token first", "code": cfErrNotSetUp})
		return
	}
	prev := cfg.Hostname
	cfg.Hostname = host
	if err := c.store(cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if prev != "" && prev != host {
		c.dropName(prev)
	}
	c.addName(host)
	writeJSON(w, http.StatusOK, c.status())
}

// DELETE /api/connectors/cloudflare-tunnel: stop cloudflared, forget the
// token, and take the hostname out of the names.
func (s *server) handleCFDisconnect(w http.ResponseWriter, r *http.Request) {
	c := connectorCF()
	c.mu.Lock()
	c.s = s
	c.mu.Unlock()
	c.stop()
	cfg, _ := c.load()
	if err := os.Remove(c.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	c.dropName(cfg.Hostname)
	c.mu.Lock()
	c.lastErr, c.running, c.connections = "", false, 0
	c.mu.Unlock()
	log.Printf("cloudflared: tunnel removed")
	writeJSON(w, http.StatusOK, c.status())
}
