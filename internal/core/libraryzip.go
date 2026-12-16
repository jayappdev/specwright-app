package core

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/fsutil"
)

// A library zip carries knowledge bases, connectors and skills to another
// project (or a colleague), and brings them in there:
//
//	manifest.json                  what it holds (knowledge bases, connectors, skills)
//	tools.json                     the project tools its connectors and knowledge bases use
//	knowledge/<id>/files/<path>    a knowledge base's files, at their project paths
//	knowledge/<id>/condensed/…     its condensed copies and their review
//	skills/<name>/…                a skill's folder (SKILL.md and its files)
//
// Never in it: credentials (a connector's and a tool's stay on this
// computer), indexes (rebuilt when it is imported), history.

const libraryFormat = "flowwright-library"

// LibrarySelection is what to export.
type LibrarySelection struct {
	KBs        []string `json:"kbs"`        // knowledge base ids
	Connectors []string `json:"connectors"` // connector ids
	Skills     []string `json:"skills"`     // skill names
}

type libraryManifest struct {
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	Exported   time.Time       `json:"exported"`
	KBs        []KnowledgeBase `json:"knowledgeBases,omitempty"`
	Connectors []Connector     `json:"connectors,omitempty"`
	Skills     []libSkill      `json:"skills,omitempty"`
}

type libSkill struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// LibraryZipName is the suggested file name for a library zip.
func (h *Hub) LibraryZipName(sel LibrarySelection) string {
	n := len(sel.KBs) + len(sel.Connectors) + len(sel.Skills)
	name := "library"
	switch {
	case n == 1 && len(sel.KBs) == 1:
		name = sel.KBs[0]
	case n == 1 && len(sel.Connectors) == 1:
		name = sel.Connectors[0]
	case n == 1:
		name = sel.Skills[0]
	}
	return name + "-" + time.Now().Format("20060102-1504") + ".zip"
}

