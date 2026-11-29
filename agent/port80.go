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
	alsoListen.up = true
	srv := &http.Server{Handler: alsoListen.handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		err := srv.Serve(ln)
		log.Printf("also-listen %s: %v", ln.Addr(), err)
		alsoListen.mu.Lock()
		alsoListen.up = false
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
// address and the sign-in QR code). It comes from what this process bound,
// never from probing ports: another server on port 80 (nginx, say) answers
// a probe too, and a sign-in link sent there would hand it the one-time key.

// mainListenPort is the port of -addr, the listener main() serves on.
func mainListenPort() string {
	addr := ":8686"
	if f := flag.Lookup("addr"); f != nil { // main.go's -addr; absent in tests
		addr = f.Value.String()
	}
	if _, port, err := net.SplitHostPort(addr); err == nil && port != "" {
		return port
	}
	return "8686"
}

// servedPort is the port to put in links to this device: "" when ZeroDesk
// itself serves port 80, so links need none, else the -addr port.
func servedPort() string {
	main := mainListenPort()
	alsoListen.mu.Lock()
	defer alsoListen.mu.Unlock()
	if main == "80" {
		return ""
	}
	if alsoListen.up {
		if _, p, err := net.SplitHostPort(alsoListen.addr); err == nil && p == "80" {
			return ""
		}
	}
	return main
}

// portSuffix is ":port", or "" for port 80.
func portSuffix(port string) string {
	if port == "" || port == "80" {
		return ""
	}
	return ":" + port
}

// serving is what the service tells the launcher entry (zerodesk-screen, a
// separate process) about where it listens.
type serving struct {
	PID    int    `json:"pid"`
	Listen string `json:"listen"` // the -addr port, for checking the service answers
	Port   string `json:"port"`   // servedPort
}

func servingPath() string {
	return filepath.Join(filepath.Dir(pairingFlagPath()), "zerodesk-serving")
}

// publishServing writes servingPath; the screen reads it with readServing.
func publishServing() {
	b, _ := json.Marshal(serving{PID: os.Getpid(), Listen: mainListenPort(), Port: servedPort()})
	tmp := servingPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, servingPath())
}

// readServing returns what the running service published; false when it
// published nothing or the process that did has exited.
func readServing() (serving, bool) {
	var sv serving
	b, err := os.ReadFile(servingPath())
	if err != nil || json.Unmarshal(b, &sv) != nil || sv.PID <= 0 || sv.Listen == "" {
		return serving{}, false
	}
	if _, err := strconv.Atoi(sv.Listen); err != nil {
		return serving{}, false
	}
	if err := syscall.Kill(sv.PID, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return serving{}, false
	}
	return sv, true
}
