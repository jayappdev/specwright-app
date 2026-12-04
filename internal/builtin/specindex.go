package builtin

// spec_index: a Spec Kit feature's documents (spec, plan, research, data
// model, contracts, tasks, checklists, the constitution) indexed by
// section, so the AI reads the part it needs instead of whole files again
// and again (docs/design/2026-12-03-spec-traceability.md §3.5a). The app
// answers it (Config.SpecIndex; core specindex.go).

import (
	"context"
	"errors"
)

// SpecQuery is one spec_index call.
type SpecQuery struct {
	Feature  string // "" = the current feature
	Doc      string // a document: outline it, or read its section Heading
	Heading  string
	Item     string // an item id: FR-012, SC-003, T021
	Query    string // words to search for
	MaxChars int
}

func specIndex(ctx context.Context, b *Box, a args) (string, error) {
	if b.specIndex == nil {
		return "", errors.New("there is no Spec Kit project here")
	}
	return b.specIndex(ctx, SpecQuery{Feature: a.str("feature"), Doc: a.str("doc"), Heading: a.str("heading"), Item: a.str("item"),
		Query: a.str("query"), MaxChars: a.num("max_chars", 12000, 500, 60000)})
}
