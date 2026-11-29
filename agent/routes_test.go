package main

import (
	"net/http/httptest"
	"testing"
)

// ServeMux panics on conflicting patterns when they are registered, which
// happens only at start-up: build the routes for both platforms here.
func TestRoutesRegisterOnBothPlatforms(t *testing.T) {
	saved := platform
	t.Cleanup(func() { platform = saved })
	for _, p := range []string{platformCP0, platformGeneric} {
		platform = p
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%s: registering routes panicked: %v", p, r)
				}
			}()
			s := &server{noAuth: true}
			mux := s.routes()
			// the peer proxy answers every method, and the web UI still owns GET /
			for _, c := range []struct{ method, path, want string }{
				{"GET", "/p/0123456789abcdef0123456789abcdef/", "/p/{cap}/{rest...}"},
				{"POST", "/p/0123456789abcdef0123456789abcdef/api/apps/open", "/p/{cap}/{rest...}"},
				{"GET", "/", "/"},
				{"GET", "/api/hello", "/api/hello"},
			} {
				_, pat := mux.Handler(httptest.NewRequest(c.method, c.path, nil))
				if want := c.method + " " + c.want; pat != want {
					t.Errorf("%s: %s %s is routed to %q, want %q", p, c.method, c.path, pat, want)
				}
			}
		}()
	}
}
