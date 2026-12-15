package trace

// A run's context slice (design §4.2, M3): one item and what it links to,
// one hop up and down, from the index. An Implement run for T012 gets the
// task, the requirements it builds (their EARS text), the design elements
// it builds (their sections), and the other tasks for the same
// requirements, by id only. Never a whole document.

import (
	"fmt"
	"slices"
	"strings"
	"workflowstudio/internal/textutil"
)

// Slice is the context for one item's run, and its size in tokens.
func (x *Index) Slice(id string) (string, int, error) {
	items, _, err := x.Items()
	if err != nil {
		return "", 0, err
	}
	by := map[string]Item{}
	for _, it := range items {
		by[it.ID] = it
	}
	it, ok := by[id]
	if !ok {
		return "", 0, fmt.Errorf("no item %s in this feature", id)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n%s\n", it.ID, it.Text)
	if it.Kind == "task" {
		fmt.Fprintf(&b, "(%s; %s)\n", textutil.FirstNonEmpty(it.Phase, "tasks.md"), map[bool]string{true: "ticked done", false: "not done"}[it.Done])
	}
	// the requirements: its own, and those of its design elements
	var reqs, des []string
	for _, l := range it.Links {
		switch {
		case strings.HasPrefix(l, "DES-"):
			des = append(des, l)
			reqs = append(reqs, by[l].Links...)
		default:
			reqs = append(reqs, l)
		}
	}
	reqs = unique(reqs)
	if len(reqs) > 0 {
		b.WriteString("\n## The requirements it serves\n")
		for _, r := range reqs {
			if ri, ok := by[r]; ok {
				fmt.Fprintf(&b, "- %s: %s\n", r, ri.Text)
			} else {
				fmt.Fprintf(&b, "- %s: (not in the spec)\n", r)
			}
		}
	}
	for _, d := range des {
		di, ok := by[d]
		if !ok {
			continue
		}
		text, _, err := x.Section(textutil.FirstNonEmpty(di.Doc, "plan.md"), d, 6000)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "\n%s\n", strings.Replace(text, "# ", "## Design: ", 1))
	}
	// the other tasks for the same requirements, by id (what is around it)
	if it.Kind == "task" && len(reqs) > 0 {
		var near []string
		for _, o := range items {
			if o.Kind != "task" || o.ID == it.ID {
				continue
			}
			for _, l := range o.Links {
				if slices.Contains(reqs, l) || slices.Contains(des, l) {
					state := "not done"
					if o.Done {
						state = "done"
					}
					near = append(near, fmt.Sprintf("%s (%s): %s", o.ID, state, clipText(o.Text, 100)))
					break
				}
			}
		}
		if len(near) > 0 {
			b.WriteString("\n## Other tasks for the same requirements (not yours)\n- " + strings.Join(near, "\n- ") + "\n")
		}
	}
	return b.String(), Tokens(b.String()), nil
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