// WriteLibraryZip writes the chosen knowledge bases, connectors and skills
// as a zip to w. Notes say what the zip leaves out (a tool managed by an
// admin, a file too large).
func (h *Hub) WriteLibraryZip(w io.Writer, sel LibrarySelection) (ZipResult, []string, error) {
	root, err := h.need()
	if err != nil {
		return ZipResult{}, nil, err
	}
	if len(sel.KBs)+len(sel.Connectors)+len(sel.Skills) == 0 {
		return ZipResult{}, nil, errors.New("choose at least one knowledge base, connector or skill")
	}
	man := libraryManifest{Format: libraryFormat, Version: 1, Exported: time.Now().UTC()}
	var notes []string
	var res ZipResult
	z := zip.NewWriter(w)
	put := func(name string, b []byte) error {
		f, err := z.Create(name)
		if err == nil {
			_, err = f.Write(b)
		}
		res.Files++
		res.Bytes += int64(len(b))
		return err
	}
	// putTree adds a file, or a folder's files, under prefix
	putTree := func(abs, prefix string, skipDir func(rel string) bool) error {
		return filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(abs, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if p != abs && (zipSkipDirs[d.Name()] || (skipDir != nil && skipDir(rel))) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			name := prefix
			if rel != "." {
				name = prefix + "/" + rel
			}
			info, err := d.Info()
			if err != nil || info.Size() > zipMaxFile || res.Bytes+info.Size() > zipMaxTotal {
				res.Skipped = append(res.Skipped, name)
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				res.Skipped = append(res.Skipped, name)
				return nil
			}
			return put(name, b)
		})
	}
	tools := map[string]bool{} // project tools the zip needs
	kbs := h.loadKBs(root)
	for _, id := range sel.KBs {
		i := slicesIndex(kbs, id)
		if i < 0 {
			return res, nil, fmt.Errorf("no knowledge base %q", id)
		}
		kb := kbs[i]
		for _, s := range kb.Sources {
			switch s.Kind {
			case "file", "folder":
				abs, outside, err := kbSourcePath(root, s.Value)
				if err != nil || outside {
					notes = append(notes, fmt.Sprintf("%s: %s is not in the project, so it is not in the zip", kb.Name, s.Value))
					continue
				}
				rel, _ := filepath.Rel(root, abs)
				if err := putTree(abs, "knowledge/"+kb.ID+"/files/"+filepath.ToSlash(rel), nil); err != nil {
					return res, nil, err
				}
			case "tool":
				tools[s.Value] = true
			}
		}
		if dir := condenseDir(root, kb.ID); fileExists(filepath.Join(dir, "condensed.json")) {
			if err := putTree(dir, "knowledge/"+kb.ID+"/condensed", func(rel string) bool { return rel == "index" }); err != nil {
				return res, nil, err
			}
		}
		kb.Indexed, kb.IndexVersion = time.Time{}, 0
		man.KBs = append(man.KBs, kb)
	}
	cons := h.loadConnectors(root)
	for _, id := range sel.Connectors {
		i := connectorIndex(cons, id)
		if i < 0 {
			return res, nil, fmt.Errorf("no connector %q", id)
		}
		man.Connectors = append(man.Connectors, cons[i])
		tools[cons[i].Tool] = true
	}
	if len(tools) > 0 {
		names := make([]string, 0, len(tools))
		for n := range tools {
			names = append(names, n)
		}
		sort.Strings(names)
		var bundled []extension.BundledTool
		for _, n := range names {
			t, err := h.bundleTool(n)
			if err != nil {
				notes = append(notes, fmt.Sprintf("tool %s is not in the zip (%v): the project that imports it needs it", n, err))
				continue
			}
			bundled = append(bundled, t)
		}
		if len(bundled) > 0 {
			file, err := extension.MarshalBundle(bundled)
			if err != nil {
				return res, nil, err
			}
			if err := put("tools.json", []byte(file)); err != nil {
				return res, nil, err
			}
		}
	}
	if len(sel.Skills) > 0 {
		libs, err := h.Libraries()
		if err != nil {
			return res, nil, err
		}
		for _, name := range sel.Skills {
			var l *libSkill
			for _, x := range libs {
				if x.Kind != "skill" || x.Name != name {
					continue
				}
				l = &libSkill{Name: x.Name, Note: x.Note}
				if x.Dir != "" {
					err = putTree(filepath.Join(root, filepath.FromSlash(x.Dir)), "skills/"+x.Name, nil)
				} else {
					var b []byte
					if b, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(x.Path))); err == nil {
						err = put("skills/"+x.Name+"/SKILL.md", b)
					}
				}
				break
			}
			if l == nil {
				return res, nil, fmt.Errorf("no skill %q", name)
			}
			if err != nil {
				return res, nil, fmt.Errorf("skill %s: %v", name, err)
			}
			man.Skills = append(man.Skills, *l)
		}
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	if err := put("manifest.json", append(mb, '\n')); err != nil {
		return res, nil, err
	}
	if len(res.Skipped) > 0 {
		notes = append(notes, fmt.Sprintf("%d files were too large and are not in the zip", len(res.Skipped)))
	}
	return res, notes, z.Close()
}

// LibraryExport is a written library zip.
type LibraryExport struct {
	ZipResult
	Notes []string `json:"notes,omitempty"`
}

// ExportLibraryZip writes the library zip to dest.
func (h *Hub) ExportLibraryZip(dest string, sel LibrarySelection) (LibraryExport, error) {
	if dest == "" {
		return LibraryExport{}, errors.New("no file chosen")
	}
	if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
		dest += ".zip"
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".flowwright-zip-*")
	if err != nil {
		return LibraryExport{}, err
	}
	res, notes, err := h.WriteLibraryZip(tmp, sel)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = fsutil.Replace(tmp.Name(), dest)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return LibraryExport{}, err
	}
	res.Path = dest
	return LibraryExport{ZipResult: res, Notes: notes}, nil
}

// --- import ------------------------------------------------------------------

// LibraryItem is one thing in a library zip, as the import shows it.
type LibraryItem struct {
	Kind   string `json:"kind"` // kb | connector | skill | tool
	ID     string `json:"id"`
	Name   string `json:"name"`
	Desc   string `json:"desc,omitempty"`
	Exists bool   `json:"exists"` // the project has one by that id or name
}

// LibraryPreview is what a library zip holds, before importing it.
type LibraryPreview struct {
	Path     string        `json:"path"`
	Exported time.Time     `json:"exported"`
	Items    []LibraryItem `json:"items"`
}

