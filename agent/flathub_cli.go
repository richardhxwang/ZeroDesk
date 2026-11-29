package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Flathub apps are installed with the official flatpak command, for this user
// (--user): no root, and each user of the machine has their own apps. Only
// installing flatpak itself needs the administrator (POST /api/flathub/setup,
// through the same password flow as the CardputerZero Store). Nothing here
// goes through a shell: app ids are checked and passed as arguments.

// validFlatpakID checks an application id the way flatpak does
// (flatpak_is_valid_name): at most 255 bytes, at least three elements
// separated by dots, each of [A-Za-z0-9_-] not starting with a digit or "-",
// and no "-" in the last one. A valid id can never look like an option.
func validFlatpakID(id string) bool {
	if id == "" || len(id) > 255 {
		return false
	}
	parts := strings.Split(id, ".")
	if len(parts) < 3 {
		return false
	}
	for i, p := range parts {
		// flatpak allows a leading "-" in some elements; refused here, so no id reads as an option
		if p == "" || (p[0] >= '0' && p[0] <= '9') || p[0] == '-' {
			return false
		}
		for _, c := range p {
			ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' && i < len(parts)-1
			if !ok {
				return false
			}
		}
	}
	return true
}

// flatpakUserDir is where `flatpak --user` keeps its installation.
func flatpakUserDir() string {
	if d := os.Getenv("FLATPAK_USER_DIR"); d != "" && filepath.IsAbs(d) {
		return d
	}
	if h := os.Getenv("XDG_DATA_HOME"); h != "" && filepath.IsAbs(h) {
		return filepath.Join(h, "flatpak")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "flatpak")
}

// flatpakSystemDir is the machine-wide installation.
const flatpakSystemDir = "/var/lib/flatpak"

// flatpakExportDirs are the data directories with the .desktop files and icons
// of installed Flatpak apps, the user's first, as flatpak's own profile script
// puts them in front of XDG_DATA_DIRS. A system service usually starts without
// that script, so xdgDataDirs adds them itself.
func flatpakExportDirs() []string {
	return []string{filepath.Join(flatpakUserDir(), "exports", "share"), filepath.Join(flatpakSystemDir, "exports", "share")}
}

// flatpakEnv: messages in English (they are parsed), the rest as the agent's.
func flatpakEnv() []string {
	env := []string{}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "LANG=") && !strings.HasPrefix(e, "LANGUAGE=") && !strings.HasPrefix(e, "LC_") {
			env = append(env, e)
		}
	}
	return append(env, "LC_ALL=C.UTF-8", "LANGUAGE=")
}

// flatpakCmd builds `flatpak <args>` (replaced nowhere: tests put a fake
// flatpak on PATH).
func flatpakCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "flatpak", args...)
	cmd.Env = flatpakEnv()
	cmd.Dir, _ = os.UserHomeDir()
	cmd.Stdin = nil
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// The commands the store runs. Every app id has passed validFlatpakID. -y
// answers flatpak's questions; without --noninteractive it lists what it will
// install (runtimes too) and reports progress, which the job shows. Its
// standard input is empty, so a question -y does not answer ends it.
func flatpakInstallArgs(id string) []string {
	return []string{"install", "--user", "-y", flathubRemote, id}
}
func flatpakUpdateArgs(id string) []string {
	return []string{"update", "--user", "-y", id}
}
func flatpakUninstallArgs(id string) []string {
	return []string{"uninstall", "--user", "-y", id}
}
func flatpakRemoteAddArgs() []string {
	return []string{"remote-add", "--user", "--if-not-exists", flathubRemote, flathubRepoFile}
}

// ---- what is installed ----

type fhInstalled struct {
	ID      string
	Name    string
	Version string
}

