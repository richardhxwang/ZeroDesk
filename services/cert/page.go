package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"html"
	"net"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// The zerodesk.cc web app: one HTML page for every app route, plus its
// own scripts, styles and font. Everything is served from this origin;
// the CSP allows nothing else, and no inline script or style.
//
//go:embed web/index.html
var indexTemplate []byte

// indexHTML is the page with a content hash on every /assets/ URL.
// Cloudflare keeps .js for hours whatever Cache-Control says, so a new
// release has to change the URL, not only the file.
var indexHTML = versionAssets(indexTemplate)

var assetRef = regexp.MustCompile(`(href|src)="/assets/([^"?]+)"`)

func versionAssets(page []byte) []byte {
	return assetRef.ReplaceAllFunc(page, func(m []byte) []byte {
		sub := assetRef.FindSubmatch(m)
		body, err := webFiles.ReadFile("web/assets/" + string(sub[2]))
		if err != nil {
			return m
		}
		sum := sha256.Sum256(body)
		return []byte(string(sub[1]) + `="/assets/` + string(sub[2]) + "?v=" + hex.EncodeToString(sum[:5]) + `"`)
	})
}

// web/assets holds app.js and app.css, plus two bundled MIT libraries
// (driver.js for the guide, qrcode-generator for the optional link QR).
// web/fonts holds Sora under the SIL Open Font License (OFL-Sora.txt).
//
//go:embed web/assets web/fonts
var webFiles embed.FS

// Instructions for AI agents, served at /install/agent.md, and the short
// /llms.txt index that points to them.
//
//go:embed web/install-agent.md
var agentMD []byte

//go:embed web/llms.txt
var llmsTxt []byte

// officialDomain is ZeroDesk's own deployment: its devices use it by
// default. Any other CERT_DOMAIN is someone's own issuing server, and
// every device set up from it must be told so (--https=server).
const officialDomain = "zerodesk.cc"

// agentDocFor returns /install/agent.md and /llms.txt as a deployment
// serves them. Under zerodesk.cc they are the files as written. A
// self-hosted deployment names itself instead: its site (the page's
// origin, which is also its API) replaces https://zerodesk.cc, and the
// install commands get --https=server --cert-server <site>, exactly as
// its "Add a device" page builds them (web/assets/app.js).
func agentDocFor(domain, site string) (agent, llms []byte) {
	if domain == officialDomain {
		return agentMD, llmsTxt
	}
	site = strings.TrimRight(site, "/")
	doc := strings.ReplaceAll(string(agentMD), "https://"+officialDomain, site)
	doc = strings.ReplaceAll(doc, "--claim <claim> --yes", "--claim <claim> --https=server --cert-server "+site+" --yes")
	title, rest, _ := strings.Cut(doc, "\n")
	note := "This copy is served by " + site + ", a self-hosted ZeroDesk issuing server. Every device set up from it must use it: keep `--https=server --cert-server " + site + "` in the install command, as below."
	doc = title + "\n\n" + note + "\n" + rest
	l := strings.ReplaceAll(string(llmsTxt), "https://"+officialDomain, site)
	l = strings.Replace(l, "# "+officialDomain+"\n", "# "+strings.TrimPrefix(strings.TrimPrefix(site, "https://"), "http://")+"\n", 1)
	return []byte(doc), []byte(l)
}

// cloud-init vendor-data for a Raspberry Pi card: next to zerodesk.txt on the
// boot partition, it runs zerodesk-firstboot.sh on first boot. A copy of
// packaging/raspberrypi/vendor-data (a test keeps them equal).
//
//go:embed web/vendor-data
var vendorData []byte

// pageRoutes are the app paths that all serve the same page.
var pageRoutes = map[string]bool{"/": true, "/add": true, "/code": true, "/account": true, "/link": true}

const pageCSP = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// appCSP is pageCSP for the app page: it may also reach the HTTPS names
// of devices under domain (<label>.<id>.<domain>:<port>), to check which
// of a device's addresses answers before opening it. The check is an
// opaque request without credentials; nothing else is fetched there.
func appCSP(domain string) string {
	return strings.Replace(pageCSP, "connect-src 'self'", "connect-src 'self' https://*."+domain+":*", 1)
}

var assetTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
	".png":   "image/png",
}

type staticPage struct {
	html []byte
	csp  string
}

// domainMeta carries the deployment's domain to app.js, which builds the
// install command and the Raspberry Pi file from it: a deployment under
// another domain than zerodesk.cc is someone's own issuing server, and
// its devices must be told to use it (--https=server).
var domainMeta = regexp.MustCompile(`<meta name="zd-domain" content="[^"]*">`)

func loadPage(domain string) staticPage {
	tag := `<meta name="zd-domain" content="` + html.EscapeString(domain) + `">`
	return staticPage{html: domainMeta.ReplaceAllLiteral(indexHTML, []byte(tag)), csp: appCSP(domain)}
}

func securityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", pageCSP)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), publickey-credentials-get=(self), publickey-credentials-create=(self)")
}

func (p staticPage) serve(w http.ResponseWriter) {
	h := w.Header()
	securityHeaders(h)
	h.Set("Content-Security-Policy", p.csp)
	h.Set("Content-Type", "text/html; charset=utf-8")
	// no-transform stops Cloudflare from injecting its Web Analytics beacon
	// (the page loads no third-party script) and from rewriting the HTML.
	h.Set("Cache-Control", "no-cache, no-transform")
	w.WriteHeader(http.StatusOK)
	w.Write(p.html)
}

// serveWebFile serves /assets/* and /fonts/* from the embedded files.
// It reports false when the path is not one of them.
func serveWebFile(w http.ResponseWriter, urlPath string) bool {
	var name string
	switch {
	case strings.HasPrefix(urlPath, "/assets/"), strings.HasPrefix(urlPath, "/fonts/"):
		name = "web" + path.Clean(urlPath)
	default:
		return false
	}
	ctype, ok := assetTypes[path.Ext(name)]
	if !ok {
		return false
	}
	body, err := webFiles.ReadFile(name)
	if err != nil {
		return false
	}
	h := w.Header()
	securityHeaders(h)
	h.Set("Content-Type", ctype)
	// Short cache: Cloudflare may stretch it, and app.js changes with releases.
	h.Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
	return true
}

func serveText(w http.ResponseWriter, ctype string, body []byte) {
	h := w.Header()
	securityHeaders(h)
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

func stripPort(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}
