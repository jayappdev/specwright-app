package builtin

// spec_propose_obsolete: in the Spec workflow, the AI proposes that a
// requirement is superseded by another (a clarification that contradicts
// it, a conflict Analyze found) or obsolete. It only proposes: a person
// confirms or declines in the app, and only then is the item struck
// through (core harness.go).

import (
	"context"
	"errors"
	"strings"
)

// SpecProposeArgs is one spec_propose_obsolete call.
type SpecProposeArgs struct {
	Item         string // FR-004
	SupersededBy string // FR-012 ("" = obsolete, replaced by nothing)
	Reason       string // the clarification or conflict, e.g. "CLR-003: partial shipments allowed"
}

func specPropose(ctx context.Context, b *Box, a args) (string, error) {
	if b.specPropose == nil {
		return "", errors.New("there is no Spec workflow run here")
	}
	r := SpecProposeArgs{Item: strings.ToUpper(strings.TrimSpace(a.str("item"))), SupersededBy: strings.ToUpper(strings.TrimSpace(a.str("superseded_by"))), Reason: strings.TrimSpace(a.str("reason"))}
	if r.Item == "" || r.Reason == "" {
		return "", errors.New("give the item (FR-004) and the reason (the clarification or conflict)")
	}
	return b.specPropose(ctx, r)
}
