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
	guardBatch(cmd)
}

// guardBatch gives a batch file a command line cmd.exe cannot misread
// (batch.go), or makes the command fail to start when an argument would.
func guardBatch(cmd *exec.Cmd) {
	if !isBatch(cmd.Path) || cmd.SysProcAttr.CmdLine != "" || len(cmd.Args) == 0 {
		return
	}
	line, err := batchCmdLine(cmd.Path, cmd.Args[1:])
	if err != nil {
		if cmd.Err == nil {
			cmd.Err = err
		}
		return
	}
	cmd.SysProcAttr.CmdLine = line
}
