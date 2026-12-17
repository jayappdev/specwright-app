//go:build !windows

package builtin

import (
	"context"
	"os/exec"
	"workflowstudio/internal/procutil"
)

// CmdShell runs command under cmd.exe; only Windows has it (see
// cmdshell_windows.go).
func CmdShell(ctx context.Context, command string) *exec.Cmd {
	return procutil.CommandContext(ctx, "cmd", "/C", command)
}
