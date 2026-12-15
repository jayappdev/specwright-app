package core

// Spec workflow › Requirements for the tracks besides Feature: the
// project's baseline requirements (baseline/requirements.md, EX- ids,
// written by Discover and kept up to date by each work's last check),
// each with what the open piece of work does to it (impact.json: ADD,
// CHANGE, REMOVE or KEEP) and the tests that cover it.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// TrackReq is one requirement, as the baseline and the work have it.
type TrackReq struct {
	ID         string   `json:"id"`
	Text       string   `json:"text"`
	Module     string   `json:"module,omitempty"`
	Units      []string `json:"units,omitempty"`
	Tests      []string `json:"tests,omitempty"`
	Kind       string   `json:"kind,omitempty"` // what the work does: ADD | CHANGE | REMOVE | KEEP ("" = not touched)
	InBaseline bool     `json:"inBaseline"`
}

// TrackReqs is the Requirements view of a piece of work.
type TrackReqs struct {
	Track    string     `json:"track"`
	Work     string     `json:"work"`   // the work's title ("" when there is none yet)
	Folder   string     `json:"folder"` // its folder
	All      []string   `json:"all"`    // every folder of this kind, newest first
	Source   string     `json:"source"` // the baseline's requirements.md, from the workspace
	Baseline Baseline   `json:"baseline"`
	Reqs     []TrackReq `json:"reqs"`
}

// TrackRequirements is the requirements of a piece of work (its folder's
// name; "" = the one under way or the newest).
func (h *Hub) TrackRequirements(folder string) (TrackReqs, error) {
	root, err := h.need()
	if err != nil {
		return TrackReqs{}, err
	}
	w, err := h.TrackWorkOf(folder)
	if err != nil {
		return TrackReqs{}, err
	}
	out := TrackReqs{Track: w.Track, Work: w.Name, Folder: w.Folder, All: w.All, Baseline: w.Baseline,
		Source: w.Baseline.Path + "/requirements.md", Reqs: []TrackReq{}}
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(out.Source))); err == nil {
		out.Reqs = parseBaselineReqs(string(b))
	}
	if w.Impact == nil {
		return out, nil
	}
	at := map[string]int{}
	for i, r := range out.Reqs {
		at[r.ID] = i
	}
	for _, ir := range w.Impact.Requirements {
		id := strings.TrimSpace(ir.ID)
		if id == "" {
			continue
		}
		i, ok := at[id]
		if !ok { // new with this work (ADD), or one the baseline does not list
			out.Reqs = append(out.Reqs, TrackReq{ID: id, Text: ir.Text})
			i = len(out.Reqs) - 1
			at[id] = i
		}
		r := &out.Reqs[i]
		r.Kind = strings.ToUpper(strings.TrimSpace(ir.Kind))
		if r.Text == "" {
			r.Text = ir.Text
		}
		if len(ir.Tests) > 0 { // the tests that cover it now
			r.Tests = ir.Tests
		}
	}
	return out, nil
}

