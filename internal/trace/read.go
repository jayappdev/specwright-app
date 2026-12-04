package trace

// Shared by the index's answers (index.go): cutting a long section, sizes.

import (
	"fmt"
	"strings"
)

func clip(title, text string, maxChars int) (string, int, error) {
	if maxChars <= 0 {
		maxChars = 12000
	}
	note := ""
	if len(text) > maxChars {
		cut := strings.LastIndex(text[:maxChars], "\n")
		if cut < maxChars/2 {
			cut = maxChars
		}
		note = fmt.Sprintf("\n\n[cut at %d of %d characters: read a subsection for the rest]", cut, len(text))
		text = text[:cut]
	}
	out := "# " + title + "\n\n" + text + note
	return out, Tokens(out), nil
}

func k(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}
