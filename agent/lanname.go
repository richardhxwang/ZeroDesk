package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pion/logging"
	"github.com/pion/mdns/v2"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// The shared name zerodesk.local.
//
// A device is reached at its own name (<hostname>.local, which the system's
// avahi publishes) or at its IP address. ZeroDesk also publishes
// zerodesk.local over mDNS while it runs, so on a network with one ZeroDesk
// that address opens it. Only one device may answer to the name:
//
//   - Before claiming it, the device asks the network who answers for it
//     (lookupLANName). When another machine does, this one keeps its own name
//     and asks again every lanNameRetry, so the name moves to another device
//     once its holder goes away.
//   - With avahi-daemon running and avahi-publish installed, avahi publishes
//     the name (`avahi-publish -a -R`). It probes the name first and reports
//     a conflict with another holder, then or later; ZeroDesk stops the
//     publisher and no longer holds the name. Without them ZeroDesk answers
//     the queries itself (github.com/pion/mdns, sharing port 5353 with an
//     avahi-daemon that has no avahi-publish). That responder does not probe,
//     so while it holds the name ZeroDesk repeats the lookup: when another
//     device answers too, the one with the lower address keeps it.
//   - Only IPv4 addresses are published, the ones ZeroDesk listens on (as
//     the device screen shows them). avahi-publish takes one address per
//     name, so with avahi that is the first of them.
//
// While this device holds the name the Host guard accepts it (hosts.go),
// /api/capabilities and /api/hosts report it and the device screen and the
// pairing prompt show it (serving.Shared). No browser signs in on the name
// itself: a cookie for zerodesk.local would go to whichever device holds
// the name next, which could then use it against this device. A page
// opened at zerodesk.local is sent on to this device's own address first
// (http://<its address>:<port>/, hosts.go), sessions are not started there
// and a zd_session cookie sent there is ignored (sessions.go, main.go).

const (
	lanNameHost      = "zerodesk.local"
	lanNameRetry     = 3 * time.Minute  // how often to try again, and to check for another holder
	lanNamePoll      = 15 * time.Second // how often the addresses are compared
	lanNameEstablish = 30 * time.Second // avahi probes for about 1 s; it may wait for the network
	lanNameLookup    = 2 * time.Second  // how long a lookup listens for answers
)

// errNameTaken: another machine answers for the name.
var errNameTaken = errors.New("the name is used by another machine")

// lanName is this process's state, read by the guard, the capabilities and
// the screen file.
var lanName lanNamer

type lanNamer struct {
	mu       sync.Mutex
	name     string     // the name while this device holds it, else ""
	addr     netip.Addr // the address it leads to while held
	shared   string     // the name -lan-name publishes, held or not
	onChange func()
}

// isSharedName reports whether host (no port, any case, trailing dot
// allowed) is a name that moves between devices: zerodesk.local, and the
// name this device publishes with -lan-name, whether it holds it right now
// or not. No session is started or accepted on such a name (sessions.go).
func isSharedName(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" {
		return false
	}
	if host == lanNameHost {
		return true
	}
	lanName.mu.Lock()
	defer lanName.mu.Unlock()
	return host == lanName.shared
}

// sharedLANName is the -lan-name value as it is published: lower case, no
// trailing dot, a .local name other than this machine's own; else "".
func sharedLANName(name, hostname string) string {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if name == "" || !strings.HasSuffix(name, ".local") || hostname != "" && strings.EqualFold(hostname+".local", name) {
		return ""
	}
	return name
}

// holds returns the shared name while this device holds it, else "".
func (n *lanNamer) holds() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.name
}

// heldAddr is the address the shared name leads to while this device
// holds it.
func (n *lanNamer) heldAddr() (netip.Addr, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.addr, n.name != "" && n.addr.IsValid()
}

// holdsName reports whether host (no port, any case, trailing dot allowed)
// is the shared name and this device holds it.
func (n *lanNamer) holdsName(host string) bool {
	held := n.holds()
	return held != "" && strings.TrimSuffix(strings.ToLower(host), ".") == held
}

func (n *lanNamer) set(name string, addr netip.Addr) {
	n.mu.Lock()
	changed := n.name != name || n.addr != addr
	n.name, n.addr = name, addr
	cb := n.onChange
	n.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
}

// ---- deciding ----

