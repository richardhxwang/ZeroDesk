package main

import (
	"os/exec"
	"syscall"
)

// sshProcAttr: ssh runs in its own process group (stopped as a whole, with
// any ProxyCommand it started) and gets SIGTERM when this agent exits, so a
// tunnel never outlives ZeroDesk.
func sshProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}

func killProcessGroup(pid int) {
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGTERM)
	}
}
