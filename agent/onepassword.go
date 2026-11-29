package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// The 1Password connector (Settings › Connectors). It uses the official
// 1Password CLI, `op`, with a service account token the user pastes once.
//
//   - This device keeps its own access token in a Login item of the chosen
//     vault ("ZeroDesk — <hostname>", tag zerodesk), saved when the
//     connector is set up and again whenever the token is replaced.
//   - Settings › Devices lists the zerodesk items of that vault and connects
//     one: this agent reads the token from 1Password itself.
//
// The service account token is stored in connectors/1password.json (0600)
// and is never sent to a browser; neither is any device token. Secrets
// reach `op` through its environment and stdin, never its command line
// (other users can read a process's arguments). `op` runs only for the
// moment it is needed, one at a time, without its cache daemon.

const (
	opItemTag       = "zerodesk"
	opTitlePrefix   = "ZeroDesk — "
	opDownloadPage  = "https://1password.com/downloads/command-line/"
	opTimeout       = 30 * time.Second
	opMaxOutput     = 4 << 20
	opMaxStderr     = 16 << 10
	opErrMissing    = "op_missing"    // the 1Password CLI is not installed
	opErrToken      = "op_token"      // the service account token is not valid
	opErrNotFound   = "op_not_found"  // no such item or vault
	opErrFailed     = "op_failed"     // anything else op said
	opErrNotSetUp   = "op_not_set_up" // no token, or no vault chosen yet
	opErrNoPassword = "op_no_token"   // the item holds no access token
)

var (
	// 1Password ids: 26 lower-case letters and digits
	opIDRe = regexp.MustCompile(`^[a-z0-9]{26}$`)
	// service account tokens: "ops_" and a base64url blob (length: validOPToken)
	opTokenRe = regexp.MustCompile(`^ops_[A-Za-z0-9_\-.=+/]+$`)
)

func validOPToken(t string) bool {
	return len(t) >= 20 && len(t) <= 8192 && opTokenRe.MatchString(t)
}

type opConfig struct {
	Token     string `json:"token"` // the service account token
	Account   string `json:"account,omitempty"`
	VaultID   string `json:"vault_id,omitempty"`
	VaultName string `json:"vault_name,omitempty"`
	ItemID    string `json:"item_id,omitempty"` // this device's own item
	SavedAt   string `json:"saved_at,omitempty"`
}

type onePassword struct {
	mu     sync.Mutex // the config file
	saveMu sync.Mutex // one save of this device's item at a time
	opMu   sync.Mutex // one op process at a time (memory on a CardputerZero)
	dir    string
	reaper opReaper // ends the daemons op leaves behind (onepassword_reap.go)

	saveErr string // why the last save failed (shown in Settings)

	// background saves (addressesChanged, tokenReplaced) still running:
	// they write the config file after op answers (waitSaves)
	saves sync.WaitGroup
}

// waitSaves returns once the background saves started so far are done.
func (o *onePassword) waitSaves() { o.saves.Wait() }

// opSaved runs between op's answer to a save and the config write that
// records it, opRecorded after that write succeeded (variables for tests).
var (
	opSaved    = func() {}
	opRecorded = func() {}
)

var (
	onePassMu sync.Mutex
	onePass   *onePassword
)

// connector1P is the 1Password connector of this agent (tests replace it).
func connector1P() *onePassword {
	onePassMu.Lock()
	defer onePassMu.Unlock()
	if onePass == nil {
		onePass = &onePassword{dir: filepath.Join(configDir(), "connectors")}
	}
	return onePass
}

func (o *onePassword) path() string { return filepath.Join(o.dir, "1password.json") }

func (o *onePassword) load() (opConfig, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.loadLocked()
}

func (o *onePassword) loadLocked() (opConfig, bool) {
	var c opConfig
	b, err := os.ReadFile(o.path())
	if err != nil || json.Unmarshal(b, &c) != nil || c.Token == "" {
		return opConfig{}, false
	}
	return c, true
}

func (o *onePassword) storeLocked(c opConfig) error {
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		return err
	}
	return writeJSONFile(o.path(), c)
}

