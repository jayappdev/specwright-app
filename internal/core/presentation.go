package core

// The presentation tool's styles (internal/builtin/deckstyle.go): the
// built-in ones and a person's own, kept in the shared library so every
// folder has them.

import (
	"path/filepath"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/library"
)

// presentationStylesDir holds a person's own styles, one .json file each:
// ~/.flowwright/library/presentation-styles.
func presentationStylesDir() string { return filepath.Join(library.Dir(), "presentation-styles") }

// PresentationStyles is what the style picker shows.
type PresentationStyles struct {
	// Styles: the built-in ones (the default first), then the person's own.
	Styles []builtin.DeckStyle `json:"styles"`
	// Dir is where a style of one's own goes.
	Dir string `json:"dir"`
	// Problems: files in Dir that are not a style, and why.
	Problems []string `json:"problems"`
}

// PresentationStyles lists the styles a presentation can take.
func (h *Hub) PresentationStyles() PresentationStyles {
	dir := presentationStylesDir()
	_, problems := builtin.LoadDeckStyles(dir)
	return PresentationStyles{Styles: builtin.DeckStyles(dir), Dir: dir, Problems: problems}
}
