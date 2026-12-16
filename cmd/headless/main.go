// Command headless runs workflows and flows with no window: in CI, over
// SSH, from cron, or to replay a recorded run.
//
// Exit codes: 0 done; 1 it could not start (no such flow, a missing input,
// a bad workspace); 2 bad flags, or a step or flow ended without finishing
// (failed, stopped, interrupted); 3 a flow stopped at a review because of
// -approve stop.
//
//	headless -workspace ./orders -agent claude -input specify="An order service…" -approve auto
//	headless -workspace . -workflow ./ci-workflow.json -steps plan,tasks -json
//	headless -workspace ./shop -track bugfix -input reproduce="Orders fail…" -approve auto
//	headless -workspace . -flow release-notes -input version=1.4 -approve auto -json
//	headless -workspace . -flows      list the flows and their inputs
//	headless -workspace . -dashboards list the dashboards and the datasets they read
//	headless -workspace . -snapshot ops -out ops.html   a dashboard as one static HTML file
//	headless -workspace . -refresh ops [-run]   a dashboard's tiles now (after running its flows)
//	headless -workspace . -serve      run the project's schedules and triggers until stopped
//	headless -workspace . -test all   run the flows' saved tests (no tools, no AI): for CI
//	headless -runs                    list recorded runs
//	headless -replay <run-id> -speed 4
//	headless agentbridge              run the agentbridge MCP server on stdio
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"workflowstudio/internal/aishim"
	"workflowstudio/internal/browser"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/core"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/workflow"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func main() {
	if len(os.Args) > 1 && os.Args[1] == "aishim" {
		os.Exit(aishim.Main(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "browser-read" { // one page read with Chrome (internal/browser/helper.go)
		os.Exit(browser.HelperMain(os.Stdin, os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == "agentbridge" {
		if err := extension.ServeMCP(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "agentbridge:", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(run(os.Args[1:]))
}

// options are the command line's flags.
type options struct {
	ws, wfFile, agent, model, steps, approve, perms string
	asJSON, listRuns, noExt, reset                  bool
	replay, prompt, cont, storeDir                  string
	speed                                           float64
	skInit, skProject, track                        string
	flow, review, each, test                        string
	listFlows, serve, listDash                      bool
	snapshot, out, refresh                          string
	runFlows                                        bool
	timeout                                         int
	inputs                                          multi
}

// parseOptions reads the flags in args (without the program's name).
func parseOptions(args []string) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet("headless", flag.ContinueOnError)
	fs.StringVar(&o.ws, "workspace", ".", "project folder")
	fs.StringVar(&o.wfFile, "workflow", "", "workflow JSON file (default: the workspace's Spec Kit workflow)")
	fs.StringVar(&o.agent, "agent", "claude", "agent: claude | copilot | mock")
	fs.StringVar(&o.model, "model", "", "model override passed to the agent CLI")
	fs.StringVar(&o.steps, "steps", "", "comma-separated step ids to run (default: from the current step to the end)")
	fs.StringVar(&o.approve, "approve", "prompt", "at approval gates and flow reviews: auto | prompt | stop")
	fs.StringVar(&o.perms, "permissions", "ask", "when the agent asks to use a tool: ask (on the terminal) | allow | deny")
	fs.BoolVar(&o.asJSON, "json", false, "print events as JSONL instead of text")
	fs.BoolVar(&o.listRuns, "runs", false, "list recorded runs and exit")
	fs.StringVar(&o.replay, "replay", "", "replay a recorded run by id")
	fs.StringVar(&o.prompt, "prompt", "", "run one free-form prompt (like the Playground) and exit")
	fs.BoolVar(&o.noExt, "no-project-tools", false, "with -prompt: do not offer project/admin tools (built-ins stay)")
	fs.StringVar(&o.cont, "continue", "", "with -prompt: continue from earlier runs (comma-separated run ids); their questions, answers and results folders become context")
	fs.Float64Var(&o.speed, "speed", 4, "replay speed multiplier (0 = instant)")
	fs.StringVar(&o.storeDir, "store", "", "history directory (default: user config dir)")
	fs.BoolVar(&o.reset, "reset", false, "set every step back to pending before running")
	fs.StringVar(&o.skInit, "init", "", "set the project up with the bundled Spec Kit template first: claude | copilot (like specify init <project> --integration …)")
	fs.StringVar(&o.skProject, "project", "", "the Spec Kit project folder in the workspace to work on (with -init: to create)")
	fs.StringVar(&o.track, "track", "", "the kind of work: feature (the Spec workflow) | bugfix | change | refactor | modernize | migrate")
	fs.Var(&o.inputs, "input", "a step's input as <step id>=<text>, or with -flow a flow input as <name>=<value> (@file reads a file) (repeatable)")
	fs.StringVar(&o.flow, "flow", "", "run a saved flow (its id or name) and exit")
	fs.BoolVar(&o.listFlows, "flows", false, "list the workspace's flows and their inputs, and exit")
	fs.BoolVar(&o.listDash, "dashboards", false, "list the workspace's dashboards and the datasets they read, and exit")
	fs.StringVar(&o.snapshot, "snapshot", "", "write a dashboard (its id or name), every page with its data now, as one static HTML file, and exit")
	fs.StringVar(&o.refresh, "refresh", "", "print a dashboard's tiles (its id or name) with their data now, and exit")
	fs.BoolVar(&o.runFlows, "run", false, "with -refresh: first run the dashboard's flows (AI steps cost as usual) and wait for them")
	fs.StringVar(&o.out, "out", "", "with -snapshot: the file to write; .pdf or .png makes a PDF or a picture (default: <id>.html; - for standard output)")
	fs.StringVar(&o.review, "review", "", "with -flow: pause for review after none | marked | ai | each steps (default: none with -approve auto or stop, ai with prompt)")
	fs.StringVar(&o.each, "each", "", "with -flow: run once per item of an input, as <name>[:lines|json|csv]")
	fs.IntVar(&o.timeout, "timeout", 0, "with -flow: stop the run after this many minutes (0: no limit)")
	fs.StringVar(&o.test, "test", "", "run the saved tests of a flow (its id or name), or of every flow (all), with sample data: no tools, no AI; exit 2 when one fails")
	fs.BoolVar(&o.serve, "serve", false, "keep running the workspace's schedules and other flow triggers until stopped (Ctrl-C); the app takes them over while it has the project open")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if o.serve { // nobody watches the terminal: the agent's requests are refused unless -permissions says otherwise
		set := false
		fs.Visit(func(f *flag.Flag) { set = set || f.Name == "permissions" })
		if !set {
			o.perms = "deny"
		}
	}
	if o.storeDir != "" { // the agent runs in the project's folder: every path it is given must be absolute
		if abs, err := filepath.Abs(o.storeDir); err == nil {
			o.storeDir = abs
		}
	}
	return o, nil
}

func run(args []string) int {
	o, err := parseOptions(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	exe, _ := os.Executable()
	// no window: the app can open the project meanwhile, and only -serve
	// runs the project's triggers
	h, err := core.New(core.Options{StoreDir: o.storeDir, Agent: o.agent, AIShimExe: exe, Headless: true, NoTriggers: !o.serve})
	if err != nil {
		return fail(err)
	}
	defer h.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	printer := newPrinter(o.asJSON)

	if o.listRuns {
		return listRuns(h)
	}
	if o.replay != "" {
		if err := h.Store.Replay(ctx, o.replay, o.speed, printer.print); err != nil {
			return fail(err)
		}
		return 0
	}
	if err := setUp(h, o); err != nil {
		return fail(err)
	}
	if o.listFlows {
		return listFlows(h, os.Stdout)
	}
	if o.listDash {
		return listDashboards(h, os.Stdout)
	}
	if o.refresh != "" {
		return refresh(ctx, h, o.refresh, o.runFlows, os.Stdout)
	}
	if o.snapshot != "" {
		return snapshot(h, o.snapshot, o.out, os.Stdout)
	}
	if o.test != "" {
		return testFlows(h, o.test, os.Stdout, o.asJSON)
	}
	if o.serve {
		abs, _ := filepath.Abs(o.ws)
		return serve(ctx, h, abs, os.Stdout, o.asJSON)
	}
	if o.flow != "" {
		return runFlow(ctx, h, o, bufio.NewReader(os.Stdin), printer)
	}
	if o.prompt != "" {
		var parents []string
		for _, p := range strings.Split(o.cont, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parents = append(parents, p)
			}
		}
		return runPrompt(ctx, h, o.prompt, o.model, !o.noExt, parents, printer)
	}
	todo, err := prepareWorkflow(h, o)
	if err != nil {
		return fail(err)
	}
	stdin := bufio.NewReader(os.Stdin)
	for _, id := range todo {
		id = strings.TrimSpace(id)
		state, err := runOne(ctx, h, id, o.approve, stdin, printer)
		if err != nil {
			return fail(err)
		}
		if state != "done" {
			fmt.Fprintf(os.Stderr, "headless: step %s ended %s; stopping\n", id, state)
			return 2
		}
	}
	return 0
}

// listRuns prints the recorded runs.
func listRuns(h *core.Hub) int {
	runs, err := h.Store.Runs("", 50)
	if err != nil {
		return fail(err)
	}
	for _, r := range runs {
		fmt.Printf("%s  %-12s %-10s %-11s %6d tok  $%.3f  %s\n", r.ID, r.Step, r.Agent, r.State, r.Usage.InputTokens+r.Usage.OutputTokens, r.Usage.CostUSD, r.Workspace)
	}
	return 0
}

// setUp answers what a window would ask, picks the agent, and opens the
// project (setting Spec Kit up first with -init).
func setUp(h *core.Hub, o *options) error {
	// no window to ask in: secrets come from the environment, or are typed
	// (hidden) on the terminal when a tool's source is "ask"
	h.SetSecretAsker(core.TerminalAsker)
	h.SetPermissionAsker(permissionAsker(h, o.perms))
	if err := h.SetAgent(o.agent, os.Getenv("CODEGEN_AGENT_TOKEN"), o.model); err != nil {
		return err
	}
	if _, err := h.OpenWorkspace(o.ws); err != nil {
		return err
	}
	if o.skInit != "" {
		res, err := h.InitSpecKit(o.skProject, o.skInit)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Spec Kit %s for %s: %d files created, %d updated, %d kept; context in %s\n", res.Version, res.Integration,
			len(res.Created), len(res.Updated), len(res.Kept), strings.Join(res.Context, ", "))
	}
	if o.skProject != "" && o.skInit == "" { // another project of the workspace
		if _, err := h.SwitchSpecProject(o.skProject); err != nil {
			return err
		}
	}
	return nil
}

// permissionAsker answers the agent's permission requests: allow, deny,
// or ask on the terminal.
func permissionAsker(h *core.Hub, mode string) func(context.Context, extension.PermissionRequest) extension.PermissionAnswer {
	switch mode {
	case "allow":
		return func(context.Context, extension.PermissionRequest) extension.PermissionAnswer {
			return extension.PermissionAnswer{Allow: true}
		}
	case "deny":
		return func(_ context.Context, r extension.PermissionRequest) extension.PermissionAnswer {
			return extension.PermissionAnswer{Message: r.Tool + " is not allowed in this unattended run."}
		}
	}
	return core.TerminalPermissionAsker(h)
}

// prepareWorkflow picks the kind of work or the workflow file, resets it
// when asked, sets the steps' inputs, and returns the steps to run.
func prepareWorkflow(h *core.Hub, o *options) ([]string, error) {
	if o.track != "" {
		if _, err := h.SwitchTrack(o.track); err != nil {
			return nil, err
		}
	}
	if o.wfFile != "" {
		w, err := workflow.LoadFile(o.wfFile)
		if err != nil {
			return nil, err
		}
		if err := h.UseWorkflow(w); err != nil {
			return nil, err
		}
	}
	if o.reset {
		if err := h.ResetWorkflow(); err != nil {
			return nil, err
		}
	}
	wf, err := h.Workflow()
	if err != nil {
		return nil, err
	}
	for _, in := range o.inputs {
		id, text, ok := strings.Cut(in, "=")
		i := wf.Index(id)
		if !ok || i < 0 {
			return nil, fmt.Errorf("-input %q: want <step id>=<text> with a step of %s", in, wf.ID)
		}
		wf.Steps[i].Input = text
	}
	if err := h.SaveWorkflow(*wf); err != nil {
		return nil, err
	}
	if o.steps != "" {
		return strings.Split(o.steps, ","), nil
	}
	var todo []string
	for _, s := range wf.Steps[wf.Current():] {
		if s.Status != "done" {
			todo = append(todo, s.ID)
		}
	}
	return todo, nil
}

func runOne(ctx context.Context, h *core.Hub, id, approve string, stdin *bufio.Reader, p *printer) (string, error) {
	events, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	runID, err := h.RunStep(id)
	if err != nil {
		return "", err
	}
	for {
		select {
		case <-ctx.Done():
			_ = h.CancelRun(runID)
			return "cancelled", errors.New("interrupted")
		case e, ok := <-events:
			if !ok {
				return "", errors.New("event bus closed")
			}
			if e.RunID != runID {
				continue
			}
			p.print(e)
			switch e.Type {
			case "gate.wait":
				kind, fb := decide(approve, e, stdin)
				if kind == "" {
					return "paused", nil
				}
				if kind == "approve" {
					if err := waitForReviews(ctx, h, id); err != nil {
						_ = h.CancelRun(runID)
						return "cancelled", err
					}
				}
				if err := h.Decide(runID, kind, fb); err != nil {
					return "", err
				}
			case "run.end":
				return e.Str("state"), nil
			}
		}
	}
}

// waitForReviews waits while the step's reviews, started when it paused
// for approval, still run: an approval before they finish is refused.
func waitForReviews(ctx context.Context, h *core.Hub, step string) error {
	if !h.ReviewsRunning(step) {
		return nil
	}
	fmt.Fprintf(os.Stderr, "headless: waiting for the reviews of %s\n", step)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for h.ReviewsRunning(step) {
		select {
		case <-ctx.Done():
			return errors.New("interrupted")
		case <-tick.C:
		}
	}
	return nil
}

func runPrompt(ctx context.Context, h *core.Hub, prompt, model string, ext bool, parents []string, p *printer) int {
	events, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	id, err := h.RunPrompt(prompt, core.PromptOptions{Model: model, Tools: ext, Parents: parents})
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(os.Stderr, "run id %s\n", id)
	for {
		select {
		case <-ctx.Done():
			_ = h.CancelRun(id)
			return 1
		case e, ok := <-events:
			if !ok {
				return 1
			}
			if e.RunID != id {
				continue
			}
			p.print(e)
			if e.Type == "run.end" {
				code := 0
				if e.Str("state") != "done" {
					code = 2
				}
				// the results folder is written just after the run ends
				deadline := time.After(5 * time.Second)
				for {
					select {
					case e2 := <-events:
						if e2.RunID == id && e2.Type == "results.saved" {
							fmt.Fprintf(os.Stderr, "results %s\n", e2.Summary)
							return code
						}
					case <-deadline:
						return code
					}
				}
			}
		}
	}
}

func decide(mode string, e bus.Event, stdin *bufio.Reader) (string, string) {
	switch mode {
	case "auto":
		if e.Str("gate") == "loop" {
			return "reject", "loop detected"
		}
		return "approve", ""
	case "stop":
		return "", ""
	}
	for {
		fmt.Fprint(os.Stderr, "\n[a]pprove, [c]hanges <feedback>, [r]eject? ")
		line, err := stdin.ReadString('\n')
		if err != nil {
			return "", ""
		}
		line = strings.TrimSpace(line)
		cmd, rest, _ := strings.Cut(line, " ")
		switch strings.ToLower(cmd) {
		case "a", "approve", "y", "yes":
			return "approve", ""
		case "c", "changes":
			return "changes", rest
		case "r", "reject":
			return "reject", rest
		}
	}
}

type printer struct{ json bool }

func newPrinter(j bool) *printer { return &printer{json: j} }

func (p *printer) print(e bus.Event) {
	if p.json {
		b, _ := json.Marshal(e)
		fmt.Println(string(b))
		return
	}
	switch e.Type {
	case "agent.log", "prompt.compose", "workflow.changed", "model.response":
		return
	case "model.text":
		fmt.Printf("\n%s\n", e.Str("text"))
		return
	}
	ts := e.TS.Local().Format(time.TimeOnly)
	fmt.Printf("%s  %-16s %s\n", ts, e.Type, e.Summary)
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "headless:", err)
	return 1
}
