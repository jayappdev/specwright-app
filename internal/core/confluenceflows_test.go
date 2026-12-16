package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbpages"
	"workflowstudio/internal/kbskill"
)

// The importable Confluence flows in examples/flows: up to date with their
// definitions and the skill, imported as Flows › Import does, without
// errors, and their JSONata steps do the right thing with Confluence's
// answers.
func TestConfluenceExampleFlows(t *testing.T) {
	repo := filepath.Join("..", "..")
	h, root := newHub(t)
	flows := map[string]FlowState{}
	for _, name := range []string{"read", "write"} {
		src, err := os.ReadFile(filepath.Join(repo, "examples/flows/confluence", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := kbpages.FlowBundle(src)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(repo, "examples/flows", "confluence-"+name+".flow.json"))
		if err != nil || string(got) != string(want) {
			t.Fatalf("examples/flows/confluence-%s.flow.json is out of date: run go run ./scripts/gen-confluence-flows", name)
		}
		st, err := h.ImportFlow(string(got))
		if err != nil {
			t.Fatal(err)
		}
		for _, is := range st.Issues { // no errors, and no warnings either
			t.Errorf("%s: %+v", name, is)
		}
		if len(st.Flow.Skills) != 1 {
			t.Fatal(st.Flow.Skills)
		}
		skill, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(st.Flow.Skills[0].Path)))
		if err != nil || string(skill) != kbskill.ConfluenceSkill() || !strings.Contains(string(skill), "## Writing a page") {
			t.Fatal(st.Flow.Skills[0].Path, err)
		}
		flows[name] = st
	}

	preview := func(f FlowState, step string, d flow.Data) (string, string) {
		t.Helper()
		p := h.PreviewFlowStep(*f.Flow, step, d)
		return p.Output, p.Error
	}
	var v map[string]any
	parse := func(s string) map[string]any {
		t.Helper()
		v = nil
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
		return v
	}

	// reading: the search, then the pages out of Confluence's answer
	in := map[string]string{"site": "acme.atlassian.net", "space": "KB", "search": `refund "window"`, "max": "5", "folder": "knowledge/confluence", "secret": "CONFLUENCE_AUTH"}
	out, errText := preview(flows["read"], "query", flow.Data{Inputs: in})
	q := parse(out)
	if errText != "" || q["cql"] != `space = "KB" AND type = page AND (title ~ "refund window" OR text ~ "refund window") ORDER BY lastmodified DESC` || q["limit"] != "5" {
		t.Fatal(out, errText)
	}
	answer := `{"status": 200, "ok": true, "json": {"results": [{"id": "123", "title": "Refunds: the rules", "space": {"key": "KB"},
		"version": {"number": 4, "when": "2026-12-01T10:00:00Z"}, "ancestors": [{"title": "Payments"}, {"title": "Refunds"}],
		"metadata": {"labels": {"results": [{"name": "kb-managed"}]}}, "body": {"storage": {"value": "<p>Refunds within 30 days.</p>"}},
		"_links": {"webui": "/spaces/KB/pages/123/Refunds"}}]}}`
	out, errText = preview(flows["read"], "pages", flow.Data{Inputs: in, Input: answer})
	var pages []map[string]any
	if err := json.Unmarshal([]byte(out), &pages); err != nil || errText != "" || len(pages) != 1 {
		t.Fatal(out, errText)
	}
	if p := pages[0]; p["file"] != "refunds-the-rules-123.md" || p["link"] != "https://acme.atlassian.net/wiki/spaces/KB/pages/123/Refunds" ||
		p["parent"] != "Refunds" || p["body"] != "<p>Refunds within 30 days.</p>" {
		t.Fatal(p)
	}
	if _, errText = preview(flows["read"], "pages", flow.Data{Inputs: in, Input: `{"status": 401, "ok": false, "json": {"message": "Unauthorized"}}`}); !strings.Contains(errText, "401") {
		t.Fatal(errText)
	}

	// writing: a new page, an update of one it made, and a page it did not make
	in = map[string]string{"site": "acme.atlassian.net", "space": "KB", "title": "Refunds", "parent_id": "99", "secret": "CONFLUENCE_AUTH"}
	page := `{"kind": "business", "type": "Sub capability", "summary": "Refunds.", "storage": "<p>Refunds within 30 days.</p>"}`
	write := func(existing string) (map[string]any, string) {
		t.Helper()
		out, errText := preview(flows["write"], "request", flow.Data{Inputs: in, Steps: map[string]string{"page": page, "existing": existing}})
		if errText != "" {
			return nil, errText
		}
		return parse(out), ""
	}
	r, errText := write(`{"status": 200, "ok": true, "json": {"results": [], "size": 0}}`)
	body, _ := r["body"].(map[string]any)
	if errText != "" || r["method"] != "POST" || r["url"] != "https://acme.atlassian.net/wiki/rest/api/content" ||
		body["version"] != nil || !strings.Contains(mustJSON(body), `"ancestors":[{"id":"99"}]`) || !strings.Contains(mustJSON(body), `"name":"kb-type-sub-capability"`) {
		t.Fatal(r, errText)
	}
	r, errText = write(`{"status": 200, "ok": true, "json": {"results": [{"id": "123", "version": {"number": 4}, "metadata": {"labels": {"results": [{"name": "kb-managed"}]}}}]}}`)
	body, _ = r["body"].(map[string]any)
	if errText != "" || r["method"] != "PUT" || r["url"] != "https://acme.atlassian.net/wiki/rest/api/content/123" ||
		!strings.Contains(mustJSON(body), `"number":5`) || body["ancestors"] != nil {
		t.Fatal(r, errText)
	}
	if _, errText = write(`{"status": 200, "ok": true, "json": {"results": [{"id": "7", "version": {"number": 1}, "metadata": {"labels": {"results": []}}}]}}`); !strings.Contains(errText, "kb-managed") {
		t.Fatal(errText)
	}
	if _, errText = write(`{"status": 403, "ok": false, "json": {}}`); !strings.Contains(errText, "403") {
		t.Fatal(errText)
	}
	out, errText = preview(flows["write"], "result", flow.Data{Inputs: in, Input: `{"status": 200, "ok": true, "json": {"version": {"number": 5}, "_links": {"webui": "/spaces/KB/pages/123/Refunds"}}}`})
	if r := parse(out); errText != "" || r["link"] != "https://acme.atlassian.net/wiki/spaces/KB/pages/123/Refunds" || r["version"] != 5.0 {
		t.Fatal(out, errText)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
