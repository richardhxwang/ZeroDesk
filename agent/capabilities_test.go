package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCapabilitiesGeneric(t *testing.T) {
	asGeneric(t)
	s := &server{fbPath: filepath.Join(t.TempDir(), "fb0"), keys: newKeyInjector("tca8418")}
	rec := httptest.NewRecorder()
	s.handleCapabilities(rec, httptest.NewRequest("GET", "/api/capabilities", nil))
	var got capabilitiesInfo
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Platform != platformGeneric {
		t.Fatalf("platform = %q", got.Platform)
	}
	for _, k := range []string{"device_screen", "device_keyboard", "launcher_apps", "virtual_screen", "store"} {
		if got.Capabilities[k] {
			t.Errorf("generic machine reports %s", k)
		}
	}
	if !got.Capabilities["desktop_apps"] {
		t.Error("generic machine should list desktop apps")
	}
	if !got.FS.PosixMode || got.FS.MaxName != 255 {
		t.Errorf("fs = %+v", got.FS)
	}
}

func TestRequirements(t *testing.T) {
	asGeneric(t)
	if requirementMet("cp0") {
		t.Error("cp0 requirement met on a generic machine")
	}
	if requirementMet("teleporter") {
		t.Error("unknown requirement must be unmet")
	}
	// IR apps need the CardputerZero's transmitter; "ir" is no longer a requirement
	if requirementMet("ir") {
		t.Error(`"ir" requirement still known`)
	}
	if got, missing := missingRequirement(nil); missing {
		t.Errorf("no requirements -> %q missing", got)
	}
	if got, missing := missingRequirement([]string{"cp0"}); !missing || got != "cp0" {
		t.Errorf("missingRequirement = %q, %v", got, missing)
	}
	// an empty name is an unknown requirement: it must not end the check early
	if _, missing := missingRequirement([]string{"", "cp0"}); !missing {
		t.Error(`requires ["", "cp0"] passed on a generic machine`)
	}
}

func TestWebAppRequiresHidesApp(t *testing.T) {
	asGeneric(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	for id, requires := range map[string]string{"compass": `["cp0"]`, "notes": `[]`} {
		dir := filepath.Join(userWebAppsDir(), id)
		writeFile(t, filepath.Join(dir, "manifest.webmanifest"), `{"name":"`+id+`","zerodesk":{"spec":1,"requires":`+requires+`}}`)
		writeFile(t, filepath.Join(dir, "index.html"), "<!doctype html>")
	}
	if _, err := loadWebApp("compass", filepath.Join(userWebAppsDir(), "compass"), ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("loadWebApp(compass) = %v, want os.ErrNotExist", err)
	}
	var ids []string
	for _, a := range loadWebApps() {
		ids = append(ids, a.ID)
	}
	if len(ids) != 1 || ids[0] != "notes" {
		t.Fatalf("loadWebApps = %v, want [notes]", ids)
	}
}

func TestCameraStaysListedOnCP0(t *testing.T) {
	old := platform
	platform = platformCP0
	t.Cleanup(func() { platform = old })
	for _, r := range []string{"camera", "cp0"} {
		if !requirementMet(r) {
			t.Errorf("%s unmet on the CardputerZero", r)
		}
	}
}

func TestLinuxDesktopCapabilityProbedAndCached(t *testing.T) {
	asGeneric(t)
	calls := 0
	oldProbe := probeLinuxDesktop
	probeLinuxDesktop = func() bool { calls++; return true }
	t.Cleanup(func() {
		probeLinuxDesktop = oldProbe
		linuxDesktopCache.at = time.Time{}
	})
	linuxDesktopCache.at = time.Time{}
	s := &server{keys: newKeyInjector("tca8418")}
	for i := 0; i < 3; i++ {
		if !s.capabilities().Capabilities["linux_desktop"] {
			t.Fatal("linux_desktop false although the probe found a desktop")
		}
	}
	if calls != 1 {
		t.Fatalf("probe ran %d times, want 1 (cached)", calls)
	}
	// an expired answer is probed again
	linuxDesktopCache.at = time.Now().Add(-linuxDesktopTTL)
	probeLinuxDesktop = func() bool { calls++; return false }
	if s.capabilities().Capabilities["linux_desktop"] {
		t.Fatal("stale cached answer used after the TTL")
	}
}

func TestSessionIncludesCapabilities(t *testing.T) {
	asGeneric(t)
	s := &server{keys: newKeyInjector("tca8418")}
	rec := httptest.NewRecorder()
	s.handleSession(rec, httptest.NewRequest("GET", "/api/session", nil))
	var got struct {
		OK           bool             `json:"ok"`
		Capabilities capabilitiesInfo `json:"capabilities"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !got.OK || got.Capabilities.Platform != platformGeneric || !got.Capabilities.Capabilities["desktop_apps"] {
		t.Fatalf("session = %+v, want the capabilities object", got)
	}
}

// The Zagent window shows only where Zagent's tools are installed.
func TestZagentCapabilityFollowsInstall(t *testing.T) {
	asGeneric(t)
	saved := zagentSettingsTool
	t.Cleanup(func() { zagentSettingsTool = saved })
	s := &server{keys: newKeyInjector("tca8418")}

	zagentSettingsTool = filepath.Join(t.TempDir(), "zagent-settings")
	if s.capabilities().Capabilities["zagent"] {
		t.Error("zagent reported without its tools")
	}
	if err := os.WriteFile(zagentSettingsTool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !s.capabilities().Capabilities["zagent"] {
		t.Error("zagent not reported with its tools installed")
	}
	if _, ok := s.capabilities().Capabilities["microphone"]; !ok {
		t.Error("microphone is not reported at all")
	}
}

// Before sign-in the page learns the platform and nothing more.
func TestHelloTellsOnlyThePlatform(t *testing.T) {
	asGeneric(t)
	rec := httptest.NewRecorder()
	handleHello(rec, httptest.NewRequest("GET", "/api/hello", nil))
	var got map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got["platform"] != platformGeneric || got["pairing"] != false || len(got) != 2 {
		t.Fatalf("hello = %v", got)
	}
}
