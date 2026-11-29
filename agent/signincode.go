package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

// Sign-in codes: "Open zerodesk.cc and enter 7K3M-Q2PX".
//
// The device makes the code and never sends it anywhere. From it, PBKDF2
// gives three values: lookup (the only thing the service sees), enc_key
// (encrypts the device's address into a blob the service stores without
// being able to read) and proof (the sign-in credential, which only this
// device checks). The page at zerodesk.cc derives the same values from what
// the user types, fetches and decrypts the blob, and opens
// <url>q/code#p=<proof>; the fragment never reaches a server.
//
// Claim codes (16 characters, made by zerodesk.cc and passed to the
// installer) use the same derivation; the tab that made them polls for the
// blob, so the user types nothing.

const (
	codeSalt       = "zerodesk.cc/v1/code"
	codeIterations = 600000
	codeKeyLen     = 64
	codeAlphabet   = "0123456789ABCDEFGHJKMNPQRSTVWXYZ" // Crockford base32
	codeLength     = 8
	claimLength    = 16
	codeLifetime   = 10 * time.Minute
	claimLifetime  = 24 * time.Hour
	maxLiveCodes   = 8
	codesFile      = "codes.json"
	claimFile      = "claim.json"
	maxBlobChars   = 512
)

var b64url = base64.RawURLEncoding

// normalizeCode: upper case, without '-' and spaces, I and L read as 1 and
// O as 0. ok is false when the result is not 8 or 16 Crockford characters.
func normalizeCode(in string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(in) {
		switch r {
		case '-', ' ', '\t':
			continue
		case 'I', 'L':
			r = '1'
		case 'O':
			r = '0'
		}
		if !strings.ContainsRune(codeAlphabet, r) {
			return "", false
		}
		b.WriteRune(r)
	}
	c := b.String()
	return c, len(c) == codeLength || len(c) == claimLength
}

// randomCode returns n random Crockford characters.
func randomCodeChars(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n)
	for i, v := range buf {
		out[i] = codeAlphabet[v&31] // 256 is a multiple of 32: no bias
	}
	return string(out)
}

// formatCode shows a code in groups of four: 7K3M-Q2PX.
func formatCode(c string) string {
	var parts []string
	for len(c) > 4 {
		parts = append(parts, c[:4])
		c = c[4:]
	}
	return strings.Join(append(parts, c), "-")
}

type codeKeys struct {
	Lookup string // hex(m[0:16])
	EncKey []byte // m[16:48]
	Proof  string // base64url(m[48:64])
}

// deriveCode runs PBKDF2 over a normalised code. It is slow on purpose
// (about a second on the CardputerZero).
func deriveCode(code string) codeKeys {
	m := pbkdf2.Key([]byte(code), []byte(codeSalt), codeIterations, codeKeyLen, sha256.New)
	return codeKeys{Lookup: hex.EncodeToString(m[:16]), EncKey: m[16:48], Proof: b64url.EncodeToString(m[48:64])}
}

// sealBlob encrypts {"v":1,"url":url} with AES-256-GCM: base64url of
// nonce || ciphertext. nonce nil makes a random one.
func sealBlob(key []byte, url string, nonce []byte) (string, error) {
	plain, _ := json.Marshal(struct {
		V   int    `json:"v"`
		URL string `json:"url"`
	}{1, url})
	return sealPlain(key, plain, nonce)
}

// sealAddresses is sealBlob for a device reachable at several addresses:
// {"v":1,"url":urls[0],"urls":[…]}, the first being the preferred one. A
// device on a home network and on Tailscale is then also found from
// elsewhere on the tailnet. The others follow in the order of urls, except
// that one address of every kind of network (LAN, Tailscale, public IPv4,
// IPv6) comes before a second one of the same kind; what does not fit in a
// blob is left out from the end.
func sealAddresses(key []byte, urls []string) (string, error) {
	if len(urls) == 0 {
		return "", errors.New("no address")
	}
	urls = diverseURLs(urls)
	for n := len(urls); n > 1; n-- {
		plain, _ := json.Marshal(struct {
			V    int      `json:"v"`
			URL  string   `json:"url"`
			URLs []string `json:"urls"`
		}{1, urls[0], urls[:n]})
		if out, err := sealPlain(key, plain, nil); err == nil {
			return out, nil
		}
	}
	return sealBlob(key, urls[0], nil)
}

// urlClass is the kind of network a device URL's host is on: reportClass
// of its address, 2 (public) for the apex, -2 for other names.
func urlClass(raw string) int {
	u, err := url.Parse(raw)
	if err != nil {
		return -2
	}
	addr, apex := hostAddr(u.Hostname())
	switch {
	case apex:
		return 2
	case addr.IsValid():
		return reportClass(addr)
	}
	return -2
}

