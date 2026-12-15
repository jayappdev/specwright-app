package core

// A flow as a step: a tool step that runs the built-in "Run a flow"
// (builtin:run_flow) starts another of the project's flows with inputs,
// waits for it and passes its outputs on, so a finished flow is reused as a
// building block. The sub-run is an ordinary run (in Runs and Run History,
// tagged "from a flow step"); its commands and outward calls need their own
// approvals, and it never pauses for review. A flow cannot call itself,
// directly or through others, and calls nest at most maxSubflowDepth deep.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/extension"
)

// maxSubflowDepth: flows calling flows, at most this many levels.
const maxSubflowDepth = 4

// subflowInputPrefix marks a step argument that fills one input of the
// called flow ("input.who": "{{inputs.name}}"): each is a plain text
// field in the designer, so a value never has to be written into JSON.
const subflowInputPrefix = "input."

// runFlowStepTool is "Run a flow" as the designer lists it.
func runFlowStepTool() extension.Extension {
	return extension.Extension{Name: BuiltinPrefix + RunFlowTool, Kind: "builtin", Scope: "builtin", Status: "tested", Approved: true, Lang: "flows",
		Desc: "Run a flow: Runs another of this project's flows as this step, with inputs, and pass its outputs on (one output as it is; several as a JSON object by title).",
		Params: []extension.Param{
			{Name: "flow_id", Type: "string", Required: true, Desc: "The flow to run"},
			{Name: "inputs", Type: "object", Desc: "Its inputs by name, as JSON (or one field per input)"},
		},
		Secrets: []extension.Secret{}, Perms: []string{"runs a flow"}}
}

// subflowStep runs the step's flow for parent fr and returns its outputs.
func (h *Hub) subflowStep(ctx context.Context, fr *flowRun, step string, args map[string]any, timeout time.Duration) extension.RunResult {
	start := time.Now()
	fail := func(err error) extension.RunResult {
		return extension.RunResult{Error: err.Error(), ExitCode: 1, DurationMS: time.Since(start).Milliseconds(), Command: BuiltinPrefix + RunFlowTool}
	}
	flowID, _ := args["flow_id"].(string)
	flowID = strings.TrimSpace(flowID)
	if flowID == "" {
		return fail(errors.New("choose the flow to run (flow_id)"))
	}
	inputs, err := subflowInputs(args)
	if err != nil {
		return fail(err)
	}
	parent := fr.Snapshot()
	var chain []string
	if t := parent.Options.Trigger; t != nil {
		chain = append(chain, t.Chain...)
	}
	if fr.Flow != nil {
		chain = append(chain, fr.Flow.ID)
	}
	if slices.Contains(chain, flowID) {
		return fail(fmt.Errorf("the flow %s would call itself (%s → %s)", flowID, strings.Join(chain, " → "), flowID))
	}
	if len(chain) > maxSubflowDepth {
		return fail(fmt.Errorf("flows call flows %d levels deep here; at most %d are allowed", len(chain), maxSubflowDepth))
	}
	name := parent.FlowName
	if name == "" {
		name = parent.FlowID
	}
	o := FlowRunOptions{Inputs: inputs, Review: "none",
		Trigger: &RunTrigger{Kind: "step", ID: parent.ID, Name: fmt.Sprintf("the flow %s (step %s)", name, strings.TrimSuffix(step, "-out")), Chain: chain}}
	st, err := h.RunFlow(flowID, o)
	if err != nil {
		return fail(err)
	}
	if timeout <= 0 {
		timeout = time.Hour
	}
	deadline := time.Now().Add(timeout)
	for {
		cur, err := h.FlowRun(st.ID)
		if err == nil && !slicesContains(flowLive, cur.Status) {
			return subflowResult(cur, start)
		}
		select {
		case <-ctx.Done():
			_ = h.StopFlowRun(st.ID)
			return fail(fmt.Errorf("stopped; the flow's run %s was stopped too", st.ID))
		case <-time.After(200 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			_ = h.StopFlowRun(st.ID)
			return fail(fmt.Errorf("the flow %s did not finish within %s; its run %s was stopped", flowID, timeout, st.ID))
		}
	}
}

// subflowInputs reads the called flow's inputs: the "inputs" object, then
// one "input.<name>" argument per input (which wins).
func subflowInputs(args map[string]any) (map[string]string, error) {
	out := map[string]string{}
	switch in := args["inputs"].(type) {
	case map[string]any:
		for k, v := range in {
			out[k] = textValue(v)
		}
	case string:
		if s := strings.TrimSpace(in); s != "" {
			var m map[string]any
			if err := json.Unmarshal([]byte(s), &m); err != nil {
				return nil, fmt.Errorf("inputs must be a JSON object: %v", err)
			}
			for k, v := range m {
				out[k] = textValue(v)
			}
		}
	}
	for k, v := range args {
		if n, ok := strings.CutPrefix(k, subflowInputPrefix); ok && n != "" {
			out[n] = textValue(v)
		}
	}
	return out, nil
}

// textValue is an input value as the text a flow input holds (JSON for
// lists and objects).
func textValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprint(v)
}

// subflowResult is the step's output: the called flow's only output as it
// is, or its outputs as one JSON object by title (JSON outputs as JSON).
func subflowResult(st FlowRunState, start time.Time) extension.RunResult {
	res := extension.RunResult{DurationMS: time.Since(start).Milliseconds(), Command: BuiltinPrefix + RunFlowTool + " " + st.FlowID}
	if st.Status != "done" {
		res.ExitCode = 1
		res.Error = fmt.Sprintf("the flow %s ended %s (run %s)", textOr(st.FlowName, st.FlowID), st.Status, st.ID)
		if st.Error != "" {
			res.Error += ": " + st.Error
		}
		return res
	}
	res.OK = true
	switch len(st.Outputs) {
	case 0:
		res.Output = ""
	case 1:
		res.Output = st.Outputs[0].Content
	default:
		obj := map[string]any{}
		for _, o := range st.Outputs {
			k := textOr(o.Title, o.Node)
			if _, dup := obj[k]; dup {
				k += " (" + o.Node + ")"
			}
			var v any = o.Content
			if o.Format == "json" {
				var j any
				if json.Unmarshal([]byte(o.Content), &j) == nil {
					v = j
				}
			}
			obj[k] = v
		}
		b, _ := json.MarshalIndent(obj, "", "  ")
		res.Output = string(b)
	}
	return res
}

func textOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
