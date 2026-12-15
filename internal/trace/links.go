package trace

// Traceability (design §3.1, §3.3, M2): design elements (DES-###, in
// plan.md or any design document) and tasks (T###, in tasks.md) read as
// items with their links to requirements; the coverage they give each
// requirement; and the gaps.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	// "### DES-007: PriceSource port" (also "DES-007 — …")
	desRE = regexp.MustCompile(`^(DES-\d{2,})\s*[:—–-]?\s*(.*)$`)
	// "- **Satisfies**: FR-001, FR-004"
	satisfiesRE = regexp.MustCompile(`(?im)^\s*[-*]?\s*\*\*Satisfies\*\*:?\s*(.+)$`)
	// "- [ ] T012 [P] [US1] [FR-002] [DES-003] Create … in src/…"
	taskRE = regexp.MustCompile(`^\s*[-*]\s+\[( |x|X)\]\s+(T\d{3,})\b\s*(.*?)\s*$`)
	tagRE  = regexp.MustCompile(`^\[([^\]]+)\]\s*`)
	reqRef = regexp.MustCompile(`\b(?:FR|SC)-\d{2,}\b`)
	desRef = regexp.MustCompile(`\bDES-\d{2,}\b`)
	testRE = regexp.MustCompile(`(?i)\btests?\b|\btesting\b|(?:^|[/\\])tests?[/\\]|_test\.|\.test\.|\.spec\.|Tests?\.(?:java|kt|cs|swift)\b`)
)

// sharedPhase: setup, foundational and polish tasks may serve no single
// requirement.
var sharedPhase = regexp.MustCompile(`(?i)\b(setup|foundation(al)?|polish|cross[- ]cutting|infrastructure)\b`)

// Designs reads the design elements of a document: each section headed
// DES-###, with the requirements its Satisfies line (or text) names.
func Designs(d Doc) []Item {
	var out []Item
	for i, s := range d.Sections {
		m := desRE.FindStringSubmatch(s.Heading())
		if m == nil {
			continue
		}
		body := WithSubsections(d.Sections, i)
		var links []string
		if sm := satisfiesRE.FindStringSubmatch(body); sm != nil {
			links = unique(reqRef.FindAllString(sm[1], -1))
		} else {
			links = unique(reqRef.FindAllString(body, -1))
		}
		text := strings.TrimSpace(strings.TrimPrefix(body, strings.SplitN(body, "\n", 2)[0]))
		out = append(out, Item{ID: m[1], Kind: "design", Title: strings.TrimSpace(m[2]), Text: firstLine(text), Hash: hashOf(body),
			Section: s.Title(), Line: s.Line, Doc: d.Name, Links: links})
	}
	return out
}

// clarRE: Spec Kit's clarification lines, "- Q: <question> → A: <answer>".
var clarRE = regexp.MustCompile(`^\s*[-*]\s+Q:\s*(.+?)\s*(?:→|->)\s*A:\s*(.+?)\s*$`)

// Clarifications reads the spec's clarifications (Spec Kit's Clarify writes
// them under "## Clarifications", one "- Q: … → A: …" line each, and only
// appends): numbered CLR-001… in order, each linked to the requirements
// its question or answer names.
func Clarifications(spec Doc) []Item {
	var out []Item
	in := false
	lines := strings.Split(strings.ReplaceAll(spec.Text, "\r\n", "\n"), "\n")
	for i, ln := range lines {
		if m := headingRE.FindStringSubmatch(ln); m != nil {
			if len(m[1]) <= 2 {
				in = strings.EqualFold(strings.TrimSpace(m[2]), "Clarifications")
			}
			continue
		}
		m := clarRE.FindStringSubmatch(ln)
		if !in || m == nil {
			continue
		}
		text := "Q: " + m[1] + " → A: " + m[2]
		it := Item{ID: fmt.Sprintf("CLR-%03d", len(out)+1), Kind: "clarification", Text: text, Hash: hashOf(text), Line: i + 1,
			Links: unique(reqRef.FindAllString(text, -1))}
		for _, s := range spec.Sections {
			if s.Line <= i+1 {
				it.Section = s.Title()
			}
		}
		out = append(out, it)
	}
	return out
}

