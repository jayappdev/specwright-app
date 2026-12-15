// Package library is Workflow Studio's one shared library of flows, knowledge
// bases, tools and their connectors, skills and scripts, kept in
// ~/.flowwright/library and used by every folder.
//
// A project's Workflow Studio files are in ~/.flowwright/projects/<name>-<hash>
// (internal/storage); there, flows/, knowledge/ and tools/ are links into
// the library, so every path Workflow Studio and the agents use
// (.codegen/flows/<id>.json, .codegen/tools/project/<tool>.js…) still works
// and leads to the same files from any folder. The tool registry, kept in
// .codegen/extensions.json before, is then tools/extensions.json
// (extension.Store.Path), and the connectors, .codegen/connectors.json
// before, tools/connectors.json.
//
// Join brings a project that has its own into the library, losing
// nothing: what the library does not have yet moves in; what it has the
// same is left out; a different one of the same name comes in renamed
// <name>-<project>. What the project had is kept, as it was, in
// .before-library-<time>/ next to the links.
package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/extension"
)

// Shared are the folders the library holds, as named in .codegen.
var Shared = []string{"flows", "knowledge", "tools", "skills", "skill-versions", "scripts"}

// Dir is the library: ~/.flowwright/library.
func Dir() string { return filepath.Join(apphome.Home(), "library") }

// Report says what Join did, for the person.
type Report struct {
	Added   int      `json:"added,omitempty"`   // flows, knowledge bases and tools moved in
	Same    int      `json:"same,omitempty"`    // already in the library, the same
	Renamed []string `json:"renamed,omitempty"` // "tool x is now x-shop"
	Kept    string   `json:"kept,omitempty"`    // where the project's files were kept
	From    []string `json:"from,omitempty"`    // folders whose .codegen was moved out to bring them in
	// Names: the renamed ones, by kind ("tool", "flow", "knowledge",
	// "connector", "skill:global", "skill:project", "script") and old name,
	// for the project's own choices that name them
	Names map[string]map[string]string `json:"-"`
}

func (r *Report) renamed(kind, label, old, nu string) {
	if r.Names == nil {
		r.Names = map[string]map[string]string{}
	}
	if r.Names[kind] == nil {
		r.Names[kind] = map[string]string{}
	}
	r.Names[kind][old] = nu
	r.Renamed = append(r.Renamed, fmt.Sprintf("%s %s is now %s", label, old, nu))
}

// Linked reports whether data (a project's Workflow Studio folder) uses the
// library for every shared folder.
func Linked(data string) bool {
	for _, s := range Shared {
		if fi, err := os.Lstat(filepath.Join(data, s)); err != nil || fi.Mode()&os.ModeSymlink == 0 && !isJunction(fi) {
			return false
		}
	}
	return true
}

// Join makes data's flows, knowledge and tools the library's (lib), after
// bringing what data has into it. root is the project folder: it names the
// renamed copies, and a knowledge base's sources in it become full paths,
// so the base reads the same files from any folder.
func Join(data, lib, root string) (Report, error) {
	project := filepath.Base(root)
	var rep Report
	if Linked(data) {
		return rep, nil
	}
	for _, s := range Shared {
		if err := os.MkdirAll(filepath.Join(lib, s), 0o755); err != nil {
			return rep, err
		}
	}
	suffix := slug(project)
	if suffix == "" {
		suffix = "project"
	}
	j := &joiner{data: data, lib: lib, root: root, suffix: suffix, rep: &rep}
	steps := []struct {
		name string
		fn   func() error
	}{{"tools", j.tools}, {"flows", j.flows}, {"knowledge", j.knowledge}, {"skills", j.skills}, {"skill-versions", j.skillVersions}, {"scripts", j.scripts}}
	for _, st := range steps {
		if linked(filepath.Join(data, st.name)) {
			if st.name == "tools" && exists(filepath.Join(data, "connectors.json")) {
				// tools shared before connectors were: bring them now
				if err := j.connectors(); err != nil {
					return rep, fmt.Errorf("bringing the connectors into the library: %w", err)
				}
			}
			continue
		}
		if err := st.fn(); err != nil {
			return rep, fmt.Errorf("bringing the %s into the library: %w", st.name, err)
		}
	}
	// keep what the project had, then link
	stamp := time.Now().Format("20060102-150405")
	kept := filepath.Join(data, ".before-library-"+stamp)
	keep := func(name string) error {
		p := filepath.Join(data, name)
		if _, err := os.Lstat(p); err != nil || linked(p) {
			return nil
		}
		if err := os.MkdirAll(kept, 0o755); err != nil {
			return err
		}
		rep.Kept = kept
		return os.Rename(p, filepath.Join(kept, name))
	}
	for _, f := range []string{"extensions.json", "connectors.json"} {
		if err := keep(f); err != nil {
			return rep, err
		}
	}
	for _, s := range Shared {
		if err := keep(s); err != nil {
			return rep, err
		}
		p := filepath.Join(data, s)
		if linked(p) {
			continue
		}
		if err := apphome.Link(filepath.Join(lib, s), p); err != nil {
			return rep, fmt.Errorf("linking %s to the library: %w", s, err)
		}
	}
	return rep, nil
}

