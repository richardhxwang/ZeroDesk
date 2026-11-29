package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func sessionCookieFrom(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			return c
		}
	}
	t.Fatalf("no session cookie in %q", w.Header().Values("Set-Cookie"))
	return nil
}

// A session started over HTTPS gets a Secure cookie, so the browser never
// sends it to http://<the same name>; over plain HTTP it cannot be Secure.
func TestSessionCookieSecureOverHTTPS(t *testing.T) {
	s := newTestServer(t)
	r := httptest.NewRequest("POST", "https://192-168-1-23.abcdefghijkl.zerodesk.cc:8686/api/login", nil)
	r.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	if err := s.startSession(w, r, "token"); err != nil {
		t.Fatal(err)
	}
	if c := sessionCookieFrom(t, w); !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie over HTTPS: %+v", c)
	}
	// renewed (sliding expiry) over HTTPS: still Secure
	w = httptest.NewRecorder()
	setSessionCookie(w, r, "x")
	if !sessionCookieFrom(t, w).Secure {
		t.Fatal("renewed cookie lost Secure")
	}
	r = httptest.NewRequest("POST", "http://192.168.1.23:8686/api/login", nil)
	w = httptest.NewRecorder()
	if err := s.startSession(w, r, "token"); err != nil {
		t.Fatal(err)
	}
	if sessionCookieFrom(t, w).Secure {
		t.Fatal("Secure cookie over plain HTTP (the browser would drop it)")
	}
}
