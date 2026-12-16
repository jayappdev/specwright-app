package builtin

// read_document: the text and tables of PDF, Word, PowerPoint and Excel
// files (internal/kbfiles reads them; knowledge bases use the same code),
// by page, slide or sheet, so an AI step can read an analyst's inputs
// without a conversion step first.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"workflowstudio/internal/kbfiles"
)

const (
	docDefaultChars = 40000
	docMaxChars     = 200000
	docMaxFiles     = 10
)

func readDocument(_ context.Context, b *Box, a args) (string, error) {
	paths := a.strs("paths")
	if p := a.str("path"); p != "" {
		paths = append([]string{p}, paths...)
	}
	if len(paths) == 0 {
		return "", errors.New(`give "path" (or "paths"): a PDF, Word, PowerPoint or Excel file in the workspace`)
	}
	if len(paths) > docMaxFiles {
		return "", fmt.Errorf("at most %d documents per call", docMaxFiles)
	}
	budget := a.num("max_chars", docDefaultChars, 1000, docMaxChars)
	sel, err := parsePages(a.str("pages"))
	if err != nil {
		return "", err
	}
	sheet := strings.TrimSpace(a.str("sheet"))
	outline := a.flag("outline")
	var out strings.Builder
	for i, path := range paths {
		if i > 0 {
			out.WriteString("\n\n")
		}
		abs, rel, err := b.resolve(path)
		if err == nil {
			var kind string
			var parts []kbfiles.Part
			kind, parts, err = kbfiles.Document(abs)
			if err == nil {
				budget = writeDocument(&out, rel, kind, parts, sel, sheet, outline, budget)
				continue
			}
			rel = path
		}
		if errors.Is(err, fs.ErrNotExist) {
			// The system's own words differ (Windows: "The system cannot
			// find the file specified") and carry the full path.
			err = fmt.Errorf("%s: no such file", path)
		}
		if len(paths) == 1 {
			return "", err
		}
		fmt.Fprintf(&out, "== %s: %v", path, err)
	}
	return strings.TrimSpace(out.String()), nil
}

// writeDocument writes one document's chosen parts within budget
// characters and returns what is left of the budget.
func writeDocument(out *strings.Builder, rel, kind string, parts []kbfiles.Part, sel pageSet, sheet string, outline bool, budget int) int {
	unit := map[string]string{"PDF": "page", "PowerPoint": "slide", "Excel": "sheet"}[kind]
	head := fmt.Sprintf("== %s (%s", rel, kind)
	if unit != "" {
		head += fmt.Sprintf(", %d %s", len(parts), unitWord(len(parts), unit))
	}
	var chosen []int
	for i, pt := range parts {
		if sel != nil && !sel[i+1] {
			continue
		}
		if sheet != "" && !strings.EqualFold(pt.Title, sheet) {
			continue
		}
		chosen = append(chosen, i)
	}
	if sheet != "" && len(chosen) == 0 {
		var names []string
		for _, pt := range parts {
			names = append(names, pt.Title)
		}
		fmt.Fprintf(out, "%s)\nNo sheet named %q. Its sheets: %s", head, sheet, strings.Join(names, ", "))
		return budget
	}
	if len(chosen) < len(parts) && unit != "" {
		head += fmt.Sprintf("; %s shown: %s", unitWord(2, unit), pageList(chosen))
	}
	out.WriteString(head + ")\n")
	if outline {
		for _, i := range chosen {
			pt := parts[i]
			title := pt.Title
			if title == "" {
				title = "text"
			}
			first := firstWords(pt.Text, 12)
			fmt.Fprintf(out, "%s: %d characters%s\n", title, len([]rune(pt.Text)), first)
		}
		return budget
	}
	shown := make([]kbfiles.Part, 0, len(chosen))
	for n, i := range chosen {
		pt := parts[i]
		if budget <= 0 {
			rest := chosen[n:]
			fmt.Fprintf(out, "\n… stopped at max_chars. Not shown: %s %s; read them with pages=%s.", unitWord(len(rest), textOr(unit, "part")), pageList(rest), pageList(rest))
			break
		}
		r := []rune(pt.Text)
		if len(r) > budget {
			pt.Text = string(r[:budget]) + fmt.Sprintf("\n… cut at max_chars (%d of %d characters of this %s)", budget, len(r), textOr(unit, "document"))
			budget = 0
		} else {
			budget -= len(r)
		}
		shown = append(shown, pt)
	}
	text := kbfiles.JoinParts(shown)
	if len(shown) == 1 && unit == "sheet" && strings.TrimSpace(text) != "" {
		text = "## " + shown[0].Title + "\n\n" + text // one sheet of several: say which
	}
	if strings.TrimSpace(text) == "" {
		switch kind {
		case "PDF":
			text = "No text found: the pages may be scanned images, which need OCR first."
		default:
			text = "No text found."
		}
	}
	out.WriteString(text)
	return budget
}

// pageSet is the parts asked for, numbered from 1; nil means all.
type pageSet map[int]bool

// parsePages reads "3", "1-4", "2,5,9-12".
func parsePages(s string) (pageSet, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	set := pageSet{}
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		lo, hi, rng := strings.Cut(f, "-")
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b := a
		var err2 error
		if rng {
			b, err2 = strconv.Atoi(strings.TrimSpace(hi))
		}
		if err1 != nil || err2 != nil || a < 1 || b < a || b-a > 10000 {
			return nil, fmt.Errorf(`pages %q: use numbers from 1, ranges and commas, e.g. "1-3,7"`, s)
		}
		for n := a; n <= b; n++ {
			set[n] = true
		}
	}
	return set, nil
}

// pageList writes 0-based indexes as 1-based ranges: "1-3,7".
func pageList(idx []int) string {
	var parts []string
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && idx[j+1] == idx[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d-%d", idx[i]+1, idx[j]+1))
		} else {
			parts = append(parts, strconv.Itoa(idx[i]+1))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

// unitWord: "page" or "pages".
func unitWord(n int, unit string) string {
	if n == 1 {
		return unit
	}
	return unit + "s"
}

func textOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// firstWords: ` — "the first words …"`, or "" for an empty part.
func firstWords(t string, n int) string {
	w := strings.Fields(t)
	if len(w) == 0 {
		return " (empty)"
	}
	more := ""
	if len(w) > n {
		w, more = w[:n], " …"
	}
	return fmt.Sprintf(" — %q", strings.Join(w, " ")+more)
}
