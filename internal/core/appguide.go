package core

// The Workflow Studio guide's page about the open project's tools (app_guide,
// internal/builtin/guide.go): every tool agents can run, with its own
// guide (what it is for, when and how to use it, worked examples) when it
// has one, so a chat can answer "how do I use <tool>?".

import (
	"encoding/json"
	"fmt"
	"strings"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/textutil"
)

func (h *Hub) toolGuidePages() []builtin.GuidePage {
	if h.Root() == "" {
		return nil
	}
	exts, err := h.Extensions()
	if err != nil {
		return nil
	}
	cats := h.ToolCategories()
	var b strings.Builder
	b.WriteString("# The project's tools\n\nThe tools this project can run (its own, global and managed ones), with their guides: what each is for, when and how to use it, and worked examples. Agents call them through extension_managed; flows use them as Tool steps.\n")
	n := 0
	for _, e := range exts {
		if !e.Approved && !extension.IsManagedScope(e.Scope) {
			continue // not runnable yet
		}
		n++
		g := e.Guide
		if g == nil {
			g = &extension.ToolGuide{}
		}
		fmt.Fprintf(&b, "\n## Tool %s\n\nCategory: %s. %s\n", e.Name, catLabel[cats[e.Name].Category], strings.TrimSpace(textutil.FirstNonEmpty(g.Summary, e.Desc)))
		if g.Summary != "" && e.Desc != "" && e.Desc != g.Summary {
			fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(e.Desc))
		}
		if len(e.Params) > 0 {
			b.WriteString("\nParameters:\n")
			for _, p := range e.Params {
				req := ""
				if p.Required {
					req = ", required"
				}
				fmt.Fprintf(&b, "- %s (%s%s): %s\n", p.Name, textutil.FirstNonEmpty(p.Type, "string"), req, strings.TrimSpace(p.Desc))
			}
		}
		if len(g.When) > 0 {
			b.WriteString("\nWhen to use it:\n- " + strings.Join(g.When, "\n- ") + "\n")
		}
		if len(g.How) > 0 {
			b.WriteString("\nHow to use it:\n- " + strings.Join(g.How, "\n- ") + "\n")
		}
		for _, x := range g.Examples {
			fmt.Fprintf(&b, "\nExample: %s. %s\n", x.Title, strings.TrimSpace(x.Text))
			if len(x.Args) > 0 {
				a, _ := json.Marshal(x.Args)
				fmt.Fprintf(&b, "Arguments: `%s`\n", clipText2(string(a), 500))
			}
			if x.Result != "" {
				fmt.Fprintf(&b, "Result: %s\n", clipText2(x.Result, 600))
			}
		}
	}
	if n == 0 {
		return nil
	}
	return []builtin.GuidePage{{Name: "project-tools", Text: b.String()}}
}

var catLabel = map[string]string{CatConnector: "Connector", CatTransformer: "Data transformer", CatKnowledge: "Knowledge", CatAction: "Action"}
