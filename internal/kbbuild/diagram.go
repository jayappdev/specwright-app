package kbbuild

// Diagrams: an image someone brings in (a sequence diagram, an activity
// diagram, a business process, an architecture or data model, a photo of
// a whiteboard) is read by the AI into words: what kind of diagram it is,
// what it shows step by step, a Mermaid version where one fits, and the
// questions it could not answer from the picture. The person answers those
// questions, edits the words, or has it read again with their answers.
// The words, not the picture, are what the builder gathers: they are saved
// as a Markdown document beside the image (Markdown) and read as a source.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/textutil"
)

// DiagramKinds are the kinds of picture the AI tells apart, with their
// names as the screen shows them.
var DiagramKinds = [][2]string{
	{"sequence", "Sequence diagram"},
	{"activity", "Activity diagram or flowchart"},
	{"process", "Business process"},
	{"architecture", "Architecture or components"},
	{"data", "Data model"},
	{"state", "State diagram"},
	{"org", "Organisation or roles"},
	{"screen", "Screen or form"},
	{"other", "Another picture"},
}

// DiagramKindName is a kind's name, or "" for a kind not known.
func DiagramKindName(k string) string {
	for _, d := range DiagramKinds {
		if d[0] == k {
			return d[1]
		}
	}
	return ""
}

// Diagram is one picture in a knowledge base and what was made of it.
type Diagram struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind,omitempty"` // DiagramKinds; "" until read
	// Image and File: the picture and the Markdown made of it, project
	// paths; File is the source the knowledge base reads
	Image string `json:"image"`
	File  string `json:"file"`
	Name  string `json:"name"` // the picture's own file name, as it came
	// Text: what it shows, in Markdown ("" until it is read)
	Text      string     `json:"text,omitempty"`
	Questions []Question `json:"questions,omitempty"`
	By        string     `json:"by,omitempty"` // ai | you
	At        time.Time  `json:"at,omitzero"`
	Run       string     `json:"run,omitempty"` // the AI's last reading, in Ask AI
	Added     time.Time  `json:"added"`
	// Versions: its earlier words, oldest first
	Versions []Version `json:"versions,omitempty"`
}

// Question is what the AI could not tell from the picture, and the
// person's answer ("" while it is open).
type Question struct {
	Q string `json:"q"`
	A string `json:"a,omitempty"`
}

// Open counts the questions not answered yet.
func (d Diagram) Open() int {
	n := 0
	for _, q := range d.Questions {
		if strings.TrimSpace(q.A) == "" {
			n++
		}
	}
	return n
}

// SetText gives a diagram new words; the words it had become a version.
func (d *Diagram) SetText(text, by string, now time.Time) {
	text = strings.TrimSpace(text)
	if d.Text != "" && d.Text != text {
		d.Versions = append(d.Versions, Version{Text: d.Text, By: d.By, At: d.At})
		if len(d.Versions) > MaxVersions {
			d.Versions = d.Versions[len(d.Versions)-MaxVersions:]
		}
	}
	d.Text, d.By, d.At = text, by, now
}

// Reading is what the AI wrote about a picture (ParseReading).
type Reading struct {
	Kind      string
	Title     string
	Text      string
	Questions []string
}

// ParseReading reads the AI's answer: KIND and TITLE lines, the text
// between the first two lines of "===", then QUESTIONS, one a line. An
// answer without the markers is taken as the text alone.
func ParseReading(s string) (Reading, error) {
	var r Reading
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	parts := strings.Split(s, "\n===\n")
	if len(parts) < 3 {
		if strings.HasPrefix(s, "===\n") { // the head left out
			parts = append([]string{""}, strings.Split(strings.TrimPrefix(s, "===\n"), "\n===\n")...)
		}
	}
	if len(parts) < 3 {
		if s == "" {
			return r, fmt.Errorf("the AI wrote nothing about the picture")
		}
		r.Text = s
		return r, nil
	}
	for _, l := range strings.Split(parts[0], "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "KIND":
			v = strings.ToLower(strings.TrimSpace(v))
			if DiagramKindName(v) != "" {
				r.Kind = v
			}
		case "TITLE":
			r.Title = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	r.Text = strings.TrimSpace(parts[1])
	for _, l := range strings.Split(strings.Join(parts[2:], "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.EqualFold(strings.TrimSuffix(l, ":"), "QUESTIONS") || strings.EqualFold(l, "none") {
			continue
		}
		l = strings.TrimSpace(strings.TrimLeft(l, "-*•0123456789.) "))
		if l != "" && !slices.Contains(r.Questions, l) && len(r.Questions) < 12 {
			r.Questions = append(r.Questions, l)
		}
	}
	if r.Text == "" {
		return r, fmt.Errorf("the AI wrote no description of the picture")
	}
	return r, nil
}

// Markdown is the document the knowledge base reads for a diagram: its
// title, the picture (by its file name, beside the document), its kind,
// what it shows, what the person clarified and what is still open.
func (d Diagram) Markdown(image string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n![%s](%s)\n\n", d.Title, d.Title, image)
	if k := DiagramKindName(d.Kind); k != "" {
		fmt.Fprintf(&b, "Kind: %s\n\n", k)
	}
	if d.Text == "" {
		b.WriteString("Not read yet.\n")
		return b.String()
	}
	b.WriteString(textutil.DemoteHeadings(d.Text))
	b.WriteString("\n")
	var done, open []Question
	for _, q := range d.Questions {
		if strings.TrimSpace(q.A) != "" {
			done = append(done, q)
		} else {
			open = append(open, q)
		}
	}
	if len(done) > 0 {
		b.WriteString("\n## Clarified\n\n")
		for _, q := range done {
			fmt.Fprintf(&b, "- **%s** %s\n", strings.TrimSpace(q.Q), strings.TrimSpace(q.A))
		}
	}
	if len(open) > 0 {
		b.WriteString("\n## Open questions\n\n")
		for _, q := range open {
			fmt.Fprintf(&b, "- %s\n", strings.TrimSpace(q.Q))
		}
	}
	return b.String()
}
