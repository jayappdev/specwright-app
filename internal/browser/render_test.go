package browser

import (
	"bytes"
	"context"
	"testing"
)

// A snapshot renders to a PDF and a PNG when a Chrome is on this computer.
func TestRender(t *testing.T) {
	b := New(t.TempDir())
	if b.chrome() == "" {
		t.Skip("no Chrome here")
	}
	html := `<!doctype html><html><body><h1>Ops</h1><img src="https://example.com/x.png"></body></html>`
	pdf, err := b.Render(context.Background(), html, RenderOptions{Format: "pdf"})
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("pdf: %v (%d bytes)", err, len(pdf))
	}
	png, err := b.Render(context.Background(), html, RenderOptions{Format: "png", Width: 600})
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("png: %v (%d bytes)", err, len(png))
	}
	if _, err := b.Render(context.Background(), html, RenderOptions{Format: "gif"}); err == nil {
		t.Fatal("gif is refused")
	}
}