// LibraryImport is what an import did.
type LibraryImport struct {
	Imported []string `json:"imported"`
	Skipped  []string `json:"skipped"`
	Notes    []string `json:"notes,omitempty"`
}

type libraryZip struct {
	man   libraryManifest
	files map[string]*zip.File
	r     *zip.ReadCloser
}

func openLibraryZip(p string) (*libraryZip, error) {
	r, err := zip.OpenReader(p)
	if err != nil {
		return nil, fmt.Errorf("not a zip: %v", err)
	}
	lz := &libraryZip{r: r, files: map[string]*zip.File{}}
	for _, f := range r.File {
		name := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") || name == ".." {
			r.Close()
			return nil, fmt.Errorf("the zip has a file outside its folder: %s", f.Name)
		}
		lz.files[name] = f
	}
	b, err := lz.read("manifest.json")
	if err == nil {
		err = json.Unmarshal(b, &lz.man)
	}
	if err != nil || lz.man.Format != libraryFormat {
		r.Close()
		return nil, errors.New("this is not a Flow Studio library zip (it has no manifest.json from Export)")
	}
	return lz, nil
}

func (lz *libraryZip) read(name string) ([]byte, error) {
	f := lz.files[name]
	if f == nil {
		return nil, fs.ErrNotExist
	}
	if f.UncompressedSize64 > zipMaxFile {
		return nil, fmt.Errorf("%s is too large", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, zipMaxFile+1))
}

// under: the zip's files below prefix/, by their path under it
func (lz *libraryZip) under(prefix string) []string {
	var out []string
	for n := range lz.files {
		if rest, ok := strings.CutPrefix(n, prefix+"/"); ok && !strings.HasSuffix(n, "/") {
			out = append(out, rest)
		}
	}
	sort.Strings(out)
	return out
}

func (lz *libraryZip) tools() (extension.ToolBundle, bool) {
	b, err := lz.read("tools.json")
	if err != nil {
		return extension.ToolBundle{}, false
	}
	tb, err := extension.ParseToolFile(string(b))
	return tb, err == nil
}

// PreviewLibraryZip lists what a library zip holds, and what the project
// has already.
func (h *Hub) PreviewLibraryZip(p string) (LibraryPreview, error) {
	root, err := h.need()
	if err != nil {
		return LibraryPreview{}, err
	}
	lz, err := openLibraryZip(p)
	if err != nil {
		return LibraryPreview{}, err
	}
	defer lz.r.Close()
	out := LibraryPreview{Path: p, Exported: lz.man.Exported, Items: []LibraryItem{}}
	kbs := h.loadKBs(root)
	for _, k := range lz.man.KBs {
		out.Items = append(out.Items, LibraryItem{Kind: "kb", ID: k.ID, Name: k.Name, Desc: k.Desc, Exists: slicesIndex(kbs, k.ID) >= 0})
	}
	cons := h.loadConnectors(root)
	for _, c := range lz.man.Connectors {
		out.Items = append(out.Items, LibraryItem{Kind: "connector", ID: c.ID, Name: c.Name, Desc: c.Desc, Exists: connectorIndex(cons, c.ID) >= 0})
	}
	have := h.projectSkillNames(root)
	for _, s := range lz.man.Skills {
		out.Items = append(out.Items, LibraryItem{Kind: "skill", ID: s.Name, Name: s.Name, Desc: s.Note, Exists: have[s.Name]})
	}
	if tb, ok := lz.tools(); ok {
		for _, t := range tb.Tools {
			_, err := h.extStore().Get(t.Name)
			out.Items = append(out.Items, LibraryItem{Kind: "tool", ID: t.Name, Name: t.Name, Exists: err == nil})
		}
	}
	return out, nil
}

