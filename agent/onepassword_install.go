package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Installing the 1Password CLI from 1Password's own package repositories,
// as their Linux instructions do (www.1password.dev/cli/get-started):
// Debian, Ubuntu and Raspberry Pi OS through the apt repository (amd64,
// arm64, armhf), Fedora/RHEL (dnf, yum) and openSUSE (zypper) through the
// rpm repository (x86_64, aarch64). Elsewhere the page links to the
// download page instead.
//
// The signing key is fetched over HTTPS from downloads.1password.com and
// must have 1Password's published fingerprint before anything is written;
// the package manager then checks the repository and package signatures
// with it. No script is downloaded or run.

const (
	opKeyURL         = "https://downloads.1password.com/linux/keys/1password.asc"
	opKeyFingerprint = "3FEF9748469ADBE15DA7CA80AC2D62742012EA22"
	opDebsigPolURL   = "https://downloads.1password.com/linux/debian/debsig/1password.pol"
	opDebsigID       = "AC2D62742012EA22"
	opRepoBase       = "https://downloads.1password.com/linux"
)

type opInstallPlan struct {
	kind string // "apt", "dnf", "yum", "zypper", or "" (not offered here)
	arch string // the repository's name for this machine
}

// Replaced in tests.
var (
	opInstallPlanFor = detectOPInstallPlan
	opFetch          = fetchHTTPS
)

func detectOPInstallPlan() opInstallPlan {
	if onPath("apt-get") && onPath("dpkg") {
		out, err := exec.Command("dpkg", "--print-architecture").Output()
		arch := strings.TrimSpace(string(out))
		if err == nil && (arch == "amd64" || arch == "arm64" || arch == "armhf") {
			return opInstallPlan{kind: "apt", arch: arch}
		}
		return opInstallPlan{}
	}
	basearch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	if basearch == "" || !onPath("rpm") {
		return opInstallPlan{}
	}
	for _, m := range []string{"dnf", "yum", "zypper"} {
		if onPath(m) {
			return opInstallPlan{kind: m, arch: basearch}
		}
	}
	return opInstallPlan{}
}

func fetchHTTPS(ctx context.Context, url string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s: unexpectedly large", url)
	}
	return b, nil
}

// dearmorPGP returns the binary packets of an ASCII-armored OpenPGP block
// (what `gpg --dearmor` writes).
func dearmorPGP(armored []byte) ([]byte, error) {
	s := strings.ReplaceAll(string(armored), "\r\n", "\n")
	begin := strings.Index(s, "-----BEGIN PGP PUBLIC KEY BLOCK-----")
	end := strings.Index(s, "-----END PGP PUBLIC KEY BLOCK-----")
	if begin < 0 || end < begin {
		return nil, errors.New("not an OpenPGP public key")
	}
	body := s[begin:end]
	// headers end at the first empty line
	if i := strings.Index(body, "\n\n"); i >= 0 {
		body = body[i+2:]
	} else {
		return nil, errors.New("malformed OpenPGP armor")
	}
	var b64 strings.Builder
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "=") { // "=XXXX" is the CRC line
			continue
		}
		b64.WriteString(line)
	}
	return base64.StdEncoding.DecodeString(b64.String())
}

// pgpPrimaryFingerprint is the v4 fingerprint of the first public-key
// packet: SHA-1 over 0x99, the two-byte length and the packet body (RFC 4880
// §12.2).
func pgpPrimaryFingerprint(bin []byte) (string, error) {
	if len(bin) < 2 || bin[0]&0x80 == 0 {
		return "", errors.New("not an OpenPGP packet")
	}
	var tag byte
	var body []byte
	if bin[0]&0x40 != 0 { // new format
		tag = bin[0] & 0x3f
		if len(bin) < 2 {
			return "", errors.New("short packet")
		}
		l, n := 0, 0
		switch o := int(bin[1]); {
		case o < 192:
			l, n = o, 1
		case o < 224:
			if len(bin) < 3 {
				return "", errors.New("short packet")
			}
			l, n = (o-192)<<8+int(bin[2])+192, 2
		case o == 255:
			if len(bin) < 6 {
				return "", errors.New("short packet")
			}
			l, n = int(bin[2])<<24|int(bin[3])<<16|int(bin[4])<<8|int(bin[5]), 5
		default:
			return "", errors.New("partial-length key packet")
		}
		if len(bin) < 1+n+l {
			return "", errors.New("short packet")
		}
		body = bin[1+n : 1+n+l]
	} else { // old format
		tag = (bin[0] >> 2) & 0x0f
		var l, n int
		switch bin[0] & 3 {
		case 0:
			l, n = int(bin[1]), 1
		case 1:
			if len(bin) < 3 {
				return "", errors.New("short packet")
			}
			l, n = int(bin[1])<<8|int(bin[2]), 2
		case 2:
			if len(bin) < 5 {
				return "", errors.New("short packet")
			}
			l, n = int(bin[1])<<24|int(bin[2])<<16|int(bin[3])<<8|int(bin[4]), 4
		default:
			return "", errors.New("indeterminate-length key packet")
		}
		if len(bin) < 1+n+l {
			return "", errors.New("short packet")
		}
		body = bin[1+n : 1+n+l]
	}
	if tag != 6 {
		return "", errors.New("the first packet is not a public key")
	}
	if len(body) == 0 || body[0] != 4 || len(body) > 0xffff {
		return "", errors.New("not a version 4 key")
	}
	h := sha1.New()
	h.Write([]byte{0x99, byte(len(body) >> 8), byte(len(body))})
	h.Write(body)
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))), nil
}

