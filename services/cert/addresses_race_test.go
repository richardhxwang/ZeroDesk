package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// A PUT /addresses that authenticated just before a DELETE won the device
// lock must not create records for the deleted device.
func TestAddressesAfterConcurrentDelete(t *testing.T) {
	e := newEnv(t)
	id, secret := e.register("198.51.100.1")
	apex := id + "." + testDomain
	d, err := e.srv.Store.Get(id) // what authenticate() returned
	if err != nil {
		t.Fatal(err)
	}
	if r := e.do("DELETE", "/v1/devices/"+id, secret, "", nil); r.status != 204 {
		t.Fatalf("delete: %d", r.status)
	}
	req := httptest.NewRequest("PUT", "/v1/devices/"+id+"/addresses", strings.NewReader(`{"addresses":["192.168.1.7"]}`))
	rec := httptest.NewRecorder()
	e.srv.putAddresses(rec, req, d)
	if rec.Code != 401 {
		t.Fatalf("status %d %s, want 401", rec.Code, rec.Body)
	}
	if got := e.dns.under(apex); len(got) != 0 {
		t.Fatalf("records left for a deleted device: %v", got)
	}
}

// The apex is for a device that holds a public address. A self-hosted
// service seeing a LAN or tailnet source must not call that public.
func TestApexNotForPrivateSource(t *testing.T) {
	e := newEnv(t)
	e.srv.Probe = func(context.Context, netip.AddrPort, string) bool { return true }
	for _, src := range []string{"192.168.1.5", "10.1.2.3", "172.16.0.9", "100.101.102.103", "fd00::5"} {
		id, secret := e.register("198.51.100.1")
		apex := id + "." + testDomain
		r := e.do("PUT", "/v1/devices/"+id+"/addresses", secret, src, map[string]any{"addresses": []string{src}, "port": 8686})
		if r.status != 200 {
			t.Fatalf("%s: %d %s", src, r.status, r.body)
		}
		var ar addressesResponse
		json.Unmarshal(r.body, &ar)
		if ar.Public != "" || ar.Reachable != nil {
			t.Errorf("%s: marked public: %+v", src, ar)
		}
		for _, rr := range e.dns.under(apex) {
			if strings.Fields(rr)[1] == apex {
				t.Errorf("%s: apex record %q", src, rr)
			}
		}
	}
}
