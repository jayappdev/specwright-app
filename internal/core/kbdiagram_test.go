package core

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/store"
)

// a 1×1 PNG
const testPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func TestKnowledgeDiagram(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "fees.md"), []byte("# Fees\n\nThe transfer fee is 2 euros.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Payments", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.AddKnowledgeDiagram(kb.ID, "notes.txt", base64.StdEncoding.EncodeToString([]byte("not a picture"))); err == nil {
		t.Fatal("only pictures")
	}
	st, err := h.AddKnowledgeDiagram(kb.ID, "payment_flow.png", "data:image/png;base64,"+testPNG)
	if err != nil {
		t.Fatal(err)
	}
	d := st.Workspace.Diagrams[0]
	if d.Title != "Payment flow" || d.Image != ".codegen/knowledge/diagrams/"+kb.ID+"/payment-flow.png" || d.Text != "" {
		t.Fatalf("%+v", d)
	}
	if len(h.loadKBs(root)[0].Sources) != 1 {
		t.Fatal("not read yet: the knowledge base does not read it")
	}

	var prompts []string
	var files [][]string
	answer := "KIND: sequence\nTITLE: Card payment\n===\n# Participants\n\nShop, Bank.\n\n1. Shop sends the payment to Bank.\n\n```mermaid\nsequenceDiagram\nShop->>Bank: pay\n```\n===\nQUESTIONS:\n- What does the dashed arrow mean?\n- Who is \"PSP\"?\n"
	old := condenseCall
	condenseCall = func(h *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		prompts = append(prompts, prompt)
		files = append(files, c.Files)
		return answer, "run-1", store.Usage{}, nil
	}
	t.Cleanup(func() { condenseCall = old })

	if st, err = h.AnalyzeKnowledgeDiagram(kb.ID, d.ID, ""); err != nil {
		t.Fatal(err)
	}
	if len(files[0]) != 1 || !strings.HasSuffix(files[0][0], "payment-flow.png") {
		t.Fatalf("the picture goes with the call: %v", files)
	}
	d = st.Workspace.Diagrams[0]
	if d.Kind != "sequence" || d.Title != "Card payment" || d.Open() != 2 || d.By != "ai" || d.Run != "run-1" {
		t.Fatalf("%+v", d)
	}
	b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
	for _, want := range []string{"# Card payment\n", "![Card payment](payment-flow.png)", "Kind: Sequence diagram", "## Participants", "```mermaid", "## Open questions", "- Who is \"PSP\"?"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("no %q in\n%s", want, b)
		}
	}
	kbs := h.loadKBs(root)
	if len(kbs[0].Sources) != 2 || kbs[0].Sources[1].Args["diagram"] != "Card payment" || kbs[0].Stats.Documents != 2 {
		t.Fatalf("read as a source: %+v", kbs[0])
	}
	if src := st.Sources[len(st.Sources)-1]; src.Label != "Diagram: Card payment" {
		t.Fatalf("%+v", src)
	}

	// answered, edited by hand, then read again with the answer
	qs := d.Questions
	qs[1].A = "The payment service provider."
	if st, err = h.SaveKnowledgeDiagram(kb.ID, d.ID, KBDiagramEdit{Title: d.Title, Kind: "sequence", Text: d.Text + "\n\n2. Bank answers.", Questions: qs}); err != nil {
		t.Fatal(err)
	}
	d = st.Workspace.Diagrams[0]
	if d.By != "you" || len(d.Versions) != 1 || d.Open() != 1 {
		t.Fatalf("%+v", d)
	}
	b, _ = os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
	if !strings.Contains(string(b), "## Clarified\n\n- **Who is \"PSP\"?** The payment service provider.") || !strings.Contains(string(b), "2. Bank answers.") {
		t.Fatalf("%s", b)
	}
	if _, err := h.SaveKnowledgeDiagram(kb.ID, d.ID, KBDiagramEdit{Kind: "poem"}); err == nil {
		t.Fatal("a kind not known")
	}
	answer = "KIND: sequence\nTITLE: Something else\n===\nShop pays Bank through the PSP.\n===\nQUESTIONS:\n- Who is \"PSP\"?\nnone"
	if st, err = h.AnalyzeKnowledgeDiagram(kb.ID, d.ID, "the lanes are teams"); err != nil {
		t.Fatal(err)
	}
	p := prompts[len(prompts)-1]
	for _, want := range []string{"WHAT THE PERSON ANSWERED", "<<<The payment service provider.>>>", "AN EARLIER READING", "2. Bank answers.", "<<<the lanes are teams>>>"} {
		if !strings.Contains(p, want) {
			t.Fatalf("no %q in the prompt", want)
		}
	}
	d = st.Workspace.Diagrams[0]
	if d.Title != "Card payment" || len(d.Questions) != 1 || d.Questions[0].A == "" || len(d.Versions) != 2 {
		t.Fatalf("a title you kept, answers kept, asked once: %+v", d)
	}
	if st, err = h.RestoreKnowledgeDiagram(kb.ID, d.ID, 1); err != nil || !strings.Contains(st.Workspace.Diagrams[0].Text, "2. Bank answers.") {
		t.Fatal(err)
	}

	// Publish to a folder carries the picture
	out := filepath.Join(t.TempDir(), "out")
	imgs := kbDiagramFiles(root, st.Workspace)
	if len(imgs) != 1 || imgs["images/payment-flow.png"] == nil {
		t.Fatalf("%v", imgs)
	}
	rep := kbbuild.Report{Counts: map[string]int{}}
	kbPubFiles(kbs[0], kbbuild.PublishSettings{Path: out}, nil, imgs, false, &rep)
	if b, err := os.ReadFile(filepath.Join(out, "sources.md")); err != nil || !strings.Contains(string(b), "![payment-flow](images/payment-flow.png)") {
		t.Fatalf("%s %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(out, "images", "payment-flow.png")); err != nil {
		t.Fatal(err)
	}

	// taken out: its files and its source go
	if st, err = h.RemoveKnowledgeDiagram(kb.ID, d.ID); err != nil || len(st.Workspace.Diagrams) != 0 {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(d.Image))); !os.IsNotExist(err) {
		t.Fatal("the picture is removed")
	}
	if kbs = h.loadKBs(root); len(kbs[0].Sources) != 1 || kbs[0].Stats.Documents != 1 {
		t.Fatalf("%+v", kbs[0])
	}
}
