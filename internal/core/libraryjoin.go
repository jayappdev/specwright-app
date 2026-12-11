package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"codegen/internal/apphome"
	"codegen/internal/library"
	"codegen/internal/workflow"
)

// keepChoices: a project's own choices (its Spec workflow's skills,
// scripts and tools) follow what joining the shared library renamed, so
// they stay chosen. data is its FlowWright folder (.codegen, or where the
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

// joinKeptProjects brings into the library what every project FlowWright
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
