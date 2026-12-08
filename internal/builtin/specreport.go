package builtin

// spec_report: an Implement run reports each task it worked on — done,
// partial or blocked, and whether its build and tests ran and passed
// (verified), with the evidence. A task counts as done only when it is
// reported verified (and accepted). The app records it (Config.SpecReport;
// core queue.go).

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// SpecReportArgs is one spec_report call.
type SpecReportArgs struct {
	Item     string   // the task id, e.g. T012
	Outcome  string   // done | partial | blocked
	Verified bool     // its build and tests ran and passed
	Evidence string   // the command and its result, or why it could not run
	Files    []string // the files the run changed for it (its code links)
	// Verify: the tests run for the requirement, and the coverage (percent;
	// -1 when not given)
	Tests    []string
	Coverage float64
}

func specReport(ctx context.Context, b *Box, a args) (string, error) {
	if b.specReport == nil {
		return "", errors.New("there is no Spec workflow run here")
	}
	r := SpecReportArgs{Item: strings.ToUpper(strings.TrimSpace(a.str("item"))), Outcome: strings.ToLower(strings.TrimSpace(a.str("outcome"))),
		Verified: a.flag("verified"), Evidence: a.str("evidence"), Files: a.strs("files"), Tests: a.strs("tests"), Coverage: a.percent("coverage")}
	if r.Item == "" {
		return "", errors.New("say which item: a task (T012) in Implement, a requirement (FR-003) in Verify")
	}
	switch r.Outcome {
	case "done", "partial", "blocked":
	default:
		return "", errors.New("outcome is done, partial or blocked")
	}
	if r.Verified && strings.TrimSpace(r.Evidence) == "" {
		return "", errors.New("give the evidence: the command you ran and its result")
	}
	return b.specReport(ctx, r)
}

// percent reads a percentage (82.5, "82.5%"); -1 when not given or not a
// number from 0 to 100.
func (a args) percent(k string) float64 {
	n := -1.0
	switch v := a[k].(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			n = f
		}
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "%")), 64); err == nil {
			n = f
		}
	}
	if n < 0 || n > 100 {
		return -1
	}
	return n
}
