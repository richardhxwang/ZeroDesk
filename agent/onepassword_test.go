package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// ---- a fake op ----
//
// It keeps vaults and items in ZD_FAKE_OP_STATE, answers like op 2.x, and
// logs each run's arguments and environment to ZD_FAKE_OP_LOG.

type fakeOPState struct {
	Token  string             `json:"token"`
	Vaults []opVault          `json:"vaults"`
	Items  map[string]*opItem `json:"items"`
	Vault  map[string]string  `json:"vault"` // item id → vault id
	Next   int                `json:"next"`
}

func fakeOPID(n int) string { return fmt.Sprintf("zz%024d", n) }

func loadFakeOP(path string) *fakeOPState {
	var st fakeOPState
	b, _ := os.ReadFile(path)
	_ = json.Unmarshal(b, &st)
	if st.Items == nil {
		st.Items = map[string]*opItem{}
		st.Vault = map[string]string{}
	}
	return &st
}

func (st *fakeOPState) save(path string) {
	b, _ := json.Marshal(st)
	_ = os.WriteFile(path, b, 0o600)
}

func fakeOP(args []string) int {
	stdin := ""
	if slices.Contains(args, "-") {
		b, _ := io.ReadAll(os.Stdin)
		stdin = string(b)
	}
	appendLog(os.Getenv("ZD_FAKE_OP_LOG"), map[string]any{
		"args":  args,
		"stdin": stdin,
		"token": os.Getenv("OP_SERVICE_ACCOUNT_TOKEN"),
		"cache": os.Getenv("OP_CACHE"),
	})
	path := os.Getenv("ZD_FAKE_OP_STATE")
	st := loadFakeOP(path)
	if os.Getenv("OP_SERVICE_ACCOUNT_TOKEN") != st.Token {
		fmt.Fprintln(os.Stderr, "[ERROR] 2026/11/29 10:00:00 Invalid service account token")
		return 1
	}
	if f := os.Getenv("ZD_FAKE_OP_FAIL"); f != "" && len(args) >= 2 && args[0]+" "+args[1] == f {
		fmt.Fprintln(os.Stderr, "[ERROR] 2026/11/29 10:00:00 connection reset by peer")
		return 1
	}
	flagv := func(name string) string {
		if i := slices.Index(args, name); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	print := func(v any) int {
		b, _ := json.Marshal(v)
		os.Stdout.Write(b)
		return 0
	}
	if len(args) >= 1 && args[0] == "whoami" {
		return print(map[string]string{"url": "https://example.1password.com/", "user_type": "SERVICE_ACCOUNT"})
	}
	if len(args) < 2 {
		return 2
	}
	switch args[0] + " " + args[1] {
	case "vault list":
		return print(st.Vaults)
	case "item list":
		out := []opItem{}
		for id, it := range st.Items {
			if st.Vault[id] == flagv("--vault") && slices.Contains(it.Tags, flagv("--tags")) {
				out = append(out, *it) // fields included: the agent must drop them
			}
		}
		return print(out)
	case "item create", "item edit":
		var it opItem
		if err := json.Unmarshal([]byte(stdin), &it); err != nil {
			fmt.Fprintln(os.Stderr, "[ERROR] invalid JSON")
			return 1
		}
		id := ""
		if args[1] == "edit" {
			id = args[2]
			if _, ok := st.Items[id]; !ok {
				fmt.Fprintf(os.Stderr, "[ERROR] %q isn't an item in the %q vault\n", id, flagv("--vault"))
				return 1
			}
		} else {
			st.Next++
			id = fakeOPID(st.Next)
		}
		it.ID = id
		for _, t := range strings.Split(flagv("--tags"), ",") {
			if t != "" && !slices.Contains(it.Tags, t) {
				it.Tags = append(it.Tags, t)
			}
		}
		st.Items[id] = &it
		st.Vault[id] = flagv("--vault")
		st.save(path)
		return print(it)
	case "item get":
		it, ok := st.Items[args[2]]
		if !ok || st.Vault[args[2]] != flagv("--vault") {
			fmt.Fprintf(os.Stderr, "[ERROR] %q isn't an item in the %q vault\n", args[2], flagv("--vault"))
			return 1
		}
		return print(it)
	}
	return 2
}

const fakeSAToken = "ops_eyJzaWduSW5BZGRyZXNzIjoiZXhhbXBsZS4xcGFzc3dvcmQuY29tIn0.secretpart"

type opTestEnv struct {
	s     *server
	mux   *http.ServeMux
	state string
	log   string
}

func newOPTestEnv(t *testing.T, vaults ...opVault) *opTestEnv {
	t.Helper()
	installFake(t, "op")
	home := t.TempDir()
	t.Setenv("HOME", home) // a replaced token is written under $HOME
	dir := t.TempDir()
	env := &opTestEnv{state: filepath.Join(dir, "op.json"), log: filepath.Join(dir, "op.log")}
	t.Setenv("ZD_FAKE_OP_STATE", env.state)
	t.Setenv("ZD_FAKE_OP_LOG", env.log)
	t.Setenv("OP_CONNECT_HOST", "http://connect.invalid") // the agent's own OP_ settings are not passed on
	(&fakeOPState{Token: fakeSAToken, Vaults: vaults}).save(env.state)

	onePassMu.Lock()
	prev := onePass
	own := &onePassword{dir: filepath.Join(home, ".config", "zerodesk", "connectors")}
	onePass = own
	onePassMu.Unlock()
	oldPlan := opInstallPlanFor
	opInstallPlanFor = func() opInstallPlan { return opInstallPlan{kind: "apt", arch: "arm64"} }
	// registered after t.TempDir above, so it runs before the folders are
	// removed: a background save still writing there finishes first
	t.Cleanup(func() {
		own.waitSaves()
		onePassMu.Lock()
		onePass = prev
		onePassMu.Unlock()
		opInstallPlanFor = oldPlan
	})
	env.s = gatewayWithPeers(t)
	env.mux = gatewayMux(env.s)
	return env
}

func (e *opTestEnv) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

type opRun struct {
	Args  []string `json:"args"`
	Stdin string   `json:"stdin"`
	Token string   `json:"token"`
	Cache string   `json:"cache"`
}

func (e *opTestEnv) runs(t *testing.T) []opRun {
	t.Helper()
	b, _ := os.ReadFile(e.log)
	var out []opRun
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var r opRun
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func ownItem(t *testing.T, e *opTestEnv) *opItem {
	t.Helper()
	st := loadFakeOP(e.state)
	for _, it := range st.Items {
		if strings.HasPrefix(it.Title, opTitlePrefix+deviceHostname()) {
			return it
		}
	}
	return nil
}

func itemPassword(it *opItem) string {
	for _, f := range it.Fields {
		if f.Purpose == "PASSWORD" {
			return f.Value
		}
	}
	return ""
}

var vaultA = opVault{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaa", Name: "Devices"}
var vaultB = opVault{ID: "bbbbbbbbbbbbbbbbbbbbbbbbbb", Name: "Private"}

func TestOnePasswordSetupSavesThisDevicesToken(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	var st opStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.Connected || st.Account != "example.1password.com" || st.Vault == nil || st.Vault.ID != vaultA.ID || st.SavedAt == "" || st.SaveError != "" {
		t.Fatalf("status %+v", st)
	}
	if strings.Contains(rec.Body.String(), fakeSAToken) || strings.Contains(rec.Body.String(), "devicetoken123") {
		t.Fatal("a secret went back to the browser")
	}
	it := ownItem(t, e)
	if it == nil || itemPassword(it) != "devicetoken123" || it.Category != "LOGIN" || !slices.Contains(it.Tags, opItemTag) {
		t.Fatalf("item %+v", it)
	}
	// the stored service account token is readable by this user only
	fi, err := os.Stat(connector1P().path())
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("connector file: %v %v", fi, err)
	}
	// secrets only in the environment and on stdin, never on argv; no cache daemon
	runs := e.runs(t)
	if len(runs) < 3 {
		t.Fatalf("op ran %d times", len(runs))
	}
	created := false
	for _, r := range runs {
		for _, a := range r.Args {
			if strings.Contains(a, fakeSAToken) || strings.Contains(a, "devicetoken123") {
				t.Fatalf("a secret on op's command line: %q", r.Args)
			}
		}
		if r.Token != fakeSAToken || r.Cache != "false" {
			t.Fatalf("op env: token %v cache %q", r.Token == fakeSAToken, r.Cache)
		}
		if slices.Equal(r.Args[:2], []string{"item", "create"}) {
			created = strings.Contains(r.Stdin, "devicetoken123")
		}
	}
	if !created {
		t.Fatal("the token did not reach op through stdin")
	}

	// GET never hands out the token either
	get := e.do(t, "GET", "/api/connectors/1password", "")
	if strings.Contains(get.Body.String(), "ops_") {
		t.Fatalf("status leaks: %s", get.Body)
	}
}

func TestOnePasswordUpdatesItemWhenTokenIsReplaced(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	if rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	first := ownItem(t, e)
	rec := e.do(t, "POST", "/api/sessions/reset", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reset: %d %s", rec.Code, rec.Body)
	}
	e.s.tokenMu.RLock()
	newTok := e.s.token
	e.s.tokenMu.RUnlock()
	if newTok == "devicetoken123" {
		t.Fatal("token not replaced")
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		it := ownItem(t, e)
		if it != nil && itemPassword(it) == newTok {
			if it.ID != first.ID {
				t.Fatal("a second item instead of an update")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the item still holds the old token")
		}
		time.Sleep(50 * time.Millisecond)
	}
	edited := false
	for _, r := range e.runs(t) {
		if len(r.Args) > 2 && r.Args[0] == "item" && r.Args[1] == "edit" && r.Args[2] == first.ID {
			edited = true
			for _, a := range r.Args {
				if strings.Contains(a, newTok) {
					t.Fatal("the new token on op's command line")
				}
			}
		}
	}
	if !edited {
		t.Fatal("op item edit was not used")
	}
}

func TestOnePasswordDeletedItemIsCreatedAgain(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`)
	st := loadFakeOP(e.state)
	for id := range st.Items {
		delete(st.Items, id)
	}
	st.save(e.state)
	rec := e.do(t, "POST", "/api/connectors/1password/save", "")
	var s opStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	if rec.Code != http.StatusOK || s.SaveError != "" || ownItem(t, e) == nil {
		t.Fatalf("save after delete: %d %s", rec.Code, rec.Body)
	}
}

func TestOnePasswordVaultChoiceAndValidation(t *testing.T) {
	e := newOPTestEnv(t, vaultA, vaultB)
	rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`)
	var st opStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Vault != nil || len(st.Vaults) != 2 || ownItem(t, e) != nil {
		t.Fatalf("two vaults: none chosen yet, nothing saved: %s", rec.Body)
	}
	before := len(e.runs(t))
	for _, bad := range []string{`{"vault_id":"../../etc"}`, `{"vault_id":"--vault=x"}`, `{"vault_id":"AAAAAAAAAAAAAAAAAAAAAAAAAA"}`, `{}`} {
		if r := e.do(t, "PUT", "/api/connectors/1password/vault", bad); r.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, r.Code)
		}
	}
	if r := e.do(t, "PUT", "/api/connectors/1password/vault", `{"vault_id":"cccccccccccccccccccccccccc"}`); r.Code != http.StatusNotFound {
		t.Errorf("unknown vault: %d %s", r.Code, r.Body)
	}
	if n := len(e.runs(t)); n != before+1 { // only the vault list for the unknown one
		t.Fatalf("op ran for refused input (%d runs)", n-before)
	}
	if r := e.do(t, "PUT", "/api/connectors/1password/vault", `{"vault_id":"`+vaultB.ID+`"}`); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"name":"Private"`) {
		t.Fatalf("choose: %d %s", r.Code, r.Body)
	}
	if loadFakeOP(e.state).Vault[ownItem(t, e).ID] != vaultB.ID {
		t.Fatal("saved in the wrong vault")
	}
	// tokens that are not service account tokens never reach op
	before = len(e.runs(t))
	for _, bad := range []string{`{"token":"devicetoken"}`, `{"token":"ops_short"}`, `{"token":"ops_` + strings.Repeat("a", 40) + `\nX=1"}`} {
		if r := e.do(t, "PUT", "/api/connectors/1password", bad); r.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, r.Code)
		}
	}
	if len(e.runs(t)) != before {
		t.Fatal("op ran for a refused token")
	}
	// a wrong token: op refuses, the page gets a code
	if r := e.do(t, "PUT", "/api/connectors/1password", `{"token":"ops_`+strings.Repeat("b", 40)+`"}`); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), `"code":"op_token"`) {
		t.Fatalf("wrong token: %d %s", r.Code, r.Body)
	}
}

func TestOnePasswordListsAndConnectsDevicesWithoutTokens(t *testing.T) {
	peerSrv, _ := fakePeer(t, "peertoken")
	e := newOPTestEnv(t, vaultA)
	e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`)
	st := loadFakeOP(e.state)
	other := &opItem{ID: "oooooooooooooooooooooooooo", Title: opTitlePrefix + "linuxbox", Category: "LOGIN", Tags: []string{opItemTag},
		URLs:   []opURL{{Href: "http://203.0.113.9:8686"}, {Href: peerSrv.URL, Primary: true}, {Href: "javascript:alert(1)"}},
		Fields: []opField{{ID: "password", Type: "CONCEALED", Purpose: "PASSWORD", Label: "password", Value: "peertoken"}}}
	untagged := &opItem{ID: "uuuuuuuuuuuuuuuuuuuuuuuuuu", Title: "Bank", Category: "LOGIN", Tags: []string{"other"}, URLs: []opURL{{Href: "https://bank.example"}},
		Fields: []opField{{ID: "password", Purpose: "PASSWORD", Value: "bankpw"}}}
	st.Items[other.ID], st.Vault[other.ID] = other, vaultA.ID
	st.Items[untagged.ID], st.Vault[untagged.ID] = untagged, vaultA.ID
	st.save(e.state)

	rec := e.do(t, "GET", "/api/connectors/1password/devices", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("devices: %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if strings.Contains(body, "peertoken") || strings.Contains(body, "devicetoken123") || strings.Contains(body, "bankpw") || strings.Contains(body, "Bank") {
		t.Fatalf("devices leaks: %s", body)
	}
	var list []opDevice
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 1 || list[0].ID != other.ID || list[0].Name != "linuxbox" || list[0].URLs[0] != peerSrv.URL || slices.Contains(list[0].URLs, "javascript:alert(1)") {
		t.Fatalf("list %+v (this device's own item must not be listed)", list)
	}

	for _, bad := range []string{`{"item_id":"x"}`, `{"item_id":"--reveal"}`, `{"item_id":"` + other.ID + `","url":"http://192.168.9.9:8686"}`} {
		if r := e.do(t, "POST", "/api/connectors/1password/connect", bad); r.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", bad, r.Code, r.Body)
		}
	}
	// an item without the tag is not a device, whatever its id
	if r := e.do(t, "POST", "/api/connectors/1password/connect", `{"item_id":"`+untagged.ID+`"}`); r.Code != http.StatusNotFound {
		t.Fatalf("untagged: %d %s", r.Code, r.Body)
	}
	// the public plain-HTTP address in the item is refused like a typed one
	if r := e.do(t, "POST", "/api/connectors/1password/connect", `{"item_id":"`+other.ID+`","url":"http://203.0.113.9:8686"}`); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), `"code":"public_http"`) {
		t.Fatalf("public http: %d %s", r.Code, r.Body)
	}
	conn := e.do(t, "POST", "/api/connectors/1password/connect", `{"item_id":"`+other.ID+`"}`)
	if conn.Code != http.StatusOK || strings.Contains(conn.Body.String(), "peertoken") {
		t.Fatalf("connect: %d %s", conn.Code, conn.Body)
	}
	peers := e.s.peers.all()
	if len(peers) != 1 || peers[0].Token != "peertoken" || peers[0].URL != peerSrv.URL || peers[0].Name != "linuxbox" {
		t.Fatalf("stored %+v", peers)
	}
	for _, r := range e.runs(t) {
		for _, a := range r.Args {
			if strings.Contains(a, "peertoken") {
				t.Fatal("a token on op's command line")
			}
		}
	}
}

