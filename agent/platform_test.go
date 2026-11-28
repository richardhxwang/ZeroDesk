package main

import (
	"os"
	"path/filepath"
	"testing"
)

func fakeInputDevice(t *testing.T, root, event, name string) {
	t.Helper()
	dir := filepath.Join(root, "sys", "class", "input", event, "device")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "name"), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectPlatform(t *testing.T) {
	cases := []struct {
		name      string
		launcher  bool
		keyboards []string
		want      string
	}{
		{"cardputer", true, []string{"vc4-hdmi", "tca8418c"}, platformCP0},
		{"launcher dir but no keyboard", true, []string{"vc4-hdmi"}, platformGeneric},
		{"keyboard name but no launcher", false, []string{"tca8418c"}, platformGeneric},
		{"plain linux", false, []string{"AT Translated Set 2 keyboard"}, platformGeneric},
		{"no input devices", false, nil, platformGeneric},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if c.launcher {
				if err := os.MkdirAll(filepath.Join(root, appLaunchDir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for i, k := range c.keyboards {
				fakeInputDevice(t, root, "event"+string(rune('0'+i)), k)
			}
			if got := detectPlatform(root, "tca8418"); got != c.want {
				t.Fatalf("detectPlatform = %q, want %q", got, c.want)
			}
		})
	}
}

func TestResolvePlatformFlag(t *testing.T) {
	for _, v := range []string{platformCP0, platformGeneric} {
		if got, err := resolvePlatform(v, "tca8418"); err != nil || got != v {
			t.Fatalf("resolvePlatform(%q) = %q, %v", v, got, err)
		}
	}
	if _, err := resolvePlatform("windows", "tca8418"); err == nil {
		t.Fatal("unknown platform accepted")
	}
}
