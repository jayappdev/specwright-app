package core

// Your preferences (docs/design/2026-12-03-your-preferences.md): one
// freeform text about how the person likes answers, given to every AI the
// app runs for them — chats, Ask AI, the AI steps of flows — with a
// project's own preferences (.codegen/preferences.md) after it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/memory"
)

// prefsMax: how long the person's (or a project's) preferences may be
const prefsMax = 2000

// ProjectPrefsFile is a project's own preferences, given after the person's.
const ProjectPrefsFile = apphome.ProjectDirName + "/preferences.md"

// UserPreferences are the person's preferences, for every project.
type UserPreferences struct {
	Text     string `json:"text"`
	Timezone string `json:"timezone"` // IANA name; "" is this computer's
	Chats    bool   `json:"chats"`    // given in chats and Ask AI
	Flows    bool   `json:"flows"`    // given to flows' AI steps
}

// ProjectPreferences is a project's own preferences file.
type ProjectPreferences struct {
	Path   string `json:"path"`
	Text   string `json:"text"`
	Exists bool   `json:"exists"`
}

func (h *Hub) prefsPath() string { return filepath.Join(h.Store.Dir(), "preferences.json") }

// UserPreferences returns the person's preferences (both switches on by
// default).
func (h *Hub) UserPreferences() UserPreferences {
	var f struct {
		Text     string `json:"text"`
		Timezone string `json:"timezone"`
		Chats    *bool  `json:"chats"`
		Flows    *bool  `json:"flows"`
	}
	if b, err := os.ReadFile(h.prefsPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	return UserPreferences{Text: f.Text, Timezone: f.Timezone, Chats: f.Chats == nil || *f.Chats, Flows: f.Flows == nil || *f.Flows}
}

// SaveUserPreferences stores them, and the timezone {{date}} and {{now}} use.
func (h *Hub) SaveUserPreferences(p UserPreferences) (UserPreferences, error) {
	p.Text = strings.TrimSpace(strings.ReplaceAll(p.Text, "\r\n", "\n"))
	if n := utf8.RuneCountInString(p.Text); n > prefsMax {
		return p, fmt.Errorf("keep it under %d characters (it is %d): it goes into every prompt", prefsMax, n)
	}
	p.Timezone = strings.TrimSpace(p.Timezone)
	if _, err := zone(p.Timezone); err != nil {
		return p, err
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	if err := os.WriteFile(h.prefsPath(), b, 0o600); err != nil {
		return p, err
	}
	h.applyTimezone()
	return h.UserPreferences(), nil
}

// zone: the timezone named, or nil for this computer's
func zone(name string) (*time.Location, error) {
	if name == "" {
		return nil, nil
	}
	l, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q (a name like Europe/Berlin or America/New_York)", name)
	}
	return l, nil
}

// applyTimezone makes {{date}} and {{now}} use the person's timezone.
func (h *Hub) applyTimezone() {
	l, _ := zone(h.UserPreferences().Timezone)
	flow.SetLocation(l)
}

// ProjectPreferences reads the open project's preferences file.
func (h *Hub) ProjectPreferences() (ProjectPreferences, error) {
	root, err := h.need()
	if err != nil {
		return ProjectPreferences{}, err
	}
	return projectPrefs(root), nil
}

func projectPrefs(root string) ProjectPreferences {
	p := ProjectPreferences{Path: ProjectPrefsFile}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ProjectPrefsFile)))
	if err != nil {
		return p
	}
	p.Exists = true
	p.Text = strings.TrimSpace(string(b))
	if utf8.RuneCountInString(p.Text) > prefsMax {
		p.Text = string([]rune(p.Text)[:prefsMax]) + "…"
	}
	return p
}

// preferencesBlock: the prompt's preferences, for chats and Ask AI
// (forFlows false) or a flow's AI steps (true); "" when there are none,
// the switch is off, or the flow turned them off
func (h *Hub) preferencesBlock(root string, f *flow.Flow, forFlows bool) string {
	if f != nil && f.NoPreferences {
		return ""
	}
	p := h.UserPreferences()
	if (forFlows && !p.Flows) || (!forFlows && !p.Chats) {
		return ""
	}
	red := h.Store.Redactor().String
	var b strings.Builder
	mine := strings.TrimSpace(p.Text)
	if p.Timezone != "" {
		mine = strings.TrimSpace(mine + "\nTimezone: " + p.Timezone)
	}
	if mine != "" {
		b.WriteString("\n\n## The person's preferences\nFollow them unless the person, the instructions or a step say otherwise.\n")
		b.WriteString(red(mine))
	}
	if root != "" {
		if pp := projectPrefs(root); pp.Text != "" {
			b.WriteString("\n\n## This project's preferences\nThey win over the person's where they differ.\n")
			b.WriteString(red(pp.Text))
		}
	}
	return b.String()
}

// MoveToUserPreferences moves a Chatflow preference to the person's
// preferences: its text becomes a line there (unless it already is one),
// and the memory is forgotten (it is not learned again).
func (h *Hub) MoveToUserPreferences(flowID, id string) (UserPreferences, error) {
	m, err := h.UpdateChatMemory(flowID, id, MemoryChange{}) // the Chatflow's: checked there
	if err != nil {
		return UserPreferences{}, err
	}
	if m.Kind != memory.Preference {
		return UserPreferences{}, errors.New("only a preference can be moved to your preferences")
	}
	p := h.UserPreferences()
	line := strings.TrimSpace(m.Text)
	has := false
	for _, l := range strings.Split(p.Text, "\n") {
		has = has || strings.EqualFold(strings.TrimSpace(strings.TrimLeft(l, "-* ")), line)
	}
	if !has {
		p.Text = strings.TrimSpace(p.Text + "\n" + line)
	}
	saved, err := h.SaveUserPreferences(p)
	if err != nil {
		return p, err
	}
	if _, err := h.UpdateChatMemory(flowID, m.ID, MemoryChange{Status: memory.Forgotten}); err != nil {
		return saved, err
	}
	return saved, nil
}
