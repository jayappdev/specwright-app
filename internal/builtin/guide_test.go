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

func TestAppGuideHelpAndTools(t *testing.T) {
	b, _ := box(t)
	// the Flow step guide (generated from the app's help) is indexed
	out := call(t, b, "app_guide", map[string]any{"query": "Aggregate group by running sum example"})
	if !strings.Contains(out, "page step-guide") || !strings.Contains(out, "Aggregate") {
		t.Fatalf("the step guide answers step questions:\n%s", out[:min(400, len(out))])
	}
	// the app adds its own pages: the project's tools
	b.guides = func() []GuidePage {
		return []GuidePage{{Name: "project-tools", Text: "# The project's tools\n\n## Tool orders-db\n\nRuns a read-only SQL query against the orders Postgres database.\n\nExample: Top customers. Arguments: `{\"sql\":\"SELECT …\"}`\n"}}
	}
	out = call(t, b, "app_guide", map[string]any{"query": "how do I use the orders-db tool"})
	if !strings.HasPrefix(out, "## The project's tools › Tool orders-db") {
		t.Fatalf("a tool's guide is found:\n%s", out[:min(400, len(out))])
	}
	if toc := call(t, b, "app_guide", map[string]any{}); !strings.Contains(toc, "- project-tools:") || !strings.Contains(toc, "- step-guide:") {
		t.Fatal(toc)
	}
	// long sections are cut, with a way to read the rest
	if out := call(t, b, "app_guide", map[string]any{"query": "AI prompt step settings"}); len(out) > 4*guideSectionMax+2000 {
		t.Fatal("sections are clipped")
	}
}
