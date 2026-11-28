package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Generic Linux machines list their apps the freedesktop way: .desktop files
// under $XDG_DATA_HOME/applications and $XDG_DATA_DIRS/*/applications, icons
// from the hicolor theme or pixmaps. The CardputerZero keeps using the
// launcher's own directory (apps.go).

// xdgDataDirs returns the data directories in precedence order: the user's
// first, then the system's.
func xdgDataDirs() []string {
	var dirs []string
	if h := os.Getenv("XDG_DATA_HOME"); h != "" {
		dirs = append(dirs, h)
	} else if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "share"))
	}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(sys, ":") {
		if d = strings.TrimSpace(d); d != "" && filepath.IsAbs(d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// loadXDGApps reads every applications/ directory below dirs. The desktop-file
// id is the path below applications/ with "/" turned into "-"; the first
// directory that has an id wins, so a user's copy hides the system's.
func loadXDGApps(dirs []string) []desktopApp {
	seen := map[string]bool{}
	var apps []desktopApp
	for _, d := range dirs {
		root := filepath.Join(d, "applications")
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
			if a, ok := parseDesktop(p); ok {
				a.ID = id
				apps = append(apps, a)
			}
			return nil
		})
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

// xdgIconSizes lists the hicolor directories tried, largest first.
var xdgIconSizes = []string{"scalable", "512x512", "256x256", "192x192", "128x128", "96x96", "64x64", "48x48", "32x32"}

// xdgIconPath resolves Icon= on a generic machine: an absolute path as is,
// otherwise the hicolor theme, then pixmaps. Only PNG and SVG are returned:
// the browser draws those directly.
func xdgIconPath(icon string, dirs []string) string {
	if icon == "" || strings.Contains(icon, "..") {
		return ""
	}
	isImage := func(p string) bool {
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".png" && ext != ".svg" {
			return false
		}
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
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
		for _, size := range xdgIconSizes {
			for _, n := range names {
				if p := filepath.Join(d, "icons", "hicolor", size, "apps", n); isImage(p) {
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

// stripFieldCodes removes the Exec= field codes (%f, %U, …) that stand for
// files and URLs: apps are started from ZeroDesk without any. "%%" is a
// literal percent sign.
func stripFieldCodes(execLine string) string {
	fields := strings.Fields(execLine)
	out := fields[:0]
	for _, f := range fields {
		if len(f) == 2 && f[0] == '%' && f[1] != '%' {
			continue
		}
		out = append(out, strings.ReplaceAll(f, "%%", "%"))
	}
	return strings.Join(out, " ")
}

// tryExecFound implements TryExec=: the entry is hidden when the program is
// not installed.
func tryExecFound(prog string) bool {
	if prog == "" {
		return true
	}
	if filepath.IsAbs(prog) {
		st, err := os.Stat(prog)
		return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
	}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if st, err := os.Stat(filepath.Join(d, prog)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

var errNoGraphicalSession = errors.New("this machine has no graphical session to open the app in")

// graphicalEnv returns the environment for starting a desktop app in the
// user's graphical session, or nil when there is none (a server).
func graphicalEnv() []string {
	if os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != "" {
		return os.Environ()
	}
	env := waylandEnv()
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, "XDG_RUNTIME_DIR="); ok {
				runtime = v
			}
		}
	}
	if ents, err := os.ReadDir(runtime); err == nil {
		for _, e := range ents {
			if n := e.Name(); strings.HasPrefix(n, "wayland-") && !strings.HasSuffix(n, ".lock") {
				return append(env, "WAYLAND_DISPLAY="+n)
			}
		}
	}
	if socks, _ := filepath.Glob("/tmp/.X11-unix/X*"); len(socks) > 0 {
		if st, err := os.Stat(socks[0]); err == nil && st.Mode()&fs.ModeSocket != 0 {
			return append(env, "DISPLAY=:"+strings.TrimPrefix(filepath.Base(socks[0]), "X"))
		}
	}
	return nil
}
