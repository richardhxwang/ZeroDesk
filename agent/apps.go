package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appLaunchDir   = "/usr/share/APPLaunch"
	launcherUnit   = "APPLaunch.service"
	launcherBinary = "M5CardputerZero-APPLaunch"
)

type desktopApp struct {
	ID       string `json:"id"` // .desktop file name without extension
	Name     string `json:"name"`
	Comment  string `json:"comment,omitempty"`
	Exec     string `json:"-"`
	Icon     string `json:"-"`
	Terminal bool   `json:"terminal"`
	HasIcon  bool   `json:"hasIcon"`
	// freedesktop Categories= (e.g. "Utility;AudioVideo"), often empty on this device
	Categories []string `json:"categories,omitempty"`
	// cacheable icon URL (changes with the file) and how to draw it (icons.go)
	IconURL    string `json:"icon,omitempty"`
	IconOpaque bool   `json:"iconOpaque"`
	// X-ZeroDesk-Web: directory with a ZeroDesk web UI (docs/APP-SPEC.md)
	WebDir string `json:"-"`
	// the .desktop file itself: generic machines hand it to the desktop's launcher
	File string `json:"-"`
	// OnlyShowIn= / NotShowIn=: desktops (XDG_CURRENT_DESKTOP names) the
	// entry is meant for or not for; applied on generic machines (xdgapps.go)
	onlyShowIn, notShowIn []string
}

// appManager starts apps from the web the same way the launcher does:
// exactly one program owns the LCD at a time. While a web-started app runs,
// the launcher service is stopped; when the app exits, it is started again.
type appManager struct {
	// keys reach the launcher, whose own force-quit (hold ESC) ends apps
	// that run with more rights than ZeroDesk has
	keys    *keyInjector
	mu      sync.Mutex
	running *exec.Cmd
	runID   string
}

func newAppManager() *appManager { return &appManager{} }

func parseDesktop(path string) (desktopApp, bool) {
	a, ok := parseDesktopEntry(path)
	if ok {
		a.setIcon()
	}
	return a, ok
}

// parseDesktopEntry is parseDesktop without resolving the icon: callers that
// change the ID first (loadXDGApps) resolve it once, for the final ID.
func parseDesktopEntry(path string) (desktopApp, bool) {
	f, _, err := openRegular(path)
	if err != nil {
		return desktopApp{}, false
	}
	defer f.Close()
	a := desktopApp{ID: strings.TrimSuffix(filepath.Base(path), ".desktop"), File: path}
	inEntry := false
	noDisplay, hidden, dbus := false, false, false
	typ, tryExec := "", ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry || line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "Name":
			a.Name = strings.TrimSpace(v)
		case "Comment":
			a.Comment = strings.TrimSpace(v)
		case "Exec":
			a.Exec = strings.TrimSpace(v)
		case "Icon":
			a.Icon = strings.TrimSpace(v)
		case "Terminal":
			a.Terminal = strings.EqualFold(strings.TrimSpace(v), "true")
		case "Categories":
			for _, c := range strings.Split(v, ";") {
				if c = strings.TrimSpace(c); c != "" {
					a.Categories = append(a.Categories, c)
				}
			}
		case "X-ZeroDesk-Web":
			if v = strings.TrimSpace(v); filepath.IsAbs(v) {
				a.WebDir = v
			}
		case "NoDisplay":
			noDisplay = strings.EqualFold(strings.TrimSpace(v), "true")
		case "Hidden":
			hidden = strings.EqualFold(strings.TrimSpace(v), "true")
		case "Type":
			typ = strings.TrimSpace(v)
		case "TryExec":
			tryExec = strings.TrimSpace(v)
		case "DBusActivatable":
			dbus = strings.EqualFold(strings.TrimSpace(v), "true")
		case "OnlyShowIn":
			a.onlyShowIn = desktopList(v)
		case "NotShowIn":
			a.notShowIn = desktopList(v)
		}
	}
	if a.Name == "" || noDisplay {
		return desktopApp{}, false
	}
	if isCP0() {
		// the launcher's own files often have no Type= and are listed exactly as before
		if a.Exec == "" {
			return desktopApp{}, false
		}
		return a, true
	}
	// freedesktop rules on generic machines: a D-Bus activatable app may have
	// no Exec= (the desktop's launcher activates it by its D-Bus name)
	if hidden || typ != "Application" || (a.Exec == "" && !dbus) || !tryExecFound(tryExec) {
		return desktopApp{}, false
	}
	return a, true
}

