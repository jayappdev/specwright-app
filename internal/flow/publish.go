package flow

import (
	"regexp"
	"strings"
)

// Publish makes a step's result a dataset: a named result that dashboards
// read. The name, not the step's id, is what a dashboard refers to, so a
// step can be renamed or the flow redesigned without breaking dashboards.
type Publish struct {
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
	// Format: rows (a JSON list or CSV: a table) | value (one number or
	// word) | text (markdown or plain text)
	Format string `json:"format,omitempty"`
	// Keep: how many runs' results to keep, for trends (default
	// DefaultKeep, at most MaxKeep)
	Keep int `json:"keep,omitempty"`
}

// Dataset formats, and how many results a dataset keeps.
var PublishFormats = []string{"rows", "value", "text"}

const (
	DefaultKeep = 30
	MaxKeep     = 365
)

// DatasetNameRE: a dataset's name, as it appears in its folder's name.
var DatasetNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)

// FormatOr is the dataset's format, rows when none is set.
func (p Publish) FormatOr() string {
	if p.Format == "" {
		return "rows"
	}
	return p.Format
}

// KeepOr is how many results the dataset keeps.
func (p Publish) KeepOr() int {
	switch {
	case p.Keep <= 0:
		return DefaultKeep
	case p.Keep > MaxKeep:
		return MaxKeep
	}
	return p.Keep
}

// Published lists the flow's steps that publish a dataset.
func (f *Flow) Published() []Node {
	var out []Node
	for _, n := range f.Nodes {
		if n.Publish != nil {
			out = append(out, n)
		}
	}
	return out
}

// checkPublish: a published step's dataset has a usable name, unique in
// the flow, and a known format; steps that give no result cannot publish.
func (c *validator) checkPublish(n Node) {
	p := n.Publish
	if p == nil {
		return
	}
	switch n.Type {
	case "start", "output", "chat":
		c.add(n.ID, "error", "%s cannot publish a dataset: it gives no result of its own.", label(n))
		return
	}
	name := strings.TrimSpace(p.Name)
	if !DatasetNameRE.MatchString(name) {
		c.add(n.ID, "error", "%s: the dataset's name %q must be lowercase letters, digits and dashes (e.g. open-tickets).", label(n), name)
	}
	for _, o := range c.f.Nodes {
		if o.ID != n.ID && o.Publish != nil && strings.TrimSpace(o.Publish.Name) == name && o.ID < n.ID {
			c.add(n.ID, "error", "%s: another step already publishes a dataset named %q.", label(n), name)
		}
	}
	ok := false
	for _, f := range PublishFormats {
		ok = ok || p.FormatOr() == f
	}
	if !ok {
		c.add(n.ID, "error", "%s: a dataset is rows, value or text, not %q.", label(n), p.Format)
	}
	if p.Keep < 0 || p.Keep > MaxKeep {
		c.add(n.ID, "warning", "%s: a dataset keeps between 1 and %d results; %d is used.", label(n), MaxKeep, p.KeepOr())
	}
}
