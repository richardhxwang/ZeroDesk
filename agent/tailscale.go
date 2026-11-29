package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The Tailscale connector (Settings › Connectors). It runs the official
// `tailscale` CLI against tailscaled:
//
//   - Sign in with an auth key: from the install-time config file
//     (connectors/tailscale.json, {"auth_key"}) or pasted in Settings. The
//     key reaches `tailscale up` as --auth-key=file:<0600 file>, never on
//     the command line, and the file's auth_key is removed once it worked.
//   - Or interactively: `tailscale up` without a key prints a login URL,
//     which Settings shows as a link that opens in the same browser; the
//     agent waits until tailscaled is Running.
//
// The agent is not root: the administrator step that installs Tailscale (or
// the first sign-in, if it was installed before) makes this user tailscaled's
// operator, so up/logout work without root afterwards.

const (
	tsFile        = "tailscale.json"
	tsCmdTimeout  = 30 * time.Second
	tsKeyTimeout  = 2 * time.Minute
	tsLoginWindow = 10 * time.Minute
	tsMaxOutput   = 256 << 10

	tsErrMissing     = "ts_missing"     // tailscale is not installed
	tsErrDaemon      = "ts_daemon"      // tailscaled does not answer
	tsErrDenied      = "ts_denied"      // this user may not change tailscaled
	tsErrKey         = "ts_key"         // the auth key was refused
	tsErrBadKey      = "ts_bad_key"     // not an auth key at all
	tsErrFailed      = "ts_failed"      // anything else tailscale said
	tsErrNoURL       = "ts_no_url"      // tailscale up printed no login URL
	tsErrUnsupported = "ts_unsupported" // no installer for this system
	tsErrSigningKey  = "ts_signing_key" // the repository key did not check out
	tsErrInstall     = "ts_install"     // the package manager failed
	tsErrSignedOut   = "ts_signed_out"  // connect needs a sign-in first
)

var (
	// auth keys: tskey-auth-…, tskey-…; OAuth client secrets (tskey-client-…)
	// may carry ?ephemeral=…&preauthorized=… options
	tsKeyRe = regexp.MustCompile(`^tskey-[A-Za-z0-9_\-]+(\?[A-Za-z0-9_=&\-]*)?$`)
	// the login URL tailscale up prints ("To authenticate, visit: …")
	tsURLRe = regexp.MustCompile(`https://[A-Za-z0-9.\-]+(?::[0-9]+)?/[A-Za-z0-9/._~%\-]*`)
)

func validTSKey(k string) bool { return len(k) >= 16 && len(k) <= 512 && tsKeyRe.MatchString(k) }

// tsConfig is connectors/tailscale.json. The installer writes only auth_key.
type tsConfig struct {
	AuthKey string `json:"auth_key,omitempty"`
}

type tailscaleConn struct {
	mu  sync.Mutex // the config file and the fields below
	dir string

	login   *tsLogin // the interactive sign-in waiting for the browser
	lastErr string   // code of the last failure, shown in Settings
	keyBusy bool     // an auth key sign-in is running
}

// tsLogin is a running `tailscale up` without a key.
type tsLogin struct {
	cancel context.CancelFunc
	done   chan struct{}
	url    string
	err    error
}

var (
	tsConnMu sync.Mutex
	tsConn   *tailscaleConn
)

func connectorTS() *tailscaleConn {
	tsConnMu.Lock()
	defer tsConnMu.Unlock()
	if tsConn == nil {
		tsConn = &tailscaleConn{dir: filepath.Join(configDir(), "connectors")}
	}
	return tsConn
}

func (t *tailscaleConn) path() string { return filepath.Join(t.dir, tsFile) }

