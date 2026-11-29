package main

import (
	"context"
	"errors"
	"testing"
)

// The guard accepts the MagicDNS name tailscaled reports for this device,
// and no other .ts.net name.
func TestGuardAcceptsOwnTailscaleName(t *testing.T) {
	prev := tailnetName
	t.Cleanup(func() { tailnetName = prev })
	tailnetName = &tailnetNamer{lookup: func(context.Context) (string, error) { return "zd-debian12.tail1234.ts.net.", nil }}
	hp := &hostPolicy{name: "zd-debian12"}
	for _, h := range []string{"zd-debian12.tail1234.ts.net", "ZD-Debian12.tail1234.ts.net."} {
		if !hp.allowed(h) {
			t.Errorf("own Tailscale name %q refused", h)
		}
	}
	for _, h := range []string{"other.tail1234.ts.net", "zd-debian12.tail9999.ts.net", "zd-debian12.tail1234.ts.net.evil.example"} {
		if hp.allowed(h) {
			t.Errorf("%q accepted", h)
		}
	}
	// not on a tailnet (or no tailscale): nothing under .ts.net
	tailnetName = &tailnetNamer{lookup: func(context.Context) (string, error) { return "", errors.New("no tailscale") }}
	if hp.allowed("zd-debian12.tail1234.ts.net") {
		t.Error("accepted without a tailnet")
	}
}
