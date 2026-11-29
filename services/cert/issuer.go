package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	stdlog "log"
	"os"
	"path/filepath"
	"time"

	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/challenge/dns01"
	"github.com/go-acme/lego/v4/lego"
	legolog "github.com/go-acme/lego/v4/log"
	"github.com/go-acme/lego/v4/providers/dns/cloudflare"
	"github.com/go-acme/lego/v4/registration"
)

// Issuer turns a checked CSR into a certificate chain (PEM, leaf first).
type Issuer interface {
	Issue(csr *x509.CertificateRequest) (chainPEM []byte, err error)
}

// Let's Encrypt directories, accepted by name in CERT_ACME_DIRECTORY.
const (
	letsEncryptProduction = "https://acme-v02.api.letsencrypt.org/directory"
	letsEncryptStaging    = "https://acme-staging-v02.api.letsencrypt.org/directory"
)

func resolveDirectory(s string) string {
	switch s {
	case "", "staging", "letsencrypt-staging":
		return letsEncryptStaging
	case "production", "letsencrypt":
		return letsEncryptProduction
	}
	return s
}

// acmeUser is the ACME account; it holds no personal data unless an
// email is configured.
type acmeUser struct {
	email string
	reg   *registration.Resource
	key   crypto.PrivateKey
}

func (u *acmeUser) GetEmail() string                        { return u.email }
func (u *acmeUser) GetRegistration() *registration.Resource { return u.reg }
func (u *acmeUser) GetPrivateKey() crypto.PrivateKey        { return u.key }

type accountFile struct {
	Directory    string                 `json:"directory"`
	KeyPEM       string                 `json:"key_pem"`
	Registration *registration.Resource `json:"registration"`
}

// legoIssuer runs ACME DNS-01 through lego's Cloudflare provider.
type legoIssuer struct {
	client *lego.Client
}

type issuerConfig struct {
	Directory          string
	Email              string
	DataDir            string
	CFToken            string
	DNSTTL             int
	Resolvers          []string
	PropagationTimeout time.Duration
}

func newLegoIssuer(cfg issuerConfig) (*legoIssuer, error) {
	// lego logs progress with the certificate names; send it through the
	// standard logger with a prefix. It never logs keys or CSRs.
	legolog.Logger = stdlog.New(os.Stderr, "lego: ", 0)

	user, path, err := loadAccount(cfg)
	if err != nil {
		return nil, err
	}

	lc := lego.NewConfig(user)
	lc.CADirURL = cfg.Directory
	lc.UserAgent = "zerodesk-cert"
	lc.Certificate.Timeout = 30 * time.Second
	client, err := lego.NewClient(lc)
	if err != nil {
		return nil, fmt.Errorf("acme client: %w", err)
	}

	pc := cloudflare.NewDefaultConfig()
	pc.AuthToken = cfg.CFToken
	pc.ZoneToken = cfg.CFToken
	pc.TTL = max(cfg.DNSTTL, 120)
	pc.PropagationTimeout = cfg.PropagationTimeout
	pc.PollingInterval = 2 * time.Second
	provider, err := cloudflare.NewDNSProviderConfig(pc)
	if err != nil {
		return nil, fmt.Errorf("cloudflare dns-01 provider: %w", err)
	}
	opts := []dns01.ChallengeOption{}
	if len(cfg.Resolvers) > 0 {
		opts = append(opts, dns01.AddRecursiveNameservers(cfg.Resolvers))
	}
	if err := client.Challenge.SetDNS01Provider(provider, opts...); err != nil {
		return nil, err
	}

	if user.reg == nil {
		// Registering accepts the CA's subscriber agreement for this account.
		reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
		if err != nil {
			return nil, fmt.Errorf("acme registration: %w", err)
		}
		user.reg = reg
		if err := saveAccount(path, cfg.Directory, user); err != nil {
			return nil, err
		}
	}
	return &legoIssuer{client: client}, nil
}

// loadAccount reads the account for this directory, or makes a new key.
// Accounts are kept per directory so staging and production never mix.
func loadAccount(cfg issuerConfig) (*acmeUser, string, error) {
	sum := sha256.Sum256([]byte(cfg.Directory))
	dir := filepath.Join(cfg.DataDir, "acme")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, "account-"+hex.EncodeToString(sum[:6])+".json")

	user := &acmeUser{email: cfg.Email}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var f accountFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, "", fmt.Errorf("reading %s: %w", path, err)
		}
		block, _ := pem.Decode([]byte(f.KeyPEM))
		if block == nil {
			return nil, "", fmt.Errorf("reading %s: no key", path)
		}
		key, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return nil, "", fmt.Errorf("reading %s: %w", path, err)
		}
		user.key, user.reg = key, f.Registration
	case errors.Is(err, os.ErrNotExist):
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, "", err
		}
		user.key = key
		if err := saveAccount(path, cfg.Directory, user); err != nil {
			return nil, "", err
		}
	default:
		return nil, "", err
	}
	return user, path, nil
}

func saveAccount(path, directory string, u *acmeUser) error {
	der, err := x509.MarshalECPrivateKey(u.key.(*ecdsa.PrivateKey))
	if err != nil {
		return err
	}
	f := accountFile{
		Directory:    directory,
		KeyPEM:       string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})),
		Registration: u.reg,
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o600)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (l *legoIssuer) Issue(csr *x509.CertificateRequest) ([]byte, error) {
	res, err := l.client.Certificate.ObtainForCSR(certificate.ObtainForCSRRequest{
		CSR:    csr,
		Bundle: true,
	})
	if err != nil {
		return nil, err
	}
	return res.Certificate, nil
}
