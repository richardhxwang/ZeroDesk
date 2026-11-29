package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base32"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/dns/cloudflare"
	"github.com/go-acme/lego/v4/registration"
)

// Own domain mode: the user's domain on Cloudflare and an API token limited
// to its zone (DNS:Edit). The device keeps <dashed-ip>.<id>.<domain> (and
// <id>.<domain> for a public address) itself and gets its certificate with
// ACME DNS-01 through lego's Cloudflare provider. No ZeroDesk service is
// involved. Other DNS providers can be added behind domainService.

type dnsRecord struct {
	Type    string // A or AAAA
	Name    string
	Content string
}

// dnsZone is a zone at the DNS provider: its ID and its name (example.com).
type dnsZone struct{ ID, Name string }

type domainService interface {
	// SyncRecords makes the A/AAAA records at <id>.<domain> and below
	// exactly want, in the zone that holds domain (looked up), and returns
	// that zone.
	SyncRecords(ctx context.Context, id, domain string, want []dnsRecord) (dnsZone, error)
	// RemoveRecords deletes the A/AAAA records at <id>.<domain> and below
	// from the zone with ID zone: an error when this token cannot use that
	// zone or it does not hold domain. With zone "" (a record from before
	// zones were kept) it uses the zone it looks up. It returns the zone it
	// used and how many records it deleted.
	RemoveRecords(ctx context.Context, zone, id, domain string) (dnsZone, int, error)
	// Issue runs ACME DNS-01 for the CSR and returns the chain, leaf first.
	Issue(ctx context.Context, csrPEM string) ([]byte, error)
}

var idEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

func newLocalHTTPSID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return idEncoding.EncodeToString(b)[:httpsIDLength]
}

// domainRecords are the names and records for addrs under id.domain: one
// per address, and the apex for the device's public addresses. The apex has
// one port in its URL. The device's own public addresses are reached at
// ZeroDesk's port (port), the router's forwarded address (wan) at the
// router's (publicPort): when the two differ, the apex points at the own
// addresses, and at wan only when there are none; when they are the same
// port, it points at all of them (an IPv4 router forwarding 8686 to 8686
// keeps the A record next to the device's own AAAA). publicAt is the first
// address the apex points at.
func domainRecords(id, domain string, addrs []netip.Addr, wan netip.Addr, port, publicPort int) (names map[string]string, public, publicAt string, recs []dnsRecord) {
	names = map[string]string{}
	apex := id + "." + domain
	own := false
	for _, a := range addrs {
		if c := reportClass(a); (c == 2 || c == 3) && a != wan {
			own = true
		}
	}
	samePort := publicPort == 0 || publicPort == port
	for _, a := range addrs {
		t := "A"
		if a.Is6() {
			t = "AAAA"
		}
		n := addrLabel(a) + "." + apex
		names[a.String()] = n
		recs = append(recs, dnsRecord{t, n, a.String()})
		if c := reportClass(a); (c == 2 || c == 3) && (a != wan || !own || samePort) {
			if public == "" {
				public, publicAt = apex, a.String()
			}
			recs = append(recs, dnsRecord{t, apex, a.String()})
		}
	}
	return names, public, publicAt, recs
}

