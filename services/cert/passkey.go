package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	bolt "go.etcd.io/bbolt"
)

// Passkeys are a second way to reach a vault. The browser asks the
// authenticator for a PRF output (salt "zerodesk.cc/v1/vault"), derives a
// wrapping key from it and stores only the wrapped account key here. The
// service verifies WebAuthn assertions but never sees the PRF output, so
// it cannot unwrap the key. The user entity carries no personal data:
// a random handle and the name "ZeroDesk".

const (
	passkeySessionTTL     = 5 * time.Minute
	passkeyBeginsPerHour  = 60 // per source address
	passkeyFinishPerHour  = 60
	maxWrappedLen         = 256
	maxCredentialJSONSize = 16 << 10
)

type passkeyUser struct {
	handle []byte
	creds  []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u *passkeyUser) WebAuthnName() string                       { return "ZeroDesk" }
func (u *passkeyUser) WebAuthnDisplayName() string                { return "ZeroDesk" }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

type passkeySession struct {
	data    webauthn.SessionData
	vaultID string // registration only
	user    *passkeyUser
	expires time.Time
	login   bool
}

type passkeySessions struct {
	mu sync.Mutex
	m  map[string]passkeySession
}

func (p *passkeySessions) put(s passkeySession) (string, bool) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", false
	}
	id := hex.EncodeToString(b)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.m) > 10000 {
		return "", false
	}
	p.m[id] = s
	return id, true
}

func (p *passkeySessions) take(id string, now time.Time) (passkeySession, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.m[id]
	delete(p.m, id)
	return s, ok && now.Before(s.expires)
}

func (p *passkeySessions) sweep(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, s := range p.m {
		if !now.Before(s.expires) {
			delete(p.m, k)
		}
	}
}

func newWebAuthn(rpID string, origins []string) (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPID:          rpID,
		RPDisplayName: "ZeroDesk",
		RPOrigins:     origins,
	})
}

func (s *Store) vaultPasskeys(vaultID string) ([]webauthn.Credential, error) {
	var out []webauthn.Credential
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(passkeysBucket).ForEach(func(_, raw []byte) error {
			var p passkeyRecord
			if json.Unmarshal(raw, &p) != nil || p.VaultID != vaultID {
				return nil
			}
			var c webauthn.Credential
			if json.Unmarshal(p.Credential, &c) == nil {
				out = append(out, c)
			}
			return nil
		})
	})
	return out, err
}

func (s *Store) putPasskey(id []byte, p passkeyRecord) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket(vaultsBucket).Get([]byte(p.VaultID)) == nil {
			return errVaultMissing
		}
		pk := tx.Bucket(passkeysBucket)
		if pk.Get(id) == nil {
			// A new credential: count in this transaction, so two
			// registrations finishing together cannot pass the limit.
			n := 0
			err := pk.ForEach(func(_, raw []byte) error {
				var o passkeyRecord
				if json.Unmarshal(raw, &o) == nil && o.VaultID == p.VaultID {
					n++
				}
				return nil
			})
			if err != nil {
				return err
			}
			if n >= maxPasskeys {
				return errTooManyPasskeys
			}
		}
		return pk.Put(id, raw)
	})
}

var errTooManyPasskeys = errors.New("too many passkeys")

func (s *Store) getPasskey(id []byte) (passkeyRecord, error) {
	var p passkeyRecord
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(passkeysBucket).Get(id)
		if raw == nil {
			return errNotFound
		}
		return json.Unmarshal(raw, &p)
	})
	return p, err
}

