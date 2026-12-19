package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"workflowstudio/internal/agent"
)

// pageAI answers each AI step of the Confluence read flow by what its
// prompt asks: the extract steps run three at a time, so their order is
// not known, and the steps after them get the replies in turn.
type pageAI struct {
	mu      sync.Mutex
	extract map[string]string // page title → reply
	terms   string
	rest    []string
	prompts []string
}

func (a *pageAI) Name() string { return "page-ai" }
func (a *pageAI) Status(context.Context) agent.Status {
	return agent.Status{Name: "page-ai", Available: true}
}
func (a *pageAI) Run(_ context.Context, r agent.Request, _ func(agent.Event)) (agent.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prompts = append(a.prompts, r.Prompt)
	if strings.Contains(r.Prompt, "List the searches to run") {
		return agent.Result{Text: a.terms}, nil
	}
	if strings.Contains(r.Prompt, "The input is one page, ") {
		for title, reply := range a.extract {
			if strings.Contains(r.Prompt, `page, "`+title+`"`) {
				return agent.Result{Text: reply}, nil
			}
		}
		return agent.Result{Text: `{"relevant": false, "about": "nothing", "notes": ""}`}, nil
	}
	out := a.rest[0]
	if len(a.rest) > 1 {
		a.rest = a.rest[1:]
	}
	return agent.Result{Text: out}, nil
}

