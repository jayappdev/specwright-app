package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"workflowstudio/internal/flow"
)

func TestParseGitHubURL(t *testing.T) {
	cases := map[string]GitHubRef{
		"https://github.com/acme/docs":                            {Owner: "acme", Repo: "docs"},
		"github.com/acme/docs.git":                                {Owner: "acme", Repo: "docs"},
		"acme/docs":                                               {Owner: "acme", Repo: "docs"},
		"https://github.com/acme/docs/tree/main/guides/api":       {Owner: "acme", Repo: "docs", Ref: "main", Path: "guides/api"},
		"https://www.github.com/acme/docs/blob/v2/README.md":      {Owner: "acme", Repo: "docs", Ref: "v2", Path: "README.md", File: true},
		"https://github.com/anthropics/skills/tree/main/document": {Owner: "anthropics", Repo: "skills", Ref: "main", Path: "document"},
	}
	for in, want := range cases {
		g, err := ParseGitHubURL(in)
		if err != nil || g != want {
			t.Errorf("%s: %+v %v", in, g, err)
		}
	}
	for _, bad := range []string{"", "https://gitlab.com/a/b", "acme", "https://github.com/acme/docs/issues/3", "https://github.com/a/b/tree/main/../x"} {
		if _, err := ParseGitHubURL(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	g, _ := ParseGitHubURL("https://github.com/acme/docs/tree/main/guides")
	if g.String() != "https://github.com/acme/docs/tree/main/guides" || g.Label() != "acme/docs/guides" {
		t.Fatal(g.String(), g.Label())
	}
}

// ghRepo makes a local repository standing in for github.com/acme/kit.
func ghRepo(t *testing.T, files map[string]string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	for p, c := range files {
		f := filepath.Join(dir, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		mode := os.FileMode(0o644)
		if strings.HasPrefix(p, "skills/") && strings.Contains(p, "/scripts/") {
			mode = 0o755
		}
		if err := os.WriteFile(f, []byte(c), mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "uploadpack.allowFilter", "true"}, {"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "kit"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	was := githubCloneURL
	githubCloneURL = func(g GitHubRef) string { return "file://" + dir }
	t.Cleanup(func() { githubCloneURL = was })
}

func TestGitHubKnowledgeAndSkills(t *testing.T) {
	h, root := newHub(t)
	ghRepo(t, map[string]string{
		"README.md":                               "# Kit\nNot for the knowledge base.",
		"docs/guide.md":                           "# Guide\nOrders are refunded within 14 days.",
		"docs/api/orders.md":                      "# Orders API\nPOST /orders places an order.",
		"skills/pdf-tools/SKILL.md":               "---\nname: pdf-tools\ndescription: Fill and merge PDF forms\n---\n# PDF tools\nRun scripts/merge.sh.",
		"skills/pdf-tools/scripts/merge.sh":       "#!/bin/sh\necho merge\n",
		"skills/pdf-tools/docs/forms.md":          "Forms help.",
		"skills/Release Notes/SKILL.md":           "# Release notes\nWrite release notes from merged PRs.",
		"skills/Release Notes/templates/notes.md": "## Changes",
	})

	// a knowledge base from a folder of the repository
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Kit docs", Sources: []KBSource{{Kind: "github", Value: "github.com/acme/kit/tree/main/docs"}}})
	if err != nil || kb.Sources[0].Value != "https://github.com/acme/kit/tree/main/docs" {
		t.Fatalf("%+v %v", kb, err)
	}
	kb, err = h.IndexKnowledgeBase(kb.ID)
	if err != nil || kb.Stats.Documents != 2 {
		t.Fatalf("%+v %v", kb.Stats, err)
	}
	if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Bad", Sources: []KBSource{{Kind: "github", Value: "https://gitlab.com/a/b"}}}); err == nil {
		t.Fatal("a non-GitHub link must be refused")
	}
	// the fetched copy does not stay behind
	if ents, _ := os.ReadDir(filepath.Join(root, ".codegen", "knowledge", ".fetch")); len(ents) != 0 {
		t.Fatalf("left behind: %v", ents)
	}

	// skills: listed, then imported with their files and scripts
	list, err := h.GitHubSkills("https://github.com/acme/kit/tree/main/skills")
	if err != nil || len(list.Skills) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	by := map[string]GitHubSkill{}
	for _, s := range list.Skills {
		by[s.Name] = s
	}
	pdf, notes := by["pdf-tools"], by["release-notes"]
	if pdf.Desc != "Fill and merge PDF forms" || pdf.Scripts != 1 || strings.Join(pdf.Files, ",") != "SKILL.md,docs/forms.md,scripts/merge.sh" || notes.Path != "skills/Release Notes" {
		t.Fatalf("%+v %+v", pdf, notes)
	}
	if _, err := h.ImportGitHubSkills(GitHubSkillImport{Link: list.Source, Names: []string{"pdf-tools", "release-notes"}}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, filepath.FromSlash(h.projectSkillsDir()))
	info, err := os.Stat(filepath.Join(dir, "pdf-tools", "scripts", "merge.sh"))
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("the script must keep running: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "release-notes", "templates", "notes.md")); err != nil {
		t.Fatal(err)
	}
	// a flow's AI step that follows it is told its folder, docs and scripts
	skill := h.projectSkillsDir() + "/pdf-tools/SKILL.md"
	suffix := h.aiSuffix(&flow.Flow{Skills: []flow.Skill{{Path: skill}}}, nil, flow.Data{})
	for _, want := range []string{
		"- " + skill + " Its folder is " + h.projectSkillsDir() + "/pdf-tools/",
		"Other files: docs/forms.md (",
		"Scripts: scripts/merge.sh. When the skill says to run one",
		"e.g. " + h.projectSkillsDir() + "/pdf-tools/scripts/merge.sh",
	} {
		if !strings.Contains(suffix, want) {
			t.Fatalf("missing %q in\n%s", want, suffix)
		}
	}
	// again: it exists now, replaced only when asked
	list, _ = h.GitHubSkills("acme/kit")
	if len(list.Skills) != 2 || !list.Skills[0].Exists {
		t.Fatalf("%+v", list.Skills)
	}
	if _, err := h.ImportGitHubSkills(GitHubSkillImport{Link: "acme/kit", Names: []string{"pdf-tools"}}); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Fatalf("must ask before replacing: %v", err)
	}
	// a version named for the branch, with where it came from
	if v, err := h.SkillVersions("pdf-tools"); err != nil || len(v.Versions) != 1 || v.Current != "main" || v.Versions[0].Source != "https://github.com/acme/kit/tree/main/skills" {
		t.Fatalf("imported version: %+v %v", v, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pdf-tools", "local.md"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ImportGitHubSkills(GitHubSkillImport{Link: "acme/kit", Names: []string{"pdf-tools"}, Replace: true}); err != nil {
		t.Fatal(err)
	}
	// the local change stays a version; the same content imported again is
	// the version saved for it, not a copy
	if v, _ := h.SkillVersions("pdf-tools"); len(v.Versions) != 2 || v.Versions[0].Source != "before import" || v.Current != "main" {
		t.Fatalf("re-imported: %+v", v)
	}
	// a link to one SKILL.md
	list, err = h.GitHubSkills("https://github.com/acme/kit/blob/main/skills/pdf-tools/SKILL.md")
	if err != nil || len(list.Skills) != 1 || list.Skills[0].Name != "pdf-tools" {
		t.Fatalf("%+v %v", list, err)
	}
	// a link with no skills, and a missing folder
	if _, err := h.GitHubSkills("https://github.com/acme/kit/tree/main/docs"); err == nil || !strings.Contains(err.Error(), "no skills") {
		t.Fatalf("%v", err)
	}
	if _, err := h.GitHubSkills("https://github.com/acme/kit/tree/main/nothing"); err == nil {
		t.Fatal("a missing folder must fail")
	}
	if _, err := h.GitHubSkills("https://github.com/acme/kit/tree/no-such-branch/docs"); err == nil || !strings.Contains(err.Error(), "no branch") {
		t.Fatalf("%v", err)
	}
}
