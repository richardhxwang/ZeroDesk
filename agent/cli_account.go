package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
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

// serviceConfigFiles are where the packages and install.sh record the
// account, newest convention first (packaging/linux/hooks.sh writes the
// drop-in or conf.d file; the CardputerZero and tarball units carry User=).
var serviceConfigFiles = []string{
	"/etc/systemd/system/zerodesk.service.d/user.conf",
	"/etc/conf.d/zerodesk",
	"/etc/systemd/system/zerodesk.service",
	"/usr/lib/systemd/system/zerodesk.service",
	"/lib/systemd/system/zerodesk.service",
	"/usr/lib/systemd/system/zerodesk-cp0.service",
	"/lib/systemd/system/zerodesk-cp0.service",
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
	name, home := serviceAccountFrom(serviceConfigFiles)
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
