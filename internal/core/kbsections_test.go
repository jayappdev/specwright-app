package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/store"
)

// condensedKB: a knowledge base of one document, condensed into a page of
// two sections, the first with a part of its own
func condensedKB(t *testing.T) (*Hub, string, string) {
	t.Helper()
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "policy"), 0o755)
	os.WriteFile(filepath.Join(root, "policy", "refunds.md"), []byte("# Refunds\n\nOpened items may be returned within 30 days. Refunds over 500 EUR need finance (rule FIN-7).\n\nThe refund job runs `refund --order <id>` nightly at 02:00.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Policy", Sources: []KBSource{{Kind: "folder", Value: "policy"}}})
	if err != nil {
		t.Fatal(err)
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	// the condensed page as condensing left it: the section editing works
	// on any page, whatever wrote it
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	// condensing it again: the AI writes it as an entry
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		if c.Started != nil {
			c.Started("run-1")
		}
		if strings.HasPrefix(prompt, "Below are the condensed documents") {
			return "## Topics\n- Refunds", "run-1", store.Usage{}, nil
		}
		return testCondensedEntry("new-1", "Refund window", "Opened items may be returned within 45 days. Refunds over 500 EUR need finance (rule FIN-7). The refund job runs `refund --order <id>` nightly at 02:00."), "run-1", store.Usage{}, nil
	}
	seedCondensed(t, h, kb.ID, "## Returns\n<!-- kb: business rule | summary: When items come back | keywords: return, refund -->\n\n- Opened items: 30 days.\n- Over 500 EUR: finance (FIN-7).\n\n### Exceptions\n<!-- kb: business rule | summary: What is excluded -->\n\n- None.\n\n## Refund job\n<!-- kb: technical runbook | summary: The nightly job -->\n\n```sh\n## not a heading\nrefund --order <id>\n```\n\nRuns at 02:00.")
	st, _ := h.CondenseStatus(kb.ID)
	if len(st.Docs) != 1 || st.Docs[0].File == "" {
		t.Fatalf("%+v", st)
	}
	return h, kb.ID, st.Docs[0].Name
}

// seedCondensed writes a knowledge base's only document's condensed page
// and its state, and indexes them, as condensing would
func seedCondensed(t *testing.T, h *Hub, id, md string) {
	t.Helper()
	root := h.Root()
	srcs, _, err := h.condenseSources(id)
	if err != nil || len(srcs) != 1 {
		t.Fatal(err, srcs)
	}
	s := srcs[0]
	rel := kbCondensedDir + "/" + id + "/docs/" + condenseFileName(s.name, map[string]bool{})
	page := strings.TrimSpace(kbskill.WithIndex(s.name, "# "+s.title+"\n\n"+md, nil))
	os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(rel))), 0o755)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(page+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := loadCondensed(root, id)
	st.Docs = []CondensedDoc{{Name: s.name, Title: s.title, File: rel, Stamp: s.stamp, Bytes: len(s.text), Size: len(page), At: time.Now(), Format: condenseFormat}}
	st.Summary = "## Topics\n- Refunds"
	if err := saveCondensed(root, st); err != nil {
		t.Fatal(err)
	}
	if err := h.indexCondensed(root, id, st.Docs, st.Summary); err != nil {
		t.Fatal(err)
	}
}

