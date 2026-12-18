package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/procutil"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/safeenv"
	"workflowstudio/internal/store"
)

// CredentialSource is one place an agent CLI can find credentials. Only
// presence is checked: the app never reads or stores token values.
type CredentialSource struct {
	ID       string `json:"id"`
	Provider string `json:"provider"` // claude | copilot
	Label    string `json:"label"`
	Where    string `json:"where"`
	Found    bool   `json:"found"`
	Who      string `json:"who,omitempty"`
	Warn     string `json:"warn,omitempty"`
}

// DetectCredentials looks for credentials the CLIs would use, in their
// order of precedence.
func (h *Hub) DetectCredentials() []CredentialSource {
	home, _ := os.UserHomeDir()
	env := func(names ...string) (bool, string) {
		for _, n := range names {
			if os.Getenv(n) != "" {
				return true, n + " is set"
			}
		}
		return false, ""
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	ctx, cancel := context.WithTimeout(h.ctx, 5*time.Second)
	defer cancel()
	var out []CredentialSource

	f, who := env("COPILOT_GITHUB_TOKEN")
	out = append(out, CredentialSource{ID: "env-copilot", Provider: "copilot", Label: "COPILOT_GITHUB_TOKEN", Where: "environment variable", Found: f, Who: who, Warn: classicWarn("COPILOT_GITHUB_TOKEN")})
	f, who = env("GH_TOKEN", "GITHUB_TOKEN")
	out = append(out, CredentialSource{ID: "env-gh", Provider: "copilot", Label: "GH_TOKEN / GITHUB_TOKEN", Where: "environment variable", Found: f, Who: who, Warn: classicWarn("GH_TOKEN", "GITHUB_TOKEN")})
	cp := filepath.Join(home, ".copilot", "config.json")
	out = append(out, CredentialSource{ID: "copilot-cli", Provider: "copilot", Label: "Copilot CLI login", Where: "~/.copilot/config.json · keychain", Found: exists(cp), Who: map[bool]string{true: "signed in with `copilot`"}[exists(cp)]})
	gh := CredentialSource{ID: "gh-cli", Provider: "copilot", Label: "GitHub CLI", Where: "gh auth token · github.com"}
	if p, err := exec.LookPath("gh"); err == nil {
		if o, err := procutil.CommandContext(ctx, p, "auth", "status", "--hostname", "github.com").CombinedOutput(); err == nil {
			gh.Found = true
			gh.Who = ghAccount(string(o))
			gh.Warn = "OAuth token: works for Copilot only if your org allows the GitHub CLI app"
		}
	}
	out = append(out, gh)

	f, who = env("ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN")
	out = append(out, CredentialSource{ID: "env-anthropic", Provider: "claude", Label: "ANTHROPIC_API_KEY / CLAUDE_CODE_OAUTH_TOKEN", Where: "environment variable", Found: f, Who: who})
	cl := CredentialSource{ID: "claude-cli", Provider: "claude", Label: "Claude Code login", Where: "~/.claude · keychain"}
	if exists(filepath.Join(home, ".claude", ".credentials.json")) {
		cl.Found, cl.Who = true, "signed in with `claude`"
	} else if runtime.GOOS == "darwin" {
		// presence check only: without -w the password is not printed
		if procutil.CommandContext(ctx, procutil.System("security"), "find-generic-password", "-s", "Claude Code-credentials").Run() == nil {
			cl.Found, cl.Who = true, "signed in with `claude` (keychain)"
		}
	}
	out = append(out, cl)
	return out
}

func ghAccount(s string) string {
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if i := strings.Index(l, "account "); i >= 0 {
			return "signed in as " + strings.Fields(l[i+8:])[0]
		}
	}
	return "signed in"
}

// stepOrder: the spec workflow's steps that count hours, in order
var stepOrder = []string{"constitution", "specify", "clarify", "plan", "tasks", "analyze", "implement"}

