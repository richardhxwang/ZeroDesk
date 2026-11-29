package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// HTTP endpoints of the secure address: Settings › General, the move from
// HTTP to the HTTPS name, code sign-in and the zerodesk.cc fragments.

// ---- Settings › General › Secure address ----

func (s *server) handleHTTPSGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.https.status())
}

func (s *server) handleHTTPSPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode   string `json:"mode"`
		Domain string `json:"domain"`
		Server string `json:"server"`
		Token  string `json:"token"`
		// Leave: go ahead although this browser has no address to go on
		// at afterwards (the answer before was code no_way_back)
		Leave bool `json:"leave"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	next := httpsSettings{Mode: body.Mode, Domain: body.Domain, Server: body.Server}
	// a browser on the secure address that this change takes away; where it
	// can go is worked out before the change removes the names
	onName := r.TLS != nil && httpsNames.allows(requestHost(r))
	target := ""
	if onName {
		target = s.plainTarget(r)
		if target == "" && !body.Leave && s.https.takesNamesAway(next, body.Token) {
			// the browser would be left without a way back: say so and
			// let it decide before anything is removed
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "This change takes away the address this browser uses, and it is not known which other address of this device it reaches. Open the device at another address first, or go ahead anyway.",
				"code":  "no_way_back",
			})
			return
		}
	}
	err := s.https.apply(r.Context(), next, body.Token)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	st := s.https.status()
	if rec, _ := sessionFrom(r); onName && rec.ID != "" && !httpsNames.allows(requestHost(r)) {
		st.Move = s.moveToPlain(rec.ID, target)
	}
	writeJSON(w, http.StatusOK, st)
}

// takesNamesAway reports whether applying next would remove the names of
// the current mode (another mode, domain or issuing server: a new
// identity). Settings that would be refused take nothing away.
func (m *httpsManager) takesNamesAway(next httpsSettings, token string) bool {
	cur := m.settings()
	n, err := normalizeHTTPSSettings(next, cur, token, m.hasToken())
	if err != nil || cur.Mode == httpsModeOff {
		return false
	}
	return n.Mode != cur.Mode || n.Domain != cur.Domain || n.Server != cur.Server
}

// httpsMove is where a browser goes when its HTTPS address went away with a
// change of mode: the device's plain address, signed in there with a
// hand-off key. Public is true when that address is on the internet (the
// browser should ask first: the connection is not encrypted there). Stay
// (and no URL) when there is no plain address this browser is known to
// reach: it should not be sent anywhere (the PUT asked before, code
// no_way_back).
type httpsMove struct {
	URL    string `json:"url"`
	Public bool   `json:"public"`
	Stay   bool   `json:"stay,omitempty"`
}

// plainTarget is the plain address (host:port) a browser on one of this
// device's HTTPS names reaches the device at without TLS: the address the
// name stands for (the dashed label, or for the public name the address
// this connection came in through, apexEntry) and the port the browser
// used. The same port takes HTTP and HTTPS (https_listener.go), so a
// router that forwards it for the HTTPS name forwards it for HTTP too; the
// socket's own address would be a private one behind NAT. "" when no such
// address is known or the Host guard would refuse it.
func (s *server) plainTarget(r *http.Request) string {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, "443"
	}
	addr, apex := hostAddr(host)
	if apex {
		addr = s.apexEntry(r, host)
	}
	if !addr.IsValid() || addr.IsUnspecified() {
		return ""
	}
	addr = addr.Unmap()
	if !s.ownSocketAddr(r, addr) && s.hosts != nil && !s.hosts.allowed(addr.String()) {
		return ""
	}
	return net.JoinHostPort(addr.String(), port)
}

// apexEntry is the address of this device's public name (host) that the
// connection r came in through. The public name can point at several
// addresses: under an own domain, the device's own public IPv4 and IPv6
// addresses and the router's forwarded one. The first of them is not
// necessarily the one this browser used, nor one it can reach. Only what
// this connection shows counts:
//   - it arrived at one of those addresses on this device itself: that one;
//   - it arrived at a private address of this device (a router forwarded
//     it): the one address of that family the name points at that is not
//     this device's own (the router's).
//
// The zero Addr when it cannot be told (several candidates, another
// name, a connection through a local proxy).
func (s *server) apexEntry(r *http.Request, host string) netip.Addr {
	rep := s.https.report()
	if rep.Public == "" || !strings.EqualFold(rep.Public, strings.TrimSuffix(host, ".")) {
		return netip.Addr{}
	}
	var cands []netip.Addr
	add := func(raw string) {
		if a, err := netip.ParseAddr(raw); err == nil && !slices.Contains(cands, a.Unmap()) {
			cands = append(cands, a.Unmap())
		}
	}
	// zerodesk.cc (and an own issuing server) points the public name at
	// the address it saw; an own domain at this device's public addresses,
	// or at the router's forwarded address (https_domain.go, domainRecords)
	add(rep.PublicAt)
	add(rep.Seen)
	// the device's own addresses: the reported ones but the router's
	// forwarded address, which is reported too (reportPlan)
	own := map[netip.Addr]bool{}
	domain := s.https.settings().Mode == httpsModeDomain
	for _, raw := range rep.Addresses {
		if a, err := netip.ParseAddr(raw); err == nil && raw != rep.Mapped {
			own[a.Unmap()] = true
			if domain && reportClass(a) >= 2 {
				add(raw)
			}
		}
	}
	if domain {
		add(rep.Mapped)
	}
	local, ok := socketAddr(r)
	if !ok {
		return netip.Addr{}
	}
	if slices.Contains(cands, local) {
		return local
	}
	if !local.IsPrivate() && !cgnatPrefix.Contains(local) {
		return netip.Addr{}
	}
	var via []netip.Addr
	for _, c := range cands {
		if !own[c] && c.Is4() == local.Is4() && reportClass(c) >= 2 {
			via = append(via, c)
		}
	}
	if len(via) != 1 {
		return netip.Addr{}
	}
	return via[0]
}

// socketAddr is the address on this device the connection arrived at.
func socketAddr(r *http.Request) (netip.Addr, bool) {
	la, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	ta, ok := la.(*net.TCPAddr)
	if !ok || ta.IP == nil {
		return netip.Addr{}, false
	}
	a, ok := netip.AddrFromSlice(ta.IP)
	return a.Unmap(), ok
}

// ownSocketAddr: the connection arrived at a on this device.
func (s *server) ownSocketAddr(r *http.Request, a netip.Addr) bool {
	own, ok := socketAddr(r)
	return ok && own == a
}

// moveToPlain hands the session over to http://<target>, which keeps
// working in every mode, or says to stay without a target.
func (s *server) moveToPlain(session, target string) *httpsMove {
	if target == "" {
		return &httpsMove{Stay: true}
	}
	host, _, _ := net.SplitHostPort(target)
	a, _ := netip.ParseAddr(host)
	key := s.handoffs.mint(session, "http", target, time.Now())
	return &httpsMove{URL: "http://" + target + qrLoginPrefix + key, Public: reportClass(a) >= 2}
}

// ---- HTTP → HTTPS: one-time hand-off keys ----
//
// A browser signed in over HTTP asks for a key (POST /api/https/handoff)
// and opens https://<name>:<port>/q/<key>, which signs it in there. The key
// works once, for about a minute, and only while the session that asked
// for it is still signed in. The new session is signed out with that one
// (sessions.go, createHandoff).

const handoffLifetime = 60 * time.Second

type handoffKey struct {
	parent  string
	scheme  string // "https": HTTP → HTTPS; "http": back to the plain address
	target  string // hostPortKey of the address it was made for
	expires time.Time
}

type handoffStore struct {
	mu   sync.Mutex
	keys map[string]handoffKey
}

// mint makes a key for the session parent, to be used only at
// scheme://target (host:port).
func (h *handoffStore) mint(parent, scheme, target string, now time.Time) string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	k := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.keys == nil {
		h.keys = map[string]handoffKey{}
	}
	for key, v := range h.keys {
		if !now.Before(v.expires) {
			delete(h.keys, key)
		}
	}
	h.keys[k] = handoffKey{parent: parent, scheme: scheme, target: hostPortKey(scheme, target), expires: now.Add(handoffLifetime)}
	return k
}

// take returns what key was made for and forgets the key.
func (h *handoffStore) take(key string, now time.Time) (handoffKey, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var found string
	ok := false
	for k, v := range h.keys {
		if subtle.ConstantTimeCompare([]byte(k), []byte(key)) == 1 {
			found, ok = k, now.Before(v.expires)
		}
	}
	if found == "" {
		return handoffKey{}, false
	}
	hk := h.keys[found]
	delete(h.keys, found)
	return hk, ok
}

func (s *server) handleHandoff(w http.ResponseWriter, r *http.Request) {
	rec, _ := sessionFrom(r)
	if rec.ID == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "only for a signed-in browser"})
		return
	}
	if r.TLS != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "already on HTTPS"})
		return
	}
	v := s.https.status()
	if !v.Ready {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the secure address is not ready"})
		return
	}
	u, err := url.Parse(v.URL)
	if err != nil || u.Host == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the secure address is not ready"})
		return
	}
	key := s.handoffs.mint(rec.ID, "https", u.Host, time.Now())
	writeJSON(w, http.StatusOK, map[string]string{"url": v.URL + strings.TrimPrefix(qrLoginPrefix, "/") + key, "check": v.URL + "api/hello"})
}

// signInWithHandoff is the /q/<key> path for a hand-off key. The key works
// once, only on the address and with the scheme it was made for (TLS for
// https), and only while the session that asked for it is still signed in
// (checked together with the creation of the new session, which is then
// signed out with it).
func (s *server) signInWithHandoff(w http.ResponseWriter, r *http.Request, key string) bool {
	hk, ok := s.handoffs.take(key, time.Now())
	if !ok || s.sessions == nil {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if hk.target == "" || scheme != hk.scheme || hostPortKey(scheme, r.Host) != hk.target {
		log.Printf("https: hand-off key used on %q, not on the secure address it was made for", r.Host)
		return false
	}
	if _, err := s.issueHandoff(w, r, hk.parent); err != nil {
		if !errors.Is(err, errNoParent) {
			log.Printf("https: hand-off sign-in: %v", err)
		}
		return false
	}
	return true
}

// ---- code sign-in ----

// codeSigninLimit: every address shares one budget for the whole device
// on top of its own.
var codeSigninAll = newAttemptLimiter(60, 10*time.Minute)

func (s *server) handleCodeSignin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		Proof string `json:"proof"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	ip := clientIP(r)
	now := time.Now()
	ok, wait, _ := s.codeLimit.reserve(ip, now)
	if !ok {
		writeRetryAfter(w, wait)
		return
	}
	if ok, wait, _ := codeSigninAll.reserve("all", now); !ok {
		writeRetryAfter(w, wait)
		return
	}
	kind, matched := takeProof(s.https.dir, strings.TrimSpace(body.Proof), now, s.https.claim)
	if !matched {
		time.Sleep(300 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "this sign-in link has expired or was already used"})
		return
	}
	if err := s.startSession(w, r, kind); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	signinReceipts.record(strings.TrimSpace(body.Proof), now)
	log.Printf("https: signed in with a %s (%s)", kind, ip)
	v := s.https.status()
	// site: where "Add to Your devices" keeps the device (the page names it)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "can_add": v.Ready && v.Entry != "" && !s.noAuth, "site": entrySite(v.Entry)})
}

