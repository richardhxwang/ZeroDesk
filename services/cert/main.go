// Command zerodesk-cert issues HTTPS certificates for ZeroDesk device
// names (*.<id>.<domain> and <id>.<domain>) and keeps their DNS records.
//
// Devices send a CSR; the service runs ACME DNS-01 against the CA with
// that CSR and never sees a private key. See README.md.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Config holds every setting. Each comes from an environment variable
// (or the same KEY=VALUE line in the -config file; the environment wins).
type Config struct {
	Domain        string        // CERT_DOMAIN: names are issued under this domain (required)
	CFToken       string        // CF_DNS_API_TOKEN: Cloudflare token, Zone:DNS:Edit (+ Zone:Read) on the zone
	CFZoneID      string        // CF_ZONE_ID: optional; looked up from the domain when empty
	ACMEDirectory string        // CERT_ACME_DIRECTORY: URL, or "staging" (default) / "production" for Let's Encrypt
	ACMEEmail     string        // CERT_ACME_EMAIL: optional account contact; empty by default
	Listen        string        // CERT_LISTEN: default 127.0.0.1:8740
	DataDir       string        // CERT_DATA_DIR: default /var/lib/zerodesk-cert
	IPHeader      string        // CERT_CLIENT_IP_HEADER: default CF-Connecting-IP; "none" uses the TCP peer
	DNSTTL        int           // CERT_DNS_TTL: seconds, default 120
	Resolvers     []string      // CERT_DNS_RESOLVERS: for the DNS-01 propagation check, default 1.1.1.1:53,8.8.8.8:53
	IssueTimeout  time.Duration // CERT_ISSUE_TIMEOUT: default 90s (Cloudflare's proxy gives up at 100 s)
	InstallURL    string        // CERT_INSTALL_URL: where GET /install redirects; "none" disables it
	RPID          string        // CERT_RP_ID: WebAuthn relying party id, default CERT_DOMAIN
	RPOrigins     []string      // CERT_RP_ORIGINS: allowed page origins for passkeys, default https://CERT_DOMAIN
}

func loadConfig(path string) (Config, error) {
	vals := map[string]string{}
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return Config{}, err
		}
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				f.Close()
				return Config{}, fmt.Errorf("%s:%d: expected KEY=VALUE", path, n)
			}
			vals[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
		f.Close()
		if err := sc.Err(); err != nil {
			return Config{}, err
		}
	}
	get := func(k, def string) string {
		if v, ok := os.LookupEnv(k); ok {
			return strings.TrimSpace(v)
		}
		if v, ok := vals[k]; ok {
			return v
		}
		return def
	}

	c := Config{
		Domain:        strings.TrimSuffix(strings.ToLower(get("CERT_DOMAIN", "")), "."),
		CFToken:       get("CF_DNS_API_TOKEN", ""),
		CFZoneID:      get("CF_ZONE_ID", ""),
		ACMEDirectory: resolveDirectory(get("CERT_ACME_DIRECTORY", "staging")),
		ACMEEmail:     get("CERT_ACME_EMAIL", ""),
		Listen:        get("CERT_LISTEN", "127.0.0.1:8740"),
		DataDir:       get("CERT_DATA_DIR", "/var/lib/zerodesk-cert"),
		IPHeader:      get("CERT_CLIENT_IP_HEADER", "CF-Connecting-IP"),
		InstallURL:    get("CERT_INSTALL_URL", "https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh"),
	}
	if strings.EqualFold(c.InstallURL, "none") {
		c.InstallURL = ""
	}
	if strings.EqualFold(c.IPHeader, "none") {
		c.IPHeader = ""
	}
	var err error
	if c.DNSTTL, err = strconv.Atoi(get("CERT_DNS_TTL", "120")); err != nil || c.DNSTTL < 60 {
		return Config{}, errors.New("CERT_DNS_TTL must be a number of seconds, at least 60")
	}
	if c.IssueTimeout, err = time.ParseDuration(get("CERT_ISSUE_TIMEOUT", "90s")); err != nil || c.IssueTimeout < 10*time.Second {
		return Config{}, errors.New("CERT_ISSUE_TIMEOUT must be a duration of at least 10s")
	}
	for _, r := range strings.Split(get("CERT_DNS_RESOLVERS", "1.1.1.1:53,8.8.8.8:53"), ",") {
		if r = strings.TrimSpace(r); r != "" {
			c.Resolvers = append(c.Resolvers, r)
		}
	}
	if c.Domain == "" || !strings.Contains(c.Domain, ".") {
		return Config{}, errors.New("CERT_DOMAIN must be set to a domain such as zerodesk.cc")
	}
	c.RPID = get("CERT_RP_ID", c.Domain)
	for _, o := range strings.Split(get("CERT_RP_ORIGINS", "https://"+c.Domain), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.RPOrigins = append(c.RPOrigins, o)
		}
	}
	return c, nil
}

