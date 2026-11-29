package main

import (
	"context"
	"testing"
	"time"
)

// The service checks the public port when the device reports, which on a
// new device is before it has a certificate. That answer is kept as
// unknown, and the device reports again once the certificate is served.
func TestReachabilityCheckedAgainOnceTheCertificateIsServed(t *testing.T) {
	clock := time.Now()
	f, tr := false, true
	svc := &fakeService{public: true}
	// no TLS yet: the check fails; with the certificate it succeeds
	svc.probe = func(n int) *bool {
		if n == 1 {
			return &f
		}
		return &tr
	}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	if svc.puts != 2 {
		t.Fatalf("reports: %d, want one more after the certificate", svc.puts)
	}
	v := loadHTTPSView(m.dir, clock)
	if !v.Ready || v.Reachable == nil || !*v.Reachable {
		t.Fatalf("reachable %v after the certificate (ready %v)", v.Reachable, v.Ready)
	}
	// a later renewal (a certificate already served) does not report twice
	clock = clock.Add(61 * 24 * time.Hour)
	puts := svc.puts
	m.step(context.Background())
	if svc.puts != puts+1 {
		t.Fatalf("reports after the renewal: %d", svc.puts-puts)
	}
}

// Before the certificate the stored answer is unknown, not "closed".
func TestReachabilityUnknownWithoutCertificate(t *testing.T) {
	clock := time.Now()
	f := false
	svc := &fakeService{public: true, reachable: &f, certErr: &apiError{Status: 502, Msg: "CA down"}}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.step(context.Background())
	if rep := m.report(); rep.Reachable != nil {
		t.Fatalf("stored reachable=%v from a check without a certificate", *rep.Reachable)
	}
}
