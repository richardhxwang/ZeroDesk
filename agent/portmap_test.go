package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
	natpmp "github.com/jackpal/go-nat-pmp"
)

func TestBehindCGNAT(t *testing.T) {
	for _, c := range []struct {
		ext, seen string
		want      bool
	}{
		{"203.0.113.7", "", false},
		{"100.64.0.1", "", true},      // shared address space (RFC 6598)
		{"100.127.255.254", "", true}, // top of 100.64/10
		{"100.128.0.1", "", false},    // just above it
		{"10.20.30.40", "", true},
		{"192.168.0.2", "", true},
		{"172.16.5.4", "", true},
		{"203.0.113.7", "203.0.113.7", false},
		{"203.0.113.7", "198.51.100.9", true}, // the internet sees another address
		{"203.0.113.7", "192.168.1.5", false},
	} {
		if got := behindCGNAT(net.ParseIP(c.ext), net.ParseIP(c.seen)); got != c.want {
			t.Errorf("%s seen %s: got %v", c.ext, c.seen, got)
		}
	}
}

func TestDefaultGatewayFromProcRoute(t *testing.T) {
	old := pmRouteFile
	t.Cleanup(func() { pmRouteFile = old })
	pmRouteFile = filepath.Join(t.TempDir(), "route")
	_ = os.WriteFile(pmRouteFile, []byte("Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n"+
		"eth0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"+
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n"), 0o644)
	if gw := defaultGateway(); !gw.Equal(net.ParseIP("192.168.1.1")) {
		t.Fatalf("gateway %v", gw)
	}
}

// ---- a router in memory ----

type fakeRouter struct {
	mu       sync.Mutex
	ext      net.IP
	lease    time.Duration // granted
	refuse   bool
	adds     int
	removes  int
	mapped   map[int]string // external port → internal client:port
	failFrom int            // adds after this many fail (0: never)
}

func (f *fakeRouter) method() string { return "natpmp" }

func (f *fakeRouter) externalIP(context.Context) (net.IP, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ext, nil
}

func (f *fakeRouter) add(_ context.Context, local net.IP, port, ext int, lease time.Duration) (int, time.Duration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.adds++
	if f.refuse || (f.failFrom > 0 && f.adds > f.failFrom) {
		return 0, 0, errors.New("refused")
	}
	if f.mapped == nil {
		f.mapped = map[int]string{}
	}
	f.mapped[ext] = fmt.Sprintf("%s:%d", local, port)
	return ext, f.lease, nil
}

func (f *fakeRouter) remove(_ context.Context, _ net.IP, _, ext int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removes++
	delete(f.mapped, ext)
	return nil
}

func (f *fakeRouter) counts() (adds, removes, mapped int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.adds, f.removes, len(f.mapped)
}

type pmTestEnv struct {
	s   *server
	mux *http.ServeMux
	pm  *portMapper
}

func newPMTestEnv(t *testing.T, router natMapper) *pmTestEnv {
	t.Helper()
	oldD, oldR, oldM, oldH := pmDiscover, pmRetry, pmMinRenew, pmHTTPSFile
	httpsFile := filepath.Join(t.TempDir(), "state.json")
	pmDiscover = func(context.Context) (natMapper, net.IP, error) {
		if router == nil {
			return nil, nil, errors.New("no router")
		}
		return router, net.ParseIP("192.168.1.23"), nil
	}
	pmRetry, pmMinRenew = 100*time.Millisecond, 20*time.Millisecond
	pmHTTPSFile = func() string { return httpsFile }
	e := &pmTestEnv{pm: &portMapper{dir: filepath.Join(t.TempDir(), "connectors"), st: pmState{Status: pmOff}}}
	pmConnMu.Lock()
	prev := pmConn
	pmConn = e.pm
	pmConnMu.Unlock()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		e.pm.stop(ctx)
		cancel()
		pmConnMu.Lock()
		pmConn = prev
		pmConnMu.Unlock()
		pmDiscover, pmRetry, pmMinRenew, pmHTTPSFile = oldD, oldR, oldM, oldH
	})
	e.s = gatewayWithPeers(t)
	e.mux = gatewayMux(e.s)
	return e
}

func (e *pmTestEnv) do(t *testing.T, method, path, body string) pmStatusOut {
	t.Helper()
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out pmStatusOut
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
	}
	return out
}

