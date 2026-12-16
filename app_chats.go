package main

// App methods: Chatflows and chat sessions. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"workflowstudio/internal/chat"
	"workflowstudio/internal/core"
	"workflowstudio/internal/features"
	"workflowstudio/internal/memory"
)

// --- Chatflows (core/chatflow.go) ---------------------------------------------

// Chatflows lists the project's Chatflows.
func (a *App) Chatflows() ([]core.ChatflowInfo, error) { return ok(a.hub.Chatflows()) }

// ChatSessions lists a Chatflow's chat sessions ("" for all).
func (a *App) ChatSessions(flowID string) ([]chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return nil, err
	}
	return ok(a.hub.ChatSessions(flowID))
}

// ChatSession reads one chat session.
func (a *App) ChatSession(flowID, id string) (chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
	return ok(a.hub.ChatSession(flowID, id))
}

// ChatMessages reads a chat session's conversation.
func (a *App) ChatMessages(flowID, id string) ([]chat.Message, error) {
	if err := gate(features.Chats); err != nil {
		return nil, err
	}
	return ok(a.hub.ChatMessages(flowID, id))
}

// ChatCatalog lists a chat session's indexed data: tables and documents.
func (a *App) ChatCatalog(flowID, id string) ([]chat.Entry, error) {
	if err := gate(features.Chats); err != nil {
		return nil, err
	}
	return ok(a.hub.ChatCatalog(flowID, id))
}

// ChatData reads one of a chat session's data items.
func (a *App) ChatData(flowID, id, name string) (string, error) {
	if err := gate(features.Chats); err != nil {
		return "", err
	}
	return ok(a.hub.ChatData(flowID, id, name))
}

// StartChatSession starts a chat session with the Chatflow's inputs.
// ChatMemory lists a Chatflow's memories, or those a search finds
// ("year:2026 kind:recipe revenue").
func (a *App) ChatMemory(flowID, query string) ([]memory.Memory, error) {
	return ok(a.hub.ChatMemory(flowID, query))
}

// ChatSummaries lists a Chatflow's latest session summaries.
// UserPreferences returns the person's preferences (Settings › Your preferences).
func (a *App) UserPreferences() core.UserPreferences { return a.hub.UserPreferences() }

// SaveUserPreferences stores them.
func (a *App) SaveUserPreferences(p core.UserPreferences) (core.UserPreferences, error) {
	return a.hub.SaveUserPreferences(p)
}

// ProjectPreferences reads the open project's .codegen/preferences.md.
func (a *App) ProjectPreferences() (core.ProjectPreferences, error) {
	return a.hub.ProjectPreferences()
}

// MoveToUserPreferences moves a Chatflow preference to the person's preferences.
func (a *App) MoveToUserPreferences(flowID, id string) (core.UserPreferences, error) {
	return a.hub.MoveToUserPreferences(flowID, id)
}

// ChatMemoryOff reports whether memory is off for a Chatflow.
func (a *App) ChatMemoryOff(flowID string) (bool, error) { return a.hub.ChatMemoryOff(flowID) }

// SetChatMemoryOff turns a Chatflow's memory off or on.
func (a *App) SetChatMemoryOff(flowID string, off bool) error {
	return a.hub.SetChatMemoryOff(flowID, off)
}

// ClearChatMemory deletes everything a Chatflow remembers.
func (a *App) ClearChatMemory(flowID string) (int, error) { return a.hub.ClearChatMemory(flowID) }

// ExportChatMemory is what a Chatflow remembers, as Markdown.
func (a *App) ExportChatMemory(flowID string) (string, error) { return a.hub.ExportChatMemory(flowID) }

// ChatRecipeMatch finds a saved query that answers a question being typed.
func (a *App) ChatRecipeMatch(flowID, question string) (*core.RecipeMatch, error) {
	if err := gate(features.Chats); err != nil {
		return nil, err
	}
	return a.hub.ChatRecipeMatch(flowID, question)
}

// FlowFromRecipe makes a new flow from a Chatflow's saved query.
func (a *App) FlowFromRecipe(flowID, recipeID string) (string, error) {
	return a.hub.FlowFromRecipe(flowID, recipeID)
}

