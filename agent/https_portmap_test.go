package main

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"
)

// While the router forwards the port, the device reports the router's
// internet address too, the service checks the external port, and the
// public name's URL uses that port; the LAN names keep ZeroDesk's own.
func TestPortForwardingIsReported(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	wan := netip.MustParseAddr("203.0.113.7")
	m.mapped = func() (netip.Addr, int) { return wan, 18686 }
	// the fake names every address; the apex is the device's public one
	svc.public = true
	m.step(context.Background())
	rep := m.report()
	if len(rep.Addresses) != 2 || rep.Addresses[1] != wan.String() {
		t.Fatalf("reported %v", rep.Addresses)
	}
	if svc.lastPort != 18686 {
		t.Fatalf("service checked port %d, want the router's 18686", svc.lastPort)
	}
	if rep.Port != 8686 || rep.PublicPort != 18686 {
		t.Fatalf("ports %d / %d", rep.Port, rep.PublicPort)
	}
	v := loadHTTPSView(m.dir, clock)
	if !v.Ready || v.URL != "https://"+v.Public+":18686/" {
		t.Fatalf("URL %q (ready %v)", v.URL, v.Ready)
	}
	// the mapping goes away: reported again without it
	m.mapped = func() (netip.Addr, int) { return netip.Addr{}, 0 }
	puts := svc.puts
	m.step(context.Background())
	if svc.puts == puts || len(m.report().Addresses) != 1 || m.report().PublicPort != 0 || svc.lastPort != 8686 {
		t.Fatalf("after the mapping ended: %d reports, %+v", svc.puts-puts, m.report())
	}
}

// The forwarded address keeps its place when the list is full.
func TestForwardedAddressKeptInAFullList(t *testing.T) {
	m := &httpsManager{port: func() int { return 8686 }}
	var own []netip.Addr
	for i := 1; i <= maxReportedAddrs; i++ {
		own = append(own, netip.AddrFrom4([4]byte{192, 168, 1, byte(i)}))
	}
	m.addrs = func() []netip.Addr { return own }
	wan := netip.MustParseAddr("203.0.113.7")
	m.mapped = func() (netip.Addr, int) { return wan, 8686 }
	list, _, ext := m.reportedAddrs()
	if len(list) != maxReportedAddrs || list[len(list)-1] != wan || ext != 8686 {
		t.Fatalf("%v %d", list, ext)
	}
	// a private "external" address (double NAT) is not reported
	m.mapped = func() (netip.Addr, int) { return netip.MustParseAddr("10.0.0.2"), 8686 }
	if _, _, ext := m.reportedAddrs(); ext != 0 {
		t.Fatal("a private router address was reported as public")
	}
}

// http://<router's internet address>:<port> passes the Host guard while
// the router forwards the port, and not otherwise.
func TestGuardAcceptsForwardedAddress(t *testing.T) {
	prev := mappedAddress
	t.Cleanup(func() { mappedAddress = prev })
	hp := &hostPolicy{name: "box"}
	mappedAddress = func() (net.IP, int) { return net.ParseIP("203.0.113.7").To4(), 8686 }
	if !hp.allowed("203.0.113.7") {
		t.Fatal("forwarded address refused")
	}
	if hp.allowed("203.0.113.8") {
		t.Fatal("another address accepted")
	}
	mappedAddress = func() (net.IP, int) { return nil, 0 }
	if hp.allowed("203.0.113.7") {
		t.Fatal("accepted without a mapping")
	}
}
