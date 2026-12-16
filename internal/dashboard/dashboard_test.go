package dashboard

import (
	"os"
	"strings"
	"testing"
	"time"
)

const tickets = `[{"id":"OPS-1","team":"Payments","age":12,"cost":"$1,200"},
 {"id":"OPS-2","team":"Search","age":3,"cost":"300"},
 {"id":"OPS-3","team":"Payments","age":20,"cost":"50"}]`

func TestBuild(t *testing.T) {
	r, err := Build(tickets, "rows")
	if err != nil || len(r.Rows) != 3 || strings.Join(r.Columns, ",") != "id,team,age,cost" {
		t.Fatalf("rows: %+v %v", r, err)
	}
	r, err = Build("id,team\nA,x\nB,y\n", "rows")
	if err != nil || len(r.Rows) != 2 || r.Rows[1]["team"] != "y" {
		t.Fatalf("csv: %+v %v", r, err)
	}
	if r, err = Build(" 1,234.5 \n", "value"); err != nil || r.Value != 1234.5 {
		t.Fatalf("value: %+v %v", r, err)
	}
	if r, err = Build(`{"open": 58}`, "value"); err != nil || r.Value != 58.0 {
		t.Fatalf("value object: %+v %v", r, err)
	}
	if _, err = Build(`[1,2]`, "value"); err == nil {
		t.Fatal("a list is not a value")
	}
	if r, _ = Build("# Hi", "text"); r.Text != "# Hi" {
		t.Fatalf("text: %+v", r)
	}
}

func TestMeasureAndGroup(t *testing.T) {
	r, _ := Build(tickets, "rows")
	for expr, want := range map[string]string{"": "3", "count()": "3", "sum(cost)": "1,550", "avg(age)": "11.67", "max(age)": "20", "team": "Payments"} {
		v, ok := Measure(&r, expr)
		if !ok || Format(v) != want {
			t.Errorf("Measure(%q) = %v %v, want %s", expr, v, ok, want)
		}
	}
	pts := GroupBy(&r, "team", "sum(age)")
	if len(pts) != 2 || pts[0] != (Point{"Payments", 32}) || pts[1] != (Point{"Search", 3}) {
		t.Errorf("GroupBy = %+v", pts)
	}
	if _, _, err := parseMeasure("median(age)"); err == nil {
		t.Error("median() is not a measure")
	}
}

func TestRows(t *testing.T) {
	r, _ := Build(tickets, "rows")
	p := Rows(&r, []string{"id", "age"}, RowQuery{Page: 1, Size: 2, Sort: "age", Desc: true})
	if p.Total != 3 || len(p.Rows) != 2 || p.Rows[0][0] != "OPS-3" || p.Rows[1][0] != "OPS-1" {
		t.Fatalf("sorted page: %+v", p)
	}
	p = Rows(&r, nil, RowQuery{Page: 9, Size: 2, Search: "payments 12"})
	if p.Total != 1 || p.Page != 1 || p.Rows[0][0] != "OPS-1" {
		t.Fatalf("search: %+v", p)
	}
}

func TestSaveHistoryAndKeep(t *testing.T) {
	root := t.TempDir()
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i, v := range []string{"10", "12", "15"} {
		r, _ := Build(v, "value")
		r.Flow, r.Name, r.Run, r.At = "weekly", "open", "run-"+v, t0.Add(time.Duration(i)*time.Hour)
		if err := SaveRecord(root, r, 2); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond) // the files' times order them
	}
	h := History(root, "weekly", "open", 0)
	if len(h) != 2 || h[0].Value != 15.0 || h[1].Value != 12.0 {
		t.Fatalf("history: %+v", h)
	}
	if Latest(root, "weekly", "nope") != nil || LastAttempt(root, "weekly", "open") != nil {
		t.Fatal("nothing should be there")
	}
	_ = SaveAttempt(root, "weekly", "open", Attempt{Run: "run-16", Status: "failed", Error: "boom"})
	if a := LastAttempt(root, "weekly", "open"); a == nil || a.Status != "failed" {
		t.Fatalf("attempt: %+v", a)
	}
	if err := SaveRecord(root, Record{Flow: "../x", Name: "open"}, 1); err == nil {
		t.Fatal("a bad flow id must be refused")
	}
}

