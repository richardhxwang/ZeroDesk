package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Leaving a mode: the device's names at the service or under the domain it
// leaves are removed. What that needs (the service's URL and the device's
// secret, or the zone and its Cloudflare token) is kept in cleanup.json
// (0600) until the removal succeeds, so a failure is retried and reported
// instead of losing the only credential that can still remove the records:
// switching from one own domain to another overwrote the token before the
// old zone was cleaned.
//
// The running service, Settings and `zerodesk -https` share these files;
// state.lock (flock) keeps their changes apart.

const (
	cleanupFile    = "cleanup.json"
	cleanupGiveUp  = 7 * 24 * time.Hour
	cleanupBackoff = time.Hour // longest wait between two tries
)

type cleanupTask struct {
	Kind    string    `json:"kind"` // "service" or "domain"
	ID      string    `json:"id"`
	Server  string    `json:"server,omitempty"`
	Secret  string    `json:"secret,omitempty"`
	Domain  string    `json:"domain,omitempty"`
	Token   string    `json:"token,omitempty"`
	Since   time.Time `json:"since"`
	Tries   int       `json:"tries,omitempty"`
	NextTry time.Time `json:"next_try,omitempty"`
	Error   string    `json:"error,omitempty"`
}

// what names the place the names are removed from: the service's host or
// the zone.
func (t cleanupTask) what() string {
	if t.Kind == "domain" {
		return t.Domain
	}
	if u, err := url.Parse(t.Server); err == nil && u.Host != "" {
		return u.Host
	}
	return t.Server
}

func (t cleanupTask) same(o cleanupTask) bool {
	return t.Kind == o.Kind && t.ID == o.ID && t.Server == o.Server && t.Domain == o.Domain
}

// cleanupView is what Settings and the CLI show of a removal still to do.
type cleanupView struct {
	What  string `json:"what"`
	Error string `json:"error,omitempty"`
}

