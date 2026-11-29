package main

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// signFor issues a certificate for the device's key with exactly names and
// the given validity, from the fake CA.
func signFor(t *testing.T, m *httpsManager, ca *fakeCA, names []string, notBefore, notAfter time.Time) []byte {
	t.Helper()
	key, _, err := loadOrCreateKey(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), DNSNames: names, NotBefore: notBefore, NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// #15: a certificate for the apex and one literal name under the wildcard
// (x.<id>.<domain>) but not the wildcard itself, and one that is not in
// force yet, are neither ready, nor served, nor kept by the renewal.
func TestCertificateNeedsTheExactNamesAndItsWholeValidity(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{public: true}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	v := m.status()
	if !v.Ready || v.Host != v.Public {
		t.Fatalf("not ready on the public name: %+v", v)
	}
	id, domain := v.ID, v.Domain
	for _, c := range []struct {
		name     string
		names    []string
		from, to time.Time
	}{
		{"literal x. name instead of the wildcard", []string{id + "." + domain, "x." + id + "." + domain}, clock.Add(-time.Hour), clock.Add(80 * 24 * time.Hour)},
		{"not in force yet", certNames(id, domain), clock.Add(time.Hour), clock.Add(80 * 24 * time.Hour)},
	} {
		if err := writeFileAtomic(filepath.Join(m.dir, "cert.pem"), signFor(t, m, svc.ca, c.names, c.from, c.to)); err != nil {
			t.Fatal(err)
		}
		m.loadCert()
		if loadHTTPSView(m.dir, clock).Ready {
			t.Errorf("%s: reported as ready", c.name)
		}
		if m.cert.Load() != nil {
			t.Errorf("%s: served", c.name)
		}
		if !needCert(loadDiskCert(m.dir).leaf(), id, domain, clock) {
			t.Errorf("%s: kept by the renewal", c.name)
		}
	}
	// a service that sends a chain not in force yet: refused, not stored
	certs := svc.certs
	svc.ca.now = func() time.Time { return clock.Add(2 * time.Hour) }
	before, _ := os.ReadFile(filepath.Join(m.dir, "cert.pem"))
	err := m.ensureCert(m.settings(), clock, id, domain, func(csr string) ([]byte, error) {
		b, _, err := svc.ca.sign(csr)
		return b, err
	})
	if err == nil || !strings.Contains(err.Error(), "clock") {
		t.Fatalf("a chain not in force yet was accepted: %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(m.dir, "cert.pem")); string(after) != string(before) {
		t.Fatal("a chain not in force yet was stored")
	}
	// a correct one is served again
	svc.ca.now = func() time.Time { return clock }
	m.step(context.Background())
	if svc.certs == certs || !m.status().Ready || m.cert.Load() == nil {
		t.Fatalf("not renewed: %+v", m.status())
	}
}

// #21: while the device's way out keeps switching between IPv4 and IPv6,
// every answer shows the check ran at the other address's port. That
// check is not recorded for the URL of the address the service saw: the
// reachability stays unknown. Once the way out is stable, the check at the
// right port is kept.
func TestCheckAtAnotherAddressesPortIsNotRecorded(t *testing.T) {
	v6 := netip.MustParseAddr("2001:db8::23")
	wan := netip.MustParseAddr("203.0.113.7")
	clock := time.Now()
	no := false
	svc := &fakeService{public: true, reachable: &no}
	svc.seenAt = func(puts int) string { // a different family every time
		if puts%2 == 1 {
			return v6.String()
		}
		return wan.String()
	}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.addrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.23"), v6} }
	m.mapped = func() (netip.Addr, int) { return wan, 4443 }
	m.step(context.Background())
	rep := m.report()
	if m.cert.Load() == nil || rep.Public == "" {
		t.Fatalf("not set up: %+v", rep)
	}
	if rep.Reachable != nil {
		t.Fatalf("a check at port %d was recorded as reachable=%v for %s (ports asked %v)", svc.lastPort, *rep.Reachable, rep.PublicAt, svc.ports)
	}
	// the way out settles on IPv6: the check at 8686 is kept
	yes := true
	svc.reachable = &yes
	svc.seenAt = nil
	svc.seen = v6.String()
	clock = clock.Add(reportEvery)
	m.step(context.Background())
	rep = m.report()
	if rep.Reachable == nil || !*rep.Reachable || svc.lastPort != 8686 || rep.PublicAt != v6.String() {
		t.Fatalf("stable answer not kept: %+v, ports %v", rep, svc.ports)
	}
}

// B3, end of the round: `zerodesk -https off` is saved and answered while
// a step runs for the earlier setting. The step does not register the
// device or report its addresses afterwards for that earlier setting.
func TestRoundEndsAfterANewerSettingWasApplied(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	// a removal left from an earlier mode, due now: the command line saves
	// Off and asks for it while the step tries that removal
	old := cleanupTask{Kind: "service", ID: "zzzzzzzzzzzz", Server: "https://cert.old.example", Secret: "s", Since: clock}
	if err := writeCleanups(m.dir, []cleanupTask{old}); err != nil {
		t.Fatal(err)
	}
	svc.onDelete = func() {
		_ = saveJSON(filepath.Join(m.dir, "settings.json"), httpsSettings{Mode: httpsModeOff, Version: 1})
		_ = saveJSON(filepath.Join(m.dir, applyRequestFile), applyRequest{Nonce: "n1", Version: 1})
	}
	m.step(context.Background())
	var ans applyAnswer
	if !readJSON(filepath.Join(m.dir, applyAnswerFile), &ans) || ans.Nonce != "n1" || ans.Version != 1 || ans.Mode != httpsModeOff {
		t.Fatalf("Off not answered: %+v", ans)
	}
	if svc.registers != 0 || svc.puts != 0 {
		t.Fatalf("after Off was confirmed: %d registrations, %d address reports", svc.registers, svc.puts)
	}
	if _, ok, _ := readIdentity(m.dir); ok {
		t.Fatal("an identity was created after Off was confirmed")
	}
}

// B3: the round also ends when the newer change keeps the mode (saved
// again by the command line): nothing more is done for the older version.
func TestRoundEndsForANewerVersionOfTheSameMode(t *testing.T) {
	m, svc, clock := readyManager(t)
	next, err := storeHTTPSSettings(m.dir, httpsSettings{Mode: httpsModeZeroDesk}, "")
	if err != nil {
		t.Fatal(err)
	}
	m.useSettings(loadHTTPSSettings(m.dir))
	cur := m.settings()
	reads := 0
	m.addrs = func() []netip.Addr { reads++; return []netip.Addr{netip.MustParseAddr("192.168.1.23")} }
	// the command line saves the same mode again while the step runs, and
	// asks for it; the step answers it, then stops
	old := cleanupTask{Kind: "service", ID: "zzzzzzzzzzzz", Server: "https://cert.old.example", Secret: "s", Since: *clock}
	if err := writeCleanups(m.dir, []cleanupTask{old}); err != nil {
		t.Fatal(err)
	}
	svc.onDelete = func() {
		newer := cur
		newer.Version = next.Version + 1
		_ = saveJSON(filepath.Join(m.dir, "settings.json"), newer)
		_ = saveJSON(filepath.Join(m.dir, applyRequestFile), applyRequest{Nonce: "n2", Version: newer.Version})
	}
	m.step(context.Background())
	var ans applyAnswer
	if !readJSON(filepath.Join(m.dir, applyAnswerFile), &ans) || ans.Nonce != "n2" || ans.Version != next.Version+1 {
		t.Fatalf("not answered: %+v", ans)
	}
	if reads != 0 {
		t.Fatalf("the round for version %d went on after version %d was applied", cur.Version, ans.Version)
	}
	// the next round runs for the new version
	svc.onDelete = nil
	m.step(context.Background())
	if reads == 0 || m.settings().Version != next.Version+1 || !m.status().Ready {
		t.Fatalf("next round: %d reads, %+v", reads, m.settings())
	}
}

// B3, inside the round: a change saved after the round started (the
// command line applying Off itself) stops the round before it registers or
// writes DNS records for the earlier setting.
func TestRegistrationAndRecordsOnlyForTheCurrentSetting(t *testing.T) {
	t.Run("register", func(t *testing.T) {
		clock := time.Now()
		svc := &fakeService{}
		svc.ca = newFakeCA(t, func() time.Time { return clock })
		m := newTestManager(t, svc, &clock)
		// step reads the clock in reconcile, for its due removals, then
		// for the round: the change lands right after that last read
		calls := 0
		m.now = func() time.Time {
			calls++
			if calls == 3 {
				_ = saveJSON(filepath.Join(m.dir, "settings.json"), httpsSettings{Mode: httpsModeOff, Version: 1})
			}
			return clock
		}
		m.step(context.Background())
		if calls < 3 {
			t.Fatalf("the clock was read %d times; the test needs the third", calls)
		}
		if svc.registers != 0 {
			t.Fatal("registered for a setting that was replaced")
		}
		if _, ok, _ := readIdentity(m.dir); ok {
			t.Fatal("an identity was stored for a setting that was replaced")
		}
	})
	t.Run("service addresses", func(t *testing.T) {
		m, svc, _ := readyManager(t)
		puts := svc.puts
		m.addrs = func() []netip.Addr {
			_ = saveJSON(filepath.Join(m.dir, "settings.json"), httpsSettings{Mode: httpsModeOff, Version: 9})
			return []netip.Addr{netip.MustParseAddr("192.168.1.99")}
		}
		m.step(context.Background())
		if svc.puts != puts {
			t.Fatal("addresses reported for a setting that was replaced")
		}
	})
	t.Run("own domain records", func(t *testing.T) {
		clock := time.Now()
		svc := &fakeService{}
		svc.ca = newFakeCA(t, func() time.Time { return clock })
		m := newTestManager(t, svc, &clock)
		fd := &fakeDomain{ca: svc.ca}
		m.newDomain = func(string, string) (domainService, error) { return fd, nil }
		if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeDomain, Domain: "home.example.com"}, "tok"); err != nil {
			t.Fatal(err)
		}
		m.addrs = func() []netip.Addr {
			_ = saveJSON(filepath.Join(m.dir, "settings.json"), httpsSettings{Mode: httpsModeOff, Version: 9})
			return []netip.Addr{netip.MustParseAddr("192.168.1.23")}
		}
		m.step(context.Background())
		if fd.syncs != 0 {
			t.Fatal("DNS records written for a setting that was replaced")
		}
	})
}

