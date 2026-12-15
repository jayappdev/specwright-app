// Package pdffonts holds the widths of the standard PDF fonts that
// Workflow Studio's PDFs use (Helvetica and Courier, in WinAnsiEncoding): the
// PDF writer (builtin/pdf.go) wraps text by them, and the PDF reader
// (kbfiles/pdf.go) uses them to tell a gap between words from text that
// carries on, as these fonts' widths are not written into the file.
package pdffonts

import "strings"

// widths of characters 32–126 in 1/1000 em (the fonts' published metrics)
var helvW = []int{278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, 333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584}
var helvBW = []int{278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611, 975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556, 333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584}

// highW: widths of the signs above 126 that are not 556 (Helvetica)
var highW = map[byte]int{0x85: 1000, 0x91: 222, 0x92: 222, 0x93: 333, 0x94: 333, 0x95: 350, 0x97: 1000, 0x99: 1000, 0xA0: 278, 0xA9: 737, 0xAE: 737, 0xB0: 400, 0xB7: 278}

// Width is a character's width in thousandths of the font size, for a
// standard font by its PDF name (a subset prefix such as "ABCDEF+" and the
// Arial names, which share Helvetica's metrics, are allowed); false for a
// font whose widths are not known here.
func Width(font string, c byte) (int, bool) {
	if i := strings.IndexByte(font, '+'); i >= 0 {
		font = font[i+1:]
	}
	font = strings.ReplaceAll(font, "Arial", "Helvetica")
	switch {
	case strings.HasPrefix(font, "Courier"):
		return 600, true
	case !strings.HasPrefix(font, "Helvetica"):
		return 0, false
	}
	bold := strings.Contains(font, "Bold")
	tbl := helvW
	if bold {
		tbl = helvBW
	}
	switch {
	case c >= 32 && c <= 126:
		return tbl[c-32], true
	case highW[c] != 0:
		w := highW[c]
		if bold && (c == 0x91 || c == 0x92 || c == 0x93 || c == 0x94) {
			w += 167 // the bold quotes are wider
		}
		return w, true
	}
	return 556, true
}