// diverseURLs is urls with the first one first, then the first URL of
// every other kind of network, then the rest, each group in urls order.
func diverseURLs(urls []string) []string {
	out := []string{urls[0]}
	seen := map[int]bool{urlClass(urls[0]): true}
	used := map[int]bool{0: true}
	for i, u := range urls {
		if c := urlClass(u); !used[i] && !seen[c] {
			seen[c], used[i] = true, true
			out = append(out, u)
		}
	}
	for i, u := range urls {
		if !used[i] {
			out = append(out, u)
		}
	}
	return out
}

func sealPlain(key, plain, nonce []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if nonce == nil {
		nonce = make([]byte, gcm.NonceSize())
		if _, err := rand.Read(nonce); err != nil {
			return "", err
		}
	}
	out := b64url.EncodeToString(gcm.Seal(append([]byte{}, nonce...), nonce, plain, nil))
	if len(out) > maxBlobChars {
		return "", errors.New("the address is too long for a sign-in code")
	}
	return out, nil
}

// ---- the live codes: ~/.config/zerodesk/https/codes.json ----
//
// The service, the device screen and `zerodesk -signin-code` are separate
// processes; they share the codes through this file (0600, written
// atomically). Each entry keeps the proof so a sign-in is checked without
// running PBKDF2 again.

type liveCode struct {
	Code    string    `json:"code"`
	Proof   string    `json:"proof"`
	Expires time.Time `json:"expires"`
	Source  string    `json:"src"` // "screen", "cli"
	codeBinding
}

// codeBinding is what a sign-in code was made for: the code service it was
// posted to, the device identity whose addresses its blob holds, and the
// site where it is entered. A code is shown and accepted only while the
// device is still there (currentCodeBinding): switching to another
// issuing service, own domain or Off (or a new identity) ends every code
// made before, and the screen makes a new one for the new site.
type codeBinding struct {
	Service string `json:"svc,omitempty"`
	Device  string `json:"dev,omitempty"`
	Site    string `json:"site,omitempty"`
}

// valid: a binding codes can be made for (there is a code service).
func (b codeBinding) valid() bool { return b.Service != "" && b.Device != "" && b.Site != "" }

// currentCodeBinding is the binding codes are made for now: from the
// settings and the identity on disk, "" fields when there is no code
// service (Off, own domain, not registered). The view's CodeService, ID
// and codeSite are the same values while the secure address is ready.
func currentCodeBinding(dir string) codeBinding {
	set := loadHTTPSSettings(dir)
	if set.Mode != httpsModeZeroDesk && set.Mode != httpsModeServer {
		return codeBinding{}
	}
	id, ok, _ := readIdentity(dir)
	if !ok {
		return codeBinding{}
	}
	return codeBinding{Service: set.apiBase(), Device: id.ID, Site: entrySite(set.entryPage())}
}

// viewBinding is the binding of what a view shows: the site the screen
// names next to a code, and where the CLI posts one.
func viewBinding(v httpsView) codeBinding {
	return codeBinding{Service: v.CodeService, Device: v.ID, Site: v.codeSite()}
}

var codesMu sync.Mutex // within one process; codes.lock across processes

// lockCodes serialises changes to codes.json within this process and with
// the other processes (flock on codes.lock). The returned func unlocks.
func lockCodes(dir string) func() {
	codesMu.Lock()
	_ = os.MkdirAll(dir, 0o700)
	f, err := os.OpenFile(filepath.Join(dir, "codes.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err == nil && syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		f = nil
	}
	return func() {
		if f != nil {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			f.Close()
		}
		codesMu.Unlock()
	}
}

func codesPath(dir string) string { return filepath.Join(dir, codesFile) }

func readCodes(dir string, now time.Time) []liveCode {
	b, err := os.ReadFile(codesPath(dir))
	if err != nil {
		return nil
	}
	var all, live []liveCode
	if json.Unmarshal(b, &all) != nil {
		return nil
	}
	for _, c := range all {
		if now.Before(c.Expires) && c.Proof != "" {
			live = append(live, c)
		}
	}
	return live
}

func writeCodes(dir string, list []liveCode) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if len(list) > maxLiveCodes {
		list = list[len(list)-maxLiveCodes:]
	}
	b, _ := json.Marshal(list)
	return writeFileAtomic(codesPath(dir), b)
}

// addCode stores a code that was just posted.
func addCode(dir string, c liveCode, now time.Time) error {
	defer lockCodes(dir)()
	return writeCodes(dir, append(readCodes(dir, now), c))
}