// entrySite is the host of an entry page: zerodesk.cc, or the user's own
// issuing server.
func entrySite(entry string) string {
	u, err := url.Parse(entry)
	if err != nil {
		return ""
	}
	return u.Host
}

// ---- zerodesk.cc fragments ----

// vaultEntry is one device as zerodesk.cc keeps it in "Your devices".
type vaultEntry struct {
	V    int    `json:"v,omitempty"`
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// URLs: url first, then the device's other HTTPS addresses (a home
	// network and Tailscale, say), so the device can be opened from either
	URLs   []string `json:"urls,omitempty"`
	Token  string   `json:"token"`
	Public bool     `json:"public"`
}

func encodeFragment(v any) string {
	b, _ := json.Marshal(v)
	return b64url.EncodeToString(b)
}

// What the device's q/code page hands back to the site that opened it
// (services/cert/web/assets/app.js reads both; keep them in step):
//
//   - "Add to Your devices" on:
//     <entry>#add=<base64url(JSON)>
//     {"v":1,"id":"<device id>","name":"<host name>","url":"<the address
//     this browser reached the device at>","urls":["<that address>",
//     "<the device's other HTTPS addresses>",…],"token":"<access token>",
//     "public":<bool>,"state":"<the state from #s=, when valid>",
//     "receipt":"<signinReceipt, see below>"}
//     It is both the receipt of the sign-in and the device to keep.
//   - off, after a sign-in the site is waiting for (a valid state):
//     <entry>#done=<base64url(JSON)>
//     {"v":1,"id":"<device id>","url":"<the address this browser reached
//     the device at>","state":"<the state>","receipt":"<signinReceipt>"}
//     The one-time receipt only: the sign-in this visit was for is done
//     (the claim or code is used up), nothing is to be kept and there is
//     no token. The browser is signed in at url.
//
// All addresses are https://<name>[:port]/ of this device. Both stay v1:
// "receipt" is an addition a site may ignore, and it is left out when
// the device cannot vouch for the sign-in (no valid state, a proof it did
// not accept, or more than receiptLifetime ago / before a restart):
//
//	receipt = base64url without padding of
//	  HMAC-SHA256(key: the proof exactly as in #p= (its UTF-8 bytes),
//	              message: "zerodesk/v1/signed-in\n" + id + "\n" + state)
//
// Only this device (which accepted the proof) and the site that derived
// it from the code or claim can make it. With a matching receipt the site
// can end its wait for that visit (use up the claim, go back to the
// device) also after its own 10-minute window, when the user stayed on
// the q/code page longer.

