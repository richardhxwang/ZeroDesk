package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A device that left the service (Off, or another mode) and whose
// settings.json is then damaged or unreadable contacts nothing and removes
// nothing; only a device without the file gets the default mode.
func TestDamagedSettingsContactNothing(t *testing.T) {
	if got := loadHTTPSSettings(t.TempDir()); got.Mode != httpsModeZeroDesk {
		t.Fatalf("no settings.json: %q", got.Mode)
	}
	for name, content := range map[string]string{
		"garbage":       "{not json",
		"empty":         "",
		"server-no-url": `{"mode":"server"}`,
		"domain-bad":    `{"mode":"domain","domain":"x"}`,
		"unknown":       `{"mode":"cloud"}`,
	} {
		t.Run(name, func(t *testing.T) {
			clock := time.Now()
			svc := &fakeService{}
			svc.ca = newFakeCA(t, func() time.Time { return clock })
			m := newTestManager(t, svc, &clock)
			// a device registered earlier (its files are still there)
			_ = saveJSON(filepath.Join(m.dir, "device.json"), httpsIdentity{ID: "abcdefghijkl", Secret: "s", Server: "https://cert.example"})
			if err := os.WriteFile(filepath.Join(m.dir, "settings.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			m.step(context.Background())
			m.step(context.Background())
			if svc.registers+svc.puts+svc.certs+svc.deletes+svc.codes != 0 {
				t.Fatalf("contacted the service: %+v", svc)
			}
			if _, err := os.Stat(filepath.Join(m.dir, "device.json")); err != nil {
				t.Fatal("device.json removed")
			}
			st := m.status()
			if st.State != "error" || st.Error == "" || st.Mode != httpsModeInvalid {
				t.Fatalf("status %+v", st)
			}
			// choosing a mode again works
			if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err != nil {
				t.Fatal(err)
			}
			if m.status().State != "off" {
				t.Fatal("mode not chosen again")
			}
		})
	}
}
