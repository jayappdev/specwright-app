package extension

// What agentbridge's tools/list sends: the tool definitions an agent's CLI
// puts in front of the model on every turn. Only the core tools are listed
// with their schemas; the others are named in extension_managed's enum,
// found with find_tools (a built-in: a line each, or a tool's full
// description and arguments) and run through extension_managed by name.
// CODEGEN_BRIDGE_ALL_TOOLS=1 lists every tool in full, as before.

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
)

// CoreTools are the built-in tools listed with their full schemas: the
// ones nearly every turn needs. find_tools reaches the rest.
var CoreTools = []string{
	"read_file", "list_directory", "file_search", "text_search", "edit_file", "create_file",
	"run_command", "get_command_output", "search_knowledge", "app_guide", "ask_user", "use_connector",
	"find_tools",
}

// ListToolsEnv names more tools to list in full for one run, comma
// separated: the MCP config of a run that needs them sets it (a Spec
// workflow step lists SpecTools).
const ListToolsEnv = "CODEGEN_BRIDGE_TOOLS"

// SpecTools are listed in full for Spec workflow steps, which use them
// throughout.
var SpecTools = []string{"spec_index", "spec_report"}

// WorkTools are listed in full for a chat about a piece of Spec workflow
// work (a "work" source in Ask AI).
var WorkTools = []string{"work_record", "code_map", "propose_revision"}

// DashboardTools are listed in full for a conversation with a dashboard
// connected (a "dashboard" source in Ask AI): it reads it and may change it.
var DashboardTools = []string{"dashboard_design", "dashboard_data", "dashboard_edit"}

// AllToolsListed says whether every tool is listed in full
// (CODEGEN_BRIDGE_ALL_TOOLS=1): for an agent that cannot use the index.
func AllToolsListed() bool { return os.Getenv("CODEGEN_BRIDGE_ALL_TOOLS") == "1" }

// ToolListed says whether agents get name as a tool of its own, with its
// schema (otherwise they call it through extension_managed).
func ToolListed(name string) bool {
	if AllToolsListed() || slices.Contains(CoreTools, name) {
		return true
	}
	for _, n := range strings.Split(os.Getenv(ListToolsEnv), ",") {
		if strings.TrimSpace(n) == name {
			return true
		}
	}
	return false
}

func (c *bridgeClient) toolsList() []any {
	var out []any
	var apps []BuiltinInfo
	var later []string // Flow Studio's tools not listed on their own
	bs, _ := c.builtins()
	for _, b := range bs {
		if b.App {
			apps = append(apps, b)
		}
		if !ToolListed(b.Name) {
			later = append(later, b.Name)
			continue
		}
		out = append(out, map[string]any{"name": b.Name, "title": b.Title, "description": b.Description, "inputSchema": b.InputSchema,
			"annotations": map[string]any{"readOnlyHint": b.ReadOnly, "destructiveHint": b.Name == "delete_path", "openWorldHint": b.Name == "fetch_webpage" || b.Name == "html_extract" || b.Name == "http_batch" || b.Name == "git_commit"}})
	}
	out = append(out, map[string]any{"name": PermissionTool, "title": "Ask the user for permission",
		"description": "Used by the CLI to ask the user whether a tool may run. Do not call it yourself.",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
			"tool_name": map[string]any{"type": "string"}, "input": map[string]any{"type": "object", "additionalProperties": true}, "tool_use_id": map[string]any{"type": "string"}},
			"required": []string{"tool_name"}}})
	var desc string
	var names []string
	if os.Getenv("CODEGEN_BRIDGE_EXT") == "0" { // no project tools: extension_managed runs Flow Studio's other tools
		if len(later) == 0 {
			return out
		}
		desc = "Run one of Flow Studio's tools that is not listed on its own (see the names), with its arguments as an object. Call find_tools with names first to get a tool's arguments."
		names = later
	} else {
		tools, err := c.list()
		sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
		if AllToolsListed() {
			desc, names = fullManagedDesc(tools, err, apps)
		} else {
			desc, names = indexManagedDesc(tools, err, later)
		}
	}
	nameSchema := map[string]any{"type": "string", "description": "Tool name"}
	if len(names) > 0 {
		nameSchema["enum"] = names
	}
	return append(out, map[string]any{
		"name":        ToolName,
		"description": desc,
		"inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"name": nameSchema, "arguments": map[string]any{"type": "object", "description": "Arguments for the tool", "additionalProperties": true}},
			"required":   []string{"name"},
		},
	})
}

