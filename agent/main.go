// ZeroDesk agent: a small HTTP/WebSocket service that runs on the
// CardputerZero and exposes its screen, keyboard, apps, files and a shell
// to the macOS-style web desktop in ../web.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:web
var webFS embed.FS

type server struct {
	opURLsMu   sync.Mutex // the addresses last written to 1Password (onepassword.go)
	opLastURLs string
	tokenMu    sync.RWMutex
	token      string // device access token; "" with -no-auth
	noAuth     bool
	// credMu: signing in with the token and replacing the token never
	// interleave (Settings › Sign Out All).
	credMu sync.Mutex
	conns  liveConns

	sessions   *sessionStore // nil with -no-auth
	peers      *peerStore    // other devices on this desktop (peers.go)
	peerWins   peerWindows   // their windows open here: /p/<capability>/ (peers.go)
	loginLimit *attemptLimiter
	pairLimit  *attemptLimiter
	hosts      *hostPolicy
	zagent     zagentTickets

	screen  *screenHub
	keys    *keyInjector
	apps    *appManager
	vnc     *desktopVNC
	vapps   *vappManager
	webapps *webApps

	kbdMatch string
	fbPath   string
	pair     pairState

	https     *httpsManager // the secure address (https.go)
	handoffs  handoffStore  // HTTP → HTTPS sign-in keys (https_api.go)
	codeLimit *attemptLimiter
}

