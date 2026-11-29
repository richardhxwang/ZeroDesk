package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// testdata/token-vectors.json is shared by the page and the device
// (agent/token_vectors_test.go). Its accepted URL-alphabet samples must use
// the characters only that alphabet has, padded and unpadded, and decode to
// a Tunnel token's JSON; otherwise a page or device without URL-alphabet
// support would still pass them.
func TestURLAlphabetTokenVectorsUseItsOwnCharacters(t *testing.T) {
	b, err := os.ReadFile("testdata/token-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cloudflare []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
			Valid bool   `json:"valid"`
		} `json:"cloudflare"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	uuid := regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	padded, unpadded := 0, 0
	for _, s := range v.Cloudflare {
		if !s.Valid || !strings.HasPrefix(s.Name, "URL alphabet") || !strings.ContainsAny(s.Value, "-_") {
			continue
		}
		if !strings.Contains(s.Value, "-") || !strings.Contains(s.Value, "_") {
			t.Errorf("%q: needs both - and _", s.Name)
			continue
		}
		enc := base64.RawURLEncoding
		if strings.HasSuffix(s.Value, "=") {
			enc = base64.URLEncoding
			padded++
		} else {
			unpadded++
		}
		raw, err := enc.DecodeString(s.Value)
		if err != nil {
			t.Errorf("%q: %v", s.Name, err)
			continue
		}
		if _, err := base64.StdEncoding.DecodeString(s.Value); err == nil {
			t.Errorf("%q: also decodes as standard base64", s.Name)
		}
		var tok struct{ A, T, S string }
		if err := json.Unmarshal(raw, &tok); err != nil || tok.A == "" || tok.S == "" || !uuid.MatchString(tok.T) {
			t.Errorf("%q: not a Tunnel token's JSON: %s", s.Name, raw)
		}
	}
	if padded == 0 || unpadded == 0 {
		t.Fatalf("accepted URL-alphabet samples with - and _: %d padded, %d unpadded; both are needed", padded, unpadded)
	}
}
