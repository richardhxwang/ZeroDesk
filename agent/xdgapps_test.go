package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func asGeneric(t *testing.T) {
	t.Helper()
	old := platform
	platform = platformGeneric
	t.Cleanup(func() { platform = old })
}

func TestLoadXDGApps(t *testing.T) {
	asGeneric(t)
	user, sys := t.TempDir(), t.TempDir()
	entry := func(name, extra string) string {
		return "[Desktop Entry]\nType=Application\nName=" + name + "\nExec=/usr/bin/true %U\n" + extra
	}
	writeFile(t, filepath.Join(sys, "applications", "editor.desktop"), entry("System Editor", ""))
	writeFile(t, filepath.Join(user, "applications", "editor.desktop"), entry("My Editor", ""))
	writeFile(t, filepath.Join(sys, "applications", "kde4", "viewer.desktop"), entry("Viewer", ""))
	writeFile(t, filepath.Join(sys, "applications", "hidden.desktop"), entry("Hidden", "Hidden=true\n"))
	writeFile(t, filepath.Join(sys, "applications", "nodisplay.desktop"), entry("NoDisplay", "NoDisplay=true\n"))
	writeFile(t, filepath.Join(sys, "applications", "link.desktop"), "[Desktop Entry]\nType=Link\nName=Link\nExec=x\nURL=https://example.com\n")
	writeFile(t, filepath.Join(sys, "applications", "missing.desktop"), entry("Missing", "TryExec=/nonexistent/zerodesk-test-binary\n"))
	// a user entry that hides a system one must hide it, not fall back to it
	writeFile(t, filepath.Join(user, "applications", "gone.desktop"), entry("Gone", "Hidden=true\n"))
	writeFile(t, filepath.Join(sys, "applications", "gone.desktop"), entry("Gone System", ""))

	apps := loadXDGApps([]string{user, sys})
	got := map[string]string{}
	for _, a := range apps {
		got[a.ID] = a.Name
	}
	want := map[string]string{"editor": "My Editor", "kde4-viewer": "Viewer"}
	if len(got) != len(want) {
		t.Fatalf("apps = %v, want %v", got, want)
	}
	for id, name := range want {
		if got[id] != name {
			t.Fatalf("apps[%q] = %q, want %q (all: %v)", id, got[id], name, got)
		}
	}
}

func TestXDGIconPath(t *testing.T) {
	user, sys := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(sys, "icons", "hicolor", "48x48", "apps", "editor.png"), "png")
	writeFile(t, filepath.Join(sys, "icons", "hicolor", "scalable", "apps", "editor.svg"), "<svg/>")
	writeFile(t, filepath.Join(sys, "pixmaps", "legacy.png"), "png")
	writeFile(t, filepath.Join(sys, "pixmaps", "old.xpm"), "xpm")
	dirs := []string{user, sys}

	cases := map[string]string{
		"editor":     filepath.Join(sys, "icons", "hicolor", "scalable", "apps", "editor.svg"), // scalable wins
		"legacy":     filepath.Join(sys, "pixmaps", "legacy.png"),
		"legacy.png": filepath.Join(sys, "pixmaps", "legacy.png"),
		"old":        "", // XPM is not drawn by browsers
		"../etc/x":   "",
		"sub/dir":    "",
		"nothing":    "",
	}
	for icon, want := range cases {
		if got := xdgIconPath(icon, dirs); got != want {
			t.Errorf("xdgIconPath(%q) = %q, want %q", icon, got, want)
		}
	}
	abs := filepath.Join(sys, "pixmaps", "legacy.png")
	if got := xdgIconPath(abs, dirs); got != abs {
		t.Errorf("absolute icon = %q", got)
	}
}

func TestXDGSubdirIconUsesListID(t *testing.T) {
	asGeneric(t)
	sys := t.TempDir()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", sys)
	writeFile(t, filepath.Join(sys, "icons", "hicolor", "24x24", "apps", "viewer.png"), "png")
	writeFile(t, filepath.Join(sys, "applications", "kde4", "viewer.desktop"), "[Desktop Entry]\nType=Application\nName=Viewer\nExec=/usr/bin/true\nIcon=viewer\n")
	apps := loadXDGApps([]string{sys})
	if len(apps) != 1 {
		t.Fatalf("apps = %+v", apps)
	}
	if !apps[0].HasIcon || !strings.Contains(apps[0].IconURL, "id=kde4-viewer&") {
		t.Fatalf("icon URL = %q (hasIcon %v); a 24x24 icon must be found and the URL must carry the list id", apps[0].IconURL, apps[0].HasIcon)
	}
}

func TestXDGApplicationsDirSymlinkAndEmpty(t *testing.T) {
	asGeneric(t)
	real, data := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(real, "calc.desktop"), "[Desktop Entry]\nType=Application\nName=Calc\nExec=/usr/bin/true\n")
	if err := os.Symlink(real, filepath.Join(data, "applications")); err != nil {
		t.Fatal(err)
	}
	if apps := loadXDGApps([]string{data}); len(apps) != 1 || apps[0].ID != "calc" {
		t.Fatalf("symlinked applications dir: %+v", apps)
	}
	if apps := loadXDGApps([]string{t.TempDir()}); apps == nil || len(apps) != 0 {
		t.Fatalf("empty machine: %#v, want an empty non-nil list", apps)
	}
}

func TestXDGDataHomeMustBeAbsolute(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "data")
	t.Setenv("XDG_DATA_DIRS", "")
	if got := xdgDataDirs()[0]; got != filepath.Join(home, ".local", "share") {
		t.Fatalf("relative XDG_DATA_HOME used: %q", got)
	}
}

func TestTryExecNeedsPermission(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "editor")
	writeFile(t, p, "#!/bin/sh\n")
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if tryExecFound(p) {
		t.Fatal("non-executable file accepted")
	}
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if !tryExecFound(p) {
		t.Fatal("executable file rejected")
	}
}

func TestCP0KeepsLauncherEntriesAsBefore(t *testing.T) {
	old := platform
	platform = platformCP0
	t.Cleanup(func() { platform = old })
	p := filepath.Join(t.TempDir(), "game.desktop")
	writeFile(t, p, "[Desktop Entry]\nName=Game\nExec=/usr/bin/true\nHidden=true\nTryExec=/nonexistent\n")
	if _, ok := parseDesktop(p); !ok {
		t.Fatal("the CardputerZero must list launcher entries exactly as before (Hidden, TryExec and a missing Type= ignored)")
	}
}

func TestLoadAppsGenericSkipsZeroDesk(t *testing.T) {
	asGeneric(t)
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", filepath.Join(t.TempDir(), "none"))
	entry := "[Desktop Entry]\nType=Application\nName=%s\nExec=/usr/bin/true\n"
	writeFile(t, filepath.Join(data, "applications", "zerodesk-linux.desktop"), "[Desktop Entry]\nType=Application\nName=ZeroDesk\nExec=zerodesk\n")
	writeFile(t, filepath.Join(data, "applications", "calc.desktop"), entry[:len(entry)-len("Exec=/usr/bin/true\n")]+"Exec=/usr/bin/true\n")
	apps := loadApps()
	if len(apps) != 1 || apps[0].ID != "calc" {
		t.Fatalf("loadApps = %+v", apps)
	}
}