// Tasks reads tasks.md: each "- [ ] T012 [P] [US1] [FR-002] [DES-003] …"
// line, its tags and the requirements and design elements it names.
func Tasks(d Doc) []Item {
	var out []Item
	seen := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(d.Text, "\r\n", "\n"), "\n")
	for i, ln := range lines {
		m := taskRE.FindStringSubmatch(ln)
		if m == nil || seen[m[2]] {
			continue
		}
		seen[m[2]] = true
		rest := m[3]
		var tags []string
		for {
			t := tagRE.FindStringSubmatch(rest)
			if t == nil {
				break
			}
			tags = append(tags, t[1])
			rest = rest[len(t[0]):]
		}
		all := strings.Join(tags, " ") + " " + rest
		links := unique(append(reqRef.FindAllString(all, -1), desRef.FindAllString(all, -1)...))
		it := Item{ID: m[2], Kind: "task", Text: strings.TrimSpace(rest), Hash: hashOf(rest + strings.Join(tags, ",")), Line: i + 1, Doc: d.Name,
			Links: links, Done: m[1] != " ", Test: testRE.MatchString(rest), Parallel: slicesContains(tags, "P")}
		for _, s := range d.Sections {
			if s.Line <= i+1 {
				it.Section = s.Title()
				it.Phase = phaseOf(s)
			}
		}
		out = append(out, it)
	}
	return out
}

// phaseOf is a task section's phase: its "## Phase 3: …" heading (the
// second level), else its own heading.
func phaseOf(s Section) string {
	if len(s.Path) >= 2 {
		return s.Path[1]
	}
	return s.Heading()
}

// ---- coverage ----

// Row is one requirement in the traceability matrix.
type Row struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	Pattern   string   `json:"pattern,omitempty"`
	Design    []string `json:"design"`    // design elements that satisfy it
	Clarified []string `json:"clarified"` // clarifications that name it (CLR-…)
	Tasks     []string `json:"tasks"`     // tasks that build or test it
	TasksDone int      `json:"tasksDone"` // of those, ticked
	Tests     []string `json:"tests"`     // its test tasks
	Code      []string `json:"code"`      // files its tasks changed (as their runs reported)
	Verified  int      `json:"verified"`  // its test tasks reported verified
	// Status: specified | designed | planned | building | built | verified
	// (built, and every test task verified; or Verify passed it); or
	// superseded | obsolete (not counted)
	Status       string `json:"status"`
	SupersededBy string `json:"supersededBy,omitempty"`
}

// Gap is one thing the coverage check found missing.
type Gap struct {
	Code    string `json:"code"` // no-design, no-tasks, no-test, task-untraced, design-untraced, dangling, removed-linked, obsolete-linked, no-design-elements
	ID      string `json:"id,omitempty"`
	Level   string `json:"level"` // error | warning
	Message string `json:"message"`
}

// Matrix is a feature's traceability: a row per requirement, the gaps, and
// the counts.
type Matrix struct {
	Rows         []Row `json:"rows"`
	Gaps         []Gap `json:"gaps"`
	Designs      int   `json:"designs"`
	Tasks        int   `json:"tasks"`
	TasksDone    int   `json:"tasksDone"`
	Untraced     int   `json:"untraced"` // tasks in a user story that name no requirement
	HasPlan      bool  `json:"hasPlan"`  // plan.md exists
	HasTasks     bool  `json:"hasTasks"` // tasks.md exists
	Requirements int   `json:"requirements"`
}