// parseFlatpakList reads `flatpak list --columns=application,name,version`
// (tab-separated when not on a terminal).
func parseFlatpakList(out string) []fhInstalled {
	var list []fhInstalled
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(f) == 0 || !validFlatpakID(strings.TrimSpace(f[0])) {
			continue
		}
		a := fhInstalled{ID: strings.TrimSpace(f[0])}
		if len(f) > 1 {
			a.Name = strings.TrimSpace(f[1])
		}
		if len(f) > 2 {
			a.Version = strings.TrimSpace(f[2])
		}
		list = append(list, a)
	}
	return list
}

// parseFlatpakIDs reads one app id per line (first column).
func parseFlatpakIDs(out string) map[string]bool {
	ids := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		id, _, _ := strings.Cut(strings.TrimSpace(l), "\t")
		if validFlatpakID(id) {
			ids[id] = true
		}
	}
	return ids
}

type flathubState struct {
	mu        sync.Mutex
	listAt    time.Time
	installed []fhInstalled
	updAt     time.Time
	updates   map[string]bool
	updErr    error
}

var flathub = &flathubState{}

const (
	fhInstalledTTL = 5 * time.Second
	fhUpdatesTTL   = 10 * time.Minute
)

func (s *flathubState) invalidate() {
	s.mu.Lock()
	s.listAt, s.updAt = time.Time{}, time.Time{}
	s.mu.Unlock()
}

// list returns this user's installed Flatpak apps (none without flatpak).
func (s *flathubState) list() []fhInstalled {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.listAt.IsZero() && time.Since(s.listAt) < fhInstalledTTL {
		return s.installed
	}
	s.installed, s.listAt = nil, time.Now()
	if !onPath("flatpak") {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := flatpakCmd(ctx, "list", "--user", "--app", "--columns=application,name,version").Output()
	if err == nil {
		s.installed = parseFlatpakList(string(out))
	}
	return s.installed
}

// pendingUpdates asks Flathub which installed apps have updates (network,
// cached); force skips the cache.
func (s *flathubState) pendingUpdates(force bool) (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && !s.updAt.IsZero() && time.Since(s.updAt) < fhUpdatesTTL {
		return s.updates, s.updErr
	}
	if !onPath("flatpak") {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd := flatpakCmd(ctx, "remote-ls", "--user", "--updates", "--app", "--columns=application")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	s.updAt = time.Now()
	if err != nil {
		s.updErr = fmt.Errorf("flatpak: %s", firstLine(stderr.String(), err))
		return s.updates, s.updErr
	}
	s.updates, s.updErr = parseFlatpakIDs(string(out)), nil
	return s.updates, nil
}

// cachedUpdates: the last answer, without asking Flathub.
func (s *flathubState) cachedUpdates() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updates
}

func firstLine(s string, err error) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return err.Error()
	}
	l, _, _ := strings.Cut(s, "\n")
	return strings.TrimPrefix(l, "error: ")
}

// exportedDesktopID is the .desktop file flatpak exported for an installed
// app, which ZeroDesk's Apps lists and opens (apps.go), or "".
func exportedDesktopID(id string) string {
	for _, d := range flatpakExportDirs() {
		if regularFile(filepath.Join(d, "applications", id+".desktop")) {
			return id
		}
	}
	return ""
}

// annotate adds this user's installed version, pending update and desktop id.
func (s *flathubState) annotate(apps []fhApp) []fhApp {
	inst := map[string]fhInstalled{}
	for _, a := range s.list() {
		inst[a.ID] = a
	}
	upd := s.cachedUpdates()
	for i := range apps {
		if a, ok := inst[apps[i].ID]; ok {
			apps[i].Installed = a.Version
			if apps[i].Installed == "" {
				apps[i].Installed = "installed" // flatpak knows no version for some apps
			}
			apps[i].Update = upd[a.ID]
			apps[i].DesktopID = exportedDesktopID(a.ID)
		}
	}
	return apps
}

