package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func addrs(list ...string) []netip.Addr {
	var out []netip.Addr
	for _, s := range list {
		out = append(out, netip.MustParseAddr(s))
	}
	return out
}

func addrSet(list ...string) map[netip.Addr]bool {
	m := map[netip.Addr]bool{}
	for _, a := range addrs(list...) {
		m[a] = true
	}
	return m
}

// holdLANName makes this process hold zerodesk.local for one test.
func holdLANName(t *testing.T, addr string) {
	t.Helper()
	lanName.set(lanNameHost, netip.MustParseAddr(addr))
	t.Cleanup(func() { lanName.set("", netip.Addr{}) })
}

func TestLANNameClaimDecision(t *testing.T) {
	own := addrSet("192.0.2.10", "127.0.0.1")
	if !mayClaim(nil, own) {
		t.Error("nobody answers: not claimed")
	}
	if !mayClaim(addrs("192.0.2.10"), own) {
		t.Error("only this device's own answer: not claimed")
	}
	if mayClaim(addrs("192.0.2.10", "192.0.2.20"), own) {
		t.Error("another device answers: claimed anyway")
	}
	if got := otherHolders(addrs("192.0.2.20", "::ffff:192.0.2.20", "192.0.2.10"), own); len(got) != 1 || got[0] != netip.MustParseAddr("192.0.2.20") {
		t.Errorf("otherHolders = %v", got)
	}
	// two holders at once: the lower address keeps it, on both devices
	mine := netip.MustParseAddr("192.0.2.10")
	if !keepHolding(addrs("192.0.2.10", "192.0.2.20"), own, mine) {
		t.Error("lower address gave the name up")
	}
	theirs := addrSet("192.0.2.20")
	if keepHolding(addrs("192.0.2.10", "192.0.2.20"), theirs, netip.MustParseAddr("192.0.2.20")) {
		t.Error("higher address kept the name")
	}
	if !keepHolding(addrs("192.0.2.10"), own, mine) {
		t.Error("only its own answer: gave the name up")
	}
}

func TestAvahiEvent(t *testing.T) {
	cases := []struct {
		line    string
		est     bool
		taken   bool
		failure bool
	}{
		{"Established under name 'zerodesk.local'", true, false, false},
		{"Established under name 'zerodesk #2.local'", false, true, false},
		{"Name collision, picking new name 'zerodesk #2.local'.", false, true, false},
		{"Failed to add address: Local name collision", false, true, false},
		{"Failed to create client object: Daemon not running", false, false, true},
		{"Client failure, exiting: Daemon connection failed", false, false, true},
		{"Server version: avahi 0.8; Host name: zd-debian12.local", false, false, false},
	}
	for _, c := range cases {
		est, err := avahiEvent(c.line, lanNameHost)
		if est != c.est || errors.Is(err, errNameTaken) != c.taken || (err != nil && !errors.Is(err, errNameTaken)) != c.failure {
			t.Errorf("%q: established %v, err %v", c.line, est, err)
		}
	}
}

func packAnswer(t *testing.T, id uint16, rs ...dnsmessage.Resource) []byte {
	t.Helper()
	m := dnsmessage.Message{Header: dnsmessage.Header{ID: id, Response: true, Authoritative: true}, Answers: rs}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func aRecord(name string, ttl uint32, class dnsmessage.Class, ip [4]byte) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name), Type: dnsmessage.TypeA, Class: class, TTL: ttl},
		Body:   &dnsmessage.AResource{A: ip},
	}
}

func TestLANNameAnswers(t *testing.T) {
	flush := dnsmessage.ClassINET | 0x8000 // avahi sets the cache-flush bit
	b := packAnswer(t, 7,
		aRecord("ZeroDesk.local.", 120, flush, [4]byte{192, 0, 2, 20}),
		aRecord("other.local.", 120, dnsmessage.ClassINET, [4]byte{192, 0, 2, 30}),
		aRecord("zerodesk.local.", 0, dnsmessage.ClassINET, [4]byte{192, 0, 2, 40}), // goodbye
	)
	if got := lanNameAnswers(b, 7, lanNameHost); len(got) != 1 || got[0] != netip.MustParseAddr("192.0.2.20") {
		t.Fatalf("answers = %v", got)
	}
	if got := lanNameAnswers(b, 8, lanNameHost); len(got) != 0 {
		t.Fatalf("answer to another query taken: %v", got)
	}
	if got := lanNameAnswers(packAnswer(t, 0, aRecord("zerodesk.local.", 60, dnsmessage.ClassINET, [4]byte{192, 0, 2, 50})), 7, lanNameHost); len(got) != 1 {
		t.Fatalf("multicast-style answer (ID 0) ignored: %v", got)
	}
	q, err := lanNameQuery(7, lanNameHost)
	if err != nil {
		t.Fatal(err)
	}
	if got := lanNameAnswers(q, 7, lanNameHost); len(got) != 0 {
		t.Fatal("a query read as an answer")
	}
}

