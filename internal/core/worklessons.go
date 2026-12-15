package core

// Lessons from a whole piece of work. A plan (or a migration guide in a
// knowledge base) often has fewer steps than the work took: the AI found
// and did the rest. The work's last check (Verify, Verify change, the last
// Verify slice or Compare, Feature's Verify) writes down what the next
// piece of work of the same kind should know: what the plan missed, what
// it took, what to check. They go into the project's lessons
// (slicelessons.go), the "Lessons learned" knowledge base, which the
// planning steps of the next work read (readsLessons). And for each
// knowledge base the work drew on, the gaps it found in that knowledge
// base go into an add-on page, lessons/addons/<id>.md, which a person
// adds to that knowledge base or not (KBAddons, AddKBAddon). The
// knowledge base's own documents are never changed.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/workflow"
)

const addonsDir = "addons" // in lessons/

// finalCheck: the steps that end a piece of work (for Verify slice and
// Compare, their run after the last slice).
func finalCheck(cmd string) bool {
	switch cmd {
	case workflow.BugCheckCmd, workflow.ChangeCheckCmd, workflow.SliceCheckCmd, workflow.CompareCmd, workflow.VerifyCmd:
		return true
	}
	return false
}

// readsLessons: the steps that get the lessons in their prompt: those
// that plan the work, and those that change code.
func readsLessons(cmd string) bool {
	switch cmd {
	case workflow.SliceCmd, workflow.FixCmd, workflow.ChangeDoCmd,
		workflow.ReproduceCmd, workflow.CauseCmd, workflow.ChangeSpecCmd, workflow.ChangePlanCmd,
		workflow.CharacterizeCmd, workflow.InventoryCmd, workflow.MapCmd, workflow.SlicesCmd,
		"/speckit.plan", "/speckit.tasks", "/speckit.implement":
		return true
	}
	return false
}

// writesLessons: the steps after which the lessons are indexed again.
func writesLessons(cmd string) bool {
	return cmd == workflow.SliceCmd || cmd == workflow.FixCmd || cmd == workflow.ChangeDoCmd || finalCheck(cmd)
}

// workLessons: what the work's last check writes, for the lessons at
// lessons (their path) and an add-on page per knowledge base in kbs.
func workLessons(lessons, kind string, kbs []KnowledgeBase) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Lessons for the next %s\nWhen this is the work's last check and it passed (VERIFIED, MATCH or FIXED), compare what was planned (the plan, tasks, inventory or mapping, and any guide from a knowledge base) with what the work actually took (the logs: slices-log.md, implement.md or fix.md; the fixes after failed checks; `git diff` since the work started). Add to %s (create it if missing) what the next %s should know from the start: a heading \"## %s: <the topic, in a few words>\", then \"- The plan missed:\" (steps or changes the work needed that were not planned, in the order they were needed), \"- What it took:\" (how each was done, as steps for any project on this stack: no class, file or customer names of this project), \"- Check next time:\" (what to look for or test earlier), \"- Applies to:\" (languages, frameworks and versions) and \"- Seen in:\" (this work's folder). When a lesson there says the same, add only a line to its \"Seen in\". When the work went as planned, add nothing.", kind, lessons, kind, titleCase(kind))
	if len(kbs) > 0 {
		b.WriteString("\n\nThis work drew on these knowledge bases; for each, when the work needed steps it does not have, or found it wrong or out of date, write its add-on page (create or extend it; leave it out when there is nothing to add):")
		for _, kb := range kbs {
			fmt.Fprintf(&b, "\n- %q: %s", kb.Name, addonPath(lessons, kb.ID))
		}
		b.WriteString("\nAn add-on page starts \"# Add-on to <the knowledge base's name>\", then a section per gap: what the knowledge base says (or that it says nothing), what the work found it takes, and the steps, in the knowledge base's own terms. A person reads it and adds it to the knowledge base. Never change the knowledge base's own files.")
	}
	return b.String()
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// addonPath: a knowledge base's add-on page, beside the lessons.
func addonPath(lessons, kbID string) string {
	return filepath.ToSlash(filepath.Join(filepath.Dir(lessons), addonsDir, kbID+".md"))
}

