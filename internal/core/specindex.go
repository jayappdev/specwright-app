package core

// The Spec workflow's document index (docs/design/2026-12-03-spec-
// traceability.md §3.5a, M1): a feature's documents by section, so a step
// reads the part it needs (spec_index) instead of whole files again and
// again; its requirements with their EARS check, kept in trace.json; and
// what each step run read through the index, against the whole documents.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/speckit"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/trace"
)

// SpecReport is a feature's requirements and documents, for the
// Requirements view.
type SpecReport struct {
	Features []trace.Feature `json:"features"`
	Feature  trace.Feature   `json:"feature"`
	System   string          `json:"system,omitempty"` // the spec's system name ("" = THE SYSTEM)
	Items    []trace.Item    `json:"items"`            // from trace.json, each present one with its EARS check
	Docs     []SpecDoc       `json:"docs"`
	Total    int             `json:"total"`            // tokens of all the documents
	Reads    []SpecRead      `json:"reads,omitempty"`  // the last step runs' reading
	Template bool            `json:"template"`         // the EARS spec template is installed
	Matrix   trace.Matrix    `json:"matrix"`           // traceability: each requirement's design, tasks and tests, and the gaps
	Compat   string          `json:"compat,omitempty"` // why Workflow Studio's templates may not work in this Spec Kit
	// NeedsPrep: the feature was planned before traceability (a plan with no
	// design elements, or tasks naming no requirement): Prepare for tracking
	NeedsPrep bool `json:"needsPrep,omitempty"`
}

// SpecDoc is one indexed document.
type SpecDoc struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Tokens   int    `json:"tokens"`
	Sections int    `json:"sections"`
}

// SpecRead is what one step run read through spec_index.
type SpecRead struct {
	Run   string    `json:"run"`
	Step  string    `json:"step"`
	Calls int       `json:"calls"`
	Read  int       `json:"read"`  // tokens it was given
	Total int       `json:"total"` // tokens of the feature's documents
	At    time.Time `json:"at"`
}

// specIndexState: the run being counted, and the last runs' reading.
type specIndexState struct {
	cur   map[string]*SpecRead // by run: parallel runs read at once
	reads []SpecRead
}

// specFeature finds the Spec Kit project folder and a feature in it.
func (h *Hub) specFeature(name string) (string, trace.Feature, error) {
	if h.Root() == "" {
		return "", trace.Feature{}, errors.New("no workspace is open")
	}
	dir := h.specDir()
	f, err := trace.Pick(dir, name)
	return dir, f, err
}

// specIndexDir is where a feature's search index lives (rebuilt from the
// documents; never committed).
func (h *Hub) specIndexDir(f trace.Feature) string {
	name := f.Name
	if rel := h.specRel(); rel != "" {
		name = strings.ReplaceAll(rel, "/", "_") + "--" + name
	}
	return apphome.ProjectDir(h.Root(), "trace", name)
}

// openSpecIndex opens a feature's index, brought up to date with its
// documents (only the changed ones are read).
func (h *Hub) openSpecIndex(name string) (*trace.Index, string, trace.Feature, error) {
	dir, f, err := h.specFeature(name)
	if err != nil {
		return nil, "", f, err
	}
	x, err := trace.Open(h.specIndexDir(f), dir, f)
	if err != nil {
		return nil, "", f, err
	}
	if _, err := x.Sync(); err != nil {
		x.Close()
		return nil, "", f, err
	}
	return x, dir, f, nil
}

// SpecIndex answers spec_index: every answer is a query on the feature's
// index (trace/index.go), never a whole file.
func (h *Hub) SpecIndex(ctx context.Context, q builtin.SpecQuery) (string, error) {
	x, _, _, err := h.openSpecIndex(q.Feature)
	if err != nil {
		return "", err
	}
	defer x.Close()
	var out string
	n := 0
	switch {
	case strings.TrimSpace(q.Item) != "":
		out, n, err = x.Item(q.Item)
	case strings.TrimSpace(q.Query) != "":
		out, n, err = x.Search(q.Query, 8)
	case strings.TrimSpace(q.Heading) != "":
		out, n, err = x.Section(textutil.FirstNonEmpty(q.Doc, "spec.md"), q.Heading, q.MaxChars)
	default:
		out, err = x.Outline(q.Doc)
		n = trace.Tokens(out)
	}
	if err != nil {
		return "", err
	}
	h.countSpecRead(ctx, n, x.Total())
	return out, nil
}

