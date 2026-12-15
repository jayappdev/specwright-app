package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/core"
	"workflowstudio/internal/flow"
)

// Exit codes of a flow run. 1 (it could not start) and 2 (bad flags) are
// shared with the rest of the command.
const (
	exitFlowEnded  = 2 // the run failed, was stopped or was interrupted
	exitFlowReview = 3 // -approve stop: the run stopped at a review
)

// flowEnded tells whether a run's status is final.
func flowEnded(status string) bool {
	switch status {
	case "done", "failed", "stopped", "interrupted":
		return true
	}
	return false
}

// findFlow picks a saved flow by id, or else by name (any letter case).
func findFlow(h *core.Hub, want string) (flow.Summary, error) {
	list, err := h.Flows()
	if err != nil {
		return flow.Summary{}, err
	}
	var byName []flow.Summary
	for _, s := range list {
		if s.ID == want {
			return s, nil
		}
		if strings.EqualFold(s.Name, want) {
			byName = append(byName, s)
		}
	}
	switch len(byName) {
	case 1:
		return byName[0], nil
	case 0:
		return flow.Summary{}, fmt.Errorf("no flow %q in this workspace: run with -flows to list them", want)
	}
	ids := make([]string, len(byName))
	for i, s := range byName {
		ids[i] = s.ID
	}
	return flow.Summary{}, fmt.Errorf("%d flows are called %q: give one of their ids (%s)", len(byName), want, strings.Join(ids, ", "))
}

// listFlows prints the workspace's flows and what each one asks for.
func listFlows(h *core.Hub, w io.Writer) int {
	list, err := h.Flows()
	if err != nil {
		return fail(err)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	for _, s := range list {
		if s.Chat {
			continue // a Chatflow is chatted with, not run
		}
		fmt.Fprintf(w, "%-24s %s\n", s.ID, s.Name)
		f, err := h.LoadFlow(s.ID)
		if err != nil {
			continue
		}
		for _, in := range f.Inputs {
			req := ""
			if in.Required {
				req = ", required"
			}
			fmt.Fprintf(w, "  -input %s=…   (%s%s) %s\n", in.Name, in.Type, req, in.Label)
		}
	}
	return 0
}

// flowInputs turns -input name=value flags into a run's inputs. A value
// that starts with @ is read from that file ("@@" keeps a literal @).
func flowInputs(f *flow.Flow, args []string) (map[string]string, error) {
	known := map[string]bool{}
	for _, in := range f.Inputs {
		known[in.Name] = true
	}
	out := map[string]string{}
	for _, a := range args {
		name, v, ok := strings.Cut(a, "=")
		if !ok || !known[name] {
			var names []string
			for _, in := range f.Inputs {
				names = append(names, in.Name)
			}
			return nil, fmt.Errorf("-input %q: want <input>=<value> with an input of %s (%s)", a, f.Name, strings.Join(names, ", "))
		}
		switch {
		case strings.HasPrefix(v, "@@"):
			v = v[1:]
		case strings.HasPrefix(v, "@"):
			b, err := os.ReadFile(v[1:])
			if err != nil {
				return nil, fmt.Errorf("-input %s: %w", name, err)
			}
			v = string(b)
		}
		out[name] = v
	}
	return out, nil
}

// flowReview is the run's review setting: -review when given; otherwise
// none for unattended runs (-approve auto or stop) and the app's default
// (AI steps and marked steps) when someone answers on the terminal.
func flowReview(o *options) (string, error) {
	switch o.review {
	case "":
		if o.approve == "prompt" {
			return "ai", nil
		}
		return "none", nil
	case "none", "marked", "ai", "each":
		return o.review, nil
	}
	return "", fmt.Errorf("-review %q: want none, marked, ai or each", o.review)
}

// runFlow runs a saved flow to its end and prints what it made. It returns
// the process's exit code.
func runFlow(ctx context.Context, h *core.Hub, o *options, stdin *bufio.Reader, p *printer) int {
	sum, err := findFlow(h, o.flow)
	if err != nil {
		return fail(err)
	}
	f, err := h.LoadFlow(sum.ID)
	if err != nil {
		return fail(err)
	}
	inputs, err := flowInputs(f, o.inputs)
	if err != nil {
		return fail(err)
	}
	review, err := flowReview(o)
	if err != nil {
		return fail(err)
	}
	ro := core.FlowRunOptions{Inputs: inputs, Review: review, Model: o.model, TimeoutMinutes: o.timeout}
	if o.each != "" {
		name, split, _ := strings.Cut(o.each, ":")
		ro.ForEach = &core.ForEach{Input: name, Split: split}
		if ro.ForEach.Split == "" {
			ro.ForEach.Split = "lines"
		}
	}
	events, unsub := h.Bus.Subscribe(4096, nil)
	defer unsub()
	st, err := h.RunFlow(sum.ID, ro)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(os.Stderr, "run id %s\n", st.ID)
	steps := map[string]string{} // step id → status last printed
	for {
		select {
		case <-ctx.Done():
			p.flowResult(stopFlow(h, st))
			return exitFlowEnded
		case e, ok := <-events:
			if !ok {
				return fail(errors.New("event bus closed"))
			}
			if e.RunID != st.ID {
				continue
			}
			if e.Type == "flow.step" && !p.json {
				continue // flowSteps prints the steps
			}
			if e.Type != "flow.state" {
				p.print(e)
				continue
			}
			cur, err := h.FlowRun(st.ID)
			if err != nil {
				continue
			}
			st = cur
			p.flowSteps(st, steps)
			if st.Status == "review" && st.Review != nil {
				d, code := reviewDecision(o.approve, st, stdin)
				if code != 0 {
					p.flowResult(stopFlow(h, st))
					return code
				}
				if err := h.DecideFlow(st.ID, d); err != nil {
					fmt.Fprintln(os.Stderr, "headless:", err)
				}
			}
			if flowEnded(st.Status) {
				p.flowResult(st)
				if st.Status == "done" {
					return 0
				}
				return exitFlowEnded
			}
		}
	}
}

// stopFlow stops a run and waits (a few seconds at most) for its final
// state, which the run's own goroutine writes.
func stopFlow(h *core.Hub, st core.FlowRunState) core.FlowRunState {
	_ = h.StopFlowRun(st.ID)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cur, err := h.FlowRun(st.ID); err == nil {
			st = cur
			if flowEnded(st.Status) {
				break
			}
		}
	}
	return st
}

