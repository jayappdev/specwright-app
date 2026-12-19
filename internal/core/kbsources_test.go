package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/kbbuild"
)

// The Knowledge Builder's new source kinds, against an HTTPS stand-in for
// Confluence (Cloud, with email and token) and a public website, and a
// stand-in signed-in browser.
func TestKnowledgeSourcesConfluenceAndWebsites(t *testing.T) {
	const secret = "me@example.com:api-token"
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(secret))
	pages := map[string]map[string]any{
		"100": {"id": "100", "title": "Fees", "body": map[string]any{"storage": map[string]any{"value": "<p>Fees are charged monthly.</p>"}}, "space": map[string]any{"key": "FEES"}, "_links": map[string]any{"webui": "/spaces/FEES/pages/100/Fees"}},
		"101": {"id": "101", "title": "Fee exclusion", "body": map[string]any{"storage": map[string]any{"value": "<h2>Rule</h2><p>Charities pay no fee.</p>"}}, "space": map[string]any{"key": "FEES"}},
		"102": {"id": "102", "title": "Draft fee notes", "body": map[string]any{"storage": map[string]any{"value": "<p>Not ready.</p>"}}, "space": map[string]any{"key": "FEES"}},
	}
	var cqls []string
	leaked := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/site/"):
			if r.Header.Get("Authorization") != "" {
				leaked = true
			}
			w.Header().Set("Content-Type", "text/html")
			switch r.URL.Path {
			case "/site/fees":
				fmt.Fprint(w, `<html><head><title>Our fees</title></head><body><p>Fees for members.</p><a href="/site/fees/refunds">Refunds of fees</a> <a href="/site/careers">Careers</a> <a href="https://elsewhere.example.org/fees">Fees elsewhere</a></body></html>`)
			case "/site/fees/refunds":
				fmt.Fprint(w, `<html><head><title>Fee refunds</title></head><body><p>Fees are refunded within 10 days.</p></body></html>`)
			default:
				fmt.Fprint(w, `<html><head><title>Careers</title></head><body><p>Join us.</p></body></html>`)
			}
			return
		case r.Header.Get("Authorization") != want:
			w.WriteHeader(http.StatusUnauthorized)
			return
		case r.URL.Path == "/wiki/rest/api/content/search":
			cqls = append(cqls, r.URL.Query().Get("cql"))
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"id": "101"}, map[string]any{"id": "102"}}})
			return
		case strings.HasPrefix(r.URL.Path, "/wiki/rest/api/content/"):
			if p, ok := pages[strings.TrimPrefix(r.URL.Path, "/wiki/rest/api/content/")]; ok {
				_ = json.NewEncoder(w).Encode(p)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	saved := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = saved }()
	t.Setenv("NO_PROXY", "127.0.0.1")

	h, _ := newHub(t)
	h.SetSecret("CONFLUENCE_AUTH", secret)
	// a stand-in for the signed-in browser: an intranet page and one it links to
	h.kbBrowse = func(_ context.Context, u string) (builtin.BrowsedPage, error) {
		switch u {
		case "https://intranet.example.com/fees":
			return builtin.BrowsedPage{URL: u, Title: "Fees (intranet)", Text: "Internal fee rules.", Links: []builtin.BatchLink{{Text: "Fee approvals", URL: "https://intranet.example.com/fees/approvals"}}}, nil
		case "https://intranet.example.com/fees/approvals":
			return builtin.BrowsedPage{URL: u, Title: "Fee approvals", Text: "A manager approves fee waivers."}, nil
		}
		return builtin.BrowsedPage{}, fmt.Errorf("not found")
	}
	if _, err := h.Browser.SetDomains([]string{"intranet.example.com"}); err != nil {
		t.Fatal(err)
	}

	conf := srv.URL + "/wiki/spaces/FEES/pages/100/Fees"
	// what is wrong is said when the source is saved
	for _, bad := range []KBSource{
		{Kind: "confluence", Value: conf},
		{Kind: "confluence", Value: "not a link", Args: map[string]string{"secret": "X"}},
		{Kind: "website", Value: "example.org"},
		{Kind: "signedin", Value: "https://not-allowed.example.com/x"},
		{Kind: "connector", Value: "no-such-connector"},
	} {
		if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Bad", Sources: []KBSource{bad}}); err == nil {
			t.Errorf("%s %s: saved", bad.Kind, bad.Value)
		}
	}

	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Fees", Sources: []KBSource{
		{Kind: "confluence", Value: conf, Args: map[string]string{"secret": "CONFLUENCE_AUTH", "auth": "cloud", "exclude": "draft"}},
		{Kind: "website", Value: srv.URL + "/site/fees", Args: map[string]string{"follow": "1", "about": "fee"}},
		{Kind: "signedin", Value: "https://intranet.example.com/fees", Args: map[string]string{"follow": "1"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	kb, err = h.IndexKnowledgeBase(kb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if leaked {
		t.Error("the Confluence secret went to the website")
	}
	if len(cqls) != 1 || cqls[0] != "ancestor = 100 and type = page" {
		t.Fatalf("the pages under the page are found with CQL: %q", cqls)
	}
	docs, err := h.KnowledgeDocuments(kb.ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range docs {
		names = append(names, d.Title)
	}
	got := strings.Join(names, " | ")
	for _, w := range []string{"Fees", "Fee exclusion", "Our fees", "Fee refunds", "Fees (intranet)", "Fee approvals"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
	for _, no := range []string{"Draft fee notes", "Careers", "elsewhere"} {
		if strings.Contains(got, no) {
			t.Errorf("%q should be left out: %s", no, got)
		}
	}
	// what each source gave, and the filter's count
	if len(kb.Stats.Sources) != 3 || kb.Stats.Sources[0].Documents != 2 || kb.Stats.Sources[0].Filtered != 1 || kb.Stats.Sources[1].Documents != 2 || kb.Stats.Sources[2].Documents != 2 {
		t.Fatalf("per source: %+v", kb.Stats.Sources)
	}
	d, err := h.KnowledgeDocument(kb.ID, srv.URL+"/wiki/spaces/FEES/pages/100/Fees")
	if err != nil {
		t.Fatal(err)
	}
	if body := d.Passages[0].Text; !strings.Contains(body, "Fees are charged monthly.") {
		t.Fatalf("the page's text: %q", body)
	}

	// Gather counts each document under the source that gave it
	st, err := h.KnowledgeBuild(kb.ID)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]int{}
	for _, s := range st.Gathered.Sources {
		by[s.Label] = s.Items
	}
	confKey := kbbuild.SourceKey("confluence", conf)
	for _, it := range st.Gathered.Items {
		if strings.Contains(it.Title, "Fee exclusion") && it.Source != confKey {
			t.Fatalf("a Confluence page under its source: %+v", it)
		}
	}
	if st.Sources[0].Label != "Confluence "+strings.TrimPrefix(srv.URL, "https://")+" · page 100 and the pages under it" {
		t.Fatalf("label: %q", st.Sources[0].Label)
	}
	if !strings.HasSuffix(st.Sources[1].Label, "(and links 1 step away)") {
		t.Fatalf("label: %q", st.Sources[1].Label)
	}
	if by["Other documents"] != 0 {
		t.Fatalf("every document has its source: %v", by)
	}

	// the wrong sign-in (a personal access token where Cloud wants email
	// and token) is said in plain words
	wrong, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Wrong", Sources: []KBSource{{Kind: "confluence", Value: conf, Args: map[string]string{"secret": "CONFLUENCE_AUTH", "auth": "pat"}}}})
	if err != nil {
		t.Fatal(err)
	}
	wrong, _ = h.IndexKnowledgeBase(wrong.ID)
	if s := strings.Join(wrong.Stats.Skipped, "\n"); !strings.Contains(s, "did not accept the secret (401)") {
		t.Fatalf("skipped: %s", s)
	}
}

func TestParseConfluenceLinks(t *testing.T) {
	for _, c := range []struct{ in, base, space, page string }{
		{"https://acme.atlassian.net/wiki/spaces/FEES/overview", "https://acme.atlassian.net/wiki", "FEES", ""},
		{"https://acme.atlassian.net/wiki/spaces/FEES/pages/123/Fee+rules", "https://acme.atlassian.net/wiki", "FEES", "123"},
		{"https://wiki.acme.com/confluence/display/OPS/Runbook", "https://wiki.acme.com/confluence", "OPS", ""},
		{"https://wiki.acme.com/pages/viewpage.action?pageId=42", "https://wiki.acme.com", "", "42"},
		{"https://wiki.acme.com/confluence", "https://wiki.acme.com/confluence", "", ""},
	} {
		got, err := kbParseConfluence(KBSource{Kind: "confluence", Value: c.in, Args: map[string]string{"secret": "S"}})
		if err != nil || got.Base != c.base || got.Space != c.space || got.Page != c.page {
			t.Errorf("%s: %+v %v", c.in, got, err)
		}
	}
	c, _ := kbParseConfluence(KBSource{Value: "https://acme.atlassian.net/wiki/spaces/FEES", Args: map[string]string{"secret": "S", "query": `fee "waiver"`}})
	if !c.Cloud || c.search(true) != `space = "FEES" and text ~ "fee \"waiver\"" and type = page` {
		t.Fatalf("%+v %q", c, c.search(true))
	}
	if c, _ := kbParseConfluence(KBSource{Value: "https://wiki.acme.com/x", Args: map[string]string{"secret": "S"}}); c.Cloud || c.scheme() != "Bearer" {
		t.Fatalf("Data Center signs in with a personal access token: %+v", c)
	}
}