// codeFor returns a live code from source with at least minLeft to go,
// made for what the device is now (currentCodeBinding).
func codeFor(dir, source string, now time.Time, minLeft time.Duration) (liveCode, bool) {
	return codeForBinding(dir, source, currentCodeBinding(dir), now, minLeft)
}

// codeForBinding returns a live code from source, made for b, with at least
// minLeft to go. Codes made for another binding than the device's current
// one are dropped.
func codeForBinding(dir, source string, b codeBinding, now time.Time, minLeft time.Duration) (liveCode, bool) {
	defer lockCodes(dir)()
	list := dropUnbound(dir, readCodes(dir, now), currentCodeBinding(dir))
	if !b.valid() {
		return liveCode{}, false
	}
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Source == source && list[i].codeBinding == b && list[i].Expires.Sub(now) >= minLeft {
			return list[i], true
		}
	}
	return liveCode{}, false
}

// dropUnbound removes the codes made for another binding than cur (the
// device switched service or identity since) from list and from
// codes.json. Links and codes without a binding (from a version before
// codes had one, at most codeLifetime old) stay. Call it with codes.lock
// held.
func dropUnbound(dir string, list []liveCode, cur codeBinding) []liveCode {
	keep := list[:0:0]
	for _, c := range list {
		if c.Source == linkSource || c.codeBinding == (codeBinding{}) || cur.valid() && c.codeBinding == cur {
			keep = append(keep, c)
		}
	}
	if len(keep) != len(list) {
		_ = writeCodes(dir, keep)
	}
	return keep
}

// takeProof checks proof against the live codes and the claim, in constant
// time for each, and removes the one that matches, so each works once.
func takeProof(dir, proof string, now time.Time, claim *claimState) (string, bool) {
	if proof == "" || len(proof) > 64 {
		return "", false
	}
	unlock := lockCodes(dir)
	// a code made before the device switched service or identity no
	// longer signs in
	list := dropUnbound(dir, readCodes(dir, now), currentCodeBinding(dir))
	hit := -1
	for i, c := range list {
		if c.Source != linkSource && subtle.ConstantTimeCompare([]byte(c.Proof), []byte(proof)) == 1 {
			hit = i
		}
	}
	if hit >= 0 {
		rest := append(append([]liveCode{}, list[:hit]...), list[hit+1:]...)
		err := writeCodes(dir, rest)
		unlock()
		return "code", err == nil
	}
	unlock()
	if claim != nil && claim.take(proof, now) {
		return "claim", true
	}
	return "", false
}

// ---- one-time sign-in links: <address>/q/<key> ----
//
// Printed by every install and by `zerodesk -signin-link`, for signing in
// without zerodesk.cc. Like the QR code's key (qrlogin.go): 10 minutes,
// single use; kept in codes.json so the CLI and the service share it.

const linkSource = "link"

func newLinkKey(dir string, now time.Time) (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	k := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
	return k, addCode(dir, liveCode{Proof: k, Expires: now.Add(codeLifetime), Source: linkSource}, now)
}

// takeLinkKey accepts a link key once.
func takeLinkKey(dir, key string, now time.Time) bool {
	if len(key) < 16 || len(key) > 64 {
		return false
	}
	defer lockCodes(dir)()
	list := readCodes(dir, now)
	for i, c := range list {
		if c.Source == linkSource && subtle.ConstantTimeCompare([]byte(c.Proof), []byte(key)) == 1 {
			return writeCodes(dir, append(append([]liveCode{}, list[:i]...), list[i+1:]...)) == nil
		}
	}
	return false
}

// ---- the claim code from the installer: https/claim.json ----

type claimRecord struct {
	Code    string    `json:"code"`
	Created time.Time `json:"created"`
	// Used marks a claim that signed a browser in, for when the file could
	// not be deleted: it must not work again after a restart.
	Used bool `json:"used,omitempty"`
}

func claimPath(dir string) string { return filepath.Join(dir, claimFile) }

// removeClaimFile deletes claim.json (a variable for tests).
var removeClaimFile = os.Remove

// claimState holds the claim's derived keys in memory; PBKDF2 runs once.
// A used claim is remembered by its code, so a new claim written later
// (`zerodesk -claim`) works while the service keeps running.
//
// Writing a claim (`zerodesk -claim`, another process), reading it and
// consuming it hold claim.lock (lockClaim): the proof is compared with
// the claim on disk at that moment, and a claim written meanwhile is
// neither marked used nor deleted by the sign-in of the one before.
type claimState struct {
	mu       sync.Mutex
	dir      string
	code     string
	keys     codeKeys
	usedCode string
}

var claimMu sync.Mutex // within one process; claim.lock across processes

