package main

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// A second claim written while the service runs works, and is posted at
// once (the tab that made it is waiting).
func TestSecondClaimWorksInTheSameProcess(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	_ = writeClaim(m.dir, "7K3MQ2PX7K3MQ2PX", clock)
	m.step(context.Background())
	first, _ := m.claim.derived(clock)
	if _, ok := takeProof(m.dir, first.Proof, clock, m.claim); !ok {
		t.Fatal("first claim refused")
	}
	clock = clock.Add(time.Minute)
	if err := writeClaim(m.dir, "ABCDEFGHJKMNPQRS", clock); err != nil {
		t.Fatal(err)
	}
	posted := svc.codes
	m.step(context.Background())
	if svc.codes != posted+1 {
		t.Fatalf("second claim not posted at once: %d posts after %d", svc.codes, posted)
	}
	second, ok := m.claim.derived(clock)
	if !ok || second.Proof == first.Proof {
		t.Fatal("second claim not derived")
	}
	if kind, ok := takeProof(m.dir, second.Proof, clock, m.claim); !ok || kind != "claim" {
		t.Fatal("second claim refused in the same process")
	}
	if _, ok := takeProof(m.dir, first.Proof, clock, m.claim); ok {
		t.Fatal("first claim worked again")
	}
}

// When claim.json cannot be deleted, the used claim does not work again
// after a restart (a new claimState).
func TestUsedClaimStaysUsedWhenDeletionFails(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	_ = writeClaim(dir, "7K3MQ2PX7K3MQ2PX", now)
	removeClaimFile = func(string) error { return errors.New("read-only") }
	t.Cleanup(func() { removeClaimFile = os.Remove })
	c := &claimState{dir: dir}
	keys, _ := c.derived(now)
	if !c.take(keys.Proof, now) {
		t.Fatal("claim refused")
	}
	restarted := &claimState{dir: dir}
	if restarted.take(keys.Proof, now) {
		t.Fatal("claim worked again after a restart")
	}
	if _, ok := restarted.derived(now); ok {
		t.Fatal("used claim is still posted after a restart")
	}
}