// RunChatRecipe answers with a saved query, without the AI.
func (a *App) RunChatRecipe(flowID, id, recipeID string) (chat.Message, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Message{}, err
	}
	return a.hub.RunChatRecipe(flowID, id, recipeID)
}

func (a *App) ChatSummaries(flowID string) ([]memory.Summary, error) {
	return ok(a.hub.ChatSummaries(flowID))
}

// ChatMemorySettings: whether ended sessions are summed up by the AI.
func (a *App) ChatMemorySettings() core.ChatMemorySettings { return val(a.hub.ChatMemorySettings()) }

// SaveChatMemorySettings stores them.
func (a *App) SaveChatMemorySettings(s core.ChatMemorySettings) (core.ChatMemorySettings, error) {
	return ok(a.hub.SaveChatMemorySettings(s))
}

// UpdateChatMemory keeps, forgets, pins or rewords one of them.
func (a *App) UpdateChatMemory(flowID, id string, c core.MemoryChange) (memory.Memory, error) {
	return ok(a.hub.UpdateChatMemory(flowID, id, c))
}

// ChatMemoryHints: a Chatflow's arguments used before and its frequent
// questions (chatmemory.go)
func (a *App) ChatMemoryHints(flowID string) (core.ChatMemoryHints, error) {
	return ok(a.hub.ChatMemoryHints(flowID))
}

func (a *App) StartChatSession(flowID string, inputs map[string]string) (chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
	return ok(a.hub.StartChatSession(flowID, inputs))
}

// SendChatMessage asks the session's AI a question (with attached files: their data names).
func (a *App) SendChatMessage(flowID, id, text string, files []string) (chat.Message, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Message{}, err
	}
	return ok(a.hub.SendChatMessage(flowID, id, text, files))
}

// AttachChatFile keeps a file attached to a chat session (base64 content).
func (a *App) AttachChatFile(flowID, id, name, content string) (chat.Data, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Data{}, err
	}
	return ok(a.hub.AttachChatFile(flowID, id, name, content))
}

// RefreshChatSession runs a chat session's setup again.
func (a *App) RefreshChatSession(flowID, id string) (chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
	return ok(a.hub.RefreshChatSession(flowID, id))
}

// StopChatMessage stops the answer being written.
func (a *App) StopChatMessage(flowID, id string) error {
	if err := gate(features.Chats); err != nil {
		return err
	}
	return a.hub.StopChatMessage(flowID, id)
}

// RenameChatSession renames a chat session.
func (a *App) RenameChatSession(flowID, id, title string) (chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
	return ok(a.hub.RenameChatSession(flowID, id, title))
}

// DeleteChatSession removes a chat session.
func (a *App) DeleteChatSession(flowID, id string) error {
	if err := gate(features.Chats); err != nil {
		return err
	}
	return a.hub.DeleteChatSession(flowID, id)
}

// ArchiveChatSession archives (or restores) a chat session.
func (a *App) ArchiveChatSession(flowID, id string, archived bool) (chat.Session, error) {
	if err := gate(features.Chats); err != nil {
		return chat.Session{}, err
	}
	return ok(a.hub.ArchiveChatSession(flowID, id, archived))
}

// ExportChatSession writes a chat session as Markdown and returns its path.
func (a *App) ExportChatSession(flowID, id string) (string, error) {
	if err := gate(features.Chats); err != nil {
		return "", err
	}
	return ok(a.hub.ExportChatSession(flowID, id))
}

// SkillVersions lists a project skill's saved versions (Library › Skills).
func (a *App) SkillVersions(name string) (core.SkillVersionList, error) {
	return a.hub.SkillVersions(name)
}

// SaveSkillVersion saves a project skill's folder as a version.
func (a *App) SaveSkillVersion(name, version, note string) (core.SkillVersionList, error) {
	return a.hub.SaveSkillVersion(name, version, note)
}

// UseSkillVersion puts a saved version in the skill's folder.
func (a *App) UseSkillVersion(name, version string) (core.SkillVersionList, error) {
	return a.hub.UseSkillVersion(name, version)
}

// DeleteSkillVersion moves a saved version to the trash.
func (a *App) DeleteSkillVersion(name, version string) (core.SkillVersionList, error) {
	return a.hub.DeleteSkillVersion(name, version)
}
