package main

import (
	"os"
	"path/filepath"
	"testing"
)

func noGsettings(string, string) string { return "" }

// noProc is a /proc with no processes: no running desktop is recognised.
const noProc = "/nonexistent-zerodesk-proc"

func TestOtherDesktopWallpaperGsettings(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	pic := filepath.Join(root, "pics", "sea.jpg")
	writeFile(t, pic, "jpg")
	gs := func(schema, key string) string {
		if schema == "org.gnome.desktop.background" && key == "picture-uri" {
			return "'file://" + pic + "'"
		}
		return ""
	}
	if got := findOtherDesktopWallpaper(home, root, noProc, gs); got != pic {
		t.Fatalf("gnome wallpaper = %q, want %q", got, pic)
	}
}

func TestOtherDesktopWallpaperKDEPackage(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	pkg := filepath.Join(root, "usr", "share", "wallpapers", "Flow")
	writeFile(t, filepath.Join(pkg, "contents", "images", "1280x800.png"), "png")
	writeFile(t, filepath.Join(pkg, "contents", "images", "3840x2160.png"), "png")
	writeFile(t, filepath.Join(pkg, "contents", "images", "notes.txt"), "x")
	writeFile(t, filepath.Join(home, ".config", "plasma-org.kde.plasma.desktop-appletsrc"),
		"[Containments][1][Wallpaper][org.kde.image][General]\nImage=file://"+pkg+"\n")
	want := filepath.Join(pkg, "contents", "images", "3840x2160.png")
	if got := findOtherDesktopWallpaper(home, root, noProc, noGsettings); got != want {
		t.Fatalf("kde wallpaper = %q, want %q", got, want)
	}
}

func TestOtherDesktopWallpaperXfce(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	pic := filepath.Join(root, "pics", "hills.png")
	writeFile(t, pic, "png")
	writeFile(t, filepath.Join(home, ".config", "xfce4", "xfconf", "xfce-perchannel-xml", "xfce4-desktop.xml"),
		`<channel name="xfce4-desktop"><property name="last-image" type="string" value="/nonexistent.png"/>`+
			`<property name="last-image" type="string" value="`+pic+`"/></channel>`)
	if got := findOtherDesktopWallpaper(home, root, noProc, noGsettings); got != pic {
		t.Fatalf("xfce wallpaper = %q, want %q", got, pic)
	}
}

func TestOtherDesktopWallpaperDebianLink(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	target := filepath.Join(root, "usr", "share", "desktop-base", "emerald", "wallpaper", "contents", "images", "1920x1080.svg")
	writeFile(t, target, "<svg/>")
	link := filepath.Join(root, "usr", "share", "images", "desktop-base", "desktop-background")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(target)
	if got := findOtherDesktopWallpaper(home, root, noProc, noGsettings); got != real {
		t.Fatalf("debian default = %q, want %q", got, real)
	}
}

func TestOtherDesktopWallpaperRejectsNonImages(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	secret := filepath.Join(root, "etc", "secret.conf")
	writeFile(t, secret, "x")
	gs := func(string, string) string { return "'" + secret + "'" }
	if got := findOtherDesktopWallpaper(home, root, noProc, gs); got != "" {
		t.Fatalf("non-image accepted: %q", got)
	}
	if got := findOtherDesktopWallpaper(home, root, noProc, noGsettings); got != "" {
		t.Fatalf("empty machine returned %q", got)
	}
}

// fakeProc is a /proc with one process of this user running comm.
func fakeProc(t *testing.T, comm string) string {
	t.Helper()
	proc := t.TempDir()
	writeFile(t, filepath.Join(proc, "4242", "comm"), comm+"\n")
	writeFile(t, filepath.Join(proc, "self", "comm"), "zerodesk\n") // not a pid
	return proc
}

