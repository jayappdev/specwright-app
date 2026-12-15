package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// RunFlowTests runs a saved flow's tests (flow.FlowTest) with the dry run:
// no tools, no network and no AI.
func (h *Hub) RunFlowTests(id string) ([]flow.TestResult, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	f, err := flow.Load(root, id)
	if err != nil {
		return nil, err
	}
	return flow.RunTests(f, flow.DryTools(h.flowTools())), nil
}

// TryFlowTests runs the tests of a flow as it is being edited (not saved).
func (h *Hub) TryFlowTests(f flow.Flow) []flow.TestResult {
	return flow.RunTests(&f, flow.DryTools(h.flowTools()))
}

// KeepRunAsTest saves a finished run of a flow as one of its tests: the
// run's inputs (not secret ones), what its tool and AI steps returned, as
// the results they stand in with, and what its outputs gave, as what they
// must give again. A later change that breaks the flow's own logic (a
// transform, a template, the wiring) then fails the test.
func (h *Hub) KeepRunAsTest(runID, name string) (FlowState, error) {
	root, err := h.need()
	if err != nil {
		return FlowState{}, err
	}
	st, err := h.FlowRun(runID)
	if err != nil {
		return FlowState{}, err
	}
	if st.Status != "done" {
		return FlowState{}, errors.New("only a run that finished can be kept as a test")
	}
	f, err := flow.Load(root, st.FlowID)
	if err != nil {
		return FlowState{}, err
	}
	t := runAsTest(root, f, st)
	t.ID = flow.NewTestID(f)
	t.Name = textutil.FirstNonEmpty(strings.TrimSpace(name), "Run of "+st.Started.Format("Jan 2 15:04"))
	f.Tests = append(f.Tests, t)
	return h.SaveFlow(*f)
}

// runAsTest builds the test KeepRunAsTest saves.
func runAsTest(root string, f *flow.Flow, st FlowRunState) flow.FlowTest {
	t := flow.FlowTest{Test: flow.DryTest{Inputs: map[string]string{}, Mocks: map[string]any{}}}
	for _, in := range f.Inputs {
		if v, ok := st.Options.Inputs[in.Name]; ok && in.Type != "secret" {
			t.Test.Inputs[in.Name] = v
		}
	}
	full := func(s FlowStepState) string { // the whole output, not the screen's shortened copy
		if s.Truncated && s.OutputFile != "" {
			if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(s.OutputFile))); err == nil {
				return string(b)
			}
		}
		return s.Output
	}
	for _, s := range st.Steps {
		n := f.Node(s.ID)
		if n == nil || s.Status != "done" {
			continue
		}
		out := full(s)
		switch {
		case flow.StandsIn(*n):
			t.Test.Mocks[s.ID] = out
		case n.Type == "output" && strings.TrimSpace(out) != "":
			t.Test.Expect = append(t.Test.Expect, expectFor(s.ID, out))
		}
	}
	return t
}

// expectFor is what an output that gave out must give again: not empty,
// and the same top-level fields (JSON) or the same first line (text).
func expectFor(step, out string) flow.DryExpect {
	e := flow.DryExpect{Step: step, NotEmpty: true}
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &obj) == nil && len(obj) > 0 {
		for k := range obj {
			e.Fields = append(e.Fields, k)
		}
		sort.Strings(e.Fields)
		if len(e.Fields) > 8 {
			e.Fields = e.Fields[:8]
		}
		return e
	}
	if line := strings.TrimSpace(textutil.FirstLine(strings.TrimSpace(out))); line != "" {
		e.Contains = []string{strings.TrimSuffix(textutil.Clip(line, 80), "…")} // a part of it, without the cut mark
	}
	return e
}

// testsNote is the line a save adds about the flow's tests.
func testsNote(rs []flow.TestResult) string {
	if len(rs) == 0 {
		return ""
	}
	return fmt.Sprintf("Tests: %s.", flow.TestsSummary(rs))
}
