package main

import (
	"workflowstudio/internal/core"
	"workflowstudio/internal/features"
	"workflowstudio/internal/kbbuild"
)

// The Knowledge Builder: a knowledge base's Build tab (core/kbbuild.go).

// KnowledgeBuild is a knowledge base's builder: its sources, what was
// chosen, and what Gather keeps once it is indexed.
func (a *App) KnowledgeBuild(id string) (core.KBBuildState, error) {
	return ok(a.hub.KnowledgeBuild(id))
}

// SaveKnowledgeBuild keeps the step open and Gather's settings, and
// gathers again.
func (a *App) SaveKnowledgeBuild(id, step string, settings kbbuild.Settings) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgeBuild(id, step, settings))
}

// PinKnowledgeItems keeps ("keep") or leaves out ("drop") items by hand,
// or gives them back to Gather (""), and gathers again.
func (a *App) PinKnowledgeItems(id string, keys []string, pin string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.PinKnowledgeItems(id, keys, pin))
}
