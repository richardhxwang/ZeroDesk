package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The App Store on a generic Linux machine: Flathub. The catalogue comes from
// Flathub's public API (https://flathub.org/api/v2), fetched and cached by
// this machine, so the browser needs no access to Flathub; apps are installed
// for this user with the flatpak command (flathub_cli.go), without root.
// The entries have the shape of the CardputerZero Store's (catalogApp), so the
// same window shows both.

const (
	flathubAPI      = "https://flathub.org/api/v2"
	flathubRepoFile = "https://dl.flathub.org/repo/flathub.flatpakrepo"
	flathubRemote   = "flathub"
	// the host of Flathub's icons and screenshots
	flathubMediaHost = "dl.flathub.org"

	fhMaxResponse = 8 << 20  // one API answer
	fhMaxEntries  = 256      // cached API answers
	fhMaxCached   = 24 << 20 // all of them together
	fhPerPageMax  = 100
	fhPageMax     = 50
	fhQueryMax    = 200
)

// TTLs of cached API answers: lists change during the day, an app's page rarely.
const (
	fhListTTL   = 15 * time.Minute
	fhSearchTTL = 5 * time.Minute
	fhAppTTL    = time.Hour
)

var fhClient = &http.Client{Timeout: 25 * time.Second, CheckRedirect: fhCheckRedirect}

// flathubAPIBase is replaced in tests.
var flathubAPIBase = flathubAPI

// flathubArch is Flathub's name for this machine's architecture, or "" when
// Flathub builds nothing for it.
func flathubArch() string { return flathubArchOf(runtime.GOARCH) }

func flathubArchOf(goarch string) string {
	switch goarch {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	}
	return ""
}

// fhApp is a Flathub app as the window gets it: the CardputerZero Store's
// fields, plus a few only Flathub has.
type fhApp struct {
	catalogApp
	Homepage      string `json:"homepage,omitempty"`
	Verified      bool   `json:"verified,omitempty"`
	InstalledSize int64  `json:"installed_size,omitempty"`
	Runtime       string `json:"runtime,omitempty"`
}

// fhStrings is a string or a list of strings (Flathub uses both).
type fhStrings []string

func (s *fhStrings) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		if one != "" {
			*s = fhStrings{one}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		*s = nil
		return nil // an unexpected type is no category, not a failed catalogue
	}
	*s = many
	return nil
}

// fhTime is Unix seconds, sent as a number or a string.
type fhTime int64

func (t *fhTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		*t = 0
		return nil
	}
	*t = fhTime(n)
	return nil
}

func (t fhTime) iso() string {
	if t <= 0 {
		return ""
	}
	return time.Unix(int64(t), 0).UTC().Format(time.RFC3339)
}

// fhHit is one entry of a collection or a search.
type fhHit struct {
	AppID          string    `json:"app_id"`
	Name           string    `json:"name"`
	Summary        string    `json:"summary"`
	Description    string    `json:"description"`
	Icon           string    `json:"icon"`
	MainCategories fhStrings `json:"main_categories"`
	Developer      string    `json:"developer_name"`
	License        string    `json:"project_license"`
	Type           string    `json:"type"`
	UpdatedAt      fhTime    `json:"updated_at"`
	AddedAt        fhTime    `json:"added_at"`
	Arches         []string  `json:"arches"`
	Verified       bool      `json:"verification_verified"`
}

type fhHits struct {
	Hits       []fhHit `json:"hits"`
	TotalPages int     `json:"totalPages"`
	TotalHits  int     `json:"totalHits"`
}

// usable: a desktop app with a valid id that Flathub builds for arch.
func (h fhHit) usable(arch string) bool {
	if !validFlatpakID(h.AppID) || (h.Type != "" && h.Type != "desktop-application") {
		return false
	}
	return archListed(h.Arches, arch)
}

// archListed: an empty list means Flathub did not say, which counts as yes.
func archListed(arches []string, arch string) bool {
	if len(arches) == 0 {
		return true
	}
	for _, a := range arches {
		if a == arch {
			return true
		}
	}
	return false
}

func (h fhHit) app() fhApp {
	a := fhApp{catalogApp: catalogApp{
		ID: h.AppID, Package: h.AppID, Title: h.Name, Summary: h.Summary,
		Description: plainText(h.Description), Author: h.Developer, License: h.License,
		PublishedAt: h.AddedAt.iso(), UpdatedAt: h.UpdatedAt.iso(), Icon: fhAssetURL(h.Icon),
		Categories: fhCategories(h.MainCategories),
	}, Verified: h.Verified}
	return a
}

