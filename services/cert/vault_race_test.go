package main

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// A vault read after the idle list was taken but before the delete is
// in use again and must be kept.
func TestVaultCleanupKeepsVaultUsedMeanwhile(t *testing.T) {
	e := newEnv(t)
	v := deriveVault("3333-3333-3333-3333-3333-3333")
	vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})
	e.clock.Add(800 * 24 * time.Hour)
	afterIdleList = func() { vaultReq(e, "GET", v.ID, v.Auth, nil) }
	t.Cleanup(func() { afterIdleList = func() {} })
	if n := e.srv.cleanupVaults(e.clock.Now()); n != 0 {
		t.Fatalf("removed %d vaults", n)
	}
	if r := vaultReq(e, "GET", v.ID, v.Auth, nil); r.status != 200 {
		t.Fatalf("vault read during cleanup was deleted: %d", r.status)
	}
}

// Updating a vault that does not exist answers 404 like a wrong auth,
// not 409, whatever prev_updated says.
func TestVaultPutMissingIs404(t *testing.T) {
	e := newEnv(t)
	v := deriveVault("4444-4444-4444-4444-4444-4444")
	missing := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": 12345})
	vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})
	wrong := vaultReq(e, "PUT", v.ID, deriveVault("5555-5555-5555-5555-5555-5555").Auth, map[string]any{"blob": "QUJD", "prev_updated": 12345})
	if missing.status != 404 || wrong.status != 404 || string(missing.body) != string(wrong.body) {
		t.Fatalf("missing: %d %s; wrong auth: %d %s", missing.status, missing.body, wrong.status, wrong.body)
	}
}

// Two registrations finishing together at nine passkeys leave ten.
func TestPasskeyLimitUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	v := deriveVault("6666-6666-6666-6666-6666-6666")
	vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})
	rec := passkeyRecord{VaultID: v.ID, Credential: []byte(`{}`), Wrapped: "QUJD"}
	for i := range maxPasskeys - 1 {
		if err := e.srv.Store.putPasskey(fmt.Appendf(nil, "cred-%d", i), rec); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e.srv.Store.putPasskey(fmt.Appendf(nil, "new-%d", i), rec) == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d of 2 concurrent registrations stored, want 1", ok)
	}
	creds, _ := e.srv.Store.vaultPasskeys(v.ID)
	if len(creds) != maxPasskeys {
		t.Fatalf("%d passkeys, want %d", len(creds), maxPasskeys)
	}
	// Updating a stored credential (its sign counter) still works at the limit.
	if err := e.srv.Store.putPasskey([]byte("cred-0"), rec); err != nil {
		t.Fatalf("update at the limit: %v", err)
	}
}