// addFragment is the "Add to Your devices" fragment: this device as
// zerodesk.cc keeps it, plus the one-time state the zerodesk.cc tab put
// in the q/code fragment it opened, handed back unchanged, and the
// receipt for it.
type addFragment struct {
	vaultEntry
	State   string `json:"state,omitempty"`
	Receipt string `json:"receipt,omitempty"`
}

// addToDevicesURL is <entry>#add=<base64url(JSON)>. state is the value
// zerodesk.cc sent (validState); "" leaves it out.
func addToDevicesURL(entry string, e vaultEntry, state string) string {
	return addToDevicesReceiptURL(entry, e, state, "")
}

// addToDevicesReceiptURL is addToDevicesURL with the receipt (left out
// without a state).
func addToDevicesReceiptURL(entry string, e vaultEntry, state, receipt string) string {
	e.V = 1
	if state == "" {
		receipt = ""
	}
	return strings.SplitN(entry, "#", 2)[0] + "#add=" + encodeFragment(addFragment{e, state, receipt})
}

// doneFragment is the receipt without saving (#done=).
type doneFragment struct {
	V       int    `json:"v"`
	ID      string `json:"id"`
	URL     string `json:"url"`
	State   string `json:"state"`
	Receipt string `json:"receipt,omitempty"`
}

