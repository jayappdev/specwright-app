package flow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Watch is a "watch" trigger: every few minutes Workflow Studio runs a
// read-only tool (a project tool, a connector's query, a built-in such as
// http_request) and starts the flow when its answer shows new items (new
// tickets, pull requests, CI runs) or when a value in it changes (a build's
// status). It only asks: nothing has to reach this computer from outside.
type Watch struct {
	Tool  string            `json:"tool"`           // a project tool or builtin:<name>
	Args  map[string]string `json:"args,omitempty"` // its arguments
	Every int               `json:"every"`          // minutes between checks (WatchMinEvery–WatchMaxEvery)
	Mode  string            `json:"mode"`           // items | value
	// Path is where to look in the tool's JSON answer: the list (items)
	// or the value (value), e.g. issues or data.build.status. Empty: the
	// whole answer.
	Path string `json:"path,omitempty"`
	// Key (items) is the field that tells items apart (id, key, number);
	// empty: the whole item.
	Key string `json:"key,omitempty"`
	// Each (items): one run per new item, at most WatchMaxRuns a check;
	// otherwise one run with all the new items.
	Each bool `json:"each,omitempty"`
}

// Watch limits.
const (
	WatchMinEvery = 1
	WatchMaxEvery = 1440
	WatchMaxRuns  = 10   // runs one check may start (Each)
	WatchMaxSeen  = 5000 // item keys remembered
)

// WatchModes are what a watch looks for.
var WatchModes = []string{"items", "value"}

func (w *Watch) check(name string, add func(node, level, format string, a ...any)) {
	switch {
	case w == nil || strings.TrimSpace(w.Tool) == "":
		add("start", "error", "Watch %s: choose the tool that asks for the items or the value.", name)
		return
	case w.Every < WatchMinEvery || w.Every > WatchMaxEvery:
		add("start", "error", "Watch %s: check every %d to %d minutes.", name, WatchMinEvery, WatchMaxEvery)
	}
	if w.Mode != "items" && w.Mode != "value" {
		add("start", "error", "Watch %s: look for new items or a changed value.", name)
	}
}

// WatchItem is one new item a check found.
type WatchItem struct {
	Key  string
	JSON string
}

// WatchResult is what one check found.
type WatchResult struct {
	Items    []WatchItem // new items (items)
	Seen     []string    // the keys to remember now (items)
	Value    string      // the value now (value)
	Changed  bool        // the value changed (value)
	Baseline bool        // a first check: it only remembers what is there
}

// Look reads a check's answer out: the new items since seen, or whether
// the value changed since prev. first is the first check (or the first
// since the watch changed): it fires nothing.
func (w *Watch) Look(out string, seen []string, prev string, first bool) (WatchResult, error) {
	var v any
	var at any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &v); err != nil {
		if w.Mode == "items" || strings.TrimSpace(w.Path) != "" {
			return WatchResult{}, fmt.Errorf("the tool's answer is not JSON: %s", clipWatch(out))
		}
		at = strings.TrimSpace(out) // a value watch of plain text: the whole answer
	} else {
		x, err := walkPath(v, w.Path)
		if err != nil {
			return WatchResult{}, err
		}
		at = x
	}
	if w.Mode == "value" {
		s := watchText(at)
		return WatchResult{Value: s, Changed: !first && s != prev, Baseline: first}, nil
	}
	list, ok := at.([]any)
	if !ok {
		where := "the answer"
		if w.Path != "" {
			where = w.Path
		}
		return WatchResult{}, fmt.Errorf("%s is not a list", where)
	}
	old := make(map[string]bool, len(seen))
	for _, k := range seen {
		old[k] = true
	}
	res := WatchResult{Baseline: first}
	now := make([]string, 0, len(list))
	for _, it := range list {
		k := w.itemKey(it)
		now = append(now, k)
		if !first && !old[k] {
			b, _ := json.Marshal(it)
			res.Items = append(res.Items, WatchItem{Key: k, JSON: string(b)})
			old[k] = true
		}
	}
	// remember what is there now, then what was seen before (an item that
	// leaves the list and comes back is not new), newest first, capped
	keep := map[string]bool{}
	for _, k := range append(now, seen...) {
		if !keep[k] && len(res.Seen) < WatchMaxSeen {
			keep[k] = true
			res.Seen = append(res.Seen, k)
		}
	}
	return res, nil
}

// itemKey tells an item apart: its Key field, or a hash of the item.
func (w *Watch) itemKey(it any) string {
	if w.Key != "" {
		if x, err := walkPath(it, w.Key); err == nil && x != nil {
			return watchText(x)
		}
	}
	b, _ := json.Marshal(it)
	h := sha256.Sum256(b)
	return "#" + hex.EncodeToString(h[:8])
}

func watchText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func clipWatch(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}

// Describe says a watch in words.
func (w *Watch) Describe() string {
	if w == nil || w.Tool == "" {
		return "watch (no tool chosen yet)"
	}
	tool := strings.TrimPrefix(w.Tool, "builtin:")
	every := fmt.Sprintf("every %d minutes", w.Every)
	if w.Every == 1 {
		every = "every minute"
	}
	what := "new items"
	if w.Mode == "value" {
		what = "a change"
	}
	if w.Path != "" {
		what += " in " + w.Path
	}
	return fmt.Sprintf("when %s shows %s (checked %s)", tool, what, every)
}