func desktopList(v string) []string {
	var out []string
	for _, d := range strings.Split(v, ";") {
		if d = strings.TrimSpace(d); d != "" {
			out = append(out, d)
		}
	}
	return out
}

// setIcon fills in the icon fields for the app's current ID.
func (a *desktopApp) setIcon() {
	a.HasIcon, a.IconURL, a.IconOpaque = false, "", false
	if p := a.iconPath(); p != "" {
		if info, ok := deviceIconInfo(p); ok {
			a.HasIcon = true
			a.IconURL = "/api/apps/icon?id=" + url.QueryEscape(a.ID) + "&v=" + info.version
			a.IconOpaque = info.opaque
		}
	}
}

// iconPath resolves Icon= the way the launcher does (cp0_lvgl resolve_path):
// absolute paths are used as is, everything else lives under
// /usr/share/APPLaunch/share/images/ ("share/images/" prefix optional).
// Other machines use the freedesktop icon lookup (xdgapps.go).
func (a desktopApp) iconPath() string {
	if !isCP0() {
		return xdgIconPath(a.Icon, xdgDataDirs())
	}
	if a.Icon == "" || strings.Contains(a.Icon, "..") {
		return ""
	}
	var p string
	switch {
	case filepath.IsAbs(a.Icon):
		p = a.Icon
	case strings.HasPrefix(a.Icon, "share/images/"):
		p = filepath.Join(appLaunchDir, a.Icon)
	default:
		p = filepath.Join(appLaunchDir, "share", "images", a.Icon)
	}
	p = filepath.Clean(p)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

func loadApps() []desktopApp {
	if !isCP0() {
		all := loadXDGApps(xdgDataDirs())
		apps := make([]desktopApp, 0, len(all)) // an empty list, never JSON null
		for _, a := range all {
			if a.ID != "zerodesk-cp0" && a.ID != "zerodesk" && a.ID != "zerodesk-linux" {
				apps = append(apps, a)
			}
		}
		return apps
	}
	files, _ := filepath.Glob(filepath.Join(appLaunchDir, "applications", "*.desktop"))
	apps := make([]desktopApp, 0, len(files))
	for _, f := range files {
		// ZeroDesk's own launcher entry (zerodesk-cp0-screen; zerodesk up to 0.2.8) is not an app to open from ZeroDesk
		if a, ok := parseDesktop(f); ok && a.ID != "zerodesk-cp0" && a.ID != "zerodesk" {
			apps = append(apps, a)
		}
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

func findApp(id string) (desktopApp, bool) {
	for _, a := range loadApps() {
		if a.ID == id {
			return a, true
		}
	}
	return desktopApp{}, false
}

func (m *appManager) handleList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, loadApps())
}

// iconApps keeps the app index the icon route looks ids up in for a few
// seconds: a desktop loads every icon at once, and on a generic machine each
// lookup would walk all .desktop files again. The key holds what changes the
// list besides the files (data dirs, desktop names, PATH for TryExec=).
var iconApps struct {
	sync.Mutex
	key  string
	at   time.Time
	apps []desktopApp
}

const iconAppsTTL = 5 * time.Second

func appsForIcons() []desktopApp {
	if isCP0() {
		return loadApps()
	}
	key := strings.Join(xdgDataDirs(), "\x00") + "\x01" + os.Getenv("XDG_CURRENT_DESKTOP") + "\x01" + os.Getenv("PATH")
	c := &iconApps
	c.Lock() // a burst of icon requests waits for one walk instead of making its own
	defer c.Unlock()
	if c.key != key || c.at.IsZero() || time.Since(c.at) >= iconAppsTTL {
		c.apps, c.key, c.at = loadApps(), key, time.Now()
	}
	return c.apps
}

func (m *appManager) handleIcon(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var a desktopApp
	ok := false
	for _, x := range appsForIcons() {
		if x.ID == id {
			a, ok = x, true
			break
		}
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	p := a.iconPath()
	if p == "" {
		http.NotFound(w, r)
		return
	}
	info, _ := deviceIconInfo(p)
	tag := `"` + info.version + `"`
	if r.URL.Query().Get("v") == info.version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("ETag", tag)
	if etagMatches(r, tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	// icons may be SVG from any package
	serveUntrustedFile(w, r, p)
}

// --- foreground detection ---------------------------------------------------

type procInfo struct {
	pid, ppid, pgid int
	comm, cmdline   string
	start           uint64
}

func readProc(pid int) (procInfo, bool) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return procInfo{}, false
	}
	s := string(b)
	l, r := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if l < 0 || r < 0 {
		return procInfo{}, false
	}
	fields := strings.Fields(s[r+2:])
	if len(fields) < 20 || fields[0] == "Z" {
		return procInfo{}, false
	}
	p := procInfo{pid: pid, comm: s[l+1 : r]}
	p.ppid, _ = strconv.Atoi(fields[1])
	p.pgid, _ = strconv.Atoi(fields[2])
	p.start, _ = strconv.ParseUint(fields[19], 10, 64)
	if c, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil {
		p.cmdline = strings.TrimSpace(strings.ReplaceAll(string(c), "\x00", " "))
	}
	return p, true
}

func allProcs() map[int]procInfo {
	out := map[int]procInfo{}
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if p, ok := readProc(pid); ok {
			out[pid] = p
		}
	}
	return out
}

