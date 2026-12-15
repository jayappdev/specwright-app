package core

// Versions of project skills (Library › Skills).
//
// A project skill's folder (.codegen/skills/project/<name>/) is the version
// in use. Saved versions are copies of it, side by side, under
// .codegen/skill-versions/<name>/<version>/, listed in versions.json there.
// Importing a skill from GitHub and editing its SKILL.md save a version;
// "Use" puts a saved version back in the skill's folder (saving unsaved
// changes first, so nothing is lost). The Spec workflow can pin a step's
// skill to a saved version (workflow.SkillUse).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/workflow"
)

var skillVersionRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// SkillVersion is one saved version of a project skill.
type SkillVersion struct {
	workflow.SkillVersionRef
	Path    string `json:"path"` // its SKILL.md (workspace-relative)
	Dir     string `json:"dir"`
	Current bool   `json:"current,omitempty"` // the skill's folder holds it now
}

// SkillVersionList is a project skill's saved versions, newest first.
type SkillVersionList struct {
	Name     string         `json:"name"`
	Current  string         `json:"current,omitempty"` // "" when the folder changed since, or none saved
	Changed  bool           `json:"changed"`           // the folder has changes no version holds
	Versions []SkillVersion `json:"versions"`
}

// projectSkill finds a project skill by name.
func (ls *librariesService) projectSkill(root, name string) (workflow.Library, error) {
	_, p := ls.ws.openProject()
	for _, l := range workflow.Libraries(root, p) {
		if l.Kind == "skill" && l.Scope == "project" && l.Name == name {
			return l, nil
		}
	}
	return workflow.Library{}, fmt.Errorf("no project skill called %q", name)
}

func skillMetaFile(root, name string) string {
	return filepath.Join(root, filepath.FromSlash(workflow.SkillVersionsDir), name, "versions.json")
}

func writeSkillMeta(root, name string, m workflow.SkillVersionMeta) error {
	f := skillMetaFile(root, name)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(f, b, 0o644)
}

// SkillVersions lists a project skill's saved versions.
func (ls *librariesService) SkillVersions(name string) (SkillVersionList, error) {
	root, err := ls.ws.need()
	if err != nil {
		return SkillVersionList{}, err
	}
	l, err := ls.projectSkill(root, name)
	if err != nil {
		return SkillVersionList{}, err
	}
	return skillVersionList(root, l), nil
}

func skillVersionList(root string, l workflow.Library) SkillVersionList {
	m := workflow.ReadSkillMeta(root, l.Name)
	hash := workflow.SkillHash(root, l)
	out := SkillVersionList{Name: l.Name, Versions: []SkillVersion{}, Changed: true}
	if m.Current != "" && m.Hash == hash {
		out.Current = m.Current
	}
	for i := len(m.Versions) - 1; i >= 0; i-- {
		v := m.Versions[i]
		dir := workflow.SkillVersionDir(l.Name, v.Version)
		out.Versions = append(out.Versions, SkillVersion{SkillVersionRef: v, Dir: dir, Path: dir + "/SKILL.md", Current: v.Version == out.Current})
		if v.Hash == hash {
			out.Changed = false
		}
	}
	return out
}

// SaveSkillVersion saves a project skill's folder as a version: version
// names it ("" = the next v<N>), note says what changed.
func (ls *librariesService) SaveSkillVersion(name, version, note string) (SkillVersionList, error) {
	root, err := ls.ws.need()
	if err != nil {
		return SkillVersionList{}, err
	}
	l, err := ls.projectSkill(root, name)
	if err != nil {
		return SkillVersionList{}, err
	}
	if _, err := saveSkillVersion(root, l, strings.TrimSpace(version), "saved", strings.TrimSpace(note), false); err != nil {
		return SkillVersionList{}, err
	}
	return skillVersionList(root, l), nil
}

// saveSkillVersion copies the skill's folder into a new version and makes
// it current. When a saved version already has this content: auto (an
// import, an edit) makes that one current; an explicit save says so.
func saveSkillVersion(root string, l workflow.Library, version, source, note string, auto bool) (string, error) {
	if version != "" && !skillVersionRE.MatchString(version) {
		return "", errors.New("a version name uses letters, digits, '.', '-' and '_', e.g. 1.2.0 or v3 (up to 40)")
	}
	m := workflow.ReadSkillMeta(root, l.Name)
	hash := workflow.SkillHash(root, l)
	for _, v := range m.Versions {
		if v.Hash == hash {
			if !auto {
				return "", fmt.Errorf("this content is already saved as version %s", v.Version)
			}
			m.Current, m.Hash = v.Version, hash
			return v.Version, writeSkillMeta(root, l.Name, m)
		}
	}
	taken := func(v string) bool {
		for _, x := range m.Versions {
			if strings.EqualFold(x.Version, v) {
				return true
			}
		}
		return false
	}
	switch {
	case version == "":
		for n := len(m.Versions) + 1; ; n++ {
			if version = fmt.Sprintf("v%d", n); !taken(version) {
				break
			}
		}
	case taken(version) && auto: // an import of a tag saved before, changed since
		base := version
		for n := 2; taken(version); n++ {
			version = fmt.Sprintf("%s-%d", base, n)
		}
	case taken(version):
		return "", fmt.Errorf("%s already has a version %s", l.Name, version)
	}
	abs := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	to := abs(workflow.SkillVersionDir(l.Name, version))
	files := []string{}
	if l.Dir != "" {
		files = workflow.SkillFiles(abs(l.Dir))
	}
	if err := copySkillFile(abs(l.Path), filepath.Join(to, "SKILL.md")); err != nil {
		_ = os.RemoveAll(to)
		return "", err
	}
	for _, f := range files {
		if err := copySkillFile(abs(l.Dir+"/"+f), filepath.Join(to, filepath.FromSlash(f))); err != nil {
			_ = os.RemoveAll(to)
			return "", err
		}
	}
	m.Versions = append(m.Versions, workflow.SkillVersionRef{Version: version, Saved: time.Now().UTC(), Source: source, Note: note, Hash: hash})
	m.Current, m.Hash = version, hash
	return version, writeSkillMeta(root, l.Name, m)
}

