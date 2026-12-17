//go:build !windows

package procutil

import "os/exec"

// CreateNoWindow is Windows only.
const CreateNoWindow = 0

// NoWindow does nothing outside Windows: programs started from the app
// open no window there.
func NoWindow(cmd *exec.Cmd) {}
