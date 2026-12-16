// Package workflow defines workflows (ordered steps with human approval
// gates, retries and token budgets), the project profile the wizard edits,
// prompt composition, and the runner that executes one step at a time.
package workflow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/textutil"
)

// Options choose which context blocks are sent with a step.
type Options struct {
	Rules    bool `json:"rules"`
	Global   bool `json:"global"`
	Project  bool `json:"project"`
	Diagrams bool `json:"diagrams"`
	Tools    bool `json:"tools"`
}

// RunContext is the rules and tools every step brings into context. A nil
// list keeps the default: every rule, and every approved project and global
// tool (built-in tools are always callable, and listed only when chosen).
// An empty list means none. Skills and libraries are the profile's
// selection (Development wizard and Choose input share it).
type RunContext struct {
	Rules *[]string `json:"rules,omitempty"` // rule ids
	Tools *[]string `json:"tools,omitempty"` // tool names; built-ins as "builtin:<name>"
	// Knowledge and Connectors: the knowledge bases and connectors (ids)
	// the steps are told to use, through the search_knowledge and
	// use_connector built-ins; none when nil
	Knowledge  []string `json:"knowledge,omitempty"`
	Connectors []string `json:"connectors,omitempty"`
}

// BuiltinToolPrefix marks a built-in tool in RunContext.Tools.
const BuiltinToolPrefix = "builtin:"

func chosen(list *[]string, v string) bool {
	if list == nil {
		return true
	}
	for _, x := range *list {
		if x == v {
			return true
		}
	}
	return false
}

// Step is one workflow step, e.g. /speckit.specify.
type Step struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Cmd          string  `json:"cmd"`
	Ask          string  `json:"ask,omitempty"`
	Placeholder  string  `json:"placeholder,omitempty"`
	Template     string  `json:"template,omitempty"` // suggested agent instructions
	Input        string  `json:"input"`
	Instructions string  `json:"instructions"`
	Feedback     string  `json:"feedback,omitempty"`
	Options      Options `json:"options"`
	Gate         bool    `json:"gate"`    // stop for human approval after the step
	Retries      int     `json:"retries"` // automatic retries on agent failure
	// Optional: the workflow is complete without it (the Spec workflow's
	// Document step)
	Optional bool   `json:"optional,omitempty"`
	Status   string `json:"status"` // pending|running|paused|done|failed|cancelled|interrupted
	LastRun  string `json:"lastRun,omitempty"`
	// Rejected: a failed step's run was rejected by a person, not stopped
	// by an error
	Rejected bool `json:"rejected,omitempty"`
	// Queue: how its open items run apart from the phase's own run
	Queue *Queue `json:"queue,omitempty"`
	// Guide is how to run the step in this project (the Spec Kit skill to
	// follow and its scope), set by the app when the prompt is composed.
	Guide string `json:"-"`
	// Files are the files this run changes, when the app knows them (a
	// slice's, project-relative); nil = not known. A rule that names files
	// is given only when one of them matches (rules.go).
	Files []string `json:"-"`
}

// Queue is how a tracked step (Clarify, Plan, Tasks, Implement) runs its
// open items when they are run apart from the phase's own run (design
// 2026-12-03 §9a): a redo, or work left open.
type Queue struct {
	// Runs: "together" (one run for every open item; the default),
	// "requirement" (Implement: one run per requirement and its tasks) or
	// "item" (one run per item)
	Runs string `json:"runs,omitempty"`
	// Auto: tasks the run reports verified (build and tests passed) are
	// accepted without review (Implement)
	Auto bool `json:"auto,omitempty"`
	// ItemUSD and ItemTokens cap what a run of open items may spend per
	// item (a run of three gets three times); 0 = the step's budget only
	ItemUSD    float64 `json:"itemUsd,omitempty"`
	ItemTokens int     `json:"itemTokens,omitempty"`
	// Parallel: how many runs of open [P] tasks may go at once (1-4; 0 or
	// 1: one at a time). Items not marked [P] always run alone.
	Parallel int `json:"parallel,omitempty"`
}

// MaxParallel caps Queue.Parallel.
const MaxParallel = 4

// ItemBudget is the budget of a run of n open items: the cap per item
// times n, never above the step's own budget (zero: no limit).
func ItemBudget(step Budget, q Queue, n int) Budget {
	b := step
	lower := func(have, want float64) float64 {
		if want <= 0 {
			return have
		}
		if have <= 0 || want < have {
			return want
		}
		return have
	}
	b.MaxUSD = lower(step.MaxUSD, q.ItemUSD*float64(n))
	b.MaxTokens = int(lower(float64(step.MaxTokens), float64(q.ItemTokens*n)))
	return b
}

// QueueRuns are the ways to split a queue into runs.
var QueueRuns = []string{"together", "requirement", "item"}

// Budget caps what one step run may consume. Zero means no limit.
type Budget struct {
	MaxTokens          int     `json:"maxTokens"`
	MaxUSD             float64 `json:"maxUsd"`
	MaxPremiumRequests int     `json:"maxPremiumRequests"`
}

