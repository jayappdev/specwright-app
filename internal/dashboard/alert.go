package dashboard

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Alert is a rule on a tile's data: when it holds (for one run, or two in
// a row) it fires once, tells you and can start a flow, then stays quiet
// until the data is back to normal.
type Alert struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Tile string `json:"tile"`
	// When: above | below (the tile's value against Value) | changes (by
	// more than Value percent since the run before) | matches (any row
	// holds Match) | older (the newest data is older than Value hours)
	When  string  `json:"when"`
	Value float64 `json:"value,omitempty"`
	Match string  `json:"match,omitempty"`
	// Severity: note | warning | critical
	Severity string `json:"severity"`
	// For: how many runs in a row it must hold (1 or 2)
	For int `json:"for,omitempty"`
	// Notify: a notification in the app (and the OS's, when the app is not
	// in front)
	Notify bool `json:"notify,omitempty"`
	// Flow: a flow to start when it fires, its Inputs filled from
	// {{alert.text}}, {{alert.value}}, {{alert.tile}}, {{alert.dashboard}}
	Flow   string            `json:"flow,omitempty"`
	Inputs map[string]string `json:"inputs,omitempty"`
}

// QuietHours hold an alert's notifications (not the flows it starts)
// between From and To ("22:00"–"07:00"), until they end.
type QuietHours struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Alert kinds and severities, and the most alerts a dashboard has.
var (
	AlertKinds  = []string{"above", "below", "changes", "matches", "older"}
	Severities  = []string{"note", "warning", "critical"}
	alertIDRE   = regexp.MustCompile(`^a[0-9]{1,4}$`)
	clockRE     = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	maxAlerts   = 40
	maxHistory  = 50
	alertFields = regexp.MustCompile(`\{\{\s*alert\.(text|value|tile|dashboard|severity)\s*\}\}`)
)

// checkAlerts says what is wrong with a dashboard's alerts.
func checkAlerts(d *Dashboard) []string {
	var out []string
	if len(d.Alerts) > maxAlerts {
		out = append(out, fmt.Sprintf("A dashboard has at most %d alerts.", maxAlerts))
	}
	seen := map[string]bool{}
	for _, a := range d.Alerts {
		name := textOr(a.Name, a.ID)
		if !alertIDRE.MatchString(a.ID) || seen[a.ID] {
			out = append(out, fmt.Sprintf("The alert %q needs an id of its own.", name))
		}
		seen[a.ID] = true
		t := d.Tile(a.Tile)
		switch {
		case t == nil || t.ID != a.Tile:
			out = append(out, fmt.Sprintf("The alert %q is on a tile that is not there.", name))
		case t.Data == nil:
			out = append(out, fmt.Sprintf("The alert %q is on a tile with no data.", name))
		}
		if !slices.Contains(AlertKinds, a.When) {
			out = append(out, fmt.Sprintf("The alert %q: %q is not a kind of alert.", name, a.When))
		}
		if a.When == "matches" {
			if _, err := ParseExpr(a.Match); err != nil || strings.TrimSpace(a.Match) == "" {
				out = append(out, fmt.Sprintf("The alert %q needs a condition rows can match.", name))
			}
		}
		if (a.When == "changes" || a.When == "older") && a.Value <= 0 {
			out = append(out, fmt.Sprintf("The alert %q needs a number above 0.", name))
		}
		if !slices.Contains(Severities, a.Severity) {
			out = append(out, fmt.Sprintf("The alert %q: %q is not note, warning or critical.", name, a.Severity))
		}
		if a.For < 0 || a.For > 2 {
			out = append(out, fmt.Sprintf("The alert %q fires after one run or two in a row.", name))
		}
		if !a.Notify && a.Flow == "" {
			out = append(out, fmt.Sprintf("The alert %q neither tells you nor starts a flow.", name))
		}
	}
	if q := d.QuietHours; q != nil && (!clockRE.MatchString(q.From) || !clockRE.MatchString(q.To)) {
		out = append(out, "Quiet hours go from one time to another, as 22:00 and 07:00.")
	}
	return out
}

// Quiet says whether t is within the quiet hours (which may pass midnight).
func (q *QuietHours) Quiet(t time.Time) bool {
	if q == nil || !clockRE.MatchString(q.From) || !clockRE.MatchString(q.To) || q.From == q.To {
		return false
	}
	now := t.Format("15:04")
	if q.From < q.To {
		return now >= q.From && now < q.To
	}
	return now >= q.From || now < q.To
}

// Finding is what an alert found in the data.
type Finding struct {
	Holds bool
	Value string // the value it looked at, as shown
	Text  string // in words: "Open tickets is 58, above 50."
}

