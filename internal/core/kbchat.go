package core

// A conversation into the Knowledge Builder: from Flows › Start or Ask AI,
// the conversation is saved as a Markdown file (one section a question and
// its answer), added to a knowledge base as a source and indexed, and the
// builder opens at Shape on it. The person can go back to Sources to add
// or take out sources, the conversation's own among them.

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/textutil"
)

// KBChatTurn is one question of a conversation and its run.
type KBChatTurn struct {
	Run    string `json:"run,omitempty"`    // its run: the answer is read from what was recorded
	Q      string `json:"q"`                // the question as the person wrote it
	Answer string `json:"answer,omitempty"` // the answer as the screen has it, when the run has none recorded
}

// KBFromChat is a conversation to build a knowledge base from.
type KBFromChat struct {
	KB    string       `json:"kb"`             // an existing knowledge base's id; "" makes a new one
	Name  string       `json:"name"`           // a new knowledge base's name
	Desc  string       `json:"desc,omitempty"` // and what it holds
	Title string       `json:"title"`          // the conversation's title: names its file
	File  string       `json:"file,omitempty"` // its file saved before, to replace
	Turns []KBChatTurn `json:"turns"`
	// Sources: the conversation's own sources the person chose to read
	// too (folders, files, web pages)
	Sources []KBSource `json:"sources,omitempty"`
}

// KBChatResult is where the conversation went.
type KBChatResult struct {
	KB   KnowledgeBase `json:"kb"`
	File string        `json:"file"`            // the conversation's project path
	Err  string        `json:"error,omitempty"` // indexing failed: the builder still opens, at Sources
}

const kbChatsDir = kbDir + "/chats"

// kbChatSourceKinds: the conversation's sources a knowledge base can read.
var kbChatSourceKinds = map[string]bool{"folder": true, "file": true, "url": true}

// KnowledgeFromChat saves the conversation, adds it (and the sources
// chosen) to the knowledge base, made when new, indexes it, and opens the
// builder at Shape with the conversation first.
func (h *Hub) KnowledgeFromChat(c KBFromChat) (KBChatResult, error) {
	root, err := h.need()
	if err != nil {
		return KBChatResult{}, err
	}
	md, n := h.kbChatMarkdown(c)
	if n == 0 {
		return KBChatResult{}, errors.New("the conversation has no answers yet")
	}
	var kb KnowledgeBase
	if c.KB != "" {
		list := h.loadKBs(root)
		i := slicesIndex(list, c.KB)
		if i < 0 {
			return KBChatResult{}, fmt.Errorf("no knowledge base %q", c.KB)
		}
		kb = list[i]
	} else {
		kb = KnowledgeBase{Name: strings.TrimSpace(c.Name), Desc: strings.TrimSpace(c.Desc)}
		if kb.Name == "" {
			return KBChatResult{}, errors.New("name the knowledge base")
		}
	}
	title := kbChatTitle(c)
	rel, err := notesPathIn(root, kbChatsDir, c.File, title)
	if err != nil {
		return KBChatResult{}, err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return KBChatResult{}, err
	}
	if err := fsutil.WriteFileAtomic(abs, []byte(md), 0o644); err != nil {
		return KBChatResult{}, err
	}
	has := map[string]bool{}
	for _, s := range kb.Sources {
		has[kbbuild.SourceKey(s.Kind, path.Clean(filepath.ToSlash(s.Value)))] = true
	}
	add := func(s KBSource) {
		k := kbbuild.SourceKey(s.Kind, path.Clean(filepath.ToSlash(s.Value)))
		if !has[k] {
			has[k] = true
			kb.Sources = append(kb.Sources, s)
		}
	}
	add(KBSource{Kind: "file", Value: rel, Args: map[string]string{"chat": title}})
	for _, s := range c.Sources {
		if kbChatSourceKinds[s.Kind] && strings.TrimSpace(s.Value) != "" {
			add(KBSource{Kind: s.Kind, Value: strings.TrimSpace(s.Value)})
		}
	}
	if kb, err = h.SaveKnowledgeBase(kb); err != nil {
		return KBChatResult{File: rel}, err
	}
	key := kbbuild.SourceKey("file", rel)
	// the builder opens at Shape, the conversation read first; a goal
	// already set is the person's and stays
	kbBuildMu.Lock()
	ws := loadKBBuild(root, kb.ID)
	ws.Step = "shape"
	ws.From = &kbbuild.Origin{Title: title, Source: key, File: rel, Turns: n, At: time.Now()}
	if ws.Settings.Goal == "" {
		ws.Settings.Goal = textutil.ClipLine(kbChatFirstQ(c), 200)
	}
	if ws.Settings.Priority == nil {
		ws.Settings.Priority = map[string]string{}
	}
	ws.Settings.Priority[key] = "high"
	err = saveKBBuild(root, ws)
	kbBuildMu.Unlock()
	if err != nil {
		return KBChatResult{KB: kb, File: rel}, err
	}
	res := KBChatResult{KB: kb, File: rel}
	ix, err := h.IndexKnowledgeBase(kb.ID)
	if err != nil {
		// the knowledge base is kept, so the person can correct its
		// sources and index it again from the builder
		h.kbChatStep(root, kb.ID, "sources")
		res.Err = err.Error()
		return res, nil
	}
	res.KB = ix
	return res, nil
}

