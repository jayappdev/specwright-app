package textutil

import "testing"

func TestFirstNonEmpty(t *testing.T) {
	if got := FirstNonEmpty("", "", "b", "c"); got != "b" {
		t.Errorf("FirstNonEmpty = %q", got)
	}
	if got := FirstNonEmpty(" ", "b"); got != " " {
		t.Errorf("a space is not empty: got %q", got)
	}
	if got := FirstNonEmpty(); got != "" {
		t.Errorf("no arguments: %q", got)
	}
}

func TestFirstNonBlank(t *testing.T) {
	if got := FirstNonBlank(" \n", "", " b "); got != " b " {
		t.Errorf("FirstNonBlank = %q", got)
	}
	if got := FirstNonBlank("\t"); got != "" {
		t.Errorf("all blank: %q", got)
	}
}

func TestClip(t *testing.T) {
	cases := []struct {
		s    string
		n    int
		want string
	}{
		{"hello", 5, "hello"},
		{"hello", 3, "hel…"},
		{"", 3, ""},
		{"héllo", 2, "h…"}, // é is two bytes: the cut does not split it
		{"héllo", 3, "hé…"},
		{"日本語", 4, "日…"},
		{"abc", 0, "…"},
		{"abc", -1, "…"},
	}
	for _, c := range cases {
		if got := Clip(c.s, c.n); got != c.want {
			t.Errorf("Clip(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	cases := map[string]string{
		"":                 "",
		"one":              "one",
		"one\ntwo":         "one",
		"\n\n  one  \ntwo": "one",
		" \r\n\tx\r\n":     "x",
		"\n \n":            "",
	}
	for in, want := range cases {
		if got := FirstLine(in); got != want {
			t.Errorf("FirstLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClipLine(t *testing.T) {
	if got := ClipLine("a\n  b\tc", 10); got != "a b c" {
		t.Fatalf("one line: %q", got)
	}
	if got := ClipLine("héllo world", 2); got != "h…" {
		t.Fatalf("clipped at a character's start: %q", got)
	}
}