// installedApps describes the installed apps without asking Flathub's API:
// the icon is the one Flathub's repository publishes for each app id.
func (s *flathubState) installedApps() []fhApp {
	arch := flathubArch()
	var out []fhApp
	for _, a := range s.list() {
		x := fhApp{catalogApp: catalogApp{ID: a.ID, Package: a.ID, Title: a.Name, Version: a.Version, Categories: []string{}}}
		if x.Title == "" {
			x.Title = a.ID
		}
		if arch != "" {
			x.Icon = fhAssetURL("https://" + flathubMediaHost + "/repo/appstream/" + arch + "/icons/128x128/" + a.ID + ".png")
		}
		out = append(out, x)
	}
	return s.annotate(out)
}

// GET /api/flathub/status[?refresh=1]: whether flatpak and the Flathub remote
// are there, the installed apps and which have updates.
func handleFlathubStatus(w http.ResponseWriter, r *http.Request) {
	has := onPath("flatpak")
	res := map[string]any{
		"flatpak":           has,
		"arch":              flathubArch(),
		"graphical_session": graphicalEnv() != nil,
		"package_manager":   pkgManagerName(),
		"remote":            false,
		"apps":              []fhApp{},
	}
	if has {
		res["remote"] = flathubRemoteAdded(r.Context())
		if _, err := flathub.pendingUpdates(r.URL.Query().Get("refresh") == "1"); err != nil {
			res["updates_error"] = err.Error()
		}
		if apps := flathub.installedApps(); apps != nil {
			res["apps"] = apps
		}
	}
	writeJSON(w, http.StatusOK, res)
}

func flathubRemoteAdded(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := flatpakCmd(ctx, "remotes", "--user", "--columns=name").Output()
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(l) == flathubRemote {
			return true
		}
	}
	return false
}

// ---- running flatpak with progress ----

var (
	// the operations flatpak lists before it starts, one per row:
	// " 1.\t   \torg.freedesktop.Platform\t24.08\ti\tflathub\t< 180.4 MB"
	reFlatpakRow = regexp.MustCompile(`^\s*(\d+)\.\s+(?:\S+\s+)??([A-Za-z_][\w.-]*\.[\w.-]+)\s+\S+\s+[iur](?:\s|$)`)
	// "Installing 2/5… ████ 45%  3.1 MB/s" ("2/5" only when there are several)
	reFlatpakBar = regexp.MustCompile(`^(Installing|Updating|Uninstalling)(?:\s+(\d+)/(\d+))?(?:…|\.\.\.)(?:.*?(\d{1,3})%)?`)
	// --noninteractive: "Installing runtime/org.freedesktop.Platform/x86_64/24.08"
	reFlatpakQuiet = regexp.MustCompile(`^(Installing|Updating|Uninstalling)\s+(?:app|runtime)/([^/\s]+)/`)
)

// flatpakProgress turns flatpak's output into the job's progress: which
// operation runs (the app, or a runtime it needs, which can be large) and,
// as flatpak reports it, how far it is.
type flatpakProgress struct {
	ids  map[int]string // operation number -> what it installs
	pct  float64        // 0..1, -1 unknown
	step string
}

func (p *flatpakProgress) feed(line string) {
	line = strings.TrimSpace(line)
	if m := reFlatpakRow.FindStringSubmatch(line); m != nil {
		n, _ := strconv.Atoi(m[1])
		if p.ids == nil {
			p.ids = map[int]string{}
		}
		p.ids[n] = m[2]
		return
	}
	if m := reFlatpakBar.FindStringSubmatch(line); m != nil {
		n, total := 1, max(len(p.ids), 1)
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
			total, _ = strconv.Atoi(m[3])
		}
		if total < 1 || n < 1 || n > total {
			return
		}
		p.step = p.ids[n]
		frac := 0.0
		if m[4] != "" {
			v, _ := strconv.Atoi(m[4])
			frac = float64(min(v, 100)) / 100
		}
		// flatpak starts again from 0 % for each stage of an operation:
		// the job's progress only ever moves forward
		p.pct = max(p.pct, (float64(n-1)+frac)/float64(total))
		return
	}
	if m := reFlatpakQuiet.FindStringSubmatch(line); m != nil {
		p.step = m[2]
	}
}