// update changes the stored config, unless it now belongs to another token
// (disconnected or replaced meanwhile).
func (o *onePassword) update(token string, fn func(*opConfig)) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	c, ok := o.loadLocked()
	if !ok || c.Token != token {
		return errors.New("the 1Password connection changed meanwhile")
	}
	fn(&c)
	return o.storeLocked(c)
}

// ---- running op ----

type opError struct {
	code string
	msg  string
}

func (e *opError) Error() string { return e.msg }

func opErrCode(err error) string {
	var oe *opError
	if errors.As(err, &oe) {
		return oe.code
	}
	return opErrFailed
}

func opInstalled() bool {
	_, err := exec.LookPath("op")
	return err == nil
}

// opEnv: this agent's environment without any 1Password settings of its
// own, plus the service account token, no cache, and a home of op's own
// (its config and daemon socket stay apart from any op the user runs).
func opEnv(token, home string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OP_") && !strings.HasPrefix(kv, "HOME=") && !strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			env = append(env, kv)
		}
	}
	return append(env, "OP_SERVICE_ACCOUNT_TOKEN="+token, "OP_CACHE=false", "OP_FORMAT=json",
		"HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
}

// run runs `op args…` with the token in its environment and stdin (if
// any) as its input, and returns what it printed.
func (o *onePassword) run(ctx context.Context, token string, stdin []byte, args ...string) ([]byte, error) {
	path, err := exec.LookPath("op")
	if err != nil {
		return nil, &opError{opErrMissing, "the 1Password CLI (op) is not installed"}
	}
	home := filepath.Join(o.dir, "op")
	if err := os.MkdirAll(filepath.Join(home, ".config", "op"), 0o700); err != nil {
		return nil, &opError{opErrFailed, err.Error()}
	}
	o.opMu.Lock()
	defer o.opMu.Unlock()
	o.reaper.before()
	defer o.reaper.after(&o.opMu)
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = home
	cmd.Env = opEnv(token, home)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	stdout := &capBuffer{max: opMaxOutput}
	stderr := &capBuffer{max: opMaxStderr}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Start()
	if err == nil {
		tr := o.reaper.watch(cmd.Process.Pid) // before Wait: the PID is op's
		tracked := make(chan struct{})
		stop := make(chan struct{})
		go func() { tr.follow(stop); close(tracked) }()
		err = cmd.Wait()
		close(stop)
		<-tracked
	}
	if err != nil {
		msg := strings.ReplaceAll(lastLine(stderr.String()), token, "…")
		if msg == "" {
			msg = err.Error()
		}
		if ctx.Err() != nil {
			msg = "1Password did not answer in time"
		}
		return nil, &opError{classifyOP(msg), "1Password: " + msg}
	}
	return stdout.Bytes(), nil
}

func classifyOP(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "isn't an item") || strings.Contains(m, "not found") || strings.Contains(m, "isn't a vault") || strings.Contains(m, "no item found"):
		return opErrNotFound
	case strings.Contains(m, "token") || strings.Contains(m, "credential") || strings.Contains(m, "unauthorized") || strings.Contains(m, "authenticat") || strings.Contains(m, "401") || strings.Contains(m, "signin") || strings.Contains(m, "sign in"):
		return opErrToken
	}
	return opErrFailed
}

type opVault struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (o *onePassword) vaults(ctx context.Context, token string) ([]opVault, error) {
	out, err := o.run(ctx, token, nil, "vault", "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	var list []opVault
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, &opError{opErrFailed, "1Password: unexpected answer to vault list"}
	}
	clean := list[:0]
	for _, v := range list {
		if opIDRe.MatchString(v.ID) {
			clean = append(clean, v)
		}
	}
	return clean, nil
}

func (o *onePassword) whoami(ctx context.Context, token string) (string, error) {
	out, err := o.run(ctx, token, nil, "whoami", "--format", "json")
	if err != nil {
		return "", err
	}
	var who struct {
		URL      string `json:"url"`
		UserType string `json:"user_type"`
	}
	_ = json.Unmarshal(out, &who)
	acct := who.URL
	if u, err := url.Parse(who.URL); err == nil && u.Host != "" {
		acct = u.Host
	}
	return acct, nil
}