// Workflow is saved as <workspace>/.codegen/workflows/<id>.json.
type Workflow struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Model   string `json:"model,omitempty"`
	Budget  Budget `json:"budget"`
	// Since: when it was last started over (Reset); what it spent counts
	// from then (core.WorkflowSpend)
	Since time.Time `json:"since,omitzero"`
	// Context narrows what the steps bring in (chosen on Choose input).
	Context RunContext `json:"context"`
	Steps   []Step     `json:"steps"`
	// Autopilot: read-only steps run without a gate, and the next step
	// starts on its own once one is approved (core/autopilot.go)
	Autopilot bool `json:"autopilot,omitempty"`
	// SliceLoop: Run all slices is on: Next slice and Verify slice run
	// without a gate, one after the other, slice after slice, until every
	// slice passed its check (core/sliceloop.go)
	SliceLoop bool `json:"sliceLoop,omitempty"`
	// SliceCommands: while Run all slices is on, its steps may run the
	// build check's own commands and read-only git commands without
	// asking; anything else still asks. Off unless the person turns it on
	// (core/slicecommands.go)
	SliceCommands bool `json:"sliceCommands,omitempty"`
	// AutoModels: the app picks each step's model (models.go): the
	// agent's everyday model for most steps, its most capable one for
	// requirements, design and the other steps the rest build on. Model
	// is then unused. Persona reviews run on the everyday model.
	AutoModels bool `json:"autoModels,omitempty"`
}

// Current is the first step not yet approved (or the last step).
func (w *Workflow) Current() int {
	for i, s := range w.Steps {
		if s.Status != "done" {
			return i
		}
	}
	return len(w.Steps) - 1
}