// otherHolders are the answers that are not addresses of this machine.
func otherHolders(answers []netip.Addr, own map[netip.Addr]bool) []netip.Addr {
	var out []netip.Addr
	for _, a := range answers {
		if a = a.Unmap(); !own[a] && !containsAddr(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// mayClaim: nobody else answers for the name.
func mayClaim(answers []netip.Addr, own map[netip.Addr]bool) bool {
	return len(otherHolders(answers, own)) == 0
}

// keepHolding settles two devices answering for the name at once (they
// claimed it at the same moment, or the network was split): the one with
// the lower address keeps it. Both devices compare the same two addresses,
// so exactly one of them gives the name up.
func keepHolding(answers []netip.Addr, own map[netip.Addr]bool, mine netip.Addr) bool {
	for _, o := range otherHolders(answers, own) {
		if o.Less(mine) {
			return false
		}
	}
	return true
}

func containsAddr(list []netip.Addr, a netip.Addr) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}

func sameAddrs(a, b []netip.Addr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---- addresses ----

// lanInterface: an interface other computers on the network reach this one
// through (not loopback, a VPN or a bridge for containers).
func lanInterface(ifc net.Interface) bool {
	return ifc.Flags&net.FlagUp != 0 && ifc.Flags&net.FlagLoopback == 0 && ifc.Flags&net.FlagMulticast != 0 &&
		!strings.HasPrefix(ifc.Name, "tailscale") && !virtualInterface(ifc.Name)
}

// lanIPv4s lists the IPv4 addresses of the LAN interfaces, in interface
// order, and those interfaces. The device screen shows the same list.
func lanIPv4s() ([]string, []net.Interface) {
	var addrs []string
	var ifaces []net.Interface
	all, _ := net.Interfaces()
	for _, ifc := range all {
		if !lanInterface(ifc) {
			continue
		}
		list, _ := ifc.Addrs()
		found := false
		for _, a := range list {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLinkLocalUnicast() {
				addrs = append(addrs, ipn.IP.String())
				found = true
			}
		}
		if found {
			ifaces = append(ifaces, ifc)
		}
	}
	return addrs, ifaces
}

// ownAddrs are all addresses of this machine, so its own answers are not
// taken for another device's.
func ownAddrs() map[netip.Addr]bool {
	own := map[netip.Addr]bool{}
	if list, err := net.InterfaceAddrs(); err == nil {
		for _, a := range list {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(ipn.IP); ok {
					own[ip.Unmap()] = true
				}
			}
		}
	}
	return own
}

// publishAddrs: the LAN addresses ZeroDesk listens on (serving.linkPort),
// the ones the name may lead to.
func publishAddrs(sv serving) ([]netip.Addr, []net.Interface) {
	addrs, ifaces := lanIPv4s()
	var out []netip.Addr
	for _, a := range addrs {
		if _, ok := sv.linkPort(a); !ok {
			continue
		}
		if ip, err := netip.ParseAddr(a); err == nil {
			out = append(out, ip)
		}
	}
	return out, ifaces
}

// ---- the loop ----

// publication is one publisher of the name. established is closed once the
// network accepted it; lost then receives why it stopped (errNameTaken when
// another machine holds the name).
type publication struct {
	established chan struct{}
	lost        chan error
	stop        func()
}

type lanNameLoop struct {
	n                      *lanNamer
	name                   string
	retry, poll, establish time.Duration
	jitter                 func() time.Duration
	addrs                  func() ([]netip.Addr, []net.Interface, map[netip.Addr]bool)
	lookup                 func(ctx context.Context, name string, ifaces []net.Interface) ([]netip.Addr, error)
	publish                func(name string, addrs []netip.Addr, ifaces []net.Interface) (*publication, error)
	lastNote               string
	logf                   func(format string, args ...any)
	firstCheck             time.Duration // the first lookup while holding, sooner than retry
	backendName            func() string
}

// startLANName publishes name (normally zerodesk.local) in the background
// while the process runs. Linux only: elsewhere the system's own responder
// (mDNSResponder) owns port 5353.
func startLANName(name string) {
	h, _ := os.Hostname()
	// the system already publishes <hostname>.local as this machine's own name
	name = sharedLANName(name, h)
	lanName.mu.Lock()
	lanName.shared = name // shared even where it is not published from here
	lanName.mu.Unlock()
	if name == "" || runtime.GOOS != "linux" {
		return
	}
	lanName.mu.Lock()
	lanName.onChange = publishServing // the device screen reads serving.Shared
	lanName.mu.Unlock()
	l := &lanNameLoop{
		n: &lanName, name: name,
		retry: lanNameRetry, poll: lanNamePoll, establish: lanNameEstablish, firstCheck: lanNamePoll,
		jitter: func() time.Duration { return rand.N(time.Minute) },
		addrs: func() ([]netip.Addr, []net.Interface, map[netip.Addr]bool) {
			a, i := publishAddrs(currentServing())
			return a, i, ownAddrs()
		},
		lookup: func(ctx context.Context, name string, ifaces []net.Interface) ([]netip.Addr, error) {
			return lookupLANName(ctx, name, ifaces, lanNameLookup)
		},
		publish: func(name string, addrs []netip.Addr, ifaces []net.Interface) (*publication, error) {
			if avahiPublishes() {
				return avahiPublish(name, addrs[0])
			}
			return pionPublish(name, ifaces)
		},
		backendName: func() string {
			if avahiPublishes() {
				return "avahi"
			}
			return "built-in responder"
		},
		logf: log.Printf,
	}
	go l.run(context.Background())
}

// note logs s when it differs from the last note, so a name held by another
// device is reported once, not every few minutes.
func (l *lanNameLoop) note(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	if s != l.lastNote {
		l.lastNote = s
		l.logf("lan name: %s", s)
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (l *lanNameLoop) run(ctx context.Context) {
	var next time.Time // when to try to claim the name
	for ctx.Err() == nil {
		addrs, ifaces, own := l.addrs()
		if len(addrs) == 0 {
			l.note("no network address to publish %s for", l.name)
			sleepCtx(ctx, l.poll)
			continue
		}
		if wait := time.Until(next); wait > 0 {
			sleepCtx(ctx, min(wait, l.poll))
			continue
		}
		next = time.Now().Add(l.retry + l.jitter())
		answers, err := l.lookup(ctx, l.name, ifaces)
		if err != nil {
			l.note("cannot ask the network about %s: %v", l.name, err)
			continue
		}
		if others := otherHolders(answers, own); len(others) > 0 {
			l.note("%s is used by %v; this device keeps its own name", l.name, others)
			continue
		}
		p, err := l.publish(l.name, addrs, ifaces)
		if err != nil {
			l.note("cannot publish %s: %v", l.name, err)
			continue
		}
		timeout := time.NewTimer(l.establish)
		select {
		case <-p.established:
		case err := <-p.lost:
			p.stop()
			timeout.Stop()
			if errors.Is(err, errNameTaken) {
				l.note("%s is used by another machine; this device keeps its own name", l.name)
			} else {
				l.note("publishing %s failed: %v", l.name, err)
			}
			continue
		case <-timeout.C:
			p.stop()
			l.note("publishing %s did not complete in %v", l.name, l.establish)
			continue
		case <-ctx.Done():
			p.stop()
			timeout.Stop()
			return
		}
		timeout.Stop()
		backend := ""
		if l.backendName != nil {
			backend = " (" + l.backendName() + ")"
		}
		l.note("%s leads to this device at %v%s", l.name, addrs, backend)
		l.n.set(l.name, addrs[0])
		again := l.hold(ctx, p, addrs)
		p.stop()
		l.n.set("", netip.Addr{})
		next = time.Now().Add(again)
	}
}

// hold watches a publication until it should end and returns when to try
// claiming the name again.
func (l *lanNameLoop) hold(ctx context.Context, p *publication, addrs []netip.Addr) time.Duration {
	poll := time.NewTicker(l.poll)
	defer poll.Stop()
	check := time.NewTimer(l.firstCheck)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case err := <-p.lost:
			if errors.Is(err, errNameTaken) {
				l.note("%s was taken by another machine; this device keeps its own name", l.name)
				return l.retry + l.jitter()
			}
			l.note("publishing %s stopped: %v", l.name, err)
			return l.poll
		case <-poll.C:
			if cur, _, _ := l.addrs(); !sameAddrs(cur, addrs) {
				l.note("addresses changed from %v to %v; publishing %s again", addrs, cur, l.name)
				return 0
			}
		case <-check.C:
			check.Reset(l.retry)
			_, ifaces, own := l.addrs()
			if answers, err := l.lookup(ctx, l.name, ifaces); err == nil && !keepHolding(answers, own, addrs[0]) {
				l.note("%s is also answered by %v, which keeps it; this device keeps its own name", l.name, otherHolders(answers, own))
				return l.retry + l.jitter()
			}
		}
	}
}

// ---- asking the network ----

// lookupLANName asks who answers for name: a one-shot ("legacy") mDNS query
// from an ephemeral port (RFC 6762 §6.7), which responders answer by
// unicast, so it needs no share of port 5353 and works next to avahi-daemon.
// It returns the IPv4 addresses in the answers, this machine's own included.
func lookupLANName(ctx context.Context, name string, ifaces []net.Interface, wait time.Duration) ([]netip.Addr, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer c.Close()
	pc := ipv4.NewPacketConn(c)
	_ = pc.SetMulticastTTL(255)
	_ = pc.SetMulticastLoopback(true) // this machine's own responder answers too
	id := uint16(rand.Uint32())
	q, err := lanNameQuery(id, name)
	if err != nil {
		return nil, err
	}
	dst := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	send := func() error {
		if len(ifaces) == 0 {
			_, err := pc.WriteTo(q, nil, dst)
			return err
		}
		var last error
		sent := false
		for i := range ifaces {
			if err := pc.SetMulticastInterface(&ifaces[i]); err != nil {
				last = err
				continue
			}
			if _, err := pc.WriteTo(q, nil, dst); err != nil {
				last = err
				continue
			}
			sent = true
		}
		if !sent {
			return last
		}
		return nil
	}
	if err := send(); err != nil {
		return nil, err
	}
	// a second query halfway, in case the first one was lost
	resent := false
	start := time.Now()
	var out []netip.Addr
	buf := make([]byte, 9000)
	for {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		elapsed := time.Since(start)
		if elapsed >= wait {
			return out, nil
		}
		step := wait - elapsed
		if !resent {
			step = min(step, wait/2-elapsed)
		}
		if step <= 0 {
			resent = true
			_ = send()
			continue
		}
		_ = c.SetReadDeadline(time.Now().Add(step))
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return out, err
		}
		for _, a := range lanNameAnswers(buf[:n], id, name) {
			if !containsAddr(out, a) {
				out = append(out, a)
			}
		}
	}
}

// lanNameQuery is the query packet: one A question for name.
func lanNameQuery(id uint16, name string) ([]byte, error) {
	qn, err := dnsmessage.NewName(name + ".")
	if err != nil {
		return nil, err
	}
	msg := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id},
		Questions: []dnsmessage.Question{{Name: qn, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
	}
	return msg.Pack()
}

// lanNameAnswers reads the IPv4 addresses for name from a response to the
// query with id. A legacy unicast answer repeats the query's ID (RFC 6762
// §6.7); a responder that sends a multicast-style one sets it to 0.
func lanNameAnswers(b []byte, id uint16, name string) []netip.Addr {
	var p dnsmessage.Parser
	h, err := p.Start(b)
	if err != nil || !h.Response || h.ID != id && h.ID != 0 {
		return nil
	}
	if err := p.SkipAllQuestions(); err != nil {
		return nil
	}
	want := strings.ToLower(name + ".")
	var out []netip.Addr
	read := func(next func() (dnsmessage.ResourceHeader, error), body func() (dnsmessage.AResource, error), skip func() error) bool {
		for {
			rh, err := next()
			if errors.Is(err, dnsmessage.ErrSectionDone) {
				return true
			}
			if err != nil {
				return false
			}
			if rh.Type == dnsmessage.TypeA && rh.Class&0x7fff == dnsmessage.ClassINET && strings.ToLower(rh.Name.String()) == want && rh.TTL > 0 {
				r, err := body()
				if err != nil {
					return false
				}
				if a := netip.AddrFrom4(r.A); !containsAddr(out, a) {
					out = append(out, a)
				}
				continue
			}
			if err := skip(); err != nil {
				return false
			}
		}
	}
	if !read(p.AnswerHeader, p.AResource, p.SkipAnswer) {
		return out
	}
	if err := p.SkipAllAuthorities(); err != nil {
		return out
	}
	read(p.AdditionalHeader, p.AResource, p.SkipAdditional)
	return out
}

// ---- avahi ----

// avahiPublishes: avahi-daemon runs and avahi-publish is installed.
func avahiPublishes() bool {
	if _, err := exec.LookPath("avahi-publish"); err != nil {
		return false
	}
	for _, p := range []string{"/run/avahi-daemon/socket", "/var/run/avahi-daemon/socket"} {
		if fi, err := os.Stat(p); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return true
		}
	}
	return false
}

