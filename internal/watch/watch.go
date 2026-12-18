// Package watch polls a workspace for file changes. It uses only the
// standard library (no fsnotify), which is plenty for agent-sized edits:
// a scan every second, with mtime+size to skip unchanged files and a
// line-multiset diff for the +added/−removed counts shown in the UI.
package watch

import (
	"bytes"
	"context"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/storage"
)

// Change is one file created, modified or deleted.
type Change struct {
	Path    string `json:"path"` // slash-separated, relative to the root
	Op      string `json:"op"`   // created | modified | deleted
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// Skip lists directory names never descended into.
var Skip = map[string]bool{
	".git": true, "node_modules": true, "target": true, "build": true, "dist": true,
	".gradle": true, ".idea": true, ".venv": true, "__pycache__": true, "bin": true, "obj": true,
}

const maxTrack = 1 << 20 // files above 1 MiB are tracked by size only

type entry struct {
	mod  time.Time
	size int64
	// lines: how often each line occurs, by a 64-bit hash of the line (the
	// lines themselves were a copy of every text file in memory, P6)
	lines map[uint64]int
}

// Watcher snapshots a tree and reports differences.
type Watcher struct {
	root     string
	interval time.Duration
	mu       sync.Mutex
	snap     map[string]entry
	ready    chan struct{} // closed after the first scan
	once     sync.Once

	// idle: while busy() is false, Run scans every idleEvery instead of
	// every interval (SetIdle)
	idleEvery time.Duration
	busy      func() bool
}

// New creates a watcher for root.
func New(root string, interval time.Duration) *Watcher {
	if interval <= 0 {
		interval = time.Second
	}
	return &Watcher{root: root, interval: interval, ready: make(chan struct{})}
}

// SetIdle makes Run scan only every idleEvery while busy() is false (no run
// is changing files); call before Run. Polls asked for with Poll are not
// affected.
func (w *Watcher) SetIdle(idleEvery time.Duration, busy func() bool) {
	w.idleEvery, w.busy = idleEvery, busy
}

// Ready is closed once the first scan is done.
func (w *Watcher) Ready() <-chan struct{} { return w.ready }

func (w *Watcher) baseline() {
	w.snap = w.scan(nil)
	w.once.Do(func() { close(w.ready) })
}

// Root returns the watched directory.
func (w *Watcher) Root() string { return w.root }

// Run scans until ctx ends, calling emit for each batch of changes.
func (w *Watcher) Run(ctx context.Context, emit func([]Change)) {
	w.mu.Lock()
	if w.snap == nil {
		w.baseline()
	}
	w.mu.Unlock()
	t := time.NewTicker(w.interval)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if w.busy != nil && w.idleEvery > w.interval && !w.busy() && now.Sub(last) < w.idleEvery {
				continue
			}
			last = now
			if ch := w.Poll(); len(ch) > 0 {
				emit(ch)
			}
		}
	}
}

// Poll rescans now and returns changes since the last scan.
func (w *Watcher) Poll() []Change {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snap == nil {
		w.baseline()
		return nil
	}
	next := w.scan(w.snap)
	var out []Change
	for p, n := range next {
		o, ok := w.snap[p]
		switch {
		case !ok:
			out = append(out, Change{Path: p, Op: "created", Added: total(n.lines)})
		case o.mod != n.mod || o.size != n.size:
			a, r := diff(o.lines, n.lines)
			if a == 0 && r == 0 && o.size == n.size {
				continue
			}
			out = append(out, Change{Path: p, Op: "modified", Added: a, Removed: r})
		}
	}
	for p, o := range w.snap {
		if _, ok := next[p]; !ok {
			out = append(out, Change{Path: p, Op: "deleted", Removed: total(o.lines)})
		}
	}
	w.snap = next
	return out
}

