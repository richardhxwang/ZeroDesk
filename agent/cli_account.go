package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
)

// The command-line modes (-signin-code, -signin-link, -https, -claim) work
// on the files of the account the ZeroDesk service runs as. People run them
// with sudo, which makes HOME /root: without this they would read and write
// /root/.config/zerodesk, print links the service refuses and report
// "saved" for settings the service never sees. So, run as root, they first
// become the service's account.

// serviceUnits are the systemd units ZeroDesk is installed as: the
// zerodesk-linux packages and install.sh, and the CardputerZero package.
var serviceUnits = []string{"zerodesk.service", "zerodesk-cp0.service"}

// serviceConfigFiles are where the packages and install.sh record the
// account, for when systemd cannot be asked (OpenRC, or systemd not
// running). Drop-ins come before the unit they change: packaging/linux/
// hooks.sh writes user.conf (or the OpenRC conf.d file), packaging/
// postinst.sh device-user.conf on a CardputerZero whose account is not
// 'pi'; the units themselves carry the default User=.
var serviceConfigFiles = []string{
	"/etc/systemd/system/zerodesk.service.d/user.conf",
	"/etc/conf.d/zerodesk",
	"/etc/systemd/system/zerodesk.service",
	"/usr/lib/systemd/system/zerodesk.service",
	"/lib/systemd/system/zerodesk.service",
	"/etc/systemd/system/zerodesk-cp0.service.d/device-user.conf",
	"/etc/systemd/system/zerodesk-cp0.service",
	"/usr/lib/systemd/system/zerodesk-cp0.service",
	"/lib/systemd/system/zerodesk-cp0.service",
}

// systemctlShow answers `systemctl show -p LoadState -p User -p Environment
// <unit>`; a variable for the tests.
var systemctlShow = func(unit string) (string, error) {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return "", err // systemd is not running here
	}
	out, err := exec.Command("systemctl", "show", "-p", "LoadState", "-p", "User", "-p", "Environment", unit).Output()
	return string(out), err
}

// serviceAccountFromSystemd asks systemd for the effective User= and HOME of
// the first installed unit that runs as a non-root account: that takes every
// drop-in into account, including ones an administrator added. ok is false
// when systemd cannot tell (not running, or no such unit), so the files are
// read instead.
func serviceAccountFromSystemd(units []string) (name, home string, ok bool) {
	for _, unit := range units {
		out, err := systemctlShow(unit)
		if err != nil {
			continue
		}
		load, n, h := "", "", ""
		for _, line := range strings.Split(out, "\n") {
			k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
			switch k {
			case "LoadState":
				load = v
			case "User":
				n = strings.TrimSpace(v)
			case "Environment":
				for _, kv := range splitSystemdWords(v) {
					if hv, found := strings.CutPrefix(kv, "HOME="); found {
						h = hv
					}
				}
			}
		}
		if load != "loaded" {
			continue
		}
		if n != "" && n != "root" {
			return n, h, true
		}
	}
	return "", "", false
}

// splitSystemdWords splits the Environment= value systemctl show prints:
// space-separated, an entry with spaces in double (or single) quotes.
func splitSystemdWords(s string) []string {
	var words []string
	var cur strings.Builder
	var quote byte
	in := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0 && c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
		case quote != 0:
			cur.WriteByte(c)
		case c == '"' || c == '\'':
			quote, in = c, true
		case c == ' ' || c == '\t':
			if in {
				words = append(words, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if in {
		words = append(words, cur.String())
	}
	return words
}

// serviceAccount is the account the service runs as: systemd's answer when
// it has one, else the files.
func serviceAccount() (name, home string) {
	if n, h, ok := serviceAccountFromSystemd(serviceUnits); ok {
		return n, h
	}
	return serviceAccountFrom(serviceConfigFiles)
}

// serviceAccountFrom returns the account (and its home, if the file sets
// one) from the first of files that names a non-root account.
func serviceAccountFrom(files []string) (name, home string) {
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		n, h := "", ""
		sc := bufio.NewScanner(fh)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			switch {
			case strings.HasPrefix(line, "User="):
				n = strings.TrimSpace(strings.TrimPrefix(line, "User="))
			case strings.HasPrefix(line, "ZERODESK_USER="):
				n = unquote(strings.TrimPrefix(line, "ZERODESK_USER="))
			case strings.HasPrefix(line, "Environment=HOME="):
				h = unquote(strings.TrimPrefix(line, "Environment=HOME="))
			case strings.HasPrefix(line, "ZERODESK_HOME="):
				h = unquote(strings.TrimPrefix(line, "ZERODESK_HOME="))
			}
		}
		fh.Close()
		if n != "" && n != "root" {
			return n, h
		}
	}
	return "", ""
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

var errNoServiceAccount = errors.New("cannot tell which account ZeroDesk runs as; run this command as that account (sudo -u <account> zerodesk …)")

// becomeServiceAccount switches a root process to the service's account.
// It does nothing for anyone else.
func becomeServiceAccount() error {
	if os.Geteuid() != 0 {
		return nil
	}
	name, home := serviceAccount()
	if name == "" {
		return errNoServiceAccount
	}
	u, err := user.Lookup(name)
	if err != nil {
		return fmt.Errorf("ZeroDesk runs as %q, but that account does not exist: %w", name, err)
	}
	uid, err1 := strconv.Atoi(u.Uid)
	gid, err2 := strconv.Atoi(u.Gid)
	if err1 != nil || err2 != nil {
		return fmt.Errorf("account %q has a non-numeric id", name)
	}
	var groups []int
	if ids, err := u.GroupIds(); err == nil {
		for _, s := range ids {
			if g, err := strconv.Atoi(s); err == nil {
				groups = append(groups, g)
			}
		}
	}
	if err := syscall.Setgroups(groups); err != nil {
		return fmt.Errorf("switching to %q: %w", name, err)
	}
	if err := syscall.Setgid(gid); err != nil {
		return fmt.Errorf("switching to %q: %w", name, err)
	}
	if err := syscall.Setuid(uid); err != nil {
		return fmt.Errorf("switching to %q: %w", name, err)
	}
	if home == "" {
		home = u.HomeDir
	}
	os.Setenv("HOME", home)
	os.Setenv("USER", name)
	os.Setenv("LOGNAME", name)
	return nil
}
