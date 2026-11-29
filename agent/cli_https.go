package main

import (
	"fmt"
	"io"
	"strings"
)

// Exit status of `zerodesk -https …`. The installer (packaging/linux/
// hooks.sh), the Pi first boot and the AI setup guide read it; keep them
// in step:
//
//	0  this request is in force and nothing is left to remove
//	3  this request is in force; the removal of the names it leaves is
//	   still to do (ZeroDesk keeps trying) or could not be confirmed
//	4  this request is not confirmed to be in force: another change of the
//	   secure address was saved after it, or applying it failed (the
//	   device is still where it was)
//	1  the request could not be stored
//	2  bad flags (unknown mode, a domain or server that is not one, an own
//	   domain without a token)
const (
	httpsExitInForce    = 0
	httpsExitNotStored  = 1
	httpsExitBadFlags   = 2
	httpsExitLeft       = 3
	httpsExitNotInForce = 4
)

// exitCode is the exit status for an outcome.
func (o cliApplyOutcome) exitCode() int {
	switch {
	case o.Superseded || !o.InForce:
		return httpsExitNotInForce
	case o.Error != "" || len(o.Left) > 0:
		return httpsExitLeft
	}
	return httpsExitInForce
}

// httpsRequestInForce reports whether the settings saved with version are
// the ones in force in dir: settings.json is still that version (why is
// "superseded" when another change was saved since) and the identity in
// device.json belongs to them, so the device left what that version
// leaves (reconcile deleted the identity of the mode before). why says what
// is missing otherwise.
func httpsRequestInForce(dir string, version int64) (ok bool, why string) {
	set := loadHTTPSSettings(dir)
	switch {
	case set.Version != version:
		return false, "superseded"
	case set.Mode == httpsModeInvalid:
		return false, "invalid"
	}
	id, has, err := readIdentity(dir)
	switch {
	case err != nil:
		return false, "identity"
	case has && identityStaleFor(id, set):
		return false, "not applied"
	}
	return true, ""
}

// identityStaleFor: the identity id belongs to another mode than set, so
// applying set removes it. The same conditions as queueStaleLocked
// (https_cleanup.go), which records what such an identity leaves;
// TestIdentityStaleMatchesTheCleanupQueue keeps the two in step.
func identityStaleFor(id httpsIdentity, set httpsSettings) bool {
	staleService := id.Server != "" && id.Server != set.apiBase()
	staleDomain := id.Domain != "" && (set.Mode != httpsModeDomain || id.Domain != set.Domain)
	return staleService || staleDomain
}

// ---- `zerodesk -check-token cloudflare-tunnel|tailscale` ----

// maxCheckedToken bounds what -check-token reads (a Tunnel token is at
// most 4096 characters, a Tailscale key 512).
const maxCheckedToken = 8192

// runCheckToken is `zerodesk -check-token <kind>`: it reads one value on
// standard input (one line; a final newline is not part of it) and exits
// 0 when this device would accept it as kind, 1 when it would not, 2 for
// an unknown kind. The installer calls it before it stores the value, so
// a value the device would refuse is never written and reported as set
// up. The checks are the device's own (parseCFToken for a Cloudflare
// Tunnel token, validTSKey for a Tailscale auth key), plus: no control
// character, '"' or '\' (the installer writes the value into a JSON
// string as it is). It prints nothing that contains the value.
func runCheckToken(in io.Reader, errOut io.Writer, kind string) int {
	var what string
	var accept func(string) bool
	switch kind {
	case "cloudflare-tunnel":
		what = "a Cloudflare Tunnel token"
		accept = func(v string) bool { _, ok := parseCFToken(v); return ok }
	case "tailscale":
		what = "a Tailscale auth key"
		accept = validTSKey
	default:
		fmt.Fprintln(errOut, "zerodesk: -check-token takes cloudflare-tunnel or tailscale")
		return 2
	}
	b, _ := io.ReadAll(io.LimitReader(in, maxCheckedToken+1))
	v := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if len(b) > maxCheckedToken || !storableValue(v) || !accept(v) {
		fmt.Fprintf(errOut, "zerodesk: that is not %s this device accepts\n", what)
		return 1
	}
	return 0
}

// storableValue: v can go into a JSON string unescaped.
func storableValue(v string) bool {
	for _, r := range v {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' {
			return false
		}
	}
	return true
}