// countSpecRead adds to what the running Spec workflow step has read.
func (h *Hub) countSpecRead(ctx context.Context, n, total int) {
	a := h.runOf(ctx)
	if a == nil || a.Session.Step == PlaygroundStep {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.specIdx.cur == nil {
		h.specIdx.cur = map[string]*SpecRead{}
	}
	c := h.specIdx.cur[a.Session.ID]
	if c == nil {
		c = &SpecRead{Run: a.Session.ID, Step: a.Session.Step}
		h.specIdx.cur[a.Session.ID] = c
	}
	c.Calls++
	c.Read += n
	c.Total = total
}

// specReadDone closes the count of a step run that ended: it is kept for
// the Requirements view and written into the run's history.
func (h *Hub) specReadDone(stepID, runID string) {
	h.mu.Lock()
	cp := h.specIdx.cur[runID]
	delete(h.specIdx.cur, runID)
	if cp == nil || cp.Calls == 0 {
		h.mu.Unlock()
		return
	}
	c := *cp
	c.At = time.Now()
	h.specIdx.reads = append([]SpecRead{c}, h.specIdx.reads...)
	if len(h.specIdx.reads) > 10 {
		h.specIdx.reads = h.specIdx.reads[:10]
	}
	h.mu.Unlock()
	summary := fmt.Sprintf("Read %s of the feature's documents through the index, in %d call%s (they hold %s tokens in all)",
		tokensK(c.Read), c.Calls, map[bool]string{true: "", false: "s"}[c.Calls == 1], tokensK(c.Total))
	_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "spec.read", RunID: runID, Step: stepID, Summary: summary,
		Data: map[string]any{"read": c.Read, "total": c.Total, "calls": c.Calls}}))
}

func tokensK(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk tokens", float64(n)/1000)
	}
	return fmt.Sprintf("%d tokens", n)
}

// SpecRequirements reads a feature ("" = the current one) through its
// index: its requirements with their EARS check, brought into its
// trace.json, and its documents.
func (h *Hub) SpecRequirements(feature string) (SpecReport, error) {
	x, dir, f, err := h.openSpecIndex(feature)
	if err != nil {
		return SpecReport{Features: trace.Features(h.specDir())}, err
	}
	defer x.Close()
	r := SpecReport{Features: trace.Features(dir), Feature: f, Items: []trace.Item{}, Total: x.Total(), Template: speckit.EARSInstalled(dir)}
	ds, err := x.Docs()
	if err != nil {
		return r, err
	}
	for _, d := range ds {
		r.Docs = append(r.Docs, SpecDoc{Name: d.Name, Path: d.Path, Tokens: d.Tokens, Sections: d.Sections})
	}
	now, system, err := x.Items()
	if err != nil {
		return r, err
	}
	r.System = system
	t, err := trace.Load(dir, f)
	if err != nil {
		return r, err
	}
	if h.mergeTrace(dir, f, &t, now, time.Now().UTC().Truncate(time.Second)) {
		if err := trace.Save(dir, f, t); err != nil {
			return r, err
		}
	}
	checks := map[string]*trace.EARS{}
	for _, it := range now {
		checks[it.ID] = it.EARS
	}
	hasDoc := map[string]bool{}
	for _, d := range ds {
		hasDoc[d.Name] = true
	}
	r.Matrix = trace.Trace(t.Items, hasDoc["plan.md"], hasDoc["tasks.md"])
	r.Compat = speckit.Compat(dir)
	for _, g := range r.Matrix.Gaps {
		if g.Code == "no-design-elements" || g.Code == "task-untraced" {
			r.NeedsPrep = true
		}
	}
	for _, it := range t.Items {
		if it.Removed.IsZero() {
			it.EARS = checks[it.ID]
		}
		r.Items = append(r.Items, it)
	}
	h.mu.RLock()
	r.Reads = append(r.Reads, h.specIdx.reads...)
	h.mu.RUnlock()
	return r, nil
}

// FixRequirementCase puts the EARS keywords of requirements ids (all,
// when none) in capitals in the feature's spec.md, nothing else.
func (h *Hub) FixRequirementCase(feature string, ids []string) (SpecReport, error) {
	dir, f, err := h.specFeature(feature)
	if err != nil {
		return SpecReport{}, err
	}
	if _, err := trace.FixCase(dir, f, ids); err != nil {
		return SpecReport{}, err
	}
	return h.SpecRequirements(f.Name)
}

// ExportPreset writes Workflow Studio's spec, plan and tasks templates as a Spec
// Kit preset (.codegen/exports/flowwright-trace/), for teams that use Spec
// Kit without Workflow Studio, and gives its folder (relative to the workspace).
func (h *Hub) ExportPreset() (string, error) {
	root := h.Root()
	if root == "" {
		return "", errors.New("no workspace is open")
	}
	dir, err := speckit.WritePreset(h.specDir(), apphome.ProjectDir(root, "exports"))
	if err != nil {
		return "", err
	}
	rel, _ := filepath.Rel(root, dir)
	return filepath.ToSlash(rel), nil
}

