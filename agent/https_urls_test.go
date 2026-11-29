package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func openTestBlob(t *testing.T, key []byte, blob string) (url string, urls []string) {
	t.Helper()
	raw, err := b64url.DecodeString(blob)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, raw[:12], raw[12:], nil)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		V    int      `json:"v"`
		URL  string   `json:"url"`
		URLs []string `json:"urls"`
	}
	if json.Unmarshal(plain, &m) != nil || m.V != 1 {
		t.Fatalf("%s", plain)
	}
	return m.URL, m.URLs
}

// A device on a home network and on Tailscale puts both of its addresses
// in the claim's blob (the preferred one first), so zerodesk.cc can open it
// from another network on the same tailnet.
func TestBlobCarriesEveryHTTPSAddress(t *testing.T) {
	clock := time.Now()
	svc := &fakeService{}
	svc.ca = newFakeCA(t, func() time.Time { return clock })
	m := newTestManager(t, svc, &clock)
	m.addrs = func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("192.168.1.23"), netip.MustParseAddr("100.101.102.103")}
	}
	m.step(context.Background())
	v := loadHTTPSView(m.dir, clock)
	if !v.Ready || len(v.URLs) != 2 || v.URLs[0] != v.URL || !strings.HasPrefix(v.URLs[1], "https://100-101-102-103.") {
		t.Fatalf("urls %v (url %s)", v.URLs, v.URL)
	}
	keys := deriveCode("7K3MQ2PX7K3MQ2PX")
	blob, err := sealAddresses(keys.EncKey, v.URLs)
	if err != nil {
		t.Fatal(err)
	}
	url, urls := openTestBlob(t, keys.EncKey, blob)
	if url != v.URL || len(urls) != 2 || urls[1] != v.URLs[1] {
		t.Fatalf("blob %s %v", url, urls)
	}
	// too many to fit: the preferred address always does
	long := []string{v.URL}
	for i := 0; i < 12; i++ {
		long = append(long, v.URLs[1])
	}
	blob, err = sealAddresses(keys.EncKey, long)
	if err != nil || len(blob) > maxBlobChars {
		t.Fatalf("%v %d", err, len(blob))
	}
	if url, _ := openTestBlob(t, keys.EncKey, blob); url != v.URL {
		t.Fatal("preferred address dropped")
	}
}
