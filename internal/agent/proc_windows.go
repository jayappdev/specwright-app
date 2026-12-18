//go:build windows

package agent

import (
	"os/exec"
	"strconv"
	"syscall"
	"workflowstudio/internal/procutil"
)

func setProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | procutil.CreateNoWindow, HideWindow: true}
}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	// taskkill /T ends the CLI and its children
	return procutil.Command(procutil.System("taskkill"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
}
