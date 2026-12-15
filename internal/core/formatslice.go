package core

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/apphome"
)

// A build check's "format" command formats the files a slice changed: the
// app runs it after the agent stops and before the build, without AI. It
// names the files with placeholders the app fills in:
//
//	{files:.go}        the changed .go files, quoted, separated by spaces
//	{files:.js,.ts}    the same for several extensions
//	{regex:.java}      a comma-separated list of regexes matching them
//	                   (Spotless's -DspotlessFiles)
//
// The build check itself never runs it (it would format the whole
// project), and its failure is never the agent's to fix.
const formatID = "format"

var filesPlaceholder = regexp.MustCompile(`\{(files|regex):([^}]*)\}`)

// fillFiles puts files into cmd's placeholders. Of a command joined with
// " && " (one per stack), a part whose placeholders find no file is left
// out; false when no part is left (nothing to format).
func fillFiles(cmd string, files []string) (string, bool) {
	var parts []string
	for _, p := range strings.Split(cmd, " && ") {
		if f, ok := fillPart(p, files); ok {
			parts = append(parts, f)
		}
	}
	return strings.Join(parts, " && "), len(parts) > 0
}

// fillPart fills one command's placeholders; false when one of them finds
// no file.
func fillPart(cmd string, files []string) (string, bool) {
	ok := true
	out := filesPlaceholder.ReplaceAllStringFunc(cmd, func(m string) string {
		p := filesPlaceholder.FindStringSubmatch(m)
		var exts []string
		for _, e := range strings.Split(p[2], ",") {
			if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
				exts = append(exts, e)
			}
		}
		var picked []string
		for _, f := range files {
			if strings.ContainsAny(f, "'\"\n\r`$") {
				continue // never into a command line
			}
			ext := strings.ToLower(filepath.Ext(f))
			for _, e := range exts {
				if ext == e {
					picked = append(picked, f)
					break
				}
			}
		}
		if len(picked) == 0 {
			ok = false
			return ""
		}
		if p[1] == "regex" {
			rs := make([]string, len(picked))
			for i, f := range picked {
				rs[i] = ".*" + strings.ReplaceAll(regexp.QuoteMeta(filepath.ToSlash(f)), "/", `[/\\]`)
			}
			return shellQuote(strings.Join(rs, ","))
		}
		qs := make([]string, len(picked))
		for i, f := range picked {
			qs[i] = shellQuote(f)
		}
		return strings.Join(qs, " ")
	})
	return out, ok
}

func shellQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + s + `"`
	}
	return "'" + s + "'"
}

// changedFiles: the project's files changed since the last commit, new
// ones too, relative to dir; not deleted ones, nor the app's folders or the
// work's own folder (its documents are not code).
func changedFiles(dir, folder string) []string {
	spec := []string{"--", ".", ":(exclude)" + apphome.ProjectDirName, ":(exclude).fetch", ":(exclude).specify"}
	if rel, err := filepath.Rel(dir, folder); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
		spec = append(spec, ":(exclude)"+filepath.ToSlash(rel))
	}
	changed, err := git(dir, append([]string{"diff", "--name-only", "--relative", "--diff-filter=d", "HEAD"}, spec...)...)
	if err != nil {
		return nil
	}
	untracked, _ := git(dir, append([]string{"ls-files", "--others", "--exclude-standard"}, spec...)...)
	var out []string
	seen := map[string]bool{}
	for _, l := range strings.Split(string(changed)+"\n"+string(untracked), "\n") {
		if l = strings.TrimSpace(l); l != "" && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

// formatChanged runs the format command on the files the slice changed.
// What it does is shown in the run; a failure is noted and the slice goes
// on (the build and the tests say what matters).
func (t *sliceTest) formatChanged(ctx context.Context, emit func(agent.Event), round int) {
	if t.format == nil {
		return
	}
	cmd, ok := fillFiles(t.format.Command, changedFiles(t.dir, t.folder))
	if !ok {
		return
	}
	f := *t.format
	f.Command = cmd
	rs, ok := runAppCommands(ctx, t.dir, []CheckCommand{f}, t.redact, emit, fmt.Sprintf("slice-format-%d", round))
	if !ok && ctx.Err() == nil && len(rs) > 0 {
		emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("The formatter failed (exit %d); the slice goes on unformatted", rs[0].Exit)})
	}
}
