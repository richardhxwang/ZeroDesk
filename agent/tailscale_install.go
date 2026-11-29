package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Installing Tailscale from Tailscale's own package repository
// (pkgs.tailscale.com), as its Linux instructions do: apt for Debian,
// Ubuntu and Raspberry Pi OS; dnf, yum and zypper for Fedora, RHEL and
// openSUSE. Arch (pacman) and Alpine (apk) install the distribution's own
// signed package, as Tailscale's install script does there.
//
// The repository's signing key is fetched over HTTPS and must have
// Tailscale's published fingerprint before anything is written; the package
// manager then checks the repository and package signatures with it.

const (
	tsPkgBase        = "https://pkgs.tailscale.com/stable/"
	tsKeyFingerprint = "2596A99EAAB33821893C0A79458CA832957F5868"
	tsKeyring        = "/usr/share/keyrings/tailscale-archive-keyring.gpg"
	tsAptList        = "tailscale.list"
)

type tsInstallPlan struct {
	kind     string // apt, dnf, yum, zypper, pacman, apk, or "" (not offered)
	distro   string // apt: debian, ubuntu, raspbian
	codename string // apt: bookworm, noble, …
	rpmPath  string // rpm: fedora, rhel/9, opensuse/tumbleweed, …
}

var tsInstallPlanFor = detectTSInstallPlan

var (
	codenameRe = regexp.MustCompile(`^[a-z0-9]+$`)
	rpmPathRe  = regexp.MustCompile(`^[a-z\-]+(/[0-9a-z.]+)*$`)
)

func detectTSInstallPlan() tsInstallPlan {
	kind := pkgManager()
	osr := osRelease()
	id, like := osr["ID"], " "+osr["ID_LIKE"]+" "
	major, _, _ := strings.Cut(osr["VERSION_ID"], ".")
	switch kind {
	case "apt":
		p := tsInstallPlan{kind: "apt", distro: id, codename: osr["VERSION_CODENAME"]}
		switch {
		case id == "debian" || id == "ubuntu" || id == "raspbian":
		case strings.Contains(like, " ubuntu ") && osr["UBUNTU_CODENAME"] != "":
			p.distro, p.codename = "ubuntu", osr["UBUNTU_CODENAME"]
		case strings.Contains(like, " debian ") && osr["DEBIAN_CODENAME"] != "":
			p.distro, p.codename = "debian", osr["DEBIAN_CODENAME"]
		default:
			return tsInstallPlan{}
		}
		if !codenameRe.MatchString(p.codename) {
			return tsInstallPlan{}
		}
		return p
	case "dnf", "yum", "zypper":
		path := ""
		switch {
		case id == "fedora":
			path = "fedora"
		case id == "centos":
			path = "centos/" + major
		case id == "rhel" || id == "rocky" || id == "almalinux" || id == "ol":
			path = "rhel/" + major
		case id == "amzn":
			path = "amazon-linux/" + major
		case id == "opensuse-tumbleweed":
			path = "opensuse/tumbleweed"
		case id == "opensuse-leap":
			path = "opensuse/leap/" + osr["VERSION_ID"]
		}
		if path == "" || !rpmPathRe.MatchString(path) {
			return tsInstallPlan{}
		}
		return tsInstallPlan{kind: kind, rpmPath: path}
	case "pacman", "apk":
		return tsInstallPlan{kind: kind}
	}
	return tsInstallPlan{}
}