// ImportLibraryZip brings a library zip's knowledge bases, connectors,
// skills and tools into the project. What the project has already is left
// as it is, unless replace: then it is replaced (a skill keeps a version of
// what it was). Tools come in needing approval, as any imported tool.
// Knowledge bases are indexed once they are in.
func (h *Hub) ImportLibraryZip(p string, replace bool) (LibraryImport, error) {
	root, err := h.need()
	if err != nil {
		return LibraryImport{}, err
	}
	lz, err := openLibraryZip(p)
	if err != nil {
		return LibraryImport{}, err
	}
	defer lz.r.Close()
	res := LibraryImport{Imported: []string{}, Skipped: []string{}}
	// tools first: connectors and knowledge bases name them
	if tb, ok := lz.tools(); ok {
		actions := map[string]string{}
		for _, t := range tb.Tools {
			if _, err := h.extStore().Get(t.Name); err == nil {
				actions[t.Name] = map[bool]string{true: "replace", false: "skip"}[replace]
			}
		}
		b, _ := lz.read("tools.json")
		tr, err := h.ImportTools(string(b), actions)
		if err != nil {
			return res, fmt.Errorf("tools: %v", err)
		}
		for _, n := range tr.Imported {
			res.Imported = append(res.Imported, "tool "+n)
		}
		for _, n := range tr.Skipped {
			res.Skipped = append(res.Skipped, "tool "+n+" (the project has it)")
		}
		if len(tr.Imported) > 0 {
			res.Notes = append(res.Notes, "Imported tools need approval on the Tools screen before connectors and knowledge bases can use them.")
		}
		res.Notes = append(res.Notes, tr.Notes...)
	}
	h.importLibrarySkills(root, lz, replace, &res)
	if err := h.importLibraryConnectors(root, lz, replace, &res); err != nil {
		return res, err
	}
	if err := h.importLibraryKBs(root, lz, replace, &res); err != nil {
		return res, err
	}
	return res, nil
}

func (h *Hub) importLibrarySkills(root string, lz *libraryZip, replace bool, res *LibraryImport) {
	have := h.projectSkillNames(root)
	dir := filepath.Join(root, filepath.FromSlash(h.projectSkillsDir()))
	for _, s := range lz.man.Skills {
		if !extension.LibraryNameRE.MatchString(s.Name) {
			res.Skipped = append(res.Skipped, "skill "+s.Name+" (not a skill name)")
			continue
		}
		files := lz.under("skills/" + s.Name)
		if !slices.Contains(files, "SKILL.md") {
			res.Skipped = append(res.Skipped, "skill "+s.Name+" (no SKILL.md)")
			continue
		}
		if have[s.Name] {
			if !replace {
				res.Skipped = append(res.Skipped, "skill "+s.Name+" (the project has it)")
				continue
			}
			h.recordSkillVersion(root, s.Name, "", "before import")
			for _, old := range []string{filepath.Join(dir, s.Name), filepath.Join(dir, s.Name+".md")} {
				if _, err := os.Stat(old); err == nil {
					_ = h.toTrash(old)
				}
			}
		}
		ok := true
		for _, f := range files {
			if _, err := cleanSkillPath(f); err != nil && f != "SKILL.md" {
				continue
			}
			b, err := lz.read("skills/" + s.Name + "/" + f)
			if err != nil {
				ok = false
				break
			}
			out := filepath.Join(dir, s.Name, filepath.FromSlash(f))
			mode := os.FileMode(0o644)
			if isScriptFile(f, string(b)) {
				mode = 0o755
			}
			if os.MkdirAll(filepath.Dir(out), 0o755) != nil || os.WriteFile(out, b, mode) != nil {
				ok = false
				break
			}
		}
		if !ok {
			res.Skipped = append(res.Skipped, "skill "+s.Name+" (could not write it)")
			continue
		}
		h.recordSkillVersion(root, s.Name, "", "library zip")
		res.Imported = append(res.Imported, "skill "+s.Name)
	}
}

func (h *Hub) importLibraryConnectors(root string, lz *libraryZip, replace bool, res *LibraryImport) error {
	if len(lz.man.Connectors) == 0 {
		return nil
	}
	list := h.loadConnectors(root)
	for _, c := range lz.man.Connectors {
		if i := connectorIndex(list, c.ID); i >= 0 {
			if !replace {
				res.Skipped = append(res.Skipped, "connector "+c.Name+" (the project has it)")
				continue
			}
			list[i] = c
		} else {
			list = append(list, c)
		}
		res.Imported = append(res.Imported, "connector "+c.Name)
		res.Notes = append(res.Notes, fmt.Sprintf("Connector %s: its credentials are not in the zip; set them on its card if %s needs any.", c.Name, c.Tool))
	}
	return h.saveConnectors(root, list)
}