// flathubCategories are Flathub's main categories (GET /collection/category).
var flathubCategories = []string{"audiovideo", "development", "education", "game", "graphics", "healthfitness", "network", "office", "science", "system", "utility"}

func knownCategory(c string) bool {
	for _, k := range flathubCategories {
		if k == c {
			return true
		}
	}
	return false
}

// fhCategories maps Flathub's or AppStream's category names to the main
// categories above (AudioVideo -> audiovideo); the first known one leads.
func fhCategories(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range in {
		k := strings.ToLower(strings.ReplaceAll(c, " ", ""))
		if k == "audio" || k == "video" {
			k = "audiovideo"
		}
		if knownCategory(k) && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		out = []string{"utility"}
	}
	return out
}

// ---- AppStream details of one app ----

type fhAppstream struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Summary     string    `json:"summary"`
	Description string    `json:"description"`
	Developer   string    `json:"developer_name"`
	License     string    `json:"project_license"`
	Type        string    `json:"type"`
	Icon        string    `json:"icon"`
	Categories  fhStrings `json:"categories"`
	URLs        struct {
		Homepage   string `json:"homepage"`
		VCSBrowser string `json:"vcs_browser"`
	} `json:"urls"`
	Releases []struct {
		Version   string `json:"version"`
		Timestamp fhTime `json:"timestamp"`
		Type      string `json:"type"`
	} `json:"releases"`
	Screenshots []struct {
		Sizes []struct {
			Width string `json:"width"`
			Src   string `json:"src"`
		} `json:"sizes"`
	} `json:"screenshots"`
	Metadata map[string]any `json:"metadata"`
}

type fhSummary struct {
	DownloadSize  int64    `json:"download_size"`
	InstalledSize int64    `json:"installed_size"`
	Arches        []string `json:"arches"`
	Metadata      struct {
		Runtime string `json:"runtime"`
	} `json:"metadata"`
}

const fhMaxShots = 8

func (s fhAppstream) app(sum *fhSummary) fhApp {
	a := fhApp{catalogApp: catalogApp{
		ID: s.ID, Package: s.ID, Title: s.Name, Summary: s.Summary,
		Description: plainText(s.Description), Author: s.Developer, License: s.License,
		Icon: fhAssetURL(s.Icon), Categories: fhCategories(s.Categories),
		SourceRepo: s.URLs.VCSBrowser,
	}, Homepage: s.URLs.Homepage}
	if v, ok := s.Metadata["flathub::verification::verified"].(bool); ok {
		a.Verified = v
	}
	// the newest stable release (Flathub lists the newest first)
	for _, r := range s.Releases {
		if r.Type == "" || r.Type == "stable" {
			a.Version, a.UpdatedAt = r.Version, r.Timestamp.iso()
			break
		}
	}
	for _, sh := range s.Screenshots {
		if src := pickScreenshot(sh.Sizes); src != "" {
			a.Screenshots = append(a.Screenshots, fhAssetURL(src))
		}
		if len(a.Screenshots) == fhMaxShots {
			break
		}
	}
	if sum != nil {
		a.Size, a.InstalledSize = sum.DownloadSize, sum.InstalledSize
		if rt, _, ok := strings.Cut(sum.Metadata.Runtime, "/"); ok {
			a.Runtime = rt
		}
	}
	return a
}

// pickScreenshot takes the largest size up to 1280 px wide (a window shows
// them about 480 px wide, twice that on a sharp screen), else the smallest.
func pickScreenshot(sizes []struct {
	Width string `json:"width"`
	Src   string `json:"src"`
}) string {
	best, bestW := "", -1
	small, smallW := "", 1<<30
	for _, z := range sizes {
		w, err := strconv.Atoi(z.Width)
		if err != nil || z.Src == "" {
			continue
		}
		if w <= 1280 && w > bestW {
			best, bestW = z.Src, w
		}
		if w < smallW {
			small, smallW = z.Src, w
		}
	}
	if best != "" {
		return best
	}
	return small
}

var (
	reBlockEnd = regexp.MustCompile(`(?i)</(p|li|ul|ol|h\d)>|<br\s*/?>`)
	reListItem = regexp.MustCompile(`(?i)<li[^>]*>`)
	reTag      = regexp.MustCompile(`<[^>]*>`)
)

