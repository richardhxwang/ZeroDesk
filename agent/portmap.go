package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/huin/goupnp/soap"
	natpmp "github.com/jackpal/go-nat-pmp"
)

// Router port forwarding (Settings › Connectors): with the user's consent (a
// switch, off by default) the agent asks the router to forward ZeroDesk's
// port, with UPnP-IGD or NAT-PMP, whichever the router answers.
//
//   - The mapping has a lease, renewed at half its life, and is deleted when
//     the switch goes off or the agent exits (startConnectors).
//   - When the router's own internet address is private or 100.64/10
//     (carrier-grade NAT), a mapping cannot make the device reachable: none
//     is made, and Settings says so and suggests Tailscale.
//   - Without UPnP or NAT-PMP, Settings shows how to forward the port by hand.
//
// PCP (NAT-PMP's successor) is not spoken; routers that offer PCP usually
// answer NAT-PMP or UPnP too.

const (
	pmFile        = "portmap.json"
	pmLease       = 2 * time.Hour
	pmDescription = "ZeroDesk"

	pmOff      = "off"
	pmWorking  = "working"   // looking for the router, or mapping
	pmMapped   = "mapped"    // the router forwards the port
	pmCGNAT    = "cgnat"     // the router is itself behind another NAT
	pmNoRouter = "no_router" // no UPnP or NAT-PMP answer: forward by hand
	pmFailed   = "failed"    // the router refused the mapping

	pmErrRefused  = "pm_refused"
	pmErrNoExtern = "pm_no_external"
)

// Replaced in tests.
var (
	pmDiscover  = discoverNAT
	pmRetry     = 5 * time.Minute
	pmMinRenew  = 30 * time.Second
	pmRouteFile = "/proc/net/route"
	pmHTTPSFile = func() string { return filepath.Join(configDir(), "https", "state.json") }
)

// natMapper is a router that maps ports (UPnP-IGD or NAT-PMP).
type natMapper interface {
	method() string
	externalIP(ctx context.Context) (net.IP, error)
	// add maps external port ext to local:port for lease (0: until removed);
	// it returns the external port and lease the router granted.
	add(ctx context.Context, local net.IP, port, ext int, lease time.Duration) (int, time.Duration, error)
	remove(ctx context.Context, local net.IP, port, ext int) error
}

type pmState struct {
	Status       string `json:"status"`
	Method       string `json:"method,omitempty"` // upnp, natpmp
	External     string `json:"external,omitempty"`
	ExternalPort int    `json:"external_port,omitempty"`
	Renews       string `json:"renews,omitempty"` // RFC 3339; "" for a lease without end
	Error        string `json:"error,omitempty"`  // a code
}

type portMapper struct {
	mu      sync.Mutex
	dir     string
	enabled bool
	loaded  bool
	st      pmState
	cancel  context.CancelFunc
	done    chan struct{}
}

var (
	pmConnMu sync.Mutex
	pmConn   *portMapper
)

func connectorPM() *portMapper {
	pmConnMu.Lock()
	defer pmConnMu.Unlock()
	if pmConn == nil {
		pmConn = &portMapper{dir: filepath.Join(configDir(), "connectors"), st: pmState{Status: pmOff}}
	}
	return pmConn
}

func (p *portMapper) path() string { return filepath.Join(p.dir, pmFile) }

func (p *portMapper) loadLocked() {
	if p.loaded {
		return
	}
	p.loaded = true
	var c struct {
		Enabled bool `json:"enabled"`
	}
	if b, err := os.ReadFile(p.path()); err == nil && json.Unmarshal(b, &c) == nil {
		p.enabled = c.Enabled
	}
}

// start begins mapping if the switch was left on.
func (p *portMapper) start() {
	p.mu.Lock()
	p.loadLocked()
	on := p.enabled
	p.mu.Unlock()
	if on {
		p.run()
	}
}

func (p *portMapper) run() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	p.st = pmState{Status: pmWorking}
	go p.loop(ctx, p.done)
}

// stop ends the loop, which deletes the mapping on its way out (within ctx).
func (p *portMapper) stop(ctx context.Context) {
	p.mu.Lock()
	cancel, done := p.cancel, p.done
	p.cancel, p.done = nil, nil
	p.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-ctx.Done():
	}
	p.mu.Lock()
	if p.cancel == nil {
		p.st = pmState{Status: pmOff}
	}
	p.mu.Unlock()
}