// opURL is an item website as op prints it.
type opURL struct {
	Label   string `json:"label,omitempty"`
	Primary bool   `json:"primary,omitempty"`
	Href    string `json:"href"`
}

type opField struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
	Label   string `json:"label"`
	Value   string `json:"value"`
}

type opItem struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Category string    `json:"category"`
	Tags     []string  `json:"tags"`
	URLs     []opURL   `json:"urls"`
	Fields   []opField `json:"fields,omitempty"`
}

// listItems: the zerodesk items of the vault, as `op item list` gives them
// (titles and websites; it prints no field values).
func (o *onePassword) listItems(ctx context.Context, c opConfig) ([]opItem, error) {
	out, err := o.run(ctx, c.Token, nil, "item", "list", "--vault", c.VaultID, "--tags", opItemTag, "--format", "json")
	if err != nil {
		return nil, err
	}
	var list []opItem
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, &opError{opErrFailed, "1Password: unexpected answer to item list"}
	}
	for i := range list {
		list[i].Fields = nil // never kept, should a version of op print them
	}
	return list, nil
}

// ---- this device's own item ----

// ownURLs: the addresses other devices can reach this one at, the way a
// connection to it is allowed: its secure address (https:// names work from
// any network), then plain http:// on local addresses only (private and
// unique-local IPv4/IPv6, Tailscale's 100.64/10) — an http:// address on the
// Internet would be refused by the device connecting. Only addresses a
// listener of this ZeroDesk takes connections on are listed, with its port.
func (s *server) ownURLs() []string {
	var v httpsView
	if s.https != nil {
		v = s.https.status().httpsView
	}
	host := ""
	if isCP0() {
		host, _ = os.Hostname()
	}
	return ownURLsFrom(v, currentServing(), opLocalAddrs(), host)
}

// opLocalAddrs: this machine's addresses (tests replace it).
var opLocalAddrs = func() []net.IP {
	var out []net.IP
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || virtualInterface(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				out = append(out, ipn.IP)
			}
		}
	}
	return out
}

const opMaxURLs = 8

func ownURLsFrom(v httpsView, sv serving, ips []net.IP, mdnsHost string) []string {
	var out []string
	add := func(u string) {
		if len(out) < opMaxURLs && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	if v.Ready {
		// the HTTPS addresses as the secure address computes them: each
		// with its own port (a public name behind a router's forward has
		// the router's port, a local name ZeroDesk's own)
		for _, raw := range v.URLs {
			if u := opHTTPSURL(raw); u != "" {
				add(u)
			}
		}
	}
	var v4, v6 []string
	for _, ip := range ips {
		if ip.IsLinkLocalUnicast() || !lanIP(ip) {
			continue // fe80:: needs a zone; a public address is not for http://
		}
		p, ok := sv.linkPort(ip.String())
		if !ok {
			continue // no listener of ZeroDesk takes connections there
		}
		if p == "" {
			p = "80"
		}
		u := "http://" + net.JoinHostPort(ip.String(), p)
		if ip.To4() != nil {
			v4 = append(v4, u)
		} else {
			v6 = append(v6, u)
		}
	}
	for _, u := range append(v4, v6...) {
		add(u)
	}
	if mdnsHost != "" {
		port := sv.mainPort() // "" for 80
		if _, p, err := net.SplitHostPort(sv.Also); err == nil && p == "80" {
			port = ""
		}
		add("http://" + strings.TrimSuffix(strings.ToLower(mdnsHost), ".local") + ".local" + portSuffix(port))
	}
	return out
}

// opHTTPSURL: an https:// address of the secure address as an item website,
// its port always written out (an https:// address without one is not read
// as 443 everywhere) and without the trailing "/"; "" for anything else.
func opHTTPSURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return "https://" + net.JoinHostPort(u.Hostname(), port)
}

