package main

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

// A dual-stack device: its own IPv6 address, and an IPv4 router that
// forwards its port 4443 to the device's 8686. The service saw the IPv6
// address, so the public name points there and is checked at 8686; the
// router's address keeps 4443 in its name's URL.
func TestEveryAddressHasItsOwnPort(t *testing.T) {
	v6 := netip.MustParseAddr("2001:db8::23")
	wan := netip.MustParseAddr("203.0.113.7")
	for _, c := range []struct {
		seen              netip.Addr
		checked, apexPort int
	}{
		{v6, 8686, 8686},
		{wan, 4443, 4443},
	} {
		clock := time.Now()
		svc := &fakeService{public: true, seen: c.seen.String()}
		svc.ca = newFakeCA(t, func() time.Time { return clock })
		m := newTestManager(t, svc, &clock)
		m.addrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.23"), v6} }
		m.mapped = func() (netip.Addr, int) { return wan, 4443 }
		m.step(context.Background())
		if svc.lastPort != c.checked {
			t.Errorf("seen %s: the service last checked port %d (reports %v), want %d", c.seen, svc.lastPort, svc.ports, c.checked)
		}
		v := loadHTTPSView(m.dir, clock)
		if !v.Ready || v.URL != "https://"+v.Public+portSuffixHTTPS(c.apexPort)+"/" {
			t.Errorf("seen %s: URL %s", c.seen, v.URL)
		}
		want := map[string]string{
			"192.168.1.23": ":8686/",
			v6.String():    ":8686/",
			wan.String():   ":4443/",
		}
		if c.seen == wan {
			// the network changes: the service now sees the IPv6 address,
			// and the next report is checked at that address's port
			svc.seen = v6.String()
			clock = clock.Add(reportEvery)
			m.step(context.Background())
			if svc.lastPort != 8686 {
				t.Errorf("after the change the service last checked port %d (reports %v)", svc.lastPort, svc.ports)
			}
			svc.seen = wan.String()
			clock = clock.Add(reportEvery)
			m.step(context.Background())
			v = loadHTTPSView(m.dir, clock)
		}
		for a, suffix := range want {
			u := "https://" + v.Names[a] + suffix
			found := false
			for _, x := range v.URLs {
				found = found || x == u
			}
			if !found {
				t.Errorf("seen %s: %s not in %v", c.seen, u, v.URLs)
			}
		}
	}
}

// Nine addresses on home networks and one on Tailscale: the report and
// the sealed blob keep the Tailscale one.
func TestAddressesKeepEveryKindOfNetwork(t *testing.T) {
	var found []ifaceIP
	for i := 1; i <= 9; i++ {
		found = append(found, ifaceIP{"eth0", netip.AddrFrom4([4]byte{192, 168, byte(i), 23}).AsSlice()})
	}
	found = append(found, ifaceIP{"tailscale0", netip.MustParseAddr("100.101.102.103").AsSlice()})
	got := reportAddrs(found)
	if len(got) != maxReportedAddrs || got[len(got)-1] != netip.MustParseAddr("100.101.102.103") {
		t.Fatalf("reported %v", got)
	}

	// four LAN names and a Tailscale one do not fit in one blob: the
	// Tailscale one is kept, a LAN one goes
	id := "abcdefghijkl"
	var urls []string
	for i := 1; i <= 4; i++ {
		urls = append(urls, "https://192-168-10"+string(rune('0'+i))+"-123."+id+".zerodesk.cc:8686/")
	}
	ts := "https://100-101-102-103." + id + ".zerodesk.cc:8686/"
	urls = append(urls, ts)
	keys := deriveCode("7K3MQ2PX7K3MQ2PX")
	blob, err := sealAddresses(keys.EncKey, urls)
	if err != nil {
		t.Fatal(err)
	}
	url, list := openTestBlob(t, keys.EncKey, blob)
	if url != urls[0] || len(list) >= len(urls) {
		t.Fatalf("the test needs a list that does not fit: %v", list)
	}
	has := false
	for _, u := range list {
		has = has || u == ts
	}
	if !has {
		t.Fatalf("the only Tailscale address was left out: %v", list)
	}
}
