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
	errs    chan error
	done    chan struct{}
	closeMu sync.Once
}

func newSniffListener(ln net.Listener, cfg *tls.Config) *sniffListener {
	l := &sniffListener{Listener: ln, tls: cfg, conns: make(chan net.Conn), errs: make(chan error, 1), done: make(chan struct{})}
	go l.acceptLoop()
	return l
}

func (l *sniffListener) acceptLoop() {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			select {
			case l.errs <- err:
			case <-l.done:
			}
			return
		}
		// classified on its own goroutine: a client that sends nothing
		// does not hold up the others
		go l.classify(c)
	}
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
	case err := <-l.errs:
		return nil, err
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
