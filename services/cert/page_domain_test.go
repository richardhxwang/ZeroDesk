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
