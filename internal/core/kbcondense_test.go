package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

func TestCondenseMissing(t *testing.T) {
	orig := "Refunds within 30 days, up to 1,000 EUR (15%). See FR-012 and `refund_window` in src/policy/Refund.java, " +
		"orderId and https://example.com/rma; mail returns@example.com. Step 3 is optional."
	if m := condenseMissing(orig, orig); len(m) != 0 {
		t.Fatal("all kept:", m)
	}
	cond := "Refunds: 30 days, max 1000 EUR (15%). FR-012; `refund_window` (src/policy/Refund.java); orderId; RETURNS@example.com."
	got := condenseMissing(orig, cond)
	if !slices.Equal(got, []string{"https://example.com/rma"}) || len(condenseMissing("Ship in 2 days, 3 kg max.", "Ship in 2 days, max 3kg.")) != 0 ||
		!slices.Equal(condenseMissing("Ship in 2 days.", "Ship in 5 days."), []string{"2 days"}) {
		t.Fatal(got) // 1,000 = 1000, emails ignore case, "3" is too common to check
	}
}

func TestCondenseKnowledgeBase(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "policy"), 0o755)
	write := func(n, s string) { os.WriteFile(filepath.Join(root, "policy", n), []byte(s), 0o644) }
	write("refunds.md", "# Refunds\n\nThank you for reading. Customers may return opened items within 30 days. Refunds over 500 EUR need approval by finance (rule FIN-7).\n\nTo refund:\n\n1. Open the order.\n2. Run `refund --order <id>`.\n")
	write("shipping.md", "# Shipping\n\nIslands take 5 days. Parcels over 30 kg go by freight.\n")
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Policy", Sources: []KBSource{{Kind: "folder", Value: "policy"}}})
	if err != nil {
		t.Fatal(err)
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	// the AI: drops "FIN-7" the first time, puts it back when asked
	var calls atomic.Int32
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	refund := func(extra string) string {
		return testCondensedEntry("new-1", "Refund rules", "- Opened items: return within 30 days.\n- Refunds over 500 EUR: finance approves."+extra+"\n- To refund: open the order, run `refund --order <id>`.")
	}
	ship := func() string {
		return testCondensedEntry("new-1", "Shipping times", "- Islands: 5 days.\n- Over 30 kg: freight.")
	}
	script := func(prompt string) (string, store.Usage, error) {
		u := store.Usage{InputTokens: 100, OutputTokens: 20}
		switch {
		case strings.HasPrefix(prompt, "Below are the condensed documents"):
			return "## Topics\n- Refunds and shipping\n\n## Key terms\nrefund (money back), freight (pallet)\n\n## Answers questions like\n- Can I return an opened item?", u, nil
		case strings.Contains(prompt, "THE ENTRIES LEAVE OUT"): // what they left out, put back
			if strings.Contains(prompt, "Islands take 5 days") {
				t.Error("only the refunds left something out")
			}
			if !strings.Contains(prompt, "FIN-7") {
				return ship(), u, nil // it cannot fix this one
			}
			return refund("\n- Refunds over 500 EUR: rule FIN-7."), u, nil
		case strings.Contains(prompt, "=== DOCUMENT 2"): // both short documents in one call
			return "=== DOCUMENT 1\n```markdown\n" + refund("") + "```\n=== DOCUMENT 2\n" + ship(), u, nil
		default:
			return ship(), u, nil
		}
	}
	var pmu sync.Mutex
	var parents []string // each call continues the one before: one Ask AI conversation
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		id := fmt.Sprintf("run-%d", calls.Add(1))
		pmu.Lock()
		parents = append(parents, c.Parent)
		pmu.Unlock()
		c.Started(id)
		out, u, err := script(prompt)
		return out, id, u, err
	}
	wait := func() CondenseState {
		t.Helper()
		for i := 0; i < 200; i++ {
			st, _ := h.CondenseStatus(kb.ID)
			if !st.Running {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still condensing")
		return CondenseState{}
	}
	plan, err := h.PlanCondense(kb.ID)
	if err != nil || plan.Documents != 2 || plan.ToDo != 2 || plan.Calls != 2 || plan.Parallel != 3 { // the two short documents together, the summary
		t.Fatalf("%v %+v", err, plan)
	}
	if _, err := h.CondenseKnowledgeBase(kb.ID, false); err != nil {
		t.Fatal(err)
	}
	st := wait()
	if st.Error != "" || len(st.Docs) != 2 || st.Done != 2 || !strings.Contains(st.Summary, "## Key terms") || st.Usage.InputTokens == 0 {
		t.Fatalf("%+v", st)
	}
	if n := calls.Load(); n != 3 { // both documents in one call, one fix for what refunds left out, the summary
		t.Fatal("AI calls:", n)
	}
	if st.Calls != 3 || st.CallsPlan != 3 { // planned 2, the fix added one
		t.Fatalf("progress: %d of %d requests", st.Calls, st.CallsPlan)
	}
	if st.Conversation != "run-1" || st.Run != "run-3" || !slices.Equal(parents, []string{"", "run-1", "run-1"}) {
		t.Fatalf("one Ask AI conversation: %s %s %v", st.Conversation, st.Run, parents)
	}
	for _, d := range st.Docs {
		if len(d.Missing) != 0 || d.Error != "" || d.Size == 0 || d.Entry == "" || d.Source == "" {
			t.Fatalf("%+v", d)
		}
	}
	// each document is the knowledge entries it became, one page each
	doc, err := h.CondensedDocument(kb.ID, "policy/refunds.md")
	if err != nil || !strings.Contains(doc.Markdown, "finance approves.\n- Refunds over 500 EUR: rule FIN-7.") || !strings.Contains(doc.Markdown, "type: reference") || strings.Contains(doc.Markdown, "```markdown") {
		t.Fatal(err, doc.Markdown)
	}
	// search reads the condensed versions once asked to; the key terms
	// help the AI pick the knowledge base
	ctx := context.Background()
	search := func(q string) string {
		out, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": q, "kb": kb.ID})
		return out
	}
	if s := search("thank you for reading"); !strings.Contains(s, "Thank you") {
		t.Fatal("the originals first:", s)
	}
	if _, err := h.SetKnowledgeUse(kb.ID, "condensed"); err != nil {
		t.Fatal(err)
	}
	if s := search("thank you for reading"); strings.Contains(s, "Thank you") {
		t.Fatal("the filler is gone in the condensed versions:", s)
	}
	if s := search("finance approves"); !strings.Contains(s, "(condensed)") {
		t.Fatal(s)
	}
	if list, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{}); !strings.Contains(list, "Key terms: refund (money back)") {
		t.Fatal(list)
	}
	if _, err := h.SetKnowledgeUse(kb.ID, "everything"); err == nil {
		t.Fatal("an unknown use")
	}
	// again, nothing changed: no AI call at all
	calls.Store(0)
	if p, _ := h.PlanCondense(kb.ID); p.ToDo != 0 {
		t.Fatalf("%+v", p)
	}
	h.CondenseKnowledgeBase(kb.ID, false)
	if st = wait(); st.Total != 0 || len(st.Docs) != 2 || calls.Load() != 0 {
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	// one document changed (and indexed): only it, and the summary again
	write("shipping.md", "# Shipping\n\nIslands take 2 days now. Parcels over 30 kg go by freight.\n")
	h.IndexKnowledgeBase(kb.ID)
	h.CondenseKnowledgeBase(kb.ID, false)
	st = wait()
	if st.Total != 1 || calls.Load() != 3 { // the document, a fix for what it dropped, the summary
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	// the AI's version of shipping still lacks "2 days": flagged for review
	for _, d := range st.Docs {
		if d.srcKey() == "policy/shipping.md" && d.Bytes > 0 && !slices.Contains(d.Missing, "2 days") {
			t.Fatalf("not flagged: %+v", d)
		}
	}
	// deleting the knowledge base takes its condensed versions too
	if err := h.DeleteKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(condenseDir(root, kb.ID)); !os.IsNotExist(err) {
		t.Fatal("condensed versions left:", err)
	}
}

func TestCondenseUnitsAndMerge(t *testing.T) {
	src := func(n string, size int) condenseSource {
		return condenseSource{name: n, title: n, text: strings.Repeat("x", size)}
	}
	units := condenseUnits([]condenseSource{src("a", 100), src("big", 5000), src("b", 2900), src("c", 10), src("huge", 45000)})
	got := []string{}
	calls := 0
	for _, u := range units {
		var names []string
		for _, s := range u {
			names = append(names, s.name)
		}
		got = append(got, strings.Join(names, "+"))
		calls += unitCalls(u)
	}
	if !slices.Equal(got, []string{"big", "huge", "a+b+c"}) || calls != 1+3+1 {
		t.Fatal(got, calls)
	}
	var many []condenseSource
	for i := 0; i < 10; i++ {
		many = append(many, src(fmt.Sprint(i), 10))
	}
	if u := condenseUnits(many); len(u) != 2 || len(u[0]) != condenseBatchMax {
		t.Fatal(len(u))
	}
	parts := splitBatch("preamble\n=== DOCUMENT 1\n## A\n- one\n=== DOCUMENT 2: Title\n## B\n")
	if parts[1] != "## A\n- one" || parts[2] != "## B" || len(parts) != 2 {
		t.Fatalf("%v", parts)
	}
	md := "## What to do\n### Refunds\n- 30 days.\n\n### Shipping\n- 5 days.\n\n## How to do\n1. Open it."
	out := mergeAdditions(md, "### Refunds\n- Over 500 EUR: FIN-7.\n### Warranty\n- 2 years.\n## How to do\n2. Check the warranty.")
	want := "## What to do\n### Refunds\n- 30 days.\n- Over 500 EUR: FIN-7.\n\n### Shipping\n- 5 days.\n\n## How to do\n1. Open it.\n2. Check the warranty.\n\n### Warranty\n- 2 years."
	if out != want {
		t.Fatalf("%q", out)
	}
}

func TestCondenseRunsThreeAtATime(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "big"), 0o755)
	for i := 0; i < 6; i++ {
		os.WriteFile(filepath.Join(root, "big", fmt.Sprintf("d%d.md", i)), []byte(fmt.Sprintf("# Doc %d\n\n%s\n", i, strings.Repeat("Orders ship from the warehouse. ", 150))), 0o644)
	}
	kb, _ := h.SaveKnowledgeBase(KnowledgeBase{Name: "Big", Sources: []KBSource{{Kind: "folder", Value: "big"}}})
	h.IndexKnowledgeBase(kb.ID)
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	var mu sync.Mutex
	now, most, n := 0, 0, 0
	parents := map[string]int{}
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		mu.Lock()
		n++
		id := fmt.Sprintf("run-%d", n)
		now++
		most = max(most, now)
		parents[c.Parent]++
		mu.Unlock()
		c.Started(id)
		time.Sleep(60 * time.Millisecond)
		mu.Lock()
		now--
		mu.Unlock()
		if strings.HasPrefix(prompt, "Below are the condensed documents") {
			return "## Topics\n- Orders", id, store.Usage{}, nil
		}
		return testCondensedEntry("new-1", "Warehouse shipping", "- Orders ship from the warehouse."), id, store.Usage{}, nil
	}
	if _, err := h.CondenseKnowledgeBase(kb.ID, false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		if st, _ := h.CondenseStatus(kb.ID); !st.Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st, _ := h.CondenseStatus(kb.ID)
	if st.Done != 6 || len(st.Docs) != 6 || st.Error != "" {
		t.Fatalf("%+v", st)
	}
	if most != condenseParallel || n != 7 || parents[""] != 1 || parents["run-1"] != 6 {
		t.Fatalf("at most %d at once, %d calls, parents %v", most, n, parents)
	}
}

