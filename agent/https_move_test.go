package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// The router forwards its port 18686 to the device's 8686. A browser on the
// public name (which points at the router) that switches the mode off is
// handed to http://<router>:18686, the way it came in, never to the
// device's private socket address; a browser on a name whose address the
// device does not take is told to stay.
func TestModeChangeBehindNATMovesToTheAddressTheBrowserReached(t *testing.T) {
	prev := mappedAddress
	t.Cleanup(func() { mappedAddress = prev })
	wan := netip.MustParseAddr("203.0.113.7")
	mappedAddress = func() (net.IP, int) { return net.IP(wan.AsSlice()), 18686 }

	put := func(seen string, body string, code int) (*server, *httptest.ResponseRecorder) {
		s := newHTTPSTestServer(t)
		clock := time.Now()
		svc := &fakeService{public: true, seen: seen}
		svc.ca = newFakeCA(t, func() time.Time { return clock })
		m := newTestManager(t, svc, &clock)
		m.mapped = func() (netip.Addr, int) { return wan, 18686 }
		s.https = m
		m.step(context.Background())
		v := m.status()
		if !v.Ready || v.Host != v.Public || v.URL != "https://"+v.Public+":18686/" {
			t.Fatalf("not ready on the public name: %+v", v)
		}
		_, rec, _ := s.sessions.create(nil, "token")
		r := httptest.NewRequest("PUT", "/api/https", strings.NewReader(body))
		r.Host = v.Public + ":18686"
		r.TLS = &tls.ConnectionState{}
		r = r.WithContext(context.WithValue(withSession(r.Context(), rec), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.1.23"), Port: 8686}))
		w := httptest.NewRecorder()
		s.handleHTTPSPut(w, r)
		if w.Code != code {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return s, w
	}

	s, w := put(wan.String(), `{"mode":"off"}`, 200)
	var st httpsStatus
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Move == nil {
		t.Fatalf("no move: %s", w.Body)
	}
	if !strings.HasPrefix(st.Move.URL, "http://203.0.113.7:18686/q/") || !st.Move.Public || st.Move.Stay {
		t.Fatalf("move %+v", st.Move)
	}
	key := strings.TrimPrefix(st.Move.URL, "http://203.0.113.7:18686/q/")
	q := httptest.NewRequest("GET", "/q/"+key, nil)
	q.Host = "203.0.113.7:18686"
	if !s.signInWithHandoff(httptest.NewRecorder(), q, key) {
		t.Fatal("the hand-off does not work on the router's address")
	}

	// the public name points at an address that is neither the device's
	// nor forwarded to it: no plain address is known to work. The browser
	// is asked before the change takes its address away, and told to stay
	// when it goes ahead.
	s, w = put("198.51.100.9", `{"mode":"off"}`, 409)
	if !strings.Contains(w.Body.String(), `"code":"no_way_back"`) || s.https.settings().Mode == httpsModeOff {
		t.Fatalf("not asked first: %s (mode %s)", w.Body, s.https.settings().Mode)
	}
	_, w = put("198.51.100.9", `{"mode":"off","leave":true}`, 200)
	st = httpsStatus{}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Move == nil || st.Move.URL != "" || !st.Move.Stay {
		t.Fatalf("not told to stay: %s", w.Body)
	}
}
