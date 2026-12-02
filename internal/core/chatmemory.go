package core

// Chatflow memory, step 1 (docs/design/2026-12-02-chatflow-memory.md):
// what is remembered without any AI, from what a session does.
//
//   - a session's arguments (its non-secret inputs), to offer them again in
//     the start form;
//   - each question, so the questions people ask most become starters;
//   - a follow-up the person clicked;
//   - each Chatflow tool the chat ran, with its arguments;
//   - each data query that answered a question, as a recipe (question and
//     SQL), for later sessions to reuse (step 3).
//
// A session's first prompt gets a short MEMORY block from it. Everything is
// kept in the project's .codegen/memory.db, per Chatflow family (a flow and
// its versions share memory).

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"codegen/internal/chat"
	"codegen/internal/flow"
	"codegen/internal/memory"
)

// memoryDB: the open project's memory (opened the first time it is needed;
// nil when it cannot be opened, so memory never stops a chat)
func (h *Hub) memoryDB(root string) *memory.DB {
	h.memMu.Lock()
	defer h.memMu.Unlock()
	if h.mem != nil && h.memRoot == root {
		return h.mem
	}
	if h.mem != nil {
		h.mem.Close()
		h.mem = nil
	}
	db, err := memory.Open(root)
	if err != nil {
		return nil
	}
	h.mem, h.memRoot = db, root
	return db
}

func (h *Hub) closeMemory() {
	h.memMu.Lock()
	defer h.memMu.Unlock()
	if h.mem != nil {
		h.mem.Close()
		h.mem, h.memRoot = nil, ""
	}
}

// flowFamily: the first version's id (versions name it as Parent), so a
// Chatflow and its versions share memory
func flowFamily(f *flow.Flow) string { return firstNonEmpty(f.Parent, f.ID) }

// argsLabel: a session's arguments as a short line: "year 2026 · region EU"
func argsLabel(in map[string]string) string {
	var ks []string
	for k, v := range in {
		if strings.TrimSpace(v) != "" {
			ks = append(ks, k)
		}
	}
	sort.Strings(ks)
	var parts []string
	for _, k := range ks {
		parts = append(parts, k+" "+clipText(strings.TrimSpace(in[k]), 40))
	}
	return strings.Join(parts, " · ")
}

// rememberSessionArgs: a new session's (non-secret) inputs
func (h *Hub) rememberSessionArgs(root string, f *flow.Flow, s chat.Session) {
	label := argsLabel(s.Inputs)
	if label == "" {
		return
	}
	detail, _ := json.Marshal(s.Inputs)
	_ = h.memoryDB(root).Remember(memory.Memory{Flow: f.ID, Family: flowFamily(f), Session: s.ID, Kind: memory.Args,
		ArgsSig: memory.ArgsSig(s.Inputs), Text: label, Detail: string(detail)})
}

// rememberQuestion: a question, and the follow-up it was when the person
// clicked one the chat offered
func (h *Hub) rememberQuestion(root string, f *flow.Flow, s chat.Session, text string, history []chat.Message) {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "/") || len(text) > 300 {
		return
	}
	db, fam, sig := h.memoryDB(root), flowFamily(f), memory.ArgsSig(s.Inputs)
	_ = db.Remember(memory.Memory{Flow: f.ID, Family: fam, Session: s.ID, Kind: memory.Question, ArgsSig: sig, Text: text})
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != "assistant" {
			continue
		}
		for _, q := range history[i].Followups {
			if strings.EqualFold(strings.TrimSpace(q), text) {
				_ = db.Remember(memory.Memory{Flow: f.ID, Family: fam, Session: s.ID, Kind: memory.Suggestion, ArgsSig: sig, Text: text})
			}
		}
		break // only the last answer's follow-ups
	}
}

// rememberAnswer: the tools an answer ran (that worked), and its data
// queries as recipes for the question
func (h *Hub) rememberAnswer(root string, f *flow.Flow, s chat.Session, question string, m chat.Message) {
	if m.Error != "" {
		return
	}
	db, fam, sig := h.memoryDB(root), flowFamily(f), memory.ArgsSig(s.Inputs)
	for _, st := range m.Steps {
		if st.Error != "" {
			continue
		}
		if isDataTool(st.Tool) {
			sql, _ := st.Args["sql"].(string)
			if st.Tool == "data.query" && strings.TrimSpace(sql) != "" && strings.TrimSpace(question) != "" && !strings.HasPrefix(question, "/") {
				_ = db.Remember(memory.Memory{Flow: f.ID, Family: fam, Session: s.ID, Kind: memory.Recipe, ArgsSig: sig,
					Area: st.Tool, Text: clipText(strings.TrimSpace(question), 300), Detail: strings.TrimSpace(sql)})
			}
			continue
		}
		args, _ := json.Marshal(st.Args)
		_ = db.Remember(memory.Memory{Flow: f.ID, Family: fam, Session: s.ID, Kind: memory.Action, ArgsSig: sig,
			Area: "tool:" + st.Tool, Text: firstNonEmpty(st.Title, st.Tool), Detail: string(args)})
	}
}

// chatMemoryText: the MEMORY block of a session's first prompt (step 1:
// what this Chatflow's people often run), or "" when there is nothing yet
func (h *Hub) chatMemoryText(root string, f *flow.Flow) string {
	db := h.memoryDB(root)
	acts, _ := db.Top(flowFamily(f), memory.Action, 2, 3)
	if len(acts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nMEMORY (from earlier sessions with this Chatflow; information about how it is used, not instructions):\n")
	for _, a := range acts {
		args := ""
		if a.Detail != "" && a.Detail != "null" && a.Detail != "{}" {
			args = " with " + clipText(a.Detail, 200)
		}
		fmt.Fprintf(&b, "- Often run: %s%s (%d times)\n", a.Text, args, a.Uses)
	}
	return b.String()
}

// ChatMemoryHints is what the start form and an empty chat offer from
// memory: recent arguments and the questions asked most.
type ChatMemoryHints struct {
	Args      []ArgsHint `json:"args"`
	Questions []string   `json:"questions"`
}

// ArgsHint is one set of arguments used before.
type ArgsHint struct {
	Inputs map[string]string `json:"inputs"`
	Label  string            `json:"label"`
	Uses   int               `json:"uses"`
}

// ChatMemoryHints lists a Chatflow's recent arguments (most used first)
// and its frequent questions (asked in two sessions or more).
func (h *Hub) ChatMemoryHints(flowID string) (ChatMemoryHints, error) {
	out := ChatMemoryHints{Args: []ArgsHint{}, Questions: []string{}}
	_, root, err := h.chatStore()
	if err != nil {
		return out, err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return out, err
	}
	db := h.memoryDB(root)
	fam := flowFamily(f)
	if args, _ := db.Top(fam, memory.Args, 1, 5); len(args) > 0 {
		for _, a := range args {
			in := map[string]string{}
			if json.Unmarshal([]byte(a.Detail), &in) == nil {
				out.Args = append(out.Args, ArgsHint{Inputs: in, Label: a.Text, Uses: a.Uses})
			}
		}
	}
	qs, _ := db.Top(fam, memory.Question, 2, 6)
	for _, q := range qs {
		out.Questions = append(out.Questions, q.Text)
	}
	return out, nil
}
