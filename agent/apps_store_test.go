//go:build store

package main

import (
	"context"
	"strings"
	"testing"
)

// The Store edition never starts an app through sudo, on the CardputerZero
// and on a generic machine; the rule is the base one (first token sudo).
func TestStoreEditionRefusesSudoApps(t *testing.T) {
	for _, p := range []string{platformCP0, platformGeneric} {
		old := platform
		platform = p
		for _, exec := range []string{"sudo /bin/true", "/usr/bin/sudo /bin/true"} {
			err := newAppManager().open(context.Background(), desktopApp{Name: "Tool", Exec: exec})
			if err == nil || !strings.Contains(err.Error(), "administrator") {
				t.Errorf("%s: open(%q) = %v, want an administrator refusal", p, exec, err)
			}
		}
		platform = old
	}
}
