package agent

import "runtime"

// On Windows Copilot runs every shell command in PowerShell, which on a
// managed laptop (antivirus and script scanning check each command) takes
// seconds per command. Models there often list, read and search files with
// Get-ChildItem, Get-Content and Select-String, so a run that looks around
// a project spent most of its time waiting for PowerShell. Copilot's own
// file tools do the same in-process, at once; this note steers it to them.
const windowsShellNote = "This computer runs Windows, where each shell command runs in PowerShell and takes seconds. " +
	"To list, read or search files, use your file tools (view, glob, grep) or Flow Studio's read and search tools, " +
	"not shell commands such as Get-ChildItem, Get-Content, Select-String, dir, type or findstr. " +
	"Use the shell only to run programs (builds, tests, git, scripts), and put related steps in one command rather than one command each."

// shellNote is the note for goos, when the run may use the shell.
func shellNote(goos string, req Request) string {
	if goos != "windows" || req.ReadOnly {
		return ""
	}
	return windowsShellNote
}

// hostOS is the computer's OS for the note; tests set it.
var hostOS = runtime.GOOS

// hostShellNote is shellNote for this computer.
func hostShellNote(req Request) string { return shellNote(hostOS, req) }
