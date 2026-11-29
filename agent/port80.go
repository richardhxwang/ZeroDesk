package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// The extra listener (-also, :80 by default) that makes
// http://<hostname>.local work without a port. Binding ports below 1024
// needs either CAP_NET_BIND_SERVICE on the binary (the package's postinst
// sets it) or net.ipv4.ip_unprivileged_port_start <= 80. When neither holds,
// Settings offers to allow it once with the administrator password and
// then binds again here, without a restart.

const port80Sysctl = "/etc/sysctl.d/90-zerodesk.conf"

var alsoListen struct {
	mu      sync.Mutex
	addr    string
	handler http.Handler
	up      bool
	bound   string // the socket's address while up, e.g. 127.0.0.1:80 or [::]:80
}

func startAlsoListen(addr string, h http.Handler) {
	alsoListen.mu.Lock()
	alsoListen.addr, alsoListen.handler = addr, h
	alsoListen.mu.Unlock()
	if addr == "" {
		publishServing()
		return
	}
	if err := tryAlsoListen(); err != nil {
		log.Printf("also-listen %s: %v", addr, err)
		publishServing() // tryAlsoListen publishes only when it binds
	}
}

// tryAlsoListen binds the extra address unless it is already serving.
func tryAlsoListen() error {
	bound, err := bindAlsoListen()
	if bound {
		publishServing()
	}
	return err
}

func bindAlsoListen() (bool, error) {
	alsoListen.mu.Lock()
	defer alsoListen.mu.Unlock()
	if alsoListen.up {
		return false, nil
	}
	if alsoListen.addr == "" {
		return false, errors.New("extra listener disabled (-also)")
	}
	ln, err := net.Listen("tcp", alsoListen.addr)
	if err != nil {
		return false, err
	}
	alsoListen.up, alsoListen.bound = true, ln.Addr().String()
	srv := &http.Server{Handler: alsoListen.handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		err := srv.Serve(ln)
		log.Printf("also-listen %s: %v", ln.Addr(), err)
		alsoListen.mu.Lock()
		alsoListen.up, alsoListen.bound = false, ""
		alsoListen.mu.Unlock()
		publishServing()
	}()
	return true, nil
}

func alsoListening() bool {
	alsoListen.mu.Lock()
	defer alsoListen.mu.Unlock()
	return alsoListen.up
}

// allowPort80 lets ordinary programs bind port 80 and above from now on
// (and after reboots), then binds the extra listener. Runs under withAdmin.
func allowPort80() error {
	if _, err := run(10*time.Second, "sudo", "-n", "sh", "-c",
		"echo net.ipv4.ip_unprivileged_port_start=80 > "+port80Sysctl+" && sysctl -q -p "+port80Sysctl); err != nil {
		return err
	}
	return tryAlsoListen()
}

// Where ZeroDesk can be reached, for the links the device screen shows (its
// address and the sign-in QR code). It comes from the sockets this process
// bound, never from probing: another server on port 80 (nginx, say)
// answers a probe too, and a sign-in link sent there would hand it the
// one-time key. Both the port and the address count: an extra listener on
// 127.0.0.1:80 does not make http://<LAN address>/ reach ZeroDesk.

// mainBound is the main listener's own address (ln.Addr()) once main()
// opened it: the real port also for -addr :0, and the real family for
// -addr [::1]:9000.
var mainBound atomic.Pointer[string]

// setMainListener records the main listener's address and publishes it.
func setMainListener(a net.Addr) {
	s := a.String()
	mainBound.Store(&s)
	publishServing()
}

// mainListenAddr is the address the main listener is bound to; -addr
// before main() opened it.
func mainListenAddr() string {
	if p := mainBound.Load(); p != nil {
		return *p
	}
	if f := flag.Lookup("addr"); f != nil { // main.go's -addr; absent in tests
		return f.Value.String()
	}
	return ":8686"
}

