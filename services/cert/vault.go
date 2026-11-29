package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Vaults hold the browser's encrypted "Your devices" document.
//
// The browser derives vault_id, vault_key and auth from the account key
// with HKDF; the service sees vault_id, SHA-256(auth) and ciphertext, and
// nothing else. It cannot read a vault, and it cannot tell who owns one.

const (
	maxVaultBlob     = 64 << 10 // characters of the base64url blob
	vaultIdleRemove  = 2 * 365 * 24 * time.Hour
	vaultReadsPerIP  = 600 // per hour
	vaultWritesPerID = 120 // per hour
	maxPasskeys      = 10  // per vault
	vaultIDHexLen    = 32
	vaultAuthLen     = 16 // bytes
)

var (
	vaultsBucket   = []byte("vaults")
	passkeysBucket = []byte("passkeys")
)

type vaultRecord struct {
	AuthSHA256 string `json:"auth_sha256"` // hex SHA-256 of the 16-byte auth value
	Blob       string `json:"blob"`
	Updated    int64  `json:"updated"` // milliseconds since the epoch; also the version for optimistic concurrency
	Touched    string `json:"touched"` // last read or write, day precision (YYYY-MM-DD)
}

// passkeyRecord links one WebAuthn credential to a vault. Wrapped is the
// account key encrypted under a key only the authenticator's PRF output
// can produce.
type passkeyRecord struct {
	VaultID    string          `json:"vault_id"`
	UserHandle []byte          `json:"user_handle"`
	Credential json.RawMessage `json:"credential"` // webauthn.Credential
	Wrapped    string          `json:"wrapped"`
	Created    string          `json:"created"` // day precision
}

var errVaultMissing = errors.New("no vault")

func (s *Store) ensureVaultBuckets() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		for _, b := range [][]byte{vaultsBucket, passkeysBucket} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) getVault(id string) (vaultRecord, error) {
	var v vaultRecord
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(vaultsBucket).Get([]byte(id))
		if raw == nil {
			return errVaultMissing
		}
		return json.Unmarshal(raw, &v)
	})
	return v, err
}

// readVault reads vault id, checks it with ok and records today as its
// last access, all in one transaction, so a cleanup or a delete cannot
// fall between the check and the record: the read either comes first
// (and the vault counts as used today) or finds no vault. ok is called
// with found false when there is no vault, so a check can take the same
// time either way; the answer is then errVaultMissing whatever it says.
func (s *Store) readVault(id, day string, ok func(v vaultRecord, found bool) bool) (vaultRecord, error) {
	var v vaultRecord
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(vaultsBucket)
		raw := b.Get([]byte(id))
		if raw == nil || json.Unmarshal(raw, &v) != nil {
			ok(vaultRecord{}, false)
			return errVaultMissing
		}
		if !ok(v, true) {
			return errVaultMissing
		}
		if v.Touched == day {
			return nil
		}
		v.Touched = day
		out, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return b.Put([]byte(id), out)
	})
	if err != nil {
		return vaultRecord{}, err
	}
	return v, nil
}

// afterVaultCheck runs between checking a read's auth and recording the
// access (tests only). It runs inside the read's transaction.
var afterVaultCheck = func() {}

// errVersion reports an optimistic-concurrency conflict.
type errVersion struct{ current int64 }

func (e errVersion) Error() string { return "version conflict" }

// putVault writes blob if the stored version equals prev (0 creates).
// authHash must match an existing vault; a mismatch is errVaultMissing.
func (s *Store) putVault(id, authHash, blob string, prev, now int64, day string) (int64, error) {
	var updated int64
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(vaultsBucket)
		var v vaultRecord
		if raw := b.Get([]byte(id)); raw != nil {
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			if subtle.ConstantTimeCompare([]byte(v.AuthSHA256), []byte(authHash)) != 1 {
				return errVaultMissing
			}
			if v.Updated != prev {
				return errVersion{v.Updated}
			}
		} else {
			// Only a create (prev 0) may find no vault. Updating one that
			// is gone answers like a wrong auth, as the contract requires
			// for every method.
			if prev != 0 {
				return errVaultMissing
			}
			v.AuthSHA256 = authHash
		}
		updated = max(now, v.Updated+1)
		v.Blob, v.Updated, v.Touched = blob, updated, day
		out, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return b.Put([]byte(id), out)
	})
	return updated, err
}

// deleteVault removes the vault and every passkey tied to it, if the
// stored vault satisfies cond, checked in the same transaction. It
// returns errVaultMissing when there is no such vault or cond is false.
func (s *Store) deleteVault(id string, cond func(vaultRecord) bool) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		vb := tx.Bucket(vaultsBucket)
		raw := vb.Get([]byte(id))
		if raw == nil {
			return errVaultMissing
		}
		var v vaultRecord
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		if !cond(v) {
			return errVaultMissing
		}
		if err := vb.Delete([]byte(id)); err != nil {
			return err
		}
		pk := tx.Bucket(passkeysBucket)
		var drop [][]byte
		err := pk.ForEach(func(k, raw []byte) error {
			var p passkeyRecord
			if json.Unmarshal(raw, &p) == nil && p.VaultID == id {
				drop = append(drop, append([]byte{}, k...))
			}
			return nil
		})
		if err != nil {
			return err
		}
		for _, k := range drop {
			if err := pk.Delete(k); err != nil {
				return err
			}
		}
		return nil
	})
}

