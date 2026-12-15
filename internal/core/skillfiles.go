package core

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/workflow"
)

// A project skill can be a folder with more than SKILL.md: docs and
// references in sub-folders that SKILL.md links to (relative paths), and
// its scripts in scripts/. The wizard creates, edits and deletes these
// files; the agent is told which files a selected skill has.
//
//   .codegen/skills/project/<skill>/SKILL.md
//   .codegen/skills/project/<skill>/scripts/gen-dto.sh
//   .codegen/skills/project/<skill>/docs/api.md

// SkillFileSave is a file inside a project skill's folder.
type SkillFileSave struct {
	Skill   string `json:"skill"`   // the skill's name
	Path    string `json:"path"`    // relative to the skill folder, e.g. scripts/gen.sh or docs/api.md
	Content string `json:"content"` // the file's text
	OldPath string `json:"oldPath"` // the file's current relative path when editing (renames)
}

// cleanSkillPath checks a path inside a skill folder.
func cleanSkillPath(p string) (string, error) { return extension.CleanSkillPath(p) }

// skillDir finds a project skill's folder, turning a single-file skill
// (<name>.md) into a folder (<name>/SKILL.md) so it can hold more files.
func (ls *librariesService) skillDir(root, name string) (rel string, err error) {
	if !extension.LibraryNameRE.MatchString(name) {
		return "", fmt.Errorf("%q is not a skill name", name)
	}
	_, p := ls.ws.openProject()
	base := p.LibraryDir(workflow.ProjectSkillsDir)
	rel = base + "/" + name
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if fi, err := os.Stat(abs); err == nil && fi.IsDir() {
		return rel, nil
	}
	single := abs + ".md"
	if _, err := os.Stat(single); err != nil {
		return "", fmt.Errorf("there is no project skill called %s; create it first", name)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(single, filepath.Join(abs, "SKILL.md")); err != nil {
		return "", err
	}
	return rel, nil
}

// isScriptFile says whether a skill file should be executable.
func isScriptFile(rel, content string) bool {
	return strings.HasPrefix(rel, "scripts/") || strings.HasPrefix(content, "#!")
}

var scriptExtRE = regexp.MustCompile(`(?i)\.(sh|bash|zsh|py|js|mjs|cjs|ts|rb|pl|ps1|bat|cmd)$`)

// isSkillScript: a file in a skill folder that is run rather than read
// (judged by its path alone, for prompts).
func isSkillScript(rel string) bool {
	return strings.HasPrefix(rel, "scripts/") || scriptExtRE.MatchString(rel)
}

// skillFilesNote tells the AI where a skill folder is and what else it
// holds, its scripts apart, so it can read the docs SKILL.md links to and
// run the scripts it says to (with the shell tool, which the person
// approves). "" for a skill that is only SKILL.md. Keep in step with
// skillFilesNote in frontend/src/views/flows/intro.js.
func skillFilesNote(dir string, files []string) string {
	if dir == "" || len(files) == 0 {
		return ""
	}
	var docs, scripts []string
	for _, f := range files {
		if isSkillScript(f) {
			scripts = append(scripts, f)
		} else {
			docs = append(docs, f)
		}
	}
	list := func(l []string) string {
		const max = 40
		if len(l) > max {
			return strings.Join(l[:max], ", ") + fmt.Sprintf(" and %d more", len(l)-max)
		}
		return strings.Join(l, ", ")
	}
	note := " Its folder is " + dir + "/ (paths in SKILL.md are relative to it)."
	if len(docs) > 0 {
		note += " Other files: " + list(docs) + " (read the ones SKILL.md points to)."
	}
	if len(scripts) > 0 {
		note += " Scripts: " + list(scripts) + ". When the skill says to run one, read it first, then run it with run_command" +
			" (or your shell tool) from the workspace root, e.g. " + dir + "/" + scripts[0] +
			" or through its interpreter (python3, node, bash); the person approves each command."
	}
	return note
}

// SaveSkillFile creates, updates or renames a file in a project skill.
func (ls *librariesService) SaveSkillFile(r SkillFileSave) ([]workflow.Library, error) {
	root, err := ls.ws.need()
	if err != nil {
		return nil, err
	}
	rel, err := cleanSkillPath(r.Path)
	if err != nil {
		return nil, err
	}
	old := ""
	if strings.TrimSpace(r.OldPath) != "" {
		if old, err = cleanSkillPath(r.OldPath); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(r.Content) == "" {
		return nil, errors.New("the file is empty")
	}
	dir, err := ls.skillDir(root, strings.TrimSpace(r.Skill))
	if err != nil {
		return nil, err
	}
	abs := filepath.Join(root, filepath.FromSlash(dir), filepath.FromSlash(rel))
	if old != rel {
		if _, err := os.Stat(abs); err == nil {
			return nil, fmt.Errorf("%s already has a file %s", r.Skill, rel)
		}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, err
	}
	mode := os.FileMode(0o644)
	if isScriptFile(rel, r.Content) {
		mode = 0o755
	}
	if err := os.WriteFile(abs, []byte(r.Content), mode); err != nil {
		return nil, err
	}
	_ = os.Chmod(abs, mode)
	if old != "" && old != rel {
		oldAbs := filepath.Join(root, filepath.FromSlash(dir), filepath.FromSlash(old))
		_ = os.Remove(oldAbs)
		pruneEmptyDirs(filepath.Dir(oldAbs), filepath.Join(root, filepath.FromSlash(dir)))
	}
	return ls.Libraries()
}

// DeleteSkillFile moves a file of a project skill to Workflow Studio's trash.
func (ls *librariesService) DeleteSkillFile(skill, file string) ([]workflow.Library, error) {
	root, err := ls.ws.need()
	if err != nil {
		return nil, err
	}
	rel, err := cleanSkillPath(file)
	if err != nil {
		return nil, err
	}
	dir, err := ls.skillDir(root, strings.TrimSpace(skill))
	if err != nil {
		return nil, err
	}
	abs := filepath.Join(root, filepath.FromSlash(dir), filepath.FromSlash(rel))
	if err := ls.toTrash(abs); err != nil {
		return nil, fmt.Errorf("%s: %v", path.Join(dir, rel), err)
	}
	pruneEmptyDirs(filepath.Dir(abs), filepath.Join(root, filepath.FromSlash(dir)))
	return ls.Libraries()
}

// pruneEmptyDirs removes empty folders from dir up to (not including) stop.
func pruneEmptyDirs(dir, stop string) {
	for dir != stop && strings.HasPrefix(dir, stop+string(filepath.Separator)) {
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}