func TestCondenseMergesALongDocumentsParts(t *testing.T) {
	parts := []string{
		"## What to do\n### Refunds\n- 30 days.\n\n### Shipping\n- 5 days.\n\n## How to do\n1. Open the order.",
		"## What to do\n### Refunds\n- Over 500 EUR: FIN-7.\n\n### Warranty\n- 2 years.",
		"## How to do\n1. Check the warranty.\n\n## Notes\n- Kept as is.",
	}
	want := "## What to do\n### Refunds\n- 30 days.\n- Over 500 EUR: FIN-7.\n\n### Shipping\n- 5 days.\n\n### Warranty\n- 2 years.\n\n" +
		"## How to do\n1. Open the order.\n1. Check the warranty.\n\n## Notes\n- Kept as is."
	if got := mergeParts(parts); got != want {
		t.Fatalf("%q", got)
	}
	if mergeParts([]string{"x"}) != "x" {
		t.Fatal("one part stays as it is")
	}
	// the parts are named in Ask AI, and the result is their entries
	// together, each part's temporary ids moved past the ones before
	h, _ := flowHub(t)
	var asks []string
	var mu sync.Mutex
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		mu.Lock()
		asks = append(asks, c.Ask)
		n := len(asks)
		mu.Unlock()
		c.Started(fmt.Sprint("run-", n))
		return testCondensedEntry("new-1", fmt.Sprint("Orders part ", n), fmt.Sprintf("- Fact %d.", n)), "", store.Usage{}, nil
	}
	job := &condenseJob{state: &CondenseState{}}
	md, _, _, err := h.condenseDocEntries(context.Background(), h.jobAI(context.Background(), KnowledgeBase{Name: "Big"}, job, ""),
		condenseSource{name: "big.md", title: "big.md", text: strings.Repeat("Orders ship from the warehouse.\n\n", 1400)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asks, []string{"Condense big.md, part 1 of 3", "Condense big.md, part 2 of 3", "Condense big.md, part 3 of 3"}) {
		t.Fatal(asks)
	}
	for _, want := range []string{"id: new-1\ntitle: Orders part 1", "id: new-2\ntitle: Orders part 2", "id: new-3\ntitle: Orders part 3", "- Fact 3."} {
		if !strings.Contains(md, want) {
			t.Fatalf("%q not in %s", want, md)
		}
	}
	if job.state.Calls != 3 {
		t.Fatal(job.state.Calls)
	}
}

