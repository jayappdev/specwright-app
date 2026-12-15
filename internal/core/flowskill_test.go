package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
)

func TestPublishFlowSkill(t *testing.T) {
	usePolicy(t, "")
	h, ws := newHub(t)
	f := flow.New("release-notes", "Release notes")
	f.Description = "Writes the release notes for a version."
	f.Inputs = []flow.Input{{Name: "version", Label: "Version", Type: "text", Required: true}, {Name: "tone", Label: "Tone", Type: "choice", Options: []string{"plain", "fun"}, Default: "plain"},
		{Name: "token", Label: "Token", Type: "secret"}}
	f.Nodes = append(f.Nodes, flow.Node{ID: "out", Type: "output", Title: "Notes", Format: "md", Template: "v{{inputs.version}}", X: 300})
	f.Edges = []flow.Edge{{From: "start", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	r, err := h.PublishFlowSkill("release-notes")
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "flow-release-notes" || len(r.Paths) != 2 {
		t.Fatalf("published: %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(ws, ".claude", "skills", "flow-release-notes", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"name: flow-release-notes", `description: "Run the Workflow Studio flow \"Release notes\"`, "-flow release-notes -input 'version=<version>' -input tone=plain -approve stop -json",
		"| `token` |", "never put it on the command line", "**Notes** (md)", "run_flow"} {
		if !strings.Contains(s, want) {
			t.Errorf("SKILL.md lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "-input token") {
		t.Error("a secret input is on the command line")
	}

	// a skill someone else wrote is never replaced
	other := filepath.Join(ws, ".github", "skills", "flow-other", "SKILL.md")
	_ = os.MkdirAll(filepath.Dir(other), 0o755)
	_ = os.WriteFile(other, []byte("mine"), 0o644)
	g := flow.New("other", "Other")
	if _, err := h.SaveFlow(*g); err != nil {
		t.Fatal(err)
	}
	if _, err := h.PublishFlowSkill("other"); err == nil {
		t.Error("replaced a skill Workflow Studio did not write")
	}

	r, err = h.RemoveFlowSkill("release-notes")
	if err != nil || len(r.Paths) != 0 {
		t.Fatalf("remove: %+v %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".claude", "skills", "flow-release-notes")); !os.IsNotExist(err) {
		t.Error("the empty skill folder stayed")
	}
}
