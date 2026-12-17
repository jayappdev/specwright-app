package core

// The files a slice changes, named in its prompt. Before its first edit
// an agent searched the code for where the slice goes, one search or read
// per model round trip, while the slice plan had named them already: each
// slice's line in slices.md ("scope, files, done when …") and impact.json
// ("files": every file a slice changes, with the slice in "why"). Next
// slice's prompt now lists them, with what the code map says of each, so
// the agent reads them in one turn and searches only for what they do not
// cover. Their contents are not pasted in: an agent reads a file before
// it changes it anyway (Claude Code refuses to edit one it has not read).

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"workflowstudio/internal/procutil"
)

// sliceFilesMax: more files than this, and the list is cut (the rest is
// in impact.json).
const sliceFilesMax = 20

var (
	// a path or file name with an extension: src/main/java/Order.java, OrderService.java
	slicePathRE = regexp.MustCompile(`[A-Za-z0-9_./-]*[A-Za-z0-9_]\.[A-Za-z][A-Za-z0-9]{0,9}\b`)
	// a type name: OrderService, PriceCalc (two capitals at least: not a word that starts a sentence)
	sliceTypeRE = regexp.MustCompile(`\b[A-Z][a-z0-9]+(?:[A-Z][A-Za-z0-9]*)+\b`)
)

// sliceFiles: the project files slice s names, project-relative, in the
// order the plan gives them (its line first, then impact.json).
func sliceFiles(projectDir, folder string, s Slice) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = path.Clean(filepath.ToSlash(p))
		if seen[p] || strings.HasPrefix(p, "../") || len(out) >= sliceFilesMax {
			return
		}
		if fi, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(p))); err == nil && !fi.IsDir() {
			seen[p] = true
			out = append(out, p)
		}
	}
	text := s.Name + " " + s.Detail
	var tracked []string // the project's files, read once when a bare name needs finding
	byName := func(name string) []string {
		if tracked == nil {
			tracked = gitFiles(projectDir)
		}
		var hits []string
		for _, f := range tracked {
			base := path.Base(f)
			if base == name || strings.TrimSuffix(base, path.Ext(base)) == name && isCodeFile(base) {
				hits = append(hits, f)
			}
		}
		return hits
	}
	for _, m := range slicePathRE.FindAllString(text, -1) {
		if strings.Contains(m, "/") {
			add(m)
		} else if hits := byName(m); len(hits) == 1 { // a bare name that is one file only
			add(hits[0])
		}
	}
	for _, m := range sliceTypeRE.FindAllString(text, -1) {
		if hits := byName(m); len(hits) == 1 {
			add(hits[0])
		}
	}
	tag := regexp.MustCompile(fmt.Sprintf(`\bS%d\b`, s.N))
	if b, err := os.ReadFile(filepath.Join(folder, "impact.json")); err == nil {
		var imp Impact
		if json.Unmarshal(b, &imp) == nil {
			for _, f := range imp.Files {
				if tag.MatchString(f.Why) {
					add(f.Path)
				}
			}
		}
	}
	return out
}

// isCodeFile: a file a type name may stand for.
func isCodeFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".java", ".kt", ".scala", ".groovy", ".cs", ".go", ".py", ".rb", ".ts", ".tsx", ".js", ".jsx", ".swift", ".php", ".rs", ".cpp", ".h", ".hpp", ".vue", ".svelte":
		return true
	}
	return false
}

// gitFiles: the project's tracked files (none outside git).
func gitFiles(dir string) []string {
	out, err := procutil.Command("git", "-C", dir, "ls-files").Output()
	if err != nil {
		return []string{}
	}
	files := strings.Split(strings.TrimSpace(string(out)), "\n")
	sort.Strings(files)
	return files
}

// sliceFilesNote: the slice's files for its prompt, each with what the
// code map says of it ("" when the plan names none).
func sliceFilesNote(files []string, units []CodeUnit, projectRel string) string {
	if len(files) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("The files this slice changes, as slices.md and impact.json name them (project-relative):\n")
	for _, f := range files {
		b.WriteString("- " + f)
		var said []string
		for _, u := range units {
			if u.File == path.Join(projectRel, f) && u.Summary != "" && len(said) < 3 {
				said = append(said, u.ID+": "+oneLine(u.Summary, 160))
			}
		}
		if len(said) > 0 {
			b.WriteString(" (" + strings.Join(said, "; ") + ")")
		}
		b.WriteString("\n")
	}
	b.WriteString("Read them all in one turn (several reads at once), then search only for what they do not cover: the code they call, and what calls them.")
	return b.String()
}

// sliceFilesFor: the note naming this run's slice's files ("" when none).
func (h *Hub) sliceFilesFor() string {
	files := h.sliceFileList()
	if len(files) == 0 {
		return ""
	}
	root := h.Root()
	_, project := h.trackProjectDir(root)
	return sliceFilesNote(files, readCodeMap(root, project).Units, filepath.ToSlash(project))
}

// sliceFileList: the files this run's slice names, project-relative (nil
// when there is no slice under way or it names none).
func (h *Hub) sliceFileList() []string {
	p, err := h.SliceProgress()
	if err != nil || p.Folder == "" || p.Work == nil {
		return nil
	}
	dir, _ := h.trackProjectDir(h.Root())
	files := sliceFiles(dir, filepath.Join(dir, filepath.FromSlash(p.Folder)), *p.Work)
	if len(files) == 0 {
		return nil
	}
	return files
}
