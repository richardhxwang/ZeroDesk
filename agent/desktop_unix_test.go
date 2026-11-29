//go:build unix

package main

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// PCManFM's settings on a generic machine (Raspberry Pi OS, LXDE): a text file
// named as the wallpaper is not served and does not hide the fallback, and a
// FIFO in place of the config does not hang the request.
func TestPCManFMWallpaperOnGeneric(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	def := filepath.Join(root, "usr", "share", "rpd-wallpaper", "fisherman.jpg")
	writeFile(t, def, "jpg")
	notes := filepath.Join(root, "notes.txt")
	writeFile(t, notes, "x")
	conf := filepath.Join(home, ".config", "pcmanfm", "LXDE-pi", "desktop-items-0.conf")
	writeFile(t, conf, "[*]\nwallpaper="+notes+"\n")
	proc := fakeProc(t, "wf-panel-pi")
	if got := findOtherDesktopWallpaper(home, root, proc, noGsettings); got != def {
		t.Fatalf("text file as wallpaper: got %q, want the default %q", got, def)
	}

	fifo := filepath.Join(home, ".config", "pcmanfm", "LXDE-pi", "desktop-items-1.conf")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- findOtherDesktopWallpaper(home, root, proc, noGsettings) }()
	select {
	case got := <-done:
		if got != def {
			t.Fatalf("with a FIFO config: got %q, want %q", got, def)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a FIFO named like PCManFM's config hung the wallpaper lookup")
	}
}
