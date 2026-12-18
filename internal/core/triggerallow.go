package core

// Triggers start runs with no one watching, so they must not come from
// someone else. A flow's file is in the project (or the shared library),
// where a cloned repository, a `git pull` or an AI's file edits can put a
// flow with an enabled schedule. So a trigger starts by itself only when
// this computer saw the flow's file as it is now being written by Flow
// Studio, or a person turned the flow's triggers on here:
//
//   - every save by the app (saveFlowFrom) records the file's revision in
//     the data folder, which the project's own files cannot reach;
//   - a save keeps the standing of the flow it came from: a flow that was
//     not allowed here stays so after a rename, a new version, a tag
//     change or a repair, and an imported flow starts off;
//   - a file changed by anything else no longer matches its revision, and
//     its triggers stay off here until the person turns them on again in
//     the flow's Triggers panel (AllowFlowTriggers).
//
// The headless command is told which folder to serve by a person, often a
// checkout on a build machine, so it runs the folder's triggers as they are.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
)

// flowAllow is the flow files whose triggers may start here: the file's
// real path → the revision that was allowed.
type flowAllow struct {
	mu   sync.Mutex
	path string
	mod  time.Time // the file's modification time when read
	m    map[string]string
}

// importedFlow as the origin of a save: the flow came from elsewhere.
const importedFlow = "\x00imported"

func (h *Hub) flowAllows() *flowAllow {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.allow == nil {
		h.allow = &flowAllow{path: filepath.Join(h.Store.Dir(), "triggers", "allowed.json"), m: map[string]string{}}
	}
	return h.allow
}

// load reads the file again when another window changed it (a.mu held).
func (a *flowAllow) load() {
	st, err := os.Stat(a.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			a.m, a.mod = map[string]string{}, time.Time{}
		}
		return
	}
	if st.ModTime().Equal(a.mod) {
		return
	}
	b, err := os.ReadFile(a.path)
	if err != nil {
		return
	}
	m := map[string]string{}
	if json.Unmarshal(b, &m) != nil {
		slog.Warn("triggers: the list of allowed flows is damaged; every flow's triggers are off here until turned on", "path", a.path)
	}
	a.m, a.mod = m, st.ModTime()
}

// set records rev for key ("" forgets it) and writes the file (a.mu held).
func (a *flowAllow) set(key, rev string) error {
	a.load()
	if rev == "" {
		delete(a.m, key)
	} else {
		a.m[key] = rev
	}
	b, err := json.MarshalIndent(a.m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o700); err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(a.path, b, 0o600); err != nil {
		return err
	}
	if st, err := os.Stat(a.path); err == nil {
		a.mod = st.ModTime()
	}
	return nil
}

// flowFileKey is the real path of a flow's file, so a flow in the shared
// library has one entry whichever project it is opened from.
func flowFileKey(root, id string) string {
	p := flow.Path(root, id)
	dir := filepath.Dir(p)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return filepath.Join(dir, filepath.Base(p))
}

// flowAllowedHere says whether f's triggers may start by themselves.
func (h *Hub) flowAllowedHere(root string, f *flow.Flow) bool {
	if h.headless {
		return true
	}
	if f == nil || f.Rev == "" {
		return false
	}
	a := h.flowAllows()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.load()
	return a.m[flowFileKey(root, f.ID)] == f.Rev
}

// idAllowedHere says whether the flow id's file, as it is now, is allowed;
// a flow with no file yet is (the person is making it here).
func (h *Hub) idAllowedHere(root, id string) bool {
	rev := flow.DiskRev(root, id)
	if rev == "" {
		return true
	}
	return h.flowAllowedHere(root, &flow.Flow{ID: id, Rev: rev})
}

// saveFlowFrom saves f, keeping the standing of the flow from: its own id
// for an edit, the original for a rename or a new version, importedFlow
// for a flow from elsewhere. Every save of a flow by the app goes here.
func (h *Hub) saveFlowFrom(root string, f *flow.Flow, from string) error {
	ok := from != importedFlow && h.idAllowedHere(root, from)
	if err := flow.Save(root, f); err != nil {
		return err
	}
	if !ok && from == f.ID {
		return nil // still the revision that is not allowed: nothing to forget
	}
	rev := ""
	if ok {
		rev = f.Rev
	}
	a := h.flowAllows()
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.set(flowFileKey(root, f.ID), rev); err != nil {
		slog.Warn("triggers: could not note the flow as saved here; its triggers stay off until turned on", "flow", f.ID, "err", err)
	}
	return nil
}

// saveFlow saves an edit of f (its standing carries over).
func (h *Hub) saveFlow(root string, f *flow.Flow) error { return h.saveFlowFrom(root, f, f.ID) }

// forTriggers loads a flow for the scheduler: when it is not allowed here
// its triggers come back turned off, so nothing starts by itself.
func (h *Hub) forTriggers(root, id string) (*flow.Flow, error) {
	f, err := flow.Load(root, id)
	if err != nil {
		return nil, err
	}
	if !h.flowAllowedHere(root, f) {
		for i := range f.Triggers {
			f.Triggers[i].Enabled = false
		}
	}
	return f, nil
}

// AllowFlowTriggers lets the flow's triggers, as its file is now, start by
// themselves on this computer (a person's choice in the Triggers panel).
func (h *Hub) AllowFlowTriggers(flowID string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	f, err := flow.Load(root, flowID)
	if err != nil {
		return err
	}
	a := h.flowAllows()
	a.mu.Lock()
	err = a.set(flowFileKey(root, f.ID), f.Rev)
	a.mu.Unlock()
	if err == nil {
		h.kickTriggers(root)
	}
	return err
}
