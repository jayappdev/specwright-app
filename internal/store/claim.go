package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Claim makes this Workflow Studio process the owner of path, a small file
// holding the owner's process id: one window per folder, one window doing
// the housekeeping. It answers 0 when this process owns it (now or
// already), or the id of the live Workflow Studio that does. A file left by a
// window that has gone is taken over.
func Claim(path string) (owner int, err error) {
	me := os.Getpid()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	for range 3 {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, werr := f.WriteString(strconv.Itoa(me))
			cerr := f.Close()
			return 0, errors.Join(werr, cerr)
		}
		if !errors.Is(err, fs.ErrExist) {
			return 0, err
		}
		pid := Owner(path)
		if pid == me {
			return 0, nil
		}
		if pid > 0 && appAlive(pid) {
			return pid, nil
		}
		// gone (or a half-written file): take it over
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
	}
	return 0, errors.New("could not claim " + filepath.Base(path))
}

// Owner is the process id in a claim file (0 when there is none).
func Owner(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

// Release gives up a claim this process holds (another's is left alone).
func Release(path string) {
	if Owner(path) == os.Getpid() {
		_ = os.Remove(path)
	}
}

// AppAlive reports whether pid is a running Workflow Studio.
func AppAlive(pid int) bool { return appAlive(pid) }