// HoursRules is how hours saved are worked out, for the help page: the
// same tables the totals use.
type HoursRules struct {
	// StepHours: each spec workflow step, in order, and the hours its first
	// approval counts
	StepHours []StepHours `json:"stepHours"`
	// FlowStepMinutes: a flow step's kind and the manual minutes it is
	// assumed to replace when the flow's owner did not set them
	FlowStepMinutes map[string]int `json:"flowStepMinutes"`
	// Defaults: the product's hours per step; StepHours differ where the
	// team set its own (SetBy, SetAt)
	Defaults []StepHours `json:"defaults"`
	SetBy    string      `json:"setBy,omitempty"`
	SetAt    time.Time   `json:"setAt,omitzero"`
	// SelfReportLimit: the most minutes one Ask AI answer can be said to save
	SelfReportLimit int `json:"selfReportLimit"`
}

// HoursSavedRules returns the rules behind hours saved.
func (h *Hub) HoursSavedRules() HoursRules {
	f := h.readStepHours()
	r := HoursRules{FlowStepMinutes: flow.StepMinutes, SetAt: f.SetAt, SelfReportLimit: SelfReportLimit}
	if len(f.Hours) > 0 {
		r.SetBy = f.SetBy
	}
	hrs := h.stepHours()
	for _, s := range stepOrder {
		r.StepHours = append(r.StepHours, StepHours{Step: s, Hours: hrs[s]})
		r.Defaults = append(r.Defaults, StepHours{Step: s, Hours: HoursSaved[s]})
	}
	return r
}

// HoursSaved estimates human hours saved per approved step.
var HoursSaved = map[string]float64{"constitution": 0.5, "specify": 3, "clarify": 1.5, "plan": 4, "tasks": 2, "analyze": 1, "implement": 14}

// Metrics summarizes the usage ledger.
type Metrics struct {
	Project struct {
		FilesCreated int         `json:"filesCreated"`
		Files        int         `json:"files"`
		Rules        int         `json:"rules"`
		HoursSaved   float64     `json:"hoursSaved"`
		Usage        store.Usage `json:"usage"`
	} `json:"project"`
	AllTime struct {
		TimesUsed  int         `json:"timesUsed"`
		HoursSaved float64     `json:"hoursSaved"`
		Usage      store.Usage `json:"usage"`
	} `json:"allTime"`
	// HoursSelf: of AllTime.HoursSaved, what Ask AI answers saved, as the
	// people who asked reported it
	HoursSelf float64     `json:"hoursSelf"`
	PerStep   []StepHours `json:"perStep"`
	Recent    []RecentRun `json:"recent"`
	Flows     FlowMetrics `json:"flows"`
	// Range is the time window the numbers cover (empty ends: unbounded);
	// Entries counts the ledger entries inside it.
	Range   MetricsRange `json:"range"`
	Entries int          `json:"entries"`
	// Over time: the window day by day (week by week past 62 days), empty
	// periods included, for the charts
	Over     []MetricsPeriod `json:"over"`
	OverUnit string          `json:"overUnit"` // day | week
	// BySource: where the AI was used (ailedger.go sources), every one
	// listed, in order
	BySource []SourceTotals `json:"bySource"`
}

// SourceTotals is one line of "Where the AI was used".
type SourceTotals struct {
	Source  string      `json:"source"`
	Label   string      `json:"label"`
	Uses    int         `json:"uses"` // ledger entries: steps, prompts, runs, answers
	Failed  int         `json:"failed"`
	Usage   store.Usage `json:"usage"`
	Project store.Usage `json:"project"` // in this project
}

// MetricsPeriod is one day (or week) of activity.
type MetricsPeriod struct {
	Start      string  `json:"start"` // YYYY-MM-DD, local time
	FlowRuns   int     `json:"flowRuns"`
	FlowDone   int     `json:"flowDone"`
	Steps      int     `json:"steps"`  // spec workflow steps and Ask AI prompts
	AIUses     int     `json:"aiUses"` // every use of the AI that is not a flow run
	CostUSD    float64 `json:"costUsd"`
	Premium    int     `json:"premium"`
	Tokens     int     `json:"tokens"`
	HoursSaved float64 `json:"hoursSaved"`
}

// MetricsRange limits Metrics to ledger entries at or after From and
// before To (RFC 3339 times; an empty end is unbounded).
type MetricsRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// window parses the range.
func (r MetricsRange) window() (from, to time.Time, err error) {
	parse := func(s, what string) (time.Time, error) {
		if s = strings.TrimSpace(s); s == "" {
			return time.Time{}, nil
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return t, fmt.Errorf("metrics: the %s time %q is not a valid time", what, s)
		}
		return t, nil
	}
	if from, err = parse(r.From, "start"); err != nil {
		return
	}
	if to, err = parse(r.To, "end"); err != nil {
		return
	}
	if !from.IsZero() && !to.IsZero() && !from.Before(to) {
		err = fmt.Errorf("metrics: the start time must be before the end time")
	}
	return
}