func (m *httpsManager) stepDomain(ctx context.Context, set httpsSettings, now time.Time) error {
	token := m.readToken()
	if token == "" {
		return errors.New("no Cloudflare API token")
	}
	id, ok := m.identity()
	if !ok || id.Domain != set.Domain || id.Server != "" {
		id = httpsIdentity{ID: newLocalHTTPSID(), Domain: set.Domain}
		if err := m.whileCurrent(set, func() error {
			if err := saveJSON(filepath.Join(m.dir, "device.json"), id); err != nil {
				return err
			}
			_ = os.Remove(filepath.Join(m.dir, "cert.pem"))
			return nil
		}); err != nil {
			return err
		}
	}
	var ds domainService
	getDS := func() (domainService, error) {
		if ds == nil {
			var err error
			ds, err = m.newDomain(set.Domain, token)
			if err != nil {
				return nil, err
			}
		}
		return ds, nil
	}
	list, port, publicPort, wan := m.reportPlan()
	addrs := addrStrings(list)
	mapped := mappedString(wan, publicPort)
	rep := m.report()
	if needReport(rep, id.ID, addrs, port, publicPort, mapped, now) {
		d, err := getDS()
		if err != nil {
			return err
		}
		names, public, publicAt, recs := domainRecords(id.ID, set.Domain, list, wan, port, publicPort)
		// the records are written only while set is still the saved
		// setting, and the zone they are in is kept with the identity
		// before a change can look for it (https_round.go)
		err = m.whileCurrent(set, func() error {
			rctx, cancel := context.WithTimeout(ctx, 60*time.Second)
			defer cancel()
			zone, err := d.SyncRecords(rctx, id.ID, set.Domain, recs)
			if err != nil {
				return fmt.Errorf("DNS records: %w", err)
			}
			if id.Zone != "" && zone.ID != id.Zone {
				// the domain is now found in another zone: the records in the
				// zone they were published in are removed first, or they
				// would be left behind
				if err := m.removeFromZone(rctx, id.Domain, id.Zone, id.ID, []string{id.Token, token}); err != nil {
					return fmt.Errorf("DNS records: the records in the zone they were published in before: %w", err)
				}
			}
			m.rememberPublishedLocked(id, token, zone.ID)
			rep = httpsReport{ID: id.ID, Domain: set.Domain, Names: names, Public: public, Addresses: addrs, Port: port, PublicPort: publicPort, Mapped: mapped, PublicAt: publicAt, ReportedAt: now}
			return saveJSON(filepath.Join(m.dir, "state.json"), rep)
		})
		if err != nil {
			return err
		}
		m.changed()
	}
	return m.ensureCert(set, now, id.ID, set.Domain, func(csr string) ([]byte, error) {
		d, err := getDS()
		if err != nil {
			return nil, err
		}
		cctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		defer cancel()
		chain, err := d.Issue(cctx, csr)
		if err == nil {
			m.rememberToken(id, token)
		}
		return chain, err
	})
}

