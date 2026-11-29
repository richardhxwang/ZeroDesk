package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func readFixture(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "flathub", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func appIDs(apps []fhApp) []string {
	var ids []string
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	return ids
}

// recorded from GET /collection/popular, plus an arm-only app, a console app
// and an invalid id added to the fixture
func TestFlathubCollectionMapping(t *testing.T) {
	var res fhHits
	readFixture(t, "popular.json", &res)
	got := fhHitAppsFor(res.Hits, "x86_64")
	if want := []string{"org.vinegarhq.Sober", "org.mozilla.firefox", "com.google.Chrome", "com.discordapp.Discord"}; !slices.Equal(appIDs(got), want) {
		t.Fatalf("x86_64 apps = %v, want %v", appIDs(got), want)
	}
	arm := appIDs(fhHitAppsFor(res.Hits, "aarch64"))
	if slices.Contains(arm, "org.vinegarhq.Sober") || !slices.Contains(arm, "org.example.ArmOnly") {
		t.Fatalf("aarch64 apps = %v: Sober is x86_64 only, ArmOnly aarch64 only", arm)
	}
	ff := got[1]
	if ff.Title != "Firefox" || ff.Package != ff.ID || ff.Author == "" || ff.Summary == "" {
		t.Errorf("firefox = %+v", ff.catalogApp)
	}
	if !strings.HasPrefix(ff.Icon, "/api/flathub/asset?u=https%3A%2F%2Fdl.flathub.org%2F") {
		t.Errorf("icon not through the agent: %q", ff.Icon)
	}
	if !slices.Equal(ff.Categories, []string{"network"}) {
		t.Errorf("categories = %v", ff.Categories)
	}
	if _, err := time.Parse(time.RFC3339, ff.UpdatedAt); err != nil || ff.PublishedAt == "" {
		t.Errorf("dates = %q %q", ff.PublishedAt, ff.UpdatedAt)
	}
}

// recorded from GET /appstream/org.gnome.Calculator and /summary/…
func TestFlathubAppstreamMapping(t *testing.T) {
	var as fhAppstream
	var sum fhSummary
	readFixture(t, "appstream.json", &as)
	readFixture(t, "summary.json", &sum)
	a := as.app(&sum)
	if a.ID != "org.gnome.Calculator" || a.Title != "Calculator" || a.Author != "The GNOME Project" {
		t.Fatalf("app = %+v", a.catalogApp)
	}
	if a.Version != "51.1" || a.UpdatedAt == "" {
		t.Errorf("version %q at %q: want the newest stable release", a.Version, a.UpdatedAt)
	}
	if strings.ContainsAny(a.Description, "<>") || strings.Count(a.Description, "\n") != 4 {
		t.Errorf("description not turned into text: %q", a.Description)
	}
	if a.Size != sum.DownloadSize || a.InstalledSize != sum.InstalledSize || a.Size == 0 {
		t.Errorf("sizes %d %d", a.Size, a.InstalledSize)
	}
	if a.Runtime != "org.gnome.Platform" || a.Homepage == "" || a.SourceRepo == "" || !a.Verified {
		t.Errorf("runtime %q homepage %q source %q verified %v", a.Runtime, a.Homepage, a.SourceRepo, a.Verified)
	}
	if !slices.Equal(a.Categories, []string{"utility"}) {
		t.Errorf("categories = %v", a.Categories)
	}
	if len(a.Screenshots) != 2 || !strings.HasPrefix(a.Screenshots[0], "/api/flathub/asset?u=") || strings.Contains(a.Screenshots[0], "224x") {
		t.Errorf("screenshots = %v", a.Screenshots)
	}
}

// The cache stays within its size however large the answers are.
func TestFlathubCacheBounded(t *testing.T) {
	var c fhCache
	big := make([]byte, 5<<20)
	for i := 0; i < 20; i++ {
		c.put(strings.Repeat("k", i+1), big, time.Hour)
		if c.bytes > fhMaxCached {
			t.Fatalf("after %d answers the cache holds %d bytes", i+1, c.bytes)
		}
	}
	if _, ok := c.get(strings.Repeat("k", 20)); !ok {
		t.Fatal("the newest answer was dropped")
	}
	c.put("k", []byte("x"), time.Hour)
	c.put("k", []byte("yy"), time.Hour)
	total := 0
	for _, e := range c.m {
		total += len(e.body)
	}
	if total != c.bytes {
		t.Fatalf("bytes %d, entries hold %d", c.bytes, total)
	}
}

func TestPlainText(t *testing.T) {
	got := plainText("<p>\n  One &amp; two\n</p><ul><li>a</li><li><em>b</em></li></ul>")
	if got != "One & two\n• a\n• b" {
		t.Fatalf("plainText = %q", got)
	}
}

func TestValidFlatpakID(t *testing.T) {
	for id, ok := range map[string]bool{
		"org.gnome.Calculator":                     true,
		"net.sourceforge.tomatoes.IHaveNoTomatoes": true,
		"io.github.some-user.App_2":                true,
		"org.gnome":                                false, // two elements
		"--user.evil.app":                          false,
		"-org.gnome.Calculator":                    false,
		"org.gnome.Calc-ulator":                    false, // "-" in the last element
		"org.1gnome.Calculator":                    false,
		"org..Calculator":                          false,
		"org.gnome.Calculator ":                    false,
		"org.gnome.Calc;rm":                        false,
		"org.gnome.Calc/../x":                      false,
		"":                                         false,
		strings.Repeat("a.", 128) + "b":            false,
	} {
		if validFlatpakID(id) != ok {
			t.Errorf("validFlatpakID(%q) = %v", id, !ok)
		}
	}
}

func TestFlathubMediaHosts(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://dl.flathub.org/media/a/b/icons/128x128/x.png": true,
		"http://dl.flathub.org/media/x.png":                    false,
		"https://flathub.org.evil.example/x.png":               false,
		"https://evil.example/x.png":                           false,
		"https://user@dl.flathub.org/x.png":                    false,
		"https://dl.flathub.org:8443/x.png":                    false,
	} {
		if _, got := fhMediaURL(raw); got != ok {
			t.Errorf("fhMediaURL(%q) = %v", raw, got)
		}
	}
	for _, raw := range []string{"https://evil.example/x.png", "https://dl.flathub.org/repo/flathub.flatpakrepo"} {
		rec := httptest.NewRecorder()
		handleFlathubAsset(rec, httptest.NewRequest("GET", "/api/flathub/asset?u="+raw, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", raw, rec.Code)
		}
	}
	if fhAssetURL("https://evil.example/x.png") != "" {
		t.Error("a foreign icon got an asset link")
	}
}

// The list route asks Flathub once, then answers from the cache; when
// Flathub fails it falls back to the last answer.
func TestFlathubListCache(t *testing.T) {
	asGeneric(t)
	t.Setenv("PATH", t.TempDir()) // no flatpak
	b, _ := os.ReadFile(filepath.Join("testdata", "flathub", "popular.json"))
	var hits, fail atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() == 1 {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path != "/collection/popular" || r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("locale") != "ja" {
			t.Errorf("asked %s", r.URL)
		}
		w.Write(b)
	}))
	defer srv.Close()
	old := flathubAPIBase
	flathubAPIBase = srv.URL
	flathubCache = fhCache{}
	t.Cleanup(func() { flathubAPIBase = old; flathubCache = fhCache{} })

	get := func(q string) (int, []fhApp) {
		rec := httptest.NewRecorder()
		handleFlathubList(rec, httptest.NewRequest("GET", "/api/flathub/list?"+q, nil))
		var res struct{ Apps []fhApp }
		json.NewDecoder(rec.Body).Decode(&res)
		return rec.Code, res.Apps
	}
	if code, apps := get("c=popular&per=500&lang=ja"); code != 200 || len(apps) == 0 {
		t.Fatalf("list: %d %d apps", code, len(apps))
	}
	get("c=popular&per=500&lang=ja")
	if hits.Load() != 1 {
		t.Fatalf("Flathub asked %d times, want 1 (cached)", hits.Load())
	}
	fail.Store(1)
	if code, apps := get("c=popular&per=100&lang=ja&refresh=1"); code != 200 || len(apps) == 0 {
		t.Fatalf("Flathub down: %d, %d apps; want the last answer", code, len(apps))
	}
	if code, _ := get("c=cat:../../admin"); code != http.StatusBadRequest {
		t.Fatalf("unknown category: %d", code)
	}
}

