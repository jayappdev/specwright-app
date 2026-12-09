package core

// Flow runs: executing a run — passes, items, the node graph, loops and
// per-step timeouts. The run API and state types are in flowrun.go.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"codegen/internal/flow"
	"codegen/internal/flowrun"
	"codegen/internal/store"
)

func (h *Hub) execFlow(ctx context.Context, root string, fr *flowRun) {
	defer close(fr.Done)
	defer fr.Cancel()
	o := fr.St.Options
	final, reason := "done", ""
	defer func() {
		fr.Update(func(st *FlowRunState) {
			st.Status, st.Error, st.Ended, st.Review = final, reason, time.Now(), nil
			st.Usage.DurationMS = time.Since(st.Started).Milliseconds()
		})
		st := fr.Snapshot()
		h.flowPublish(fr, "run.usage", fmt.Sprintf("Usage: %d in · %d out · %d tools · %d AI calls", st.Usage.InputTokens, st.Usage.OutputTokens, st.Usage.ToolCalls, st.Usage.ModelCalls),
			map[string]any{"input_tokens": st.Usage.InputTokens, "output_tokens": st.Usage.OutputTokens, "cost_usd": st.Usage.CostUSD, "premium_requests": st.Usage.PremiumRequests, "tool_calls": st.Usage.ToolCalls})
		h.flowState(fr)
		h.flowPublish(fr, "run.end", "Flow "+final, map[string]any{"state": final, "reason": reason})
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
		go h.onFlowFinished(root, st) // flows that start after this one (triggers.go)
	}()

	if !o.StartAt.IsZero() && time.Until(o.StartAt) > 0 {
		fr.Update(func(st *FlowRunState) { st.Status = "scheduled" })
		h.flowState(fr)
		h.flowPublish(fr, "flow.scheduled", "Starts at "+o.StartAt.Local().Format("15:04, Jan 2"), nil)
		select {
		case <-time.After(time.Until(o.StartAt)):
		case <-ctx.Done():
			final, reason = "stopped", "stopped before it started"
			return
		case d := <-fr.Decide:
			if d.Action == "stop" {
				final, reason = "stopped", "stopped before it started"
				return
			}
		}
		fr.Update(func(st *FlowRunState) { st.Status = "running" })
	}
	if err := h.promptSecrets(ctx, fr); err != nil {
		final, reason = "failed", err.Error()
		return
	}
	o = fr.St.Options

	items, err := flowItems(o)
	if err != nil {
		final, reason = "failed", err.Error()
		return
	}
	passes := max(1, min(o.Repeat, 50))
	fr.Update(func(st *FlowRunState) { st.Passes, st.Items = passes, len(items) })
	failed := false
	for pass := 1; pass <= passes; pass++ {
		for i, item := range items {
			inputs := o.Values()
			label := ""
			if item != nil {
				inputs[o.ForEach.Input] = *item
				label = strings.TrimSpace(*item)
				if len(label) > 60 {
					label = label[:60] + "…"
				}
			}
			fr.Update(func(st *FlowRunState) {
				st.Pass, st.Item, st.ItemLabel, st.Status = pass, i+1, label, "running"
				st.Steps = stepStates(fr.Flow)
			})
			if passes > 1 || len(items) > 1 {
				h.flowPublish(fr, "flow.pass", passLabel(pass, passes, i+1, len(items), label), nil)
			}
			h.flowState(fr)
			err := h.execPass(ctx, root, fr, inputs, label)
			if errors.Is(err, errFlowStopped) {
				final, reason = "stopped", "stopped by you"
				return
			}
			if ctx.Err() != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					final, reason = "failed", fmt.Sprintf("the run took longer than %d minutes", o.TimeoutMinutes)
				} else {
					final, reason = "stopped", "stopped by you"
				}
				return
			}
			if err != nil {
				failed = true
				reason = err.Error()
			}
		}
	}
	if failed {
		final = "failed"
	}
}

