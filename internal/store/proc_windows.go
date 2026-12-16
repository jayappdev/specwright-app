//go:build windows

package store

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const queryLimited = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION

// processAlive reports whether a process with this id is running.
func processAlive(pid int) bool {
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

var queryImageName = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

// appAlive reports whether pid is a running Flow Studio. Windows reuses the
// id of a process that ended too, so a live id alone could be any program,
// and its runs would show running for ever: the program's name decides, as
// on the other systems.
func appAlive(pid int) bool {
	if !processAlive(pid) {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	name, ok := imageName(pid)
	if !ok {
		return true // cannot tell: count it as alive
	}
	return isAppName(filepath.Base(name), filepath.Base(exe))
}

// imageName is the full path of the program pid runs.
func imageName(pid int) (string, bool) {
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return "", false
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, syscall.MAX_LONG_PATH)
	n := uint32(len(buf))
	if r, _, _ := queryImageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf[:n]), true
}