// fetchOPKey downloads 1Password's signing key and checks its fingerprint.
func fetchOPKey(ctx context.Context) (armored, bin []byte, err error) {
	armored, err = opFetch(ctx, opKeyURL, 64<<10)
	if err != nil {
		return nil, nil, err
	}
	bin, err = dearmorPGP(armored)
	if err != nil {
		return nil, nil, err
	}
	fp, err := pgpPrimaryFingerprint(bin)
	if err != nil {
		return nil, nil, err
	}
	if fp != opKeyFingerprint {
		return nil, nil, fmt.Errorf("the 1Password signing key has an unexpected fingerprint (%s)", fp)
	}
	return armored, bin, nil
}

// sudoInstallFile puts data at dest (root-owned, 0644) with `sudo -n install`.
func sudoInstallFile(ctx context.Context, tmpDir, dest string, data []byte) error {
	f, err := os.CreateTemp(tmpDir, "f-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return sudoRun(ctx, "install", "-D", "-m", "0644", "-o", "root", "-g", "root", f.Name(), dest)
}

func sudoRun(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "sudo", append([]string{"-n"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		line := lastLine(string(out))
		if line == "" {
			line = err.Error()
		}
		return fmt.Errorf("%s: %s", args[len(args)-1], line)
	}
	return nil
}

func opRPMRepo(kind string) (path, content string) {
	// the same repository as 1Password's dnf instructions; zypper reads the
	// same format from its own directory
	content = "[1password]\nname=1Password Stable Channel\nbaseurl=" + opRepoBase + "/rpm/stable/$basearch\nenabled=1\ngpgcheck=1\nrepo_gpgcheck=1\ngpgkey=\"" + opKeyURL + "\"\n"
	if kind == "zypper" {
		return "/etc/zypp/repos.d/1password.repo", content + "type=rpm-md\nautorefresh=1\n"
	}
	return "/etc/yum.repos.d/1password.repo", content
}

func installOP(ctx context.Context, plan opInstallPlan, armored, bin, pol []byte) error {
	tmp, err := os.MkdirTemp("", "zerodesk-op-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	switch plan.kind {
	case "apt":
		list := "deb [arch=" + plan.arch + " signed-by=/usr/share/keyrings/1password-archive-keyring.gpg] " + opRepoBase + "/debian/" + plan.arch + " stable main\n"
		steps := []struct {
			dest string
			data []byte
		}{
			{"/usr/share/keyrings/1password-archive-keyring.gpg", bin},
			{"/etc/apt/sources.list.d/1password.list", []byte(list)},
			{"/etc/debsig/policies/" + opDebsigID + "/1password.pol", pol},
			{"/usr/share/debsig/keyrings/" + opDebsigID + "/debsig.gpg", bin},
		}
		for _, st := range steps {
			if err := sudoInstallFile(ctx, tmp, st.dest, st.data); err != nil {
				return err
			}
		}
		// only 1Password's list is refreshed: other sources stay as they are
		if err := sudoRun(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "update",
			"-o", "Dir::Etc::sourcelist=sources.list.d/1password.list", "-o", "Dir::Etc::sourceparts=-", "-o", "APT::Get::List-Cleanup=0"); err != nil {
			return err
		}
		return sudoRun(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", "-o", "DPkg::Lock::Timeout=120", "1password-cli")
	case "dnf", "yum", "zypper":
		keyFile := filepath.Join(tmp, "1password.asc")
		if err := os.WriteFile(keyFile, armored, 0o644); err != nil {
			return err
		}
		if err := sudoRun(ctx, "rpm", "--import", keyFile); err != nil {
			return err
		}
		path, content := opRPMRepo(plan.kind)
		if err := sudoInstallFile(ctx, tmp, path, []byte(content)); err != nil {
			return err
		}
		if plan.kind == "zypper" {
			return sudoRun(ctx, "zypper", "--non-interactive", "install", "1password-cli")
		}
		return sudoRun(ctx, plan.kind, "install", "-y", "1password-cli")
	}
	return errors.New("not offered on this system")
}

// POST /api/connectors/1password/install {password}
func (s *server) handleOPInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	o := connector1P()
	if opInstalled() {
		writeJSON(w, http.StatusOK, o.status())
		return
	}
	plan := opInstallPlanFor()
	if plan.kind == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "install the 1Password CLI from " + opDownloadPage, "code": "op_unsupported", "download": opDownloadPage})
		return
	}
	// the password first (without leaving sudo's credential cached), then
	// the downloads, then the short administrator window
	if writeAdminError(w, checkAdmin(r.Context(), body.Password), nil) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	armored, bin, err := fetchOPKey(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "1Password signing key: " + err.Error(), "code": "op_key"})
		return
	}
	var pol []byte
	if plan.kind == "apt" {
		if pol, err = opFetch(ctx, opDebsigPolURL, 16<<10); err != nil || !bytes.Contains(pol, []byte(`id="`+opDebsigID+`"`)) {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "1Password package policy could not be read", "code": "op_key"})
			return
		}
	}
	err = withAdmin(ctx, body.Password, func() error { return installOP(ctx, plan, armored, bin, pol) })
	if writeAdminError(w, err, map[string]any{"code": "op_install"}) {
		return
	}
	if !opInstalled() {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the 1Password CLI was installed but op is not on the PATH", "code": "op_install"})
		return
	}
	writeJSON(w, http.StatusOK, o.status())
}
