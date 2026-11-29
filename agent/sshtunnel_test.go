package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// ---- fake programs on PATH ----
//
// installFake puts a script called name in a temp dir that runs this test
// binary as that program (TestFakeHelperProcess), and makes that dir the
// whole PATH: nothing real (ssh, op) is found instead.

func installFake(t *testing.T, names ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range names {
		script := fmt.Sprintf("#!/bin/sh\nZD_FAKE=%s exec %q -test.run='^TestFakeHelperProcess$' -- \"$@\"\n", name, exe)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func TestFakeHelperProcess(t *testing.T) {
	name := os.Getenv("ZD_FAKE")
	if name == "" {
		t.Skip("runs only as a fake program")
	}
	args := os.Args
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[i+1:]
	}
	switch name {
	case "ssh":
		os.Exit(fakeSSH(args))
	case "op":
		os.Exit(fakeOP(args))
	}
	os.Exit(127)
}

func appendLog(path string, v any) {
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(v)
	f.Write(append(b, '\n'))
}

func readLog(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var e struct {
			Args []string `json:"args"`
		}
		_ = json.Unmarshal(sc.Bytes(), &e)
		out = append(out, e.Args)
	}
	return out
}

// fakeSSH: ZD_FAKE_SSH_MODE "ok" forwards the -L port to ZD_FAKE_SSH_TARGET
// until killed; "hostkey" and "auth" fail like ssh does.
func fakeSSH(args []string) int {
	appendLog(os.Getenv("ZD_FAKE_SSH_LOG"), map[string]any{"args": args})
	switch os.Getenv("ZD_FAKE_SSH_MODE") {
	case "hostkey":
		fmt.Fprintln(os.Stderr, "No ED25519 host key is known for box.example and you have requested strict checking.")
		fmt.Fprintln(os.Stderr, "Host key verification failed.")
		return 255
	case "auth":
		fmt.Fprintln(os.Stderr, "pi@box.example: Permission denied (publickey).")
		return 255
	}
	i := slices.Index(args, "-L")
	if i < 0 || i+1 >= len(args) {
		return 2
	}
	parts := strings.Split(args[i+1], ":") // 127.0.0.1:<port>:127.0.0.1:<remote>
	if len(parts) != 4 {
		return 2
	}
	ln, err := net.Listen("tcp", parts[0]+":"+parts[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "bind [127.0.0.1]:"+parts[1]+": Address already in use")
		return 255
	}
	target := os.Getenv("ZD_FAKE_SSH_TARGET")
	for {
		c, err := ln.Accept()
		if err != nil {
			return 0
		}
		go func(c net.Conn) {
			defer c.Close()
			u, err := net.Dial("tcp", target)
			if err != nil {
				return
			}
			defer u.Close()
			go io.Copy(u, c)
			io.Copy(c, u)
		}(c)
	}
}

// ---- address parsing and arguments ----

