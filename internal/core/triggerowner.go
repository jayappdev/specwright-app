package core

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/store"
)

// A project's triggers run in one place: the app's window for the folder,
// or a background runner (headless -serve) that keeps schedules going
// while the app is closed. Whichever starts first holds the project's
// trigger claim, a file with its process id that it touches on every
// scheduler tick; the other waits and takes over once the holder has
// quit, or has not touched the file for triggerStale (a crash, or a
// reused process id).
func triggerStale() time.Duration { return 6 * triggerTick }

// triggerClaim is the claim file for root's triggers.
func (h *Hub) triggerClaim(root string) string {
	sum := sha1.Sum([]byte(filepath.Clean(root)))
	return filepath.Join(h.windowsDir(), "triggers-"+hex.EncodeToString(sum[:8])+".lock")
}

// takeTriggers makes this process root's trigger runner if it is free,
// and keeps the claim fresh if it already is. It answers whether this
// process runs the triggers and, when not, the process id of the one
// that does.
func takeTriggers(path string) (mine bool, owner int) {
	me := os.Getpid()
	if b, err := os.ReadFile(path); err == nil {
		pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		if pid == me {
			now := time.Now()
			_ = os.Chtimes(path, now, now)
			return true, 0
		}
		if fi, err := os.Stat(path); err == nil && pid > 0 && time.Since(fi.ModTime()) < triggerStale() && store.AppAlive(pid) {
			return false, pid
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, pid
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return true, 0 // cannot tell: run them here, as before there were claims
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil { // another process took it a moment ago
		pid := store.Owner(path)
		return pid == me, pid
	}
	_, werr := f.WriteString(strconv.Itoa(me))
	if cerr := f.Close(); werr != nil || cerr != nil {
		_ = os.Remove(path)
		return true, 0
	}
	return true, 0
}

// releaseTriggers gives up root's trigger claim if this process holds it.
func releaseTriggers(path string) { store.Release(path) }

// ownsTriggers reports whether this process runs root's triggers now: the
// ones that fire on events (files that change, flows that finish) check
// it, as the scheduler's ticks check the claim.
func (h *Hub) ownsTriggers(root string) bool {
	if h.noTriggers || h.runnerFlow != "" {
		return false
	}
	return store.Owner(h.triggerClaim(root)) == os.Getpid()
}
