package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// tokenDomain is a domain service that remembers which token each zone's
// records were removed with.
type tokenDomain struct {
	mu      sync.Mutex
	fd      *fakeDomain
	cleared map[string]string // zone → token used to remove its records
	fail    bool
}

func (td *tokenDomain) service(domain, token string) (domainService, error) {
	return &tokenDomainFor{td, domain, token}, nil
}

type tokenDomainFor struct {
	td            *tokenDomain
	domain, token string
}

func (t *tokenDomainFor) SyncRecords(ctx context.Context, id, domain string, want []dnsRecord) (dnsZone, error) {
	return t.td.fd.SyncRecords(ctx, id, domain, want)
}

func (t *tokenDomainFor) RemoveRecords(_ context.Context, zone, _, domain string) (dnsZone, int, error) {
	t.td.mu.Lock()
	defer t.td.mu.Unlock()
	if t.td.fail {
		return dnsZone{}, 0, errors.New("Cloudflare is unreachable")
	}
	t.td.cleared[domain] = t.token
	return fakeZone(domain), 1, nil
}

func (t *tokenDomainFor) Issue(ctx context.Context, csr string) ([]byte, error) {
	return t.td.fd.Issue(ctx, csr)
}

// Moving from one own domain to another removes the first zone's records
// with the first zone's token (it was overwritten before), and a removal
// that fails is kept, reported and retried.
func TestDomainSwitchCleansTheOldZoneWithItsOwnToken(t *testing.T) {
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
	td.fail = true
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeDomain, Domain: "b.example.com"}, "token-b"); err != nil {
		t.Fatal(err)
	}
	st := m.status()
	if len(st.Cleanup) != 1 || st.Cleanup[0].What != "a.example.com" || st.Cleanup[0].Error == "" {
		t.Fatalf("failed removal not reported: %+v", st.Cleanup)
	}
	if b, _ := os.ReadFile(filepath.Join(m.dir, cleanupFile)); !strings.Contains(string(b), "token-a") {
		t.Fatal("the old zone's token was not kept for the removal")
	}
	if fi, _ := os.Stat(filepath.Join(m.dir, cleanupFile)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("cleanup.json mode %v", fi.Mode().Perm())
	}
	td.fail = false
	clock = clock.Add(2 * time.Minute) // past the back-off
	m.step(ctx)
	if got := td.cleared["a.example.com"]; got != "token-a" {
		t.Fatalf("zone A cleaned with %q", got)
	}
	if st := m.status(); len(st.Cleanup) != 0 || !st.Ready || !strings.HasSuffix(st.Host, ".b.example.com") {
		t.Fatalf("after the retry: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(m.dir, cleanupFile)); !os.IsNotExist(err) {
		t.Fatal("cleanup.json kept after the removal")
	}
}

// A service that cannot be reached when the device leaves it is asked
// again later, also in Off mode, until the removal works.
func TestLeavingAServiceRetriesTheRemoval(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	ctx := context.Background()
	m.step(ctx)
	svc.deleteErr = errors.New("connection refused")
	if err := m.apply(ctx, httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	if st := m.status(); st.State != "off" || len(st.Cleanup) != 1 {
		t.Fatalf("%+v", st)
	}
	svc.deleteErr = nil
	clock = clock.Add(2 * time.Minute)
	m.step(ctx)
	if svc.deletes != 2 || len(m.status().Cleanup) != 0 {
		t.Fatalf("deletes %d, left %+v", svc.deletes, m.status().Cleanup)
	}
	calls := svc.deletes
	clock = clock.Add(2 * time.Hour)
	m.step(ctx)
	if svc.deletes != calls {
		t.Fatal("Off contacted the service after the removal")
	}
}

// `zerodesk -https off` with the service running: the service applies the
// change and answers, naming what it removed.
func TestHTTPSCommandWaitsForTheRunningService(t *testing.T) {
	t.Setenv("LC_ALL", "C") // the command prints in the locale's language
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.step(ctx)
	go m.run(ctx)
	next, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	rc := applyFromCLI(&out, m.dir, next, 10*time.Second, func(string) *httpsManager {
		t.Error("applied by the command although the service runs")
		return m
	})
	if rc != 0 || !strings.Contains(out.String(), "switched") || !strings.Contains(out.String(), "Removed this device's names") {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
	if svc.deletes != 1 {
		t.Fatalf("deletes %d", svc.deletes)
	}
}

// Without a running service the command removes the device itself, and
// says when the removal failed (exit 3) instead of claiming it is done.
func TestHTTPSCommandWithoutTheService(t *testing.T) {
	t.Setenv("LC_ALL", "C") // the command prints in the locale's language
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	next, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeOff}, "")
	if err != nil {
		t.Fatal(err)
	}
	svc.deleteErr = errors.New("connection refused")
	var out strings.Builder
	rc := applyFromCLI(&out, m.dir, next, 300*time.Millisecond, func(string) *httpsManager { return m })
	if rc != 3 || !strings.Contains(out.String(), "did not confirm") || !strings.Contains(out.String(), "could not be removed yet") {
		t.Fatalf("rc %d: %s", rc, out.String())
	}
	svc.deleteErr = nil
	out.Reset()
	if rc := applyFromCLI(&out, m.dir, next, 300*time.Millisecond, func(string) *httpsManager { return m }); rc != 0 || !strings.Contains(out.String(), "Removed this device's names") {
		t.Fatalf("second run rc %d: %s", rc, out.String())
	}
	if _, err := os.Stat(filepath.Join(m.dir, "device.json")); !os.IsNotExist(err) {
		t.Fatal("device.json kept")
	}
}

// Switching mode from the secure address that goes away hands the browser
// to the device's plain address, signed in there.
func TestModeSwitchMovesTheBrowserToThePlainAddress(t *testing.T) {
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	s.https = m
	m.step(context.Background())
	v := m.status()
	_, rec, _ := s.sessions.create(nil, "token")
	host := strings.TrimSuffix(strings.TrimPrefix(v.URL, "https://"), "/")
	r := httptest.NewRequest("PUT", "/api/https", strings.NewReader(`{"mode":"off"}`))
	r.Host = host
	r.TLS = &tls.ConnectionState{}
	r = r.WithContext(context.WithValue(withSession(r.Context(), rec), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.1.23"), Port: 8686}))
	w := httptest.NewRecorder()
	s.handleHTTPSPut(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"move":{"url":"http://192.168.1.23:8686/q/`) || !strings.Contains(w.Body.String(), `"public":false`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	i := strings.Index(w.Body.String(), "/q/") + 3
	key := w.Body.String()[i : i+32]
	// the key works on that plain address only
	q := httptest.NewRequest("GET", "/q/"+key, nil)
	q.Host = "192.168.1.23:8686"
	w = httptest.NewRecorder()
	if !s.signInWithHandoff(w, q, key) || !strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
		t.Fatal("hand-off to the plain address did not sign in")
	}
}
