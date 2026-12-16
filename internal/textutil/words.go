package textutil

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Words turns an id such as "account-restriction-categories" or
// "total_value" into words a person reads: "Account restriction
// categories", "Total value". Text that already has spaces is left as it
// is (it was written for people), apart from a capital first letter.
func Words(s string) string {
	s = strings.TrimSpace(s)
	if !strings.ContainsAny(s, " \t") {
		s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == '.' }), " ")
	}
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// LowerFirst lowers the first letter of a title so it reads inside a
// sentence ("Number of open tickets"), unless the first word is an
// acronym or a name in capitals ("SLA breaches" stays).
func LowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	if r2, _ := utf8.DecodeRuneInString(s[n:]); unicode.IsUpper(r2) {
		return s
	}
	return string(unicode.ToLower(r)) + s[n:]
}