// PrepareTracking makes a feature planned before traceability traceable:
// one AI run (in Ask AI) numbers the design elements already in its plan
// (### DES-### with Satisfies) and tags its tasks with the requirements and
// design elements they build ([FR-…] [DES-…]), changing nothing else. It
// gives the run's id.
func (h *Hub) PrepareTracking(feature string) (string, error) {
	dir, f, err := h.specFeature(feature)
	if err != nil {
		return "", err
	}
	_, _ = speckit.EnsureTemplates(dir)
	at := f.Dir
	if p := h.specRel(); p != "" {
		at = p + "/" + f.Dir
	}
	var steps []string
	if trace.HasDoc(dir, f, "plan.md") {
		steps = append(steps, "In `"+at+"/plan.md`, add a `## Design Elements` section (before `## Complexity Tracking`, or at the end): one `### DES-001: Name` heading per component, contract, data entity or decision the plan ALREADY describes, each with `- **Kind**:` (component, contract, entity or decision), `- **Satisfies**:` (the FR-### of spec.md it serves), `- **Where**:` (its file, module or contract) and `- **Rationale**:` (from the plan). Number them in order. Do not change the design or the rest of the plan.")
	}
	if trace.HasDoc(dir, f, "tasks.md") {
		steps = append(steps, "In `"+at+"/tasks.md`, tag every task with the requirements it builds or tests and the design elements it builds, right after its other tags: `- [ ] T012 [P] [US1] [FR-002] [DES-003] …`. Keep every task's id, order, tick, tags and text as they are. Setup, foundational and polish tasks may name no requirement.")
	}
	if len(steps) == 0 {
		return "", fmt.Errorf("%s has no plan.md or tasks.md to prepare", f.Name)
	}
	prompt := "Prepare the Spec Kit feature `" + at + "` for Workflow Studio's traceability, without changing what it says.\n\n" +
		strings.Join(steps, "\n\n") + "\n\nRead the feature's documents through the `spec_index` tool (feature " + f.Name + "): its outline, then the sections you need. Change nothing but the lines above, and say what you added."
	return h.RunPrompt(prompt, PromptOptions{Title: "Prepare " + f.Name + " for tracking"})
}

// ExportTrace writes a feature's traceability matrix next to its spec, as
// Markdown ("md"), CSV ("csv") or ReqIF ("reqif"), and gives the file's path (relative to
// the workspace).
func (h *Hub) ExportTrace(feature, format string) (string, error) {
	r, err := h.SpecRequirements(feature)
	if err != nil {
		return "", err
	}
	text, ext := r.Matrix.Markdown(r.Feature.Name), "md"
	switch format {
	case "csv":
		text, ext = r.Matrix.CSV(), "csv"
	case "reqif": // requirements tools (DOORS, Polarion, Jama…) import it
		text, ext = trace.ReqIF(r.Feature.Name, r.Items, r.Matrix, time.Now()), "reqif"
	}
	rel := r.Feature.Dir + "/traceability." + ext
	if p := h.specRel(); p != "" {
		rel = p + "/" + rel
	}
	if err := os.WriteFile(filepath.Join(h.Root(), filepath.FromSlash(rel)), []byte(text), 0o644); err != nil {
		return "", err
	}
	return rel, nil
}

// coverageGaps is the traceability check's gaps for the Analyze step's
// prompt ("" when none, or no feature yet).
func coverageGaps(dir string) string {
	f, err := trace.Pick(dir, "")
	if err != nil {
		return ""
	}
	var items []trace.Item
	has := map[string]bool{}
	for _, d := range trace.Docs(dir, f) {
		has[d.Name] = true
		switch d.Name {
		case "spec.md":
			items = append(items, trace.Requirements(d)...)
		case "tasks.md":
			items = append(items, trace.Tasks(d)...)
		}
		items = append(items, trace.Designs(d)...)
	}
	m := trace.Trace(items, has["plan.md"], has["tasks.md"])
	var lines []string
	for _, g := range m.Gaps {
		lines = append(lines, "- "+g.Level+": "+g.Message)
	}
	if len(lines) > 60 {
		lines = append(lines[:60], fmt.Sprintf("- … and %d more", len(lines)-60))
	}
	return strings.Join(lines, "\n")
}

// earsFindings is the EARS check's findings for the Clarify step's prompt:
// one line per requirement that has any ("" when none, or no feature yet).
func earsFindings(dir string) string {
	f, err := trace.Pick(dir, "")
	if err != nil {
		return ""
	}
	var lines []string
	for _, d := range trace.Docs(dir, f) {
		if d.Name != "spec.md" {
			continue
		}
		for _, it := range trace.Requirements(d) {
			if it.EARS == nil || len(it.EARS.Findings) == 0 {
				continue
			}
			var ms []string
			for _, x := range it.EARS.Findings {
				ms = append(ms, x.Message)
			}
			lines = append(lines, "- "+it.ID+": "+strings.Join(ms, " "))
		}
	}
	if len(lines) > 40 {
		lines = append(lines[:40], fmt.Sprintf("- … and %d more", len(lines)-40))
	}
	return strings.Join(lines, "\n")
}