func (p *portMapper) set(st pmState) {
	p.mu.Lock()
	p.st = st
	p.mu.Unlock()
}

// pmCurrent is the mapping the loop holds (deleted at its end).
type pmCurrent struct {
	m     natMapper
	local net.IP
	ext   int
}

// loop keeps the mapping while ctx lives, and deletes it at the end.
func (p *portMapper) loop(ctx context.Context, done chan struct{}) {
	defer close(done)
	port := listenPort()
	var cur pmCurrent
	defer func() { cur.drop(port) }()
	for ctx.Err() == nil {
		m, local, err := pmDiscover(ctx)
		if err != nil || m == nil {
			cur.drop(port)
			p.set(pmState{Status: pmNoRouter})
			if !sleepCtx(ctx, pmRetry) {
				return
			}
			continue
		}
		if cur.m != nil && cur.m.method() != m.method() {
			cur.drop(port) // another router, or another protocol
		}
		p.keep(ctx, m, local, port, &cur)
		if !sleepCtx(ctx, pmRetry) {
			return
		}
	}
}

// keep maps the port on m and renews it until that fails or ctx ends.
func (p *portMapper) keep(ctx context.Context, m natMapper, local net.IP, port int, cur *pmCurrent) {
	for ctx.Err() == nil {
		ext, err := m.externalIP(ctx)
		if err != nil || ext == nil || ext.IsUnspecified() {
			p.set(pmState{Status: pmFailed, Method: m.method(), Error: pmErrNoExtern})
			return
		}
		if behindCGNAT(ext, httpsSeen()) {
			cur.drop(port) // a mapping here would only reach the next NAT
			p.set(pmState{Status: pmCGNAT, Method: m.method(), External: ext.String()})
			sleepCtx(ctx, 5*pmRetry)
			return
		}
		want := port
		if cur.m != nil && cur.ext != 0 {
			want = cur.ext
		}
		gotExt, lease, err := m.add(ctx, local, port, want, pmLease)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("portmap: %s refused the mapping: %v", m.method(), err)
				p.set(pmState{Status: pmFailed, Method: m.method(), External: ext.String(), Error: pmErrRefused})
			}
			return
		}
		if cur.m == nil || cur.ext != gotExt {
			log.Printf("portmap: %s forwards port %d to this device (lease %s)", m.method(), gotExt, lease)
		}
		*cur = pmCurrent{m, local, gotExt}
		renew := lease / 2
		st := pmState{Status: pmMapped, Method: m.method(), External: ext.String(), ExternalPort: gotExt}
		if lease == 0 { // a mapping without end: checked again now and then
			renew = 6 * pmRetry
		} else {
			st.Renews = time.Now().Add(renew).UTC().Format(time.RFC3339)
		}
		if renew < pmMinRenew {
			renew = pmMinRenew
		}
		p.set(st)
		if !sleepCtx(ctx, renew) {
			return
		}
	}
}

// drop deletes the mapping, if there is one.
func (c *pmCurrent) drop(port int) {
	if c.m == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err := c.m.remove(ctx, c.local, port, c.ext); err != nil {
		log.Printf("portmap: could not remove the mapping: %v", err)
	} else {
		log.Printf("portmap: mapping removed")
	}
	*c = pmCurrent{}
}

// behindCGNAT: the router's internet address is not one the internet can
// reach (private, shared 100.64/10, …), or differs from the address the
// HTTPS service saw this device come from.
func behindCGNAT(ext net.IP, seen net.IP) bool {
	ip := ext.To4()
	if ip == nil {
		return false
	}
	if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || (ip[0] == 100 && ip[1]&0xc0 == 64) {
		return true
	}
	if s := seen.To4(); s != nil && !s.Equal(ip) && !s.IsPrivate() {
		return true
	}
	return false
}

// httpsState is what the HTTPS part stores about the last address report.
type httpsState struct {
	Reachable *bool  `json:"reachable"`
	Seen      string `json:"seen"`
}

