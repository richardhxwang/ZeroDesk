package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The zerodesk.cc page checks Cloudflare Tunnel tokens and Tailscale auth keys
// before it puts them into an install command (services/cert/web/assets/app.js).
// The same samples it is tested with must be judged the same way here, or the
// page would hand a device a value it refuses.
func TestSiteTokenVectorsMatchTheDevice(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "services", "cert", "testdata", "token-vectors.json"))
	if err != nil {
		t.Fatalf("shared token vectors: %v", err)
	}
	type sample struct {
		Name  string `json:"name"`
		Value string `json:"value"`
		Valid bool   `json:"valid"`
	}
	var v struct {
		Cloudflare []sample `json:"cloudflare"`
		Tailscale  []sample `json:"tailscale"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cloudflare) == 0 || len(v.Tailscale) == 0 {
		t.Fatalf("token vectors: %d Cloudflare and %d Tailscale samples; both must be non-empty", len(v.Cloudflare), len(v.Tailscale))
	}
	seen := map[bool]int{}
	for _, s := range v.Cloudflare {
		_, ok := parseCFToken(s.Value)
		if ok != s.Valid {
			t.Errorf("Cloudflare %q: device says valid=%v, vectors say %v", s.Name, ok, s.Valid)
		}
		seen[s.Valid]++
	}
	for _, s := range v.Tailscale {
		if ok := validTSKey(s.Value); ok != s.Valid {
			t.Errorf("Tailscale %q: device says valid=%v, vectors say %v", s.Name, ok, s.Valid)
		}
		seen[s.Valid]++
	}
	if seen[true] == 0 || seen[false] == 0 {
		t.Fatalf("token vectors need both accepted and refused samples, got %v", seen)
	}
}
