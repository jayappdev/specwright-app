package builtin

// work_record, code_map and propose_revision: a piece of Spec workflow work
// (a Feature, a bug, a change or the baseline) in a chat about it. The app
// answers them (Config.Work; core workrecord.go, workcodemap.go,
// revisions.go).

import (
	"context"
	"errors"
)

// WorkCall is one call of a work tool: its name and arguments.
type WorkCall struct {
	Tool string
	Args map[string]any
}

func workTool(ctx context.Context, b *Box, a args, name string) (string, error) {
	if b.work == nil {
		return "", errors.New("there is no Spec workflow work here")
	}
	return b.work(ctx, WorkCall{Tool: name, Args: a})
}

func workRecord(ctx context.Context, b *Box, a args) (string, error) {
	return workTool(ctx, b, a, "work_record")
}

func codeMapTool(ctx context.Context, b *Box, a args) (string, error) {
	return workTool(ctx, b, a, "code_map")
}

func proposeRevision(ctx context.Context, b *Box, a args) (string, error) {
	return workTool(ctx, b, a, "propose_revision")
}

// Str reads a string argument of a work call.
func (c WorkCall) Str(k string) string { return args(c.Args).str(k) }
