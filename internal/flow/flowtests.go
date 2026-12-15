package flow

import (
	"fmt"
	"slices"
	"strings"
)

// FlowTest is a saved try of a flow: sample inputs, the results its tool
// and AI steps stand in with (so it needs no tools, no network and no AI),
// and what its steps' results must look like. A change to a prompt, a
// transform or the wiring that breaks what used to work then shows up when
// the flow is saved, in the designer and in CI (headless -test), before a
// real run.
type FlowTest struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Test DryTest `json:"test"`
}

// TestResult is how one saved test went.
type TestResult struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Result DryResult `json:"result"`
}

// RunTests runs f's saved tests with the dry run.
func RunTests(f *Flow, tools map[string]DryTool) []TestResult {
	out := make([]TestResult, 0, len(f.Tests))
	for _, t := range f.Tests {
		out = append(out, TestResult{ID: t.ID, Name: t.Name, Result: DryRunFlow(f, t.Test, tools)})
	}
	return out
}

// TestsSummary is a short line on results: "2 of 3 tests pass; Weekly
// report: Report contains "total"".
func TestsSummary(rs []TestResult) string {
	pass := 0
	var bad []string
	for _, r := range rs {
		if r.Result.OK {
			pass++
			continue
		}
		var why []string
		for _, c := range r.Result.Checks {
			if !c.OK {
				why = append(why, strings.TrimSpace(c.Label+" "+parenthesise(c.Note)))
			}
		}
		bad = append(bad, r.Name+": "+strings.Join(why, "; "))
	}
	s := fmt.Sprintf("%d of %d test%s pass", pass, len(rs), map[bool]string{true: "", false: "s"}[len(rs) == 1])
	if len(rs) == 1 {
		s = map[bool]string{true: "The test passes", false: "The test fails"}[pass == 1]
	}
	if len(bad) > 0 {
		s += ". " + strings.Join(bad, ". ")
	}
	return s
}

func parenthesise(s string) string {
	if s == "" {
		return ""
	}
	return "(" + s + ")"
}

// checkTests: saved tests name steps and inputs the flow has.
func (c *validator) checkTests() {
	seen := map[string]bool{}
	for _, t := range c.f.Tests {
		name := firstNonEmptyStr(t.Name, t.ID)
		if seen[t.ID] || t.ID == "" {
			c.add("", "error", "Test %q needs an id of its own.", name)
		}
		seen[t.ID] = true
		for id := range t.Test.Mocks {
			if c.f.Node(id) == nil {
				c.add("", "warning", "Test %q gives a result for %q, which is not a step of this flow any more.", name, id)
			}
		}
		for _, e := range t.Test.Expect {
			if c.f.Node(e.Step) == nil {
				c.add("", "warning", "Test %q checks %q, which is not a step of this flow any more.", name, e.Step)
			}
		}
	}
}

// DryTools is what a dry run needs to know about tools.
func DryTools(tools []ToolInfo) map[string]DryTool {
	out := make(map[string]DryTool, len(tools))
	for _, t := range tools {
		dt := DryTool{Output: t.Output, OutputBy: t.OutputBy}
		for _, p := range t.Params {
			if p.Required {
				dt.Required = append(dt.Required, p.Name)
			}
		}
		out[t.Name] = dt
	}
	return out
}

// StandsIn reports whether a dry run uses a test's result for n instead of
// running it (the steps that reach outside the flow or ask the AI).
func StandsIn(n Node) bool {
	switch n.Type {
	case "tool", "ai":
		return true
	case "improve":
		return ImprovePair(n) != "before"
	case "transform":
		return n.Op == "ai" || n.Op == "command"
	}
	return false
}

// NewTestID is an id for another test of f.
func NewTestID(f *Flow) string {
	for i := len(f.Tests) + 1; ; i++ {
		id := fmt.Sprintf("test-%d", i)
		if !slices.ContainsFunc(f.Tests, func(t FlowTest) bool { return t.ID == id }) {
			return id
		}
	}
}
