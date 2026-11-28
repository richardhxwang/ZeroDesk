//go:build unix

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shortTempDir is a temp dir with a short path: unix socket paths are limited
// to ~104 bytes and t.TempDir() on macOS is longer than that.
func shortTempDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/tmp", "zd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func listenUnix(t *testing.T, p string) *net.UnixListener {
	t.Helper()
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: p, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// staleUnixSocket leaves a socket file nobody listens on, as a crashed
// compositor or X server does.
func staleUnixSocket(t *testing.T, p string) {
	t.Helper()
	l := listenUnix(t, p)
	l.SetUnlinkOnClose(false)
	l.Close()
}

// fakeSession gives the test a live Wayland socket and no X server.
func fakeSession(t *testing.T) {
	t.Helper()
	rt := shortTempDir(t)
	listenUnix(t, filepath.Join(rt, "wayland-0"))
	t.Setenv("XDG_RUNTIME_DIR", rt)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	old := x11SocketDir
	x11SocketDir = filepath.Join(rt, "no-x11")
	t.Cleanup(func() { x11SocketDir = old })
}

// fakeBin puts scripts on an otherwise empty PATH.
func fakeBin(t *testing.T, scripts map[string]string) string {
	t.Helper()
	bin := t.TempDir()
	for name, body := range scripts {
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return bin
}

func readArgs(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("launcher not run: %v", err)
	}
	return strings.TrimSpace(string(b))
}

func TestGraphicalEnvNeedsALiveSocket(t *testing.T) {
	rt := shortTempDir(t)
	t.Setenv("XDG_RUNTIME_DIR", rt)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":7")
	old := x11SocketDir
	x11SocketDir = filepath.Join(rt, "x11")
	t.Cleanup(func() { x11SocketDir = old })
	if err := os.Mkdir(x11SocketDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// sockets left by a crashed compositor and X server, owned by this user
	staleUnixSocket(t, filepath.Join(rt, "wayland-0"))
	staleUnixSocket(t, filepath.Join(x11SocketDir, "X7"))
	if env := graphicalEnv(); env != nil {
		t.Fatal("stale sockets accepted as a graphical session")
	}

	listenUnix(t, filepath.Join(x11SocketDir, "X8"))
	t.Setenv("DISPLAY", ":8")
	if env := graphicalEnv(); env == nil {
		t.Fatal("live X socket named by $DISPLAY not accepted")
	}

	// a compositor with its own socket name, named by $WAYLAND_DISPLAY
	listenUnix(t, filepath.Join(rt, "my-compositor"))
	t.Setenv("WAYLAND_DISPLAY", "my-compositor")
	env := graphicalEnv()
	if env == nil || !containsVar(env, "WAYLAND_DISPLAY=my-compositor") {
		t.Fatalf("custom WAYLAND_DISPLAY not accepted: %v", env)
	}
}

func containsVar(env []string, kv string) bool {
	for _, e := range env {
		if e == kv {
			return true
		}
	}
	return false
}

func TestX11OwnerOK(t *testing.T) {
	const me = 1000
	cases := []struct {
		owner int
		named bool
		want  bool
	}{
		{me, false, true},
		{me, true, true},
		{0, true, true},   // Xorg.wrap: root's server on the display $DISPLAY names
		{0, false, false}, // root's server found by scanning is not this user's session
		{1001, true, false},
	}
	for _, c := range cases {
		if got := x11OwnerOK(c.owner, me, c.named); got != c.want {
			t.Errorf("x11OwnerOK(%d, named=%v) = %v, want %v", c.owner, c.named, got, c.want)
		}
	}
}

func TestOpenInSessionWithoutDisplay(t *testing.T) {
	asGeneric(t)
	rt := shortTempDir(t)
	t.Setenv("DISPLAY", ":99")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_RUNTIME_DIR", rt)
	old := x11SocketDir
	x11SocketDir = filepath.Join(rt, "x11")
	t.Cleanup(func() { x11SocketDir = old })
	// a plain file named like a Wayland socket is not a session
	writeFile(t, filepath.Join(rt, "wayland-0"), "")
	if err := openInSession(desktopApp{Name: "x", ID: "x", File: "/x.desktop"}); err != errNoGraphicalSession {
		t.Fatalf("openInSession = %v, want errNoGraphicalSession", err)
	}
}

func TestOpenInSessionUsesGio(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	log := filepath.Join(t.TempDir(), "args")
	// gio starts the app and exits; the app keeps gio's stderr open
	fakeBin(t, map[string]string{"gio": `echo "$@" > ` + log + "\n/bin/sleep 30 2>&1 &\nexit 0"})
	start := time.Now()
	if err := openInSession(desktopApp{Name: "Editor", ID: "editor", File: "/usr/share/applications/editor.desktop"}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("openInSession waited %v for the app instead of for gio", d)
	}
	if got := readArgs(t, log); got != "launch /usr/share/applications/editor.desktop" {
		t.Fatalf("gio args = %q", got)
	}
}

func TestOpenInSessionReportsGioFailure(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	fakeBin(t, map[string]string{"gio": `echo 'gio: Failed to execute child process "nope"' >&2; exit 1`})
	err := openInSession(desktopApp{Name: "Broken", ID: "broken", File: "/x/broken.desktop"})
	if err == nil || !strings.Contains(err.Error(), `Failed to execute child process "nope"`) {
		t.Fatalf("openInSession = %v, want gio's error", err)
	}
}

func TestOpenInSessionFallsBackToGtkLaunch(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	log := filepath.Join(t.TempDir(), "args")
	fakeBin(t, map[string]string{"gtk-launch": `echo "$@" > ` + log})
	if err := openInSession(desktopApp{Name: "Viewer", ID: "kde4-viewer", File: "/x/viewer.desktop"}); err != nil {
		t.Fatal(err)
	}
	if got := readArgs(t, log); got != "kde4-viewer" {
		t.Fatalf("gtk-launch args = %q", got)
	}
}

func TestOpenInSessionScope(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	dir := t.TempDir()
	runLog, gioLog := filepath.Join(dir, "run"), filepath.Join(dir, "gio")
	fakeBin(t, map[string]string{
		"systemctl":   "exit 0",
		"systemd-run": `echo "$@" > ` + runLog,
		"gio":         `echo "$@" > ` + gioLog,
	})
	if err := openInSession(desktopApp{Name: "Editor", ID: "editor", File: "/x/editor.desktop"}); err != nil {
		t.Fatal(err)
	}
	got := readArgs(t, runLog)
	if !strings.HasPrefix(got, "--user --scope --quiet --collect --unit=zerodesk-app-editor-") || !strings.HasSuffix(got, " -- gio launch /x/editor.desktop") {
		t.Fatalf("systemd-run args = %q", got)
	}
	if _, err := os.Stat(gioLog); err == nil {
		t.Fatal("gio also run outside the scope")
	}
}

func TestOpenInSessionScopeFailsFallsBack(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	gioLog := filepath.Join(t.TempDir(), "gio")
	fakeBin(t, map[string]string{
		"systemctl":   "exit 0",
		"systemd-run": `echo "Failed to start transient scope unit: Access denied" >&2; exit 1`,
		"gio":         `echo "$@" > ` + gioLog,
	})
	if err := openInSession(desktopApp{Name: "Editor", ID: "editor", File: "/x/editor.desktop"}); err != nil {
		t.Fatal(err)
	}
	if got := readArgs(t, gioLog); got != "launch /x/editor.desktop" {
		t.Fatalf("gio args = %q", got)
	}
}

func TestOpenWithoutLauncherIs409(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	fakeBin(t, nil)
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", filepath.Join(t.TempDir(), "none"))
	writeFile(t, filepath.Join(data, "applications", "calc.desktop"), "[Desktop Entry]\nType=Application\nName=Calc\nExec=/usr/bin/true\n")
	rec := httptest.NewRecorder()
	newAppManager().handleOpen(rec, httptest.NewRequest("POST", "/api/apps/open", strings.NewReader(`{"id":"calc"}`)))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "no desktop launcher (gio or gtk-launch)") {
		t.Fatalf("handleOpen = %d %s, want 409 naming the missing launcher", rec.Code, rec.Body)
	}
}

