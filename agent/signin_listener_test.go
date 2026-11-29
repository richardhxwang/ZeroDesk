package main

import (
	"net"
	"strconv"
	"testing"
)

func TestSigninLinkUsesTheRealListener(t *testing.T) {
	for _, c := range []struct{ main, want string }{
		{"[::1]:9000", "http://[::1]:9000/"},
		{"127.0.0.1:9000", "http://127.0.0.1:9000/"},
		{"[fe80::1]:9000", "http://[fe80::1]:9000/"},
	} {
		if got, _ := plainLinkBase(serving{Main: c.main}, nil); got != c.want {
			t.Errorf("%s: %s, want %s", c.main, got, c.want)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Cleanup(func() { mainBound.Store(nil) })
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	setMainListener(ln.Addr())
	port := ln.Addr().(*net.TCPAddr).Port
	if mainListenPort() != port {
		t.Fatalf("main port %d, listener on %d", mainListenPort(), port)
	}
	sv := currentServing()
	if got, _ := plainLinkBase(sv, nil); got != "http://127.0.0.1:"+strconv.Itoa(port)+"/" {
		t.Fatalf("link %s", got)
	}
}