// indexManagedDesc is extension_managed's description as an index: each
// project tool by name and a short description; find_tools gives the
// arguments. names are the project's tools, then Flow Studio's others.
func indexManagedDesc(tools []ToolInfo, err error, later []string) (string, []string) {
	var b strings.Builder
	b.WriteString("Run a tool by name with its arguments (an object): one of the project's approved tools or of Flow Studio's tools not listed here (charts, reports, git, tests, HTTP, web pages, data, flows…). find_tools with names gives its arguments; with a query, it finds one for a job.")
	var names []string
	if err != nil {
		b.WriteString(" (The project's tools are unavailable: " + err.Error() + ")")
	} else if len(tools) > 0 {
		b.WriteString("\nThe project's tools:\n")
		for _, t := range tools {
			names = append(names, t.Name)
			fmt.Fprintf(&b, "- %s: %s\n", t.Name, firstSentence(t.Desc, 120))
		}
	}
	for _, n := range later {
		if !slices.Contains(names, n) { // a project tool of that name wins
			names = append(names, n)
		}
	}
	return strings.TrimRight(b.String(), "\n"), names
}

// fullManagedDesc is extension_managed's description with every project
// tool's arguments and Flow Studio's own tools (CODEGEN_BRIDGE_ALL_TOOLS).
func fullManagedDesc(tools []ToolInfo, err error, apps []BuiltinInfo) (string, []string) {
	desc := "Run a tool the user approved for this project, or one of Flow Studio's own tools."
	var names []string
	if err != nil {
		desc += " (The tool list is unavailable: " + err.Error() + ")"
	} else {
		var b strings.Builder
		b.WriteString(desc + " Available tools:\n")
		for _, t := range tools {
			names = append(names, t.Name)
			fmt.Fprintf(&b, "- %s: %s", t.Name, t.Desc)
			if a := ToolArgsText(t.Params); a != "" {
				fmt.Fprintf(&b, " Arguments: %s.", a)
			}
			b.WriteString("\n")
		}
		desc = b.String()
	}
	// Flow Studio's own tools, for agents that reach tools only through
	// extension_managed (a Copilot extension's, say)
	if len(apps) > 0 {
		var b strings.Builder
		b.WriteString(desc + "\nFlow Studio's own tools (also their own MCP tools; give their arguments as described there):\n")
		for _, a := range apps {
			names = append(names, a.Name)
			fmt.Fprintf(&b, "- %s: %s\n", a.Name, clipDesc(a.Description, 300))
		}
		desc = b.String()
	}
	return desc, names
}

// ToolArgsText describes a project tool's parameters in a line: name
// (type, optional): description, and a JSON parameter's shape.
func ToolArgsText(params []Param) string {
	var ps []string
	for _, p := range params {
		s := p.Name + " (" + p.Type
		if !p.Required {
			s += ", optional"
		}
		s += "): " + p.Desc
		if len(p.Enum) > 0 {
			s += " One of: " + strings.Join(p.Enum, ", ") + "."
		}
		if p.Schema != nil && p.Schema.Known() { // a JSON parameter: the shape to send
			s += " Shape: " + p.Schema.Compact()
		}
		ps = append(ps, s)
	}
	return strings.Join(ps, "; ")
}

// firstSentence is s's first sentence, at most n characters.
func firstSentence(s string, n int) string {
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
