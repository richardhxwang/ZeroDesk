package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// App Store jobs: installs, updates and removals this machine runs on its
// own. The window hands a job over (POST /api/store/jobs) and from then on
// only watches it (GET /api/store/jobs): closing the window, a reload, or a
// window of this device on another desktop going away does not stop it, and
// the window shows its progress again when it opens. One job runs at a time
// (dpkg and flatpak lock their installations); the rest wait in order.
//
// A CardputerZero Store package is installed with one root command (store.go).
// Its password is checked when the job is handed over and kept in memory
// only until that command has run, then dropped; it is never written down.

const (
	storeJobKeep   = 10 * time.Minute // finished jobs stay listed this long
	storeJobsMax   = 64               // waiting and listed jobs together
	storeJobLogMax = 32 << 10         // the end of the output kept per job
	cp0JobTimeout  = 20 * time.Minute
	fhJobTimeout   = 90 * time.Minute // a first install downloads runtimes
)

type storeJob struct {
	ID     string `json:"id"`
	App    string `json:"app"`
	Action string `json:"action"` // install | update | uninstall
	Name   string `json:"name"`
	Icon   string `json:"icon,omitempty"`
	State  string `json:"state"` // queued | running | done | failed
	// Pct is 0..1, or -1 while nothing says how far it is
	Pct   float64 `json:"pct"`
	Step  string  `json:"step,omitempty"`
	Error string  `json:"error,omitempty"`
	// Log is the end of the output (CardputerZero Store: the window reads
	// the download, apt and dpkg stages from it)
	Log     string    `json:"log,omitempty"`
	Created time.Time `json:"created"`
	Ended   time.Time `json:"ended,omitzero"`

	password string
	cp0      *storeApp
}

type storeJobs struct {
	mu   sync.Mutex
	list []*storeJob
	wake chan struct{}
	// run is the job's work, replaced in tests
	run func(ctx context.Context, j *storeJob) error
}

var jobs = &storeJobs{}

func newJobID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// add queues a job, or returns the one already waiting or running for the app.
func (q *storeJobs) add(j *storeJob) (*storeJob, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneLocked()
	for _, o := range q.list {
		if o.App == j.App && (o.State == "queued" || o.State == "running") {
			return o, nil
		}
	}
	if len(q.list) >= storeJobsMax {
		return nil, errors.New("too many apps are waiting")
	}
	j.ID, j.State, j.Pct, j.Created = newJobID(), "queued", -1, time.Now()
	q.list = append(q.list, j)
	if q.wake == nil {
		q.wake = make(chan struct{}, 1)
		go q.worker()
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return j, nil
}

func (q *storeJobs) pruneLocked() {
	keep := q.list[:0]
	for _, j := range q.list {
		if j.State == "queued" || j.State == "running" || time.Since(j.Ended) < storeJobKeep {
			keep = append(keep, j)
		}
	}
	for i := len(keep); i < len(q.list); i++ {
		q.list[i] = nil
	}
	q.list = keep
}

// snapshot lists the jobs as the window sees them (no passwords).
func (q *storeJobs) snapshot() []storeJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneLocked()
	out := make([]storeJob, 0, len(q.list))
	for _, j := range q.list {
		c := *j
		c.password, c.cp0 = "", nil
		out = append(out, c)
	}
	return out
}

// remove takes a waiting job out of the queue, or clears a finished one from
// the list (the window has shown its result). A running job cannot be stopped.
func (q *storeJobs) remove(id string) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, j := range q.list {
		if j.ID != id {
			continue
		}
		if j.State == "running" {
			return true, errors.New("the app is being installed")
		}
		j.password = ""
		q.list = append(q.list[:i], q.list[i+1:]...)
		return true, nil
	}
	return false, nil
}

func (q *storeJobs) next() *storeJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.list {
		if j.State == "queued" {
			j.State = "running"
			return j
		}
	}
	return nil
}

func (q *storeJobs) worker() {
	for range q.wake {
		for j := q.next(); j != nil; j = q.next() {
			q.execute(j)
		}
	}
}

