package dashboard

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/textutil"
)

// FlowInfo is what a tile needs to know about the flow behind it.
type FlowInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Exists bool   `json:"exists"`
	// Live: a run of it going now (nil: none)
	Live *Live `json:"live,omitempty"`
	// the last run that ended
	LastRun   string    `json:"lastRun,omitempty"`
	LastState string    `json:"lastState,omitempty"` // done | failed | stopped | interrupted
	LastAt    time.Time `json:"lastAt,omitzero"`
	LastError string    `json:"lastError,omitempty"`
}

// Live is a run in progress.
type Live struct {
	Run     string    `json:"run"`
	Status  string    `json:"status"` // running | review | scheduled
	Started time.Time `json:"started"`
}

// Inputs is everything a tile's view is made from.
type Inputs struct {
	Rec     *Record
	Hist    []Record // newest first, Rec included
	Attempt *Attempt
	Flow    FlowInfo
	Now     time.Time
	// Picture reads a picture tile's picture: a cleaned SVG, or a photo
	// as a data: URL
	Picture func(asset string) (svg, image string, err error)
}

// TileView is a tile as the window shows it: its data, and a one-line
// note (with one action) when the data is missing, old or not the newest.
type TileView struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	// State: ok | empty (no rows) | waiting (no data to show) | hidden
	State string `json:"state"`
	// Note: why the data is not newer (or what is missing); Tone: info |
	// warn | error; Action: run | open-run | edit (and ActionRun the run)
	Note      string `json:"note,omitempty"`
	Tone      string `json:"tone,omitempty"`
	Action    string `json:"action,omitempty"`
	ActionRun string `json:"actionRun,omitempty"`
	Updating  bool   `json:"updating,omitempty"`
	// where the data came from
	Flow     string    `json:"flow,omitempty"`
	FlowName string    `json:"flowName,omitempty"`
	Run      string    `json:"run,omitempty"`
	At       time.Time `json:"at,omitzero"`
	Ago      string    `json:"ago,omitempty"`
	// stat: Value (as shown), Number when it is one, Change against the
	// result before (a fraction), Spark (the last results)
	Value  string    `json:"value,omitempty"`
	Number *float64  `json:"number,omitempty"`
	Change *float64  `json:"change,omitempty"`
	Spark  []float64 `json:"spark,omitempty"`
	// Since: what Change is against, in words ("since the run before")
	Since string `json:"since,omitempty"`
	// chart
	Chart  string  `json:"chart,omitempty"`
	Points []Point `json:"points,omitempty"`
	// table: its first page
	Table *RowPage `json:"table,omitempty"`
	// text: markdown
	Text string `json:"text,omitempty"`
	// status: one line per flow
	Flows []FlowInfo `json:"flows,omitempty"`
	// Status: a stat's or a card's status from its rules
	Status string `json:"status,omitempty"`
	// Alert: the worst alert firing on it (nil: none)
	Alert *TileAlert `json:"alert,omitempty"`
	// Notes: the notes people left on it that still show (notes.go)
	Notes []Note `json:"notes,omitempty"`
	// picture, html, card
	Picture *PictureView `json:"picture,omitempty"`
	HTML    string       `json:"html,omitempty"`
	Card    *CardView    `json:"card,omitempty"`
}

// compareWith is the result a stat's change is against, and what to call
// it: the result before (last), the newest at least a week older (week),
// or the oldest kept (first).
func compareWith(hist []Record, mode string, now time.Time) (*Record, string) {
	if len(hist) < 2 {
		return nil, ""
	}
	switch mode {
	case "week":
		cut := hist[0].At.AddDate(0, 0, -7)
		for i := 1; i < len(hist); i++ {
			if !hist[i].At.After(cut) {
				return &hist[i], "since a week before"
			}
		}
		return nil, ""
	case "first":
		last := &hist[len(hist)-1]
		return last, "since " + When(now, last.At)
	}
	return &hist[1], "since the run before"
}

// TablePageSize is how many rows a table tile shows per page, by height.
func TablePageSize(h int) int { return max(5, min(h*4, 50)) }

