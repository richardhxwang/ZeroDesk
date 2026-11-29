package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Connectors (Settings › Connectors): services this device works with on
// the user's behalf.
//   - 1Password (onepassword.go) keeps the access tokens of the devices.
//   - Tailscale (tailscale.go), router port forwarding (portmap.go) and a
//     Cloudflare Tunnel (cftunnel.go) make this device reachable from
//     another network without any ZeroDesk relay.
//
// Secrets (auth keys, tunnel tokens) live in connectors/*.json (0600), reach
// the programs through files, stdin or the environment, never their command
// line, and are never sent to a browser.

func (s *server) connectorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/connectors/1password", s.auth(s.handleOPStatus))
	mux.HandleFunc("PUT /api/connectors/1password", s.auth(s.handleOPConnect))
	mux.HandleFunc("DELETE /api/connectors/1password", s.auth(s.handleOPDisconnect))
	mux.HandleFunc("GET /api/connectors/1password/vaults", s.auth(s.handleOPVaults))
	mux.HandleFunc("PUT /api/connectors/1password/vault", s.auth(s.handleOPVault))
	mux.HandleFunc("POST /api/connectors/1password/save", s.auth(s.handleOPSave))
	mux.HandleFunc("POST /api/connectors/1password/install", s.auth(s.handleOPInstall))
	mux.HandleFunc("GET /api/connectors/1password/devices", s.auth(s.handleOPDevices))
	mux.HandleFunc("POST /api/connectors/1password/connect", s.auth(s.handleOPConnectDevice))

	mux.HandleFunc("GET /api/connectors/tailscale", s.auth(s.handleTSStatus))
	mux.HandleFunc("POST /api/connectors/tailscale/install", s.auth(s.handleTSInstall))
	mux.HandleFunc("POST /api/connectors/tailscale/login", s.auth(s.handleTSLogin))
	mux.HandleFunc("POST /api/connectors/tailscale/up", s.auth(s.handleTSUp))
	mux.HandleFunc("POST /api/connectors/tailscale/cancel", s.auth(s.handleTSCancel))
	mux.HandleFunc("POST /api/connectors/tailscale/logout", s.auth(s.handleTSLogout))
	mux.HandleFunc("POST /api/connectors/tailscale/uninstall", s.auth(s.handleTSUninstall))

	mux.HandleFunc("GET /api/connectors/portmap", s.auth(s.handlePMStatus))
	mux.HandleFunc("PUT /api/connectors/portmap", s.auth(s.handlePMSet))

	mux.HandleFunc("GET /api/connectors/cloudflare-tunnel", s.auth(s.handleCFStatus))
	mux.HandleFunc("PUT /api/connectors/cloudflare-tunnel", s.auth(s.handleCFConnect))
	mux.HandleFunc("PUT /api/connectors/cloudflare-tunnel/hostname", s.auth(s.handleCFHostname))
	mux.HandleFunc("DELETE /api/connectors/cloudflare-tunnel", s.auth(s.handleCFDisconnect))
	mux.HandleFunc("POST /api/connectors/cloudflare-tunnel/install", s.auth(s.handleCFInstall))
}

// startConnectors runs what the connectors do in the background (main.go,
// server mode only): an install-time Tailscale auth key is used, the router
// mapping is made when switched on, cloudflared runs when a token is set.
// On SIGINT/SIGTERM/SIGHUP the mapping is removed and cloudflared stopped
// before the agent exits; Shut Down and Restart in ZeroDesk's menu do the
// same (power.go).
func (s *server) startConnectors() {
	go connectorTS().consumeInstallKey(context.Background())
	connectorPM().start()
	connectorCF().start(s)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		shutdownConnectors()
		os.Exit(0)
	}()
}

// shutdownConnectors undoes what must not outlive the agent, within a few
// seconds.
func shutdownConnectors() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); connectorPM().stop(ctx) }()
	go func() { defer wg.Done(); connectorCF().stop() }()
	wg.Wait()
}

// connError is an error with a code the page turns into a sentence.
type connError struct {
	code string
	msg  string
}

func (e *connError) Error() string { return e.msg }

func errCode(err error, fallback string) string {
	var ce *connError
	if errors.As(err, &ce) {
		return ce.code
	}
	return fallback
}

// writeConnError answers an error as {error, code}; admin password errors
// become the password sheet (writeAdminError).
func writeConnError(w http.ResponseWriter, status int, err error, fallback string) {
	if errors.Is(err, errNeedPassword) || errors.Is(err, errWrongPassword) {
		writeAdminError(w, err, nil)
		return
	}
	writeJSON(w, status, map[string]string{"error": err.Error(), "code": errCode(err, fallback)})
}

