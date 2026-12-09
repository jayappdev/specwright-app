//go:build windows

package browser

import (
	"os/exec"
	"syscall"
)

// hideWindow: the helper is a console program; no window flashes up
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// killStray: on Windows the profile lock is a file held open by Chrome,
// which closes with its parent's pipe; nothing to do.
func killStray(string) {}

// freeProfile: on Windows Chrome's profile lock is a file that is released
// when its Chrome stops; nothing to do.
func freeProfile(string) error { return nil }
