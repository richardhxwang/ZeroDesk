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
// /proc/<pid>/stat, which stay readable for setgid processes). Each process
// of the tree, the op run itself included, is known by its PID and start
// time, so a PID reused while the run goes on or after it is never taken
// for the process it named. A daemon the user starts meanwhile, or one
// whose parent link was missed, is left alone.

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

// opTrack follows one op run's process tree. Every member is known by its
// PID and start time: a PID that now names another process (the member
// ended and the PID was reused, even while the run goes on) is not a
// member, and neither is anything that descends from it.
type opTrack struct {
	r    *opReaper
	root int
	tree map[int]uint64 // the op run and its descendants → start time
}

// watch begins following the op process root. It runs before root is
// waited for, while root's PID can only name that process (an exited child
// stays a zombie until then), and looks once right away.
func (r *opReaper) watch(root int) *opTrack {
	t := &opTrack{r: r, root: root, tree: map[int]uint64{}}
	if p, ok := opProcs()[root]; ok {
		t.tree[root] = p.start
		t.look()
	}
	return t
}

// follow looks again every opTrackEvery until done closes.
func (t *opTrack) follow(done <-chan struct{}) {
	if len(t.tree) == 0 {
		return // the run could not be found: nothing is counted as its own
	}
	tick := time.NewTicker(opTrackEvery)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			t.look()
		}
	}
}

// look adds the processes whose parent is a member as it runs now, and
// records the "op daemon"s among the members.
func (t *opTrack) look() {
	procs := opProcs()
	member := func(pid int) bool {
		start, ok := t.tree[pid]
		p, live := procs[pid]
		return ok && live && p.start == start
	}
	for grew := true; grew; { // children, their children, …
		grew = false
		for pid, p := range procs {
			if member(pid) || !member(p.ppid) || p.start < t.tree[p.ppid] {
				continue // a child never starts before its parent
			}
			t.tree[pid], grew = p.start, true
		}
	}
	t.r.mu.Lock()
	defer t.r.mu.Unlock()
	for pid, start := range t.tree {
		if p := procs[pid]; pid != t.root && member(pid) && p.daemon {
			if t.r.ours == nil {
				t.r.ours = map[int]uint64{}
			}
			t.r.ours[pid] = start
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
