package core

// A piece of work, after the Spec workflow: a Feature (specs/NNN-…), a bug
// or a change (bugs/NNN-…, changes/NNN-…), or the project's baseline. Flows
// › Ask AI chats about one (the "work" source): its decisions (work_record),
// its code (code_map, workcodemap.go) and its documents, revised after the
// fact only with a person's approval (revisions.go).
//
// Feature steps keep their record in the feature (harness record.jsonl).
// Track steps keep theirs in the work's folder, in the same format: each
// decision, the answers to open questions, the lead persona and the
// knowledge its prompt drew on; Discover's in baseline/.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/trace"
	"workflowstudio/internal/workflow"
)

// workForTools answers the work tools (builtin work.go).
func (h *Hub) workForTools(_ context.Context, c builtin.WorkCall) (string, error) {
	switch c.Tool {
	case "work_record":
		return h.WorkRecord(c.Str("work"), c.Str("step"), c.Str("query"))
	case "code_map":
		return h.CodeMapAnswer(CodeMapQuery{Unit: c.Str("unit"), Requirement: c.Str("requirement"), File: c.Str("file"), Query: c.Str("query"), Term: c.Str("term")})
	case "propose_revision":
		var edits []RevisionEdit
		if raw, ok := c.Args["edits"].([]any); ok {
			for _, x := range raw {
				if m, ok := x.(map[string]any); ok {
					o, _ := m["old"].(string)
					n, _ := m["new"].(string)
					edits = append(edits, RevisionEdit{Old: o, New: n})
				}
			}
		}
		return h.ProposeRevision(c.Str("work"), c.Str("doc"), c.Str("reason"), edits, c.Str("text"))
	}
	return "", fmt.Errorf("no work tool %q", c.Tool)
}

// WorkRef is a piece of work, as the app lists them.
type WorkRef struct {
	Ref     string `json:"ref"`  // its folder, workspace-relative
	Kind    string `json:"kind"` // feature | bug | change | baseline
	Title   string `json:"title"`
	Track   string `json:"track,omitempty"` // the track's name (Bugfix, Refactor…)
	Closed  bool   `json:"closed,omitempty"`
	Verdict string `json:"verdict,omitempty"`
	Current bool   `json:"current,omitempty"` // the open workflow's work
}

// trackProjectDir is the folder of the project the tracks work on.
func (h *Hub) trackProjectDir(root string) (string, string) {
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	return filepath.Join(root, filepath.FromSlash(project)), project
}

// trackRecordPath is the record of track step stepID of the open workflow:
// the work's folder (the current one, else the last), or baseline/ for
// Discover. "" when there is no folder yet.
func (h *Hub) trackRecordPath(stepID string) string {
	root := h.Root()
	if root == "" {
		return ""
	}
	h.mu.RLock()
	cmd, track := "", ""
	if h.wf != nil && workflow.IsTrack(h.wf.ID) {
		track = workflow.TrackOf(h.wf.ID)
		if i := h.wf.Index(stepID); i >= 0 {
			cmd = h.wf.Steps[i].Cmd
		}
	}
	h.mu.RUnlock()
	t := workflow.TrackByID(track)
	if t == nil || cmd == "" {
		return ""
	}
	dir, _ := h.trackProjectDir(root)
	if cmd == workflow.DiscoverCmd {
		return filepath.Join(dir, baselineDir, harness.FileName)
	}
	cur := currentWork(dir, t.Folder)
	if cur == "" {
		l := workFolders(dir, t.Folder)
		if len(l) == 0 {
			return ""
		}
		cur = l[len(l)-1]
	}
	return filepath.Join(dir, t.Folder, cur, harness.FileName)
}

// trackLeadOf is a track step's lead persona and its version, for the
// record ("" when it has none).
func (h *Hub) trackLeadOf(stepID string) (string, string) {
	root := h.Root()
	if root == "" {
		return "", ""
	}
	if p, ok := h.trackLead(root, stepID); ok {
		return p.ID, p.Ref() + " " + p.Hash
	}
	return "", ""
}

