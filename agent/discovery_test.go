package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Connecting a device with its code signs in there only to read its access
// token, and signs out again: using the code path over and over does not
// fill that device's sign-ins (its limit is maxSessions).
func TestTokenByCodeLeavesNoSessionBehind(t *testing.T) {
	dev := newHTTPSTestServer(t)
	devSrv := httptest.NewTLSServer(dev.routes())
	t.Cleanup(devSrv.Close)
	old := codeConnectTransport
	codeConnectTransport = devSrv.Client().Transport
	t.Cleanup(func() { codeConnectTransport = old })

	blobs := map[string]string{}
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := blobs[strings.TrimPrefix(r.URL.Path, "/v1/codes/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"blob": b})
	}))
	t.Cleanup(svc.Close)

	for _, code := range []string{"7K3MQ2PX", "Q2PX7K3M"} {
		keys := deriveCode(code)
		blob, err := sealBlob(keys.EncKey, devSrv.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		blobs[keys.Lookup] = blob
		now := time.Now()
		if err := addCode(dev.https.dir, liveCode{Code: code, Proof: keys.Proof, Expires: now.Add(codeLifetime), Source: "cli"}, now); err != nil {
			t.Fatal(err)
		}
		u, tok, err := tokenByCode(t.Context(), svc.URL, code)
		if err != nil || tok != "devicetoken123" || u != devSrv.URL+"/" {
			t.Fatalf("%s: %q %q %v", code, u, tok, err)
		}
		if n := len(dev.sessions.list()); n != 0 {
			t.Fatalf("after connecting with %s, %d sign-ins stay on that device", code, n)
		}
	}
}
