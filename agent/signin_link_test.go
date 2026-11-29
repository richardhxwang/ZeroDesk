package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

// The plain sign-in link names a socket the running service listens on,
// with the right port for http (80 is left out, 443 is not).
func TestPlainLinkFollowsTheServiceSockets(t *testing.T) {
	addrs := []netip.Addr{netip.MustParseAddr("192.168.1.5"), netip.MustParseAddr("203.0.113.9"), netip.MustParseAddr("2001:db8::5")}
	cases := []struct {
		sv     serving
		list   []netip.Addr
		want   string
		public bool
	}{
		{serving{Main: ":9000"}, addrs, "http://192.168.1.5:9000/", false},
		{serving{Main: ":443"}, addrs, "http://192.168.1.5:443/", false},
		{serving{Main: ":80"}, addrs, "http://192.168.1.5/", false},
		{serving{Main: ":8686", Also: "[::]:80"}, addrs, "http://192.168.1.5/", false},
		// bound to the public address only
		{serving{Main: "203.0.113.9:8686"}, addrs, "http://203.0.113.9:8686/", true},
		// loopback only: this machine, through ssh -L
		{serving{Main: "127.0.0.1:8686"}, addrs, "http://127.0.0.1:8686/", true},
		// a server with a public IPv6 address only
		{serving{Main: ":8686"}, []netip.Addr{netip.MustParseAddr("2001:db8::5")}, "http://[2001:db8::5]:8686/", true},
		// 0.0.0.0 takes no IPv6
		{serving{Main: "0.0.0.0:8686"}, []netip.Addr{netip.MustParseAddr("2001:db8::5"), netip.MustParseAddr("203.0.113.9")}, "http://203.0.113.9:8686/", true},
	}
	for _, c := range cases {
		if got, public := plainLinkBase(c.sv, c.list); got != c.want || public != c.public {
			t.Errorf("%+v: %q %v; want %q %v", c.sv, got, public, c.want, c.public)
		}
	}
}

// The CLI reads the sockets the service published, also on a server whose
// account has no runtime directory.
func TestCLIReadsPublishedSockets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "no-such-dir"))
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = writeJSONFile(servingPath(), serving{PID: os.Getpid(), Main: "127.0.0.1:9123"})
	if sv := cliServing(); sv.Main != "127.0.0.1:9123" || sv.port() != 9123 {
		t.Fatalf("CLI sees %+v", sv)
	}
}

// Addresses the listener does not take connections on are not reported
// for HTTPS names.
func TestReportOnlyListenedAddresses(t *testing.T) {
	list := []netip.Addr{netip.MustParseAddr("192.168.1.5"), netip.MustParseAddr("100.101.102.103"), netip.MustParseAddr("2001:db8::5")}
	if got := listenedAddrs(":8686", list); len(got) != 3 {
		t.Fatalf("all addresses: %v", got)
	}
	if got := listenedAddrs("192.168.1.5:8686", list); len(got) != 1 || got[0] != list[0] {
		t.Fatalf("one address: %v", got)
	}
	if got := listenedAddrs("127.0.0.1:8686", list); len(got) != 0 {
		t.Fatalf("loopback only: %v", got)
	}
	if got := listenedAddrs("0.0.0.0:8686", list); len(got) != 2 {
		t.Fatalf("IPv4 only: %v", got)
	}
}