// The Confluence read flow from start to end, as imported, against a stand-in
// Confluence site: it searches with the words the AI gives, reads the best
// matches, follows their links two steps away (Confluence links and web links
// to the site's pages) but not three, reads the pages under the ones found,
// takes the topic out of each page, collates the parts into template-pack
// entries, has them checked and saved into a knowledge base, and reports.
func TestConfluenceReadFlowRunsAgainstConfluence(t *testing.T) {
	const secret = "me@example.com:api-token"
	const pat = "pat-0123456789" // a Data Center personal access token
	page := func(id, title, body string) map[string]any {
		return map[string]any{"id": id, "title": title, "type": "page", "space": map[string]any{"key": "KB"},
			"version": map[string]any{"number": 4, "when": "2026-12-01T10:00:00Z"}, "ancestors": []any{map[string]any{"title": "Payments"}},
			"_links": map[string]any{"webui": "/spaces/KB/pages/" + id}, "body": map[string]any{"storage": map[string]any{"value": body}}}
	}
	pages := map[string]map[string]any{
		"1":  page("1", "Refunds", `<p>Within 30 days. See <ac:link><ri:page ri:content-title="Refund approval" /></ac:link>.</p>`),
		"2":  page("2", "Returns FAQ", `<p>Bring the box.</p>`),
		"9":  page("9", "Refund approval", `<p>Over 500 EUR needs a manager, up to the <a href="/wiki/spaces/KB/pages/77/Limits">limits</a>.</p>`),
		"77": page("77", "Limits", `<p>At most 2000 EUR. <a href="/wiki/spaces/KB/pages/88/Far">far</a></p>`),
		"88": page("88", "Far away", `<p>Three steps away.</p>`),
		"12": page("12", "Refunds in shops", `<p>Cash refunds only in shops.</p>`),
	}
	var mu sync.Mutex
	var asked []string
	leaked := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		// Another website, under /site: public pages, which must never get
		// the Confluence secret.
		if strings.HasPrefix(r.URL.Path, "/site/") {
			if r.Header.Get("Authorization") != "" {
				leaked = true
			}
			w.Header().Set("Content-Type", "text/html")
			switch r.URL.Path {
			case "/site/refunds":
				_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Supplier refunds</title></head><body><p>Suppliers refund within 10 days.</p>
<a href="refund-window">The refund window</a> <a href="/site/pricing">Pricing</a></body></html>`))
			case "/site/refund-window":
				_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Supplier refund window</title></head><body><p>Claims after 60 days are refused.</p></body></html>`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		// Cloud answers under /wiki and takes email:token as Basic; Data
		// Center answers under its own path and takes a personal access
		// token as Bearer.
		want, path := "Basic "+base64.StdEncoding.EncodeToString([]byte(secret)), strings.TrimPrefix(r.URL.Path, "/wiki")
		if strings.HasPrefix(r.URL.Path, "/confluence/") {
			want, path = "Bearer "+pat, strings.TrimPrefix(r.URL.Path, "/confluence")
		}
		if r.Header.Get("Authorization") != want {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		results := func(ids ...string) {
			var list []any
			for _, id := range ids {
				list = append(list, pages[id])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": list, "size": len(list)})
		}
		const content = "/rest/api/content/"
		mu.Lock()
		defer mu.Unlock()
		if path == content+"search" {
			cql := r.URL.Query().Get("cql")
			switch {
			case strings.Contains(cql, "ancestor in"):
				results("12")
			case strings.Contains(cql, `title = "Refund approval"`):
				results("9")
			case strings.Contains(cql, `"Refunds"`):
				results("1", "2")
			case strings.Contains(cql, `"refund window"`):
				results("2")
			default:
				results()
			}
			return
		}
		if p, ok := pages[strings.TrimPrefix(path, content)]; ok {
			_ = json.NewEncoder(w).Encode(p)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	// The HTTP tool trusts the stand-in site's certificate, and goes to it
	// straight, not through a proxy the machine may have.
	saved := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = saved }()
	host := strings.TrimPrefix(srv.URL, "https://")
	site := host + "/wiki" // a Cloud site's address, as yourcompany.atlassian.net becomes
	t.Setenv("NO_PROXY", "127.0.0.1")

	h, root := newHub(t)
	h.SetSecret("CONFLUENCE_AUTH", secret)
	src, err := os.ReadFile(filepath.Join("..", "..", "examples/flows/confluence-read.flow.json"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := h.ImportFlow(string(src))
	if err != nil || len(st.Issues) != 0 {
		t.Fatal(err, st.Issues)
	}
	part := func(section, fact string) string {
		b, _ := json.Marshal(map[string]any{"relevant": true, "about": section, "notes": "## " + section + "\n" + fact})
		return string(b)
	}
	collated, _ := json.Marshal(map[string]any{"summary": "Refunds within 30 days.", "used": 4, "conflicts": "- None found.", "gaps": "- Who approves late refunds?", "entries": twoEntries})
	ai := &pageAI{
		terms: `{"terms": ["refund window"], "labels": []}`,
		extract: map[string]string{
			"Refunds":                part("Refund window", "Within 30 days."),
			"Refund approval":        part("Approval", "Over 500 EUR needs a manager."),
			"Limits":                 part("Limits", "At most 2000 EUR."),
			"Refunds in shops":       part("In shops", "Cash refunds only in shops."),
			"Supplier refunds":       part("Suppliers", "Suppliers refund within 10 days."),
			"Supplier refund window": part("Supplier window", "Claims after 60 days are refused."),
		},
		rest: []string{string(collated), twoEntries, `{"done": true, "reason": "Saved."}`},
	}
	h.Agents.Add(ai)
	h.mu.Lock()
	h.agentName = "page-ai"
	h.mu.Unlock()

	// You approve the steps that call Confluence once, as in the app.
	if _, err := h.ApproveFlowCommands(st.Flow.ID, []string{"search", "fetch", "follow1", "follow2", "follow3", "under", "web", "webmore"}); err != nil {
		t.Fatal(err)
	}
	run := func(more map[string]string) FlowRunState {
		t.Helper()
		in := map[string]string{"site": site, "topic": "Refunds", "kb": "Refund knowledge", "secret": "CONFLUENCE_AUTH"}
		for k, v := range more {
			in[k] = v
		}
		r, err := h.RunFlow(st.Flow.ID, FlowRunOptions{Review: "none", Inputs: in})
		if err != nil {
			t.Fatal(err)
		}
		res := waitFlow(t, h, r.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
		if res.Status != "done" {
			t.Fatalf("%s: %s %+v", res.Status, res.Error, res.Steps)
		}
		return res
	}
	res := run(map[string]string{"websites": "https://" + host + "/site/refunds"})

	// what was asked of Confluence: the searches, the pages, a link from a
	// found page, a link from that one, and the pages under the found ones;
	// with links followed two steps away (the default), not the third
	mu.Lock()
	all := strings.Join(asked, "\n")
	mu.Unlock()
	for _, want := range []string{"/content/1?", "/content/2?", "/content/77?", "title+%3D+%22Refund+approval%22", "ancestor+in"} {
		if !strings.Contains(all, want) {
			t.Errorf("Confluence was not asked for %s:\n%s", want, all)
		}
	}
	if strings.Contains(all, "/content/88") {
		t.Errorf("a page three steps away is read only with \"How far to follow links\" at 3:\n%s", all)
	}
	for _, q := range asked {
		if strings.Contains(q, "ancestor+in") {
			v, _ := url.ParseQuery(strings.SplitN(q, "?", 2)[1])
			if cql := v.Get("cql"); !strings.Contains(cql, `ancestor in ("1","2")`) || !strings.Contains(cql, `id not in ("1","2","9","77")`) {
				t.Errorf("the search under the found pages: %s", cql)
			}
		}
	}

	// every page read had its part taken out, and the collate step got
	// them all with their sources and how each was found
	ai.mu.Lock()
	prompts := append([]string(nil), ai.prompts...)
	ai.mu.Unlock()
	var collate string
	extracts := 0
	for _, p := range prompts {
		if strings.Contains(p, "The input is one page, ") {
			extracts++
		}
		if strings.Contains(p, "Collate what the pages (Confluence, and any other websites) say") {
			collate = p
		}
	}
	if extracts != 7 {
		t.Errorf("%d pages had their part taken out, want 7 (5 from Confluence, 2 from the website)", extracts)
	}
	mu.Lock()
	if leaked {
		t.Error("the Confluence secret went to another website")
	}
	mu.Unlock()
	if !strings.Contains(all, "/site/refund-window?") || strings.Contains(all, "/site/pricing") {
		t.Errorf("the website's page about the topic is read, not its others:\n%s", all)
	}
	for _, want := range []string{
		"=== SOURCE: Refunds | https://" + host + "/wiki/spaces/KB/pages/1 | version 4 of 2026-12-01 | found by the search",
		"=== SOURCE: Refund approval | https://" + host + "/wiki/spaces/KB/pages/9 | version 4 of 2026-12-01 | found by a link from another page",
		"=== SOURCE: Limits | https://" + host + "/wiki/spaces/KB/pages/77 | version 4 of 2026-12-01 | found by a link from a linked page",
		"=== SOURCE: Refunds in shops | https://" + host + "/wiki/spaces/KB/pages/12 | version 4 of 2026-12-01 | found by being under a page the search found",
		"=== NOT ABOUT IT: Returns FAQ",
		"At most 2000 EUR.",
		"=== SOURCE: Supplier refunds | https://" + host + "/site/refunds | web page, read 20",
		"| found by a website you named\n\n## Suppliers\nSuppliers refund within 10 days.",
		"=== SOURCE: Supplier refund window | https://" + host + "/site/refund-window | web page, read 20",
		"| found by a link on a website you named",
	} {
		if !strings.Contains(collate, want) {
			t.Errorf("the collate step's input lacks %q:\n%.4000s", want, collate)
		}
	}

	// the entries are saved as their own documents in the knowledge base
	entries := savedEntries(root)
	if len(entries) != 2 || entries["kb-0001"].Entry.Fields["type"] != "policy" || entries["kb-0002"].Entry.Fields["type"] != "how-to" {
		t.Fatalf("%+v", entries)
	}
	report := res.Outputs[len(res.Outputs)-1].Content
	for _, want := range []string{"Pages that matched: 2", "read the best 2, 2 more that they link to (up to 2 steps away), and 1 under them", "Other websites: read 2 pages", "Refund knowledge", "Who approves late refunds"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}

	// three steps away, and no pages under them: the far page is read, and
	// nothing under the found pages is asked for
	mu.Lock()
	asked = nil
	mu.Unlock()
	ai.mu.Lock()
	ai.rest = []string{string(collated), twoEntries, `{"done": true, "reason": "Saved."}`}
	ai.mu.Unlock()
	res = run(map[string]string{"depth": "3", "children": "0"})
	mu.Lock()
	all = strings.Join(asked, "\n")
	mu.Unlock()
	if !strings.Contains(all, "/content/88?") || strings.Contains(all, "ancestor+in") {
		t.Errorf("with links three steps away and no pages under them:\n%s", all)
	}
	if report := res.Outputs[len(res.Outputs)-1].Content; !strings.Contains(report, "3 more that they link to (up to 3 steps away), and 0 under them") {
		t.Errorf("%s", report)
	}
	if entries = savedEntries(root); len(entries) != 2 {
		t.Fatalf("running it again replaces its entries: %+v", entries)
	}

	// Data Center with a personal access token: the address with its path,
	// the token as Bearer, and a link in the Data Center form (pageId=)
	h.SetSecret("CONFLUENCE_AUTH", pat)
	mu.Lock()
	asked = nil
	pages["9"]["body"] = map[string]any{"storage": map[string]any{"value": `<p>Over 500 EUR needs a manager, up to the <a href="https://` + host + `/confluence/pages/viewpage.action?spaceKey=KB&amp;pageId=77">limits</a>.</p>`}}
	mu.Unlock()
	ai.mu.Lock()
	ai.rest = []string{string(collated), twoEntries, `{"done": true, "reason": "Saved."}`}
	ai.prompts = nil
	ai.mu.Unlock()
	res = run(map[string]string{"site": "https://" + host + "/confluence/", "auth": "Personal access token (Data Center or Server)"})
	mu.Lock()
	all = strings.Join(asked, "\n")
	mu.Unlock()
	if strings.Contains(all, "/wiki/") || !strings.Contains(all, "/confluence/rest/api/content/77?") {
		t.Errorf("Data Center is asked under its own path, the pageId link followed:\n%s", all)
	}
	ai.mu.Lock()
	prompts = append([]string(nil), ai.prompts...)
	ai.mu.Unlock()
	if p := strings.Join(prompts, "\n"); !strings.Contains(p, "=== SOURCE: Limits | https://"+host+"/confluence/spaces/KB/pages/77 |") {
		t.Errorf("a Data Center page's link is under its address:\n%.3000s", p)
	}
	if report := res.Outputs[len(res.Outputs)-1].Content; !strings.Contains(report, "Pages that matched: 2") {
		t.Errorf("%s", report)
	}
}