type joiner struct {
	data, lib, root, suffix string
	rep                     *Report
}

// registry is extensions.json
type registry struct {
	Version    int                   `json:"version"`
	Extensions []extension.Extension `json:"extensions"`
}

func readRegistry(p string) (registry, error) {
	r := registry{Version: 1}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return r, nil
	}
	err = json.Unmarshal(b, &r)
	return r, err
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// tools: the registry's tools with their files under tools/<scope>/
func (j *joiner) tools() error {
	mine, err := readRegistry(filepath.Join(j.data, "extensions.json"))
	if err != nil {
		return fmt.Errorf("reading extensions.json: %w", err)
	}
	libReg := filepath.Join(j.lib, "tools", "extensions.json")
	theirs, err := readRegistry(libReg)
	if err != nil {
		return fmt.Errorf("reading the library's extensions.json: %w", err)
	}
	have := map[string]int{}
	for i, e := range theirs.Extensions {
		have[e.Name] = i
	}
	src := filepath.Join(j.data, "tools")
	moved := map[string]bool{}
	for _, e := range mine.Extensions {
		files := toolFiles(src, e.Name)
		if i, ok := have[e.Name]; ok {
			if sameTool(e, theirs.Extensions[i], src, filepath.Join(j.lib, "tools")) {
				j.rep.Same++
				for _, f := range files {
					moved[f] = true
				}
				continue
			}
			nn := unique(j.suffixed(e.Name), func(n string) bool {
				_, taken := have[n]
				return taken || len(toolFiles(filepath.Join(j.lib, "tools"), n)) > 0
			})
			was := e.Hash == e.Fingerprint()
			for _, f := range files {
				rel, _ := filepath.Rel(src, f)
				base := filepath.Base(rel)
				nb := nn + strings.TrimPrefix(base, e.Name)
				dst := filepath.Join(j.lib, "tools", filepath.Dir(rel), nb)
				if err := moveNew(f, dst); err != nil {
					return err
				}
				moved[f] = true
				oldRel := ".codegen/tools/" + filepath.ToSlash(rel)
				newRel := ".codegen/tools/" + filepath.ToSlash(filepath.Join(filepath.Dir(rel), nb))
				e.Command = strings.ReplaceAll(e.Command, oldRel, newRel)
				if e.ScriptPath == oldRel || strings.HasPrefix(e.ScriptPath, oldRel+"/") {
					e.ScriptPath = newRel + strings.TrimPrefix(e.ScriptPath, oldRel)
				}
			}
			j.rep.renamed("tool", "tool", e.Name, nn)
			e.Name = nn
			if was && e.Approved {
				e.Hash = e.Fingerprint() // the same tool: only its file's name changed
			}
			have[nn] = len(theirs.Extensions)
			theirs.Extensions = append(theirs.Extensions, e)
			continue
		}
		for _, f := range files {
			rel, _ := filepath.Rel(src, f)
			if err := moveNew(f, filepath.Join(j.lib, "tools", rel)); err != nil {
				return err
			}
			moved[f] = true
		}
		j.rep.Added++
		have[e.Name] = len(theirs.Extensions)
		theirs.Extensions = append(theirs.Extensions, e)
	}
	// files of no registered tool: brought in when the name is free
	for _, scope := range []string{"project", "global"} {
		ents, _ := os.ReadDir(filepath.Join(src, scope))
		for _, d := range ents {
			f := filepath.Join(src, scope, d.Name())
			if moved[f] {
				continue
			}
			dst := filepath.Join(j.lib, "tools", scope, d.Name())
			if _, err := os.Lstat(dst); err == nil {
				continue // kept with the project's files
			}
			if err := moveNew(f, dst); err != nil {
				return err
			}
		}
	}
	sort.SliceStable(theirs.Extensions, func(a, b int) bool { return theirs.Extensions[a].Name < theirs.Extensions[b].Name })
	if err := writeJSON(libReg, theirs); err != nil {
		return err
	}
	return j.connectors()
}

