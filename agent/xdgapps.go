package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Generic Linux machines list their apps the freedesktop way: .desktop files
// under $XDG_DATA_HOME/applications and $XDG_DATA_DIRS/*/applications, icons
// from the hicolor theme or pixmaps. The CardputerZero keeps using the
// launcher's own directory (apps.go).

// xdgDataDirs returns the data directories in precedence order: the user's
// first, then the system's. Relative paths are invalid in the XDG Base
// Directory spec and are ignored.
func xdgDataDirs() []string {
	var dirs []string
	if h := os.Getenv("XDG_DATA_HOME"); h != "" && filepath.IsAbs(h) {
		dirs = append(dirs, h)
	} else if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "share"))
	}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	if !isCP0() {
		// Flatpak apps (the user's, then the machine's), as flatpak's profile
		// script puts them in a login's XDG_DATA_DIRS; a system service is
		// started without it (flathub_cli.go)
		sys = strings.Join(flatpakExportDirs(), ":") + ":" + sys
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		seen[d] = true
	}
	for _, d := range strings.Split(sys, ":") {
		if d = filepath.Clean(strings.TrimSpace(d)); d != "" && filepath.IsAbs(d) && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// regularFile reports whether p (after symlinks) is a regular file: FIFOs and
// devices would block or misbehave when opened.
func regularFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// loadXDGApps reads every applications/ directory below dirs. The desktop-file
// id is the path below applications/ with "/" turned into "-"; the first
// directory that has an id wins, so a user's copy hides the system's.
func loadXDGApps(dirs []string) []desktopApp {
	return loadXDGAppsFor(dirs, currentDesktops())
}

// currentDesktops is $XDG_CURRENT_DESKTOP, or, when the agent runs without
// the session's environment, the names of the desktop this user is running.
func currentDesktops() []string {
	if v := os.Getenv("XDG_CURRENT_DESKTOP"); v != "" {
		var out []string
		for _, d := range strings.Split(v, ":") {
			if d = strings.TrimSpace(d); d != "" {
				out = append(out, d)
			}
		}
		return out
	}
	return sessionDesktopNames("/proc", os.Getuid())
}

// shownIn applies OnlyShowIn= and NotShowIn= for the current desktops. On an
// unknown desktop (none) OnlyShowIn entries are hidden and NotShowIn entries
// shown, as the Desktop Entry spec says.
func shownIn(a desktopApp, current []string) bool {
	has := func(list []string) bool {
		for _, c := range current {
			for _, d := range list {
				if c == d { // case-sensitive, as GLib compares them
					return true
				}
			}
		}
		return false
	}
	if len(a.onlyShowIn) > 0 && !has(a.onlyShowIn) {
		return false
	}
	return !has(a.notShowIn)
}

func loadXDGAppsFor(dirs, current []string) []desktopApp {
	seen := map[string]bool{}
	apps := []desktopApp{}
	for _, d := range dirs {
		root, err := filepath.EvalSymlinks(filepath.Join(d, "applications"))
		if err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".desktop") {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			id := strings.TrimSuffix(strings.ReplaceAll(filepath.ToSlash(rel), "/", "-"), ".desktop")
			if seen[id] {
				return nil
			}
			// a hidden or unusable entry still hides lower-precedence copies of the same id
			seen[id] = true
			if a, ok := parseDesktopEntry(p); ok && shownIn(a, current) {
				a.ID = id
				a.setIcon() // the icon URL carries the id
				apps = append(apps, a)
			}
			return nil
		})
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

// iconSizeRank orders hicolor size directories: scalable first, then larger.
func iconSizeRank(dir string) int {
	if dir == "scalable" {
		return 1 << 30
	}
	w, _, ok := strings.Cut(dir, "x")
	if !ok {
		return -1
	}
	n, err := strconv.Atoi(w)
	if err != nil {
		return -1
	}
	return n
}

// xdgIconPath resolves Icon= on a generic machine: an absolute path as is,
// otherwise the hicolor theme (any size, largest first), then pixmaps. Only
// PNG and SVG are returned: the browser draws those directly.
func xdgIconPath(icon string, dirs []string) string {
	if icon == "" || strings.Contains(icon, "..") {
		return ""
	}
	isImage := func(p string) bool {
		ext := strings.ToLower(filepath.Ext(p))
		return (ext == ".png" || ext == ".svg") && regularFile(p)
	}
	if filepath.IsAbs(icon) {
		if p := filepath.Clean(icon); isImage(p) {
			return p
		}
		return ""
	}
	if strings.Contains(icon, "/") {
		return ""
	}
	names := []string{icon + ".svg", icon + ".png"}
	if ext := strings.ToLower(filepath.Ext(icon)); ext == ".png" || ext == ".svg" {
		names = []string{icon}
	}
	for _, d := range dirs {
		sizes, _ := os.ReadDir(filepath.Join(d, "icons", "hicolor"))
		sort.Slice(sizes, func(i, j int) bool { return iconSizeRank(sizes[i].Name()) > iconSizeRank(sizes[j].Name()) })
		for _, size := range sizes {
			if iconSizeRank(size.Name()) < 0 {
				continue
			}
			for _, n := range names {
				if p := filepath.Join(d, "icons", "hicolor", size.Name(), "apps", n); isImage(p) {
					return p
				}
			}
		}
	}
	for _, d := range dirs {
		for _, n := range names {
			if p := filepath.Join(d, "pixmaps", n); isImage(p) {
				return p
			}
		}
	}
	return ""
}

// tryExecFound implements TryExec=: the entry is hidden when the program is
// not installed or this user may not run it.
func tryExecFound(prog string) bool {
	if prog == "" {
		return true
	}
	if filepath.IsAbs(prog) {
		return isExecutable(prog)
	}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d != "" && isExecutable(filepath.Join(d, prog)) {
			return true
		}
	}
	return false
}

