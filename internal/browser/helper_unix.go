//go:build !windows

package browser

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"workflowstudio/internal/procutil"
)

func hideWindow(*exec.Cmd) {}

// freeProfile makes way for a Chrome on profile. Chrome refuses to start
// while another holds the profile's SingletonLock ("host-pid"). A Chrome on
// this profile whose parent is gone (the app or a read helper stopped
// unexpectedly) is stopped; one a running Flow Studio still uses is an
// error that says so. Anything else (the person's own Chrome, another
// computer's lock, a stale lock) is left to Chrome.
func freeProfile(profile string) error {
	lock := filepath.Join(profile, "SingletonLock")
	target, err := os.Readlink(lock)
	if err != nil {
		return nil
	}
	i := strings.LastIndex(target, "-")
	if i < 0 {
		return nil
	}
	pid, err := strconv.Atoi(target[i+1:])
	if err != nil || pid <= 1 || pid == os.Getpid() {
		return nil
	}
	if host, _ := os.Hostname(); target[:i] != host {
		return nil // another computer's (a profile on a shared drive)
	}
	out, err := procutil.Command("ps", "-o", "ppid=", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return nil // not running: a stale lock, which Chrome replaces
	}
	line := strings.TrimSpace(string(out))
	ppidS, cmd, _ := strings.Cut(line, " ")
	if !strings.Contains(cmd, "--user-data-dir="+profile) {
		return nil // not a Chrome on this profile
	}
	if ppid, _ := strconv.Atoi(strings.TrimSpace(ppidS)); ppid != 1 {
		return fmt.Errorf("the app's browser is in use by another Flow Studio window (Chrome, process %d): wait for its page to be read, or close its sign-in window, then try again", pid)
	}
	// orphaned: ask it to close, then make it
	_ = syscall.Kill(pid, syscall.SIGTERM)
	if !waitGone(pid, 5*time.Second) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		if !waitGone(pid, 3*time.Second) {
			return fmt.Errorf("a Chrome left running on the app's browser (process %d) could not be stopped: quit it from Activity Monitor, then try again", pid)
		}
	}
	if t, err := os.Readlink(lock); err == nil && t == target { // killed: it left its lock
		for _, n := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
			_ = os.Remove(filepath.Join(profile, n))
		}
	}
	return nil
}

func waitGone(pid int, d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
	}
	return false
}

// killStray: after a helper stopped unexpectedly, the Chrome it started.
func killStray(profile string) { _ = freeProfile(profile) }
