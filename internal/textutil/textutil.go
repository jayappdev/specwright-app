// Package textutil holds the small string helpers that several packages
// used to keep private copies of.
package textutil

import (
	"strings"
	"unicode/utf8"
)

// FirstNonEmpty returns the first argument that is not "", or "".
func FirstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// FirstNonBlank returns the first argument that has something besides
// white space, unchanged, or "".
func FirstNonBlank(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// Clip shortens s to at most n bytes and adds "…" when it cut something.
// The cut moves back to the start of a character, so it never leaves half
// of a UTF-8 sequence behind (which JSON encoders turn into U+FFFD).
func Clip(s string, n int) string {
	if n < 0 {
		n = 0
	}
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// ClipLine puts s on one line (each run of white space becomes one space)
// and clips it to n bytes, as Clip does: for quoting what someone typed in a
// message.
func ClipLine(s string, n int) string {
	return Clip(strings.Join(strings.Fields(s), " "), n)
}

// FirstLine returns the first line of s that is not blank, trimmed of white
// space, or "".
func FirstLine(s string) string {
	for s != "" {
		line := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			line, s = s[:i], s[i+1:]
		} else {
			s = ""
		}
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}