func (q *storeJobs) execute(j *storeJob) {
	timeout := fhJobTimeout
	if j.cp0 != nil {
		timeout = cp0JobTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	run := q.run
	if run == nil {
		run = runStoreJob
	}
	err := run(ctx, j)
	q.mu.Lock()
	j.password = ""
	j.Ended = time.Now()
	if err != nil {
		j.State, j.Error = "failed", err.Error()
		log.Printf("store: %s %s: %v", j.Action, j.App, err)
	} else {
		j.State, j.Pct = "done", 1
	}
	q.mu.Unlock()
}

// update changes a running job's progress under the lock.
func (q *storeJobs) update(j *storeJob, fn func(*storeJob)) {
	q.mu.Lock()
	fn(j)
	q.mu.Unlock()
}

// jobLog is a running job's output, as a lineSink.
type jobLog struct {
	q *storeJobs
	j *storeJob
}

func (l jobLog) write(b []byte) {
	l.q.update(l.j, func(j *storeJob) {
		j.Log += string(b)
		if n := len(j.Log); n > storeJobLogMax {
			j.Log = j.Log[n-storeJobLogMax:]
		}
	})
}

func (l jobLog) line(s string) { l.write([]byte(s + "\n")) }

func runStoreJob(ctx context.Context, j *storeJob) error {
	if j.cp0 != nil {
		return cp0Install(ctx, j.cp0, j.password, jobLog{jobs, j})
	}
	return runFlatpakJob(ctx, j)
}

func runFlatpakJob(ctx context.Context, j *storeJob) error {
	defer flathub.invalidate()
	var args []string
	switch j.Action {
	case "install":
		// the remote is added for this user first: without root, once
		if err := runLines(flatpakCmd(ctx, flatpakRemoteAddArgs()...), func(string) {}); err != nil {
			return err
		}
		args = flatpakInstallArgs(j.App)
	case "update":
		args = flatpakUpdateArgs(j.App)
	case "uninstall":
		args = flatpakUninstallArgs(j.App)
	default:
		return errors.New("unknown action")
	}
	var p flatpakProgress
	p.pct = -1
	err := runLines(flatpakCmd(ctx, args...), func(l string) {
		p.feed(l)
		jobs.update(j, func(j *storeJob) {
			j.Pct, j.Step = p.pct, p.step
			j.Log += l + "\n"
			if n := len(j.Log); n > storeJobLogMax {
				j.Log = j.Log[n-storeJobLogMax:]
			}
		})
	})
	if err == nil {
		log.Printf("store: %s %s done", j.Action, j.App)
	}
	return err
}

// GET /api/store/jobs: what this machine is installing, waiting to install,
// or finished within the last minutes.
func handleStoreJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs.snapshot()})
}

// POST /api/store/jobs {"action": "install"|"update"|"uninstall", "id", "password"}
// accepts a job and answers it at once; the machine runs it on its own.
func handleStoreJobAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action   string `json:"action"`
		ID       string `json:"id"`
		Name     string `json:"name"`
		Icon     string `json:"icon"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	if body.Action == "" {
		body.Action = "install"
	}
	j := &storeJob{App: body.ID, Action: body.Action, Name: clip(body.Name, 200), Icon: storeJobIcon(body.Icon)}
	if isCP0() {
		if body.Action != "install" && body.Action != "update" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown action"})
			return
		}
		app, status, msg := cp0StoreApp(r.Context(), body.ID)
		if app == nil {
			writeJSON(w, status, map[string]string{"error": msg})
			return
		}
		if j.Name == "" {
			j.Name = app.Title
		}
		// asked now, while the user is at the window, not when its turn comes
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		if writeAdminError(w, checkAdmin(ctx, body.Password), nil) {
			return
		}
		j.cp0, j.password = app, body.Password
	} else {
		if !validFlatpakID(body.ID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a Flatpak app id"})
			return
		}
		if body.Action != "install" && body.Action != "update" && body.Action != "uninstall" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown action"})
			return
		}
		if !onPath("flatpak") {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "Flatpak is not installed", "need_flatpak": true})
			return
		}
		if j.Name == "" {
			j.Name = body.ID
		}
	}
	got, err := jobs.add(j)
	if err != nil {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": got.ID})
}

// DELETE /api/store/jobs/{id}: stop waiting, or clear a finished job.
func handleStoreJobRemove(w http.ResponseWriter, r *http.Request) {
	found, err := jobs.remove(r.PathValue("id"))
	switch {
	case !found:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such job"})
	case err != nil:
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// cp0StoreApp finds an app of the CardputerZero Store that can be installed.
func cp0StoreApp(ctx context.Context, id string) (*storeApp, int, string) {
	apps, _, err := store.catalog(ctx, false)
	if err != nil {
		return nil, http.StatusBadGateway, err.Error()
	}
	for i := range apps {
		a := apps[i]
		if a.UUID != id {
			continue
		}
		if a.Download.URL == "" || a.Download.Package == "" {
			break
		}
		// Every app in both registries has a checksum (243/243, 2026-11-28); a
		// package without one is not installed rather than installed unchecked.
		if !validSHA256(a.Download.SHA256) {
			return nil, http.StatusUnprocessableEntity, "the App Store has no valid checksum for this package, so it cannot be checked"
		}
		return &a, 0, ""
	}
	return nil, http.StatusNotFound, "no such app"
}

// storeJobIcon keeps an icon link only if it is one of this agent's own asset routes.
func storeJobIcon(s string) string {
	for _, p := range []string{"/api/store/asset?", "/api/flathub/asset?", "/api/apps/icon?"} {
		if i := strings.Index(s, p); i >= 0 && len(s) < 2048 {
			return s[i:] // without a /p/<cap> prefix: each page adds its own
		}
	}
	return ""
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
