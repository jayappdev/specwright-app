package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// A piece of work's record, from its folder (tracks.go): the impact map
// the plan wrote (impact.json), its documents in reading order, the
// verdict, and the change report: all of it as one document to share
// (Markdown, Word, PDF or a web page) for a review, an audit or a change
// board.

// Impact is what the plan says the work touches (impact.json).
type Impact struct {
	Requirements []ImpactReq  `json:"requirements"`
	Files        []ImpactFile `json:"files"`
}

// ImpactReq is a requirement the work adds, changes, removes or keeps.
type ImpactReq struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"` // ADD | CHANGE | REMOVE | KEEP
	Text  string   `json:"text"`
	Files []string `json:"files"`
	Tests []string `json:"tests"`
}

// ImpactFile is a file the work changes.
type ImpactFile struct {
	Path string `json:"path"`
	Why  string `json:"why"`
	Risk string `json:"risk"` // low | medium | high
}

// WorkDoc is one of the work's documents.
type WorkDoc struct {
	Name     string `json:"name"`  // its file name
	Title    string `json:"title"` // what it is
	Path     string `json:"path"`  // from the workspace
	Markdown string `json:"markdown"`
}

// TrackWork is a piece of work's record.
type TrackWork struct {
	Track    string    `json:"track"`
	Name     string    `json:"name"`   // its title, from the folder's slug
	Folder   string    `json:"folder"` // from the workspace ("" when there is none yet)
	All      []string  `json:"all"`    // every folder of this kind, newest first
	Closed   bool      `json:"closed"`
	Verdict  string    `json:"verdict,omitempty"` // FIXED, VERIFIED, MATCH… ("" until checked)
	Passed   bool      `json:"passed"`
	Docs     []WorkDoc `json:"docs"`
	Impact   *Impact   `json:"impact,omitempty"`
	Untested int       `json:"untested"`         // KEEP requirements without a test
	Slices   []Slice   `json:"slices,omitempty"` // a sliced track's slices (slices.md)
	Baseline Baseline  `json:"baseline"`
}

// Baseline is the state of the project's baseline.
type Baseline struct {
	Path         string `json:"path"`
	Exists       bool   `json:"exists"`
	Commit       string `json:"commit,omitempty"`
	Current      bool   `json:"current"` // written at the current commit
	Requirements int    `json:"requirements"`
	KB           string `json:"kb,omitempty"` // its knowledge base (baselinekb.go)
}

// workDocs: a folder's documents, in reading order, with what each is.
var workDocs = []struct{ name, title string }{
	{"report.md", "Bug report"},
	{"change.md", "The change"},
	{"repro.md", "Reproduction"},
	{"cause.md", "Root cause"},
	{"characterize.md", "Pinned behaviour"},
	{"inventory.md", "Inventory"},
	{"mapping.md", "Mapping"},
	{"plan.md", "Plan"},
	{"tasks.md", "Tasks"},
	{"slices.md", "Slices"},
	{"cutover.md", "Cutover"},
	{"fix.md", "Fix"},
	{"implement.md", "Implementation"},
	{"slices-log.md", "Slice log"},
	{"verify-S*.md", "Slice check"},
	{"compare-S*.md", "Comparison"},
	{"verify.md", "Verdict"},
}

var (
	verdictRE = regexp.MustCompile(`(?m)^[\s>*_#-]*(NOT FIXED|FIXED|NOT VERIFIED|VERIFIED|MISMATCH|MATCH)[\s*_.]*$`)
	exReqRE   = regexp.MustCompile(`\bEX-\d+`)
	sliceNRE  = regexp.MustCompile(`S(\d+)`)
)

