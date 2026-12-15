package core

// "watch" triggers (flow.Watch): every few minutes a read-only tool is run
// and the flow starts when its answer shows new items or a changed value.
// A check runs in the background, one at a time per trigger; its findings
// (the item keys seen, the last value) are kept in the trigger's state, so
// a restart does not fire again for what was already there. The first
// check only remembers what is there.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// watchCallTimeout bounds one check's tool call.
const watchCallTimeout = 90 * time.Second

// watchDue says whether a watch trigger should be checked now, and sets
// its next check (ts.mu held).
func (ts *triggerStore) watchDue(key string, t flow.Trigger, now time.Time) (due, changed bool) {
	s := ts.get(key)
	if s.Hash != t.Hash() { // new, or its settings changed: check now, from scratch
		*s = TriggerState{Hash: t.Hash(), Since: now, Secrets: s.Secrets, NextRun: now}
		changed = true
	}
	if !t.Enabled || now.Before(s.NextRun) {
		return false, changed
	}
	s.NextRun = now.Add(time.Duration(max(t.Watch.Every, flow.WatchMinEvery)) * time.Minute)
	if ts.checking == nil {
		ts.checking = map[string]bool{}
	}
	if ts.checking[key] {
		return false, true
	}
	ts.checking[key] = true
	return true, true
}

// checkWatch runs one check of a watch trigger and starts the runs it
// calls for.
func (h *Hub) checkWatch(root string, f *flow.Flow, t flow.Trigger) {
	ts := h.triggers(root)
	key := trigKey(f.ID, t.ID)
	defer func() {
		ts.mu.Lock()
		delete(ts.checking, key)
		ts.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(h.ctx, watchCallTimeout+30*time.Second)
	defer cancel()
	out, err := h.watchCall(ctx, root, t.Watch)
	now := triggerNow()
	ts.mu.Lock()
	s := ts.current(key, t, now)
	first := s.Checked.IsZero()
	prev := s.Value
	var res flow.WatchResult
	if err == nil {
		res, err = t.Watch.Look(out, s.Seen, s.Value, first)
	}
	s.Checked = now
	if err != nil {
		s.LastError = "the last check failed: " + err.Error()
	} else {
		s.LastError = ""
		if t.Watch.Mode == "items" {
			s.Seen = res.Seen
		} else {
			s.Value = res.Value
		}
	}
	_ = ts.save()
	ts.mu.Unlock()
	name := textutil.FirstNonEmpty(t.Name, t.ID)
	if err != nil {
		h.Bus.Publish(bus.Event{Type: "trigger.watch", Summary: fmt.Sprintf("%s: %s: check failed: %v", f.Name, name, err), Data: map[string]any{"flow": f.ID, "trigger": t.ID, "error": err.Error()}})
		return
	}
	switch {
	case res.Baseline:
		what := fmt.Sprintf("%d items", len(res.Seen))
		if t.Watch.Mode == "value" {
			what = "the value " + clipText(res.Value, 80)
		}
		h.Bus.Publish(bus.Event{Type: "trigger.watch", Summary: fmt.Sprintf("%s: %s: first check, remembering %s", f.Name, name, what), Data: map[string]any{"flow": f.ID, "trigger": t.ID}})
	case t.Watch.Mode == "value" && res.Changed:
		h.startTriggered(root, f, t, "the value changed", map[string]string{"value": res.Value, "previous": prev}, nil, 0)
	case t.Watch.Mode == "items" && len(res.Items) > 0 && t.Watch.Each:
		for i, it := range res.Items {
			if i == flow.WatchMaxRuns {
				h.Bus.Publish(bus.Event{Type: "trigger.watch", Summary: fmt.Sprintf("%s: %s: %d more new items not started (at most %d runs a check)", f.Name, name, len(res.Items)-i, flow.WatchMaxRuns),
					Data: map[string]any{"flow": f.ID, "trigger": t.ID}})
				break
			}
			h.startTriggered(root, f, t, "new item "+clipText(it.Key, 60), map[string]string{"item": it.JSON, "key": it.Key, "items": "[" + it.JSON + "]", "count": "1"}, nil, 0)
		}
	case t.Watch.Mode == "items" && len(res.Items) > 0:
		parts := make([]string, len(res.Items))
		keys := make([]string, len(res.Items))
		for i, it := range res.Items {
			parts[i], keys[i] = it.JSON, it.Key
		}
		h.startTriggered(root, f, t, fmt.Sprintf("%d new item%s", len(res.Items), plural(len(res.Items))), map[string]string{"items": "[" + strings.Join(parts, ",") + "]", "item": parts[0], "key": strings.Join(keys, ", "), "count": strconv.Itoa(len(res.Items))}, nil, 0)
	}
}

// watchCall runs a watch's tool and returns its answer. Only tools that
// read may be used: a built-in must be read-only (or an HTTP GET), a
// project tool must be approved.
func (h *Hub) watchCall(ctx context.Context, root string, w *flow.Watch) (string, error) {
	args := map[string]any{}
	for k, v := range w.Args {
		args[k] = v
	}
	if IsBuiltinTool(w.Tool) {
		bare := strings.TrimPrefix(w.Tool, BuiltinPrefix)
		t, ok := builtin.Find(bare)
		if !ok {
			return "", fmt.Errorf("there is no built-in tool %s", bare)
		}
		if out, what := builtin.SendsOut(bare, args); out {
			return "", fmt.Errorf("a watch only reads; %s would send data out (%s)", bare, what)
		}
		if !t.ReadOnly && bare != "http_request" && bare != "http_batch" {
			return "", fmt.Errorf("a watch only reads; %s can change things", bare)
		}
		e, err := h.flowBuiltin(w.Tool)
		if err != nil {
			return "", err
		}
		res := h.runFlowBuiltin(ctx, e, args, watchCallTimeout)
		if !res.OK {
			return "", errors.New(textutil.FirstNonEmpty(res.Error, "the tool failed"))
		}
		return res.Output, nil
	}
	var e *extension.Extension
	for _, x := range h.Callable() {
		if x.Name == w.Tool {
			x := x
			e = &x
		}
	}
	if e == nil {
		return "", fmt.Errorf("the tool %s is not available or not approved", w.Tool)
	}
	checked, probs := extension.CheckArgs(*e, args)
	if len(probs) > 0 {
		return "", fmt.Errorf("the arguments do not fit %s: %s", w.Tool, strings.Join(probs, "; "))
	}
	secrets, err := h.ResolveSecrets(ctx, *e)
	if err != nil {
		return "", fmt.Errorf("credentials: %v", err)
	}
	res := extension.Exec(ctx, root, *e, checked, secrets, h.Env(), watchCallTimeout)
	if !res.OK {
		msg := textutil.FirstNonEmpty(res.Error, lastLinesOf(res.Output, 3), fmt.Sprintf("exit code %d", res.ExitCode))
		return "", errors.New(msg)
	}
	return res.Output, nil
}

func lastLinesOf(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
