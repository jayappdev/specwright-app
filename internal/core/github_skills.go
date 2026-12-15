package core

// Skills from GitHub: a link to a skill folder (one with SKILL.md), to a
// folder or repository holding several, or to a SKILL.md file. GitHubSkills
// lists what the link holds; ImportGitHubSkills copies the chosen ones into
// the project's skills (.codegen/skills/project/<name>/), with their docs
// and scripts. Imported skills are the project's own from then on: review
// their scripts before an AI runs them.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// GitHubSkill is a skill found behind a GitHub link.
type GitHubSkill struct {
	Name    string   `json:"name"`             // its name in the project
	Desc    string   `json:"desc,omitempty"`   // from SKILL.md
	Path    string   `json:"path"`             // its folder in the repository ("" = the root)
	Files   []string `json:"files"`            // relative to its folder
	Scripts int      `json:"scripts"`          // how many of them are scripts
	Exists  bool     `json:"exists,omitempty"` // the project already has a skill with this name
	Problem string   `json:"problem,omitempty"`
}

// GitHubSkillList is what a link holds.
type GitHubSkillList struct {
	Source string        `json:"source"` // the link, cleaned
	Commit string        `json:"commit,omitempty"`
	Skills []GitHubSkill `json:"skills"`
}

const (
	ghSkillMaxFiles = 300
	ghSkillMaxBytes = 10 << 20
	ghMaxSkills     = 200
)

var nonNameRE = regexp.MustCompile(`[^a-z0-9._-]+`)

// skillNameOf: the frontmatter name, else the folder's, made a valid name
func skillNameOf(md, folder string) string {
	n := ""
	for _, l := range strings.Split(md, "\n") {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, "name:"); ok {
			n = strings.Trim(strings.TrimSpace(v), `"'`)
			break
		}
	}
	if n == "" {
		n = folder
	}
	n = strings.Trim(nonNameRE.ReplaceAllString(strings.ToLower(n), "-"), "-._")
	if len(n) > 60 {
		n = n[:60]
	}
	return n
}

func skillDescOf(md string) string {
	for _, l := range strings.Split(md, "\n") {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, "description:"); ok {
			return textutil.ClipLine(strings.Trim(strings.TrimSpace(v), `"'`), 240)
		}
	}
	for _, l := range strings.Split(md, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(l, "# "))
		if l != "" && l != "---" {
			return textutil.ClipLine(l, 240)
		}
	}
	return ""
}

// fetchSkills fetches g into a temporary folder and finds its skills; the
// caller removes the folder.
func (h *Hub) fetchSkills(root string, g GitHubRef) (string, GitHubSkillList, error) {
	list := GitHubSkillList{Source: g.String(), Skills: []GitHubSkill{}}
	fetch := apphome.ProjectDir(root, "tmp")
	_ = os.MkdirAll(fetch, 0o755)
	tmp, err := os.MkdirTemp(fetch, "gh-skills-")
	if err != nil {
		return "", list, err
	}
	dest := filepath.Join(tmp, "repo")
	if list.Commit, err = h.fetchGitHub(g, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return "", list, err
	}
	base := dest
	if g.Path != "" {
		base = filepath.Join(dest, filepath.FromSlash(g.Path))
	}
	if g.File { // a link to one file: its folder is the skill (only that file was fetched)
		base = filepath.Dir(base)
	}
	existing := h.projectSkillNames(root)
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || len(list.Skills) >= ghMaxSkills {
			return filepath.SkipDir
		}
		if d.IsDir() {
			if p != base && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(d.Name(), "SKILL.md") {
			return nil
		}
		dir := filepath.Dir(p)
		b, _ := os.ReadFile(p)
		md := string(b)
		rel, _ := filepath.Rel(dest, dir)
		if rel == "." {
			rel = ""
		}
		s := GitHubSkill{Name: skillNameOf(md, filepath.Base(dir)), Desc: skillDescOf(md), Path: filepath.ToSlash(rel), Files: []string{}}
		if s.Name == "" || s.Name == "repo" && rel == "" {
			s.Name = skillNameOf("", g.Repo)
		}
		size := 0
		_ = filepath.WalkDir(dir, func(fp string, fd fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if fd.IsDir() {
				if fp != dir && strings.HasPrefix(fd.Name(), ".") {
					return filepath.SkipDir
				}
				// a nested skill is its own
				if fp != dir {
					if _, err := os.Stat(filepath.Join(fp, "SKILL.md")); err == nil {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if !fd.Type().IsRegular() {
				return nil
			}
			fr, _ := filepath.Rel(dir, fp)
			fr = filepath.ToSlash(fr)
			if strings.EqualFold(fr, "SKILL.md") {
				fr = "SKILL.md"
			}
			if info, err := fd.Info(); err == nil {
				size += int(info.Size())
				if info.Mode()&0o111 != 0 || strings.HasPrefix(fr, "scripts/") {
					s.Scripts++
				}
			}
			s.Files = append(s.Files, fr)
			return nil
		})
		sort.Strings(s.Files)
		switch {
		case !extension.LibraryNameRE.MatchString(s.Name):
			s.Problem = fmt.Sprintf("%q cannot be a skill name", s.Name)
		case len(s.Files) > ghSkillMaxFiles:
			s.Problem = fmt.Sprintf("too many files (%d; at most %d)", len(s.Files), ghSkillMaxFiles)
		case size > ghSkillMaxBytes:
			s.Problem = "too large (more than 10 MB)"
		}
		s.Exists = existing[s.Name]
		list.Skills = append(list.Skills, s)
		return nil
	})
	return tmp, list, nil
}

// projectSkillNames: the project's skills (folders and single files)
func (h *Hub) projectSkillNames(root string) map[string]bool {
	out := map[string]bool{}
	ents, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(h.projectSkillsDir())))
	for _, e := range ents {
		out[strings.TrimSuffix(e.Name(), ".md")] = true
	}
	return out
}

