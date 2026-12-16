package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"workflowstudio/internal/flow"
)

// Click is what clicking a chart mark, a table row, a picture layer or a
// card does (drill down).
type Click struct {
	// Do: select (the page's selection; tiles that follow it narrow to
	// it) | filter (set a dashboard filter) | page (open a page with
	// values) | run (run a flow with values from the row) | link (open a
	// URL, a file or a run) | card (show the row as a card, on a picture)
	Do string `json:"do"`
	// Column: the column whose value is selected or set as the filter
	Column string `json:"column,omitempty"`
	// Filter: the filter it sets (do filter)
	Filter string `json:"filter,omitempty"`
	// Page: the page it opens (do page), with Values ({name: template})
	Page   string            `json:"page,omitempty"`
	Values map[string]string `json:"values,omitempty"`
	// Flow: the flow it runs (do run), its inputs from Values
	Flow string `json:"flow,omitempty"`
	// URL: a template (do link): https://…, a project file, or run:<id>
	URL string `json:"url,omitempty"`
}

// ClickActions are the things a click can do.
var ClickActions = []string{"select", "filter", "page", "run", "link", "card"}

// checkClick says what is wrong with a click ("" when nothing is).
func checkClick(d *Dashboard, c Click) string {
	switch c.Do {
	case "select":
		if c.Column == "" {
			return "a click that selects needs the column it selects by."
		}
	case "filter":
		if !slices.ContainsFunc(d.Filters, func(f Filter) bool { return f.ID == c.Filter }) {
			return "a click that sets a filter needs one of the dashboard's filters."
		}
	case "page":
		if d.Page(c.Page) == nil || d.Page(c.Page).ID != c.Page {
			return "a click that opens a page needs one of the dashboard's pages."
		}
	case "run":
		if !flow.IDRE.MatchString(c.Flow) {
			return "a click that runs a flow needs the flow."
		}
	case "link":
		u := strings.TrimSpace(c.URL)
		if u == "" {
			return "a click that opens a link needs the link."
		}
		if i := strings.Index(u, ":"); i > 0 && !strings.Contains(u[:i], "{") && !slices.Contains([]string{"https", "http", "run", "flowrun"}, strings.ToLower(u[:i])) {
			return fmt.Sprintf("%q links can not be opened from a dashboard (https, a run, or a project file).", u[:i])
		}
	case "card":
	default:
		return fmt.Sprintf("%q is not something a click can do.", c.Do)
	}
	return ""
}
