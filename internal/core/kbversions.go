package core

// Earlier versions of a condensed page (Knowledge › View › Condensed copy
// › Earlier versions). A page is kept as it was before each change that
// would lose it: your edits (a section, the whole page, a restore),
// condensing it again, and its removal when the original leaves the
// knowledge base. You preview one and restore it; restoring keeps the
// page as it was first, so a restore can be undone too.
//
// Versions live next to the condensed pages
// (condensed/<kb>/versions/<page>/), the newest kbVersionKeep of each
// page, named by when they were kept and why.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbskill"
	"workflowstudio/internal/textutil"
)

// kbVersionKeep: the versions kept of each page
const kbVersionKeep = 30

// KBPageVersion is one earlier version of a condensed page.
type KBPageVersion struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Why  string    `json:"why"` // edit | condense | remove | restore
	Size int       `json:"size"`
	// Sections: its sections' titles, to tell versions apart
	Sections []string `json:"sections,omitempty"`
}

// KBPageVersionText is an earlier version's text, to preview.
type KBPageVersionText struct {
	KBPageVersion
	Text string `json:"text"` // without its index and markers
}

var versionWhys = []string{"edit", "condense", "remove", "restore"}

// versionDir: where a page's versions are kept, named after the page so
// two documents never share one
func versionDir(root, id, doc string) string {
	sum := sha256.Sum256([]byte(doc))
	slug := flow.Slug(filepath.Base(doc))
	if len(slug) > 40 {
		slug = strings.TrimRight(slug[:40], "-")
	}
	return filepath.Join(condenseDir(root, id), "versions", textutil.FirstNonEmpty(slug, "page")+"-"+hex.EncodeToString(sum[:4]))
}

// keepVersion keeps a page as it is now, before it changes; nothing when
// it has no file yet or is the same as the newest version kept
func keepVersion(root, id string, d CondensedDoc, why string) {
	if d.File == "" {
		return
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.File)))
	if err != nil || strings.TrimSpace(string(b)) == "" {
		return
	}
	dir := versionDir(root, id, d.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	names := versionFiles(dir)
	if len(names) > 0 {
		if last, err := os.ReadFile(filepath.Join(dir, names[len(names)-1])); err == nil && string(last) == string(b) {
			return
		}
	}
	name := time.Now().UTC().Format("20060102T150405.000000000") + "-" + why + ".md"
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		return
	}
	names = append(names, name)
	for len(names) > kbVersionKeep {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

// versionFiles: a page's versions, oldest first
func versionFiles(dir string) []string {
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out
}

func parseVersion(name string, b []byte) (KBPageVersion, bool) {
	base := strings.TrimSuffix(name, ".md")
	stamp, why, ok := strings.Cut(base, "-")
	if !ok || !slices.Contains(versionWhys, why) {
		return KBPageVersion{}, false
	}
	at, err := time.Parse("20060102T150405.000000000", stamp)
	if err != nil {
		return KBPageVersion{}, false
	}
	v := KBPageVersion{ID: base, At: at, Why: why, Size: len(b)}
	_, secs, level := splitPage(kbskill.StripIndex(strings.ReplaceAll(string(b), "\r\n", "\n")))
	for _, sec := range secs {
		k, _ := parseSection("", sec, level)
		v.Sections = append(v.Sections, k.Title)
	}
	return v, true
}

// condensedDoc finds a condensed page of a knowledge base by its name
func condensedDoc(root, id, doc string) (CondenseState, int, error) {
	st := loadCondensed(root, id)
	for i, d := range st.Docs {
		if d.Name == doc {
			return st, i, nil
		}
	}
	return st, -1, fmt.Errorf("%s is not condensed", doc)
}

// KBPageVersions lists a condensed page's earlier versions, newest first.
func (h *Hub) KBPageVersions(id, doc string) ([]KBPageVersion, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	dir := versionDir(root, id, doc)
	names := versionFiles(dir)
	out := []KBPageVersion{}
	for i := len(names) - 1; i >= 0; i-- {
		b, err := os.ReadFile(filepath.Join(dir, names[i]))
		if err != nil {
			continue
		}
		if v, ok := parseVersion(names[i], b); ok {
			out = append(out, v)
		}
	}
	return out, nil
}

func readVersion(root, id, doc, vid string) (KBPageVersion, string, error) {
	if vid == "" || strings.ContainsAny(vid, `/\`) || strings.Contains(vid, "..") {
		return KBPageVersion{}, "", errors.New("choose a version")
	}
	name := vid + ".md"
	b, err := os.ReadFile(filepath.Join(versionDir(root, id, doc), name))
	if err != nil {
		return KBPageVersion{}, "", errors.New("that version is no longer kept")
	}
	v, ok := parseVersion(name, b)
	if !ok {
		return KBPageVersion{}, "", errors.New("that version is no longer kept")
	}
	return v, string(b), nil
}

// KBPageVersionText gives an earlier version to preview.
func (h *Hub) KBPageVersionText(id, doc, vid string) (KBPageVersionText, error) {
	root, err := h.need()
	if err != nil {
		return KBPageVersionText{}, err
	}
	v, md, err := readVersion(root, id, doc, vid)
	if err != nil {
		return KBPageVersionText{}, err
	}
	return KBPageVersionText{KBPageVersion: v, Text: strings.TrimSpace(kbskill.StripMarkers(kbskill.StripIndex(md)))}, nil
}

// RestoreKBPage puts an earlier version of a condensed page back (the page
// as it was is kept first) and returns the document's sections.
func (h *Hub) RestoreKBPage(id, doc, vid string) ([]KBSection, error) {
	kbSectionMu.Lock()
	defer kbSectionMu.Unlock()
	root, st, i, err := h.condensedFor(id, doc)
	if err != nil {
		// a page that is gone (its condensing failed, or it was removed)
		// comes back from its version too
		if root, err = h.need(); err != nil {
			return nil, err
		}
		if st, i, err = condensedDoc(root, id, doc); err != nil {
			return nil, err
		}
	}
	_, md, err := readVersion(root, id, doc, vid)
	if err != nil {
		return nil, err
	}
	d := &st.Docs[i]
	if d.File == "" {
		return nil, errors.New("the page has no file to restore into: condense it again first")
	}
	keepVersion(root, id, *d, "restore")
	d.Error = ""
	if err := h.writeCondensed(root, &st, i, kbskill.StripIndex(md)); err != nil {
		return nil, err
	}
	return h.KBSections(id, textutil.FirstNonEmpty(d.Doc, d.Name))
}
