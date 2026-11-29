//go:build !linux

package main

import (
	"os/exec"
	"syscall"
)

// sshProcAttr: elsewhere (development machines) only the process group;
// Pdeathsig is Linux's.
func sshProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(pid int) {
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGTERM)
	}
}