func (h *Hub) importLibraryKBs(root string, lz *libraryZip, replace bool, res *LibraryImport) error {
	for _, kb := range lz.man.KBs {
		if kb.ID == "" || kb.ID != filepath.Base(kb.ID) || strings.HasPrefix(kb.ID, ".") {
			res.Skipped = append(res.Skipped, "knowledge base "+kb.Name+" (no id)")
			continue
		}
		list := h.loadKBs(root)
		i := slicesIndex(list, kb.ID)
		if i >= 0 && !replace {
			res.Skipped = append(res.Skipped, "knowledge base "+kb.Name+" (the project has it)")
			continue
		}
		// its files, at their project paths; one that is there already and
		// differs is kept, and the zip's goes into the knowledge base's
		// copies instead (its condensed copies are then left out: Condense
		// again)
		prefix := "knowledge/" + kb.ID + "/files"
		files := map[string][]byte{}
		moved := false // a file differs from the project's own
		for _, rel := range lz.under(prefix) {
			if !filepath.IsLocal(filepath.FromSlash(rel)) {
				continue
			}
			b, err := lz.read(prefix + "/" + rel)
			if err != nil {
				return err
			}
			files[rel] = b
			if old, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil && !bytes.Equal(old, b) {
				moved = true
			}
		}
		write := func(dst string, b []byte) error {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return os.WriteFile(dst, b, 0o644)
		}
		if !moved { // at their project paths, so its documents keep their names
			for rel, b := range files {
				if err := write(filepath.Join(root, filepath.FromSlash(rel)), b); err != nil {
					return err
				}
			}
		} else { // apart, in its copies: each file or folder source one copy
			copies := kbCopyDir(root, kb.ID)
			for j, src := range kb.Sources {
				if src.Kind != "file" && src.Kind != "folder" {
					continue
				}
				v := strings.Trim(path.Clean(src.Value), "/")
				dst := freeName(copies, path.Base(v))
				for rel, b := range files {
					if rel == v {
						if err := write(dst, b); err != nil {
							return err
						}
					} else if rest, ok := strings.CutPrefix(rel, v+"/"); ok {
						if err := write(filepath.Join(dst, filepath.FromSlash(rest)), b); err != nil {
							return err
						}
					}
				}
				r, _ := filepath.Rel(root, dst)
				kb.Sources[j].Value, kb.Sources[j].Args = filepath.ToSlash(r), map[string]string{"from": src.Value}
			}
			res.Notes = append(res.Notes, fmt.Sprintf("Knowledge base %s: some of its files differ from the project's, so the project's are kept and the zip's are in the knowledge base's own copies; condense it again.", kb.Name))
		}
		cprefix := "knowledge/" + kb.ID + "/condensed"
		cdir := condenseDir(root, kb.ID)
		if replace {
			_ = os.RemoveAll(cdir)
		}
		if !moved {
			for _, rel := range lz.under(cprefix) {
				if !filepath.IsLocal(filepath.FromSlash(rel)) {
					continue
				}
				b, err := lz.read(cprefix + "/" + rel)
				if err != nil {
					return err
				}
				dst := filepath.Join(cdir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(dst, b, 0o644); err != nil {
					return err
				}
			}
		}
		kb.Indexed, kb.IndexVersion, kb.Stats = time.Time{}, 0, KBStats{}
		if moved {
			kb.Use = KBUseOriginal
		}
		list = h.loadKBs(root)
		if i = slicesIndex(list, kb.ID); i >= 0 {
			list[i] = kb
		} else {
			list = append(list, kb)
		}
		if err := h.saveKBs(root, list); err != nil {
			return err
		}
		res.Imported = append(res.Imported, "knowledge base "+kb.Name)
		if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
			res.Notes = append(res.Notes, fmt.Sprintf("Knowledge base %s is in but not indexed (%v): index it on the Knowledge screen.", kb.Name, err))
			continue
		}
		if st := loadCondensed(root, kb.ID); len(st.Docs) > 0 {
			if err := h.indexCondensed(root, kb.ID, st.Docs, st.Summary); err != nil {
				res.Notes = append(res.Notes, fmt.Sprintf("Knowledge base %s: its condensed copies could not be indexed (%v); condense it again.", kb.Name, err))
			}
		}
	}
	return nil
}
