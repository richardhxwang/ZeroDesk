package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// ---- Identity derivations, as the zerodesk.cc page does them ----

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// crockfordEncode writes bytes as Crockford base32, 5 bits per
// character, most significant bit first (15 bytes give 24 characters).
func crockfordEncode(b []byte) string {
	var out strings.Builder
	var acc, bits uint
	for _, x := range b {
		acc = acc<<8 | uint(x)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out.WriteByte(crockford[(acc>>bits)&31])
		}
	}
	if bits > 0 {
		out.WriteByte(crockford[(acc<<(5-bits))&31])
	}
	return out.String()
}

func hkdf64(ikm []byte, info string, n int) []byte {
	out, err := hkdf.Key(sha256.New, ikm, nil, info, n)
	if err != nil {
		panic(err)
	}
	return out
}

type vaultKeys struct {
	ID   string
	Key  []byte
	Auth []byte
}

func deriveVault(accountKey string) vaultKeys {
	m := hkdf64([]byte(normalizeCode(accountKey)), "zerodesk.cc/v1/vault", 64)
	return vaultKeys{ID: hex.EncodeToString(m[0:16]), Key: m[16:48], Auth: m[48:64]}
}

func gcmSeal(key, nonce, plain, aad []byte) []byte {
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return gcm.Seal(append([]byte{}, nonce...), nonce, plain, aad)
}

func gcmOpen(key, sealed, aad []byte) ([]byte, error) {
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return gcm.Open(nil, sealed[:12], sealed[12:], aad)
}

var b64 = base64.RawURLEncoding

type vaultVectorFile struct {
	Comment string `json:"comment"`
	Account struct {
		RandomBytes string   `json:"random_bytes"` // hex, 15 bytes
		Key         string   `json:"key"`          // 24 Crockford characters
		Display     string   `json:"display"`      // grouped by 4
		Inputs      []string `json:"inputs"`       // forms that normalise to key
		VaultID     string   `json:"vault_id"`
		VaultKey    string   `json:"vault_key"` // hex
		Auth        string   `json:"auth"`      // base64url
	} `json:"account"`
	Vault struct {
		Nonce     string `json:"nonce"`
		Plaintext string `json:"plaintext"`
		Blob      string `json:"blob"`
	} `json:"vault"`
	Wrap struct {
		PRFOutput string `json:"prf_output"` // hex, 32 bytes
		WrapKey   string `json:"wrap_key"`   // hex
		Nonce     string `json:"nonce"`
		Wrapped   string `json:"wrapped"`
	} `json:"wrap"`
	Link struct {
		Slot            string `json:"slot"`
		ReceiverPrivate string `json:"receiver_private"` // hex X25519
		ReceiverPublic  string `json:"receiver_public"`  // base64url, goes in the link
		SenderPrivate   string `json:"sender_private"`   // hex X25519 (ephemeral)
		SharedKey       string `json:"shared_key"`       // hex, after HKDF
		Nonce           string `json:"nonce"`
		Blob            string `json:"blob"`
	} `json:"link"`
}

const vaultVectorPath = "testdata/vault-vectors.json"