// siteOf is the page's origin (the first of CERT_RP_ORIGINS: passkeys
// work on the page) and the other origins it may be opened at, which
// redirect to it (Server.Aliases).
func siteOf(c Config) (site string, aliases []string) {
	return firstOr(c.RPOrigins, ""), c.RPOrigins
}

func firstOr(list []string, def string) string {
	if len(list) == 0 {
		return def
	}
	return list[0]
}

func main() {
	configPath := flag.String("config", "", "optional KEY=VALUE config file (environment variables override it)")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(*configPath, log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(configPath string, log *slog.Logger) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	store, err := openStore(filepath.Join(cfg.DataDir, "devices.db"))
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer store.Close()

	srv := &Server{
		Namer:        Namer{Domain: cfg.Domain},
		Store:        store,
		IPHeader:     cfg.IPHeader,
		IssueTimeout: cfg.IssueTimeout,
		InstallURL:   cfg.InstallURL,
		IssuerID:     cfg.ACMEDirectory,
		Log:          log,
	}
	srv.Site, srv.Aliases = siteOf(cfg)
	srv.init()
	if srv.WebAuthn, err = newWebAuthn(cfg.RPID, cfg.RPOrigins); err != nil {
		return fmt.Errorf("passkeys: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.CFToken == "" {
		log.Warn("CF_DNS_API_TOKEN is not set: registration works, DNS and certificates answer 503")
	} else {
		dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		dnsProvider, err := newCloudflareDNS(dctx, cfg.CFToken, cfg.CFZoneID, cfg.Domain, cfg.DNSTTL)
		cancel()
		if err != nil {
			return err
		}
		issuer, err := newLegoIssuer(issuerConfig{
			Directory:          cfg.ACMEDirectory,
			Email:              cfg.ACMEEmail,
			DataDir:            cfg.DataDir,
			CFToken:            cfg.CFToken,
			DNSTTL:             cfg.DNSTTL,
			Resolvers:          cfg.Resolvers,
			PropagationTimeout: cfg.IssueTimeout - 20*time.Second,
		})
		if err != nil {
			return err
		}
		srv.DNS, srv.Issuer = dnsProvider, issuer
	}

	if host, _, err := net.SplitHostPort(cfg.Listen); err == nil && cfg.IPHeader != "" {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			log.Warn("listening on a non-loopback address while trusting a client IP header; anyone who can reach the port can forge it", "header", cfg.IPHeader)
		}
	}

	hs := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      cfg.IssueTimeout + 30*time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if n, err := srv.Cleanup(ctx); err != nil && ctx.Err() == nil {
				log.Warn("cleanup", "err", err)
			} else if n > 0 {
				log.Info("cleanup: removed idle devices", "count", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()

	log.Info("listening", "addr", cfg.Listen, "domain", cfg.Domain, "acme", cfg.ACMEDirectory)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