// runLines runs cmd and hands every line of its output (stdout and stderr,
// lines ended by \n or \r) to fn. The error carries flatpak's own message.
func runLines(cmd *exec.Cmd, fn func(string)) error {
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	var last string
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		sc.Split(scanCRLF)
		for sc.Scan() {
			l := sc.Text()
			if strings.TrimSpace(l) != "" {
				last = l
				fn(l)
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	if err != nil {
		if msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(last), "error: ")); msg != "" {
			return errors.New(msg)
		}
	}
	return err
}

// scanCRLF splits on \n and on \r (progress lines redraw with \r).
func scanCRLF(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// ---- installing flatpak itself ----

// pkgManagers: how each distribution family installs the flatpak package.
// The first one on PATH is used.
var pkgManagers = []struct {
	name string
	argv []string
}{
	{"apt", []string{"sh", "-c", `export DEBIAN_FRONTEND=noninteractive
exec </dev/null
apt-get install -y -o Dpkg::Use-Pty=0 -o APT::Status-Fd=1 flatpak || { apt-get update -o APT::Status-Fd=1 && apt-get install -y -o Dpkg::Use-Pty=0 -o APT::Status-Fd=1 flatpak; }`}},
	{"dnf", []string{"dnf", "install", "-y", "flatpak"}},
	{"zypper", []string{"zypper", "--non-interactive", "install", "flatpak"}},
	{"pacman", []string{"pacman", "-S", "--noconfirm", "--needed", "flatpak"}},
	{"apk", []string{"apk", "add", "flatpak"}},
}

var pkgManagerBins = map[string]string{"apt": "apt-get", "dnf": "dnf", "zypper": "zypper", "pacman": "pacman", "apk": "apk"}

func pkgManagerName() string {
	for _, p := range pkgManagers {
		if onPath(pkgManagerBins[p.name]) {
			return p.name
		}
	}
	return ""
}

func pkgManagerArgv(name string) []string {
	for _, p := range pkgManagers {
		if p.name == name {
			return p.argv
		}
	}
	return nil
}

// rootCmd runs argv as root for this one command: with the password on
// sudo's stdin and -k (nothing stays cached), or with -n where sudo needs none.
func rootCmd(ctx context.Context, argv []string, password string, needPassword bool) *exec.Cmd {
	prefix := []string{"-n"}
	if needPassword {
		prefix = []string{"-k", "-S", "-p", ""}
	}
	cmd := exec.CommandContext(ctx, "sudo", append(prefix, argv...)...)
	if needPassword {
		cmd.Stdin = strings.NewReader(password + "\n")
	}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

var flathubSetupLock sync.Mutex

// POST /api/flathub/setup {"password"}: install the flatpak package (as the
// administrator) when it is missing, then add Flathub for this user.
// Streams lines like the CardputerZero Store's install, ending "[exit] 0|<error>".
func handleFlathubSetup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	if !flathubSetupLock.TryLock() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Flatpak is being installed"})
		return
	}
	defer flathubSetupLock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	need := !onPath("flatpak")
	pm := pkgManagerName()
	if need && pm == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this machine has no package manager ZeroDesk knows (apt, dnf, zypper, pacman, apk)"})
		return
	}
	if need && writeAdminError(w, checkAdmin(ctx, body.Password), nil) {
		return
	}
	lw := newLineStream(w)
	if need {
		adminMu.Lock()
		err := runLines(rootCmd(ctx, pkgManagerArgv(pm), body.Password, !sudoWithoutPassword(ctx)), lw.line)
		adminMu.Unlock()
		if err == nil && !onPath("flatpak") {
			err = errors.New("flatpak was not installed")
		}
		if err != nil {
			lw.line("[exit] " + err.Error())
			return
		}
	}
	if err := runLines(flatpakCmd(ctx, flatpakRemoteAddArgs()...), lw.line); err != nil {
		lw.line("[exit] " + err.Error())
		return
	}
	flathub.invalidate()
	lw.line("[exit] 0")
}
