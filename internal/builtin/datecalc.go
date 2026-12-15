package builtin

// date_calc: date arithmetic an AI step should not do in its head: adding
// days, months or working days, the time between two dates, a time in
// another zone, and facts about a date (weekday, ISO week, quarter, the
// month's last day). Working days skip the weekend days and any holidays
// given. The time zone database is built in (time/tzdata), so zones work
// on Windows computers without one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // zones on computers without a zone database
)

// dateLayouts are the forms a date may be given in.
var dateLayouts = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", "02 Jan 2006", "2 January 2006", "January 2, 2006", "Jan 2, 2006"}

// parseDate reads a date in loc: one of dateLayouts, or now, today,
// tomorrow, yesterday.
func parseDate(s string, loc *time.Location, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	day := func(t time.Time) time.Time { y, m, d := t.Date(); return time.Date(y, m, d, 0, 0, 0, 0, loc) }
	switch strings.ToLower(s) {
	case "", "now":
		return now.In(loc), nil
	case "today":
		return day(now.In(loc)), nil
	case "tomorrow":
		return day(now.In(loc)).AddDate(0, 0, 1), nil
	case "yesterday":
		return day(now.In(loc)).AddDate(0, 0, -1), nil
	}
	for _, l := range dateLayouts {
		if t, err := time.ParseInLocation(l, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a date: give YYYY-MM-DD, YYYY-MM-DDTHH:MM, an RFC 3339 time, or today, tomorrow, yesterday, now", s)
}

var weekdayNames = map[string]time.Weekday{"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday, "thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday}

// workCalendar says which days are working days.
type workCalendar struct {
	weekend  map[time.Weekday]bool
	holidays map[string]bool // YYYY-MM-DD
}

func (c workCalendar) working(t time.Time) bool {
	return !c.weekend[t.Weekday()] && !c.holidays[t.Format("2006-01-02")]
}

// addWorkingDays moves n working days from t (n may be negative); t itself
// does not count.
func (c workCalendar) addWorkingDays(t time.Time, n int) time.Time {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for guard := 0; n > 0 && guard < 100000; guard++ {
		t = t.AddDate(0, 0, step)
		if c.working(t) {
			n--
		}
	}
	return t
}

// workingDaysBetween counts the working days after from up to and
// including to (negative when to is before from).
func (c workCalendar) workingDaysBetween(from, to time.Time) int {
	sign := 1
	if to.Before(from) {
		from, to, sign = to, from, -1
	}
	y, m, d := from.Date()
	cur := time.Date(y, m, d, 0, 0, 0, 0, from.Location())
	y, m, d = to.Date()
	end := time.Date(y, m, d, 0, 0, 0, 0, from.Location())
	n := 0
	for guard := 0; cur.Before(end) && guard < 400000; guard++ {
		cur = cur.AddDate(0, 0, 1)
		if c.working(cur) {
			n++
		}
	}
	return sign * n
}

func calendarOf(a args) (workCalendar, error) {
	c := workCalendar{weekend: map[time.Weekday]bool{time.Saturday: true, time.Sunday: true}, holidays: map[string]bool{}}
	if ws := a.strs("weekend"); len(ws) > 0 {
		c.weekend = map[time.Weekday]bool{}
		for _, w := range ws {
			d, ok := weekdayNames[strings.ToLower(strings.TrimSpace(w))[:min(3, len(strings.TrimSpace(w)))]]
			if !ok {
				return c, fmt.Errorf("weekend: %q is not a day (mon … sun)", w)
			}
			c.weekend[d] = true
		}
		if len(c.weekend) == 7 {
			return c, errors.New("weekend: every day cannot be a weekend day")
		}
	}
	for _, h := range a.strs("holidays") {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(h))
		if err != nil {
			return c, fmt.Errorf("holidays: %q is not YYYY-MM-DD", h)
		}
		c.holidays[t.Format("2006-01-02")] = true
	}
	return c, nil
}

// dateFacts describes a date.
func dateFacts(t time.Time, c workCalendar) map[string]any {
	y, w := t.ISOWeek()
	q := (int(t.Month())-1)/3 + 1
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	qFirst := time.Date(t.Year(), time.Month((q-1)*3+1), 1, 0, 0, 0, 0, t.Location())
	wd := (int(t.Weekday()) + 6) % 7 // Monday 0
	monday := time.Date(t.Year(), t.Month(), t.Day()-wd, 0, 0, 0, 0, t.Location())
	return map[string]any{
		"date":             t.Format("2006-01-02"),
		"time":             t.Format(time.RFC3339),
		"weekday":          t.Weekday().String(),
		"iso_week":         fmt.Sprintf("%d-W%02d", y, w),
		"quarter":          fmt.Sprintf("%d-Q%d", t.Year(), q),
		"day_of_year":      t.YearDay(),
		"is_working_day":   c.working(t),
		"week_start":       monday.Format("2006-01-02"),
		"week_end":         monday.AddDate(0, 0, 6).Format("2006-01-02"),
		"month_start":      first.Format("2006-01-02"),
		"month_end":        first.AddDate(0, 1, -1).Format("2006-01-02"),
		"quarter_start":    qFirst.Format("2006-01-02"),
		"quarter_end":      qFirst.AddDate(0, 3, -1).Format("2006-01-02"),
		"days_in_month":    first.AddDate(0, 1, -1).Day(),
		"zone":             t.Location().String(),
		"utc_offset":       t.Format("-07:00"),
		"unix":             t.Unix(),
		"next_working_day": c.addWorkingDays(t, 1).Format("2006-01-02"),
	}
}

// dateCalcNow is the clock (tests set it).
var dateCalcNow = time.Now

func dateCalc(_ context.Context, _ *Box, a args) (string, error) {
	loc := time.Local
	if z := strings.TrimSpace(a.str("zone")); z != "" {
		l, err := time.LoadLocation(z)
		if err != nil {
			return "", fmt.Errorf("zone: %q is not a time zone (give an IANA name such as Europe/Berlin or America/New_York)", z)
		}
		loc = l
	}
	cal, err := calendarOf(a)
	if err != nil {
		return "", err
	}
	now := dateCalcNow()
	date, err := parseDate(a.str("date"), loc, now)
	if err != nil {
		return "", err
	}
	out := map[string]any{}
	switch op := strings.ToLower(strings.TrimSpace(a.str("op"))); op {
	case "add", "subtract":
		sign := 1
		if op == "subtract" {
			sign = -1
		}
		y, mo, w, d := a.num("years", 0, -10000, 10000), a.num("months", 0, -120000, 120000), a.num("weeks", 0, -520000, 520000), a.num("days", 0, -3650000, 3650000)
		h, mi := a.num("hours", 0, -87600000, 87600000), a.num("minutes", 0, -525600000, 525600000)
		wd := a.num("working_days", 0, -100000, 100000)
		t := date.AddDate(sign*y, sign*mo, sign*(7*w+d)).Add(time.Duration(sign) * (time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute))
		if wd != 0 {
			t = cal.addWorkingDays(t, sign*wd)
		}
		out["from"] = date.Format(time.RFC3339)
		for k, v := range dateFacts(t, cal) {
			out[k] = v
		}
	case "diff", "between":
		to, err := parseDate(a.str("to"), loc, now)
		if err != nil {
			return "", fmt.Errorf("to: %v", err)
		}
		d := to.Sub(date)
		months := (to.Year()-date.Year())*12 + int(to.Month()) - int(date.Month())
		if months > 0 && date.AddDate(0, months, 0).After(to) {
			months--
		} else if months < 0 && date.AddDate(0, months, 0).Before(to) {
			months++
		}
		y1, m1, d1 := date.Date()
		y2, m2, d2 := to.Date()
		days := int(time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC).Sub(time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
		out = map[string]any{
			"from": date.Format(time.RFC3339), "to": to.Format(time.RFC3339),
			"days": days, "weeks": float64(days) / 7, "months": months, "years": months / 12,
			"working_days": cal.workingDaysBetween(date, to),
			"hours":        d.Hours(), "minutes": int(d.Minutes()),
			"human": humanSpan(d),
		}
	case "convert":
		tz := strings.TrimSpace(a.str("to_zone"))
		if tz == "" {
			return "", errors.New("give to_zone: the zone to show the time in (e.g. Asia/Kolkata)")
		}
		l, err := time.LoadLocation(tz)
		if err != nil {
			return "", fmt.Errorf("to_zone: %q is not a time zone", tz)
		}
		t := date.In(l)
		out = map[string]any{"from": date.Format(time.RFC3339), "from_zone": loc.String(), "time": t.Format(time.RFC3339),
			"zone": l.String(), "utc_offset": t.Format("-07:00"), "readable": t.Format("Mon 2 Jan 2006, 15:04 MST")}
	case "", "info":
		out = dateFacts(date, cal)
	default:
		return "", fmt.Errorf("op is info, add, subtract, diff or convert, not %q", op)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return string(b), nil
}

// humanSpan says a duration in words: "3 days 4 hours".
func humanSpan(d time.Duration) string {
	neg := d < 0
	if neg {
		d = -d
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	var p []string
	unit := func(n int, s string) {
		if n > 0 {
			if n > 1 {
				s += "s"
			}
			p = append(p, fmt.Sprintf("%d %s", n, s))
		}
	}
	unit(days, "day")
	unit(hours, "hour")
	if days == 0 {
		unit(mins, "minute")
	}
	if len(p) == 0 {
		return "no time"
	}
	s := strings.Join(p, " ")
	if neg {
		s += " earlier"
	}
	return s
}
