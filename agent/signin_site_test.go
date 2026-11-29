package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The CLI and the device screen name the site of the code service the
// device uses: zerodesk.cc, or the user's own issuing server.
func TestCodeSiteFollowsTheMode(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	if got := loadHTTPSView(m.dir, clock).codeSite(); got != "zerodesk.cc" {
		t.Fatalf("ZeroDesk mode: %q", got)
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeServer, Server: "https://cert.home.example:8443/api"}, ""); err != nil {
		t.Fatal(err)
	}
	m.step(context.Background())
	v := loadHTTPSView(m.dir, clock)
	if !v.Ready || v.codeSite() != "cert.home.example:8443" {
		t.Fatalf("own issuing server: ready %v, site %q", v.Ready, v.codeSite())
	}
	for _, lang := range []string{"en", "zh", "ja"} {
		tx := cliTextFor(lang)
		line := fmt.Sprintf(tx.enterCode, v.codeSite(), "7K3M-Q2PX")
		if !strings.Contains(line, "cert.home.example:8443") || strings.Contains(line, "zerodesk.cc") || !strings.Contains(line, "7K3M-Q2PX") {
			t.Errorf("%s: %q", lang, line)
		}
		if w := fmt.Sprintf(tx.claimWait, v.codeSite()); !strings.Contains(w, "cert.home.example:8443") || strings.Contains(w, "%!") {
			t.Errorf("%s: %q", lang, w)
		}
	}
	img, err := renderScreen(320, 170, screenInfo{Running: true, Host: "x.local", Own: "x.local", Addrs: []string{"192.0.2.10"}, Link: "192.0.2.10", QR: "https://x/q/k", Code: "7K3M-Q2PX", Site: v.codeSite(), Lang: "en"})
	if err != nil || img == nil {
		t.Fatalf("render: %v", err)
	}
}
