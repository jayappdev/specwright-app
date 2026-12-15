package builtin

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDateCalc(t *testing.T) {
	b, _ := box(t)
	old := dateCalcNow
	dateCalcNow = func() time.Time { return time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC) } // a Friday
	t.Cleanup(func() { dateCalcNow = old })
	get := func(a map[string]any) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(call(t, b, "date_calc", a)), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	// info
	m := get(map[string]any{"date": "2026-12-18", "zone": "UTC"})
	if m["weekday"] != "Friday" || m["iso_week"] != "2026-W51" || m["quarter"] != "2026-Q4" || m["month_end"] != "2026-12-31" || m["next_working_day"] != "2026-12-21" {
		t.Fatalf("%v", m)
	}
	// working days skip the weekend and holidays
	m = get(map[string]any{"op": "add", "date": "today", "zone": "UTC", "working_days": 3, "holidays": []any{"2026-12-22"}})
	if m["date"] != "2026-12-24" {
		t.Fatalf("3 working days after Fri 18 Dec, with Tue 22 off: %v", m["date"])
	}
	// months keep the calendar (Jan 31 + 1 month is March 3 in Go; documented as AddDate)
	m = get(map[string]any{"op": "subtract", "date": "2026-03-15", "months": 1, "days": 1})
	if m["date"] != "2026-02-14" {
		t.Fatalf("%v", m["date"])
	}
	// diff
	m = get(map[string]any{"op": "diff", "date": "2026-12-01", "to": "2027-01-05", "zone": "UTC"})
	if m["days"] != 35.0 || m["months"] != 1.0 || m["working_days"] != 25.0 || m["human"] != "35 days" {
		t.Fatalf("%v", m)
	}
	// a Middle East weekend
	m = get(map[string]any{"op": "add", "date": "2026-12-17", "working_days": 1, "weekend": []any{"fri", "sat"}})
	if m["date"] != "2026-12-20" {
		t.Fatalf("Thu + 1 with a Fri/Sat weekend is Sun: %v", m["date"])
	}
	// convert
	m = get(map[string]any{"op": "convert", "date": "2026-12-18T09:00", "zone": "Europe/Berlin", "to_zone": "Asia/Kolkata"})
	if !strings.HasPrefix(m["time"].(string), "2026-12-18T13:30:00+05:30") {
		t.Fatalf("%v", m)
	}
	for _, bad := range []map[string]any{{"date": "18/12/2026"}, {"zone": "Mars/Base"}, {"op": "convert"}, {"op": "fly"}, {"weekend": []any{"xyz"}}} {
		if _, err := b.Call(t.Context(), "date_calc", bad); err == nil {
			t.Errorf("%v should fail", bad)
		}
	}
}