// heldDevices reports whether pid has the framebuffer and an evdev input
// node open. Helpers spawned by an app (nmcli, sh -c wrappers) inherit the
// framebuffer fd but never read the keyboard, so "both" marks the real app.
func heldDevices(pid int) (fb, input bool) {
	fds, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	if err != nil {
		return false, false
	}
	for _, fd := range fds {
		t, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, fd.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(t, "/dev/fb") {
			fb = true
		} else if strings.HasPrefix(t, "/dev/input/event") {
			input = true
		}
	}
	return fb, input
}

type foreground struct {
	Launcher    bool   `json:"launcher"`      // the launcher home screen owns the LCD
	LauncherUp  bool   `json:"launcherUp"`    // launcher process exists
	PID         int    `json:"pid,omitempty"` // newest non-launcher fb owner
	Command     string `json:"command,omitempty"`
	AppID       string `json:"appId,omitempty"`
	StartedByUs bool   `json:"startedByUs,omitempty"` // started from the web
	rootPID     int    // topmost ancestor below launcher/agent, for stopping
}

func (m *appManager) detectForeground() foreground {
	if !isCP0() {
		// no LCD and no launcher: nothing owns a screen this agent shows
		return foreground{}
	}
	procs := allProcs()
	self := os.Getpid()
	launcher := 0
	for pid, p := range procs {
		// comm is truncated to 15 chars ("M5CardputerZero"), which every
		// official app shares, so match the full executable path instead.
		if filepath.Base(strings.Fields(p.cmdline + " x")[0]) == launcherBinary {
			launcher = pid
		}
	}
	var fg foreground
	fg.LauncherUp = launcher != 0
	best := procInfo{}
	for pid, p := range procs {
		if pid == launcher || pid == self {
			continue
		}
		if fb, input := heldDevices(pid); !fb || !input {
			continue
		}
		if p.start > best.start {
			best = p
		}
	}
	if best.pid == 0 {
		fg.Launcher = launcher != 0
		return fg
	}
	fg.PID, fg.Command = best.pid, best.cmdline
	// climb to the child of the launcher (or of us) so the whole app tree can be stopped
	root := best
	for {
		parent, ok := procs[root.ppid]
		if !ok || root.ppid == launcher || root.ppid == self || root.ppid <= 1 || parent.comm == "systemd" {
			break
		}
		root = parent
	}
	fg.rootPID = root.pid
	m.mu.Lock()
	if m.running != nil && m.running.Process != nil && m.running.Process.Pid == root.pid {
		fg.StartedByUs = true
		fg.AppID = m.runID
	}
	m.mu.Unlock()
	if fg.AppID == "" {
		for _, a := range loadApps() {
			bin := strings.Fields(a.Exec)
			for _, tok := range bin {
				if strings.HasPrefix(tok, "/") && strings.Contains(root.cmdline+" "+best.cmdline, tok) {
					fg.AppID = a.ID
					break
				}
			}
			if fg.AppID != "" {
				break
			}
		}
	}
	return fg
}

