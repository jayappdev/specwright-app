//go:build windows

package builtin

import (
	"context"
	"os/exec"
	"syscall"
	"workflowstudio/internal/procutil"
)

// CmdShell runs command under cmd.exe as written. Go quotes each argument
// for programs that read \" as a quote, but cmd does not: a command
// holding " reached it mangled ("echo \"x\""). /S /C "…" makes cmd drop
// only the outer quotes and run the rest unchanged.
func CmdShell(ctx context.Context, command string) *exec.Cmd {
	c := procutil.CommandContext(ctx, procutil.System("cmd"))
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + command + `"`, CreationFlags: procutil.CreateNoWindow}
	return c
}
