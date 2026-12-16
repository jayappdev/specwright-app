package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/dashboard"
)

func TestDashboardLookAndImports(t *testing.T) {
	h, _ := newHub(t)
	d, _ := h.NewDashboard("Branded")
	d.Style = "studio"
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "Brand Font.woff2"), []byte("woff"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "theme.css"), []byte(`@font-face{font-family:B;src:url("Brand Font.woff2")} .db-tile{border-radius:0} @import "x.css";`), 0o644)
	_ = os.WriteFile(filepath.Join(src, "plan.svg"), []byte(`<svg><script>x</script><rect id="room-1"/></svg>`), 0o644)

	imp, err := h.ImportDashboardFile(d.ID, filepath.Join(src, "theme.css"))
	if err != nil || imp.Kind != "css" || len(imp.Removed) == 0 {
		t.Fatalf("css: %+v %v", imp, err)
	}
	pic, err := h.ImportDashboardFile(d.ID, filepath.Join(src, "plan.svg"))
	if err != nil || pic.Name != "plan.svg" || strings.Join(pic.Ids, ",") != "room-1" || len(pic.Removed) == 0 {
		t.Fatalf("svg: %+v %v", pic, err)
	}
	if _, err := h.ImportDashboardFile(d.ID, filepath.Join(src, "nothing.exe")); err == nil {
		t.Fatal("a file that is not CSS, a font or a picture is refused")
	}
	css, _ := h.LoadDashboardCSS(d.ID)
	if !strings.Contains(css.CSS, `url("brand-font.woff2")`) || strings.Join(css.Files, ",") != "brand-font.woff2,plan.svg" {
		t.Fatalf("css as saved: %+v", css)
	}
	v, err := h.DashboardView(d.ID, "", dashboard.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Look.Problem != "" || !strings.Contains(v.Look.CSS, `.db-styled[data-dash="branded"] .db-tile{border-radius:0}`) || !strings.Contains(v.Look.CSS, "--db-bg:") {
		t.Fatalf("look: %+v", v.Look)
	}
	html, _ := h.SnapshotHTML(d.ID, SnapshotOptions{})
	if !strings.Contains(html, `data-dash="branded"`) || !strings.Contains(html, "--db-bg:") || strings.Contains(html, "<script") {
		t.Fatalf("snapshot look:\n%s", html)
	}
	d.Style = "no-such-style"
	_, _ = h.SaveDashboard(*d)
	if v, _ := h.DashboardView(d.ID, "", dashboard.Scope{}); !strings.Contains(v.Look.Problem, "unknown style") {
		t.Fatalf("a missing style says so: %+v", v.Look)
	}
}