func (e *pmTestEnv) waitStatus(t *testing.T, want string) pmStatusOut {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		out := e.do(t, "GET", "/api/connectors/portmap", "")
		if out.Status == want {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("status %+v, want %s", out, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Off by default; on maps the port with a lease that is renewed; off (or the
// agent exiting) deletes the mapping.
func TestPortMapLeaseRenewedAndRemoved(t *testing.T) {
	r := &fakeRouter{ext: net.ParseIP("203.0.113.7"), lease: 100 * time.Millisecond}
	e := newPMTestEnv(t, r)
	if out := e.do(t, "GET", "/api/connectors/portmap", ""); out.Enabled || out.Status != pmOff || out.Port != 8686 {
		t.Fatalf("default %+v", out)
	}
	e.do(t, "PUT", "/api/connectors/portmap", `{"enabled":true}`)
	out := e.waitStatus(t, pmMapped)
	if out.External != "203.0.113.7" || out.ExternalPort != 8686 || out.Method != "natpmp" || out.Renews == "" {
		t.Fatalf("mapped %+v", out)
	}
	if r.mapped[8686] != "192.168.1.23:8686" {
		t.Fatalf("router %v", r.mapped)
	}
	waitUntil(t, "lease renewals", func() bool { a, _, _ := r.counts(); return a >= 3 })
	// the switch is remembered
	b, _ := os.ReadFile(e.pm.path())
	if !strings.Contains(string(b), `"enabled": true`) {
		t.Fatalf("saved %s", b)
	}
	e.do(t, "PUT", "/api/connectors/portmap", `{"enabled":false}`)
	if _, removes, mapped := r.counts(); removes != 1 || mapped != 0 {
		t.Fatalf("after off: removes %d, mapped %d", removes, mapped)
	}
	if out := e.do(t, "GET", "/api/connectors/portmap", ""); out.Status != pmOff || out.Enabled {
		t.Fatalf("off %+v", out)
	}
	adds, _, _ := r.counts()
	time.Sleep(150 * time.Millisecond)
	if a, _, _ := r.counts(); a != adds {
		t.Fatal("still renewing after off")
	}
}

func TestPortMapRemovedOnExit(t *testing.T) {
	r := &fakeRouter{ext: net.ParseIP("203.0.113.7"), lease: time.Hour}
	e := newPMTestEnv(t, r)
	e.do(t, "PUT", "/api/connectors/portmap", `{"enabled":true}`)
	e.waitStatus(t, pmMapped)
	shutdownConnectors()
	if _, removes, mapped := r.counts(); removes != 1 || mapped != 0 {
		t.Fatalf("removes %d mapped %d", removes, mapped)
	}
	// still switched on: the next start maps again
	e.pm.loaded = false
	e.pm.start()
	e.waitStatus(t, pmMapped)
}

// A router whose own internet address is private or 100.64/10: no mapping,
// and Settings says why.
func TestPortMapCGNAT(t *testing.T) {
	r := &fakeRouter{ext: net.ParseIP("100.72.1.2"), lease: 100 * time.Millisecond}
	e := newPMTestEnv(t, r)
	e.do(t, "PUT", "/api/connectors/portmap", `{"enabled":true}`)
	out := e.waitStatus(t, pmCGNAT)
	if out.External != "100.72.1.2" {
		t.Fatalf("%+v", out)
	}
	if adds, _, _ := r.counts(); adds != 0 {
		t.Fatal("mapped behind carrier-grade NAT")
	}
	// a mapping made before the address changed is removed
	r.mu.Lock()
	r.ext = net.ParseIP("203.0.113.7")
	r.mu.Unlock()
	e.waitStatus(t, pmMapped)
	r.mu.Lock()
	r.ext = net.ParseIP("10.0.0.2")
	r.mu.Unlock()
	waitUntil(t, "removal", func() bool { _, rm, m := r.counts(); return rm >= 1 && m == 0 })
	e.waitStatus(t, pmCGNAT)
}

func TestPortMapNoRouterShowsManualSteps(t *testing.T) {
	e := newPMTestEnv(t, nil)
	e.do(t, "PUT", "/api/connectors/portmap", `{"enabled":true}`)
	out := e.waitStatus(t, pmNoRouter)
	if out.Port != 8686 {
		t.Fatalf("%+v", out)
	}
}

func TestPortMapRefusedAndReachable(t *testing.T) {
	r := &fakeRouter{ext: net.ParseIP("203.0.113.7"), lease: time.Hour, refuse: true}
	e := newPMTestEnv(t, r)
	e.do(t, "PUT", "/api/connectors/portmap", `{"enabled":true}`)
	if out := e.waitStatus(t, pmFailed); out.Error != pmErrRefused {
		t.Fatalf("%+v", out)
	}
	_ = os.WriteFile(pmHTTPSFile(), []byte(`{"reachable":true,"seen":"203.0.113.7"}`), 0o600)
	r.mu.Lock()
	r.refuse = false
	r.mu.Unlock()
	out := e.waitStatus(t, pmMapped)
	if out.Reachable == nil || !*out.Reachable {
		t.Fatalf("reachable %+v", out)
	}
	if ip, port := portMappedAddress(); !ip.Equal(net.ParseIP("203.0.113.7")) || port != 8686 {
		t.Fatalf("mapped address %v %d", ip, port)
	}
}

// ---- NAT-PMP on the wire: a responder on 127.0.0.1:5351 ----

type pmpResponder struct {
	mu    sync.Mutex
	conn  *net.UDPConn
	reqs  [][]byte
	grant uint32 // lifetime granted
}

func startPMPResponder(t *testing.T) *pmpResponder {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5351})
	if err != nil {
		t.Skipf("cannot listen on 127.0.0.1:5351: %v", err)
	}
	r := &pmpResponder{conn: c, grant: 120}
	t.Cleanup(func() { c.Close() })
	go func() {
		buf := make([]byte, 64)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			req := append([]byte{}, buf[:n]...)
			r.mu.Lock()
			r.reqs = append(r.reqs, req)
			grant := r.grant
			r.mu.Unlock()
			var resp []byte
			switch {
			case n == 2 && req[1] == 0: // external address
				resp = make([]byte, 12)
				resp[1] = 128
				copy(resp[8:], net.ParseIP("198.51.100.20").To4())
			case n == 12 && (req[1] == 1 || req[1] == 2):
				resp = make([]byte, 16)
				resp[1] = 128 + req[1]
				copy(resp[8:10], req[4:6]) // internal port
				life := binary.BigEndian.Uint32(req[8:12])
				ext := binary.BigEndian.Uint16(req[6:8])
				if life == 0 {
					ext = 0
				} else {
					life = min(life, grant)
				}
				binary.BigEndian.PutUint16(resp[10:12], ext)
				binary.BigEndian.PutUint32(resp[12:16], life)
			default:
				continue
			}
			_, _ = c.WriteToUDP(resp, from)
		}
	}()
	return r
}

func TestNATPMPOnTheWire(t *testing.T) {
	r := startPMPResponder(t)
	m := &natPMP{c: natpmp.NewClientWithTimeout(net.IPv4(127, 0, 0, 1), 2*time.Second)}
	ip, err := m.externalIP(t.Context())
	if err != nil || !ip.Equal(net.ParseIP("198.51.100.20")) {
		t.Fatalf("%v %v", ip, err)
	}
	ext, lease, err := m.add(t.Context(), nil, 8686, 8686, pmLease)
	if err != nil || ext != 8686 || lease != 120*time.Second {
		t.Fatalf("%d %s %v", ext, lease, err)
	}
	if err := m.remove(t.Context(), nil, 8686, ext); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	add, del := r.reqs[1], r.reqs[2]
	if add[1] != 2 || binary.BigEndian.Uint16(add[4:6]) != 8686 || binary.BigEndian.Uint32(add[8:12]) != uint32(pmLease/time.Second) {
		t.Fatalf("add request % x", add)
	}
	// deletion: TCP, external port 0, lifetime 0 (RFC 6886 §3.4)
	if del[1] != 2 || binary.BigEndian.Uint16(del[6:8]) != 0 || binary.BigEndian.Uint32(del[8:12]) != 0 {
		t.Fatalf("delete request % x", del)
	}
}

// ---- UPnP-IGD on the wire: a description and a SOAP control URL ----

type fakeIGD struct {
	mu       sync.Mutex
	actions  []string
	leases   []string
	permOnly bool // answer 725 to leases other than 0
	ext      string
}

func (f *fakeIGD) serve(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprint(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion>
<device><deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType><friendlyName>Fake</friendlyName><UDN>uuid:1</UDN>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType><UDN>uuid:2</UDN>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType><UDN>uuid:3</UDN>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><serviceId>urn:upnp-org:serviceId:WANIPConn1</serviceId>
<SCPDURL>/scpd.xml</SCPDURL><controlURL>/ctl</controlURL><eventSubURL>/evt</eventSubURL></service></serviceList>
</device></deviceList></device></deviceList></device></root>`)
	})
	mux.HandleFunc("/ctl", func(w http.ResponseWriter, r *http.Request) {
		action := r.Header.Get("SOAPAction")
		body, _ := io.ReadAll(r.Body)
		var env struct {
			Body struct {
				Inner []byte `xml:",innerxml"`
			} `xml:"Body"`
		}
		_ = xml.Unmarshal(body, &env)
		f.mu.Lock()
		f.actions = append(f.actions, action)
		lease := ""
		if i := strings.Index(string(env.Body.Inner), "<NewLeaseDuration>"); i >= 0 {
			rest := string(env.Body.Inner)[i+len("<NewLeaseDuration>"):]
			lease = rest[:strings.Index(rest, "<")]
			f.leases = append(f.leases, lease)
		}
		permOnly, ext := f.permOnly, f.ext
		f.mu.Unlock()
		w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
		reply := func(inner string) {
			fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>%s</s:Body></s:Envelope>`, inner)
		}
		switch {
		case strings.Contains(action, "#GetExternalIPAddress"):
			reply(`<u:GetExternalIPAddressResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"><NewExternalIPAddress>` + ext + `</NewExternalIPAddress></u:GetExternalIPAddressResponse>`)
		case strings.Contains(action, "#AddPortMapping"):
			if permOnly && lease != "0" {
				w.WriteHeader(500)
				reply(`<s:Fault><faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>725</errorCode><errorDescription>OnlyPermanentLeasesSupported</errorDescription></UPnPError></detail></s:Fault>`)
				return
			}
			reply(`<u:AddPortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/>`)
		case strings.Contains(action, "#DeletePortMapping"):
			reply(`<u:DeletePortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/>`)
		default:
			w.WriteHeader(500)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestUPnPOnTheWire(t *testing.T) {
	f := &fakeIGD{permOnly: true, ext: "198.51.100.30"}
	srv := f.serve(t)
	loc, _ := url.Parse(srv.URL + "/desc.xml")
	clients, err := internetgateway2.NewWANIPConnection1ClientsByURLCtx(t.Context(), loc)
	if err != nil || len(clients) != 1 {
		t.Fatalf("%v %d", err, len(clients))
	}
	m, host := pickIGD([]*upnpIGD{{c: clients[0], host: clients[0].Location.Hostname()}}, nil)
	if m == nil || !host.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("picked %v %v", m, host)
	}
	ip, err := m.externalIP(t.Context())
	if err != nil || !ip.Equal(net.ParseIP("198.51.100.30")) {
		t.Fatalf("%v %v", ip, err)
	}
	ext, lease, err := m.add(t.Context(), net.ParseIP("192.168.1.23"), 8686, 8686, pmLease)
	if err != nil || ext != 8686 || lease != 0 {
		t.Fatalf("%d %s %v", ext, lease, err)
	}
	if err := m.remove(t.Context(), nil, 8686, 8686); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	// a lease first, then without end after error 725, then the deletion
	if len(f.leases) != 2 || f.leases[0] != "7200" || f.leases[1] != "0" || !strings.Contains(f.actions[len(f.actions)-1], "#DeletePortMapping") {
		t.Fatalf("leases %v actions %v", f.leases, f.actions)
	}
}

func TestPickIGDPrefersGateway(t *testing.T) {
	a, b := &upnpIGD{host: "192.168.1.50"}, &upnpIGD{host: "192.168.1.1"}
	if m, _ := pickIGD([]*upnpIGD{a, b}, net.ParseIP("192.168.1.1")); m != b {
		t.Fatal("did not prefer the gateway")
	}
	if m, _ := pickIGD([]*upnpIGD{a, b}, nil); m != a {
		t.Fatal("did not take the first")
	}
	if m, _ := pickIGD(nil, nil); m != nil {
		t.Fatal("picked from nothing")
	}
}