func (t *tailscaleConn) loadLocked() tsConfig {
	var c tsConfig
	if b, err := os.ReadFile(t.path()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

// dropKeyLocked removes the stored auth key (the file goes when nothing else
// is left in it).
func (t *tailscaleConn) dropKeyLocked() {
	c := t.loadLocked()
	if c.AuthKey == "" {
		return
	}
	c.AuthKey = ""
	if c == (tsConfig{}) {
		_ = os.Remove(t.path())
		return
	}
	_ = writeJSONFile(t.path(), c)
}

// ---- running tailscale ----

func tsInstalled() bool { return onPath("tailscale") }

// tsRun runs `tailscale args…` and returns what it printed. Secrets are never
// among args (auth keys go through a file).
func tsRun(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	path, err := exec.LookPath("tailscale")
	if err != nil {
		return nil, &connError{tsErrMissing, "Tailscale is not installed"}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	out := &capBuffer{max: tsMaxOutput}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		msg := lastLine(out.String())
		if ctx.Err() != nil {
			msg = "Tailscale did not answer in time"
		}
		if msg == "" {
			msg = err.Error()
		}
		return out.Bytes(), &connError{classifyTS(out.String()), "tailscale: " + msg}
	}
	return out.Bytes(), nil
}

func classifyTS(out string) string {
	m := strings.ToLower(out)
	switch {
	case strings.Contains(m, "access denied") || strings.Contains(m, "must be root") || strings.Contains(m, "permission denied"):
		return tsErrDenied
	case strings.Contains(m, "failed to connect to local tailscale") || strings.Contains(m, "tailscaled.sock") || strings.Contains(m, "is tailscaled running") || strings.Contains(m, "connection refused"):
		return tsErrDaemon
	case strings.Contains(m, "auth key") || strings.Contains(m, "authkey") || strings.Contains(m, "invalid key") || strings.Contains(m, "key expired") || strings.Contains(m, "not valid"):
		return tsErrKey
	}
	return tsErrFailed
}

// tsStatusJSON is the part of `tailscale status --json` the connector uses.
type tsStatusJSON struct {
	BackendState string   `json:"BackendState"`
	AuthURL      string   `json:"AuthURL"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Self         *struct {
		DNSName      string   `json:"DNSName"`
		HostName     string   `json:"HostName"`
		TailscaleIPs []string `json:"TailscaleIPs"`
	} `json:"Self"`
	CurrentTailnet *struct {
		Name           string `json:"Name"`
		MagicDNSSuffix string `json:"MagicDNSSuffix"`
	} `json:"CurrentTailnet"`
}

// tsState is what Settings shows of tailscaled. Signed in (the account) and
// running (the tunnel) are separate: a node stopped with `tailscale down`
// keeps its login but carries no traffic until it is brought up again.
type tsState struct {
	Backend   string   `json:"backend"` // NeedsLogin, Running, Stopped, Starting, NeedsMachineAuth, …
	LoggedIn  bool     `json:"logged_in"`
	Running   bool     `json:"running"` // the tunnel is up (Running or Starting)
	Tailnet   string   `json:"tailnet,omitempty"`
	DNSName   string   `json:"dns_name,omitempty"`
	Addresses []string `json:"addresses,omitempty"` // 100.x first
	AuthURL   string   `json:"-"`
}

func parseTSStatus(b []byte) (tsState, error) {
	var j tsStatusJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return tsState{}, &connError{tsErrFailed, "tailscale: unexpected answer to status"}
	}
	st := tsState{Backend: j.BackendState, AuthURL: j.AuthURL}
	ips := j.TailscaleIPs
	if j.Self != nil {
		st.DNSName = strings.TrimSuffix(j.Self.DNSName, ".")
		if len(ips) == 0 {
			ips = j.Self.TailscaleIPs
		}
	}
	for _, ip := range ips { // IPv4 (100.64/10) before IPv6
		if strings.Contains(ip, ".") {
			st.Addresses = append([]string{ip}, st.Addresses...)
		} else {
			st.Addresses = append(st.Addresses, ip)
		}
	}
	if j.CurrentTailnet != nil {
		st.Tailnet = j.CurrentTailnet.Name
	}
	// tailscaled reports Stopped only for a node that has a login (one
	// without is NeedsLogin), whether or not it still lists the tailnet
	st.Running = st.Backend == "Running" || st.Backend == "Starting"
	st.LoggedIn = st.Running || st.Backend == "Stopped"
	return st, nil
}

// tsStatus asks tailscaled. Status needs no operator rights.
func tsStatus(ctx context.Context) (tsState, error) {
	out, err := tsRun(ctx, 10*time.Second, "status", "--json")
	if err != nil {
		// `status` exits non-zero while logged out but still prints JSON
		if st, perr := parseTSStatus(out); perr == nil && st.Backend != "" {
			return st, nil
		}
		return tsState{}, err
	}
	return parseTSStatus(out)
}

// upWithKey signs in with an auth key, through a 0600 file.
func (t *tailscaleConn) upWithKey(ctx context.Context, key string) error {
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(t.dir, ".tskey-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(key)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o600)
	}
	if err != nil {
		return err
	}
	_, err = tsRun(ctx, tsKeyTimeout, "up", "--auth-key=file:"+f.Name(), "--timeout=90s")
	if err != nil {
		return &connError{errCode(err, tsErrFailed), redact(err.Error(), key)}
	}
	return nil
}

// startInteractive starts `tailscale up` without a key and waits until it
// printed the login URL, tailscaled is Running, or it failed.
func (t *tailscaleConn) startInteractive() (*tsLogin, error) {
	t.mu.Lock()
	if l := t.login; l != nil {
		select {
		case <-l.done:
		default:
			t.mu.Unlock()
			return l, nil // already waiting
		}
	}
	path, err := exec.LookPath("tailscale")
	if err != nil {
		t.mu.Unlock()
		return nil, &connError{tsErrMissing, "Tailscale is not installed"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), tsLoginWindow)
	l := &tsLogin{cancel: cancel, done: make(chan struct{})}
	t.login = l
	t.mu.Unlock()

	cmd := exec.CommandContext(ctx, path, "up", "--timeout="+tsLoginWindow.String())
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	cmd.WaitDelay = 2 * time.Second
	urlCh := make(chan struct{}, 1)
	out := &capBuffer{max: tsMaxOutput}
	go func() { // read the output for the login URL
		buf := make([]byte, 4096)
		for {
			n, rerr := pr.Read(buf)
			if n > 0 {
				out.Write(buf[:n])
				if u := tsURLRe.FindString(out.String()); u != "" {
					t.mu.Lock()
					if l.url == "" {
						l.url = u
						select {
						case urlCh <- struct{}{}:
						default:
						}
					}
					t.mu.Unlock()
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	if err := cmd.Start(); err != nil {
		cancel()
		pw.Close()
		close(l.done)
		return nil, &connError{tsErrFailed, err.Error()}
	}
	go func() {
		werr := cmd.Wait()
		pw.Close()
		// read before cancel(): after it ctx.Err() is never nil, and a
		// tailscale that failed by itself (access denied, …) would pass
		// for a sign-in ended on purpose
		ended := ctx.Err()
		cancel()
		t.mu.Lock()
		if werr != nil && ended == nil {
			l.err = &connError{classifyTS(out.String()), "tailscale: " + lastLine(out.String())}
		}
		t.mu.Unlock()
		close(l.done)
	}()
	// a URL from tailscaled's status works too (a page reloaded meanwhile)
	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	deadline := time.After(20 * time.Second)
	for {
		select {
		case <-urlCh:
			return l, nil
		case <-l.done:
			t.mu.Lock()
			err := l.err
			t.mu.Unlock()
			return l, err
		case <-poll.C:
			if st, err := tsStatus(context.Background()); err == nil {
				if st.Backend == "Running" {
					return l, nil
				}
				if st.AuthURL != "" {
					t.mu.Lock()
					if l.url == "" {
						l.url = st.AuthURL
					}
					t.mu.Unlock()
					return l, nil
				}
			}
		case <-deadline:
			return l, &connError{tsErrNoURL, "tailscale up printed no login URL"}
		}
	}
}

// cancelLogin ends a waiting interactive sign-in.
func (t *tailscaleConn) cancelLogin() {
	t.mu.Lock()
	l := t.login
	t.login = nil
	t.mu.Unlock()
	if l != nil {
		l.cancel()
		<-l.done
	}
}

// pendingLogin: the login URL while a sign-in waits for the browser.
func (t *tailscaleConn) pendingLogin() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	l := t.login
	if l == nil {
		return "", false
	}
	select {
	case <-l.done:
		return "", false
	default:
		return l.url, true
	}
}

// setOperator lets this user run tailscale up/logout (and starts tailscaled
// if it is not running). Inside an administrator window.
func setTSOperator(ctx context.Context) error {
	_ = enableService(ctx, "tailscaled", "tailscale")
	// tailscaled may take a moment to open its socket after starting
	var err error
	for i := 0; i < 10; i++ {
		if err = sudoRun(ctx, "tailscale", "set", "--operator="+currentUsername()); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return err
}

// consumeInstallKey signs in with the auth key the installer left in
// tailscale.json: at start, then every 5 minutes while the network or
// tailscaled is not ready (at most an hour). A key that was refused, or one
// no longer needed (already signed in), is removed.
func (t *tailscaleConn) consumeInstallKey(ctx context.Context) {
	for attempt := 0; attempt < 13; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Minute):
			}
		}
		done := t.tryInstallKey(ctx)
		if done {
			return
		}
	}
}

// tryInstallKey makes one attempt; true when there is nothing left to do.
func (t *tailscaleConn) tryInstallKey(ctx context.Context) bool {
	t.mu.Lock()
	key := t.loadLocked().AuthKey
	if key == "" || t.keyBusy {
		t.mu.Unlock()
		return true
	}
	t.keyBusy = true
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.keyBusy = false
		t.mu.Unlock()
	}()
	if !validTSKey(key) {
		t.finishKey(&connError{tsErrBadKey, "the saved Tailscale auth key is not one"})
		return true
	}
	if !tsInstalled() {
		if !sudoWithoutPassword(ctx) {
			return true // waits for Install in Settings, which uses the key
		}
		prep, err := prepareTailscale(ctx, tsInstallPlanFor())
		if err == nil {
			err = withAdmin(ctx, "", func() error { return installTailscale(ctx, prep) })
		}
		if err != nil {
			t.setErr(errCode(err, tsErrInstall))
			log.Printf("tailscale: install for the saved auth key: %v", err)
			return false
		}
	}
	if st, err := tsStatus(ctx); err == nil && st.LoggedIn && st.Running {
		t.finishKey(nil) // signed in and up already: the key is not needed
		return true
	}
	// signed in but stopped: `tailscale up` with the key brings the node up
	// (tailscale uses the key only if the login no longer holds); the key
	// stays until that worked
	err := t.upWithKey(ctx, key)
	if errCode(err, "") == tsErrDenied || errCode(err, "") == tsErrDaemon {
		if sudoWithoutPassword(ctx) {
			if aerr := withAdmin(ctx, "", func() error { return setTSOperator(ctx) }); aerr == nil {
				err = t.upWithKey(ctx, key)
			}
		}
	}
	switch errCode(err, "") {
	case "":
		t.finishKey(nil)
		return true
	case tsErrKey:
		t.finishKey(err)
		return true
	}
	t.setErr(errCode(err, tsErrFailed))
	log.Printf("tailscale: sign-in with the saved auth key: %v", err)
	return errCode(err, "") == tsErrDenied && !sudoWithoutPassword(ctx) // waits for Settings
}

func (t *tailscaleConn) finishKey(err error) {
	t.mu.Lock()
	t.dropKeyLocked()
	t.lastErr = ""
	if err != nil {
		t.lastErr = errCode(err, tsErrFailed)
	}
	t.mu.Unlock()
	if err != nil {
		log.Printf("tailscale: the saved auth key was not used: %v", err)
	} else {
		log.Printf("tailscale: signed in with the saved auth key")
	}
}

func (t *tailscaleConn) setErr(code string) {
	t.mu.Lock()
	t.lastErr = code
	t.mu.Unlock()
}

// ---- HTTP ----

type tsStatusOut struct {
	Installed  bool     `json:"installed"`
	Install    string   `json:"install,omitempty"` // how Install would install it here, "" when not offered
	Daemon     bool     `json:"daemon"`            // tailscaled answers
	State      *tsState `json:"state,omitempty"`
	LoginURL   string   `json:"login_url,omitempty"` // a sign-in waits for the browser
	Pending    bool     `json:"pending"`
	KeyWaiting bool     `json:"key_waiting"` // an install-time auth key is waiting
	Error      string   `json:"error,omitempty"`
}

func (t *tailscaleConn) status(ctx context.Context) tsStatusOut {
	out := tsStatusOut{Installed: tsInstalled()}
	if !out.Installed {
		out.Install = tsInstallPlanFor().kind
	} else if st, err := tsStatus(ctx); err == nil {
		out.Daemon = true
		out.State = &st
		if !st.LoggedIn {
			if u, ok := t.pendingLogin(); ok {
				out.Pending = true
				out.LoginURL = u
				if out.LoginURL == "" {
					out.LoginURL = st.AuthURL
				}
			}
		} else {
			t.cancelLoginIfDone()
		}
	}
	t.mu.Lock()
	out.KeyWaiting = t.loadLocked().AuthKey != ""
	out.Error = t.lastErr
	t.mu.Unlock()
	return out
}

// cancelLoginIfDone ends the waiting `tailscale up` once signed in (it exits
// by itself, this only tidies up).
func (t *tailscaleConn) cancelLoginIfDone() {
	t.mu.Lock()
	l := t.login
	t.login = nil
	t.mu.Unlock()
	if l != nil {
		go func() {
			select {
			case <-l.done:
			case <-time.After(5 * time.Second):
				l.cancel()
			}
		}()
	}
}

// GET /api/connectors/tailscale
func (s *server) handleTSStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, connectorTS().status(r.Context()))
}

// POST /api/connectors/tailscale/login {auth_key?, password?}: sign in with
// the key (pasted now or saved by the installer), else start an interactive
// sign-in and answer with its login URL. When this user is not yet
// tailscaled's operator, the password makes it one first.
func (s *server) handleTSLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AuthKey  string `json:"auth_key"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	t := connectorTS()
	key := strings.TrimSpace(body.AuthKey)
	fromFile := false
	if key == "" {
		t.mu.Lock()
		key = t.loadLocked().AuthKey
		t.mu.Unlock()
		fromFile = key != ""
	}
	if key != "" && !validTSKey(key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a Tailscale auth key (it starts with tskey-)", "code": tsErrBadKey})
		return
	}
	if !tsInstalled() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Tailscale is not installed", "code": tsErrMissing})
		return
	}
	attempt := func() error {
		if key != "" {
			return t.upWithKey(r.Context(), key)
		}
		_, err := t.startInteractive()
		return err
	}
	err := attempt()
	if c := errCode(err, ""); c == tsErrDenied || c == tsErrDaemon {
		t.cancelLogin()
		err = withAdmin(r.Context(), body.Password, func() error { return setTSOperator(r.Context()) })
		if err == nil {
			err = attempt()
		}
	}
	if err != nil {
		if fromFile && errCode(err, "") == tsErrKey {
			t.finishKey(err)
		}
		status := http.StatusBadGateway
		switch errCode(err, "") {
		case tsErrKey, tsErrBadKey:
			status = http.StatusBadRequest
		case tsErrMissing:
			status = http.StatusConflict
		}
		writeConnError(w, status, err, tsErrFailed)
		return
	}
	if key != "" {
		if fromFile {
			t.finishKey(nil)
		}
		t.setErr("")
		log.Printf("tailscale: signed in with an auth key")
	}
	writeJSON(w, http.StatusOK, t.status(r.Context()))
}

// bringUp starts the tunnel of a node that is signed in but stopped. A bare
// `tailscale up` (no flags) only switches it on and keeps every other
// setting; with flags it would compare all of them.
func bringUpTS(ctx context.Context) error {
	_, err := tsRun(ctx, tsCmdTimeout, "up")
	return err
}

// POST /api/connectors/tailscale/up {password?}: connect a stopped node.
func (s *server) handleTSUp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	t := connectorTS()
	if !tsInstalled() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Tailscale is not installed", "code": tsErrMissing})
		return
	}
	if st, err := tsStatus(r.Context()); err == nil && !st.LoggedIn {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Tailscale is signed out", "code": tsErrSignedOut})
		return
	}
	err := bringUpTS(r.Context())
	if c := errCode(err, ""); c == tsErrDenied || c == tsErrDaemon {
		err = withAdmin(r.Context(), body.Password, func() error { return setTSOperator(r.Context()) })
		if err == nil {
			err = bringUpTS(r.Context())
		}
	}
	if err != nil {
		writeConnError(w, http.StatusBadGateway, err, tsErrFailed)
		return
	}
	t.mu.Lock()
	if t.loadLocked().AuthKey != "" && !t.keyBusy {
		t.dropKeyLocked() // up now: an install-time key is not needed
	}
	t.lastErr = ""
	t.mu.Unlock()
	log.Printf("tailscale: connected")
	writeJSON(w, http.StatusOK, t.status(r.Context()))
}

// POST /api/connectors/tailscale/cancel: stop waiting for the browser.
func (s *server) handleTSCancel(w http.ResponseWriter, r *http.Request) {
	t := connectorTS()
	t.cancelLogin()
	writeJSON(w, http.StatusOK, t.status(r.Context()))
}

// POST /api/connectors/tailscale/logout {password?}
func (s *server) handleTSLogout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	t := connectorTS()
	t.cancelLogin()
	_, err := tsRun(r.Context(), tsCmdTimeout, "logout")
	if errCode(err, "") == tsErrDenied {
		err = withAdmin(r.Context(), body.Password, func() error {
			if err := setTSOperator(r.Context()); err != nil {
				return err
			}
			_, err := tsRun(r.Context(), tsCmdTimeout, "logout")
			return err
		})
	}
	if err != nil {
		writeConnError(w, http.StatusBadGateway, err, tsErrFailed)
		return
	}
	log.Printf("tailscale: signed out")
	writeJSON(w, http.StatusOK, t.status(r.Context()))
}
