package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

func titles(secs []KBSection) string {
	var t []string
	for _, s := range secs {
		t = append(t, s.Title)
	}
	return strings.Join(t, " | ")
}

// Sections move within their page, and a new one goes where you add it.
func TestMoveAndAddKBSection(t *testing.T) {
	h, kb, doc := condensedKB(t)
	secs, _ := h.KBSections(kb, doc)
	secs, err := h.MoveKBSection(kb, doc, 1, secs[1].Stamp, 0)
	if err != nil || titles(secs) != "Refund job | Returns" {
		t.Fatalf("%v %s", err, titles(secs))
	}
	if _, err := h.MoveKBSection(kb, doc, 0, secs[0].Stamp, -1); err == nil {
		t.Fatal("moving past the first place should be refused")
	}
	if _, err := h.MoveKBSection(kb, doc, 0, "stale", 1); err == nil {
		t.Fatal("a stale stamp should be refused")
	}
	at := 1
	secs, err = h.SaveKBSection(KBSectionEdit{KB: kb, Doc: doc, Index: -1, At: &at, Title: "Who approves", Kind: "business", Type: "rule", Body: "Finance, over 500 EUR."})
	if err != nil || titles(secs) != "Refund job | Who approves | Returns" {
		t.Fatalf("%v %s", err, titles(secs))
	}
	// the page's own index follows the new order
	d, _ := h.CondensedDocument(kb, doc)
	if i, j := strings.Index(d.Markdown, "Refund job"), strings.Index(d.Markdown, "Who approves"); i < 0 || j < i {
		t.Fatalf("page order: %s", d.Markdown)
	}
}

// The whole page is edited without markers; each section keeps its
// classification by its title, a new one gets a guess.
func TestKBPageEditWhole(t *testing.T) {
	h, kb, doc := condensedKB(t)
	p, err := h.KBPage(kb, doc)
	if err != nil || strings.Contains(p.Text, "<!--") || !strings.Contains(p.Text, "## Returns") {
		t.Fatalf("%v %q", err, p.Text)
	}
	// split "Returns" in two and move the job first
	text := strings.Replace(p.Text, "- Over 500 EUR: finance (FIN-7).", "## Approvals\n\n- Over 500 EUR: finance (FIN-7).", 1)
	job := text[strings.Index(text, "## Refund job"):]
	text = strings.Replace(text[:strings.Index(text, "## Refund job")], "## Returns", strings.TrimSpace(job)+"\n\n## Returns", 1)
	secs, err := h.SaveKBPage(KBPageSave{KB: kb, Doc: doc, Stamp: p.Stamp, Text: text})
	if err != nil || titles(secs) != "Refund job | Returns | Approvals" {
		t.Fatalf("%v %s", err, titles(secs))
	}
	if secs[0].Kind != "technical" || secs[0].Type != "runbook" || secs[0].Guessed || secs[1].Summary != "When items come back" || secs[2].Kind == "" {
		t.Fatalf("classifications: %+v", secs)
	}
	if _, err := h.SaveKBPage(KBPageSave{KB: kb, Doc: doc, Stamp: p.Stamp, Text: text}); err == nil {
		t.Fatal("a stale page should be refused")
	}
	p2, _ := h.KBPage(kb, doc)
	if _, err := h.SaveKBPage(KBPageSave{KB: kb, Doc: doc, Stamp: p2.Stamp, Text: "# Refunds\n\nNo sections."}); err == nil {
		t.Fatal("a page without sections should be refused")
	}
}

// The AI's new sections are a proposal with their own classification;
// using it saves them, and says what the page would lose.
func TestResectionKBPage(t *testing.T) {
	h, kb, doc := condensedKB(t)
	condenseCall = func(_ *Hub, _ context.Context, prompt string, _ sideCall) (string, string, store.Usage, error) {
		if !strings.Contains(prompt, "split by audience") || !strings.Contains(prompt, "## Returns") {
			t.Errorf("prompt: %s", prompt)
		}
		return "Here it is:\n\n## Return window\n<!-- kb: business rule | summary: How long -->\n\n- Opened items: 30 days.\n\n## Approvals\n<!-- kb: business process | summary: Who signs off -->\n\n- Over 500 EUR: finance (FIN-7).\n\n## Refund job\n<!-- kb: technical runbook -->\n\n```sh\nrefund --order <id>\n```", "run-9", store.Usage{}, nil
	}
	r, err := h.ResectionKBPage(kb, doc, "split by audience")
	if err != nil || titles(r.Sections) != "Return window | Approvals | Refund job" || r.Run != "run-9" {
		t.Fatalf("%v %+v", err, r)
	}
	if !strings.HasPrefix(r.Text, "# ") || strings.Contains(r.Text, "<!--") || !strings.Contains(r.From, "<!-- kb:") {
		t.Fatalf("text %q", r.Text)
	}
	if !strings.Contains(strings.Join(r.Lost, " "), "02:00") {
		t.Fatalf("lost: %v", r.Lost)
	}
	secs, err := h.SaveKBPage(KBPageSave{KB: kb, Doc: doc, Stamp: r.Stamp, Text: r.Text, From: r.From})
	if err != nil || titles(secs) != "Return window | Approvals | Refund job" || secs[1].Type != "process" || secs[1].Guessed {
		t.Fatalf("%v %+v", err, secs)
	}
}

// Condensing again keeps a page you edited, unless you ask to redo it.
func TestCondenseKeepsEdited(t *testing.T) {
	h, kb, doc := condensedKB(t)
	secs, _ := h.KBSections(kb, doc)
	if _, err := h.MoveKBSection(kb, doc, 1, secs[1].Stamp, 0); err != nil {
		t.Fatal(err)
	}
	// the original changes
	os.WriteFile(filepath.Join(h.Root(), "policy", "refunds.md"), []byte("# Refunds\n\nOpened items may be returned within 45 days.\n"), 0o644)
	if _, err := h.IndexKnowledgeBase(kb); err != nil {
		t.Fatal(err)
	}
	plan, err := h.PlanCondense(kb)
	if err != nil || plan.ToDo != 1 || plan.Edited != 1 {
		t.Fatalf("%v %+v", err, plan)
	}
	wait := func() CondenseState {
		for i := 0; i < 300; i++ {
			if st, _ := h.CondenseStatus(kb); !st.Running {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still condensing")
		return CondenseState{}
	}
	if _, err := h.CondenseKnowledgeBase(kb, false); err != nil {
		t.Fatal(err)
	}
	st := wait()
	if len(st.Docs) != 1 || !st.Docs[0].Changed || st.Docs[0].Edited.IsZero() {
		t.Fatalf("kept: %+v", st.Docs)
	}
	if secs, _ := h.KBSections(kb, doc); titles(secs) != "Refund job | Returns" {
		t.Fatalf("the edit should stay: %s", titles(secs))
	}
	if _, err := h.CondenseKnowledgeBase(kb, true); err != nil {
		t.Fatal(err)
	}
	st = wait()
	if len(st.Docs) != 1 || st.Docs[0].Changed || !st.Docs[0].Edited.IsZero() {
		t.Fatalf("redone: %+v", st.Docs)
	}
	if secs, _ := h.KBSections(kb, doc); titles(secs) != "Returns | Refund job" {
		t.Fatalf("condensed again: %s", titles(secs))
	}
}
