package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTags(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	all, err := h.SetTags("kb:orders", []string{" #Orders ", "sales data", "orders", ""})
	if err != nil || !reflect.DeepEqual(all["kb:orders"], []string{"orders", "sales-data"}) {
		t.Fatal(err, all)
	}
	if _, err := h.SetTags("skill:project/code-review", []string{"review"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".codegen", "tags.json")); err != nil {
		t.Fatal("kept in the project:", err)
	}
	for _, bad := range []string{"", "kb:", "tool:x", "orders"} {
		if _, err := h.SetTags(bad, []string{"x"}); err == nil {
			t.Fatal("key", bad)
		}
	}
	many := make([]string, 21)
	for i := range many {
		many[i] = string(rune('a' + i))
	}
	if _, err := h.SetTags("kb:orders", many); err == nil {
		t.Fatal("21 tags")
	}
	if all, _ = h.SetTags("skill:project/code-review", nil); len(all) != 1 {
		t.Fatal("no tags: the key goes", all)
	}
	// deleting a knowledge base forgets its tags
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Orders", Sources: []KBSource{{Kind: "folder", Value: "."}}})
	if err != nil || kb.ID != "orders" {
		t.Fatal(err, kb)
	}
	if err := h.DeleteKnowledgeBase("orders"); err != nil {
		t.Fatal(err)
	}
	if all, _ = h.Tags(); len(all) != 0 {
		t.Fatal(all)
	}
}
