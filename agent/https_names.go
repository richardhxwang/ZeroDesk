package main

import (
	"net"
	"net/netip"
	"strings"
	"sync"
)

// Names of the secure address (HTTPS): every device has a random id and,
// under a domain (zerodesk.cc by default), one name per address it
// reports, e.g. 192-168-1-23.<id>.zerodesk.cc, plus <id>.zerodesk.cc when
// the device itself holds a public address. https.go keeps them current.

const (
	httpsIDLength    = 12
	maxReportedAddrs = 8
)

// validHTTPSID: 12 characters from [a-z2-7], the service's device id.
func validHTTPSID(s string) bool {
	if len(s) != httpsIDLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z') && !(c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

// addrLabel is the DNS label for a: dots (IPv4) or colons (IPv6) become
// dashes, so "::" becomes "--".
func addrLabel(a netip.Addr) string {
	s := a.Unmap().String()
	if a.Unmap().Is4() {
		return strings.ReplaceAll(s, ".", "-")
	}
	return strings.ReplaceAll(s, ":", "-")
}

// labelAddr reverses addrLabel; ok is false for a label that is no address.
func labelAddr(label string) (netip.Addr, bool) {
	if label == "" {
		return netip.Addr{}, false
	}
	if a, err := netip.ParseAddr(strings.ReplaceAll(label, "-", ".")); err == nil && a.Is4() {
		return a, true
	}
	if a, err := netip.ParseAddr(strings.ReplaceAll(label, "-", ":")); err == nil && a.Is6() && a.Zone() == "" {
		return a, true
	}
	return netip.Addr{}, false
}

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// reportClass orders the addresses a device reports: private IPv4 first,
// then Tailscale/CGNAT, public IPv4, global IPv6. -1 means not reported.
func reportClass(a netip.Addr) int {
	a = a.Unmap()
	switch {
	case !a.IsValid() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() || a.Zone() != "":
		return -1
	case a.Is4():
		if b := a.As4(); b[0] == 0 || b == [4]byte{255, 255, 255, 255} {
			return -1
		}
		if a.IsPrivate() {
			return 0
		}
		if cgnatPrefix.Contains(a) {
			return 1
		}
		return 2
	default:
		// global unicast IPv6 only (2000::/3): ULA and others are not
		// reported, nor addresses whose label would start or end with '-'
		if a.As16()[0]&0xe0 != 0x20 {
			return -1
		}
		l := addrLabel(a)
		if strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") {
			return -1
		}
		return 3
	}
}

// bridgeInterface: container and VM bridges, whose addresses nobody else
// reaches the device at.
func bridgeInterface(name string) bool {
	for _, p := range []string{"docker", "br-", "veth", "virbr", "lxcbr", "lxdbr", "cni", "podman", "flannel", "vnet", "zdtest"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// reportAddrs picks the addresses to report from (interface, address)
// pairs: sorted by reportClass, without duplicates, at most 8, keeping one
// of every class (diverseAddrs).
func reportAddrs(found []ifaceIP) []netip.Addr {
	var buckets [4][]netip.Addr
	seen := map[netip.Addr]bool{}
	for _, f := range found {
		if bridgeInterface(f.iface) {
			continue
		}
		a, ok := netip.AddrFromSlice(f.ip)
		if !ok {
			continue
		}
		a = a.Unmap()
		c := reportClass(a)
		if c < 0 || seen[a] {
			continue
		}
		seen[a] = true
		buckets[c] = append(buckets[c], a)
	}
	var out []netip.Addr
	for _, b := range buckets {
		out = append(out, b...)
	}
	return diverseAddrs(out, maxReportedAddrs, netip.Addr{})
}

// diverseAddrs shortens list to at most n addresses: must (when valid) and
// the first address of every class (LAN, Tailscale, public IPv4, IPv6)
// stay, then the others in list order. The order of list is kept. Four
// addresses on home networks therefore never push out the only one that
// can be reached from elsewhere.
func diverseAddrs(list []netip.Addr, n int, must netip.Addr) []netip.Addr {
	if len(list) <= n {
		return list
	}
	keep := make([]bool, len(list))
	left := n
	take := func(i int) {
		if !keep[i] && left > 0 {
			keep[i], left = true, left-1
		}
	}
	for i, a := range list {
		if must.IsValid() && a == must {
			take(i)
		}
	}
	seen := map[int]bool{}
	for i, a := range list {
		if c := reportClass(a); !seen[c] {
			seen[c] = true
			take(i)
		}
	}
	for i := range list {
		take(i)
	}
	out := make([]netip.Addr, 0, n)
	for i, a := range list {
		if keep[i] {
			out = append(out, a)
		}
	}
	return out
}

// interfaceAddrs lists every (interface, address) pair of the interfaces
// that are up, loopback excluded.
func interfaceAddrs() []ifaceIP {
	var found []ifaceIP
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				found = append(found, ifaceIP{i.Name, ipn.IP})
			}
		}
	}
	return found
}

