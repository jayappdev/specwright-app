package core

// Flow runs: the app's side of executing a run. The walk, passes and step
// types live in internal/flowrun; flowServices gives it what it needs
// (tools, the agent, secrets, results files, events) for one project.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/flowrun"
	"workflowstudio/internal/flowsql"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

var (
	stepTimeout     = flowrun.StepTimeout
	expandInputFile = flowrun.ExpandInputFile
	jsonReply       = flowrun.JSONReply
)

// flowRunner runs flows in project root.
func (h *Hub) flowRunner(root string) *flowrun.Runner {
	s := flowServices{h, root}
	return &flowrun.Runner{Tools: s, Agent: s, Secrets: s, Results: s, Pub: s, Reviewer: s}
}

func (h *Hub) execFlow(ctx context.Context, root string, fr *flowRun) {
	h.flowRunner(root).Exec(ctx, fr)
}

// runFlowStep runs one step and records its state.
func (h *Hub) runFlowStep(ctx context.Context, root string, fr *flowRun, n *flow.Node, d flow.Data, item string) (string, error) {
	return h.flowRunner(root).RunStep(ctx, fr, n, d, item)
}

// runToolArgs runs a tool step's tool with args (flowrun.Runner.RunToolArgs).
func (h *Hub) runToolArgs(ctx context.Context, root string, fr *flowRun, n *flow.Node, args map[string]any, why string, d flow.Data) (string, error) {
	return h.flowRunner(root).RunToolArgs(ctx, fr, n, args, why, d)
}

// flowServices is the Hub as a flow run's services (flowrun.ToolRunner,
// AgentRunner, SecretResolver, ResultsSink, Publisher and Reviewer), for a
// run in project root.
type flowServices struct {
	h    *Hub
	root string
}

// --- Publisher

func (s flowServices) Publish(fr *flowRun, typ, summary string, data map[string]any) {
	s.h.flowPublish(fr, typ, summary, data)
}

func (s flowServices) State(fr *flowRun) { s.h.flowState(fr) }

// --- SecretResolver

func (s flowServices) PromptSecrets(ctx context.Context, fr *flowRun) error {
	return s.h.promptSecrets(ctx, fr)
}

func (s flowServices) Redact(x string) string { return s.h.Store.Redactor().String(x) }

func (s flowServices) RedactArgs(args map[string]any) map[string]any { return redactAny(s.h, args) }

func (s flowServices) Env(f *flow.Flow, o FlowRunOptions) map[string]string { return flowEnv(f, o) }

// --- ResultsSink

func (s flowServices) InputFile(fr *flowRun, step, text string) string {
	p, _ := s.h.flowInputFile(fr, step, text)
	return p
}

func (s flowServices) OutputFile(fr *flowRun, step, out string) string {
	return s.h.flowOutputFile(fr, step, out)
}

func (s flowServices) ItemFile(fr *flowRun, step string, index int, out string) {
	_, _ = s.h.writeRunFile(fmt.Sprintf("%s/items/%03d.%s", stepFilesDir(fr.St.ID, step), index, textutil.ContentExt(out)), out)
}

func (s flowServices) SaveOutput(rel, content string) (string, error) {
	return s.h.saveFlowOutput(s.root, rel, content)
}

func (s flowServices) Copy(text string) (bool, error) {
	if s.h.Clipboard == nil {
		return false, nil
	}
	if err := s.h.Clipboard(text); err != nil {
		return false, err
	}
	return true, nil
}

func (s flowServices) Finish(fr *flowRun, final, reason string) {
	h, root := s.h, s.root
	st := fr.Snapshot()
	_ = h.Store.SaveRun(store.Run{ID: st.ID, Workspace: root, Workflow: st.FlowID, Step: "flow", Agent: st.Agent, Model: st.Model, State: final, Reason: reason, Started: st.Started, Ended: st.Ended, Events: fr.Events(), Usage: st.Usage,
		Kind: "flow", Title: st.FlowName, Ask: flowAsk(st.Options.Inputs), Trigger: triggerTag(st.Options.Trigger), TriggerName: triggerName(st.Options.Trigger)})
	minutes, review, units := 0, 0, max(1, st.Passes*max(1, st.Items))
	if final == "done" {
		minutes = st.MinutesSaved * units
		review = min(minutes, st.ReviewMinutes*units)
	}
	_ = h.Store.Ledger(store.LedgerEntry{At: time.Now(), RunID: st.ID, Workspace: root, Workflow: "flow:" + st.FlowID, Step: "flow", Agent: st.Agent, Model: st.Model, State: final, Usage: st.Usage,
		MinutesSaved: minutes, MinutesEach: st.MinutesSaved, Units: units, MinutesFrom: st.MinutesFrom, ReviewMinutes: review})
	h.mu.Lock()
	delete(h.flowRuns, st.ID)
	h.mu.Unlock()
	h.saveDatasets(root, fr.Flow, st, final, reason) // what dashboards show (dashboards.go)
	go h.onFlowFinished(root, st)                    // flows that start after this one (triggers.go)
	h.backgroundDone(st, final, reason)              // dashruns.go
}