// FlowMetrics summarizes flow runs (all projects, plus this one).
type FlowMetrics struct {
	Executed       int     `json:"executed"`
	Completed      int     `json:"completed"`
	Failed         int     `json:"failed"`
	Stopped        int     `json:"stopped"`
	ToolExecutions int     `json:"toolExecutions"`
	AICalls        int     `json:"aiCalls"`
	HoursSaved     float64 `json:"hoursSaved"`
	// of HoursSaved: from minutes the flows' owners set, and from the
	// estimate (the rest: runs recorded before this was kept)
	HoursOwnerSet  float64 `json:"hoursOwnerSet"`
	HoursEstimated float64 `json:"hoursEstimated"`
	// HoursReview: of HoursSaved, the time people spend checking the output
	HoursReview  float64      `json:"hoursReview"`
	Usage        store.Usage  `json:"usage"`
	ProjectRuns  int          `json:"projectRuns"`
	ProjectHours float64      `json:"projectHours"`
	Top          []FlowTotals `json:"top"`
}

// FlowTotals is one flow's line in Metrics.
type FlowTotals struct {
	Flow       string    `json:"flow"`
	Runs       int       `json:"runs"`
	Completed  int       `json:"completed"`
	Tools      int       `json:"tools"`
	HoursSaved float64   `json:"hoursSaved"`
	CostUSD    float64   `json:"costUsd"`
	Premium    int       `json:"premium"`
	Last       time.Time `json:"last"`
	// of its latest run: where its minutes came from (owner, estimate, or
	// empty when not recorded) and the minutes one run counted
	MinutesFrom string `json:"minutesFrom,omitempty"`
	MinutesEach int    `json:"minutesEach,omitempty"`
}

// StepHours is one bar of "Hours saved by step".
type StepHours struct {
	Step  string  `json:"step"`
	Hours float64 `json:"hours"`
}

// RecentRun is one row of "Recent runs" (one workspace's workflow).
type RecentRun struct {
	Name     string    `json:"name"`
	At       time.Time `json:"at"`
	Approved int       `json:"approved"`
	Steps    int       `json:"steps"`
	Files    int       `json:"files"`
	Hours    float64   `json:"hours"`
	Status   string    `json:"status"`
}

// Metrics computes project and all-time metrics from the ledger.
func (h *Hub) Metrics() (Metrics, error) { return h.MetricsIn(MetricsRange{}) }

// MetricsIn computes the metrics from the ledger entries inside r only.
func (h *Hub) MetricsIn(r MetricsRange) (Metrics, error) {
	var m Metrics
	from, to, err := r.window()
	if err != nil {
		return m, err
	}
	m.Range = r
	cfg := h.hoursCfg()
	all, err := h.Store.LedgerEntries()
	if err != nil {
		return m, err
	}
	ents := all[:0:0]
	for _, e := range all {
		if (!from.IsZero() && e.At.Before(from)) || (!to.IsZero() && !e.At.Before(to)) {
			continue
		}
		ents = append(ents, e)
	}
	m.Entries = len(ents)
	h.mu.RLock()
	root := h.root
	if h.profile != nil {
		m.Project.Rules = len(h.profile.Rules)
	}
	h.mu.RUnlock()
	if root != "" {
		m.Project.Files = h.fileCount(root)
	}
	t := newMetricsTally(&m, root, cfg)
	for _, e := range ents {
		t.add(e)
	}
	t.finish()
	m.Over, m.OverUnit = overTime(ents, from, to, time.Now(), cfg)
	return m, nil
}

// metricsTally adds the ledger's entries up into Metrics: by source, flow
// runs and their top flows, other AI use, and each workspace's workflow.
type metricsTally struct {
	m        *Metrics
	root     string // the open project
	cfg      hoursCfg
	groups   map[runKey]*RecentRun      // a workspace's workflow
	approved map[runKey]map[string]bool // its steps approved so far
	flowTop  map[string]*FlowTotals
	selfSeen map[string]bool
	bySrc    map[string]*SourceTotals
}