// ---- the system: os-release, package manager, services ----

// osRelease reads /etc/os-release (key=value, values maybe quoted).
var osReleasePath = "/etc/os-release"

func osRelease() map[string]string {
	out := map[string]string{}
	f, err := os.Open(osReleasePath)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || k == "" || strings.HasPrefix(k, "#") {
			continue
		}
		if uq, err := strconv.Unquote(v); err == nil {
			v = uq
		} else {
			v = strings.Trim(v, `'"`)
		}
		out[k] = v
	}
	return out
}

// pkgManager is the package manager a connector installs with: "apt",
// "dnf", "yum", "zypper", "pacman", "apk", or "".
func pkgManager() string {
	switch {
	case onPath("apt-get") && onPath("dpkg"):
		return "apt"
	case onPath("dnf") && onPath("rpm"):
		return "dnf"
	case onPath("yum") && onPath("rpm"):
		return "yum"
	case onPath("zypper") && onPath("rpm"):
		return "zypper"
	case onPath("pacman"):
		return "pacman"
	case onPath("apk"):
		return "apk"
	}
	return ""
}

func debArch() string {
	out, err := exec.Command("dpkg", "--print-architecture").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// enableService starts a system service now and at boot (systemd or OpenRC),
// inside an administrator window (withAdmin).
func enableService(ctx context.Context, systemd, openrc string) error {
	switch {
	case onPath("systemctl") && dirExists("/run/systemd/system"):
		return sudoRun(ctx, "systemctl", "enable", "--now", systemd)
	case onPath("rc-service"):
		_ = sudoRun(ctx, "rc-update", "add", openrc, "default")
		return sudoRun(ctx, "rc-service", openrc, "start")
	}
	return nil
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func currentUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return os.Getenv("USER")
}

// ---- vendor signing keys ----

// pgpKeyFingerprint checks a binary OpenPGP public key (what apt's
// signed-by keyrings hold) and returns its v4 fingerprint. It must be one
// transferable public key and nothing else: a primary key packet, then only
// what belongs to it (signatures, user IDs and attributes, subkeys). A second
// primary key appended to the download would be trusted by the package
// manager as much as the vendor's own; a secret key or any other packet is
// refused too.
func pgpKeyFingerprint(bin []byte) (string, error) {
	var primary []byte
	first := true
	for rest := bin; len(rest) > 0; {
		tag, body, next, err := pgpPacket(rest)
		if err != nil {
			return "", err
		}
		switch {
		case first && tag != 6:
			return "", errors.New("the first packet is not a public key")
		case first:
			primary = body
		case tag == 6:
			return "", errors.New("more than one key in the download")
		case tag != 2 && tag != 12 && tag != 13 && tag != 14 && tag != 17:
			return "", fmt.Errorf("unexpected OpenPGP packet (tag %d) in the key", tag)
		}
		first = false
		rest = next
	}
	switch {
	case first:
		return "", errors.New("no public key in the download")
	case len(primary) == 0 || primary[0] != 4 || len(primary) > 0xffff:
		return "", errors.New("not a version 4 key")
	}
	h := sha1.New()
	h.Write([]byte{0x99, byte(len(primary) >> 8), byte(len(primary))})
	h.Write(primary)
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))), nil
}

// armorPGP writes bin as an ASCII-armored public key block (RFC 4880 §6),
// so what rpm imports is exactly what was checked.
func armorPGP(bin []byte) []byte {
	var b strings.Builder
	b.WriteString("-----BEGIN PGP PUBLIC KEY BLOCK-----\n\n")
	enc := base64.StdEncoding.EncodeToString(bin)
	for len(enc) > 64 {
		b.WriteString(enc[:64] + "\n")
		enc = enc[64:]
	}
	b.WriteString(enc + "\n")
	crc := uint32(0xB704CE)
	for _, c := range bin {
		crc ^= uint32(c) << 16
		for i := 0; i < 8; i++ {
			crc <<= 1
			if crc&0x1000000 != 0 {
				crc ^= 0x1864CFB
			}
		}
	}
	crc &= 0xFFFFFF
	b.WriteString("=" + base64.StdEncoding.EncodeToString([]byte{byte(crc >> 16), byte(crc >> 8), byte(crc)}) + "\n")
	b.WriteString("-----END PGP PUBLIC KEY BLOCK-----\n")
	return []byte(b.String())
}

