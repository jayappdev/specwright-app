package core

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/fsutil"
)

// pathArgs are the arguments of built-in tools that name files.
var pathArgs = map[string]bool{"path": true, "paths": true, "to": true, "from": true, "file": true, "files": true, "out": true, "output": true, "dest": true, "save_to": true}

// agentPathAllowed refuses an agent's change to the project's .git folder.
// Git runs what .git/config and .git/hooks name (core.fsmonitor, a hook) on
// the app's next git call, so a page the AI read could otherwise get a
// command run without the run_command question.
func (h *Hub) agentPathAllowed(ctx context.Context, name string, args map[string]any) error {
	if ctx.Value(byPersonKey{}) != nil {
		return nil
	}
	if t, ok := builtin.Find(name); !ok || t.ReadOnly {
		return nil
	}
	root, err := h.need()
	if err != nil {
		return nil
	}
	for k, v := range args {
		if !pathArgs[k] {
			continue
		}
		var vals []string
		switch x := v.(type) {
		case string:
			vals = []string{x}
		case []any:
			for _, e := range x {
				if s, ok := e.(string); ok {
					vals = append(vals, s)
				}
			}
		}
		for _, p := range vals {
			if inGitDir(root, p) {
				return fmt.Errorf("not allowed: the AI may not change files in the project's .git folder (%s)", p)
			}
		}
	}
	return nil
}

// inGitDir: p (relative to root, or absolute) is in root's .git folder.
// The check ignores case, as the file systems of macOS and Windows do.
func inGitDir(root, p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	rel, err := filepath.Rel(root, fsutil.Under(root, strings.TrimSpace(p)))
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return strings.EqualFold(strings.TrimRight(first, ". "), ".git")
}
