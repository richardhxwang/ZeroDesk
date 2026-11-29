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