func TestDesktopAppKeepsItsFile(t *testing.T) {
	asGeneric(t)
	data := t.TempDir()
	p := filepath.Join(data, "applications", "calc.desktop")
	writeFile(t, p, "[Desktop Entry]\nType=Application\nName=Calc\nExec=/usr/bin/true\n")
	apps := loadXDGApps([]string{data})
	p, _ = filepath.EvalSymlinks(p)
	if len(apps) != 1 || apps[0].File != p {
		t.Fatalf("apps = %+v, want File %q", apps, p)
	}
}

// The full edition hands sudo entries to the desktop's launcher like any other
// (the desktop asks for the password); only the Store edition refuses them.
func TestOpenSudoAppOnGeneric(t *testing.T) {
	if edition == "store" {
		t.Skip("store edition refuses sudo entries (apps_store_test.go)")
	}
	asGeneric(t)
	fakeSession(t)
	log := filepath.Join(t.TempDir(), "args")
	fakeBin(t, map[string]string{"gio": `echo "$@" > ` + log})
	a := desktopApp{Name: "Tool", ID: "tool", Exec: "sudo /usr/bin/tool", File: "/x/tool.desktop"}
	if err := newAppManager().open(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if got := readArgs(t, log); got != "launch /x/tool.desktop" {
		t.Fatalf("gio args = %q", got)
	}
}
