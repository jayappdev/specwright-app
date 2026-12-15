package flowrun

import (
	"fmt"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
)

// CostCheck compares a run's usage with its flow's cost limit: the largest
// share of any limit used (0 to 1 and over) and, when one is over, what
// went over, said for a person.
func CostCheck(c *flow.CostLimit, u store.Usage) (share float64, over string) {
	if c.Empty() {
		return 0, ""
	}
	cached := min(u.CachedTokens, u.InputTokens)
	newTokens := u.InputTokens - cached + u.OutputTokens
	type lim struct {
		used, max float64
		say       string
	}
	for _, l := range []lim{
		{float64(newTokens), float64(c.MaxTokens), fmt.Sprintf("%d new tokens of the %d allowed", newTokens, c.MaxTokens)},
		{u.CostUSD, c.MaxUSD, fmt.Sprintf("$%.2f of the $%.2f allowed", u.CostUSD, c.MaxUSD)},
		{float64(u.PremiumRequests), float64(c.MaxPremiumRequests), fmt.Sprintf("%d premium requests of the %d allowed", u.PremiumRequests, c.MaxPremiumRequests)},
		{float64(u.ModelCalls), float64(c.MaxAICalls), fmt.Sprintf("%d AI calls of the %d allowed", u.ModelCalls, c.MaxAICalls)},
	} {
		if l.max <= 0 {
			continue
		}
		s := l.used / l.max
		if s > share {
			share = s
		}
		if l.used > l.max && over == "" {
			over = "Stopped at its cost limit: " + l.say
		}
	}
	return share, over
}

// checkCost warns once when a run nears its flow's cost limit, and stops
// it when it goes over (Exec then ends it as failed, with the reason).
func (x *Runner) checkCost(fr *Run) {
	if fr.Flow == nil || fr.Flow.CostLimit.Empty() {
		return
	}
	st := fr.Snapshot()
	share, over := CostCheck(fr.Flow.CostLimit, st.Usage)
	fr.Mu.Lock()
	stop := over != "" && fr.CostStop == ""
	warn := !stop && over == "" && !fr.CostWarned && share >= fr.Flow.CostLimit.Warn()
	if stop {
		fr.CostStop = over
	}
	if warn {
		fr.CostWarned = true
	}
	fr.Mu.Unlock()
	switch {
	case stop:
		x.Pub.Publish(fr, "flow.cost", over+".", map[string]any{"level": "stopped", "share": share})
		if fr.Cancel != nil {
			fr.Cancel()
		}
	case warn:
		x.Pub.Publish(fr, "flow.cost", fmt.Sprintf("It has used %.0f%% of its cost limit.", share*100), map[string]any{"level": "warning", "share": share})
	}
}
