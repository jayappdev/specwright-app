package builtin

// find_tools: the index of every tool an agent can call, with each tool's
// full description and arguments on demand. The agentbridge MCP server
// lists only a core set of tools with their schemas (extension.CoreTools);
// the rest are named here and called through extension_managed, which
// keeps the tool definitions sent on every turn small.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// CatalogTool is a tool find_tools describes.
type CatalogTool struct {
	Name  string
	Title string
	Desc  string
	// Schema is the input schema of a built-in or Workflow Studio tool.
	Schema map[string]any
	// Args describes a project tool's arguments, as text.
	Args string
	// Kind: "built-in", "Workflow Studio" (the app's own tools) or "project".
	Kind string
	// Listed: the agent has it as a tool of its own, with its schema;
	// the others are called through extension_managed.
	Listed bool
}

func findToolsSchema() map[string]any {
	return obj(map[string]any{
		"query":       p("string", "What you want to do, in words, e.g. \"draw a chart\", \"call an API\", \"git history\""),
		"names":       arr(p("string", "tool name"), "Tools to describe in full: their description and arguments"),
		"max_results": p("integer", "Matches for query, default 8, at most 25"),
	})
}

// catalog is every tool find_tools knows: the app's (Config.Catalog), or
// the built-ins alone.
func (b *Box) catalog() []CatalogTool {
	if b.catalogFn != nil {
		return b.catalogFn()
	}
	var out []CatalogTool
	for _, t := range Tools() {
		out = append(out, CatalogTool{Name: t.Name, Title: t.Title, Desc: t.Desc, Schema: t.Schema, Kind: "built-in"})
	}
	return out
}

func findTools(_ context.Context, b *Box, a args) (string, error) {
	all := b.catalog()
	if names := a.strs("names"); len(names) > 0 {
		var out strings.Builder
		for i, n := range names {
			if i > 0 {
				out.WriteString("\n\n")
			}
			t, ok := catalogFind(all, n)
			if !ok {
				fmt.Fprintf(&out, "## %s\n\nNo tool is named %q. Call find_tools with a query to look for one.", n, n)
				continue
			}
			out.WriteString(toolDetail(t))
		}
		return out.String(), nil
	}
	q := strings.TrimSpace(a.str("query"))
	limit := a.num("max_results", 8, 1, 25)
	hits := all
	if q != "" {
		hits = rankTools(all, q)
		if len(hits) > limit {
			hits = hits[:limit]
		}
	}
	if len(hits) == 0 {
		return fmt.Sprintf("No tool matches %q. Call find_tools with no arguments to list them all.", q), nil
	}
	var out strings.Builder
	if q != "" {
		fmt.Fprintf(&out, "Tools for %q:\n", q)
	} else {
		fmt.Fprintf(&out, "Every tool (%d):\n", len(hits))
	}
	for _, t := range hits {
		fmt.Fprintf(&out, "- %s (%s%s): %s\n", t.Name, t.Kind, map[bool]string{true: ", in your tools"}[t.Listed], OneLine(t.Desc, 160))
	}
	out.WriteString("\nCall find_tools with names to get a tool's arguments. For a tool that is not among your own tools, " + HowToRun("") + ".")
	return out.String(), nil
}

// HowToRun says how an agent runs a Workflow Studio or project tool that is
// not among its own tools, whichever way Workflow Studio reached it: its MCP
// server (extension_managed), its Copilot extension (specwright_tool) or,
// with neither, the shell ("$CODEGEN_TOOL" tool …). name "" says it of
// any tool.
func HowToRun(name string) string {
	n := name
	if n == "" {
		n = "<tool>"
	}
	return fmt.Sprintf("run it by name with the first of these you have: extension_managed {\"name\": %q, \"arguments\": {…}} (Workflow Studio's MCP server); specwright_tool, the same (its Copilot extension); or your shell: \"$CODEGEN_TOOL\" tool %s '<arguments as one JSON object>'", n, n)
}

func catalogFind(all []CatalogTool, name string) (CatalogTool, bool) {
	name = strings.TrimSpace(name)
	for _, pre := range []string{"mcp__agentbridge__", "agentbridge-", "specwright_"} {
		name = strings.TrimPrefix(name, pre)
	}
	for _, t := range all {
		if strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return CatalogTool{}, false
}

// toolDetail is one tool in full: its description, how to call it and its
// arguments.
func toolDetail(t CatalogTool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%s)\n\n%s\n", t.Name, t.Kind, strings.TrimSpace(t.Desc))
	if t.Listed {
		fmt.Fprintf(&b, "\nCall it as your tool %s.\n", t.Name)
	} else {
		fmt.Fprintf(&b, "\nIf %s is among your own tools (agentbridge-%s, mcp__agentbridge__%s, specwright_%s), call it; otherwise %s.\n", t.Name, t.Name, t.Name, t.Name, HowToRun(t.Name))
	}
	if t.Schema != nil {
		s, _ := json.Marshal(t.Schema)
		fmt.Fprintf(&b, "\nArguments (JSON schema): %s\n", s)
	} else if t.Args != "" {
		fmt.Fprintf(&b, "\nArguments: %s\n", t.Args)
	} else {
		b.WriteString("\nIt takes no arguments.\n")
	}
	return b.String()
}

// rankTools orders tools by how well name, title and description match
// the query's words (names count most); those matching nothing are left
// out.
func rankTools(all []CatalogTool, q string) []CatalogTool {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r > 127)
	})
	type scored struct {
		t CatalogTool
		s int
	}
	var hits []scored
	for _, t := range all {
		name := strings.ToLower(t.Name + " " + t.Title)
		desc := strings.ToLower(t.Desc)
		s := 0
		for _, w := range words {
			if len(w) < 2 || stopWord[w] {
				continue
			}
			stem := strings.TrimSuffix(w, "s")
			if strings.Contains(name, stem) {
				s += 5
			}
			if strings.Contains(desc, stem) {
				s += 1 + strings.Count(desc, stem)/3
			}
		}
		if s > 0 {
			hits = append(hits, scored{t, s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].s > hits[j].s })
	out := make([]CatalogTool, len(hits))
	for i, h := range hits {
		out[i] = h.t
	}
	return out
}

var stopWord = map[string]bool{"a": true, "an": true, "the": true, "to": true, "of": true, "and": true, "or": true, "in": true, "on": true, "for": true, "with": true, "from": true, "it": true, "is": true, "do": true, "my": true, "me": true, "i": true, "how": true, "what": true, "tool": true, "tools": true}

// OneLine is a description's first sentence, at most n characters.
func OneLine(s string, n int) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "\n"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, ". "); i >= 0 && i < n {
		s = s[:i+1]
	}
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}
