package main

import (
	"encoding/json"
	"image"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestQRKeyWorksOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zerodesk-qr")
	now := time.Unix(1_800_000_000, 0)
	k, err := currentQRKey(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v %v", fi, err)
	}
	if takeQRKey(path, "wrongwrongwrongw", now) {
		t.Fatal("wrong key accepted")
	}
	if !takeQRKey(path, k.key, now) {
		t.Fatal("key rejected")
	}
	if takeQRKey(path, k.key, now) {
		t.Fatal("key accepted twice")
	}
}

func TestQRKeyExpiresAndRenews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zerodesk-qr")
	now := time.Unix(1_800_000_000, 0)
	k1, _ := currentQRKey(path, now)
	if k, _ := currentQRKey(path, now.Add(time.Minute)); k.key != k1.key {
		t.Fatal("renewed too early")
	}
	k2, _ := currentQRKey(path, now.Add(qrKeyRenew))
	if k2.key == k1.key {
		t.Fatal("not renewed")
	}
	// the previous code still works until it expires
	if !takeQRKey(path, k1.key, now.Add(qrKeyRenew+time.Second)) {
		t.Fatal("previous key rejected")
	}
	k3, _ := currentQRKey(path, now.Add(qrKeyRenew))
	if takeQRKey(path, k3.key, now.Add(qrKeyRenew+qrKeyLifetime)) {
		t.Fatal("expired key accepted")
	}
}

func TestQRLoginURL(t *testing.T) {
	if got := qrLoginURL("192.0.2.10", "", "k"); got != "http://192.0.2.10/q/k" {
		t.Fatal(got)
	}
	if got := qrLoginURL("192.0.2.10", "8686", "k"); got != "http://192.0.2.10:8686/q/k" {
		t.Fatal(got)
	}
}

func TestDrawQRFits(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 170))
	k := newQRKey(time.Now())
	box, err := drawQR(img, image.Rect(162, 12, 308, 158), qrLoginURL("192.168.100.200", "8686", k.key), 2)
	if err != nil {
		t.Fatal(err)
	}
	if !box.In(image.Rect(162, 12, 308, 158)) || box.Dx() < 100 {
		t.Fatalf("box %v", box)
	}
}

// The sign-in link names an address and port ZeroDesk itself listens on.
// Another web server on port 80 (nginx, say) must not get the link and its
// one-time key just because something answers there, nor because
// ZeroDesk's extra listener holds port 80 on a different address.
func TestSignInLinkUsesZeroDesksOwnSocket(t *testing.T) {
	const lan, other = "192.168.1.5", "10.0.0.2"
	for _, c := range []struct {
		main, also, ip string
		port           string
		ok             bool
	}{
		{":8686", "127.0.0.1:80", lan, "8686", true}, // port 80 of the LAN address is someone else's
		{":8686", "[::]:80", lan, "", true},
		{":8686", "0.0.0.0:80", lan, "", true},
		{":8686", lan + ":80", lan, "", true},
		{":8686", lan + ":80", other, "8686", true},
		{":8686", "", lan, "8686", true},
		{":8686", "[::]:8080", lan, "8686", true},
		{":80", "", lan, "", true},
		{lan + ":9000", "", lan, "9000", true},
		{lan + ":9000", "", other, "", false},
		{"127.0.0.1:8686", "", lan, "", false},
		{"localhost:8686", "", lan, "", false},
	} {
		port, ok := serving{Main: c.main, Also: c.also}.linkPort(c.ip)
		if port != c.port || ok != c.ok {
			t.Errorf("-addr %s, extra %q, link to %s: port %q ok %v, want %q %v", c.main, c.also, c.ip, port, ok, c.port, c.ok)
		}
	}
	if ip, port, ok := (serving{Main: lan + ":9000"}).link([]string{other, lan}); !ok || ip != lan || port != "9000" {
		t.Errorf("link picked %q %q %v, want the address ZeroDesk listens on", ip, port, ok)
	}

	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	alsoListen.mu.Lock()
	saved, savedUp, savedBound := alsoListen.addr, alsoListen.up, alsoListen.bound
	alsoListen.mu.Unlock()
	t.Cleanup(func() {
		alsoListen.mu.Lock()
		alsoListen.addr, alsoListen.up, alsoListen.bound = saved, savedUp, savedBound
		alsoListen.mu.Unlock()
	})
	setAlso := func(addr string, bound string) {
		alsoListen.mu.Lock()
		alsoListen.addr, alsoListen.up, alsoListen.bound = addr, bound != "", bound
		alsoListen.mu.Unlock()
	}
	// this process's own listeners: the socket it bound, not -also as given
	setAlso("127.0.0.1:80", "127.0.0.1:80")
	if p, _ := currentServing().linkPort(lan); p != "8686" {
		t.Fatalf("extra listener on 127.0.0.1:80: a LAN link uses port %q", p)
	}
	setAlso(":80", "[::]:80")
	if p, _ := currentServing().linkPort(lan); p != "" {
		t.Fatalf("extra listener on every address: a LAN link uses port %q", p)
	}
	// -also :80 could not bind (another server has it): links keep :8686
	setAlso(":80", "")
	if p, _ := currentServing().linkPort(lan); p != "8686" {
		t.Fatalf("port 80 not bound by ZeroDesk, links use %q", p)
	}
	if ln, err := net.Listen("tcp", "127.0.0.1:80"); err == nil { // where allowed
		defer ln.Close()
		publishServing()
		if info := gatherScreenInfo(); info.Port != "8686" {
			t.Fatalf("another server on port 80: the screen links to port %q", info.Port)
		}
	}

	// The launcher screen (another process) follows what the service
	// published, including a port other than 8686, and only while that
	// service runs.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	write := func(pid int) {
		b, _ := json.Marshal(serving{PID: pid, Main: ":" + port})
		if err := os.WriteFile(servingPath(), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(os.Getpid())
	info := gatherScreenInfo()
	if !info.Running || info.Port != port {
		t.Fatalf("service on port %s: screen sees running=%v port=%q", port, info.Running, info.Port)
	}
	if got := qrLoginURL("192.0.2.10", info.Port, "k"); got != "http://192.0.2.10:"+port+"/q/k" {
		t.Fatal(got)
	}
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Skip("no true(1):", err)
	}
	write(gone.Process.Pid)
	if info := gatherScreenInfo(); info.Running {
		t.Fatal("a service that has exited is shown as running")
	}
}
