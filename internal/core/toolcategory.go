package core

// Tool categories (docs/design/2026-12-04-tool-categories-and-knowledge.md):
// every tool is a Connector (reaches a system outside: a web page, an API,
// a database — Postgres, Snowflake… — to fetch or post data), a Data
// transformer (turns data into another form: diagrams ⇄ text, Markdown →
// HTML, tables, charts, documents), Knowledge (finds and reads what the
// project knows: files, docs, the guide, knowledge bases) or an Action
// (changes the workspace or runs something: edits, commands, tests).
// Built-in tools have a fixed category; a project tool's is worked out
// from its name, description and parameters until someone sets it. The
// choice is kept with the app (like tags), so it never touches a tool's
// approval.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/extension"
)

// The categories, in the order screens show them.
const (
	CatConnector   = "connector"
	CatTransformer = "transformer"
	CatKnowledge   = "knowledge"
	CatAction      = "action"
)

// ToolCategoryNames lists the categories.
var ToolCategoryNames = []string{CatConnector, CatTransformer, CatKnowledge, CatAction}

// builtinCategory: the built-in tools' categories (a new built-in falls
// back to its group: web → connector, chart → transformer, read and
// search → knowledge, the rest → action)
var builtinCategory = map[string]string{
	"fetch_webpage": CatConnector, "http_request": CatConnector, "http_batch": CatConnector, "query_data": CatConnector, "notify": CatConnector,
	"use_connector": CatConnector,
	"chart":         CatTransformer, "table": CatTransformer, "json_report": CatTransformer, "dashboard": CatTransformer,
	"export_doc": CatTransformer, "presentation": CatTransformer, "spreadsheet": CatTransformer, "template_render": CatTransformer, "validate_data": CatTransformer, "data_diff": CatTransformer, "file_compare": CatTransformer, "jsonata": CatTransformer,
	"read_file": CatKnowledge, "list_directory": CatKnowledge, "file_search": CatKnowledge, "text_search": CatKnowledge,
	"find_usages": CatKnowledge, "workspace_changes": CatKnowledge, "secret_scan": CatKnowledge, "git": CatKnowledge, "app_guide": CatKnowledge,
	"search_knowledge":      CatKnowledge,
	"save_knowledge":        CatKnowledge,
	"spec_index":            CatKnowledge,
	"spec_report":           CatKnowledge,
	"spec_propose_obsolete": CatKnowledge,
	"work_record":           CatKnowledge,
	"code_map":              CatKnowledge,
	"propose_revision":      CatKnowledge,
}

func builtinCat(t builtin.Tool) string {
	if c := builtinCategory[t.Name]; c != "" {
		return c
	}
	switch t.Group {
	case "web":
		return CatConnector
	case "chart":
		return CatTransformer
	case "read", "search":
		return CatKnowledge
	}
	return CatAction
}

var catWords = []struct {
	cat string
	re  *regexp.Regexp
}{
	{CatConnector, regexp.MustCompile(`\b(https?|api|apis|rest|graphql|url|urls|endpoint|webhook|fetch|download|upload|post|posts|send|email|mail|slack|teams|jira|confluence|github|gitlab|bitbucket|s3|bucket|blob|database|databases|db|sql|postgres|postgresql|mysql|mariadb|oracle|mssql|snowflake|bigquery|redshift|databricks|mongo|mongodb|redis|kafka|elastic|elasticsearch|salesforce|sharepoint|servicenow|crm|erp|sftp|ftp|warehouse|odbc|jdbc)\b`)},
	{CatTransformer, regexp.MustCompile(`\b(convert|converts|converter|transform|transforms|transformer|translate|translates|render|renders|format|formats|formatter|parse|parses|parser|diagram|diagrams|mermaid|plantuml|markdown|md|html|pdf|docx|xlsx|csv|json|xml|yaml|chart|charts|table|tables|report|template|templates|minify|serialize|encode|decode|to-text|text-to)\b`)},
	{CatKnowledge, regexp.MustCompile(`\b(search|searches|docs|documentation|knowledge|wiki|index|lookup|look up|guide|glossary|reference|faq|kb|catalog|catalogue|handbook|policy|policies)\b`)},
	{CatAction, regexp.MustCompile(`\b(build|builds|deploy|deploys|run|runs|test|tests|lint|compile|generate|generates|scaffold|scan|scans|migrate|release|create|update|delete|install)\b`)},
}

// guessCategory: a project tool's category from its name, description and
// parameters (the name counts double); Action when nothing points elsewhere
func guessCategory(e extension.Extension) string {
	name := strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(strings.ToLower(e.Name))
	var ps []string
	for _, p := range e.Params {
		ps = append(ps, strings.ToLower(p.Name+" "+p.Desc))
	}
	text := strings.ToLower(e.Desc) + " " + strings.Join(ps, " ")
	best, score := CatAction, 0
	for _, c := range catWords {
		n := 2*len(c.re.FindAllString(name, -1)) + len(c.re.FindAllString(text, -1))
		if n > score {
			best, score = c.cat, n
		}
	}
	return best
}

// ToolCategory is a tool's category, and whether someone chose it.
type ToolCategory struct {
	Category string `json:"category"`
	Set      bool   `json:"set,omitempty"` // chosen, not worked out
}

func (h *Hub) toolCategoriesPath() string {
	return filepath.Join(h.Store.Dir(), "tool-categories.json")
}

func (h *Hub) chosenCategories() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(h.toolCategoriesPath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// ToolCategories returns every tool's category, by the key the Tools
// screen uses ("builtin:<name>" for built-in tools, the name otherwise).
func (h *Hub) ToolCategories() map[string]ToolCategory {
	chosen := h.chosenCategories()
	out := map[string]ToolCategory{}
	for _, t := range builtin.Tools() {
		out[BuiltinPrefix+t.Name] = ToolCategory{Category: builtinCat(t)}
	}
	if exts, err := h.Extensions(); err == nil {
		for _, e := range exts {
			if c := chosen[e.Name]; c != "" {
				out[e.Name] = ToolCategory{Category: c, Set: true}
			} else {
				out[e.Name] = ToolCategory{Category: guessCategory(e)}
			}
		}
	}
	return out
}

// SetToolCategory chooses a project tool's category ("" works it out
// again) and returns them all.
func (h *Hub) SetToolCategory(tool, category string) (map[string]ToolCategory, error) {
	tool = strings.TrimSpace(tool)
	if tool == "" || strings.HasPrefix(tool, BuiltinPrefix) {
		return nil, errors.New("a built-in tool's category is fixed")
	}
	if category != "" && !slices.Contains(ToolCategoryNames, category) {
		return nil, errors.New("unknown category " + category)
	}
	all := h.chosenCategories()
	if category == "" {
		delete(all, tool)
	} else {
		all[tool] = category
	}
	b, _ := json.MarshalIndent(all, "", "  ")
	if err := os.WriteFile(h.toolCategoriesPath(), b, 0o600); err != nil {
		return nil, err
	}
	return h.ToolCategories(), nil
}
