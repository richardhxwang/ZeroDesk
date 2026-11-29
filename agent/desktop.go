package main

import (
	"bufio"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// handleWallpaper serves the wallpaper of the machine's own Linux desktop, so
// the web desktop looks like the machine. On the CardputerZero that is
// pcmanfm's; elsewhere the desktop that is running decides (desktopWallpaper).
func handleWallpaper(w http.ResponseWriter, r *http.Request) {
	var p string
	if isCP0() {
		p = findWallpaper()
	} else {
		home, _ := os.UserHomeDir()
		p = findOtherDesktopWallpaper(home, "/", "/proc", runGsettings)
	}
	if p == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "max-age=86400")
	// SVG wallpapers (Debian's desktop-base) must never run as a page of this origin
	serveUntrustedFile(w, r, p)
}

// findWallpaper reads pcmanfm's wallpaper: it keeps it per profile in
// desktop-items-<n>.conf; the system default is the fallback.
func findWallpaper() string {
	home, _ := os.UserHomeDir()
	return pcmanfmWallpaper(home, "/", cp0Wallpaper)
}

// cp0Wallpaper accepts pcmanfm's wallpaper on the CardputerZero as before:
// any existing non-directory (serveUntrustedFile still refuses non-regular files).
func cp0Wallpaper(v string) string {
	if st, err := os.Stat(v); err == nil && !st.IsDir() {
		return v
	}
	return ""
}

// pcmanfmWallpaper is findWallpaper below root ("/" except in tests); accept
// turns a configured value into a usable path or "" (generic machines use
// usableWallpaper: only images, so a text file named there does not hide the
// fallbacks).
func pcmanfmWallpaper(home, root string, accept func(string) string) string {
	var confs []string
	for _, base := range []string{filepath.Join(home, ".config"), filepath.Join(root, "etc", "xdg")} {
		m, _ := filepath.Glob(filepath.Join(base, "pcmanfm*", "*", "desktop-items-*.conf"))
		confs = append(confs, m...)
	}
	for _, c := range confs {
		// a FIFO named like a config would block the request
		f, _, err := openRegular(c)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "wallpaper="); ok {
				if p := accept(v); p != "" {
					f.Close()
					return p
				}
			}
		}
		f.Close()
	}
	for _, pattern := range []string{"usr/share/rpd-wallpaper/*.jpg", "usr/share/rpd-wallpaper/*.png"} {
		if m, _ := filepath.Glob(filepath.Join(root, pattern)); len(m) > 0 {
			return m[0]
		}
	}
	return ""
}

// pcmanfmQtWallpaper reads LXQt's wallpaper. pcmanfm-qt (unlike GTK
// PCManFM's desktop-items-<n>.conf) keeps it in <profile>/settings.conf, a
// QSettings file: Wallpaper= and WallpaperMode= in [Desktop]. LXQt starts it
// with the "lxqt" profile; the user's files come before the system defaults
// in /etc/xdg. WallpaperMode=none is a plain color: no wallpaper.
func pcmanfmQtWallpaper(home, root string) string {
	var confs []string
	for _, base := range []string{filepath.Join(home, ".config", "pcmanfm-qt"), filepath.Join(root, "etc", "xdg", "pcmanfm-qt")} {
		m, _ := filepath.Glob(filepath.Join(base, "*", "settings.conf"))
		rank := func(p string) int {
			switch filepath.Base(filepath.Dir(p)) {
			case "lxqt":
				return 0
			case "default":
				return 1
			}
			return 2
		}
		sort.SliceStable(m, func(i, j int) bool { return rank(m[i]) < rank(m[j]) })
		confs = append(confs, m...)
	}
	for _, c := range confs {
		wall, mode, ok := qtDesktopWallpaper(c)
		if !ok {
			continue
		}
		if strings.EqualFold(mode, "none") {
			return ""
		}
		if p := usableWallpaper(wall); p != "" {
			return p
		}
	}
	return ""
}

