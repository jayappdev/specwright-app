package core

// The Document step (optional, after Verify): the Tech Documentor persona
// writes the feature's docs set, home page first, from the approved
// documents, the reviews and Verify's results, which the guide gives it.

import (
	"fmt"
	"path"
	"strings"

	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/trace"
)

// docsSet are the pages of a feature's docs set, after its home page.
var docsSet = []struct{ file, what string }{
	{"spec.md", "the approved requirements and acceptance criteria, in the readers' words (superseded and obsolete ones left out, or marked so), linking to the feature's spec.md as the source"},
	{"design.md", "the technical design and its decisions (ADRs), from plan.md: the components, interfaces and data, and why each choice was made"},
	{"review.md", "the reviews: each persona's findings and what became of them (fixed, or dismissed with the reason), and Analyze's findings"},
	{"tests.md", "the test results: each requirement verified or not, with its evidence, the integration tests and the coverage"},
	{"release.md", "the release notes: what is new, changed, fixed or removed, in the users' words, and any action they must take"},
}

// documentGuide is the Document step's guide.
func (h *Hub) documentGuide(dir, project string) string {
	g := []string{"This is Workflow Studio's Document step (after Verify): write the feature's docs set, as your persona describes, from what the workflow approved. " +
		"Change no code, test, spec, plan or tasks file: only documentation."}
	f, err := trace.Pick(dir, "")
	if err != nil {
		g = append(g, "There is no current feature: say so, and stop.")
		return strings.Join(g, "\n")
	}
	docs := path.Join(f.Dir, path.Dir(harness.DocsHome))
	var pages []string
	for _, p := range docsSet {
		pages = append(pages, fmt.Sprintf("- `%s/%s`: %s", docs, p.file, p.what))
	}
	g = append(g, fmt.Sprintf("Write these pages in `%s/`, each with a title and a short summary first, linked to the others with relative links and back to the home page:\n"+
		"- `%s/README.md`: the home page, in your persona's home page structure (its index links every page below)\n%s", docs, docs, strings.Join(pages, "\n")),
		"Then update the project's own documentation the feature changes (the README, the user guide, the API reference, the runbooks), where the project keeps it.",
		"Read the feature's documents through `spec_index` (outline, a section, an item), not whole.")
	if project != "" {
		g = append(g, "Your working directory is the project folder `"+project+"/` (where `.specify/` is).")
	}
	g = append(g, "You run without a person at the keyboard: where you would ask, make a reasonable assumption and say so.")
	if s := h.verifyResults(dir, f); s != "" {
		g = append(g, "## Verify's results (for tests.md)\n"+s)
	}
	if s := h.reviewsText(); s != "" {
		g = append(g, "## The reviews (for review.md)\n"+s)
	}
	if s := h.approvalsText(f); s != "" {
		g = append(g, "## The approvals (say in each page which approved version it describes)\n"+s)
	}
	return strings.Join(g, "\n")
}

// verifyResults are each requirement's Verify state and evidence.
func (h *Hub) verifyResults(dir string, f trace.Feature) string {
	t, err := trace.Load(dir, f)
	if err != nil {
		return ""
	}
	var rows []string
	for _, it := range t.Items {
		if it.Kind != "requirement" || !it.Active() {
			continue
		}
		p := it.PhaseOf("verify")
		line := fmt.Sprintf("- %s: %s", it.ID, p.State)
		if p.Verified {
			line += ", verified"
		}
		if p.Evidence != "" {
			line += " (" + p.Evidence + ")"
		}
		if p.Note != "" {
			line += ": " + p.Note
		}
		rows = append(rows, line)
	}
	return strings.Join(rows, "\n")
}

// reviewsText is every step's latest reviews and their findings.
func (h *Hub) reviewsText() string {
	var b strings.Builder
	for _, r := range harness.Rules {
		for _, rv := range h.stepReviews(r.Step) {
			fmt.Fprintf(&b, "- %s, reviewed by the %s persona: %s", h.stepTitle(r.Step), rv.PersonaName, rv.State)
			if rv.Summary != "" {
				b.WriteString(". " + rv.Summary)
			}
			b.WriteString("\n")
			for _, x := range rv.Findings {
				fmt.Fprintf(&b, "  - %s %s: %s (%s)", x.ID, x.Severity, x.Finding, textutil.FirstNonEmpty(x.Where, "no place given"))
				if x.Dismissed != nil {
					fmt.Fprintf(&b, ", dismissed by %s: %s", x.Dismissed.By, x.Dismissed.Reason)
				}
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

// approvalsText is the feature's approvals, as recorded.
func (h *Hub) approvalsText(f trace.Feature) string {
	var rows []string
	for _, p := range []string{harness.Path(h.specDir(), ""), harness.Path(h.specDir(), f.Dir)} {
		es, _ := harness.Read(p)
		for _, e := range es {
			if e.Action == harness.Approved {
				rows = append(rows, fmt.Sprintf("- %s %s approved by %s on %s", textutil.FirstNonEmpty(e.Doc, e.Step), e.Version, e.Person, e.At.Format("2006-01-02")))
			}
		}
	}
	return strings.Join(rows, "\n")
}
