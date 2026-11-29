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

type domainService interface {
	// SyncRecords makes the A/AAAA records at <id>.<domain> and below
	// exactly want (nil removes them all).
	SyncRecords(ctx context.Context, id, domain string, want []dnsRecord) error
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
// one port in its URL: it points at the device's own public addresses
// (reached at ZeroDesk's port), and at the router's forwarded address
// (wan, reached at the router's port) only when there are none. publicAt is
// the first address the apex points at.
func domainRecords(id, domain string, addrs []netip.Addr, wan netip.Addr) (names map[string]string, public, publicAt string, recs []dnsRecord) {
	names = map[string]string{}
	apex := id + "." + domain
	own := false
	for _, a := range addrs {
		if c := reportClass(a); (c == 2 || c == 3) && a != wan {
			own = true
		}
	}
	for _, a := range addrs {
		t := "A"
		if a.Is6() {
			t = "AAAA"
		}
		n := addrLabel(a) + "." + apex
		names[a.String()] = n
		recs = append(recs, dnsRecord{t, n, a.String()})
		if c := reportClass(a); (c == 2 || c == 3) && (a != wan || !own) {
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
		if err := saveJSON(filepath.Join(m.dir, "device.json"), id); err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(m.dir, "cert.pem"))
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
		names, public, publicAt, recs := domainRecords(id.ID, set.Domain, list, wan)
		rctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		err = d.SyncRecords(rctx, id.ID, set.Domain, recs)
		cancel()
		if err != nil {
			return fmt.Errorf("DNS records: %w", err)
		}
		m.rememberToken(id, token)
		rep = httpsReport{ID: id.ID, Domain: set.Domain, Names: names, Public: public, Addresses: addrs, Port: port, PublicPort: publicPort, Mapped: mapped, PublicAt: publicAt, ReportedAt: now}
		if err := saveJSON(filepath.Join(m.dir, "state.json"), rep); err != nil {
			return err
		}
		m.changed()
	}
	return m.ensureCert(now, id.ID, set.Domain, func(csr string) ([]byte, error) {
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

// rememberToken keeps token in device.json once it worked for the
// identity's zone (https_cleanup.go removes the records with it), unless
// the identity was replaced or removed meanwhile.
func (m *httpsManager) rememberToken(id httpsIdentity, token string) {
	if id.Token == token || token == "" {
		return
	}
	unlock := lockHTTPS(m.dir)
	defer unlock()
	cur, ok, err := readIdentity(m.dir)
	if err != nil || !ok || cur.ID != id.ID || cur.Domain != id.Domain {
		return
	}
	if cur.Token == token {
		return
	}
	cur.Token = token
	if err := saveJSON(filepath.Join(m.dir, "device.json"), cur); err != nil {
		log.Printf("https: cannot keep the Cloudflare token with the identity: %v", err)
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
	zoneID string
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
// one of its parents (home.example.com lives in example.com).
func (c *cloudflareDomain) zone(ctx context.Context) (string, error) {
	if c.zoneID != "" {
		return c.zoneID, nil
	}
	labels := strings.Split(c.domain, ".")
	for i := 0; i+1 < len(labels); i++ {
		var zones []struct{ ID string }
		name := strings.Join(labels[i:], ".")
		if err := c.call(ctx, http.MethodGet, "/zones?name="+url.QueryEscape(name), nil, &zones); err != nil {
			return "", err
		}
		if len(zones) > 0 {
			c.zoneID = zones[0].ID
			return c.zoneID, nil
		}
	}
	return "", fmt.Errorf("cloudflare: no zone for %s that this token can see", c.domain)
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

func (c *cloudflareDomain) SyncRecords(ctx context.Context, id, domain string, want []dnsRecord) error {
	z, err := c.zone(ctx)
	if err != nil {
		return err
	}
	apex := id + "." + domain
	var existing []cfRecord
	q := "/zones/" + z + "/dns_records?per_page=500&name.endswith=" + url.QueryEscape(apex)
	if err := c.call(ctx, http.MethodGet, q, nil, &existing); err != nil {
		return err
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
			return err
		}
	}
	for _, r := range want {
		k := key(r.Type, r.Name, r.Content)
		if have[k] {
			continue
		}
		rec := cfRecord{Type: r.Type, Name: r.Name, Content: r.Content, TTL: 60, Comment: "zerodesk"}
		if err := c.call(ctx, http.MethodPost, "/zones/"+z+"/dns_records", rec, nil); err != nil {
			return err
		}
		have[k] = true
	}
	return nil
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