func readHTTPSState() httpsState {
	var st httpsState
	if b, err := os.ReadFile(pmHTTPSFile()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func httpsSeen() net.IP { return net.ParseIP(readHTTPSState().Seen) }

// ---- finding the router ----

// defaultGateway reads the IPv4 default route from /proc/net/route.
func defaultGateway() net.IP {
	f, err := os.Open(pmRouteFile)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // header
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 8 || fs[1] != "00000000" || fs[7] != "00000000" {
			continue
		}
		b, err := hex.DecodeString(fs[2])
		if err != nil || len(b) != 4 {
			continue
		}
		ip := net.IPv4(b[3], b[2], b[1], b[0]) // little-endian
		if !ip.IsUnspecified() {
			return ip
		}
	}
	return nil
}

// localAddrToward is this device's address on the way to ip.
func localAddrToward(ip net.IP) net.IP {
	c, err := net.Dial("udp4", net.JoinHostPort(ip.String(), "5351"))
	if err != nil {
		return nil
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return a.IP
	}
	return nil
}

// discoverNAT asks the default gateway over NAT-PMP and looks for an
// Internet Gateway Device over SSDP at the same time; NAT-PMP wins when both
// answer.
func discoverNAT(ctx context.Context) (natMapper, net.IP, error) {
	gw := defaultGateway()
	type found struct {
		m     natMapper
		local net.IP
	}
	pmpCh, upnpCh := make(chan found, 1), make(chan found, 1)
	go func() {
		if gw == nil {
			pmpCh <- found{}
			return
		}
		c := natpmp.NewClientWithTimeout(gw, 3*time.Second)
		if _, err := c.GetExternalAddress(); err != nil {
			pmpCh <- found{}
			return
		}
		pmpCh <- found{&natPMP{c: c}, localAddrToward(gw)}
	}()
	go func() {
		dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		m, host := discoverIGD(dctx, gw)
		var local net.IP
		if host != nil {
			local = localAddrToward(host)
		}
		upnpCh <- found{m, local}
	}()
	pmp := <-pmpCh
	if pmp.m != nil && pmp.local != nil {
		go func() { <-upnpCh }()
		return pmp.m, pmp.local, nil
	}
	up := <-upnpCh
	if up.m != nil && up.local != nil {
		return up.m, up.local, nil
	}
	return nil, nil, errors.New("no UPnP or NAT-PMP router answered")
}

// igdClient is what the three WAN connection services of goupnp share.
type igdClient interface {
	GetExternalIPAddressCtx(ctx context.Context) (string, error)
	AddPortMappingCtx(ctx context.Context, remoteHost string, extPort uint16, proto string, intPort uint16, client string, enabled bool, desc string, lease uint32) error
	DeletePortMappingCtx(ctx context.Context, remoteHost string, extPort uint16, proto string) error
}

// discoverIGD finds a WAN connection service, preferring the one on the
// default gateway; it returns it with the router's address.
func discoverIGD(ctx context.Context, gw net.IP) (natMapper, net.IP) {
	var cands []*upnpIGD
	if cs, _, err := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); err == nil {
		for _, c := range cs {
			cands = append(cands, &upnpIGD{c: c, host: c.Location.Hostname()})
		}
	}
	if cs, _, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); err == nil {
		for _, c := range cs {
			cands = append(cands, &upnpIGD{c: c, host: c.Location.Hostname()})
		}
	}
	if cs, _, err := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); err == nil {
		for _, c := range cs {
			cands = append(cands, &upnpIGD{c: c, host: c.Location.Hostname()})
		}
	}
	return pickIGD(cands, gw)
}

func pickIGD(cands []*upnpIGD, gw net.IP) (natMapper, net.IP) {
	var first *upnpIGD
	for _, c := range cands {
		ip := net.ParseIP(c.host)
		if ip == nil {
			continue
		}
		if gw != nil && ip.Equal(gw) {
			return c, ip
		}
		if first == nil {
			first = c
		}
	}
	if first == nil {
		return nil, nil
	}
	return first, net.ParseIP(first.host)
}

type upnpIGD struct {
	c    igdClient
	host string
}

func (u *upnpIGD) method() string { return "upnp" }

func (u *upnpIGD) externalIP(ctx context.Context) (net.IP, error) {
	s, err := u.c.GetExternalIPAddressCtx(ctx)
	if err != nil {
		return nil, err
	}
	return net.ParseIP(strings.TrimSpace(s)), nil
}

// upnpOnlyPermanent is UPnP error 725, OnlyPermanentLeasesSupported.
func upnpOnlyPermanent(err error) bool {
	var f *soap.SOAPFaultError
	return errors.As(err, &f) && f.Detail.UPnPError.Errorcode == 725
}

