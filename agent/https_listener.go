package main

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// HTTPS and HTTP on one port: the first byte of a connection decides. A TLS
// connection starts with a handshake record (0x16); an HTTP request starts
// with a method name. So http://<ip>:8686 and https://<name>:8686 both work
// without a second port, and the extra listener (-also :80) stays plain.

const (
	tlsRecordHandshake = 0x16
	sniffTimeout       = 10 * time.Second
)

type sniffListener struct {
	net.Listener
	tls     *tls.Config // nil: plain HTTP only
	conns   chan net.Conn
	done    chan struct{}
	closeMu sync.Once

	failed  chan struct{} // closed once Accept fails for good
	failErr error         // the error it failed with, set before failed closes
}

func newSniffListener(ln net.Listener, cfg *tls.Config) *sniffListener {
	l := &sniffListener{Listener: ln, tls: cfg, conns: make(chan net.Conn), done: make(chan struct{}), failed: make(chan struct{})}
	go l.acceptLoop()
	return l
}

// Back-off after an Accept error that may pass (too many open files, a
// connection aborted before it was taken), as net/http does.
const (
	acceptBackoffMin = 5 * time.Millisecond
	acceptBackoffMax = time.Second
)

// retryableAccept: errors after which the listening socket still works.
func retryableAccept(err error) bool {
	if errors.Is(err, net.ErrClosed) {
		return false
	}
	var ne net.Error
	// Temporary (deprecated, but what net/http's Serve retries on) covers EMFILE
	return errors.As(err, &ne) && (ne.Timeout() || ne.Temporary())
}

func (l *sniffListener) acceptLoop() {
	var backoff time.Duration
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			select {
			case <-l.done:
				l.fail(net.ErrClosed)
				return
			default:
			}
			if !retryableAccept(err) {
				l.fail(err)
				return
			}
			// the loop keeps accepting: the server never sees the error,
			// so it cannot stop waiting for a connection that never comes
			backoff = min(max(backoff*2, acceptBackoffMin), acceptBackoffMax)
			t := time.NewTimer(backoff)
			select {
			case <-t.C:
			case <-l.done:
				t.Stop()
			}
			continue
		}
		backoff = 0
		// classified on its own goroutine: a client that sends nothing
		// does not hold up the others
		go l.classify(c)
	}
}

// fail ends the listener: every Accept from now on returns err.
func (l *sniffListener) fail(err error) {
	l.failErr = err
	close(l.failed)
}

func (l *sniffListener) classify(c net.Conn) {
	_ = c.SetReadDeadline(time.Now().Add(sniffTimeout))
	first := make([]byte, 1)
	if _, err := io.ReadFull(c, first); err != nil {
		c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	var out net.Conn = &prefixConn{Conn: c, prefix: first}
	if first[0] == tlsRecordHandshake && l.tls != nil {
		out = tls.Server(out, l.tls)
	}
	select {
	case l.conns <- out:
	case <-l.done:
		c.Close()
	}
}

func (l *sniffListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.failed:
		return nil, l.failErr
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *sniffListener) Close() error {
	l.closeMu.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// prefixConn gives back the byte read to classify the connection.
type prefixConn struct {
	net.Conn
	prefix []byte
}

func (c *prefixConn) Read(b []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(b, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	return c.Conn.Read(b)
}
