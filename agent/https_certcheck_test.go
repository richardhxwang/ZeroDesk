package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A certificate that covers the public name only (restored from a backup,
// say) is not ready, is not served and is renewed: the status, the
// listener and the renewal use the same check of every name.
func TestStatusLoadingAndRenewalShareTheNameCheck(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{public: true}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	v := m.status()
	if !v.Ready || v.Host != v.Public {
		t.Fatalf("not ready on the public name: %+v", v)
	}
	key, _, err := loadOrCreateKey(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := makeCSR(key, []string{v.Public})
	apexOnly, _, err := svc.ca.sign(csr)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(filepath.Join(m.dir, "cert.pem"), apexOnly); err != nil {
		t.Fatal(err)
	}
	m.loadCert()
	if loadHTTPSView(m.dir, clock).Ready {
		t.Fatal("a certificate without the wildcard is reported as ready")
	}
	if m.cert.Load() != nil {
		t.Fatal("the listener serves a certificate without the wildcard")
	}
	if !needCert(loadDiskCert(m.dir).leaf(), m.status().ID, m.status().Domain, clock) {
		t.Fatal("the renewal keeps it")
	}
	certs := svc.certs
	m.step(context.Background())
	if svc.certs != certs+1 || !m.status().Ready || m.cert.Load() == nil {
		t.Fatalf("not renewed: %d requests, %+v", svc.certs-certs, m.status())
	}
}