// Flathub reports more pages than this device reads: the count it passes on
// is the pages it can serve, and a page past it is refused instead of being
// answered with the last one (Astra round 5, item 46).
func TestFlathubListPagesReachable(t *testing.T) {
	asGeneric(t)
	t.Setenv("PATH", t.TempDir()) // no flatpak
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("page")
		asked = append(asked, p)
		fmt.Fprintf(w, `{"hits":[{"app_id":"org.test.Page%s","name":"Page %s","type":"desktop-application"}],"totalPages":%d,"totalHits":%d}`, p, p, fhPageMax+1, (fhPageMax+1)*1)
	}))
	defer srv.Close()
	old := flathubAPIBase
	flathubAPIBase = srv.URL
	flathubCache = fhCache{}
	t.Cleanup(func() { flathubAPIBase = old; flathubCache = fhCache{} })

	get := func(q string) (int, int, int, []fhApp) {
		rec := httptest.NewRecorder()
		handleFlathubList(rec, httptest.NewRequest("GET", "/api/flathub/list?c=popular&"+q, nil))
		var res struct {
			Apps  []fhApp
			Page  int
			Pages int
		}
		json.NewDecoder(rec.Body).Decode(&res)
		return rec.Code, res.Page, res.Pages, res.Apps
	}
	code, page, pages, apps := get("page=1")
	if code != 200 || page != 1 || pages != fhPageMax || len(apps) != 1 || apps[0].ID != "org.test.Page1" {
		t.Fatalf("first page: %d page %d of %d, %v; want page 1 of %d", code, page, pages, apps, fhPageMax)
	}
	last := strconv.Itoa(fhPageMax)
	code, page, pages, apps = get("page=" + last)
	if code != 200 || page != fhPageMax || pages != fhPageMax || len(apps) != 1 || apps[0].ID != "org.test.Page"+last {
		t.Fatalf("last page: %d page %d of %d, %v", code, page, pages, apps)
	}
	n := len(asked)
	for _, q := range []string{"page=" + strconv.Itoa(fhPageMax+1), "page=0", "page=x"} {
		if code, _, _, apps := get(q); code != http.StatusBadRequest || len(apps) != 0 {
			t.Errorf("%s: %d with %d apps, want 400 and none", q, code, len(apps))
		}
	}
	if len(asked) != n {
		t.Errorf("a refused page still asked Flathub: %v", asked[n:])
	}
}

