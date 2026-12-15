package core

import (
	"encoding/json"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
)

// A Query with SQL step joins the tables of the steps before it; its JSON
// rows feed the steps after it.
func TestFlowSQLStep(t *testing.T) {
	h, _ := flowHub(t)
	f := flow.New("sql-report", "SQL report")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "sales", Type: "transform", Op: "template", Template: "region,amount\nEU,10\nUS,7\nEU,5\n"},
		flow.Node{ID: "targets", Type: "transform", Op: "template", Template: `[{"region":"EU","target":12},{"region":"US","target":9}]`},
		flow.Node{ID: "note", Type: "transform", Op: "template", Template: "Just some words, not a table."},
		flow.Node{ID: "query", Type: "transform", Op: "sql", Template: "SELECT s.region, sum(s.amount) AS total, t.target, sum(s.amount) >= t.target AS met\nFROM sales s JOIN targets t ON t.region = s.region GROUP BY s.region ORDER BY total DESC;"},
		flow.Node{ID: "table", Type: "transform", Op: "json-md-table"},
		flow.Node{ID: "report", Type: "output", Format: "md"})
	f.Edges = []flow.Edge{{From: "start", To: "sales"}, {From: "start", To: "targets"}, {From: "start", To: "note"},
		{From: "sales", To: "query"}, {From: "targets", To: "query"}, {From: "note", To: "query"},
		{From: "query", To: "table"}, {From: "table", To: "report"}}
	st, steps := runFlowTest(t, h, f, nil)
	if st.Status != "done" {
		t.Fatalf("%s %s %+v", st.Status, st.Error, steps["query"])
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(steps["query"].Output), &rows); err != nil {
		t.Fatal(err, steps["query"].Output)
	}
	if len(rows) != 2 || rows[0]["region"] != "EU" || rows[0]["total"] != 15.0 || rows[0]["target"] != 12.0 || rows[0]["met"] != 1.0 || rows[1]["met"] != 0.0 {
		t.Fatalf("%+v", rows)
	}
	if out := steps["table"].Output; !strings.Contains(out, "| region | total | target | met |") || !strings.Contains(out, "| EU | 15 | 12 | 1 |") {
		t.Fatalf("%q", out)
	}

	// only reading, one query, and not a template
	for q, want := range map[string]string{
		"DELETE FROM sales":                             "only a SELECT",
		"SELECT 1; SELECT 2":                            "one query at a time",
		"SELECT * FROM nowhere":                         "no such table",
		"SELECT '{{inputs.x}}' AS v FROM sales LIMIT 1": "",
	} {
		g := *f
		g.ID, g.Nodes = "sql-check", append([]flow.Node{}, f.Nodes...)
		for i := range g.Nodes {
			if g.Nodes[i].ID == "query" {
				g.Nodes[i].Template = q
			}
		}
		st, steps := runFlowTest(t, h, &g, nil)
		switch {
		case want == "" && (st.Status != "done" || !strings.Contains(steps["query"].Output, `"{{inputs.x}}"`)):
			t.Errorf("%q: %s %q", q, st.Status, steps["query"].Output)
		case want != "" && (st.Status != "failed" || !strings.Contains(steps["query"].Error, want)):
			t.Errorf("%q: %s %q", q, st.Status, steps["query"].Error)
		}
	}
	// the designer's preview says it runs with the flow
	if _, err := flow.Transform(flow.Node{Op: "sql", Template: "SELECT 1"}, "", flow.Data{}); err == nil || !strings.Contains(err.Error(), "when the flow runs") {
		t.Fatal(err)
	}
	if _, err := flow.Transform(flow.Node{Op: "sql"}, "", flow.Data{}); err == nil || !strings.Contains(err.Error(), "write the query") {
		t.Fatal(err)
	}
}

func TestSQLChatTables(t *testing.T) {
	got := sqlChatTables(`SELECT region FROM setup_sales JOIN "setup_targets" USING (region) WHERE note <> 'setup_sales_old' AND x.setup_sales2 = 1`, []string{"sales", "targets"})
	want := `SELECT region FROM sales JOIN "targets" USING (region) WHERE note <> 'setup_sales_old' AND x.setup_sales2 = 1`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

// The designer and the guide preview it on sample outputs: it only reads.
func TestFlowSQLPreview(t *testing.T) {
	h, _ := flowHub(t)
	f := flow.New("p", "P")
	f.Nodes = append(f.Nodes, flow.Node{ID: "sales", Type: "transform", Op: "template"},
		flow.Node{ID: "query", Type: "transform", Op: "sql", Template: "SELECT region, sum(amount) AS total FROM sales GROUP BY region ORDER BY total DESC"})
	f.Edges = []flow.Edge{{From: "start", To: "sales"}, {From: "sales", To: "query"}}
	p := h.PreviewFlowStep(*f, "query", flow.Data{Steps: map[string]string{"sales": "region,amount\nEU,10\nUS,7\nEU,5\n"}})
	if p.Error != "" || !strings.Contains(p.Output, `"total": 15`) {
		t.Fatalf("%+v", p)
	}
}