// walk visits root's files and folders like filepath.WalkDir, with each
// one's slash-separated path relative to root; when Flow Studio's files are
// kept on this computer (.codegen is a link, internal/storage) it walks
// the folder the link leads to as .codegen/..., so they are seen as before.
func walk(root string, fn func(path, rel string, d fs.DirEntry) error) {
	stopped := false
	visit := func(base, prefix string) {
		_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(base, path)
			rel = filepath.ToSlash(rel)
			if prefix != "" {
				if rel == "." {
					rel = prefix
				} else {
					rel = prefix + "/" + rel
				}
			} else if rel == storage.Name && !d.IsDir() {
				return nil // the link: walked below
			}
			if prefix == storage.Name && d.Type()&fs.ModeSymlink != 0 && filepath.Dir(path) == base {
				return nil // a link to the shared library: walked below
			}
			err = fn(path, rel, d)
			if err == fs.SkipAll {
				stopped = true
			}
			return err
		})
	}
	visit(root, "")
	if t := storage.Target(root); storage.Trusted(t) && !stopped {
		visit(t, storage.Name)
		// and the shared library's folders it links to (internal/library)
		ents, _ := os.ReadDir(t)
		for _, e := range ents {
			if stopped || e.Type()&fs.ModeSymlink == 0 {
				continue
			}
			if l, err := filepath.EvalSymlinks(filepath.Join(t, e.Name())); err == nil && storage.Trusted(l) {
				if fi, err := os.Stat(l); err == nil && fi.IsDir() {
					visit(l, storage.Name+"/"+e.Name())
				}
			}
		}
	}
}

func (w *Watcher) scan(prev map[string]entry) map[string]entry {
	out := map[string]entry{}
	walk(w.root, func(path, rel string, d fs.DirEntry) error {
		name := d.Name()
		if d.IsDir() {
			if rel != "." && (Skip[name] || name == "history" || rel == storage.Name+"/cache" || rel == storage.Name+"/runs") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") && name != ".gitignore" && !strings.Contains(rel, ".specify") && !strings.HasPrefix(rel, storage.Name+"/") {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		if p, ok := prev[rel]; ok && p.mod.Equal(info.ModTime()) && p.size == info.Size() {
			out[rel] = p
			return nil
		}
		e := entry{mod: info.ModTime(), size: info.Size()}
		if info.Size() <= maxTrack {
			if b, err := os.ReadFile(path); err == nil && !bytes.Contains(b[:min(len(b), 4096)], []byte{0}) {
				e.lines = lineSet(b)
			}
		}
		out[rel] = e
		return nil
	})
	return out
}

func lineSet(b []byte) map[uint64]int {
	m := map[uint64]int{}
	if len(b) == 0 {
		return m
	}
	h := fnv.New64a()
	for _, l := range bytes.Split(bytes.TrimRight(b, "\n"), []byte{'\n'}) {
		h.Reset()
		_, _ = h.Write(l)
		m[h.Sum64()]++
	}
	return m
}

func total(m map[uint64]int) int {
	n := 0
	for _, c := range m {
		n += c
	}
	return n
}

func diff(a, b map[uint64]int) (added, removed int) {
	for l, c := range b {
		if d := c - a[l]; d > 0 {
			added += d
		}
	}
	for l, c := range a {
		if d := c - b[l]; d > 0 {
			removed += d
		}
	}
	return
}

// ListFiles returns every tracked file path under root (sorted by the walk).
func ListFiles(root string, limit int) []string {
	var out []string
	walk(root, func(path, rel string, d fs.DirEntry) error {
		if d.IsDir() {
			if rel != "." && (Skip[d.Name()] || d.Name() == ".git") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == ".DS_Store" {
			return nil
		}
		out = append(out, rel)
		if limit > 0 && len(out) >= limit {
			return fs.SkipAll
		}
		return nil
	})
	return out
}

// Len is the number of files in the last scan, or -1 before the first.
func (w *Watcher) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snap == nil {
		return -1
	}
	return len(w.snap)
}

// Stamp is what a scan knows of a file, enough to tell a later scan what
// changed (kept between app starts: file triggers see changes made while
// the app was closed).
type Stamp struct {
	Mod  int64 `json:"m"` // modification time, Unix nanoseconds
	Size int64 `json:"s"`
}

// Stamps is the last scan (nil before the first).
func (w *Watcher) Stamps() map[string]Stamp {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snap == nil {
		return nil
	}
	out := make(map[string]Stamp, len(w.snap))
	for p, e := range w.snap {
		out[p] = Stamp{Mod: e.mod.UnixNano(), Size: e.size}
	}
	return out
}

// DiffStamps lists what changed from an older scan to a newer one.
func DiffStamps(old, cur map[string]Stamp) []Change {
	var out []Change
	for p, n := range cur {
		o, ok := old[p]
		switch {
		case !ok:
			out = append(out, Change{Path: p, Op: "created"})
		case o != n:
			out = append(out, Change{Path: p, Op: "modified"})
		}
	}
	for p := range old {
		if _, ok := cur[p]; !ok {
			out = append(out, Change{Path: p, Op: "deleted"})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