var errNoGraphicalSession = errors.New("this machine has no graphical session to open the app in")

// x11SocketDir is where X servers put their local sockets (a variable for tests).
var x11SocketDir = "/tmp/.X11-unix"

// liveSocket reports whether p is a socket that accepts a connection: a file
// left behind by a crashed compositor or X server does not count.
func liveSocket(p string) bool {
	st, err := os.Stat(p)
	if err != nil || st.Mode()&fs.ModeSocket == 0 {
		return false
	}
	c, err := net.DialTimeout("unix", p, 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// x11Socket returns the local socket of an X display name (":0", ":1.0"), or "".
func x11Socket(display string) string {
	rest, ok := strings.CutPrefix(display, ":")
	if !ok {
		return "" // remote or unusual displays are not this machine's session
	}
	num, _, _ := strings.Cut(rest, ".")
	if _, err := strconv.Atoi(num); err != nil {
		return ""
	}
	return filepath.Join(x11SocketDir, "X"+num)
}

// x11OwnerOK decides whose X socket is this user's display. Xorg.wrap and
// display managers run the server as root, so a root-owned socket counts
// when $DISPLAY or this user's logind session names it; found by scanning,
// only this user's own server does.
func x11OwnerOK(owner, me int, named bool) bool {
	return owner == me || (named && owner == 0)
}

// socketOwner is fileUID except in tests, which cannot make root-owned sockets.
var socketOwner = fileUID

func x11Usable(p string, named bool) bool {
	st, err := os.Stat(p)
	return err == nil && x11OwnerOK(socketOwner(st), os.Getuid(), named) && liveSocket(p)
}

func runtimeDir() string {
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" {
		return rt
	}
	return fmt.Sprintf("/run/user/%d", os.Getuid())
}

// waylandSocket returns the name of a live Wayland socket of this user, or
// "": $WAYLAND_DISPLAY (any name, or an absolute path) first, then the
// wayland-* sockets in the runtime directory.
func waylandSocket() string {
	rt := runtimeDir()
	if w := os.Getenv("WAYLAND_DISPLAY"); w != "" {
		p := w
		if !filepath.IsAbs(p) {
			p = filepath.Join(rt, w)
		}
		if liveSocket(p) {
			return w
		}
	}
	ents, _ := os.ReadDir(rt)
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(n, "wayland-") || strings.HasSuffix(n, ".lock") {
			continue
		}
		p := filepath.Join(rt, n)
		if st, err := os.Stat(p); err == nil && fileUID(st) == os.Getuid() && liveSocket(p) {
			return n
		}
	}
	return ""
}

// graphicalEnv returns the environment for starting a desktop app in the
// user's graphical session, or nil when there is none (a server). The agent
// may run as a system service without the session's variables, so they are
// recovered from the session itself: the Wayland socket, the X display next
// to it (XWayland, for X11-only apps) with its authorization file, and the
// desktop's name.
func graphicalEnv() []string {
	env := os.Environ()
	rt := runtimeDir()
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		env = append(env, "XDG_RUNTIME_DIR="+rt)
	}
	w := waylandSocket()
	display, xauth := x11Display()
	if w == "" && display == "" {
		return nil
	}
	if w != "" {
		env = append(withoutVar(env, "WAYLAND_DISPLAY"), "WAYLAND_DISPLAY="+w)
	}
	if display != "" {
		env = append(withoutVar(env, "DISPLAY"), "DISPLAY="+display)
		if os.Getenv("XAUTHORITY") == "" {
			if xauth == "" {
				xauth = sessionXauthority(rt)
			}
			if xauth != "" {
				env = append(env, "XAUTHORITY="+xauth)
			}
		}
	}
	if os.Getenv("XDG_CURRENT_DESKTOP") == "" {
		if names := sessionDesktopNames("/proc", os.Getuid()); len(names) > 0 {
			env = append(env, "XDG_CURRENT_DESKTOP="+strings.Join(names, ":"))
		}
	}
	return env
}