// --- ToolRunner

func (s flowServices) Tool(ctx context.Context, fr *flowRun, step, name, connector string, args map[string]any, timeout time.Duration, in flowrun.Input) (string, error) {
	if connector != "" {
		c, err := s.h.connectorFor(connector, name)
		if err != nil {
			return "", err
		}
		for k, v := range c.Fixed { // its configuration, as saved
			args[k] = v
		}
		ctx = context.WithValue(ctx, connectorKey{}, c.ID)
	}
	return s.h.flowTool(ctx, s.root, fr, step, name, args, timeout, flowInput{in.Text, in.File})
}

func (s flowServices) Command(ctx context.Context, fr *flowRun, step, command, stdin string) (string, error) {
	return s.h.flowCommand(ctx, s.root, fr, step, command, stdin)
}

func (s flowServices) SQL(ctx context.Context, f *flow.Flow, n *flow.Node, d flow.Data) (string, error) {
	return flowsql.Step(ctx, f, n, d)
}

// --- AgentRunner

func (s flowServices) Ask(ctx context.Context, fr *flowRun, step, prompt, model string) (string, store.Usage, error) {
	return s.h.flowAgent(ctx, s.root, fr, step, prompt, model)
}

func (s flowServices) StepPrompt(f *flow.Flow, n *flow.Node, d flow.Data, parents int) string {
	return s.h.aiStepPrompt(f, n, d, parents)
}

func (s flowServices) Suffix(f *flow.Flow, n *flow.Node, d flow.Data) string {
	return s.h.aiSuffix(f, n, d)
}

func (s flowServices) Skills(f *flow.Flow) string { return s.h.flowSkills(f) }

func (s flowServices) ToolArgs(ctx context.Context, fr *flowRun, n *flow.Node, request string, fixed map[string]any, d flow.Data) (map[string]any, string, store.Usage, error) {
	return s.h.aiToolArgs(ctx, s.root, fr, n, request, fixed, d)
}

func (s flowServices) Decide(ctx context.Context, fr *flowRun, n *flow.Node, d flow.Data, in string) ([]string, store.Usage, error) {
	return s.h.aiDecision(ctx, s.root, fr, n, d, in)
}

func (s flowServices) Context(ctx context.Context, fr *flowRun, n *flow.Node, d flow.Data, parents []string) (string, store.Usage, error) {
	return s.h.contextStep(ctx, s.root, fr, n, d, parents)
}

func (s flowServices) Improve(ctx context.Context, fr *flowRun, n *flow.Node, d flow.Data, parents int) (string, store.Usage, error) {
	return s.h.runImprove(ctx, s.root, fr, n, d, parents)
}

// --- Reviewer

func (s flowServices) Review(ctx context.Context, fr *flowRun, n *flow.Node, d flow.Data, item, out string) (string, error) {
	return s.h.reviewStep(ctx, s.root, fr, n, d, item, out)
}

// connectorKey: the connector a flow tool step runs (its credentials)
type connectorKey struct{}

// connectorFor: the connector a flow step names, which must run tool.
func (h *Hub) connectorFor(id, tool string) (Connector, error) {
	root, err := h.need()
	if err != nil {
		return Connector{}, err
	}
	list := h.loadConnectors(root)
	i := connectorIndex(list, id)
	if i < 0 {
		return Connector{}, fmt.Errorf("the connector %q is not in the project any more (Knowledge › Connectors)", id)
	}
	if list[i].Tool != tool {
		return Connector{}, fmt.Errorf("the connector %s runs the tool %s, not %s", list[i].Name, list[i].Tool, tool)
	}
	return list[i], nil
}

// saveFlowOutput writes an output inside the workspace.
func (h *Hub) saveFlowOutput(root, rel, content string) (string, error) {
	rel = strings.TrimSpace(rel)
	clean := filepath.Clean(filepath.FromSlash(rel))
	if rel == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%q is not a path inside the project", rel)
	}
	abs := filepath.Join(root, clean)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(clean), nil
}
