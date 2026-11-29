package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The issuing service's API (services/cert): register, report addresses,
// get a certificate, post sign-in codes. The same API serves ZeroDesk's
// service (https://cert.zerodesk.cc) and one the user runs themselves.

// certService is the part of the API the HTTPS manager uses; tests replace it.
type certService interface {
	Register(ctx context.Context) (id, secret string, err error)
	PutAddresses(ctx context.Context, id, secret string, addrs []string, port int) (addressReply, error)
	Certificate(ctx context.Context, id, secret, csrPEM string) (chainPEM string, notAfter time.Time, err error)
	Delete(ctx context.Context, id, secret string) error
	PostCode(ctx context.Context, lookup, blob string) error
}

type addressReply struct {
	Names     map[string]string `json:"names"`
	Public    string            `json:"public"`
	Seen      string            `json:"seen"`
	Reachable *bool             `json:"reachable,omitempty"`
}

// apiError is a refusal from the service with its status and message.
type apiError struct {
	Status     int
	Msg        string
	RetryAfter time.Duration
}

func (e *apiError) Error() string {
	if e.Msg == "" {
		return fmt.Sprintf("issuing service answered %d", e.Status)
	}
	return fmt.Sprintf("issuing service: %s (%d)", e.Msg, e.Status)
}

func apiStatus(err error) int {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Status
	}
	return 0
}

type certClient struct {
	base string // https://cert.zerodesk.cc, no trailing slash
	hc   *http.Client
}

func newCertClient(base string) *certClient {
	return &certClient{
		base: strings.TrimRight(base, "/"),
		// a certificate takes up to about 120 s (the service runs ACME)
		hc: &http.Client{Timeout: 150 * time.Second},
	}
}

func (c *certClient) do(ctx context.Context, method, path, secret string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "zerodesk/"+version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		ae := &apiError{Status: resp.StatusCode}
		var e struct {
			Error      string `json:"error"`
			RetryAfter int64  `json:"retry_after"`
		}
		if json.Unmarshal(raw, &e) == nil {
			ae.Msg = e.Error
			ae.RetryAfter = time.Duration(e.RetryAfter) * time.Second
		}
		if ae.RetryAfter == 0 {
			if s, err := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 64); err == nil {
				ae.RetryAfter = time.Duration(s) * time.Second
			}
		}
		return ae
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (c *certClient) Register(ctx context.Context) (string, string, error) {
	var out struct{ ID, Secret string }
	if err := c.do(ctx, http.MethodPost, "/v1/devices", "", map[string]any{}, &out); err != nil {
		return "", "", err
	}
	if !validHTTPSID(out.ID) || len(out.Secret) < 32 {
		return "", "", errors.New("issuing service: unexpected registration answer")
	}
	return out.ID, out.Secret, nil
}

func (c *certClient) PutAddresses(ctx context.Context, id, secret string, addrs []string, port int) (addressReply, error) {
	var out addressReply
	body := map[string]any{"addresses": addrs, "port": port}
	err := c.do(ctx, http.MethodPut, "/v1/devices/"+id+"/addresses", secret, body, &out)
	return out, err
}

func (c *certClient) Certificate(ctx context.Context, id, secret, csrPEM string) (string, time.Time, error) {
	var out struct {
		Certificate string `json:"certificate"`
		NotAfter    string `json:"not_after"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/devices/"+id+"/certificate", secret, map[string]string{"csr": csrPEM}, &out); err != nil {
		return "", time.Time{}, err
	}
	na, _ := time.Parse(time.RFC3339, out.NotAfter)
	return out.Certificate, na, nil
}

func (c *certClient) Delete(ctx context.Context, id, secret string) error {
	return c.do(ctx, http.MethodDelete, "/v1/devices/"+id, secret, nil, nil)
}

func (c *certClient) PostCode(ctx context.Context, lookup, blob string) error {
	return c.do(ctx, http.MethodPost, "/v1/codes", "", map[string]string{"lookup": lookup, "blob": blob}, nil)
}