// fakeNet stands in for the network and the publisher in the loop tests.
type fakeNet struct {
	mu        sync.Mutex
	answers   []netip.Addr // what other machines answer for the name
	mine      []netip.Addr // this device's addresses to publish
	taken     bool         // the publisher reports a collision (avahi's probe)
	published int
	live      *publication
	lastAddrs []netip.Addr
}

func (f *fakeNet) set(fn func(f *fakeNet)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeNet) loop(n *lanNamer) *lanNameLoop {
	return &lanNameLoop{
		n: n, name: lanNameHost,
		retry: 40 * time.Millisecond, poll: 10 * time.Millisecond, establish: time.Second, firstCheck: 10 * time.Millisecond,
		jitter: func() time.Duration { return 0 },
		addrs: func() ([]netip.Addr, []net.Interface, map[netip.Addr]bool) {
			f.mu.Lock()
			defer f.mu.Unlock()
			own := map[netip.Addr]bool{}
			for _, a := range f.mine {
				own[a] = true
			}
			return append([]netip.Addr{}, f.mine...), nil, own
		},
		lookup: func(context.Context, string, []net.Interface) ([]netip.Addr, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			out := append([]netip.Addr{}, f.answers...)
			if f.live != nil {
				out = append(out, f.lastAddrs...) // its own responder answers too
			}
			return out, nil
		},
		publish: func(_ string, a []netip.Addr, _ []net.Interface) (*publication, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.published++
			p := &publication{established: make(chan struct{}), lost: make(chan error, 1)}
			if f.taken {
				p.lost <- errNameTaken
			} else {
				close(p.established)
			}
			var once sync.Once
			p.stop = func() {
				once.Do(func() {
					f.mu.Lock()
					if f.live == p {
						f.live = nil
					}
					f.mu.Unlock()
				})
			}
			if !f.taken {
				f.live, f.lastAddrs = p, append([]netip.Addr{}, a...)
			}
			return p, nil
		},
		logf: func(string, ...any) {},
	}
}

func waitLAN(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLANNameLoop(t *testing.T) {
	t.Run("free name is claimed, then moves away and back", func(t *testing.T) {
		var n lanNamer
		f := &fakeNet{mine: addrs("192.0.2.20")}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go f.loop(&n).run(ctx)
		waitLAN(t, "claimed", func() bool { return n.holds() == lanNameHost })
		// a device with a lower address answers too: this one gives the name up
		f.set(func(f *fakeNet) { f.answers = addrs("192.0.2.10") })
		waitLAN(t, "released", func() bool { return n.holds() == "" })
		f.mu.Lock()
		live := f.live
		f.mu.Unlock()
		if live != nil {
			t.Fatal("publisher still running after the name was given up")
		}
		// and does not take it back while that device holds it
		time.Sleep(100 * time.Millisecond)
		if n.holds() != "" {
			t.Fatal("claimed while another device answers")
		}
		// that device goes away: the name comes back on a later try
		f.set(func(f *fakeNet) { f.answers = nil })
		waitLAN(t, "claimed again", func() bool { return n.holds() == lanNameHost })
	})
	t.Run("name held elsewhere is not claimed", func(t *testing.T) {
		var n lanNamer
		f := &fakeNet{mine: addrs("192.0.2.10"), answers: addrs("192.0.2.99")}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go f.loop(&n).run(ctx)
		time.Sleep(150 * time.Millisecond)
		f.mu.Lock()
		published := f.published
		f.mu.Unlock()
		if n.holds() != "" || published != 0 {
			t.Fatalf("held %q, published %d times", n.holds(), published)
		}
	})
	t.Run("collision reported by the publisher", func(t *testing.T) {
		var n lanNamer
		f := &fakeNet{mine: addrs("192.0.2.10"), taken: true}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go f.loop(&n).run(ctx)
		waitLAN(t, "tried", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.published > 0 })
		time.Sleep(50 * time.Millisecond)
		if n.holds() != "" {
			t.Fatal("held after a collision")
		}
	})
	t.Run("new address is published", func(t *testing.T) {
		var n lanNamer
		f := &fakeNet{mine: addrs("192.0.2.10")}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go f.loop(&n).run(ctx)
		waitLAN(t, "claimed", func() bool { return n.holds() == lanNameHost })
		f.set(func(f *fakeNet) { f.mine = addrs("198.51.100.7") })
		waitLAN(t, "republished", func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.live != nil && sameAddrs(f.lastAddrs, addrs("198.51.100.7")) && n.holds() == lanNameHost
		})
		// no address at all: nothing is held
		f.set(func(f *fakeNet) { f.mine = nil })
		waitLAN(t, "released without an address", func() bool { return n.holds() == "" })
	})
}