// recordTrackDecision records a person's decision on a track step's run:
// approved, changes requested (with what to change) or rejected.
func (h *Hub) recordTrackDecision(step, run, kind, feedback, by string) {
	rec := h.trackRecordPath(step)
	if rec == "" {
		return
	}
	if by = strings.TrimSpace(by); by == "" {
		by = h.me()
	}
	action := map[string]string{"approve": harness.Approved, "changes": harness.ChangesRequested, "reject": harness.Rejected}[kind]
	pid, pver := h.trackLeadOf(step)
	_ = harness.Append(rec, harness.Entry{Step: step, Persona: pid, PersonaVersion: pver, Person: by, Run: run, Action: action,
		Description: strings.TrimSpace(feedback)})
}

// recordTrackEntries adds entries to a track step's record (open
// questions answered, a code map sent back to Discover).
func (h *Hub) recordTrackEntries(step string, es ...harness.Entry) {
	if rec := h.trackRecordPath(step); rec != "" {
		_ = harness.Append(rec, es...)
	}
}

// Works lists the pieces of work in the open project: its features, bugs
// and changes, newest first, and its baseline.
func (h *Hub) Works() ([]WorkRef, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	rel := func(abs string) string {
		r, err := filepath.Rel(root, abs)
		if err != nil {
			return filepath.ToSlash(abs)
		}
		return filepath.ToSlash(r)
	}
	h.mu.RLock()
	wfID := ""
	if h.wf != nil {
		wfID = h.wf.ID
	}
	h.mu.RUnlock()
	var out []WorkRef
	dir, _ := h.trackProjectDir(root)
	for _, kind := range []string{"changes", "bugs"} {
		l := workFolders(dir, kind)
		cur := currentWork(dir, kind)
		for i := len(l) - 1; i >= 0; i-- {
			abs := filepath.Join(dir, kind, l[i])
			w := WorkRef{Ref: rel(abs), Kind: strings.TrimSuffix(kind, "s"), Title: workTitle(l[i]), Track: trackNameOf(abs, kind), Closed: l[i] != cur}
			if v, _ := workVerdict(abs); v != "" {
				w.Verdict = v
			}
			w.Current = !w.Closed && workflow.IsTrack(wfID) && workflow.TrackByID(workflow.TrackOf(wfID)).Folder == kind
			out = append(out, w)
		}
	}
	spec := h.specDir()
	fs := trace.Features(spec)
	for i := len(fs) - 1; i >= 0; i-- {
		out = append(out, WorkRef{Ref: rel(filepath.Join(spec, filepath.FromSlash(fs[i].Dir))), Kind: "feature", Title: workTitle(fs[i].Name), Track: "Feature",
			Current: fs[i].Current && !workflow.IsTrack(wfID)})
	}
	if fileExists(filepath.Join(dir, baselineDir, "requirements.md")) || fileExists(filepath.Join(dir, baselineDir, "index.md")) {
		out = append(out, WorkRef{Ref: rel(filepath.Join(dir, baselineDir)), Kind: "baseline", Title: "The project as it is (baseline)"})
	}
	return out, nil
}

// trackNameOf: which track a work folder was made by, from its documents.
func trackNameOf(abs, kind string) string {
	if kind == "bugs" {
		return "Bugfix"
	}
	switch {
	case fileExists(filepath.Join(abs, "mapping.md")):
		return "Migrate"
	case fileExists(filepath.Join(abs, "inventory.md")):
		return "Modernize"
	case fileExists(filepath.Join(abs, "characterize.md")):
		return "Refactor"
	}
	return "Change existing code"
}

// workVerdict is a work's verdict (verify.md), and whether it passed.
func workVerdict(abs string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(abs, "verify.md"))
	if err != nil {
		return "", false
	}
	if m := verdictRE.FindStringSubmatch(string(b)); m != nil {
		return m[1], m[1] == "FIXED" || m[1] == "VERIFIED" || m[1] == "MATCH"
	}
	return "", false
}