func buildVaultVectors() vaultVectorFile {
	var f vaultVectorFile
	f.Comment = "zerodesk.cc identity: account key (120 random bits, Crockford base32, normalised like codes); " +
		"m = HKDF-SHA256(ikm=UTF-8 key, salt=empty, info=\"zerodesk.cc/v1/vault\", 64): vault_id=hex(m[0:16]), vault_key=m[16:48], auth=m[48:64] (sent base64url as 'Authorization: Vault <auth>'). " +
		"vault blob = base64url(nonce12 || AES-256-GCM(vault_key, nonce, JSON, aad=UTF-8 vault_id)). " +
		"passkey: PRF salt = UTF-8 \"zerodesk.cc/v1/vault\"; wrap_key = HKDF-SHA256(prf, salt=empty, info=\"zerodesk.cc/v1/wrap\", 32); wrapped = base64url(nonce12 || AES-GCM(wrap_key, nonce, UTF-8 key)). " +
		"link: receiver X25519 key in the link; shared = HKDF-SHA256(X25519(sender, receiver), salt=empty, info=\"zerodesk.cc/v1/link\", 32); blob = base64url(sender_pub32 || nonce12 || AES-GCM(shared, nonce, UTF-8 key, aad=UTF-8 slot)). All base64url without padding."
	raw, _ := hex.DecodeString("0123456789abcdeffedcba98765432")
	key := crockfordEncode(raw)
	var groups []string
	for i := 0; i < len(key); i += 4 {
		groups = append(groups, key[i:i+4])
	}
	display := strings.Join(groups, "-")
	f.Account.RandomBytes = hex.EncodeToString(raw)
	f.Account.Key = key
	f.Account.Display = display
	f.Account.Inputs = []string{display, strings.ToLower(display), strings.ReplaceAll(display, "-", " ")}
	v := deriveVault(key)
	f.Account.VaultID, f.Account.VaultKey, f.Account.Auth = v.ID, hex.EncodeToString(v.Key), b64.EncodeToString(v.Auth)

	nonce := []byte("vaultnonce12")
	plain := `{"v":1,"devices":[{"id":"abcdefghijkl","name":"office","url":"https://192-168-1-23.abcdefghijkl.zerodesk.cc:8686/","token":"example-token","public":false}]}`
	f.Vault.Nonce, f.Vault.Plaintext = hex.EncodeToString(nonce), plain
	f.Vault.Blob = b64.EncodeToString(gcmSeal(v.Key, nonce, []byte(plain), []byte(v.ID)))

	prf := bytes.Repeat([]byte{0x5a}, 32)
	wk := hkdf64(prf, "zerodesk.cc/v1/wrap", 32)
	wnonce := []byte("wrapnonce-12")
	f.Wrap.PRFOutput, f.Wrap.WrapKey, f.Wrap.Nonce = hex.EncodeToString(prf), hex.EncodeToString(wk), hex.EncodeToString(wnonce)
	f.Wrap.Wrapped = b64.EncodeToString(gcmSeal(wk, wnonce, []byte(key), nil))

	recvPriv, _ := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{0x11}, 32))
	sendPriv, _ := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{0x22}, 32))
	shared, _ := sendPriv.ECDH(recvPriv.PublicKey())
	lk := hkdf64(shared, "zerodesk.cc/v1/link", 32)
	slot := "00112233445566778899aabbccddeeff"
	lnonce := []byte("linknonce-12")
	f.Link.Slot = slot
	f.Link.ReceiverPrivate = hex.EncodeToString(recvPriv.Bytes())
	f.Link.ReceiverPublic = b64.EncodeToString(recvPriv.PublicKey().Bytes())
	f.Link.SenderPrivate = hex.EncodeToString(sendPriv.Bytes())
	f.Link.SharedKey = hex.EncodeToString(lk)
	f.Link.Nonce = hex.EncodeToString(lnonce)
	f.Link.Blob = b64.EncodeToString(append(sendPriv.PublicKey().Bytes(), gcmSeal(lk, lnonce, []byte(key), []byte(slot))...))
	return f
}

