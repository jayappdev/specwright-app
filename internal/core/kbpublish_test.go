package core

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"workflowstudio/internal/kbbuild"
)

// A stand-in for Confluence's REST API: pages by id, found by title,
// created, updated (the version must go up) and labelled.
type fakeConf struct {
	mu    sync.Mutex
	pages map[string]*fakePage
	next  int
	auth  string
	bad   bool // a request without the secret came
}

type fakePage struct {
	ID, Title, Body, Parent string
	Version                 int
	Labels                  []string
}

func (f *fakeConf) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != f.auth {
		f.bad = true
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	view := func(p *fakePage) map[string]any {
		var ls []any
		for _, l := range p.Labels {
			ls = append(ls, map[string]any{"name": l})
		}
		return map[string]any{"id": p.ID, "title": p.Title, "version": map[string]any{"number": p.Version},
			"metadata": map[string]any{"labels": map[string]any{"results": ls}},
			"body":     map[string]any{"storage": map[string]any{"value": p.Body}},
			"space":    map[string]any{"key": "FEES"}, "_links": map[string]any{"webui": "/spaces/FEES/pages/" + p.ID}}
	}
	rest := strings.TrimPrefix(r.URL.Path, "/wiki/rest/api/content")
	var body map[string]any
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
	}
	storage := func() string {
		b, _ := body["body"].(map[string]any)
		s, _ := b["storage"].(map[string]any)
		v, _ := s["value"].(string)
		return v
	}
	switch {
	case rest == "" && r.Method == "GET":
		var res []any
		for _, p := range f.pages {
			if p.Title == r.URL.Query().Get("title") {
				res = append(res, view(p))
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": res})
	case rest == "" && r.Method == "POST":
		f.next++
		p := &fakePage{ID: strconv.Itoa(f.next), Title: body["title"].(string), Body: storage(), Version: 1}
		if a, _ := body["ancestors"].([]any); len(a) > 0 {
			p.Parent = a[0].(map[string]any)["id"].(string)
		}
		f.pages[p.ID] = p
		_ = json.NewEncoder(w).Encode(view(p))
	case strings.HasSuffix(rest, "/label") && r.Method == "POST":
		p := f.pages[strings.Trim(strings.TrimSuffix(rest, "/label"), "/")]
		p.Labels = append(p.Labels, "kb-managed")
		_ = json.NewEncoder(w).Encode(map[string]any{})
	case r.Method == "PUT":
		p := f.pages[strings.Trim(rest, "/")]
		v, _ := body["version"].(map[string]any)["number"].(float64)
		if int(v) != p.Version+1 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		p.Version, p.Body = int(v), storage()
		_ = json.NewEncoder(w).Encode(view(p))
	case r.Method == "GET":
		if p, ok := f.pages[strings.Trim(rest, "/")]; ok {
			_ = json.NewEncoder(w).Encode(view(p))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestKnowledgePublish(t *testing.T) {
	fc := &fakeConf{pages: map[string]*fakePage{
		"500": {ID: "500", Title: "Knowledge", Version: 1},
		"900": {ID: "900", Title: "Fee code", Body: "<p>Someone's own page.</p>", Version: 3},
	}, next: 1000, auth: "Bearer pat-token"}
	srv := httptest.NewTLSServer(fc)
	defer srv.Close()
	saved := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = saved }()
	t.Setenv("NO_PROXY", "127.0.0.1")

	h, _ := newHub(t)
	h.SetSecret("CONF_PAT", "pat-token")
	root := h.Root()
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "docs/terms.md"), []byte("# Terms\n\n## Waiver\n\nA waiver is a fee not charged.\n\n## Fee code\n\nA fee code names a fee, such as FX-12.\n\n## Dormant account\n\nAn account with no activity for a year.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Terms", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	st, _ := h.KnowledgeBuild(kb.ID)
	var keys []string
	for _, it := range st.Structure.Items {
		keys = append(keys, it.Key)
	}
	if _, err := h.SetKnowledgeTypes(kb.ID, keys, "term"); err != nil {
		t.Fatal(err)
	}
	// one entry for each passage
	var plans []kbbuild.Plan
	for i, k := range keys {
		plans = append(plans, kbbuild.Plan{Title: fmt.Sprintf("Term %d", i+1), Type: "term", Items: []string{k}})
	}
	if st, err = h.SaveKnowledgePlan(kb.ID, plans); err != nil || len(st.Structure.Entries) != 3 {
		t.Fatal(err, len(keys))
	}
	set := kbbuild.PublishSettings{Drafts: true}
	if _, err := h.PublishKnowledge(kb.ID, kbbuild.PublishSettings{}, true, nil); err == nil {
		t.Fatal("no target")
	}
	if _, err := h.PublishKnowledge(kb.ID, set, true, nil); err == nil {
		t.Fatal("nothing written yet")
	}
	titles := []string{"Waiver", "Fee code", "Dormant account"}
	for i, e := range st.Structure.Entries {
		md := fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: term\nstatus: draft\nowner: Fees team\ntags: [fees]\nupdated: 2026-12-19\nsource: Terms\n---\n\n## Summary\n%s is a word the fee rules use.\n\n## Sources\nTerms\n", kbbuild.EntryID(e.Plan), titles[i%3], titles[i%3])
		if st, err = h.SaveKnowledgeEntry(kb.ID, e.ID, md, "you"); err != nil {
			t.Fatal(err)
		}
	}
	n := len(st.Structure.Entries)

	dir := t.TempDir()
	zipPath := filepath.Join(dir, "terms.zip")
	set = kbbuild.PublishSettings{
		Drafts: true, Into: "new", IntoName: "Terms entries", Path: zipPath, Storage: true,
		Confluence: kbbuild.ConfluenceTarget{On: true, Link: srv.URL + "/wiki/spaces/FEES/pages/500", Secret: "CONF_PAT", Auth: "pat"},
		Connector:  kbbuild.ConnectorTarget{On: true, Tool: "no-such-tool"},
	}
	// a dry run changes nothing anywhere
	rep, err := h.PublishKnowledge(kb.ID, set, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Dry || rep.Counts["save"] != n || rep.Counts["write"] != n || rep.Counts["create"] < 2 || rep.Counts["skip"] != 1 || rep.Counts["fail"] != 1 {
		t.Fatalf("%+v", rep.Counts)
	}
	if _, err := os.Stat(zipPath); err == nil || len(fc.pages) != 2 || len(h.loadKBs(root)) != 1 {
		t.Fatal("a dry run wrote something")
	}

	// published: Fee code is someone else's page, so it is left
	set.Connector.On = false
	rep, err = h.PublishKnowledge(kb.ID, set, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if fc.bad || rep.Counts["fail"] != 0 {
		t.Fatalf("%+v %v", rep.Outcomes, fc.bad)
	}
	var index *fakePage
	for _, p := range fc.pages {
		if p.Title == "Terms: knowledge" {
			index = p
		}
	}
	if index == nil || index.Parent != "500" || !strings.Contains(index.Body, `ri:content-title="Waiver"`) {
		t.Fatalf("%+v", fc.pages)
	}
	for _, p := range fc.pages {
		if p.Title == "Waiver" && (p.Parent != index.ID || len(p.Labels) != 1 || !strings.Contains(p.Body, "a word the fee rules use")) {
			t.Fatalf("%+v", p)
		}
	}
	if fc.pages["900"].Body != "<p>Someone's own page.</p>" {
		t.Fatal("someone else's page changed")
	}
	// the zip: each entry, the index, the sources, the manifest
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	zr.Close()
	all := strings.Join(names, "\n")
	for _, want := range []string{"terms/index.md", "terms/sources.md", "terms/manifest.json", "terms/semantic/term/001-waiver.md", "terms/semantic/term/001-waiver.storage.xhtml"} {
		if !strings.Contains(all, want) {
			t.Fatalf("no %s in\n%s", want, all)
		}
	}
	// the drafts: in a new knowledge base, searchable
	st, _ = h.KnowledgeBuild(kb.ID)
	pub := st.Workspace.Published
	if pub.KB != "terms-entries" || len(pub.Files) != n || pub.Last == nil {
		t.Fatalf("%+v", pub)
	}
	if st.Workspace.Publish.Into != "terms-entries" {
		t.Fatalf("the new knowledge base is where drafts go next: %+v", st.Workspace.Publish)
	}

	// overwrite: only the page you confirmed is replaced
	set = kbbuild.PublishSettings{Confluence: kbbuild.ConfluenceTarget{On: true, Link: set.Confluence.Link, Secret: "CONF_PAT", Auth: "pat", Exists: kbbuild.ExistsOverwrite}}
	if rep, _ = h.PublishKnowledge(kb.ID, set, true, nil); rep.Counts["overwrite"] != 1 || rep.Counts["update"] < 2 {
		t.Fatalf("%+v", rep.Counts)
	}
	if rep, _ = h.PublishKnowledge(kb.ID, set, false, nil); fc.pages["900"].Version != 3 || rep.Counts["skip"] != 1 {
		t.Fatalf("replaced without your say: %+v", rep.Counts)
	}
	if rep, _ = h.PublishKnowledge(kb.ID, set, false, []string{"900"}); fc.pages["900"].Version != 4 || !strings.Contains(fc.pages["900"].Body, "a word the fee rules use") || len(fc.pages["900"].Labels) != 1 {
		t.Fatalf("%+v %+v", rep.Counts, fc.pages["900"])
	}

	// append: below the page's own words, in a dated section, not labelled
	fc.pages["900"].Labels, fc.pages["900"].Body = nil, "<p>Someone's own page.</p>"
	set.Confluence.Exists = kbbuild.ExistsAppend
	if rep, _ = h.PublishKnowledge(kb.ID, set, false, nil); rep.Counts["append"] != 1 {
		t.Fatalf("%+v", rep.Counts)
	}
	if b := fc.pages["900"].Body; !strings.HasPrefix(b, "<p>Someone's own page.</p>") || !strings.Contains(b, "<h2>Added ") || len(fc.pages["900"].Labels) != 0 {
		t.Fatal(b)
	}

	// a folder; and a path that is not one you chose is refused
	set = kbbuild.PublishSettings{Path: filepath.Join(dir, "out")}
	if rep, _ = h.PublishKnowledge(kb.ID, set, false, nil); rep.Counts["write"] != n {
		t.Fatalf("%+v", rep.Outcomes)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "index.md")); err != nil {
		t.Fatal(err)
	}
	if rep, _ = h.PublishKnowledge(kb.ID, kbbuild.PublishSettings{Path: "relative/out"}, false, nil); rep.Counts["fail"] != 1 {
		t.Fatalf("%+v", rep.Outcomes)
	}

	// drafts into this knowledge base: searchable there, but not gathered
	// again as passages to build from
	if rep, err = h.PublishKnowledge(kb.ID, kbbuild.PublishSettings{Drafts: true}, false, nil); err != nil || rep.Counts["save"] != n {
		t.Fatalf("%+v %v", rep, err)
	}
	st, _ = h.KnowledgeBuild(kb.ID)
	if st.Workspace.Published.KB != kb.ID || len(st.Gathered.Items) != len(keys) {
		t.Fatalf("%+v %d", st.Workspace.Published, len(st.Gathered.Items))
	}
	for _, it := range st.Gathered.Items {
		if !strings.HasPrefix(it.Doc, "docs/") {
			t.Fatalf("a published draft came back: %+v", it)
		}
	}
}