// runKey: one workspace's workflow.
type runKey struct{ ws, wf string }

func newMetricsTally(m *Metrics, root string, cfg hoursCfg) *metricsTally {
	t := &metricsTally{m: m, root: root, cfg: cfg, groups: map[runKey]*RecentRun{}, approved: map[runKey]map[string]bool{},
		flowTop: map[string]*FlowTotals{}, selfSeen: map[string]bool{}, bySrc: map[string]*SourceTotals{}}
	for _, k := range sourceOrder {
		t.bySrc[k] = &SourceTotals{Source: k, Label: SourceLabels[k]}
		m.BySource = append(m.BySource, SourceTotals{})
	}
	return t
}

func (t *metricsTally) add(e store.LedgerEntry) {
	m := t.m
	m.AllTime.Usage.Add(e.Usage)
	src := sourceOf(e)
	st := t.bySrc[src]
	st.Uses++
	if e.State != "done" && e.State != "" {
		st.Failed++
	}
	st.Usage.Add(e.Usage)
	if e.Workspace == t.root {
		st.Project.Add(e.Usage)
	}
	switch id, isFlow := strings.CutPrefix(e.Workflow, "flow:"); {
	case isFlow:
		t.flowRun(e, id)
	case src != srcWorkflow: // Ask AI, chats, the designer, memory, tools: usage, not workflow progress
		self := t.cfg.selfHours(e, t.selfSeen) // an Ask AI answer its asker said saved time
		m.AllTime.HoursSaved += self
		m.HoursSelf += self
		if e.Workspace == t.root {
			m.Project.Usage.Add(e.Usage)
			m.Project.HoursSaved += self
		}
	default:
		t.workflowStep(e)
	}
}

// flowRun adds a flow run to the flows' totals and to its flow's.
func (t *metricsTally) flowRun(e store.LedgerEntry, id string) {
	m := t.m
	fm := &m.Flows
	fm.Executed++
	switch e.State {
	case "done":
		fm.Completed++
	case "stopped":
		fm.Stopped++
	default:
		fm.Failed++
	}
	fm.ToolExecutions += e.ToolCalls
	fm.AICalls += e.ModelCalls
	hours := float64(e.MinutesSaved) / 60
	fm.HoursSaved += hours
	fm.HoursReview += float64(e.ReviewMinutes) / 60
	switch e.MinutesFrom {
	case "owner":
		fm.HoursOwnerSet += hours
	case "estimate":
		fm.HoursEstimated += hours
	}
	m.AllTime.HoursSaved += hours
	fm.Usage.Add(e.Usage)
	if e.Workspace == t.root {
		fm.ProjectRuns++
		fm.ProjectHours += hours
		m.Project.Usage.Add(e.Usage)
		m.Project.HoursSaved += hours
	}
	ft := t.flowTop[id]
	if ft == nil {
		ft = &FlowTotals{Flow: id}
		t.flowTop[id] = ft
	}
	ft.Runs++
	if e.State == "done" {
		ft.Completed++
	}
	ft.Tools += e.ToolCalls
	ft.HoursSaved += hours
	ft.CostUSD += e.CostUSD
	ft.Premium += e.PremiumRequests
	if e.At.After(ft.Last) {
		ft.Last = e.At
		if e.MinutesFrom != "" {
			ft.MinutesFrom, ft.MinutesEach = e.MinutesFrom, e.MinutesEach
		}
	}
}

// workflowStep adds a workflow step's run to its workspace's workflow: a
// step approved for the first time counts its hours.
func (t *metricsTally) workflowStep(e store.LedgerEntry) {
	m := t.m
	k := runKey{e.Workspace, e.Workflow}
	g := t.groups[k]
	if g == nil {
		g = &RecentRun{Name: filepath.Base(e.Workspace), Steps: 6}
		t.groups[k] = g
		t.approved[k] = map[string]bool{}
	}
	if e.At.After(g.At) {
		g.At = e.At
		g.Status = e.State
	}
	g.Files += e.FilesCreated
	if e.State == "done" && !t.approved[k][e.Step] {
		t.approved[k][e.Step] = true
		g.Approved++
		g.Hours += t.cfg.step[e.Step]
		m.AllTime.HoursSaved += t.cfg.step[e.Step]
		if e.Step == "implement" {
			m.AllTime.TimesUsed++
		}
	}
	if e.Workspace == t.root {
		m.Project.Usage.Add(e.Usage)
		m.Project.FilesCreated += e.FilesCreated
	}
}

