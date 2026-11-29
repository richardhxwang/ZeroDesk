package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The installer writes the new zone's token and settings straight into the
// files. The old zone's records are still removed with the token that
// worked for it, which the identity keeps.
func TestOldZoneCleanedWithItsTokenWhateverReplacedTheFile(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	td := &tokenDomain{fd: &fakeDomain{ca: svc.ca}, cleared: map[string]string{}}
	m.newDomain = td.service
	ctx := context.Background()
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeDomain, Domain: "a.example.com"}, "token-a"); err != nil {
		t.Fatal(err)
	}
	m.step(ctx)
	if !m.status().Ready {
		t.Fatal("zone A not ready")
	}
	// what install.sh --https=domain does: the token file first
	if err := writeFileAtomic(filepath.Join(m.dir, "cloudflare-token"), []byte("token-b\n")); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(filepath.Join(m.dir, "settings.json"), []byte(`{"mode":"domain","domain":"b.example.com"}`)); err != nil {
		t.Fatal(err)
	}
	m.step(ctx)
	if got := td.cleared["a.example.com"]; got != "token-a" {
		t.Fatalf("zone A cleaned with %q", got)
	}
	if st := m.status(); len(st.Cleanup) != 0 || !st.Ready || !strings.HasSuffix(st.Host, ".b.example.com") {
		t.Fatalf("after the switch: %+v", st)
	}
}

// The service answers 401 for a device it removed and for a wrong secret
// alike: the removal is not confirmed, `zerodesk -https` exits non-zero,
// and it stays listed without background retries until the command is run
// again.
func TestUnauthorizedRemovalIsNotConfirmed(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	svc.deleteErr = &apiError{Status: 401, Msg: "unauthorized"}
	next, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	o := applyHTTPSChange(m.dir, next, 300*time.Millisecond, func(string) *httpsManager { return m })
	if o.Code == 0 || len(o.Left) != 1 || !o.Left[0].Stopped || len(o.Removed) != 0 {
		t.Fatalf("outcome %+v", o)
	}
	if st := m.status(); len(st.Cleanup) != 1 || !st.Cleanup[0].Stopped || st.Cleanup[0].Error == "" {
		t.Fatalf("status %+v", st.Cleanup)
	}
	deletes := svc.deletes
	clock = clock.Add(3 * time.Hour)
	m.step(context.Background())
	if svc.deletes != deletes {
		t.Fatal("retried in the background")
	}
	var out strings.Builder
	if rc := applyFromCLI(&out, m.dir, next, 300*time.Millisecond, func(string) *httpsManager { return m }); rc != 3 || svc.deletes != deletes+1 {
		t.Fatalf("rc %d, %d tries: %s", rc, svc.deletes-deletes, out.String())
	}
}

// A step that read the settings before `zerodesk -https off` saved them
// does not cancel the removal the command recorded: it applies what is on
// disk.
func TestStepWithOlderSettingsKeepsTheQueuedRemoval(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	old := m.settings()
	if _, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.reconcile(context.Background(), old); err != nil {
		t.Fatal(err)
	}
	if svc.deletes != 1 || len(pendingCleanups(m.dir)) != 0 || m.settings().Mode != httpsModeOff {
		t.Fatalf("deletes %d, left %+v, mode %s", svc.deletes, pendingCleanups(m.dir), m.settings().Mode)
	}
}