// workKind: what the open workflow's work is called in the lessons
// ("migration", "bug fix"…). Callers hold h.mu.
func (h *Hub) workKind() string {
	switch workflow.TrackOf(h.wf.ID) {
	case workflow.TrackBugfix:
		return "bug fix"
	case workflow.TrackChange:
		return "change to existing code"
	case workflow.TrackRefactor:
		return "refactoring"
	case workflow.TrackModernize:
		return "modernization"
	case workflow.TrackMigrate:
		return "migration"
	}
	return "feature"
}

// workLessonsFor: the lessons part of a final check's prompt ("" for
// the other steps). The knowledge bases are those the work's record says
// its steps drew on, besides the baseline's and the lessons' own.
func (h *Hub) workLessonsFor(root, project string, st workflow.Step, stepID string) string {
	if !finalCheck(st.Cmd) {
		return ""
	}
	h.mu.RLock()
	kind := h.workKind()
	h.mu.RUnlock()
	var rec string
	if h.harnessOn() {
		_, _, rec = h.recordFor(stepID)
	} else {
		rec = h.trackRecordPath(stepID)
	}
	own := []string{h.baselineKB(root, project), h.lessonsKB(root, project)}
	var kbs []KnowledgeBase
	if rec != "" {
		es, _ := harness.Read(rec)
		used := map[string]bool{}
		for _, e := range es {
			if e.Action == harness.Consulted && e.Item != "" {
				used[e.Item] = true
			}
		}
		for _, kb := range h.loadKBs(root) {
			if used[kb.ID] && !slices.Contains(own, kb.ID) {
				kbs = append(kbs, kb)
			}
		}
	}
	return workLessons(lessonsPath(project), kind, kbs)
}

// KBAddon is an add-on page the work wrote for a knowledge base.
type KBAddon struct {
	KB    string `json:"kb"`    // the knowledge base's id
	Name  string `json:"name"`  // and name
	Path  string `json:"path"`  // the page, from the workspace
	Added bool   `json:"added"` // a source of the knowledge base already
}

// KBAddons lists the open project's add-on pages, for knowledge bases
// that still exist.
func (h *Hub) KBAddons() ([]KBAddon, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	dir := filepath.Join(root, filepath.FromSlash(filepath.Dir(lessonsPath(project))), addonsDir)
	ents, _ := os.ReadDir(dir)
	kbs := map[string]KnowledgeBase{}
	for _, kb := range h.loadKBs(root) {
		kbs[kb.ID] = kb
	}
	out := []KBAddon{}
	for _, e := range ents {
		id, ok := strings.CutSuffix(e.Name(), ".md")
		kb, known := kbs[id]
		if !ok || e.IsDir() || !known {
			continue
		}
		p := addonPath(lessonsPath(project), id)
		a := KBAddon{KB: id, Name: kb.Name, Path: p}
		for _, s := range kb.Sources {
			if s.Kind == "file" && strings.Trim(filepath.ToSlash(s.Value), "/") == p {
				a.Added = true
			}
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// AddKBAddon adds a knowledge base's add-on page to it, as one more
// source, and indexes it again. Its other sources are kept as they are.
func (h *Hub) AddKBAddon(kbID string) error {
	as, err := h.KBAddons()
	if err != nil {
		return err
	}
	for _, a := range as {
		if a.KB != kbID {
			continue
		}
		if a.Added {
			return nil
		}
		root, _ := h.need()
		for _, kb := range h.loadKBs(root) {
			if kb.ID == kbID {
				kb.Sources = append(kb.Sources, KBSource{Kind: "file", Value: a.Path})
				if _, err := h.SaveKnowledgeBase(kb); err != nil {
					return err
				}
				_, err := h.IndexKnowledgeBase(kbID)
				return err
			}
		}
	}
	return errors.New("no add-on page for the knowledge base " + kbID)
}
