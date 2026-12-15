package core

// Attention: an OS notification when something waits for the person while
// they are in another app. A flow run waiting for a review, a Spec workflow
// step at its approval gate, a tool asking for permission, a flow run near
// or at its cost limit, and a long run that ended. Nothing is sent while this window has the focus: the app
// shows those itself. Each kind can be turned off (Settings › Runs); the
// settings are the user's, kept in the app's data folder.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/textutil"
)

// NotifySettings: which waits notify, and from how long a run counts as
// long. Missing fields read as on (the defaults).
type NotifySettings struct {
	Reviews        bool `json:"reviews"`        // a flow run waits for a review or a choice
	Gates          bool `json:"gates"`          // a Spec workflow step waits for approval
	Permissions    bool `json:"permissions"`    // a tool asks before it runs
	LongRuns       bool `json:"longRuns"`       // a long run finished or failed
	LongRunMinutes int  `json:"longRunMinutes"` // what counts as long (1–240)
	CostLimits     bool `json:"costLimits"`     // a flow run nears or reaches its cost limit
	WhenFocusedToo bool `json:"whenFocusedToo"` // notify even while this window has the focus
}

func defaultNotifySettings() NotifySettings {
	return NotifySettings{Reviews: true, Gates: true, Permissions: true, LongRuns: true, LongRunMinutes: 1, CostLimits: true}
}

func (h *Hub) notifySettingsPath() string { return filepath.Join(h.Store.Dir(), "notifications.json") }