func virtualInterface(name string) bool {
	for _, p := range []string{"docker", "br-", "veth", "virbr", "lxc", "lxd", "cni", "flannel", "podman", "zdtest"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// opItemJSON is the item op reads from stdin: the token is in it, and only
// there.
func opItemJSON(host, token string, urls, tags []string) []byte {
	item := map[string]any{
		"title":    opTitlePrefix + host,
		"category": "LOGIN",
		"tags":     tags,
		"fields": []map[string]string{
			{"id": "username", "type": "STRING", "purpose": "USERNAME", "label": "username", "value": host},
			{"id": "password", "type": "CONCEALED", "purpose": "PASSWORD", "label": "password", "value": token},
		},
	}
	var us []opURL
	for i, u := range urls {
		us = append(us, opURL{Label: "website", Primary: i == 0, Href: u})
	}
	if len(us) > 0 {
		item["urls"] = us
	}
	b, _ := json.Marshal(item)
	return b
}

// opDeviceTag marks the item of one device: titles repeat (two Raspberry
// Pis are both "raspberrypi"), this device's identity does not.
const opDeviceTagPrefix = "zerodesk-device-"

func (s *server) opDeviceTag() string {
	if s.sessions == nil {
		return ""
	}
	s.sessions.mu.Lock()
	defer s.sessions.mu.Unlock()
	if s.sessions.ident.DeviceID == "" {
		return ""
	}
	return opDeviceTagPrefix + s.sessions.ident.DeviceID
}

// itemDeviceTag: the device tag an item carries, "" for none.
func itemDeviceTag(it opItem) string {
	for _, t := range it.Tags {
		if strings.HasPrefix(t, opDeviceTagPrefix) {
			return t
		}
	}
	return ""
}

// isOwnItem: it is this device's item: it carries this device's tag, or it
// is the one remembered and carries no device tag. A remembered item that
// carries another device's tag is that device's.
func isOwnItem(it opItem, c opConfig, mine string) bool {
	if tag := itemDeviceTag(it); mine != "" && tag != "" {
		return tag == mine
	}
	return it.ID == c.ItemID
}

func deviceHostname() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "zerodesk"
	}
	return h
}

// saveOwnItem writes this device's access token to its item in the chosen
// vault: an edit of the item it saved before, else a new one.
func (s *server) saveOwnItem(ctx context.Context) error {
	o := connector1P()
	o.saveMu.Lock()
	defer o.saveMu.Unlock()
	c, ok := o.load()
	if !ok || c.VaultID == "" {
		return nil
	}
	s.tokenMu.RLock()
	tok := s.token
	s.tokenMu.RUnlock()
	if tok == "" {
		return o.setSaveErr(errors.New("this device runs without an access token"))
	}
	host := deviceHostname()
	tags := []string{opItemTag}
	mine := s.opDeviceTag()
	if mine != "" {
		tags = append(tags, mine)
	}
	urls := s.ownURLs()
	body := opItemJSON(host, tok, urls, tags)
	id, err := s.ownItemID(ctx, o, c, mine, tok)
	if err != nil {
		// whose item the remembered one is cannot be checked: neither an
		// edit (it may be another device's) nor a second item
		return o.setSaveErr(err)
	}
	var out []byte
	tagArg := strings.Join(tags, ",")
	if id != "" {
		out, err = o.run(ctx, c.Token, body, "item", "edit", id, "--vault", c.VaultID, "--tags", tagArg, "--format", "json", "-")
		if err != nil && opErrCode(err) == opErrNotFound {
			id = "" // deleted in 1Password: a new one
		}
	}
	if id == "" {
		out, err = o.run(ctx, c.Token, body, "item", "create", "--vault", c.VaultID, "--tags", tagArg, "--format", "json", "-")
	}
	if err != nil {
		return o.setSaveErr(err)
	}
	var saved opItem
	if json.Unmarshal(out, &saved) != nil || !opIDRe.MatchString(saved.ID) {
		return o.setSaveErr(&opError{opErrFailed, "1Password: unexpected answer to saving the item"})
	}
	opSaved()
	if err := o.update(c.Token, func(cc *opConfig) {
		if cc.VaultID == c.VaultID {
			cc.ItemID = saved.ID
			cc.SavedAt = time.Now().UTC().Format(time.RFC3339)
		}
	}); err != nil {
		return o.setSaveErr(err)
	}
	opRecorded()
	log.Printf("1password: saved this device's access token to %q", opTitlePrefix+host)
	s.opURLsMu.Lock()
	s.opLastURLs = strings.Join(urls, " ")
	s.opURLsMu.Unlock()
	return o.setSaveErr(nil)
}

