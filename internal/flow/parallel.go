package flow

import "strings"

// MaxParallel is the most loop items that run at once: each may start an
// AI call or a tool process, and the agent CLIs and the machine slow down
// (or the provider rate-limits) well before more would help.
const MaxParallel = 8

// ParallelOf is how many items loop n runs at once.
func ParallelOf(n Node) int { return max(1, min(n.Parallel, MaxParallel)) }

// SerialReason says why the steps body (inside a loop) must run one item
// at a time even when the loop asks for more, or "" when they need not: a
// step that asks a person something, an Improve step (its paired tool's
// result is kept per step, not per item), and a loop inside the loop (its
// gathered results are kept per Gather step).
func (f *Flow) SerialReason(body []string) string {
	for _, id := range body {
		n := f.Node(id)
		if n == nil {
			continue
		}
		name := label(*n)
		switch {
		case n.Review:
			return name + " pauses for review"
		case n.Type == "improve":
			return name + " is an Improve step"
		case n.Type == "loop":
			return name + " is a loop inside the loop"
		case n.Type == "decision" && AIDecides(*n) && (n.Unsure == "" || n.Unsure == "ask"):
			return name + " asks you when the AI is unsure"
		case n.Type == "tool" && strings.HasSuffix(n.Tool, "ask_user"):
			return name + " asks you a question"
		}
	}
	return ""
}

// checkParallel: a loop's Parallel setting.
func (c *validator) checkParallel(n Node) {
	if n.Parallel == 0 {
		return
	}
	if n.Type != "loop" {
		c.add(n.ID, "warning", "%s: only a Loop runs items at once.", label(n))
		return
	}
	if n.Parallel < 1 || n.Parallel > MaxParallel {
		c.add(n.ID, "error", "%s: items at once must be between 1 and %d.", label(n), MaxParallel)
		return
	}
	if n.Parallel > 1 {
		if why := c.f.SerialReason(c.loops.Body(mustOrder(c.f), n.ID)); why != "" {
			c.add(n.ID, "warning", "%s runs one item at a time: %s.", label(n), why)
		}
	}
}

// mustOrder is the flow's run order, or its steps as listed when it has a
// cycle (Validate reports that on its own).
func mustOrder(f *Flow) []string {
	if o, err := f.Order(); err == nil {
		return o
	}
	ids := make([]string, len(f.Nodes))
	for i, n := range f.Nodes {
		ids[i] = n.ID
	}
	return ids
}
