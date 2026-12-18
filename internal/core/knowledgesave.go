package core

// save_knowledge: the AI saves what it found or wrote (as a notes file) and
// the project's own files and folders into a knowledge base, made when new,
// and indexes it, so later runs and conversations can search it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"workflowstudio/internal/fsutil"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/kbskill"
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
	if a.Check {
		return h.checkKnowledgeForTool(root, kb, found, a)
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
	var notes []string
	var warnings []kbskill.Problem
	if content != "" {
		// knowledge the AI writes is saved only as entries in the templates:
		// a save that does not follow them is refused with what to fix
		if found && (len(added) > 0 || kb.Desc != "") {
			if kb, err = h.SaveKnowledgeBase(kb); err != nil {
				return "", err
			}
		}
		ref := kb.ID
		if !found {
			ref = ""
			if len(added) > 0 { // a new knowledge base with its paths: made first
				if kb, err = h.SaveKnowledgeBase(kb); err != nil {
					return "", err
				}
				ref = kb.ID
			}
		}
		n := KnowledgeEntries{KB: ref, Name: kb.Name, Desc: kb.Desc, Source: strings.TrimSpace(a.Title), Markdown: content}
		if a.Replace && ref != "" {
			n.Files = h.earlierSave(root, ref, a.Title)
		}
		r, err := h.SaveKnowledgeEntries(n, false)
		if err != nil {
			return "", err
		}
		if a.Replace {
			h.noteSave(root, r.KB.ID, a.Title, r.Files)
		}
		kb, notes, warnings = r.KB, r.Files, r.Problems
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
	if len(notes) > 0 {
		fmt.Fprintf(&o, "; %d entries: %s", len(notes), strings.Join(notes, ", "))
	}
	if len(added) > 0 {
		fmt.Fprintf(&o, "; added %s", strings.Join(added, ", "))
	}
	fmt.Fprintf(&o, ". Indexed: %d documents, %d passages, %d tables.", kb.Stats.Documents, kb.Stats.Passages, kb.Stats.Tables)
	if len(kb.Stats.Skipped) > 0 {
		fmt.Fprintf(&o, " Skipped: %s.", strings.Join(kb.Stats.Skipped, "; "))
	}
	if len(warnings) > 0 {
		o.WriteString(" For the person to check:")
		for _, w := range warnings {
			fmt.Fprintf(&o, "\n- entry %d (%s): %s", w.Entry, w.Title, w.Text)
		}
		o.WriteString("\n")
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

// checkKnowledgeForTool runs save_knowledge's checks only: a flow has the AI
// fix its entries until they pass, and saves them after. It fails with what
// to fix, so the step that checks fails too.
func (h *Hub) checkKnowledgeForTool(root string, kb KnowledgeBase, found bool, a builtin.SaveKnowledgeArgs) (string, error) {
	content := strings.TrimSpace(a.Content)
	if content == "" {
		return "", errors.New(`give "content": the entries to check`)
	}
	ref := ""
	if found {
		ref = kb.ID
	}
	es, ps, err := h.prepareEntries(root, KnowledgeEntries{KB: ref, Source: strings.TrimSpace(a.Title), Markdown: content}, false)
	if err != nil {
		return "", err
	}
	if kbskill.Blocking(ps) {
		return "", &ErrEntries{Problems: ps, Message: kbskill.FixMessage(es, ps)}
	}
	var o strings.Builder
	fmt.Fprintf(&o, "All %d entries pass the checks; nothing was saved.", len(es))
	for _, p := range ps {
		fmt.Fprintf(&o, "\n- entry %d (%s), for the person to check: %s", p.Entry, p.Title, p.Text)
	}
	return o.String(), nil
}

// entrySaves keeps which entry files each titled save made in a knowledge
// base, so that save_knowledge with replace swaps them for the new ones.
const entrySavesFile = kbDir + "/entry-saves.json"

var entrySavesMu sync.Mutex

func entrySaveKey(kbID, title string) string {
	return kbID + "\x00" + strings.ToLower(strings.TrimSpace(title))
}

func readEntrySaves(root string) map[string][]string {
	m := map[string][]string{}
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entrySavesFile))); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// earlierSave is the entry files the last save titled title made in kbID.
func (h *Hub) earlierSave(root, kbID, title string) []string {
	if strings.TrimSpace(title) == "" {
		return nil
	}
	entrySavesMu.Lock()
	defer entrySavesMu.Unlock()
	return readEntrySaves(root)[entrySaveKey(kbID, title)]
}

// noteSave records the entry files a save titled title made in kbID.
func (h *Hub) noteSave(root, kbID, title string, files []string) {
	if strings.TrimSpace(title) == "" || kbID == "" {
		return
	}
	entrySavesMu.Lock()
	defer entrySavesMu.Unlock()
	m := readEntrySaves(root)
	m[entrySaveKey(kbID, title)] = files
	b, err := json.MarshalIndent(m, "", "  ")
	if err == nil {
		err = fsutil.WriteFileAtomic(filepath.Join(root, filepath.FromSlash(entrySavesFile)), b, 0o644)
	}
	if err != nil {
		slog.Warn("knowledge: could not note which entries a save made; running it again adds new ones", "err", err)
	}
}