// Resolve makes a tile's view from its dataset and its flow's state.
func Resolve(t Tile, in Inputs) TileView {
	v := TileView{ID: t.ID, Type: t.Type, Title: ShownTitle(t.Title), W: t.W, H: t.H, State: "ok", Chart: t.Chart}
	if t.Type == "status" {
		return v // the caller fills Flows
	}
	if t.Data == nil {
		if t.Type == "picture" || t.Type == "html" {
			// a picture or HTML of its own, with no data: shown as it is
			fill(&v, t, Inputs{Rec: &Record{Format: "rows", Rows: []map[string]any{}}, Picture: in.Picture, Now: in.Now})
			if v.State == "empty" {
				v.State, v.Note = "ok", ""
			}
			return v
		}
		v.State, v.Note, v.Tone, v.Action = "waiting", "Pick a dataset for this tile.", "info", "edit"
		return v
	}
	f := in.Flow
	v.Flow, v.FlowName = f.ID, f.Name
	if v.FlowName == "" {
		v.FlowName = f.ID
	}
	if !f.Exists {
		v.State, v.Tone, v.Action = "waiting", "error", "edit"
		v.Note = fmt.Sprintf("The flow %q is gone, so this tile has no data. Pick another dataset.", f.ID)
		return v
	}
	rec, a := in.Rec, in.Attempt
	step := "the step that gives it"
	if a != nil && a.StepTitle != "" {
		step = ShownTitle(a.StepTitle) // a step without a title is named by its id
	}
	if rec == nil {
		v.State = "waiting"
		switch {
		case f.Live != nil:
			v.Note, v.Tone, v.Action, v.ActionRun, v.Updating = liveNote(f, in.Now), "info", "open-run", f.Live.Run, true
		case a == nil:
			v.Note, v.Tone, v.Action = fmt.Sprintf("No data yet: %s has not run.", v.FlowName), "info", "run"
		default:
			v.Note, v.Tone, v.Action, v.ActionRun = "No data yet: "+attemptNote(a, v.FlowName, step), "warn", "open-run", a.Run
		}
		if t.Missing == "hide" {
			v.State = "hidden"
		}
		return v
	}
	v.Run, v.At, v.Ago = rec.Run, rec.At, Ago(in.Now, rec.At)
	fill(&v, t, in)
	newerFailed := a != nil && a.Run != rec.Run && a.At.After(rec.At) && a.Status != "done"
	switch {
	case f.Live != nil:
		v.Note, v.Tone, v.Action, v.ActionRun, v.Updating = liveNote(f, in.Now), "info", "open-run", f.Live.Run, true
	case newerFailed:
		v.Note = fmt.Sprintf("From %s. %s", When(in.Now, rec.At), capital(attemptNote(a, v.FlowName, step)))
		v.Tone, v.Action, v.ActionRun = "warn", "open-run", a.Run
		switch t.Missing {
		case "message":
			v = TileView{ID: v.ID, Type: v.Type, Title: v.Title, W: v.W, H: v.H, State: "waiting", Note: v.Note, Tone: v.Tone, Action: v.Action, ActionRun: v.ActionRun, Flow: v.Flow, FlowName: v.FlowName}
		case "hide":
			v.State = "hidden"
		}
	case t.FreshHours > 0 && in.Now.Sub(rec.At) > time.Duration(t.FreshHours)*time.Hour:
		v.Note, v.Tone, v.Action = fmt.Sprintf("%s old: %s has not run since.", age(in.Now.Sub(rec.At)), v.FlowName), "warn", "run"
	}
	return v
}

func liveNote(f FlowInfo, now time.Time) string {
	switch f.Live.Status {
	case "review":
		return fmt.Sprintf("Waiting for your review in %s.", nameOr(f))
	case "scheduled":
		return fmt.Sprintf("%s is set to run soon.", nameOr(f))
	}
	return fmt.Sprintf("Updating: %s started %s.", nameOr(f), Ago(now, f.Live.Started))
}

func nameOr(f FlowInfo) string {
	if f.Name != "" {
		return f.Name
	}
	return f.ID
}

// attemptNote says how a run that gave no new data went.
func attemptNote(a *Attempt, flowName, step string) string {
	switch a.Status {
	case "skipped":
		return fmt.Sprintf("the last run of %s did not reach %s.", flowName, step)
	case "bad-shape":
		return fmt.Sprintf("the last result of %s was not in the expected shape (%s).", step, clipNote(a.Error))
	case "stopped":
		return fmt.Sprintf("the last run of %s was stopped before %s finished.", flowName, step)
	}
	if a.Error != "" {
		return fmt.Sprintf("the last run of %s failed at %s: %s", flowName, step, clipNote(a.Error))
	}
	return fmt.Sprintf("the last run of %s failed at %s.", flowName, step)
}