func TestVaultVectors(t *testing.T) {
	want := buildVaultVectors()
	if *update {
		b, _ := json.MarshalIndent(want, "", "  ")
		if err := os.WriteFile(vaultVectorPath, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(vaultVectorPath)
	if err != nil {
		t.Fatalf("%v (run go test -run TestVaultVectors -update)", err)
	}
	var got vaultVectorFile
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	a, b := mustJSON(got), mustJSON(want)
	if a != b {
		t.Fatalf("vault vectors changed:\n file %s\n code %s", a, b)
	}
	if len(got.Account.Key) != 24 {
		t.Fatal("account key must be 24 characters")
	}
	for _, in := range got.Account.Inputs {
		if deriveVault(in).ID != got.Account.VaultID {
			t.Fatalf("input %q derives another vault", in)
		}
	}
	// The blob opens with the derived key and only with its own vault id.
	v := deriveVault(got.Account.Key)
	sealed, _ := b64.DecodeString(got.Vault.Blob)
	if p, err := gcmOpen(v.Key, sealed, []byte(v.ID)); err != nil || string(p) != got.Vault.Plaintext {
		t.Fatal("vault blob does not open")
	}
	if _, err := gcmOpen(v.Key, sealed, []byte(strings.Repeat("0", 32))); err == nil {
		t.Fatal("vault blob opens under another vault id")
	}
	// The link blob opens on the receiver's side.
	recv, _ := hex.DecodeString(got.Link.ReceiverPrivate)
	priv, _ := ecdh.X25519().NewPrivateKey(recv)
	blob, _ := b64.DecodeString(got.Link.Blob)
	pub, _ := ecdh.X25519().NewPublicKey(blob[:32])
	shared, _ := priv.ECDH(pub)
	if p, err := gcmOpen(hkdf64(shared, "zerodesk.cc/v1/link", 32), blob[32:], []byte(got.Link.Slot)); err != nil || string(p) != got.Account.Key {
		t.Fatal("link blob does not open")
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// ---- Vault endpoints ----

func vaultReq(e *env, method, id string, auth []byte, body any) resp {
	e.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.http.URL+"/v1/vaults/"+id, rd)
	if auth != nil {
		req.Header.Set("Authorization", "Vault "+b64.EncodeToString(auth))
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(res.Body)
	return resp{res.StatusCode, res.Header, buf.Bytes()}
}

func TestVaultLifecycle(t *testing.T) {
	e := newEnv(t)
	v := deriveVault("0000-0000-0000-0000-0000-0001")
	other := deriveVault("0000-0000-0000-0000-0000-0002")

	// Missing vault, wrong auth, malformed id and no auth all look the same.
	if r := vaultReq(e, "GET", v.ID, v.Auth, nil); r.status != 404 {
		t.Fatalf("missing: %d", r.status)
	}
	r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})
	if r.status != 200 {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	v1 := int64(r.json(t)["updated"].(float64))
	var notFound []byte
	for name, c := range map[string]struct {
		id   string
		auth []byte
	}{
		"wrong auth": {v.ID, other.Auth}, "no auth": {v.ID, nil}, "missing": {other.ID, other.Auth}, "malformed id": {"xyz", v.Auth},
	} {
		r := vaultReq(e, "GET", c.id, c.auth, nil)
		if r.status != 404 {
			t.Fatalf("%s: %d", name, r.status)
		}
		if notFound == nil {
			notFound = r.body
		} else if !bytes.Equal(notFound, r.body) {
			t.Fatalf("%s: body differs", name)
		}
	}
	// Wrong auth cannot overwrite or delete.
	if r := vaultReq(e, "PUT", v.ID, other.Auth, map[string]any{"blob": "WFla", "prev_updated": v1}); r.status != 404 {
		t.Fatalf("overwrite with wrong auth: %d", r.status)
	}
	if r := vaultReq(e, "DELETE", v.ID, other.Auth, nil); r.status != 404 {
		t.Fatalf("delete with wrong auth: %d", r.status)
	}

	r = vaultReq(e, "GET", v.ID, v.Auth, nil)
	if r.status != 200 || r.json(t)["blob"] != "QUJD" || int64(r.json(t)["updated"].(float64)) != v1 {
		t.Fatalf("read: %d %s", r.status, r.body)
	}
	// Optimistic concurrency.
	r = vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "REVG", "prev_updated": v1})
	if r.status != 200 {
		t.Fatalf("update: %d %s", r.status, r.body)
	}
	v2 := int64(r.json(t)["updated"].(float64))
	if v2 <= v1 {
		t.Fatal("version did not advance")
	}
	r = vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "R0hJ", "prev_updated": v1})
	if r.status != 409 || int64(r.json(t)["updated"].(float64)) != v2 {
		t.Fatalf("stale write: %d %s", r.status, r.body)
	}
	if r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "R0hJ", "prev_updated": 0}); r.status != 409 {
		t.Fatalf("re-create over an existing vault: %d", r.status)
	}
	// Size and format limits.
	if r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": strings.Repeat("A", 65537), "prev_updated": v2}); r.status != 400 {
		t.Fatalf("oversized blob: %d", r.status)
	}
	if r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "not base64!", "prev_updated": v2}); r.status != 400 {
		t.Fatalf("bad blob: %d", r.status)
	}
	if r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": strings.Repeat("A", 65536), "prev_updated": v2}); r.status != 200 {
		t.Fatalf("64 KiB blob: %d %s", r.status, r.body)
	}
	// Delete.
	if r := vaultReq(e, "DELETE", v.ID, v.Auth, nil); r.status != 204 {
		t.Fatalf("delete: %d", r.status)
	}
	if r := vaultReq(e, "GET", v.ID, v.Auth, nil); r.status != 404 {
		t.Fatalf("after delete: %d", r.status)
	}
}

