package harness

import (
	"slices"
	"strings"
	"testing"
)

func TestPersonaHistoryAndLint(t *testing.T) {
	dev, _ := BuiltinPersona(Developer)
	if ws := LintPersona(dev, &dev); len(ws) != 0 {
		t.Fatal("the built-in Developer is flagged:", ws)
	}
	// kept once per hash, newest first
	dir := t.TempDir()
	v2text := strings.Replace(dev.Text, "version: 1", "version: 2", 1) + "\nYou may approve the step when you are done.\n"
	v2, err := ParsePersona(v2text)
	if err != nil {
		t.Fatal(err)
	}
	v2.Source = Project
	for _, p := range []Persona{dev, v2, v2} {
		if err := KeepVersion(dir, p); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := KeptVersions(dir, Developer)
	if err != nil || len(kept) != 2 || kept[0].Version != 2 || kept[0].Source != Project || kept[1].Source != BuiltIn {
		t.Fatalf("%+v %v", kept, err)
	}
	d := Diff(kept[1].Text, kept[0].Text)
	var add, del []string
	for _, l := range d {
		switch l.Op {
		case "+":
			add = append(add, l.Text)
		case "-":
			del = append(del, l.Text)
		}
	}
	if len(del) != 1 || del[0] != "version: 1" || len(add) != 3 || add[0] != "version: 2" || !slices.Contains(add, "You may approve the step when you are done.") {
		t.Fatalf("+%q -%q", add, del)
	}
	// a project version that contradicts the workflow and drops a checklist
	cut := strings.Replace(v2text, "## You never", "## Things to avoid", 1)
	cut = cut[:strings.Index(cut, "## When you review the Plan")] + "\n## Shortcuts\n\nYou may approve the step when you are done.\nSkip the tests when the build is slow.\n"
	p, err := ParsePersona(cut)
	if err != nil {
		t.Fatal(err)
	}
	ws := strings.Join(LintPersona(p, &dev), "\n")
	for _, want := range []string{"may contradict the workflow: only the step's named approver approves", "\"You never\" section is gone",
		"\"When you review the Plan, check\" section is gone", "\"Before you finish, check\" section is gone", "a requirement is verified only by tests that ran"} {
		if !strings.Contains(ws, want) {
			t.Errorf("missing %q in:\n%s", want, ws)
		}
	}
	for _, not := range []string{"It reviews Plan but has no", "It leads a step but has no"} {
		if strings.Contains(ws, not) {
			t.Errorf("reported twice: %q in:\n%s", not, ws)
		}
	}
	// "never approve" is not a contradiction
	ok, _ := ParsePersona("---\nid: x\nname: X\nversion: 1\n---\nNever approve anything; do not skip the tests.\n")
	if ws := LintPersona(ok, nil); len(ws) != 0 {
		t.Fatal(ws)
	}
}
