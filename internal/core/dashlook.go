package core

// A dashboard's look (internal/dashboard/style.go): a presentation style
// worn by the dashboard, its own CSS (cleaned, scoped to it), and the files
// that CSS and picture tiles use, copied into the dashboard's folder so it
// needs nothing from elsewhere.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"
)

// DashboardLook is how a dashboard looks, for the page: one stylesheet.
type DashboardLook struct {
	Style string `json:"style,omitempty"`
	CSS   string `json:"css,omitempty"`
	// Problem: why the style could not be used (a style that is gone)
	Problem string `json:"problem,omitempty"`
}

// dashboardLook makes the stylesheet a dashboard wears.
func dashboardLook(root string, d *dashboard.Dashboard) DashboardLook {
	l := DashboardLook{Style: d.Style}
	var light, dark, faces string
	if d.Style != "" {
		var err error
		light, dark, faces, err = builtin.DashboardLook(presentationStylesDir(), d.Style)
		if err != nil {
			l.Problem = err.Error()
		}
	}
	l.CSS = dashboard.LookCSS(root, d, light, dark, faces)
	return l
}

// DashboardCSS is a dashboard's own CSS as saved, the files it can use, and
// the class names it can style.
type DashboardCSS struct {
	CSS     string      `json:"css"`
	Removed []string    `json:"removed,omitempty"` // what saving took out, in words
	Files   []string    `json:"files"`
	Classes [][2]string `json:"classes"`
}

// LoadDashboardCSS reads a dashboard's own CSS.
func (h *Hub) LoadDashboardCSS(id string) (DashboardCSS, error) {
	root, err := h.need()
	if err != nil {
		return DashboardCSS{}, err
	}
	if _, err := dashboard.Load(root, id); err != nil {
		return DashboardCSS{}, err
	}
	return DashboardCSS{CSS: dashboard.CustomCSS(root, id), Files: dashboard.Assets(root, id, ""), Classes: dashboard.ClassNames}, nil
}

// SaveDashboardCSS cleans and keeps a dashboard's own CSS ("" removes it).
func (h *Hub) SaveDashboardCSS(id, css string) (DashboardCSS, error) {
	root, err := h.need()
	if err != nil {
		return DashboardCSS{}, err
	}
	if _, err := dashboard.Load(root, id); err != nil {
		return DashboardCSS{}, err
	}
	clean, removed, err := dashboard.SaveCustomCSS(root, id, css)
	if err != nil {
		return DashboardCSS{}, err
	}
	h.publishDashboard(id)
	return DashboardCSS{CSS: clean, Removed: removed, Files: dashboard.Assets(root, id, ""), Classes: dashboard.ClassNames}, nil
}

// ImportedFile is a file taken into a dashboard.
type ImportedFile struct {
	Name    string   `json:"name"` // its name in the dashboard's folder
	Kind    string   `json:"kind"` // css | font | picture
	Removed []string `json:"removed,omitempty"`
	// Ids: an SVG's shape ids, for binding layers to them (picture)
	Ids []string `json:"ids,omitempty"`
}

var cssRefRE = regexp.MustCompile(`(?i)url\(\s*['"]?([^'")]+)['"]?\s*\)`)

// ImportDashboardFile copies a file the person chose (a path on this
// computer) into the dashboard: a .css file is added to its own CSS (with
// the fonts and pictures it names next to it), a font or a picture becomes
// one of its files. SVGs are cleaned as they come in.
func (h *Hub) ImportDashboardFile(id, path string) (ImportedFile, error) {
	root, err := h.need()
	if err != nil {
		return ImportedFile{}, err
	}
	if _, err := dashboard.Load(root, id); err != nil {
		return ImportedFile{}, err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return ImportedFile{}, err
	}
	if info.IsDir() || info.Size() > dashboard.MaxAsset {
		return ImportedFile{}, fmt.Errorf("%s is a folder or larger than %d MB", filepath.Base(path), dashboard.MaxAsset>>20)
	}
	kind := dashboard.AssetKind(path)
	if kind == "" {
		return ImportedFile{}, fmt.Errorf("%s is not a CSS file, a font (woff2, woff, ttf, otf) or a picture (svg, png, jpg, gif, webp)", filepath.Base(path))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ImportedFile{}, err
	}
	out := ImportedFile{Kind: kind, Name: dashboard.AssetName(path)}
	switch kind {
	case "css":
		// the files it names, next to it: fonts and pictures come too
		for _, m := range cssRefRE.FindAllStringSubmatch(string(b), -1) {
			ref := strings.TrimSpace(m[1])
			if strings.Contains(ref, ":") || strings.HasPrefix(ref, "//") {
				continue // a data: URL stays; one on the internet is removed by the cleaning
			}
			src := filepath.Join(filepath.Dir(path), filepath.FromSlash(ref))
			k := dashboard.AssetKind(src)
			if k != "font" && k != "picture" {
				continue
			}
			if fb, err := os.ReadFile(src); err == nil {
				if k == "picture" && strings.HasSuffix(strings.ToLower(src), ".svg") {
					fb = []byte(dashboard.CleanSVG(string(fb)))
				}
				_ = dashboard.WriteAsset(root, id, dashboard.AssetName(src), fb)
			}
			// the CSS names it by its new, flat name
			b = []byte(strings.ReplaceAll(string(b), m[1], dashboard.AssetName(src)))
		}
		css := dashboard.CustomCSS(root, id)
		if css != "" {
			css += "\n\n"
		}
		saved, err := h.SaveDashboardCSS(id, css+string(b))
		if err != nil {
			return ImportedFile{}, err
		}
		out.Name, out.Removed = dashboard.CustomCSSFile, saved.Removed
		return out, nil
	case "picture":
		if strings.HasSuffix(out.Name, ".svg") {
			clean := dashboard.CleanSVG(string(b))
			if clean != string(b) {
				out.Removed = []string{"scripts, event handlers and links to other files"}
			}
			b = []byte(clean)
			out.Ids = dashboard.SVGIDs(clean)
		}
	}
	if err := dashboard.WriteAsset(root, id, out.Name, b); err != nil {
		return ImportedFile{}, err
	}
	return out, nil
}

// publishDashboard tells open dashboards that one changed.
func (h *Hub) publishDashboard(id string) {
	h.Bus.Publish(bus.Event{Type: "dashboard.data", Summary: "Dashboard changed", Data: map[string]any{"dashboard": id}})
}