func TestVaultIdleCleanup(t *testing.T) {
	e := newEnv(t)
	old, fresh := deriveVault("1111-1111-1111-1111-1111-1111"), deriveVault("2222-2222-2222-2222-2222-2222")
	vaultReq(e, "PUT", old.ID, old.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})
	e.clock.Add(400 * 24 * time.Hour)
	vaultReq(e, "PUT", fresh.ID, fresh.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})
	e.clock.Add(340 * 24 * time.Hour) // old: 740 days untouched, fresh: 340
	e.srv.Cleanup(t.Context())
	if r := vaultReq(e, "GET", old.ID, old.Auth, nil); r.status != 404 {
		t.Fatal("idle vault kept")
	}
	if r := vaultReq(e, "GET", fresh.ID, fresh.Auth, nil); r.status != 200 {
		t.Fatal("active vault removed")
	}
	// Reading counts as use.
	e.clock.Add(700 * 24 * time.Hour)
	vaultReq(e, "GET", fresh.ID, fresh.Auth, nil)
	e.clock.Add(100 * 24 * time.Hour)
	e.srv.Cleanup(t.Context())
	if r := vaultReq(e, "GET", fresh.ID, fresh.Auth, nil); r.status != 200 {
		t.Fatal("recently read vault removed")
	}
}

func TestVaultRateLimit(t *testing.T) {
	e := newEnv(t)
	v := deriveVault("3333-3333-3333-3333-3333-3333")
	prev := int64(0)
	for i := 0; i < vaultWritesPerID; i++ {
		r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": prev})
		if r.status != 200 {
			t.Fatalf("write %d: %d", i, r.status)
		}
		prev = int64(r.json(t)["updated"].(float64))
	}
	if r := vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": prev}); r.status != 429 {
		t.Fatalf("over the write limit: %d", r.status)
	}
}

// ---- Relay ----

func TestRelay(t *testing.T) {
	e := newEnv(t)
	r := e.do("POST", "/v1/relay", "", "198.51.100.3", nil)
	if r.status != 201 {
		t.Fatalf("open: %d %s", r.status, r.body)
	}
	slot := r.json(t)["slot"].(string)
	if !validHex(slot, 32) {
		t.Fatalf("slot %q", slot)
	}
	// Empty slot: 404 while waiting.
	if r := e.do("GET", "/v1/relay/"+slot, "", "", nil); r.status != 404 {
		t.Fatalf("empty slot: %d", r.status)
	}
	if r := e.do("PUT", "/v1/relay/"+slot, "", "", map[string]string{"blob": strings.Repeat("A", 2049)}); r.status != 400 {
		t.Fatalf("oversized: %d", r.status)
	}
	if r := e.do("PUT", "/v1/relay/"+slot, "", "", map[string]string{"blob": "QUJD"}); r.status != 204 {
		t.Fatalf("fill: %d %s", r.status, r.body)
	}
	if r := e.do("PUT", "/v1/relay/"+slot, "", "", map[string]string{"blob": "WFla"}); r.status != 404 {
		t.Fatalf("second fill: %d", r.status)
	}
	if r := e.do("GET", "/v1/relay/"+slot, "", "", nil); r.status != 200 || r.json(t)["blob"] != "QUJD" {
		t.Fatalf("read: %d %s", r.status, r.body)
	}
	if r := e.do("GET", "/v1/relay/"+slot, "", "", nil); r.status != 404 {
		t.Fatalf("second read: %d", r.status)
	}
	if r := e.do("PUT", "/v1/relay/"+strings.Repeat("ab", 16), "", "", map[string]string{"blob": "QUJD"}); r.status != 404 {
		t.Fatalf("unknown slot: %d", r.status)
	}
	// Expiry.
	slot = e.do("POST", "/v1/relay", "", "198.51.100.3", nil).json(t)["slot"].(string)
	e.do("PUT", "/v1/relay/"+slot, "", "", map[string]string{"blob": "QUJD"})
	e.clock.Add(relayTTL + time.Second)
	if r := e.do("GET", "/v1/relay/"+slot, "", "", nil); r.status != 404 {
		t.Fatalf("expired: %d", r.status)
	}
	// Rate limit on opening slots.
	for i := 0; i < relayPostPerHour-2; i++ {
		e.do("POST", "/v1/relay", "", "198.51.100.3", nil)
	}
	if r := e.do("POST", "/v1/relay", "", "198.51.100.3", nil); r.status != 429 {
		t.Fatalf("over the limit: %d", r.status)
	}
}

