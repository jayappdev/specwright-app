package core

// Tags on knowledge bases and skills: kept in the project
// (.codegen/tags.json, so the team shares them), keyed "kb:<id>" or
// "skill:<scope>/<name>". (Tools' tags are the person's own: tool-tags.json.)

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"workflowstudio/internal/apphome"
)

const tagsFile = apphome.ProjectDirName + "/tags.json"

// cleanTags: lower case, words joined by "-", at most 40 characters, no
// repeats, a leading # dropped
func cleanTags(tags []string) []string {
	var clean []string
	for _, t := range tags {
		t = strings.ToLower(strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(t), "#")), "-"))
		if t != "" && len(t) <= 40 && !slices.Contains(clean, t) {
			clean = append(clean, t)
		}
	}
	return clean
}

func tagsPath(root string) string { return filepath.Join(root, filepath.FromSlash(tagsFile)) }

func loadTags(root string) map[string][]string {
	out := map[string][]string{}
	if b, err := os.ReadFile(tagsPath(root)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// Tags returns the project's knowledge base and skill tags (key → tags).
func (h *Hub) Tags() (map[string][]string, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	return loadTags(root), nil
}

// SetTags replaces one item's tags and returns them all.
func (h *Hub) SetTags(key string, tags []string) (map[string][]string, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, "kb:") && !strings.HasPrefix(key, "skill:") || len(key) < 4 {
		return nil, errors.New("tag a knowledge base (kb:<id>) or a skill (skill:<scope>/<name>)")
	}
	clean := cleanTags(tags)
	if len(clean) > 20 {
		return nil, errors.New("at most 20 tags each")
	}
	all := loadTags(root)
	if len(clean) == 0 {
		delete(all, key)
	} else {
		all[key] = clean
	}
	return all, saveTags(root, all)
}

func saveTags(root string, all map[string][]string) error {
	p := tagsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(all, "", "  ")
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

// dropTags forgets a deleted item's tags.
func dropTags(root, key string) {
	all := loadTags(root)
	if _, ok := all[key]; ok {
		delete(all, key)
		_ = saveTags(root, all)
	}
}
