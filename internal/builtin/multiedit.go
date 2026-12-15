package builtin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// --- apply_edits ---------------------------------------------------------------
//
// apply_edits changes several files in one call, all or nothing: every
// change is worked out in memory first, and nothing is written unless all
// of them apply. One call instead of one per file matters most where each
// tool call is a process start (the tool CLI, without MCP).

const maxEditFiles = 50

// fileChange is one file's part of an apply_edits call.
type fileChange struct {
	rel, abs     string
	before       string // "" for a new file
	after        string
	existed      bool
	mode         fs.FileMode
	notes        []string
	create, gone bool
}

func applyEditsTool(_ context.Context, b *Box, a args) (string, error) {
	raw, ok := a["changes"].([]any)
	if !ok || len(raw) == 0 {
		return "", errors.New(`give "changes": [{"path": …, "edits": [{"old_text": …, "new_text": …}]}, {"path": …, "content": … (a new file)}, …]`)
	}
	if len(raw) > maxEditFiles {
		return "", fmt.Errorf("at most %d files per call (got %d)", maxEditFiles, len(raw))
	}
	var changes []*fileChange
	seen := map[string]bool{}
	for i, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			return "", fmt.Errorf("changes[%d] must be an object", i)
		}
		c, err := planChange(b, args(m))
		if err != nil {
			return "", fmt.Errorf("changes[%d]: %v (nothing was written)", i, err)
		}
		if seen[c.abs] {
			return "", fmt.Errorf("changes[%d]: %s is changed twice; put all its edits in one change (nothing was written)", i, c.rel)
		}
		seen[c.abs] = true
		changes = append(changes, c)
	}
	dry := a.flag("dry_run")
	if !dry {
		if err := writeChanges(b.trash, changes); err != nil {
			return "", err
		}
	}
	var out strings.Builder
	if dry {
		fmt.Fprintf(&out, "Dry run, nothing written: %s would change.\n", plural(len(changes), "file", "files"))
	} else {
		fmt.Fprintf(&out, "Changed %s.\n", plural(len(changes), "file", "files"))
	}
	budget := 40000
	for _, c := range changes {
		switch {
		case c.gone:
			fmt.Fprintf(&out, "\n== %s: deleted (moved to the trash)\n", c.rel)
			continue
		case c.create:
			fmt.Fprintf(&out, "\n== %s: created (%s)\n", c.rel, plural(len(splitLines(c.after)), "line", "lines"))
			continue
		}
		fmt.Fprintf(&out, "\n== %s (%s)\n", c.rel, strings.Join(c.notes, "; "))
		d := diffSummary(c.before, c.after)
		if budget -= len(d); budget < 0 {
			out.WriteString("(diff not shown: the output is long; read the file to check)\n")
			continue
		}
		out.WriteString(d)
	}
	return out.String(), nil
}

// planChange works out one file's new content without writing anything.
func planChange(b *Box, a args) (*fileChange, error) {
	p, err := a.need("path")
	if err != nil {
		return nil, err
	}
	abs, rel, err := b.resolve(p)
	if err != nil {
		return nil, err
	}
	c := &fileChange{rel: rel, abs: abs, mode: 0o644}
	fi, statErr := os.Stat(abs)
	c.existed = statErr == nil
	if c.existed {
		if fi.IsDir() {
			return nil, fmt.Errorf("%s is a directory", rel)
		}
		if fi.Size() > maxFileEdit {
			return nil, fmt.Errorf("%s is larger than 8 MB", rel)
		}
		c.mode = fi.Mode().Perm()
	}
	if a.flag("delete") {
		if !c.existed {
			return nil, fmt.Errorf("%s does not exist, so it cannot be deleted", rel)
		}
		if b.trash == "" {
			return nil, errors.New("deleting is not available here")
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git/") {
			return nil, fmt.Errorf("refusing to delete %s", rel)
		}
		data, err := os.ReadFile(abs) // kept to put it back if a later write fails
		if err != nil {
			return nil, err
		}
		c.before, c.gone = string(data), true
		return c, nil
	}
	if content, has := a["content"]; has {
		if c.existed && !a.flag("overwrite") {
			return nil, fmt.Errorf("%s already exists; give edits to change part of it, or overwrite=true", rel)
		}
		c.after, c.create = fmt.Sprint(content), !c.existed
		if c.existed {
			data, err := os.ReadFile(abs)
			if err != nil {
				return nil, err
			}
			c.before, c.notes = string(data), []string{"replaced the whole file"}
		}
		return c, nil
	}
	if !c.existed {
		return nil, fmt.Errorf("%s does not exist; give content to create it", rel)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	if isBinary(data) {
		return nil, fmt.Errorf("%s is a binary file", rel)
	}
	es, err := parseEdits(a)
	if err != nil {
		return nil, err
	}
	after, notes, err := applyEdits(string(data), es)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", rel, err)
	}
	c.before, c.after, c.notes = string(data), after, notes
	return c, nil
}

// writeChanges writes every change; when one fails, the files already
// written get their earlier content back and new ones are removed, so the
// workspace is as it was.
func writeChanges(trash string, changes []*fileChange) error {
	stamp := time.Now().Format("20060102-150405.000")
	var done []*fileChange
	undo := func() []string {
		var failed []string
		for i := len(done) - 1; i >= 0; i-- {
			c := done[i]
			var err error
			if c.existed {
				err = writeAtomic(c.abs, []byte(c.before), c.mode)
			} else {
				err = os.Remove(c.abs)
			}
			if err != nil {
				failed = append(failed, c.rel)
			}
		}
		return failed
	}
	for _, c := range changes {
		var err error
		if c.gone {
			// deletes are recoverable, as with delete_path: into the trash
			dest := filepath.Join(trash, stamp, filepath.FromSlash(c.rel))
			if err = os.MkdirAll(filepath.Dir(dest), 0o700); err == nil {
				err = os.Rename(c.abs, dest)
			}
		} else {
			err = writeAtomic(c.abs, []byte(c.after), c.mode)
		}
		if err != nil {
			msg := fmt.Sprintf("writing %s failed: %v; the files changed before it were put back", c.rel, err)
			if failed := undo(); len(failed) > 0 {
				msg = fmt.Sprintf("writing %s failed: %v; these could not be put back: %s", c.rel, err, strings.Join(failed, ", "))
			}
			return errors.New(msg)
		}
		done = append(done, c)
	}
	return nil
}
