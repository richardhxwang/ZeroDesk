package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// handoffFamily builds A (signed in) → B (hand-off from A) → C (hand-off
// from B) and lets B expire and be swept while A and C are still in use,
// plus an unrelated browser O.
type handoffFamily struct {
	st                 *sessionStore
	now                *time.Time
	aTok, cTok, oTok   string
	a, b, c, o, zagent sessionRec
	zTok               string
}

func newHandoffFamily(t *testing.T, st *sessionStore) *handoffFamily {
	t.Helper()
	now := time.Now()
	st.now = func() time.Time { return now }
	f := &handoffFamily{st: st, now: &now}
	var err error
	if f.aTok, f.a, err = st.create(nil, "pair"); err != nil {
		t.Fatal(err)
	}
	if f.oTok, f.o, err = st.create(nil, "pair"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(sessionTTL / 10)
	if _, f.b, err = st.createHandoff(nil, f.a.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(sessionTTL / 10)
	if f.cTok, f.c, err = st.createHandoff(nil, f.b.ID); err != nil {
		t.Fatal(err)
	}
	if f.zTok, f.zagent, err = st.createWith(nil, "zagent", f.c.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(sessionTTL * 3 / 10)
	// A and O are used again (their expiry slides), B is not
	for _, tok := range []string{f.aTok, f.oTok} {
		if _, ok, refresh := st.lookup(tok); !ok || !refresh {
			t.Fatal("session not refreshed")
		}
	}
	now = now.Add(sessionTTL * 6 / 10) // B expired; A, O, C, Z still valid
	for _, rec := range []sessionRec{f.a, f.o, f.c, f.zagent} {
		if !st.has(rec.ID) {
			t.Fatalf("%s (%s) expired too early", rec.ID, rec.Method)
		}
	}
	if st.has(f.b.ID) {
		t.Fatal("B did not expire")
	}
	st.sweepExpired()
	if st.byIDLocked(f.b.ID) != nil {
		t.Fatal("the sweep kept the expired B")
	}
	if !st.has(f.c.ID) || !st.has(f.zagent.ID) {
		t.Fatal("C lapsed with B, which only expired")
	}
	return f
}

func (f *handoffFamily) alive(tok string) bool {
	_, ok, _ := f.st.lookup(tok)
	return ok
}

// #13: A→B→C with the middle session B expired and swept: signing A out
// still signs C (and what C handed off to) out.
func TestHandoffChainSignedOutAfterMiddleExpired(t *testing.T) {
	st, err := newSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newHandoffFamily(t, st)
	if ok, err := st.revoke(f.a.ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if f.alive(f.cTok) || f.alive(f.zTok) {
		t.Fatal("C outlived A, signed out, because B in between had expired")
	}
	if !f.alive(f.oTok) {
		t.Fatal("another browser was signed out")
	}
}

// The browser signs out at C: A, the same browser at its other origin
// (reached through the gone B), is signed out with it.
func TestHandoffChainSignOutFromLastReachesFirst(t *testing.T) {
	st, err := newSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newHandoffFamily(t, st)
	if err := st.revokeToken(f.cTok); err != nil {
		t.Fatal(err)
	}
	if f.alive(f.cTok) || f.alive(f.aTok) || f.alive(f.zTok) {
		t.Fatal("sign-out at C left the same browser signed in at A")
	}
	if !f.alive(f.oTok) {
		t.Fatal("another browser was signed out")
	}
}

// Sign Out All from A keeps A's own hand-offs, also C past the gone B.
func TestHandoffChainSignOutAllKeepsDescendants(t *testing.T) {
	st, err := newSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newHandoffFamily(t, st)
	if _, err := st.revokeAllBut(f.a.ID); err != nil {
		t.Fatal(err)
	}
	if !f.alive(f.aTok) || !f.alive(f.cTok) || !f.alive(f.zTok) {
		t.Fatal("Sign Out All from A signed out A's own hand-off C")
	}
	if f.alive(f.oTok) {
		t.Fatal("Sign Out All left another browser")
	}
}

// The lineage is on disk: after a restart A still reaches C.
func TestHandoffChainSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	st, err := newSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := newHandoffFamily(t, st)
	st2, err := newSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	st2.now = st.now
	if ok, err := st2.revoke(f.a.ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if st2.has(f.c.ID) || st2.has(f.zagent.ID) {
		t.Fatal("after a restart C outlived A, signed out")
	}
}

// sessions.json written before the lineage was kept (only parent_id):
// loading fills it in, so the chain survives B's expiry from then on.
func TestHandoffChainFromOldSessionsFile(t *testing.T) {
	for _, signOut := range []string{"A in Settings", "the browser at C"} {
		t.Run(signOut, func(t *testing.T) {
			dir := t.TempDir()
			st, err := newSessionStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			st.now = func() time.Time { return now }
			aTok, a, _ := st.create(nil, "pair")
			_, b, _ := st.createHandoff(nil, a.ID)
			cTok, c, _ := st.createHandoff(nil, b.ID)
			// rewrite the file the way 0.5.0 before this change wrote it
			var list []map[string]any
			raw, _ := os.ReadFile(st.path())
			if err := json.Unmarshal(raw, &list); err != nil {
				t.Fatal(err)
			}
			for _, m := range list {
				if m["id"] == b.ID {
					m["expires_at"] = now.Add(time.Hour) // B expires first
				}
				delete(m, "ancestors")
				delete(m, "handed_from")
			}
			raw, _ = json.Marshal(list)
			if err := os.WriteFile(st.path(), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			st2, err := newSessionStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			st2.now = st.now
			now = now.Add(2 * time.Hour)
			st2.sweepExpired()
			if st2.has(b.ID) || !st2.has(c.ID) || !st2.has(a.ID) {
				t.Fatal("B should be gone, A and C kept")
			}
			if signOut == "A in Settings" {
				if ok, err := st2.revoke(a.ID); !ok || err != nil {
					t.Fatal(ok, err)
				}
				if _, ok, _ := st2.lookup(cTok); ok {
					t.Fatal("C (old file) outlived A, signed out")
				}
			} else {
				if err := st2.revokeToken(cTok); err != nil {
					t.Fatal(err)
				}
				if _, ok, _ := st2.lookup(aTok); ok {
					t.Fatal("sign-out at C (old file) left A signed in")
				}
			}
		})
	}
}
