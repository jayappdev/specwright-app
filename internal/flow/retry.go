package flow

import (
	"strings"
	"time"
)

// Limits on a step's retries: a flow that retries forever looks hung, and
// a long wait is better done by a scheduled run.
const (
	MaxStepRetries        = 5
	DefaultStepRetryDelay = 2  // seconds before the first retry
	MaxStepRetryDelay     = 60 // seconds; also the cap of each doubled wait
)

// CanRetry reports whether a step of n's kind may be run again or carried
// past when it fails: the steps that call something outside the flow
// (a tool, the AI, files for a context pack). The other kinds fail the
// same way every time, so trying again would only waste time.
func CanRetry(n Node) bool {
	switch n.Type {
	case "tool", "ai", "context":
		return true
	case "decision":
		return n.Decide == "ai"
	}
	return false
}

// StepRetryWait is how long to wait before retry number k (1-based) of n:
// RetryDelay seconds (DefaultStepRetryDelay when unset), doubled for each
// retry after the first, and never more than MaxStepRetryDelay.
func StepRetryWait(n Node, k int) time.Duration {
	d := n.RetryDelay
	if d <= 0 {
		d = DefaultStepRetryDelay
	}
	for i := 1; i < k && d < MaxStepRetryDelay; i++ {
		d *= 2
	}
	return time.Duration(min(d, MaxStepRetryDelay)) * time.Second
}

// StepRetries is how many times n is run again after a failure, within the
// limits; 0 for kinds that are never retried.
func StepRetries(n Node) int {
	if !CanRetry(n) {
		return 0
	}
	return max(0, min(n.Retries, MaxStepRetries))
}

// GoesOn reports whether the run carries on past n when it fails.
func GoesOn(n Node) bool { return CanRetry(n) && n.OnError == "continue" }

// checkOnError: the "If it fails" settings of a step.
func (c *validator) checkOnError(n Node) {
	if n.Retries == 0 && n.OnError == "" && n.ErrorOutput == "" {
		return
	}
	if !CanRetry(n) {
		c.add(n.ID, "warning", "%s cannot be retried or carried past when it fails; only Tool, AI, Context and AI Decision steps can.", label(n))
		return
	}
	if n.Retries < 0 || n.Retries > MaxStepRetries {
		c.add(n.ID, "error", "%s: retries must be between 0 and %d.", label(n), MaxStepRetries)
	}
	if n.RetryDelay < 0 || n.RetryDelay > MaxStepRetryDelay {
		c.add(n.ID, "error", "%s: the wait before a retry must be between 0 and %d seconds.", label(n), MaxStepRetryDelay)
	}
	switch n.OnError {
	case "", "stop", "continue":
	default:
		c.add(n.ID, "error", "%s: when it fails the run can stop or go on, not %q.", label(n), n.OnError)
	}
	if n.OnError == "continue" {
		// {{error}} is only known here, so it is not a variable the
		// other checks know about.
		c.checkVars(n, label(n)+" › result when it fails", strings.ReplaceAll(n.ErrorOutput, "{{error}}", ""))
	}
}
