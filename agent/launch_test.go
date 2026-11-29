//go:build unix

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// reapLater kills, at the end of the test, the background app whose pid a
// fake launcher wrote to pidFile.
func reapLater(t *testing.T, pidFile string) {
	t.Helper()
	t.Cleanup(func() {
		if b, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
}

func waitForFile(p string, max time.Duration) bool {
	for deadline := time.Now().Add(max); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func TestOpenInSessionUsesGio(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	dir := t.TempDir()
	log, pid := filepath.Join(dir, "args"), filepath.Join(dir, "pid")
	reapLater(t, pid)
	// gio starts the app and exits; the app keeps gio's stderr (and nothing else) open
	fakeBin(t, map[string]string{"gio": `echo "$@" > ` + log + "\n/bin/sleep 20 &\necho $! > " + pid + "\nexit 0"})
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

// The app inherits the launcher's stderr as a pipe ZeroDesk keeps draining:
// it is not a file that grows with everything the app logs, and the app can
// go on writing after gio has exited without being killed by SIGPIPE.
func TestLaunchedAppStderrIsDrainedPipe(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	dir := t.TempDir()
	kind, alive, pid := filepath.Join(dir, "kind"), filepath.Join(dir, "alive"), filepath.Join(dir, "pid")
	reapLater(t, pid)
	app := `(
if [ -p /dev/fd/2 ]; then echo pipe; else echo other; fi > ` + kind + `
sleep 1
i=0; while [ $i -lt 4000 ]; do echo "app log line, filling more than a pipe buffer" >&2; i=$((i+1)); done
echo yes > ` + alive + `
exec /bin/sleep 20
) &
echo $! > ` + pid + `
exit 0`
	fakeBin(t, map[string]string{"gio": app, "sleep": `exec /bin/sleep "$@"`})
	if err := openInSession(desktopApp{Name: "Chatty", ID: "chatty", File: "/x/chatty.desktop"}); err != nil {
		t.Fatal(err)
	}
	if !waitForFile(alive, 10*time.Second) {
		t.Fatal("the app did not survive writing to its stderr after gio exited")
	}
	if got := strings.TrimSpace(readArgs(t, kind)); got != "pipe" {
		t.Fatalf("app stderr is %q, want a pipe", got)
	}
}

func TestLauncherErrorIsBounded(t *testing.T) {
	asGeneric(t)
	fakeSession(t)
	fakeBin(t, map[string]string{"gio": `i=0; while [ $i -lt 500 ]; do echo "gio: error line $i" >&2; i=$((i+1)); done; exit 1`})
	err := openInSession(desktopApp{Name: "Broken", ID: "broken", File: "/x/broken.desktop"})
	if err == nil || !strings.Contains(err.Error(), "gio: error line 0") || len(err.Error()) > launchErrMax+100 {
		t.Fatalf("openInSession error (%d bytes) = %.200v", len(fmt.Sprint(err)), err)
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

// A GNOME or KDE session runs XWayland next to Wayland: X11-only apps opened
// through gio need its display and authorization too.
func TestGraphicalEnvAddsXWayland(t *testing.T) {
	fakeSession(t)
	rt := os.Getenv("XDG_RUNTIME_DIR")
	t.Setenv("XAUTHORITY", "")
	if err := os.Mkdir(x11SocketDir, 0o755); err != nil {
		t.Fatal(err)
	}
	listenUnix(t, filepath.Join(x11SocketDir, "X5"))
	auth := filepath.Join(rt, ".mutter-Xwaylandauth.Q1W2E3")
	writeFile(t, auth, "cookie")
	env := graphicalEnv()
	for _, kv := range []string{"WAYLAND_DISPLAY=wayland-0", "DISPLAY=:5", "XAUTHORITY=" + auth} {
		if !containsVar(env, kv) {
			t.Errorf("env lacks %s", kv)
		}
	}
	// no X server in the session: no DISPLAY is made up
	os.Remove(filepath.Join(x11SocketDir, "X5"))
	if env := graphicalEnv(); env == nil || containsVar(env, "DISPLAY=:5") {
		t.Fatalf("env without XWayland = %v", env)
	}
}

// fakeLoginctl answers for this user's logind sessions: session 4 is the
// active local Xorg one on :3, c2 a text console.
func fakeLoginctl(t *testing.T, session4 string) map[string]string {
	t.Helper()
	uid := strconv.Itoa(os.Getuid())
	return map[string]string{"loginctl": `case "$1 $2" in
"show-user ` + uid + `") printf 'Display=4\nSessions=c2 4\n' ;;
"show-session c2") printf 'Display=\nType=tty\nActive=no\nRemote=no\nUser=` + uid + `\n' ;;
"show-session 4") printf '` + session4 + `' ;;
*) exit 1 ;;
esac`}
}

// A display manager's Xorg owns its socket as root. An agent started as a
// system service (no $DISPLAY) takes the display of this user's active local
// X11 session from logind, and that session's X authorization, but does not
// accept root's sockets it merely finds.
func TestGraphicalEnvFromLogindXorgSession(t *testing.T) {
	rt := shortTempDir(t)
	t.Setenv("XDG_RUNTIME_DIR", rt)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	t.Setenv("XAUTHORITY", "")
	oldX, oldOwner, oldProc := x11SocketDir, socketOwner, sessionProcRoot
	t.Cleanup(func() { x11SocketDir, socketOwner, sessionProcRoot = oldX, oldOwner, oldProc })
	x11SocketDir = filepath.Join(rt, "x11")
	socketOwner = func(os.FileInfo) int { return 0 } // every X socket is root's, as Xorg.wrap makes them
	if err := os.Mkdir(x11SocketDir, 0o755); err != nil {
		t.Fatal(err)
	}
	listenUnix(t, filepath.Join(x11SocketDir, "X0")) // another seat's server
	listenUnix(t, filepath.Join(x11SocketDir, "X3"))
	// a process of session 4 carries the authorization file
	auth := filepath.Join(t.TempDir(), "xauth_Ab12Cd")
	writeFile(t, auth, "cookie")
	proc := t.TempDir()
	writeFile(t, filepath.Join(proc, "2001", "cgroup"), "0::/user.slice/user-"+strconv.Itoa(os.Getuid())+".slice/session-4.scope\n")
	writeFile(t, filepath.Join(proc, "2001", "environ"), "HOME=/home/me\x00DISPLAY=:3\x00XAUTHORITY="+auth+"\x00")
	sessionProcRoot = proc
	uid := strconv.Itoa(os.Getuid())

	fakeBin(t, nil)
	if env := graphicalEnv(); env != nil {
		t.Fatalf("root's X sockets accepted without a login session: %v", env)
	}
	fakeBin(t, fakeLoginctl(t, `Display=:3\nType=x11\nActive=yes\nRemote=no\nUser=`+uid+`\n`))
	env := graphicalEnv()
	if !containsVar(env, "DISPLAY=:3") || !containsVar(env, "XAUTHORITY="+auth) {
		t.Fatalf("env = %v, want DISPLAY=:3 and the session's XAUTHORITY", env)
	}
	// a remote or inactive session, or another user's, is not this desktop
	for _, s := range []string{
		`Display=:3\nType=x11\nActive=yes\nRemote=yes\nUser=` + uid + `\n`,
		`Display=:3\nType=x11\nActive=no\nRemote=no\nUser=` + uid + `\n`,
		`Display=:3\nType=x11\nActive=yes\nRemote=no\nUser=99999\n`,
	} {
		fakeBin(t, fakeLoginctl(t, s))
		if env := graphicalEnv(); env != nil {
			t.Fatalf("session %q accepted: %v", s, env)
		}
	}
}