func (s *Server) passkeyRoute(w http.ResponseWriter, r *http.Request, step string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.WebAuthn == nil {
		writeError(w, http.StatusServiceUnavailable, "passkeys are not configured")
		return
	}
	limit := s.passkeyBeginLimit
	if strings.HasSuffix(step, "/finish") {
		limit = s.passkeyFinishLimit
	}
	if !limit.Allow(s.rateKey(r), s.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many attempts; wait a while")
		return
	}
	switch step {
	case "register/begin":
		s.passkeyRegisterBegin(w, r)
	case "register/finish":
		s.passkeyRegisterFinish(w, r)
	case "login/begin":
		s.passkeyLoginBegin(w, r)
	case "login/finish":
		s.passkeyLoginFinish(w, r)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

type registerBeginReq struct {
	VaultID string `json:"vault_id"`
}

func (s *Server) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	var req registerBeginReq
	if !decodeBody(w, r, &req) {
		return
	}
	if _, ok := s.checkVault(req.VaultID, vaultAuth(r)); !ok {
		s.vaultNotFound(w)
		return
	}
	existing, err := s.Store.vaultPasskeys(req.VaultID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if len(existing) >= maxPasskeys {
		writeError(w, http.StatusConflict, "this vault already has the maximum number of passkeys")
		return
	}
	handle := make([]byte, 32)
	if _, err := rand.Read(handle); err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	user := &passkeyUser{handle: handle}
	exclude := make([]protocol.CredentialDescriptor, 0, len(existing))
	for _, c := range existing {
		exclude = append(exclude, c.Descriptor())
	}
	creation, data, err := s.WebAuthn.BeginRegistration(user,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		webauthn.WithExclusions(exclude),
	)
	if err != nil {
		s.Log.Error("passkey: begin registration", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	id, ok := s.passkeySessions.put(passkeySession{data: *data, vaultID: req.VaultID, user: user, expires: s.Now().Add(passkeySessionTTL)})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "busy; try again")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": id, "options": creation.Response})
}

type registerFinishReq struct {
	Session    string          `json:"session"`
	Credential json.RawMessage `json:"credential"`
	Wrapped    string          `json:"wrapped"`
}

func (s *Server) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	var req registerFinishReq
	if !decodeBody(w, r, &req) {
		return
	}
	sess, ok := s.passkeySessions.take(req.Session, s.Now())
	if !ok || sess.login {
		writeError(w, http.StatusBadRequest, "the passkey request expired; start again")
		return
	}
	// The vault auth must still be valid when finishing.
	if _, ok := s.checkVault(sess.vaultID, vaultAuth(r)); !ok {
		s.vaultNotFound(w)
		return
	}
	if !validB64URL(req.Wrapped, maxWrappedLen) || len(req.Credential) > maxCredentialJSONSize {
		writeError(w, http.StatusBadRequest, "missing or malformed wrapped key")
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(req.Credential)
	if err != nil {
		writeError(w, http.StatusBadRequest, "the passkey response could not be read")
		return
	}
	cred, err := s.WebAuthn.CreateCredential(sess.user, sess.data, parsed)
	if err != nil {
		writeError(w, http.StatusBadRequest, "the passkey response did not verify")
		return
	}
	credJSON, err := json.Marshal(cred)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	err = s.Store.putPasskey(cred.ID, passkeyRecord{
		VaultID: sess.vaultID, UserHandle: sess.user.handle, Credential: credJSON,
		Wrapped: req.Wrapped, Created: dayOf(s.Now()),
	})
	if errors.Is(err, errVaultMissing) {
		s.vaultNotFound(w)
		return
	}
	if errors.Is(err, errTooManyPasskeys) {
		writeError(w, http.StatusConflict, "this vault already has the maximum number of passkeys")
		return
	}
	if err != nil {
		s.Log.Error("passkey: store", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": base64.RawURLEncoding.EncodeToString(cred.ID)})
}

func (s *Server) passkeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	assertion, data, err := s.WebAuthn.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		s.Log.Error("passkey: begin login", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	id, ok := s.passkeySessions.put(passkeySession{data: *data, login: true, expires: s.Now().Add(passkeySessionTTL)})
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "busy; try again")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": id, "options": assertion.Response})
}

type loginFinishReq struct {
	Session    string          `json:"session"`
	Credential json.RawMessage `json:"credential"`
}

func (s *Server) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	var req loginFinishReq
	if !decodeBody(w, r, &req) {
		return
	}
	fail := func() { writeError(w, http.StatusUnauthorized, "this passkey is not recognised") }
	sess, ok := s.passkeySessions.take(req.Session, s.Now())
	if !ok || !sess.login || len(req.Credential) > maxCredentialJSONSize {
		fail()
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(req.Credential)
	if err != nil {
		fail()
		return
	}
	var rec passkeyRecord
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		p, err := s.Store.getPasskey(rawID)
		if err != nil || !bytes.Equal(p.UserHandle, userHandle) {
			return nil, errNotFound
		}
		var c webauthn.Credential
		if err := json.Unmarshal(p.Credential, &c); err != nil {
			return nil, err
		}
		rec = p
		return &passkeyUser{handle: p.UserHandle, creds: []webauthn.Credential{c}}, nil
	}
	cred, err := s.WebAuthn.ValidateDiscoverableLogin(handler, sess.data, parsed)
	if err != nil {
		fail()
		return
	}
	// Keep the signature counter current; a clone shows up as a counter
	// that does not advance (go-webauthn flags it in cred.Authenticator).
	if raw, err := json.Marshal(cred); err == nil {
		rec.Credential = raw
		_ = s.Store.putPasskey(cred.ID, rec)
	}
	// The vault must still be there, and this sign-in counts as its use
	// today, in one transaction (as a GET does).
	if _, err := s.Store.readVault(rec.VaultID, dayOf(s.Now()), func(_ vaultRecord, found bool) bool { return found }); err != nil {
		fail()
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"vault_id": rec.VaultID, "wrapped": rec.Wrapped})
}
