package main

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// signFor issues a certificate for the device's key with exactly names and
// the given validity, from the fake CA.
func signFor(t *testing.T, m *httpsManager, ca *fakeCA, names []string, notBefore, notAfter time.Time) []byte {
	t.Helper()
	key, _, err := loadOrCreateKey(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), DNSNames: names, NotBefore: notBefore, NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// #15: a certificate for the apex and one literal name under the wildcard
// (x.<id>.<domain>) but not the wildcard itself, and one that is not in
// force yet, are neither ready, nor served, nor kept by the renewal.
func TestCertificateNeedsTheExactNamesAndItsWholeValidity(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{public: true}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	v := m.status()
	if !v.Ready || v.Host != v.Public {
		t.Fatalf("not ready on the public name: %+v", v)
	}
	id, domain := v.ID, v.Domain
	for _, c := range []struct {
		name     string
		names    []string
		from, to time.Time
	}{
		{"literal x. name instead of the wildcard", []string{id + "." + domain, "x." + id + "." + domain}, clock.Add(-time.Hour), clock.Add(80 * 24 * time.Hour)},
		{"not in force yet", certNames(id, domain), clock.Add(time.Hour), clock.Add(80 * 24 * time.Hour)},
	} {
		if err := writeFileAtomic(filepath.Join(m.dir, "cert.pem"), signFor(t, m, svc.ca, c.names, c.from, c.to)); err != nil {
			t.Fatal(err)
		}
		m.loadCert()
		if loadHTTPSView(m.dir, clock).Ready {
			t.Errorf("%s: reported as ready", c.name)
		}
		if m.cert.Load() != nil {
			t.Errorf("%s: served", c.name)
		}
		if !needCert(loadDiskCert(m.dir).leaf(), id, domain, clock) {
			t.Errorf("%s: kept by the renewal", c.name)
		}
	}
	// a service that sends a chain not in force yet: refused, not stored
	certs := svc.certs
	svc.ca.now = func() time.Time { return clock.Add(2 * time.Hour) }
	before, _ := os.ReadFile(filepath.Join(m.dir, "cert.pem"))
	err := m.ensureCert(clock, id, domain, func(csr string) ([]byte, error) {
		b, _, err := svc.ca.sign(csr)
		return b, err
	})
	if err == nil || !strings.Contains(err.Error(), "clock") {
		t.Fatalf("a chain not in force yet was accepted: %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(m.dir, "cert.pem")); string(after) != string(before) {
		t.Fatal("a chain not in force yet was stored")
	}
	// a correct one is served again
	svc.ca.now = func() time.Time { return clock }
	m.step(context.Background())
	if svc.certs == certs || !m.status().Ready || m.cert.Load() == nil {
		t.Fatalf("not renewed: %+v", m.status())
	}
}
