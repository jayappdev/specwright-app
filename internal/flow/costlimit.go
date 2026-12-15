package flow

// CostLimit caps what one run of a flow may spend on AI, so an unattended
// run (a schedule, a trigger, an agent's run_flow) cannot loop on the model
// without end. Each limit is for the whole run, every step, loop item and
// pass together; zero means no limit. A run is warned about once when it
// reaches WarnPercent of a limit, and stopped (failed) when it goes over.
type CostLimit struct {
	MaxTokens          int     `json:"maxTokens,omitempty"` // new tokens: input not read from the cache, plus output
	MaxUSD             float64 `json:"maxUsd,omitempty"`
	MaxPremiumRequests int     `json:"maxPremiumRequests,omitempty"`
	MaxAICalls         int     `json:"maxAiCalls,omitempty"`
	WarnPercent        int     `json:"warnPercent,omitempty"` // 0: 80
}

// Warn is the share of a limit at which a run is warned (0 to 1).
func (c *CostLimit) Warn() float64 {
	if c == nil || c.WarnPercent <= 0 || c.WarnPercent > 100 {
		return 0.8
	}
	return float64(c.WarnPercent) / 100
}

// Empty reports whether no limit is set.
func (c *CostLimit) Empty() bool {
	return c == nil || (c.MaxTokens <= 0 && c.MaxUSD <= 0 && c.MaxPremiumRequests <= 0 && c.MaxAICalls <= 0)
}

func (c *CostLimit) check(add func(node, level, format string, a ...any)) {
	if c == nil {
		return
	}
	if c.MaxTokens < 0 || c.MaxUSD < 0 || c.MaxPremiumRequests < 0 || c.MaxAICalls < 0 {
		add("", "error", "A cost limit cannot be negative (0 means no limit).")
	}
	if c.WarnPercent < 0 || c.WarnPercent > 100 {
		add("", "error", "Warn at a share of the cost limit between 1 and 100 percent.")
	}
}