func (m *appManager) handleForeground(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, m.detectForeground())
}

// --- start / stop -----------------------------------------------------------

func systemctlUser(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *appManager) ensureLauncherRunning() {
	if !isCP0() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := systemctlUser(ctx, "start", launcherUnit); err != nil {
		log.Printf("apps: %v", err)
	}
}

// stopForeground terminates the current foreground app (if any) and waits
// until it is gone. Returns true if something was stopped.
func (m *appManager) stopForeground(ctx context.Context) (bool, error) {
	fg := m.detectForeground()
	if fg.PID == 0 {
		return false, nil
	}
	target := fg.rootPID
	if target == 0 {
		target = fg.PID
	}
	killGroup(target, false) // process group, if it leads one
	killPID(target, false)
	killPID(fg.PID, false)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, alive := readProc(fg.PID); !alive {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	killGroup(target, true)
	killPID(target, true)
	killPID(fg.PID, true)
	time.Sleep(200 * time.Millisecond)
	if _, alive := readProc(fg.PID); alive {
		// apps started through `sudo` run as root and ignore our signals:
		// hold ESC, the launcher's force-quit (it also asks the app itself to quit)
		holdEscape(m.keys, func() bool { _, ok := readProc(fg.PID); return ok }, 6*time.Second)
	}
	if _, alive := readProc(fg.PID); alive && sudoWithoutPassword(ctx) {
		_ = exec.Command("sudo", "-n", "kill", "-KILL", strconv.Itoa(fg.PID)).Run()
	}
	return true, nil
}

func (m *appManager) handleHome(w http.ResponseWriter, r *http.Request) {
	stopped, err := m.stopForeground(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": stopped})
}

func (m *appManager) handleOpen(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	a, ok := findApp(body.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such app"})
		return
	}
	if a.Terminal {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "terminal apps run in the Terminal window"})
		return
	}
	if err := m.open(r.Context(), a); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errNoGraphicalSession) || errors.Is(err, errNoLauncher) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *appManager) open(ctx context.Context, a desktopApp) error {
	if f := strings.Fields(a.Exec); edition == "store" && len(f) > 0 && (f[0] == "sudo" || f[0] == "/usr/bin/sudo") {
		// the Store edition never starts anything as root; the launcher can
		if !isCP0() {
			return fmt.Errorf("this app runs as administrator; ZeroDesk does not start it")
		}
		return fmt.Errorf("this app runs as administrator; open it from the Zero's launcher")
	}
	if !isCP0() {
		return openInSession(a)
	}
	if _, err := m.stopForeground(ctx); err != nil {
		return err
	}
	// wait for a previous web-started app's cleanup to finish
	for i := 0; i < 30; i++ {
		m.mu.Lock()
		busy := m.running != nil
		m.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := systemctlUser(ctx, "stop", launcherUnit); err != nil {
		return err
	}
	cmd := exec.Command("/bin/sh", "-c", a.Exec)
	cmd.Dir = appLaunchDir
	cmd.Env = os.Environ()
	cmd.SysProcAttr = ownProcessGroup()
	if err := cmd.Start(); err != nil {
		m.ensureLauncherRunning()
		return fmt.Errorf("start %s: %w", a.Name, err)
	}
	m.mu.Lock()
	m.running, m.runID = cmd, a.ID
	m.mu.Unlock()
	log.Printf("apps: started %s (pid %d)", a.Name, cmd.Process.Pid)
	go func() {
		err := cmd.Wait()
		log.Printf("apps: %s exited: %v", a.Name, err)
		m.mu.Lock()
		m.running, m.runID = nil, ""
		m.mu.Unlock()
		m.ensureLauncherRunning()
	}()
	return nil
}

var errNoLauncher = errors.New("this machine has no desktop launcher (gio or gtk-launch)")

// launchTimeout bounds the launcher: gio returns once the app has started
// (or failed to), it does not wait for the app.
const launchTimeout = 15 * time.Second

// openInSession opens a desktop app on a generic machine in the user's
// graphical session through the desktop's own launcher, which knows Exec=
// field codes, D-Bus activation and the rest of the Desktop Entry spec. When
// the user's systemd answers, the launch runs in its own scope there, so the
// app outlives a restart of ZeroDesk's service. There is no LCD to hand over
// and no launcher to stop.
func openInSession(a desktopApp) error {
	env := graphicalEnv()
	if env == nil {
		return errNoGraphicalSession
	}
	var argv []string
	switch {
	case a.File != "" && onPath("gio"):
		argv = []string{"gio", "launch", a.File}
	case onPath("gtk-launch"):
		argv = []string{"gtk-launch", a.ID}
	default:
		return errNoLauncher
	}
	if onPath("systemd-run") && userManagerAnswers() {
		// a timestamp, not a counter: scopes of apps opened before a restart still exist
		unit := fmt.Sprintf("zerodesk-app-%s-%d", unitSafe(a.ID), time.Now().UnixNano())
		scoped := append([]string{"systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit=" + unit, "--"}, argv...)
		out, err := runLauncher(scoped, env)
		if err == nil {
			log.Printf("apps: opened %s in %s", a.Name, unit)
			return nil
		}
		if !strings.Contains(out, "transient scope unit") {
			return fmt.Errorf("open %s: %s", a.Name, launchError(err, out))
		}
		log.Printf("apps: systemd-run: %s; opening %s directly", out, a.Name)
	}
	if out, err := runLauncher(argv, env); err != nil {
		return fmt.Errorf("open %s: %s", a.Name, launchError(err, out))
	}
	log.Printf("apps: opened %s", a.Name)
	return nil
}

// userManagerAnswers reports whether this user's systemd instance is reachable.
func userManagerAnswers() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "--user", "show", "--property=Version").Run() == nil
}

