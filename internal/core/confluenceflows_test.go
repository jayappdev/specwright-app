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

	// reading a topic: the searches, the best matches, the links they
	// make, every page read, and each page's part with its source
	read := flows["read"]
	in := map[string]string{"site": "acme.atlassian.net", "topic": "Refunds", "spaces": `KB, "OPS"`, "max": "2", "links": "1", "kb": "Refund knowledge", "secret": "CONFLUENCE_AUTH"}
	terms := `{"terms": ["refund window", "Return \"policy\"", "refunds"], "labels": ["Refunds Policy"]}`
	out, errText := preview(read, "queries", flow.Data{Inputs: in, Input: terms, Steps: map[string]string{"terms": terms}})
	q := parse(out)
	reqs, _ := q["requests"].([]any)
	if errText != "" || q["slug"] != "refunds" || len(reqs) != 4 || q["searched"] != "Refunds, refund window, Return policy; labels refunds-policy" {
		t.Fatal(out, errText)
	}
	if cql := reqs[1].(map[string]any)["query"].(map[string]any)["cql"]; cql != `type = page AND space in ("KB","OPS") AND (title ~ "refund window" OR text ~ "refund window")` {
		t.Fatal(cql)
	}
	if cql := reqs[3].(map[string]any)["query"].(map[string]any)["cql"]; cql != `type = page AND space in ("KB","OPS") AND label in ("refunds-policy")` {
		t.Fatal(cql)
	}
	queries := out
	if site := q["site"].(map[string]any); site["base"] != "https://acme.atlassian.net/wiki" || site["host"] != "acme.atlassian.net" || site["scheme"] != "Basic" {
		t.Fatal(site)
	}
	// Data Center or Server: the address as given, with its path (no
	// /wiki), and a personal access token sent as Bearer
	dc := map[string]string{"site": " https://wiki.acme.com/confluence/ ", "topic": "Refunds", "auth": "Personal access token (Data Center or Server)"}
	out, _ = preview(read, "queries", flow.Data{Inputs: dc, Input: terms, Steps: map[string]string{"terms": terms}})
	if site := parse(out)["site"].(map[string]any); site["base"] != "https://wiki.acme.com/confluence" || site["host"] != "wiki.acme.com" || site["scheme"] != "Bearer" ||
		!strings.Contains(out, `"url": "https://wiki.acme.com/confluence/rest/api/content/search"`) {
		t.Fatal(out)
	}
	for _, step := range []string{"search", "fetch", "follow1", "follow2", "follow3", "under"} {
		if a := read.Flow.Node(step).Args["auth_scheme"]; a != "{{queries.buffer_output.json.site.scheme}}" {
			t.Errorf("%s signs in with %q", step, a)
		}
	}
	rank := func(search string) (string, string) {
		return preview(read, "ranked", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "search": search}})
	}
	out, errText = rank(`{"results": [
		{"id": "words: Refunds", "ok": true, "status": 200, "json": {"results": [{"id": "1", "title": "Refunds"}, {"id": "2", "title": "Returns FAQ"}]}},
		{"id": "words: refund window", "ok": true, "status": 200, "json": {"results": [{"id": "2", "title": "Returns FAQ"}, {"id": "3", "title": "Card payments"}]}},
		{"id": "labels", "ok": false, "status": 400, "json": {"message": "bad label"}}]}`)
	r := parse(out)
	top, _ := r["pages"].([]any)
	if errText != "" || r["found"] != 3.0 || len(top) != 2 || top[0].(map[string]any)["id"] != "1" || top[1].(map[string]any)["id"] != "2" ||
		!strings.Contains(mustJSON(r["requests"]), `"url":"https://acme.atlassian.net/wiki/rest/api/content/2"`) {
		t.Fatal(out, errText)
	}
	ranked := out
	if _, errText = rank(`{"results": [{"id": "words: Refunds", "ok": false, "status": 401, "json": {"message": "Unauthorized"}}]}`); !strings.Contains(errText, "401") {
		t.Fatal(errText)
	}
	if _, errText = rank(`{"results": [{"id": "words: Refunds", "ok": true, "status": 200, "json": {"results": []}}]}`); !strings.Contains(errText, "Nothing in Confluence matched") {
		t.Fatal(errText)
	}
	page := func(id, title, body string) string {
		return `{"id": "` + id + `", "title": "` + title + `", "space": {"key": "KB"}, "version": {"number": 3, "when": "2026-11-02T09:00:00Z"},
			"ancestors": [{"title": "Payments"}], "_links": {"webui": "/spaces/KB/pages/` + id + `"}, "body": {"storage": {"value": "` + body + `"}}}`
	}
	fetched := `{"results": [
		{"id": "1", "ok": true, "status": 200, "json": ` + page("1", "Refunds", `<p>See <ac:link><ri:page ri:content-title=\"Refund approval\" /></ac:link> and <ac:link><ri:page ri:content-title=\"Returns FAQ\" /></ac:link>.</p>`) + `},
		{"id": "2", "ok": true, "status": 200, "json": ` + page("2", "Returns FAQ", `<p><ac:link><ri:page ri:content-title=\"Card &amp; cash\" /></ac:link> <ac:link><ri:page ri:content-title=\"Refund approval\" /></ac:link></p>`) + `}]}`
	level := func(step, prev, b string) map[string]any {
		t.Helper()
		out, errText := preview(read, step, flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "ranked": ranked, "fetch": fetched, "links1": prev, "links2": prev, "follow1": b, "follow2": b}})
		if errText != "" {
			t.Fatal(step, errText)
		}
		return parse(out)
	}
	l1 := level("links1", "", "")
	if l1["level"] != 1.0 || l1["left"] != 0.0 || !strings.Contains(mustJSON(l1["requests"]), `title = \"Refund approval\"`) || strings.Contains(mustJSON(l1["requests"]), "Card") {
		t.Fatal(l1)
	}
	in["links"] = "5"
	if l := level("links1", "", ""); !strings.Contains(mustJSON(l["requests"]), `title = \"Card \u0026 cash\"`) || strings.Contains(mustJSON(l["requests"]), "Returns FAQ") || l["left"] != 3.0 {
		t.Fatal(l)
	}
	in["links"] = "0"
	if l := level("links1", "", ""); l["requests"] == nil || len(l["requests"].([]any)) != 0 {
		t.Fatal(l)
	}
	// two steps away: links from the linked pages, by title and by a web
	// link to a page of this site (another site's page is not followed),
	// leaving out what was read or asked for already
	in["links"], in["depth"] = "5", "2"
	l1 = level("links1", "", "")
	followed := `{"results": [{"id": "Refund approval", "ok": true, "status": 200, "json": {"results": [` + page("9", "Refund approval", `<p>Over 500 EUR needs a manager: <a href=\"https://acme.atlassian.net/wiki/spaces/OPS/pages/77/Limits\">limits</a>, <a href=\"/wiki/spaces/KB/pages/1/Refunds\">back</a>, <a href=\"https://other.atlassian.net/wiki/spaces/X/pages/55/X\">elsewhere</a>, <a href=\"/pages/viewpage.action?spaceKey=KB&amp;pageId=78\">more</a>, <ac:link><ri:page ri:content-title=\"Card &amp; cash\" /></ac:link></p>`) + `, ` + page("2", "Returns FAQ", "") + `]}}]}`
	l2 := level("links2", mustJSON(l1), followed)
	if reqs := mustJSON(l2["requests"]); l2["level"] != 2.0 || !strings.Contains(reqs, `"url":"https://acme.atlassian.net/wiki/rest/api/content/77"`) || !strings.Contains(reqs, `/content/78"`) || strings.Contains(reqs, "/55") || strings.Contains(reqs, "content/1\"") || strings.Contains(reqs, "Card") {
		t.Fatal(l2)
	}
	in["depth"] = "1"
	if l := level("links2", mustJSON(l1), followed); len(l["requests"].([]any)) != 0 {
		t.Fatal("depth 1 follows one step only", l)
	}
	// the pages under the ones found: their children, and pages further
	// down that mention the topic, not those read already
	in["children"] = "4"
	out, errText = preview(read, "children", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "ranked": ranked, "links3": mustJSON(l2)}})
	if errText != "" || !strings.Contains(out, `type = page AND ancestor in (\"1\",\"2\") AND (parent in (\"1\",\"2\") OR text ~ \"Refunds\" OR text ~ \"refund window\"`) ||
		!strings.Contains(out, `AND id not in (\"1\",\"2\",\"9\",\"77\",\"78\")`) || !strings.Contains(out, `"limit": "4"`) {
		t.Fatal(out, errText)
	}
	in["children"] = "0"
	if out, _ = preview(read, "children", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "ranked": ranked, "links3": mustJSON(l2)}}); !strings.Contains(out, `"requests": []`) {
		t.Fatal(out)
	}
	none := `{"count": 0, "results": []}`
	deeper := `{"results": [{"id": "page 77", "ok": true, "status": 200, "json": ` + page("77", "Limits", "<p>Max 2000 EUR.</p>") + `}]}`
	under := `{"results": [{"id": "under the pages found", "ok": true, "status": 200, "json": {"results": [` + page("12", "Refunds in shops", "<p>Cash only.</p>") + `, ` + page("9", "Refund approval", "") + `]}}]}`
	out, errText = preview(read, "pages", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "fetch": fetched, "follow1": followed, "follow2": deeper, "follow3": none, "under": under, "web": none, "webmore": none}})
	all := parse(out)
	ps, _ := all["pages"].([]any)
	if errText != "" || all["searched"] != 2.0 || all["linked"] != 2.0 || all["under"] != 1.0 || len(ps) != 5 {
		t.Fatal(out, errText)
	}
	if p := ps[2].(map[string]any); p["title"] != "Refund approval" || p["via"] != "a link from another page" || p["link"] != "https://acme.atlassian.net/wiki/spaces/KB/pages/9" || p["parent"] != "Payments" {
		t.Fatal(p)
	}
	if ps[3].(map[string]any)["via"] != "a link from a linked page" || ps[4].(map[string]any)["via"] != "being under a page the search found" {
		t.Fatal(ps[3], ps[4])
	}
	item := mustJSON(ps[2])
	out, errText = preview(read, "block", flow.Data{Inputs: in, Steps: map[string]string{"extract": `{"relevant": true, "about": "approval", "notes": "## Approval"}`}, Item: item})
	if errText != "" || out != "=== SOURCE: Refund approval | https://acme.atlassian.net/wiki/spaces/KB/pages/9 | version 3 of 2026-11-02 | found by a link from another page\n\n## Approval" {
		t.Fatalf("%q %s", out, errText)
	}
	if out, _ = preview(read, "block", flow.Data{Inputs: in, Steps: map[string]string{"extract": `{"relevant": false, "about": "card fees", "notes": ""}`}, Item: item}); !strings.HasPrefix(out, "=== NOT ABOUT IT: Refund approval") {
		t.Fatal(out)
	}

	// other websites: the addresses you gave (a bare one gets https, a
	// comment line is skipped), their pages about the topic on the same
	// sites, and each page as a source with the date it was read
	in["websites"] = "docs.supplier.com/refunds\n# a note\n https://regulator.example.org/rules \nftp://nope\ndocs.supplier.com/refunds"
	out, errText = preview(read, "sites", flow.Data{Inputs: in})
	if sr := mustJSON(parse(out)["requests"]); errText != "" || sr != `[{"id":"https://docs.supplier.com/refunds","url":"https://docs.supplier.com/refunds"},{"id":"https://regulator.example.org/rules","url":"https://regulator.example.org/rules"}]` {
		t.Fatal(out, errText)
	}
	in["websites"] = ""
	if out, _ = preview(read, "sites", flow.Data{Inputs: in}); !strings.Contains(out, `"requests": []`) {
		t.Fatal(out)
	}
	web := `{"results": [{"id": "https://docs.supplier.com/refunds", "url": "https://docs.supplier.com/refunds", "ok": true, "status": 200, "title": "Supplier refunds", "body": "Refunds take 10 days.", "links": [
		{"text": "Refund window explained", "url": "https://docs.supplier.com/window"},
		{"text": "Pricing", "url": "https://docs.supplier.com/pricing"},
		{"text": "More", "url": "https://docs.supplier.com/refunds-faq"},
		{"text": "Refunds elsewhere", "url": "https://other.example.com/refunds"},
		{"text": "Back", "url": "https://docs.supplier.com/refunds"}]},
		{"id": "https://down.example.com", "url": "https://down.example.com", "ok": false, "status": 503}]}`
	in["web_links"] = "5"
	out, errText = preview(read, "weblinks", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "web": web}})
	if wl := mustJSON(parse(out)["requests"]); errText != "" || !strings.Contains(wl, "/window") || !strings.Contains(wl, "/refunds-faq") ||
		strings.Contains(wl, "pricing") || strings.Contains(wl, "other.example.com") || strings.Contains(wl, `"https://docs.supplier.com/refunds"`) {
		t.Fatal(out, errText)
	}
	in["web_links"] = "0"
	if out, _ = preview(read, "weblinks", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "web": web}}); !strings.Contains(out, `"requests": []`) {
		t.Fatal(out)
	}
	more := `{"results": [{"id": "https://docs.supplier.com/window", "url": "https://docs.supplier.com/window", "ok": true, "status": 200, "body": "Thirty days."}]}`
	out, errText = preview(read, "pages", flow.Data{Inputs: in, Steps: map[string]string{"queries": queries, "fetch": fetched, "follow1": none, "follow2": none, "follow3": none, "under": none, "web": web, "webmore": more}})
	all = parse(out)
	ps, _ = all["pages"].([]any)
	if errText != "" || all["web"] != 2.0 || len(ps) != 4 {
		t.Fatal(out, errText)
	}
	if w := ps[2].(map[string]any); w["title"] != "Supplier refunds" || w["link"] != "https://docs.supplier.com/refunds" || w["via"] != "a website you named" || w["space"] != "docs.supplier.com" || w["body"] != "Refunds take 10 days." {
		t.Fatal(w)
	}
	if w := ps[3].(map[string]any); w["title"] != "https://docs.supplier.com/window" || w["via"] != "a link on a website you named" {
		t.Fatal(w)
	}
	out, errText = preview(read, "block", flow.Data{Inputs: in, Steps: map[string]string{"extract": `{"relevant": true, "about": "window", "notes": "## Window"}`}, Item: mustJSON(ps[2])})
	if errText != "" || !strings.HasPrefix(out, "=== SOURCE: Supplier refunds | https://docs.supplier.com/refunds | web page, read 20") || !strings.Contains(out, "| found by a website you named") {
		t.Fatalf("%q %s", out, errText)
	}
	for _, step := range []string{"web", "webmore"} {
		if a := read.Flow.Node(step).Args; a["auth_secret"] != "" || a["as_text"] != "true" {
			t.Errorf("%s: no secret goes to other websites, and pages are read as text: %v", step, a)
		}
	}

	// writing: a new page, an update of one it made, and a page it did not make
	in = map[string]string{"site": "acme.atlassian.net", "space": "KB", "title": "Refunds", "parent_id": "99", "secret": "CONFLUENCE_AUTH"}
	draft := `{"kind": "business", "type": "Sub capability", "summary": "Refunds.", "storage": "<p>Refunds within 30 days.</p>"}`
	where, errText := preview(flows["write"], "site", flow.Data{Inputs: in})
	if w := parse(where); errText != "" || w["base"] != "https://acme.atlassian.net/wiki" || w["scheme"] != "Basic" {
		t.Fatal(where, errText)
	}
	if a := flows["write"].Flow.Node("existing").Args; a["url"] != "{{site.buffer_output.json.base}}/rest/api/content" || a["auth_scheme"] != "{{site.buffer_output.json.scheme}}" ||
		flows["write"].Flow.Node("send").Args["auth_scheme"] != a["auth_scheme"] {
		t.Fatal(a)
	}
	write := func(existing string) (map[string]any, string) {
		t.Helper()
		out, errText := preview(flows["write"], "request", flow.Data{Inputs: in, Steps: map[string]string{"site": where, "page": draft, "existing": existing}})
		if errText != "" {
			return nil, errText
		}
		return parse(out), ""
	}
	r, errText = write(`{"status": 200, "ok": true, "json": {"results": [], "size": 0}}`)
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
	saved := `{"status": 200, "ok": true, "json": {"version": {"number": 5}, "_links": {"webui": "/spaces/KB/pages/123/Refunds"}}}`
	out, errText = preview(flows["write"], "result", flow.Data{Inputs: in, Steps: map[string]string{"site": where, "send": saved}})
	if r := parse(out); errText != "" || r["link"] != "https://acme.atlassian.net/wiki/spaces/KB/pages/123/Refunds" || r["version"] != 5.0 {
		t.Fatal(out, errText)
	}
	// Data Center or Server, with a personal access token: its own address
	in["site"], in["auth"] = "wiki.acme.com/confluence", "Personal access token (Data Center or Server)"
	where, _ = preview(flows["write"], "site", flow.Data{Inputs: in})
	if w := parse(where); w["base"] != "https://wiki.acme.com/confluence" || w["scheme"] != "Bearer" {
		t.Fatal(where)
	}
	if r, errText = write(`{"status": 200, "ok": true, "json": {"results": [], "size": 0}}`); errText != "" || r["url"] != "https://wiki.acme.com/confluence/rest/api/content" {
		t.Fatal(r, errText)
	}
	// the read and write flows find the site in the same way
	if q := read.Flow.Node("queries").Expr; !strings.Contains(q, `$address := $replace($replace($replace($trim($string($inputs.site))`) ||
		!strings.Contains(flows["write"].Flow.Node("site").Expr, `$address := $replace($replace($replace($trim($string($inputs.site))`) {
		t.Fatal("the read and write flows must work out the site's address alike")
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// The read flow's end, run for real with a scripted AI: what it collates is
// written as knowledge entries in the template packs (its skill carries
// them), an entry the templates refuse goes back to the AI with what to fix,
// and the fixed entries are saved into the knowledge base, indexed. Running
// it again for the same topic replaces its entries, keeping their ids.
func TestConfluenceReadFlowSavesTemplateEntries(t *testing.T) {
	h, root := newHub(t)
	src, err := os.ReadFile(filepath.Join("..", "..", "examples/flows/confluence-read.flow.json"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := h.ImportFlow(string(src))
	if err != nil {
		t.Fatal(err)
	}
	// the flow from its collate step on: the parts each page gave come in
	// as an input, in place of Confluence's answers
	f := *st.Flow
	keep := map[string]bool{"start": true, "collate": true, "fix": true, "save": true, "report": true}
	var nodes []flow.Node
	for _, n := range f.Nodes {
		if keep[n.ID] {
			nodes = append(nodes, n)
		}
	}
	// and what the searches found, which the report says
	nodes = append(nodes,
		flow.Node{ID: "queries", Type: "transform", Op: "jsonata", Expr: `{"searched": "Refunds, refund window"}`, X: 100},
		flow.Node{ID: "ranked", Type: "transform", Op: "jsonata", Expr: `{"found": 3}`, X: 200},
		flow.Node{ID: "pages", Type: "transform", Op: "jsonata", Expr: `{"searched": 2, "linked": 1}`, X: 300},
		flow.Node{ID: "done", Type: "transform", Op: "template", Template: "{{inputs.blocks}}", X: 400})
	f.Nodes = nodes
	f.Edges = []flow.Edge{{From: "start", To: "queries"}, {From: "queries", To: "ranked"}, {From: "ranked", To: "pages"}, {From: "pages", To: "done"},
		{From: "done", To: "collate"}, {From: "collate", To: "fix"}, {From: "fix", To: "save"}, {From: "save", To: "report"}}
	f.Inputs = append(f.Inputs, flow.Input{Name: "blocks", Label: "Blocks", Type: "multiline"})
	f.ID, f.Name, f.Rev = "confluence-tail", "Confluence tail", ""
	if _, err := h.SaveFlow(f); err != nil {
		t.Fatal(err)
	}

	broken := strings.Replace(twoEntries, "## Rule\n- R1: A refund request must be made within 30 days of purchase.\n\n", "", 1)
	collated := func(entries string) string {
		b, _ := json.Marshal(map[string]any{"summary": "Refunds within 30 days.", "used": 2, "conflicts": "- The FAQ says 14 days.", "gaps": "- Who approves late refunds?", "entries": entries})
		return string(b)
	}
	verdict := func(done bool, reason, output string) string {
		v := map[string]any{"done": done, "reason": reason}
		if output != "" {
			v["output"] = output
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	ai := &scripted{replies: []string{
		collated(broken),
		broken, // the first result: the entries as collated
		verdict(false, "The policy lacks its Rule section.", twoEntries),
		verdict(true, "Saved.", ""),
	}}
	h.Agents.Add(ai)
	h.mu.Lock()
	h.agentName = "scripted"
	h.mu.Unlock()

	in := map[string]string{"site": "acme.atlassian.net", "topic": "Refunds", "kb": "Refund knowledge", "secret": "CONFLUENCE_AUTH",
		"blocks": "=== SOURCE: Refunds | https://acme.atlassian.net/wiki/spaces/KB/pages/1 | version 3 of 2026-11-02 | found by the search\n\n## Refund window\nWithin 30 days."}
	run := func() FlowRunState {
		t.Helper()
		r, err := h.RunFlow(f.ID, FlowRunOptions{Review: "none", Inputs: in})
		if err != nil {
			t.Fatal(err)
		}
		return waitFlow(t, h, r.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	}
	res := run()
	if res.Status != "done" {
		t.Fatalf("%s: %s %+v", res.Status, res.Error, res.Steps)
	}
	ai.mu.Lock()
	prompts := append([]string(nil), ai.prompts...)
	ai.mu.Unlock()
	// the AI writes with the template packs in front of it: the flow's
	// skill, which its prompt names, holds them
	skill := st.Flow.Skills[0].Path
	b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(skill)))
	if !strings.Contains(string(b), "### policy (rules and policy)") || !strings.Contains(string(b), "## Choosing the type") {
		t.Fatal("the flow's skill must carry the template packs")
	}
	if len(prompts) != 4 || !strings.Contains(prompts[0], skill) || !strings.Contains(prompts[0], "Knowledge skill: knowledge entries") {
		t.Fatalf("%d prompts; the first:\n%.2000s", len(prompts), prompts[0])
	}
	// and is told what the templates refused
	if !strings.Contains(prompts[2], "Rule") || !strings.Contains(prompts[2], "You do not run Save to the knowledge base (builtin:save_knowledge) yourself") {
		t.Fatalf("the fix round must say what to fix:\n%.3000s", prompts[2])
	}
	if s := stepOf(res, "fix"); len(s.Rounds) != 2 {
		t.Fatalf("%+v", s)
	}
	var kb KnowledgeBase
	for _, k := range h.loadKBs(root) {
		if k.Name == "Refund knowledge" {
			kb = k
		}
	}
	if kb.ID == "" || len(kb.Sources) != 2 || kb.Stats.Documents != 2 {
		t.Fatalf("%+v", kb)
	}
	saved := savedEntries(root)
	if len(saved) != 2 || saved["kb-0001"].Entry.Fields["type"] != "policy" || saved["kb-0002"].Entry.Fields["type"] != "how-to" ||
		strings.Join(saved["kb-0002"].Entry.List("depends_on"), ",") != "kb-0001" {
		t.Fatalf("%+v", saved)
	}
	report := res.Outputs[len(res.Outputs)-1].Content
	if !strings.Contains(report, "Refund knowledge") || !strings.Contains(report, "Pages that matched: 3") || !strings.Contains(report, "The FAQ says 14 days") || !strings.Contains(report, "Who approves late refunds") {
		t.Fatal(report)
	}

	// the same topic again: its entries are replaced, not added to
	ai.mu.Lock()
	ai.replies = []string{collated(twoEntries), twoEntries, verdict(true, "Saved.", "")}
	ai.mu.Unlock()
	if res = run(); res.Status != "done" {
		t.Fatalf("%s: %s", res.Status, res.Error)
	}
	if saved = savedEntries(root); len(saved) != 2 || saved["kb-0001"].Entry.Title() != "Refund window" {
		t.Fatalf("running it again must replace its entries: %+v", saved)
	}

	// With reviews on, the entries the templates still refuse after the
	// last round (or when the AI has nothing more to change) come to you. Edited by you, they are saved as you left
	// them; approved as they are, nothing is saved and the report says why.
	stopped := func(kb string) FlowRunState {
		t.Helper()
		ai.mu.Lock()
		ai.replies = []string{collated(broken), broken,
			verdict(false, "Still no Rule.", broken), verdict(false, "Still no Rule.", broken), verdict(false, "Still no Rule.", broken)}
		ai.mu.Unlock()
		in["kb"] = kb
		r, err := h.RunFlow(f.ID, FlowRunOptions{Inputs: in})
		if err != nil {
			t.Fatal(err)
		}
		next := func(after string) FlowRunState {
			return waitFlow(t, h, r.ID, func(s FlowRunState) bool {
				return (s.Status == "review" && s.Review != nil && s.Review.Step != after) || s.Status == "done" || s.Status == "failed"
			})
		}
		st := next("")
		for st.Status == "review" && st.Review.Step != "fix" { // the steps before it that stop for you
			if err := h.DecideFlow(r.ID, FlowDecision{Action: "continue"}); err != nil {
				t.Fatal(err)
			}
			st = next(st.Review.Step)
		}
		if st.Status != "review" || st.Review.Step != "fix" {
			t.Fatalf("%s %s %+v", st.Status, st.Error, st.Review)
		}
		return st
	}
	docs := func(name string) int {
		for _, k := range h.loadKBs(root) {
			if k.Name == name {
				return k.Stats.Documents
			}
		}
		return 0
	}
	finish := func(id string) FlowRunState {
		t.Helper()
		st := waitFlow(t, h, id, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
		if st.Status != "done" {
			t.Fatalf("%s: %s", st.Status, st.Error)
		}
		return st
	}
	st2 := stopped("Edited knowledge")
	if err := h.DecideFlow(st2.ID, FlowDecision{Action: "edit", Output: twoEntries}); err != nil {
		t.Fatal(err)
	}
	if res = finish(st2.ID); docs("Edited knowledge") != 2 || !strings.Contains(res.Outputs[len(res.Outputs)-1].Content, "Edited knowledge") {
		t.Fatalf("your edit is what is saved: %d documents\n%s", docs("Edited knowledge"), res.Outputs[len(res.Outputs)-1].Content)
	}
	st2 = stopped("Refused knowledge")
	if err := h.DecideFlow(st2.ID, FlowDecision{Action: "continue"}); err != nil {
		t.Fatal(err)
	}
	if res = finish(st2.ID); docs("Refused knowledge") != 0 || !strings.Contains(res.Outputs[len(res.Outputs)-1].Content, "did not accept it") {
		t.Fatalf("approved as refused: %d documents\n%s", docs("Refused knowledge"), res.Outputs[len(res.Outputs)-1].Content)
	}
}