// connectors: the tools' saved settings for one data source
// (connectors.json), by id; one of a renamed tool follows it
func (j *joiner) connectors() error {
	var mine, theirs []map[string]any
	if err := readList(filepath.Join(j.data, "connectors.json"), &mine); err != nil {
		return fmt.Errorf("reading connectors.json: %w", err)
	}
	dst := filepath.Join(j.lib, "tools", "connectors.json")
	if err := readList(dst, &theirs); err != nil {
		return fmt.Errorf("reading the library's connectors.json: %w", err)
	}
	if len(mine) == 0 {
		return nil
	}
	idx := map[string]int{}
	for i, c := range theirs {
		idx[str(c["id"])] = i
	}
	tools := j.rep.Names["tool"]
	for _, c := range mine {
		id := str(c["id"])
		if id == "" {
			continue
		}
		if nu, ok := tools[str(c["tool"])]; ok {
			c["tool"] = nu
		}
		if i, ok := idx[id]; ok {
			if sameExcept(c, theirs[i], "updated") {
				j.rep.Same++
				continue
			}
			nid := unique(j.suffixed(id), func(n string) bool { _, t := idx[n]; return t })
			c["id"] = nid
			if n := str(c["name"]); n != "" {
				c["name"] = n + " (" + filepath.Base(j.root) + ")"
			}
			j.rep.renamed("connector", "connector", id, nid)
			idx[nid] = len(theirs)
			theirs = append(theirs, c)
			continue
		}
		j.rep.Added++
		idx[id] = len(theirs)
		theirs = append(theirs, c)
	}
	return writeJSON(dst, theirs)
}

// skills: skills/<global|project>/<name>/ (or <name>.md)
func (j *joiner) skills() error {
	for _, scope := range []string{"global", "project"} {
		kind := "skill:" + scope
		if err := mergeFiles(filepath.Join(j.data, "skills", scope), filepath.Join(j.lib, "skills", scope), j.suffix, func(o, n string) {
			stem := func(x string) string { return strings.TrimSuffix(x, ".md") }
			j.rep.renamed(kind, scope+" skill", stem(o), stem(n))
		}, &j.rep.Added, &j.rep.Same); err != nil {
			return err
		}
	}
	return mergeTree(filepath.Join(j.data, "skills"), filepath.Join(j.lib, "skills"))
}