// removeFromZone deletes id's records under domain from the zone with ID
// zone, with the first of tokens that can (https_cleanup.go uses it too).
// With zone "" (a record from before zones were kept), an empty answer
// from the zone it looks up only confirms the removal when that zone is
// the domain itself: the domain may be a zone of its own that the token
// cannot see, holding the records.
func (m *httpsManager) removeFromZone(ctx context.Context, domain, zone, id string, tokens []string) error {
	var first error
	tried := map[string]bool{}
	for _, tok := range tokens {
		if tok == "" || tried[tok] {
			continue
		}
		tried[tok] = true
		ds, err := m.newDomain(domain, tok)
		if err == nil {
			var z dnsZone
			var n int
			dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			z, n, err = ds.RemoveRecords(dctx, zone, id, domain)
			cancel()
			if err == nil && zone == "" && n == 0 && !strings.EqualFold(z.Name, domain) {
				err = fmt.Errorf("no records of this device were found in the zone %s, and %s may be a zone of its own that this token cannot see", z.Name, domain)
			}
		}
		if err == nil {
			return nil
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = errors.New("no Cloudflare API token for " + domain)
	}
	return first
}

// rememberToken keeps token in device.json once it worked for the
// identity's zone (https_cleanup.go removes the records with it), unless
// the identity was replaced or removed meanwhile.
func (m *httpsManager) rememberToken(id httpsIdentity, token string) {
	if id.Token == token || token == "" {
		return
	}
	unlock := lockHTTPS(m.dir)
	defer unlock()
	m.rememberPublishedLocked(id, token, "")
}

// rememberPublishedLocked keeps token, and zone when it is not "" (the zone
// the records were written to), with the identity in device.json, unless
// the identity was replaced or removed meanwhile. Call it with state.lock
// held.
func (m *httpsManager) rememberPublishedLocked(id httpsIdentity, token, zone string) {
	cur, ok, err := readIdentity(m.dir)
	if err != nil || !ok || cur.ID != id.ID || cur.Domain != id.Domain {
		return
	}
	next := cur
	if token != "" {
		next.Token = token
	}
	if zone != "" {
		next.Zone = zone
	}
	if next == cur {
		return
	}
	if err := saveJSON(filepath.Join(m.dir, "device.json"), next); err != nil {
		log.Printf("https: cannot keep the Cloudflare token and zone with the identity: %v", err)
	}
}

// ---- Cloudflare ----

const cloudflareAPI = "https://api.cloudflare.com/client/v4"

type cloudflareDomain struct {
	token  string
	domain string
	dir    string
	hc     *http.Client
	api    string
	// the zone found for domain (zone), kept for this value's calls
	zoneID, zoneName string
}

func newCloudflareDomain(domain, token string) (domainService, error) {
	if token == "" {
		return nil, errors.New("no Cloudflare API token")
	}
	return &cloudflareDomain{token: token, domain: domain, dir: httpsDir(), hc: &http.Client{Timeout: 30 * time.Second}, api: cloudflareAPI}, nil
}

func (c *cloudflareDomain) call(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var env struct {
		Success bool                       `json:"success"`
		Errors  []struct{ Message string } `json:"errors"`
		Result  json.RawMessage            `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("cloudflare: answer %d", resp.StatusCode)
	}
	if !env.Success {
		msg := fmt.Sprintf("answer %d", resp.StatusCode)
		if len(env.Errors) > 0 {
			msg = env.Errors[0].Message
		}
		return fmt.Errorf("cloudflare: %s", msg)
	}
	if out != nil {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

// zone finds the Cloudflare zone holding the domain: the domain itself or
// one of its parents (home.example.com lives in example.com), the most
// specific one this token can see.
func (c *cloudflareDomain) zone(ctx context.Context) (dnsZone, error) {
	if c.zoneID != "" {
		return dnsZone{c.zoneID, c.zoneName}, nil
	}
	labels := strings.Split(c.domain, ".")
	for i := 0; i+1 < len(labels); i++ {
		var zones []struct{ ID, Name string }
		name := strings.Join(labels[i:], ".")
		if err := c.call(ctx, http.MethodGet, "/zones?name="+url.QueryEscape(name), nil, &zones); err != nil {
			return dnsZone{}, err
		}
		if len(zones) > 0 && zones[0].ID != "" {
			c.zoneID, c.zoneName = zones[0].ID, name
			return dnsZone{c.zoneID, c.zoneName}, nil
		}
	}
	return dnsZone{}, fmt.Errorf("cloudflare: no zone for %s that this token can see", c.domain)
}

// zoneByID is the zone with ID id, when this token can use it and it holds
// the domain.
func (c *cloudflareDomain) zoneByID(ctx context.Context, id string) (dnsZone, error) {
	if !validZoneID(id) {
		return dnsZone{}, fmt.Errorf("cloudflare: %q is no zone ID", id)
	}
	var z struct{ ID, Name string }
	if err := c.call(ctx, http.MethodGet, "/zones/"+id, nil, &z); err != nil {
		return dnsZone{}, fmt.Errorf("the zone this device's records were published in cannot be used with this token (%w)", err)
	}
	name := strings.TrimSuffix(strings.ToLower(z.Name), ".")
	if z.ID != id || name == "" || (c.domain != name && !strings.HasSuffix(c.domain, "."+name)) {
		return dnsZone{}, fmt.Errorf("cloudflare: the zone %s does not hold %s", z.Name, c.domain)
	}
	return dnsZone{id, name}, nil
}

// validZoneID: what Cloudflare's zone IDs look like (32 hex digits), so it
// can go into a URL path as it is.
func validZoneID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if c := id[i]; !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') && !(c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

type cfRecord struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl,omitempty"`
	Proxied bool   `json:"proxied"`
	Comment string `json:"comment,omitempty"`
}

func (c *cloudflareDomain) SyncRecords(ctx context.Context, id, domain string, want []dnsRecord) (dnsZone, error) {
	z, err := c.zone(ctx)
	if err != nil {
		return dnsZone{}, err
	}
	_, err = c.syncIn(ctx, z.ID, id, domain, want)
	return z, err
}

func (c *cloudflareDomain) RemoveRecords(ctx context.Context, zone, id, domain string) (dnsZone, int, error) {
	var z dnsZone
	var err error
	if zone == "" {
		z, err = c.zone(ctx)
	} else {
		z, err = c.zoneByID(ctx, zone)
	}
	if err != nil {
		return dnsZone{}, 0, err
	}
	n, err := c.syncIn(ctx, z.ID, id, domain, nil)
	return z, n, err
}

// syncIn makes the A/AAAA records at <id>.<domain> and below in zone z
// exactly want; it returns how many it deleted.
func (c *cloudflareDomain) syncIn(ctx context.Context, z, id, domain string, want []dnsRecord) (int, error) {
	deleted := 0
	apex := id + "." + domain
	var existing []cfRecord
	q := "/zones/" + z + "/dns_records?per_page=500&name.endswith=" + url.QueryEscape(apex)
	if err := c.call(ctx, http.MethodGet, q, nil, &existing); err != nil {
		return 0, err
	}
	key := func(t, n, v string) string { return t + " " + strings.ToLower(n) + " " + v }
	wanted := map[string]bool{}
	for _, r := range want {
		wanted[key(r.Type, r.Name, r.Content)] = true
	}
	have := map[string]bool{}
	for _, r := range existing {
		name := strings.ToLower(r.Name)
		if (r.Type != "A" && r.Type != "AAAA") || (name != apex && !strings.HasSuffix(name, "."+apex)) {
			continue
		}
		k := key(r.Type, r.Name, r.Content)
		if wanted[k] && !have[k] {
			have[k] = true
			continue
		}
		if err := c.call(ctx, http.MethodDelete, "/zones/"+z+"/dns_records/"+r.ID, nil, nil); err != nil {
			return deleted, err
		}
		deleted++
	}
	for _, r := range want {
		k := key(r.Type, r.Name, r.Content)
		if have[k] {
			continue
		}
		rec := cfRecord{Type: r.Type, Name: r.Name, Content: r.Content, TTL: 60, Comment: "zerodesk"}
		if err := c.call(ctx, http.MethodPost, "/zones/"+z+"/dns_records", rec, nil); err != nil {
			return deleted, err
		}
		have[k] = true
	}
	return deleted, nil
}

// ---- ACME through lego ----

type acmeAccount struct {
	email string
	reg   *registration.Resource
	key   crypto.PrivateKey
}

func (u *acmeAccount) GetEmail() string                        { return u.email }
func (u *acmeAccount) GetRegistration() *registration.Resource { return u.reg }
func (u *acmeAccount) GetPrivateKey() crypto.PrivateKey        { return u.key }

func acmeDirectory() string {
	switch v := os.Getenv("ZERODESK_ACME_DIRECTORY"); v {
	case "":
		return lego.LEDirectoryProduction
	case "staging":
		return lego.LEDirectoryStaging
	default:
		return v
	}
}

type accountFileV1 struct {
	Directory    string                 `json:"directory"`
	KeyPEM       string                 `json:"key_pem"`
	Registration *registration.Resource `json:"registration"`
}

func (c *cloudflareDomain) Issue(ctx context.Context, csrPEM string) ([]byte, error) {
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		return nil, errors.New("bad CSR")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	dir := acmeDirectory()
	path := filepath.Join(c.dir, "acme-account.json")
	acct := &acmeAccount{}
	var f accountFileV1
	if readJSON(path, &f) && f.Directory == dir {
		if b, _ := pem.Decode([]byte(f.KeyPEM)); b != nil {
			if k, err := x509.ParseECPrivateKey(b.Bytes); err == nil {
				acct.key, acct.reg = k, f.Registration
			}
		}
	}
	if acct.key == nil {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		acct.key = k
	}
	lc := lego.NewConfig(acct)
	lc.CADirURL = dir
	lc.UserAgent = "zerodesk/" + version
	client, err := lego.NewClient(lc)
	if err != nil {
		return nil, fmt.Errorf("acme: %w", err)
	}
	pc := cloudflare.NewDefaultConfig()
	pc.AuthToken, pc.ZoneToken = c.token, c.token
	pc.TTL = 120
	pc.PollingInterval = 2 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		pc.PropagationTimeout = time.Until(dl) - 30*time.Second
	}
	provider, err := cloudflare.NewDNSProviderConfig(pc)
	if err != nil {
		return nil, err
	}
	if err := client.Challenge.SetDNS01Provider(provider); err != nil {
		return nil, err
	}
	if acct.reg == nil {
		// Let's Encrypt's subscriber agreement, accepted for this device's
		// own account when the owner chose their own domain
		reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
		if err != nil {
			return nil, fmt.Errorf("acme registration: %w", err)
		}
		acct.reg = reg
		der, _ := x509.MarshalECPrivateKey(acct.key.(*ecdsa.PrivateKey))
		_ = saveJSON(path, accountFileV1{Directory: dir, KeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})), Registration: reg})
	}
	type result struct {
		b   []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := client.Certificate.ObtainForCSR(certificate.ObtainForCSRRequest{CSR: csr, Bundle: true})
		if err != nil {
			done <- result{nil, err}
			return
		}
		done <- result{res.Certificate, nil}
	}()
	select {
	case r := <-done:
		return r.b, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