// serving is where this ZeroDesk listens. The service publishes it for the
// launcher entry (zerodesk-screen, a separate process).
type serving struct {
	PID  int    `json:"pid"`
	Main string `json:"main"` // the main listener's address (mainListenAddr)
	Also string `json:"also"` // the extra listener's socket, "" when not bound
	// Shared is zerodesk.local while this device holds it (lanname.go)
	Shared string `json:"shared,omitempty"`
}

// currentServing is this process's own listeners.
func currentServing() serving {
	alsoListen.mu.Lock()
	defer alsoListen.mu.Unlock()
	sv := serving{PID: os.Getpid(), Main: mainListenAddr(), Shared: lanName.holds()}
	if alsoListen.up {
		sv.Also = alsoListen.bound
	}
	return sv
}

// listensOn reports whether a socket bound to addr (host:port) accepts
// connections to ip, and its port. An empty or unspecified host (":80",
// "0.0.0.0:80", "[::]:80") accepts them on every address; a host name is
// not resolved, so it never matches.
func listensOn(addr, ip string) (port string, ok bool) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "", false
	}
	if host == "" {
		return port, true
	}
	h, want := net.ParseIP(host), net.ParseIP(ip)
	if h == nil || want == nil {
		return "", false
	}
	if h.IsUnspecified() {
		// 0.0.0.0 takes IPv4 only; :: (Go's dual-stack default) takes both
		return port, h.To4() == nil || want.To4() != nil
	}
	return port, h.Equal(want)
}

// linkPort is the port a link to ip names: "" when ZeroDesk itself listens
// on port 80 at that address, else the -addr port. ok is false when no
// listener of ZeroDesk takes connections to ip.
func (sv serving) linkPort(ip string) (port string, ok bool) {
	if sv.Also != "" {
		if p, ok := listensOn(sv.Also, ip); ok && p == "80" {
			return "", true
		}
	}
	if p, ok := listensOn(sv.Main, ip); ok {
		if p == "80" {
			p = ""
		}
		return p, true
	}
	return "", false
}

// link picks the first of addrs ZeroDesk can be reached at, with its port.
func (sv serving) link(addrs []string) (ip, port string, ok bool) {
	for _, a := range addrs {
		if p, ok := sv.linkPort(a); ok {
			return a, p, true
		}
	}
	return "", "", false
}

// mainPort is the -addr port, for the name.local address when there is no
// network address to check against.
func (sv serving) mainPort() string {
	_, p, err := net.SplitHostPort(sv.Main)
	if err != nil || p == "80" {
		return ""
	}
	return p
}

// port is the -addr port as a number (8686 when it cannot be read).
func (sv serving) port() int {
	_, p, err := net.SplitHostPort(sv.Main)
	n, err2 := strconv.Atoi(p)
	if err != nil || err2 != nil {
		return 8686
	}
	return n
}

// probeAddr is where to check that the main listener answers on this device.
func (sv serving) probeAddr() string {
	host, port, err := net.SplitHostPort(sv.Main)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// portSuffix is ":port", or "" for port 80.
func portSuffix(port string) string {
	if port == "" || port == "80" {
		return ""
	}
	return ":" + port
}

// servingPath is in the user's runtime directory, or in the config
// directory when there is none (a system service on a server has no login
// session, so /run/user/<uid> may not exist); the CLI finds it the same way.
func servingPath() string {
	dir := filepath.Dir(pairingFlagPath())
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		dir = configDir()
	}
	return filepath.Join(dir, "zerodesk-serving")
}

// publishServing writes servingPath; the screen reads it with readServing.
func publishServing() {
	b, _ := json.Marshal(currentServing())
	path := servingPath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = writeFileAtomic(path, b)
}

// readServing returns what the running service published; false when it
// published nothing or the process that did has exited.
func readServing() (serving, bool) {
	var sv serving
	b, err := os.ReadFile(servingPath())
	if err != nil || json.Unmarshal(b, &sv) != nil || sv.PID <= 0 || sv.probeAddr() == "" {
		return serving{}, false
	}
	if err := syscall.Kill(sv.PID, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return serving{}, false
	}
	return sv, true
}
