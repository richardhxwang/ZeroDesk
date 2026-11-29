package main

import (
	"crypto/ecdsa"
	"testing"
	"time"
)

func (e *env) certFor(id, secret string, key *ecdsa.PrivateKey) resp {
	e.t.Helper()
	csr := makeCSR(e.t, key, "", id+"."+testDomain, "*."+id+"."+testDomain) // other order than requestCert
	return e.do("POST", "/v1/devices/"+id+"/certificate", secret, "198.51.100.1", map[string]string{"csr": csr})
}

// The answer to a successful issuance is lost; the device retries with
// the same key and a new CSR, inside the 7-day window.
func TestCertificateRedeliveredToSameKey(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	key := p256(t)
	first := e.requestCertWith(id, secret, key)
	if first.status != 200 {
		t.Fatalf("first: %d %s", first.status, first.body)
	}
	e.clock.Add(time.Hour)
	again := e.certFor(id, secret, key)
	if again.status != 200 {
		t.Fatalf("retry with the same key: %d %s", again.status, again.body)
	}
	if again.json(t)["certificate"] != first.json(t)["certificate"] {
		t.Fatal("retry got a different chain")
	}
	if n := e.issuer.callCount(); n != 1 {
		t.Fatalf("CA called %d times, want 1", n)
	}
	// Another key is still held to the 7-day rule.
	if r := e.certFor(id, secret, p256(t)); r.status != 429 {
		t.Fatalf("other key: %d %s", r.status, r.body)
	}
	// Other names for the same key are not the same request.
	csr := makeCSR(t, key, "", id+"."+testDomain)
	if r := e.do("POST", "/v1/devices/"+id+"/certificate", secret, "", map[string]string{"csr": csr}); r.status != 429 {
		t.Fatalf("other names: %d %s", r.status, r.body)
	}
	// A different CA (staging to production) never re-delivers.
	e.srv.IssuerID = "https://other.example/directory"
	if r := e.certFor(id, secret, key); r.status != 429 {
		t.Fatalf("other CA: %d %s", r.status, r.body)
	}
}

// A certificate that finished after its request gave up is handed to the
// same key on the retry instead of asking the CA again.
func TestLateCertificateRedelivered(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	key := p256(t)
	e.srv.IssueTimeout = 150 * time.Millisecond
	e.issuer.setDelay(400 * time.Millisecond)
	if r := e.requestCertWith(id, secret, key); r.status != 502 {
		t.Fatalf("timeout: %d %s", r.status, r.body)
	}
	time.Sleep(600 * time.Millisecond)
	e.issuer.setDelay(0)
	if r := e.certFor(id, secret, key); r.status != 200 {
		t.Fatalf("retry: %d %s", r.status, r.body)
	}
	if n := e.issuer.callCount(); n != 1 {
		t.Fatalf("CA called %d times, want 1", n)
	}
	// Handed out, it now counts for the 7-day rule.
	if r := e.certFor(id, secret, p256(t)); r.status != 429 {
		t.Fatalf("other key after re-delivery: %d %s", r.status, r.body)
	}
}

// A request that gives up while its job waits for an ACME slot does not
// reach the CA later.
func TestQueuedIssuanceCancelled(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	for range maxConcurrentACME {
		e.srv.acmeSem <- struct{}{}
	}
	e.srv.IssueTimeout = 150 * time.Millisecond
	if r := e.requestCert(id, secret); r.status != 502 {
		t.Fatalf("queued: %d %s", r.status, r.body)
	}
	for range maxConcurrentACME {
		<-e.srv.acmeSem
	}
	time.Sleep(300 * time.Millisecond)
	if n := e.issuer.callCount(); n != 0 {
		t.Fatalf("CA called %d times for a request that gave up", n)
	}
	e.srv.IssueTimeout = 5 * time.Second
	if r := e.requestCert(id, secret); r.status != 200 {
		t.Fatalf("after: %d %s", r.status, r.body)
	}
}

func (e *env) requestCertWith(id, secret string, key *ecdsa.PrivateKey) resp {
	e.t.Helper()
	csr := makeCSR(e.t, key, "", "*."+id+"."+testDomain, id+"."+testDomain)
	return e.do("POST", "/v1/devices/"+id+"/certificate", secret, "198.51.100.1", map[string]string{"csr": csr})
}
