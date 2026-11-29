package main

import (
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// A virtual copy whose window is gone without a word (another desktop removed
// its frame, or closed it while it was starting) stops once nobody watches it.
func TestVappStopsWithoutAWindow(t *testing.T) {
	old := vappUnwatchedStop
	vappUnwatchedStop = 80 * time.Millisecond
	t.Cleanup(func() { vappUnwatchedStop = old })
	run := func() (*vsession, chan struct{}) {
		cmd := exec.Command("sleep", "30")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		s := &vsession{ID: "t", Name: "sleep", cmd: cmd}
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			s.mu.Lock()
			s.exited = true
			s.mu.Unlock()
			close(done)
		}()
		t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
		return s, done
	}
	gone := func(done chan struct{}, within time.Duration) bool {
		select {
		case <-done:
			return true
		case <-time.After(within):
			return false
		}
	}

	// started, and no window ever connects
	s, done := run()
	newVappManager().addLocked(s)
	if !gone(done, 3*time.Second) {
		t.Fatal("a copy no window connected to kept running")
	}

	// watched: it runs; the window leaves: it stops
	s, done = run()
	s.unwatched()
	leave := s.watch()
	if gone(done, 300*time.Millisecond) {
		t.Fatal("a watched copy was stopped")
	}
	leave()
	if !gone(done, 3*time.Second) {
		t.Fatal("the window left and the copy kept running")
	}

	// a window reconnecting in time keeps it
	s, done = run()
	leave = s.watch()
	leave()
	leave = s.watch()
	if gone(done, 300*time.Millisecond) {
		t.Fatal("a reconnecting window lost its copy")
	}
	leave()
}

// A web app window shown by another desktop (no browser session here) closes
// once its heartbeat stops; one of a browser signed in here does not.
func TestWebAppSilentWindowCloses(t *testing.T) {
	wa := newWebApps(nil)
	now := time.Now()
	wa.sessions["silent"] = webSession{app: "a", created: now, seen: now.Add(-webAppSilentClose - time.Second)}
	wa.sessions["alive"] = webSession{app: "a", created: now, seen: now.Add(-webAppSilentClose - time.Second)}
	wa.sessions["browser"] = webSession{app: "b", created: now, owner: "sess", seen: now.Add(-time.Hour)}
	if !wa.touch("alive") {
		t.Fatal("heartbeat for an open window refused")
	}
	wa.closeSilent(time.Now())
	if _, ok := wa.sessions["silent"]; ok {
		t.Error("a silent window stayed open")
	}
	if _, ok := wa.sessions["alive"]; !ok {
		t.Error("a window with a heartbeat was closed")
	}
	if _, ok := wa.sessions["browser"]; !ok {
		t.Error("a signed-in browser's window was closed by silence")
	}
	if wa.touch("silent") {
		t.Error("heartbeat for a closed window accepted")
	}
}
