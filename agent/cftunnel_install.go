package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Installing cloudflared from Cloudflare's package repository
// (pkg.cloudflare.com): apt for Debian/Ubuntu, dnf/yum/zypper for rpm
// systems, with its signing key checked against Cloudflare's fingerprint
// before anything is written. Arch installs its own signed package. Alpine
// has no repository: the official static binary from the GitHub release,
// checked against the SHA-256 digest GitHub publishes for that asset.

const (
	cfPkgBase        = "https://pkg.cloudflare.com/"
	cfKeyFingerprint = "CC94B39C77AE7342A68B89628A682D308D4E5E73" // CloudFlare Software Packaging 2025
	cfAptKeyURL      = cfPkgBase + "cloudflare-public-v2.gpg"
	cfRPMKeyURL      = cfPkgBase + "cloudflare-ascii-pubkey.gpg"
	cfKeyring        = "/usr/share/keyrings/cloudflare-public-v2.gpg"
	cfAptList        = "cloudflared.list"
	cfReleaseAPI     = "https://api.github.com/repos/cloudflare/cloudflared/releases/latest"
	cfReleasePrefix  = "https://github.com/cloudflare/cloudflared/releases/download/"
	cfStaticPath     = "/usr/local/bin/cloudflared"
)

type cfInstallPlan struct {
	kind string // apt, dnf, yum, zypper, pacman, static, or ""
	arch string // static: amd64, arm64, arm, 386
}

var cfInstallPlanFor = detectCFInstallPlan

func detectCFInstallPlan() cfInstallPlan {
	switch k := pkgManager(); k {
	case "apt":
		if a := debArch(); a == "amd64" || a == "arm64" || a == "armhf" {
			return cfInstallPlan{kind: "apt", arch: a}
		}
	case "dnf", "yum", "zypper":
		if runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" {
			return cfInstallPlan{kind: k}
		}
	case "pacman":
		return cfInstallPlan{kind: "pacman"}
	case "apk":
		switch runtime.GOARCH {
		case "amd64", "arm64", "arm", "386":
			return cfInstallPlan{kind: "static", arch: runtime.GOARCH}
		}
	}
	return cfInstallPlan{}
}

func cfRPMRepo() string {
	return "[cloudflared-stable]\nname=cloudflared-stable\nbaseurl=" + cfPkgBase + "cloudflared/rpm\nenabled=1\ntype=rpm\ngpgcheck=1\ngpgkey=" + cfRPMKeyURL + "\n"
}

