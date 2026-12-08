package harness

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	e := func(action, hash string) Entry { return Entry{Doc: "spec.md", Action: action, Hash: hash} }
	es := []Entry{e(Created, "a"), e(Changed, "b"), e(Changed, "b"), e(Approved, "b")}
	d := DocOf(es, "spec.md")
	if d.Version != "1.0" || d.ApprovedVersion != "1.0" || d.Stale {
		t.Fatalf("%+v", d)
	}
	es = append(es, e(Changed, "c"))
	if d = DocOf(es, "spec.md"); d.Version != "1.1" || !d.Stale || ApprovalVersion(d) != "1.1" || NextVersion(d) != "1.2" {
		t.Fatalf("%+v", d)
	}
	es = append(es, e(Approved, "c"), e(Changed, "d"), e(Changed, "e"))
	if d = DocOf(es, "spec.md"); d.Version != "1.3" || d.ApprovedVersion != "1.1" {
		t.Fatalf("%+v", d)
	}
	// an item's entries and other documents do not count
	if d := DocOf(append(es, Entry{Doc: "spec.md", Item: "FR-001", Action: Changed, Hash: "z"}, Entry{Doc: "plan.md", Action: Created, Hash: "p"}), "spec.md"); d.Version != "1.3" {
		t.Fatalf("%+v", d)
	}
	if d := DocOf(nil, "spec.md"); d.Version != "" || ApprovalVersion(d) != "1.0" || NextVersion(d) != "0.1" {
		t.Fatalf("%+v", d)
	}
}

func TestDocHashAndControl(t *testing.T) {
	doc := "# Tasks\n\n- [ ] T001 Build it\n- [ ] T002 Test it\n"
	ticked := "# Tasks\n\n- [X] T001 Build it\n-  [x] T002 Test it\n"
	if DocHash(doc) != DocHash(strings.Replace(ticked, "-  [x]", "- [x]", 1)) {
		t.Fatal("ticking a task changed the hash")
	}
	if DocHash(doc) == DocHash(doc+"- [ ] T003 More\n") {
		t.Fatal("a new task did not change the hash")
	}
	es := []Entry{{Doc: "tasks.md", Action: Created, Hash: "a"}, {Doc: "tasks.md", Action: Approved, Hash: "a", Persona: Developer, Person: "Dee", Responsible: []string{"Dev One", "Dev Two"}, Description: "ok | fine"}}
	withTable := WithControl(doc, ControlTable(es, "tasks.md"))
	if !strings.Contains(withTable, "| 1.0 | ") || !strings.Contains(withTable, "| Developer | Dev One, Dev Two | Dee | ok \\| fine |") {
		t.Fatal(withTable)
	}
	if DocHash(withTable) != DocHash(doc) {
		t.Fatal("the control table changed the hash")
	}
	// replaced, not added twice; a section after it is kept
	again := WithControl(withTable+"\n## Notes\n\nkeep\n", ControlTable(es, "tasks.md"))
	if strings.Count(again, "## Document control") != 1 || !strings.Contains(again, "## Notes\n\nkeep") {
		t.Fatal(again)
	}
}

func TestPeopleAndRecord(t *testing.T) {
	dir := t.TempDir()
	ps, name := AddPerson(nil, "  Ada   Arch ", Architect)
	ps, _ = AddPerson(ps, "ada arch", Developer)
	ps, _ = AddPerson(ps, "Bob", "")
	if name != "Ada Arch" || len(ps) != 2 || strings.Join(ps[0].Roles, ",") != "architect,developer" {
		t.Fatalf("%+v", ps)
	}
	if err := SavePeople(dir, append(ps, Person{Name: "ADA ARCH"})); err == nil {
		t.Fatal("a name listed twice")
	}
	if err := SavePeople(dir, append(ps, Person{Name: "Cy", Roles: []string{"chef"}})); err != nil {
		t.Fatal(err)
	}
	got, _ := LoadPeople(dir)
	if len(got) != 3 || got[2].Name != "Cy" || len(got[2].Roles) != 0 {
		t.Fatalf("%+v", got)
	}
	rec := filepath.Join(dir, "specs", "001-x", FileName)
	if err := Append(rec, Entry{Step: "plan", Action: Assigned, Responsible: []string{"Ada Arch"}, Approver: "Bob"}, Entry{Step: "plan", Action: Assigned, Responsible: []string{"Cy"}, Approver: "Ada Arch"}); err != nil {
		t.Fatal(err)
	}
	es, err := Read(rec)
	if err != nil || len(es) != 2 || es[0].At.IsZero() {
		t.Fatal(es, err)
	}
	if a := AssignmentOf(es, "plan"); a.Approver != "Ada Arch" || strings.Join(a.Responsible, ",") != "Cy" {
		t.Fatalf("%+v", a)
	}
	if r, ok := Rule("speckit.plan"); !ok || r.Lead != Architect || r.Doc != "plan.md" || StepOfDoc("tasks.md") != "tasks" {
		t.Fatalf("%+v", r)
	}
}