// B4: a removal of a kind this version does not know, and one with a field
// missing, are kept as they were and listed; they are never run or taken
// for done, and the command reports them as not removed.
func TestUnusableCleanupTasksAreKeptAndReported(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	m, svc, clock := readyManager(t)
	raw := `[{"kind":"sevrice","id":"zzzzzzzzzzzz","server":"https://cert.old.example","secret":"s","since":"2026-01-01T00:00:00Z","future":{"x":1}},` +
		`{"kind":"service","id":"yyyyyyyyyyyy","server":"https://cert.old.example","since":"2026-01-01T00:00:00Z"},` +
		`{"kind":"domain","id":"xxxxxxxxxxxx","token":"t","since":"2026-01-01T00:00:00Z"},` +
		`"not a task"]`
	if err := writeFileAtomic(filepath.Join(m.dir, cleanupFile), []byte(raw)); err != nil {
		t.Fatal(err)
	}
	deletes := svc.deletes
	if _, left, err := m.runCleanups(context.Background(), *clock, true); err != nil || len(left) != 4 {
		t.Fatalf("left %+v, %v", left, err)
	}
	m.step(context.Background())
	if svc.deletes != deletes {
		t.Fatal("an unusable removal was run")
	}
	st := m.status()
	if len(st.Cleanup) != 4 {
		t.Fatalf("not listed: %+v", st.Cleanup)
	}
	for _, c := range st.Cleanup {
		if !c.Stopped || c.Error == "" {
			t.Fatalf("not reported: %+v", c)
		}
	}
	var got, want []json.RawMessage
	b, _ := os.ReadFile(filepath.Join(m.dir, cleanupFile))
	if json.Unmarshal(b, &got) != nil || json.Unmarshal([]byte(raw), &want) != nil || len(got) != len(want) {
		t.Fatalf("cleanup.json now %s", b)
	}
	for i := range want {
		if compactJSON(t, got[i]) != compactJSON(t, want[i]) {
			t.Fatalf("task %d rewritten: %s", i, got[i])
		}
	}
	// the command line: the change is in force, but the removals are not done
	var out strings.Builder
	if rc := applyFromCLI(&out, m.dir, m.settings(), 300*time.Millisecond, func(string) *httpsManager { return m }); rc != 3 {
		t.Fatalf("exit %d: %s", rc, out.String())
	}
	// a new removal is added next to them, and they stay
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	if n := len(pendingCleanups(m.dir)); n != 4 {
		t.Fatalf("%d listed after leaving the service", n)
	}
}

