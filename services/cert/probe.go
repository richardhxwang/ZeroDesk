package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"time"
)

const probeTimeout = 3 * time.Second

// probeTLS dials addr once and reports whether something there speaks
// TLS. A completed handshake, or a TLS alert from the peer, both count:
// either proves a TLS server answers there. Refused, filtered or silent
// ports do not, and neither does a server that answers in plain text
// (an HTTP server replies to the ClientHello with "HTTP/1.1 400 …", which
// is not a TLS record): a browser could not open the device there.
func probeTLS(ctx context.Context, addr netip.AddrPort, serverName string) bool {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr.String())
	if err != nil {
		return false
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	tc := tls.Client(conn, &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: true, // reachability only; the device may not have its certificate yet
		MinVersion:         tls.VersionTLS12,
	})
	err = tc.HandshakeContext(ctx)
	if err == nil {
		tc.Close()
		return true
	}
	// A TLS alert from the peer reaches the client as a "remote error"
	// (crypto/tls/conn.go); a device without its certificate yet sends one.
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "remote error"
}

var addrPattern = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b|\b[0-9a-fA-F]{0,4}(?::[0-9a-fA-F]{0,4}){2,7}\b`)

// scrub removes anything that looks like an IP address from an error
// before it is logged.
func scrub(err error) string {
	if err == nil {
		return ""
	}
	return addrPattern.ReplaceAllString(err.Error(), "<addr>")
}
