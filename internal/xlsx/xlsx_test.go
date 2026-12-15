package xlsx

import (
	"bytes"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	when := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	at := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	var buf bytes.Buffer
	err := Write(&buf, []NewSheet{
		{Name: "Orders", Header: []string{"id", "customer", "total", "paid", "placed", "at", "sum"}, Rows: [][]any{
			{1.0, "Ada <& Co>", 12.5, true, when, at, Formula("C2*2")},
			{2.0, "=HYPERLINK(\"x\")", -3.0, false, nil, nil, nil},
			{3.0, "  spaced  ", 1e21, nil, nil, nil, nil},
		}},
		{Name: "Notes", Rows: [][]any{{"only text\twith a tab"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[0].Name != "Orders" || wb.Sheet("notes") == nil {
		t.Fatalf("sheets %+v", wb.Sheets)
	}
	s := wb.Sheets[0]
	if s.Rows != 4 || s.Cols != 7 {
		t.Fatalf("size %d×%d", s.Rows, s.Cols)
	}
	checks := map[[2]int]any{
		{0, 0}: "id", {1, 0}: 1.0, {1, 1}: "Ada <& Co>", {1, 2}: 12.5, {1, 3}: true, {1, 4}: when, {1, 5}: at,
		{2, 1}: "=HYPERLINK(\"x\")", {2, 3}: false, {3, 1}: "  spaced  ", {3, 2}: 1e21,
	}
	for k, want := range checks {
		got := s.Get(k[0], k[1]).Value
		if tw, ok := want.(time.Time); ok {
			if gt, ok := got.(time.Time); !ok || !gt.Equal(tw) {
				t.Errorf("%v: got %v, want %v", k, got, want)
			}
			continue
		}
		if got != want {
			t.Errorf("%v: got %#v, want %#v", k, got, want)
		}
	}
	if f := s.Get(1, 6).Formula; f != "C2*2" {
		t.Errorf("formula %q", f)
	}
	if s.Get(2, 1).Formula != "" {
		t.Error("text that starts with = was written as a formula")
	}
	if v := wb.Sheet("Notes").Get(0, 0).Value; v != "only text\twith a tab" {
		t.Errorf("notes %q", v)
	}
}

func TestSerialDates(t *testing.T) {
	for serial, want := range map[float64]string{
		1:          "1900-01-01",
		59:         "1900-02-28",
		61:         "1900-03-01",
		45000:      "2023-03-15",
		46371.5:    "2026-12-15T12:00",
		25569:      "1970-01-01",
		45000.0001: "2023-03-15T00:00",
	} {
		got := SerialTime(serial, false)
		f := "2006-01-02"
		if len(want) > 10 {
			f = "2006-01-02T15:04"
		}
		if got.Format(f) != want {
			t.Errorf("%v: got %s, want %s", serial, got.Format(f), want)
		}
		if serial > 61 {
			if back := TimeSerial(got); back-serial > 1e-6 || serial-back > 1e-6 {
				t.Errorf("%v: back to %v", serial, back)
			}
		}
	}
	if got := SerialTime(0, true).Format("2006-01-02"); got != "1904-01-01" {
		t.Errorf("1904 system: %s", got)
	}
}

func TestIsDateFormat(t *testing.T) {
	for code, want := range map[string]bool{
		"yyyy-mm-dd": true, "d/m/yy h:mm": true, "[h]:mm:ss": true, "mmm yyyy": true,
		"0.00": false, "#,##0": false, `0.0 "days"`: false, "[Red]0.00": false, "General": false,
		`#,##0" ms"`: false, "0%": false, `_-* #,##0_-`: false,
	} {
		if got := isDateFormat(code); got != want {
			t.Errorf("%q: got %v, want %v", code, got, want)
		}
	}
}

func TestRefsAndRanges(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA", 16383: "XFD"} {
		if got := ColName(i); got != want {
			t.Errorf("ColName(%d) = %s, want %s", i, got, want)
		}
		if _, c, ok := ParseRef(want + "1"); !ok || c != i {
			t.Errorf("ParseRef(%s1) = %d %v", want, c, ok)
		}
	}
	for in, want := range map[string]Range{
		"A1:D20": {0, 0, 19, 3}, "$B$5": {4, 1, 4, 1}, "D20:A1": {0, 0, 19, 3},
		"A:C": {0, 0, -1, 2}, "2:10": {1, 0, 9, -1}, "Sales!B2:C3": {1, 1, 2, 2}, "": {0, 0, -1, -1},
	} {
		got, err := ParseRange(in)
		if err != nil || got != want {
			t.Errorf("%q: got %+v %v, want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"A0", "1A", "A1:", "XFE1", "3:2", "hello world"} {
		if _, err := ParseRange(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestSheetNames(t *testing.T) {
	if n, _ := SheetName("", 2); n != "Sheet3" {
		t.Error(n)
	}
	if _, err := SheetName("a/b", 0); err == nil {
		t.Error("a slash is not allowed")
	}
	if n, _ := SheetName("A very long sheet name that goes on and on", 0); len([]rune(n)) != 31 {
		t.Error(n)
	}
	var buf bytes.Buffer
	if err := Write(&buf, []NewSheet{{Name: "Same"}, {Name: "same"}}); err == nil {
		t.Error("two sheets with the same name were written")
	}
}

func TestReadRefusesOtherFiles(t *testing.T) {
	if _, err := Read(bytes.NewReader([]byte("not a zip")), 9, nil); err == nil {
		t.Error("want an error")
	}
}

func FuzzRead(f *testing.F) {
	var buf bytes.Buffer
	_ = Write(&buf, []NewSheet{{Name: "S", Header: []string{"a"}, Rows: [][]any{{1.0}, {"x"}}}})
	f.Add(buf.Bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = Read(bytes.NewReader(b), int64(len(b)), nil)
	})
}