// Index finds a step by id.
func (w *Workflow) Index(id string) int {
	for i, s := range w.Steps {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// CanRun reports why step i may not run yet ("" if it may).
func (w *Workflow) CanRun(i int) string {
	if i < 0 || i >= len(w.Steps) {
		return "no such step"
	}
	if i > 0 && w.Steps[i-1].Status != "done" {
		return w.Steps[i-1].Title + " is not approved yet"
	}
	if strings.TrimSpace(w.Steps[i].Input) == "" {
		return "inputs are missing"
	}
	switch w.Steps[i].Status {
	case "running", "paused":
		return "the step is already " + w.Steps[i].Status
	}
	return ""
}

// DefaultName is what the default workflow is called in the UI. It is
// built on GitHub Spec Kit's /speckit.* commands, but users see a plain
// name; workflows saved under the old name are renamed on load.
const DefaultName = "Spec workflow"

// SpecKit returns the default spec-driven workflow (GitHub Spec Kit commands).
func SpecKit() *Workflow {
	o := Options{Rules: true, Global: true, Project: true, Diagrams: true}
	mk := func(id, title, ask, ph, tpl string) Step {
		return Step{ID: id, Title: title, Cmd: "/speckit." + id, Ask: ask, Placeholder: ph, Template: tpl, Options: o, Gate: true, Retries: 1, Status: "pending"}
	}
	return &Workflow{Version: 1, ID: "speckit", Name: DefaultName,
		Budget: Budget{MaxTokens: 2_000_000, MaxUSD: 10, MaxPremiumRequests: 30},
		Steps: []Step{
			mk("constitution", "Constitution", "Project principles (code quality, testing, security, performance)", "e.g. Every public service has unit tests; no secrets in code; follow ACME Java style.", "Keep principles short and testable. Reuse corporate rules instead of restating them."),
			mk("specify", "Specify", "What to build and why (no tech stack yet)", "e.g. An order service that accepts orders, validates stock and emits OrderPlaced events.", "Describe what and why only. Mark anything unknown as [NEEDS CLARIFICATION]."),
			mk("clarify", "Clarify", "Answers to open questions, or areas to probe", "e.g. Partial shipments are allowed; currency is always EUR.", "Ask at most 5 questions, highest impact first. Record answers in the spec."),
			mk("plan", "Plan", "Tech stack and architecture choices", "e.g. Java 21, Spring Boot 3, PostgreSQL, Kafka, hexagonal layout.", "Check the plan against the constitution. Prefer the corporate golden path."),
			mk("tasks", "Tasks", "Constraints for the task breakdown", "e.g. Tests first; keep tasks under half a day; mark parallel tasks.", "Order tasks by dependency, tests first. Mark tasks that can run in parallel with [P]."),
			analyzeStep(mk),
			mk("implement", "Implement", "Scope for this implementation pass", "e.g. Implement phase 1 and 2 tasks only.", "Work task by task, run the build after each one, stop on the first failure."),
			verifyStep(o),
			documentStep(o),
		}}
}

// analyzeStep is Spec Kit's consistency check between tasks and implement.
func analyzeStep(mk func(id, title, ask, ph, tpl string) Step) Step {
	s := mk("analyze", "Analyze", "What to check before implementation", "e.g. Every requirement has tasks; the plan follows the constitution.",
		"Read-only: report gaps, duplicates and conflicts across spec, plan and tasks, constitution conflicts first.")
	s.Input = "Check spec.md, plan.md and tasks.md for gaps, ambiguities and conflicts with the constitution before implementation."
	return s
}

// VerifyCmd is the Verify step's command: Flow Studio's, not Spec Kit's.
const VerifyCmd = "/flowwright.verify"

// verifyStep runs each requirement's acceptance tests after Implement and
// reports every requirement verified or not (design 2026-12-03, M5).
func verifyStep(o Options) Step {
	return Step{ID: "verify", Title: "Verify", Cmd: VerifyCmd, Ask: "What to check, beyond each requirement's tests",
		Placeholder: "e.g. Run the integration tests against the test database too.",
		Template:    "Run each requirement's tests; report it verified only when they ran and passed.",
		Input:       "Run the tests of every requirement and report each one.",
		Options:     o, Gate: true, Retries: 1, Status: "pending"}
}

// DocumentCmd is the Document step's command: Flow Studio's, not Spec Kit's.
const DocumentCmd = "/flowwright.document"

// documentStep writes the feature's docs set after Verify (optional), led
// by the Tech Documentor persona: a home page, the spec, the design, the
// reviews, the test results and the release notes.
func documentStep(o Options) Step {
	return Step{ID: "document", Title: "Document", Cmd: DocumentCmd, Ask: "What to document, beyond the feature's docs set",
		Placeholder: "e.g. Update the operator runbook for the new valuation job too.",
		Template:    "Write the feature's docs set from the approved documents, the reviews and the test results; update the project's docs the feature changes.",
		Input:       "Write the feature's docs set, and update the project's docs the feature changes.",
		Options:     o, Gate: true, Retries: 1, Status: "pending", Optional: true}
}

// addDocument adds the optional Document step to a Spec workflow saved
// before it existed (after Verify).
func addDocument(w *Workflow) {
	if !IsSpecKit(w.ID) || w.Index("document") >= 0 {
		return
	}
	i := w.Index("verify")
	if i < 0 || i != len(w.Steps)-1 {
		return
	}
	w.Steps = append(w.Steps, documentStep(w.Steps[i].Options))
}

// addVerify adds the Verify step to a Spec workflow saved before it existed
// (after Implement; done when Implement is, so finished work is not held).
func addVerify(w *Workflow) {
	if !IsSpecKit(w.ID) || w.Index("verify") >= 0 {
		return
	}
	i := w.Index("implement")
	if i < 0 || i != len(w.Steps)-1 {
		return
	}
	s := verifyStep(w.Steps[i].Options)
	if w.Steps[i].Status == "done" {
		s.Status = "done"
	}
	w.Steps = append(w.Steps, s)
}

// addAnalyze adds the Analyze step to a Spec workflow saved before it
// existed (between Tasks and Implement; already done when Implement is).
func addAnalyze(w *Workflow) {
	if !IsSpecKit(w.ID) || w.Index("analyze") >= 0 {
		return
	}
	i := w.Index("implement")
	if i < 0 || w.Index("tasks") != i-1 {
		return
	}
	var o Options
	if len(w.Steps) > 0 {
		o = w.Steps[0].Options
	}
	s := analyzeStep(func(id, title, ask, ph, tpl string) Step {
		return Step{ID: id, Title: title, Cmd: "/speckit-" + id, Ask: ask, Placeholder: ph, Template: tpl, Options: o, Gate: true, Retries: 1, Status: "pending"}
	})
	if w.Steps[i].Status == "done" {
		s.Status = "done"
	}
	w.Steps = append(w.Steps[:i], append([]Step{s}, w.Steps[i:]...)...)
}

// Path returns where workflow id is saved in root.
func Path(root, id string) string {
	return apphome.ProjectDir(root, "workflows", id+".json")
}

// Each Spec Kit project in a workspace has its own Spec workflow (its
// steps, inputs, approvals and history): "speckit" for a project in the
// workspace itself, "speckit@<folder>" for one in a subfolder.

// ProjectID is the Spec workflow id of a project folder ("" = the workspace).
func ProjectID(project string) string {
	if project == "" {
		return "speckit"
	}
	return "speckit@" + project
}

// IsSpecKit reports whether id is a Spec workflow (of any project).
func IsSpecKit(id string) bool { return id == "speckit" || strings.HasPrefix(id, "speckit@") }

// LoadProject reads project's Spec workflow. A project without one starts
// from like (when given): the same model, budget, chosen context and step
// options, with every step pending and no inputs. legacy lets a project
// take over the workspace's speckit.json, from before projects had their
// own workflow.
func LoadProject(root, project string, like *Workflow, legacy bool) (*Workflow, error) {
	id := ProjectID(project)
	if _, err := os.Stat(Path(root, id)); err == nil {
		return Load(root, id)
	}
	if legacy && project != "" {
		if _, err := os.Stat(Path(root, "speckit")); err == nil {
			w, err := Load(root, "speckit")
			if err != nil {
				return nil, err
			}
			w.ID = id
			return w, nil
		}
	}
	w := SpecKit()
	w.ID = id
	if like != nil {
		w.Model, w.Budget, w.Context = like.Model, like.Budget, like.Context
		for i := range w.Steps {
			if j := like.Index(w.Steps[i].ID); j >= 0 {
				o := like.Steps[j]
				w.Steps[i].Options, w.Steps[i].Gate, w.Steps[i].Retries = o.Options, o.Gate, o.Retries
			}
		}
	}
	return w, nil
}

// Load reads workflow id from root, or returns the Spec Kit default.
func Load(root, id string) (*Workflow, error) {
	b, err := os.ReadFile(Path(root, id))
	if errors.Is(err, os.ErrNotExist) {
		if IsSpecKit(id) {
			w := SpecKit()
			w.ID = id
			return w, nil
		}
		if IsTrack(id) {
			w := NewTrack(TrackOf(id))
			w.ID = id
			return w, nil
		}
		return nil, fmt.Errorf("workflow %q not found", id)
	}
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// LoadFile reads a workflow from any JSON file (used by cmd/headless).
func LoadFile(path string) (*Workflow, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse decodes and validates a workflow.
func Parse(b []byte) (*Workflow, error) {
	var w Workflow
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	if w.ID == "" || len(w.Steps) == 0 {
		return nil, errors.New("workflow needs an id and at least one step")
	}
	if w.Name == "Spec Kit" {
		w.Name = DefaultName
	}
	addAnalyze(&w)
	addVerify(&w)
	addDocument(&w)
	seen := map[string]bool{}
	for i := range w.Steps {
		s := &w.Steps[i]
		if s.ID == "" || seen[s.ID] {
			return nil, fmt.Errorf("step %d: missing or duplicate id", i+1)
		}
		seen[s.ID] = true
		if s.Status == "" {
			s.Status = "pending"
		}
		if s.Title == "" {
			s.Title = s.ID
		}
	}
	return &w, nil
}

// Save writes w into root.
func Save(root string, w *Workflow) error {
	p := Path(root, w.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return fsutil.Replace(tmp, p)
}

// Rule is one functionality rule.
type Rule struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Files limits the rule to files matching these patterns (rules.go):
	// "**/*.java", "db/**", "*.sql". None = every step.
	Files []string `json:"files,omitempty"`
}

// RulesMarkdown renders rules as one document: a "## <id>" section per
// rule with its Markdown body (the format of the wizard's bulk editor).
func RulesMarkdown(rules []Rule) string {
	var b strings.Builder
	b.WriteString("# Functionality rules\n")
	for _, r := range rules {
		t := strings.TrimSpace(r.Text)
		if t == "" {
			t = "_(empty)_"
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s%s\n", r.ID, filesLine(r.Files), t)
	}
	return b.String()
}

// Folder is one compartment of the .codegen layout.
type Folder struct {
	Path string `json:"path"`
	Note string `json:"note"`
}

// Profile is what the development tool wizard edits; saved to
// <workspace>/.codegen/profile.json.
type Profile struct {
	Lang        string            `json:"lang"`
	Build       string            `json:"build"`
	Global      []string          `json:"global"`
	GlobalMode  string            `json:"globalMode"`
	Project     []string          `json:"project"`
	ProjectMode string            `json:"projectMode"`
	Folders     []Folder          `json:"folders"`
	FoldersMode string            `json:"foldersMode"`
	Rules       []Rule            `json:"rules"`
	RulesMode   string            `json:"rulesMode,omitempty"` // incremental | bulk (how the wizard edits rules)
	Diagrams    map[string]string `json:"diagrams"`            // context | sequence → workspace path
	// SpecProject is the folder (in the workspace) the Spec Kit project was
	// created in; "" = the workspace itself (projects set up before folders).
	SpecProject string `json:"specProject,omitempty"`
	// Track is which of the project's workflows is open: "" or "feature"
	// (the Spec workflow), or another track (tracks.go).
	Track string `json:"track,omitempty"`
	// SkillUse says, per selected skill (Library.ID), how steps use it: read
	// before the step starts (the default) or only when the step needs it,
	// and which saved version (project skills; "" = the current one).
	SkillUse map[string]SkillUse `json:"skillUse,omitempty"`
}

// SkillUse is how the Spec workflow uses one selected skill.
type SkillUse struct {
	Mode    string `json:"mode,omitempty"`    // "" (always) | demand
	Version string `json:"version,omitempty"` // a saved version; "" = the current one
}

// Languages and their build tools.
var Languages = map[string][]string{
	"Java": {"Maven", "Gradle"}, "Kotlin": {"Gradle"}, "TypeScript": {"npm", "pnpm"},
	"Python": {"uv", "pip"}, "C#": {"dotnet"}, "Go": {"go"},
}

// LanguageOrder is the display order of Languages.
var LanguageOrder = []string{"Java", "Kotlin", "TypeScript", "Python", "C#", "Go"}

// DetectStack is a project's language and build tool, from the build
// files at its root ("" when none is known): an existing project's
// profile should not say Java and Maven for Go code.
func DetectStack(root string) (lang, build string) {
	has := func(names ...string) bool {
		for _, n := range names {
			if m, _ := filepath.Glob(filepath.Join(root, n)); len(m) > 0 {
				return true
			}
		}
		return false
	}
	switch {
	case has("go.mod"):
		return "Go", "go"
	case has("pom.xml"):
		return "Java", "Maven"
	case has("build.gradle.kts", "build.gradle", "settings.gradle.kts", "settings.gradle"):
		if has("src/main/kotlin") {
			return "Kotlin", "Gradle"
		}
		return "Java", "Gradle"
	case has("*.csproj", "*.sln", "*.fsproj"):
		return "C#", "dotnet"
	case has("pyproject.toml", "requirements.txt", "setup.py", "Pipfile"):
		if has("uv.lock") {
			return "Python", "uv"
		}
		return "Python", "pip"
	case has("package.json"):
		if has("pnpm-lock.yaml") {
			return "TypeScript", "pnpm"
		}
		return "TypeScript", "npm"
	}
	return "", ""
}

// DefaultProfile is the profile of a fresh workspace.
func DefaultProfile() *Profile {
	return &Profile{Lang: "Java", Build: "Maven", GlobalMode: "incremental", ProjectMode: "incremental", FoldersMode: "incremental",
		Global: []string{}, Project: []string{}, Diagrams: map[string]string{},
		Folders: []Folder{
			{apphome.ProjectDirName + "/rules", "Functionality rules (exportable)"},
			{apphome.ProjectDirName + "/skills/global", "Corporate skills, read-only copy"},
			{apphome.ProjectDirName + "/skills/project", "Project skills"},
			{apphome.ProjectDirName + "/scripts", "Deterministic scripts"},
			{apphome.ProjectDirName + "/tools", "Tools and extensions"},
		},
		Rules: []Rule{}}
}

// LoadProfile reads profile.json or returns the default.
func LoadProfile(root string) (*Profile, error) {
	b, err := os.ReadFile(apphome.ProjectDir(root, "profile.json"))
	if errors.Is(err, os.ErrNotExist) { // a new workspace: its language from its build files
		p := DefaultProfile()
		if lang, build := DetectStack(root); lang != "" {
			p.Lang, p.Build = lang, build
		}
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p := DefaultProfile()
	if err := json.Unmarshal(b, p); err != nil {
		return nil, err
	}
	if p.Diagrams == nil {
		p.Diagrams = map[string]string{}
	}
	return p, nil
}

// SaveProfile writes profile.json.
func SaveProfile(root string, p *Profile) error {
	if _, ok := Languages[p.Lang]; !ok {
		return fmt.Errorf("unsupported language %q", p.Lang)
	}
	ok := false
	for _, b := range Languages[p.Lang] {
		ok = ok || b == p.Build
	}
	if !ok {
		p.Build = Languages[p.Lang][0]
	}
	dir := apphome.ProjectDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	return os.WriteFile(filepath.Join(dir, "profile.json"), append(b, '\n'), 0o644)
}

// Library is a skill or script found in a compartment folder.
type Library struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // skill | script
	Note  string `json:"note"`
	Path  string `json:"path"`
	Scope string `json:"scope"` // global | project
	// Dir and Files are set for a skill kept in its own folder: the folder
	// (workspace-relative) and the other files in it, relative to Dir
	// (docs, references, scripts/…), which SKILL.md can link to.
	Dir   string   `json:"dir,omitempty"`
	Files []string `json:"files"`
	// Managed is set for a corporate skill published by an admin (a signed
	// catalog entry copied into the project); nil for a local file.
	Managed *LibraryManaged `json:"managed,omitempty"`
	// Versions are the saved versions of a project skill, newest first
	// (SkillVersionsDir); Version is the one the skill's folder holds now,
	// "" when it changed since (or none was saved).
	Versions []string `json:"versions,omitempty"`
	Version  string   `json:"version,omitempty"`
}

// LibraryManaged describes the catalog entry behind a managed library.
type LibraryManaged struct {
	Version  int       `json:"version"`
	Signer   string    `json:"signer"`
	SignedAt time.Time `json:"signedAt"`
	Status   string    `json:"status"`
	Source   string    `json:"source"` // app | machine
}

// Compartment folders for libraries (workspace-relative, forward slashes).
const (
	GlobalSkillsDir  = apphome.ProjectDirName + "/skills/global"
	ProjectSkillsDir = apphome.ProjectDirName + "/skills/project"
	ScriptsDir       = apphome.ProjectDirName + "/scripts"
	// SkillVersionsDir keeps the saved versions of project skills:
	// <name>/<version>/ (a copy of the skill's folder) and <name>/versions.json.
	SkillVersionsDir = apphome.ProjectDirName + "/skill-versions"
)

// SkillVersionMeta is a project skill's versions.json.
type SkillVersionMeta struct {
	// Current is the saved version the skill's folder was last set to (by
	// saving it, or by Use); Hash is that folder's content hash then, to
	// tell whether it changed since.
	Current  string            `json:"current,omitempty"`
	Hash     string            `json:"hash,omitempty"`
	Versions []SkillVersionRef `json:"versions"` // oldest first
}

// SkillVersionRef is one saved version.
type SkillVersionRef struct {
	Version string    `json:"version"`
	Saved   time.Time `json:"saved"`
	Source  string    `json:"source,omitempty"` // where it came from: a GitHub link, "edited", "saved"
	Note    string    `json:"note,omitempty"`
	Hash    string    `json:"hash"`
}

// ReadSkillMeta reads a project skill's versions.json (empty when none).
func ReadSkillMeta(root, name string) SkillVersionMeta {
	var m SkillVersionMeta
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(SkillVersionsDir), name, "versions.json"))
	if err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// SkillVersionDir is a saved version's folder (workspace-relative).
func SkillVersionDir(name, version string) string {
	return SkillVersionsDir + "/" + name + "/" + version
}

// SkillHash hashes a skill's content: SKILL.md (or the single .md file)
// and the files next to it, so a changed skill is told from a saved one.
func SkillHash(root string, l Library) string {
	h := sha256.New()
	abs := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	b, _ := os.ReadFile(abs(l.Path))
	fmt.Fprintf(h, "SKILL.md\x00%d\x00", len(b))
	h.Write(b)
	if l.Dir != "" {
		for _, f := range SkillFiles(abs(l.Dir)) {
			b, _ := os.ReadFile(abs(l.Dir + "/" + f))
			fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// LibraryDir is where a compartment lives for this profile: the folder in
// the profile's folder structure that starts with def, else def.
func (p *Profile) LibraryDir(def string) string {
	if p != nil {
		for _, f := range p.Folders {
			if strings.HasPrefix(f.Path, def) {
				return strings.TrimSuffix(f.Path, "/")
			}
		}
	}
	return def
}

// Libraries scans the skills and scripts compartments.
func Libraries(root string, p *Profile) []Library {
	var out []Library
	folder := func(_, def string) string { return p.LibraryDir(def) }
	add := func(rel, kind, scope string) {
		ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return
		}
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			path := rel + "/" + e.Name()
			note := ""
			name := e.Name()
			if kind == "skill" {
				if e.IsDir() {
					dir := path
					note = fileSummary(filepath.Join(root, filepath.FromSlash(path), "SKILL.md"))
					path += "/SKILL.md"
					out = append(out, Library{ID: scope + ":" + kind + ":" + name, Name: name, Kind: kind, Note: note, Path: path, Scope: scope, Dir: dir, Files: SkillFiles(filepath.Join(root, filepath.FromSlash(dir)))})
					continue
				} else if strings.HasSuffix(name, ".md") {
					name = strings.TrimSuffix(name, ".md")
					note = fileSummary(filepath.Join(root, filepath.FromSlash(path)))
				} else {
					continue
				}
			} else if e.IsDir() {
				continue
			}
			out = append(out, Library{ID: scope + ":" + kind + ":" + name, Name: name, Kind: kind, Note: note, Path: path, Scope: scope})
		}
	}
	add(folder(apphome.ProjectDirName+"/skills/global", apphome.ProjectDirName+"/skills/global"), "skill", "global")
	add(folder(apphome.ProjectDirName+"/skills/project", apphome.ProjectDirName+"/skills/project"), "skill", "project")
	add(folder(apphome.ProjectDirName+"/scripts", apphome.ProjectDirName+"/scripts"), "script", "project")
	for i, l := range out {
		if l.Kind != "skill" || l.Scope != "project" {
			continue
		}
		m := ReadSkillMeta(root, l.Name)
		for j := len(m.Versions) - 1; j >= 0; j-- {
			out[i].Versions = append(out[i].Versions, m.Versions[j].Version)
		}
		if m.Current != "" && m.Hash == SkillHash(root, l) {
			out[i].Version = m.Current
		}
	}
	return out
}

// MaxSkillFiles caps how many files of one skill are listed.
const MaxSkillFiles = 200

// SkillFiles lists the files in a skill folder other than SKILL.md,
// relative to it with forward slashes, sorted (hidden files, node_modules
// and anything deeper than six folders are skipped).
func SkillFiles(dir string) []string {
	out := []string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || strings.Count(rel, "/") > 6 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || rel == "SKILL.md" {
			return nil
		}
		if len(out) >= MaxSkillFiles {
			return filepath.SkipAll
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out
}

// pinned: the library at a saved version (its copy under SkillVersionsDir);
// the library itself when version is "" or not saved.
func pinned(l Library, version string) Library {
	if version == "" || l.Kind != "skill" || l.Scope != "project" {
		return l
	}
	for _, v := range l.Versions {
		if v == version {
			l.Dir = SkillVersionDir(l.Name, v)
			l.Path = l.Dir + "/SKILL.md"
			l.Name += " (version " + v + ")"
			l.Files = nil // the current folder's; the version's may differ
			return l
		}
	}
	return l
}

// skillLine is how a selected library is listed in a prompt; a skill with
// its own files lists them, so the agent can open what SKILL.md refers to.
func skillLine(l Library) string {
	line := fmt.Sprintf("- %s (%s): `%s`\n", l.Name, l.Kind, l.Path)
	if len(l.Files) == 0 {
		if strings.HasPrefix(l.Dir, SkillVersionsDir+"/") {
			line += fmt.Sprintf("  That version's other files, if any, are in `%s/` (paths in SKILL.md are relative to it).\n", l.Dir)
		}
		return line
	}
	line += fmt.Sprintf("  Its folder `%s/` also has these files (paths in SKILL.md are relative to that folder; run scripts from the project root as `%s/scripts/<file>`):\n", l.Dir, l.Dir)
	for _, f := range l.Files {
		line += "  - `" + f + "`\n"
	}
	return line
}

// fileSummary is the first line of a skill or instruction file that says
// what it is: front matter, headings and the "name:" line are passed over.
func fileSummary(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(strings.TrimLeft(l, "#- "))
		if l != "" && l != "---" && !strings.HasPrefix(l, "name:") {
			return strings.TrimPrefix(l, "description: ")
		}
	}
	return ""
}

// ToolRef is the slice of an extension that prompt composition needs.
type ToolRef struct {
	Name    string
	Desc    string
	Secrets []string
	// Kind: "" a tool, or "knowledge" / "connector" (Name is the id), for
	// RunContext.Knowledge and Connectors; Sets: a connector's per-call
	// parameters
	Kind string
	Sets []string
}

// sourcesBlock lists the chosen knowledge bases and connectors (heading
// is "##" or "###")
func sourcesBlock(w *Workflow, tools []ToolRef, heading string) string {
	var b strings.Builder
	var kbs, cons []ToolRef
	for _, t := range tools {
		switch {
		case t.Kind == "knowledge" && slicesContains(w.Context.Knowledge, t.Name):
			kbs = append(kbs, t)
		case t.Kind == "connector" && slicesContains(w.Context.Connectors, t.Name):
			cons = append(cons, t)
		}
	}
	if len(kbs) > 0 {
		fmt.Fprintf(&b, "\n%s Knowledge bases to search\nSearch them with the built-in search_knowledge tool (MCP server agentbridge), naming the knowledge base by its id.\n", heading)
		for _, t := range kbs {
			fmt.Fprintf(&b, "- %s: %s\n", t.Name, textutil.FirstNonBlank(t.Desc, "no description"))
		}
	}
	if len(cons) > 0 {
		fmt.Fprintf(&b, "\n%s Connectors to use\nCall them with the built-in use_connector tool (MCP server agentbridge), by id; their configuration and credentials are set, give only the values listed.\n", heading)
		for _, t := range cons {
			fmt.Fprintf(&b, "- %s: %s", t.Name, textutil.FirstNonBlank(t.Desc, "no description"))
			if len(t.Sets) > 0 {
				fmt.Fprintf(&b, " (give: %s)", strings.Join(t.Sets, ", "))
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// Compose builds the prompt for step i: the slash command and its input,
// then the instruction and context blocks the step's options select.
func Compose(w *Workflow, i int, p *Profile, libs []Library, tools []ToolRef, feedback string) string {
	s := w.Steps[i]
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", s.Cmd, strings.TrimSpace(s.Input))
	if g := strings.TrimSpace(s.Guide); g != "" {
		fmt.Fprintf(&b, "\n## How to run this step\n%s\n", g)
	}
	if t := strings.TrimSpace(s.Instructions); t != "" {
		fmt.Fprintf(&b, "\n## Instructions\n%s\n", t)
	}
	if s.Options.Rules {
		b.WriteString(rulesBlock(w, p, s.Files))
	}
	sel := func(scope string, ids []string) []Library {
		var out []Library
		for _, l := range libs {
			for _, id := range ids {
				if l.ID == id && (l.Scope == scope || scope == "") {
					out = append(out, l)
				}
			}
		}
		return out
	}
	// skills chosen "on demand": only listed, read when the step needs one
	var demand []Library
	split := func(ls []Library) (always []Library) {
		for _, l := range ls {
			u := p.SkillUse[l.ID]
			l = pinned(l, u.Version)
			if u.Mode == "demand" && l.Kind == "skill" {
				demand = append(demand, l)
			} else {
				always = append(always, l)
			}
		}
		return always
	}
	if s.Options.Global {
		if ls := split(sel("global", p.Global)); len(ls) > 0 {
			b.WriteString("\n## Corporate skills (read before you start)\n")
			for _, l := range ls {
				b.WriteString(skillLine(l))
			}
		}
	}
	if s.Options.Project {
		if ls := split(sel("project", p.Project)); len(ls) > 0 {
			b.WriteString("\n## Project skills and scripts\n")
			for _, l := range ls {
				b.WriteString(skillLine(l))
			}
		}
	}
	if len(demand) > 0 {
		b.WriteString("\n## Skills on demand (read one only when this step needs it)\n")
		for _, l := range demand {
			fmt.Fprintf(&b, "- %s: %s — `%s`\n", l.Name, textutil.FirstNonBlank(l.Note, "no description"), l.Path)
		}
	}
	if s.Options.Diagrams && len(p.Diagrams) > 0 {
		b.WriteString("\n## Input diagrams\n")
		for _, k := range []string{"context", "sequence"} {
			if v := p.Diagrams[k]; v != "" {
				fmt.Fprintf(&b, "- %s diagram: `%s`\n", k, v)
			}
		}
	}
	var ext, builtins []ToolRef
	for _, t := range tools {
		isBuiltin := strings.HasPrefix(t.Name, BuiltinToolPrefix)
		switch {
		case t.Kind != "": // knowledge bases and connectors: sourcesBlock
		case w.Context.Tools == nil && isBuiltin: // listed only when chosen
		case !chosen(w.Context.Tools, t.Name):
		case isBuiltin:
			builtins = append(builtins, t)
		default:
			ext = append(ext, t)
		}
	}
	if s.Options.Tools && len(builtins) > 0 {
		b.WriteString("\n## Built-in tools to use\nThey are tools of the MCP server agentbridge, called by these names.\n")
		for _, t := range builtins {
			fmt.Fprintf(&b, "- %s: %s\n", strings.TrimPrefix(t.Name, BuiltinToolPrefix), t.Desc)
		}
	}
	if s.Options.Tools && len(ext) > 0 {
		b.WriteString("\n## Tools available\nCall them with the extension_managed tool (MCP server agentbridge).\n")
		for _, t := range ext {
			fmt.Fprintf(&b, "- %s: %s", t.Name, t.Desc)
			if len(t.Secrets) > 0 {
				var env []string
				for _, n := range t.Secrets {
					env = append(env, n+"=[REDACTED]")
				}
				fmt.Fprintf(&b, " (env: %s)", strings.Join(env, ", "))
			}
			b.WriteString("\n")
		}
	}
	if s.Options.Tools {
		b.WriteString(sourcesBlock(w, tools, "##"))
	}
	fmt.Fprintf(&b, "\n## Project\nLanguage: %s · build: %s\n", p.Lang, p.Build)
	if f := strings.TrimSpace(feedback); f != "" {
		fmt.Fprintf(&b, "\n## Change request from the reviewer\n%s\nRevise your previous output for this step accordingly.\n", f)
	}
	return b.String()
}

// ContextDoc is the project context Flow Studio keeps in the agent's
// instruction file (CLAUDE.md, .github/copilot-instructions.md), so the
// Spec Kit commands get it however they are run: the selected corporate and
// project skills, the chosen rules and tools, and the input diagrams.
func ContextDoc(w *Workflow, p *Profile, libs []Library, tools []ToolRef) string {
	var b strings.Builder
	b.WriteString("## Project context (from Flow Studio)\n\n")
	b.WriteString("This project follows spec-driven development with GitHub Spec Kit (`.specify/`). Run one `speckit-*` step at a time and keep to its scope; the constitution is `.specify/memory/constitution.md` and feature specs live in `specs/`.\n")
	fmt.Fprintf(&b, "\nLanguage: %s · build: %s\n", p.Lang, p.Build)
	b.WriteString(contextRules(w, p))
	pick := func(scope string, ids []string) []Library {
		var out []Library
		for _, l := range libs {
			if l.Scope == scope && slicesContains(ids, l.ID) {
				out = append(out, l)
			}
		}
		return out
	}
	if ls := pick("global", p.Global); len(ls) > 0 {
		b.WriteString("\n### Corporate skills (read before you start)\n")
		for _, l := range ls {
			b.WriteString(skillLine(l))
		}
	}
	if ls := pick("project", p.Project); len(ls) > 0 {
		b.WriteString("\n### Project skills and scripts\n")
		for _, l := range ls {
			b.WriteString(skillLine(l))
		}
	}
	var ext, builtins []ToolRef
	for _, t := range tools {
		isB := strings.HasPrefix(t.Name, BuiltinToolPrefix)
		switch {
		case t.Kind != "", w.Context.Tools == nil && isB, !chosen(w.Context.Tools, t.Name):
		case isB:
			builtins = append(builtins, t)
		default:
			ext = append(ext, t)
		}
	}
	if len(ext) > 0 {
		b.WriteString("\n### Project tools\nWhen Flow Studio runs a step they are offered through the `extension_managed` tool of the MCP server agentbridge.\n")
		for _, t := range ext {
			fmt.Fprintf(&b, "- %s: %s\n", t.Name, t.Desc)
		}
	}
	if len(builtins) > 0 {
		b.WriteString("\n### Built-in tools to use\n")
		for _, t := range builtins {
			fmt.Fprintf(&b, "- %s: %s\n", strings.TrimPrefix(t.Name, BuiltinToolPrefix), t.Desc)
		}
	}
	b.WriteString(sourcesBlock(w, tools, "###"))
	if len(p.Diagrams) > 0 {
		b.WriteString("\n### Reference diagrams\n")
		for _, k := range []string{"context", "sequence"} {
			if v := p.Diagrams[k]; v != "" {
				fmt.Fprintf(&b, "- %s diagram: `%s`\n", k, v)
			}
		}
	}
	return b.String()
}

func slicesContains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
