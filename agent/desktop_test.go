package main

import (
	"os"
	"path/filepath"
	"testing"
)

func noGsettings(string, string) string { return "" }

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
	if got := findOtherDesktopWallpaper(home, root, gs); got != pic {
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
	if got := findOtherDesktopWallpaper(home, root, noGsettings); got != want {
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
	if got := findOtherDesktopWallpaper(home, root, noGsettings); got != pic {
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
	if got := findOtherDesktopWallpaper(home, root, noGsettings); got != real {
		t.Fatalf("debian default = %q, want %q", got, real)
	}
}

func TestOtherDesktopWallpaperRejectsNonImages(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	secret := filepath.Join(root, "etc", "secret.conf")
	writeFile(t, secret, "x")
	gs := func(string, string) string { return "'" + secret + "'" }
	if got := findOtherDesktopWallpaper(home, root, gs); got != "" {
		t.Fatalf("non-image accepted: %q", got)
	}
	if got := findOtherDesktopWallpaper(home, root, noGsettings); got != "" {
		t.Fatalf("empty machine returned %q", got)
	}
}