func (h *Hub) kbChatStep(root, id, step string) {
	kbBuildMu.Lock()
	defer kbBuildMu.Unlock()
	ws := loadKBBuild(root, id)
	ws.Step = step
	_ = saveKBBuild(root, ws)
}

func kbChatFirstQ(c KBFromChat) string {
	for _, t := range c.Turns {
		if q := strings.TrimSpace(t.Q); q != "" {
			return q
		}
	}
	return ""
}

func kbChatTitle(c KBFromChat) string {
	return textutil.FirstNonBlank(textutil.ClipLine(strings.TrimSpace(c.Title), 80), textutil.ClipLine(kbChatFirstQ(c), 80), "Conversation")
}

// kbChatMarkdown is the conversation as a document: a section for each
// question that was answered, headed with the question, the answer under
// it with its own headings moved one level down. No title above them: the
// document is named after the conversation already (kbReadKind), and a
// title would put the first question in each passage's name twice. It also
// returns how many questions were answered.
func (h *Hub) kbChatMarkdown(c KBFromChat) (string, int) {
	var b strings.Builder
	n := 0
	for _, t := range c.Turns {
		ans := ""
		if t.Run != "" && h.Store != nil {
			ans = h.kbRunAnswer(t.Run)
		}
		ans = strings.TrimSpace(textutil.FirstNonBlank(ans, t.Answer))
		if ans == "" {
			continue
		}
		n++
		q := strings.TrimSpace(t.Q)
		head := textutil.ClipLine(q, 90)
		if head == "" {
			head = fmt.Sprintf("Answer %d", n)
		}
		if n > 1 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "# %s\n\n", head)
		if q != "" && q != head {
			b.WriteString("> " + strings.ReplaceAll(q, "\n", "\n> ") + "\n\n")
		}
		b.WriteString(kbDemote(ans) + "\n")
	}
	return b.String(), n
}

// kbRunAnswer: a run's answer as recorded, its model text in order.
func (h *Hub) kbRunAnswer(run string) string {
	evs, err := h.Store.Events(run)
	if err != nil {
		return ""
	}
	var parts []string
	for _, e := range evs {
		if e.Type != "model.text" {
			continue
		}
		t, _ := e.Data["text"].(string)
		if t = strings.TrimSpace(textutil.FirstNonBlank(t, e.Summary)); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n")
}

var kbHeadingRe = regexp.MustCompile(`^(#{1,6})(\s)`)

// kbDemote moves an answer's headings one level down, outside code
// blocks, so each answer stays under its question.
func kbDemote(s string) string {
	lines := strings.Split(s, "\n")
	fence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := kbHeadingRe.FindStringSubmatch(l); m != nil {
			lvl := min(len(m[1])+1, 6)
			lines[i] = strings.Repeat("#", lvl) + l[len(m[1]):]
		}
	}
	return strings.Join(lines, "\n")
}