// plainText turns AppStream's description markup (p, ul/ol/li, em, code)
// into text with one paragraph or list item per line.
func plainText(s string) string {
	// line breaks in the markup are only wrapping; blocks end lines
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	s = reListItem.ReplaceAllString(s, "• ")
	s = reBlockEnd.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// ---- assets: Flathub's icons and screenshots, fetched by this machine ----

func fhAssetURL(u string) string {
	if _, ok := fhMediaURL(u); !ok {
		return ""
	}
	return "/api/flathub/asset?u=" + url.QueryEscape(u)
}

// fhMediaURL accepts only HTTPS addresses on Flathub's media host.
func fhMediaURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Hostname(), flathubMediaHost) {
		return nil, false
	}
	if p := u.Port(); p != "" && p != "443" {
		return nil, false
	}
	return u, true
}

// fhCheckRedirect follows redirects only within Flathub.
func fhCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	u := req.URL
	h := strings.ToLower(u.Hostname())
	if u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") && (h == "flathub.org" || h == flathubMediaHost) {
		return nil
	}
	return fmt.Errorf("refusing to follow a redirect to %s://%s", u.Scheme, u.Host)
}

const maxFlathubAsset = 6 << 20

// GET /api/flathub/asset?u=<icon or screenshot URL from Flathub>
func handleFlathubAsset(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("u")
	u, ok := fhMediaURL(raw)
	if !ok {
		http.Error(w, "not a Flathub asset", http.StatusBadRequest)
		return
	}
	ext := strings.ToLower(filepath.Ext(u.Path))
	if !storeImageExt[ext] {
		http.Error(w, "not an image", http.StatusBadRequest)
		return
	}
	sum := sha1.Sum([]byte(raw))
	path := filepath.Join(storeCacheDir("flathub"), hex.EncodeToString(sum[:])+ext)
	if _, err := os.Stat(path); err != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := fhDownload(ctx, raw, path); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	setFileSafetyHeaders(w.Header())
	http.ServeFile(w, r, path)
}

func fhDownload(ctx context.Context, raw, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	res, err := fhClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("flathub: %s", res.Status)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxFlathubAsset+1))
	if err != nil {
		return err
	}
	if len(b) > maxFlathubAsset {
		return errors.New("image too large")
	}
	return publishCacheFile(path, b)
}

// publishCacheFile publishes data at path (mode 0644) through a temporary file of its own
// in the same folder: requests for the same new image, each downloading it,
// never write into one another's file or rename one that is already gone.
func publishCacheFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o644)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// ---- the API, cached ----

type fhEntry struct {
	at   time.Time
	ttl  time.Duration
	body []byte
}

type fhCache struct {
	mu    sync.Mutex
	m     map[string]fhEntry
	bytes int
}

var flathubCache fhCache

func (c *fhCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || time.Since(e.at) >= e.ttl {
		return nil, false
	}
	return e.body, true
}

// stale returns an expired answer: better than nothing when Flathub is down.
func (c *fhCache) stale(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	return e.body, ok
}

func (c *fhCache) put(key string, body []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]fhEntry{}
	}
	if old, ok := c.m[key]; ok {
		c.bytes -= len(old.body)
		delete(c.m, key)
	}
	if len(c.m) >= fhMaxEntries || c.bytes+len(body) > fhMaxCached {
		// the oldest go first, a quarter at least, until the new one fits
		type kv struct {
			k  string
			at time.Time
		}
		all := make([]kv, 0, len(c.m))
		for k, e := range c.m {
			all = append(all, kv{k, e.at})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
		for i, x := range all {
			if i > len(all)/4 && c.bytes+len(body) <= fhMaxCached {
				break
			}
			c.bytes -= len(c.m[x.k].body)
			delete(c.m, x.k)
		}
	}
	c.m[key] = fhEntry{at: time.Now(), ttl: ttl, body: body}
	c.bytes += len(body)
}

// fhFetch GETs (body nil) or POSTs (JSON body) path below the API and decodes
// the answer into v, through the cache.
func fhFetch(ctx context.Context, path string, q url.Values, body any, ttl time.Duration, force bool, v any) error {
	u := flathubAPIBase + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	key := u + "\x00" + string(payload)
	if b, ok := flathubCache.get(key); ok && !force {
		return json.Unmarshal(b, v)
	}
	b, err := fhRequest(ctx, u, payload)
	if err != nil {
		if old, ok := flathubCache.stale(key); ok {
			return json.Unmarshal(old, v)
		}
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("flathub: %w", err)
	}
	flathubCache.put(key, b, ttl)
	return nil
}

var errFlathubNotFound = errors.New("not on Flathub")

