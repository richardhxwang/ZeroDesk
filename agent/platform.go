package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
)

// Platforms the agent runs on. The CardputerZero has the launcher, its LCD
// and its keyboard; everything else is a generic Linux machine (Raspberry Pi,
// a PC, a VPS) where those parts do not exist.
const (
	platformCP0     = "cp0"
	platformGeneric = "generic"
)

// platform is decided once at startup (main) and read everywhere else.
var platform = platformCP0

// cp0Keyboard is the CardputerZero's keyboard chip. Detection always looks
// for it: the -kbd flag only picks the device keys are injected into, so
// changing or emptying it must not turn a CardputerZero into a generic machine.
const cp0Keyboard = "tca8418"

// detectPlatform tells the CardputerZero apart from other Linux machines by
// hardware facts, not the host name: the launcher's directory exists and an
// input device carries the internal keyboard's name. sysRoot is "/" except
// in tests.
func detectPlatform(sysRoot string) string {
	if st, err := os.Stat(filepath.Join(sysRoot, appLaunchDir)); err != nil || !st.IsDir() {
		return platformGeneric
	}
	names, _ := filepath.Glob(filepath.Join(sysRoot, "sys", "class", "input", "event*", "device", "name"))
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err == nil && strings.Contains(strings.ToLower(strings.TrimSpace(string(b))), cp0Keyboard) {
			return platformCP0
		}
	}
	return platformGeneric
}

// resolvePlatform applies the -platform flag: "auto" detects, the others force.
func resolvePlatform(flagValue string) (string, error) {
	switch flagValue {
	case "", "auto":
		return detectPlatform("/"), nil
	case platformCP0, platformGeneric:
		return flagValue, nil
	}
	return "", fmt.Errorf("unknown platform %q (want auto, cp0 or generic)", flagValue)
}

func isCP0() bool { return platform == platformCP0 }

// applyMemoryLimit keeps the Go heap small where memory is scarce. The
// CardputerZero has ~350 MB shared with the launcher, apps and the desktop.
// Elsewhere there is no limit unless ZERODESK_MEMORY_LIMIT_MB sets one.
func applyMemoryLimit() {
	if isCP0() {
		debug.SetMemoryLimit(32 << 20)
		debug.SetGCPercent(50)
		return
	}
	if v := os.Getenv("ZERODESK_MEMORY_LIMIT_MB"); v != "" {
		mb, err := strconv.Atoi(v)
		if err != nil || mb < 16 {
			log.Printf("ignoring ZERODESK_MEMORY_LIMIT_MB=%q (want a number of MiB, at least 16)", v)
			return
		}
		debug.SetMemoryLimit(int64(mb) << 20)
	}
}