// launchErrMax bounds what is kept of the launcher's stderr for the error message.
const launchErrMax = 2048

// launchErrWait bounds the wait for a failed launcher's message: the app it
// started may hold the pipe open, so its end is not awaited.
const launchErrWait = 500 * time.Millisecond

// runLauncher runs gio or gtk-launch to completion and returns the start of
// what it wrote to stderr. The app it starts inherits that stderr, so it is a
// pipe whose write end goes to the child as a file (Wait does not wait for
// it to close) and whose read end is drained until every holder has closed
// it: the app may keep writing for as long as it runs without SIGPIPE, and
// nothing it writes is stored beyond the first launchErrMax bytes.
func runLauncher(argv, env []string) (string, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), launchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = env
	cmd.Dir, _ = os.UserHomeDir()
	cmd.Stderr = w
	cmd.SysProcAttr = ownSession() // the app must not share the agent's process group
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return "", err
	}
	w.Close() // only the launcher and what it starts hold the write end now
	head := &launchHead{done: make(chan struct{})}
	go head.drain(r)
	runErr := cmd.Wait()
	if runErr != nil {
		select {
		case <-head.done:
		case <-time.After(launchErrWait):
		}
	}
	return head.String(), runErr
}

// launchHead keeps the first launchErrMax bytes read from a launcher's
// stderr and discards the rest.
type launchHead struct {
	mu   sync.Mutex
	buf  []byte
	done chan struct{}
}

func (h *launchHead) drain(r *os.File) {
	defer close(h.done)
	defer r.Close()
	b := make([]byte, 4096)
	for {
		n, err := r.Read(b)
		if n > 0 {
			h.mu.Lock()
			if room := launchErrMax - len(h.buf); room > 0 {
				h.buf = append(h.buf, b[:min(n, room)]...)
			}
			h.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (h *launchHead) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.TrimSpace(string(h.buf))
}

func launchError(err error, out string) string {
	if out != "" {
		return out
	}
	return err.Error()
}

func unitSafe(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() > 40 {
		return b.String()[:40]
	}
	return b.String()
}