func compactJSON(t *testing.T, b []byte) string {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

// Own domain: a router forwarding 8686 to 8686 and the device's own IPv6
// address. The apex keeps the router's A record next to the AAAA, since
// both are reached at the same port; with another external port it points
// at the device's own address only.
func TestOwnDomainApexKeepsIPv4OnTheSamePort(t *testing.T) {
	v6 := netip.MustParseAddr("2001:db8::23")
	wan := netip.MustParseAddr("203.0.113.7")
	for _, c := range []struct {
		ext   int
		wantA bool
	}{{8686, true}, {4443, false}} {
		clock := time.Now()
		svc := &fakeService{}
		svc.ca = newFakeCA(t, func() time.Time { return clock })
		m := newTestManager(t, svc, &clock)
		fd := &fakeDomain{ca: svc.ca}
		m.newDomain = func(string, string) (domainService, error) { return fd, nil }
		m.addrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.23"), v6} }
		m.mapped = func() (netip.Addr, int) { return wan, c.ext }
		if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeDomain, Domain: "home.example.com"}, "tok"); err != nil {
			t.Fatal(err)
		}
		m.step(context.Background())
		v := m.status()
		apex := v.ID + ".home.example.com"
		hasA, hasAAAA := false, false
		for _, r := range fd.last {
			if r.Name == apex {
				hasA = hasA || r.Type == "A" && r.Content == wan.String()
				hasAAAA = hasAAAA || r.Type == "AAAA" && r.Content == v6.String()
			}
		}
		if hasA != c.wantA || !hasAAAA {
			t.Errorf("external port %d: apex A %v, AAAA %v (%+v)", c.ext, hasA, hasAAAA, fd.last)
		}
		if !v.Ready || v.URL != "https://"+apex+":8686/" {
			t.Errorf("external port %d: URL %s", c.ext, v.URL)
		}
	}
}

