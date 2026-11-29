package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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
// The identity (device.json) is only deleted once its removal is recorded.
// A cleanup.json that cannot be read stops every change of mode: writing
// over it would lose the credentials it holds. A removal that cannot be
// confirmed (the service refuses the device's secret, or it kept failing
// for a week) stops being retried in the background but stays listed, in
// Settings and in `zerodesk -https`, which tries every listed removal again.
//
// The running service, Settings and `zerodesk -https` share these files;
// state.lock (flock) keeps their changes apart.

const (
	cleanupFile    = "cleanup.json"
	cleanupGiveUp  = 7 * 24 * time.Hour
	cleanupBackoff = time.Hour // longest wait between two tries
)

type cleanupTask struct {
	Kind   string `json:"kind"` // "service" or "domain"
	ID     string `json:"id"`
	Server string `json:"server,omitempty"`
	Secret string `json:"secret,omitempty"`
	Domain string `json:"domain,omitempty"`
	// Zone: the ID of the zone the records were published in ("" in a
	// record from before zones were kept); they are removed from that zone
	// only, and a lookup in another zone never confirms their removal
	Zone  string `json:"zone,omitempty"`
	Token string `json:"token,omitempty"`
	// AltToken: the token file's when it differs from the one the identity
	// last used with the zone (another path may have replaced the file)
	AltToken string    `json:"alt_token,omitempty"`
	Since    time.Time `json:"since"`
	Tries    int       `json:"tries,omitempty"`
	NextTry  time.Time `json:"next_try,omitempty"`
	Error    string    `json:"error,omitempty"`
	// Stopped: not retried in the background any more (cannot be
	// confirmed, or failed for a week); still listed until removed
	Stopped bool `json:"stopped,omitempty"`

	// raw and bad are set for a task this version cannot use (an unknown
	// kind, or a field missing or damaged): bad says why, and the task is
	// written back as it was read (raw) and only ever listed
	raw json.RawMessage
	bad string
}

// problem is why the task cannot be used as it is read, "" when it can.
func (t cleanupTask) problem() string {
	switch t.Kind {
	case "service":
		if !validHTTPSID(t.ID) {
			return "a removal at an issuing service has no usable device ID"
		}
		// any http(s) address: a test bed's ZERODESK_CERT_SERVER is recorded too
		if u, err := url.Parse(t.Server); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "a removal at an issuing service has no usable server address"
		}
		if t.Secret == "" {
			return "a removal at " + t.what() + " has no device secret"
		}
	case "domain":
		if !validHTTPSID(t.ID) {
			return "a removal of DNS records has no usable device ID"
		}
		if !validDomain(t.Domain) || strings.ToLower(t.Domain) != t.Domain {
			return "a removal of DNS records has no usable domain"
		}
		if t.Zone != "" && !validZoneID(t.Zone) {
			return "a removal of DNS records under " + t.Domain + " has a damaged zone ID"
		}
	default:
		return fmt.Sprintf("%s lists a removal of a kind this version of ZeroDesk does not know (%q)", cleanupFile, t.Kind)
	}
	return ""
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
	return t.bad == "" && o.bad == "" && t.Kind == o.Kind && t.ID == o.ID && t.Server == o.Server && t.Domain == o.Domain
}

func (t cleanupTask) view() cleanupView {
	if t.bad != "" {
		what := t.what()
		if what == "" {
			what = cleanupFile
		}
		return cleanupView{What: what, Error: t.bad + "; it is kept, and this device's old names may still be there", Stopped: true}
	}
	return cleanupView{What: t.what(), Error: t.Error, Stopped: t.Stopped}
}

// cleanupView is what Settings and the CLI show of a removal still to do.
type cleanupView struct {
	What  string `json:"what"`
	Error string `json:"error,omitempty"`
	// Stopped: ZeroDesk no longer retries it by itself
	Stopped bool `json:"stopped,omitempty"`
}

// errUnconfirmed: the service refused the device's secret. It answers so
// both for a device it removed and for a secret that is wrong, so the
// removal cannot be confirmed.
var errUnconfirmed = errors.New("the issuing service did not accept this device's secret, so the removal of its names cannot be confirmed; remove them at the service if they are still there")

// lockHTTPS serialises changes to the settings, identity and cleanup files
// with the other processes (flock on state.lock). The returned func unlocks.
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