// ownItemID: the item of this device to edit, "" for a new one. An item is
// edited only when it is shown to be this device's: it carries this
// device's tag, or (an item saved before items were tagged) it carries no
// device tag and holds this device's current access token. Titles repeat,
// and an item ID remembered by two devices of the same name is edited by
// neither unless it is theirs. A failed list is an error, never a guess.
func (s *server) ownItemID(ctx context.Context, o *onePassword, c opConfig, mine, tok string) (string, error) {
	list, err := o.listItems(ctx, c)
	if err != nil {
		return "", err
	}
	if mine != "" {
		for _, it := range list {
			if it.ID == c.ItemID && itemDeviceTag(it) == mine {
				return it.ID, nil
			}
		}
		for _, it := range list {
			if itemDeviceTag(it) == mine && opIDRe.MatchString(it.ID) {
				return it.ID, nil
			}
		}
	}
	if !opIDRe.MatchString(c.ItemID) {
		return "", nil
	}
	i := slices.IndexFunc(list, func(it opItem) bool { return it.ID == c.ItemID })
	if i < 0 || itemDeviceTag(list[i]) != "" {
		return "", nil // gone, or another device's
	}
	// untagged: read it, and edit it only if it holds this device's token
	out, err := o.run(ctx, c.Token, nil, "item", "get", c.ItemID, "--vault", c.VaultID, "--reveal", "--format", "json")
	if err != nil {
		if opErrCode(err) == opErrNotFound {
			return "", nil
		}
		return "", err
	}
	var it opItem
	if json.Unmarshal(out, &it) != nil || it.ID != c.ItemID || itemDeviceTag(it) != "" {
		return "", nil
	}
	for _, f := range it.Fields {
		if (f.Purpose == "PASSWORD" || f.ID == "password") && subtle.ConstantTimeCompare([]byte(f.Value), []byte(tok)) == 1 {
			return it.ID, nil
		}
	}
	return "", nil
}

func (o *onePassword) setSaveErr(err error) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.saveErr = ""
	if err != nil {
		o.saveErr = err.Error()
	}
	return err
}

// addressesChanged runs when the secure address changes (https.onChange):
// when the addresses other devices should use differ from the ones last
// written, the item is saved again, so 1Password never keeps only the
// plain-HTTP addresses from before the certificate arrived.
func (s *server) addressesChanged() {
	if c, ok := connector1P().load(); !ok || c.VaultID == "" {
		return
	}
	urls := strings.Join(s.ownURLs(), " ")
	s.opURLsMu.Lock()
	same := urls == s.opLastURLs
	s.opURLsMu.Unlock()
	if same {
		return
	}
	s.saveInBackground("the new addresses")
}

// saveInBackground saves this device's item without waiting for it; the
// connector counts the save until it is done (waitSaves).
func (s *server) saveInBackground(what string) {
	o := connector1P()
	o.saves.Add(1)
	go func() {
		defer o.saves.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := s.saveOwnItem(ctx); err != nil {
			log.Printf("1password: could not save %s: %v", what, err)
		}
	}()
}

// tokenReplaced runs after Sign Out All replaced the access token: the item
// in 1Password gets the new one.
func (s *server) tokenReplaced() {
	if _, ok := connector1P().load(); !ok {
		return
	}
	s.saveInBackground("the new access token")
}

// ---- HTTP ----

type opStatus struct {
	Installed bool     `json:"installed"`
	Connected bool     `json:"connected"`
	Account   string   `json:"account,omitempty"`
	Vault     *opVault `json:"vault,omitempty"`
	SavedAt   string   `json:"saved_at,omitempty"`
	SaveError string   `json:"save_error,omitempty"`
	// how Install would install op here: "apt", "dnf", "yum", "zypper", or ""
	// (not offered: the page links to the download page instead)
	Install  string    `json:"install,omitempty"`
	Download string    `json:"download"`
	Vaults   []opVault `json:"vaults,omitempty"`
}

