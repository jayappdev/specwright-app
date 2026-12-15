package core

import (
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/extension"
)

// toolCatalog is every tool an agent can call here, for find_tools: the
// project's tools (which win over a built-in of the same name, as in
// extension_managed), then the enabled built-ins and Workflow Studio's own.
func (h *Hub) toolCatalog() []builtin.CatalogTool {
	var out []builtin.CatalogTool
	for _, e := range h.Callable() {
		if !h.AllowedNow(e.Name) {
			continue
		}
		out = append(out, builtin.CatalogTool{Name: e.Name, Title: e.Name, Desc: e.Desc, Args: extension.ToolArgsText(e.Params), Kind: "project"})
	}
	for _, b := range h.Builtins() {
		kind := "built-in"
		if b.App {
			kind = "Workflow Studio"
		}
		out = append(out, builtin.CatalogTool{Name: b.Name, Title: b.Title, Desc: b.Description, Schema: b.InputSchema, Kind: kind, Listed: extension.ToolListed(b.Name)})
	}
	return out
}
