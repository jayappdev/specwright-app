package core

// Open questions in the existing-project tracks. Feature has its Clarify
// step; the other tracks ask where the question comes up: the step asks
// the person with ask_user while it runs (the guides say so, askFirst),
// and a question nobody answered stays in its document as
// [NEEDS CLARIFICATION: …]. Those are this file's open questions: the step
// shows them with a box for each answer, the answers rerun the step, and
// Autopilot does not go past a step that has any.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

// questionDocs: the document of a step that can leave open questions.
var questionDocs = map[string]string{
	workflow.ChangeSpecCmd: "change.md",
	workflow.MapCmd:        "mapping.md",
	workflow.InventoryCmd:  "inventory.md",
	workflow.ReproduceCmd:  "repro.md",
}

// askFirst: how a step that can leave open questions asks them.
const askFirst = `Questions: when something only the person can decide is unclear, ask them with Workflow Studio's ask_user tool before you write (agentbridge-ask_user in GitHub Copilot, mcp__agentbridge__ask_user in Claude Code; not an ask_user of the agent's own, which cannot reach the person here; when none is among your tools, find_tools or extension_managed reach it by the name ask_user): at most 5, highest impact first, each with the options you see and your recommended answer, and if_no_answer "fail". Record each answer under "## Decisions" (the question, the answer, and who answered). A question still without an answer (nobody answered in time) goes where it applies as [NEEDS CLARIFICATION: <the question; the options>], and again under "## Open questions": never guess it into the document. Workflow Studio shows these to the person and does not go on until they are answered.`

// OpenQuestions is what a step's document still asks the person.
type OpenQuestions struct {
	Doc       string   `json:"doc,omitempty"` // its path, from the workspace
	Questions []string `json:"questions"`
}

var needsRE = regexp.MustCompile(`(?i)\[NEEDS CLARIFICATION\s*:?\s*([^\]]*)\]`)

// openQuestionsIn lists the [NEEDS CLARIFICATION] markers of a document,
// each once: the marker's own text, or else the line it is on.
func openQuestionsIn(md string) []string {
	out, seen := []string{}, map[string]bool{}
	for _, line := range strings.Split(md, "\n") {
		for _, m := range needsRE.FindAllStringSubmatch(line, -1) {
			q := strings.TrimSpace(m[1])
			if q == "" {
				q = strings.TrimSpace(needsRE.ReplaceAllString(line, ""))
				q = strings.TrimSpace(strings.TrimLeft(q, "-*>#0123456789. "))
			}
			if q == "" {
				q = "(a question with no text)"
			}
			if k := strings.ToLower(q); !seen[k] {
				seen[k] = true
				out = append(out, q)
			}
		}
	}
	return out
}

// stepQuestionDoc is the document stepID writes that can hold open
// questions, in the work under way ("" when it has none).
func (h *Hub) stepQuestionDoc(stepID string) (abs, rel string) {
	dir, root := h.specDir(), h.Root()
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.wf == nil {
		return "", ""
	}
	i := h.wf.Index(stepID)
	t := workflow.TrackByID(workflow.TrackOf(h.wf.ID))
	if i < 0 || t == nil {
		return "", ""
	}
	name := questionDocs[h.wf.Steps[i].Cmd]
	if name == "" {
		return "", ""
	}
	cur := currentWork(dir, t.Folder)
	if cur == "" {
		return "", ""
	}
	abs = filepath.Join(dir, t.Folder, cur, name)
	if r, err := filepath.Rel(root, abs); err == nil {
		rel = filepath.ToSlash(r)
	}
	return abs, rel
}

// OpenQuestionsOf lists the open questions stepID's document still has.
func (h *Hub) OpenQuestionsOf(stepID string) (OpenQuestions, error) {
	if _, err := h.need(); err != nil {
		return OpenQuestions{Questions: []string{}}, err
	}
	abs, rel := h.stepQuestionDoc(stepID)
	if abs == "" {
		return OpenQuestions{Questions: []string{}}, nil
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return OpenQuestions{Doc: rel, Questions: []string{}}, nil
	}
	return OpenQuestions{Doc: rel, Questions: openQuestionsIn(string(b))}, nil
}

// QuestionAnswer is a person's answer to one open question.
type QuestionAnswer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// answersFeedback: the answers as the step's feedback.
func answersFeedback(doc string, as []QuestionAnswer) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The person answered open questions in %s. Put each answer where its [NEEDS CLARIFICATION] marker is (as a requirement, a mapping or a decision), remove the markers it settles, record it under \"## Decisions\" (answered by the person), and drop it from \"## Open questions\". Change nothing else.\n", textutil.FirstNonEmpty(doc, "the document"))
	n := 0
	for _, a := range as {
		if q, ans := strings.TrimSpace(a.Question), strings.TrimSpace(a.Answer); q != "" && ans != "" {
			n++
			fmt.Fprintf(&b, "%d. %s\n   Answer: %s\n", n, q, ans)
		}
	}
	if n == 0 {
		return ""
	}
	return b.String()
}

// AnswerOpenQuestions sends a person's answers to stepID's open
// questions: through the approval gate when it waits there (as Request
// changes), else by running the step again with them. Returns the run id.
func (h *Hub) AnswerOpenQuestions(stepID string, answers []QuestionAnswer) (string, error) {
	if _, err := h.need(); err != nil {
		return "", err
	}
	_, rel := h.stepQuestionDoc(stepID)
	fb := answersFeedback(rel, answers)
	if fb == "" {
		return "", errors.New("write an answer to at least one question")
	}
	h.mu.RLock()
	i := h.wf.Index(stepID)
	status, last := "", ""
	if i >= 0 {
		status, last = h.wf.Steps[i].Status, h.wf.Steps[i].LastRun
	}
	h.mu.RUnlock()
	if i < 0 {
		return "", fmt.Errorf("no step %q", stepID)
	}
	var es []harness.Entry
	for _, a := range answers {
		if strings.TrimSpace(a.Answer) != "" {
			es = append(es, harness.Entry{Step: stepID, Person: h.me(), Action: harness.Answered, Doc: rel,
				Description: strings.TrimSpace(a.Question) + " → " + strings.TrimSpace(a.Answer)})
		}
	}
	h.recordTrackEntries(stepID, es...) // the work's record (workrecord.go)
	if status == "paused" && last != "" {
		return last, h.Decide(last, "changes", fb)
	}
	return h.runStep(stepID, fb)
}

// autopilotHeld: Autopilot does not start the step after stepID while
// stepID's document has open questions; it says why.
func (h *Hub) autopilotHeld(stepID string) bool {
	q, _ := h.OpenQuestionsOf(stepID)
	if len(q.Questions) == 0 {
		return false
	}
	s := "s"
	if len(q.Questions) == 1 {
		s = ""
	}
	h.Bus.Publish(bus.Event{Type: "autopilot.stopped", Step: stepID,
		Summary: fmt.Sprintf("Autopilot stopped: %d open question%s in %s. Answer them on the step to go on.", len(q.Questions), s, textutil.FirstNonEmpty(q.Doc, "the step's document"))})
	_ = h.desktopNotify("Workflow Studio has questions for you", fmt.Sprintf("%d open question%s before the next step", len(q.Questions), s), "")
	return true
}
