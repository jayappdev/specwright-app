package core

import (
	"fmt"
	"sort"
	"strings"

	"workflowstudio/internal/kbskill"
)

// Knowledge first: before a question goes to the AI (Ask AI, Flows ›
// Start), the app searches the connected knowledge bases with it, at no AI
// cost, and sends their best passages with the question. The AI then sees
// what they say before it chooses a route (a link, the web, the code), and
// still searches them for more with search_knowledge.

const (
	briefPassages = 6    // passages sent with a question
	briefChars    = 1500 // the most of one passage
	briefTotal    = 7000 // the most of all of them
)

// KnowledgeBrief is the block sent with a question: what each connected
// knowledge base holds, and the passages a search for the question finds in
// them, best first, each with its knowledge base, document and section.
// "" when none of them is indexed.
func (h *Hub) KnowledgeBrief(ids []string, q string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	type hit struct {
		KBHit
		kb string
	}
	var about []string
	var hits []hit
	kbs := h.loadKBs(root)
	for _, id := range ids {
		i := slicesIndex(kbs, id)
		if i < 0 || kbs[i].Indexed.IsZero() {
			continue
		}
		k := kbs[i]
		line := fmt.Sprintf("- %s (kb %q)", k.Name, k.ID)
		if d := strings.TrimSpace(k.Desc); d != "" {
			line += ": " + strings.TrimSuffix(d, ".")
		}
		if t := keyTerms(root, k.ID); t != "" {
			line += ". Key terms: " + t
		}
		about = append(about, line)
		hs, err := h.SearchKnowledgeBase(k.ID, q, "")
		if err != nil {
			continue // one that cannot be searched now: the AI may still try
		}
		for _, x := range hs {
			hits = append(hits, hit{x, k.Name})
		}
	}
	if len(about) == 0 {
		return "", nil
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score < hits[j].Score })
	var b strings.Builder
	b.WriteString("\n\n---\nKNOWLEDGE BASES connected to this conversation:\n" + strings.Join(about, "\n"))
	if len(hits) == 0 {
		b.WriteString("\nThe app searched them with this question and found nothing. Search them with search_knowledge in other words, synonyms too, before you use links, web pages or other sources.")
		return b.String(), nil
	}
	b.WriteString("\nThe app searched them with this question; the best passages are below, best first. " +
		"Read them before you use links, web pages or other sources: answer from them when they answer the question, naming the document. " +
		"Search with search_knowledge for more (other words, or the rest of a document). " +
		"Use other sources for what they do not answer, or when they may be out of date, and say which you used.\n")
	total := 0
	for i, x := range hits {
		if i == briefPassages || total >= briefTotal {
			break
		}
		text := strings.TrimSpace(kbskill.StripMarkers(x.Text))
		if r := []rune(text); len(r) > briefChars {
			text = string(r[:briefChars]) + "…"
		}
		total += len(text)
		where := x.Title
		if x.Heading != "" && x.Heading != x.Title {
			where += " › " + x.Heading
		}
		label := x.Version
		if x.Kind != "" {
			label += ", " + x.Kind + " " + x.Type
		}
		fmt.Fprintf(&b, "\n[K%d] %s · %s (%s, %s)\n%s\n", i+1, x.kb, where, x.Name, label, text)
	}
	return b.String(), nil
}
