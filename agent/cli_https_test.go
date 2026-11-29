package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// `zerodesk -https` exit status, one case per status (cli_https.go).

// 0: in force, nothing left to remove.
func TestHTTPSExitInForce(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	next, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if rc := applyFromCLI(&out, m.dir, next, 200*time.Millisecond, func(string) *httpsManager { return m }); rc != httpsExitInForce {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
}

// 3: in force; the removal of the old names is left.
func TestHTTPSExitInForceRemovalLeft(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	clock := time.Now()
	svc := &fakeService{deleteErr: errors.New("connection refused")}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	next, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if rc := applyFromCLI(&out, m.dir, next, 200*time.Millisecond, func(string) *httpsManager { return m }); rc != httpsExitLeft {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
}

// 4: superseded. The running service answers for a newer change saved by
// Settings meanwhile: this request is not in force.
func TestHTTPSExitSuperseded(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	dir := t.TempDir()
	next, err := storeHTTPSSettings(dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { // another change is saved and applied before the answer
		for ctx.Err() == nil {
			if req := readApplyRequest(dir); req.Nonce != "" {
				newer, _ := storeHTTPSSettings(dir, httpsSettings{Mode: httpsModeZeroDesk}, "")
				_ = saveJSON(filepath.Join(dir, applyAnswerFile), applyAnswer{Nonce: req.Nonce, Version: newer.Version, Mode: newer.Mode, Removed: []string{}, Left: []cleanupView{}})
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	var out strings.Builder
	if rc := applyFromCLI(&out, dir, next, 5*time.Second, func(string) *httpsManager {
		t.Error("applied by the command although the service answered")
		return newHTTPSManager(dir)
	}); rc != httpsExitNotInForce || !strings.Contains(out.String(), "Another change") {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
}

// 4: superseded after the answer: the service confirmed this version, and
// another change was saved right after; by the time the command checks,
// this request is no longer the one in force.
func TestHTTPSExitSupersededAfterTheAnswer(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	dir := t.TempDir()
	next, err := storeHTTPSSettings(dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if req := readApplyRequest(dir); req.Nonce != "" {
				_, _ = storeHTTPSSettings(dir, httpsSettings{Mode: httpsModeZeroDesk}, "")
				_ = saveJSON(filepath.Join(dir, applyAnswerFile), applyAnswer{Nonce: req.Nonce, Version: req.Version, Mode: httpsModeOff, Removed: []string{}, Left: []cleanupView{}})
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	var out strings.Builder
	if rc := applyFromCLI(&out, dir, next, 5*time.Second, func(string) *httpsManager {
		t.Error("applied by the command although the service answered")
		return newHTTPSManager(dir)
	}); rc != httpsExitNotInForce {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
}

// 4: applying failed. Leaving an own domain needs its token to record the
// removal; when the token file cannot be read the device stays where it
// is (its identity is kept) and the request is not in force.
func TestHTTPSExitApplyingFailed(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	dir := t.TempDir()
	if err := saveJSON(filepath.Join(dir, "device.json"), httpsIdentity{ID: newLocalHTTPSID(), Domain: "a.example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "cloudflare-token"), 0o700); err != nil {
		t.Fatal(err)
	}
	// saved as another process would (storing through this binary would
	// already refuse it)
	next := httpsSettings{Mode: httpsModeOff, Version: 7}
	if err := saveJSON(filepath.Join(dir, "settings.json"), next); err != nil {
		t.Fatal(err)
	}
	if got := loadHTTPSSettings(dir); got.Mode != httpsModeOff || got.Version != 7 {
		t.Fatalf("settings %+v", got)
	}
	var out strings.Builder
	rc := applyFromCLI(&out, dir, next, 200*time.Millisecond, func(string) *httpsManager { return newHTTPSManager(dir) })
	if rc != httpsExitNotInForce || !strings.Contains(out.String(), "could not be applied") {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
	if _, ok, _ := readIdentity(dir); !ok {
		t.Fatal("the identity is gone, so the change was applied after all")
	}
}

// 1: the request cannot be stored; 2: bad flags.
func TestHTTPSExitNotStoredAndBadFlags(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out strings.Builder
	if rc := runHTTPSCommand(&out, nil, "sideways", "", "", ""); rc != httpsExitBadFlags {
		t.Fatalf("unknown mode: rc %d", rc)
	}
	if rc := runHTTPSCommand(&out, nil, "server", "", "", "http://cert.example.com"); rc != httpsExitBadFlags {
		t.Fatalf("plain-HTTP server: rc %d", rc)
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(httpsDir(), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rc := runHTTPSCommand(&out, nil, "off", "", "", ""); rc != httpsExitNotStored {
		t.Fatalf("not stored: rc %d", rc)
	}
}

// exitCode over every combination of what an outcome can say.
func TestHTTPSExitCodeTable(t *testing.T) {
	cases := []struct {
		o    cliApplyOutcome
		want int
	}{
		{cliApplyOutcome{InForce: true}, 0},
		{cliApplyOutcome{InForce: true, Left: []cleanupView{{What: "x"}}}, 3},
		{cliApplyOutcome{InForce: true, Error: "cleanup.json cannot be read"}, 3},
		{cliApplyOutcome{InForce: false, Error: "the token cannot be read"}, 4},
		{cliApplyOutcome{InForce: false}, 4},
		{cliApplyOutcome{Superseded: true, InForce: true}, 4},
	}
	for _, c := range cases {
		if got := c.o.exitCode(); got != c.want {
			t.Errorf("%+v: %d, want %d", c.o, got, c.want)
		}
	}
}

// identityStaleFor asks what queueStaleLocked asks: for every identity and
// mode, the cleanup queue gets an entry exactly when it says stale.
func TestIdentityStaleMatchesTheCleanupQueue(t *testing.T) {
	t.Setenv("ZERODESK_CERT_SERVER", "")
	ids := []httpsIdentity{
		{ID: "abcdefghijkl", Server: defaultCertServer, Secret: "s"},
		{ID: "abcdefghijkl", Server: "https://cert.home.example", Secret: "s"},
		{ID: "abcdefghijkl", Domain: "a.example.com", Token: "t"},
		{ID: "abcdefghijkl"},
	}
	sets := []httpsSettings{
		{Mode: httpsModeOff},
		{Mode: httpsModeZeroDesk},
		{Mode: httpsModeServer, Server: "https://cert.home.example"},
		{Mode: httpsModeServer, Server: "https://other.example"},
		{Mode: httpsModeDomain, Domain: "a.example.com"},
		{Mode: httpsModeDomain, Domain: "b.example.com"},
	}
	for _, id := range ids {
		for _, set := range sets {
			dir := t.TempDir()
			if err := saveJSON(filepath.Join(dir, "device.json"), id); err != nil {
				t.Fatal(err)
			}
			stale, err := queueStaleLocked(dir, set, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if got := identityStaleFor(id, set); got != stale {
				t.Errorf("%+v under %+v: identityStaleFor %v, queue %v", id, set, got, stale)
			}
		}
	}
}

// `zerodesk -claim` exit status: 0 stored, 2 not a claim code, 1 not
// stored because claim.lock cannot be taken (nothing is written then).
func TestClaimExitStatus(t *testing.T) {
	dir := t.TempDir()
	var errOut bytes.Buffer
	if rc := runClaimIn(dir, strings.NewReader("7K3M-Q2PX-7K3M-Q2PX\n"), &errOut, time.Now()); rc != 0 {
		t.Fatalf("rc %d: %s", rc, errOut.String())
	}
	if rec, ok := (&claimState{dir: dir}).load(time.Now()); !ok || rec.Code != "7K3MQ2PX7K3MQ2PX" {
		t.Fatalf("claim %+v %v", rec, ok)
	}
	if rc := runClaimIn(dir, strings.NewReader("12345\n"), &errOut, time.Now()); rc != 2 {
		t.Fatalf("not a claim: rc %d", rc)
	}
	locked := t.TempDir()
	if err := os.Mkdir(filepath.Join(locked, "claim.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if rc := runClaimIn(locked, strings.NewReader("7K3MQ2PX7K3MQ2PX\n"), &errOut, time.Now()); rc != 1 || !strings.Contains(errOut.String(), "claim.lock") {
		t.Fatalf("without the lock: rc %d: %s", rc, errOut.String())
	}
	if _, err := os.Stat(claimPath(locked)); !os.IsNotExist(err) {
		t.Fatal("claim.json written without the lock")
	}
}

// `zerodesk -check-token`: the device's own checks, exit 0/1, and the
// value never in what it prints.
func TestCheckToken(t *testing.T) {
	cf := testCFToken("c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0")
	ts := "tskey-auth-kAbCdEf1CNTRL-0123456789abcdefABCDEF"
	cases := []struct {
		kind, value string
		want        int
	}{
		{"cloudflare-tunnel", cf + "\n", 0},
		{"cloudflare-tunnel", cf, 0},
		{"cloudflare-tunnel", "abcdefgh\n", 1},
		{"cloudflare-tunnel", base64.StdEncoding.EncodeToString([]byte(`{"a":"x","t":"not-a-uuid","s":"y"}`)) + "\n", 1},
		{"cloudflare-tunnel", cf[:20] + "\n" + cf[20:] + "\n", 1}, // breaks the JSON it is written into
		{"cloudflare-tunnel", ts + "\n", 1},
		{"tailscale", ts + "\n", 0},
		{"tailscale", ts + "\r\n", 0},
		{"tailscale", "tskey-\n", 1},
		{"tailscale", " " + ts + "\n", 1}, // stored as it is, the device would refuse it
		{"tailscale", cf + "\n", 1},
		{"tailscale", strings.Repeat("a", maxCheckedToken+10), 1},
		{"vpn", ts, 2},
	}
	for _, c := range cases {
		var errOut bytes.Buffer
		if got := runCheckToken(strings.NewReader(c.value), &errOut, c.kind); got != c.want {
			t.Errorf("%s %q: %d, want %d", c.kind, c.value, got, c.want)
		}
		v := strings.TrimSpace(c.value)
		if len(v) >= 8 && strings.Contains(errOut.String(), v[:8]) {
			t.Errorf("%s: the value is in the output: %s", c.kind, errOut.String())
		}
		if c.want == 1 && errOut.Len() == 0 {
			t.Errorf("%s %q: refused without a word", c.kind, c.value)
		}
	}
}

// The SSH hint names a socket the listener takes, also when it listens on
// IPv6 loopback only, and keeps the one-time path in the local URL.
func TestSSHForwardFollowsTheListener(t *testing.T) {
	cases := []struct {
		sv          serving
		link        string
		spec, local string
	}{
		{serving{Main: "[::1]:9000"}, "http://[::1]:9000/q/abc", "9000:[::1]:9000", "http://localhost:9000/q/abc"},
		{serving{Main: "127.0.0.1:8686"}, "http://127.0.0.1:8686/q/abc", "8686:127.0.0.1:8686", "http://localhost:8686/q/abc"},
		{serving{Main: ":8686"}, "http://203.0.113.9:8686/q/abc", "8686:127.0.0.1:8686", "http://localhost:8686/q/abc"},
		{serving{Main: "203.0.113.9:9000"}, "http://203.0.113.9:9000/q/abc", "9000:203.0.113.9:9000", "http://localhost:9000/q/abc"},
		{serving{Main: "[2001:db8::5]:80"}, "http://[2001:db8::5]/q/abc", "8686:[2001:db8::5]:80", "http://localhost:8686/q/abc"},
	}
	for _, c := range cases {
		spec, local := sshForward(c.sv, c.link)
		if spec != c.spec || local != c.local {
			t.Errorf("%+v: %q %q; want %q %q", c.sv, spec, local, c.spec, c.local)
		}
	}
}

// The service publishes the test-bed settings it runs with; the other
// entries take each one they do not set themselves, and a service without
// them removes the file.
func TestTestBedSettingsReachEveryEntry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZERODESK_ACME_DIRECTORY", "staging")
	t.Setenv("ZERODESK_CERT_SERVER", "https://cert.test.example")
	t.Setenv("ZERODESK_ENTRY_PAGE", "")
	if err := publishTestBedEnv(dir); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, testBedFile)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("testbed.json: %v", err)
	}
	// another process: nothing set, one variable of its own
	os.Unsetenv("ZERODESK_ACME_DIRECTORY")
	t.Setenv("ZERODESK_CERT_SERVER", "https://own.example")
	os.Unsetenv("ZERODESK_ENTRY_PAGE")
	adoptTestBedEnv(dir)
	if !acceptTestCerts() {
		t.Fatal("the staging setting did not reach this entry")
	}
	if got := (httpsSettings{Mode: httpsModeZeroDesk}).apiBase(); got != "https://own.example" {
		t.Fatalf("the entry's own setting was replaced: %s", got)
	}
	if _, set := os.LookupEnv("ZERODESK_ENTRY_PAGE"); set {
		t.Fatal("a variable the service does not set was set")
	}
	// the service runs without them: the file goes
	os.Unsetenv("ZERODESK_ACME_DIRECTORY")
	os.Unsetenv("ZERODESK_CERT_SERVER")
	if err := publishTestBedEnv(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, testBedFile)); !os.IsNotExist(err) {
		t.Fatal("testbed.json kept")
	}
}
