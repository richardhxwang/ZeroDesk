package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// apexRequest is a browser on the public name host that arrived at the
// socket address local of this device.
func apexRequest(host, local string) *http.Request {
	r := httptest.NewRequest("PUT", "/api/https", nil)
	r.Host = host
	r.TLS = &tls.ConnectionState{}
	return r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(local), Port: 8686}))
}

// An own domain's public name points at the device's own public IPv6
// address (first) and at the router's forwarded IPv4 address. The hand-off
// after a mode change goes to the address this browser came in through,
// never blindly to the first one; when that cannot be told there is none.
func TestApexHandoffUsesTheEntryThisConnectionCameThrough(t *testing.T) {
	prev := mappedAddress
	t.Cleanup(func() { mappedAddress = prev })
	mappedAddress = func() (net.IP, int) { return net.ParseIP("203.0.113.7"), 18686 }
	s := newHTTPSTestServer(t)
	dir := s.https.dir
	if _, err := storeHTTPSSettings(dir, httpsSettings{Mode: httpsModeDomain, Domain: "home.example.com"}, "cf-token"); err != nil {
		t.Fatal(err)
	}
	s.https.useSettings(loadHTTPSSettings(dir))
	const apex = "abcdefghijkl.home.example.com"
	rep := httpsReport{ID: "abcdefghijkl", Domain: "home.example.com", Public: apex,
		Addresses: []string{"192.168.1.5", "2001:db8::5", "203.0.113.7"}, Port: 8686, PublicPort: 18686, Mapped: "203.0.113.7", PublicAt: "2001:db8::5"}
	if err := saveJSON(filepath.Join(dir, "state.json"), rep); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, local, want string
	}{
		{"forwarded by the router (IPv4)", "192.168.1.5", "203.0.113.7"},
		{"at the device's own IPv6 address", "2001:db8::5", "2001:db8::5"},
		{"through a local proxy", "127.0.0.1", ""},
	}
	for _, c := range cases {
		got := s.apexEntry(apexRequest(apex+":18686", c.local), apex)
		if (c.want == "" && got.IsValid()) || (c.want != "" && got != netip.MustParseAddr(c.want)) {
			t.Errorf("%s: %v, want %q", c.name, got, c.want)
		}
	}
	if got := s.plainTarget(apexRequest(apex+":18686", "192.168.1.5")); got != "203.0.113.7:18686" {
		t.Errorf("plain target %q", got)
	}
	// another name than the device's public one: not known
	if got := s.apexEntry(apexRequest("mnopqrstuvwx.home.example.com", "192.168.1.5"), "mnopqrstuvwx.home.example.com"); got.IsValid() {
		t.Errorf("another name: %v", got)
	}
	// two forwarded IPv4 addresses the name may point at: not known which
	rep.PublicAt = "198.51.100.9"
	if err := saveJSON(filepath.Join(dir, "state.json"), rep); err != nil {
		t.Fatal(err)
	}
	if got := s.apexEntry(apexRequest(apex, "192.168.1.5"), apex); got.IsValid() {
		t.Errorf("two candidates: %v", got)
	}
}

// B is reached by the browser on Tailscale, which A is not on; A and B
// share a home network. A uses B's home-network address from the link.
func TestConnectLinkUsesAnAddressThisDeviceReaches(t *testing.T) {
	peerSrv, _ := fakePeer(t, "peertoken")
	s := gatewayWithPeers(t)
	local := []netip.Prefix{netip.MustParsePrefix("192.168.1.5/24")}
	tailnet := "https://100-101-102-103.abcdefghijkl.zerodesk.test/"
	home := peerSrv.URL // stands for B's home-network address
	reachable := func(u string) bool {
		if u == home {
			return true // the test server is on loopback, which the rule leaves out
		}
		return peerReachable(context.Background(), u, local)
	}
	if reachable(tailnet) {
		t.Fatal("the rule lets a device off the tailnet reach a Tailscale address")
	}
	p := vaultEntry{ID: "abcdefghijkl", Name: "b", URL: tailnet, URLs: []string{tailnet, "ftp://bad", home}, Token: "peertoken"}
	res := s.linkPeer(context.Background(), p, reachable)
	if !res.Added {
		t.Fatalf("not added: %+v", res)
	}
	if list := s.peers.all(); len(list) != 1 || !strings.HasPrefix(list[0].URL, peerSrv.URL) {
		t.Fatalf("peers %+v", list)
	}
	// none it reaches: unreachable, without trying
	only := vaultEntry{ID: "abcdefghijkl", URL: tailnet, Token: "peertoken"}
	if res := s.linkPeer(context.Background(), only, reachable); res.Added || res.Reason != "unreachable" {
		t.Fatalf("tailnet only: %+v", res)
	}
	if got := peerCandidates(p); len(got) != 2 || got[0] != tailnet || got[1] != home {
		t.Fatalf("candidates %v", got)
	}
}

