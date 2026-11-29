package main

import (
	"strings"
	"testing"
)

// The page tells app.js which domain this deployment issues under, so a
// self-hosted service builds install commands that point at itself.
func TestPageCarriesDeploymentDomain(t *testing.T) {
	e := newEnv(t) // CERT_DOMAIN example.test
	r := e.do("GET", "/add", "", "", nil)
	if !strings.Contains(string(r.body), `<meta name="zd-domain" content="example.test">`) {
		t.Fatal("page does not carry this deployment's domain")
	}
	if strings.Count(string(r.body), `name="zd-domain"`) != 1 {
		t.Fatal("expected one zd-domain tag")
	}
	if p := loadPage(`a"b<c>.example`); !strings.Contains(string(p.html), `content="a&#34;b&lt;c&gt;.example"`) {
		t.Fatal("domain not escaped")
	}
}

// /install/agent.md and /llms.txt name the deployment that serves them:
// under zerodesk.cc the files as written; anywhere else this site, with
// the install commands its own "Add a device" page would give.
func TestAgentDocNamesThisDeployment(t *testing.T) {
	e := newEnv(t) // CERT_DOMAIN example.test, a self-hosted deployment
	doc := string(e.do("GET", "/install/agent.md", "", "", nil).body)
	llms := string(e.do("GET", "/llms.txt", "", "", nil).body)
	site := "https://" + testDomain
	for _, s := range []string{doc, llms} {
		if strings.Contains(s, "https://zerodesk.cc") {
			t.Fatalf("self-hosted copy still points at https://zerodesk.cc:\n%s", s)
		}
	}
	for _, want := range []string{
		"curl -fsSL " + site + "/install | sudo sh -s -- --claim <claim> --https=server --cert-server " + site + " --yes",
		"install.sh | sudo sh -s -- --claim <claim> --https=server --cert-server " + site + " --yes",
		site + "/add",
		"served by " + site,
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("self-hosted agent.md lacks %q", want)
		}
	}
	if !strings.Contains(llms, site+"/install/agent.md") {
		t.Fatalf("llms.txt: %s", llms)
	}
	// Under zerodesk.cc the served files are the files themselves.
	a, l := agentDocFor("zerodesk.cc", "https://zerodesk.cc")
	if string(a) != string(agentMD) || string(l) != string(llmsTxt) || !strings.Contains(string(a), "curl -fsSL https://zerodesk.cc/install | sudo sh -s -- --claim <claim> --yes") {
		t.Fatal("zerodesk.cc's own copy changed")
	}
	// The site is the configured page origin when there is one.
	if a, _ := agentDocFor("certs.example.org", "http://localhost:18740/"); !strings.Contains(string(a), "--cert-server http://localhost:18740 --yes") {
		t.Fatal("configured site not used")
	}
}