// signedInURL is <entry>#done=<base64url(JSON)>; "" without a state (no
// site is waiting for this sign-in).
func signedInURL(entry, id, reached, state string) string {
	return signedInReceiptURL(entry, id, reached, state, "")
}

// signedInReceiptURL is signedInURL with the receipt.
func signedInReceiptURL(entry, id, reached, state, receipt string) string {
	if state == "" {
		return ""
	}
	return strings.SplitN(entry, "#", 2)[0] + "#done=" + encodeFragment(doneFragment{V: 1, ID: id, URL: reached, State: state, Receipt: receipt})
}

// ---- sign-in receipts ----

// receiptLifetime is how long this device vouches for a sign-in it
// accepted (in memory: a restart forgets them).
const receiptLifetime = 24 * time.Hour

// maxReceipts bounds the sign-ins remembered (the oldest go first).
const maxReceipts = 64

// signinReceipts holds a hash of every proof (code or claim) that signed a
// browser in here, recorded when the sign-in succeeded.
var signinReceipts receiptStore

type receiptStore struct {
	mu   sync.Mutex
	list []acceptedProof
}

type acceptedProof struct {
	sum [32]byte
	at  time.Time
}

func (rs *receiptStore) record(proof string, now time.Time) {
	if proof == "" {
		return
	}
	rs.mu.Lock()
	defer rs.mu.Unlock()
	keep := rs.list[:0]
	for _, p := range rs.list {
		if now.Sub(p.at) < receiptLifetime && !now.Before(p.at) {
			keep = append(keep, p)
		}
	}
	rs.list = append(keep, acceptedProof{sha256.Sum256([]byte(proof)), now})
	if len(rs.list) > maxReceipts {
		rs.list = rs.list[len(rs.list)-maxReceipts:]
	}
}

// accepted: proof signed a browser in here within receiptLifetime.
func (rs *receiptStore) accepted(proof string, now time.Time) bool {
	if proof == "" || len(proof) > 64 {
		return false
	}
	sum := sha256.Sum256([]byte(proof))
	rs.mu.Lock()
	defer rs.mu.Unlock()
	hit := false
	for _, p := range rs.list {
		if subtle.ConstantTimeCompare(p.sum[:], sum[:]) == 1 && now.Sub(p.at) < receiptLifetime && !now.Before(p.at) {
			hit = true
		}
	}
	return hit
}

