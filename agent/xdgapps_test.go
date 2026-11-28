package main

import (
	"os"
	"path/filepath"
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

func TestStripFieldCodes(t *testing.T) {
	cases := map[string]string{
		"firefox %u":                 "firefox",
		"code --new-window %F":       "code --new-window",
		"app %i %c %k --flag":        "app --flag",
		"printf 100%%":               "printf 100%",
		`sh -c "echo hi"`:            `sh -c "echo hi"`,
		"gimp-2.10 %U --no-splash  ": "gimp-2.10 --no-splash",
	}
	for in, want := range cases {
		if got := stripFieldCodes(in); got != want {
			t.Errorf("stripFieldCodes(%q) = %q, want %q", in, got, want)
		}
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

func TestOpenInSessionWithoutDisplay(t *testing.T) {
	asGeneric(t)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if _, err := os.Stat("/tmp/.X11-unix"); err == nil {
		t.Skip("this machine has an X server socket")
	}
	if err := openInSession(desktopApp{Name: "x", Exec: "/usr/bin/true"}); err != errNoGraphicalSession {
		t.Fatalf("openInSession = %v, want errNoGraphicalSession", err)
	}
}
