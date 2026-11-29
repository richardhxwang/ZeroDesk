package main

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// Only the daemons that descend from ZeroDesk's own op runs are ended; one
// the user starts meanwhile (same user, same moment) is left running, and so
// is a PID that was reused by another process since.
func TestOPReaperEndsOnlyItsOwnDaemons(t *testing.T) {
	var mu sync.Mutex
	procs := map[int]opProc{4000: {ppid: 1, start: 10}} // the op run ZeroDesk started
	set := func(pid int, p opProc) { mu.Lock(); procs[pid] = p; mu.Unlock() }
	var killed []int
	oldProcs, oldKill, oldDelay, oldEvery := opProcs, opKill, opReapDelay, opTrackEvery
	t.Cleanup(func() { opProcs, opKill, opReapDelay, opTrackEvery = oldProcs, oldKill, oldDelay, oldEvery })
	opProcs = func() map[int]opProc {
		mu.Lock()
		defer mu.Unlock()
		out := map[int]opProc{}
		for k, v := range procs {
			out[k] = v
		}
		return out
	}
	opKill = func(pid int) { mu.Lock(); killed = append(killed, pid); mu.Unlock() }
	opReapDelay, opTrackEvery = 20*time.Millisecond, 5*time.Millisecond

	var opMu sync.Mutex
	var r opReaper
	opMu.Lock()
	r.before()
	done := make(chan struct{})
	tracked := make(chan struct{})
	go func() { r.track(4000, done); close(tracked) }()
	set(4001, opProc{ppid: 4000, start: 11})               // op forks a helper…
	set(4002, opProc{ppid: 4001, start: 12, daemon: true}) // …that starts the daemon
	set(5000, opProc{ppid: 777, start: 12, daemon: true})  // the user's own op daemon, started now
	time.Sleep(50 * time.Millisecond)
	set(4002, opProc{ppid: 1, start: 12, daemon: true}) // op exits: the daemon is reparented
	close(done)
	<-tracked
	r.after(&opMu)
	opMu.Unlock()
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	got := slices.Clone(killed)
	mu.Unlock()
	if !slices.Equal(got, []int{4002}) {
		t.Fatalf("ended %v, want only ZeroDesk's daemon 4002", got)
	}

	// a recorded PID that now belongs to another process is not signalled
	killed = nil
	opMu.Lock()
	r.before()
	done = make(chan struct{})
	tracked = make(chan struct{})
	set(4100, opProc{ppid: 1, start: 20})
	go func() { r.track(4100, done); close(tracked) }()
	set(4101, opProc{ppid: 4100, start: 21, daemon: true})
	time.Sleep(50 * time.Millisecond)
	close(done)
	<-tracked
	set(4101, opProc{ppid: 1, start: 99, daemon: true}) // ended and the PID reused
	r.after(&opMu)
	opMu.Unlock()
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(killed) != 0 {
		t.Fatalf("signalled a reused PID: %v", killed)
	}
}

// /proc/<pid>/stat: a command name with spaces and parentheses does not
// shift the fields.
func TestOPReadsProcStat(t *testing.T) {
	p, ok := parseProcStat("4321 (op (x) y) S 4000 4321 4321 0 -1 4194560 120 0 0 0 1 0 0 0 20 0 6 0 987654 1000 100")
	if !ok || p.ppid != 4000 || p.start != 987654 {
		t.Fatalf("%+v %v", p, ok)
	}
	root := t.TempDir()
	old := opProcRoot
	opProcRoot = root
	t.Cleanup(func() { opProcRoot = old })
	dir := filepath.Join(root, "4321")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "stat"), []byte("4321 (op) S 1 4321 4321 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 555 0 0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "cmdline"), []byte("/usr/bin/op\x00daemon\x00"), 0o644)
	got := readOPProcs()
	if p := got[4321]; !p.daemon || p.ppid != 1 || p.start != 555 {
		t.Fatalf("%+v", got)
	}
}
