package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SSH links: a device that is not on this network, reached through an SSH
// tunnel this agent keeps itself. The peer's address stays
// ssh://user@host:port (plus ?zerodesk=<port> when that device's ZeroDesk
// does not listen on 8686); requests go to the local end of the tunnel,
// http://127.0.0.1:<free port>, which the system ssh client forwards to
// 127.0.0.1:<zerodesk port> on that device. The other ZeroDesk sees a
// request from its own loopback address, which its Host rule accepts.
//
// ssh runs with BatchMode: it uses this user's keys, agent and known_hosts
// and never asks anything. An unknown host key or a refused key ends it
// with an error the page shows in the user's language.

const (
	sshDefaultPort    = 22
	sshZeroDeskPort   = 8686
	sshMaxStderr      = 8 << 10
	sshRestartBackoff = 30 * time.Second
)

// Timings; tests shorten them.
var (
	sshReadyTimeout = 20 * time.Second
	sshIdleStop     = 15 * time.Minute
	sshIdleCheck    = time.Minute
	sshRestartDelay = time.Second
	sshRetryFailed  = 3 * time.Second // a failed start is retried no sooner than this
)

// Codes of SSH failures (peerError codes, turned into sentences by the page).
const (
	sshErrMissing  = "ssh_missing"     // no ssh client on this machine
	sshErrNoToken  = "ssh_no_token"    // signed in, but that account has no ZeroDesk token
	sshErrHostKey  = "ssh_host_key"    // host key unknown or changed
	sshErrAuth     = "ssh_auth"        // the key was not accepted
	sshErrUnreach  = "ssh_unreachable" // no SSH answer at that address
	sshErrFailed   = "ssh_failed"      // anything else
	sshErrInternal = "ssh_bind"        // the local port was taken meanwhile: retried
)

type sshTarget struct {
	User   string
	Host   string
	Port   int // SSH port
	Remote int // ZeroDesk's port on that device
}

var (
	// user names and host names: nothing that ssh could read as an option
	// (no leading '-'), a space, '@', '%' or a shell character
	sshUserRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	sshHostRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
)

func isSSHAddress(raw string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "ssh://")
}

// parseSSHTarget reads ssh://[user@]host[:port][?zerodesk=<port>].
func parseSSHTarget(raw string) (sshTarget, error) {
	bad := func(why string) (sshTarget, error) {
		return sshTarget{}, fmt.Errorf("not an SSH address (%s): use ssh://user@host or ssh://user@host:2222", why)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "ssh") || u.Host == "" {
		return bad("format")
	}
	if (u.Path != "" && u.Path != "/") || u.Fragment != "" || u.Opaque != "" {
		return bad("path")
	}
	t := sshTarget{Port: sshDefaultPort, Remote: sshZeroDeskPort}
	if u.User != nil {
		if _, has := u.User.Password(); has {
			return bad("password")
		}
		t.User = u.User.Username()
		if !sshUserRe.MatchString(t.User) {
			return bad("user name")
		}
	}
	t.Host = u.Hostname()
	if ip := net.ParseIP(t.Host); ip != nil {
		t.Host = ip.String()
	} else if !sshHostRe.MatchString(t.Host) || len(t.Host) > 253 {
		return bad("host name")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return bad("port")
		}
		t.Port = n
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return bad("query")
	}
	for k := range q {
		if k != "zerodesk" {
			return bad("query")
		}
	}
	if v := q.Get("zerodesk"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return bad("ZeroDesk port")
		}
		t.Remote = n
	}
	return t, nil
}

// String is the canonical address, as stored in peers.json.
func (t sshTarget) String() string {
	s := "ssh://"
	if t.User != "" {
		s += t.User + "@"
	}
	s += net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	if t.Remote != sshZeroDeskPort {
		s += "?zerodesk=" + strconv.Itoa(t.Remote)
	}
	return s
}

// args for the ssh client: a local forward and nothing else. Everything
// that came from the browser has passed parseSSHTarget, and the host comes
// after "--", so none of it can be read as an option.
func (t sshTarget) args(local string) []string {
	a := []string{
		"-N", "-T",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=10",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
		"-o", "PermitLocalCommand=no",
		"-o", "ForwardAgent=no",
		"-o", "ForwardX11=no",
		"-L", local + ":127.0.0.1:" + strconv.Itoa(t.Remote),
		"-p", strconv.Itoa(t.Port),
	}
	if t.User != "" {
		a = append(a, "-l", t.User)
	}
	return append(a, "--", t.Host)
}

// sshTokenCommand prints ZeroDesk's access token for the account ssh signs
// in as (the remote shell expands $HOME). It is a fixed string: nothing from
// the browser is part of it.
const sshTokenCommand = `cat -- "$HOME/.config/zerodesk/token"`

var sshTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,256}$`)

// errSSHNoToken: signed in, but that account has no ZeroDesk token (ZeroDesk
// runs as another user there, or is not installed).
var errSSHNoToken = errors.New("signed in, but that account has no ZeroDesk access token: sign in as the user ZeroDesk runs as, or enter the token")

// readToken signs in to the device with the same options as a tunnel and
// reads ZeroDesk's access token there, so a device reached over SSH needs
// nothing copied by hand. The token is read from ssh's output only.
var sshReadToken = func(ctx context.Context, t sshTarget) (string, error) {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return "", &peerError{sshErrMissing, errors.New("this machine has no ssh client (install openssh-client)")}
	}
	args := t.args("")
	// the same options, without the forward: run one fixed command instead
	keep := args[:0:0]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-N", "-T":
			continue
		case "-L":
			i++
			continue
		case "-o":
			if strings.HasPrefix(args[i+1], "ExitOnForwardFailure") {
				i++
				continue
			}
		}
		keep = append(keep, args[i])
	}
	cmd := exec.CommandContext(ctx, path, append(append([]string{"-T"}, keep...), sshTokenCommand)...)
	stderr := &capBuffer{max: sshMaxStderr}
	var out capBuffer
	out.max = 1024
	cmd.Stdout, cmd.Stderr = &out, stderr
	sshProcAttr(cmd)
	if err := cmd.Run(); err != nil {
		// 255 is ssh's own failure; any other status is the command's (no token file)
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() == 255 || ctx.Err() != nil {
			return "", classifySSH(stderr.String())
		}
		return "", &peerError{sshErrNoToken, errSSHNoToken}
	}
	tok := strings.TrimSpace(out.String())
	if !sshTokenRe.MatchString(tok) {
		return "", &peerError{sshErrNoToken, errSSHNoToken}
	}
	return tok, nil
}

// ---- the tunnels ----

type sshRun struct {
	local string // 127.0.0.1:<port>
	cmd   *exec.Cmd
	ready chan struct{} // closed when the tunnel is up or failed
	done  chan struct{} // closed when ssh has exited (or never started)
	err   error         // why it failed; set before ready closes
	up    bool
	ended time.Time
}

func (r *sshRun) finished() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

type sshTunnel struct {
	key      string
	target   sshTarget
	cur      *sshRun
	lastUse  time.Time // the last request through it began or ended
	active   int       // requests through it still open (a terminal's WebSocket, a download)
	stopped  bool
	starts   int
	deaths   int // deaths in a row soon after coming up: the restart waits longer
	upSince  time.Time
	restarts bool // a restart is scheduled
}

// idle: nothing open through it, and nothing asked for it in stop
// (ts.mu held).
func (tn *sshTunnel) idle(stop time.Duration) bool {
	return tn.active == 0 && time.Since(tn.lastUse) > stop
}

type sshTunnels struct {
	mu sync.Mutex
	m  map[string]*sshTunnel
	// idle timing, read once when the set is made (tests shorten the
	// package values; tunnels already running keep their own)
	idleStop, idleCheck time.Duration
}

func newSSHTunnels() *sshTunnels {
	return &sshTunnels{m: map[string]*sshTunnel{}, idleStop: sshIdleStop, idleCheck: sshIdleCheck}
}

// ensure returns the local base URL (http://127.0.0.1:<port>) of the tunnel
// to addr, starting it if it is not running. The tunnel keeps starting when
// ctx ends first; the next call finds it.
func (ts *sshTunnels) ensure(ctx context.Context, addr string) (string, error) {
	base, done, err := ts.hold(ctx, addr)
	done()
	return base, err
}

// hold is ensure for a request that stays open (a proxied WebSocket, an event
// stream): the tunnel counts as in use until done is called, however long
// that is, and its idle time starts then.
func (ts *sshTunnels) hold(ctx context.Context, addr string) (base string, done func(), err error) {
	done = func() {}
	t, err := parseSSHTarget(addr)
	if err != nil {
		return "", done, &peerError{"bad_address", err}
	}
	tn, done := ts.acquire(t)
	base, err = ts.ensureTunnel(ctx, tn)
	if err != nil {
		done()
	}
	return base, done, err
}

// acquire finds or adds the tunnel to t and counts one use of it until done
// is called.
func (ts *sshTunnels) acquire(t sshTarget) (*sshTunnel, func()) {
	key := t.String()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.m == nil {
		ts.m = map[string]*sshTunnel{}
	}
	tn := ts.m[key]
	if tn == nil {
		tn = &sshTunnel{key: key, target: t}
		ts.m[key] = tn
	}
	tn.active++
	var once sync.Once
	return tn, func() {
		once.Do(func() {
			ts.mu.Lock()
			tn.active--
			tn.lastUse = time.Now()
			ts.mu.Unlock()
		})
	}
}

// errSSHRemoved: the device was removed while its tunnel was asked for.
var errSSHRemoved = errors.New("the device was removed")

// managedLocked: tn is still the tunnel of its device and not stopped, so
// a process started for it is one stop and stopAll can find (ts.mu held).
// A request that got tn just before its device was removed holds an object
// no longer in the set: nothing may start for it.
func (ts *sshTunnels) managedLocked(tn *sshTunnel) bool {
	return !tn.stopped && ts.m[tn.key] == tn
}

func (ts *sshTunnels) ensureTunnel(ctx context.Context, tn *sshTunnel) (string, error) {
	t := tn.target
	ts.mu.Lock()
	if !ts.managedLocked(tn) {
		ts.mu.Unlock()
		return "", &peerError{peerUnreachable, errSSHRemoved}
	}
	tn.lastUse = time.Now()
	r := tn.cur
	if r == nil || r.finished() {
		if r != nil && !r.up && r.err != nil && time.Since(r.ended) < sshRetryFailed {
			// failed a moment ago: the same answer, without hammering the host
			err := r.err
			ts.mu.Unlock()
			return "", err
		}
		r = ts.startLocked(tn)
	}
	ts.mu.Unlock()
	select {
	case <-r.ready:
		ts.mu.Lock()
		err, local, dead := r.err, r.local, r.finished()
		ts.mu.Unlock()
		if err != nil {
			return "", err
		}
		if dead {
			return "", &peerError{peerUnreachable, errors.New("the SSH connection closed")}
		}
		return "http://" + local, nil
	case <-ctx.Done():
		return "", &peerError{peerUnreachable, fmt.Errorf("SSH connection to %s: %w", t.Host, ctx.Err())}
	}
}

// startLocked starts a new ssh for tn (ts.mu held).
func (ts *sshTunnels) startLocked(tn *sshTunnel) *sshRun {
	r := &sshRun{ready: make(chan struct{}), done: make(chan struct{})}
	tn.cur = r
	tn.starts++
	tn.restarts = false
	go ts.run(tn, r)
	return r
}

func freeLocalPort() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr, nil
}

// finish ends a run that never came up (or stopped being up): err is why.
func (ts *sshTunnels) finish(r *sshRun, err error) {
	ts.mu.Lock()
	r.err = err
	r.ended = time.Now()
	ts.mu.Unlock()
	select {
	case <-r.ready:
	default:
		close(r.ready)
	}
	close(r.done)
}

// spawn starts one ssh process for r; exited closes when it ends.
func (ts *sshTunnels) spawn(tn *sshTunnel, r *sshRun) (cmd *exec.Cmd, exited chan struct{}, stderr *capBuffer, err error) {
	path, err := exec.LookPath("ssh")
	if err != nil {
		return nil, nil, nil, &peerError{sshErrMissing, errors.New("this machine has no ssh client (install openssh-client)")}
	}
	local, err := freeLocalPort()
	if err != nil {
		return nil, nil, nil, &peerError{sshErrFailed, err}
	}
	stderr = &capBuffer{max: sshMaxStderr}
	cmd = exec.Command(path, tn.target.args(local)...)
	cmd.Stderr = stderr
	sshProcAttr(cmd)
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, &peerError{sshErrFailed, err}
	}
	ts.mu.Lock()
	r.local = local
	r.cmd = cmd
	// stop finds no process to end before this point: one removed
	// meanwhile is ended here, not left running outside the set
	removed := !ts.managedLocked(tn) || tn.cur != r
	ts.mu.Unlock()
	exited = make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	if removed {
		killSSH(cmd)
		<-exited
		return nil, nil, nil, &peerError{peerUnreachable, errSSHRemoved}
	}
	return cmd, exited, stderr, nil
}

// waitUp waits until the local end accepts: ssh opens it only after
// signing in and setting up the forward.
func waitUp(local string, exited chan struct{}) bool {
	deadline := time.Now().Add(sshReadyTimeout)
	for {
		select {
		case <-exited:
			return false
		default:
		}
		if c, err := net.DialTimeout("tcp", local, 300*time.Millisecond); err == nil {
			c.Close()
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-exited:
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (ts *sshTunnels) run(tn *sshTunnel, r *sshRun) {
	var (
		cmd    *exec.Cmd
		exited chan struct{}
		stderr *capBuffer
	)
	for attempt := 0; ; attempt++ {
		var err error
		cmd, exited, stderr, err = ts.spawn(tn, r)
		if err != nil {
			ts.finish(r, err)
			return
		}
		if waitUp(r.local, exited) {
			break
		}
		select {
		case <-exited:
		default:
			// still trying after sshReadyTimeout
			killSSH(cmd)
			<-exited
			ts.finish(r, &peerError{sshErrUnreach, errors.New("the SSH connection did not open in time")})
			return
		}
		pe := classifySSH(stderr.String())
		ts.mu.Lock()
		still := tn.cur == r && !tn.stopped
		ts.mu.Unlock()
		if pe.code == sshErrInternal && attempt < 2 && still {
			continue // the free port was taken meanwhile: once more with another
		}
		if pe.code == sshErrInternal {
			pe.code = sshErrFailed
		}
		log.Printf("ssh: %s: %s", tn.key, pe.err)
		ts.finish(r, pe)
		return
	}
	ts.mu.Lock()
	r.up = true
	tn.upSince = time.Now()
	ts.mu.Unlock()
	close(r.ready)
	log.Printf("ssh: %s: tunnel up on %s", tn.key, r.local)

	// stop when nobody used it for idleStop; otherwise wait for ssh to end
	tick := time.NewTicker(ts.idleCheck)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			why := lastLine(stderr.String())
			ts.finish(r, &peerError{peerUnreachable, fmt.Errorf("the SSH connection closed: %s", why)})
			ts.afterExit(tn, r, why)
			return
		case <-tick.C:
			ts.mu.Lock()
			idle := tn.idle(ts.idleStop)
			ts.mu.Unlock()
			if idle {
				killSSH(cmd)
			}
		}
	}
}

// afterExit restarts a tunnel that died while it was in use.
func (ts *sshTunnels) afterExit(tn *sshTunnel, r *sshRun, why string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if tn.cur != r || tn.stopped || tn.idle(ts.idleStop) {
		return
	}
	if time.Since(tn.upSince) < 10*time.Second {
		tn.deaths++
	} else {
		tn.deaths = 0
	}
	delay := sshRestartDelay << min(tn.deaths, 5)
	if delay > sshRestartBackoff {
		delay = sshRestartBackoff
	}
	log.Printf("ssh: %s: tunnel closed (%s); starting it again", tn.key, why)
	tn.restarts = true
	time.AfterFunc(delay, func() {
		ts.mu.Lock()
		defer ts.mu.Unlock()
		if tn.cur == r && !tn.stopped && tn.restarts {
			ts.startLocked(tn)
		}
	})
}

// stop ends the tunnel to addr (its device was removed).
func (ts *sshTunnels) stop(addr string) {
	key := addr
	if t, err := parseSSHTarget(addr); err == nil {
		key = t.String()
	}
	ts.mu.Lock()
	cmd := ts.stopLocked(key)
	ts.mu.Unlock()
	killSSH(cmd)
}

// stopLocked takes the tunnel to key out of the set and marks it stopped
// (ts.mu held); it returns the ssh process to end, if one runs.
func (ts *sshTunnels) stopLocked(key string) *exec.Cmd {
	tn := ts.m[key]
	delete(ts.m, key)
	if tn == nil {
		return nil
	}
	tn.stopped = true
	if tn.cur != nil && !tn.cur.finished() {
		return tn.cur.cmd
	}
	return nil
}

// stopAll ends every tunnel.
func (ts *sshTunnels) stopAll() {
	ts.mu.Lock()
	keys := make([]string, 0, len(ts.m))
	for k := range ts.m {
		keys = append(keys, k)
	}
	ts.mu.Unlock()
	for _, k := range keys {
		ts.stop(k)
	}
}

func killSSH(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	killProcessGroup(cmd.Process.Pid)
}

// classifySSH turns ssh's last words into a code for the page.
func classifySSH(stderr string) *peerError {
	line := lastLine(stderr)
	if line == "" {
		line = "ssh ended"
	}
	err := errors.New(line)
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(stderr, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("Host key verification failed", "host key is known", "REMOTE HOST IDENTIFICATION HAS CHANGED", "Host key for", "No matching host key"):
		return &peerError{sshErrHostKey, err}
	case has("Permission denied", "Too many authentication failures", "No supported authentication", "no supported authentication"):
		return &peerError{sshErrAuth, err}
	case has("Address already in use", "cannot listen to port", "Could not request local forwarding"):
		return &peerError{sshErrInternal, err}
	case has("Could not resolve hostname", "Name or service not known", "Connection refused", "timed out", "No route to host", "Network is unreachable", "Connection closed by", "Connection reset", "kex_exchange_identification"):
		return &peerError{sshErrUnreach, err}
	}
	return &peerError{sshErrFailed, err}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}

// capBuffer keeps the first max bytes written to it (a child's stderr).
type capBuffer struct {
	mu  sync.Mutex
	max int
	b   bytes.Buffer
}

func (c *capBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := c.max - c.b.Len(); room > 0 {
		if len(p) > room {
			c.b.Write(p[:room])
		} else {
			c.b.Write(p)
		}
	}
	return len(p), nil
}

func (c *capBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

func (c *capBuffer) Bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.b.Bytes()...)
}
