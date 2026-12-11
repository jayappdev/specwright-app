package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"codegen/internal/library"
	"codegen/internal/workflow"
)

// keepChoices: the folder's own choices (its Spec workflow's skills,
// scripts and tools) follow what joining the shared library renamed, so
// they stay chosen.
func keepChoices(root string, rep library.Report) {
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
		if p, err := workflow.LoadProfile(root); err == nil {
			ren := func(list []string) []string {
				for i, x := range list {
					if n, ok := ids[x]; ok {
						list[i] = n
					}
				}
				return list
			}
			p.Global, p.Project = ren(p.Global), ren(p.Project)
			for o, n := range ids {
				if u, ok := p.SkillUse[o]; ok {
					delete(p.SkillUse, o)
					p.SkillUse[n] = u
				}
			}
			_ = workflow.SaveProfile(root, p)
		}
	}
	// tools, knowledge bases and connectors chosen on Choose input, in
	// every Spec workflow of the folder (kept as JSON: only the names change)
	lists := map[string]map[string]string{"tools": rep.Names["tool"], "knowledge": rep.Names["knowledge"], "connectors": rep.Names["connector"]}
	files, _ := filepath.Glob(filepath.Join(root, ".codegen", "workflows", "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var w map[string]any
		if json.Unmarshal(b, &w) != nil {
			continue
		}
		ctx, _ := w["context"].(map[string]any)
		changed := false
		for key, ren := range lists {
			list, _ := ctx[key].([]any)
			for i, x := range list {
				s, _ := x.(string)
				if n, ok := ren[s]; ok && !strings.HasPrefix(s, workflow.BuiltinToolPrefix) {
					list[i], changed = n, true
				}
			}
		}
		if changed {
			if out, err := json.MarshalIndent(w, "", "  "); err == nil {
				_ = os.WriteFile(f, append(out, '\n'), 0o644)
			}
		}
	}
}
