package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// op starts a cache daemon ("op daemon", about 20 MB) on its first run and
// leaves it running, even with OP_CACHE=false; it is setgid, so its
// environment cannot be read to tell it apart. ZeroDesk's op runs use a
// home of their own (their daemon's socket is there, apart from any the
// user runs), and the daemons that appear while they run are ended a
// moment after the last one: on a CardputerZero op uses memory only while
// it works.

var opReapDelay = 2 * time.Second

type opReaper struct {
	mu       sync.Mutex
	baseline map[int]bool // daemons that were running before this batch of op runs
	timer    *time.Timer
}

// opDaemons lists this user's "op daemon" processes (Linux /proc; nothing
// elsewhere).
func opDaemons() map[int]bool {
	out := map[int]bool{}
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return out
	}
	uid := uint32(os.Getuid())
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		fi, err := os.Stat(dir)
		if err != nil {
			continue
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || st.Uid != uid {
			continue
		}
		cmd, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil {
			continue
		}
		args := bytes.Split(bytes.TrimRight(cmd, "\x00"), []byte{0})
		if len(args) == 2 && filepath.Base(string(args[0])) == "op" && string(args[1]) == "daemon" {
			out[pid] = true
		}
	}
	return out
}

// before runs ahead of each op run (o.opMu held).
func (r *opReaper) before() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	if r.baseline == nil {
		r.baseline = opDaemons()
	}
}

// after runs when an op run ended (o.opMu held): the daemons it started
// are ended once no further run follows for opReapDelay.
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
		base := r.baseline
		r.baseline, r.timer = nil, nil
		r.mu.Unlock()
		for pid := range opDaemons() {
			if !base[pid] {
				_ = syscall.Kill(pid, syscall.SIGTERM)
			}
		}
	})
}
