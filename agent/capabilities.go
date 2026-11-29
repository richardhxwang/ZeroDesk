package main

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// version is stamped at build time (-ldflags "-X main.version=…").
var version = "dev"

// capabilitiesInfo is GET /api/capabilities: what this machine offers, so the
// UI shows only the windows that can work here instead of guessing from the
// keyboard name or a missing battery.
type capabilitiesInfo struct {
	Platform     string `json:"platform"`
	OSFamily     string `json:"os_family"`
	Arch         string `json:"arch"`
	AgentVersion string `json:"agent_version"`
	Edition      string `json:"edition"`
	StoreKind    string `json:"store_kind"`
	// StartCommand starts ZeroDesk again after Shut Down, on a computer without a launcher
	StartCommand string `json:"start_command,omitempty"`
	// SharedName is zerodesk.local while this device holds it (lanname.go)
	SharedName   string          `json:"shared_name,omitempty"`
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
	_, micErr := microphone()
	return capabilitiesInfo{
		Platform:     platform,
		OSFamily:     runtime.GOOS,
		Arch:         runtime.GOARCH,
		AgentVersion: version,
		Edition:      edition,
		StoreKind:    storeKind(),
		StartCommand: startCommand(),
		SharedName:   lanName.holds(),
		Capabilities: map[string]bool{
			// the CardputerZero's own LCD, mirrored and controlled from the browser
			"device_screen": cp0,
			// keys typed into the device's internal keyboard
			"device_keyboard": cp0 && s.keys.deviceName() != "",
			// apps of the launcher, each with a virtual copy of the LCD
			"launcher_apps":  cp0,
			"virtual_screen": cp0,
			// freedesktop apps of a generic machine, opened in its desktop session
			"desktop_apps":      !cp0,
			"graphical_session": !cp0 && graphicalEnv() != nil,
			// the Linux desktop window: wayvnc on this user's Wayland session
			// (vnc.go); the CardputerZero always offers it, as before
			"linux_desktop": cp0 || linuxDesktopAvailable(),
			// the CardputerZero Store installs arm64 packages built for the device
			"store": cp0,
			// .deb files open in the Installer (dpkg and apt, debinfo.go)
			"deb_packages": debPackagesSupported(),
			// the App Store window: the CardputerZero Store there, Flathub on a
			// generic machine Flathub builds for (store_kind says which)
			"app_store": cp0 || flathubArch() != "",
			// the flatpak command Flathub apps are installed with (flathub_cli.go)
			"flatpak": !cp0 && onPath("flatpak"),
			// Voice Memos records from this machine's sound card (recorder.go)
			"microphone": cp0 || micErr == nil,
			// the Zagent window talks to Zagent's own tools and web page (zagent.go)
			"zagent": cp0 || regularFile(zagentSettingsTool),
		},
		FS: fsCapabilities{PosixMode: true, Symlink: true, Trash: true, CaseSensitive: true, MaxName: 255},
	}
}

// startCommand is how the service is started from a terminal: OpenRC on
// Alpine, systemd elsewhere; the CardputerZero starts it from its launcher.
func startCommand() string {
	if isCP0() {
		return ""
	}
	if _, err := os.Stat("/run/openrc"); err == nil {
		return "sudo rc-service zerodesk start"
	}
	return "sudo systemctl start zerodesk"
}

// storeKind is the App Store this machine has: "cp0" or "flathub".
func storeKind() string {
	if isCP0() {
		return "cp0"
	}
	return "flathub"
}

func (s *server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.capabilities())
}

// notOnThisMachine answers routes that only exist on the CardputerZero.
// GET /api/hello, before sign-in: only which kind of machine this is, so the
// sign-in page can name it and offer pairing where the device can confirm it.
// Nothing else (no host name, no capabilities) is told to a browser without a session.
func handleHello(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"platform": platform, "pairing": isCP0()})
}

func notOnThisMachine(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not available on this machine"})
}

// linuxDesktopCache keeps the answer for a while: finding the desktop runs
// wlr-randr against every Wayland socket, too slow for each /api/capabilities.
var linuxDesktopCache struct {
	sync.Mutex
	at time.Time
	ok bool
}

const linuxDesktopTTL = 30 * time.Second

// probeLinuxDesktop asks whether the Linux desktop window can work here: the
// same lookup vnc.go does before starting wayvnc. Replaced in tests.
var probeLinuxDesktop = func() bool {
	if !onPath("wayvnc") {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _, _, err := findDesktop(ctx)
	return err == nil
}

func linuxDesktopAvailable() bool {
	c := &linuxDesktopCache
	c.Lock()
	defer c.Unlock()
	if c.at.IsZero() || time.Since(c.at) >= linuxDesktopTTL {
		c.ok, c.at = probeLinuxDesktop(), time.Now()
	}
	return c.ok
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
		// on the CardputerZero the app is always listed: it also browses saved photos
		if isCP0() {
			return true
		}
		// a camera the backend can drive (hw_camera.go), not any video node:
		// codecs and ISPs are /dev/video* too
		csi, usb := camSources()
		return csi || usb
	}
	return false
}

// missingRequirement returns the first requirement this machine lacks.
func missingRequirement(reqs []string) (string, bool) {
	for _, r := range reqs {
		if !requirementMet(r) {
			return r, true
		}
	}
	return "", false
}
