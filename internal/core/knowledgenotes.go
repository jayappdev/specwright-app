package core

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// KnowledgeNotes is a conversation condensed into a Markdown file (the
// business context, what was found, the SQL that answered it) and saved
// into a knowledge base: Flows › Start › Save as knowledge.
type KnowledgeNotes struct {
	KB       string `json:"kb"`             // an existing knowledge base's id; "" makes a new one
	Name     string `json:"name"`           // a new knowledge base's name
	Desc     string `json:"desc,omitempty"` // and what it holds
	File     string `json:"file,omitempty"` // the notes file to replace (saved before from the same conversation)
	Title    string `json:"title"`          // the notes' title: names the file
	Markdown string `json:"markdown"`
}

const kbNotesDir = kbDir + "/notes"

// SaveKnowledgeNotes writes the notes under .codegen/knowledge/notes, adds
// the file to the knowledge base (made when new) and indexes it. It returns
// the knowledge base and the notes file's project path.
func (h *Hub) SaveKnowledgeNotes(n KnowledgeNotes) (KnowledgeBase, string, error) {
	root, err := h.need()
	if err != nil {
		return KnowledgeBase{}, "", err
	}
	md := strings.TrimSpace(n.Markdown)
	if md == "" {
		return KnowledgeBase{}, "", errors.New("the notes are empty")
	}
	var kb KnowledgeBase
	if n.KB != "" {
		list := h.loadKBs(root)
		i := slicesIndex(list, n.KB)
		if i < 0 {
			return kb, "", fmt.Errorf("no knowledge base %q", n.KB)
		}
		kb = list[i]
	} else {
		kb = KnowledgeBase{Name: strings.TrimSpace(n.Name), Desc: n.Desc}
		if kb.Name == "" {
			return kb, "", errors.New("name the knowledge base")
		}
	}
	rel, err := h.notesPath(root, n.File, textutil.FirstNonEmpty(n.Title, kb.Name))
	if err != nil {
		return kb, "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return kb, "", err
	}
	// in the knowledge skill's format: each section marked business or
	// technical, the notes' own index at the top
	md = kbskill.Normalize(rel, md)
	if err := os.WriteFile(abs, []byte(md+"\n"), 0o644); err != nil {
		return kb, "", err
	}
	has := false
	for _, s := range kb.Sources {
		if s.Kind == "file" && path.Clean(filepath.ToSlash(s.Value)) == rel {
			has = true
		}
	}
	if !has {
		kb.Sources = append(kb.Sources, KBSource{Kind: "file", Value: rel})
	}
	if kb, err = h.SaveKnowledgeBase(kb); err != nil {
		return kb, rel, err
	}
	kb, err = h.IndexKnowledgeBase(kb.ID)
	return kb, rel, err
}

// notesPath: the file to replace when it is a notes file, else a new one
// named from the title (never over another conversation's notes)
func (h *Hub) notesPath(root, file, title string) (string, error) {
	return notesPathIn(root, kbNotesDir, file, title)
}

// notesPathIn is notesPath for any folder of saved Markdown under the
// knowledge folder (notes, conversations).
func notesPathIn(root, dir, file, title string) (string, error) {
	if f := strings.TrimSpace(file); f != "" {
		f = path.Clean(filepath.ToSlash(f))
		if path.Dir(f) != dir || path.Ext(f) != ".md" {
			return "", fmt.Errorf("%s is not a saved file of this kind", file)
		}
		return f, nil
	}
	base := flow.Slug(title)
	if base == "" {
		base = "notes"
	}
	if len(base) > 60 {
		base = strings.TrimRight(base[:60], "-")
	}
	rel := dir + "/" + base + ".md"
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); os.IsNotExist(err) {
			return rel, nil
		}
		rel = fmt.Sprintf("%s/%s-%d.md", dir, base, i)
	}
}