// localPrefixes are the networks this device has an address on (for the
// one-direction rule: a peer inside one of them is on the same LAN).
func localPrefixes() []netip.Prefix {
	var out []netip.Prefix
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || bridgeInterface(i.Name) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				// the device's own address with its network's length
				if p, err := netip.ParsePrefix(ipn.String()); err == nil {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// httpsNames is what the Host guard accepts besides the usual names: this
// device's own id under its domain. Set by the HTTPS manager.
var httpsNames hostNames

type hostNames struct {
	mu     sync.RWMutex
	id     string
	domain string
}

func (h *hostNames) set(id, domain string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.id, h.domain = id, strings.ToLower(domain)
}

func (h *hostNames) get() (id, domain string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.id, h.domain
}

// allows reports whether host is <id>.<domain> or <label>.<id>.<domain>
// (one DNS label, as the wildcard certificate covers) for this device.
func (h *hostNames) allows(host string) bool {
	id, domain := h.get()
	return ownHTTPSName(host, id, domain)
}

func ownHTTPSName(host, id, domain string) bool {
	if !validHTTPSID(id) || domain == "" {
		return false
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	apex := id + "." + domain
	if host == apex {
		return true
	}
	label, ok := strings.CutSuffix(host, "."+apex)
	return ok && validDNSLabel(label)
}

func validDNSLabel(l string) bool {
	if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for i := 0; i < len(l); i++ {
		if c := l[i]; !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
			return false
		}
	}
	return true
}

// validDomain: a DNS name with at least two labels, lower case.
func validDomain(d string) bool {
	d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
	if len(d) > 200 || !strings.Contains(d, ".") {
		return false
	}
	for _, l := range strings.Split(d, ".") {
		if !validDNSLabel(l) {
			return false
		}
	}
	return true
}

// domainFromNames finds <domain> in names of the form <label>.<id>.<domain>
// or <id>.<domain>.
func domainFromNames(id string, names ...string) string {
	for _, n := range names {
		n = strings.TrimSuffix(strings.ToLower(n), ".")
		if d, ok := strings.CutPrefix(n, id+"."); ok && validDomain(d) {
			return d
		}
		if i := strings.Index(n, "."+id+"."); i > 0 {
			if d := n[i+len(id)+2:]; validDomain(d) {
				return d
			}
		}
	}
	return ""
}

// hostAddr is the address a host in a device URL stands for without asking
// DNS: an IP literal, or the dashed label of a name under any device id.
// The apex (<id>.<domain>) only exists for a public address; public is
// true for it.
func hostAddr(host string) (addr netip.Addr, apex bool) {
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if a, err := netip.ParseAddr(host); err == nil {
		return a.Unmap(), false
	}
	labels := strings.Split(host, ".")
	if len(labels) >= 3 && validHTTPSID(labels[1]) {
		if a, ok := labelAddr(labels[0]); ok {
			return a, false
		}
	}
	if len(labels) >= 2 && validHTTPSID(labels[0]) {
		return netip.Addr{}, true
	}
	return netip.Addr{}, false
}

// reachableFrom is the one-direction rule: a device can open another one
// at addrs if any of them is public, inside one of its own networks, or on
// the Tailscale range while it has a Tailscale address too.
func reachableFrom(addrs []netip.Addr, local []netip.Prefix) bool {
	onTailnet := false
	for _, p := range local {
		if cgnatPrefix.Contains(p.Addr()) {
			onTailnet = true
		}
	}
	for _, a := range addrs {
		a = a.Unmap()
		if !a.IsValid() || a.IsLoopback() || a.IsUnspecified() {
			continue
		}
		if cgnatPrefix.Contains(a) {
			if onTailnet {
				return true
			}
			continue
		}
		if !a.IsPrivate() && !a.IsLinkLocalUnicast() && a.IsGlobalUnicast() {
			return true
		}
		for _, p := range local {
			if p.Contains(a) {
				return true
			}
		}
	}
	return false
}
