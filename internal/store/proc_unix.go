//go:build !windows

package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// processAlive reports whether a process with this id is running.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// appAlive reports whether pid is a running Workflow Studio: the system reuses
// the id of a process that ended, so a live id alone could be any program,
// and its runs would show running for ever.
func appAlive(pid int) bool {
	if !processAlive(pid) {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return true // cannot tell: as before
	}
	// macOS gives the path, Linux the name cut to 15 characters
	name := filepath.Base(strings.TrimSpace(string(out)))
	return name != "" && name != "." && strings.HasPrefix(filepath.Base(exe), name)
}
