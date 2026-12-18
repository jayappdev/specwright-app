package procutil

import (
	"os"
	"path/filepath"
	"runtime"
)

// System is the full path of one of the operating system's own programs,
// so that a program of the same name earlier on PATH (a user-writable
// folder such as /opt/homebrew/bin or ~/bin) is never run in its place:
// a planted "security" would be handed keychain secrets. Names it does not
// know are returned as they are.
func System(name string) string {
	switch runtime.GOOS {
	case "darwin":
		switch name {
		case "security", "osascript", "open":
			return "/usr/bin/" + name
		}
	case "windows":
		root := os.Getenv("SystemRoot")
		if root == "" {
			return name
		}
		switch name {
		case "cmd", "taskkill", "where", "reg":
			return filepath.Join(root, "System32", name+".exe")
		case "explorer":
			return filepath.Join(root, "explorer.exe")
		case "powershell":
			return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		}
	}
	return name
}
