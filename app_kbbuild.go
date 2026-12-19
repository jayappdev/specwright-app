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

// Shape (core/kbshape.go): edit, correct with AI, find and fix, order and
// conflicts. What the AI proposes is kept only once you accept it.

// KnowledgeItem is one passage with all its words and earlier versions.
func (a *App) KnowledgeItem(id, key string) (core.KBItemText, error) {
	return ok(a.hub.KnowledgeItem(id, key))
}

// SaveKnowledgeItem keeps your words for a passage.
func (a *App) SaveKnowledgeItem(id, key, text, stamp string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgeItem(id, key, text, stamp))
}

// RestoreKnowledgeItem gives a passage earlier words back (-1: its source's).
func (a *App) RestoreKnowledgeItem(id, key string, version int) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.RestoreKnowledgeItem(id, key, version))
}

// ForgetKnowledgeEdit removes an edit whose passage changed in its source.
func (a *App) ForgetKnowledgeEdit(id, key string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.ForgetKnowledgeEdit(id, key))
}

// CorrectKnowledgeItems has the AI propose corrections, as the note asks.
func (a *App) CorrectKnowledgeItems(id string, keys []string, note string) (core.KBChanges, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBChanges{}, err
	}
	return ok(a.hub.CorrectKnowledgeItems(id, keys, note))
}

// FindKnowledgeChanges proposes a change to every passage that has find.
func (a *App) FindKnowledgeChanges(id, find, with, note string) (core.KBChanges, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBChanges{}, err
	}
	return ok(a.hub.FindKnowledgeChanges(id, find, with, note))
}

// ApplyKnowledgeChanges keeps the changes you accepted.
func (a *App) ApplyKnowledgeChanges(id string, changes []core.KBChange) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.ApplyKnowledgeChanges(id, changes))
}

// OrderKnowledgeItems has the AI propose an order of the kept passages.
func (a *App) OrderKnowledgeItems(id, how string) (core.KBOrder, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBOrder{}, err
	}
	return ok(a.hub.OrderKnowledgeItems(id, how))
}

// SaveKnowledgeOrder keeps an order of the passages (none: the sources').
func (a *App) SaveKnowledgeOrder(id string, keys []string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgeOrder(id, keys))
}

// FindKnowledgeConflicts has the AI find where kept passages disagree.
func (a *App) FindKnowledgeConflicts(id string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.FindKnowledgeConflicts(id))
}

// ResolveKnowledgeConflict settles a conflict: use one, keep both, ask the
// owner, or "" to open it again.
func (a *App) ResolveKnowledgeConflict(id, conflict, choice, use, note string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.ResolveKnowledgeConflict(id, conflict, choice, use, note))
}
