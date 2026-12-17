package core

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

func TestPrepareConfluence(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	write := func(s string) { os.WriteFile(filepath.Join(root, "docs", "refunds.md"), []byte(s), 0o644) }
	write("# Refunds\n\n## Refund within 30 days\nA customer must ask for a refund within 30 days. Refunds over 500 EUR need approval.\n\n" +
		"## Refund request\nA refund request means a customer's ask for money back; it is open, approved or paid.\n\n" +
		"## Refund API\nThe refund service takes `POST /v1/refunds` with a JSON body; the `refund` table keeps its `status` column.\n")
	kb, _ := h.SaveKnowledgeBase(KnowledgeBase{Name: "Support", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	plan, err := h.PlanConfluence(kb.ID)
	if err != nil || plan.Source != "original" || plan.Business != 2 || plan.Technical != 1 {
		t.Fatalf("%v %+v", err, plan)
	}
	var calls atomic.Int32
	var planPrompt atomic.Value
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		calls.Add(1)
		c.Started("run")
		u := store.Usage{InputTokens: 10}
		if strings.HasPrefix(prompt, "Arrange the sections") {
			planPrompt.Store(prompt)
			return "```json\n" + `{"pages":[
				{"id":"refunds","title":"Refunds","kind":"business","type":"capability","domain":"Payments","purpose":"Money back for customers.","keywords":["refund"],"sections":["S1","S99"]},
				{"id":"Refund Request","title":"Refund request","kind":"business","type":"rule","parent":"refunds","sections":["S2","S1"]},
				{"id":"billing","title":"Billing platform","kind":"technical","type":"component","implements":["refunds","nope"],"sections":[]},
				{"id":"refund-service","title":"Refund service","kind":"technical","type":"component","parent":"billing","implements":["refunds"],"sections":["S3"]},
				{"id":"empty","title":"Empty","kind":"business","type":"capability","sections":[]}
			]}` + "\n```", "run", u, nil
		}
		// a page: its sources' lines, under one marked section
		src := prompt[strings.Index(prompt, "<<<")+3 : strings.LastIndex(prompt, ">>>")]
		var keep []string
		for _, l := range strings.Split(src, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "=== FROM") {
				keep = append(keep, l)
			}
		}
		kind := "business rule"
		if strings.Contains(prompt, "a Technical") {
			kind = "technical api"
		}
		return "## Details\n<!-- kb: " + kind + " | summary: The details. -->\n" + strings.Join(keep, "\n"), "run", u, nil
	}
	wait := func() ConfluenceState {
		t.Helper()
		for i := 0; i < 300; i++ {
			if st, _ := h.ConfluenceStatus(kb.ID); !st.Running {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still preparing")
		return ConfluenceState{}
	}
	if _, err := h.PrepareConfluence(kb.ID, nil); err != nil {
		t.Fatal(err)
	}
	st := wait()
	if st.Error != "" || st.Sections != 3 || calls.Load() != 4 { // the plan, three pages (Billing platform has only pages under it: no call)
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	pp, _ := planPrompt.Load().(string)
	if !strings.Contains(pp, "S3 | technical") || !strings.Contains(pp, "Knowledge skill: technical knowledge") {
		t.Fatalf("plan prompt: %s", pp)
	}
	got := map[string]string{}
	for _, p := range st.Tree.Pages {
		got[p.ID] = p.Type + "/" + p.Parent + "/" + strings.Join(p.Sources, ",") + "/" + strings.Join(p.Implements, ",")
		if p.Error != "" || len(p.Missing) != 0 {
			t.Errorf("%s: %s %v", p.ID, p.Error, p.Missing)
		}
	}
	want := map[string]string{
		"refunds":        "capability//docs/refunds.md#Refunds › Refund within 30 days/",
		"refund-request": "sub-capability/refunds/docs/refunds.md#Refunds › Refund request/",
		"billing":        "system///refunds", // the plan's unknown "nope" dropped
		"refund-service": "component/billing/docs/refunds.md#Refunds › Refund API/refunds",
	}
	if len(got) != len(want) {
		t.Fatalf("pages: %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	idx, err := h.ConfluencePage(kb.ID, "index")
	if err != nil || !strings.Contains(idx.Markdown, "| [Refunds](refunds.md) | Payments | Money back for customers. | refund | [Refund request](refund-request.md) | [Billing platform](billing.md), [Refund service](refund-service.md) |") {
		t.Fatalf("%v\n%s", err, idx.Markdown)
	}
	pg, err := h.ConfluencePage(kb.ID, "refund-service")
	if err != nil || !strings.Contains(pg.Markdown, "| Implements | [Refunds](refunds.md) |") || !strings.Contains(pg.Storage, `ri:content-title="Refunds"`) || !strings.Contains(pg.Markdown, "`POST /v1/refunds`") {
		t.Fatalf("%v\n%s\n%s", err, pg.Markdown, pg.Storage)
	}
	zp := filepath.Join(t.TempDir(), "support-confluence.zip")
	if _, err := h.ExportConfluence(kb.ID, zp); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(zp)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range z.File {
		names[f.Name] = true
	}
	z.Close()
	for _, n := range []string{"support-confluence/manifest.json", "support-confluence/pages/index.xhtml", "support-confluence/pages/refund-service.md", "support-confluence/publish-to-confluence.mjs"} {
		if !names[n] {
			t.Errorf("no %s in %v", n, names)
		}
	}
	if st, _ := h.ConfluenceStatus(kb.ID); st.Exported != zp || st.ExportedAt.IsZero() || st.Stale != 0 || st.Replan {
		t.Fatalf("after the zip: %+v", st)
	}
	// again, nothing changed: no AI call
	calls.Store(0)
	h.PrepareConfluence(kb.ID, nil)
	if st = wait(); calls.Load() != 0 || st.Total != 0 {
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	// one section's text changed: that page only, with the same plan
	write("# Refunds\n\n## Refund within 30 days\nA customer must ask for a refund within 45 days. Refunds over 500 EUR need approval.\n\n" +
		"## Refund request\nA refund request means a customer's ask for money back; it is open, approved or paid.\n\n" +
		"## Refund API\nThe refund service takes `POST /v1/refunds` with a JSON body; the `refund` table keeps its `status` column.\n")
	h.IndexKnowledgeBase(kb.ID)
	// the prepared page is older than its section now, and says so
	if st, _ := h.ConfluenceStatus(kb.ID); st.Stale != 1 || st.Replan {
		t.Fatalf("stale: %d %v", st.Stale, st.Replan)
	}
	h.PrepareConfluence(kb.ID, nil)
	if st = wait(); calls.Load() != 1 || st.Total != 1 || st.Stale != 0 || st.Exported != zp {
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	// business only: planned again, technical pages gone
	calls.Store(0)
	h.PrepareConfluence(kb.ID, []string{"business"})
	st = wait()
	for _, p := range st.Tree.Pages {
		if p.Kind != "business" {
			t.Errorf("a %s page: %s", p.Kind, p.ID)
		}
	}
	if _, err := os.Stat(filepath.Join(confluenceDir(root, kb.ID), "pages", "refund-service.md")); !os.IsNotExist(err) {
		t.Error("a page no longer in the tree is left")
	}
	if err := h.DeleteKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(confluenceDir(root, kb.ID)); !os.IsNotExist(err) {
		t.Error("the pages are left after deleting")
	}
}
