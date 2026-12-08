// Package crashlog keeps the reason the app closed unexpectedly. A Go
// program that crashes (a panic nothing recovered, a concurrent map write)
// prints why to its error output, which a desktop app has nowhere to show:
// the window just closes. Start sends that output to a file in the app's
// data folder; the next start moves it to crashes/ and the app says so.
package crashlog

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"time"
)

// keep is how many reports crashes/ keeps.
const keep = 10

// Kinds are the processes that keep a crash file: the app's window, and a
// window for one flow (runner).
var Kinds = []string{"app", "runner"}

// Report is a crash the app has not shown yet.
type Report struct {
	At   time.Time `json:"at"`   // when it was written
	Kind string    `json:"kind"` // app or runner
	Path string    `json:"path"` // the saved report
	Text string    `json:"text"` // its start: the reason and where
}

func file(dir, kind string) string { return filepath.Join(dir, "crash-"+kind+".log") }

// Start writes this process's crash, if it crashes, to crash-<kind>.log.
func Start(dir, kind string) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(file(dir, kind), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	_ = f.Close() // SetCrashOutput keeps its own copy
}

// Take moves the crash reports waiting in dir to crashes/ and returns the
// most recent (nil when there is none). The app calls it once, when it
// starts, before Start.
func Take(dir string) *Report {
	var last *Report
	for _, kind := range Kinds {
		r := take(dir, kind)
		if r != nil && (last == nil || r.At.After(last.At)) {
			last = r
		}
	}
	return last
}

func take(dir, kind string) *Report {
	src := file(dir, kind)
	st, err := os.Stat(src)
	if err != nil || st.Size() == 0 {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return nil
	}
	at := st.ModTime()
	out := filepath.Join(dir, "crashes")
	if err := os.MkdirAll(out, 0o700); err != nil {
		return nil
	}
	path := filepath.Join(out, "crash-"+at.Format("2006-01-02-150405")+"-"+kind+".log")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil
	}
	// emptied rather than removed: a runner still open keeps writing to it
	_ = os.Truncate(src, 0)
	prune(out)
	text := string(data)
	if len(text) > 4000 {
		text = text[:4000] + "\n…"
	}
	return &Report{At: at, Kind: kind, Path: path, Text: text}
}

func prune(out string) {
	ms, _ := filepath.Glob(filepath.Join(out, "crash-*.log"))
	sort.Strings(ms)
	for len(ms) > keep {
		_ = os.Remove(ms[0])
		ms = ms[1:]
	}
}
