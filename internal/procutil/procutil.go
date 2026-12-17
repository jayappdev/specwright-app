// Package procutil starts other programs the way the desktop app needs:
// on Windows, without a console window of their own. The app has no
// console, so each command-line tool it runs (git, gh, node, an agent's
// CLI) would otherwise open a window that flashes on screen, or stays
// open, while it runs.
package procutil

import (
	"context"
	"os/exec"
)

// Command is exec.Command, with no console window on Windows.
func Command(name string, arg ...string) *exec.Cmd {
	c := exec.Command(name, arg...)
	NoWindow(c)
	return c
}

// CommandContext is exec.CommandContext, with no console window on Windows.
func CommandContext(ctx context.Context, name string, arg ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, arg...)
	NoWindow(c)
	return c
}
