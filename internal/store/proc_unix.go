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
	return isAppName(filepath.Base(strings.TrimSpace(string(out))), filepath.Base(exe))
}

// appNames are the programs that are Workflow Studio besides this one: the app
// and the command-line runner share the history and the claims, so each
// must see the other as alive (a headless run marked the app's running
// runs interrupted, and took over its claims, when only this program's own
// name counted).
var appNames = []string{"WorkflowStudio", "FlowWright", "headless"} // FlowWright: a build from before the rename

// isAppName: name, as ps gives it, is this program (self) or one of
// appNames.
func isAppName(name, self string) bool {
	if name == "" || name == "." {
		return false
	}
	for _, n := range append([]string{self}, appNames...) {
		if strings.HasPrefix(n, name) {
			return true
		}
	}
	return false
}