// finish: the sources in order, the top flows, the recent workflows and
// the hours per step.
func (t *metricsTally) finish() {
	m := t.m
	for i, k := range sourceOrder {
		m.BySource[i] = *t.bySrc[k]
	}
	for _, ft := range t.flowTop {
		m.Flows.Top = append(m.Flows.Top, *ft)
	}
	sort.Slice(m.Flows.Top, func(i, j int) bool { return m.Flows.Top[i].Runs > m.Flows.Top[j].Runs })
	if len(m.Flows.Top) > 8 {
		m.Flows.Top = m.Flows.Top[:8]
	}
	for k, g := range t.groups {
		if k.ws == t.root {
			m.Project.HoursSaved += g.Hours
		}
		if g.Approved == g.Steps {
			g.Status = "done"
		} else if g.Status == "done" {
			g.Status = "paused"
		}
		m.Recent = append(m.Recent, *g)
	}
	sort.Slice(m.Recent, func(i, j int) bool { return m.Recent[i].At.After(m.Recent[j].At) })
	if len(m.Recent) > 10 {
		m.Recent = m.Recent[:10]
	}
	for _, s := range stepOrder {
		m.PerStep = append(m.PerStep, StepHours{Step: s, Hours: t.cfg.step[s]})
	}
}

// overTime buckets ledger entries by local day (by week, Monday first, past
// 62 days) from the window's start (else the first entry) to its end (else
// now), empty periods included.
func overTime(ents []store.LedgerEntry, from, to, now time.Time, cfg hoursCfg) ([]MetricsPeriod, string) {
	day := func(t time.Time) time.Time {
		t = t.Local()
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	}
	start, end := from, to
	if end.IsZero() || end.After(now) {
		end = now
	}
	if start.IsZero() {
		if len(ents) == 0 {
			return []MetricsPeriod{}, "day"
		}
		start = ents[0].At
		for _, e := range ents {
			if e.At.Before(start) {
				start = e.At
			}
		}
	}
	first, last := day(start), day(end)
	if last.Before(first) {
		return []MetricsPeriod{}, "day"
	}
	unit := "day"
	step := func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }
	if last.Sub(first) > 62*24*time.Hour {
		unit = "week"
		for first.Weekday() != time.Monday {
			first = first.AddDate(0, 0, -1)
		}
		step = func(t time.Time) time.Time { return t.AddDate(0, 0, 7) }
	}
	var out []MetricsPeriod
	idx := map[string]int{}
	for t := first; !t.After(last); t = step(t) {
		k := t.Format("2006-01-02")
		idx[k] = len(out)
		out = append(out, MetricsPeriod{Start: k})
	}
	bucket := func(at time.Time) int {
		d := day(at)
		if unit == "week" {
			for d.Weekday() != time.Monday {
				d = d.AddDate(0, 0, -1)
			}
		}
		if i, ok := idx[d.Format("2006-01-02")]; ok {
			return i
		}
		return -1
	}
	selfSeen := map[string]bool{}
	approved := map[string]bool{}
	sorted := append([]store.LedgerEntry(nil), ents...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	for _, e := range sorted {
		i := bucket(e.At)
		if i < 0 {
			continue
		}
		p := &out[i]
		p.CostUSD += e.CostUSD
		p.Premium += e.PremiumRequests
		p.Tokens += e.InputTokens + e.OutputTokens
		switch src := sourceOf(e); src {
		case srcFlows:
			p.FlowRuns++
			if e.State == "done" {
				p.FlowDone++
			}
			p.HoursSaved += float64(e.MinutesSaved) / 60
		default:
			p.AIUses++
			if src != srcWorkflow && src != srcAsk {
				break
			}
			p.Steps++
			// a step's hours once, when it is first approved (as the totals count them)
			k := e.Workspace + "\x00" + e.Workflow + "\x00" + e.Step
			if src == srcWorkflow && e.State == "done" && !approved[k] {
				approved[k] = true
				p.HoursSaved += cfg.step[e.Step]
			}
			p.HoursSaved += cfg.selfHours(e, selfSeen)
		}
	}
	return out, unit
}

