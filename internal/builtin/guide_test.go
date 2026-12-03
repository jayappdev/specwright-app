package builtin

import (
	"strings"
	"testing"
)

func TestAppGuide(t *testing.T) {
	b, _ := box(t)
	toc := call(t, b, "app_guide", map[string]any{})
	for _, p := range []string{"overview", "flows", "chatflows", "connectors", "glossary"} {
		if !strings.Contains(toc, "- "+p+":") {
			t.Fatalf("pages: %s", toc)
		}
	}
	out := call(t, b, "app_guide", map[string]any{"query": "What is a Chatflow?"})
	if !strings.HasPrefix(out, "## Chatflows") {
		t.Fatalf("a Chatflow question finds the Chatflows page first:\n%s", out[:min(300, len(out))])
	}
	out = call(t, b, "app_guide", map[string]any{"query": "connect a database"})
	if !strings.Contains(out, "query_data") {
		t.Fatal(out)
	}
	if page := call(t, b, "app_guide", map[string]any{"topic": "glossary"}); !strings.HasPrefix(page, "# Glossary") {
		t.Fatal(page)
	}
	if out := call(t, b, "app_guide", map[string]any{"query": "zzzqqq"}); !strings.Contains(out, "Nothing") {
		t.Fatal(out)
	}
}
