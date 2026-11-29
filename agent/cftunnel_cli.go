package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// `zerodesk -install-cloudflared`, run as root by the installer
// (packaging/linux/hooks.sh) when it was given --cloudflare-tunnel-token:
// cloudflared through the same checked path as Settings › Connectors
// (cftunnel_install.go), before the service first starts, so the tunnel can
// come up on a clean machine without opening Settings.
//
// It is the whole command line, taken before flag parsing (main.go is left
// alone). Exit status: 0 installed (or already there), 1 the install
// failed, 2 not offered on this system, 3 not root.

func init() {
	if len(os.Args) == 2 && os.Args[1] == "-install-cloudflared" {
		os.Exit(runInstallCloudflared(os.Stderr, os.Geteuid()))
	}
}

var (
	cfCLIInstalled = cfInstalled
	cfCLIPrepare   = prepareCloudflared
	cfCLIInstall   = installCloudflared
)

func runInstallCloudflared(w io.Writer, euid int) int {
	if euid != 0 {
		fmt.Fprintln(w, "zerodesk: -install-cloudflared needs root")
		return 3
	}
	if cfCLIInstalled() {
		return 0
	}
	plan := cfInstallPlanFor()
	if plan.kind == "" {
		fmt.Fprintln(w, "zerodesk: installing cloudflared is not offered on this system")
		return 2
	}
	// installCloudflared runs its steps with `sudo -n`, as the agent (never
	// root) does. Root needs no sudo, which a minimal server may not even
	// have: a stand-in that runs the command as it is.
	undo, err := cfRootSudo()
	if err != nil {
		fmt.Fprintln(w, "zerodesk: cloudflared:", err)
		return 1
	}
	defer undo()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	prep, err := cfCLIPrepare(ctx, plan)
	if err == nil {
		err = cfCLIInstall(ctx, prep)
	}
	if err == nil && !cfCLIInstalled() {
		err = errors.New("installed, but cloudflared is not on the PATH")
	}
	if err != nil {
		fmt.Fprintf(w, "zerodesk: cloudflared (%s): %s\n", plan.kind, err)
		return 1
	}
	fmt.Fprintf(w, "zerodesk: installed cloudflared (%s)\n", plan.kind)
	return 0
}

const cfRootSudoScript = "#!/bin/sh\n# root's stand-in for sudo -n (zerodesk -install-cloudflared)\nwhile [ $# -gt 0 ]; do case \"$1\" in -n) shift ;; *) break ;; esac; done\nexec \"$@\"\n"

// cfRootSudo puts a `sudo` that runs its command directly first on PATH, in a
// root-only folder (in /run, else the temporary folder: /tmp may be noexec).
func cfRootSudo() (undo func(), err error) {
	oldPath := os.Getenv("PATH")
	for _, base := range []string{"/run", os.TempDir()} {
		dir, err := os.MkdirTemp(base, "zerodesk-sudo-")
		if err != nil {
			continue
		}
		shim := filepath.Join(dir, "sudo")
		if os.WriteFile(shim, []byte(cfRootSudoScript), 0o700) == nil && exec.Command(shim, "-n", "true").Run() == nil {
			os.Setenv("PATH", dir+string(os.PathListSeparator)+oldPath)
			return func() { os.Setenv("PATH", oldPath); os.RemoveAll(dir) }, nil
		}
		os.RemoveAll(dir)
	}
	return nil, errors.New("cannot run a helper from /run or the temporary folder")
}
