package trace

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

const planDoc = `# Implementation Plan: Alerts

## Technical Context

Go.

## Design Elements

### DES-001: Price watcher

- **Kind**: component
- **Satisfies**: FR-001, FR-002
- **Where**: src/alerts/watcher.go

### DES-002 — Alert store

- **Kind**: entity
- **Satisfies**: FR-003
- **Rationale**: keeps 30 days, as FR-009 once said

### DES-003: Retry decision

- **Kind**: decision
- **Rationale**: none yet
`

const tasksDoc = `# Tasks: Alerts

## Phase 1: Setup

- [X] T001 Create project structure per implementation plan

## Phase 3: User Story 1 - Get alerts (Priority: P1)

### Tests for User Story 1

- [x] T010 [P] [US1] [FR-001] Contract test for the watcher in tests/contract/watcher_test.go

### Implementation for User Story 1

- [ ] T012 [US1] [DES-001] Implement the watcher in src/alerts/watcher.go
- [ ] T013 [US1] Add logging
- [ ] T014 [US1] [FR-007] Something for a requirement that is gone
`

func TestLinksAndCoverage(t *testing.T) {
	ds := Designs(Doc{Name: "plan.md", Text: planDoc, Sections: Split("plan.md", planDoc)})
	if len(ds) != 3 || ds[0].ID != "DES-001" || ds[0].Title != "Price watcher" || strings.Join(ds[0].Links, ",") != "FR-001,FR-002" ||
		ds[1].Title != "Alert store" || strings.Join(ds[1].Links, ",") != "FR-003" || len(ds[2].Links) != 0 || ds[0].Section != "plan.md › Implementation Plan: Alerts › Design Elements › DES-001: Price watcher" {
		t.Fatalf("%+v", ds)
	}
	ts := Tasks(Doc{Name: "tasks.md", Text: tasksDoc, Sections: Split("tasks.md", tasksDoc)})
	if len(ts) != 5 || !ts[0].Done || ts[0].Phase != "Phase 1: Setup" || !ts[1].Done || !ts[1].Test || strings.Join(ts[1].Links, ",") != "FR-001" ||
		ts[2].Test || strings.Join(ts[2].Links, ",") != "DES-001" || ts[2].Text != "Implement the watcher in src/alerts/watcher.go" {
		t.Fatalf("%+v", ts)
	}

	reqs := []Item{
		{ID: "FR-001", Kind: "requirement", Text: "WHEN a price moves, THE SYSTEM SHALL alert."},
		{ID: "FR-002", Kind: "requirement", Text: "THE SYSTEM SHALL batch alerts."},
		{ID: "FR-003", Kind: "requirement", Text: "THE SYSTEM SHALL keep alerts for 30 days."},
		{ID: "FR-004", Kind: "requirement", Text: "THE SYSTEM SHALL export alerts."},
		{ID: "FR-007", Kind: "requirement", Text: "gone", Removed: time.Now()},
	}
	all := append(append(reqs, ds...), ts...)

	// before a plan, nothing is missing a design
	if m := Trace(reqs, false, false); len(m.Gaps) != 0 || m.Rows[0].Status != "specified" {
		t.Fatalf("%+v", m)
	}
	m := Trace(all, true, true)
	rows := map[string]Row{}
	for _, r := range m.Rows {
		rows[r.ID] = r
	}
	// FR-001: designed by DES-001, built by T010 (its tag) and T012 (through DES-001), tested by T010
	if r := rows["FR-001"]; strings.Join(r.Design, ",") != "DES-001" || strings.Join(r.Tasks, ",") != "T010,T012" || r.TasksDone != 1 || strings.Join(r.Tests, ",") != "T010" || r.Status != "building" {
		t.Fatalf("%+v", r)
	}
	if r := rows["FR-002"]; strings.Join(r.Tasks, ",") != "T012" || r.Status != "planned" {
		t.Fatalf("%+v", r)
	}
	if r := rows["FR-004"]; r.Status != "specified" || len(m.Rows) != 4 {
		t.Fatalf("%+v", m.Rows)
	}
	var codes []string
	for _, g := range m.Gaps {
		codes = append(codes, g.Code+":"+g.ID)
	}
	got := strings.Join(codes, " ")
	for _, want := range []string{"design-untraced:DES-003", "task-untraced:T013", "removed-linked:T014", "no-design:FR-004", "no-tasks:FR-003", "no-test:FR-002", "no-tasks:FR-004"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "T001") || strings.Contains(got, "no-test:FR-001") || strings.Contains(got, "dangling") {
		t.Errorf("setup tasks, tested requirements and FR-009 in a rationale are fine: %s", got)
	}
	if m.Designs != 3 || m.Tasks != 5 || m.TasksDone != 2 || m.Untraced != 1 {
		t.Fatalf("%+v", m)
	}
	md := m.Markdown("002-alerts")
	if !strings.Contains(md, "| **FR-001** WHEN a price moves, THE SYSTEM SHALL alert. | building | DES-001 | T010, T012 (1/2 done) | T010 (0/1 verified) | — |") || !strings.Contains(md, "## Gaps") {
		t.Fatal(md)
	}
	if csv := m.CSV(); !strings.HasPrefix(csv, "requirement,text,") || !strings.Contains(csv, "FR-001,\"WHEN a price moves, THE SYSTEM SHALL alert.\",,building,,DES-001,T010 T012,1,T010,0,") {
		t.Fatal(csv)
	}
	// code links and verified tests: FR-001 is verified once its tasks are done and its test reported verified
	for i := range all {
		switch all[i].ID {
		case "T010":
			all[i].Phases = map[string]*Phase{"implement": {State: Done, Verified: true}}
			all[i].Code = []string{"tests/contract/watcher_test.go"}
		case "T012":
			all[i].Done = true
			all[i].Code = []string{"src/alerts/watcher.go"}
		}
	}
	m2 := Trace(all, true, true)
	if r := m2.Rows[0]; r.Status != "verified" || r.Verified != 1 || strings.Join(r.Code, ",") != "tests/contract/watcher_test.go,src/alerts/watcher.go" {
		t.Fatalf("%+v", r)
	}
	// a plan without design elements is one gap, not one per requirement
	if m := Trace(append(reqs, ts...), true, true); !strings.Contains(m.Gaps[0].Code, "") || countCode(m.Gaps, "no-design") != 0 || countCode(m.Gaps, "no-design-elements") != 1 {
		t.Fatalf("%+v", m.Gaps)
	}
}