// a long document's entries are checked once, together: one fix request
func TestCondenseOnePutBackPerDocument(t *testing.T) {
	h, _ := flowHub(t)
	var asks []string
	var mu sync.Mutex
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		mu.Lock()
		asks = append(asks, c.Ask)
		n := len(asks)
		mu.Unlock()
		c.Started(fmt.Sprint("run-", n))
		if strings.Contains(prompt, "THE ENTRIES LEAVE OUT") {
			return testCondensedEntry("new-1", "Order codes", "- Codes: ORD-1, ORD-2, ORD-3."), "", store.Usage{}, nil
		}
		return testCondensedEntry("new-1", fmt.Sprint("Orders ", n), "- Orders ship."), "", store.Usage{}, nil // drops each part's code
	}
	var text strings.Builder
	for p := 1; p <= 3; p++ {
		fmt.Fprintf(&text, "Code ORD-%d applies.\n\n%s", p, strings.Repeat("Orders ship from the warehouse.\n\n", 600))
	}
	job := &condenseJob{state: &CondenseState{}}
	md, missing, _, err := h.condenseDocEntries(context.Background(), h.jobAI(context.Background(), KnowledgeBase{Name: "Big"}, job, ""),
		condenseSource{name: "big.md", title: "big.md", text: text.String()})
	if err != nil || len(missing) != 0 || !strings.Contains(md, "ORD-3") {
		t.Fatal(err, missing, md)
	}
	puts := 0
	for _, a := range asks {
		if strings.Contains(a, "fix its entries") {
			puts++
		}
	}
	if len(asks) != 4 || puts != 1 || job.state.Calls != 4 || job.state.CallsPlan != 4 { // three parts, one fix
		t.Fatalf("%d %v plan %d", puts, asks, job.state.CallsPlan)
	}
	if got := aroundItems("a\n\nhas ORD-2 here\n\nb", []string{"ORD-2"}, 100); got != "has ORD-2 here" {
		t.Fatal(got)
	}
}

