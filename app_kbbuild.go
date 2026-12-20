package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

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

// Structure (core/kbstructure.go): the passages' entry types, the entries
// planned, written in their templates and checked.

// SortKnowledgeItems has the AI give each kept passage an entry type.
func (a *App) SortKnowledgeItems(id string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SortKnowledgeItems(id))
}

// SetKnowledgeTypes gives passages your type ("": back to the AI's).
func (a *App) SetKnowledgeTypes(id string, keys []string, typ string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SetKnowledgeTypes(id, keys, typ))
}

// PlanKnowledgeEntries partitions the kept passages into entries, without
// AI: by document ("") or by type across documents ("type").
func (a *App) PlanKnowledgeEntries(id, group string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.PlanKnowledgeEntries(id, group))
}

// RestoreKnowledgeEntry gives a written entry an earlier version back.
func (a *App) RestoreKnowledgeEntry(id, entry string, version int) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.RestoreKnowledgeEntry(id, entry, version))
}

// RepartitionKnowledge has the AI propose a partition, as the note asks.
func (a *App) RepartitionKnowledge(id, note string) (core.KBPartition, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBPartition{}, err
	}
	return ok(a.hub.RepartitionKnowledge(id, note))
}

// SaveKnowledgePlan keeps a partition of the passages into entries.
func (a *App) SaveKnowledgePlan(id string, entries []kbbuild.Plan) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgePlan(id, entries))
}

// WriteKnowledgeEntries has the AI write entries in their templates.
func (a *App) WriteKnowledgeEntries(id string, ids []string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.WriteKnowledgeEntries(id, ids))
}

// SaveKnowledgeEntry keeps an entry's words (yours, or a fix accepted).
func (a *App) SaveKnowledgeEntry(id, entry, markdown, by string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgeEntry(id, entry, markdown, by))
}

// FixKnowledgeEntry has the AI propose a fix for an entry's problems.
func (a *App) FixKnowledgeEntry(id, entry, note string) (core.KBEntryFix, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBEntryFix{}, err
	}
	return ok(a.hub.FixKnowledgeEntry(id, entry, note))
}

// KnowledgeFromChat saves a conversation (Flows › Start, Ask AI) as a
// source of a knowledge base, made when new, indexes it, and opens the
// builder at Shape on it.
func (a *App) KnowledgeFromChat(c core.KBFromChat) (core.KBChatResult, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBChatResult{}, err
	}
	return ok(a.hub.KnowledgeFromChat(c))
}

// SaveKnowledgePublish keeps Publish's targets without publishing.
func (a *App) SaveKnowledgePublish(id string, settings kbbuild.PublishSettings) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgePublish(id, settings))
}

// PublishKnowledge publishes the written entries to the targets chosen,
// or with dry says what it would do. overwrite: the Confluence pages, not
// made by this, you confirmed may be replaced.
func (a *App) PublishKnowledge(id string, settings kbbuild.PublishSettings, dry bool, overwrite []string) (kbbuild.Report, error) {
	if err := gate(features.Knowledge); err != nil {
		return kbbuild.Report{}, err
	}
	return ok(a.hub.PublishKnowledge(id, settings, dry, overwrite))
}

// ChooseKnowledgePublishPath asks where Publish writes the entries: a
// folder (kind "folder") or a zip ("zip"). "" when you cancel.
func (a *App) ChooseKnowledgePublishPath(name, kind string) (string, error) {
	if err := gate(features.Knowledge); err != nil {
		return "", err
	}
	if kind == "folder" {
		return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder for the entries", CanCreateDirectories: true})
	}
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name + ".zip", Title: "Save the entries as a zip",
		Filters: []runtime.FileFilter{{DisplayName: "Zip archive (*.zip)", Pattern: "*.zip"}}})
}

// AddKnowledgeDiagram adds a picture (base64) to a knowledge base, to be
// read by the AI.
func (a *App) AddKnowledgeDiagram(id, name, data string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.AddKnowledgeDiagram(id, name, data))
}

// AnalyzeKnowledgeDiagram has the AI read a picture, or read it again with
// your answers and a note.
func (a *App) AnalyzeKnowledgeDiagram(id, diagram, note string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.AnalyzeKnowledgeDiagram(id, diagram, note))
}

// SaveKnowledgeDiagram keeps your title, kind, words and answers.
func (a *App) SaveKnowledgeDiagram(id, diagram string, e core.KBDiagramEdit) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.SaveKnowledgeDiagram(id, diagram, e))
}

// RestoreKnowledgeDiagram gives a picture's words an earlier version back.
func (a *App) RestoreKnowledgeDiagram(id, diagram string, version int) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.RestoreKnowledgeDiagram(id, diagram, version))
}

// RemoveKnowledgeDiagram takes a picture and its words out.
func (a *App) RemoveKnowledgeDiagram(id, diagram string) (core.KBBuildState, error) {
	if err := gate(features.Knowledge); err != nil {
		return core.KBBuildState{}, err
	}
	return ok(a.hub.RemoveKnowledgeDiagram(id, diagram))
}
