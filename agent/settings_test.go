//go:build unix

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTimedatectl answers `timedatectl show` with show and logs every call.
func fakeTimedatectl(t *testing.T, show string, setExit int) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "calls")
	t.Setenv("HOME", t.TempDir())
	fakeBin(t, map[string]string{
		"timedatectl": `echo "$@" >> ` + log + `
case "$1" in show) printf '` + show + `' ;; esac
case "$*" in *set-ntp*) exit ` + string(rune('0'+setExit)) + ` ;; esac`,
		// chronyd machine: timesyncd is not running
		"systemctl": `echo "$@" >> ` + log + "\necho inactive; echo inactive; exit 3",
	})
	return log
}

func settingsTime(t *testing.T) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	handleSettingsGet(rec, httptest.NewRequest("GET", "/api/settings", nil))
	var got struct {
		Time map[string]any `json:"time"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got.Time
}

func setSetting(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handleSettingsSet(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(body)))
	return rec
}

// A generic machine syncing with chronyd (no systemd-timesyncd) reports the
// state timedated knows, not whether timesyncd runs.
func TestGenericNTPStateFromTimedated(t *testing.T) {
	asGeneric(t)
	fakeTimedatectl(t, `NTP=yes\nCanNTP=yes\nNTPSynchronized=yes\nTimezone=Asia/Hong_Kong\n`, 0)
	tm := settingsTime(t)
	if tm["ntp"] != true || tm["can_ntp"] != true || tm["synced"] != true || tm["timezone"] != "Asia/Hong_Kong" {
		t.Fatalf("time = %v, want ntp, can_ntp and synced", tm)
	}
}

func TestGenericNTPSwitchUsesTimedatectl(t *testing.T) {
	asGeneric(t)
	log := fakeTimedatectl(t, `NTP=no\nCanNTP=yes\n`, 0)
	if rec := setSetting(`{"key":"ntp","value":true}`); rec.Code != http.StatusOK {
		t.Fatalf("set ntp = %d %s", rec.Code, rec.Body)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "--no-ask-password set-ntp true") || strings.Contains(string(b), "timesyncd") {
		t.Fatalf("calls = %q, want timedatectl set-ntp and no timesyncd unit", b)
	}
}

// When polkit refuses, the switch is an administrator action: the UI is asked
// for the password.
func TestGenericNTPSwitchNeedsPassword(t *testing.T) {
	asGeneric(t)
	fakeTimedatectl(t, `CanNTP=yes\n`, 1)
	rec := setSetting(`{"key":"ntp","value":false}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "need_password") {
		t.Fatalf("set ntp = %d %s, want 403 need_password", rec.Code, rec.Body)
	}
}

func TestGenericWithoutNTPService(t *testing.T) {
	asGeneric(t)
	log := fakeTimedatectl(t, `NTP=no\nCanNTP=no\n`, 0)
	if tm := settingsTime(t); tm["can_ntp"] != false || tm["ntp"] != false {
		t.Fatalf("time = %v, want can_ntp false", tm)
	}
	if rec := setSetting(`{"key":"ntp","value":true}`); rec.Code != http.StatusConflict {
		t.Fatalf("set ntp = %d %s, want 409", rec.Code, rec.Body)
	}
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "set-ntp") {
		t.Fatalf("set-ntp run although CanNTP=no: %q", b)
	}
}

// Alpine with OpenRC: no timedatectl. A running chronyd means on; with no
// time service found the state is unknown (null), never "off".
func TestNTPWithoutTimedated(t *testing.T) {
	asGeneric(t)
	t.Setenv("HOME", t.TempDir())
	fakeBin(t, nil)
	old := timeProcRoot
	t.Cleanup(func() { timeProcRoot = old })
	proc := t.TempDir()
	writeFile(t, filepath.Join(proc, "812", "comm"), "chronyd\n")
	timeProcRoot = proc
	if tm := settingsTime(t); tm["ntp"] != true || tm["can_ntp"] != false || tm["ntp_service"] != "chronyd" {
		t.Fatalf("with chronyd: time = %v, want ntp on, can_ntp false", tm)
	}
	timeProcRoot = t.TempDir()
	tm := settingsTime(t)
	if v, ok := tm["ntp"]; !ok || v != nil || tm["can_ntp"] != false {
		t.Fatalf("no time service: time = %v, want ntp null and can_ntp false", tm)
	}
	if _, ok := tm["synced"]; ok {
		t.Fatalf("synced reported without timedated: %v", tm)
	}
}