// fakeCloudflare is Cloudflare's API with zones, the tokens that can use
// each, and their records.
type fakeCloudflare struct {
	mu      sync.Mutex
	zones   map[string]*cfZone // by ID
	revoked map[string]bool
	nextID  int
}

type cfZone struct {
	name    string
	tokens  []string
	records map[string]cfRecord // by record ID
}

func (f *fakeCloudflare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	answer := func(ok bool, result any) {
		body := map[string]any{"success": ok, "result": result}
		if !ok {
			body["errors"] = []map[string]string{{"message": "Authentication error"}}
		}
		_ = json.NewEncoder(w).Encode(body)
	}
	if f.revoked[tok] {
		w.WriteHeader(http.StatusUnauthorized)
		answer(false, nil)
		return
	}
	sees := func(z *cfZone) bool { return slices.Contains(z.tokens, tok) }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) == 1 && parts[0] == "zones" && r.Method == http.MethodGet:
		out := []map[string]string{}
		for id, z := range f.zones {
			if z.name == r.URL.Query().Get("name") && sees(z) {
				out = append(out, map[string]string{"id": id, "name": z.name})
			}
		}
		answer(true, out)
		return
	case len(parts) >= 2 && parts[0] == "zones":
		z := f.zones[parts[1]]
		if z == nil || !sees(z) {
			w.WriteHeader(http.StatusForbidden)
			answer(false, nil)
			return
		}
		switch {
		case len(parts) == 2 && r.Method == http.MethodGet:
			answer(true, map[string]string{"id": parts[1], "name": z.name})
		case len(parts) == 3 && r.Method == http.MethodGet:
			out := []cfRecord{}
			for _, rec := range z.records {
				if strings.HasSuffix(rec.Name, r.URL.Query().Get("name.endswith")) {
					out = append(out, rec)
				}
			}
			answer(true, out)
		case len(parts) == 3 && r.Method == http.MethodPost:
			var rec cfRecord
			_ = json.NewDecoder(r.Body).Decode(&rec)
			f.nextID++
			rec.ID = strings.Repeat("r", 3) + string(rune('a'+f.nextID))
			z.records[rec.ID] = rec
			answer(true, rec)
		case len(parts) == 4 && r.Method == http.MethodDelete:
			delete(z.records, parts[3])
			answer(true, map[string]string{"id": parts[3]})
		default:
			w.WriteHeader(http.StatusNotFound)
			answer(false, nil)
		}
		return
	}
	w.WriteHeader(http.StatusNotFound)
	answer(false, nil)
}