// TrackWorkOf is the record of folder (its name) of the open track's
// kind; "" is the work under way, else the newest.
func (h *Hub) TrackWorkOf(folder string) (TrackWork, error) {
	root, err := h.need()
	if err != nil {
		return TrackWork{}, err
	}
	h.mu.RLock()
	track := workflow.TrackOf(h.wf.ID)
	project := h.profile.SpecProject
	h.mu.RUnlock()
	t := workflow.TrackByID(track)
	if t == nil {
		return TrackWork{}, errors.New("the Spec workflow has no work folders: pick a kind of work for an existing project")
	}
	dir := filepath.Join(root, filepath.FromSlash(project))
	w := TrackWork{Track: track, Baseline: h.baselineOf(root, project)}
	all := workFolders(dir, t.Folder)
	for i := len(all) - 1; i >= 0; i-- {
		w.All = append(w.All, all[i])
	}
	if folder == "" {
		folder = currentWork(dir, t.Folder)
		if folder == "" && len(w.All) > 0 {
			folder = w.All[0]
		}
	}
	if folder == "" {
		return w, nil
	}
	if !workFolderRE.MatchString(folder) || !dirExists(filepath.Join(dir, t.Folder, folder)) {
		return w, fmt.Errorf("no folder %s/%s", t.Folder, folder)
	}
	abs := filepath.Join(dir, t.Folder, folder)
	w.Folder = filepath.ToSlash(filepath.Join(project, t.Folder, folder))
	w.Name = workTitle(folder)
	w.Closed = fileExists(filepath.Join(abs, doneMark)) || (t.Folder == "bugs" && fileExists(filepath.Join(abs, "verify.md")))
	for _, d := range workDocs {
		names := []string{d.name}
		if strings.Contains(d.name, "*") {
			names, _ = filepath.Glob(filepath.Join(abs, d.name))
			sort.Slice(names, func(i, j int) bool { return sliceNum(names[i]) < sliceNum(names[j]) })
			for i := range names {
				names[i] = filepath.Base(names[i])
			}
		}
		for _, n := range names {
			b, err := os.ReadFile(filepath.Join(abs, n))
			if err != nil {
				continue
			}
			title := d.title
			if m := sliceNRE.FindString(strings.TrimSuffix(n, ".md")); strings.Contains(d.name, "*") && m != "" {
				title += " " + m
			}
			w.Docs = append(w.Docs, WorkDoc{Name: n, Title: title, Path: w.Folder + "/" + n, Markdown: string(b)})
		}
	}
	w.Slices = readSlices(abs)
	if b, err := os.ReadFile(filepath.Join(abs, "verify.md")); err == nil {
		if m := verdictRE.FindAllStringSubmatch(string(b), -1); len(m) > 0 {
			w.Verdict = m[len(m)-1][1]
			w.Passed = !strings.HasPrefix(w.Verdict, "NOT") && w.Verdict != "MISMATCH"
		}
	}
	if b, err := os.ReadFile(filepath.Join(abs, "impact.json")); err == nil {
		var im Impact
		if json.Unmarshal(b, &im) == nil {
			for i := range im.Requirements {
				r := &im.Requirements[i]
				r.Kind = strings.ToUpper(strings.TrimSpace(r.Kind))
				if r.Kind == "KEEP" && len(r.Tests) == 0 {
					w.Untested++
				}
			}
			w.Impact = &im
		}
	}
	return w, nil
}

func sliceNum(p string) int {
	var n int
	if m := sliceNRE.FindStringSubmatch(filepath.Base(p)); m != nil {
		_, _ = fmt.Sscan(m[1], &n)
	}
	return n
}