// lockHTTPS serialises changes to the identity and cleanup files with the
// other processes (flock on state.lock). The returned func unlocks.
func lockHTTPS(dir string) func() {
	_ = os.MkdirAll(dir, 0o700)
	f, err := os.OpenFile(filepath.Join(dir, "state.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return func() {}
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}

func readCleanups(dir string) []cleanupTask {
	var list []cleanupTask
	readJSON(filepath.Join(dir, cleanupFile), &list)
	return list
}

func writeCleanups(dir string, list []cleanupTask) error {
	if len(list) == 0 {
		err := os.Remove(filepath.Join(dir, cleanupFile))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return saveJSON(filepath.Join(dir, cleanupFile), list)
}

func pendingCleanups(dir string) []cleanupView {
	out := []cleanupView{}
	for _, t := range readCleanups(dir) {
		out = append(out, cleanupView{What: t.what(), Error: t.Error})
	}
	return out
}

// queueStaleLocked records the removals the identity in device.json needs
// for settings set, with the credentials on disk now. It reports whether
// the identity belongs to another mode. Call it with state.lock held, and
// before the Cloudflare token is replaced.
func queueStaleLocked(dir string, set httpsSettings, now time.Time) (bool, error) {
	var id httpsIdentity
	if !readJSON(filepath.Join(dir, "device.json"), &id) || !validHTTPSID(id.ID) {
		return false, nil
	}
	staleService := id.Server != "" && id.Server != set.apiBase()
	staleDomain := id.Domain != "" && (set.Mode != httpsModeDomain || id.Domain != set.Domain)
	if !staleService && !staleDomain {
		// the device stays where it is (a change that was undone before it
		// was applied): nothing of this identity is to be removed
		list := readCleanups(dir)
		keep := list[:0:0]
		for _, t := range list {
			if t.ID != id.ID {
				keep = append(keep, t)
			}
		}
		if len(keep) != len(list) {
			return false, writeCleanups(dir, keep)
		}
		return false, nil
	}
	var add []cleanupTask
	if staleService {
		add = append(add, cleanupTask{Kind: "service", ID: id.ID, Server: id.Server, Secret: id.Secret, Since: now})
	}
	if staleDomain {
		tok := ""
		if b, err := os.ReadFile(filepath.Join(dir, "cloudflare-token")); err == nil {
			tok = strings.TrimSpace(string(b))
		}
		if tok != "" {
			add = append(add, cleanupTask{Kind: "domain", ID: id.ID, Domain: id.Domain, Token: tok, Since: now})
		} else {
			log.Printf("https: no Cloudflare token to remove this device's records under %s", id.Domain)
		}
	}
	list := readCleanups(dir)
	for _, t := range add {
		known := false
		for _, o := range list {
			if o.same(t) {
				known = true // the first one keeps its credentials
			}
		}
		if !known {
			list = append(list, t)
		}
	}
	return true, writeCleanups(dir, list)
}

// reconcile removes what belongs to another mode: it records the removal
// of the device's names at the service or under the domain it left
// (cleanup.json), deletes the files for that identity, then tries the
// removals at once. After that, Off contacts nothing but what is still to
// be removed.
func (m *httpsManager) reconcile(ctx context.Context, set httpsSettings) {
	now := m.now()
	unlock := lockHTTPS(m.dir)
	stale, err := queueStaleLocked(m.dir, set, now)
	if err != nil {
		// without the record the credentials would be lost: keep the
		// identity and try again at the next step
		unlock()
		log.Printf("https: cannot record what to remove: %v", err)
		m.setErr(err)
		return
	}
	var id httpsIdentity
	hasID := readJSON(filepath.Join(m.dir, "device.json"), &id)
	if stale {
		for _, f := range []string{"device.json", "state.json", "cert.pem"} {
			_ = os.Remove(filepath.Join(m.dir, f))
		}
	} else if !hasID && set.Mode == httpsModeOff {
		// left over from a process that was still working when the mode
		// changed
		for _, f := range []string{"state.json", "cert.pem"} {
			_ = os.Remove(filepath.Join(m.dir, f))
		}
	}
	if set.Mode != httpsModeDomain {
		_ = os.Remove(filepath.Join(m.dir, "cloudflare-token"))
	}
	unlock()
	if stale {
		m.changed()
	}
	m.runCleanups(ctx, now, stale)
}

// runCleanups tries the removals that are due (all of them with force) and
// returns what it removed and what is left.
func (m *httpsManager) runCleanups(ctx context.Context, now time.Time, force bool) (done []string, left []cleanupView) {
	unlock := lockHTTPS(m.dir)
	defer unlock()
	list := readCleanups(m.dir)
	if len(list) == 0 {
		return nil, []cleanupView{}
	}
	var cur httpsIdentity
	readJSON(filepath.Join(m.dir, "device.json"), &cur)
	var keep []cleanupTask
	for _, t := range list {
		// still this device's identity: reconcile removes it first
		if t.ID == cur.ID || !force && now.Before(t.NextTry) {
			keep = append(keep, t)
			continue
		}
		err := m.cleanupOne(ctx, t)
		if err == nil {
			log.Printf("https: removed this device's names from %s", t.what())
			done = append(done, t.what())
			m.mu.Lock()
			m.removed = append(m.removed, removal{t.what(), now})
			m.mu.Unlock()
			continue
		}
		if now.Sub(t.Since) >= cleanupGiveUp {
			log.Printf("https: giving up removing this device's names from %s after %d tries: %v", t.what(), t.Tries+1, err)
			continue
		}
		log.Printf("https: removing this device's names from %s: %v", t.what(), err)
		t.Tries++
		t.Error = err.Error()
		t.NextTry = now.Add(min(time.Minute<<min(t.Tries-1, 6), cleanupBackoff))
		keep = append(keep, t)
	}
	if err := writeCleanups(m.dir, keep); err != nil {
		log.Printf("https: cannot save what is still to remove: %v", err)
	}
	left = []cleanupView{}
	for _, t := range keep {
		left = append(left, cleanupView{What: t.what(), Error: t.Error})
	}
	return done, left
}

func (m *httpsManager) cleanupOne(ctx context.Context, t cleanupTask) error {
	switch t.Kind {
	case "service":
		dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		err := m.newService(t.Server).Delete(dctx, t.ID, t.Secret)
		if s := apiStatus(err); s == 401 || s == 404 {
			return nil // the service no longer knows this device
		}
		return err
	case "domain":
		ds, err := m.newDomain(t.Domain, t.Token)
		if err != nil {
			return err
		}
		dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return ds.SyncRecords(dctx, t.ID, t.Domain, nil)
	}
	return nil // unknown: nothing this version can do
}

// ---- `zerodesk -https` and the running service ----
//
// The CLI saves the settings, then asks the running service to apply them
// at once (apply.json) and waits for its answer (applied.json). Without an
// answer (the service is not running, or busy), it applies them itself.

const (
	applyRequestFile = "apply.json"
	applyAnswerFile  = "applied.json"
)

// removal is a removal the running service made, kept for its answer to
// the command line.
type removal struct {
	what string
	at   time.Time
}

type applyRequest struct {
	Nonce string `json:"nonce"`
}

type applyAnswer struct {
	Nonce   string        `json:"nonce"`
	Mode    string        `json:"mode"`
	Removed []string      `json:"removed"`
	Left    []cleanupView `json:"left"`
}

func readApplyRequest(dir string) string {
	var r applyRequest
	readJSON(filepath.Join(dir, applyRequestFile), &r)
	return r.Nonce
}

// watchApplyRequests wakes the manager when the CLI asks for a change.
func (m *httpsManager) watchApplyRequests(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n := readApplyRequest(m.dir); n != "" && n != m.answeredNonce() {
				m.wake()
			}
		}
	}
}

func (m *httpsManager) answeredNonce() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastApply
}

// answerApplyRequest runs (in step, after reconcile) when the CLI asked:
// every pending removal is tried at once and the outcome written down.
func (m *httpsManager) answerApplyRequest(ctx context.Context, set httpsSettings) {
	n := readApplyRequest(m.dir)
	if n == "" || n == m.answeredNonce() {
		return
	}
	now := m.now()
	_, left := m.runCleanups(ctx, now, true)
	ans := applyAnswer{Nonce: n, Mode: set.Mode, Removed: []string{}, Left: left}
	// what this step and the change just before it removed
	m.mu.Lock()
	for _, r := range m.removed {
		if now.Sub(r.at) < 2*time.Minute {
			ans.Removed = append(ans.Removed, r.what)
		}
	}
	m.removed = nil
	m.mu.Unlock()
	if err := saveJSON(filepath.Join(m.dir, applyAnswerFile), ans); err != nil {
		log.Printf("https: cannot answer the command line: %v", err)
		return
	}
	m.mu.Lock()
	m.lastApply = n
	m.mu.Unlock()
}

// askServiceToApply writes a request and waits up to wait for the running
// service's answer.
func askServiceToApply(dir string, wait time.Duration) (applyAnswer, bool) {
	n := randomHex(8)
	if err := saveJSON(filepath.Join(dir, applyRequestFile), applyRequest{Nonce: n}); err != nil {
		return applyAnswer{}, false
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		var ans applyAnswer
		if b, err := os.ReadFile(filepath.Join(dir, applyAnswerFile)); err == nil && json.Unmarshal(b, &ans) == nil && ans.Nonce == n {
			return ans, true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return applyAnswer{}, false
}