func TestKBSections(t *testing.T) {
	h, kb, doc := condensedKB(t)
	page := func() string {
		d, err := h.CondensedDocument(kb, doc)
		if err != nil {
			t.Fatal(err)
		}
		return d.Markdown
	}
	secs, err := h.KBSections(kb, doc)
	if err != nil || len(secs) != 2 {
		t.Fatal(err, secs)
	}
	a, b := secs[0], secs[1]
	// the fields carry the classification; the body has no markers, and a
	// "##" inside a code block is not a section
	if a.Title != "Returns" || a.Kind != "business" || a.Type != "rule" || a.Summary != "When items come back" ||
		strings.Join(a.Keywords, ",") != "return,refund" || strings.Contains(a.Body, "<!--") || !strings.Contains(a.Body, "### Exceptions") {
		t.Fatalf("%+v", a)
	}
	if b.Title != "Refund job" || b.Kind != "technical" || !strings.Contains(b.Body, "## not a heading") {
		t.Fatalf("%+v", b)
	}

	// edit: new title, type and text; the part keeps its marker, the
	// page's index and the contents follow
	got, err := h.SaveKBSection(KBSectionEdit{KB: kb, Doc: doc, Index: 0, Stamp: a.Stamp, Title: "Returns and refunds",
		Kind: "business", Type: "process", Summary: "How returns work", Keywords: []string{"return, RMA"},
		Body: a.Body + "\n\n- Keep the receipt."})
	if err != nil || len(got) != 2 || got[0].Title != "Returns and refunds" || got[0].Type != "process" {
		t.Fatal(err, got)
	}
	md := page()
	for _, want := range []string{"[Returns and refunds](#returns-and-refunds) | Business | process | How returns work | return, RMA",
		"### Exceptions\n<!-- kb: business rule | summary: What is excluded -->", "- Keep the receipt."} {
		if !strings.Contains(md, want) {
			t.Fatalf("%q not in\n%s", want, md)
		}
	}
	if strings.Contains(md, "[Returns](#returns)") {
		t.Fatal("the old title is still in the index:\n" + md)
	}

	// a change made on a page that changed meanwhile is refused
	if _, err := h.SaveKBSection(KBSectionEdit{KB: kb, Doc: doc, Index: 0, Stamp: a.Stamp, Title: "X", Kind: "business", Type: "rule"}); err == nil {
		t.Fatal("a stale edit was saved")
	}
	if _, err := h.SaveKBSection(KBSectionEdit{KB: kb, Doc: doc, Index: 0, Stamp: got[0].Stamp, Title: "X", Kind: "business", Type: "runbook"}); err == nil {
		t.Fatal("a runbook is not a business type")
	}

	// remove: gone from the page, its index, the contents and search
	got, err = h.RemoveKBSection(kb, doc, 1, got[1].Stamp)
	if err != nil || len(got) != 1 {
		t.Fatal(err, got)
	}
	md = page()
	if strings.Contains(md, "Refund job") || strings.Contains(md, "refund --order") {
		t.Fatal("removed section still there:\n" + md)
	}
	root := h.Root()
	contents, _ := os.ReadFile(filepath.Join(condenseDir(root, kb), contentsFile))
	if strings.Contains(string(contents), "Refund job") || !strings.Contains(string(contents), "Returns and refunds") {
		t.Fatal(string(contents))
	}
	st, _ := h.CondenseStatus(kb)
	if st.Docs[0].Edited.IsZero() || len(st.Docs[0].Missing) == 0 { // the original's 02:00 is no longer in it
		t.Fatalf("%+v", st.Docs[0])
	}

	// add one at the end
	got, err = h.SaveKBSection(KBSectionEdit{KB: kb, Doc: doc, Index: -1, Title: "Contacts", Kind: "business", Type: "role", Body: "Finance approves."})
	if err != nil || len(got) != 2 || got[1].Title != "Contacts" || got[1].Guessed {
		t.Fatal(err, got)
	}
}

func TestRedoKBSection(t *testing.T) {
	h, kb, doc := condensedKB(t)
	secs, _ := h.KBSections(kb, doc)
	var prompt string
	condenseCall = func(_ *Hub, _ context.Context, p string, c sideCall) (string, string, store.Usage, error) {
		prompt = p
		return "```markdown\n## Refund job\n<!-- kb: technical runbook | summary: Nightly refunds | keywords: cron -->\n\nRuns `refund --order <id>` every night.\n```", "run-9", store.Usage{}, nil
	}
	r, err := h.RedoKBSection(kb, doc, 1, secs[1].Stamp, "say when it runs", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"say when it runs", "The refund job runs", `"Returns"`, "Refund job"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("%q not in the prompt", want)
		}
	}
	if r.Run != "run-9" || r.Section.Title != "Refund job" || r.Section.Summary != "Nightly refunds" || strings.Contains(r.Section.Body, "<!--") {
		t.Fatalf("%+v", r)
	}
	if strings.Join(r.Lost, ",") != "02:00" { // the old version had it; the new one does not
		t.Fatalf("lost: %v", r.Lost)
	}
	// nothing is saved until it is used
	again, _ := h.KBSections(kb, doc)
	if again[1].Stamp != secs[1].Stamp {
		t.Fatal("the redo was saved")
	}
}

// testCondensedEntry: a reference entry, as the AI writes a condensed
// document
func testCondensedEntry(id, title, facts string) string {
	return "---\nid: " + id + "\ntitle: " + title + "\ntype: reference\nstatus: draft\nowner: Support\ntags: [policy]\nupdated: 2026-12-18\nsource: The document\nas_of: unknown\n---\n\n" +
		"## Summary\nThe facts of " + strings.ToLower(title) + ".\n\n## Data\n" + facts + "\n\n## Sources\nThe document\n"
}