// Evaluate checks an alert against a tile's results (newest first).
// Without data there is nothing to find.
func Evaluate(a Alert, t Tile, hist []Record, now time.Time) Finding {
	if len(hist) == 0 {
		return Finding{}
	}
	rec := &hist[0]
	what := textOr(t.Title, "The tile")
	num := func(r *Record) (float64, bool) {
		v, ok := Measure(r, t.Value)
		if !ok {
			return 0, false
		}
		return Num(v)
	}
	switch a.When {
	case "above", "below":
		v, ok := num(rec)
		if !ok {
			return Finding{}
		}
		holds := v > a.Value
		if a.When == "below" {
			holds = v < a.Value
		}
		return Finding{Holds: holds, Value: Format(v), Text: fmt.Sprintf("%s is %s, %s %s.", what, Format(v), a.When, Format(a.Value))}
	case "changes":
		if len(hist) < 2 {
			return Finding{}
		}
		v, ok1 := num(rec)
		p, ok2 := num(&hist[1])
		if !ok1 || !ok2 || p == 0 {
			return Finding{}
		}
		pct := (v - p) / math.Abs(p) * 100
		way := "up"
		if pct < 0 {
			way = "down"
		}
		return Finding{Holds: math.Abs(pct) > a.Value, Value: Format(v),
			Text: fmt.Sprintf("%s went %s %s%% since the run before (%s to %s).", what, way, strconv.FormatFloat(math.Round(math.Abs(pct)*10)/10, 'f', -1, 64), Format(p), Format(v))}
	case "matches":
		e, err := ParseExpr(a.Match)
		if err != nil || rec.Format != "rows" {
			return Finding{}
		}
		n, first := 0, ""
		for _, row := range rec.Rows {
			if e.Holds(row) {
				if n == 0 && len(rec.Columns) > 0 {
					first = Format(row[rec.Columns[0]])
				}
				n++
			}
		}
		rows := strconv.Itoa(n) + " rows match "
		if n == 1 {
			rows = "1 row matches "
		}
		text := what + ": " + rows + a.Match
		if first != "" {
			text += " (first: " + first + ")"
		}
		return Finding{Holds: n > 0, Value: strconv.Itoa(n), Text: text + "."}
	case "older":
		age := now.Sub(rec.At)
		return Finding{Holds: age > time.Duration(a.Value*float64(time.Hour)), Value: Ago(now, rec.At),
			Text: fmt.Sprintf("%s's data is %s old (more than %s hours).", what, AgeText(age), Format(a.Value))}
	}
	return Finding{}
}

// AgeText is a duration in words ("3 hours").
func AgeText(d time.Duration) string { return age(d) }

// AlertState is how an alert stands: kept apart from the design, in the
// project's Flow Studio folder (dashboards/alerts/<id>.json).
type AlertState struct {
	Firing bool      `json:"firing"`
	Since  time.Time `json:"since,omitzero"`
	// Streak: runs in a row it has held (for "two runs in a row")
	Streak int `json:"streak,omitempty"`
	// LastRun: the run it was last checked for (a run counts once)
	LastRun string    `json:"lastRun,omitempty"`
	Checked time.Time `json:"checked,omitzero"`
	Value   string    `json:"value,omitempty"`
	Text    string    `json:"text,omitempty"`
	// Snoozed: no notification or flow until then
	Snoozed time.Time `json:"snoozed,omitzero"`
	// Acked: you have seen it (until it clears)
	Acked bool `json:"acked,omitempty"`
	// Held: a notification waits for quiet hours to end
	Held    bool         `json:"held,omitempty"`
	History []AlertEvent `json:"history,omitempty"`
}

// AlertEvent is one line of an alert's history.
type AlertEvent struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"` // fired | cleared | snoozed | acknowledged | held | flow | failed
	Text string    `json:"text,omitempty"`
}

// Log adds a line to the history, keeping the newest.
func (s *AlertState) Log(now time.Time, kind, text string) {
	s.History = append(s.History, AlertEvent{At: now, Kind: kind, Text: text})
	if len(s.History) > maxHistory {
		s.History = s.History[len(s.History)-maxHistory:]
	}
}

// Step moves the state on by one check; it says whether the alert fired
// just now. run is the run the data came from ("" for a check by the
// clock): a run already counted does not count again.
func (s *AlertState) Step(a Alert, f Finding, run string, now time.Time) (fired bool) {
	if run != "" && run == s.LastRun && a.When != "older" {
		return false
	}
	if run != "" {
		s.LastRun = run
	}
	s.Checked, s.Value, s.Text = now, f.Value, f.Text
	if !f.Holds {
		s.Streak = 0
		if s.Firing {
			s.Firing, s.Acked, s.Held = false, false, false
			s.Log(now, "cleared", "Back to normal.")
		}
		return false
	}
	s.Streak++
	need := max(a.For, 1)
	if a.When == "older" {
		need = 1 // checked by the clock, not by runs
	}
	if s.Firing || s.Streak < need {
		return false
	}
	s.Firing, s.Since, s.Acked = true, now, false
	s.Log(now, "fired", f.Text)
	return true
}

// FillAlert fills a flow input's template with what the alert found.
func FillAlert(tpl string, vals map[string]string) string {
	return alertFields.ReplaceAllStringFunc(tpl, func(m string) string {
		return vals[alertFields.FindStringSubmatch(m)[1]]
	})
}

// TileAlert is the worst alert firing on a tile, as the tile shows it.
type TileAlert struct {
	Severity string `json:"severity"`
	Text     string `json:"text"`
	Acked    bool   `json:"acked,omitempty"`
	Snoozed  bool   `json:"snoozed,omitempty"`
}