func main() {
	ensureSessionEnv()

	addr := flag.String("addr", ":8686", "listen address")
	extra := flag.String("also", ":80", "additional listen address (e.g. :80 so http://cardputerzero.local works); empty to disable")
	lanNameFlag := flag.String("lan-name", lanNameHost, "mDNS name to publish for this device while no other device on the network uses it (lanname.go); empty to disable")
	fbPath := flag.String("fb", "/dev/fb0", "framebuffer device of the internal LCD")
	kbdName := flag.String("kbd", "tca8418", "substring of the internal keyboard's input device name")
	noAuth := flag.Bool("no-auth", false, "disable token check (development only)")
	platformFlag := flag.String("platform", "auto", "auto, cp0 (CardputerZero) or generic (any other Linux machine)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	signinCode := flag.Bool("signin-code", false, "print a sign-in code for zerodesk.cc (or a one-time link) and exit")
	signinWait := flag.Duration("wait", 0, "with -signin-code: how long to wait for the secure address")
	machine := flag.Bool("machine", false, "with -signin-code: end with ZERODESK_* lines for scripts")
	claim := flag.Bool("claim", false, "store a claim code from zerodesk.cc, read from standard input, and exit")
	signinLinkFlag := flag.Bool("signin-link", false, "print a one-time sign-in link to this device and exit")
	httpsMode := flag.String("https", "", "set the secure address mode (zerodesk, off, domain, server) and exit")
	httpsDomain := flag.String("domain", "", "with -https domain: the zone on Cloudflare")
	cfDNSToken := flag.String("cloudflare-dns-token", "", "with -https domain: a Cloudflare API token for that zone (DNS:Edit); - reads it from standard input")
	certServer := flag.String("cert-server", "", "with -https server: the issuing server's https URL")
	checkToken := flag.String("check-token", "", "read a value on standard input and exit 0 when this device accepts it as a cloudflare-tunnel token or tailscale auth key, 1 when not")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if *checkToken != "" {
		os.Exit(runCheckToken(os.Stdin, os.Stderr, *checkToken))
	}
	if *signinCode || *claim || *signinLinkFlag || *httpsMode != "" {
		// these work on the service account's files, also under sudo
		if err := becomeServiceAccount(); err != nil {
			fmt.Fprintln(os.Stderr, "zerodesk:", err)
			os.Exit(1)
		}
		adoptTestBedEnv(httpsDir()) // cli_testbed.go
	}
	if *signinCode {
		os.Exit(runSigninCodeMachine(os.Stdout, *signinWait, *machine))
	}
	if *claim {
		os.Exit(runClaim(os.Stdin))
	}
	if *signinLinkFlag {
		os.Exit(runSigninLink(os.Stdout))
	}
	if *httpsMode != "" {
		os.Exit(runHTTPSCommand(os.Stdout, os.Stdin, *httpsMode, *httpsDomain, *cfDNSToken, *certServer))
	}
	p, err := resolvePlatform(*platformFlag)
	if err != nil {
		log.Fatal(err)
	}
	platform = p
	applyMemoryLimit()
	// the launcher entry: same binary, started as zerodesk-cp0-screen (the
	// package) or zerodesk-screen (a development install), or with `screen`
	if b := filepath.Base(os.Args[0]); b == "zerodesk-cp0-screen" || b == "zerodesk-screen" || flag.Arg(0) == "screen" {
		adoptTestBedEnv(httpsDir()) // cli_testbed.go
		os.Exit(runDeviceScreen(*fbPath, strings.ToLower(*kbdName)))
	}
	// backends of the bundled hardware apps: `zerodesk hw <app>` (hw.go)
	if flag.Arg(0) == "hw" {
		os.Exit(runHW(flag.Args()[1:]))
	}

	token := ""
	var sessions *sessionStore
	if !*noAuth {
		var err error
		token, err = loadOrCreateToken()
		if err != nil {
			log.Fatalf("token: %v", err)
		}
		if sessions, err = newSessionStore(configDir()); err != nil {
			log.Fatalf("sessions: %v", err)
		}
	}

	if err := publishTestBedEnv(httpsDir()); err != nil { // cli_testbed.go
		log.Printf("https: cannot publish the test-bed settings: %v", err)
	}
	s := &server{
		token:      token,
		noAuth:     *noAuth,
		sessions:   sessions,
		peers:      newPeerStore(),
		loginLimit: newAttemptLimiter(10, 10*time.Minute),
		pairLimit:  newAttemptLimiter(6, 10*time.Minute),
		codeLimit:  newAttemptLimiter(10, 10*time.Minute),
		https:      newHTTPSManager(httpsDir()),
		hosts:      loadHostPolicy(),
		screen:     newScreenHub(*fbPath),
		keys:       newKeyInjector(*kbdName),
		apps:       newAppManager(),
		vnc:        newDesktopVNC(),
		vapps:      newVappManager(),

		kbdMatch: strings.ToLower(*kbdName),
		fbPath:   *fbPath,
	}
	s.webapps = newWebApps(s.apps)
	s.webapps.track = s.conns.trackAll
	if s.sessions != nil {
		// a signed-out browser's web-app windows, terminals and other open
		// connections stop working too
		s.sessions.onRevoke = func(id string) {
			s.webapps.revokeOwner(id)
			s.conns.closeOwner(id)
		}
		s.webapps.ownerAlive = s.sessions.has
		// expired sessions are removed for good, and what they opened closes
		go func() {
			for range time.Tick(time.Minute) {
				s.sessions.sweepExpired()
			}
		}()
	}
	s.apps.keys = s.keys
	s.apps.ensureLauncherRunning() // CardputerZero only

	mux := s.routes()

	handler := logRequests(s.guard(s.zagentWebHost(mux)))
	startAlsoListen(*extra, handler) // port80.go
	startLANName(*lanNameFlag)       // lanname.go
	// the main port first: if it cannot be opened, nothing below has started
	// (no port mapping or tunnel is left behind)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	// links and reports use the listener's real address and port (port80.go)
	setMainListener(ln.Addr())
	s.startConnectors() // Tailscale, port forwarding, Cloudflare Tunnel (connectors.go)
	s.https.onChange = func() { publishServing(); lanDiscovery.refresh(); s.addressesChanged() }
	go s.https.run(context.Background()) // the secure address (https.go)
	startDiscovery()                     // _zerodesk._tcp on the LAN (discovery.go)
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	also := ""
	if *extra != "" {
		also = " and " + *extra
	}
	log.Printf("zerodesk %s (%s) listening on %s (HTTP and HTTPS)%s (auth=%v)", version, platform, *addr, also, !*noAuth)
	// HTTP and HTTPS on one port: the first byte decides (https_listener.go)
	err = srv.Serve(newSniffListener(ln, s.https.tlsConfig()))
	shutdownConnectors() // the port mapping and tunnel go with the service
	log.Fatal(err)
}

// loadOrCreateToken keeps one random access token per device in
// ~/.config/zerodesk/token so the URL stays stable across restarts.
func loadOrCreateToken() (string, error) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".config", "zerodesk")
	path := filepath.Join(dir, "token")
	if b, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(string(b)); t != "" {
			return t, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	t := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(t+"\n"), 0o600); err != nil {
		return "", err
	}
	return t, nil
}

