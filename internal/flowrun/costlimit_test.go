package flowrun

import (
	"strings"
	"testing"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
)

func TestCostCheck(t *testing.T) {
	if s, over := CostCheck(nil, store.Usage{CostUSD: 99}); s != 0 || over != "" {
		t.Errorf("no limit: %v %q", s, over)
	}
	c := &flow.CostLimit{MaxTokens: 1000, MaxUSD: 2}
	// cached input is not counted: 1500 in, 1000 of it cached, 300 out = 800 new
	s, over := CostCheck(c, store.Usage{InputTokens: 1500, CachedTokens: 1000, OutputTokens: 300, CostUSD: 1})
	if over != "" || s < 0.79 || s > 0.81 {
		t.Errorf("under: %v %q", s, over)
	}
	_, over = CostCheck(c, store.Usage{CostUSD: 2.5})
	if !strings.Contains(over, "$2.50 of the $2.00 allowed") {
		t.Errorf("over: %q", over)
	}
	if (&flow.CostLimit{}).Warn() != 0.8 || (&flow.CostLimit{WarnPercent: 50}).Warn() != 0.5 {
		t.Error("warn share")
	}
}