func (u *upnpIGD) add(ctx context.Context, local net.IP, port, ext int, lease time.Duration) (int, time.Duration, error) {
	secs := uint32(lease / time.Second)
	err := u.c.AddPortMappingCtx(ctx, "", uint16(ext), "TCP", uint16(port), local.String(), true, pmDescription, secs)
	if err != nil && secs != 0 && upnpOnlyPermanent(err) {
		lease, secs = 0, 0 // removed when switched off or on exit
		err = u.c.AddPortMappingCtx(ctx, "", uint16(ext), "TCP", uint16(port), local.String(), true, pmDescription, 0)
	}
	if err != nil {
		return 0, 0, err
	}
	return ext, lease, nil
}

func (u *upnpIGD) remove(ctx context.Context, _ net.IP, _, ext int) error {
	return u.c.DeletePortMappingCtx(ctx, "", uint16(ext), "TCP")
}

type natPMP struct{ c *natpmp.Client }

func (n *natPMP) method() string { return "natpmp" }

func (n *natPMP) externalIP(context.Context) (net.IP, error) {
	r, err := n.c.GetExternalAddress()
	if err != nil {
		return nil, err
	}
	a := r.ExternalIPAddress
	return net.IPv4(a[0], a[1], a[2], a[3]), nil
}

func (n *natPMP) add(_ context.Context, _ net.IP, port, ext int, lease time.Duration) (int, time.Duration, error) {
	r, err := n.c.AddPortMapping("tcp", port, ext, int(lease/time.Second))
	if err != nil {
		return 0, 0, err
	}
	if r.MappedExternalPort == 0 || r.PortMappingLifetimeInSeconds == 0 {
		return 0, 0, fmt.Errorf("NAT-PMP granted no mapping")
	}
	return int(r.MappedExternalPort), time.Duration(r.PortMappingLifetimeInSeconds) * time.Second, nil
}

// remove: lifetime 0 and external port 0 delete the mapping (RFC 6886 §3.4).
func (n *natPMP) remove(_ context.Context, _ net.IP, port, _ int) error {
	_, err := n.c.AddPortMapping("tcp", port, 0, 0)
	return err
}

// lanAddress is the address to forward to by hand: the one toward the
// default gateway, else the first private IPv4.
func lanAddress() string {
	if gw := defaultGateway(); gw != nil {
		if ip := localAddrToward(gw); ip != nil {
			return ip.String()
		}
	}
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || virtualInterface(ifc.Name) || strings.HasPrefix(ifc.Name, "tailscale") {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				return n.IP.String()
			}
		}
	}
	return ""
}

// ---- HTTP ----

type pmStatusOut struct {
	Enabled    bool   `json:"enabled"`
	LANAddress string `json:"lan_address,omitempty"`
	Port       int    `json:"port"`
	Reachable  *bool  `json:"reachable,omitempty"` // the HTTPS service's check, when known
	pmState
}

func (p *portMapper) status() pmStatusOut {
	p.mu.Lock()
	p.loadLocked()
	out := pmStatusOut{Enabled: p.enabled, Port: listenPort(), pmState: p.st}
	p.mu.Unlock()
	out.LANAddress = lanAddress()
	if out.Status == pmMapped {
		out.Reachable = readHTTPSState().Reachable
	}
	return out
}

// GET /api/connectors/portmap
func (s *server) handlePMStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, connectorPM().status())
}

// PUT /api/connectors/portmap {enabled}
func (s *server) handlePMSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil || body.Enabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	p := connectorPM()
	p.mu.Lock()
	p.loadLocked()
	p.enabled = *body.Enabled
	err := os.MkdirAll(p.dir, 0o700)
	if err == nil {
		err = writeJSONFile(p.path(), map[string]bool{"enabled": p.enabled})
	}
	p.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if *body.Enabled {
		p.run()
		log.Printf("portmap: switched on")
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		p.stop(ctx)
		cancel()
		log.Printf("portmap: switched off")
	}
	writeJSON(w, http.StatusOK, p.status())
}

// portMappedAddress is the router's internet address while it forwards
// ZeroDesk's port to this device (nil otherwise), with the external port. The
// HTTPS part reports it with the device's own addresses, so the service can
// name it and check that it is reachable.
func portMappedAddress() (net.IP, int) {
	p := connectorPM()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.st.Status != pmMapped {
		return nil, 0
	}
	return net.ParseIP(p.st.External).To4(), p.st.ExternalPort
}