// The proof a sign-in used is recorded when it succeeds; the receipt in
// #done= (and #add=) is HMAC-SHA256(proof, "zerodesk/v1/signed-in\n" + id
// + "\n" + state), which the site that derived the proof can check also
// after its 10-minute window. A proof this device did not accept gets no
// receipt.
func TestLateReceiptCarriesAVerifiableSignInProof(t *testing.T) {
	signinReceipts = receiptStore{}
	t.Cleanup(func() { signinReceipts = receiptStore{} })
	s := newHTTPSTestServer(t)
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	s.https = m
	m.step(context.Background())
	v := m.status()
	if !v.Ready {
		t.Fatalf("not ready: %+v", v)
	}
	const proof = "HlEffHsYxa0bruJSAC0XoQ"
	b := viewBinding(loadHTTPSView(m.dir, time.Now()))
	if err := addCode(m.dir, liveCode{Code: "7K3MQ2PX", Proof: proof, Expires: time.Now().Add(codeLifetime), Source: "cli", codeBinding: b}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if w := codeSignin(s, proof, "192.0.2.1"); w.Code != 200 {
		t.Fatalf("sign-in %d %s", w.Code, w.Body)
	}
	_, rec, _ := s.sessions.create(nil, "code")
	state := "AAAAAAAAAAAAAAAAAAAAAA"
	ask := func(body string) map[string]any {
		r := httptest.NewRequest("POST", "/api/zerodesk-cc/add", strings.NewReader(body))
		r = r.WithContext(withSession(r.Context(), rec))
		w := httptest.NewRecorder()
		s.handleAddToDevices(w, r)
		var ans struct{ URL string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ans) != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		i := strings.Index(ans.URL, "#")
		frag := ans.URL[i+1:]
		k, val, _ := strings.Cut(frag, "=")
		raw, err := b64url.DecodeString(val)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]any{"kind": k}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	mac := hmac.New(sha256.New, []byte(proof))
	mac.Write([]byte("zerodesk/v1/signed-in\n" + v.ID + "\n" + state))
	want := b64url.EncodeToString(mac.Sum(nil))

	// eleven minutes on the q/code page: the receipt is still made
	done := ask(`{"state":"` + state + `","save":false,"proof":"` + proof + `"}`)
	if done["kind"] != "done" || done["v"] != float64(1) || done["state"] != state || done["receipt"] != want {
		t.Fatalf("#done= %v; receipt want %s", done, want)
	}
	add := ask(`{"state":"` + state + `","proof":"` + proof + `"}`)
	if add["kind"] != "add" || add["receipt"] != want || add["token"] == nil {
		t.Fatalf("#add= %v", add)
	}
	// a proof this device never accepted, and no state: no receipt
	if got := ask(`{"state":"` + state + `","save":false,"proof":"MJHFESVs_ROEHU83Mnf9UQ"}`); got["receipt"] != nil {
		t.Fatalf("receipt for a proof not accepted: %v", got)
	}
	if got := ask(`{"proof":"` + proof + `"}`); got["receipt"] != nil || got["state"] != nil {
		t.Fatalf("receipt without a state: %v", got)
	}
	// it is kept for a day
	if !signinReceipts.accepted(proof, time.Now().Add(receiptLifetime-time.Minute)) || signinReceipts.accepted(proof, time.Now().Add(receiptLifetime+time.Minute)) {
		t.Fatal("receipt lifetime")
	}
}
