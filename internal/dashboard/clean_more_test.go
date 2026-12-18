package dashboard

import (
	"strings"
	"testing"
)

func TestCleanSVGSlashAttributesAndStyle(t *testing.T) {
	got := CleanSVG(`<svg><style>.modal button{display:none}</style><rect/onclick="x()" id="a"/><a href=https://evil.example>y</a><g style="position:fixed;top:0"/></svg>`)
	for _, bad := range []string{"<style", "onclick", "evil.example", "position:fixed"} {
		if strings.Contains(got, bad) {
			t.Errorf("kept %q: %s", bad, got)
		}
	}
	if !strings.Contains(got, `id="a"`) {
		t.Errorf("lost the shape: %s", got)
	}
}

func TestCleanHTMLSlashAttributes(t *testing.T) {
	got := CleanHTML(`<div/onmouseover="x()" style="position: fixed; inset:0">hi</div>`)
	if strings.Contains(got, "onmouseover") || strings.Contains(got, "fixed") {
		t.Fatalf("kept: %s", got)
	}
}