// avahiEvent classifies a line avahi-publish prints (avahi-utils 0.7/0.8,
// in the C locale):
//
//	Established under name 'zerodesk.local'
//	Name collision, picking new name 'zerodesk #2.local'.
//	Failed to add address: Local name collision
//	Failed to create client object: Daemon not running
func avahiEvent(line, name string) (established bool, err error) {
	switch {
	case strings.HasPrefix(line, "Established under name "):
		if strings.EqualFold(strings.Trim(strings.TrimPrefix(line, "Established under name "), "'\". "), name) {
			return true, nil
		}
		return false, errNameTaken // published under another name
	case strings.Contains(line, "collision"):
		return false, errNameTaken
	case strings.HasPrefix(line, "Failed") || strings.Contains(line, "failure"):
		return false, errors.New(strings.TrimSpace(line))
	}
	return false, nil
}

// avahiPublish runs avahi-publish for name and addr. -R leaves out the
// reverse (PTR) record: the address already has one, for the host name.
// The process gets SIGTERM when ZeroDesk exits (sshProcAttr), and
// avahi-daemon then withdraws the name.
func avahiPublish(name string, addr netip.Addr) (*publication, error) {
	cmd := exec.Command("avahi-publish", "-a", "-R", name, addr.String())
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANGUAGE=") // the messages avahiEvent reads
	sshProcAttr(cmd)
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return nil, err
	}
	pw.Close()
	p := &publication{established: make(chan struct{}), lost: make(chan error, 1)}
	var once sync.Once
	lose := func(err error) {
		select {
		case p.lost <- err:
		default:
		}
	}
	exited := make(chan struct{})
	p.stop = func() {
		once.Do(func() {
			killProcessGroup(cmd.Process.Pid)
			select {
			case <-exited:
			case <-time.After(3 * time.Second):
				_ = cmd.Process.Kill()
			}
		})
	}
	lines := make(chan struct{})
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(pr)
		est := false
		for sc.Scan() {
			ok, err := avahiEvent(strings.TrimSpace(sc.Text()), name)
			switch {
			case err != nil:
				lose(err)
				// a collision makes avahi-publish pick another name: stop it
				go p.stop()
			case ok && !est:
				est = true
				close(p.established)
			}
		}
		_, _ = io.Copy(io.Discard, pr)
		pr.Close()
	}()
	go func() {
		err := cmd.Wait()
		close(exited)
		<-lines
		if err == nil {
			err = errors.New("avahi-publish exited")
		}
		lose(fmt.Errorf("avahi-publish: %w", err))
	}()
	return p, nil
}