func TestSSHAddressesParseAndRefuseOptions(t *testing.T) {
	ok := map[string]string{
		"pi@box.example":                     "ssh://pi@box.example:22",
		"ssh://pi@box.example":               "ssh://pi@box.example:22",
		"ssh://pi@box.example:2222":          "ssh://pi@box.example:2222",
		"SSH://root@10.0.0.5":                "ssh://root@10.0.0.5:22",
		"ssh://box.example":                  "ssh://box.example:22",
		"ssh://pi@[::1]:22":                  "ssh://pi@[::1]:22",
		"ssh://pi@box.example?zerodesk=9000": "ssh://pi@box.example:22?zerodesk=9000",
		"ssh://pi@box.example?zerodesk=8686": "ssh://pi@box.example:22",
		"ssh://cp0.user_1@my-host.ts.net":    "ssh://cp0.user_1@my-host.ts.net:22",
	}
	for in, want := range ok {
		if got, err := normalizePeerURL(in); err != nil || got != want {
			t.Errorf("normalizePeerURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"ssh://-oProxyCommand=touch%20x@box",
		"-oProxyCommand=x@box",
		"ssh://pi@-oProxyCommand=x",
		"ssh://pi@-box",
		"ssh://pi@box-",
		"ssh://-l@box",
		"ssh://pi@box;id",
		"ssh://pi@box%0a",
		"ssh://p%20i@box",
		"ssh://pi:secret@box",
		"ssh://pi@box/path",
		"ssh://pi@box?x=1",
		"ssh://pi@box?zerodesk=0",
		"ssh://pi@box?zerodesk=-1",
		"ssh://pi@box:0",
		"ssh://pi@box:99999",
		"ssh://pi@box#frag",
		"ssh://pi@fe80::1%25eth0",
		"ssh://",
		"pi@",
	}
	for _, in := range bad {
		if got, err := normalizePeerURL(in); err == nil {
			t.Errorf("normalizePeerURL(%q) accepted as %q", in, got)
		}
	}
}

func TestSSHArgsPutTheHostAfterDoubleDash(t *testing.T) {
	tg, err := parseSSHTarget("ssh://pi@box.example:2222?zerodesk=9000")
	if err != nil {
		t.Fatal(err)
	}
	a := tg.args("127.0.0.1:40001")
	want := []string{"-N", "-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ExitOnForwardFailure=yes", "-o", "ServerAliveInterval=15"}
	if !slices.Equal(a[:len(want)], want) {
		t.Fatalf("args start %q", a)
	}
	for _, need := range [][]string{{"-L", "127.0.0.1:40001:127.0.0.1:9000"}, {"-p", "2222"}, {"-l", "pi"}, {"-o", "ControlPath=none"}} {
		found := false
		for j := 0; j+1 < len(a); j++ {
			if a[j] == need[0] && a[j+1] == need[1] {
				found = true
			}
		}
		if !found {
			t.Errorf("args lack %q: %q", need, a)
		}
	}
	if a[len(a)-2] != "--" || a[len(a)-1] != "box.example" {
		t.Fatalf("the host must be the last argument, after --: %q", a)
	}
	for _, x := range a[:len(a)-1] {
		if strings.Contains(x, "box.example") {
			t.Fatalf("the host appears before --: %q", a)
		}
	}
}

// ---- tunnels with a fake ssh ----

func sshGateway(t *testing.T) (*server, *http.ServeMux, string) {
	t.Helper()
	installFake(t, "ssh")
	log := filepath.Join(t.TempDir(), "ssh.log")
	t.Setenv("ZD_FAKE_SSH_LOG", log)
	t.Setenv("ZD_FAKE_SSH_MODE", "ok")
	peerSrv, _ := fakePeer(t, "peertoken")
	t.Setenv("ZD_FAKE_SSH_TARGET", strings.TrimPrefix(peerSrv.URL, "http://"))
	s := gatewayWithPeers(t)
	t.Cleanup(s.peers.tun().stopAll)
	return s, gatewayMux(s), log
}

func addSSHPeer(t *testing.T, mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/peers", strings.NewReader(body)))
	return rec
}

func TestSSHPeerConnectsThroughTunnel(t *testing.T) {
	s, mux, log := sshGateway(t)
	rec := addSSHPeer(t, mux, `{"url":"pi@box.example","via":"ssh","token":"peertoken","remote_port":9000}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	var v peerView
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if v.URL != "ssh://pi@box.example:22?zerodesk=9000" || v.Name != "linuxbox" || !v.Online {
		t.Fatalf("view %+v", v)
	}
	if p := s.peers.all(); len(p) != 1 || p[0].URL != v.URL {
		t.Fatalf("stored %+v", p)
	}
	runs := readLog(t, log)
	if len(runs) != 1 {
		t.Fatalf("ssh started %d times for one connect", len(runs))
	}
	a := runs[0]
	if a[len(a)-1] != "box.example" || a[len(a)-2] != "--" || !slices.Contains(a, "BatchMode=yes") || !slices.Contains(a, "pi") {
		t.Fatalf("ssh args %q", a)
	}
	if i := slices.Index(a, "-L"); i < 0 || !strings.HasPrefix(a[i+1], "127.0.0.1:") || !strings.HasSuffix(a[i+1], ":127.0.0.1:9000") {
		t.Fatalf("forward %q", a)
	}
	for _, x := range a {
		if strings.Contains(x, "peertoken") {
			t.Fatal("the token is on ssh's command line")
		}
	}

	// a window of that device goes through the same tunnel
	list := httptest.NewRecorder()
	mux.ServeHTTP(list, httptest.NewRequest("GET", "/api/peers", nil))
	if !strings.Contains(list.Body.String(), `"online":true`) {
		t.Fatalf("list: %s", list.Body)
	}
	if n := len(readLog(t, log)); n != 1 {
		t.Fatalf("a running tunnel was started again (%d)", n)
	}

	// removing the device ends its tunnel
	del := httptest.NewRecorder()
	mux.ServeHTTP(del, httptest.NewRequest("DELETE", "/api/peers/"+v.ID, nil))
	if del.Code != http.StatusOK {
		t.Fatalf("remove: %d", del.Code)
	}
	s.peers.tun().mu.Lock()
	n := len(s.peers.tun().m)
	s.peers.tun().mu.Unlock()
	if n != 0 {
		t.Fatal("the tunnel outlived its device")
	}
}

func TestSSHTunnelStartsAgainWhenItDies(t *testing.T) {
	old := sshRestartDelay
	sshRestartDelay = 50 * time.Millisecond
	t.Cleanup(func() { sshRestartDelay = old })
	s, mux, log := sshGateway(t)
	if rec := addSSHPeer(t, mux, `{"url":"ssh://pi@box.example","token":"peertoken"}`); rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	ts := s.peers.tun()
	ts.mu.Lock()
	tn := ts.m["ssh://pi@box.example:22"]
	first := tn.cur
	cmd := first.cmd
	ts.mu.Unlock()
	_ = cmd.Process.Kill() // the connection drops
	<-first.done
	deadline := time.Now().Add(10 * time.Second)
	for {
		ts.mu.Lock()
		again := tn.cur != first
		ts.mu.Unlock()
		if again {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the tunnel was not started again")
		}
		time.Sleep(20 * time.Millisecond)
	}
	list := httptest.NewRecorder()
	mux.ServeHTTP(list, httptest.NewRequest("GET", "/api/peers", nil))
	if !strings.Contains(list.Body.String(), `"online":true`) {
		t.Fatalf("after the restart: %s", list.Body)
	}
	if n := len(readLog(t, log)); n != 2 {
		t.Fatalf("ssh runs: %d, want 2", n)
	}
}

func TestSSHFailuresHaveCodes(t *testing.T) {
	for mode, code := range map[string]string{"hostkey": sshErrHostKey, "auth": sshErrAuth} {
		t.Run(mode, func(t *testing.T) {
			s, mux, _ := sshGateway(t)
			t.Setenv("ZD_FAKE_SSH_MODE", mode)
			rec := addSSHPeer(t, mux, `{"url":"ssh://pi@box.example","token":"peertoken"}`)
			if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
				t.Fatalf("%s: %d %s", mode, rec.Code, rec.Body)
			}
			if len(s.peers.all()) != 0 {
				t.Fatal("a device that could not be reached was saved")
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		s := gatewayWithPeers(t)
		t.Setenv("PATH", t.TempDir())
		rec := addSSHPeer(t, gatewayMux(s), `{"url":"ssh://pi@box.example","token":"peertoken"}`)
		if !strings.Contains(rec.Body.String(), `"code":"ssh_missing"`) {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
}

func TestSSHRefusesOptionLikeAddressesBeforeRunning(t *testing.T) {
	_, mux, log := sshGateway(t)
	for _, u := range []string{"-oProxyCommand=id@box", "pi@-oProxyCommand=id", "ssh://pi@box?zerodesk=1;id"} {
		rec := addSSHPeer(t, mux, `{"url":"`+u+`","via":"ssh","token":"peertoken"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"bad_address"`) {
			t.Errorf("%q: %d %s", u, rec.Code, rec.Body)
		}
	}
	if n := len(readLog(t, log)); n != 0 {
		t.Fatalf("ssh ran %d times for refused addresses", n)
	}
}

// ---- other networks without SSH: https, Tailscale; never plain http over the Internet ----

func TestPlainHTTPRefusedOutsideLocalNetworks(t *testing.T) {
	s := gatewayWithPeers(t)
	mux := gatewayMux(s)
	for _, u := range []string{"8.8.8.8", "http://8.8.8.8:8686", "http://[2001:4860::8888]", "100.128.0.1"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/peers", strings.NewReader(`{"url":"`+u+`","token":"peertoken"}`)))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"public_http"`) {
			t.Errorf("%s: %d %s", u, rec.Code, rec.Body)
		}
	}
	for ip, want := range map[string]bool{
		"10.1.2.3": true, "172.16.0.9": true, "192.168.1.20": true, "127.0.0.1": true, "169.254.10.1": true,
		"100.64.0.1": true, "100.101.102.103": true, "100.127.255.255": true, "fd7a:115c:a1e0::1": true, "fe80::1": true, "::1": true,
		"100.128.0.1": false, "8.8.8.8": false, "203.0.113.9": false, "2001:db8::1": false,
	} {
		if got := lanIP(net.ParseIP(ip)); got != want {
			t.Errorf("lanIP(%s) = %v", ip, got)
		}
	}
}

func TestHTTPSPeerVerifiesTheCertificate(t *testing.T) {
	var plain int
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			plain++
		}
		if r.Header.Get("X-ZeroDesk-Token") != "peertoken" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"platform": "generic", "capabilities": map[string]bool{}})
	})
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"hostname": "vps"})
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	s := gatewayWithPeers(t)
	gw := gatewayMux(s)
	add := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, httptest.NewRequest("POST", "/api/peers", strings.NewReader(`{"url":"`+srv.URL+`","token":"peertoken"}`)))
		return rec
	}
	// a certificate this machine does not trust: refused, nothing saved
	if rec := add(); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), `"code":"unreachable"`) {
		t.Fatalf("untrusted certificate: %d %s", rec.Code, rec.Body)
	}
	if len(s.peers.all()) != 0 {
		t.Fatal("saved despite the certificate")
	}
	// trusted: connects over TLS, and stays https
	old := tlsTransport
	tlsTransport = srv.Client().Transport.(*http.Transport)
	t.Cleanup(func() { tlsTransport = old })
	rec := add()
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"url":"https://127.0.0.1:`) {
		t.Fatalf("trusted: %d %s", rec.Code, rec.Body)
	}
	if plain != 0 {
		t.Fatal("a request went over plain HTTP")
	}
}

