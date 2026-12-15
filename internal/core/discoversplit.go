package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/loop"
)

// Discover split by module: on a project with several modules and no
// baseline yet, the code-units/ pages are written by one run per part, a
// few at a time, and then the step's own run writes the rest of the
// baseline from them (the index, requirements, glossary…). The app's code
// map check still checks every link afterwards.

const (
	discoverParallel = 3  // part runs at a time
	discoverMaxParts = 6  // modules are grouped into at most this many parts
	discoverMinFiles = 80 // smaller projects: one run, as before
)

// discoverModule is one module of the project: its name for its page,
// its folder, and how many source files it has.
type discoverModule struct {
	Name, Path string
	Files      int
}

// discoverSplitFor: Discover's split, or nil when one run is better (one
// module, a small project, or a baseline to update rather than write).
func (h *Hub) discoverSplitFor(dir, base, input string) func(agent.Driver) agent.Driver {
	if fileExists(filepath.Join(dir, baselineDir, "requirements.md")) {
		return nil // updating a baseline reads what changed: one run
	}
	parts := discoverParts(projectModules(dir))
	if len(parts) < 2 {
		return nil
	}
	return func(d agent.Driver) agent.Driver {
		return &discoverSplit{Driver: d, dir: dir, base: base, input: input, parts: parts}
	}
}

type discoverSplit struct {
	agent.Driver
	dir, base, input string
	parts            [][]discoverModule
}

func (s *discoverSplit) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	var mu sync.Mutex // the step's emit is not for several runs at once
	safe := func(ev agent.Event) { mu.Lock(); defer mu.Unlock(); emit(ev) }
	n := 0
	for _, p := range s.parts {
		n += len(p)
	}
	safe(agent.Event{Type: "app.check", Summary: fmt.Sprintf("Discover in %d parts (%d modules), %d at a time: each writes its modules' pages in code-units/, then one run writes the rest of the baseline", len(s.parts), n, discoverParallel)})
	sem := make(chan struct{}, discoverParallel)
	var wg sync.WaitGroup
	for i, part := range s.parts {
		wg.Add(1)
		go func(i int, part []discoverModule) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			s.runPart(ctx, req, i, part, safe)
		}(i, part)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return agent.Result{}, ctx.Err()
	}
	req.Prompt += "\n\n" + s.doneNote()
	return s.Driver.Run(ctx, req, emit)
}

// runPart runs one part in a conversation of its own. Its events say which
// part they are (the step's loop check leaves them to this part's own); a
// part that fails or loops is left to the last run.
func (s *discoverSplit) runPart(ctx context.Context, req agent.Request, i int, part []discoverModule, emit func(agent.Event)) {
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	label := fmt.Sprintf("part %d of %d", i+1, len(s.parts))
	det := loop.New(loop.Config{})
	looped := ""
	tag := func(ev agent.Event) {
		if pctx.Err() != nil {
			return
		}
		d := make(map[string]any, len(ev.Data)+1)
		for k, v := range ev.Data {
			d[k] = v
		}
		d["part"] = label
		ev.Data = d
		emit(ev)
		if v := partLoop(det, ev); v != nil {
			looped = v.Reason
			cancel()
		}
	}
	r := req
	r.Prompt, r.SessionID, r.Resume = s.partPrompt(part), "", false
	emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("Discover %s: %s", label, moduleNames(part))})
	_, err := s.Driver.Run(pctx, r, tag)
	switch {
	case ctx.Err() != nil:
	case looped != "":
		emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("Discover %s stopped: it seemed stuck (%s); the last run documents its modules", label, looped)})
	case err != nil:
		emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("Discover %s failed (%v); the last run documents its modules", label, err)})
	}
}