// readCleanups reads cleanup.json: nothing when there is none, an error
// when it cannot be read or is damaged.
func readCleanups(dir string) ([]cleanupTask, error) {
	b, err := os.ReadFile(filepath.Join(dir, cleanupFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read (%v); it holds what is needed to remove this device's old names, so the mode does not change until it can be read", cleanupFile, err)
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(b, &raws); err != nil {
		return nil, fmt.Errorf("%s is damaged; it holds what is needed to remove this device's old names, so the mode does not change until it is repaired or removed", cleanupFile)
	}
	list := make([]cleanupTask, 0, len(raws))
	for _, r := range raws {
		var t cleanupTask
		if err := json.Unmarshal(r, &t); err != nil {
			t = cleanupTask{bad: cleanupFile + " lists a removal that is damaged"}
		} else {
			t.bad = t.problem()
		}
		if t.bad != "" {
			t.raw = slices.Clone(r)
		}
		list = append(list, t)
	}
	return list, nil
}

func writeCleanups(dir string, list []cleanupTask) error {
	if len(list) == 0 {
		err := os.Remove(filepath.Join(dir, cleanupFile))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	out := make([]json.RawMessage, 0, len(list))
	for _, t := range list {
		if t.bad != "" {
			out = append(out, t.raw) // as it was read
			continue
		}
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		out = append(out, b)
	}
	return saveJSON(filepath.Join(dir, cleanupFile), out)
}

// pendingCleanups is what is still to be removed; a cleanup.json that
// cannot be read is listed as such.
func pendingCleanups(dir string) []cleanupView {
	list, err := readCleanups(dir)
	if err != nil {
		return []cleanupView{{What: cleanupFile, Error: err.Error(), Stopped: true}}
	}
	out := []cleanupView{}
	for _, t := range list {
		out = append(out, t.view())
	}
	return out
}

// readIdentity reads device.json: false when there is none (or it is
// damaged: nothing in it can be used), an error when it cannot be read.
func readIdentity(dir string) (httpsIdentity, bool, error) {
	var id httpsIdentity
	b, err := os.ReadFile(filepath.Join(dir, "device.json"))
	if errors.Is(err, os.ErrNotExist) {
		return id, false, nil
	}
	if err != nil {
		return id, false, fmt.Errorf("device.json cannot be read: %v", err)
	}
	if json.Unmarshal(b, &id) != nil || !validHTTPSID(id.ID) {
		return httpsIdentity{}, false, nil
	}
	return id, true, nil
}

// queueStaleLocked records the removals the identity in device.json needs
// for settings set, with the credentials on disk now. It reports whether
// the identity belongs to another mode. Call it with state.lock held, and
// before the Cloudflare token is replaced. An error means nothing was
// recorded: the identity must be kept.
func queueStaleLocked(dir string, set httpsSettings, now time.Time) (bool, error) {
	id, ok, err := readIdentity(dir)
	if err != nil || !ok {
		return false, err
	}
	list, err := readCleanups(dir)
	if err != nil {
		return false, err
	}
	staleService := id.Server != "" && id.Server != set.apiBase()
	staleDomain := id.Domain != "" && (set.Mode != httpsModeDomain || id.Domain != set.Domain)
	if !staleService && !staleDomain {
		// the device stays where it is (a change that was undone before it
		// was applied): nothing of this identity is to be removed
		keep := list[:0:0]
		for _, t := range list {
			if t.bad != "" || t.ID != id.ID {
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
		file := ""
		b, err := os.ReadFile(filepath.Join(dir, "cloudflare-token"))
		switch {
		case err == nil:
			file = strings.TrimSpace(string(b))
		case !errors.Is(err, os.ErrNotExist):
			return false, fmt.Errorf("the Cloudflare token cannot be read (%v); it is needed to remove this device's records under %s", err, id.Domain)
		}
		t := cleanupTask{Kind: "domain", ID: id.ID, Domain: id.Domain, Zone: id.Zone, Token: id.Token, Since: now}
		if t.Token == "" {
			t.Token = file
		} else if file != t.Token {
			t.AltToken = file
		}
		if t.Token == "" {
			// recorded all the same, so it is listed instead of forgotten
			t.Error = "no Cloudflare API token for " + id.Domain + " was kept; remove this device's records (" + id.ID + "." + id.Domain + ") in Cloudflare"
			t.Stopped = true
			log.Printf("https: no Cloudflare token to remove this device's records under %s", id.Domain)
		}
		add = append(add, t)
	}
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

// reconcileLocked removes what belongs to another mode than set: it records
// the removal of the device's names at the service or under the domain it
// left (cleanup.json), then deletes the files of that identity. Call it
// with state.lock held.
func (m *httpsManager) reconcileLocked(set httpsSettings, now time.Time) (bool, error) {
	stale, err := queueStaleLocked(m.dir, set, now)
	if err != nil {
		// without the record the credentials would be lost: keep the
		// identity and try again at the next step
		return false, err
	}
	_, hasID, _ := readIdentity(m.dir)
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
	return stale, nil
}

// reconcile applies the settings on disk (the newest: another process may
// have saved settings after set was read) and tries the removals at once.
// It returns the settings it applied. After that, Off contacts nothing but
// what is still to be removed.
func (m *httpsManager) reconcile(ctx context.Context, set httpsSettings) (httpsSettings, error) {
	now := m.now()
	unlock := lockHTTPS(m.dir)
	disk := loadHTTPSSettings(m.dir)
	if disk.Mode == httpsModeInvalid {
		unlock()
		return disk, errors.New(disk.Problem)
	}
	set = disk
	stale, err := m.reconcileLocked(set, now)
	unlock()
	if err != nil {
		log.Printf("https: cannot record what to remove: %v", err)
		return set, err
	}
	if set != m.settings() {
		m.useSettings(set)
	}
	if stale {
		m.changed()
	}
	if _, _, err := m.runCleanups(ctx, now, stale); err != nil {
		return set, err
	}
	return set, nil
}

// runCleanups tries the removals that are due (all of them with force) and
// returns what it removed and what is left.
func (m *httpsManager) runCleanups(ctx context.Context, now time.Time, force bool) (done []string, left []cleanupView, err error) {
	unlock := lockHTTPS(m.dir)
	defer unlock()
	return m.runCleanupsLocked(ctx, now, force)
}

func (m *httpsManager) runCleanupsLocked(ctx context.Context, now time.Time, force bool) (done []string, left []cleanupView, err error) {
	list, err := readCleanups(m.dir)
	if err != nil {
		return nil, pendingCleanups(m.dir), err
	}
	if len(list) == 0 {
		return nil, []cleanupView{}, nil
	}
	cur, _, _ := readIdentity(m.dir)
	var keep []cleanupTask
	for _, t := range list {
		// a task this version cannot use is only listed; one for this
		// device's identity waits until reconcile removes the identity
		if t.bad != "" || t.ID == cur.ID || !force && (t.Stopped || now.Before(t.NextTry)) {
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
		t.Tries++
		t.Error = err.Error()
		switch {
		case errors.Is(err, errUnconfirmed):
			t.Stopped = true
			log.Printf("https: %s: %v", t.what(), err)
		case now.Sub(t.Since) >= cleanupGiveUp:
			t.Stopped = true
			log.Printf("https: no longer retrying the removal of this device's names from %s after %d tries: %v", t.what(), t.Tries, err)
		default:
			t.Stopped = false
			log.Printf("https: removing this device's names from %s: %v", t.what(), err)
		}
		t.NextTry = now.Add(min(time.Minute<<min(t.Tries-1, 6), cleanupBackoff))
		keep = append(keep, t)
	}
	if err := writeCleanups(m.dir, keep); err != nil {
		log.Printf("https: cannot save what is still to remove: %v", err)
	}
	left = []cleanupView{}
	for _, t := range keep {
		left = append(left, t.view())
	}
	return done, left, nil
}

func (m *httpsManager) cleanupOne(ctx context.Context, t cleanupTask) error {
	switch t.Kind {
	case "service":
		dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		err := m.newService(t.Server).Delete(dctx, t.ID, t.Secret)
		switch apiStatus(err) {
		case 404:
			return nil // the service no longer knows this device
		case 401:
			return errUnconfirmed
		}
		return err
	case "domain":
		if t.Token == "" && t.AltToken == "" {
			if t.Error == "" {
				return errors.New("no Cloudflare API token for " + t.Domain)
			}
			return errors.New(t.Error)
		}
		// in the zone the records were published in, with either token
		return m.removeFromZone(ctx, t.Domain, t.Zone, t.ID, []string{t.Token, t.AltToken})
	}
	// never done: readCleanups marks such a task, this is a second guard
	return fmt.Errorf("%s: a removal of a kind this version does not know (%q)", cleanupFile, t.Kind)
}

// ---- `zerodesk -https` and the running service ----
//
// The CLI saves the settings (which gives them a new version), then asks
// the running service to apply exactly that version (apply.json) and waits
// for its answer (applied.json). The service reads the settings, removes
// what they leave and writes its answer under one state.lock, so a step
// that read older settings cannot answer for these. An answer for another
// version (a newer change was saved meanwhile) confirms nothing. Without
// an answer (the service is not running, or busy), the CLI does the same
// itself.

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
	Nonce   string `json:"nonce"`
	Version int64  `json:"version"`
}

type applyAnswer struct {
	Nonce   string        `json:"nonce"`
	Version int64         `json:"version"` // the settings version applied
	Mode    string        `json:"mode"`
	Removed []string      `json:"removed"`
	Left    []cleanupView `json:"left"`
	Error   string        `json:"error,omitempty"` // the change could not be applied
}

func readApplyRequest(dir string) applyRequest {
	var r applyRequest
	readJSON(filepath.Join(dir, applyRequestFile), &r)
	return r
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
			if n := readApplyRequest(m.dir).Nonce; n != "" && n != m.answeredNonce() {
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

// applyVersion applies the settings on disk when they are still version
// (reading them, removing what they leave and trying every listed removal
// under one lock) and answers what happened. An answer whose Version is not
// version applied nothing for it. answer, when set, is written under the
// same lock.
func (m *httpsManager) applyVersion(ctx context.Context, version int64, answer func(applyAnswer) error) (applyAnswer, error) {
	now := m.now()
	unlock := lockHTTPS(m.dir)
	disk := loadHTTPSSettings(m.dir)
	ans := applyAnswer{Version: disk.Version, Mode: disk.Mode, Removed: []string{}, Left: []cleanupView{}}
	stale := false
	switch {
	case disk.Version != version:
		// another change was saved after this one: that change is answered
		// when it is asked for
	case disk.Mode == httpsModeInvalid:
		ans.Error = disk.Problem
	default:
		var err error
		if stale, err = m.reconcileLocked(disk, now); err != nil {
			ans.Error = err.Error()
			ans.Left = pendingCleanups(m.dir)
			break
		}
		done, left, err := m.runCleanupsLocked(ctx, now, true)
		if err != nil {
			ans.Error = err.Error()
		}
		ans.Left = left
		// what this step and the change just before it removed
		m.mu.Lock()
		for _, r := range m.removed {
			if now.Sub(r.at) < 2*time.Minute {
				done = append(done, r.what)
			}
		}
		m.removed = nil
		m.mu.Unlock()
		ans.Removed = dedupe(done)
	}
	var werr error
	if answer != nil {
		werr = answer(ans)
	}
	unlock()
	if disk.Version == version && disk.Mode != httpsModeInvalid && disk != m.settings() {
		m.useSettings(disk)
	}
	if stale {
		m.changed()
	}
	return ans, werr
}

// answerApplyRequest runs in step when the CLI asked: the outcome for the
// version it asked about is written down.
func (m *httpsManager) answerApplyRequest(ctx context.Context) {
	req := readApplyRequest(m.dir)
	if req.Nonce == "" || req.Nonce == m.answeredNonce() {
		return
	}
	_, err := m.applyVersion(ctx, req.Version, func(ans applyAnswer) error {
		ans.Nonce = req.Nonce
		return saveJSON(filepath.Join(m.dir, applyAnswerFile), ans)
	})
	if err != nil {
		log.Printf("https: cannot answer the command line: %v", err)
		return
	}
	m.mu.Lock()
	m.lastApply = req.Nonce
	m.mu.Unlock()
}

// askServiceToApply writes a request for settings version and waits up to
// wait for the running service's answer to it.
func askServiceToApply(dir string, version int64, wait time.Duration) (applyAnswer, bool) {
	n := randomHex(8)
	if err := saveJSON(filepath.Join(dir, applyRequestFile), applyRequest{Nonce: n, Version: version}); err != nil {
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
	// no answer: the command applies the change itself, and a service that
	// starts later is not to act on this request
	if readApplyRequest(dir).Nonce == n {
		_ = os.Remove(filepath.Join(dir, applyRequestFile))
	}
	return applyAnswer{}, false
}
