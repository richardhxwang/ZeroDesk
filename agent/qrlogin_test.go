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

// The sign-in link names the port ZeroDesk itself serves on. Another web
// server on port 80 (nginx, say) must not get the link and its one-time
// key just because something answers there.
func TestSignInLinkUsesZeroDesksOwnPort(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	alsoListen.mu.Lock()
	saved := alsoListen.addr
	savedUp := alsoListen.up
	alsoListen.mu.Unlock()
	t.Cleanup(func() {
		alsoListen.mu.Lock()
		alsoListen.addr, alsoListen.up = saved, savedUp
		alsoListen.mu.Unlock()
	})
	setAlso := func(addr string, up bool) {
		alsoListen.mu.Lock()
		alsoListen.addr, alsoListen.up = addr, up
		alsoListen.mu.Unlock()
	}

	// -also :80 could not bind (another server has it): links keep :8686
	setAlso(":80", false)
	if p := servedPort(); p != "8686" {
		t.Fatalf("port 80 not bound by ZeroDesk, links use %q", p)
	}
	if ln, err := net.Listen("tcp", "127.0.0.1:80"); err == nil { // where allowed
		defer ln.Close()
		publishServing()
		if info := gatherScreenInfo(); info.Port != "8686" {
			t.Fatalf("another server on port 80: the screen links to port %q", info.Port)
		}
	}
	// bound by ZeroDesk: no port needed
	setAlso(":80", true)
	if p := servedPort(); p != "" {
		t.Fatalf("ZeroDesk serves port 80, links use %q", p)
	}
	setAlso(":8080", true)
	if p := servedPort(); p != "8686" {
		t.Fatalf("-also :8080, links use %q", p)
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
		b, _ := json.Marshal(serving{PID: pid, Listen: port, Port: port})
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