// reviewDecision answers a run waiting for review. A code other than 0
// means: stop the run and exit with it.
func reviewDecision(mode string, st core.FlowRunState, stdin *bufio.Reader) (core.FlowDecision, int) {
	r := st.Review
	switch mode {
	case "stop":
		fmt.Fprintf(os.Stderr, "headless: the run waits for a review of %q; stopping (-approve stop)\n", r.Title)
		return core.FlowDecision{}, exitFlowReview
	case "auto":
		if len(r.Choices) == 0 {
			return core.FlowDecision{Action: "continue"}, 0
		}
		if r.Suggested != "" { // a Decision the AI was unsure of: take its choice
			fmt.Fprintf(os.Stderr, "headless: %q: taking the AI's choice %q\n", r.Title, r.Suggested)
			return core.FlowDecision{Action: "choose", Branch: r.Suggested}, 0
		}
		fmt.Fprintf(os.Stderr, "headless: %q needs a person to choose a path; stopping\n", r.Title)
		return core.FlowDecision{}, exitFlowEnded
	}
	fmt.Fprintf(os.Stderr, "\n--- review: %s ---\n%s\n", r.Title, r.Output)
	for {
		if len(r.Choices) > 0 {
			for i, c := range r.Choices {
				mark := ""
				if c.ID == r.Suggested {
					mark = " (the AI's choice)"
				}
				fmt.Fprintf(os.Stderr, "  %d. %s%s\n", i+1, c.Label, mark)
			}
			fmt.Fprint(os.Stderr, "Choose a path by number, or [s]top: ")
		} else {
			fmt.Fprint(os.Stderr, "[c]ontinue, [n]o more reviews, or [s]top? ")
		}
		line, err := stdin.ReadString('\n')
		if err != nil {
			return core.FlowDecision{}, exitFlowEnded
		}
		line = strings.ToLower(strings.TrimSpace(line))
		if line == "s" || line == "stop" {
			return core.FlowDecision{}, exitFlowEnded
		}
		if len(r.Choices) > 0 {
			if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(r.Choices) {
				return core.FlowDecision{Action: "choose", Branch: r.Choices[n-1].ID}, 0
			}
			continue
		}
		switch line {
		case "c", "continue", "y", "yes":
			return core.FlowDecision{Action: "continue"}, 0
		case "n", "no-more-reviews":
			return core.FlowDecision{Action: "no-more-reviews"}, 0
		}
	}
}

// flowSteps prints each step once when it starts and once when it ends
// (text mode; JSON prints every state).
func (p *printer) flowSteps(st core.FlowRunState, seen map[string]string) {
	if p.json {
		b, _ := json.Marshal(map[string]any{"type": "flow.state", "runId": st.ID, "state": st})
		fmt.Println(string(b))
		return
	}
	for _, s := range st.Steps {
		if seen[s.ID] == s.Status || s.Status == "pending" {
			continue
		}
		seen[s.ID] = s.Status
		line := fmt.Sprintf("%s  %-10s %s", time.Now().Format(time.TimeOnly), s.Status, s.Title)
		if s.Iterations > 0 {
			line += fmt.Sprintf(" (%d/%d)", s.Iteration, s.Iterations)
		}
		if s.Status == "done" || s.Status == "failed" {
			line += fmt.Sprintf(" · %.1fs", float64(s.DurationMS)/1000)
		}
		if s.Error != "" {
			line += ": " + s.Error
		}
		fmt.Println(line)
	}
}

// flowResult prints how the run ended: in JSON, one last line with the
// whole state; in text, the outputs and the status.
func (p *printer) flowResult(st core.FlowRunState) {
	if p.json {
		b, _ := json.Marshal(map[string]any{"type": "flow.result", "runId": st.ID, "status": st.Status, "error": st.Error, "state": st})
		fmt.Println(string(b))
		return
	}
	for _, out := range st.Outputs {
		fmt.Printf("\n=== %s ===\n%s\n", out.Title, strings.TrimRight(out.Content, "\n"))
		for _, s := range out.Saved {
			fmt.Printf("(saved to %s)\n", s)
		}
	}
	msg := fmt.Sprintf("\nflow %s: %s", st.FlowName, st.Status)
	if st.Error != "" {
		msg += ": " + st.Error
	}
	fmt.Println(msg)
}
