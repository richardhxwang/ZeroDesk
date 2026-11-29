package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// A deployment with several CERT_RP_ORIGINS serves its page and its AI
// guides at the first only: from the others they redirect there, so a
// claim made on the page and the guide that installs it name the same
// site, which is where the device sends the browser back. The API keeps
// answering at every origin, for devices set up with another one.
func TestAliasOriginsRedirectToTheSite(t *testing.T) {
	store, err := openStore(filepath.Join(t.TempDir(), "devices.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	site := "https://certs.example.org"
	srv := &Server{
		Namer:   Namer{Domain: "example.org"},
		Store:   store,
		Site:    site,
		Aliases: []string{site, "https://Alias.Example.net:8443", "http://localhost:18740/", "https://certs.example.org"},
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	srv.init()
	get := func(host, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", target, nil)
		req.Host = host
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	cases := 0
	for _, host := range []string{"alias.example.net:8443", "localhost:18740", "ALIAS.example.net.:8443"} {
		for _, p := range []string{"/", "/add", "/add?type=linux", "/install/agent.md", "/llms.txt", "/assets/app.js", "/install", "/link"} {
			w := get(host, p)
			if w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != site+p {
				t.Errorf("GET %s%s: %d to %q, want 308 to %q", host, p, w.Code, w.Header().Get("Location"), site+p)
			}
			cases++
		}
		for _, p := range []string{"/v1/codes/00000000000000000000000000000000", "/healthz", "/v1/vaults/00000000000000000000000000000000"} {
			if w := get(host, p); w.Code == http.StatusPermanentRedirect || w.Code == http.StatusMovedPermanently {
				t.Errorf("GET %s%s: the API was redirected (%d)", host, p, w.Code)
			}
			cases++
		}
	}
	if cases != 33 {
		t.Fatalf("ran %d cases", cases)
	}
	// At the site itself: the page and a guide that names this site.
	w := get("certs.example.org", "/install/agent.md")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "--cert-server "+site+" --yes") || strings.Contains(w.Body.String(), "localhost:18740") {
		t.Fatalf("agent.md at the site: %d\n%s", w.Code, w.Body.String())
	}
	if w := get("certs.example.org", "/add"); w.Code != 200 {
		t.Fatalf("page at the site: %d", w.Code)
	}
	// A host that is no configured origin is left alone.
	if w := get("10.0.0.5:8080", "/add"); w.Code != 200 {
		t.Fatalf("page at another host: %d", w.Code)
	}
}

// main passes every CERT_RP_ORIGINS entry on as an alias.
func TestConfigOriginsBecomeAliases(t *testing.T) {
	t.Setenv("CERT_DOMAIN", "example.org")
	t.Setenv("CERT_RP_ORIGINS", "https://certs.example.org, https://alias.example.net")
	cfg, err := loadConfig("")
	if err != nil {
		t.Fatal(err)
	}
	site, aliases := siteOf(cfg)
	if site != "https://certs.example.org" || len(aliases) != 2 || aliases[1] != "https://alias.example.net" {
		t.Fatalf("site %q, aliases %q", site, aliases)
	}
}