// fakeFlatpak puts a flatpak on PATH that records its arguments, one call per
// line, and prints a recorded transaction.
func fakeFlatpak(t *testing.T, exit int) (logPath string) {
	t.Helper()
	dir := t.TempDir()
	logPath = filepath.Join(dir, "calls")
	script := `#!/bin/sh
printf '%s|' "$@" >> "` + logPath + `"
printf 'LC_ALL=%s\n' "$LC_ALL" >> "` + logPath + `"
case "$1" in
install)
	printf 'Looking for matches\342\200\246\n\n 1.\t   \torg.freedesktop.Platform\t24.08\ti\tflathub\t< 180.4\302\240MB\n 2.\t   \torg.example.App\tstable\ti\tflathub\t< 1.2\302\240MB\n\n'
	printf 'Installing 1/2\342\200\246 \342\226\210\342\226\210    40%%  3.1\302\240MB/s\r'
	printf 'Installing 2/2\342\200\246 \342\226\210\342\226\210   100%%  2.0\302\240MB/s\n'
	printf 'Installation complete.\n' ;;
esac
exit ` + string(rune('0'+exit)) + `
`
	writeFile(t, filepath.Join(dir, "flatpak"), script)
	if err := os.Chmod(filepath.Join(dir, "flatpak"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return logPath
}

func TestFlatpakJobCommands(t *testing.T) {
	asGeneric(t)
	calls := fakeFlatpak(t, 0)
	j := &storeJob{App: "org.example.App", Action: "install", Pct: -1}
	if err := runFlatpakJob(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(calls)
	want := "remote-add|--user|--if-not-exists|flathub|https://dl.flathub.org/repo/flathub.flatpakrepo|LC_ALL=C.UTF-8\n" +
		"install|--user|-y|flathub|org.example.App|LC_ALL=C.UTF-8\n"
	if string(b) != want {
		t.Fatalf("flatpak was run as\n%s\nwant\n%s", b, want)
	}
	if j.Pct != 1 || j.Step != "org.example.App" {
		t.Errorf("progress %v %q", j.Pct, j.Step)
	}
	os.Remove(calls)
	for action, args := range map[string]string{"update": "update|--user|-y|org.example.App|", "uninstall": "uninstall|--user|-y|org.example.App|"} {
		if err := runFlatpakJob(context.Background(), &storeJob{App: "org.example.App", Action: action}); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(calls)
		if !strings.HasPrefix(string(b), args) {
			t.Errorf("%s: %q", action, b)
		}
		os.Remove(calls)
	}
}

func TestFlatpakJobFailure(t *testing.T) {
	asGeneric(t)
	fakeFlatpak(t, 1)
	if err := runFlatpakJob(context.Background(), &storeJob{App: "org.example.App", Action: "update"}); err == nil {
		t.Fatal("a failing flatpak reported success")
	}
}

// A job for an id that is not a Flatpak app id never reaches flatpak.
func TestStoreJobRejectsBadIDs(t *testing.T) {
	asGeneric(t)
	calls := fakeFlatpak(t, 0)
	for _, id := range []string{"--user", "org.gnome", "org.gnome.Calc;id", ""} {
		rec := httptest.NewRecorder()
		body := `{"action":"install","id":` + jsonString(id) + `}`
		handleStoreJobAdd(rec, httptest.NewRequest("POST", "/api/store/jobs", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q: %d", id, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	handleStoreJobAdd(rec, httptest.NewRequest("POST", "/api/store/jobs", strings.NewReader(`{"action":"rm -rf","id":"org.gnome.Calculator"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown action: %d", rec.Code)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Fatal("flatpak was run")
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestFlatpakProgress(t *testing.T) {
	var p flatpakProgress
	p.pct = -1
	for _, l := range []string{
		"Looking for matches…",
		" 1.\t   \torg.freedesktop.Platform.GL.default\t24.08\ti\tflathub\t< 150 MB",
		" 2.\t   \torg.freedesktop.Platform\t24.08\ti\tflathub\t< 180 MB",
		" 3.\t   \torg.example.App\tstable\ti\tflathub\t< 1 MB",
		"Installing 2/3… ████   50%  3.1 MB/s",
	} {
		p.feed(l)
	}
	if p.step != "org.freedesktop.Platform" || p.pct < 0.49 || p.pct > 0.51 {
		t.Fatalf("step %q pct %v, want org.freedesktop.Platform at 0.5", p.step, p.pct)
	}
	// a new stage of the same operation starts again at 0 %: the job does not go back
	p.feed("Installing 2/3… █          10%  1.0 MB/s")
	if p.pct < 0.49 {
		t.Fatalf("progress went back to %v", p.pct)
	}
	// uninstalling lists its operations without remote and size
	var rm flatpakProgress
	rm.feed(" 1.\t   \tnet.sourceforge.tomatoes.IHaveNoTomatoes\tstable\tr")
	rm.feed("Uninstalling…")
	if rm.step != "net.sourceforge.tomatoes.IHaveNoTomatoes" {
		t.Fatalf("uninstall step %q", rm.step)
	}
	// one operation: no "1/1"
	var one flatpakProgress
	one.feed(" 1.\t   \torg.example.App\tstable\ti\tflathub\t< 14.2 MB")
	one.feed("Installing… ███   44%  2.8 MB/s")
	if one.step != "org.example.App" || one.pct != 0.44 {
		t.Fatalf("single op: %q %v", one.step, one.pct)
	}
	// --noninteractive output names the operation only
	var quiet flatpakProgress
	quiet.pct = -1
	quiet.feed("Installing runtime/org.freedesktop.Platform/x86_64/24.08")
	if quiet.step != "org.freedesktop.Platform" || quiet.pct != -1 {
		t.Fatalf("quiet: %q %v", quiet.step, quiet.pct)
	}
}

func TestParseFlatpakList(t *testing.T) {
	got := parseFlatpakList("net.sourceforge.tomatoes.IHaveNoTomatoes\tI Have No Tomatoes\t1.55\norg.gnome.Calculator\tCalculator\t\n\nnot an id\tx\n")
	if len(got) != 2 || got[0].Name != "I Have No Tomatoes" || got[0].Version != "1.55" || got[1].Version != "" {
		t.Fatalf("list = %+v", got)
	}
	if ids := parseFlatpakIDs("org.gnome.Calculator\nbogus\n"); !ids["org.gnome.Calculator"] || len(ids) != 1 {
		t.Fatalf("ids = %v", ids)
	}
}

// Flatpak apps are found even when the service's environment lacks
// flatpak's data directories, the user's before the machine's.
func TestXDGDataDirsIncludeFlatpakExports(t *testing.T) {
	asGeneric(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("FLATPAK_USER_DIR", "")
	t.Setenv("XDG_DATA_DIRS", "/usr/share:/var/lib/flatpak/exports/share")
	data := filepath.Join(home, ".local", "share")
	want := []string{data, filepath.Join(data, "flatpak", "exports", "share"), "/var/lib/flatpak/exports/share", "/usr/share"}
	if got := xdgDataDirs(); !slices.Equal(got, want) {
		t.Fatalf("xdgDataDirs = %v, want %v", got, want)
	}
	// an exported app is listed and has its desktop id
	writeFile(t, filepath.Join(data, "flatpak", "exports", "share", "applications", "org.example.App.desktop"),
		"[Desktop Entry]\nType=Application\nName=Example\nExec=/usr/bin/flatpak run org.example.App\n")
	found := false
	for _, a := range loadApps() {
		found = found || a.ID == "org.example.App"
	}
	if !found {
		t.Fatal("the exported Flatpak app is not among the apps")
	}
	if exportedDesktopID("org.example.App") != "org.example.App" || exportedDesktopID("org.example.Other") != "" {
		t.Fatal("exportedDesktopID")
	}
	// the CardputerZero has no Flatpak
	old := platform
	platform = platformCP0
	defer func() { platform = old }()
	if slices.Contains(xdgDataDirs(), filepath.Join(data, "flatpak", "exports", "share")) {
		t.Fatal("Flatpak directories on the CardputerZero")
	}
}

func TestCapabilitiesAppStore(t *testing.T) {
	asGeneric(t)
	t.Setenv("PATH", t.TempDir())
	s := &server{fbPath: filepath.Join(t.TempDir(), "fb0"), keys: newKeyInjector("tca8418")}
	c := s.capabilities()
	if c.StoreKind != "flathub" || c.Capabilities["store"] || c.Capabilities["flatpak"] {
		t.Fatalf("generic: kind %q store %v flatpak %v", c.StoreKind, c.Capabilities["store"], c.Capabilities["flatpak"])
	}
	if c.Capabilities["app_store"] != (flathubArch() != "") {
		t.Fatalf("app_store = %v on %s", c.Capabilities["app_store"], flathubArch())
	}
	fakeFlatpak(t, 0)
	if !s.capabilities().Capabilities["flatpak"] {
		t.Fatal("flatpak on PATH not reported")
	}
	platform = platformCP0
	if c := s.capabilities(); c.StoreKind != "cp0" || !c.Capabilities["app_store"] || !c.Capabilities["store"] || c.Capabilities["flatpak"] {
		t.Fatalf("cp0: %+v", c)
	}
	if flathubArchOf("amd64") != "x86_64" || flathubArchOf("arm64") != "aarch64" || flathubArchOf("riscv64") != "" {
		t.Fatal("flathubArchOf")
	}
}

// Jobs run one at a time, in order, on their own; a second request for an
// app that is waiting gets the same job; a waiting job can be cancelled.
func TestStoreJobsQueue(t *testing.T) {
	q := &storeJobs{}
	release := make(chan struct{})
	var order []string
	var pw []string
	q.run = func(ctx context.Context, j *storeJob) error {
		order = append(order, j.App)
		pw = append(pw, j.password)
		if j.App == "a.b.first" {
			<-release
		}
		if j.App == "a.b.bad" {
			return errors.New("broken package")
		}
		return nil
	}
	first, _ := q.add(&storeJob{App: "a.b.first", password: "secret"})
	second, _ := q.add(&storeJob{App: "a.b.second"})
	again, _ := q.add(&storeJob{App: "a.b.second"})
	if again.ID != second.ID {
		t.Fatal("a second request queued the app twice")
	}
	third, _ := q.add(&storeJob{App: "a.b.third"})
	bad, _ := q.add(&storeJob{App: "a.b.bad"})
	waitFor(t, func() bool { return state(q, first.ID) == "running" })
	if found, err := q.remove(first.ID); !found || err == nil {
		t.Fatal("a running job was removed")
	}
	if found, err := q.remove(third.ID); !found || err != nil {
		t.Fatal("a waiting job could not be cancelled")
	}
	close(release)
	waitFor(t, func() bool { return state(q, bad.ID) == "failed" })
	if !slices.Equal(order, []string{"a.b.first", "a.b.second", "a.b.bad"}) {
		t.Fatalf("ran %v", order)
	}
	if pw[0] != "secret" {
		t.Fatal("the job did not get its password")
	}
	for _, j := range q.list {
		if j.password != "" {
			t.Fatalf("%s still holds its password after it ran", j.App)
		}
	}
	for _, s := range q.snapshot() {
		if s.ID == bad.ID && s.Error != "broken package" {
			t.Fatalf("error %q", s.Error)
		}
	}
	b, _ := json.Marshal(q.snapshot())
	if strings.Contains(string(b), "secret") {
		t.Fatal("the job list shows a password")
	}
}

func state(q *storeJobs, id string) string {
	for _, j := range q.snapshot() {
		if j.ID == id {
			return j.State
		}
	}
	return ""
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestStoreJobIcon(t *testing.T) {
	for in, want := range map[string]string{
		"/p/0123456789abcdef0123456789abcdef/api/flathub/asset?u=x": "/api/flathub/asset?u=x",
		"/api/store/asset?u=y":           "/api/store/asset?u=y",
		"https://evil.example/x.png":     "",
		"javascript:alert(1)//api/apps/": "",
	} {
		if got := storeJobIcon(in); got != want {
			t.Errorf("storeJobIcon(%q) = %q", in, got)
		}
	}
}

// Two browsers asking for the same new icon at once each download it: every
// request gets the image, none fails because the other moved its temporary
// file first, and no temporary file is left behind.
func TestFlathubAssetConcurrentDownloads(t *testing.T) {
	const n = 24
	img := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 64<<10))
	var arrived atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if arrived.Add(1) == n {
			close(release)
		}
		<-release // all answers at the same moment: the writes and renames overlap
		w.Write(img)
	}))
	defer srv.Close()
	for round := range 4 {
		dir := t.TempDir()
		path := filepath.Join(dir, "icon.png")
		arrived.Store(0)
		release = make(chan struct{})
		errs := make(chan error, n)
		for range n {
			go func() { errs <- fhDownload(context.Background(), srv.URL+"/icon.png", path) }()
		}
		for range n {
			if err := <-errs; err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != string(img) {
			t.Fatalf("round %d: published file: %v (%d bytes)", round, err, len(b))
		}
		if left, _ := filepath.Glob(filepath.Join(dir, "*part*")); len(left) > 0 {
			t.Fatalf("round %d: temporary files left: %v", round, left)
		}
		if left, _ := filepath.Glob(filepath.Join(dir, ".*part*")); len(left) > 0 {
			t.Fatalf("round %d: temporary files left: %v", round, left)
		}
	}
}