func passLabel(pass, passes, item, items int, label string) string {
	var parts []string
	if passes > 1 {
		parts = append(parts, fmt.Sprintf("run %d of %d", pass, passes))
	}
	if items > 1 {
		parts = append(parts, fmt.Sprintf("item %d of %d", item, items))
	}
	s := strings.Join(parts, " · ")
	if label != "" {
		s += ": " + label
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// flowItems expands "run once per item"; one nil item means a single run.
func flowItems(o FlowRunOptions) ([]*string, error) {
	fe := o.ForEach
	if fe == nil || fe.Input == "" {
		return []*string{nil}, nil
	}
	src := o.Inputs[fe.Input]
	var raw []string
	switch fe.Split {
	case "json":
		var arr []any
		if err := json.Unmarshal([]byte(strings.TrimSpace(src)), &arr); err != nil {
			return nil, fmt.Errorf("%s is not a JSON array: %v", fe.Input, err)
		}
		for _, v := range arr {
			if s, ok := v.(string); ok {
				raw = append(raw, s)
			} else {
				b, _ := json.Marshal(v)
				raw = append(raw, string(b))
			}
		}
	case "csv":
		rows, err := flow.Transform(flow.Node{Op: "csv-to-json"}, src, flow.Data{})
		if err != nil {
			return nil, err
		}
		var arr []map[string]any
		_ = json.Unmarshal([]byte(rows), &arr)
		for _, r := range arr {
			b, _ := json.Marshal(r)
			raw = append(raw, string(b))
		}
	default:
		for _, l := range strings.Split(src, "\n") {
			if strings.TrimSpace(l) != "" {
				raw = append(raw, strings.TrimRight(l, "\r"))
			}
		}
	}
	var re *regexp.Regexp
	if fe.Filter != "" {
		re = regexp.MustCompile(fe.Filter)
	}
	limit := fe.Max
	if limit <= 0 {
		limit = 100
	}
	var out []*string
	for i := range raw {
		if re != nil && !re.MatchString(raw[i]) {
			continue
		}
		out = append(out, &raw[i])
		if len(out) == limit {
			break
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no items in %s%s", fe.Input, map[bool]string{true: " match the filter", false: ""}[re != nil])
	}
	return out, nil
}

func (h *Hub) execPass(ctx context.Context, root string, fr *flowRun, inputs map[string]string, item string) error {
	f := fr.Flow
	order, err := f.Order()
	if err != nil {
		return err
	}
	li, _ := f.Loops()
	d := flow.Data{Inputs: inputs, Steps: map[string]string{}, Context: h.flowContext(f), Skills: h.flowSkills(f), Flow: f.Name,
		Files: map[string]string{}, Branches: map[string][]string{}, Env: flowEnv(f, fr.St.Options), Secrets: fr.RefSecrets}
	stopped := false
	return flowrun.Walk(ctx, runHost{h, root}, fr, order, li, &d, map[string]string{}, item, &stopped)
}

// runFlowStep runs one step and records its state.
func (h *Hub) runFlowStep(ctx context.Context, root string, fr *flowRun, n *flow.Node, d flow.Data, item string) (string, error) {
	start := time.Now()
	fr.Update(func(st *FlowRunState) {
		s := fr.Step(n.ID)
		s.Status, s.Started, s.Error, s.Attempts = "running", start, "", s.Attempts+1
		if d.ItemCount > 0 {
			s.Iteration, s.Iterations = d.ItemIndex, d.ItemCount
		}
	})
	h.flowState(fr)
	h.flowPublish(fr, "flow.step", "Running "+firstNonEmpty(n.Title, n.ID), map[string]any{"_step": n.ID, "node": n.ID, "kind": n.Type, "status": "running"})
	out, u, err := h.execStep(ctx, root, fr, n, d, item)
	// secret values never travel on: not to AI steps, files, outputs or the screen
	out = h.Store.Redactor().String(out)
	if err != nil {
		err = errors.New(h.Store.Redactor().String(err.Error()))
	}
	fr.Update(func(st *FlowRunState) {
		s := fr.Step(n.ID)
		s.Ended, s.DurationMS = time.Now(), time.Since(start).Milliseconds()
		s.Usage.Add(u)
		st.Usage.Add(u)
		if err != nil {
			s.Status, s.Error = "failed", err.Error()
		} else {
			s.Status = "done"
		}
		s.Output, s.Truncated = clip(out)
	})
	summary := firstNonEmpty(n.Title, n.ID) + " done"
	if err != nil {
		summary = firstNonEmpty(n.Title, n.ID) + " failed: " + err.Error()
	}
	h.flowPublish(fr, "flow.step", summary, map[string]any{"_step": n.ID, "node": n.ID, "kind": n.Type, "status": map[bool]string{true: "failed", false: "done"}[err != nil], "duration_ms": time.Since(start).Milliseconds()})
	h.flowState(fr)
	return out, err
}

func stepTimeout(o FlowRunOptions, n *flow.Node) time.Duration {
	if n.Type == "tool" && n.Tool == BuiltinPrefix+"ask_user" {
		return 25 * time.Hour // a person's time: ask_user has its own timeout_seconds (at most a day)
	}
	if o.StepTimeoutSeconds > 0 {
		return time.Duration(o.StepTimeoutSeconds) * time.Second
	}
	if n.Type == "ai" || (n.Type == "transform" && n.Op == "ai") || (n.Type == "tool" && strings.TrimSpace(n.Instruction) != "") {
		return 10 * time.Minute // includes the agent's investigation
	}
	return 2 * time.Minute
}

// toolRunTimeout is how long the tool itself may run.
func toolRunTimeout(o FlowRunOptions) time.Duration {
	if o.StepTimeoutSeconds > 0 {
		return time.Duration(o.StepTimeoutSeconds) * time.Second
	}
	return 2 * time.Minute
}

// runHost is the Hub as the flow walk's host (flowrun.Host), for a run in
// project root.
type runHost struct {
	h    *Hub
	root string
}

func (x runHost) RunStep(ctx context.Context, fr *flowRun, n *flow.Node, d flow.Data, item string) (string, error) {
	return x.h.runFlowStep(ctx, x.root, fr, n, d, item)
}

func (x runHost) Review(ctx context.Context, fr *flowRun, n *flow.Node, d flow.Data, item, out string) (string, error) {
	return x.h.reviewStep(ctx, x.root, fr, n, d, item, out)
}

func (x runHost) State(fr *flowRun) { x.h.flowState(fr) }

func (x runHost) Publish(fr *flowRun, typ, summary string, data map[string]any) {
	x.h.flowPublish(fr, typ, summary, data)
}

func (x runHost) OutputFile(fr *flowRun, step, out string) string {
	return x.h.flowOutputFile(fr, step, out)
}

func (x runHost) ItemFile(fr *flowRun, step string, index int, out string) {
	_, _ = x.h.writeRunFile(fmt.Sprintf("%s/items/%03d.%s", stepFilesDir(fr.St.ID, step), index, contentExt(out)), out)
}

func (x runHost) Redact(s string) string { return x.h.Store.Redactor().String(s) }
