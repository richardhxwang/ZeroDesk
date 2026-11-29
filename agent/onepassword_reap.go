package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// op starts a cache daemon ("op daemon", about 20 MB) on its first run and
// leaves it running, even with OP_CACHE=false; it is setgid, so its
// environment cannot be read to tell it apart. ZeroDesk's op runs use a
// home of their own (their daemon's socket is there, apart from any the
// user runs), and the daemons those runs started are ended a moment after
// the last one: on a CardputerZero op uses memory only while it works.
//
// A daemon counts as started by ZeroDesk only when it was seen descending
// from one of its op processes while that process ran (parent links in
// /proc/<pid>/stat, which stay readable for setgid processes), recorded with
// its start time so a reused PID is never hit. A daemon the user starts
// meanwhile, or one whose parent link was missed, is left alone.

var (
	opReapDelay  = 2 * time.Second
	opTrackEvery = 40 * time.Millisecond
	opProcs      = readOPProcs                                              // tests replace it
	opKill       = func(pid int) { _ = syscall.Kill(pid, syscall.SIGTERM) } // tests replace it
	opProcRoot   = "/proc"                                                  // tests replace it
)

// opProc is one of this user's processes as /proc shows it.
type opProc struct {
	ppid   int
	start  uint64 // clock ticks after boot (field 22 of stat)
	daemon bool   // its command line is exactly "op daemon"
}

type opReaper struct {
	mu    sync.Mutex
	ours  map[int]uint64 // daemons started by this batch's op runs → start time
	timer *time.Timer
}

// readOPProcs lists this user's processes (Linux /proc; nothing elsewhere).
func readOPProcs() map[int]opProc {
	out := map[int]opProc{}
	ents, err := os.ReadDir(opProcRoot)
	if err != nil {
		return out
	}
	uid := uint32(os.Getuid())
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join(opProcRoot, e.Name())
		fi, err := os.Stat(dir)
		if err != nil {
			continue
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || st.Uid != uid {
			continue
		}
		stat, err := os.ReadFile(filepath.Join(dir, "stat"))
		if err != nil {
			continue
		}
		p, ok := parseProcStat(string(stat))
		if !ok {
			continue
		}
		if cmd, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
			args := bytes.Split(bytes.TrimRight(cmd, "\x00"), []byte{0})
			p.daemon = len(args) == 2 && filepath.Base(string(args[0])) == "op" && string(args[1]) == "daemon"
		}
		out[pid] = p
	}
	return out
}

// parseProcStat reads the parent and start time of "pid (comm) state ppid …":
// comm may hold spaces and parentheses, so the fields count from its last ')'.
func parseProcStat(s string) (opProc, bool) {
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return opProc{}, false
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 20 { // f[0] is field 3 (state), f[19] field 22 (starttime)
		return opProc{}, false
	}
	ppid, err1 := strconv.Atoi(f[1])
	start, err2 := strconv.ParseUint(f[19], 10, 64)
	if err1 != nil || err2 != nil {
		return opProc{}, false
	}
	return opProc{ppid: ppid, start: start}, true
}

// before runs ahead of each op run (o.opMu held).
func (r *opReaper) before() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
}

// track watches the op process root until done closes, and records every
// "op daemon" that descends from it.
func (r *opReaper) track(root int, done <-chan struct{}) {
	desc := map[int]bool{root: true}
	look := func() {
		procs := opProcs()
		for grew := true; grew; { // children, their children, …
			grew = false
			for pid, p := range procs {
				if !desc[pid] && desc[p.ppid] {
					desc[pid], grew = true, true
				}
			}
		}
		r.mu.Lock()
		for pid := range desc {
			if p, ok := procs[pid]; ok && p.daemon && pid != root {
				if r.ours == nil {
					r.ours = map[int]uint64{}
				}
				r.ours[pid] = p.start
			}
		}
		r.mu.Unlock()
	}
	look()
	t := time.NewTicker(opTrackEvery)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			look()
		}
	}
}

// after runs when an op run ended (o.opMu held): the daemons the batch
// started are ended once no further run follows for opReapDelay.
func (r *opReaper) after(opMu *sync.Mutex) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.timer != nil {
		r.timer.Stop()
	}
	r.timer = time.AfterFunc(opReapDelay, func() {
		opMu.Lock() // not while another op run uses its daemon
		defer opMu.Unlock()
		r.mu.Lock()
		ours := r.ours
		r.ours, r.timer = nil, nil
		r.mu.Unlock()
		if len(ours) == 0 {
			return
		}
		procs := opProcs()
		for pid, start := range ours {
			if p, ok := procs[pid]; ok && p.daemon && p.start == start {
				opKill(pid)
			}
		}
	})
}