// BuildResult is the outcome of Compile.
type BuildResult struct {
	OK      bool   `json:"ok"`
	Command string `json:"command"`
	Output  string `json:"output"`
}

// BuildCommand is the compile command for the profile's build tool.
func BuildCommand(build, root string) []string {
	wrap := func(w, fallback string, args ...string) []string {
		if _, err := os.Stat(filepath.Join(root, w)); err == nil {
			if runtime.GOOS == "windows" {
				// by its full path: Go does not run a program from the
				// current folder by a bare name (exec.ErrDot)
				return append([]string{filepath.Join(root, w+".cmd")}, args...)
			}
			return append([]string{"./" + w}, args...)
		}
		return append([]string{fallback}, args...)
	}
	switch build {
	case "Maven":
		return wrap("mvnw", "mvn", "-q", "-B", "compile")
	case "Gradle":
		return wrap("gradlew", "gradle", "build", "-x", "test")
	case "npm":
		return []string{"npm", "run", "build", "--if-present"}
	case "pnpm":
		return []string{"pnpm", "run", "--if-present", "build"}
	case "uv":
		return []string{"uv", "run", "python", "-m", "compileall", "-q", "."}
	case "pip":
		return []string{"python3", "-m", "compileall", "-q", "."}
	case "dotnet":
		return []string{"dotnet", "build", "--nologo"}
	case "go":
		return []string{"go", "build", "./..."}
	}
	return nil
}

// Compile runs the profile's build command in the workspace, streaming
// each output line as a build.line event.
func (h *Hub) Compile() (BuildResult, error) {
	root, err := h.need()
	if err != nil {
		return BuildResult{}, err
	}
	h.mu.RLock()
	argv := BuildCommand(h.profile.Build, root)
	h.mu.RUnlock()
	if argv == nil {
		return BuildResult{}, errors.New("no build command for this build tool")
	}
	res := BuildResult{Command: strings.Join(argv, " ")}
	if _, err := exec.LookPath(argv[0]); err != nil && !strings.HasPrefix(argv[0], "./") {
		return res, fmt.Errorf("%s is not installed or not on PATH", argv[0])
	}
	ctx, cancel := context.WithTimeout(h.ctx, 10*time.Minute)
	defer cancel()
	cmd := procutil.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = root
	cmd.Env = append(safeenv.Clean(os.Environ()), h.agentPackageEnv(root)...)
	pr, pw, _ := os.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	h.Bus.Publish(bus.Event{Type: "build.start", Summary: res.Command})
	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		return res, err
	}
	pw.Close()
	var b strings.Builder
	sc := bufio.NewScanner(pr)
	for sc.Scan() {
		l := sc.Text()
		b.WriteString(l + "\n")
		h.Bus.Publish(bus.Event{Type: "build.line", Summary: l})
	}
	pr.Close()
	err = cmd.Wait()
	res.OK = err == nil
	res.Output = strings.TrimRight(b.String(), "\n")
	if res.OK && res.Output == "" {
		res.Output = "BUILD SUCCESS (no output)"
	}
	h.Bus.Publish(bus.Event{Type: "build.end", Summary: map[bool]string{true: "ok", false: "failed"}[res.OK], Data: map[string]any{"ok": res.OK}})
	return res, nil
}

// classicWarn explains what happens with a classic GitHub token (ghp_…) in
// these variables: the Copilot CLI rejects it, and it would win over the
// `copilot` login, so Flow Studio leaves it out when it starts Copilot.
func classicWarn(names ...string) string {
	var classic []string
	for _, n := range names {
		if strings.HasPrefix(strings.TrimSpace(os.Getenv(n)), "ghp_") {
			classic = append(classic, n)
		}
	}
	if len(classic) == 0 {
		return ""
	}
	return strings.Join(classic, " and ") + " holds a classic token (ghp_…), which the Copilot CLI rejects. Flow Studio leaves it out when it starts Copilot, so Copilot uses your `copilot` login or a fine-grained token (github_pat_…) pasted here."
}
