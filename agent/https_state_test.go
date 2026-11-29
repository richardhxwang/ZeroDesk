package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// addFragmentFrom calls POST /api/zerodesk-cc/add with body as a signed-in
// browser and decodes the #add= fragment it answers with.
func addFragmentFrom(t *testing.T, s *server, body string) (map[string]any, string) {
	t.Helper()
	_, rec, _ := s.sessions.create(nil, "code")
	r := httptest.NewRequest("POST", "/api/zerodesk-cc/add", strings.NewReader(body))
	r = r.WithContext(withSession(r.Context(), rec))
	w := httptest.NewRecorder()
	s.handleAddToDevices(w, r)
	if w.Code != 200 {
		t.Fatalf("%s: %d %s", body, w.Code, w.Body)
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	_, frag, ok := strings.Cut(out.URL, "#add=")
	if !ok || strings.Contains(out.URL, "?") {
		t.Fatalf("url %s", out.URL)
	}
	raw, err := b64url.DecodeString(frag)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s", raw)
	}
	return m, out.URL
}

// The one-time state zerodesk.cc put in the q/code fragment comes back in
// #add= unchanged. The device never makes one up, drops one that zerodesk.cc
// could not have made (wrong characters, too short or too long), and never
// writes it to the log.
func TestAddFragmentCarriesTheState(t *testing.T) {
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	s.https = m
	m.step(context.Background())
	if v := m.status(); !v.Ready || v.Entry == "" {
		t.Fatalf("not ready: %+v", v)
	}

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	const state = "Zx9_-aB3cD4eF5gH6iJ7kL"
	f, url := addFragmentFrom(t, s, `{"state":"`+state+`"}`)
	if f["state"] != state || f["v"] != float64(1) || f["token"] != s.token || f["id"] != svc.id {
		t.Fatalf("fragment %v", f)
	}
	if !strings.HasPrefix(url, m.status().Entry+"#add=") {
		t.Fatalf("url %s", url)
	}

	for _, body := range []string{
		`{}`,
		`{"state":""}`,
		`{"state":"short"}`,
		`{"state":"` + strings.Repeat("a", maxStateLen+1) + `"}`,
		`{"state":"has spaces in it, sixteen+"}`,
		`{"state":"Zx9_-aB3cD4eF5gH6iJ7k%"}`,
		`{"state":"Zx9_-aB3cD4eF5gH6iJ7kLé"}`,
	} {
		if f, _ := addFragmentFrom(t, s, body); f["state"] != nil {
			t.Errorf("%s: state %v in the fragment", body, f["state"])
		}
	}
	// the longest one allowed still passes
	long := strings.Repeat("A", maxStateLen)
	if f, _ := addFragmentFrom(t, s, `{"state":"`+long+`"}`); f["state"] != long {
		t.Fatalf("64-character state dropped: %v", f["state"])
	}
	if strings.Contains(logged.String(), state) || strings.Contains(logged.String(), long) {
		t.Fatalf("state logged: %s", logged.String())
	}

	// no body, or a body too large, is refused rather than taken as "no state"
	_, rec, _ := s.sessions.create(nil, "code")
	for _, body := range []string{"", `{"state":"` + strings.Repeat("a", 2048) + `"}`} {
		r := httptest.NewRequest("POST", "/api/zerodesk-cc/add", strings.NewReader(body))
		r = r.WithContext(withSession(r.Context(), rec))
		w := httptest.NewRecorder()
		s.handleAddToDevices(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("body of %d bytes: %d", len(body), w.Code)
		}
	}
}

// The route takes the state in a POST body; a GET (which would put it in
// the URL) is not served.
func TestAddToDevicesIsPostOnly(t *testing.T) {
	s := newHTTPSTestServer(t)
	mux := s.routes()
	for method, want := range map[string]bool{"POST": true, "GET": false} {
		r := httptest.NewRequest(method, "/api/zerodesk-cc/add", nil)
		_, pattern := mux.Handler(r)
		if got := strings.HasSuffix(pattern, " /api/zerodesk-cc/add"); got != want {
			t.Errorf("%s /api/zerodesk-cc/add served: %v (pattern %q)", method, got, pattern)
		}
	}
}

// The q/code page reads s= from its fragment and sends it, with the proof
// it signed in with (for the receipt), in the body of POST
// /api/zerodesk-cc/add; it clears the fragment before anything else.
func TestQCodePageHandsTheStateBack(t *testing.T) {
	for _, want := range []string{
		`st=h.get("s")||""`,
		`post("/api/zerodesk-cc/add",{state:st,proof:p||"",save:`,
	} {
		if !strings.Contains(qCodeHTML, want) {
			t.Errorf("q/code page lacks %s", want)
		}
	}
	read := strings.Index(qCodeHTML, `new URLSearchParams(location.hash.slice(1))`)
	clear := strings.Index(qCodeHTML, `history.replaceState(null,"",location.pathname)`)
	use := strings.Index(qCodeHTML, `st=h.get("s")`)
	if read < 0 || clear < read || use < clear {
		t.Fatal("the fragment is not read and cleared before it is used")
	}
}
