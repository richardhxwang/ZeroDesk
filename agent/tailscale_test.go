package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ---- fake connector programs (tailscale, cloudflared, sudo) ----
//
// installConnFakes puts scripts on a PATH of their own that run this test
// binary as that program (TestFakeConnectorProcess).

func installConnFakes(t *testing.T, names ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range names {
		script := fmt.Sprintf("#!/bin/sh\nZD_FAKE_CONN=%s exec %q -test.run='^TestFakeConnectorProcess$' -- \"$@\"\n", name, exe)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func TestFakeConnectorProcess(t *testing.T) {
	name := os.Getenv("ZD_FAKE_CONN")
	if name == "" {
		t.Skip("runs only as a fake program")
	}
	args := os.Args
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[i+1:]
	}
	switch name {
	case "tailscale":
		os.Exit(fakeTailscale(args))
	case "cloudflared":
		os.Exit(fakeCloudflared(args))
	case "sudo":
		os.Exit(fakeSudo(args))
	}
	os.Exit(127)
}

// fakeSudo: passwordless; runs the rest of its command line from PATH.
func fakeSudo(args []string) int {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-p" && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 || args[0] == "true" {
		return 0
	}
	appendLog(os.Getenv("ZD_FAKE_SUDO_LOG"), map[string]any{"args": args})
	if args[0] == "tailscale" {
		return fakeTailscale(args[1:])
	}
	return 0
}

// fakeTSState is tailscaled as the fake sees it (ZD_FAKE_TS_STATE).
type fakeTSState struct {
	Backend    string `json:"backend"`
	Tailnet    string `json:"tailnet"`
	DaemonDown bool   `json:"daemon_down"`
	Operator   bool   `json:"operator"` // this user may change tailscaled
	ValidKey   string `json:"valid_key"`
	Flaky      bool   `json:"flaky"` // up with a key fails like a network error
}

func loadFakeTS() (fakeTSState, string) {
	p := os.Getenv("ZD_FAKE_TS_STATE")
	var st fakeTSState
	b, _ := os.ReadFile(p)
	_ = json.Unmarshal(b, &st)
	return st, p
}

func (st fakeTSState) save(p string) {
	b, _ := json.Marshal(st)
	_ = os.WriteFile(p, b, 0o600)
}

const fakeTSLoginURL = "https://login.tailscale.com/a/1a2b3c4d5e6f"

func fakeTailscale(args []string) int {
	st, path := loadFakeTS()
	appendLog(os.Getenv("ZD_FAKE_TS_LOG"), map[string]any{"args": args, "env": os.Environ()})
	if len(args) == 0 {
		return 2
	}
	if st.DaemonDown && args[0] != "set" {
		fmt.Fprintln(os.Stderr, "failed to connect to local tailscaled; it doesn't appear to be running (sudo systemctl start tailscaled ?)")
		return 1
	}
	isSudo := os.Getenv("ZD_FAKE_CONN") == "sudo"
	switch args[0] {
	case "status":
		out := map[string]any{"BackendState": st.Backend, "TailscaleIPs": nil}
		if st.Backend == "NeedsLogin" {
			out["AuthURL"] = ""
		}
		if st.Backend == "Running" {
			out["TailscaleIPs"] = []string{"fd7a:115c:a1e0::1234:5678", "100.101.102.103"}
			out["Self"] = map[string]any{"DNSName": "zd-debian12.tail1234.ts.net.", "HostName": "zd-debian12"}
			out["CurrentTailnet"] = map[string]any{"Name": st.Tailnet, "MagicDNSSuffix": "tail1234.ts.net"}
		}
		b, _ := json.Marshal(out)
		fmt.Println(string(b))
		return 0
	case "set":
		if !isSudo {
			fmt.Fprintln(os.Stderr, "Access denied: prefs write access denied")
			return 1
		}
		st.Operator, st.DaemonDown = true, false
		st.save(path)
		return 0
	case "logout":
		if !st.Operator && !isSudo {
			fmt.Fprintln(os.Stderr, "Access denied: logout access denied")
			return 1
		}
		st.Backend, st.Tailnet = "NeedsLogin", ""
		st.save(path)
		return 0
	case "up":
		if !st.Operator && !isSudo {
			fmt.Fprintln(os.Stderr, "Access denied: checkprefs access denied")
			return 1
		}
		if len(args) == 1 { // bare up: switch a signed-in node on
			if st.Backend != "Stopped" && st.Backend != "Running" {
				fmt.Fprintln(os.Stderr, "fake: bare up needs a signed-in node")
				return 1
			}
			st.Backend = "Running"
			st.save(path)
			return 0
		}
		key := ""
		for _, a := range args[1:] {
			if f, ok := strings.CutPrefix(a, "--auth-key=file:"); ok {
				b, err := os.ReadFile(f)
				if err != nil {
					fmt.Fprintln(os.Stderr, "reading auth key:", err)
					return 1
				}
				key = strings.TrimSpace(string(b))
			}
		}
		if key != "" {
			if st.Flaky {
				fmt.Fprintln(os.Stderr, "backend error: Post \"https://controlplane.tailscale.com\": dial tcp: i/o timeout")
				return 1
			}
			if key != st.ValidKey {
				fmt.Fprintln(os.Stderr, "backend error: invalid key: unable to validate API key")
				return 1
			}
			st.Backend, st.Tailnet = "Running", "user@example.com"
			st.save(path)
			fmt.Println("Success.")
			return 0
		}
		fmt.Fprintf(os.Stderr, "\nTo authenticate, visit:\n\n\t%s\n\n", fakeTSLoginURL)
		for i := 0; i < 300; i++ { // the browser signs in: the test flips the state
			time.Sleep(50 * time.Millisecond)
			if cur, _ := loadFakeTS(); cur.Backend == "Running" {
				fmt.Fprintln(os.Stderr, "Success.")
				return 0
			}
		}
		fmt.Fprintln(os.Stderr, "timeout waiting for Tailscale service to enter a Running state")
		return 1
	}
	return 2
}