// ---- Passkeys (the full ceremony runs in the browser check) ----

func TestPasskeyEndpoints(t *testing.T) {
	e := newEnv(t)
	wa, err := newWebAuthn("example.test", []string{"https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	e.srv.WebAuthn = wa
	v := deriveVault("4444-4444-4444-4444-4444-4444")
	vaultReq(e, "PUT", v.ID, v.Auth, map[string]any{"blob": "QUJD", "prev_updated": 0})

	post := func(path string, auth []byte, body any) resp {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", e.http.URL+path, bytes.NewReader(b))
		if auth != nil {
			req.Header.Set("Authorization", "Vault "+b64.EncodeToString(auth))
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var buf bytes.Buffer
		buf.ReadFrom(res.Body)
		return resp{res.StatusCode, res.Header, buf.Bytes()}
	}
	// Registration needs the vault's auth.
	if r := post("/v1/passkeys/register/begin", nil, map[string]string{"vault_id": v.ID}); r.status != 404 {
		t.Fatalf("register without auth: %d", r.status)
	}
	r := post("/v1/passkeys/register/begin", v.Auth, map[string]string{"vault_id": v.ID})
	if r.status != 200 {
		t.Fatalf("register begin: %d %s", r.status, r.body)
	}
	var reg struct {
		Session string `json:"session"`
		Options struct {
			RP struct {
				ID string `json:"id"`
			} `json:"rp"`
			User struct {
				Name        string `json:"name"`
				DisplayName string `json:"displayName"`
			} `json:"user"`
			AuthenticatorSelection struct {
				ResidentKey string `json:"residentKey"`
			} `json:"authenticatorSelection"`
		} `json:"options"`
	}
	json.Unmarshal(r.body, &reg)
	if reg.Options.RP.ID != "example.test" || reg.Options.User.Name != "ZeroDesk" || reg.Options.AuthenticatorSelection.ResidentKey != "required" {
		t.Fatalf("creation options: %s", r.body)
	}
	// A finish with garbage fails, and the session is single use.
	if r := post("/v1/passkeys/register/finish", v.Auth, map[string]any{"session": reg.Session, "credential": map[string]string{"id": "x"}, "wrapped": "QUJD"}); r.status != 400 {
		t.Fatalf("bad finish: %d", r.status)
	}
	if r := post("/v1/passkeys/register/finish", v.Auth, map[string]any{"session": reg.Session, "credential": map[string]string{"id": "x"}, "wrapped": "QUJD"}); r.status != 400 || !strings.Contains(string(r.body), "expired") {
		t.Fatalf("reused session: %d %s", r.status, r.body)
	}
	// Login begin needs nothing; a bad finish gives one generic 401.
	r = post("/v1/passkeys/login/begin", nil, map[string]string{})
	if r.status != 200 || !strings.Contains(string(r.body), "challenge") {
		t.Fatalf("login begin: %d %s", r.status, r.body)
	}
	var lb struct {
		Session string `json:"session"`
	}
	json.Unmarshal(r.body, &lb)
	if r := post("/v1/passkeys/login/finish", nil, map[string]any{"session": lb.Session, "credential": map[string]string{"id": "x"}}); r.status != 401 {
		t.Fatalf("bad login: %d", r.status)
	}
	if r := post("/v1/passkeys/login/finish", nil, map[string]any{"session": "nope", "credential": map[string]string{}}); r.status != 401 {
		t.Fatalf("unknown session: %d", r.status)
	}
	// Rate limit.
	for i := 0; i < passkeyBeginsPerHour; i++ {
		post("/v1/passkeys/login/begin", nil, map[string]string{})
	}
	if r := post("/v1/passkeys/login/begin", nil, map[string]string{}); r.status != 429 {
		t.Fatalf("over the limit: %d", r.status)
	}
}
