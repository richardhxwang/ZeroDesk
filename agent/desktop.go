package main

import (
	"bufio"
	"context"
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

// handleWallpaper serves the wallpaper of the device's own Linux desktop, so
// the web desktop looks like the device. pcmanfm keeps it per profile in
// desktop-items-<n>.conf; the system default is the fallback.
func handleWallpaper(w http.ResponseWriter, r *http.Request) {
	p := findWallpaper()
	if p == "" && !isCP0() {
		home, _ := os.UserHomeDir()
		p = findOtherDesktopWallpaper(home, "/", runGsettings)
	}
	if p == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "max-age=86400")
	// SVG wallpapers (Debian's desktop-base) must never run as a page of this origin
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	http.ServeFile(w, r, p)
}

func findWallpaper() string {
	home, _ := os.UserHomeDir()
	var confs []string
	for _, base := range []string{filepath.Join(home, ".config"), "/etc/xdg"} {
		m, _ := filepath.Glob(filepath.Join(base, "pcmanfm*", "*", "desktop-items-*.conf"))
		confs = append(confs, m...)
	}
	for _, c := range confs {
		f, err := os.Open(c)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "wallpaper="); ok {
				if st, err := os.Stat(v); err == nil && !st.IsDir() {
					f.Close()
					return v
				}
			}
		}
		f.Close()
	}
	for _, pattern := range []string{"/usr/share/rpd-wallpaper/*.jpg", "/usr/share/rpd-wallpaper/*.png"} {
		if m, _ := filepath.Glob(pattern); len(m) > 0 {
			return m[0]
		}
	}
	return ""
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
	if wallpaperExt[strings.ToLower(filepath.Ext(v))] {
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
		if e.IsDir() || !wallpaperExt[strings.ToLower(filepath.Ext(name))] {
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

// gsettingsKeys are the desktops that keep the wallpaper in GSettings.
var gsettingsKeys = [][2]string{
	{"org.gnome.desktop.background", "picture-uri"},
	{"org.cinnamon.desktop.background", "picture-uri"},
	{"org.mate.background", "picture-filename"},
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

var (
	kdeImageLine  = regexp.MustCompile(`^Image=(.+)$`)
	xfceLastImage = regexp.MustCompile(`name="last-image"[^>]*value="([^"]+)"`)
)

// distroWallpapers are the defaults distributions install with their desktop
// packages, most specific first.
var distroWallpapers = []string{
	"usr/share/images/desktop-base/desktop-background", // Debian (alternatives link)
	"usr/share/backgrounds/default.png",                // Fedora and others
	"usr/share/backgrounds/default.jpg",
	"usr/share/backgrounds/warty-final-ubuntu.png", // Ubuntu
	"usr/share/wallpapers/Next",                    // KDE Plasma's default package
}

// findOtherDesktopWallpaper finds the wallpaper of a generic machine's desktop:
// the user's GNOME / Cinnamon / MATE, KDE Plasma or Xfce setting, then the
// distribution's default. root is "/" except in tests; gsettings is injected.
func findOtherDesktopWallpaper(home, root string, gsettings func(schema, key string) string) string {
	for _, k := range gsettingsKeys {
		if p := usableWallpaper(gsettings(k[0], k[1])); p != "" {
			return p
		}
	}
	if home != "" {
		if f, err := os.Open(filepath.Join(home, ".config", "plasma-org.kde.plasma.desktop-appletsrc")); err == nil {
			sc := bufio.NewScanner(f)
			found := ""
			for sc.Scan() {
				if m := kdeImageLine.FindStringSubmatch(strings.TrimSpace(sc.Text())); m != nil {
					if p := usableWallpaper(m[1]); p != "" {
						found = p
						break
					}
				}
			}
			f.Close()
			if found != "" {
				return found
			}
		}
		if b, err := os.ReadFile(filepath.Join(home, ".config", "xfce4", "xfconf", "xfce-perchannel-xml", "xfce4-desktop.xml")); err == nil {
			for _, m := range xfceLastImage.FindAllStringSubmatch(string(b), -1) {
				if p := usableWallpaper(m[1]); p != "" {
					return p
				}
			}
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