type tsTestEnv struct {
	s     *server
	mux   *http.ServeMux
	state string
	log   string
	sudo  string
	conn  *tailscaleConn
}

func newTSTestEnv(t *testing.T, st fakeTSState, withSudo bool) *tsTestEnv {
	t.Helper()
	names := []string{"tailscale"}
	if withSudo {
		names = append(names, "sudo")
	}
	installConnFakes(t, names...)
	dir := t.TempDir()
	e := &tsTestEnv{state: filepath.Join(dir, "ts.json"), log: filepath.Join(dir, "ts.log"), sudo: filepath.Join(dir, "sudo.log")}
	t.Setenv("ZD_FAKE_TS_STATE", e.state)
	t.Setenv("ZD_FAKE_TS_LOG", e.log)
	t.Setenv("ZD_FAKE_SUDO_LOG", e.sudo)
	st.save(e.state)
	e.conn = &tailscaleConn{dir: filepath.Join(t.TempDir(), "connectors")}
	tsConnMu.Lock()
	prev := tsConn
	tsConn = e.conn
	tsConnMu.Unlock()
	oldPlan := tsInstallPlanFor
	tsInstallPlanFor = func() tsInstallPlan { return tsInstallPlan{kind: "apt", distro: "debian", codename: "bookworm"} }
	t.Cleanup(func() {
		e.conn.cancelLogin()
		tsConnMu.Lock()
		tsConn = prev
		tsConnMu.Unlock()
		tsInstallPlanFor = oldPlan
	})
	e.s = gatewayWithPeers(t)
	e.mux = gatewayMux(e.s)
	return e
}

func (e *tsTestEnv) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func decodeTS(t *testing.T, rec *httptest.ResponseRecorder) tsStatusOut {
	t.Helper()
	var out tsStatusOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return out
}

// tsLogArgs: every tailscale command line the fake saw, and its environment.
func tsLog(t *testing.T, path string) (args [][]string, envs [][]string) {
	t.Helper()
	b, _ := os.ReadFile(path)
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var e struct {
			Args []string `json:"args"`
			Env  []string `json:"env"`
		}
		_ = json.Unmarshal([]byte(line), &e)
		args, envs = append(args, e.Args), append(envs, e.Env)
	}
	return args, envs
}

const testTSKey = "tskey-auth-kQx7Ab3CNTRL-9f8e7d6c5b4a39281706f5e4d3c2b1a0"