func clipNote(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 140 {
		s = s[:140] + "…"
	}
	return s
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// fill puts the record's data in the view, by tile type.
func fill(v *TileView, t Tile, in Inputs) {
	rec := in.Rec
	wrong := func(need string) {
		v.State, v.Tone, v.Action = "waiting", "error", "edit"
		v.Note = fmt.Sprintf("This dataset is %s; %s.", map[string]string{"rows": "a table", "value": "one value", "text": "text"}[rec.Format], need)
	}
	switch t.Type {
	case "stat":
		if rec.Format == "text" {
			wrong("a stat needs rows or a value")
			return
		}
		val, ok := Measure(rec, t.Value)
		if !ok {
			v.State, v.Value = "empty", "–"
			v.Note = textOr(t.Empty, "Nothing to count.")
			return
		}
		v.Value = Format(val)
		v.Status = statusOf(t.Rules, map[string]any{"value": val})
		if f, isNum := Num(val); isNum {
			v.Number = &f
			if before, since := compareWith(in.Hist, t.Compare, in.Now); before != nil {
				prev, _ := Measure(before, t.Value)
				if p, ok := Num(prev); ok && p != 0 {
					c := (f - p) / math.Abs(p)
					v.Change, v.Since = &c, since
				}
			}
			hist := in.Hist
			if len(hist) > 12 {
				hist = hist[:12]
			}
			for _, p := range Trend(hist, t.Value) {
				v.Spark = append(v.Spark, p.Value)
			}
		}
	case "chart":
		if t.Chart == "trend" {
			if rec.Format == "text" {
				wrong("a trend needs rows or a value")
				return
			}
			v.Points = Trend(in.Hist, t.Value)
		} else {
			if rec.Format != "rows" {
				wrong("a bar, column or line chart needs a table (or choose Trend)")
				return
			}
			v.Points = GroupBy(rec, t.By, t.Value)
		}
		if len(v.Points) == 0 {
			v.State, v.Note = "empty", textOr(t.Empty, "Nothing to chart.")
		}
	case "table":
		if rec.Format != "rows" {
			wrong("a table tile needs rows")
			return
		}
		p := Rows(rec, t.Columns, RowQuery{Page: 1, Size: TablePageSize(t.H)})
		v.Table = &p
		if p.Total == 0 {
			v.State, v.Note = "empty", textOr(t.Empty, "No rows.")
		}
	case "picture":
		if t.Asset == "" {
			v.State, v.Note, v.Tone, v.Action = "waiting", "Choose a picture for this tile.", "info", "edit"
			return
		}
		if in.Picture == nil {
			return
		}
		svg, image, err := in.Picture(t.Asset)
		if err != nil {
			v.State, v.Note, v.Tone, v.Action = "waiting", fmt.Sprintf("The picture %s cannot be read: %v", t.Asset, err), "error", "edit"
			return
		}
		rows, cols := tableOf(rec)
		p := ResolvePicture(t, rows, cols, svg, image)
		v.Picture = &p
		if len(p.Missing) > 0 && v.Note == "" {
			v.Note, v.Tone = fmt.Sprintf("%s no shape in the picture: %s.", countRows(len(p.Missing)), strings.Join(p.Missing[:min(len(p.Missing), 6)], ", ")), "warn"
		}
		if p.Problem != "" {
			v.Note, v.Tone, v.Action = p.Problem, "error", "edit"
		}
	case "html":
		rows, _ := tableOf(rec)
		v.HTML = FillHTML(t.HTML, rows, t.Rules)
		if strings.TrimSpace(v.HTML) == "" {
			v.State, v.Note = "empty", textOr(t.Empty, "Nothing to show.")
		}
	case "card":
		rows, cols := tableOf(rec)
		if len(rows) == 0 {
			v.State, v.Note = "empty", textOr(t.Empty, "No rows.")
			return
		}
		c := MakeCard(rows[0], cols, t.Heading, t.Fields, t.Rules)
		if t.Click != nil {
			c.Row = TextRows(rows, cols, 1)[0]
		}
		v.Card, v.Status = &c, c.Status
	case "text":
		v.Text = FillText(t.Text, rec)
		if strings.TrimSpace(v.Text) == "" {
			v.State, v.Note = "empty", textOr(t.Empty, "Nothing to show.")
		}
	}
}

func countRows(n int) string {
	if n == 1 {
		return "1 row has"
	}
	return strconv.Itoa(n) + " rows have"
}

func textOr(s, def string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return def
}

var textVarRE = regexp.MustCompile(`\{\{\s*([a-zA-Z_][\w.\- ]*?)\s*\}\}`)

// FillText fills a text tile's template from a record: {{value}},
// {{count}}, {{at}} and {{row.<column>}} (the first row). An empty
// template shows a text dataset's text, or a value dataset's value.
func FillText(tpl string, r *Record) string {
	if strings.TrimSpace(tpl) == "" {
		switch r.Format {
		case "text":
			return r.Text
		case "value":
			return Format(r.Value)
		}
		return ""
	}
	return textVarRE.ReplaceAllStringFunc(tpl, func(m string) string {
		name := textVarRE.FindStringSubmatch(m)[1]
		switch {
		case name == "value":
			v, _ := Measure(r, "")
			return Format(v)
		case name == "count":
			return strconv.Itoa(len(r.Rows))
		case name == "at":
			return r.At.Local().Format("Mon Jan 2 15:04")
		case strings.HasPrefix(name, "row."):
			if len(r.Rows) == 0 {
				return ""
			}
			return Format(r.Rows[0][strings.TrimPrefix(name, "row.")])
		case strings.HasPrefix(name, "sum.") || strings.HasPrefix(name, "avg.") || strings.HasPrefix(name, "min.") || strings.HasPrefix(name, "max."):
			fn, col, _ := strings.Cut(name, ".")
			v, _ := measureRows(r.Rows, fn, col, false)
			return Format(v)
		}
		return m
	})
}

// Format shows a value: numbers with thousands separators and at most
// two decimals.
func Format(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case float64:
		if math.Abs(x) >= 1e15 || x != x {
			return strconv.FormatFloat(x, 'g', 6, 64)
		}
		s := strconv.FormatFloat(math.Round(x*100)/100, 'f', -1, 64)
		whole, frac, _ := strings.Cut(s, ".")
		neg := strings.HasPrefix(whole, "-")
		whole = strings.TrimPrefix(whole, "-")
		var b strings.Builder
		for i, c := range whole {
			if i > 0 && (len(whole)-i)%3 == 0 {
				b.WriteByte(',')
			}
			b.WriteRune(c)
		}
		out := b.String()
		if neg {
			out = "-" + out
		}
		if frac != "" {
			out += "." + frac
		}
		return out
	case bool:
		if x {
			return "Yes"
		}
		return "No"
	}
	return cellText(v)
}