// pgpPacket splits off the first OpenPGP packet (RFC 4880 §4.2).
func pgpPacket(b []byte) (tag byte, body, rest []byte, err error) {
	short := errors.New("truncated OpenPGP packet")
	if len(b) < 2 || b[0]&0x80 == 0 {
		return 0, nil, nil, errors.New("not an OpenPGP packet")
	}
	var l, n int
	if b[0]&0x40 != 0 { // new format
		tag = b[0] & 0x3f
		switch o := int(b[1]); {
		case o < 192:
			l, n = o, 1
		case o < 224:
			if len(b) < 3 {
				return 0, nil, nil, short
			}
			l, n = (o-192)<<8+int(b[2])+192, 2
		case o == 255:
			if len(b) < 6 {
				return 0, nil, nil, short
			}
			l, n = int(b[2])<<24|int(b[3])<<16|int(b[4])<<8|int(b[5]), 5
		default:
			return 0, nil, nil, errors.New("partial-length OpenPGP packet")
		}
	} else { // old format
		tag = (b[0] >> 2) & 0x0f
		switch b[0] & 3 {
		case 0:
			l, n = int(b[1]), 1
		case 1:
			if len(b) < 3 {
				return 0, nil, nil, short
			}
			l, n = int(b[1])<<8|int(b[2]), 2
		case 2:
			if len(b) < 5 {
				return 0, nil, nil, short
			}
			l, n = int(b[1])<<24|int(b[2])<<16|int(b[3])<<8|int(b[4]), 4
		default:
			return 0, nil, nil, errors.New("indeterminate-length OpenPGP packet")
		}
	}
	if l < 0 || len(b) < 1+n+l {
		return 0, nil, nil, short
	}
	return tag, b[1+n : 1+n+l], b[1+n+l:], nil
}

// fetchVendorKey downloads a signing key over HTTPS and checks it against
// the vendor's fingerprint before anything is written. It returns the key
// armored and in binary form. An armored download is armored again from
// the checked packets, never passed on as it came: rpm --import would also
// take a second armored block appended to it, which nothing here checked.
func fetchVendorKey(ctx context.Context, url, fingerprint string) (raw, bin []byte, err error) {
	raw, err = opFetch(ctx, url, 64<<10)
	if err != nil {
		return nil, nil, err
	}
	bin = raw
	if bytes.Contains(raw, []byte("-----BEGIN PGP PUBLIC KEY BLOCK-----")) {
		if bin, err = dearmorPGP(raw); err != nil {
			return nil, nil, err
		}
	}
	fp, err := pgpKeyFingerprint(bin)
	if err != nil {
		return nil, nil, err
	}
	if fp != fingerprint {
		return nil, nil, fmt.Errorf("the signing key at %s has an unexpected fingerprint (%s)", url, fp)
	}
	if !bytes.Equal(raw, bin) {
		raw = armorPGP(bin)
	}
	return raw, bin, nil
}

// aptRefreshOne runs apt-get update for one sources list only, so other
// sources stay as they are, then installs pkg.
func aptInstallFromList(ctx context.Context, list, pkg string) error {
	if err := sudoRun(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "update",
		"-o", "Dir::Etc::sourcelist=sources.list.d/"+list, "-o", "Dir::Etc::sourceparts=-", "-o", "APT::Get::List-Cleanup=0"); err != nil {
		return err
	}
	return sudoRun(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", "-o", "DPkg::Lock::Timeout=120", pkg)
}

// rpmInstall installs pkg with dnf, yum or zypper.
func rpmInstall(ctx context.Context, kind, pkg string) error {
	if kind == "zypper" {
		return sudoRun(ctx, "zypper", "--non-interactive", "install", pkg)
	}
	return sudoRun(ctx, kind, "install", "-y", pkg)
}

// removePackage uninstalls pkg with the system's package manager.
func removePackage(ctx context.Context, kind, pkg string) error {
	switch kind {
	case "apt":
		return sudoRun(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "remove", "-y", "-o", "DPkg::Lock::Timeout=120", pkg)
	case "dnf", "yum":
		return sudoRun(ctx, kind, "remove", "-y", pkg)
	case "zypper":
		return sudoRun(ctx, "zypper", "--non-interactive", "remove", pkg)
	case "pacman":
		return sudoRun(ctx, "pacman", "-R", "--noconfirm", pkg)
	case "apk":
		return sudoRun(ctx, "apk", "del", pkg)
	}
	return errors.New("not offered on this system")
}

// ---- small helpers ----

// listenPort is the port of -addr (8686 by default).
func listenPort() int {
	if _, p, err := net.SplitHostPort(mainListenAddr()); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return 8686
}

// redact replaces every secret in s with "…".
func redact(s string, secrets ...string) string {
	for _, sec := range secrets {
		if len(sec) >= 8 {
			s = strings.ReplaceAll(s, sec, "…")
		}
	}
	return s
}
