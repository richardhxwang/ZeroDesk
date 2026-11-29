package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

// The relay carries one ciphertext from a signed-in browser to a new one
// (optional QR linking). The new browser makes a one-time X25519 key and
// a slot, shows both as a QR code or link, and the signed-in browser puts
// the account key, encrypted to that public key, into the slot. The
// service holds the ciphertext for at most 10 minutes and deletes it on
// first read.

const (
	relayTTL         = 10 * time.Minute
	maxRelayBlob     = 2048
	relayPostPerHour = 20
	relayPutPerHour  = 20
	relayGetPerHour  = 900 // the waiting browser polls
	maxRelaySlots    = 50000
)

type relaySlot struct {
	blob    string
	filled  bool
	expires time.Time
}

type relayStore struct {
	mu    sync.Mutex
	slots map[string]relaySlot
}

func newRelayStore() *relayStore { return &relayStore{slots: map[string]relaySlot{}} }

func (rs *relayStore) open(now time.Time) (string, bool) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", false
	}
	id := hex.EncodeToString(b)
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if len(rs.slots) >= maxRelaySlots {
		rs.sweepLocked(now)
		if len(rs.slots) >= maxRelaySlots {
			return "", false
		}
	}
	rs.slots[id] = relaySlot{expires: now.Add(relayTTL)}
	return id, true
}

// fill stores blob once; a second fill or an unknown slot fails.
func (rs *relayStore) fill(id, blob string, now time.Time) bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	s, ok := rs.slots[id]
	if !ok || s.filled || !now.Before(s.expires) {
		return false
	}
	rs.slots[id] = relaySlot{blob: blob, filled: true, expires: s.expires}
	return true
}

// take returns a filled slot's blob and deletes the slot.
func (rs *relayStore) take(id string, now time.Time) (string, bool) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	s, ok := rs.slots[id]
	if !ok || !now.Before(s.expires) {
		delete(rs.slots, id)
		return "", false
	}
	if !s.filled {
		return "", false
	}
	delete(rs.slots, id)
	return s.blob, true
}

func (rs *relayStore) sweep(now time.Time) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.sweepLocked(now)
}

func (rs *relayStore) sweepLocked(now time.Time) {
	for k, s := range rs.slots {
		if !now.Before(s.expires) {
			delete(rs.slots, k)
		}
	}
}

type relayPut struct {
	Blob string `json:"blob"`
}

func (s *Server) handleRelay(w http.ResponseWriter, r *http.Request, slot string) {
	key := s.rateKey(r)
	now := s.Now()
	switch {
	case slot == "" && r.Method == http.MethodPost:
		if !s.relayPostLimit.Allow(key, now) {
			writeError(w, http.StatusTooManyRequests, "too many requests; wait a while")
			return
		}
		id, ok := s.relay.open(now)
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "busy; try again later")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"slot": id, "expires_in": int(relayTTL / time.Second)})
	case slot != "" && r.Method == http.MethodPut:
		if !s.relayPutLimit.Allow(key, now) {
			writeError(w, http.StatusTooManyRequests, "too many requests; wait a while")
			return
		}
		var req relayPut
		if !decodeBody(w, r, &req) {
			return
		}
		if !validB64URL(req.Blob, maxRelayBlob) {
			writeError(w, http.StatusBadRequest, "blob must be unpadded base64url, at most 2048 characters")
			return
		}
		if !validHex(slot, 32) || !s.relay.fill(slot, req.Blob, now) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case slot != "" && r.Method == http.MethodGet:
		if !s.relayGetLimit.Allow(key, now) {
			writeError(w, http.StatusTooManyRequests, "too many requests; wait a while")
			return
		}
		blob, ok := "", false
		if validHex(slot, 32) {
			blob, ok = s.relay.take(slot, now)
		}
		if !ok {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"blob": blob})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