// signinReceipt is the receipt for the sign-in with proof, for the device
// id and the site's state (the format is above the fragments).
func signinReceipt(proof, id, state string) string {
	mac := hmac.New(sha256.New, []byte(proof))
	mac.Write([]byte("zerodesk/v1/signed-in\n" + id + "\n" + state))
	return b64url.EncodeToString(mac.Sum(nil))
}

// reachedFirst returns urls with the address this request came in at
// first (when it is one of them), so the site keeps the one that worked
// and the others as alternatives.
func reachedFirst(r *http.Request, urls []string) []string {
	host, p, err := net.SplitHostPort(strings.ToLower(r.Host))
	if err != nil {
		host, p = strings.ToLower(r.Host), ""
	}
	port := 443
	if p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			port = n
		}
	}
	here := "https://" + strings.TrimSuffix(host, ".") + portSuffixHTTPS(port) + "/"
	if r.TLS == nil || !slices.Contains(urls, here) {
		return urls
	}
	out := []string{here}
	for _, u := range urls {
		if u != here {
			out = append(out, u)
		}
	}
	return out
}

// maxStateLen bounds the state zerodesk.cc passes through this device
// (it sends 22 characters: 16 random bytes).
const maxStateLen = 64

// validState returns s when it is a state zerodesk.cc could have made
// (base64url, 16 to maxStateLen characters), else "". The device never
// makes one up: without a valid state the fragment carries none, and
// zerodesk.cc asks before adding the device.
func validState(s string) string {
	if len(s) < 16 || len(s) > maxStateLen {
		return ""
	}
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return ""
		}
	}
	return s
}

