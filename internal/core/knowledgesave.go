package core

// save_knowledge: the AI saves what it found or wrote (as a notes file) and
// the project's own files and folders into a knowledge base, made when new,
// and indexes it, so later runs and conversations can search it.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/textutil"
)

// saveKnowledgeForTool runs one save_knowledge call.
func (h *Hub) saveKnowledgeForTool(_ context.Context, a builtin.SaveKnowledgeArgs) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(a.KB)
	if name == "" {
		return "", errors.New(`name the knowledge base ("kb"): an existing one's id or name, or the name of a new one`)
	}
	content := strings.TrimSpace(a.Content)
	if content == "" && len(a.Paths) == 0 {
		return "", errors.New(`give "content" (the notes to save) or "paths" (project files or folders to add), or both`)
	}
	kb, found := KnowledgeBase{Name: name, Desc: strings.TrimSpace(a.Desc)}, false
	for _, k := range h.loadKBs(root) {
		if strings.EqualFold(k.ID, name) || strings.EqualFold(k.Name, name) {
			kb, found = k, true
			break
		}
	}
	if found && kb.Desc == "" && strings.TrimSpace(a.Desc) != "" {
		kb.Desc = strings.TrimSpace(a.Desc)
	}
	var added []string
	has := func(rel string) bool {
		for _, s := range kb.Sources {
			if (s.Kind == "file" || s.Kind == "folder") && path.Clean(filepath.ToSlash(s.Value)) == rel {
				return true
			}
		}
		return false
	}
	for _, p := range a.Paths {
		rel, kind, err := kbProjectPath(root, p)
		if err != nil {
			return "", err
		}
		if !has(rel) {
			kb.Sources = append(kb.Sources, KBSource{Kind: kind, Value: rel})
			added = append(added, rel)
		}
	}
	var notes string
	if content != "" {
		// SaveKnowledgeNotes adds the notes file, saves and indexes
		n := KnowledgeNotes{Title: textutil.FirstNonEmpty(strings.TrimSpace(a.Title), kb.Name), Markdown: content, Name: kb.Name, Desc: kb.Desc}
		if found {
			if len(added) > 0 || kb.Desc != "" {
				if kb, err = h.SaveKnowledgeBase(kb); err != nil {
					return "", err
				}
			}
			n.KB = kb.ID
		} else if len(added) > 0 {
			if kb, err = h.SaveKnowledgeBase(kb); err != nil {
				return "", err
			}
			n.KB = kb.ID
		}
		if kb, notes, err = h.SaveKnowledgeNotes(n); err != nil {
			return "", err
		}
	} else {
		if len(added) == 0 {
			return fmt.Sprintf("Knowledge base %q (kb %q) already has those paths; nothing changed.", kb.Name, kb.ID), nil
		}
		if kb, err = h.SaveKnowledgeBase(kb); err != nil {
			return "", err
		}
		if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil {
			return "", err
		}
	}
	var o strings.Builder
	verb := "Saved to"
	if !found {
		verb = "Made"
	}
	fmt.Fprintf(&o, "%s the knowledge base %q (kb %q)", verb, kb.Name, kb.ID)
	if notes != "" {
		fmt.Fprintf(&o, "; the notes are in %s", notes)
	}
	if len(added) > 0 {
		fmt.Fprintf(&o, "; added %s", strings.Join(added, ", "))
	}
	fmt.Fprintf(&o, ". Indexed: %d documents, %d passages, %d tables.", kb.Stats.Documents, kb.Stats.Passages, kb.Stats.Tables)
	if len(kb.Stats.Skipped) > 0 {
		fmt.Fprintf(&o, " Skipped: %s.", strings.Join(kb.Stats.Skipped, "; "))
	}
	o.WriteString(" Search it with search_knowledge; people find it in Library › Knowledge.")
	return o.String(), nil
}

// kbProjectPath: a file or folder of the project (never outside it, nor
// the app's own .codegen folder), as a clean relative path, and its kind.
func kbProjectPath(root, p string) (string, string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", "", errors.New("an empty path")
	}
	abs := p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, filepath.FromSlash(p))
	}
	rel, err := filepath.Rel(root, filepath.Clean(abs))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%s is outside the project: save_knowledge adds only the project's own files", p)
	}
	rel = filepath.ToSlash(rel)
	if apphome.InProjectDir(rel) {
		return "", "", fmt.Errorf("%s is the app's own folder: save notes with content instead", p)
	}
	fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", "", fmt.Errorf("%s: no such file or folder in the project", p)
	}
	if fi.IsDir() {
		return rel, "folder", nil
	}
	return rel, "file", nil
}