var (
	// a line that defines a requirement: "- EX-001 …", "### EX-001: …", "**EX-001** …"
	reqLineRE = regexp.MustCompile(`^\s*(?:[-*+]\s+|#{1,6}\s+|\d+[.)]\s+)?(?:\*\*|\[)?(EX-\d+)\b(?:\*\*|\])?\s*[:.—–-]?\s*(.*)$`)
	// "- Tests: …", "Code: …" under a requirement
	reqFieldRE   = regexp.MustCompile(`^\s*(?:[-*+]\s+)?(?:\*\*)?([A-Za-z ]+?)(?:\*\*)?\s*:\s*(.+)$`)
	reqHeadingRE = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

// parseBaselineReqs reads the requirements of a baseline requirements.md,
// in its own order: as list items or headings ("- EX-001 When …", with
// "Tests:" and "Code:" lines under them) or as table rows (an id column,
// and the columns the header names). The module is the heading above.
func parseBaselineReqs(md string) []TrackReq {
	var out []TrackReq
	seen := map[string]bool{}
	module := ""
	var cols map[string]int // the table's columns, by what they hold
	cur := -1               // the requirement fields go to
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "|") {
			cells := tableCells(t)
			if isRuleRow(cells) {
				continue
			}
			if id := firstEX(cells); id == "" {
				cols = headerCols(cells) // a header row
			} else if !seen[id] {
				seen[id] = true
				r := TrackReq{ID: id, Module: module, InBaseline: true}
				pick := func(k string) string {
					if i, ok := cols[k]; ok && i < len(cells) {
						return cleanCell(cells[i])
					}
					return ""
				}
				r.Text = pick("text")
				if r.Text == "" { // no header: the longest cell
					for _, c := range cells {
						if c = cleanCell(c); len(c) > len(r.Text) && !strings.Contains(c, id) {
							r.Text = c
						}
					}
				}
				r.Units = splitList(pick("units"))
				r.Tests = splitList(pick("tests"))
				out = append(out, r)
			}
			cur = -1
			continue
		}
		cols = nil
		if m := reqLineRE.FindStringSubmatch(line); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, TrackReq{ID: m[1], Text: strings.Trim(strings.TrimSpace(m[2]), "*"), Module: module, InBaseline: true})
			cur = len(out) - 1
			continue
		}
		if m := reqHeadingRE.FindStringSubmatch(t); m != nil {
			module = strings.Trim(m[2], "* ")
			cur = -1
			continue
		}
		if cur >= 0 && t != "" {
			if m := reqFieldRE.FindStringSubmatch(line); m != nil {
				r := &out[cur]
				switch k := strings.ToLower(m[1]); {
				case strings.Contains(k, "test"):
					r.Tests = splitList(m[2])
				case strings.Contains(k, "unit") || strings.Contains(k, "code") || strings.Contains(k, "file"):
					r.Units = splitList(m[2])
				}
			} else if !strings.HasPrefix(t, "-") && !strings.HasPrefix(t, "*") && len(out[cur].Text) < 400 {
				out[cur].Text = strings.TrimSpace(out[cur].Text + " " + t) // the requirement goes on
			}
		}
	}
	return out
}

func tableCells(row string) []string {
	row = strings.Trim(strings.TrimSpace(row), "|")
	return strings.Split(row, "|")
}

func isRuleRow(cells []string) bool {
	for _, c := range cells {
		if strings.Trim(strings.TrimSpace(c), ":-") != "" {
			return false
		}
	}
	return true
}

func firstEX(cells []string) string {
	for _, c := range cells {
		if m := reqLineRE.FindStringSubmatch(strings.TrimSpace(c)); m != nil {
			return m[1]
		}
	}
	return ""
}

// headerCols: which column holds the text, the code units and the tests.
func headerCols(cells []string) map[string]int {
	cols := map[string]int{}
	for i, c := range cells {
		switch k := strings.ToLower(cleanCell(c)); {
		case strings.Contains(k, "test"):
			cols["tests"] = i
		case strings.Contains(k, "unit") || strings.Contains(k, "code") || strings.Contains(k, "file"):
			cols["units"] = i
		case strings.Contains(k, "requirement") || strings.Contains(k, "text") || strings.Contains(k, "behaviour") || strings.Contains(k, "behavior") || strings.Contains(k, "ears"):
			if k != "requirement id" {
				cols["text"] = i
			}
		}
	}
	return cols
}

func cleanCell(c string) string {
	c = strings.TrimSpace(c)
	c = strings.ReplaceAll(c, "<br>", " ")
	return strings.Trim(c, "*` ")
}

// splitList: "a, b; c" as its items; "no test", "none" and "-" as none.
// A comma inside parentheses or backticks, or between digits (File.java:18,26),
// does not split; a markdown link is its text.
func splitList(s string) []string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(strings.Trim(s, ".* ")) {
	case "", "-", "—", "none", "no test", "no tests", "n/a":
		return nil
	}
	s = mdLinkRE.ReplaceAllString(s, "$1")
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		p = strings.ReplaceAll(p, "`", "")
		if p = strings.Trim(p, "* "); p != "" {
			out = append(out, p)
		}
	}
	depth, tick, from := 0, false, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '`':
			tick = !tick
		case c == '(' && !tick:
			depth++
		case c == ')' && !tick && depth > 0:
			depth--
		case (c == ',' || c == ';') && !tick && depth == 0:
			if c == ',' && i > 0 && i+1 < len(s) && isDigit(s[i-1]) && isDigit(s[i+1]) {
				continue
			}
			add(s[from:i])
			from = i + 1
		}
	}
	add(s[from:])
	return out
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
