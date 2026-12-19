package flow

// The Context step: gathers what the AI steps after it should know, refines
// it, and hands it over as one "context pack".
//
//   - Gather: the steps connected into it (each its own source), and the
//     sources it lists: files (patterns, their contents), text, the flow's
//     inputs, past runs (history search), lessons from reviews, web pages,
//     a knowledge base (its passages best matching the focus or purpose).
//   - Refine, without the AI: each source is cut into chunks; repeated
//     chunks are dropped; chunks are ranked by the words of the step's
//     purpose (Goal) and the source's own focus; the pack is fitted to a
//     budget of tokens, shared between sources by priority (high 3, normal
//     2, low 1), unused shares going to sources that need more. Kept chunks
//     stay in their original order.
//   - Condense (optional, Condense): one AI pass turns the pack into a
//     short brief for the purpose, keeping the [S1] source labels.
//   - Hand over: the AI and Improve steps after it get the pack in their
//     prompt under its own heading (core: contextPacks), and the run shows
//     each source: how much there was, how much was kept, and why.
//
// This file is the part without the app: sources, checks, chunking,
// ranking and the budget. Gathering (files, history, web) is in core.

import (
	"fmt"
	"slices"
	"strings"

	"workflowstudio/internal/ctxfit"
)

// CtxSource is one source a Context step lists.
type CtxSource struct {
	Kind  string   `json:"kind"`            // files | text | inputs | history | lessons | url | kb
	Label string   `json:"label,omitempty"` // shown in the pack and the run (default by kind)
	Paths []string `json:"paths,omitempty"` // files: patterns relative to the project (templates)
	Text  string   `json:"text,omitempty"`  // text: a template
	Query string   `json:"query,omitempty"` // history: what to search for (template); any kind: words to focus on
	URL   string   `json:"url,omitempty"`   // url: a template
	KB    string   `json:"kb,omitempty"`    // kb: the knowledge base's id (Knowledge screen); searched with Query, else the step's purpose
	// Priority: high | normal | low — its share of the budget (default normal)
	Priority string `json:"priority,omitempty"`
}

// CtxKinds, CtxPriorities and the budget's bounds.
var (
	CtxKinds      = []string{"files", "text", "inputs", "history", "lessons", "url", "kb"}
	CtxPriorities = []string{"high", "normal", "low"}
)

const (
	DefaultCtxBudget = 8000 // tokens
	MinCtxBudget     = 500
	MaxCtxBudget     = 100000
)

// CtxBudget is a Context step's budget in tokens.
func CtxBudget(n Node) int {
	if n.Budget <= 0 {
		return DefaultCtxBudget
	}
	return min(max(n.Budget, MinCtxBudget), MaxCtxBudget)
}

// CtxLabel is a source's name in the pack.
func CtxLabel(s CtxSource) string {
	if l := strings.TrimSpace(s.Label); l != "" {
		return l
	}
	switch s.Kind {
	case "files":
		return "Files " + strings.Join(s.Paths, ", ")
	case "text":
		return "Notes"
	case "inputs":
		return "The flow's inputs"
	case "history":
		return "Past runs: " + s.Query
	case "lessons":
		return "Lessons from reviews"
	case "url":
		return s.URL
	case "kb":
		return "Knowledge base " + s.KB
	}
	return s.Kind
}

func (f *Flow) checkContext(n Node, parents []string, add func(node, level, format string, a ...any)) {
	label := firstNonEmptyStr(n.Title, n.ID)
	if len(n.Sources) == 0 && len(parents) == 0 {
		add(n.ID, "error", "%s: add a source, or connect the steps whose results it gathers.", label)
	}
	for i, s := range n.Sources {
		name := fmt.Sprintf("%s › source %d", label, i+1)
		if !slices.Contains(CtxKinds, s.Kind) {
			add(n.ID, "error", "%s: %q is not a kind of source.", name, s.Kind)
			continue
		}
		if s.Priority != "" && !slices.Contains(CtxPriorities, s.Priority) {
			add(n.ID, "error", "%s: priority is high, normal or low.", name)
		}
		switch {
		case s.Kind == "files" && len(s.Paths) == 0:
			add(n.ID, "error", "%s: say which files (e.g. docs/**/*.md).", name)
		case s.Kind == "text" && strings.TrimSpace(s.Text) == "":
			add(n.ID, "error", "%s: write the text.", name)
		case s.Kind == "history" && strings.TrimSpace(s.Query) == "":
			add(n.ID, "error", "%s: say what to look for in past runs.", name)
		case s.Kind == "url" && strings.TrimSpace(s.URL) == "":
			add(n.ID, "error", "%s: give the web address.", name)
		case s.Kind == "kb" && strings.TrimSpace(s.KB) == "":
			add(n.ID, "error", "%s: choose the knowledge base.", name)
		case s.Kind == "kb" && strings.TrimSpace(s.Query) == "" && strings.TrimSpace(n.Goal) == "":
			add(n.ID, "warning", "%s: say what to look for in it (or the step's purpose), so it finds the right passages.", name)
		}
		for _, p := range s.Paths {
			if strings.Contains(p, "..") {
				add(n.ID, "error", "%s: %q leaves the project; use paths inside it.", name, p)
			}
		}
	}
	if n.Budget != 0 && (n.Budget < MinCtxBudget || n.Budget > MaxCtxBudget) {
		add(n.ID, "error", "%s: the budget is %d to %d tokens.", label, MinCtxBudget, MaxCtxBudget)
	}
	if n.Condense && strings.TrimSpace(n.Goal) == "" {
		add(n.ID, "warning", "%s: say what the context is for, so condensing keeps what matters.", label)
	}
}