func (f *fakeCloudflare) count(zone string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.zones[zone].records)
}

func (f *fakeCloudflare) setRevoked(tok string, v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked[tok] = v
}

// cfWithCA uses the fake Cloudflare for records and the fake CA for
// certificates (no ACME).
type cfWithCA struct {
	*cloudflareDomain
	ca *fakeCA
}

func (c cfWithCA) Issue(_ context.Context, csr string) ([]byte, error) {
	b, _, err := c.ca.sign(csr)
	return b, err
}

const (
	parentZone = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	childZone  = "cccccccccccccccccccccccccccccccc"
)

func cloudflareTestManager(t *testing.T) (*httpsManager, *fakeCloudflare, *time.Time) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	cf := &fakeCloudflare{revoked: map[string]bool{}, zones: map[string]*cfZone{
		// example.com, and home.example.com delegated as a zone of its own
		parentZone: {name: "example.com", tokens: []string{"parent-token", "old-token"}, records: map[string]cfRecord{}},
		childZone:  {name: "home.example.com", tokens: []string{"old-token"}, records: map[string]cfRecord{}},
	}}
	srv := httptest.NewServer(cf)
	t.Cleanup(srv.Close)
	m.newDomain = func(domain, token string) (domainService, error) {
		return cfWithCA{&cloudflareDomain{token: token, domain: domain, dir: m.dir, hc: srv.Client(), api: srv.URL}, svc.ca}, nil
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeDomain, Domain: "home.example.com"}, "old-token"); err != nil {
		t.Fatal(err)
	}
	m.step(context.Background())
	if !m.status().Ready || cf.count(childZone) == 0 {
		t.Fatalf("not published in home.example.com: %+v", m.status())
	}
	if id, _, _ := readIdentity(m.dir); id.Zone != childZone {
		t.Fatalf("zone kept with the identity: %q", id.Zone)
	}
	return m, cf, &clock
}