// An answer for another version of the settings (written by a step that
// applied other settings) confirms nothing: the command exits non-zero.
func TestCommandRejectsAnAnswerForAnotherVersion(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	dir := t.TempDir()
	next, err := storeHTTPSSettings(dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { // a service answering every request with older settings
		for ctx.Err() == nil {
			if req := readApplyRequest(dir); req.Nonce != "" {
				_ = saveJSON(filepath.Join(dir, applyAnswerFile), applyAnswer{Nonce: req.Nonce, Version: req.Version - 1, Mode: httpsModeOff, Removed: []string{}, Left: []cleanupView{}})
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	o := applyHTTPSChange(dir, next, 5*time.Second, func(string) *httpsManager {
		t.Error("applied by the command although the service answered")
		return newHTTPSManager(dir)
	})
	if !o.Answered || !o.Superseded || o.Code == 0 {
		t.Fatalf("outcome %+v", o)
	}
	// the running service answers for the version it applied
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	next, _ = storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, "")
	_ = saveJSON(filepath.Join(m.dir, applyRequestFile), applyRequest{Nonce: "n1", Version: next.Version})
	m.answerApplyRequest(context.Background())
	var ans applyAnswer
	if !readJSON(filepath.Join(m.dir, applyAnswerFile), &ans) || ans.Nonce != "n1" || ans.Version != next.Version || ans.Mode != httpsModeOff || len(ans.Removed) != 1 || svc.deletes != 1 {
		t.Fatalf("answer %+v, deletes %d", ans, svc.deletes)
	}
}

// A damaged cleanup.json is an error: no change of mode, from Settings or
// from files another process wrote, deletes the identity whose removal it
// would have to record.
func TestDamagedCleanupFileKeepsTheIdentity(t *testing.T) {
	m, svc, _ := readyManager(t)
	if err := writeFileAtomic(filepath.Join(m.dir, cleanupFile), []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeServer, Server: "https://cert.home.example"}, ""); err == nil {
		t.Fatal("the change was saved over a damaged cleanup.json")
	}
	// settings.json written directly (the installer)
	if err := writeFileAtomic(filepath.Join(m.dir, "settings.json"), []byte(`{"mode":"off"}`)); err != nil {
		t.Fatal(err)
	}
	registers := svc.registers
	m.step(context.Background())
	if _, ok, _ := readIdentity(m.dir); !ok {
		t.Fatal("the identity was deleted without its removal recorded")
	}
	st := m.status()
	if len(st.Cleanup) != 1 || st.Cleanup[0].What != cleanupFile || !strings.Contains(st.Cleanup[0].Error, "damaged") || st.State != "off" && st.Error == "" {
		t.Fatalf("status %+v", st)
	}
	if svc.registers != registers {
		t.Fatal("registered again over the old identity")
	}
}

// A token file that cannot be read is an error, not "no token": the
// identity stays until its removal is recorded.
func TestUnreadableTokenKeepsTheIdentity(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.newDomain = func(string, string) (domainService, error) { return &fakeDomain{ca: svc.ca}, nil }
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeDomain, Domain: "a.example.com"}, "token-a"); err != nil {
		t.Fatal(err)
	}
	m.step(context.Background())
	id, ok, _ := readIdentity(m.dir)
	if !ok {
		t.Fatal("no identity")
	}
	id.Token = "" // an identity from before the token was kept with it
	_ = saveJSON(filepath.Join(m.dir, "device.json"), id)
	tok := filepath.Join(m.dir, "cloudflare-token")
	if err := os.Chmod(tok, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(tok, 0o600) })
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err == nil {
		t.Fatal("switched without the old zone's token")
	}
	if _, ok, _ := readIdentity(m.dir); !ok {
		t.Fatal("the identity was deleted")
	}
}

// A removal that kept failing for a week is no longer retried in the
// background, and stays listed (status and command) as failed.
func TestRemovalThatStoppedRetryingStaysListed(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	svc.deleteErr = errors.New("connection refused")
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(cleanupGiveUp + time.Hour)
	m.step(context.Background())
	st := m.status()
	if len(st.Cleanup) != 1 || !st.Cleanup[0].Stopped || !strings.Contains(st.Cleanup[0].Error, "connection refused") {
		t.Fatalf("status %+v", st.Cleanup)
	}
	deletes := svc.deletes
	clock = clock.Add(2 * cleanupBackoff)
	m.step(context.Background())
	if svc.deletes != deletes {
		t.Fatal("retried in the background after giving up")
	}
	o := applyHTTPSChange(m.dir, m.settings(), 300*time.Millisecond, func(string) *httpsManager { return m })
	if o.Code == 0 || len(o.Left) != 1 || !o.Left[0].Stopped {
		t.Fatalf("outcome %+v", o)
	}
}
