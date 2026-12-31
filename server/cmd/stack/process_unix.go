//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func processAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

func isolate(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func killTree(pid int) {
	if pid > 1 {
		_ = syscall.Kill(-pid, syscall.SIGTERM)
	}
}

// The backend owns the daemon. Signaling both can interrupt a cache flush.
func stopBackend(pid int) {
	if pid > 1 {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}
