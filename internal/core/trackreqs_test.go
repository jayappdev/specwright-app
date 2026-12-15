package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/workflow"
)

func TestParseBaselineReqs(t *testing.T) {
	md := `# Requirements

## Orders

- EX-001 When an order is placed, the system shall price it.
  - Code: orders.OrderPricing
  - Tests: PricingTest.pricesAnOrder, PricingTest.discount
- **EX-002**: The system shall keep orders for 7 years.
  - Tests: no test

## Billing

| ID | Requirement | Code units | Tests |
|---|---|---|---|
| EX-010 | When an invoice is due, the system shall email it. | billing.Mailer | MailerTest |
| EX-011 | The system shall round to cents. | billing.Money | none |
`
	rs := parseBaselineReqs(md)
	if len(rs) != 4 {
		t.Fatalf("%d: %+v", len(rs), rs)
	}
	r := rs[0]
	if r.ID != "EX-001" || r.Module != "Orders" || !strings.HasPrefix(r.Text, "When an order is placed") ||
		len(r.Tests) != 2 || len(r.Units) != 1 || r.Units[0] != "orders.OrderPricing" {
		t.Fatalf("list item: %+v", r)
	}
	if rs[1].ID != "EX-002" || len(rs[1].Tests) != 0 || !strings.HasPrefix(rs[1].Text, "The system shall keep") {
		t.Fatalf("no test: %+v", rs[1])
	}
	if r := rs[2]; r.ID != "EX-010" || r.Module != "Billing" || r.Text != "When an invoice is due, the system shall email it." || r.Tests[0] != "MailerTest" || r.Units[0] != "billing.Mailer" {
		t.Fatalf("table row: %+v", r)
	}
	if len(rs[3].Tests) != 0 {
		t.Fatalf("none: %+v", rs[3])
	}
}

// The work's impact marks what it does to each requirement; one it adds
// shows too.
func TestTrackRequirements(t *testing.T) {
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackChange); err != nil {
		t.Fatal(err)
	}
	w := func(p, s string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(ws, p)), 0o755)
		if err := os.WriteFile(filepath.Join(ws, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("baseline/requirements.md", "# Requirements\n\n- EX-001 When an order is placed, the system shall price it.\n  - Tests: none\n- EX-002 The system shall keep orders.\n")
	w("changes/001-credit/change.md", "# Change\n")
	w("changes/001-credit/impact.json", `{"requirements":[{"id":"EX-001","kind":"CHANGE","tests":["PricingTest.credit"]},{"id":"EX-003","kind":"ADD","text":"When a customer has credit, the system shall use it first.","tests":[]}],"files":[]}`)
	got, err := h.TrackRequirements("")
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != "baseline/requirements.md" || got.Folder != "changes/001-credit" || len(got.Reqs) != 3 {
		t.Fatalf("%+v", got)
	}
	if r := got.Reqs[0]; r.Kind != "CHANGE" || len(r.Tests) != 1 || !r.InBaseline {
		t.Fatalf("changed, with its test now: %+v", r)
	}
	if r := got.Reqs[1]; r.Kind != "" {
		t.Fatalf("not touched: %+v", r)
	}
	if r := got.Reqs[2]; r.ID != "EX-003" || r.Kind != "ADD" || r.InBaseline || !strings.Contains(r.Text, "credit") {
		t.Fatalf("added: %+v", r)
	}
}