func TestGuardSharedName(t *testing.T) {
	s := newTestServer(t)
	h := s.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	get := func(host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, host := range []string{"zerodesk.local", "zerodesk.local:8686"} {
		if w := get(host); w.Code != http.StatusMisdirectedRequest || !strings.Contains(w.Body.String(), "another ZeroDesk") {
			t.Errorf("%s while not held: %d %q", host, w.Code, w.Body.String())
		}
	}
	if w := get("zerodesk.local:8686"); !strings.Contains(w.Body.String(), "http://cardputerzero.local:8686/") {
		t.Errorf("refusal does not name this device's address: %q", w.Body.String())
	}
	holdLANName(t, "192.0.2.10")
	// a page opened at the shared name goes on to this device's own address
	for host, want := range map[string]string{
		"zerodesk.local":      "http://192.0.2.10/",
		"zerodesk.local:8686": "http://192.0.2.10:8686/",
		"ZeroDesk.local.":     "http://192.0.2.10/",
		"zerodesk.local:80":   "http://192.0.2.10/",
	} {
		if w := get(host); w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != want {
			t.Errorf("%s while held: %d %q", host, w.Code, w.Header().Get("Location"))
		}
	}
	r0 := httptest.NewRequest("GET", "/q/abc?x=1", nil)
	r0.Host = "zerodesk.local:8686"
	w0 := httptest.NewRecorder()
	h.ServeHTTP(w0, r0)
	if w0.Header().Get("Location") != "http://192.0.2.10:8686/q/abc?x=1" {
		t.Errorf("path not kept: %q", w0.Header().Get("Location"))
	}
	// the port is the one the connection came in on, also when Host leaves it out
	r1 := httptest.NewRequest("GET", "/", nil)
	r1.Host = "zerodesk.local"
	r1 = r1.WithContext(context.WithValue(r1.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 8686}))
	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, r1)
	if w1.Header().Get("Location") != "http://192.0.2.10:8686/" {
		t.Errorf("port from the socket: %q", w1.Header().Get("Location"))
	}
	// API calls (scripts with the access token) are served there
	ra := httptest.NewRequest("GET", "/api/hello", nil)
	ra.Host = "zerodesk.local:8686"
	wa := httptest.NewRecorder()
	h.ServeHTTP(wa, ra)
	if wa.Code != 200 {
		t.Errorf("API call on the shared name: %d", wa.Code)
	}
	if w := get("zerodesk.evil.example"); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("look-alike name accepted: %d", w.Code)
	}
	// a same-origin POST on the shared name
	r := httptest.NewRequest("POST", "/api/logout", nil)
	r.Host = "zerodesk.local:8686"
	r.Header.Set("Origin", "http://zerodesk.local:8686")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Errorf("same-origin POST on zerodesk.local: %d", w.Code)
	}
}

// No device accepts a session cookie at zerodesk.local, not even the one
// that set it: the name moves between devices, so the cookie would reach
// whichever holds it next. Nobody is signed in there either.
func TestSharedNameCarriesNoSession(t *testing.T) {
	a, b := newTestServer(t), newTestServer(t)
	tok, _, err := a.sessions.create(nil, "pair")
	if err != nil {
		t.Fatal(err)
	}
	holdLANName(t, "192.0.2.10") // both test servers share this process's state
	call := func(s *server, host string) int {
		h := s.guard(s.auth(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
		r := httptest.NewRequest("GET", "/api/session", nil)
		r.Host = host
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: tok})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := call(a, "127.0.0.1:8686"); c != 200 {
		t.Fatalf("device that signed the browser in, at its address: %d", c)
	}
	for _, s := range []*server{a, b} {
		if c := call(s, "zerodesk.local:8686"); c != http.StatusUnauthorized {
			t.Fatalf("session accepted on the shared name: %d", c)
		}
	}
	// no session is started on the shared name
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.Host = "zerodesk.local:8686"
	w := httptest.NewRecorder()
	if _, err := a.issueSession(w, r, "token", "", nil); !errors.Is(err, errSharedName) || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("signed in on the shared name: %v %q", err, w.Header().Get("Set-Cookie"))
	}
}