// POST /api/zerodesk-cc/add {state, save}: where the q/code page goes on
// after a sign-in: #add= with save (the default), else the #done= receipt
// ({"url":""} when no site waits for one). Like /api/access-token, only for
// a browser signed in to this device itself. The state comes in the body,
// never in the URL, and is not logged.
func (s *server) handleAddToDevices(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		State string `json:"state"`
		Save  *bool  `json:"save"`
		// Proof: the one this page signed in with (#p=), for the receipt
		Proof string `json:"proof"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	if rec, _ := sessionFrom(r); rec.ID == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "open this device's own page", "code": "browser_only"})
		return
	}
	v := s.https.status()
	if !v.Ready || v.Entry == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "the secure address is not ready"})
		return
	}
	urls := reachedFirst(r, v.URLs)
	state, receipt := validState(body.State), ""
	if state != "" && signinReceipts.accepted(strings.TrimSpace(body.Proof), time.Now()) {
		receipt = signinReceipt(strings.TrimSpace(body.Proof), v.ID, state)
	}
	if body.Save != nil && !*body.Save {
		writeJSON(w, http.StatusOK, map[string]string{"url": signedInReceiptURL(v.Entry, v.ID, urls[0], state, receipt)})
		return
	}
	s.tokenMu.RLock()
	tok := s.token
	s.tokenMu.RUnlock()
	host, _ := os.Hostname()
	public := v.Public != "" && hostOfURL(urls[0]) == v.Public
	writeJSON(w, http.StatusOK, map[string]string{"url": addToDevicesReceiptURL(v.Entry, vaultEntry{ID: v.ID, Name: host, URL: urls[0], URLs: urls, Token: tok, Public: public}, state, receipt)})
}

// hostOfURL is the host name of raw, "" when it has none.
func hostOfURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// connectFragment is what zerodesk.cc puts after q/connect#c=.
type connectFragment struct {
	V      int          `json:"v"`
	Token  string       `json:"token"` // this device's own access token
	Peers  []vaultEntry `json:"peers"`
	Return string       `json:"return"`
}

func parseConnectFragment(c string) (connectFragment, error) {
	var f connectFragment
	c = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(c), "#"), "c=")
	raw, err := b64url.DecodeString(strings.TrimRight(c, "="))
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, &f) != nil {
		return connectFragment{}, errors.New("the link is damaged")
	}
	if f.V != 1 {
		return connectFragment{}, errors.New("this link is for another version of ZeroDesk")
	}
	if f.Token == "" || len(f.Token) > 256 {
		return connectFragment{}, errors.New("the link has no access token")
	}
	if len(f.Peers) > 16 {
		return connectFragment{}, errors.New("too many devices in one link")
	}
	for _, p := range f.Peers {
		if !linkPeerURL(p.URL) || p.Token == "" || len(p.Token) > 256 {
			return connectFragment{}, errors.New("the link has a device without an address or token")
		}
	}
	return f, nil
}

// linkPeerURL: raw is an http(s) address a connect link may name.
func linkPeerURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}

// maxPeerCandidates bounds the addresses tried for one device of a
// connect link (zerodesk.cc keeps at most 8).
const maxPeerCandidates = 8

// peerCandidates is the addresses of one device of a connect link, in
// the order zerodesk.cc gave them: url (the one the browser reached it
// at), then its other addresses (urls). The browser's way to a device is
// not necessarily this device's: a browser on Tailscale reaches B there,
// while this device, not on the tailnet, reaches B on their home network.
func peerCandidates(p vaultEntry) []string {
	out := []string{p.URL}
	for _, u := range p.URLs {
		if len(out) >= maxPeerCandidates {
			break
		}
		if linkPeerURL(u) && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// linkPeer adds the device p of a connect link at the first of its
// addresses this device reaches: the ones the one-direction rule allows
// (peerReachable) are tried in order until one answers with that token.
// Reason "unreachable" when the rule allows none, "rejected" when every
// one tried failed.
func (s *server) linkPeer(ctx context.Context, p vaultEntry, reachable func(string) bool) linkResult {
	res := linkResult{ID: p.ID, Reason: "unreachable"}
	if s.validToken(p.Token) {
		res.Reason = "self"
		return res
	}
	for _, u := range peerCandidates(p) {
		if !reachable(u) {
			continue
		}
		if _, fail := s.addPeer(ctx, peerAddRequest{URL: u, Token: p.Token, Name: p.Name}); fail != nil {
			res.Reason = "rejected"
			continue
		}
		return linkResult{ID: p.ID, Added: true}
	}
	return res
}

// safeReturn: the return address only when it is this device's own entry
// page (same origin), so the link cannot send the browser elsewhere.
func safeReturn(ret, entry string) string {
	if ret == "" || entry == "" {
		return ""
	}
	a, err1 := url.Parse(ret)
	b, err2 := url.Parse(entry)
	if err1 != nil || err2 != nil || a.Scheme != b.Scheme || !strings.EqualFold(a.Host, b.Host) || a.User != nil {
		return ""
	}
	a.Fragment, a.RawFragment = "", ""
	return a.String()
}

// peerReachable applies the one-direction rule to a peer's URL.
func peerReachable(ctx context.Context, raw string, local []netip.Prefix) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	addr, apex := hostAddr(u.Hostname())
	if apex {
		return true
	}
	if addr.IsValid() {
		return reachableFrom([]netip.Addr{addr}, local)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil {
		return false
	}
	return reachableFrom(ips, local)
}

type linkResult struct {
	ID     string `json:"id"`
	Added  bool   `json:"added"`
	Reason string `json:"reason"`
}

// POST /api/link {c}: the q/connect page hands over the fragment.
func (s *server) handleLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		C string `json:"c"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	f, err := parseConnectFragment(body.C)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ip := clientIP(r)
	ok, wait, slot := s.loginLimit.reserve(ip, time.Now())
	if !ok {
		writeRetryAfter(w, wait)
		return
	}
	if !s.noAuth && !s.validToken(strings.TrimSpace(f.Token)) {
		time.Sleep(400 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong token"})
		return
	}
	s.loginLimit.refund(ip, slot)
	local := localPrefixes()
	reachable := func(u string) bool { return peerReachable(r.Context(), u, local) }
	results := []linkResult{}
	for _, p := range f.Peers {
		results = append(results, s.linkPeer(r.Context(), p, reachable))
	}
	// this browser is signed in here from now on (it proved the token)
	if _, signed := sessionFrom(r); !signed && s.sessions != nil {
		if r2, st := s.authenticateStatus(w, r); st != 0 || r2 == nil {
			_, _ = s.issueSession(w, r, "token", "", func() bool { return s.validToken(strings.TrimSpace(f.Token)) })
		}
	}
	v := s.https.status()
	ret := safeReturn(f.Return, v.Entry)
	if ret != "" {
		ret += "#linked=" + encodeFragment(map[string]any{"v": 1, "id": v.ID, "results": results})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "return": ret})
}