func (o *onePassword) status() opStatus {
	st := opStatus{Installed: opInstalled(), Download: opDownloadPage}
	if !st.Installed {
		st.Install = opInstallPlanFor().kind
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if c, ok := o.loadLocked(); ok {
		st.Connected = true
		st.Account = c.Account
		if c.VaultID != "" {
			st.Vault = &opVault{ID: c.VaultID, Name: c.VaultName}
			st.SavedAt = c.SavedAt
			st.SaveError = o.saveErr
		}
	}
	return st
}

func writeOPError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	switch opErrCode(err) {
	case opErrMissing, opErrNotSetUp:
		status = http.StatusConflict
	case opErrToken:
		status = http.StatusBadRequest
	case opErrNotFound:
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error(), "code": opErrCode(err)})
}

// GET /api/connectors/1password
func (s *server) handleOPStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, connector1P().status())
}

// PUT /api/connectors/1password {token}: connect with a service account
// token. With a single vault that vault is chosen right away.
func (s *server) handleOPConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	token := strings.TrimSpace(body.Token)
	if !validOPToken(token) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a 1Password service account token (it starts with ops_)", "code": opErrToken})
		return
	}
	o := connector1P()
	acct, err := o.whoami(r.Context(), token)
	if err != nil {
		writeOPError(w, err)
		return
	}
	vaults, err := o.vaults(r.Context(), token)
	if err != nil {
		writeOPError(w, err)
		return
	}
	o.mu.Lock()
	prev, _ := o.loadLocked()
	c := opConfig{Token: token, Account: acct}
	for _, v := range vaults {
		if v.ID == prev.VaultID {
			c.VaultID, c.VaultName, c.ItemID = v.ID, v.Name, prev.ItemID
		}
	}
	if c.VaultID == "" && len(vaults) == 1 {
		c.VaultID, c.VaultName = vaults[0].ID, vaults[0].Name
	}
	err = o.storeLocked(c)
	o.saveErr = ""
	o.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("1password: connected (%s, %d vaults)", acct, len(vaults))
	if c.VaultID != "" {
		_ = s.saveOwnItem(r.Context()) // the outcome is in the status
	}
	st := o.status()
	st.Vaults = vaults
	writeJSON(w, http.StatusOK, st)
}

// DELETE /api/connectors/1password: forget the token (the items stay in
// 1Password).
func (s *server) handleOPDisconnect(w http.ResponseWriter, r *http.Request) {
	o := connector1P()
	o.mu.Lock()
	err := os.Remove(o.path())
	o.saveErr = ""
	o.mu.Unlock()
	if err != nil && !os.IsNotExist(err) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("1password: disconnected")
	writeJSON(w, http.StatusOK, o.status())
}

func notSetUp(w http.ResponseWriter, what string) {
	writeJSON(w, http.StatusConflict, map[string]string{"error": what, "code": opErrNotSetUp})
}

// GET /api/connectors/1password/vaults
func (s *server) handleOPVaults(w http.ResponseWriter, r *http.Request) {
	o := connector1P()
	c, ok := o.load()
	if !ok {
		notSetUp(w, "1Password is not connected")
		return
	}
	vaults, err := o.vaults(r.Context(), c.Token)
	if err != nil {
		writeOPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, vaults)
}

