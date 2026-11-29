package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cloudflare/cloudflare-go/v6"
	"github.com/cloudflare/cloudflare-go/v6/dns"
	"github.com/cloudflare/cloudflare-go/v6/option"
	"github.com/cloudflare/cloudflare-go/v6/zones"
)

// Record is one DNS record as the service sees it.
type Record struct {
	ID      string `json:"id,omitempty"` // provider record id
	Type    string `json:"type"`         // "A", "AAAA", or another type when listed
	Name    string `json:"name"`         // fully qualified, lower case, no trailing dot
	Content string `json:"content"`
}

// DNSProvider is the small part of a DNS API the service needs.
type DNSProvider interface {
	// List returns every record whose name ends with apex, of any type.
	// It may include names such as "x"+apex; the caller filters by label.
	List(ctx context.Context, apex string) ([]Record, error)
	// Create adds one A or AAAA record and returns it with its id.
	Create(ctx context.Context, r Record) (Record, error)
	// Delete removes the record with the given provider id.
	Delete(ctx context.Context, id string) error
}

// recordComment marks records written by this service in the Cloudflare dashboard.
const recordComment = "zerodesk-cert"

// cloudflareDNS manages records in one Cloudflare zone.
type cloudflareDNS struct {
	client *cloudflare.Client
	zoneID string
	ttl    int
}

func newCloudflareDNS(ctx context.Context, token, zoneID, domain string, ttl int) (*cloudflareDNS, error) {
	c := cloudflare.NewClient(
		option.WithAPIToken(token),
		option.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}),
		option.WithMaxRetries(2),
	)
	if zoneID == "" {
		id, err := lookupZone(ctx, c, domain)
		if err != nil {
			return nil, err
		}
		zoneID = id
	}
	return &cloudflareDNS{client: c, zoneID: zoneID, ttl: ttl}, nil
}

// lookupZone finds the zone that holds domain, trying domain itself and
// then each parent ("dev.example.com", "example.com"). Needs Zone:Read.
func lookupZone(ctx context.Context, c *cloudflare.Client, domain string) (string, error) {
	labels := strings.Split(domain, ".")
	for i := 0; i < len(labels)-1; i++ {
		name := strings.Join(labels[i:], ".")
		page, err := c.Zones.List(ctx, zones.ZoneListParams{Name: cloudflare.F(name)})
		if err != nil {
			return "", fmt.Errorf("looking up zone %s: %w", name, err)
		}
		if len(page.Result) > 0 {
			return page.Result[0].ID, nil
		}
	}
	return "", fmt.Errorf("no Cloudflare zone found for %s (set CF_ZONE_ID or give the token Zone:Read)", domain)
}

func (c *cloudflareDNS) List(ctx context.Context, apex string) ([]Record, error) {
	iter := c.client.DNS.Records.ListAutoPaging(ctx, dns.RecordListParams{
		ZoneID:  cloudflare.F(c.zoneID),
		Name:    cloudflare.F(dns.RecordListParamsName{Endswith: cloudflare.F(apex)}),
		PerPage: cloudflare.F(100.0),
	})
	var out []Record
	for iter.Next() {
		r := iter.Current()
		name := strings.TrimSuffix(strings.ToLower(r.Name), ".")
		out = append(out, Record{ID: r.ID, Type: string(r.Type), Name: name, Content: r.Content})
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *cloudflareDNS) Create(ctx context.Context, r Record) (Record, error) {
	var typ dns.RecordNewParamsBodyType
	switch r.Type {
	case "A":
		typ = dns.RecordNewParamsBodyTypeA
	case "AAAA":
		typ = dns.RecordNewParamsBodyTypeAAAA
	default:
		return Record{}, errors.New("only A and AAAA records are created")
	}
	res, err := c.client.DNS.Records.New(ctx, dns.RecordNewParams{
		ZoneID: cloudflare.F(c.zoneID),
		Body: dns.RecordNewParamsBody{
			Name:    cloudflare.F(r.Name),
			Type:    cloudflare.F(typ),
			Content: cloudflare.F(r.Content),
			TTL:     cloudflare.F(dns.TTL(c.ttl)),
			Proxied: cloudflare.F(false),
			Comment: cloudflare.F(recordComment),
		},
	})
	if err != nil {
		return Record{}, err
	}
	r.ID = res.ID
	return r, nil
}

func (c *cloudflareDNS) Delete(ctx context.Context, id string) error {
	_, err := c.client.DNS.Records.Delete(ctx, id, dns.RecordDeleteParams{ZoneID: cloudflare.F(c.zoneID)})
	return err
}