// tsRPMRepo checks Tailscale's .repo file for this system: only
// pkgs.tailscale.com, with package and repository signatures checked.
func tsRPMRepo(content []byte) (gpgkey string, err error) {
	sc := bufio.NewScanner(strings.NewReader(string(content)))
	seen := map[string]string{}
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok {
			seen[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	for _, k := range []string{"baseurl", "gpgkey"} {
		u, perr := url.Parse(seen[k])
		if perr != nil || u.Scheme != "https" || u.Host != "pkgs.tailscale.com" {
			return "", fmt.Errorf("the Tailscale repository file has an unexpected %s", k)
		}
	}
	if seen["gpgcheck"] != "1" || seen["repo_gpgcheck"] != "1" {
		return "", errors.New("the Tailscale repository file does not check signatures")
	}
	return seen["gpgkey"], nil
}

// tsPrepared is what installing needs from the network, fetched and checked
// before the administrator window opens.
type tsPrepared struct {
	plan    tsInstallPlan
	keyring []byte // apt: the binary key
	armored []byte // rpm: the key as downloaded
	repo    []byte // rpm: Tailscale's .repo file
}

func prepareTailscale(ctx context.Context, plan tsInstallPlan) (tsPrepared, error) {
	p := tsPrepared{plan: plan}
	switch plan.kind {
	case "apt":
		base := tsPkgBase + plan.distro + "/" + plan.codename
		if _, err := opFetch(ctx, base+".tailscale-keyring.list", 4096); err != nil {
			return p, &connError{tsErrUnsupported, "Tailscale has no packages for " + plan.distro + " " + plan.codename}
		}
		_, bin, err := fetchVendorKey(ctx, base+".noarmor.gpg", tsKeyFingerprint)
		if err != nil {
			return p, &connError{tsErrSigningKey, "Tailscale signing key: " + err.Error()}
		}
		p.keyring = bin
	case "dnf", "yum", "zypper":
		repo, err := opFetch(ctx, tsPkgBase+plan.rpmPath+"/tailscale.repo", 8192)
		if err != nil {
			return p, &connError{tsErrUnsupported, "Tailscale has no packages for " + plan.rpmPath}
		}
		gpgkey, err := tsRPMRepo(repo)
		if err != nil {
			return p, &connError{tsErrSigningKey, err.Error()}
		}
		armored, _, err := fetchVendorKey(ctx, gpgkey, tsKeyFingerprint)
		if err != nil {
			return p, &connError{tsErrSigningKey, "Tailscale signing key: " + err.Error()}
		}
		p.repo, p.armored = repo, armored
	case "pacman", "apk":
	default:
		return p, &connError{tsErrUnsupported, "installing Tailscale is not offered on this system"}
	}
	return p, nil
}

// installTailscale installs, starts tailscaled and makes this user its
// operator. Inside an administrator window.
func installTailscale(ctx context.Context, p tsPrepared) error {
	tmp, err := os.MkdirTemp("", "zerodesk-ts-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	inst := func(err error) error {
		if err == nil {
			return nil
		}
		return &connError{tsErrInstall, err.Error()}
	}
	switch p.plan.kind {
	case "apt":
		list := "# Tailscale packages (installed by ZeroDesk)\ndeb [signed-by=" + tsKeyring + "] " + tsPkgBase + p.plan.distro + " " + p.plan.codename + " main\n"
		if err := sudoInstallFile(ctx, tmp, tsKeyring, p.keyring); err != nil {
			return inst(err)
		}
		if err := sudoInstallFile(ctx, tmp, "/etc/apt/sources.list.d/"+tsAptList, []byte(list)); err != nil {
			return inst(err)
		}
		if err := aptInstallFromList(ctx, tsAptList, "tailscale"); err != nil {
			return inst(err)
		}
	case "dnf", "yum", "zypper":
		keyFile := filepath.Join(tmp, "tailscale.asc")
		if err := os.WriteFile(keyFile, p.armored, 0o644); err != nil {
			return err
		}
		if err := sudoRun(ctx, "rpm", "--import", keyFile); err != nil {
			return inst(err)
		}
		dest := "/etc/yum.repos.d/tailscale.repo"
		if p.plan.kind == "zypper" {
			dest = "/etc/zypp/repos.d/tailscale.repo"
		}
		if err := sudoInstallFile(ctx, tmp, dest, p.repo); err != nil {
			return inst(err)
		}
		if err := rpmInstall(ctx, p.plan.kind, "tailscale"); err != nil {
			return inst(err)
		}
	case "pacman":
		if err := sudoRun(ctx, "pacman", "-S", "--noconfirm", "--needed", "tailscale"); err != nil {
			return inst(err)
		}
	case "apk":
		if err := sudoRun(ctx, "apk", "add", "tailscale"); err != nil {
			return inst(err)
		}
	default:
		return &connError{tsErrUnsupported, "installing Tailscale is not offered on this system"}
	}
	if err := setTSOperator(ctx); err != nil {
		return &connError{tsErrInstall, "Tailscale was installed but could not be started: " + err.Error()}
	}
	return nil
}

// uninstallTailscale removes the package and the repository files ZeroDesk
// wrote.
func uninstallTailscale(ctx context.Context, kind string) error {
	_ = sudoRun(ctx, "tailscale", "logout")
	if err := removePackage(ctx, kind, "tailscale"); err != nil {
		return &connError{tsErrInstall, err.Error()}
	}
	for _, p := range []string{"/etc/apt/sources.list.d/" + tsAptList, tsKeyring, "/etc/yum.repos.d/tailscale.repo", "/etc/zypp/repos.d/tailscale.repo"} {
		if _, err := os.Stat(p); err == nil {
			_ = sudoRun(ctx, "rm", "-f", p)
		}
	}
	return nil
}

// POST /api/connectors/tailscale/install {password}: install, start, make
// this user the operator, then use an install-time auth key if one waits.
func (s *server) handleTSInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	t := connectorTS()
	if tsInstalled() {
		writeJSON(w, http.StatusOK, t.status(r.Context()))
		return
	}
	plan := tsInstallPlanFor()
	if plan.kind == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "installing Tailscale is not offered on this system", "code": tsErrUnsupported})
		return
	}
	if writeAdminError(w, checkAdmin(r.Context(), body.Password), nil) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	prep, err := prepareTailscale(ctx, plan)
	if err == nil {
		err = withAdmin(ctx, body.Password, func() error { return installTailscale(ctx, prep) })
	}
	if err != nil {
		status := http.StatusInternalServerError
		if c := errCode(err, ""); c == tsErrSigningKey || c == tsErrUnsupported {
			status = http.StatusBadGateway
		}
		writeConnError(w, status, err, tsErrInstall)
		return
	}
	if !tsInstalled() {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Tailscale was installed but tailscale is not on the PATH", "code": tsErrInstall})
		return
	}
	log.Printf("tailscale: installed (%s)", plan.kind)
	t.tryInstallKey(ctx)
	writeJSON(w, http.StatusOK, t.status(r.Context()))
}

// POST /api/connectors/tailscale/uninstall {password}
func (s *server) handleTSUninstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	t := connectorTS()
	if !tsInstalled() {
		writeJSON(w, http.StatusOK, t.status(r.Context()))
		return
	}
	kind := pkgManager()
	if kind == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "removing Tailscale is not offered on this system", "code": tsErrUnsupported})
		return
	}
	t.cancelLogin()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if err := withAdmin(ctx, body.Password, func() error { return uninstallTailscale(ctx, kind) }); err != nil {
		writeConnError(w, http.StatusInternalServerError, err, tsErrInstall)
		return
	}
	log.Printf("tailscale: removed")
	writeJSON(w, http.StatusOK, t.status(r.Context()))
}
