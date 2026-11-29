package main

import (
	"net/http"
	"sync"
	"time"
)

// Sign-in codes ("open zerodesk.cc and enter 7K3M-Q2PX").
//
// The device derives lookup, enc_key and proof from the code with
// PBKDF2 and posts only lookup and an AES-GCM blob. The service never
// sees the code, cannot decrypt the blob, and never learns the proof, so
// it can neither read the device URL nor sign in. Entries are anonymous:
// no device id, no address, kept in memory for 10 minutes and deleted on
// first read. Nothing about them is logged.

const (
	codeTTL          = 10 * time.Minute // default: a code typed by the user
	maxCodeTTL       = 24 * time.Hour   // claim codes made by zerodesk.cc live up to a day
	minCodeTTL       = time.Minute
	codePostsPerHour = 20
	// A tab waiting for a claimed device polls every few seconds for up
	// to 30 minutes, so reads allow one every 4 s on average. Guessing
	// online is not a concern: a lookup is 128 bits from a slow KDF.
	codeGetsPerHour = 900
	maxBlobLen      = 512    // characters of the base64url blob, stored as given
	maxLiveCodes    = 100000 // memory cap across all clients
	lookupHexLen    = 32     // hex(m[0:16])
)

type codeEntry struct {
	blob    string
	expires time.Time
}

// codeStore is an in-memory map with expiry. A restart drops every code;
// devices post a fresh one when theirs expires anyway.
type codeStore struct {
	mu      sync.Mutex
	entries map[string]codeEntry
}

func newCodeStore() *codeStore { return &codeStore{entries: map[string]codeEntry{}} }

func (c *codeStore) put(lookup, blob string, ttl time.Duration, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[lookup]; !exists && len(c.entries) >= maxLiveCodes {
		c.sweepLocked(now)
		if len(c.entries) >= maxLiveCodes {
			return false
		}
	}
	c.entries[lookup] = codeEntry{blob: blob, expires: now.Add(ttl)}
	return true
}

// take returns the blob and deletes the entry.
func (c *codeStore) take(lookup string, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[lookup]
	if !ok {
		return "", false
	}
	delete(c.entries, lookup)
	if !now.Before(e.expires) {
		return "", false
	}
	return e.blob, true
}

func (c *codeStore) sweep(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked(now)
}

func (c *codeStore) sweepLocked(now time.Time) {
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, k)
		}
	}
}

func (c *codeStore) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func validLookup(s string) bool {
	if len(s) != lookupHexLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func validBlob(s string) bool {
	if len(s) < 40 || len(s) > maxBlobLen { // 12-byte nonce + 16-byte tag at least
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// rateKey is the in-memory rate-limit key for a request. The address is
// held only inside the limiter's sliding window and is never logged.
func (s *Server) rateKey(r *http.Request) string {
	if a := s.sourceIP(r); a.IsValid() {
		return a.String()
	}
	return "unknown"
}

type codePost struct {
	Lookup string `json:"lookup"`
	Blob   string `json:"blob"`
	TTL    int    `json:"ttl,omitempty"` // seconds; default 600, at most 86400
}

func (s *Server) postCode(w http.ResponseWriter, r *http.Request) {
	if !s.codePostLimit.Allow(s.rateKey(r), s.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many codes from this address")
		return
	}
	var req codePost
	if !decodeBody(w, r, &req) {
		return
	}
	if !validLookup(req.Lookup) {
		writeError(w, http.StatusBadRequest, "lookup must be 32 lower-case hex characters")
		return
	}
	if !validBlob(req.Blob) {
		writeError(w, http.StatusBadRequest, "blob must be unpadded base64url, at most 512 characters")
		return
	}
	ttl := codeTTL
	if req.TTL != 0 {
		ttl = time.Duration(req.TTL) * time.Second
		if ttl < minCodeTTL || ttl > maxCodeTTL {
			writeError(w, http.StatusBadRequest, "ttl must be 60 to 86400 seconds")
			return
		}
	}
	if !s.codes.put(req.Lookup, req.Blob, ttl, s.Now()) {
		writeError(w, http.StatusServiceUnavailable, "too many live codes; try again later")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"expires_in": int(ttl / time.Second)})
}

func (s *Server) getCode(w http.ResponseWriter, r *http.Request, lookup string) {
	if !s.codeGetLimit.Allow(s.rateKey(r), s.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many attempts; wait a while")
		return
	}
	blob, ok := "", false
	if validLookup(lookup) {
		blob, ok = s.codes.take(lookup, s.Now())
	}
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"blob": blob})
}