func TestScreenShowsSharedName(t *testing.T) {
	base := screenInfo{Host: "cardputerzero.local", Own: "cardputerzero.local", Addrs: []string{"192.0.2.10"}}
	// held, with ZeroDesk also on port 80: no port
	info := base
	info.useServing(serving{Main: ":8686", Also: "[::]:80", Shared: lanNameHost})
	if info.Host != lanNameHost || info.Port != "" || info.Link != "192.0.2.10" {
		t.Fatalf("held, port 80: %+v", info)
	}
	// held, port 8686 only
	info = base
	info.useServing(serving{Main: ":8686", Shared: lanNameHost})
	if info.Host != lanNameHost || info.Port != "8686" {
		t.Fatalf("held, 8686: %+v", info)
	}
	// the sign-in code stays on the IP address: phones often cannot resolve .local
	if qr := qrLoginURL(info.Link, info.Port, "aaaaaaaaaaaaaaaa"); !strings.HasPrefix(qr, "http://192.0.2.10:8686/q/") {
		t.Fatalf("QR link %q", qr)
	}
	// not held (or no longer): the device's own name, as before
	info.useServing(serving{Main: ":8686"})
	if info.Host != "cardputerzero.local" || info.Port != "8686" {
		t.Fatalf("not held: %+v", info)
	}
	img, err := renderScreen(320, 170, func() screenInfo {
		i := base
		i.Running = true
		i.useServing(serving{Main: ":8686", Shared: lanNameHost})
		return i
	}())
	if err != nil || img == nil {
		t.Fatalf("render: %v", err)
	}
}

func TestCapabilitiesReportSharedName(t *testing.T) {
	s := &server{keys: newKeyInjector("tca8418")}
	if got := s.capabilities().SharedName; got != "" {
		t.Fatalf("not held: %q", got)
	}
	holdLANName(t, "192.0.2.10")
	if got := s.capabilities().SharedName; got != lanNameHost {
		t.Fatalf("held: %q", got)
	}
	if got := currentServing().Shared; got != lanNameHost {
		t.Fatalf("serving.Shared: %q", got)
	}
}

// A shared name set with -lan-name gets the rules of zerodesk.local: no
// session is accepted or started there, for pages and API calls alike, held
// or not; zerodesk.local stays a shared name too.
func TestCustomSharedNameCarriesNoSession(t *testing.T) {
	if got := sharedLANName(" Desk.Local. ", "cardputerzero"); got != "desk.local" {
		t.Fatalf("normalised name %q", got)
	}
	if sharedLANName("cardputerzero.local", "cardputerzero") != "" || sharedLANName("desk.lan", "x") != "" || sharedLANName("", "x") != "" {
		t.Fatal("own, non-.local or empty name taken as shared")
	}
	lanName.mu.Lock()
	lanName.shared = "desk.local"
	lanName.mu.Unlock()
	t.Cleanup(func() { lanName.mu.Lock(); lanName.shared = ""; lanName.mu.Unlock() })
	s := newTestServer(t)
	tok, _, err := s.sessions.create(nil, "pair")
	if err != nil {
		t.Fatal(err)
	}
	h := s.guard(s.auth(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	call := func(method, path, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Host = host
		r.Header.Set("Origin", "http://"+host)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: tok})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	// not held: refused with this device's own address, like zerodesk.local
	if w := call("GET", "/", "desk.local:8686"); w.Code != http.StatusMisdirectedRequest || !strings.Contains(w.Body.String(), "desk.local leads to another ZeroDesk") {
		t.Fatalf("unheld custom name: %d %q", w.Code, w.Body.String())
	}
	lanName.set("desk.local", netip.MustParseAddr("192.0.2.10"))
	t.Cleanup(func() { lanName.set("", netip.Addr{}) })
	if c := call("GET", "/api/session", "127.0.0.1:8686").Code; c != 200 {
		t.Fatalf("own address: %d", c)
	}
	for _, host := range []string{"desk.local:8686", "DESK.local.:8686", "zerodesk.local:8686"} {
		for _, m := range []string{"GET", "POST"} {
			if c := call(m, "/api/session", host).Code; c == 200 { // 401, or 421 where not held
				t.Fatalf("%s session accepted at %s: %d", m, host, c)
			}
		}
	}
	// a page there goes on to the device's own address and drops the cookie
	if w := call("GET", "/", "desk.local:8686"); w.Code != http.StatusTemporaryRedirect || !strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie+"=;") {
		t.Fatalf("page at the custom name: %d %q", w.Code, w.Header().Get("Set-Cookie"))
	}
	// no session is started there
	for _, host := range []string{"desk.local:8686", "zerodesk.local"} {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.Host = host
		w := httptest.NewRecorder()
		if _, err := s.issueSession(w, r, "token", "", nil); !errors.Is(err, errSharedName) || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("signed in at %s: %v %q", host, err, w.Header().Get("Set-Cookie"))
		}
	}
}
