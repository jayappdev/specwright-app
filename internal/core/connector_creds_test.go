package core

import (
	"context"
	"strings"
	"testing"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
)

// Two connectors of one tool (two Postgres databases) keep their own
// credentials: in a call, in a flow step that names the connector, and in
// what the flow builder is told.
func TestConnectorsOfOneToolKeepTheirCredentials(t *testing.T) {
	stubKeychain(t)
	h, _ := flowHub(t)
	if _, err := h.SaveExtension(extension.Extension{Name: "pg", Desc: "Postgres", Lang: "Bash", Scope: "project",
		Params:  []extension.Param{{Name: "db", Type: "string", Required: true}, {Name: "sql", Type: "string", Required: true}},
		Secrets: []extension.Secret{{Name: "DB_PASS"}},
		// the password's length: the value itself is hidden in outputs
		Command: `sh -c 'printf "%s|%s|%s" "$0" "$1" "${#DB_PASS}"' {{db}} {{sql}}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("pg"); err != nil {
		t.Fatal(err)
	}
	fb, err := h.SaveConnector(Connector{Name: "FB_production", Tool: "pg", Fixed: map[string]string{"db": "fb"}, Dynamic: []string{"sql"}})
	if err != nil {
		t.Fatal(err)
	}
	pt, err := h.SaveConnector(Connector{Name: "process_tracking_postgres", Tool: "pg", Fixed: map[string]string{"db": "pt"}, Dynamic: []string{"sql"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.SetConnectorSecret(fb.ID, "DB_PASS", "prod-pass-1", "project"); err != nil { // 11
		t.Fatal(err)
	}
	if err := h.SetConnectorSecret(pt.ID, "DB_PASS", "track-pw", "session"); err != nil { // 8
		t.Fatal(err)
	}
	if err := h.SetConnectorSecret(pt.ID, "NOPE", "x", "session"); err == nil {
		t.Fatal("only the tool's credentials")
	}
	ctx := context.Background()
	if out, err := h.UseConnector(ctx, fb.ID, map[string]string{"sql": "SELECT 1"}); err != nil || out != "fb|SELECT 1|11" {
		t.Fatal(out, err)
	}
	if out, err := h.UseConnector(ctx, pt.ID, map[string]string{"sql": "SELECT 2"}); err != nil || out != "pt|SELECT 2|8" {
		t.Fatal(out, err)
	}
	cr, err := h.ConnectorCredentials(fb.ID, "")
	if err != nil || len(cr) != 1 || !cr[0].Own || cr[0].Via != "project" {
		t.Fatalf("%+v %v", cr, err)
	}
	if cks, _ := h.PrepareConnectors(ctx, []string{pt.ID}); !cks[0].Ready || !strings.Contains(cks[0].Note, "DB_PASS (session, its own)") {
		t.Fatalf("%+v", cks)
	}
	// a connector with none of its own uses the tool's credential
	shared, _ := h.SaveConnector(Connector{Name: "Shared", Tool: "pg", Fixed: map[string]string{"db": "sh"}, Dynamic: []string{"sql"}})
	if err := h.SetProjectSecret("DB_PASS", "abc", ""); err != nil {
		t.Fatal(err)
	}
	if out, _ := h.UseConnector(ctx, shared.ID, map[string]string{"sql": "x"}); out != "sh|x|3" {
		t.Fatal(out)
	}

	// a flow step that names the connector: its configuration wins over the
	// step's arguments, and its own credentials are used
	f := flow.New("two-dbs", "Two databases")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "a", Type: "tool", Tool: "pg", Connector: pt.ID, Args: map[string]string{"db": "WRONG", "sql": "SELECT 3"}},
		flow.Node{ID: "b", Type: "tool", Tool: "pg", Connector: fb.ID, Args: map[string]string{"db": "fb", "sql": "SELECT 4"}},
		flow.Node{ID: "c", Type: "tool", Tool: "pg", Connector: "gone", Args: map[string]string{"db": "x", "sql": "x"}})
	f.Edges = []flow.Edge{{From: "start", To: "a"}, {From: "start", To: "b"}, {From: "start", To: "c"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	st, err := h.RunFlow("two-dbs", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	got := map[string]string{}
	errs := map[string]string{}
	for _, s := range st.Steps {
		got[s.ID], errs[s.ID] = s.Output, s.Error
	}
	if !strings.Contains(got["a"], "pt|SELECT 3|8") || !strings.Contains(got["b"], "fb|SELECT 4|11") {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(errs["c"], "not in the project any more") {
		t.Fatalf("%+v", errs)
	}

	// the AI flow designer sees each connector under its tool
	dp := designPrompt(DesignRequest{Prompt: "-"}, nil, nil, h.designTools())
	for _, want := range []string{`connector "fb-production" (FB_production) configuration {"db":"fb"}, per run: sql`, `connector "process-tracking-postgres" (process_tracking_postgres) configuration {"db":"pt"}`, `add "connector": "<connector id>"`} {
		if !strings.Contains(dp, want) {
			t.Errorf("missing %q in the design prompt", want)
		}
	}

	// the flow builder is told them apart
	in := WizIntent{Sources: []WizSource{{Kind: "connector", Value: fb.ID}, {Kind: "connector", Value: pt.ID}}}
	h.describeSources(&in)
	b := in.brief()
	for _, want := range []string{
		`"connector":"fb-production"`, `"connector":"process-tracking-postgres"`,
		`Configuration (fixed, the same every run): db="fb"`, `db="pt"`,
		`also used "process_tracking_postgres" (id "process-tracking-postgres"), another connector of pg`,
		"DB_PASS is this connector's own, saved for the project (as DB_PASS.fb-production)",
		"DB_PASS is this connector's own, set only for that session",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q in\n%s", want, b)
		}
	}
	if strings.Contains(b, "prod-pass-1") || strings.Contains(b, "track-pw") {
		t.Fatal("no credential's value in the brief")
	}
}