func TestParseTSStatus(t *testing.T) {
	running := `{"Version":"1.90.6","BackendState":"Running","AuthURL":"","TailscaleIPs":["100.101.102.103","fd7a:115c:a1e0::1234:5678"],
		"Self":{"ID":"n1","HostName":"zd-debian12","DNSName":"zd-debian12.tail1234.ts.net.","TailscaleIPs":["100.101.102.103","fd7a:115c:a1e0::1234:5678"]},
		"CurrentTailnet":{"Name":"user@example.com","MagicDNSSuffix":"tail1234.ts.net","MagicDNSEnabled":true}}`
	st, err := parseTSStatus([]byte(running))
	if err != nil {
		t.Fatal(err)
	}
	if !st.LoggedIn || st.Tailnet != "user@example.com" || st.DNSName != "zd-debian12.tail1234.ts.net" || len(st.Addresses) != 2 || st.Addresses[0] != "100.101.102.103" {
		t.Fatalf("running: %+v", st)
	}
	// IPv6 listed first still puts the 100.x address first
	st, _ = parseTSStatus([]byte(`{"BackendState":"Running","TailscaleIPs":["fd7a::1","100.64.0.9"],"CurrentTailnet":{"Name":"t"}}`))
	if st.Addresses[0] != "100.64.0.9" {
		t.Fatalf("order: %v", st.Addresses)
	}
	needs := `{"BackendState":"NeedsLogin","AuthURL":"https://login.tailscale.com/a/xyz","TailscaleIPs":null,"Self":{"HostName":"x","DNSName":""},"CurrentTailnet":null}`
	st, err = parseTSStatus([]byte(needs))
	if err != nil || st.LoggedIn || st.AuthURL != "https://login.tailscale.com/a/xyz" || st.Tailnet != "" || len(st.Addresses) != 0 {
		t.Fatalf("needs login: %+v %v", st, err)
	}
	if _, err := parseTSStatus([]byte("tailscaled is not running")); errCode(err, "") != tsErrFailed {
		t.Fatalf("garbage: %v", err)
	}
}

func TestTSURLCaptureFromOutput(t *testing.T) {
	out := "\nTo authenticate, visit:\n\n\thttps://login.tailscale.com/a/1a2b3c4d5e6f\n\n"
	if got := tsURLRe.FindString(out); got != "https://login.tailscale.com/a/1a2b3c4d5e6f" {
		t.Fatalf("got %q", got)
	}
	// a self-hosted control server (headscale) prints its own address
	if got := tsURLRe.FindString("visit:\n\thttps://hs.example.com:8443/register/nodekey:ab12\n"); got != "https://hs.example.com:8443/register/nodekey" {
		t.Fatalf("got %q", got)
	}
}

func TestTSKeyValidation(t *testing.T) {
	for k, want := range map[string]bool{
		testTSKey: true,
		"tskey-client-kAbC123CNTRL-secretpart?ephemeral=false&preauthorized=true": true,
		"tskey-short":                  false,
		"tskey-auth-has space inside":  false,
		"tskey-auth-abc;rm -rf /xxxxx": false,
		"ops_notatailscalekeyatall00":  false,
	} {
		if validTSKey(k) != want {
			t.Errorf("%q: want %v", k, want)
		}
	}
}