// lockClaim serialises reading, writing and consuming claim.json with the
// other processes (flock on claim.lock). The returned func unlocks. When
// the file lock cannot be taken it goes on with the in-process lock only:
// the service still signs a browser in with a claim it can read.
func lockClaim(dir string) func() {
	unlock, _ := lockClaimStrict(dir)
	return unlock
}

// lockClaimStrict is lockClaim that also says when claim.lock could not be
// taken (the returned func then releases the in-process lock only). A
// writer of claim.json stops there: replacing the file without the lock
// can race with a sign-in that consumes the claim before it.
func lockClaimStrict(dir string) (func(), error) {
	claimMu.Lock()
	var lockErr error
	if err := os.MkdirAll(dir, 0o700); err != nil {
		lockErr = err
	}
	f, err := os.OpenFile(filepath.Join(dir, "claim.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		lockErr, f = err, nil
	} else if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		lockErr, f = err, nil
	}
	return func() {
		if f != nil {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			f.Close()
		}
		claimMu.Unlock()
	}, lockErr
}

// readClaimLocked reads claim.json; an expired or used claim is deleted.
// It returns false when there is no claim to post. Call it with
// claim.lock held.
func readClaimLocked(dir string, now time.Time) (claimRecord, bool) {
	b, err := os.ReadFile(claimPath(dir))
	if err != nil {
		return claimRecord{}, false
	}
	var rec claimRecord
	code, ok := "", false
	if json.Unmarshal(b, &rec) == nil {
		code, ok = normalizeCode(rec.Code)
	}
	if !ok || rec.Used || len(code) != claimLength || !now.Before(rec.Created.Add(claimLifetime)) || rec.Created.After(now.Add(time.Hour)) {
		_ = removeClaimFile(claimPath(dir))
		return claimRecord{}, false
	}
	rec.Code = code
	return rec, true
}

// load is readClaimLocked under the lock.
func (c *claimState) load(now time.Time) (claimRecord, bool) {
	defer lockClaim(c.dir)()
	return readClaimLocked(c.dir, now)
}

// derived returns the claim's keys, deriving them the first time.
func (c *claimState) derived(now time.Time) (codeKeys, bool) {
	keys, _, ok := c.derivedCode(now)
	return keys, ok
}

// derivedCode is derived with the claim the keys belong to. PBKDF2 runs
// outside claim.lock (it takes a second on the CardputerZero).
func (c *claimState) derivedCode(now time.Time) (codeKeys, string, bool) {
	rec, ok := c.load(now)
	if !ok {
		return codeKeys{}, "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.usedCode == rec.Code {
		return codeKeys{}, "", false
	}
	if c.code != rec.Code {
		c.code, c.keys = rec.Code, deriveCode(rec.Code)
	}
	return c.keys, rec.Code, true
}

// claimCompared runs between the comparison of a proof and its
// consumption (a variable for tests).
var claimCompared = func() {}

// take accepts the claim's proof once. The claim is marked used on disk
// before it is deleted, so it cannot work again even when the deletion
// fails; when neither can be saved the sign-in is refused. The proof is
// consumed only while claim.json still holds the claim it was compared
// with.
func (c *claimState) take(proof string, now time.Time) bool {
	keys, code, ok := c.derivedCode(now)
	if !ok || subtle.ConstantTimeCompare([]byte(keys.Proof), []byte(proof)) != 1 {
		return false
	}
	claimCompared()
	unlock := lockClaim(c.dir)
	defer unlock()
	rec, ok := readClaimLocked(c.dir, now)
	if !ok || rec.Code != code {
		return false // replaced (or used) since: the proof was for the one before
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.usedCode == rec.Code {
		return false
	}
	rec.Used = true
	b, _ := json.Marshal(rec)
	marked := writeFileAtomic(claimPath(c.dir), b) == nil
	err := removeClaimFile(claimPath(c.dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) && !marked {
		log.Printf("https: the claim could not be marked used or deleted: %v", err)
		return false
	}
	c.usedCode = rec.Code
	return true
}

// errNotAClaim: the value is not a claim code.
var errNotAClaim = errors.New("a claim code is 16 characters")

// writeClaim stores a claim code from the installer (0600) under
// claim.lock; it fails, writing nothing, when the lock cannot be taken.
func writeClaim(dir, code string, now time.Time) error {
	c, ok := normalizeCode(code)
	if !ok || len(c) != claimLength {
		return errNotAClaim
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	unlock, err := lockClaimStrict(dir)
	defer unlock()
	if err != nil {
		return fmt.Errorf("the claim is not stored: %s cannot be locked (%v)", filepath.Join(dir, "claim.lock"), err)
	}
	b, _ := json.Marshal(claimRecord{Code: c, Created: now.UTC()})
	return writeFileAtomic(claimPath(dir), b)
}
