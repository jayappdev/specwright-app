package dashboard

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