// workTitle: "004-store-credit" → "Store credit (004)".
func workTitle(folder string) string {
	num, slug, _ := strings.Cut(folder, "-")
	s := strings.ReplaceAll(slug, "-", " ")
	if s != "" {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	return s + " (" + num + ")"
}

func (h *Hub) baselineOf(root, project string) Baseline {
	dir := filepath.Join(root, filepath.FromSlash(project))
	b := Baseline{Path: filepath.ToSlash(filepath.Join(project, baselineDir))}
	req, err := os.ReadFile(filepath.Join(dir, baselineDir, "requirements.md"))
	if err != nil {
		return b
	}
	b.Exists = true
	seen := map[string]bool{}
	for _, id := range exReqRE.FindAllString(string(req), -1) {
		seen[id] = true
	}
	b.Requirements = len(seen)
	if c, err := os.ReadFile(filepath.Join(dir, baselineDir, "commit.txt")); err == nil {
		b.Commit = short(strings.TrimSpace(string(c)))
		head := headCommit(dir)
		b.Current = head != "" && b.Commit != "" && strings.HasPrefix(head, b.Commit)
	}
	b.KB = h.baselineKB(root, project)
	return b
}

// ChangeReportMarkdown is the work's record as one Markdown document.
func ChangeReportMarkdown(w TrackWork, project string) string {
	var b strings.Builder
	t := workflow.TrackByID(w.Track)
	kind := "Work"
	if t != nil {
		kind = t.Name
	}
	fmt.Fprintf(&b, "# %s: %s\n\n", kind, w.Name)
	verdict := w.Verdict
	if verdict == "" {
		verdict = "Not checked yet"
	}
	b.WriteString("| | |\n|---|---|\n")
	if project != "" {
		fmt.Fprintf(&b, "| Project | %s |\n", project)
	}
	fmt.Fprintf(&b, "| Folder | `%s` |\n| Verdict | **%s** |\n", w.Folder, verdict)
	if w.Baseline.Exists {
		fmt.Fprintf(&b, "| Baseline | %d requirements, commit %s |\n", w.Baseline.Requirements, textutil.FirstNonEmpty(w.Baseline.Commit, "unknown"))
	}
	fmt.Fprintf(&b, "| Prepared | %s, by Workflow Studio |\n\n", time.Now().Format("2 January 2006"))
	if w.Impact != nil && len(w.Impact.Requirements)+len(w.Impact.Files) > 0 {
		b.WriteString("## Impact\n\n")
		count := map[string]int{}
		for _, r := range w.Impact.Requirements {
			count[r.Kind]++
		}
		fmt.Fprintf(&b, "%d added, %d changed, %d removed, %d kept; %d files.", count["ADD"], count["CHANGE"], count["REMOVE"], count["KEEP"], len(w.Impact.Files))
		if w.Untested > 0 {
			fmt.Fprintf(&b, " **%d kept %s no test.**", w.Untested, countWord(w.Untested, "requirement has", "requirements have"))
		}
		b.WriteString("\n\n| Requirement | Kind | Files | Tests |\n|---|---|---|---|\n")
		for _, r := range w.Impact.Requirements {
			tests := strings.Join(r.Tests, ", ")
			if tests == "" {
				tests = "**none**"
			}
			fmt.Fprintf(&b, "| %s: %s | %s | %s | %s |\n", r.ID, cell(r.Text), r.Kind, cell(strings.Join(r.Files, ", ")), cell(tests))
		}
		if len(w.Impact.Files) > 0 {
			b.WriteString("\n| File | Why | Risk |\n|---|---|---|\n")
			for _, f := range w.Impact.Files {
				fmt.Fprintf(&b, "| `%s` | %s | %s |\n", f.Path, cell(f.Why), textutil.FirstNonEmpty(f.Risk, "-"))
			}
		}
		b.WriteString("\n")
	}
	for _, d := range w.Docs {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", d.Title, demote(d.Markdown))
	}
	return b.String()
}

func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(strings.TrimSpace(s))
}

// demote puts a document under a section (##): its title goes (the
// section names it) and its top headings become ###, the rest following,
// so no level is skipped in Word or PDF.
func demote(md string) string {
	lines := strings.Split(strings.TrimSpace(md), "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[0], "# ") {
		lines = lines[1:]
	}
	level := func(l string) int {
		n := len(l) - len(strings.TrimLeft(l, "#"))
		if n == 0 || n > 6 || !strings.HasPrefix(l[n:], " ") {
			return 0
		}
		return n
	}
	top, fence := 7, false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
		}
		if n := level(l); !fence && n > 0 {
			top = min(top, n)
		}
	}
	if top == 7 {
		return strings.TrimSpace(strings.Join(lines, "\n"))
	}
	shift, fence := 3-top, false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
		}
		if n := level(l); !fence && n > 0 {
			lines[i] = strings.Repeat("#", min(6, n+shift)) + l[n:]
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ExportChangeReport writes the work's change report into its folder: change-report.md,
// and change-report.<to> (docx, pdf or html). It returns the file's path.
func (h *Hub) ExportChangeReport(folder, to string) (string, error) {
	w, err := h.TrackWorkOf(folder)
	if err != nil {
		return "", err
	}
	if w.Folder == "" {
		return "", errors.New("there is no work to put in a change report yet")
	}
	root, _ := h.need()
	h.mu.RLock()
	project := h.profile.SpecProject
	h.mu.RUnlock()
	md := ChangeReportMarkdown(w, project)
	dir := filepath.Join(root, filepath.FromSlash(w.Folder))
	if err := os.WriteFile(filepath.Join(dir, "change-report.md"), []byte(md), 0o644); err != nil {
		return "", err
	}
	if to == "" || to == "md" {
		return w.Folder + "/change-report.md", nil
	}
	data, err := builtin.RenderDoc(md, w.Name, to)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "change-report."+to), data, 0o644); err != nil {
		return "", err
	}
	return w.Folder + "/change-report." + to, nil
}

func countWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
