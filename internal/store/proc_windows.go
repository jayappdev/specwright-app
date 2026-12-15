//go:build windows

package store

import "syscall"

// processAlive reports whether a process with this id is running.
func processAlive(pid int) bool {
	const queryLimited = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

// appAlive reports whether pid is a running Workflow Studio (on Windows: any
// running process with this id).
func appAlive(pid int) bool { return processAlive(pid) }
