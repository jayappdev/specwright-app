package core

// Clashing preferences: two preferences about the same thing with
// different values ("amounts in €" and "amounts in $"; "leave out test
// accounts" and "include test accounts"; "the fiscal year starts in April"
// and "… in July"). The person is asked which one wins; until then the
// newer one is the one sent to the AI. No AI call: the words decide.

import (
	"regexp"
	"slices"
	"strings"

	"workflowstudio/internal/memory"
)

// valueWords: words that are a preference's value rather than its subject,
// by kind (two preferences with the same subject and different values of
// a kind clash)
var valueWords = map[string]map[string]string{
	"currency": {"€": "eur", "eur": "eur", "euro": "eur", "euros": "eur", "$": "usd", "usd": "usd", "dollar": "usd", "dollars": "usd",
		"£": "gbp", "gbp": "gbp", "pound": "gbp", "pounds": "gbp", "sterling": "gbp", "¥": "jpy", "yen": "jpy", "jpy": "jpy",
		"chf": "chf", "franc": "chf", "francs": "chf", "inr": "inr", "rupee": "inr", "rupees": "inr", "₹": "inr"},
	"polarity": {"no": "-", "not": "-", "never": "-", "without": "-", "exclude": "-", "excluding": "-", "leave": "-", "omit": "-", "skip": "-", "drop": "-", "hide": "-",
		"always": "+", "include": "+", "including": "+", "with": "+", "keep": "+", "show": "+", "add": "+"},
	"month": {"january": "1", "jan": "1", "february": "2", "feb": "2", "march": "3", "mar": "3", "april": "4", "apr": "4", "may": "5", "june": "6", "jun": "6",
		"july": "7", "jul": "7", "august": "8", "aug": "8", "september": "9", "sep": "9", "sept": "9", "october": "10", "oct": "10",
		"november": "11", "nov": "11", "december": "12", "dec": "12"},
	"day": {"monday": "1", "mon": "1", "tuesday": "2", "tue": "2", "wednesday": "3", "wed": "3", "thursday": "4", "thu": "4",
		"friday": "5", "fri": "5", "saturday": "6", "sat": "6", "sunday": "7", "sun": "7"},
}

// fillerWords carry no subject ("amounts in €": the subject is amounts)
var fillerWords = map[string]bool{"in": true, "the": true, "a": true, "an": true, "of": true, "to": true, "for": true, "on": true, "at": true,
	"by": true, "and": true, "or": true, "is": true, "are": true, "be": true, "as": true, "use": true, "please": true, "out": true, "all": true,
	"starts": true, "start": true, "begins": true, "begin": true, "always": true}

var clashWordRE = regexp.MustCompile(`[\p{L}\p{N}]+|[€$£¥₹]`)

// prefParts splits a preference into its subject words and its values
// (kind → the values of that kind; a number is a value of kind "number")
func prefParts(text string) (subject []string, values map[string][]string) {
	values = map[string][]string{}
	for _, w := range clashWordRE.FindAllString(strings.ToLower(text), -1) {
		isValue := false
		for kind, words := range valueWords {
			if v, ok := words[w]; ok {
				values[kind] = append(values[kind], v)
				isValue = true
			}
		}
		switch {
		case isValue:
		case w[0] >= '0' && w[0] <= '9':
			values["number"] = append(values["number"], w)
		case !fillerWords[w] && len([]rune(w)) > 2:
			subject = append(subject, w)
		}
	}
	return subject, values
}

// clashes: whether two preferences are about the same thing and differ
// on it: a subject word in common and different values of one kind
// (currency, month, weekday, number), or the same subject with one
// including and the other leaving out
func clashes(a, b string) bool {
	if strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " ")) {
		return false
	}
	sa, va := prefParts(a)
	sb, vb := prefParts(b)
	shared := overlap(sa, sb)
	if shared == 0 {
		return false
	}
	for _, kind := range []string{"currency", "month", "day", "number"} {
		x, y := va[kind], vb[kind]
		if len(x) == 0 || len(y) == 0 {
			continue
		}
		slices.Sort(x)
		slices.Sort(y)
		if !slices.Equal(slices.Compact(x), slices.Compact(y)) {
			return true
		}
	}
	out := func(v map[string][]string) bool { return slices.Contains(v["polarity"], "-") }
	return out(va) != out(vb) && shared == len(sa) && shared == len(sb)
}

// clashWith: the Chatflow's preference (or one for all Chatflows) that p
// clashes with, other than p itself
func clashWith(db *memory.DB, fam string, p memory.Memory) (memory.Memory, bool) {
	prefs, _ := db.Top(fam, memory.Preference, 1, 50)
	all, _ := db.Top(memory.Everywhere, memory.Preference, 1, 50)
	for _, o := range append(prefs, all...) {
		if o.ID != p.ID && clashes(p.Text, o.Text) {
			return o, true
		}
	}
	return memory.Memory{}, false
}

// withoutClashes: of preferences that clash, only the one the person
// chose (kept or pinned over guessed), else the newest
func withoutClashes(prefs []memory.Memory) []memory.Memory {
	rank := func(m memory.Memory) int {
		r := 0
		if m.Pinned {
			r += 2
		}
		if m.Status == memory.Kept {
			r++
		}
		return r
	}
	var out []memory.Memory
	for i, p := range prefs {
		beaten := false
		for j, o := range prefs {
			if i == j || !clashes(p.Text, o.Text) {
				continue
			}
			if rank(o) > rank(p) || (rank(o) == rank(p) && o.LastUsed.After(p.LastUsed)) {
				beaten = true
				break
			}
		}
		if !beaten {
			out = append(out, p)
		}
	}
	return out
}