// qtDesktopWallpaper returns Wallpaper= and WallpaperMode= of the [Desktop]
// group; ok when the file has a Wallpaper= there.
func qtDesktopWallpaper(conf string) (wall, mode string, ok bool) {
	f, _, err := openRegular(conf)
	if err != nil {
		return "", "", false
	}
	defer f.Close()
	inDesktop := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inDesktop = line == "[Desktop]"
			continue
		}
		if !inDesktop {
			continue
		}
		k, v, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		switch strings.TrimSpace(k) {
		case "Wallpaper":
			wall, ok = strings.TrimSpace(v), true
		case "WallpaperMode":
			mode = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return wall, mode, ok
}

// handleLogout ends this browser's session on the server, not just its cookie.
func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && s.sessions != nil {
		if err := s.sessions.revokeToken(c.Value); err != nil {
			// not saved: the session would come back after a restart, so
			// say so instead of pretending this browser is signed out
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not sign out: " + err.Error()})
			return
		}
	}
	clearCookie(w, sessionCookie)
	clearCookie(w, legacyCookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- other Linux desktops (generic machines) ----

// wallpaperExt lists the formats a browser draws as a background.
var wallpaperExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".svg": true, ".gif": true, ".avif": true}

// usableWallpaper resolves a configured wallpaper to a file the browser can
// show: a file:// URI or a path, either an image or a KDE-style wallpaper
// package (a directory with contents/images/<W>x<H>.<ext>).
func usableWallpaper(v string) string {
	v = strings.Trim(strings.TrimSpace(v), `'"`)
	if strings.HasPrefix(v, "file://") {
		u, err := url.Parse(v)
		if err != nil {
			return ""
		}
		v = u.Path
	}
	if v == "" || !filepath.IsAbs(v) {
		return ""
	}
	st, err := os.Stat(v)
	if err != nil {
		return ""
	}
	if st.IsDir() {
		return largestPackageImage(v)
	}
	// a FIFO or device named like an image would block or never end
	if st.Mode().IsRegular() && wallpaperExt[strings.ToLower(filepath.Ext(v))] {
		return v
	}
	return ""
}

var sizeName = regexp.MustCompile(`^(\d+)x(\d+)\.`)

// largestPackageImage picks the biggest image of a wallpaper package
// (contents/images/1920x1080.png, …), or the only usable one.
func largestPackageImage(dir string) string {
	ents, _ := os.ReadDir(filepath.Join(dir, "contents", "images"))
	type cand struct {
		p    string
		area int
	}
	var cands []cand
	for _, e := range ents {
		name := e.Name()
		if !wallpaperExt[strings.ToLower(filepath.Ext(name))] || !regularFile(filepath.Join(dir, "contents", "images", name)) {
			continue
		}
		area := 0
		if m := sizeName.FindStringSubmatch(name); m != nil {
			w, _ := strconv.Atoi(m[1])
			h, _ := strconv.Atoi(m[2])
			area = w * h
		}
		cands = append(cands, cand{filepath.Join(dir, "contents", "images", name), area})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].area != cands[j].area {
			return cands[i].area > cands[j].area
		}
		return cands[i].p < cands[j].p
	})
	if len(cands) == 0 {
		return ""
	}
	return cands[0].p
}