func (h *Hub) projectSkillsDir() string {
	h.mu.RLock()
	p := h.profile
	h.mu.RUnlock()
	return p.LibraryDir(workflow.ProjectSkillsDir)
}

// GitHubSkills lists the skills behind a GitHub link, to choose from.
func (h *Hub) GitHubSkills(link string) (GitHubSkillList, error) {
	root, err := h.need()
	if err != nil {
		return GitHubSkillList{}, err
	}
	g, err := ParseGitHubURL(link)
	if err != nil {
		return GitHubSkillList{}, err
	}
	tmp, list, err := h.fetchSkills(root, g)
	if err != nil {
		return list, err
	}
	_ = os.RemoveAll(tmp)
	if len(list.Skills) == 0 {
		return list, fmt.Errorf("%s has no skills: a skill is a folder with a SKILL.md file", g.Label())
	}
	return list, nil
}

// GitHubSkillImport chooses what to import.
type GitHubSkillImport struct {
	Link    string   `json:"link"`
	Names   []string `json:"names"`   // the skills to import (GitHubSkill.Name)
	Replace bool     `json:"replace"` // replace a project skill of the same name (moved to the trash)
}

// ImportGitHubSkills copies the chosen skills into the project's skills.
func (h *Hub) ImportGitHubSkills(r GitHubSkillImport) ([]workflow.Library, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if len(r.Names) == 0 {
		return nil, errors.New("choose at least one skill")
	}
	g, err := ParseGitHubURL(r.Link)
	if err != nil {
		return nil, err
	}
	tmp, list, err := h.fetchSkills(root, g)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, "repo")
	want := map[string]bool{}
	for _, n := range r.Names {
		want[n] = true
	}
	skillsDir := filepath.Join(root, filepath.FromSlash(h.projectSkillsDir()))
	for _, s := range list.Skills {
		if !want[s.Name] {
			continue
		}
		delete(want, s.Name)
		if s.Problem != "" {
			return nil, fmt.Errorf("%s: %s", s.Name, s.Problem)
		}
		if s.Exists {
			if r.Replace { // what the project has now stays a version
				h.recordSkillVersion(root, s.Name, "", "before import")
			}
			if !r.Replace {
				return nil, fmt.Errorf("the project already has a skill called %s: choose Replace, or leave it out", s.Name)
			}
			for _, old := range []string{filepath.Join(skillsDir, s.Name), filepath.Join(skillsDir, s.Name+".md")} {
				if _, err := os.Stat(old); err == nil {
					if err := h.toTrash(old); err != nil {
						return nil, fmt.Errorf("%s: %v", s.Name, err)
					}
				}
			}
		}
		from := filepath.Join(dest, filepath.FromSlash(s.Path))
		to := filepath.Join(skillsDir, s.Name)
		for _, f := range s.Files {
			src := filepath.Join(from, filepath.FromSlash(f))
			if strings.EqualFold(f, "SKILL.md") {
				if _, err := os.Stat(src); err != nil {
					src = filepath.Join(from, "skill.md")
				}
			}
			b, err := os.ReadFile(src)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %v", s.Name, f, err)
			}
			out := filepath.Join(to, filepath.FromSlash(f))
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return nil, err
			}
			mode := os.FileMode(0o644)
			if info, err := os.Stat(src); err == nil && info.Mode()&0o111 != 0 || isScriptFile(f, string(b)) {
				mode = 0o755
			}
			if err := os.WriteFile(out, b, mode); err != nil {
				return nil, err
			}
		}
		label := g.Ref
		if label == "" && len(list.Commit) >= 7 {
			label = list.Commit[:7]
		}
		h.recordSkillVersion(root, s.Name, label, g.String()) // skillversions.go
	}
	if len(want) > 0 {
		var miss []string
		for n := range want {
			miss = append(miss, n)
		}
		sort.Strings(miss)
		return nil, fmt.Errorf("%s does not have %s any more", g.Label(), strings.Join(miss, ", "))
	}
	return h.Libraries()
}
