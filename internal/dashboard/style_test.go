package dashboard

import (
	"strings"
	"testing"
)

func TestCleanCSS(t *testing.T) {
	in := `@import url("https://evil.example/x.css");
/* a comment */
.db-tile { background: url(https://evil.example/bg.png); border: 1px solid red }
.db-stat-value { font-family: Brand; background: url("logo.png") }
.x { width: expression(alert(1)); position: fixed; top: 0 }
.y { background: url(data:image/png;base64,AAAA) }
.z { background: u\72 l(https://evil.example) }`
	out, removed := CleanCSS(in, func(n string) bool { return n == "logo.png" })
	for _, bad := range []string{"@import", "evil.example", "expression(", "position: fixed", `\72`} {
		if strings.Contains(out, bad) {
			t.Errorf("%q kept:\n%s", bad, out)
		}
	}
	for _, good := range []string{`url("logo.png")`, "data:image/png", "border: 1px solid red", "position: absolute"} {
		if !strings.Contains(out, good) {
			t.Errorf("%q lost:\n%s", good, out)
		}
	}
	if len(removed) < 4 {
		t.Errorf("removed: %q", removed)
	}
}

func TestScopeCSS(t *testing.T) {
	got := ScopeCSS(`body{color:red} .a, h3 .b{x:1} @media (max-width:600px){.c{y:2}} @font-face{font-family:F;src:url(f.woff2)} @page{margin:0} :root{--fg:#000}`, ".s")
	for _, want := range []string{".s{color:red}", ".s .a,.s h3 .b{x:1}", "@media (max-width:600px){.s .c{y:2}}", "@font-face{font-family:F;src:url(f.woff2)}", ".s{--fg:#000}"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "@page") {
		t.Errorf("@page kept: %s", got)
	}
}

func TestCleanSVG(t *testing.T) {
	in := `<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY x "y">]><svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)">
<script>alert(2)</script><rect id="room-1" onclick="x()" width="5"/><a href="https://evil.example"><text id="t">hi</text></a>
<use href="#room-1"/><image href="http://evil.example/a.png"/><foreignObject><div>x</div></foreignObject>
<set attributeName="href" to="javascript:alert(1)"/><style>@import url(http://evil.example/a.css); .a{fill:url(https://evil.example/p)}</style></svg>`
	out := CleanSVG(in)
	for _, bad := range []string{"onload", "onclick", "<script", "evil.example", "foreignObject", "<!DOCTYPE", "javascript:", "@import"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q kept:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, `href="#room-1"`) || !strings.HasPrefix(out, "<svg") {
		t.Errorf("cleaned too much:\n%s", out)
	}
	if ids := SVGIDs(out); strings.Join(ids, ",") != "room-1,t" {
		t.Errorf("ids: %v", ids)
	}
}

func TestLookCSSAndCustomCSS(t *testing.T) {
	root := t.TempDir()
	d, err := New(root, "Ops")
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteAsset(root, d.ID, "brand.woff2", []byte("font")); err != nil {
		t.Fatal(err)
	}
	clean, removed, err := SaveCustomCSS(root, d.ID, `@font-face{font-family:Brand;src:url(brand.woff2)} .db-stat-value{font-family:Brand} .x{background:url(https://a.example/b.png)}`)
	if err != nil || len(removed) != 1 || !strings.Contains(clean, `url("brand.woff2")`) {
		t.Fatalf("save: %q %v %v", clean, removed, err)
	}
	d.Style = "studio"
	css := LookCSS(root, d, "--fg:#111;", "--fg:#eee;", "")
	for _, want := range []string{StyleScope(d.ID) + "{--fg:#111;}", `html[data-mode="dark"] ` + StyleScope(d.ID), StyleScope(d.ID) + " .db-stat-value{font-family:Brand}", "data:font/woff2;base64,"} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %q in\n%s", want, css)
		}
	}
	if _, _, err := SaveCustomCSS(root, d.ID, ""); err != nil || CustomCSS(root, d.ID) != "" {
		t.Fatalf("remove: %v", err)
	}
}