func (s *server) validToken(t string) bool {
	s.tokenMu.RLock()
	defer s.tokenMu.RUnlock()
	return s.token != "" && subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

// rotateToken replaces the device access token (Settings › Signed-in
// browsers › reset). Old zd_token cookies and copies of the token stop working.
func (s *server) rotateToken() error {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".config", "zerodesk", "token")
	t := randomHex(12)
	if err := writeFileAtomic(path, []byte(t+"\n")); err != nil {
		return err
	}
	s.tokenMu.Lock()
	s.token = t
	s.tokenMu.Unlock()
	log.Printf("auth: device access token replaced")
	return nil
}

// authenticate finds what authorises r: a browser session (zd_session), an
// old zd_token cookie (exchanged for a session on the spot), or the access
// token in X-ZeroDesk-Token (scripts). It may set cookies on w.
func (s *server) authenticate(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	r2, status := s.authenticateStatus(w, r)
	return r2, status == 0
}

// authenticateStatus is authenticate with the status to answer a refusal
// with (401).
func (s *server) authenticateStatus(w http.ResponseWriter, r *http.Request) (*http.Request, int) {
	if s.noAuth {
		return r, 0
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if rec, ok, refresh := s.sessions.lookup(c.Value); ok && s.sessionUsableHere(rec, r) {
			if refresh {
				setSessionCookie(w, r, c.Value)
			}
			return r.WithContext(withSession(r.Context(), rec)), 0
		}
	}
	// Up to 0.4.x a browser kept the device access token in zd_token. That
	// cookie no longer signs anyone in (it was the same for every browser and
	// could not be signed out): the browser pairs once more, and the sign-in
	// page says why.
	if c, err := r.Cookie(legacyCookie); err == nil && c.Value != "" {
		clearCookie(w, legacyCookie)
		setNotice(w, noticeUpgraded)
	}
	if t := r.Header.Get("X-ZeroDesk-Token"); t != "" && s.validToken(t) {
		return r, 0
	}
	return r, http.StatusUnauthorized
}

// sessionUsableHere: a Zagent session (handed off to zagent.local) works
// only there and only while the session it came from is signed in; other
// sessions do not work on zagent.local. No session works on the shared
// name zerodesk.local.
func (s *server) sessionUsableHere(rec sessionRec, r *http.Request) bool {
	if onSharedName(r) {
		return false // lanname.go: a cookie there belongs to no device in particular
	}
	onZagent := requestHost(r) == zagentHost
	if rec.Method == "zagent" {
		return onZagent && s.sessions.has(rec.ParentID)
	}
	return !onZagent
}

// testHookAfterAuth runs between the sign-in check and the registration of
// a long-lived connection (tests sign the session out there).
var testHookAfterAuth func()