// NotifySettings returns which waits send an OS notification.
func (h *Hub) NotifySettings() NotifySettings {
	s := defaultNotifySettings()
	if b, err := os.ReadFile(h.notifySettingsPath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.LongRunMinutes < 1 {
		s.LongRunMinutes = 1
	}
	return s
}

// SaveNotifySettings stores them.
func (h *Hub) SaveNotifySettings(s NotifySettings) (NotifySettings, error) {
	if s.LongRunMinutes < 1 || s.LongRunMinutes > 240 {
		return s, errors.New("a long run is between 1 and 240 minutes")
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	if err := os.WriteFile(h.notifySettingsPath(), b, 0o600); err != nil {
		return s, err
	}
	return h.NotifySettings(), nil
}

// attention is what the listener keeps: whether the window has the focus
// (the UI says so), when each run started, and what was already notified.
type attention struct {
	mu      sync.Mutex
	focused bool
	started map[string]runStart
	sent    map[string]time.Time
}

type runStart struct {
	at   time.Time
	name string
}

// SetWindowFocused: the UI says whether this window has the focus.
func (h *Hub) SetWindowFocused(on bool) {
	h.attn.mu.Lock()
	h.attn.focused = on
	h.attn.mu.Unlock()
}

func (h *Hub) windowFocused() bool {
	h.attn.mu.Lock()
	defer h.attn.mu.Unlock()
	return h.attn.focused
}

// osNotify is notifyCommand behind the focus rule; the app's own UI
// already shows these waits, so there is no "notify" event.
var osNotify = func(title, message string) {
	if notifyCommand != nil {
		go func() { _ = notifyCommand(title, message) }()
	}
}

// attentionLoop turns the bus's waits into notifications until the hub ends.
// attentionSubscribe subscribes before attentionLoop's goroutine starts, so
// no event published right after start is missed.
func (h *Hub) attentionSubscribe() (<-chan bus.Event, func()) {
	return h.Bus.Subscribe(256, func(e bus.Event) bool {
		switch e.Type {
		case "flow.review", "permission.request", "workflow.changed", "run.start", "run.end":
			return true
		}
		return false
	})
}

func (h *Hub) attentionLoop(ch <-chan bus.Event, unsub func()) {
	defer unsub()
	for {
		select {
		case <-h.ctx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			if title, msg, key := h.attentionOf(e, h.NotifySettings()); title != "" {
				h.attentionSend(key, title, msg)
			}
		}
	}
}

// attentionOf says what to notify for e (title "" for nothing), and a key
// so one wait is notified once.
func (h *Hub) attentionOf(e bus.Event, s NotifySettings) (title, msg, key string) {
	str := func(k string) string { v, _ := e.Data[k].(string); return v }
	switch e.Type {
	case "run.start":
		h.attn.mu.Lock()
		if h.attn.started == nil {
			h.attn.started = map[string]runStart{}
		}
		h.attn.started[e.RunID] = runStart{at: e.TS, name: h.runName(e)}
		h.attn.mu.Unlock()
		return "", "", ""
	case "run.end":
		h.attn.mu.Lock()
		st, ok := h.attn.started[e.RunID]
		delete(h.attn.started, e.RunID)
		h.attn.mu.Unlock()
		state := str("state")
		if !ok || !s.LongRuns || e.TS.Sub(st.at) < time.Duration(s.LongRunMinutes)*time.Minute {
			return "", "", ""
		}
		took := e.TS.Sub(st.at).Round(time.Second)
		switch state {
		case "done", "succeeded", "finished", "completed":
			return st.name + " finished", "It took " + took.String() + ".", "end:" + e.RunID
		case "failed", "error":
			return st.name + " failed", textutil.FirstNonEmpty(str("reason"), "It stopped with an error") + " (after " + took.String() + ").", "end:" + e.RunID
		}
		return "", "", "" // stopped by the person, or paused: nothing to tell
	case "flow.review":
		if !s.Reviews {
			return "", "", ""
		}
		return h.flowRunName(e.RunID) + " is waiting for you", e.Summary, "review:" + e.RunID + ":" + e.Step + ":" + e.Summary
	case "flow.cost":
		if !s.CostLimits {
			return "", "", ""
		}
		if str("level") == "stopped" {
			return h.flowRunName(e.RunID) + " was stopped", e.Summary, "cost:" + e.RunID
		}
		return h.flowRunName(e.RunID) + " nears its cost limit", e.Summary, "costwarn:" + e.RunID
	case "permission.request":
		if !s.Permissions {
			return "", "", ""
		}
		return "Workflow Studio asks before a tool runs", e.Summary, "perm:" + str("id")
	case "workflow.changed":
		if !s.Gates || str("status") != "paused" || e.Step == "" || e.Step == PlaygroundStep {
			return "", "", ""
		}
		return "A Spec workflow step waits for your approval", "Step “" + textutil.FirstNonEmpty(h.stepTitle(e.Step), e.Step) + "” is done: review it and approve it to go on.", "gate:" + e.Step + ":" + e.RunID
	}
	return "", "", ""
}

// attentionSend notifies once per key (a wait seen again within an hour
// is the same wait), and never while this window has the focus unless
// the person asked for that.
func (h *Hub) attentionSend(key, title, msg string) {
	if !h.NotifySettings().WhenFocusedToo && h.windowFocused() {
		return
	}
	now := time.Now()
	h.attn.mu.Lock()
	if h.attn.sent == nil {
		h.attn.sent = map[string]time.Time{}
	}
	if t, ok := h.attn.sent[key]; ok && now.Sub(t) < time.Hour {
		h.attn.mu.Unlock()
		return
	}
	for k, t := range h.attn.sent {
		if now.Sub(t) >= time.Hour {
			delete(h.attn.sent, k)
		}
	}
	h.attn.sent[key] = now
	h.attn.mu.Unlock()
	osNotify(title, msg)
}

// runName: what to call the run that e starts, in a notification.
func (h *Hub) runName(e bus.Event) string {
	if strings.HasPrefix(e.Summary, "Started flow ") {
		return "Flow " + strings.TrimPrefix(e.Summary, "Started flow ")
	}
	if e.Step == PlaygroundStep {
		return "Ask AI"
	}
	if e.Step != "" {
		return "Step “" + textutil.FirstNonEmpty(h.stepTitle(e.Step), e.Step) + "”"
	}
	return "A run"
}

// flowRunName: "Flow <name>" for a live flow run, else "A flow run".
func (h *Hub) flowRunName(id string) string {
	h.mu.RLock()
	fr := h.flowRuns[id]
	h.mu.RUnlock()
	if fr == nil {
		return "A flow run"
	}
	fr.Mu.Lock()
	name := fr.St.FlowName
	fr.Mu.Unlock()
	if name == "" {
		return "A flow run"
	}
	return "Flow " + name
}
