package core

// What the person controls about a Chatflow's memory: turn it off (nothing
// learned, nothing sent), clear it, and export it as Markdown.

import (
	"fmt"
	"strings"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/memory"
	"workflowstudio/internal/textutil"
)

// memoryOff: whether memory is off for this Chatflow
func (h *Hub) memoryOff(root string, f *flow.Flow) bool {
	return h.memoryDB(root).Off(flowFamily(f))
}

// ChatMemoryOff reports whether memory is off for a Chatflow.
func (h *Hub) ChatMemoryOff(flowID string) (bool, error) {
	_, root, err := h.chatStore()
	if err != nil {
		return false, err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return false, err
	}
	return h.memoryOff(root, f), nil
}

// SetChatMemoryOff turns a Chatflow's memory off (nothing is learned from
// its sessions or sent to its AI; what it holds stays) or on again.
func (h *Hub) SetChatMemoryOff(flowID string, off bool) error {
	_, root, err := h.chatStore()
	if err != nil {
		return err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return err
	}
	return h.memoryDB(root).SetOff(flowFamily(f), off)
}

// ClearChatMemory deletes everything a Chatflow remembers (its preferences
// for every Chatflow stay). It returns how many items went.
func (h *Hub) ClearChatMemory(flowID string) (int, error) {
	_, root, err := h.chatStore()
	if err != nil {
		return 0, err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return 0, err
	}
	return h.memoryDB(root).Clear(flowFamily(f))
}

// ExportChatMemory is what a Chatflow remembers, as Markdown: preferences
// (its own and those for every Chatflow), saved queries with their SQL,
// what is often run, questions and follow-ups, and session summaries.
func (h *Hub) ExportChatMemory(flowID string) (string, error) {
	_, root, err := h.chatStore()
	if err != nil {
		return "", err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return "", err
	}
	db, fam := h.memoryDB(root), flowFamily(f)
	ms, err := db.Find(fam, memory.Query{Limit: 500})
	if err != nil {
		return "", err
	}
	all, _ := db.Find(memory.Everywhere, memory.Query{Kinds: []string{memory.Preference}, Limit: 200})
	sums, _ := db.Summaries(fam, "", 50)
	var b strings.Builder
	fmt.Fprintf(&b, "# What %s remembers\n\nExported %s from this project's memory (.codegen/memory.db).", textutil.FirstNonEmpty(f.Name, f.ID), time.Now().Format("2006-01-02 15:04"))
	if h.memoryOff(root, f) {
		b.WriteString(" Memory is off for this Chatflow: nothing new is learned or sent.")
	}
	b.WriteString("\n")
	note := func(m memory.Memory) string {
		var ps []string
		if m.Status == memory.Guessed || m.Status == memory.Stale {
			ps = append(ps, map[string]string{memory.Guessed: "guessed", memory.Stale: "needs a check"}[m.Status])
		}
		if m.Pinned {
			ps = append(ps, "pinned")
		}
		if m.Uses > 1 {
			ps = append(ps, fmt.Sprintf("used %d times", m.Uses))
		}
		ps = append(ps, "last "+m.LastUsed.Format("2006-01-02"))
		return " _(" + strings.Join(ps, ", ") + ")_"
	}
	section := func(title string, list []memory.Memory, each func(memory.Memory)) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		for _, m := range list {
			each(m)
		}
	}
	byKind := func(kind string) []memory.Memory {
		var out []memory.Memory
		for _, m := range ms {
			if m.Kind == kind && m.Status != memory.Forgotten {
				out = append(out, m)
			}
		}
		return out
	}
	line := func(m memory.Memory) { fmt.Fprintf(&b, "- %s%s\n", m.Text, note(m)) }
	section("Preferences", byKind(memory.Preference), line)
	section("Preferences for every Chatflow", func() []memory.Memory {
		var out []memory.Memory
		for _, m := range all {
			if m.Status != memory.Forgotten {
				out = append(out, m)
			}
		}
		return out
	}(), line)
	section("Saved queries", byKind(memory.Recipe), func(m memory.Memory) {
		fmt.Fprintf(&b, "- **%s**%s\n", m.Text, note(m))
		if m.Area == "data.query" {
			fmt.Fprintf(&b, "\n  ```sql\n  %s\n  ```\n\n", strings.ReplaceAll(strings.TrimSpace(m.Detail), "\n", "\n  "))
		} else if m.Detail != "" {
			fmt.Fprintf(&b, "  %s\n", m.Detail)
		}
	})
	section("Often run", byKind(memory.Action), line)
	section("Follow-ups used", byKind(memory.Suggestion), line)
	section("Questions asked", byKind(memory.Question), line)
	if len(sums) > 0 {
		b.WriteString("\n## Earlier sessions\n\n")
		for _, s := range sums {
			fmt.Fprintf(&b, "- %s", s.Updated.Format("2006-01-02"))
			if s.ArgsSig != "" {
				fmt.Fprintf(&b, " (%s)", strings.ReplaceAll(s.ArgsSig, ";", ", "))
			}
			fmt.Fprintf(&b, ": %s", s.Summary)
			if len(s.Open) > 0 {
				fmt.Fprintf(&b, " Left open: %s", strings.Join(s.Open, "; "))
			}
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}