// skillVersions: a skill's saved versions follow it (renamed with it)
func (j *joiner) skillVersions() error {
	src, dst := filepath.Join(j.data, "skill-versions"), filepath.Join(j.lib, "skill-versions")
	ents, _ := os.ReadDir(src)
	ren := j.rep.Names["skill:project"]
	for _, d := range ents {
		name := d.Name()
		if nu, ok := ren[name]; ok {
			name = nu
		}
		if err := mergeTree(filepath.Join(src, d.Name()), filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	return nil
}

// scripts: .codegen/scripts/<file>
func (j *joiner) scripts() error {
	return mergeFiles(filepath.Join(j.data, "scripts"), filepath.Join(j.lib, "scripts"), j.suffix, func(o, n string) {
		j.rep.renamed("script", "script", o, n)
	}, &j.rep.Added, &j.rep.Same)
}

func readList(p string, v any) error {
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// sameExcept: equal apart from the keys named
func sameExcept(a, b map[string]any, keys ...string) bool {
	strip := func(m map[string]any) string {
		c := map[string]any{}
		for k, v := range m {
			if !slices.Contains(keys, k) {
				c[k] = v
			}
		}
		x, _ := json.Marshal(c)
		return string(x)
	}
	return strip(a) == strip(b)
}

// toolFiles: a tool's folder or script files under tools/<scope>/
func toolFiles(tools, name string) []string {
	var out []string
	for _, scope := range []string{"project", "global"} {
		ents, _ := os.ReadDir(filepath.Join(tools, scope))
		for _, d := range ents {
			n := d.Name()
			if n == name || strings.TrimSuffix(n, filepath.Ext(n)) == name && !d.IsDir() {
				out = append(out, filepath.Join(tools, scope, n))
			}
		}
	}
	return out
}

// sameTool: the same command and script, and the same files (installed
// packages aside)
func sameTool(a, b extension.Extension, aDir, bDir string) bool {
	if a.Fingerprint() != b.Fingerprint() {
		return false
	}
	fa, fb := toolFiles(aDir, a.Name), toolFiles(bDir, b.Name)
	if len(fa) != len(fb) {
		return false
	}
	for i := range fa {
		ra, _ := filepath.Rel(aDir, fa[i])
		rb, _ := filepath.Rel(bDir, fb[i])
		if ra != rb || treeHash(fa[i]) != treeHash(fb[i]) {
			return false
		}
	}
	return true
}

// flows: <id>.json, and their other files (.backup/, versions)
func (j *joiner) flows() error {
	src, dst := filepath.Join(j.data, "flows"), filepath.Join(j.lib, "flows")
	ents, err := os.ReadDir(src)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, d := range ents {
		f, to := filepath.Join(src, d.Name()), filepath.Join(dst, d.Name())
		if d.IsDir() || filepath.Ext(d.Name()) != ".json" {
			if err := mergeTree(f, to); err != nil {
				return err
			}
			continue
		}
		if _, err := os.Lstat(to); err != nil {
			if err := moveNew(f, to); err != nil {
				return err
			}
			j.rep.Added++
			continue
		}
		if treeHash(f) == treeHash(to) {
			j.rep.Same++
			continue
		}
		var fl map[string]any
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if json.Unmarshal(b, &fl) != nil {
			continue // not a flow: kept with the project's files
		}
		id := strings.TrimSuffix(d.Name(), ".json")
		nid := unique(j.suffixed(id), func(n string) bool { return exists(filepath.Join(dst, n+".json")) })
		fl["id"] = nid
		if err := writeJSON(filepath.Join(dst, nid+".json"), fl); err != nil {
			return err
		}
		j.rep.renamed("flow", "flow", id, nid)
	}
	return nil
}

// knowledge: knowledge.json's bases, their <id>/ and condensed/<id>/
// folders, and the notes they read
func (j *joiner) knowledge() error {
	src, dst := filepath.Join(j.data, "knowledge"), filepath.Join(j.lib, "knowledge")
	if !exists(src) {
		return nil
	}
	var mine, theirs []map[string]any
	if b, err := os.ReadFile(filepath.Join(src, "knowledge.json")); err == nil && len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, &mine); err != nil {
			return fmt.Errorf("reading knowledge.json: %w", err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dst, "knowledge.json")); err == nil && len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, &theirs); err != nil {
			return fmt.Errorf("reading the library's knowledge.json: %w", err)
		}
	}
	// the notes first: a clashing note is renamed, and the bases reading it follow
	notes := map[string]string{}
	var n0, n1 int
	if err := mergeFiles(filepath.Join(src, "notes"), filepath.Join(dst, "notes"), j.suffix, func(oldName, newName string) {
		notes[".codegen/knowledge/notes/"+oldName] = ".codegen/knowledge/notes/" + newName
	}, &n0, &n1); err != nil {
		return err
	}
	idx := map[string]int{}
	for i, k := range theirs {
		idx[str(k["id"])] = i
	}
	handled := map[string]bool{"knowledge.json": true, "notes": true, "condensed": true}
	for _, k := range mine {
		id := str(k["id"])
		if id == "" {
			continue
		}
		handled[id] = true
		if len(notes) > 0 {
			k = renamePaths(k, notes).(map[string]any)
		}
		j.fullPaths(k)
		if i, ok := idx[id]; ok {
			if sameBase(k, theirs[i]) && treeHash(filepath.Join(src, id)) == treeHash(filepath.Join(dst, id)) {
				j.rep.Same++
				continue
			}
			nid := unique(j.suffixed(id), func(n string) bool { _, t := idx[n]; return t || exists(filepath.Join(dst, n)) })
			if err := moveIf(filepath.Join(src, id), filepath.Join(dst, nid)); err != nil {
				return err
			}
			if err := moveIf(filepath.Join(src, "condensed", id), filepath.Join(dst, "condensed", nid)); err != nil {
				return err
			}
			k["id"] = nid
			j.rep.renamed("knowledge", "knowledge base", id, nid)
			idx[nid] = len(theirs)
			theirs = append(theirs, k)
			continue
		}
		if err := moveIf(filepath.Join(src, id), filepath.Join(dst, id)); err != nil {
			return err
		}
		if err := moveIf(filepath.Join(src, "condensed", id), filepath.Join(dst, "condensed", id)); err != nil {
			return err
		}
		j.rep.Added++
		idx[id] = len(theirs)
		theirs = append(theirs, k)
	}
	// anything else in knowledge/ (its own index, caches) when the name is free
	ents, _ := os.ReadDir(src)
	for _, d := range ents {
		if !handled[d.Name()] {
			if err := mergeTree(filepath.Join(src, d.Name()), filepath.Join(dst, d.Name())); err != nil {
				return err
			}
		}
	}
	if theirs == nil {
		theirs = []map[string]any{}
	}
	return writeJSON(filepath.Join(dst, "knowledge.json"), theirs)
}