// The auth key reaches tailscale only through a 0600 file that is removed
// afterwards: never on the command line, never in the environment.
func TestTSAuthKeyNeverOnArgv(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", Operator: true, ValidKey: testTSKey}, false)
	rec := e.do(t, "POST", "/api/connectors/tailscale/login", `{"auth_key":"`+testTSKey+`"}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	out := decodeTS(t, rec)
	if out.State == nil || !out.State.LoggedIn || out.State.Addresses[0] != "100.101.102.103" || out.State.Tailnet != "user@example.com" {
		t.Fatalf("status %+v", out)
	}
	if strings.Contains(rec.Body.String(), testTSKey) {
		t.Fatal("the key came back to the browser")
	}
	args, envs := tsLog(t, e.log)
	sawFile := false
	for i, a := range args {
		for _, s := range a {
			if strings.Contains(s, testTSKey) {
				t.Fatalf("key on argv: %v", a)
			}
			if f, ok := strings.CutPrefix(s, "--auth-key=file:"); ok {
				sawFile = true
				if _, err := os.Stat(f); !os.IsNotExist(err) {
					t.Fatalf("key file %s left behind", f)
				}
			}
		}
		for _, kv := range envs[i] {
			if strings.Contains(kv, testTSKey) {
				t.Fatalf("key in the environment: %s", kv)
			}
		}
	}
	if !sawFile {
		t.Fatalf("no --auth-key=file: in %v", args)
	}
	// nothing of the key stays in the connector's directory
	entries, _ := os.ReadDir(e.conn.dir)
	for _, en := range entries {
		b, _ := os.ReadFile(filepath.Join(e.conn.dir, en.Name()))
		if strings.Contains(string(b), testTSKey) {
			t.Fatalf("key left in %s", en.Name())
		}
	}
}

func TestTSRefusedKeyIsAnError(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", Operator: true, ValidKey: "tskey-auth-another0000000000"}, false)
	rec := e.do(t, "POST", "/api/connectors/tailscale/login", `{"auth_key":"`+testTSKey+`"}`)
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 400 || body["code"] != tsErrKey || strings.Contains(body["error"], testTSKey) {
		t.Fatalf("%d %v", rec.Code, body)
	}
	rec = e.do(t, "POST", "/api/connectors/tailscale/login", `{"auth_key":"not-a-key"}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 400 || body["code"] != tsErrBadKey {
		t.Fatalf("%d %v", rec.Code, body)
	}
}

func writeTSInstallKey(t *testing.T, e *tsTestEnv, key string) string {
	t.Helper()
	if err := os.MkdirAll(e.conn.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(e.conn.dir, tsFile)
	if err := os.WriteFile(p, []byte(`{"auth_key":"`+key+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The installer's key is used at start and removed once it worked; a key
// that was refused goes too; one that failed for the network stays.
func TestTSInstallKeyConsumed(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", Operator: true, ValidKey: testTSKey}, false)
	p := writeTSInstallKey(t, e, testTSKey)
	if st := decodeTS(t, e.do(t, "GET", "/api/connectors/tailscale", "")); !st.KeyWaiting {
		t.Fatalf("key not reported waiting: %+v", st)
	}
	if !e.conn.tryInstallKey(t.Context()) {
		t.Fatal("not done")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the auth key was not removed after a successful sign-in")
	}
	if st, _ := tsStatus(t.Context()); !st.LoggedIn {
		t.Fatal("not signed in")
	}

	// refused: removed, with the reason kept for Settings
	(fakeTSState{Backend: "NeedsLogin", Operator: true, ValidKey: "tskey-auth-other00000000000"}).save(e.state)
	p = writeTSInstallKey(t, e, testTSKey)
	if !e.conn.tryInstallKey(t.Context()) {
		t.Fatal("a refused key should end the attempts")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("a refused key was kept")
	}
	if st := decodeTS(t, e.do(t, "GET", "/api/connectors/tailscale", "")); st.Error != tsErrKey || st.KeyWaiting {
		t.Fatalf("status %+v", st)
	}

	// network trouble: kept for the next attempt
	(fakeTSState{Backend: "NeedsLogin", Operator: true, ValidKey: testTSKey, Flaky: true}).save(e.state)
	p = writeTSInstallKey(t, e, testTSKey)
	if e.conn.tryInstallKey(t.Context()) {
		t.Fatal("a network failure should be tried again")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("the key was dropped after a network failure")
	}

	// already signed in (another way): the key is not needed and goes
	(fakeTSState{Backend: "Running", Tailnet: "t", Operator: true}).save(e.state)
	if !e.conn.tryInstallKey(t.Context()) {
		t.Fatal("not done")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("an unneeded key was kept")
	}
}

// Without a key, tailscale up's login URL is shown in Settings; once the
// browser signed in, the sign-in ends by itself.
func TestTSInteractiveLoginURL(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", Operator: true}, false)
	rec := e.do(t, "POST", "/api/connectors/tailscale/login", `{}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	out := decodeTS(t, rec)
	if !out.Pending || out.LoginURL != fakeTSLoginURL {
		t.Fatalf("status %+v", out)
	}
	// a second click while waiting reuses the same sign-in
	if again := decodeTS(t, e.do(t, "POST", "/api/connectors/tailscale/login", `{}`)); again.LoginURL != fakeTSLoginURL {
		t.Fatalf("again %+v", again)
	}
	ups := 0
	args, _ := tsLog(t, e.log)
	for _, a := range args {
		if a[0] == "up" {
			ups++
		}
	}
	if ups != 1 {
		t.Fatalf("%d tailscale up runs", ups)
	}
	// the user signs in in the browser
	st, _ := loadFakeTS()
	st.Backend, st.Tailnet = "Running", "user@example.com"
	st.save(e.state)
	deadline := time.Now().Add(10 * time.Second)
	for {
		out = decodeTS(t, e.do(t, "GET", "/api/connectors/tailscale", ""))
		if out.State != nil && out.State.LoggedIn && !out.Pending && out.LoginURL == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("still %+v", out)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestTSCancelEndsTheWait(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", Operator: true}, false)
	if out := decodeTS(t, e.do(t, "POST", "/api/connectors/tailscale/login", `{}`)); !out.Pending {
		t.Fatalf("%+v", out)
	}
	l := e.conn.login
	if out := decodeTS(t, e.do(t, "POST", "/api/connectors/tailscale/cancel", `{}`)); out.Pending {
		t.Fatalf("%+v", out)
	}
	select {
	case <-l.done:
	case <-time.After(5 * time.Second):
		t.Fatal("tailscale up still running")
	}
}

// Not yet tailscaled's operator: the password sheet first; with sudo the
// agent makes this user the operator and signs in.
func TestTSDeniedMakesOperator(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", ValidKey: testTSKey}, false)
	rec := e.do(t, "POST", "/api/connectors/tailscale/login", `{"auth_key":"`+testTSKey+`"}`)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 403 || body["need_password"] != true {
		t.Fatalf("%d %v", rec.Code, body)
	}

	if edition == "store" {
		return // the Store edition always asks for the password
	}
	e = newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", ValidKey: testTSKey}, true)
	rec = e.do(t, "POST", "/api/connectors/tailscale/login", `{"auth_key":"`+testTSKey+`"}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if st, _ := loadFakeTS(); !st.Operator || st.Backend != "Running" {
		t.Fatalf("fake %+v", st)
	}
	b, _ := os.ReadFile(e.sudo)
	if !strings.Contains(string(b), `"--operator=`+currentUsername()+`"`) {
		t.Fatalf("sudo log %s", b)
	}
	if strings.Contains(string(b), testTSKey) {
		t.Fatal("the key went through sudo")
	}
}

func TestTSDaemonDownAndLogout(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{DaemonDown: true}, false)
	if out := decodeTS(t, e.do(t, "GET", "/api/connectors/tailscale", "")); !out.Installed || out.Daemon {
		t.Fatalf("%+v", out)
	}
	e = newTSTestEnv(t, fakeTSState{Backend: "Running", Tailnet: "t", Operator: true}, false)
	if out := decodeTS(t, e.do(t, "POST", "/api/connectors/tailscale/logout", `{}`)); out.State == nil || out.State.LoggedIn {
		t.Fatalf("%+v", out)
	}
}

func TestTSNotInstalledOffersInstall(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{}, false)
	os.Remove(filepath.Join(os.Getenv("PATH"), "tailscale"))
	out := decodeTS(t, e.do(t, "GET", "/api/connectors/tailscale", ""))
	if out.Installed || out.Install != "apt" {
		t.Fatalf("%+v", out)
	}
	rec := e.do(t, "POST", "/api/connectors/tailscale/login", `{}`)
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 409 || body["code"] != tsErrMissing {
		t.Fatalf("%d %v", rec.Code, body)
	}
}

func TestTSInstallPlanFromOSRelease(t *testing.T) {
	old := osReleasePath
	t.Cleanup(func() { osReleasePath = old })
	osReleasePath = filepath.Join(t.TempDir(), "os-release")
	write := func(s string) { _ = os.WriteFile(osReleasePath, []byte(s), 0o644) }
	write("ID=linuxmint\nID_LIKE=\"ubuntu debian\"\nVERSION_CODENAME=wilma\nUBUNTU_CODENAME=noble\n")
	osr := osRelease()
	if osr["ID_LIKE"] != "ubuntu debian" || osr["UBUNTU_CODENAME"] != "noble" {
		t.Fatalf("%v", osr)
	}
	if got, err := tsRPMRepo([]byte("[tailscale-stable]\nbaseurl=https://pkgs.tailscale.com/stable/fedora/$basearch\nrepo_gpgcheck=1\ngpgcheck=1\ngpgkey=https://pkgs.tailscale.com/stable/fedora/repo.gpg\n")); err != nil || got != "https://pkgs.tailscale.com/stable/fedora/repo.gpg" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{
		"baseurl=https://evil.example/x\ngpgkey=https://pkgs.tailscale.com/k\ngpgcheck=1\nrepo_gpgcheck=1\n",
		"baseurl=https://pkgs.tailscale.com/x\ngpgkey=https://pkgs.tailscale.com/k\ngpgcheck=0\nrepo_gpgcheck=1\n",
		"baseurl=https://pkgs.tailscale.com/x\ngpgkey=http://pkgs.tailscale.com/k\ngpgcheck=1\nrepo_gpgcheck=1\n",
	} {
		if _, err := tsRPMRepo([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// A node stopped with `tailscale down` is signed in but not running; the
// two are reported apart.
func TestParseTSStatusStopped(t *testing.T) {
	st, err := parseTSStatus([]byte(`{"BackendState":"Stopped","TailscaleIPs":["100.64.0.9"],"CurrentTailnet":null}`))
	if err != nil || !st.LoggedIn || st.Running {
		t.Fatalf("stopped: %+v %v", st, err)
	}
	st, _ = parseTSStatus([]byte(`{"BackendState":"Running","CurrentTailnet":{"Name":"t"}}`))
	if !st.LoggedIn || !st.Running {
		t.Fatalf("running: %+v", st)
	}
	st, _ = parseTSStatus([]byte(`{"BackendState":"NeedsLogin"}`))
	if st.LoggedIn || st.Running {
		t.Fatalf("needs login: %+v", st)
	}
}

// tailscale up without a key that fails by itself (not yet tailscaled's
// operator) is an error, not a sign-in that seems to have gone through: the
// password sheet comes, and with sudo the sign-in link follows.
func TestTSInteractiveDeniedIsAnError(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin"}, false)
	rec := e.do(t, "POST", "/api/connectors/tailscale/login", `{}`)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 403 || body["need_password"] != true {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if edition == "store" {
		return // the Store edition always asks for the password
	}
	e = newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin"}, true)
	rec = e.do(t, "POST", "/api/connectors/tailscale/login", `{}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if out := decodeTS(t, rec); !out.Pending || out.LoginURL != fakeTSLoginURL {
		t.Fatalf("status %+v", out)
	}
	if st, _ := loadFakeTS(); !st.Operator {
		t.Fatal("not made the operator")
	}
}

// The installer's key is kept while the node is signed in but stopped, and
// used to bring it up; it goes once the node runs.
func TestTSInstallKeyKeptWhileStopped(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "Stopped", Operator: true, ValidKey: testTSKey, Flaky: true}, false)
	p := writeTSInstallKey(t, e, testTSKey)
	if e.conn.tryInstallKey(t.Context()) {
		t.Fatal("a stopped node that could not be brought up counts as done")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("the key was dropped while the node is stopped")
	}
	(fakeTSState{Backend: "Stopped", Operator: true, ValidKey: testTSKey}).save(e.state)
	if !e.conn.tryInstallKey(t.Context()) {
		t.Fatal("not done")
	}
	if st, _ := loadFakeTS(); st.Backend != "Running" {
		t.Fatalf("still %s", st.Backend)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the key was kept after the node came up")
	}
}

// Settings offers Connect for a stopped node; it asks for the password when
// this user is not yet tailscaled's operator, and needs a sign-in first.
func TestTSConnectStoppedNode(t *testing.T) {
	e := newTSTestEnv(t, fakeTSState{Backend: "Stopped"}, false)
	out := decodeTS(t, e.do(t, "GET", "/api/connectors/tailscale", ""))
	if out.State == nil || !out.State.LoggedIn || out.State.Running {
		t.Fatalf("status %+v", out)
	}
	rec := e.do(t, "POST", "/api/connectors/tailscale/up", `{}`)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 403 || body["need_password"] != true {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	e = newTSTestEnv(t, fakeTSState{Backend: "NeedsLogin", Operator: true}, false)
	rec = e.do(t, "POST", "/api/connectors/tailscale/up", `{}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != 409 || body["code"] != tsErrSignedOut {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	if edition == "store" {
		return
	}
	e = newTSTestEnv(t, fakeTSState{Backend: "Stopped"}, true)
	p := writeTSInstallKey(t, e, testTSKey)
	rec = e.do(t, "POST", "/api/connectors/tailscale/up", `{}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if out := decodeTS(t, rec); out.State == nil || !out.State.Running || out.KeyWaiting {
		t.Fatalf("status %+v", out)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("an unneeded install-time key was kept")
	}
	// the bare `up`: no flags, so tailscale keeps the node's other settings
	args, _ := tsLog(t, e.log)
	for _, a := range args {
		if a[0] == "up" && len(a) != 1 {
			t.Fatalf("up with flags: %v", a)
		}
	}
}
