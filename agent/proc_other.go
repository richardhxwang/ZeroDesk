//go:build !unix

package main

import (
	"os"
	"syscall"
)

// Non-Unix builds have no process groups or POSIX signals; these keep the
// shared code compiling and stop only the process itself.

func killPID(pid int, force bool) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

func killGroup(pid int, force bool) {}

func ownProcessGroup() *syscall.SysProcAttr { return nil }

func ownSession() *syscall.SysProcAttr { return nil }

func isExecutable(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func fileUID(st os.FileInfo) int { return -1 }
