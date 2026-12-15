package builtin

import (
	"fmt"
	"strings"
	"testing"

	"workflowstudio/internal/chat"
)

// read pages through what is longer than it returns at once, and together
// the pages are the whole of it
func TestKnowledgeReadPages(t *testing.T) {
	dir := t.TempDir()
	x, err := chat.OpenIndexAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	var doc strings.Builder
	for i := 0; i < 2500; i++ {
		fmt.Fprintf(&doc, "Fact %04d about orders and refunds.\n\n", i)
	}
	if _, err := x.Add(chat.Data{Name: "big.md", Title: "Big"}, doc.String()); err != nil {
		t.Fatal(err)
	}
	x.Close()
	kb := KnowledgeInfo{ID: "k", Name: "K", Dir: dir}
	var all strings.Builder
	from, pages := 0, 0
	for {
		out, err := kbRead(kb, []string{"all"}, from)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		text, more, ok := strings.Cut(out, "\n\n[")
		all.WriteString(text)
		if !ok {
			break
		}
		if _, err := fmt.Sscanf(more[strings.Index(more, "from: ")+6:], "%d", &from); err != nil {
			t.Fatal(more)
		}
		all.WriteString("\n\n")
		if pages > 5 {
			t.Fatal("does not end")
		}
	}
	if pages < 2 || !strings.Contains(all.String(), "Fact 0000") || !strings.Contains(all.String(), "Fact 2499") {
		t.Fatalf("%d pages", pages)
	}
}
