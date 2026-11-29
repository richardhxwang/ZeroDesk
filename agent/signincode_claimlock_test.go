package main

import (
	"testing"
	"time"
)

// `zerodesk -claim B` runs while a browser signs in with claim A: B is
// neither marked used nor deleted by A's sign-in, and works afterwards.
func TestClaimWrittenDuringASignInIsKept(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if err := writeClaim(dir, "7K3MQ2PX7K3MQ2PX", now); err != nil {
		t.Fatal(err)
	}
	c := &claimState{dir: dir}
	a, ok := c.derived(now)
	if !ok {
		t.Fatal("no claim")
	}
	prev := claimCompared
	t.Cleanup(func() { claimCompared = prev })
	claimCompared = func() {
		claimCompared = func() {}
		if err := writeClaim(dir, "ABCDEFGHJKMNPQRS", now); err != nil {
			t.Error(err)
		}
	}
	c.take(a.Proof, now)
	rec, ok := c.load(now)
	if !ok || rec.Code != "ABCDEFGHJKMNPQRS" || rec.Used {
		t.Fatalf("the new claim is gone or used: %+v %v", rec, ok)
	}
	if !c.take(deriveCode("ABCDEFGHJKMNPQRS").Proof, now) {
		t.Fatal("the new claim does not sign in")
	}
}

// Writing a claim waits for a sign-in that holds the claim (another
// process holds the same flock).
func TestClaimWriteWaitsForTheLock(t *testing.T) {
	dir := t.TempDir()
	unlock := lockClaim(dir)
	done := make(chan error, 1)
	go func() { done <- writeClaim(dir, "7K3MQ2PX7K3MQ2PX", time.Now()) }()
	select {
	case <-done:
		unlock()
		t.Fatal("the claim was written while the lock was held")
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
