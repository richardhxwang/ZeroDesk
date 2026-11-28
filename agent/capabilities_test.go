package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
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
	if got := missingRequirement(nil); got != "" {
		t.Errorf("no requirements -> %q", got)
	}
	if got := missingRequirement([]string{"cp0"}); got != "cp0" {
		t.Errorf("missingRequirement = %q", got)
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