// work is a resolved piece of work.
type work struct {
	WorkRef
	abs     string   // its folder
	records []string // its record files
}

// resolveWork finds the work ref names ("" = the open workflow's own).
func (h *Hub) resolveWork(ref string) (work, error) {
	ws, err := h.Works()
	if err != nil {
		return work{}, err
	}
	root := h.Root()
	ref = strings.Trim(filepath.ToSlash(strings.TrimSpace(ref)), "/")
	var pick *WorkRef
	for i := range ws {
		w := &ws[i]
		if ref == "" && w.Current || ref != "" && (w.Ref == ref || strings.HasSuffix(w.Ref, "/"+ref) || ref == "baseline" && w.Kind == "baseline") {
			pick = w
			break
		}
	}
	if pick == nil && ref == "" && len(ws) > 0 {
		pick = &ws[0]
	}
	if pick == nil {
		var names []string
		for _, w := range ws {
			names = append(names, w.Ref)
		}
		if len(names) == 0 {
			return work{}, errors.New("this project has no Spec workflow work yet")
		}
		return work{}, fmt.Errorf("no work %q; there is %s", ref, strings.Join(names, ", "))
	}
	w := work{WorkRef: *pick, abs: filepath.Join(root, filepath.FromSlash(pick.Ref))}
	w.records = []string{filepath.Join(w.abs, harness.FileName)}
	if w.Kind == "feature" {
		w.records = append([]string{harness.Path(h.specDir(), "")}, w.records...) // the constitution's, before the feature
	}
	return w, nil
}

