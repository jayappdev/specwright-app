package core

import (
	"errors"
	"fmt"
	"strings"

	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// A playbook: a finished piece of work (a verified change, a fixed bug, a
// modernization) saved as a project skill, so the next one like it starts
// from what worked: its approach, its slices, its checks and what went
// wrong. Made from the work's own documents, at no AI cost; the skill is
// then attached to a step or a flow like any other (Library › Skills).

const playbookDocChars = 3500 // the most of one document in a playbook

// playbookDocs: the documents a playbook keeps, with what they say about
// the next piece of work like this one.
var playbookDocs = []struct{ name, heading string }{
	{"inventory.md", "What the upgrade touched"},
	{"mapping.md", "How old maps to new"},
	{"characterize.md", "Behaviour pinned before changing anything"},
	{"cause.md", "Root cause found"},
	{"plan.md", "The plan"},
	{"slices.md", "How the work was sliced"},
	{"cutover.md", "Cutover and rollback"},
	{"tasks.md", "Tasks"},
	{"slices-log.md", "What each slice took"},
	{"fix.md", "The fix"},
	{"implement.md", "What was done"},
	{"verify.md", "How it was checked"},
}

// SavePlaybook saves a piece of work (its folder's name; "" = the one
// under way or the newest) as the project skill name.
func (h *Hub) SavePlaybook(folder, name string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	w, err := h.TrackWorkOf(folder)
	if err != nil {
		return "", err
	}
	if w.Folder == "" || len(w.Docs) == 0 {
		return "", errors.New("there is no work to make a playbook from yet")
	}
	name = skillSlug(textutil.FirstNonEmpty(strings.TrimSpace(name), "playbook-"+w.Name))
	if _, err := h.projectSkill(root, name); err == nil {
		return "", fmt.Errorf("there is already a skill called %s: give the playbook another name", name)
	}
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: name, Content: playbookMarkdown(w, name)}); err != nil {
		return "", err
	}
	return name, nil
}

func playbookMarkdown(w TrackWork, name string) string {
	kind := "work"
	if t := workflow.TrackByID(w.Track); t != nil {
		kind = strings.ToLower(t.Name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: Playbook from %s %q (%s): the approach, slices, checks and lessons to reuse on the next piece of %s like it\n---\n\n", name, kind, w.Name, textutil.FirstNonEmpty(w.Verdict, "not checked"), kind)
	fmt.Fprintf(&b, "# Playbook: %s\n\n", w.Name)
	fmt.Fprintf(&b, "Made from `%s` (%s, verdict: %s). Use it for the next piece of %s like this one: follow the approach that worked, reuse its slicing and checks, and watch for the same problems. Check every point against the code as it is now: this project may have changed since.\n\n", w.Folder, kind, textutil.FirstNonEmpty(w.Verdict, "not checked"), kind)
	if len(w.Slices) > 0 {
		b.WriteString("## Slices, in the order that worked\n\n")
		for _, s := range w.Slices {
			fmt.Fprintf(&b, "%d. %s", s.N, s.Name)
			if s.Verdict != "" {
				fmt.Fprintf(&b, " (%s)", s.Verdict)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	have := map[string]string{}
	for _, d := range w.Docs {
		have[d.Name] = d.Markdown
	}
	for _, d := range playbookDocs {
		md := strings.TrimSpace(have[d.name])
		if md == "" {
			continue
		}
		md = demote(md)
		if len(md) > playbookDocChars {
			md = strings.TrimSpace(md[:playbookDocChars]) + "\n\n… (the rest is in " + w.Folder + "/" + d.name + ")"
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", d.heading, md)
	}
	return b.String()
}
