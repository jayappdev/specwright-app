package textutil

// What kind of text a tool or step gave, for naming the file it is saved
// in. contentFormat in frontend/src/lib/content.js makes the same guess for showing it;
// testdata/content-formats.json holds the cases both must agree on.

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	reHTML = regexp.MustCompile(`(?i)^\s*(<!doctype|<html|<(div|p|h[1-6]|table|ul|ol|section|article|body|svg)\b)`)
	reMD   = regexp.MustCompile(`(?m)^(#{1,6}\s|\s*[-*+]\s+\S|\s*\d+\.\s+\S|\|.+\|\s*$|` + "```" + `)`)
)

// ContentExt guesses a file extension for tool output: html, json, csv,
// md or txt.
func ContentExt(s string) string {
	t := strings.TrimSpace(s)
	switch {
	case t == "":
		return "txt"
	case reHTML.MatchString(t):
		return "html"
	case (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(t)):
		return "json"
	case looksCSVText(t):
		return "csv"
	case reMD.MatchString(t):
		return "md"
	}
	return "txt"
}

func looksCSVText(t string) bool {
	lines := strings.Split(t, "\n")
	if len(lines) < 2 {
		return false
	}
	n := strings.Count(lines[0], ",")
	if n == 0 {
		return false
	}
	for _, l := range lines[1:min(len(lines), 20)] {
		if strings.TrimSpace(l) != "" && strings.Count(l, ",") != n {
			return false
		}
	}
	return true
}

var headingRe = regexp.MustCompile(`^(#{1,6})(\s)`)

// DemoteHeadings moves a Markdown text's headings one level down ("#"
// becomes "##", "######" stays), outside code fences, so the text can sit
// under a heading of its own.
func DemoteHeadings(s string) string {
	lines := strings.Split(s, "\n")
	fence := false
	for i, l := range lines {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := headingRe.FindStringSubmatch(l); m != nil {
			lines[i] = strings.Repeat("#", min(len(m[1])+1, 6)) + l[len(m[1]):]
		}
	}
	return strings.Join(lines, "\n")
}