// The old domain is a zone of its own; the token that published there no
// longer works, and the other one only sees the parent zone. Finding
// nothing in the parent zone does not confirm the removal: it stays listed
// until the zone the records are in confirms it.
func TestRemovalIsOnlyConfirmedInTheZoneOfTheRecords(t *testing.T) {
	m, cf, _ := cloudflareTestManager(t)
	cf.setRevoked("old-token", true)
	if err := writeFileAtomic(filepath.Join(m.dir, "cloudflare-token"), []byte("parent-token\n")); err != nil {
		t.Fatal(err)
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	left := pendingCleanups(m.dir)
	if len(left) != 1 || left[0].What != "home.example.com" || left[0].Error == "" {
		t.Fatalf("the removal was taken for done: %+v", left)
	}
	if cf.count(childZone) == 0 {
		t.Fatal("the test needs the records to be still there")
	}
	// a record from before zones were kept: the lookup with the other token
	// finds only the parent zone, empty, which confirms nothing either
	list, err := readCleanups(m.dir)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	list[0].Zone = ""
	if err := writeCleanups(m.dir, list); err != nil {
		t.Fatal(err)
	}
	if _, left, _ := m.runCleanups(context.Background(), m.now(), true); len(left) != 1 {
		t.Fatalf("a lookup in the parent zone confirmed the removal: %+v", left)
	}
	list[0].Zone = childZone
	if err := writeCleanups(m.dir, list); err != nil {
		t.Fatal(err)
	}
	// the publishing token works again: removed in its zone
	cf.setRevoked("old-token", false)
	if done, left, _ := m.runCleanups(context.Background(), m.now(), true); len(left) != 0 || len(done) != 1 || cf.count(childZone) != 0 {
		t.Fatalf("done %v, left %+v, %d records", done, left, cf.count(childZone))
	}
}

// The domain is found in another zone than the one its records were
// written to (a new token sees another zone): the records there are
// removed before the zone kept with the identity changes.
func TestRecordsMoveOutOfTheZoneTheyWerePublishedIn(t *testing.T) {
	m, cf, clock := cloudflareTestManager(t)
	if err := writeFileAtomic(filepath.Join(m.dir, "cloudflare-token"), []byte("parent-token\n")); err != nil {
		t.Fatal(err)
	}
	cf.setRevoked("old-token", true)
	*clock = clock.Add(reportEvery)
	m.step(context.Background())
	if id, _, _ := readIdentity(m.dir); id.Zone != childZone || cf.count(childZone) == 0 {
		t.Fatalf("the zone changed although its records could not be removed: %q, %d", id.Zone, cf.count(childZone))
	}
	cf.setRevoked("old-token", false)
	*clock = clock.Add(time.Hour) // after the back-off
	m.step(context.Background())
	if id, _, _ := readIdentity(m.dir); id.Zone != parentZone || cf.count(childZone) != 0 || cf.count(parentZone) == 0 {
		t.Fatalf("zone %q, %d records left in home.example.com, %d in example.com", id.Zone, cf.count(childZone), cf.count(parentZone))
	}
}

// codeIssuer changes with the issuing service and the identity there.
func TestCodeIssuerFollowsTheService(t *testing.T) {
	m, _, clock := readyManager(t)
	a := codeIssuer(loadHTTPSView(m.dir, *clock))
	if a == "" || !strings.Contains(a, defaultCertServer) {
		t.Fatalf("issuer %q", a)
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeServer, Server: "https://cert.example.com"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := codeIssuer(loadHTTPSView(m.dir, *clock)); got != "" {
		t.Fatalf("issuer %q before the new service is ready", got)
	}
	m.step(context.Background())
	b := codeIssuer(loadHTTPSView(m.dir, *clock))
	if b == "" || b == a || !strings.HasPrefix(b, "https://cert.example.com ") {
		t.Fatalf("issuer %q after moving from %q", b, a)
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	if got := codeIssuer(loadHTTPSView(m.dir, *clock)); got != "" {
		t.Fatalf("issuer %q while off", got)
	}
}
