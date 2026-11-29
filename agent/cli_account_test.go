package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServiceAccountFrom(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	dropin := write("user.conf", "# Written when zerodesk-linux was installed\n[Service]\nUser=alice\nGroup=alice\nEnvironment=HOME=/srv/alice\n")
	confd := write("conf.d", "ZERODESK_USER=\"bob\"\nZERODESK_GROUP=\"bob\"\nZERODESK_HOME=\"/home/bob\"\n")
	cp0 := write("zerodesk-cp0.service", "[Service]\nType=simple\nUser=pi\nExecStart=/usr/bin/zerodesk-cp0\n")
	rootUnit := write("root.service", "[Service]\nUser=root\n")
	missing := filepath.Join(dir, "missing")

	cases := []struct {
		files      []string
		name, home string
	}{
		{[]string{dropin, confd}, "alice", "/srv/alice"},
		{[]string{missing, confd}, "bob", "/home/bob"},
		{[]string{missing, rootUnit, cp0}, "pi", ""}, // root is never the answer
		{[]string{missing, rootUnit}, "", ""},
	}
	for i, c := range cases {
		n, h := serviceAccountFrom(c.files)
		if n != c.name || h != c.home {
			t.Errorf("case %d: got %q %q, want %q %q", i, n, h, c.name, c.home)
		}
	}
}

// Not root: nothing changes, so the installer's own calls (already as the
// account) and a user's calls behave as before.
func TestBecomeServiceAccountNotRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("runs as root")
	}
	home := os.Getenv("HOME")
	if err := becomeServiceAccount(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("HOME") != home {
		t.Fatal("HOME changed for a non-root caller")
	}
}

// A CardputerZero whose account is not 'pi': packaging/postinst.sh writes
// zerodesk-cp0.service.d/device-user.conf, which wins over the unit's
// User=pi, read from the files or from systemd.
func TestServiceAccountCP0DropIn(t *testing.T) {
	dir := t.TempDir()
	unit := filepath.Join(dir, "zerodesk-cp0.service")
	dropin := filepath.Join(dir, "device-user.conf")
	os.WriteFile(unit, []byte("[Service]\nUser=pi\nGroup=pi\n"), 0o644)
	os.WriteFile(dropin, []byte("# Written by the zerodesk-cp0 package: this device's account is 'kim', not 'pi'.\n[Service]\nUser=kim\nGroup=kim\n"), 0o644)
	if n, _ := serviceAccountFrom([]string{filepath.Join(dir, "user.conf"), dropin, unit}); n != "kim" {
		t.Fatalf("files: got %q, want kim", n)
	}
	// the real list has the drop-in before the unit
	di, ui := -1, -1
	for i, f := range serviceConfigFiles {
		switch f {
		case "/etc/systemd/system/zerodesk-cp0.service.d/device-user.conf":
			di = i
		case "/usr/lib/systemd/system/zerodesk-cp0.service":
			ui = i
		}
	}
	if di < 0 || ui < 0 || di > ui {
		t.Fatalf("serviceConfigFiles: device-user.conf at %d, the cp0 unit at %d", di, ui)
	}
}

func TestServiceAccountFromSystemd(t *testing.T) {
	old := systemctlShow
	t.Cleanup(func() { systemctlShow = old })
	answers := map[string]string{}
	systemctlShow = func(unit string) (string, error) {
		a, ok := answers[unit]
		if !ok {
			return "", os.ErrNotExist
		}
		return a, nil
	}
	answers["zerodesk.service"] = "LoadState=not-found\nUser=\nEnvironment=\n"
	answers["zerodesk-cp0.service"] = "LoadState=loaded\nUser=kim\nEnvironment=GOMEMLIMIT=32MiB GOGC=50\n"
	if n, h, ok := serviceAccountFromSystemd(serviceUnits); !ok || n != "kim" || h != "" {
		t.Fatalf("cp0 drop-in: got %q %q %v", n, h, ok)
	}
	answers["zerodesk.service"] = "LoadState=loaded\nUser=alice\nEnvironment=\"HOME=/srv/alice home\" FOO=1\n"
	if n, h, ok := serviceAccountFromSystemd(serviceUnits); !ok || n != "alice" || h != "/srv/alice home" {
		t.Fatalf("generic: got %q %q %v", n, h, ok)
	}
	// loaded, but no account yet (no user.conf): systemd cannot tell
	answers["zerodesk.service"] = "LoadState=loaded\nUser=\nEnvironment=\n"
	delete(answers, "zerodesk-cp0.service")
	if _, _, ok := serviceAccountFromSystemd(serviceUnits); ok {
		t.Fatal("no User= taken as an answer")
	}
	answers["zerodesk.service"] = "LoadState=loaded\nUser=root\n"
	if _, _, ok := serviceAccountFromSystemd(serviceUnits); ok {
		t.Fatal("root taken as the account")
	}
}