func countCode(gs []Gap, code string) int {
	n := 0
	for _, g := range gs {
		if g.Code == code {
			n++
		}
	}
	return n
}

func TestClarifications(t *testing.T) {
	spec := "# Alerts\n\n## Clarifications\n\n### Session 2026-12-04\n\n- Q: Which currency? → A: EUR only (FR-002).\n- Q: How long are alerts kept? -> A: 30 days, for FR-001 and FR-002\n\n## Requirements\n\n- Q: not a clarification → A: outside the section\n"
	cs := Clarifications(Doc{Name: "spec.md", Text: spec, Sections: Split("spec.md", spec)})
	if len(cs) != 2 || cs[0].ID != "CLR-001" || cs[0].Text != "Q: Which currency? → A: EUR only (FR-002)." || strings.Join(cs[1].Links, ",") != "FR-001,FR-002" || cs[1].Kind != "clarification" {
		t.Fatalf("%+v", cs)
	}
	reqs := []Item{{ID: "FR-001", Kind: "requirement"}, {ID: "FR-002", Kind: "requirement"}}
	m := Trace(append(reqs, cs...), false, false)
	if strings.Join(m.Rows[1].Clarified, ",") != "CLR-001,CLR-002" || len(m.Gaps) != 0 {
		t.Fatalf("%+v", m)
	}
	if !strings.Contains(m.Markdown("x"), "(clarified: CLR-002)") {
		t.Fatal(m.Markdown("x"))
	}
}

func TestReqIF(t *testing.T) {
	items := []Item{
		{ID: "FR-001", Kind: "requirement", Text: `WHEN a price moves > 5 %, THE SYSTEM SHALL alert the "owner".`, Pattern: Event},
		{ID: "FR-002", Kind: "requirement", Text: "gone", Removed: time.Now()},
		{ID: "CLR-001", Kind: "clarification", Text: "Q: Which owner? → A: The account holder (FR-001).", Links: []string{"FR-001"}},
		{ID: "DES-001", Kind: "design", Title: "Watcher", Text: "Kind: component", Links: []string{"FR-001"}},
		{ID: "T010", Kind: "task", Text: "Watcher test", Test: true, Done: true, Links: []string{"FR-001"}},
		{ID: "T011", Kind: "task", Text: "Implement the watcher", Links: []string{"DES-001", "FR-002"}},
	}
	out := ReqIF("002-alerts", items, Trace(items, true, true), time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC))
	var doc struct {
		Objects []struct {
			ID string `xml:"IDENTIFIER,attr"`
		} `xml:"CORE-CONTENT>REQ-IF-CONTENT>SPEC-OBJECTS>SPEC-OBJECT"`
		Relations []struct {
			Type   string `xml:"TYPE>SPEC-RELATION-TYPE-REF"`
			Source string `xml:"SOURCE>SPEC-OBJECT-REF"`
			Target string `xml:"TARGET>SPEC-OBJECT-REF"`
		} `xml:"CORE-CONTENT>REQ-IF-CONTENT>SPEC-RELATIONS>SPEC-RELATION"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err, out)
	}
	if len(doc.Objects) != 5 {
		t.Fatalf("every item but the removed one: %+v", doc.Objects)
	}
	var rels []string
	for _, r := range doc.Relations {
		rels = append(rels, r.Source+" "+strings.TrimPrefix(r.Type, "SRT-")+" "+r.Target)
	}
	if got := strings.Join(rels, "; "); got != "SO-CLR-001 clarifies SO-FR-001; SO-DES-001 satisfies SO-FR-001; SO-T010 verifies SO-FR-001; SO-T011 implements SO-DES-001" {
		t.Fatal(got)
	}
	if !strings.Contains(out, `THE-VALUE="WHEN a price moves &gt; 5 %, THE SYSTEM SHALL alert the &#34;owner&#34;."`) || !strings.Contains(out, `THE-VALUE="Watcher: Kind: component"`) {
		t.Fatal(out)
	}
}