// Trace builds the matrix from a feature's items (removed ones aside).
// hasPlan and hasTasks say which phases have run, so a requirement is not
// reported missing a design before there is a plan.
func Trace(items []Item, hasPlan, hasTasks bool) Matrix {
	m := Matrix{Rows: []Row{}, Gaps: []Gap{}, HasPlan: hasPlan, HasTasks: hasTasks}
	byID := map[string]Item{}
	removed := map[string]bool{}
	for _, it := range items {
		if !it.Removed.IsZero() {
			removed[it.ID] = true
			continue
		}
		byID[it.ID] = it
	}
	gap := func(code, id, level, f string, a ...any) {
		m.Gaps = append(m.Gaps, Gap{Code: code, ID: id, Level: level, Message: fmt.Sprintf(f, a...)})
	}
	design, tasks, tests := map[string][]string{}, map[string][]string{}, map[string][]string{}
	done, verified := map[string]int{}, map[string]int{}
	clar := map[string][]string{}
	code := map[string][]string{}
	ids := sortedIDs(byID)
	for _, id := range ids {
		it := byID[id]
		if it.Status != "" {
			continue // superseded or obsolete: ignored, and links to it flagged
		}
		switch it.Kind {
		case "clarification":
			for _, l := range it.Links {
				clar[l] = append(clar[l], it.ID)
			}
		case "design":
			m.Designs++
			reqs := 0
			for _, l := range it.Links {
				if strings.HasPrefix(l, "FR-") || strings.HasPrefix(l, "SC-") {
					design[l] = append(design[l], it.ID)
					reqs++
				}
			}
			if reqs == 0 {
				gap("design-untraced", it.ID, "warning", "%s %s satisfies no requirement: add a Satisfies line (FR-…).", it.ID, it.Title)
			}
		case "task":
			m.Tasks++
			if it.Done {
				m.TasksDone++
			}
			reqs := 0
			for _, l := range it.Links {
				if !strings.HasPrefix(l, "FR-") && !strings.HasPrefix(l, "SC-") {
					continue
				}
				reqs++
				tasks[l] = append(tasks[l], it.ID)
				if it.Done {
					done[l]++
				}
				if it.Test {
					tests[l] = append(tests[l], it.ID)
					if it.PhaseOf("implement").Verified {
						verified[l]++
					}
				}
				code[l] = unique(append(code[l], it.Code...))
			}
			// a task's design elements count for the requirements they satisfy
			for _, l := range it.Links {
				if d, ok := byID[l]; ok && d.Kind == "design" {
					for _, r := range d.Links {
						if !contains(tasks[r], it.ID) && strings.HasPrefix(r, "FR-") {
							tasks[r] = append(tasks[r], it.ID)
							if it.Done {
								done[r]++
							}
							if it.Test {
								tests[r] = append(tests[r], it.ID)
								if it.PhaseOf("implement").Verified {
									verified[r]++
								}
							}
							code[r] = unique(append(code[r], it.Code...))
							reqs++
						}
					}
				}
			}
			if reqs == 0 && !sharedPhase.MatchString(it.Phase) {
				m.Untraced++
				gap("task-untraced", it.ID, "warning", "%s names no requirement: tag it [FR-…] (only setup, foundational and polish tasks may name none).", it.ID)
			}
		}
		for _, l := range it.Links {
			if to, ok := byID[l]; ok {
				if to.Status != "" {
					gap("obsolete-linked", it.ID, "warning", "%s still points to %s, which is %s%s.", it.ID, l, to.Status, byText(to.SupersededBy))
				}
				continue
			}
			if removed[l] {
				gap("removed-linked", it.ID, "error", "%s still points to %s, which was removed from the spec.", it.ID, l)
			} else if strings.HasPrefix(l, "FR-") || strings.HasPrefix(l, "SC-") || strings.HasPrefix(l, "DES-") {
				gap("dangling", it.ID, "error", "%s points to %s, which does not exist.", it.ID, l)
			}
		}
	}
	if hasPlan && m.Designs == 0 {
		gap("no-design-elements", "", "warning", "plan.md has no design elements (### DES-###): the requirements cannot be traced to their design. Run Plan again with the Workflow Studio template.")
	}
	for _, id := range ids {
		it := byID[id]
		if it.Kind != "requirement" {
			continue
		}
		if it.Status != "" {
			// listed, marked, and not counted: no coverage gaps
			m.Rows = append(m.Rows, Row{ID: id, Text: it.Text, Pattern: it.Pattern, Status: it.Status, SupersededBy: it.SupersededBy,
				Design: []string{}, Tasks: []string{}, Tests: []string{}, Code: []string{}, Clarified: []string{}})
			continue
		}
		m.Requirements++
		r := Row{ID: id, Text: it.Text, Pattern: it.Pattern, Design: nz(design[id]), Tasks: nz(tasks[id]), TasksDone: done[id], Tests: nz(tests[id]),
			Code: nz(code[id]), Verified: verified[id], Clarified: nz(clar[id])}
		switch {
		case it.PhaseOf("verify").State == Done,
			len(r.Tasks) > 0 && r.TasksDone == len(r.Tasks) && len(r.Tests) > 0 && r.Verified == len(r.Tests):
			r.Status = "verified"
		case len(r.Tasks) > 0 && r.TasksDone == len(r.Tasks):
			r.Status = "built"
		case r.TasksDone > 0:
			r.Status = "building"
		case len(r.Tasks) > 0:
			r.Status = "planned"
		case len(r.Design) > 0:
			r.Status = "designed"
		default:
			r.Status = "specified"
		}
		if hasPlan && m.Designs > 0 && len(r.Design) == 0 {
			gap("no-design", id, "error", "%s has no design element that satisfies it.", id)
		}
		if hasTasks && len(r.Tasks) == 0 {
			gap("no-tasks", id, "error", "%s has no task that builds it.", id)
		}
		if hasTasks && len(r.Tests) == 0 {
			gap("no-test", id, "error", "%s has no test task.", id)
		}
		m.Rows = append(m.Rows, r)
	}
	return m
}