// ---- built-in responder ----

// pionPublish answers A queries for name on the LAN interfaces with the
// address of the interface each query came in on. It shares port 5353
// (SO_REUSEADDR) with any other responder; the interfaces' addresses are
// read once, which is why the loop publishes again when they change. It
// cannot withdraw the name when it stops, so it answers with a shorter TTL
// than avahi does (60 s): computers stop using a stale answer sooner.
func pionPublish(name string, ifaces []net.Interface) (*publication, error) {
	lc := net.ListenConfig{Control: func(_, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) {
			serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		}); err != nil {
			return err
		}
		return serr
	}}
	pc, err := lc.ListenPacket(context.Background(), "udp4", "0.0.0.0:5353")
	if err != nil {
		return nil, err
	}
	lf := &logging.DefaultLoggerFactory{Writer: log.Writer(), DefaultLogLevel: logging.LogLevelError, ScopeLevels: map[string]logging.LogLevel{}}
	conn, err := mdns.NewServer(ipv4.NewPacketConn(pc), nil,
		mdns.WithLocalNames(name),
		mdns.WithInterfaces(ifaces...),
		mdns.WithRecordTypes(dnsmessage.TypeA),
		mdns.WithResponseTTL(60),
		mdns.WithCacheRefresh(false),
		mdns.WithLoggerFactory(lf),
	)
	if err != nil {
		pc.Close()
		return nil, err
	}
	p := &publication{established: make(chan struct{}), lost: make(chan error, 1)}
	close(p.established) // nothing to probe: the lookup before it checked the name was free
	var once sync.Once
	p.stop = func() { once.Do(func() { _ = conn.Close() }) }
	return p, nil
}
