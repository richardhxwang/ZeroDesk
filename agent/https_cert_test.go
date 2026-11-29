package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readyManager(t *testing.T) (*httpsManager, *fakeService, *time.Time) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	if !m.status().Ready || m.cert.Load() == nil {
		t.Fatalf("not ready: %+v", m.status())
	}
	return m, svc, &clock
}

// A cert.pem without its key (restored from a backup, say) is not reported
// as ready, is not served, and is replaced.
func TestCertWithoutItsKeyIsNotReadyAndIsReplaced(t *testing.T) {
	m, svc, _ := readyManager(t)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(other)
	_ = writeFileAtomic(filepath.Join(m.dir, "key.pem"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))
	m.loadCert()
	if v := loadHTTPSView(m.dir, time.Now()); v.Ready {
		t.Fatal("a certificate for another key is reported as ready")
	}
	if m.cert.Load() != nil {
		t.Fatal("served a certificate for another key")
	}
	if st := m.status(); st.State != "error" || st.Error == "" {
		t.Fatalf("status %+v", st)
	}
	certs := svc.certs
	m.step(context.Background())
	if svc.certs != certs+1 || !m.status().Ready || m.cert.Load() == nil {
		t.Fatalf("not replaced: %d requests, %+v", svc.certs-certs, m.status())
	}
	// and without key.pem at all
	_ = os.Remove(filepath.Join(m.dir, "key.pem"))
	if loadHTTPSView(m.dir, time.Now()).Ready {
		t.Fatal("ready without key.pem")
	}
}

// A certificate from a CA's staging environment is not ready (browsers do
// not trust it): one the service sends is refused with an error and a
// back-off instead of being stored and asked for again at every step, and
// it is replaced once the service issues trusted ones.
func TestStagingCertificateIsNotReady(t *testing.T) {
	m, svc, clock := readyManager(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "(STAGING) Pretend Pear X1"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: clock.Add(-time.Hour), NotAfter: clock.Add(24 * time.Hour * 3650)}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	staging, _ := x509.ParseCertificate(der)
	prod := svc.ca
	svc.ca = &fakeCA{key: key, cert: staging, life: 90 * 24 * time.Hour, now: prod.now}
	_ = os.Remove(filepath.Join(m.dir, "cert.pem"))
	m.loadCert()
	certs := svc.certs
	wait := m.step(context.Background()) // the service is still on staging
	if m.status().Ready || m.cert.Load() != nil {
		t.Fatal("a staging certificate is reported as ready")
	}
	if st := m.status(); st.State != "error" || !strings.Contains(st.Error, "test environment") || !strings.Contains(st.Error, "ZERODESK_ACME_DIRECTORY") {
		t.Fatalf("no clear error: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(m.dir, "cert.pem")); !os.IsNotExist(err) {
		t.Fatal("the refused chain was stored")
	}
	if wait < time.Minute {
		t.Fatalf("asked again after %v", wait)
	}
	m.step(context.Background()) // within the back-off: not asked again
	if svc.certs != certs+1 {
		t.Fatalf("%d certificate requests, want 1", svc.certs-certs)
	}
	t.Setenv("ZERODESK_ACME_DIRECTORY", "staging")
	*clock = clock.Add(wait)
	m.step(context.Background())
	if !loadHTTPSView(m.dir, *clock).Ready {
		t.Fatal("a test bed that expects staging certificates cannot use them")
	}
	t.Setenv("ZERODESK_ACME_DIRECTORY", "")
	svc.ca = prod // the service moved to production
	m.step(context.Background())
	if !m.status().Ready || m.cert.Load() == nil {
		t.Fatalf("staging certificate not replaced: %+v", m.status())
	}
}