// idleVaults returns vaults not read or written since cutoff (day precision).
func (s *Store) idleVaults(cutoff string) ([]string, error) {
	var ids []string
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(vaultsBucket).ForEach(func(k, raw []byte) error {
			var v vaultRecord
			if json.Unmarshal(raw, &v) == nil && v.Touched < cutoff {
				ids = append(ids, string(k))
			}
			return nil
		})
	})
	return ids, err
}

func dayOf(t time.Time) string { return t.UTC().Format("2006-01-02") }

func validVaultID(s string) bool { return validHex(s, vaultIDHexLen) }

func validHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func validB64URL(s string, maxLen int) bool {
	if s == "" || len(s) > maxLen {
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

// vaultAuth reads "Authorization: Vault <base64url(auth)>" and returns
// the hex SHA-256 of auth, or "" when the header is missing or malformed.
func vaultAuth(r *http.Request) string {
	v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Vault ")
	if !ok {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(v))
	if err != nil || len(raw) != vaultAuthLen {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// checkVault verifies the caller's auth for id. A missing vault, a wrong
// auth and a malformed id are indistinguishable (false for all).
func (s *Server) checkVault(id, authHash string) (vaultRecord, bool) {
	v, err := vaultRecord{}, errVaultMissing
	if validVaultID(id) {
		v, err = s.Store.getVault(id)
	}
	match := s.vaultAuthMatches(v, err == nil, authHash)
	return v, err == nil && match
}

// vaultAuthMatches compares authHash with v's in constant time; without a
// vault it compares with a dummy hash, so both take the same time.
func (s *Server) vaultAuthMatches(v vaultRecord, found bool, authHash string) bool {
	want := s.dummyHash[:]
	if found {
		if h, herr := hex.DecodeString(v.AuthSHA256); herr == nil {
			want = h
		}
	}
	got, _ := hex.DecodeString(authHash)
	if len(got) != sha256.Size {
		got = make([]byte, sha256.Size)
	}
	return subtle.ConstantTimeCompare(got, want) == 1 && found && authHash != ""
}

func (s *Server) vaultNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not found")
}

type vaultPut struct {
	Blob        string `json:"blob"`
	PrevUpdated int64  `json:"prev_updated"`
}

func (s *Server) handleVault(w http.ResponseWriter, r *http.Request, id string) {
	if !s.vaultIPLimit.Allow(s.rateKey(r), s.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many requests; wait a while")
		return
	}
	auth := vaultAuth(r)
	switch r.Method {
	case http.MethodGet:
		if !validVaultID(id) {
			s.vaultAuthMatches(vaultRecord{}, false, auth)
			s.vaultNotFound(w)
			return
		}
		v, err := s.Store.readVault(id, dayOf(s.Now()), func(v vaultRecord, found bool) bool {
			ok := s.vaultAuthMatches(v, found, auth)
			if ok {
				afterVaultCheck()
			}
			return ok
		})
		if errors.Is(err, errVaultMissing) {
			s.vaultNotFound(w)
			return
		}
		if err != nil {
			s.Log.Error("vault: read", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"blob": v.Blob, "updated": v.Updated})
	case http.MethodPut:
		if !validVaultID(id) || auth == "" {
			s.vaultNotFound(w)
			return
		}
		if !s.vaultWriteLimit.Allow(id, s.Now()) {
			writeError(w, http.StatusTooManyRequests, "too many updates; wait a while")
			return
		}
		var req vaultPut
		if !decodeBody(w, r, &req) {
			return
		}
		if !validB64URL(req.Blob, maxVaultBlob) {
			writeError(w, http.StatusBadRequest, "blob must be unpadded base64url, at most 65536 characters")
			return
		}
		now := s.Now()
		updated, err := s.Store.putVault(id, auth, req.Blob, req.PrevUpdated, now.UnixMilli(), dayOf(now))
		var conflict errVersion
		switch {
		case errors.As(err, &conflict):
			writeJSON(w, http.StatusConflict, map[string]any{"error": "the vault changed; read it again", "updated": conflict.current})
		case errors.Is(err, errVaultMissing):
			s.vaultNotFound(w)
		case err != nil:
			s.Log.Error("vault: store", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		default:
			writeJSON(w, http.StatusOK, map[string]int64{"updated": updated})
		}
	case http.MethodDelete:
		if _, ok := s.checkVault(id, auth); !ok {
			s.vaultNotFound(w)
			return
		}
		err := s.Store.deleteVault(id, func(v vaultRecord) bool {
			return subtle.ConstantTimeCompare([]byte(v.AuthSHA256), []byte(auth)) == 1
		})
		if errors.Is(err, errVaultMissing) {
			s.vaultNotFound(w)
			return
		}
		if err != nil {
			s.Log.Error("vault: delete", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// afterIdleList runs between listing idle vaults and deleting them
// (tests only).
var afterIdleList = func() {}

func (s *Server) cleanupVaults(now time.Time) int {
	cutoff := dayOf(now.Add(-vaultIdleRemove))
	ids, err := s.Store.idleVaults(cutoff)
	if err != nil {
		s.Log.Warn("cleanup: vaults", "err", err)
		return 0
	}
	afterIdleList()
	n := 0
	for _, id := range ids {
		// Read or written since the list was taken: keep it.
		if s.Store.deleteVault(id, func(v vaultRecord) bool { return v.Touched < cutoff }) == nil {
			n++
		}
	}
	return n
}
