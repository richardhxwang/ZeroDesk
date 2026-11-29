package main

import (
	"errors"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"
)

// flakyListener returns the queued errors from Accept, then connections.
type flakyListener struct {
	mu    sync.Mutex
	errs  []error
	conns chan net.Conn
}

func (f *flakyListener) Accept() (net.Conn, error) {
	f.mu.Lock()
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		f.mu.Unlock()
		return nil, err
	}
	f.mu.Unlock()
	c, ok := <-f.conns
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}

func (f *flakyListener) Close() error   { return nil }
func (f *flakyListener) Addr() net.Addr { return &net.TCPAddr{} }

func acceptWithin(l net.Listener, d time.Duration) (net.Conn, error, bool) {
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := l.Accept()
		ch <- res{c, err}
	}()
	select {
	case r := <-ch:
		return r.c, r.err, true
	case <-time.After(d):
		return nil, nil, false
	}
}

// A passing error (too many open files) does not stop the listener: the
// next connection is still accepted.
func TestSniffListenerSurvivesTemporaryAcceptErrors(t *testing.T) {
	emfile := &net.OpError{Op: "accept", Net: "tcp", Err: syscall.EMFILE}
	f := &flakyListener{errs: []error{emfile, emfile}, conns: make(chan net.Conn, 1)}
	l := newSniffListener(f, nil)
	defer l.Close()
	a, b := net.Pipe()
	defer a.Close()
	f.conns <- b
	go a.Write([]byte("G"))
	c, err, ok := acceptWithin(l, 3*time.Second)
	if !ok {
		t.Fatal("no connection after a temporary Accept error")
	}
	if err != nil {
		t.Fatalf("Accept returned %v", err)
	}
	c.Close()
}

// An error that does not pass ends the listener for good: every Accept
// reports it instead of waiting forever.
func TestSniffListenerReportsPermanentErrorsEveryTime(t *testing.T) {
	bad := errors.New("listener broken")
	f := &flakyListener{errs: []error{bad}, conns: make(chan net.Conn)}
	l := newSniffListener(f, nil)
	defer l.Close()
	for i := 0; i < 2; i++ {
		_, err, ok := acceptWithin(l, 3*time.Second)
		if !ok {
			t.Fatalf("Accept %d blocked after a permanent error", i+1)
		}
		if !errors.Is(err, bad) {
			t.Fatalf("Accept %d: %v", i+1, err)
		}
	}
}
