package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ValueSettings turn hours saved into money beside the AI's cost (Metrics ›
// Return on investment). Kept on this computer, for every project.
type ValueSettings struct {
	// HourlyRate: what an hour of the people's work costs (0: not set, no
	// value is shown)
	HourlyRate float64 `json:"hourlyRate"`
	// Currency: an ISO code (USD, EUR, INR …)
	Currency string `json:"currency"`
	// PremiumPrice: what one Copilot premium request costs, in Currency,
	// for Copilot's usage, which is counted in requests rather than money
	PremiumPrice float64 `json:"premiumPrice"`
	// USDRate: one US dollar in Currency (the AI's cost is recorded in
	// dollars); 1 for USD
	USDRate float64 `json:"usdRate"`
}

// defaultPremiumPrice: GitHub's price of an extra premium request (USD).
const defaultPremiumPrice = 0.04

func (h *Hub) valueSettingsPath() string { return filepath.Join(h.Store.Dir(), "metrics-value.json") }

// MetricsValue returns the settings (defaults when none are saved).
func (h *Hub) MetricsValue() ValueSettings {
	v := ValueSettings{Currency: "USD", PremiumPrice: defaultPremiumPrice, USDRate: 1}
	if b, err := os.ReadFile(h.valueSettingsPath()); err == nil {
		_ = json.Unmarshal(b, &v)
	}
	if v.Currency == "" {
		v.Currency = "USD"
	}
	if v.Currency == "USD" || v.USDRate <= 0 {
		v.USDRate = 1
	}
	return v
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// SaveMetricsValue stores them.
func (h *Hub) SaveMetricsValue(v ValueSettings) (ValueSettings, error) {
	v.Currency = strings.ToUpper(strings.TrimSpace(v.Currency))
	switch {
	case v.HourlyRate < 0 || v.HourlyRate > 100000:
		return v, errors.New("the hourly rate must be between 0 and 100,000")
	case v.PremiumPrice < 0 || v.PremiumPrice > 100:
		return v, errors.New("the price of a premium request must be between 0 and 100")
	case v.USDRate < 0 || v.USDRate > 1000000:
		return v, errors.New("the exchange rate must be a positive number")
	case !currencyCode.MatchString(v.Currency):
		return v, errors.New("give the currency as a three-letter code, such as USD, EUR or INR")
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	if err := os.WriteFile(h.valueSettingsPath(), b, 0o600); err != nil {
		return v, err
	}
	return h.MetricsValue(), nil
}