func TestRunningDesktopDecidesWallpaper(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	kdePic := filepath.Join(root, "kde.png")
	xfcePic := filepath.Join(root, "xfce.png")
	gnomePic := filepath.Join(root, "gnome.png")
	pcmanPic := filepath.Join(root, "pcman.png")
	for _, p := range []string{kdePic, xfcePic, gnomePic, pcmanPic} {
		writeFile(t, p, "png")
	}
	writeFile(t, filepath.Join(home, ".config", "plasma-org.kde.plasma.desktop-appletsrc"), "Image="+kdePic+"\n")
	writeFile(t, filepath.Join(home, ".config", "xfce4", "xfconf", "xfce-perchannel-xml", "xfce4-desktop.xml"),
		`<channel name="xfce4-desktop"><property name="last-image" type="string" value="`+xfcePic+`"/></channel>`)
	writeFile(t, filepath.Join(home, ".config", "pcmanfm", "default", "desktop-items-0.conf"), "[*]\nwallpaper="+pcmanPic+"\n")
	gs := func(schema, key string) string {
		if schema == "org.gnome.desktop.background" && key == "picture-uri" {
			return "'file://" + gnomePic + "'"
		}
		return ""
	}
	cases := map[string]string{
		"xfdesktop":   xfcePic,
		"plasmashell": kdePic,
		"gnome-shell": gnomePic,
		"wf-panel-pi": pcmanPic,
		"pcmanfm-qt":  pcmanPic,
	}
	for comm, want := range cases {
		if got := findOtherDesktopWallpaper(home, root, fakeProc(t, comm), gs); got != want {
			t.Errorf("%s running: wallpaper = %q, want %q", comm, got, want)
		}
	}
	// nothing recognised: the settings in order, GNOME's first
	if got := findOtherDesktopWallpaper(home, root, noProc, gs); got != gnomePic {
		t.Errorf("no desktop running: wallpaper = %q, want %q", got, gnomePic)
	}
	// a recognised desktop without a setting goes to the distribution default,
	// not to another desktop's setting
	def := filepath.Join(root, "usr", "share", "backgrounds", "default.png")
	writeFile(t, def, "png")
	def, _ = filepath.EvalSymlinks(def) // distro defaults are resolved (Debian's link)
	if got := findOtherDesktopWallpaper(home, root, fakeProc(t, "cinnamon"), gs); got != def {
		t.Errorf("cinnamon without a setting: wallpaper = %q, want %q", got, def)
	}
}

func TestRunningDesktopIgnoresOtherUsers(t *testing.T) {
	if got := runningDesktop(fakeProc(t, "plasmashell"), os.Getuid()+1); got != "" {
		t.Fatalf("another user's plasmashell detected as %q", got)
	}
}

func TestGnomeDarkWallpaper(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	light, dark := filepath.Join(root, "light.png"), filepath.Join(root, "dark.png")
	writeFile(t, light, "png")
	writeFile(t, dark, "png")
	scheme := "'prefer-dark'"
	gs := func(schema, key string) string {
		switch schema + " " + key {
		case "org.gnome.desktop.interface color-scheme":
			return scheme
		case "org.gnome.desktop.background picture-uri":
			return "'file://" + light + "'"
		case "org.gnome.desktop.background picture-uri-dark":
			return "'file://" + dark + "'"
		}
		return ""
	}
	proc := fakeProc(t, "gnome-shell")
	if got := findOtherDesktopWallpaper(home, root, proc, gs); got != dark {
		t.Fatalf("dark scheme: %q, want %q", got, dark)
	}
	scheme = "'default'"
	if got := findOtherDesktopWallpaper(home, root, proc, gs); got != light {
		t.Fatalf("default scheme: %q, want %q", got, light)
	}
}

func TestXfceWallpaperXMLEntities(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	pic := filepath.Join(root, "Sea & Sky.jpg")
	other := filepath.Join(root, "second.jpg")
	writeFile(t, pic, "jpg")
	writeFile(t, other, "jpg")
	writeFile(t, filepath.Join(home, ".config", "xfce4", "xfconf", "xfce-perchannel-xml", "xfce4-desktop.xml"),
		`<?xml version="1.0" encoding="UTF-8"?>
<channel name="xfce4-desktop" version="1.0">
  <property name="backdrop" type="empty">
    <property name="screen0" type="empty">
      <property name="monitorHDMI-1" type="empty">
        <property name="workspace0" type="empty">
          <property name="last-image" type="string" value="`+filepath.Join(root, "Sea &amp; Sky.jpg")+`"/>
        </property>
      </property>
      <property name="monitorDP-1" type="empty">
        <property name="workspace0" type="empty">
          <property name="last-image" type="string" value="`+other+`"/>
        </property>
      </property>
    </property>
  </property>
</channel>`)
	if got := findOtherDesktopWallpaper(home, root, fakeProc(t, "xfdesktop"), noGsettings); got != pic {
		t.Fatalf("xfce wallpaper = %q, want %q", got, pic)
	}
}