func runGsettings(schema, key string) string {
	if _, err := exec.LookPath("gsettings"); err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gsettings", "get", schema, key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Desktops whose wallpaper setting ZeroDesk reads.
const (
	deskGNOME    = "gnome"
	deskCinnamon = "cinnamon"
	deskMATE     = "mate"
	deskKDE      = "kde"
	deskXfce     = "xfce"
	deskPCManFM  = "pcmanfm" // LXDE, Raspberry Pi OS
	deskLXQt     = "lxqt"    // pcmanfm-qt draws LXQt's desktop
)

// desktopOrder is the order the settings are tried in when no running
// desktop is recognised.
var desktopOrder = []string{deskGNOME, deskCinnamon, deskMATE, deskKDE, deskXfce, deskLXQt, deskPCManFM}

// desktopProcs maps the process that draws a desktop to that desktop, in the
// order they are looked for (pcmanfm also runs as a plain file manager, so it
// comes last).
var desktopProcs = [][2]string{
	{"plasmashell", deskKDE},
	{"gnome-shell", deskGNOME},
	{"cinnamon", deskCinnamon},
	{"xfdesktop", deskXfce},
	{"mate-panel", deskMATE},
	{"caja", deskMATE},
	{"wf-panel-pi", deskPCManFM},
	{"pcmanfm-qt", deskLXQt},
	{"lxqt-panel", deskLXQt},
	{"pcmanfm", deskPCManFM},
}

// runningDesktop names the desktop this user is running, from the process
// names in procRoot ("/proc" except in tests), or "".
func runningDesktop(procRoot string, uid int) string {
	running := userProcNames(procRoot, uid)
	for _, p := range desktopProcs {
		if running[p[0]] {
			return p[1]
		}
	}
	return ""
}

// userProcNames returns the process names (comm) of uid's processes.
func userProcNames(procRoot string, uid int) map[string]bool {
	ents, _ := os.ReadDir(procRoot)
	running := map[string]bool{}
	for _, e := range ents {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		dir := filepath.Join(procRoot, e.Name())
		if st, err := os.Stat(dir); err != nil || fileUID(st) != uid {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil {
			running[strings.TrimSpace(string(b))] = true
		}
	}
	return running
}

// sessionDesktopProcs maps a process of a running session to the names that
// desktop puts in $XDG_CURRENT_DESKTOP (the names OnlyShowIn= and NotShowIn=
// use), most specific first: a full desktop's shell comes before a bare
// compositor, which some of them run inside.
var sessionDesktopProcs = []struct {
	comm  string
	names []string
}{
	{"plasmashell", []string{"KDE"}},
	{"budgie-panel", []string{"Budgie", "GNOME"}},
	{"gnome-shell", []string{"GNOME"}},
	{"cinnamon", []string{"X-Cinnamon"}},
	{"mate-panel", []string{"MATE"}},
	{"mate-session", []string{"MATE"}},
	{"xfce4-session", []string{"XFCE"}},
	{"xfdesktop", []string{"XFCE"}},
	{"xfce4-panel", []string{"XFCE"}},
	{"lxqt-session", []string{"LXQt"}},
	{"lxqt-panel", []string{"LXQt"}},
	{"unity-panel-ser", []string{"Unity"}}, // comm is cut to 15 characters
	{"lxsession", []string{"LXDE"}},
	{"lxpanel", []string{"LXDE"}},
	{"Hyprland", []string{"Hyprland"}},
	{"sway", []string{"sway"}},
	{"wayfire", []string{"Wayfire"}},
	{"labwc", []string{"labwc"}},
	{"river", []string{"river"}},
	{"niri", []string{"niri"}},
}

// sessionDesktopNames names this user's desktop as $XDG_CURRENT_DESKTOP
// would, from the running processes, for an agent started without the
// session's environment (a system service). nil when not recognised.
func sessionDesktopNames(procRoot string, uid int) []string {
	running := userProcNames(procRoot, uid)
	for _, d := range sessionDesktopProcs {
		if running[d.comm] {
			return d.names
		}
	}
	return nil
}

// desktopWallpaper reads one desktop's wallpaper setting.
func desktopWallpaper(desk, home, root string, gsettings func(schema, key string) string) string {
	switch desk {
	case deskGNOME:
		keys := []string{"picture-uri"}
		if strings.Trim(gsettings("org.gnome.desktop.interface", "color-scheme"), `'"`) == "prefer-dark" {
			keys = []string{"picture-uri-dark", "picture-uri"}
		}
		for _, k := range keys {
			if p := usableWallpaper(gsettings("org.gnome.desktop.background", k)); p != "" {
				return p
			}
		}
	case deskCinnamon:
		return usableWallpaper(gsettings("org.cinnamon.desktop.background", "picture-uri"))
	case deskMATE:
		return usableWallpaper(gsettings("org.mate.background", "picture-filename"))
	case deskKDE:
		return kdeWallpaper(home)
	case deskXfce:
		return xfceWallpaper(home)
	case deskPCManFM:
		return pcmanfmWallpaper(home, root, usableWallpaper)
	case deskLXQt:
		return pcmanfmQtWallpaper(home, root)
	}
	return ""
}

var kdeImageLine = regexp.MustCompile(`^Image=(.+)$`)

func kdeWallpaper(home string) string {
	if home == "" {
		return ""
	}
	f, _, err := openRegular(filepath.Join(home, ".config", "plasma-org.kde.plasma.desktop-appletsrc"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := kdeImageLine.FindStringSubmatch(strings.TrimSpace(sc.Text())); m != nil {
			if p := usableWallpaper(m[1]); p != "" {
				return p
			}
		}
	}
	return ""
}

// xfconfProperty is a <property> of an xfconf channel; they nest
// (backdrop/screen0/monitor<name>/workspace<n>/last-image).
type xfconfProperty struct {
	Name  string           `xml:"name,attr"`
	Value string           `xml:"value,attr"`
	Props []xfconfProperty `xml:"property"`
}

// xfceWallpaper returns the first usable last-image in document order, which
// is the first monitor and workspace xfdesktop wrote.
func xfceWallpaper(home string) string {
	if home == "" {
		return ""
	}
	f, _, err := openRegular(filepath.Join(home, ".config", "xfce4", "xfconf", "xfce-perchannel-xml", "xfce4-desktop.xml"))
	if err != nil {
		return ""
	}
	defer f.Close()
	var ch struct {
		Props []xfconfProperty `xml:"property"`
	}
	if err := xml.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&ch); err != nil {
		return ""
	}
	var walk func([]xfconfProperty) string
	walk = func(props []xfconfProperty) string {
		for _, p := range props {
			if p.Name == "last-image" {
				if w := usableWallpaper(p.Value); w != "" {
					return w
				}
			}
			if w := walk(p.Props); w != "" {
				return w
			}
		}
		return ""
	}
	return walk(ch.Props)
}

// distroWallpapers are the defaults distributions install with their desktop
// packages, most specific first.
var distroWallpapers = []string{
	"usr/share/images/desktop-base/desktop-background", // Debian (alternatives link)
	"usr/share/backgrounds/default.png",                // Fedora and others
	"usr/share/backgrounds/default.jpg",
	"usr/share/backgrounds/warty-final-ubuntu.png", // Ubuntu
	"usr/share/wallpapers/Next",                    // KDE Plasma's default package
}

// findOtherDesktopWallpaper finds the wallpaper of a generic machine: the
// setting of the desktop this user is running, or, when none is recognised,
// the first desktop setting found; then the distribution's default. root and
// procRoot are "/" and "/proc" except in tests; gsettings is injected.
func findOtherDesktopWallpaper(home, root, procRoot string, gsettings func(schema, key string) string) string {
	desks := desktopOrder
	if d := runningDesktop(procRoot, os.Getuid()); d != "" {
		desks = []string{d}
	}
	for _, d := range desks {
		if p := desktopWallpaper(d, home, root, gsettings); p != "" {
			return p
		}
	}
	for _, rel := range distroWallpapers {
		// Debian's entry is an extension-less alternatives link: judge the target
		real, err := filepath.EvalSymlinks(filepath.Join(root, rel))
		if err != nil {
			continue
		}
		if p := usableWallpaper(real); p != "" {
			return p
		}
	}
	return ""
}