func (s *server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r2, status := s.authenticateStatus(w, r)
		if status != 0 {
			writeJSON(w, status, map[string]string{"error": "unauthorized"})
			return
		}
		rec, _ := sessionFrom(r2)
		if testHookAfterAuth != nil {
			testHookAfterAuth()
		}
		// a script or another ZeroDesk desktop (the access token, no browser
		// session): its open connections end when the token is replaced
		owner := rec.ID
		if owner == "" && !s.noAuth {
			owner = tokenConnsOwner
		}
		w2, r3, done := s.conns.track(owner, w, r2)
		defer done()
		// Checked again once registered: a sign-out between the check
		// above and the registration would otherwise miss this connection.
		if rec.ID != "" && !s.sessions.has(rec.ID) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		// The same for the token: replaced between the check and the
		// registration, the connection was registered too late to be closed.
		if owner == tokenConnsOwner && !s.validToken(r.Header.Get("X-ZeroDesk-Token")) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w2, r3)
	}
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	ip := clientIP(r)
	// The attempt is taken before the token is checked, so parallel guesses
	// from one address cannot share the last free attempt.
	ok, wait, slot := s.loginLimit.reserve(ip, time.Now())
	if !ok {
		writeRetryAfter(w, wait)
		return
	}
	tok := strings.TrimSpace(body.Token)
	_, err := s.issueSession(w, r, "token", "", func() bool { return s.noAuth || s.validToken(tok) })
	if errors.Is(err, errBadCredential) {
		time.Sleep(400 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong token"})
		return
	}
	s.loginLimit.refund(ip, slot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// writeRetryAfter answers 429 with how long to wait.
func writeRetryAfter(w http.ResponseWriter, wait time.Duration) {
	writeRetryAfterReason(w, wait, "limit")
}

// writeRetryAfterReason: reason "cooldown" is a short pause between two
// prompts on the device, "limit" is too many attempts.
func writeRetryAfterReason(w http.ResponseWriter, wait time.Duration, reason string) {
	secs := int(wait/time.Second) + 1
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	msg := "too many attempts"
	if reason == "cooldown" {
		msg = "a new code is coming shortly"
	}
	writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": msg, "reason": reason, "retryIn": secs})
}

func (s *server) handleSession(w http.ResponseWriter, r *http.Request) {
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"keyboard": s.keys.deviceName(),
		"home":     home,
		"hostname": host,
		"user":     user,
		"edition":  edition,
		// so the UI needs no second request to know what this machine offers
		"capabilities": s.capabilities(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// staticHandler serves the embedded web UI. The build step stores a
// pre-compressed .gz next to every text asset, so nothing is compressed at
// request time on the device. index.html is revalidated; hashed assets are
// cached for a year.
func staticHandler(root fs.FS) http.Handler {
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" || strings.HasSuffix(p, "/") {
			p += "index.html"
		}
		switch {
		case strings.Contains(p, "/_app/immutable/") || strings.HasPrefix(p, "_app/immutable/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasPrefix(p, "icons/") && r.URL.Query().Get("v") != "":
			// the UI asks for icons with the build's icon hash (?v=)
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		// revalidation with 304 for everything else
		tag := embedETag(root, p)
		if tag != "" {
			w.Header().Set("ETag", tag)
			if etagMatches(r, tag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			if f, err := root.Open(p + ".gz"); err == nil {
				defer f.Close()
				if ct := mime.TypeByExtension(path.Ext(p)); ct != "" {
					w.Header().Set("Content-Type", ct)
				}
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Add("Vary", "Accept-Encoding")
				_, _ = io.Copy(w, f)
				return
			}
		}
		if _, err := fs.Stat(root, p); err != nil {
			// single-page app: unknown routes fall back to index.html
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			files.ServeHTTP(w, r2)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only state-changing calls are logged: polling GETs would keep writing
		// to the journal (and the SD card) every few seconds.
		if r.Method != http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s", r.Method, r.URL.Path)
		}
		h.ServeHTTP(w, r)
	})
}

func init() {
	// not in Go's built-in table, and /etc/mime.types may lack it
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}