// partLoop: the loop check of one part's run.
func partLoop(d *loop.Detector, ev agent.Event) *loop.Verdict {
	switch ev.Type {
	case "tool.call":
		name, _ := ev.Data["tool"].(string)
		id, _ := ev.Data["id"].(string)
		return d.Call(id, name, ev.Data["args"])
	case "tool.result":
		id, _ := ev.Data["id"].(string)
		ok, _ := ev.Data["ok"].(bool)
		out, _ := ev.Data["output"].(string)
		d.Result(id, ok, out)
	case "model.text":
		t, _ := ev.Data["text"].(string)
		return d.Reply(t)
	}
	return nil
}

func (s *discoverSplit) partPrompt(part []discoverModule) string {
	var b strings.Builder
	fmt.Fprintf(&b, `You write part of this existing project's baseline, in %s, in a run of your own: other runs write the other modules' pages at the same time, and a last run writes current-state.md, requirements.md, conventions.md, index.md and glossary.md from all the pages. Change no code, run no build and no tests, and write only the pages below.

For each module below, write %scode-units/<module>.md: %s
Link a unit of another module as code-units/<its module>.md#<its heading>, using the module names below and in the list of all modules. Read the code to write the unit pages, not only names and signatures; mark a guess [UNSURE]. If you generate a page with a script, check its output: no field may say undefined, null or [object Object].

Your modules:
`, s.base, s.base, unitPages)
	for _, m := range part {
		fmt.Fprintf(&b, "- %s: %s/ (%s.md)\n", m.Name, m.Path, m.Name)
	}
	b.WriteString("\nAll the modules: ")
	var all []string
	for _, p := range s.parts {
		for _, m := range p {
			all = append(all, m.Name+" ("+m.Path+"/)")
		}
	}
	b.WriteString(strings.Join(all, ", ") + ".")
	if in := strings.TrimSpace(s.input); in != "" {
		b.WriteString("\n\nWhere to look closer, from the person: " + in)
	}
	return b.String()
}

// doneNote: for the last run, the pages the parts wrote and those missing.
func (s *discoverSplit) doneNote() string {
	var done, missing []string
	for _, p := range s.parts {
		for _, m := range p {
			if fileExists(filepath.Join(s.dir, baselineDir, "code-units", m.Name+".md")) {
				done = append(done, m.Name)
			} else {
				missing = append(missing, m.Name+" ("+m.Path+"/)")
			}
		}
	}
	note := ""
	if len(done) > 0 {
		note = fmt.Sprintf("The code-units/ pages of %s were written just now, by runs of their own, one per part. Do not write them again: read them, and write the rest of the baseline from them and the code, correcting a page only where it is wrong or a link does not resolve.", strings.Join(done, ", "))
	}
	if len(missing) > 0 {
		note += " Write the pages of these modules yourself, as said above: " + strings.Join(missing, ", ") + "."
	}
	return strings.TrimSpace(note)
}

func moduleNames(ms []discoverModule) string {
	ns := make([]string, len(ms))
	for i, m := range ms {
		ns[i] = m.Name
	}
	return strings.Join(ns, ", ")
}

// discoverParts groups the modules into parts of about the same size
// (largest first into the smallest part); none when the project is small
// or has fewer than two modules with code.
func discoverParts(ms []discoverModule) [][]discoverModule {
	total := 0
	var with []discoverModule
	for _, m := range ms {
		if m.Files > 0 {
			with = append(with, m)
			total += m.Files
		}
	}
	if len(with) < 2 || total < discoverMinFiles {
		return nil
	}
	sort.SliceStable(with, func(i, j int) bool { return with[i].Files > with[j].Files })
	n := min(len(with), discoverMaxParts)
	parts := make([][]discoverModule, n)
	size := make([]int, n)
	for _, m := range with {
		k := 0
		for i := range size {
			if size[i] < size[k] {
				k = i
			}
		}
		parts[k] = append(parts[k], m)
		size[k] += m.Files
	}
	return parts
}

var (
	mavenModuleRE   = regexp.MustCompile(`<module>\s*([^<]+?)\s*</module>`)
	gradleIncludeRE = regexp.MustCompile(`(?m)^\s*include\b(.*)$`)
	quotedRE        = regexp.MustCompile(`["']([^"']+)["']`)
)

