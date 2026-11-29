package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// addRequest posts body to /api/zerodesk-cc/add on host, signed in.
func addRequest(t *testing.T, s *server, host, body string) map[string]string {
	t.Helper()
	_, rec, _ := s.sessions.create(nil, "code")
	r := httptest.NewRequest("POST", "/api/zerodesk-cc/add", strings.NewReader(body))
	r.Host = host
	r.TLS = &tls.ConnectionState{}
	r = r.WithContext(withSession(r.Context(), rec))
	w := httptest.NewRecorder()
	s.handleAddToDevices(w, r)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var out map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func fragmentJSON(t *testing.T, u, prefix string) map[string]any {
	t.Helper()
	i := strings.Index(u, prefix)
	if i < 0 {
		t.Fatalf("%s has no %s", u, prefix)
	}
	raw, err := b64url.DecodeString(u[i+len(prefix):])
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func twoAddressServer(t *testing.T) (*server, httpsView) {
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.addrs = func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("192.168.1.23"), netip.MustParseAddr("100.101.102.103")}
	}
	s.https = m
	m.step(context.Background())
	v := loadHTTPSView(m.dir, clock)
	if !v.Ready || len(v.URLs) != 2 {
		t.Fatalf("not ready: %+v", v)
	}
	return s, v
}

// Signed in over Tailscale: "#add=" keeps that address first, with the
// home network's as the alternative.
func TestAddFragmentCarriesTheAddressThatWorked(t *testing.T) {
	s, v := twoAddressServer(t)
	tsURL := v.URLs[1]
	host := strings.TrimSuffix(strings.TrimPrefix(tsURL, "https://"), "/")
	out := addRequest(t, s, host, `{"state":"AAAAAAAAAAAAAAAAAAAAAA","save":true}`)
	f := fragmentJSON(t, out["url"], "#add=")
	urls, _ := f["urls"].([]any)
	if f["url"] != tsURL || len(urls) != 2 || urls[0] != tsURL || urls[1] != v.URLs[0] || f["state"] != "AAAAAAAAAAAAAAAAAAAAAA" || f["token"] == "" {
		t.Fatalf("fragment %v", f)
	}
}

// "Add to Your devices" off: a one-time receipt without the token, so the
// site can let go of the claim; nothing without a state.
func TestDeclinedSaveHandsBackOnlyTheReceipt(t *testing.T) {
	s, v := twoAddressServer(t)
	host := strings.TrimSuffix(strings.TrimPrefix(v.URLs[1], "https://"), "/")
	out := addRequest(t, s, host, `{"state":"AAAAAAAAAAAAAAAAAAAAAA","save":false}`)
	if strings.Contains(out["url"], "#add=") {
		t.Fatalf("saved although declined: %s", out["url"])
	}
	f := fragmentJSON(t, out["url"], "#done=")
	if f["v"] != float64(1) || f["id"] != v.ID || f["url"] != v.URLs[1] || f["state"] != "AAAAAAAAAAAAAAAAAAAAAA" {
		t.Fatalf("receipt %v", f)
	}
	if _, has := f["token"]; has {
		t.Fatal("the receipt carries the token")
	}
	if out := addRequest(t, s, host, `{"save":false}`); out["url"] != "" {
		t.Fatalf("a receipt without a state: %s", out["url"])
	}
	for _, want := range []string{`save:$("add").getAttribute("aria-checked")==="true"`, `if(d.url)location.assign(d.url)`} {
		if !strings.Contains(qCodeHTML, want) {
			t.Errorf("q/code page lacks %s", want)
		}
	}
}

// The authorization page names the site the device uses (here its own
// issuing server), and says what is kept unencrypted in the browser and
// where the copy is encrypted.
func TestSigninPageNamesTheSiteInUse(t *testing.T) {
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	s.https = m
	if err := m.apply(context.Background(), httpsSettings{Mode: httpsModeServer, Server: "https://cert.home.example:8443"}, ""); err != nil {
		t.Fatal(err)
	}
	m.step(context.Background())
	if err := addCode(m.dir, liveCode{Code: "7K3MQ2PX", Proof: "HlEffHsYxa0bruJSAC0XoQ", Expires: time.Now().Add(codeLifetime), Source: "cli"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	w := codeSignin(s, "HlEffHsYxa0bruJSAC0XoQ", "192.0.2.1")
	var ans struct {
		CanAdd bool   `json:"can_add"`
		Site   string `json:"site"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ans) != nil || !ans.CanAdd || ans.Site != "cert.home.example:8443" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if strings.Contains(qPageText, "zerodesk.cc") {
		t.Fatal("the page names zerodesk.cc whatever the device uses")
	}
	for lang, words := range map[string][]string{
		"en": {"unencrypted", "access token", "encrypts a copy before", "kept in this browser too"},
		"zh": {"未加密", "访问口令", "先加密", "账户密钥同样保存在本浏览器中"},
		"ja": {"暗号化せず", "アクセストークン", "暗号化してから", "これもこのブラウザに保存"},
	} {
		i := strings.Index(qPageText, lang+":{")
		j := strings.Index(qPageText[i:], `"}`)
		block := qPageText[i : i+j]
		if strings.Count(block, "{site}") < 2 {
			t.Errorf("%s: the note does not name the site: %s", lang, block)
		}
		for _, w := range words {
			if !strings.Contains(block, w) {
				t.Errorf("%s: the note lacks %q", lang, w)
			}
		}
	}
	if !strings.Contains(qCodeHTML, `t.addNote.split("{site}").join(site)`) {
		t.Fatal("the page does not put the site into the note")
	}
}
