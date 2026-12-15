package core

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/flow"
)

// humanTaskFlow saves a flow of one human task whose result is the output.
func humanTaskFlow(t *testing.T, h *Hub, args map[string]string) {
	t.Helper()
	f := flow.New("signoff", "Sign-off")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "ask", Type: "tool", Tool: "builtin:human_task", Args: args, X: 200},
		flow.Node{ID: "out", Type: "output", Format: "json", Template: "{{input}}", X: 400})
	f.Edges = []flow.Edge{{From: "start", To: "ask"}, {From: "ask", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	for _, i := range h.ValidateFlow(*f) {
		if i.Level == "error" {
			t.Fatalf("issue: %+v", i)
		}
	}
}

// answerNext answers the next question request with answer.
func answerTask(t *testing.T, h *Hub, answer func(QuestionRequest) []builtin.Answer) {
	ch, unsub := h.Bus.Subscribe(64, nil)
	go func() {
		defer unsub()
		for e := range ch {
			if e.Type == "question.request" {
				for _, q := range h.PendingQuestions() {
					if q.ID == e.Str("id") {
						_ = h.AnswerQuestions(q.ID, answer(q), false)
					}
				}
				return
			}
		}
	}()
}

func TestHumanTaskApprovesWithAForm(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	humanTaskFlow(t, h, map[string]string{"title": "Sign off the release", "assignee": "Dana", "approval": "true",
		"fields": `[{"name":"risk","label":"Risk","options":["low","high"],"default":"low"},{"name":"ticket","label":"Change ticket"}]`})
	var asked QuestionRequest
	answerTask(t, h, func(q QuestionRequest) []builtin.Answer {
		asked = q
		return []builtin.Answer{{ID: "decision", Selected: []string{"Approve"}}, {ID: "risk", Selected: []string{"high"}},
			{ID: "ticket", Other: "CHG-42"}, {ID: "comment", Other: "fine by me"}}
	})
	st, err := h.RunFlow("signoff", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "done" || len(st.Outputs) != 1 {
		t.Fatalf("%s %s", st.Status, st.Error)
	}
	if asked.For != "Dana" || asked.Title != "Sign off the release" || len(asked.Questions) != 4 || asked.Questions[1].Recommended[0] != "low" {
		t.Fatalf("%+v", asked)
	}
	var r HumanTaskResult
	if err := json.Unmarshal([]byte(st.Outputs[0].Content), &r); err != nil {
		t.Fatal(err, st.Outputs[0].Content)
	}
	if r.Decision != "approved" || r.AnsweredBy != "Dana" || r.Fields["risk"] != "high" || r.Fields["ticket"] != "CHG-42" || r.Comment != "fine by me" {
		t.Fatalf("%+v", r)
	}
	// and it is in the audit record, in Dana's name
	v, _ := h.AuditRecord(AuditQuery{Kind: "flow"})
	if v.Total != 1 || v.Entries[0].Decision != "approved" || !strings.HasPrefix(v.Entries[0].Actor, "Dana") {
		t.Fatalf("%+v", v.Entries)
	}
}

func TestHumanTaskRejectionStopsTheFlow(t *testing.T) {
	usePolicy(t, "")
	h, _ := newHub(t)
	humanTaskFlow(t, h, map[string]string{"title": "Deploy?", "assignee": "Sam", "approval": "true"})
	answerTask(t, h, func(QuestionRequest) []builtin.Answer {
		return []builtin.Answer{{ID: "decision", Selected: []string{"Reject"}}, {ID: "comment", Other: "not on a Friday"}}
	})
	st, _ := h.RunFlow("signoff", FlowRunOptions{Review: "none"})
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "failed" || !strings.Contains(st.Error+stepErrors(st), "rejected by Sam: not on a Friday") {
		t.Fatalf("%s %s %s", st.Status, st.Error, stepErrors(st))
	}
}

func TestHumanTaskTimesOutToDefaults(t *testing.T) {
	usePolicy(t, "")
	old := humanTaskMinute
	humanTaskMinute = 50 * time.Millisecond
	t.Cleanup(func() { humanTaskMinute = old })
	h, _ := newHub(t)
	humanTaskFlow(t, h, map[string]string{"title": "Pick a size", "timeout_minutes": "1",
		"fields": `[{"name":"size","options":["S","M","L"],"default":"M"}]`})
	st, _ := h.RunFlow("signoff", FlowRunOptions{Review: "none"})
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Status != "done" || !strings.Contains(st.Outputs[0].Content, `"answered_by": "nobody"`) || !strings.Contains(st.Outputs[0].Content, `"size": "M"`) {
		t.Fatalf("%s %s %+v", st.Status, st.Error, st.Outputs)
	}
}

func TestHumanTaskChecksItsFields(t *testing.T) {
	for _, bad := range []string{`[{"name":"1x"}]`, `[{"name":"a","options":["only"]}]`, `[{"name":"a","options":["x","y"],"default":"z"}]`, `[{"name":"comment"}]`, `nope`} {
		if _, err := parseHumanFields(bad); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
	if d := stepTimeout(FlowRunOptions{}, &flow.Node{Type: "tool", Tool: "builtin:human_task"}); d < 7*24*time.Hour {
		t.Fatal(d)
	}
}
