package core

// How a flow, an AI step or a chat uses its skills: each is read first
// ("always", the default) or only listed with its description, for the AI
// to read when it needs it ("demand"), at the skill's current version or a
// saved one (Library › Skills, skillversions.go).

import (
	"fmt"
	"path/filepath"
	"strings"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// usedSkill is a skill resolved for a prompt: the file to read (a saved
// version's copy when one is pinned), its folder and files, its description.
type usedSkill struct {
	Name, Path, Dir, Note string
	Files                 []string
	Demand                bool
}

// resolveSkills resolves skills once each (by path), keeping their order.
func (h *Hub) resolveSkills(skills []flow.Skill) []usedSkill {
	h.mu.RLock()
	root, p := h.root, h.profile
	h.mu.RUnlock()
	byPath := map[string]workflow.Library{}
	if root != "" && p != nil {
		for _, l := range workflow.Libraries(root, p) {
			byPath[l.Path] = l
		}
	}
	var out []usedSkill
	seen := map[string]bool{}
	for _, s := range skills {
		path := strings.TrimSpace(s.Path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		l, known := byPath[path]
		u := usedSkill{Name: textutil.FirstNonEmpty(s.Name, l.Name, strings.TrimSuffix(filepath.Base(path), ".md")), Path: path, Dir: l.Dir, Files: l.Files, Note: l.Note, Demand: s.Mode == "demand"}
		if known && s.Version != "" && l.Scope == "project" {
			for _, v := range l.Versions {
				if v == s.Version {
					u.Dir = workflow.SkillVersionDir(l.Name, v)
					u.Path = u.Dir + "/SKILL.md"
					u.Name += " (version " + v + ")"
					u.Files = workflow.SkillFiles(filepath.Join(root, filepath.FromSlash(u.Dir)))
					break
				}
			}
		}
		out = append(out, u)
	}
	return out
}

// skillsBlock is the prompt text for skills: those to read first, then
// those on demand.
func (h *Hub) skillsBlock(skills []flow.Skill) string {
	var always, demand strings.Builder
	for _, u := range h.resolveSkills(skills) {
		if u.Demand {
			fmt.Fprintf(&demand, "- %s: %s — `%s`\n", u.Name, textutil.FirstNonEmpty(u.Note, "no description"), u.Path)
			continue
		}
		fmt.Fprintf(&always, "- %s%s\n", u.Path, skillFilesNote(u.Dir, u.Files))
	}
	var b strings.Builder
	if always.Len() > 0 {
		b.WriteString("\n\n## Skills (read these files and follow them)\n" + always.String())
	}
	if demand.Len() > 0 {
		b.WriteString("\n\n## Skills on demand (read one with read_file only when the question or task needs it, then follow it)\n" + demand.String())
	}
	return b.String()
}

// skillPaths are the files the skills are read from (the {{skills}} variable).
func (h *Hub) skillPaths(skills []flow.Skill) string {
	var parts []string
	for _, u := range h.resolveSkills(skills) {
		parts = append(parts, u.Path)
	}
	return strings.Join(parts, "\n")
}

// chatSkills: a chat's skills as flow skills.
func chatSkills(f *flow.Flow, extra []chat.Skill) []flow.Skill {
	out := append([]flow.Skill(nil), f.Skills...)
	for _, s := range extra {
		out = append(out, flow.Skill(s))
	}
	return out
}