// x11Display returns this user's live X display: $DISPLAY when its socket
// answers, then the X display of this user's active local logind session
// (a display manager's Xorg, whose socket root owns), then the first live X
// socket of this user's own (Xorg or XWayland). xauth is the authorization
// file that session's processes use, when it was found. "" when none.
func x11Display() (display, xauth string) {
	if d := os.Getenv("DISPLAY"); d != "" {
		if p := x11Socket(d); p != "" && x11Usable(p, true) {
			return d, ""
		}
	}
	if d, xa := logindX11(os.Getuid()); d != "" {
		return d, xa
	}
	socks, _ := filepath.Glob(filepath.Join(x11SocketDir, "X*"))
	for _, p := range socks {
		if x11Usable(p, false) {
			return ":" + strings.TrimPrefix(filepath.Base(p), "X"), ""
		}
	}
	return "", ""
}

func loginctlValues(args ...string) map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "loginctl", args...).Output()
	if err != nil {
		return nil
	}
	return timedatectlValues(string(out)) // KEY=value lines
}

// logindX11 finds uid's active, local X11 session in logind (an agent
// started as a system service has no $DISPLAY) and returns its display when
// that socket answers, with the session's X authorization file.
func logindX11(uid int) (display, xauth string) {
	if !onPath("loginctl") {
		return "", ""
	}
	me := strconv.Itoa(uid)
	u := loginctlValues("show-user", me, "-p", "Display", "-p", "Sessions")
	if u == nil {
		return "", ""
	}
	ids := append([]string{u["Display"]}, strings.Fields(u["Sessions"])...)
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		v := loginctlValues("show-session", id, "-p", "Display", "-p", "Type", "-p", "Active", "-p", "Remote", "-p", "User")
		if v == nil || v["User"] != me || v["Type"] != "x11" || v["Active"] != "yes" || v["Remote"] == "yes" || v["Display"] == "" {
			continue
		}
		if p := x11Socket(v["Display"]); p != "" && x11Usable(p, true) {
			return v["Display"], sessionEnvXauthority(sessionProcRoot, uid, id, v["Display"])
		}
	}
	return "", ""
}

// sessionProcRoot is /proc except in tests.
var sessionProcRoot = "/proc"

// sessionEnvXauthority reads XAUTHORITY from the environment of uid's
// processes in logind session id (their cgroup is …/session-<id>.scope) that
// use display, and returns it when it is a regular file of uid's.
func sessionEnvXauthority(procRoot string, uid int, id, display string) string {
	ents, _ := os.ReadDir(procRoot)
	scope := "/session-" + id + ".scope"
	for _, e := range ents {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		dir := filepath.Join(procRoot, e.Name())
		if st, err := os.Stat(dir); err != nil || fileUID(st) != uid {
			continue
		}
		cg, err := os.ReadFile(filepath.Join(dir, "cgroup"))
		if err != nil || !strings.Contains(string(cg), scope) {
			continue
		}
		env, err := os.ReadFile(filepath.Join(dir, "environ"))
		if err != nil {
			continue
		}
		var xa, d string
		for _, kv := range strings.Split(string(env), "\x00") {
			if v, ok := strings.CutPrefix(kv, "XAUTHORITY="); ok {
				xa = v
			} else if v, ok := strings.CutPrefix(kv, "DISPLAY="); ok {
				d = v
			}
		}
		if xa == "" || d != display {
			continue
		}
		if st, err := os.Stat(xa); err == nil && st.Mode().IsRegular() && fileUID(st) == uid {
			return xa
		}
	}
	return ""
}

// xauthPatterns are where desktops keep the X authorization of their
// session's display, below the runtime directory: GNOME's XWayland (mutter),
// KDE's XWayland (kwin), GDM's Xorg.
var xauthPatterns = []string{".mutter-Xwaylandauth.*", "xauth_*", "gdm/Xauthority"}

// sessionXauthority returns this user's X authorization file in rt, or "".
func sessionXauthority(rt string) string {
	for _, pat := range xauthPatterns {
		m, _ := filepath.Glob(filepath.Join(rt, pat))
		for _, p := range m {
			if st, err := os.Lstat(p); err == nil && st.Mode().IsRegular() && fileUID(st) == os.Getuid() {
				return p
			}
		}
	}
	return ""
}

func withoutVar(env []string, name string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}
