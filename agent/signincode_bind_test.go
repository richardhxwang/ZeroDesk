package main

import (
	"context"
	"testing"
	"time"
)

// waitForCode waits until codes.json holds a screen code for b.
func waitForCode(t *testing.T, dir string, b codeBinding) liveCode {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if lc, ok := codeForBinding(dir, "screen", b, time.Now(), time.Minute); ok {
			return lc
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no code was made")
	return liveCode{}
}

// The screen shows a code for zerodesk.cc. The device then switches to
// its own issuing server: the old code (with minutes left) is not shown
// next to the new site's name, a new one is made at once for the new
// service and identity, and the old one no longer signs in.
func TestScreenCodeEndsWithTheServiceItWasMadeFor(t *testing.T) {
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	s.https = m
	m.step(context.Background())
	dir := m.dir
	k := &codeKeeper{issue: func(ctx context.Context, dir string) error {
		_, err := issueSigninCode(ctx, dir, "screen", func(string) certService { return svc })
		return err
	}}

	hv := loadHTTPSView(dir, time.Now())
	b1 := viewBinding(hv)
	if !hv.Ready || !b1.valid() || b1 != currentCodeBinding(dir) {
		t.Fatalf("binding %+v, current %+v, view %+v", b1, currentCodeBinding(dir), hv)
	}
	if got := k.current(dir, hv); got != "" {
		t.Fatalf("a code before one was made: %q", got)
	}
	first := waitForCode(t, dir, b1)
	if got := k.current(dir, hv); got != formatCode(first.Code) {
		t.Fatalf("screen shows %q, want %q", got, formatCode(first.Code))
	}

	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeServer, Server: "https://cert.home.example:8443"}, ""); err != nil {
		t.Fatal(err)
	}
	m.step(context.Background())
	hv2 := loadHTTPSView(dir, time.Now())
	b2 := viewBinding(hv2)
	if !hv2.Ready || b2.Site != "cert.home.example:8443" || b2 == b1 {
		t.Fatalf("after the switch: %+v (%+v)", b2, hv2)
	}
	if got := k.current(dir, hv2); got == formatCode(first.Code) {
		t.Fatalf("the old code is shown with %s", b2.Site)
	}
	second := waitForCode(t, dir, b2)
	if second.Code == first.Code {
		t.Fatal("no new code")
	}
	if got := k.current(dir, hv2); got != formatCode(second.Code) {
		t.Fatalf("screen shows %q, want the new code", got)
	}
	if w := codeSignin(s, first.Proof, "192.0.2.1"); w.Code != 401 {
		t.Fatalf("the code made for zerodesk.cc still signs in: %d", w.Code)
	}
	if w := codeSignin(s, second.Proof, "192.0.2.2"); w.Code != 200 {
		t.Fatalf("the new code does not sign in: %d %s", w.Code, w.Body)
	}
}

// Off ends every code made before.
func TestCodesEndWithOff(t *testing.T) {
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	s.https = m
	m.step(context.Background())
	lc, err := issueSigninCode(context.Background(), m.dir, "cli", func(string) certService { return svc })
	if err != nil {
		t.Fatal(err)
	}
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeOff}, ""); err != nil {
		t.Fatal(err)
	}
	if w := codeSignin(s, lc.Proof, "192.0.2.1"); w.Code != 401 {
		t.Fatalf("a code signs in after Off: %d", w.Code)
	}
}
