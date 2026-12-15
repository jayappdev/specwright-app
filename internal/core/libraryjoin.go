package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/library"
	"workflowstudio/internal/storage"
	"workflowstudio/internal/workflow"
)

// keepChoices: a project's own choices (its Spec workflow's skills,
// scripts and tools) follow what joining the shared library renamed, so
// they stay chosen. data is its Workflow Studio folder (.codegen, or where the
// link leads).
func keepChoices(data string, rep library.Report) {
	if len(rep.Names) == 0 {
		return
	}
	// skills and scripts: profile ids "<scope>:<kind>:<name>"
	ids := map[string]string{}
	for kind, prefix := range map[string]string{"skill:global": "global:skill:", "skill:project": "project:skill:", "script": "project:script:"} {
		for o, n := range rep.Names[kind] {
			ids[prefix+o] = prefix + n
		}
	}
	if len(ids) > 0 {
		editJSON(filepath.Join(data, "profile.json"), func(p map[string]any) bool {
			changed := false
			for _, k := range []string{"global", "project"} {
				list, _ := p[k].([]any)
				for i, x := range list {
					if n, ok := ids[str(x)]; ok {
						list[i], changed = n, true
					}
				}
			}
			if use, _ := p["skillUse"].(map[string]any); use != nil {
				for o, n := range ids {
					if u, ok := use[o]; ok {
						delete(use, o)
						use[n], changed = u, true
					}
				}
			}
			return changed
		})
	}
	// tools, knowledge bases and connectors chosen on Choose input, in
	// every Spec workflow of the folder (kept as JSON: only the names change)
	lists := map[string]map[string]string{"tools": rep.Names["tool"], "knowledge": rep.Names["knowledge"], "connectors": rep.Names["connector"]}
	files, _ := filepath.Glob(filepath.Join(data, "workflows", "*.json"))
	for _, f := range files {
		editJSON(f, func(w map[string]any) bool {
			ctx, _ := w["context"].(map[string]any)
			changed := false
			for key, ren := range lists {
				list, _ := ctx[key].([]any)
				for i, x := range list {
					s := str(x)
					if n, ok := ren[s]; ok && !strings.HasPrefix(s, workflow.BuiltinToolPrefix) {
						list[i], changed = n, true
					}
				}
			}
			return changed
		})
	}
}

// editJSON rewrites a JSON object file when edit changed it
func editJSON(p string, edit func(map[string]any) bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m == nil || !edit(m) {
		return
	}
	if out, err := json.MarshalIndent(m, "", "  "); err == nil {
		_ = os.WriteFile(p, append(out, '\n'), 0o644)
	}
}

