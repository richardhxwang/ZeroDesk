//go:build unix

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An OpenRC service has no $SHELL, and Alpine has no bash: the Terminal runs
// the login shell from the account's passwd entry, else /bin/sh.
func TestTerminalShellWithoutSHELLOrBash(t *testing.T) {
	home := t.TempDir()
	old := shellHome
	shellHome = func() string { return home }
	t.Cleanup(func() { shellHome = old })
	fakeBin(t, nil) // no getent: the passwd file is read
	t.Setenv("SHELL", "")
	oldBash, oldPasswd := bashPath, passwdFile
	t.Cleanup(func() { bashPath, passwdFile = oldBash, oldPasswd })
	bashPath = filepath.Join(t.TempDir(), "no-bash")

	ash := filepath.Join(t.TempDir(), "ash")
	writeFile(t, ash, "#!/bin/sh\n")
	if err := os.Chmod(ash, 0o755); err != nil {
		t.Fatal(err)
	}
	passwdFile = filepath.Join(t.TempDir(), "passwd")
	writeFile(t, passwdFile, fmt.Sprintf("root:x:0:0:root:/root:/bin/ash\nme:x:%d:%d:Me:%s:%s\n", os.Getuid(), os.Getgid(), home, ash))
	if got := terminalShell(); got != ash {
		t.Fatalf("terminalShell = %q, want the passwd shell %q", got, ash)
	}
	// a login shell that refuses logins, or none: /bin/sh
	writeFile(t, passwdFile, fmt.Sprintf("me:x:%d:%d:Me:%s:/sbin/nologin\n", os.Getuid(), os.Getgid(), home))
	if got := terminalShell(); got != "/bin/sh" {
		t.Fatalf("terminalShell = %q, want /bin/sh", got)
	}
	// $SHELL still comes first when it can run
	t.Setenv("SHELL", ash)
	if got := terminalShell(); got != ash {
		t.Fatalf("terminalShell = %q, want $SHELL", got)
	}
}

// Settings names the shell the Terminal really starts when zsh is not
// chosen: ash on Alpine, not "bash".
func TestShellAnswerNamesTheLoginShell(t *testing.T) {
	home := t.TempDir()
	old := shellHome
	shellHome = func() string { return home }
	t.Cleanup(func() { shellHome = old })
	fakeBin(t, nil)
	oldBash := bashPath
	t.Cleanup(func() { bashPath = oldBash })
	bashPath = filepath.Join(t.TempDir(), "no-bash")
	ash := filepath.Join(t.TempDir(), "ash")
	writeFile(t, ash, "#!/bin/sh\n")
	if err := os.Chmod(ash, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", ash)
	rec := httptest.NewRecorder()
	handleShellGet(rec, httptest.NewRequest("GET", "/api/shell", nil))
	var got struct {
		State      shellState `json:"state"`
		LoginShell string     `json:"login_shell"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.LoginShell != "ash" || got.State.Shell != "bash" {
		t.Fatalf("GET /api/shell = %d %s, want login_shell ash", rec.Code, rec.Body)
	}
}

func TestZshInstallUsesThePackageManager(t *testing.T) {
	log := filepath.Join(t.TempDir(), "sudo")
	// Fedora: dnf, and sudo works without a password (GitHub edition) or the call is refused
	fakeBin(t, map[string]string{"dnf": "exit 0", "sudo": `echo "$@" >> ` + log + "\nexit 0"})
	if cmd := packageInstallCmd("zsh"); strings.Join(cmd, " ") != "dnf install -y zsh" {
		t.Fatalf("install command = %v", cmd)
	}
	if !zshInstallable() {
		t.Fatal("zsh not installable with dnf")
	}
	if edition == "store" {
		return // the Store edition always asks for the password first
	}
	rec := httptest.NewRecorder()
	handleShellInstallZsh(rec, httptest.NewRequest("POST", "/api/shell/zsh", strings.NewReader(`{}`)))
	b, _ := os.ReadFile(log)
	if rec.Code != http.StatusOK || !strings.Contains(string(b), "-n dnf install -y zsh") || strings.Contains(string(b), "apt-get") {
		t.Fatalf("install = %d %s; sudo calls %q", rec.Code, rec.Body, b)
	}
}

// Without a known package manager the answer comes before any password.
func TestZshInstallUnsupportedSaysSoFirst(t *testing.T) {
	fakeBin(t, nil)
	if zshInstallable() {
		t.Fatal("zsh installable without zsh or a package manager")
	}
	rec := httptest.NewRecorder()
	handleShellInstallZsh(rec, httptest.NewRequest("POST", "/api/shell/zsh", strings.NewReader(`{}`)))
	if rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "need_password") {
		t.Fatalf("install = %d %s, want 409 without asking for a password", rec.Code, rec.Body)
	}
}

// Fedora, Arch, Alpine: no dpkg and apt, so .deb files are not offered for
// installing and the routes say so before asking for a password.
func TestDebUnsupportedWithoutDpkg(t *testing.T) {
	asGeneric(t)
	fakeBin(t, nil)
	deb := filepath.Join(t.TempDir(), "app.deb")
	writeFile(t, deb, "!<arch>\n")
	s := &server{fbPath: filepath.Join(t.TempDir(), "fb0"), keys: newKeyInjector("tca8418")}
	if s.capabilities().Capabilities["deb_packages"] {
		t.Fatal("deb_packages offered without dpkg and apt")
	}
	rec := httptest.NewRecorder()
	handleDebInstall(rec, httptest.NewRequest("POST", "/api/deb/install", strings.NewReader(`{"path":"`+deb+`"}`)))
	if rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "need_password") {
		t.Fatalf("install = %d %s, want 409 without a password prompt", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	handleDebInfo(rec, httptest.NewRequest("GET", "/api/deb/info?path="+deb, nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("info = %d %s, want 409", rec.Code, rec.Body)
	}
	fakeBin(t, map[string]string{"dpkg-deb": "exit 1", "dpkg": "exit 1", "apt-get": "exit 1"})
	if !s.capabilities().Capabilities["deb_packages"] {
		t.Fatal("deb_packages not offered with dpkg and apt")
	}
}