// a long document is condensed in sections cut at its headings; editing
// one section condenses only it again; the AI lists the contents and
// reads only the sections it needs, or all of it when asked
func TestCondenseInSectionsAndReadOnDemand(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	section := func(head, code string) string {
		return "## " + head + "\n\n" + strings.Repeat("Rule "+code+" applies to every order we ship.\n\n", 160)
	}
	manual := func(warranty string) string {
		return "# Manual\n\n" + section("Refunds", "R-1") + section("Shipping", "S-1") + section("Warranty", warranty)
	}
	os.WriteFile(filepath.Join(root, "docs", "manual.md"), []byte(manual("W-1")), 0o644)
	os.WriteFile(filepath.Join(root, "docs", "short.md"), []byte("# Short\n\nOffice opens at 9.\n"), 0o644)
	kb, _ := h.SaveKnowledgeBase(KnowledgeBase{Name: "Docs", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asks []string
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	codes := regexp.MustCompile(`[A-Z]-\d`)
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		mu.Lock()
		asks = append(asks, c.Ask)
		n := len(asks)
		mu.Unlock()
		c.Started(fmt.Sprint("run-", n))
		if strings.HasPrefix(prompt, "Below are the condensed documents") {
			return "## Topics\n- Orders\n\n## Key terms\nrule", "", store.Usage{}, nil
		}
		if strings.Contains(prompt, "WHAT THE ORIGINAL SAYS ABOUT THEM") {
			return "", "", store.Usage{}, nil
		}
		doc := prompt[strings.LastIndex(prompt, "DOCUMENT: "):] // the document, not the skill
		var b strings.Builder
		seen := map[string]bool{}
		for _, m := range codes.FindAllString(doc, -1) {
			if !seen[m] {
				seen[m] = true
				fmt.Fprintf(&b, "- Rule %s applies.\n", m)
			}
		}
		title := "Order rules"
		if strings.Contains(doc, "Office opens") {
			b.WriteString("- Office opens at 9.\n")
			title = "Office hours"
		}
		return testCondensedEntry("new-1", title, strings.TrimSpace(b.String())), "", store.Usage{}, nil
	}
	run := func() CondenseState {
		t.Helper()
		if _, err := h.CondenseKnowledgeBase(kb.ID, false); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 300; i++ {
			if st, _ := h.CondenseStatus(kb.ID); !st.Running {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still condensing")
		return CondenseState{}
	}
	plan, err := h.PlanCondense(kb.ID)
	if err != nil || plan.Documents != 2 || plan.Parts != 4 || plan.Split != 1 || plan.ToDo != 4 {
		t.Fatalf("%v %+v", err, plan)
	}
	st := run()
	// each part, and the short document, became an entry: a page of its own
	// under its document, in the document's order
	var names []string
	reID := regexp.MustCompile(`kb-\d{4}`)
	for _, d := range st.Docs {
		names = append(names, reID.ReplaceAllString(fmt.Sprintf("%s|%s|%s|%d", d.Name, d.Source, d.Doc, d.Part), "ID"))
	}
	want := []string{"docs/manual.md#manual-refunds#ID|docs/manual.md#manual-refunds|docs/manual.md|1001", "docs/manual.md#manual-shipping#ID|docs/manual.md#manual-shipping|docs/manual.md|2001",
		"docs/manual.md#manual-warranty#ID|docs/manual.md#manual-warranty|docs/manual.md|3001", "docs/short.md#ID|docs/short.md|docs/short.md|1"}
	if !slices.Equal(names, want) {
		t.Fatalf("%v", names)
	}
	// a document's entries: a folder of its own, each named by its id
	files := []string{}
	for _, d := range st.Docs {
		if d.Error != "" || d.File == "" {
			t.Fatalf("%+v", d)
		}
		files = append(files, reID.ReplaceAllString(strings.TrimPrefix(d.File, kbCondensedDir+"/"+kb.ID+"/docs/"), "ID"))
	}
	if !slices.Equal(files, []string{"docs-manual/ID-order-rules.md", "docs-manual/ID-order-rules.md", "docs-manual/ID-order-rules.md", "docs-short/ID-office-hours.md"}) {
		t.Fatal(files)
	}
	// a table of contents beside them
	contents, _ := os.ReadFile(filepath.Join(condenseDir(root, kb.ID), contentsFile))
	for _, want := range []string{"# Contents of Docs", "2 documents in 4 parts", "## docs/manual.md", "[Manual › Warranty › Order rules](docs/docs-manual/kb-", "— `docs/manual.md#manual-warranty#kb-", "to review"} {
		if !strings.Contains(string(contents), want) {
			t.Fatalf("%q not in\n%s", want, contents)
		}
	}
	// only the warranty changes: only it is condensed again
	os.WriteFile(filepath.Join(root, "docs", "manual.md"), []byte(manual("W-2")), 0o644)
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	asks = nil
	mu.Unlock()
	st = run()
	var redone []string
	for _, a := range asks {
		if !strings.Contains(a, "summary") && !strings.Contains(a, "Summar") {
			redone = append(redone, a)
		}
	}
	if len(redone) != 1 || !strings.Contains(redone[0], "Warranty") || st.Error != "" {
		t.Fatalf("%v %+v", asks, st.Error)
	}
	// Knowledge › View shows the document whole, its sections in order
	doc, err := h.CondensedDocument(kb.ID, "docs/manual.md")
	r, sh, w0 := strings.Index(doc.Markdown, "R-1"), strings.Index(doc.Markdown, "S-1"), strings.Index(doc.Markdown, "W-2")
	if err != nil || r < 0 || !(r < sh && sh < w0) || !strings.Contains(doc.Markdown, "# Manual › Warranty") || doc.Size == 0 {
		t.Fatal(err, doc.Markdown)
	}
	// on demand: the contents, then only what is needed
	ctx := context.Background()
	call := func(a map[string]any) string {
		t.Helper()
		a["kb"] = kb.ID
		out, err := h.tools.Call(ctx, "search_knowledge", a)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// the originals (the default): their headings, and one heading's part
	toc := call(map[string]any{"contents": true})
	if !strings.Contains(toc, "Manual › Warranty") || !strings.Contains(toc, "docs/short.md") || strings.Contains(toc, "Rule R-1") {
		t.Fatal(toc)
	}
	w := call(map[string]any{"read": []any{"docs/manual.md#Warranty"}})
	if !strings.Contains(w, "Rule W-2 applies to every order") || strings.Contains(w, "R-1") || strings.Contains(w, "S-1") {
		t.Fatal(w[:200])
	}
	// the condensed versions, once the knowledge base uses them
	if _, err := h.SetKnowledgeUse(kb.ID, KBUseCondensed); err != nil {
		t.Fatal(err)
	}
	// Knowledge › View's search finds what the AI would: the condensed
	// copies, each saying so
	hits, err := h.SearchKnowledgeBase(kb.ID, "W-2 warranty", "")
	if err != nil || len(hits) == 0 || hits[0].Version != "condensed" || strings.HasSuffix(hits[0].Title, "(condensed)") {
		t.Fatalf("%v %+v", err, hits)
	}
	toc = call(map[string]any{"contents": true})
	if !strings.Contains(toc, "docs/manual.md#manual-warranty") || !strings.Contains(toc, "summary.md") {
		t.Fatal(toc)
	}
	w = call(map[string]any{"read": []any{"docs/manual.md#Warranty"}})
	if !strings.Contains(w, "- Rule W-2 applies.") || strings.Contains(w, "R-1") {
		t.Fatal(w)
	}
	all := call(map[string]any{"read": "all"})
	for _, s := range []string{"R-1", "S-1", "W-2", "Office opens", "Key terms"} {
		if !strings.Contains(all, s) {
			t.Fatal(s, "not in", all)
		}
	}
	if strings.Index(all, "Key terms") > strings.Index(all, "R-1") {
		t.Fatal("the summary comes first")
	}
	if _, err := h.tools.Call(ctx, "search_knowledge", map[string]any{"kb": kb.ID, "read": "nothing-here"}); err == nil {
		t.Fatal("an unknown name is an error")
	}
	// the AI's contents: the table of contents
	if toc = call(map[string]any{"contents": true}); !strings.HasPrefix(toc, "# Contents of Docs") {
		t.Fatal(toc)
	}
	// review: the original to compare; rejecting one has search read its
	// original, and condensing again redo it; approving is recorded
	cd, err := h.CondensedDocument(kb.ID, "docs/manual.md#manual-warranty")
	if err != nil || !strings.Contains(cd.Original, "Rule W-2 applies to every order") || !strings.Contains(cd.Markdown, "- Rule W-2 applies.") {
		t.Fatal(err, cd)
	}
	if _, err := h.ReviewCondensed(kb.ID, []string{"docs/manual.md#manual-warranty"}, ReviewRejected); err != nil {
		t.Fatal(err)
	}
	if w = call(map[string]any{"read": []any{"docs/manual.md#Warranty"}}); !strings.Contains(w, "Rule W-2 applies to every order") {
		t.Fatal("a rejected one reads the original:", w)
	}
	if plan, _ := h.PlanCondense(kb.ID); plan.ToDo != 1 {
		t.Fatalf("condensing again redoes the rejected one: %+v", plan)
	}
	st, err = h.ReviewCondensed(kb.ID, []string{"docs/manual.md"}, ReviewApproved) // a document: all its sections
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range st.Docs {
		if d.Doc == "docs/manual.md" && d.Review != ReviewApproved || d.Name == "docs/short.md" && d.Review != "" {
			t.Fatalf("%+v", d)
		}
	}
	if whole, _ := h.CondensedDocument(kb.ID, "docs/manual.md"); whole.Review != ReviewApproved {
		t.Fatalf("%+v", whole.CondensedDoc)
	}
	if c, _ := os.ReadFile(filepath.Join(condenseDir(root, kb.ID), contentsFile)); !strings.Contains(string(c), "approved") {
		t.Fatal(string(c))
	}
	if _, err := h.ReviewCondensed(kb.ID, []string{"x"}, "maybe"); err == nil {
		t.Fatal("not a review")
	}
}
