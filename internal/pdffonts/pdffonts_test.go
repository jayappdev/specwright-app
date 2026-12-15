package pdffonts

import "testing"

func TestWidth(t *testing.T) {
	for _, c := range []struct {
		font string
		ch   byte
		want int
		ok   bool
	}{
		{"Helvetica", 'a', 556, true},
		{"Helvetica-Bold", 'b', 611, true},
		{"ABCDEF+Arial-BoldMT", 'b', 611, true},
		{"Helvetica-Bold", 0x93, 500, true},
		{"Courier", 'W', 600, true},
		{"Times-Roman", 'a', 0, false},
	} {
		if w, ok := Width(c.font, c.ch); w != c.want || ok != c.ok {
			t.Errorf("Width(%s, %q) = %d %v, want %d %v", c.font, c.ch, w, ok, c.want, c.ok)
		}
	}
}