// PUT /api/connectors/1password/vault {vault_id}: choose the vault, and save
// this device's token there.
func (s *server) handleOPVault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VaultID string `json:"vault_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil || !opIDRe.MatchString(body.VaultID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad vault id"})
		return
	}
	o := connector1P()
	c, ok := o.load()
	if !ok {
		notSetUp(w, "1Password is not connected")
		return
	}
	vaults, err := o.vaults(r.Context(), c.Token)
	if err != nil {
		writeOPError(w, err)
		return
	}
	i := slices.IndexFunc(vaults, func(v opVault) bool { return v.ID == body.VaultID })
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "the service account cannot see that vault", "code": opErrNotFound})
		return
	}
	if err := o.update(c.Token, func(cc *opConfig) {
		if cc.VaultID != vaults[i].ID {
			cc.ItemID, cc.SavedAt = "", ""
		}
		cc.VaultID, cc.VaultName = vaults[i].ID, vaults[i].Name
	}); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	_ = s.saveOwnItem(r.Context())
	writeJSON(w, http.StatusOK, o.status())
}

// POST /api/connectors/1password/save: save this device's token again.
func (s *server) handleOPSave(w http.ResponseWriter, r *http.Request) {
	o := connector1P()
	if c, ok := o.load(); !ok || c.VaultID == "" {
		notSetUp(w, "choose a vault first")
		return
	}
	_ = s.saveOwnItem(r.Context())
	writeJSON(w, http.StatusOK, o.status())
}

type opDevice struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	URLs []string `json:"urls"`
}

// deviceURLs: an item's websites a device can be connected at.
func deviceURLs(it opItem) []string {
	var out []string
	for _, u := range it.URLs {
		h := strings.TrimSpace(u.Href)
		low := strings.ToLower(h)
		if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "ssh://") {
			if u.Primary {
				out = append([]string{h}, out...)
			} else {
				out = append(out, h)
			}
		}
	}
	return out
}

// GET /api/connectors/1password/devices: the ZeroDesk items of the vault
// (names and addresses, never tokens), without this device's own.
func (s *server) handleOPDevices(w http.ResponseWriter, r *http.Request) {
	o := connector1P()
	c, ok := o.load()
	if !ok || c.VaultID == "" {
		notSetUp(w, "choose a vault in Settings › Connectors")
		return
	}
	list, err := o.listItems(r.Context(), c)
	if err != nil {
		writeOPError(w, err)
		return
	}
	out := []opDevice{}
	mine := s.opDeviceTag()
	for _, it := range list {
		if !opIDRe.MatchString(it.ID) || !slices.Contains(it.Tags, opItemTag) || isOwnItem(it, c, mine) {
			continue
		}
		urls := deviceURLs(it)
		if len(urls) == 0 {
			continue
		}
		out = append(out, opDevice{ID: it.ID, Name: strings.TrimPrefix(it.Title, opTitlePrefix), URLs: urls})
	}
	slices.SortFunc(out, func(a, b opDevice) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	writeJSON(w, http.StatusOK, out)
}

// POST /api/connectors/1password/connect {item_id, url?}: connect the device
// of that item. This agent reads the token from 1Password and adds the
// device as POST /api/peers would; url must be one of the item's websites.
func (s *server) handleOPConnectDevice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ItemID string `json:"item_id"`
		URL    string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || !opIDRe.MatchString(body.ItemID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad item id"})
		return
	}
	o := connector1P()
	c, ok := o.load()
	if !ok || c.VaultID == "" {
		notSetUp(w, "choose a vault in Settings › Connectors")
		return
	}
	out, err := o.run(r.Context(), c.Token, nil, "item", "get", body.ItemID, "--vault", c.VaultID, "--reveal", "--format", "json")
	if err != nil {
		writeOPError(w, err)
		return
	}
	var it opItem
	if json.Unmarshal(out, &it) != nil || !slices.Contains(it.Tags, opItemTag) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "that is not a ZeroDesk item", "code": opErrNotFound})
		return
	}
	if isOwnItem(it, c, s.opDeviceTag()) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is this device", "code": "self"})
		return
	}
	token := ""
	for _, f := range it.Fields {
		if f.Purpose == "PASSWORD" || f.ID == "password" {
			token = f.Value
			break
		}
	}
	if token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that item holds no access token", "code": opErrNoPassword})
		return
	}
	urls := deviceURLs(it)
	addr := strings.TrimSpace(body.URL)
	if addr == "" && len(urls) > 0 {
		addr = urls[0]
	}
	if !slices.Contains(urls, addr) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that address is not in the item", "code": "bad_address"})
		return
	}
	v, f := s.addPeer(r.Context(), peerAddRequest{URL: addr, Token: token, Name: strings.TrimPrefix(it.Title, opTitlePrefix)})
	if f != nil {
		f.write(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