// Tokens estimates the tokens of a text (about 4 characters each).
func Tokens(s string) int { return ctxfit.Tokens(s) }

// CtxPiece is gathered text, before refining.
type CtxPiece struct {
	ID       string // S1, S2, …
	Label    string
	Kind     string // the source's kind, or "step"
	Priority string
	Focus    string // the source's own words to focus on
	Text     string
	// Parts: the text already cut (files: each part starts with its file's
	// name, so a part from the middle of a file still says where it is from)
	Parts []string
	Note  string // what gathering found ("3 files", "not found: …")
}

// CtxReport says what a Context step kept, for the run view.
type CtxReport struct {
	Budget    int            `json:"budget"`
	Used      int            `json:"used"`
	Condensed bool           `json:"condensed,omitempty"`
	Focus     []string       `json:"focus,omitempty"` // the words it ranked by
	Sources   []CtxSourceUse `json:"sources"`
}

// CtxSourceUse is one source in the report.
type CtxSourceUse struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Kind       string `json:"kind"`
	Tokens     int    `json:"tokens"` // all of it
	Kept       int    `json:"kept"`   // in the pack
	Chunks     int    `json:"chunks"`
	KeptChunks int    `json:"keptChunks"`
	Duplicates int    `json:"duplicates,omitempty"`
	Off        int    `json:"offTopic,omitempty"` // parts left out: nothing in them is about the purpose
	Note       string `json:"note,omitempty"`
}

// FocusWords are the words a purpose ranks by.
func FocusWords(s string) []string { return ctxfit.FocusWords(s) }

func chunks(s string) []string { return ctxfit.Chunks(s) }

// BuildContext refines gathered pieces into a pack within the budget.
func BuildContext(title, purpose string, budget int, pieces []CtxPiece) (string, CtxReport) {
	srcs := make([]ctxfit.Source, len(pieces))
	for i, p := range pieces {
		parts := p.Parts
		if parts == nil {
			parts = chunks(p.Text)
		}
		srcs[i] = ctxfit.Source{Priority: p.Priority, Focus: p.Focus, Parts: parts}
	}
	fit := ctxfit.Fit(purpose, budget, srcs)
	rep := CtxReport{Budget: budget, Focus: fit.Focus, Sources: []CtxSourceUse{}}
	// the pack, sources in order, kept parts in their order
	var b strings.Builder
	fmt.Fprintf(&b, "# Context: %s\n", title)
	if strings.TrimSpace(purpose) != "" {
		fmt.Fprintf(&b, "Purpose: %s\n", strings.TrimSpace(purpose))
	}
	for si, p := range pieces {
		f := fit.Sources[si]
		use := CtxSourceUse{ID: p.ID, Label: p.Label, Kind: p.Kind, Note: p.Note, Tokens: f.Tokens, Kept: f.Kept,
			Chunks: f.Chunks, KeptChunks: f.KeptChunks, Duplicates: f.Duplicates, Off: f.Off}
		var kept []string
		last := -1
		for i, pu := range f.Parts {
			if !pu.Kept {
				continue
			}
			// "…" where something was left out: before the first part kept,
			// and between kept parts that were not next to each other
			if i != last+1 {
				kept = append(kept, "…")
			}
			kept = append(kept, srcs[si].Parts[i])
			last = i
		}
		switch {
		case use.KeptChunks == 0:
			if use.Chunks > 0 && use.Note == "" {
				use.Note = "nothing fitted the budget"
			}
		case use.KeptChunks < use.Chunks-use.Duplicates && use.Note == "":
			use.Note = fmt.Sprintf("kept the %d most relevant of %d parts", use.KeptChunks, use.Chunks-use.Duplicates)
			if use.Off > 0 {
				use.Note += fmt.Sprintf(" (%d not about the purpose)", use.Off)
			}
		}
		rep.Sources = append(rep.Sources, use)
		if use.KeptChunks == 0 {
			continue
		}
		rep.Used += use.Kept
		fmt.Fprintf(&b, "\n## [%s] %s\n%s\n", p.ID, p.Label, strings.Join(kept, "\n\n"))
	}
	return b.String(), rep
}

// FileParts cuts a file into parts that each start with its name.
func FileParts(path, content string) []string {
	var out []string
	for _, c := range chunks(content) {
		out = append(out, "### "+path+"\n"+c)
	}
	return out
}

// ContextPreview is a Context step's pack in the designer: the connected
// steps' sample output and the sources that need nothing from the
// project; files, past runs, lessons, pages and knowledge bases are named, and read when
// the flow runs.
func ContextPreview(f *Flow, n Node, parents []string, d Data) string {
	var ps []CtxPiece
	for _, p := range parents {
		title := p
		if pn := f.Node(p); pn != nil {
			title = firstNonEmptyStr(pn.Title, p)
		}
		ps = append(ps, CtxPiece{Label: title, Kind: "step", Text: d.Steps[p]})
	}
	for _, s := range n.Sources {
		pc := CtxPiece{Label: CtxLabel(s), Kind: s.Kind, Priority: s.Priority, Focus: s.Query}
		switch s.Kind {
		case "text":
			pc.Text = Render(s.Text, d)
		case "inputs":
			pc.Text = Render("{{steps.start}}", d)
		default:
			pc.Text = "(" + CtxLabel(s) + ": read when the flow runs)"
		}
		ps = append(ps, pc)
	}
	for i := range ps {
		ps[i].ID = fmt.Sprintf("S%d", i+1)
	}
	pack, _ := BuildContext(firstNonEmptyStr(n.Title, n.ID), Render(n.Goal, d), CtxBudget(n), ps)
	return pack
}
