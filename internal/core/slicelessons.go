package core

// Lessons learned: when a slice that failed its check is fixed (Next
// slice, "fix"), the agent writes what it learned as a generic lesson in
// <project>/lessons/lessons.md: the symptom, the cause and the fix, in
// steps that apply to other projects too; a piece of work's last check
// adds what its plan missed (worklessons.go). The app indexes the folder
// as the knowledge base "Lessons learned", and the planning steps and the
// steps that change code (readsLessons) get the lessons a search for
// their work finds, so what was found once is not searched for again.

import (
	"path/filepath"
	"strings"

	"workflowstudio/internal/workflow"
)

const (
	lessonsDir  = "lessons"
	lessonsFile = "lessons.md"
)

// lessonsKBName is the knowledge base of a project's lessons.
func lessonsKBName(project string) string {
	if project == "" {
		return "Lessons learned"
	}
	return "Lessons learned: " + project
}

// lessonsPath is where a project's lessons are written, from the root.
func lessonsPath(project string) string {
	return filepath.ToSlash(filepath.Join(project, lessonsDir, lessonsFile))
}

// writeLesson: how the agent writes a lesson once a failed slice passes.
func writeLesson(path string) string {
	return "Once it passes, add what you learned to " + path + " (create it if missing), so the next slice or change does not have to find it again: a heading \"## <the problem, in a few words>\", then \"- Symptom:\" (the error or failure as the build or test showed it, its key line), \"- Cause:\", \"- Fix:\" (the steps, in order, written for any project on this stack: no class, file or customer names of this project), \"- Applies to:\" (the languages, frameworks and versions, e.g. Java 25, Spring Boot 3, Maven 3.9) and \"- Seen in:\" (this work's folder and slice). When the same lesson is there already, add only a line to its \"Seen in\". Keep it short; a lesson that only says \"fixed the code\" teaches nothing, so leave it out."
}

// lessonsKB is the id of the project's lessons knowledge base ("" when
// there is none yet).
func (h *Hub) lessonsKB(root, project string) string {
	src := filepath.ToSlash(filepath.Join(project, lessonsDir))
	for _, k := range h.loadKBs(root) {
		for _, s := range k.Sources {
			if s.Kind == "folder" && strings.Trim(s.Value, "/") == src {
				return k.ID
			}
		}
	}
	return ""
}

// indexLessons makes (once) and indexes the lessons knowledge base, after
// a step that may have written a lesson. Quietly does nothing when there
// is no lesson yet.
func (h *Hub) indexLessons() {
	root, err := h.need()
	if err != nil {
		return
	}
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	if !fileExists(filepath.Join(root, filepath.FromSlash(lessonsPath(project)))) {
		return
	}
	id := h.lessonsKB(root, project)
	if id == "" {
		kb, err := h.SaveKnowledgeBase(KnowledgeBase{
			Name:    lessonsKBName(project),
			Desc:    "What earlier work taught: fixes (a symptom, its cause and the steps that fixed it) and what plans missed (the steps a piece of work needed that were not planned, and what to check next time), for the stack each applies to. Written when a failed slice is fixed and when a piece of work passes its last check; the planning steps and the steps that change code search it first.",
			Sources: []KBSource{{Kind: "folder", Value: filepath.ToSlash(filepath.Join(project, lessonsDir))}},
		})
		if err != nil {
			return
		}
		id = kb.ID
	}
	_, _ = h.IndexKnowledgeBase(id)
}

// lessonsBrief is what the lessons say about a step's work, for its
// prompt: for Next slice the slice it works on, for the others their
// input and the kind of work ("" when there is nothing to say). Which
// steps get them: readsLessons (worklessons.go).
func (h *Hub) lessonsBrief(root, project string, st workflow.Step) string {
	if !readsLessons(st.Cmd) {
		return ""
	}
	id := h.lessonsKB(root, project)
	if id == "" {
		return ""
	}
	q := strings.TrimSpace(st.Input)
	if st.Cmd == workflow.SliceCmd {
		if p, err := h.SliceProgress(); err == nil && p.Work != nil {
			q = p.Work.Name + " " + p.Work.Detail
		}
	}
	if q == "" {
		q = st.Title
	}
	h.mu.RLock()
	if h.wf != nil {
		q += " " + h.workKind() // worklessons.go
	}
	h.mu.RUnlock()
	b, err := h.KnowledgeBrief([]string{id}, q)
	if err != nil || strings.TrimSpace(b) == "" {
		return ""
	}
	return "Lessons learned in earlier work that may apply (found by searching " + lessonsPath(project) + "): a step an earlier plan missed belongs in this plan from the start; use a fix when its symptom matches:\n" + b
}
