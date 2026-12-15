package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/store"
	"workflowstudio/internal/workflow"
)

func TestFeedbackProposeAndApply(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "policy"), 0o755)
	os.WriteFile(filepath.Join(root, "policy", "refunds.md"), []byte("# Refunds\n\nReturns within 14 days.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Policy", Sources: []KBSource{{Kind: "folder", Value: "policy"}}})
	if err != nil {
		t.Fatal(err)
	}
	h.IndexKnowledgeBase(kb.ID)
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "refunds", Content: "---\nname: refunds\ndescription: How to refund\n---\n\n# Refunds\n\n1. Open the order.\n"}); err != nil {
		t.Fatal(err)
	}
	var prompt string
	old := feedbackCall
	t.Cleanup(func() { feedbackCall = old })
	feedbackCall = func(_ *Hub, _, p string) (string, store.Usage, error) {
		prompt = p
		return "```json\n" + `{"proposals":[
			{"kind":"knowledge","target":"` + kb.ID + `","title":"Return window","text":"- Returns: within 30 days (since 2026-11), not 14.","why":"the answer said 14"},
			{"kind":"skill","target":"refunds","title":"Check the warranty first","text":"1. Check the warranty before refunding.","why":"step missed"},
			{"kind":"skill","target":"new:Order Checks","title":"Totals","text":"- Compare totals with the invoice.","why":""},
			{"kind":"knowledge","target":"","title":"empty","text":"","why":""}
		]}` + "\n```", store.Usage{InputTokens: 10}, nil
	}
	if _, err := h.ProposeFeedback(FeedbackRequest{Rating: "up"}); err == nil {
		t.Fatal("a thumbs up with no comment gives the AI nothing")
	}
	res, err := h.ProposeFeedback(FeedbackRequest{
		Rating: "down", Comment: "It is 30 days now, and check the warranty first",
		Question: "How long do customers have to return?\nmore", Answer: "14 days.",
		KBs: []string{kb.ID}, Skills: []string{".codegen/skills/project/refunds/SKILL.md"}, From: "Ask AI",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt, "(connected)") || !strings.Contains(prompt, "1. Open the order.") || !strings.Contains(prompt, "thumbs down") {
		t.Fatal(prompt)
	}
	if len(res.Proposals) != 3 {
		t.Fatalf("%+v", res.Proposals)
	}
	k, s, n := res.Proposals[0], res.Proposals[1], res.Proposals[2]
	if k.Target != kb.ID || k.New || k.Question != "How long do customers have to return?" || s.Target != "refunds" || s.New || n.Target != "order-checks" || !n.New {
		t.Fatalf("%+v", res.Proposals)
	}
	// knowledge: the corrections notes file, indexed
	a, err := h.ApplyFeedback(k)
	if err != nil || a.File != ".codegen/knowledge/notes/corrections-"+kb.ID+".md" {
		t.Fatal(err, a)
	}
	k.Title, k.Text = "Approval", "- Refunds over 500 EUR: finance approves."
	if _, err := h.ApplyFeedback(k); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, a.File))
	if !strings.Contains(string(b), "# Corrections and decisions") || !strings.Contains(string(b), "within 30 days") || !strings.Contains(string(b), "finance approves") {
		t.Fatal(string(b))
	}
	if x, _, err := h.openKB(kb.ID); err != nil {
		t.Fatal(err)
	} else {
		ps, _ := x.Search("finance approves", 3)
		x.Close()
		if len(ps) == 0 {
			t.Fatal("the correction is not indexed")
		}
	}
	// skill: a new version of the project skill
	a, err = h.ApplyFeedback(s)
	if err != nil || a.Version == "" {
		t.Fatal(err, a)
	}
	vs, _ := h.SkillVersions("refunds")
	if len(vs.Versions) < 2 {
		t.Fatalf("the version before is kept: %+v", vs)
	}
	b, _ = os.ReadFile(filepath.Join(root, a.File))
	if !strings.Contains(string(b), "1. Open the order.") || !strings.Contains(string(b), "## Learned from feedback") || !strings.Contains(string(b), "Check the warranty") {
		t.Fatal(string(b))
	}
	// a new skill
	if a, err = h.ApplyFeedback(n); err != nil || a.Name != "order-checks" {
		t.Fatal(err, a)
	}
	// a new knowledge base
	a, err = h.ApplyFeedback(FeedbackProposal{Kind: "knowledge", TargetName: "Sales rules", New: true, Title: "Discounts", Text: "- Max 10%."})
	if err != nil || a.File != ".codegen/knowledge/notes/corrections-"+a.Target+".md" {
		t.Fatal(err, a)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".codegen/feedback/feedback.jsonl")); strings.Count(string(b), "\n") < 5 {
		t.Fatal(string(b))
	}
}

func TestFeedbackOrgSkillGoesToAProjectSkill(t *testing.T) {
	h, _ := flowHub(t)
	p := FeedbackProposal{Kind: "skill", Target: "new:Billing!", Text: "x"}
	if p, ok := h.checkProposal(h.Root(), nil, nil, p); !ok || p.Target != "billing" || !p.New {
		t.Fatalf("%+v", p)
	}
	org := []workflow.Library{{Kind: "skill", Name: "billing", Scope: "global"}}
	if p, ok := h.checkProposal(h.Root(), nil, org, FeedbackProposal{Kind: "skill", Target: "billing", Text: "x"}); !ok || p.Target != "billing-project" || !p.New {
		t.Fatalf("an organisation's skill is read-only: %+v", p)
	}
	res, err := parseProposals("Here you go:\n{\"proposals\":[],\"note\":\"praise only\"}")
	if err != nil || res.Note != "praise only" {
		t.Fatal(err, res)
	}
	if _, err := parseProposals("no json"); err == nil {
		t.Fatal("not JSON")
	}
}