func byText(id string) string {
	if id == "" {
		return ""
	}
	return " by " + id
}

func sortedIDs(m map[string]Item) []string {
	out := make([]string, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return idLess(out[i], out[j]) })
	return out
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func unique(s []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if strings.TrimSpace(x) == s {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return ""
}

// ---- export ----

// Markdown is the matrix as a Markdown document.
func (m Matrix) Markdown(feature string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Traceability: %s\n\n", feature)
	fmt.Fprintf(&b, "%d requirements · %d design elements · %d tasks (%d done)\n\n", m.Requirements, m.Designs, m.Tasks, m.TasksDone)
	b.WriteString("| Requirement | Status | Design | Tasks | Tests | Code |\n|---|---|---|---|---|---|\n")
	for _, r := range m.Rows {
		tests := list(r.Tests)
		if len(r.Tests) > 0 {
			tests += fmt.Sprintf(" (%d/%d verified)", r.Verified, len(r.Tests))
		}
		req := "**" + r.ID + "** " + mdCell(r.Text)
		if len(r.Clarified) > 0 {
			req += " (clarified: " + strings.Join(r.Clarified, ", ") + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", req, r.Status, list(r.Design), tasksCell(r), tests, list(r.Code))
	}
	if len(m.Gaps) > 0 {
		b.WriteString("\n## Gaps\n\n")
		for _, g := range m.Gaps {
			fmt.Fprintf(&b, "- %s: %s\n", g.Level, g.Message)
		}
	}
	return b.String()
}

// CSV is the matrix as CSV, one row per requirement.
func (m Matrix) CSV() string {
	var b strings.Builder
	b.WriteString("requirement,text,pattern,status,clarified,design,tasks,tasks_done,tests,tests_verified,code\n")
	for _, r := range m.Rows {
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s,%s,%d,%s,%d,%s\n", r.ID, csvCell(r.Text), r.Pattern, r.Status, strings.Join(r.Clarified, " "), strings.Join(r.Design, " "), strings.Join(r.Tasks, " "), r.TasksDone, strings.Join(r.Tests, " "), r.Verified, csvCell(strings.Join(r.Code, " ")))
	}
	return b.String()
}

func list(s []string) string {
	if len(s) == 0 {
		return "—"
	}
	return strings.Join(s, ", ")
}

func tasksCell(r Row) string {
	if len(r.Tasks) == 0 {
		return "—"
	}
	return fmt.Sprintf("%s (%d/%d done)", strings.Join(r.Tasks, ", "), r.TasksDone, len(r.Tasks))
}

func mdCell(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ") }

func csvCell(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}