// workDocsOf lists a work's documents (Markdown and JSON, not the record).
func workDocsOf(abs string) []string {
	var out []string
	_ = filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && p != abs && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		ext := strings.ToLower(filepath.Ext(p))
		if !d.IsDir() && (ext == ".md" || ext == ".json" || ext == ".yaml" || ext == ".yml") && d.Name() != harness.FileName {
			r, _ := filepath.Rel(abs, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// stepLeads: who leads each step of a work, and the knowledge and
// standards they search.
func (h *Hub) stepLeads(w work) []string {
	root := h.Root()
	ps, _ := harness.LoadPersonas(root)
	byID := map[string]harness.Persona{}
	for _, p := range ps {
		byID[p.ID] = p
	}
	line := func(step, lead string, support []string) string {
		p, ok := byID[lead]
		if !ok {
			return ""
		}
		s := fmt.Sprintf("- %s: led by %s v%d", step, p.Name, p.Version)
		if len(p.Knowledge) > 0 {
			s += "; knowledge bases " + strings.Join(p.Knowledge, ", ")
		}
		if len(p.Standards) > 0 {
			s += "; enterprise standards " + strings.Join(p.Standards, ", ")
		}
		var rv []string
		for _, id := range support {
			if q, ok := byID[id]; ok {
				rv = append(rv, q.Name)
			}
		}
		if len(rv) > 0 {
			s += "; reviewed by " + strings.Join(rv, ", ")
		}
		return s
	}
	var out []string
	switch w.Kind {
	case "feature":
		for _, r := range harness.Rules {
			if l := line(r.Step, r.Lead, r.Support); l != "" {
				out = append(out, l)
			}
		}
	case "baseline":
		if l := line("discover", trackLeads[workflow.DiscoverCmd], nil); l != "" {
			out = append(out, l)
		}
	default:
		for _, t := range workflow.Tracks {
			if t.Name != w.Track {
				continue
			}
			for _, s := range t.Steps {
				if s.Cmd == workflow.DiscoverCmd {
					continue
				}
				if l := line(s.ID+" ("+s.Title+")", trackLeads[s.Cmd], nil); l != "" {
					out = append(out, l)
				}
			}
		}
	}
	return out
}

// WorkRecord answers work_record: a work's documents, who leads each
// step with which knowledge, its record (decisions, answers, personas and
// knowledge consulted, revisions) and the commits that touched it.
func (h *Hub) WorkRecord(ref, step, query string) (string, error) {
	w, err := h.resolveWork(ref)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n%s · %s/", w.Title, textutil.FirstNonEmpty(w.Track, w.Kind), w.Ref)
	if w.Kind != "feature" && w.Kind != "baseline" {
		if w.Closed {
			b.WriteString(" · closed")
		} else {
			b.WriteString(" · in progress")
		}
	}
	if w.Verdict != "" {
		b.WriteString(" · verdict " + w.Verdict)
	}
	b.WriteString("\n\n## Documents (read them with read_file; the path is under " + w.Ref + "/)\n")
	for _, d := range workDocsOf(w.abs) {
		st, _ := os.Stat(filepath.Join(w.abs, filepath.FromSlash(d)))
		if st != nil {
			fmt.Fprintf(&b, "- %s (%s, changed %s)\n", d, sizeWord(st.Size()), st.ModTime().Format("2006-01-02 15:04"))
		}
	}
	if leads := h.stepLeads(w); len(leads) > 0 {
		b.WriteString("\n## Who leads each step (its persona now; the record says which version ran)\n" + strings.Join(leads, "\n") + "\n")
	}
	var es []harness.Entry
	for _, r := range w.records {
		e, _ := harness.Read(r)
		es = append(es, e...)
	}
	sort.SliceStable(es, func(i, j int) bool { return es[i].At.Before(es[j].At) })
	q := strings.ToLower(strings.TrimSpace(query))
	var lines []string
	for _, e := range es {
		if step != "" && !strings.EqualFold(e.Step, step) {
			continue
		}
		l := entryLine(e)
		if q != "" && !strings.Contains(strings.ToLower(l), q) {
			continue
		}
		lines = append(lines, l)
	}
	b.WriteString("\n## Record (oldest first: decisions, answers, the personas and knowledge each run drew on, revisions)\n")
	switch {
	case len(lines) == 0 && len(es) == 0:
		b.WriteString("Nothing recorded yet (work done before the app kept a record for it has none: read its documents).\n")
	case len(lines) == 0:
		b.WriteString("No entry matches.\n")
	default:
		if len(lines) > 200 {
			fmt.Fprintf(&b, "(the last 200 of %d; narrow with step or query)\n", len(lines))
			lines = lines[len(lines)-200:]
		}
		b.WriteString(strings.Join(lines, "\n") + "\n")
	}
	if c := gitLogOf(h.Root(), w.Ref); c != "" {
		b.WriteString("\n## Commits that touched it\n" + c)
	}
	return b.String(), nil
}

func entryLine(e harness.Entry) string {
	var p []string
	p = append(p, e.At.Local().Format("2006-01-02 15:04"))
	if e.Step != "" {
		p = append(p, e.Step)
	}
	what := e.Action
	if e.Person != "" {
		what += " by " + e.Person
	}
	if e.Doc != "" {
		what += " · " + e.Doc
		if e.Version != "" {
			what += " v" + e.Version
		}
	}
	if e.Item != "" {
		what += " · " + e.Item
	}
	p = append(p, what)
	if e.PersonaVersion != "" {
		p = append(p, "persona "+strings.Fields(e.PersonaVersion)[0])
	}
	if e.Description != "" {
		d := strings.ReplaceAll(e.Description, "\n", " ⏎ ")
		if len(d) > 600 {
			d = d[:600] + "…"
		}
		p = append(p, "“"+d+"”")
	}
	if e.Run != "" {
		p = append(p, "run "+e.Run)
	}
	return "- " + strings.Join(p, " · ")
}

func sizeWord(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}

// gitLogOf: the last commits that touched a folder ("" outside git).
func gitLogOf(root, rel string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := procutil.CommandContext(ctx, "git", "-C", root, "log", "-n", "15", "--date=short", "--format=- %h %ad %an: %s", "--", rel).Output()
	if err != nil {
		return ""
	}
	return string(out)
}
