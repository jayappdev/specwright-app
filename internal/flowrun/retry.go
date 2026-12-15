package flowrun

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// retryWait waits d or until ctx ends; a variable so tests need not wait.
var retryWait = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// runStep runs n, and runs it again after a failure as many times as the
// step allows (flow.Retries), waiting longer before each retry. A run that
// was stopped or cancelled is never retried.
func runStep(ctx context.Context, h Host, fr *Run, n *flow.Node, d flow.Data, item string) (string, error) {
	tries := flow.StepRetries(*n)
	for k := 1; ; k++ {
		out, err := h.RunStep(ctx, fr, n, d, item)
		if err == nil || k > tries || errors.Is(err, ErrStopped) || ctx.Err() != nil {
			return out, err
		}
		wait := flow.StepRetryWait(*n, k)
		note := fmt.Sprintf("Failed (%s); trying again in %s, retry %d of %d.", textutil.Clip(h.Redact(err.Error()), 200), wait, k, tries)
		fr.Update(func(st *FlowRunState) {
			s := fr.Step(n.ID)
			// It stays "running": the run is still busy with it, and the
			// note says it is waiting to try again.
			s.Status = "running"
			s.Notes = append(s.Notes, note)
		})
		h.State(fr)
		h.Publish(fr, "flow.step", textutil.FirstNonEmpty(n.Title, n.ID)+": "+note, map[string]any{"_step": n.ID, "node": n.ID, "kind": n.Type, "status": "running", "retry": k})
		if werr := retryWait(ctx, wait); werr != nil {
			return out, err
		}
	}
}

// errorVarRE is {{error}} in a step's result-when-it-fails template.
var errorVarRE = regexp.MustCompile(`\{\{\s*error\s*\}\}`)

// carryOn marks n, which failed with err, as done with its fallback result
// (ErrorOutput, with {{error}} as the error), so the steps after it run.
// The error stays on the step for the person to see.
func carryOn(h Host, fr *Run, n *flow.Node, d flow.Data, err error) (string, error) {
	msg := h.Redact(err.Error())
	// The error is put in after rendering, so text in it is never read as
	// a template.
	const mark = "\x00flow-error\x00"
	out := flow.Render(errorVarRE.ReplaceAllString(n.ErrorOutput, mark), d)
	out = h.Redact(strings.ReplaceAll(out, mark, msg))
	fr.Update(func(st *FlowRunState) {
		s := fr.Step(n.ID)
		s.Status = "done"
		s.Error = msg
		s.Notes = append(s.Notes, "Failed ("+textutil.Clip(msg, 200)+"); the run went on with the result set for a failure.")
		s.Output, s.Truncated = Clip(out)
	})
	h.State(fr)
	return out, nil
}
