package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The Raspberry Pi card needs vendor-data next to zerodesk.txt; the site
// serves the same bytes as packaging/raspberrypi/vendor-data.
func TestVendorDataServedAndInSync(t *testing.T) {
	src, err := os.ReadFile("../../packaging/raspberrypi/vendor-data")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, vendorData) {
		t.Fatal("services/cert/web/vendor-data differs from packaging/raspberrypi/vendor-data; copy it again")
	}
	e := newEnv(t)
	r := e.do("GET", "/install/vendor-data", "", "", nil)
	if r.status != 200 || !bytes.Equal(r.body, src) {
		t.Fatalf("vendor-data: %d, %d bytes", r.status, len(r.body))
	}
	if cd := r.header.Get("Content-Disposition"); !strings.Contains(cd, `filename="vendor-data"`) {
		t.Fatalf("Content-Disposition %q", cd)
	}
	if !strings.HasPrefix(string(r.body), "#cloud-config") {
		t.Fatal("vendor-data must start with #cloud-config")
	}
}

// docs/AGENT-SETUP.md is the repository copy of /install/agent.md.
func TestAgentSetupDocInSync(t *testing.T) {
	doc, err := os.ReadFile("../../docs/AGENT-SETUP.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc, agentMD) {
		t.Fatal("docs/AGENT-SETUP.md differs from services/cert/web/install-agent.md; copy it again")
	}
}

func TestFavicon(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/favicon.ico", "/assets/favicon.png", "/assets/apple-touch-icon.png"} {
		r := e.do("GET", p, "", "", nil)
		if r.status != 200 || r.header.Get("Content-Type") != "image/png" || !bytes.HasPrefix(r.body, []byte("\x89PNG")) {
			t.Fatalf("%s: %d %q", p, r.status, r.header.Get("Content-Type"))
		}
	}
}

// Every asset URL in the page carries its content hash, and the hashed
// URL still serves the file.
func TestPageAssetsVersioned(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", "/", "", "", nil)
	refs := regexp.MustCompile(`(?:href|src)="(/assets/[^"]+)"`).FindAllSubmatch(r.body, -1)
	if len(refs) == 0 {
		t.Fatal("no asset references in the page")
	}
	for _, m := range refs {
		u := string(m[1])
		if !strings.Contains(u, "?v=") {
			t.Fatalf("%s has no version", u)
		}
		if a := e.do("GET", u, "", "", nil); a.status != 200 {
			t.Fatalf("%s: %d", u, a.status)
		}
	}
}
