package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// version is stamped at build time (-ldflags "-X main.version=…").
var version = "dev"

// capabilitiesInfo is GET /api/capabilities: what this machine offers, so the
// UI shows only the windows that can work here instead of guessing from the
// keyboard name or a missing battery.
type capabilitiesInfo struct {
	Platform     string          `json:"platform"`
	OSFamily     string          `json:"os_family"`
	Arch         string          `json:"arch"`
	AgentVersion string          `json:"agent_version"`
	Edition      string          `json:"edition"`
	Capabilities map[string]bool `json:"capabilities"`
	FS           fsCapabilities  `json:"fs"`
}

// fsCapabilities describes the file system the Finder works on. Linux fills
// in POSIX values; the fields exist for platforms with other rules.
type fsCapabilities struct {
	PosixMode     bool `json:"posix_mode"`
	Symlink       bool `json:"symlink"`
	Trash         bool `json:"trash"`
	CaseSensitive bool `json:"case_sensitive"`
	MaxName       int  `json:"max_name"`
}

func (s *server) capabilities() capabilitiesInfo {
	cp0 := isCP0()
	_, fbErr := os.Stat(s.fbPath)
	return capabilitiesInfo{
		Platform:     platform,
		OSFamily:     runtime.GOOS,
		Arch:         runtime.GOARCH,
		AgentVersion: version,
		Edition:      edition,
		Capabilities: map[string]bool{
			// the CardputerZero's own LCD, mirrored and controlled from the browser
			"device_screen": cp0 && fbErr == nil,
			// keys typed into the device's internal keyboard
			"device_keyboard": cp0 && s.keys.deviceName() != "",
			// apps of the launcher, each with a virtual copy of the LCD
			"launcher_apps":  cp0,
			"virtual_screen": cp0,
			// freedesktop apps of a generic machine, opened in its desktop session
			"desktop_apps":      !cp0,
			"graphical_session": !cp0 && graphicalEnv() != nil,
			// the Linux desktop window (wayvnc on a Wayland session)
			"linux_desktop": onPath("wayvnc"),
			// the CardputerZero Store installs arm64 packages built for the device
			"store": cp0,
		},
		FS: fsCapabilities{PosixMode: true, Symlink: true, Trash: true, CaseSensitive: true, MaxName: 255},
	}
}

func (s *server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.capabilities())
}

// notOnThisMachine answers routes that only exist on the CardputerZero.
func notOnThisMachine(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not available on this machine"})
}

func onPath(prog string) bool {
	_, err := exec.LookPath(prog)
	return err == nil
}

// requirementMet answers a web app's manifest `zerodesk.requires` entry
// (docs/APP-SPEC.md). Unknown names are unmet, so an app written for a newer
// agent stays hidden instead of failing when opened.
func requirementMet(name string) bool {
	switch name {
	case "cp0":
		return isCP0()
	case "camera":
		m, _ := filepath.Glob("/dev/video*")
		return len(m) > 0
	case "ir":
		rc, _ := filepath.Glob("/sys/class/rc/rc*")
		lirc, _ := filepath.Glob("/dev/lirc*")
		return len(rc) > 0 || len(lirc) > 0
	}
	return false
}

// missingRequirement returns the first requirement this machine lacks, or "".
func missingRequirement(reqs []string) string {
	for _, r := range reqs {
		if !requirementMet(r) {
			return r
		}
	}
	return ""
}