func fhRequest(ctx context.Context, u string, payload []byte) ([]byte, error) {
	method := http.MethodGet
	var rd io.Reader
	if payload != nil {
		method, rd = http.MethodPost, bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := fhClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errFlathubNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("flathub: %s", res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, fhMaxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(b) > fhMaxResponse {
		return nil, errors.New("flathub: answer too large")
	}
	return b, nil
}

// flathubLocale is the API's locale for the window's language.
func flathubLocale(lang string) string {
	switch lang {
	case "zh":
		return "zh_CN"
	case "ja":
		return "ja"
	}
	return "en"
}

// ---- routes ----

// fhCollections are the lists the window can ask for.
var fhCollections = map[string]string{
	"popular":  "/collection/popular",
	"new":      "/collection/recently-added",
	"updated":  "/collection/recently-updated",
	"trending": "/collection/trending",
}

// fhListPath resolves ?c= (a collection, or cat:<category>) to an API path.
func fhListPath(c string) (string, bool) {
	if p, ok := fhCollections[c]; ok {
		return p, true
	}
	if cat, ok := strings.CutPrefix(c, "cat:"); ok && knownCategory(cat) {
		return "/collection/category/" + cat, true
	}
	return "", false
}

func boundedInt(s string, def, lo, hi int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return min(max(n, lo), hi)
}

// GET /api/flathub/list?c=popular|new|updated|trending|cat:<category>&page=&per=&lang=
func handleFlathubList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path, ok := fhListPath(q.Get("c"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown list"})
		return
	}
	// a page past the last one this device reads is refused, not answered with another page
	page := 1
	if s := q.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > fhPageMax {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no such page"})
			return
		}
		page = n
	}
	per := boundedInt(q.Get("per"), 30, 1, fhPerPageMax)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var res fhHits
	api := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(per)}, "locale": {flathubLocale(q.Get("lang"))}}
	if err := fhFetch(ctx, path, api, nil, fhListTTL, q.Get("refresh") == "1", &res); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Flathub cannot be reached: " + err.Error()})
		return
	}
	// pages: how many of them can be read here, the same bound the page number has
	writeJSON(w, http.StatusOK, map[string]any{"apps": flathub.annotate(fhHitApps(res.Hits)), "page": page, "pages": fhReachablePages(res.TotalPages), "total": res.TotalHits})
}

// fhReachablePages is how many pages of a list the UI can ask for: Flathub's count, at most fhPageMax.
func fhReachablePages(total int) int {
	return min(max(total, 1), fhPageMax)
}

func fhHitApps(hits []fhHit) []fhApp { return fhHitAppsFor(hits, flathubArch()) }

func fhHitAppsFor(hits []fhHit, arch string) []fhApp {
	out := make([]fhApp, 0, len(hits))
	for _, h := range hits {
		if h.usable(arch) {
			out = append(out, h.app())
		}
	}
	return out
}

// GET /api/flathub/search?q=&lang=
func handleFlathubSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" || len(query) > fhQueryMax {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad search"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	body := map[string]any{"query": query, "hits_per_page": 60, "page": 1}
	if arch := flathubArch(); arch != "" {
		body["filters"] = []map[string]string{{"filterType": "arches", "value": arch}}
	}
	var res fhHits
	if err := fhFetch(ctx, "/search", url.Values{"locale": {flathubLocale(r.URL.Query().Get("lang"))}}, body, fhSearchTTL, false, &res); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Flathub cannot be reached: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": flathub.annotate(fhHitApps(res.Hits))})
}

// GET /api/flathub/app?id=<app id>&lang=
func handleFlathubApp(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !validFlatpakID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a Flatpak app id"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var as fhAppstream
	err := fhFetch(ctx, "/appstream/"+id, url.Values{"locale": {flathubLocale(r.URL.Query().Get("lang"))}}, nil, fhAppTTL, false, &as)
	if errors.Is(err, errFlathubNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not on Flathub"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Flathub cannot be reached: " + err.Error()})
		return
	}
	if as.ID == "" {
		as.ID = id
	}
	var sum fhSummary
	sp := &sum
	if err := fhFetch(ctx, "/summary/"+id, nil, nil, fhAppTTL, false, &sum); err != nil {
		sp = nil // the page works without sizes
	} else if !archListed(sum.Arches, flathubArch()) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not available for " + runtime.GOARCH})
		return
	}
	writeJSON(w, http.StatusOK, flathub.annotate([]fhApp{as.app(sp)})[0])
}