// A device reached over SSH needs no token copied by hand: it is read there
// with the same keys, by one fixed command, never through a forward.
func TestSSHReadsTheDevicesToken(t *testing.T) {
	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	write := func(body string) {
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + args + "\n" + body
		if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	target, err := parseSSHTarget("ssh://zd@box.example:2222")
	if err != nil {
		t.Fatal(err)
	}

	write("echo ' 0123456789abcdef01234567 '\n")
	tok, err := sshReadToken(context.Background(), target)
	if err != nil || tok != "0123456789abcdef01234567" {
		t.Fatalf("token %q, %v", tok, err)
	}
	b, _ := os.ReadFile(args)
	got := strings.Split(strings.TrimSpace(string(b)), "\n")
	if got[len(got)-1] != sshTokenCommand || got[len(got)-2] != "box.example" || got[len(got)-3] != "--" {
		t.Errorf("ssh ran %q", got)
	}
	for _, a := range got {
		if a == "-L" || a == "-N" || strings.HasPrefix(a, "ExitOnForwardFailure") {
			t.Errorf("token read asked for a forward: %q", got)
		}
	}
	if !strings.Contains(string(b), "BatchMode=yes") || !strings.Contains(string(b), "StrictHostKeyChecking=yes") {
		t.Errorf("token read may prompt: %q", got)
	}

	// signed in, but ZeroDesk runs as another account there
	write("echo 'cat: /home/zd/.config/zerodesk/token: No such file or directory' >&2\nexit 1\n")
	if _, err := sshReadToken(context.Background(), target); peerErrCode(err) != sshErrNoToken {
		t.Errorf("no token file: %v (%s)", err, peerErrCode(err))
	}
	// anything that is not a token is not one
	write("echo 'Welcome to the server'\n")
	if _, err := sshReadToken(context.Background(), target); peerErrCode(err) != sshErrNoToken {
		t.Errorf("banner taken for a token: %v", err)
	}
	// ssh itself failed: its own reason
	write("echo 'zd@box.example: Permission denied (publickey).' >&2\nexit 255\n")
	if _, err := sshReadToken(context.Background(), target); peerErrCode(err) != sshErrAuth {
		t.Errorf("refused key: %v (%s)", err, peerErrCode(err))
	}
}

// A terminal's WebSocket through the tunnel keeps it in use for as long as it
// is open, without any other request: the idle stop starts only once the
// last connection through it closed.
func TestSSHTunnelStaysUpUnderAnOpenWebSocket(t *testing.T) {
	oldStop, oldCheck := sshIdleStop, sshIdleCheck
	sshIdleStop, sshIdleCheck = 150*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { sshIdleStop, sshIdleCheck = oldStop, oldCheck })
	s, mux, _ := sshGateway(t)
	rec := addSSHPeer(t, mux, `{"url":"ssh://pi@box.example","token":"peertoken"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	var v peerView
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	gw := httptest.NewServer(mux)
	t.Cleanup(gw.Close)
	c := s.peerWins.open(v.ID, "", &s.conns)
	ws, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(gw.URL, "http")+"/p/"+c+"/ws/echo", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	time.Sleep(10 * sshIdleStop) // in use the whole time, nothing else asked
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageText, []byte("ls")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, b, err := ws.Read(ctx); err != nil || string(b) != "peer:ls" {
		t.Fatalf("the open terminal lost its tunnel: %q %v", b, err)
	}
	// once it closed, the tunnel stops after the idle time
	ws.Close(websocket.StatusNormalClosure, "")
	ts := s.peers.tun()
	ts.mu.Lock()
	r := ts.m["ssh://pi@box.example:22"].cur
	ts.mu.Unlock()
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the idle tunnel was not stopped")
	}
}

// ---- removing a device while a request asks for its tunnel ----

func killLeftover(t *testing.T, ts *sshTunnels, tn *sshTunnel) {
	t.Cleanup(func() {
		ts.mu.Lock()
		var cmd *exec.Cmd
		if tn.cur != nil {
			cmd = tn.cur.cmd
		}
		ts.mu.Unlock()
		killSSH(cmd)
	})
}

// hold took the tunnel object and let go of the lock; the device is removed
// before it goes on to start it. Nothing starts: that object is no longer
// the device's, and an ssh started for it would be out of stopAll's reach.
func TestSSHRemovedWhileHeldStartsNoTunnel(t *testing.T) {
	_, _, log := sshGateway(t)
	ts := newSSHTunnels()
	t.Cleanup(ts.stopAll)
	const addr = "ssh://pi@box.example"
	tg, err := parseSSHTarget(addr)
	if err != nil {
		t.Fatal(err)
	}
	tn, done := ts.acquire(tg) // hold's part under the lock
	defer done()
	killLeftover(t, ts, tn)
	ts.stop(addr) // the device is removed now
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	base, err := ts.ensureTunnel(ctx, tn) // hold goes on
	if err == nil || !errors.Is(err, errSSHRemoved) {
		t.Fatalf("a removed device's tunnel: %q, %v", base, err)
	}
	ts.mu.Lock()
	cur, n := tn.cur, len(ts.m)
	ts.mu.Unlock()
	if cur != nil || n != 0 {
		t.Fatalf("run %v, %d tunnels in the set", cur, n)
	}
	if runs := readLog(t, log); len(runs) != 0 {
		t.Fatalf("ssh ran %d times for a removed device", len(runs))
	}
}

// The device is removed after ssh was started but before its process was
// recorded, so stop found nothing to end: the run ends it itself.
func TestSSHRemovedWhileStartingEndsTheProcess(t *testing.T) {
	_, _, log := sshGateway(t)
	ts := newSSHTunnels()
	t.Cleanup(ts.stopAll)
	tg, err := parseSSHTarget("ssh://pi@box.example")
	if err != nil {
		t.Fatal(err)
	}
	tn, done := ts.acquire(tg)
	defer done()
	killLeftover(t, ts, tn)
	ts.mu.Lock()
	r := ts.startLocked(tn)
	// ssh runs (it logged its start); the run waits for the lock to record it
	for end := time.Now().Add(10 * time.Second); len(readLog(t, log)) == 0; {
		if time.Now().After(end) {
			ts.mu.Unlock()
			t.Fatal("ssh did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cmd := ts.stopLocked(tn.key)
	ts.mu.Unlock()
	if cmd != nil {
		t.Fatal("the process was recorded before the lock was released")
	}
	select {
	case <-r.done:
	case <-time.After(10 * time.Second):
		t.Fatal("ssh started for a removed device kept running")
	}
	ts.mu.Lock()
	up, rerr, rcmd := r.up, r.err, r.cmd
	ts.mu.Unlock()
	if up || !errors.Is(rerr, errSSHRemoved) {
		t.Fatalf("up %v, err %v", up, rerr)
	}
	if rcmd == nil || rcmd.ProcessState == nil {
		t.Fatal("the ssh process was not waited for")
	}
}
