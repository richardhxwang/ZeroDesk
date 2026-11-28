//go:build unix

package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func mkfifo(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Fatal(err)
	}
}

// within fails the test when f has not returned after two seconds: opening a
// FIFO for reading blocks until a writer appears, which in a test is never.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s blocked on a FIFO", what)
	}
}

func TestFIFOsNeverBlock(t *testing.T) {
	asGeneric(t)
	dir := t.TempDir()
	desktop := filepath.Join(dir, "applications", "trap.desktop")
	icon := filepath.Join(dir, "trap.png")
	wall := filepath.Join(dir, "trap.jpg")
	pkg := filepath.Join(dir, "pkg")
	mkfifo(t, desktop)
	mkfifo(t, icon)
	mkfifo(t, wall)
	mkfifo(t, filepath.Join(pkg, "contents", "images", "3840x2160.png"))
	writeFile(t, filepath.Join(pkg, "contents", "images", "800x600.png"), "png")

	within(t, "parseDesktop", func() {
		if _, ok := parseDesktop(desktop); ok {
			t.Error("parseDesktop accepted a FIFO")
		}
	})
	within(t, "loadXDGApps", func() {
		if apps := loadXDGApps([]string{dir}); len(apps) != 0 {
			t.Errorf("loadXDGApps = %+v", apps)
		}
	})
	within(t, "deviceIconInfo", func() {
		if _, ok := deviceIconInfo(icon); ok {
			t.Error("deviceIconInfo accepted a FIFO")
		}
	})
	within(t, "serveUntrustedFile", func() {
		rec := httptest.NewRecorder()
		serveUntrustedFile(rec, httptest.NewRequest("GET", "/x", nil), wall)
		if rec.Code != 404 {
			t.Errorf("serveUntrustedFile(FIFO) = %d, want 404", rec.Code)
		}
	})
	within(t, "usableWallpaper", func() {
		if p := usableWallpaper(wall); p != "" {
			t.Errorf("usableWallpaper(FIFO) = %q", p)
		}
		if p := usableWallpaper(pkg); p != filepath.Join(pkg, "contents", "images", "800x600.png") {
			t.Errorf("wallpaper package with a FIFO image = %q, want the regular image", p)
		}
	})
}

func TestServeUntrustedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "icon.svg")
	writeFile(t, p, "<svg/>")
	rec := httptest.NewRecorder()
	serveUntrustedFile(rec, httptest.NewRequest("GET", "/x", nil), p)
	h := rec.Header()
	if rec.Code != 200 || rec.Body.String() != "<svg/>" {
		t.Fatalf("serve = %d %q", rec.Code, rec.Body)
	}
	if h.Get("Content-Type") != "image/svg+xml" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("headers = %v", h)
	}
	rec = httptest.NewRecorder()
	serveUntrustedFile(rec, httptest.NewRequest("GET", "/x", nil), filepath.Dir(p))
	if rec.Code != 404 {
		t.Fatalf("directory served: %d", rec.Code)
	}
}