func TestResolveNotes(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local)
	rec, _ := Build(tickets, "rows")
	rec.Run, rec.At = "r1", now.Add(-26*time.Hour)
	older := rec
	older.Rows = older.Rows[:2]
	older.Run, older.At = "r0", now.Add(-50*time.Hour)
	flowOK := FlowInfo{ID: "weekly", Name: "Weekly tickets", Exists: true}
	stat := Tile{ID: "t1", Type: "stat", Data: &Binding{"weekly", "open"}, FreshHours: 24}

	v := Resolve(stat, Inputs{Flow: flowOK, Now: now})
	if v.State != "waiting" || v.Action != "run" || !strings.Contains(v.Note, "has not run") {
		t.Errorf("never run: %+v", v)
	}
	v = Resolve(stat, Inputs{Rec: &rec, Hist: []Record{rec, older}, Flow: flowOK, Now: now})
	if v.Value != "3" || v.Change == nil || *v.Change != 0.5 || v.Action != "run" || !strings.Contains(v.Note, "26 hours old") {
		t.Errorf("stale stat: %+v", v)
	}
	failed := &Attempt{Run: "r2", At: now.Add(-time.Hour), Status: "failed", Error: "timeout", StepTitle: "Fetch tickets"}
	v = Resolve(stat, Inputs{Rec: &rec, Hist: []Record{rec}, Attempt: failed, Flow: flowOK, Now: now})
	if v.Value != "3" || v.ActionRun != "r2" || !strings.Contains(v.Note, "failed at Fetch tickets: timeout") || !strings.HasPrefix(v.Note, "From yesterday") {
		t.Errorf("last good with a failed run: %+v", v)
	}
	msg := stat
	msg.Missing = "message"
	if v = Resolve(msg, Inputs{Rec: &rec, Attempt: failed, Flow: flowOK, Now: now}); v.Value != "" || v.State != "waiting" {
		t.Errorf("message only: %+v", v)
	}
	live := flowOK
	live.Live = &Live{Run: "r3", Status: "review", Started: now}
	if v = Resolve(stat, Inputs{Rec: &rec, Flow: live, Now: now}); !v.Updating || !strings.Contains(v.Note, "review") {
		t.Errorf("review: %+v", v)
	}
	if v = Resolve(stat, Inputs{Flow: FlowInfo{ID: "gone"}, Now: now}); v.Tone != "error" || !strings.Contains(v.Note, "is gone") {
		t.Errorf("missing flow: %+v", v)
	}
	text := Tile{ID: "t2", Type: "table", Data: &Binding{"weekly", "open"}}
	val, _ := Build("7", "value")
	val.Run, val.At = "r1", now
	if v = Resolve(text, Inputs{Rec: &val, Flow: flowOK, Now: now}); v.Tone != "error" || !strings.Contains(v.Note, "needs rows") {
		t.Errorf("wrong kind: %+v", v)
	}
	tx := Tile{ID: "t3", Type: "text", Text: "**{{count}}** open, oldest {{max.age}} days; first {{row.id}}"}
	if got := FillText(tx.Text, &rec); got != "**3** open, oldest 20 days; first OPS-1" {
		t.Errorf("FillText = %q", got)
	}
}

func TestDashboardStore(t *testing.T) {
	root := t.TempDir()
	d, err := New(root, "Ops this week")
	if err != nil || d.ID != "ops-this-week" {
		t.Fatalf("New: %+v %v", d, err)
	}
	d2, _ := New(root, "Ops this week")
	if d2.ID != "ops-this-week-2" {
		t.Fatalf("second id %q", d2.ID)
	}
	d.Pages[0].Tiles = append(d.Pages[0].Tiles, Tile{Type: "chart", Data: &Binding{"weekly", "open"}, Value: "sum(age)"})
	if err := Save(root, d); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root, d.ID)
	if err != nil || got.Pages[0].Tiles[0].ID != "t1" || got.Pages[0].Tiles[0].Chart != "bar" || got.Pages[0].Tiles[0].W != 6 {
		t.Fatalf("Load: %+v %v", got, err)
	}
	got.Pages[0].Tiles[0].Value = "median(x)"
	if err := Save(root, got); err == nil || !strings.Contains(err.Error(), "not a measure") {
		t.Fatalf("a bad measure should be refused: %v", err)
	}
	list, _ := List(root)
	if len(list) != 2 || list[0].Tiles+list[1].Tiles != 1 {
		t.Fatalf("List: %+v", list)
	}
	if err := Delete(root, d2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(root, d2.ID)); !os.IsNotExist(err) {
		t.Fatal("not deleted")
	}
}

func TestSnapshotEscapes(t *testing.T) {
	d := &Dashboard{ID: "x", Name: "Ops <b>"}
	pages := []PageView{{Title: "One", Tiles: []TileView{
		{Type: "chart", W: 6, Chart: "bar", Points: []Point{{"<script>", 3}}},
		{Type: "table", W: 6, Table: &RowPage{Columns: []string{"a"}, Rows: [][]string{{"<img src=x onerror=1>"}}, Total: 1}},
		{Type: "stat", W: 3, Value: "58", Note: "From yesterday.", Tone: "warn"},
	}}}
	html, err := Snapshot(d, pages, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script>", "<img src", "Ops <b>"} {
		if strings.Contains(html, bad) {
			t.Errorf("snapshot has unescaped %q", bad)
		}
	}
	if !strings.Contains(html, `class="note warn"`) || !strings.Contains(html, ">58<") {
		t.Error("snapshot misses the stat or its note")
	}
}

func TestNumberColumns(t *testing.T) {
	r := &Record{Columns: []string{"id", "team", "cost", "age"}, Rows: []map[string]any{
		{"id": "OPS-1", "team": "Pay", "cost": "$1,200", "age": 3.0},
		{"id": "OPS-2", "team": "Web", "cost": 50.0},
	}}
	if got := strings.Join(NumberColumns(r), ","); got != "cost,age" {
		t.Fatalf("got %q", got)
	}
}