// copySkillFile copies one file, keeping it executable when it was.
func copySkillFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(from); err == nil && fi.Mode()&0o111 != 0 {
		mode = 0o755
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(to, b, mode); err != nil {
		return err
	}
	return os.Chmod(to, mode)
}

// UseSkillVersion puts a saved version in the skill's folder, so everything
// that uses the skill unpinned gets it. Changes no version holds are saved
// as a version first.
func (ls *librariesService) UseSkillVersion(name, version string) (SkillVersionList, error) {
	root, err := ls.ws.need()
	if err != nil {
		return SkillVersionList{}, err
	}
	l, err := ls.projectSkill(root, name)
	if err != nil {
		return SkillVersionList{}, err
	}
	m := workflow.ReadSkillMeta(root, name)
	found := false
	for _, v := range m.Versions {
		found = found || v.Version == version
	}
	if !found {
		return SkillVersionList{}, fmt.Errorf("%s has no version %s", name, version)
	}
	if _, err := saveSkillVersion(root, l, "", "unsaved changes", "saved before using "+version, true); err != nil {
		return SkillVersionList{}, err
	}
	abs := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	from := abs(workflow.SkillVersionDir(name, version))
	if l.Dir == "" { // a single-file skill: only its SKILL.md
		if err := copySkillFile(filepath.Join(from, "SKILL.md"), abs(l.Path)); err != nil {
			return SkillVersionList{}, err
		}
	} else {
		dir := abs(l.Dir)
		// the folder's files (hidden ones and node_modules stay)
		for _, f := range workflow.SkillFiles(dir) {
			_ = os.Remove(filepath.Join(dir, filepath.FromSlash(f)))
		}
		_ = os.Remove(filepath.Join(dir, "SKILL.md"))
		if err := copySkillFile(filepath.Join(from, "SKILL.md"), filepath.Join(dir, "SKILL.md")); err != nil {
			return SkillVersionList{}, err
		}
		for _, f := range workflow.SkillFiles(from) {
			if err := copySkillFile(filepath.Join(from, filepath.FromSlash(f)), filepath.Join(dir, filepath.FromSlash(f))); err != nil {
				return SkillVersionList{}, err
			}
		}
		removeEmptyDirs(dir)
	}
	if l, err = ls.projectSkill(root, name); err != nil {
		return SkillVersionList{}, err
	}
	m = workflow.ReadSkillMeta(root, name)
	m.Current, m.Hash = version, workflow.SkillHash(root, l)
	if err := writeSkillMeta(root, name, m); err != nil {
		return SkillVersionList{}, err
	}
	return skillVersionList(root, l), nil
}

// removeEmptyDirs removes the empty folders under dir (not dir itself).
func removeEmptyDirs(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() {
			p := filepath.Join(dir, e.Name())
			removeEmptyDirs(p)
			_ = os.Remove(p) // fails when not empty
		}
	}
}

// DeleteSkillVersion moves a saved version to Workflow Studio's trash. The one
// the skill's folder holds now stays.
func (ls *librariesService) DeleteSkillVersion(name, version string) (SkillVersionList, error) {
	root, err := ls.ws.need()
	if err != nil {
		return SkillVersionList{}, err
	}
	l, err := ls.projectSkill(root, name)
	if err != nil {
		return SkillVersionList{}, err
	}
	list := skillVersionList(root, l)
	if list.Current == version {
		return SkillVersionList{}, fmt.Errorf("%s is the version in use: use another one first", version)
	}
	m := workflow.ReadSkillMeta(root, name)
	keep := m.Versions[:0]
	found := false
	for _, v := range m.Versions {
		if v.Version == version {
			found = true
			continue
		}
		keep = append(keep, v)
	}
	if !found || !skillVersionRE.MatchString(version) {
		return SkillVersionList{}, fmt.Errorf("%s has no version %s", name, version)
	}
	if err := ls.toTrash(filepath.Join(root, filepath.FromSlash(workflow.SkillVersionDir(name, version)))); err != nil && !os.IsNotExist(err) {
		return SkillVersionList{}, err
	}
	m.Versions = keep
	if err := writeSkillMeta(root, name, m); err != nil {
		return SkillVersionList{}, err
	}
	return skillVersionList(root, l), nil
}

// recordSkillVersion saves a project skill's new content as a version after
// an import or an edit (no error when it cannot: the skill itself is saved).
func (ls *librariesService) recordSkillVersion(root, name, version, source string) {
	if l, err := ls.projectSkill(root, name); err == nil {
		if version != "" && !skillVersionRE.MatchString(version) {
			version = strings.Trim(nonNameRE.ReplaceAllString(strings.ToLower(version), "-"), "-._")
			if !skillVersionRE.MatchString(version) {
				version = ""
			}
		}
		_, _ = saveSkillVersion(root, l, version, source, "", true)
	}
}
