package core

import (
	"context"
	"slices"
	"strings"
	"testing"

	"workflowstudio/internal/features"
)

// A build without dashboards or knowledge base creation gives agents none
// of their tools, and refuses them by name.
func TestEditionToolsOff(t *testing.T) {
	h, _ := newHub(t)
	names := func() (out []string) {
		for _, b := range h.Builtins() {
			out = append(out, b.Name)
		}
		return out
	}
	if !slices.Contains(names(), "dashboard_edit") || !slices.Contains(names(), "save_knowledge") {
		t.Fatal("every feature: every tool")
	}
	defer features.SetForTest([]string{features.Chats})()
	got := names()
	for _, n := range []string{"dashboard_edit", "dashboard_data", "dashboard_design", "dashboard_snapshot", "save_knowledge"} {
		if slices.Contains(got, n) {
			t.Errorf("%s is listed in a build without its feature", n)
		}
	}
	if !slices.Contains(got, "search_knowledge") || !slices.Contains(got, "dashboard") {
		t.Fatal("searching knowledge and the HTML dashboard page are in every build")
	}
	if _, err := h.RunBuiltin(context.Background(), "dashboard_edit", map[string]any{}); !features.IsOff(err) {
		t.Fatal(err)
	}
}

// The wizard does not make a dashboard, or tell the AI to publish for one,
// in a build without dashboards.
func TestWizardIntentDashboardOff(t *testing.T) {
	defer features.SetForTest([]string{features.Automate})()
	h, s := designHub(t)
	s.replies = []string{wizUnderstand1}
	ws, err := h.WizardStartWith("Show the quality gate's blockers", "", WizIntent{Often: "many", Dashboard: true, Chat: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.prompts[0], "results on a dashboard") {
		t.Fatalf("the AI is not told about a dashboard:\n%s", s.prompts[0])
	}
	s.replies = []string{wizDraftPublishes}
	if ws, err = h.WizardDraft(ws.ID, 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.WizardApply(ws.ID, ws.Drafts[0].ID, "Gate blockers"); err != nil {
		t.Fatal(err)
	}
	ws, _ = h.WizardLoad(ws.ID)
	if a := ws.Applied[0]; a.Dashboard != "" || a.Chat != "" {
		t.Fatalf("no dashboard or Chatflow: %+v", a)
	}
}
