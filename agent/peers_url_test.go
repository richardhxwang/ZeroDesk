package main

import "testing"

// An https:// URL without a port (a Cloudflare Tunnel, a reverse proxy) is
// reached on 443; a bare name or http:// address gets ZeroDesk's port; an
// explicit port is kept.
func TestPeerURLDefaultPortPerScheme(t *testing.T) {
	for in, want := range map[string]string{
		"https://zd.example.com":       "https://zd.example.com",
		"https://zd.example.com/":      "https://zd.example.com",
		"https://zd.example.com:8686":  "https://zd.example.com:8686",
		"https://[2001:db8::1]":        "https://[2001:db8::1]",
		"zd.example.com":               "http://zd.example.com:8686",
		"http://zd.example.com":        "http://zd.example.com:8686",
		"192-168-1-23.abcdefghijkl.cc": "http://192-168-1-23.abcdefghijkl.cc:8686",
	} {
		if got, err := normalizePeerURL(in); err != nil || got != want {
			t.Errorf("normalizePeerURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
