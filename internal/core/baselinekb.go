package core

import (
	"path/filepath"
	"strings"

	"workflowstudio/internal/workflow"
)

// The baseline as a knowledge base: once Discover (or a verified change)
// has written <project>/baseline/, the app indexes it as the knowledge base
// "Baseline: <project>". Every later track step then gets the passages a
// search for its input finds there (knowledge first, knowledgebrief.go):
// the requirements and conventions it touches, without reading the whole
// baseline or the code again.

// baselineKBName is the knowledge base of a project's baseline.
func baselineKBName(project string) string {
	if project == "" {
		return "Baseline"
	}
	return "Baseline: " + project
}

// baselineKB is the id of the project's baseline knowledge base ("" when
// there is none yet).
func (h *Hub) baselineKB(root, project string) string {
	src := filepath.ToSlash(filepath.Join(project, baselineDir))
	for _, k := range h.loadKBs(root) {
		for _, s := range k.Sources {
			if s.Kind == "folder" && strings.Trim(s.Value, "/") == src {
				return k.ID
			}
		}
	}
	return ""
}

// indexBaseline makes (once) and indexes the project's baseline knowledge
// base, after a step that writes the baseline. Quietly does nothing when
// there is no baseline.
func (h *Hub) indexBaseline() {
	root, err := h.need()
	if err != nil {
		return
	}
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	if !fileExists(filepath.Join(root, filepath.FromSlash(project), baselineDir, "requirements.md")) {
		return
	}
	id := h.baselineKB(root, project)
	if id == "" {
		kb, err := h.SaveKnowledgeBase(KnowledgeBase{
			Name:    baselineKBName(project),
			Desc:    "The project as it is now: what it does (requirements EX-…, with their code and tests), its modules, build and test commands, risky areas and conventions. Written by Discover, kept up to date by each verified change.",
			Sources: []KBSource{{Kind: "folder", Value: filepath.ToSlash(filepath.Join(project, baselineDir))}},
		})
		if err != nil {
			return
		}
		id = kb.ID
	}
	_, _ = h.IndexKnowledgeBase(id)
}

// baselineBrief is what the baseline says about a track step's input, for
// its prompt ("" for Discover itself, or when there is no indexed
// baseline yet).
func (h *Hub) baselineBrief(root, project string, st workflow.Step) string {
	if !workflow.IsTrackCmd(st.Cmd) || st.Cmd == workflow.DiscoverCmd {
		return ""
	}
	id := h.baselineKB(root, project)
	if id == "" {
		return ""
	}
	q := strings.TrimSpace(st.Input)
	if q == "" {
		q = st.Title
	}
	b, err := h.KnowledgeBrief([]string{id}, q)
	if err != nil || strings.TrimSpace(b) == "" {
		return ""
	}
	return "What the baseline says about this (found by searching it; read the files for the rest):\n" + b
}

// writesBaseline: the steps after which the baseline is indexed again:
// Discover, and the checks that end a piece of work (worklessons.go).
func writesBaseline(cmd string) bool {
	return cmd == workflow.DiscoverCmd || finalCheck(cmd)
}