// joinKeptProjects brings into the library what every project Workflow Studio
// keeps on this computer has not brought yet: a project whose .codegen was
// moved out of its folder (~/.flowwright/projects, or the earlier
// location) shares its flows, knowledge bases, tools, connectors and
// skills with every folder without being opened again. It returns what it
// did, summed.
func joinKeptProjects(lib string) (library.Report, error) {
	var sum library.Report
	seen := map[string]bool{}
	var errs []string
	for _, dir := range []string{apphome.ProjectsDir(), filepath.Join(apphome.Home(), "projects"), apphome.LegacyProjects()} {
		if dir == "" {
			continue
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || seen[real] {
			continue
		}
		seen[real] = true
		ents, _ := os.ReadDir(real)
		for _, e := range ents {
			data := filepath.Join(real, e.Name())
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.Contains(e.Name(), ".old-") || library.Linked(data) {
				continue
			}
			root := keptRoot(data)
			rep, err := library.Join(data, lib, root)
			if err != nil {
				errs = append(errs, filepath.Base(root)+": "+err.Error())
				continue
			}
			keepChoices(data, rep)
			sum.Added += rep.Added
			sum.Same += rep.Same
			sum.Renamed = append(sum.Renamed, rep.Renamed...)
		}
	}
	if len(errs) > 0 {
		return sum, errors.New(strings.Join(errs, "; "))
	}
	return sum, nil
}

// keptRoot: the project folder a kept project's files belong to (written
// when they were moved out), else its name without the hash
func keptRoot(data string) string {
	if b, err := os.ReadFile(filepath.Join(data, ".flowwright-folder")); err == nil {
		if r := strings.TrimSpace(string(b)); r != "" {
			return r
		}
	}
	name := filepath.Base(data)
	if i := strings.LastIndex(name, "-"); i > 0 {
		name = name[:i]
	}
	return filepath.Join(filepath.Dir(data), name)
}

// knownFolders: the folders Workflow Studio has worked in, other than open: those
// of its runs (Activity › History) and the folders open is inside (a
// workspace that held the project before a subfolder was chosen).
func (h *Hub) knownFolders(open string) []string {
	seen := map[string]bool{open: true}
	var out []string
	add := func(d string) {
		d = filepath.Clean(d)
		if d == "" || d == "." || seen[d] {
			return
		}
		seen[d] = true
		out = append(out, d)
	}
	home, _ := os.UserHomeDir()
	// only folders inside the home folder, never home itself
	for d := filepath.Dir(open); home != "" && strings.HasPrefix(d, home+string(filepath.Separator)); d = filepath.Dir(d) {
		add(d)
	}
	if runs, err := h.Store.Runs("", 0); err == nil {
		for _, r := range runs {
			if r.Workspace != "" {
				add(r.Workspace)
			}
		}
	}
	return out
}

// bringInFolder brings a project folder's flows, knowledge bases, tools,
// connectors and skills into the shared library without opening it: a
// .codegen still inside it is first moved out to ~/.flowwright/projects
// (every file kept, a link left that git ignores), as opening it would.
// moved says it was. A folder with no Workflow Studio files is left alone.
func (h *Hub) bringInFolder(dir string) (rep library.Report, moved bool, err error) {
	switch storage.Mode(dir) {
	case storage.Project:
		if err := notFlowWrightsOwn(dir, h.Store.Dir()); err != nil {
			return rep, false, err
		}
		if _, err := storage.MakeLocal(dir); err != nil {
			return rep, false, fmt.Errorf("moving its Workflow Studio files to %s: %w", apphome.ProjectsDir(), err)
		}
		moved = true
	case storage.Local:
	default:
		return rep, false, nil
	}
	t := storage.Target(dir)
	if t == "" || library.Linked(t) {
		return rep, moved, nil
	}
	rep, err = library.Join(t, library.Dir(), dir)
	if err == nil {
		keepChoices(t, rep)
	}
	return rep, moved, err
}

// bringInKnownFolders: bringInFolder for every folder Workflow Studio has
// worked in (knownFolders) whose files are not in the library yet. It
// returns what came in, summed, and the folders whose .codegen it moved.
func (h *Hub) bringInKnownFolders(open string) (library.Report, []string, error) {
	var sum library.Report
	var moved, errs []string
	for _, d := range h.knownFolders(open) {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		rep, mv, err := h.bringInFolder(d)
		if err != nil {
			errs = append(errs, filepath.Base(d)+": "+err.Error())
			continue
		}
		if mv {
			moved = append(moved, d)
		}
		sum.Added += rep.Added
		sum.Same += rep.Same
		sum.Renamed = append(sum.Renamed, rep.Renamed...)
	}
	if len(errs) > 0 {
		return sum, moved, errors.New(strings.Join(errs, "; "))
	}
	return sum, moved, nil
}

// BringInFolder (Settings › This folder): bring another folder's flows,
// knowledge bases, tools, connectors and skills into the shared library,
// for a project Workflow Studio did not find by itself.
func (h *Hub) BringInFolder(dir string) (library.Report, error) {
	dir = strings.TrimSpace(dir)
	if strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[2:])
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil || dir == "" {
		return library.Report{}, errors.New("give the folder's full path")
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return library.Report{}, fmt.Errorf("%s is not a folder", abs)
	}
	if storage.Mode(abs) == storage.None {
		return library.Report{}, fmt.Errorf("%s has no Workflow Studio files (.codegen)", abs)
	}
	rep, _, err := h.bringInFolder(abs)
	return rep, err
}