// cfStaticAsset finds the static binary for arch in GitHub's answer about the
// latest release, with its SHA-256.
func cfStaticAsset(release []byte, arch string) (dl, sum string, err error) {
	var rel struct {
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(release, &rel); err != nil {
		return "", "", fmt.Errorf("unexpected answer about the cloudflared release")
	}
	want := "cloudflared-linux-" + arch
	for _, a := range rel.Assets {
		if a.Name != want {
			continue
		}
		sum, ok := strings.CutPrefix(a.Digest, "sha256:")
		if _, herr := hex.DecodeString(sum); !ok || herr != nil || len(sum) != 64 {
			return "", "", fmt.Errorf("the cloudflared release has no SHA-256 for %s", want)
		}
		u, perr := url.Parse(a.URL)
		if perr != nil || !strings.HasPrefix(a.URL, cfReleasePrefix) || u.Scheme != "https" {
			return "", "", fmt.Errorf("unexpected download address for %s", want)
		}
		return a.URL, strings.ToLower(sum), nil
	}
	return "", "", fmt.Errorf("the cloudflared release has no %s", want)
}

// cfPrepared is what installing needs from the network, fetched and checked
// before the administrator window opens.
type cfPrepared struct {
	plan    cfInstallPlan
	keyring []byte // apt: the binary key
	armored []byte // rpm: the armored key
	binary  []byte // static: the checked binary
}

func prepareCloudflared(ctx context.Context, plan cfInstallPlan) (cfPrepared, error) {
	p := cfPrepared{plan: plan}
	var err error
	switch plan.kind {
	case "apt":
		if _, p.keyring, err = fetchVendorKey(ctx, cfAptKeyURL, cfKeyFingerprint); err != nil {
			return p, &connError{cfErrSigningKey, "Cloudflare signing key: " + err.Error()}
		}
	case "dnf", "yum", "zypper":
		if p.armored, _, err = fetchVendorKey(ctx, cfRPMKeyURL, cfKeyFingerprint); err != nil {
			return p, &connError{cfErrSigningKey, "Cloudflare signing key: " + err.Error()}
		}
	case "pacman":
	case "static":
		rel, err := opFetch(ctx, cfReleaseAPI, 1<<20)
		if err != nil {
			return p, &connError{cfErrInstall, err.Error()}
		}
		dl, sum, err := cfStaticAsset(rel, plan.arch)
		if err != nil {
			return p, &connError{cfErrSigningKey, err.Error()}
		}
		bin, err := opFetch(ctx, dl, 200<<20)
		if err != nil {
			return p, &connError{cfErrInstall, err.Error()}
		}
		if got := sha256.Sum256(bin); hex.EncodeToString(got[:]) != sum {
			return p, &connError{cfErrSigningKey, "the cloudflared download does not match its SHA-256"}
		}
		p.binary = bin
	default:
		return p, &connError{cfErrUnsupported, "installing cloudflared is not offered on this system"}
	}
	return p, nil
}

// installCloudflared writes the repository and installs the package (or the
// checked static binary). Inside an administrator window.
func installCloudflared(ctx context.Context, p cfPrepared) error {
	tmp, err := os.MkdirTemp("", "zerodesk-cf-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	inst := func(err error) error {
		if err == nil {
			return nil
		}
		return &connError{cfErrInstall, err.Error()}
	}
	switch p.plan.kind {
	case "apt":
		list := "# cloudflared (installed by ZeroDesk)\ndeb [signed-by=" + cfKeyring + "] " + cfPkgBase + "cloudflared any main\n"
		if err := sudoInstallFile(ctx, tmp, cfKeyring, p.keyring); err != nil {
			return inst(err)
		}
		if err := sudoInstallFile(ctx, tmp, "/etc/apt/sources.list.d/"+cfAptList, []byte(list)); err != nil {
			return inst(err)
		}
		return inst(aptInstallFromList(ctx, cfAptList, "cloudflared"))
	case "dnf", "yum", "zypper":
		keyFile := filepath.Join(tmp, "cloudflare.asc")
		if err := os.WriteFile(keyFile, p.armored, 0o644); err != nil {
			return err
		}
		if err := sudoRun(ctx, "rpm", "--import", keyFile); err != nil {
			return inst(err)
		}
		dest := "/etc/yum.repos.d/cloudflared.repo"
		if p.plan.kind == "zypper" {
			dest = "/etc/zypp/repos.d/cloudflared.repo"
		}
		if err := sudoInstallFile(ctx, tmp, dest, []byte(cfRPMRepo())); err != nil {
			return inst(err)
		}
		return inst(rpmInstall(ctx, p.plan.kind, "cloudflared"))
	case "pacman":
		return inst(sudoRun(ctx, "pacman", "-S", "--noconfirm", "--needed", "cloudflared"))
	case "static":
		f := filepath.Join(tmp, "cloudflared")
		if err := os.WriteFile(f, p.binary, 0o755); err != nil {
			return err
		}
		return inst(sudoRun(ctx, "install", "-D", "-m", "0755", "-o", "root", "-g", "root", f, cfStaticPath))
	}
	return &connError{cfErrUnsupported, "installing cloudflared is not offered on this system"}
}

// POST /api/connectors/cloudflare-tunnel/install {password}
func (s *server) handleCFInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	c := connectorCF()
	if cfInstalled() {
		writeJSON(w, http.StatusOK, c.status())
		return
	}
	plan := cfInstallPlanFor()
	if plan.kind == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "installing cloudflared is not offered on this system", "code": cfErrUnsupported})
		return
	}
	if writeAdminError(w, checkAdmin(r.Context(), body.Password), nil) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	prep, err := prepareCloudflared(ctx, plan)
	if err == nil {
		err = withAdmin(ctx, body.Password, func() error { return installCloudflared(ctx, prep) })
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errCode(err, "") == cfErrSigningKey {
			status = http.StatusBadGateway
		}
		writeConnError(w, status, err, cfErrInstall)
		return
	}
	if !cfInstalled() {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cloudflared was installed but is not on the PATH", "code": cfErrInstall})
		return
	}
	log.Printf("cloudflared: installed (%s)", plan.kind)
	if cfg, ok := c.load(); ok {
		if _, valid := parseCFToken(cfg.Token); valid {
			c.stop()
			c.run()
		}
	}
	writeJSON(w, http.StatusOK, c.status())
}
