//go:build windows

package procutil

import (
	"os/exec"
	"syscall"
)

// CreateNoWindow runs a console program without a console window. A
// program with a window of its own (Explorer, this app) is not affected,
// and the program's own children share its hidden console.
const CreateNoWindow = 0x08000000

// NoWindow keeps cmd from opening a console window. It keeps whatever
// else cmd.SysProcAttr already says.
func NoWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= CreateNoWindow
}
