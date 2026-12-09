//go:build !windows

package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func hideWindow(*exec.Cmd) {}

// killStray stops a Chrome left running on profile by a helper that stopped
// unexpectedly: Chrome's SingletonLock names it ("host-pid").
func killStray(profile string) {
	target, err := os.Readlink(filepath.Join(profile, "SingletonLock"))
	if err != nil {
		return
	}
	i := strings.LastIndex(target, "-")
	pid, err := strconv.Atoi(target[i+1:])
	if i < 0 || err != nil || pid <= 1 || pid == os.Getpid() {
		return
	}
	host, _ := os.Hostname()
	if target[:i] != host {
		return // another computer's (a profile on a shared drive)
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
}