func TestOnePasswordDisconnectAndMissingCLI(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`)
	if r := e.do(t, "DELETE", "/api/connectors/1password", ""); r.Code != http.StatusOK || strings.Contains(r.Body.String(), `"connected":true`) {
		t.Fatalf("disconnect: %d %s", r.Code, r.Body)
	}
	if _, err := os.Stat(connector1P().path()); !os.IsNotExist(err) {
		t.Fatal("the token file is still there")
	}
	if r := e.do(t, "GET", "/api/connectors/1password/devices", ""); r.Code != http.StatusConflict {
		t.Fatalf("devices when disconnected: %d", r.Code)
	}
	t.Setenv("PATH", t.TempDir())
	r := e.do(t, "GET", "/api/connectors/1password", "")
	if !strings.Contains(r.Body.String(), `"installed":false`) || !strings.Contains(r.Body.String(), `"install":"apt"`) {
		t.Fatalf("status without op: %s", r.Body)
	}
	if r := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), `"code":"op_missing"`) {
		t.Fatalf("connect without op: %d %s", r.Code, r.Body)
	}
}

// ---- the signing key ----

func TestOnePasswordSigningKeyFingerprint(t *testing.T) {
	old := opFetch
	t.Cleanup(func() { opFetch = old })
	opFetch = func(context.Context, string, int64) ([]byte, error) { return []byte(onePasswordKeyASC), nil }
	_, bin, err := fetchOPKey(context.Background())
	if err != nil || len(bin) < 500 {
		t.Fatalf("the published key: %v", err)
	}
	// another key (here: the same bytes with one changed) is refused
	tampered := []byte(onePasswordKeyASC)
	i := strings.Index(onePasswordKeyASC, "mQINBF") + 20
	if tampered[i] == 'A' {
		tampered[i] = 'B'
	} else {
		tampered[i] = 'A'
	}
	opFetch = func(context.Context, string, int64) ([]byte, error) { return tampered, nil }
	if _, _, err := fetchOPKey(context.Background()); err == nil {
		t.Fatal("a key with another fingerprint was accepted")
	}
	opFetch = func(context.Context, string, int64) ([]byte, error) { return []byte("<html>not a key</html>"), nil }
	if _, _, err := fetchOPKey(context.Background()); err == nil {
		t.Fatal("a web page was accepted as the key")
	}
}

func TestOPInstallUnsupportedLinksToDownload(t *testing.T) {
	e := newOPTestEnv(t)
	t.Setenv("PATH", t.TempDir())
	opInstallPlanFor = func() opInstallPlan { return opInstallPlan{} }
	r := e.do(t, "POST", "/api/connectors/1password/install", `{}`)
	if r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), opDownloadPage) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestOPRPMRepoMatchesOfficialInstructions(t *testing.T) {
	path, c := opRPMRepo("dnf")
	if path != "/etc/yum.repos.d/1password.repo" || !strings.Contains(c, "baseurl=https://downloads.1password.com/linux/rpm/stable/$basearch") || !strings.Contains(c, "repo_gpgcheck=1") || !strings.Contains(c, "gpgcheck=1") {
		t.Fatalf("%s\n%s", path, c)
	}
	if p, _ := opRPMRepo("zypper"); p != "/etc/zypp/repos.d/1password.repo" {
		t.Fatal(p)
	}
}

// onePasswordKeyASC is 1Password's signing key as published at
// https://downloads.1password.com/linux/keys/1password.asc (fingerprint
// 3FEF 9748 469A DBE1 5DA7 CA80 AC2D 6274 2012 EA22).
const onePasswordKeyASC = `-----BEGIN PGP PUBLIC KEY BLOCK-----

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
P4I7jHwe0BN3iNAG1nKbGg==
=+LeX
-----END PGP PUBLIC KEY BLOCK-----
`

// Two devices of the same name share the vault: each keeps its own item,
// found by its device tag, never by the title they share.
func TestOnePasswordSameNameDevicesKeepTheirOwnItems(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	st := loadFakeOP(e.state)
	other := fakeOPID(90)
	st.Items[other] = &opItem{ID: other, Title: opTitlePrefix + deviceHostname(), Category: "LOGIN",
		Tags:   []string{opItemTag, opDeviceTagPrefix + "dev_0123456789abcdef0123"},
		URLs:   []opURL{{Label: "website", Primary: true, Href: "http://192.168.1.77:8686"}},
		Fields: []opField{{ID: "password", Purpose: "PASSWORD", Value: "othertoken"}}}
	st.Vault[other] = vaultA.ID
	st.save(e.state)

	if rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	mine := e.s.opDeviceTag()
	st = loadFakeOP(e.state)
	if got := itemPassword(st.Items[other]); got != "othertoken" {
		t.Fatalf("the other device's item now holds %q", got)
	}
	var own []*opItem
	for _, it := range st.Items {
		if slices.Contains(it.Tags, mine) {
			own = append(own, it)
		}
	}
	if len(own) != 1 || own[0].ID == other || itemPassword(own[0]) != "devicetoken123" {
		t.Fatalf("own items %+v", own)
	}
	// the other device is listed, this one is not
	rec := e.do(t, "GET", "/api/connectors/1password/devices", "")
	var devs []opDevice
	_ = json.Unmarshal(rec.Body.Bytes(), &devs)
	if len(devs) != 1 || devs[0].ID != other {
		t.Fatalf("devices %s", rec.Body)
	}

	// connected again after Disconnect: the same item, found by the tag
	e.do(t, "DELETE", "/api/connectors/1password", "")
	if rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("connect again: %d %s", rec.Code, rec.Body)
	}
	st = loadFakeOP(e.state)
	if len(st.Items) != 2 || itemPassword(st.Items[other]) != "othertoken" {
		t.Fatalf("after connecting again: %d items", len(st.Items))
	}
}

// The saved addresses are ones a device may connect at: the secure address
// first, then http:// on local IPv4 and IPv6 addresses this ZeroDesk listens
// on; no http:// address on the Internet (it would be refused).
func TestOnePasswordSavesUsableAddresses(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	old := opLocalAddrs
	t.Cleanup(func() { opLocalAddrs = old })
	opLocalAddrs = func() []net.IP {
		return []net.IP{net.ParseIP("203.0.113.5"), net.ParseIP("fd12:3456::5"), net.ParseIP("2001:db8::5"), net.ParseIP("fe80::5")}
	}
	if rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	it := ownItem(t, e)
	var urls []string
	for _, u := range it.URLs {
		urls = append(urls, u.Href)
	}
	// (a CardputerZero adds its name.local after these)
	if len(urls) == 0 || urls[0] != "http://[fd12:3456::5]:8686" || slices.ContainsFunc(urls, func(u string) bool {
		return strings.Contains(u, "203.0.113.5") || strings.Contains(u, "2001:db8") || strings.Contains(u, "fe80")
	}) {
		t.Fatalf("saved %q", urls)
	}

	v := httpsView{Ready: true, Host: "a1b2.dev.zerodesk.cloud", Port: 8686, Names: map[string]string{"192.168.1.20": "c0a80114.a1b2.dev.zerodesk.cloud"},
		URLs: []string{"https://a1b2.dev.zerodesk.cloud:8686/", "https://c0a80114.a1b2.dev.zerodesk.cloud:8686/"}}
	sv := serving{Main: "192.168.1.20:8686"}
	got := ownURLsFrom(v, sv, []net.IP{net.ParseIP("192.168.1.20"), net.ParseIP("10.0.0.9")}, "")
	want := []string{"https://a1b2.dev.zerodesk.cloud:8686", "https://c0a80114.a1b2.dev.zerodesk.cloud:8686", "http://192.168.1.20:8686"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q (10.0.0.9: not listened on)", got, want)
	}
	if got := ownURLsFrom(httpsView{}, serving{Main: ":8686", Also: "0.0.0.0:80"}, nil, "CardputerZero.local"); !slices.Equal(got, []string{"http://cardputerzero.local"}) {
		t.Fatalf("cp0 name: %q", got)
	}
}

// The 1Password key is imported only as the one checked key: another
// primary key in the same download, or a second armored block after it, is
// not passed on to apt's keyring or rpm's trust store.
func TestOnePasswordSigningKeyHoldsOnlyThatKey(t *testing.T) {
	old := opFetch
	t.Cleanup(func() { opFetch = old })
	good, err := dearmorPGP([]byte(onePasswordKeyASC))
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(filepath.Join("testdata", "connectors", "tailscale.noarmor.gpg"))
	if err != nil {
		t.Fatal(err)
	}
	// one download with two primary keys, 1Password's first
	opFetch = func(context.Context, string, int64) ([]byte, error) {
		return armorPGP(append(append([]byte{}, good...), other...)), nil
	}
	if _, _, err := fetchOPKey(t.Context()); err == nil {
		t.Fatal("a download with a second primary key was accepted")
	}
	// 1Password's block, then another armored block in the same file
	opFetch = func(context.Context, string, int64) ([]byte, error) {
		return append([]byte(onePasswordKeyASC+"\n"), armorPGP(other)...), nil
	}
	armored, bin, err := fetchOPKey(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(armored), "BEGIN PGP PUBLIC KEY BLOCK"); n != 1 || !bytes.Equal(bin, good) {
		t.Fatalf("%d armored blocks passed on", n)
	}
	if back, err := dearmorPGP(armored); err != nil || !bytes.Equal(back, good) {
		t.Fatalf("the armored key is not the checked one: %v", err)
	}
}

// When the secure address or the local addresses change, the item gets the
// new addresses; nothing is written when they did not change.
func TestOnePasswordAddressesFollowChanges(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	old := opLocalAddrs
	t.Cleanup(func() { opLocalAddrs = old })
	opLocalAddrs = func() []net.IP { return []net.IP{net.ParseIP("fd12:3456::5")} }
	if rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	calls := func() int {
		b, _ := os.ReadFile(e.log)
		return strings.Count(string(b), "\n")
	}
	before := calls()
	e.s.addressesChanged() // same addresses: no call to op
	time.Sleep(300 * time.Millisecond)
	if n := calls(); n != before {
		t.Fatalf("unchanged addresses: %d op calls", n-before)
	}
	opLocalAddrs = func() []net.IP { return []net.IP{net.ParseIP("fd12:3456::6")} }
	e.s.addressesChanged()
	for end := time.Now().Add(10 * time.Second); ; {
		it := ownItem(t, e)
		if it != nil && slices.ContainsFunc(it.URLs, func(u opURL) bool { return strings.Contains(u.Href, "fd12:3456::6") }) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the new address was not saved: %+v", it)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A background save writes the config file after op answered. A test that
// returns once 1Password has the item still ends cleanly: the save is
// waited for before the test's folders are removed (here the write comes
// 300 ms after op's answer, so without the wait it fails: the folder is
// gone, or the removal finds it not empty). The test counts the save done
// only once the config on disk names the saved item.
func TestOnePasswordBackgroundSaveEndsWithTheTest(t *testing.T) {
	prevSaved, prevRecorded := opSaved, opRecorded
	t.Cleanup(func() { opSaved, opRecorded = prevSaved, prevRecorded })
	var recorded atomic.Bool
	t.Run("save", func(t *testing.T) {
		e := newOPTestEnv(t, vaultA)
		old := opLocalAddrs
		t.Cleanup(func() { opLocalAddrs = old })
		opLocalAddrs = func() []net.IP { return []net.IP{net.ParseIP("fd12:3456::5")} }
		if rec := e.do(t, "PUT", "/api/connectors/1password", `{"token":"`+fakeSAToken+`"}`); rec.Code != http.StatusOK {
			t.Fatalf("connect: %d %s", rec.Code, rec.Body)
		}
		it := ownItem(t, e)
		if it == nil {
			t.Fatal("no item after connecting")
		}
		path := connector1P().path()
		answered := make(chan struct{})
		opSaved = func() {
			close(answered)
			time.Sleep(300 * time.Millisecond)
		}
		opRecorded = func() {
			var c opConfig
			if readJSON(path, &c) && c.ItemID == it.ID && c.SavedAt != "" {
				recorded.Store(true)
			}
		}
		opLocalAddrs = func() []net.IP { return []net.IP{net.ParseIP("fd12:3456::6")} }
		e.s.addressesChanged()
		select {
		case <-answered:
		case <-time.After(10 * time.Second):
			t.Fatal("no save")
		}
	})
	if !recorded.Load() {
		t.Fatal("the test ended before the background save recorded the item on disk")
	}
}

// rememberItem makes the connector remember id as this device's item, the
// way a build before device tags could have (two devices of the same name
// found the same item by its title).
func rememberItem(t *testing.T, id string) {
	t.Helper()
	o := connector1P()
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.storeLocked(opConfig{Token: fakeSAToken, Account: "example.1password.com", VaultID: vaultA.ID, VaultName: vaultA.Name, ItemID: id}); err != nil {
		t.Fatal(err)
	}
}

func (e *opTestEnv) addItem(t *testing.T, id, password string, tags ...string) {
	t.Helper()
	st := loadFakeOP(e.state)
	st.Items[id] = &opItem{ID: id, Title: opTitlePrefix + deviceHostname(), Category: "LOGIN", Tags: append([]string{opItemTag}, tags...),
		URLs:   []opURL{{Label: "website", Primary: true, Href: "http://192.168.1.77:8686"}},
		Fields: []opField{{ID: "password", Type: "CONCEALED", Purpose: "PASSWORD", Label: "password", Value: password}}}
	st.Vault[id] = vaultA.ID
	st.save(e.state)
}

func (e *opTestEnv) wrote(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range e.runs(t) {
		if len(r.Args) >= 2 && r.Args[0] == "item" && (r.Args[1] == "edit" || r.Args[1] == "create") {
			out = append(out, strings.Join(r.Args[:min(3, len(r.Args))], " "))
		}
	}
	return out
}

// The remembered item ID is another device's (it carries that device's
// tag): when the list fails, whose it is cannot be checked, and nothing is
// written; when the list answers, this device saves an item of its own and
// lists the other device's.
func TestOnePasswordRememberedItemOfAnotherDeviceIsNotEdited(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	other := fakeOPID(91)
	e.addItem(t, other, "othertoken", opDeviceTagPrefix+"dev_0123456789abcdef0123")
	rememberItem(t, other)

	t.Setenv("ZD_FAKE_OP_FAIL", "item list")
	rec := e.do(t, "POST", "/api/connectors/1password/save", "")
	var st opStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != http.StatusOK || st.SaveError == "" {
		t.Fatalf("save with the list failing: %d %s", rec.Code, rec.Body)
	}
	if w := e.wrote(t); len(w) != 0 {
		t.Fatalf("written without knowing whose the item is: %q", w)
	}
	if got := itemPassword(loadFakeOP(e.state).Items[other]); got != "othertoken" {
		t.Fatalf("the other device's item now holds %q", got)
	}

	// the remembered item is still the other device's to list and connect
	t.Setenv("ZD_FAKE_OP_FAIL", "")
	devs := e.do(t, "GET", "/api/connectors/1password/devices", "")
	if !strings.Contains(devs.Body.String(), other) {
		t.Fatalf("the other device is not listed: %s", devs.Body)
	}

	rec = e.do(t, "POST", "/api/connectors/1password/save", "")
	st = opStatus{}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.SaveError != "" {
		t.Fatalf("save: %s", rec.Body)
	}
	fs := loadFakeOP(e.state)
	if got := itemPassword(fs.Items[other]); got != "othertoken" {
		t.Fatalf("the other device's item now holds %q", got)
	}
	c, _ := connector1P().load()
	own := fs.Items[c.ItemID]
	if c.ItemID == other || own == nil || itemPassword(own) != "devicetoken123" || !slices.Contains(own.Tags, e.s.opDeviceTag()) {
		t.Fatalf("own item %q: %+v", c.ItemID, own)
	}
}

// An item saved before items were tagged carries no device tag: it is
// edited only when it holds this device's token; one that holds another
// device's token (both devices remembered it) is left as it is.
func TestOnePasswordUntaggedRememberedItemNeedsThisDevicesToken(t *testing.T) {
	e := newOPTestEnv(t, vaultA)
	shared := fakeOPID(92)
	e.addItem(t, shared, "othertoken")
	rememberItem(t, shared)
	rec := e.do(t, "POST", "/api/connectors/1password/save", "")
	var st opStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	fs := loadFakeOP(e.state)
	if st.SaveError != "" || itemPassword(fs.Items[shared]) != "othertoken" || len(fs.Items) != 2 {
		t.Fatalf("another device's untagged item: %s, %d items, it holds %q", rec.Body, len(fs.Items), itemPassword(fs.Items[shared]))
	}

	e = newOPTestEnv(t, vaultA) // a device that saved its item before items were tagged
	mineOld := fakeOPID(93)
	e.addItem(t, mineOld, "devicetoken123")
	rememberItem(t, mineOld)
	before := len(loadFakeOP(e.state).Items)
	e.do(t, "POST", "/api/connectors/1password/save", "")
	fs = loadFakeOP(e.state)
	if len(fs.Items) != before || !slices.Contains(fs.Items[mineOld].Tags, e.s.opDeviceTag()) {
		t.Fatalf("this device's untagged item was not taken over: %d items, tags %q", len(fs.Items), fs.Items[mineOld].Tags)
	}
	for _, r := range e.runs(t) {
		for _, a := range r.Args {
			if strings.Contains(a, "devicetoken123") || strings.Contains(a, "othertoken") {
				t.Fatalf("a token on op's command line: %q", r.Args)
			}
		}
	}
}

// Each HTTPS address is saved with its own port, as the secure address
// computes them: the public name with the router's forwarded port, local
// names with ZeroDesk's, 443 written out.
func TestOnePasswordHTTPSAddressesKeepTheirOwnPorts(t *testing.T) {
	v := httpsView{Ready: true, Host: "pub.a1b2.zerodesk.cloud", Port: 4443,
		Names: map[string]string{"192.168.1.20": "c0a80114.a1b2.zerodesk.cloud", "100.101.102.103": "100-101-102-103.a1b2.zerodesk.cloud"},
		URLs: []string{"https://pub.a1b2.zerodesk.cloud:4443/", "https://c0a80114.a1b2.zerodesk.cloud:8686/",
			"https://100-101-102-103.a1b2.zerodesk.cloud/", "javascript:alert(1)", "http://plain.example/"}}
	got := ownURLsFrom(v, serving{}, nil, "")
	want := []string{"https://pub.a1b2.zerodesk.cloud:4443", "https://c0a80114.a1b2.zerodesk.cloud:8686", "https://100-101-102-103.a1b2.zerodesk.cloud:443"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