// projectModules: the project's modules from its build files (Maven
// modules, Gradle subprojects, npm workspaces), else for Go its top-level
// packages (one level into cmd/, internal/ and pkg/); each with how many
// source files it has.
func projectModules(dir string) []discoverModule {
	read := func(f string) string { b, _ := os.ReadFile(filepath.Join(dir, f)); return string(b) }
	var paths []string
	if pom := read("pom.xml"); pom != "" {
		for _, m := range mavenModuleRE.FindAllStringSubmatch(pom, -1) {
			paths = append(paths, m[1])
		}
	}
	for _, f := range []string{"settings.gradle", "settings.gradle.kts"} {
		for _, l := range gradleIncludeRE.FindAllStringSubmatch(read(f), -1) {
			for _, q := range quotedRE.FindAllStringSubmatch(l[1], -1) {
				paths = append(paths, strings.ReplaceAll(strings.TrimPrefix(q[1], ":"), ":", "/"))
			}
		}
	}
	var pj struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}
	if json.Unmarshal([]byte(read("package.json")), &pj) == nil && len(pj.Workspaces) > 0 {
		var globs []string
		if json.Unmarshal(pj.Workspaces, &globs) != nil {
			var w struct {
				Packages []string `json:"packages"`
			}
			_ = json.Unmarshal(pj.Workspaces, &w)
			globs = w.Packages
		}
		for _, g := range globs {
			ms, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(g)))
			for _, m := range ms {
				if st, err := os.Stat(m); err == nil && st.IsDir() {
					if rel, err := filepath.Rel(dir, m); err == nil {
						paths = append(paths, filepath.ToSlash(rel))
					}
				}
			}
		}
	}
	if len(paths) == 0 && fileExists(filepath.Join(dir, "go.mod")) {
		paths = goModules(dir)
	}
	var out []discoverModule
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.Trim(filepath.ToSlash(filepath.Clean(p)), "/")
		if p == "" || p == "." || strings.HasPrefix(p, "..") || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, discoverModule{Name: strings.ReplaceAll(p, "/", "-"), Path: p, Files: sourceFiles(filepath.Join(dir, p))})
	}
	return out
}

// goModules: a Go project's top-level folders with Go code; cmd/,
// internal/ and pkg/ count their sub-folders instead.
func goModules(dir string) []string {
	var out []string
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if !e.IsDir() || skipDir(e.Name()) {
			continue
		}
		if n := e.Name(); n == "cmd" || n == "internal" || n == "pkg" {
			subs, _ := os.ReadDir(filepath.Join(dir, n))
			for _, s := range subs {
				if s.IsDir() && !skipDir(s.Name()) {
					out = append(out, n+"/"+s.Name())
				}
			}
			continue
		}
		out = append(out, e.Name())
	}
	return out
}

func skipDir(n string) bool {
	switch n {
	case "node_modules", "vendor", "target", "build", "dist", "out", "bin", "obj", "testdata", "__pycache__":
		return true
	}
	return strings.HasPrefix(n, ".")
}

var sourceExts = map[string]bool{".go": true, ".java": true, ".kt": true, ".scala": true, ".groovy": true, ".js": true, ".jsx": true, ".ts": true,
	".tsx": true, ".vue": true, ".svelte": true, ".py": true, ".rb": true, ".php": true, ".cs": true, ".fs": true, ".vb": true, ".rs": true,
	".c": true, ".cc": true, ".cpp": true, ".h": true, ".hpp": true, ".swift": true, ".m": true, ".sql": true}

// sourceFiles counts the source files under dir (stops counting at 5000).
func sourceFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if sourceExts[strings.ToLower(filepath.Ext(p))] {
			if n++; n >= 5000 {
				return filepath.SkipAll
			}
		}
		return nil
	})
	return n
}
