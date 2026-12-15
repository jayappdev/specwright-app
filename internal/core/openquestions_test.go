package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/workflow"
)

func TestOpenQuestionsIn(t *testing.T) {
	md := `# Change
- CH-001 When an order is paid, the system shall take store credit first. [NEEDS CLARIFICATION: Can credit pay part of the order? Options: yes; no]
- CH-002 The system shall show the credit in [NEEDS CLARIFICATION: which currency? EUR or the order's]
## Open questions
1. Can credit pay part of the order? Options: yes; no [needs clarification: can credit pay part of the order? options: yes; no]
- Refunds go back to the card [NEEDS CLARIFICATION]
## Decisions
- Credit expires after a year (answered by the person)`
	want := []string{
		"Can credit pay part of the order? Options: yes; no",
		"which currency? EUR or the order's",
		"Refunds go back to the card",
	}
	if got := openQuestionsIn(md); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if got := openQuestionsIn("# Mapping\nAll settled."); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestAnswersFeedback(t *testing.T) {
	fb := answersFeedback("changes/001-credit/change.md", []QuestionAnswer{
		{Question: "Which currency?", Answer: "EUR"},
		{Question: "Partial payments?", Answer: "  "}, // not answered: left out
	})
	if !strings.Contains(fb, "changes/001-credit/change.md") || !strings.Contains(fb, "1. Which currency?\n   Answer: EUR") || strings.Contains(fb, "Partial") {
		t.Fatal(fb)
	}
	if answersFeedback("x.md", []QuestionAnswer{{Question: "q", Answer: ""}}) != "" {
		t.Fatal("no answers, no feedback")
	}
}

// The steps that can leave questions are told to ask with ask_user, and
// the others are not.
func TestQuestionStepsAsk(t *testing.T) {
	_, ws := newHub(t)
	for _, tr := range workflow.Tracks {
		for _, s := range tr.Steps {
			g := trackGuide(ws, "", tr.ID, s.Cmd)
			asks := strings.Contains(g, "ask_user")
			if want := questionDocs[s.Cmd] != ""; asks != want {
				t.Fatalf("%s %s: asks %v", tr.ID, s.Cmd, asks)
			}
		}
	}
}

// A step's open questions: listed from its document in the work under
// way, they hold Autopilot, and the answers go to the step: through its
// gate when it waits there, else by running it again.
func TestOpenQuestionsOfAStep(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	if q, err := h.OpenQuestionsOf("specify"); err != nil || len(q.Questions) != 0 {
		t.Fatal("no work yet", q, err)
	}
	doc := filepath.Join(ws, "changes", "001-credit", "change.md")
	_ = os.MkdirAll(filepath.Dir(doc), 0o755)
	if err := os.WriteFile(doc, []byte("- CH-001 [NEEDS CLARIFICATION: Which currency? EUR or the order's]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	q, err := h.OpenQuestionsOf("specify")
	if err != nil || q.Doc != "changes/001-credit/change.md" || len(q.Questions) != 1 {
		t.Fatal(q, err)
	}
	if q, _ := h.OpenQuestionsOf("plan"); len(q.Questions) != 0 {
		t.Fatal("Plan leaves no questions", q)
	}

	ch, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	if !h.autopilotHeld("specify") || h.autopilotHeld("discover") {
		t.Fatal("Autopilot holds after a step with open questions only")
	}
	if e := <-ch; e.Type != "autopilot.stopped" || !strings.Contains(e.Summary, "1 open question in changes/001-credit/change.md") {
		t.Fatal(e)
	}

	if _, err := h.AnswerOpenQuestions("specify", []QuestionAnswer{{Question: "Which currency?"}}); err == nil {
		t.Fatal("no answer written")
	}
	h.mu.Lock()
	h.wf.Steps[h.wf.Index("discover")].Status = "done"
	h.mu.Unlock()
	setInput(t, h, "specify", "Pay with store credit")
	answers := []QuestionAnswer{{Question: "Which currency?", Answer: "EUR"}}
	prompted := func(id string) {
		t.Helper()
		e := waitFor(t, ch, id, "prompt.compose")
		for !strings.Contains(promptOf(e), "Answer: EUR") {
			e = waitFor(t, ch, id, "prompt.compose")
		}
	}
	// not running: the step runs again with the answers
	id, err := h.AnswerOpenQuestions("specify", answers)
	if err != nil {
		t.Fatal(err)
	}
	prompted(id)
	waitFor(t, ch, id, "gate.wait")
	// waiting at its gate: the answers are its requested changes
	if again, err := h.AnswerOpenQuestions("specify", answers); err != nil || again != id {
		t.Fatal(again, err)
	}
	prompted(id)
	_ = h.CancelRun(id)
	waitFor(t, ch, id, "run.end")
}

func promptOf(e bus.Event) string {
	s, _ := e.Data["prompt"].(string)
	return s
}