// Ago is how long ago t was, in words: "just now", "5 min ago", "3 hours
// ago", "yesterday", "4 days ago".
func Ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		n := int(d.Hours())
		if n == 1 {
			return "an hour ago"
		}
		return fmt.Sprintf("%d hours ago", n)
	case d < 48*time.Hour:
		return "yesterday"
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

// When names a past time: "today 9:00", "yesterday 9:00", "Mon 9:00", or
// a date further back.
func When(now, t time.Time) string {
	t, now = t.Local(), now.Local()
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Date()
	days := int(time.Date(y1, m1, d1, 0, 0, 0, 0, time.Local).Sub(time.Date(y2, m2, d2, 0, 0, 0, 0, time.Local)).Hours() / 24)
	switch {
	case days == 0:
		return "today " + t.Format("15:04")
	case days == 1:
		return "yesterday " + t.Format("15:04")
	case days < 7:
		return t.Format("Mon 15:04")
	}
	return t.Format("Jan 2")
}

func age(d time.Duration) string {
	switch {
	case d < 48*time.Hour:
		n := int(d.Hours())
		if n == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", n)
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// ShownTitle is a tile's title as shown. Dashboards made from a flow
// before titles were put in words carry the dataset's id
// ("account-restriction-total") and "<id> (rows)" for the count of its
// rows; those read as words ("Account restriction total", "Number of
// account restriction categories"). A title a person wrote is left alone.
func ShownTitle(title string) string {
	if base, ok := strings.CutSuffix(title, " (rows)"); ok && isID(base) {
		return "Number of " + textutil.LowerFirst(textutil.Words(base))
	}
	if isID(title) {
		return textutil.Words(title)
	}
	return title
}

// isID: one lower-case word joined by - or _, as a dataset's name is.
func isID(s string) bool {
	return s != "" && !strings.ContainsAny(s, " \t") && strings.ContainsAny(s, "-_") && strings.ToLower(s) == s
}