// fullPaths: a base's folder and file sources in the project become full
// paths to it (Workflow Studio's own, .codegen/…, are the library's everywhere)
func (j *joiner) fullPaths(k map[string]any) {
	srcs, _ := k["sources"].([]any)
	for _, s := range srcs {
		m, _ := s.(map[string]any)
		v := strings.TrimSpace(str(m["value"]))
		if (str(m["kind"]) != "folder" && str(m["kind"]) != "file") || v == "" || filepath.IsAbs(filepath.FromSlash(v)) ||
			strings.HasPrefix(v, "~/") || strings.HasPrefix(path.Clean(v), ".codegen/") {
			continue
		}
		m["value"] = filepath.Join(j.root, filepath.FromSlash(v))
	}
}

// sameBase: the same knowledge base, apart from when it was indexed
func sameBase(a, b map[string]any) bool { return sameExcept(a, b, "indexed", "stats") }

// renamePaths replaces the renamed notes' paths in every string of v
func renamePaths(v any, m map[string]string) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = renamePaths(e, m)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = renamePaths(e, m)
		}
		return x
	case string:
		if n, ok := m[x]; ok {
			return n
		}
		return x
	}
	return v
}

func (j *joiner) suffixed(name string) string { return name + "-" + j.suffix }

// mergeFiles moves src's files into dst: a free name moves, the same file
// is left, a different one comes in renamed (renamed is told); added and
// same count them.
func mergeFiles(src, dst, suffix string, renamed func(oldName, newName string), added, same *int) error {
	ents, err := os.ReadDir(src)
	if err != nil {
		return nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, d := range ents {
		f, to := filepath.Join(src, d.Name()), filepath.Join(dst, d.Name())
		if !exists(to) {
			if err := moveNew(f, to); err != nil {
				return err
			}
			*added++
			continue
		}
		if treeHash(f) == treeHash(to) {
			*same++
			continue
		}
		ext := filepath.Ext(d.Name())
		if d.IsDir() {
			ext = ""
		}
		stem := strings.TrimSuffix(d.Name(), ext)
		nn := unique(stem+"-"+suffix, func(n string) bool { return exists(filepath.Join(dst, n+ext)) }) + ext
		if err := moveNew(f, filepath.Join(dst, nn)); err != nil {
			return err
		}
		renamed(d.Name(), nn)
	}
	return nil
}

// mergeTree moves src into dst, file by file, where the name is free;
// the rest stays (and is kept with the project's files).
func mergeTree(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return nil
	}
	if !exists(dst) {
		return moveNew(src, dst)
	}
	if !fi.IsDir() {
		return nil
	}
	ents, _ := os.ReadDir(src)
	for _, d := range ents {
		if err := mergeTree(filepath.Join(src, d.Name()), filepath.Join(dst, d.Name())); err != nil {
			return err
		}
	}
	return nil
}

func moveIf(src, dst string) error {
	if !exists(src) {
		return nil
	}
	return moveNew(src, dst)
}

// moveNew moves src to dst, which must not exist; across disks it copies.
func moveNew(src, dst string) error {
	if exists(dst) {
		return fmt.Errorf("%s is already in the library", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(t, out)
		case d.IsDir():
			return os.MkdirAll(out, info.Mode().Perm()|0o700)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, info.Mode().Perm())
	})
}

// treeHash: a file's or folder's contents, installed packages aside
func treeHash(p string) string {
	h := sha256.New()
	_ = filepath.WalkDir(p, func(f string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".venv") {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(p, f)
		b, _ := os.ReadFile(f)
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(b))
		h.Write(b)
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil))
}

func unique(base string, taken func(string) bool) string {
	n := base
	for i := 2; taken(n); i++ {
		n = fmt.Sprintf("%s-%d", base, i)
	}
	return n
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(path.Base(filepath.ToSlash(s))), "-"), "-")
}

func str(v any) string { s, _ := v.(string); return s }

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func linked(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && (fi.Mode()&os.ModeSymlink != 0 || isJunction(fi))
}

// isJunction: a Windows directory junction (apphome.Link), which Lstat
// shows as irregular
func isJunction(fi os.FileInfo) bool { return fi.Mode()&os.ModeIrregular != 0 }
