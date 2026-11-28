//go:build unix

package main

import (
	"os"
	"syscall"
)

// killPID sends SIGTERM, or SIGKILL when force is set, to one process.
func killPID(pid int, force bool) { _ = syscall.Kill(pid, termSignal(force)) }

// killGroup signals the process group led by pid (no-op if it leads none).
func killGroup(pid int, force bool) { _ = syscall.Kill(-pid, termSignal(force)) }

func termSignal(force bool) syscall.Signal {
	if force {
		return syscall.SIGKILL
	}
	return syscall.SIGTERM
}

// ownProcessGroup puts a child in a new process group so killGroup reaches
// everything it starts.
func ownProcessGroup() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// ownSession detaches a child into its own session: a desktop app started on
// a generic machine must outlive the agent.
func ownSession() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// isExecutable reports whether this user may run the regular file p.
func isExecutable(p string) bool {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	return syscall.Access(p, 0x1) == nil // X_OK
}

// fileUID returns the owner of a file, or -1 when the platform has none.
func fileUID(st os.FileInfo) int {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return int(sys.Uid)
	}
	return -1
}
