package builtin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/textutil"
)

// --- state_store ----------------------------------------------------------------
//
// A small key-value store kept between runs, so a scheduled flow can
// remember what it already handled ("last seen id") and work only on what
// is new. Each store is one JSON file in the project's Workflow Studio folder
// (state/<name>.json), written atomically; values are any JSON.

const (
	maxStateBytes = 4 << 20 // per store: it is for bookkeeping, not data
	maxSeenKeys   = 50000   // "seen" remembers at most this many, newest kept
)

var storeNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// stateMu serializes the stores' read-change-write cycles in this process.
var stateMu sync.Mutex

type stateFile struct {
	Values map[string]json.RawMessage `json:"values"`
	// Seen: items marked with the seen action, with when they were first
	// seen (RFC 3339)
	Seen    map[string]string `json:"seen,omitempty"`
	Updated string            `json:"updated,omitempty"`
}

func stateStorePath(root, name string) string {
	return apphome.ProjectDir(root, "state", name+".json")
}

func loadState(p string) (*stateFile, error) {
	st := &stateFile{Values: map[string]json.RawMessage{}, Seen: map[string]string{}}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, st); err != nil {
		return nil, fmt.Errorf("the store's file %s is not valid JSON (%v); fix or delete it", filepath.Base(p), err)
	}
	if st.Values == nil {
		st.Values = map[string]json.RawMessage{}
	}
	if st.Seen == nil {
		st.Seen = map[string]string{}
	}
	return st, nil
}

func saveState(p string, st *stateFile) error {
	if len(st.Seen) > maxSeenKeys { // forget the oldest
		type kv struct{ k, at string }
		all := make([]kv, 0, len(st.Seen))
		for k, at := range st.Seen {
			all = append(all, kv{k, at})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at > all[j].at })
		st.Seen = map[string]string{}
		for _, x := range all[:maxSeenKeys] {
			st.Seen[x.k] = x.at
		}
	}
	st.Updated = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > maxStateBytes {
		return fmt.Errorf("the store would hold %d KB, more than %d MB: it is for bookkeeping (ids, dates, counts); keep data in files", len(b)>>10, maxStateBytes>>20)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(p, append(b, '\n'), 0o644)
}

func stateStore(_ context.Context, b *Box, a args) (string, error) {
	name, err := a.need("store")
	if err != nil {
		return "", errors.New(`argument "store" is required: a name for this store, such as the flow's id (letters, digits, - and _)`)
	}
	name = strings.ToLower(name)
	if !storeNameRE.MatchString(name) {
		return "", fmt.Errorf("store %q: use lower-case letters, digits, - and _ (at most 64)", name)
	}
	action := textutil.FirstNonEmpty(a.str("action"), "get")
	p := stateStorePath(b.Root(), name)
	stateMu.Lock()
	defer stateMu.Unlock()
	st, err := loadState(p)
	if err != nil {
		return "", err
	}
	keys := a.strs("keys")
	if k := a.str("key"); k != "" {
		keys = append([]string{k}, keys...)
	}
	switch action {
	case "get":
		if len(keys) == 0 {
			return "", errors.New(`give "key" (or "keys"); "list" shows what the store holds`)
		}
		if len(keys) == 1 {
			v, ok := st.Values[keys[0]]
			if !ok {
				return "null", nil // absent reads as null, so a first run needs no special case
			}
			return compactJSON(v), nil
		}
		out := map[string]json.RawMessage{}
		for _, k := range keys {
			if v, ok := st.Values[k]; ok {
				out[k] = v
			} else {
				out[k] = json.RawMessage("null")
			}
		}
		bs, _ := json.Marshal(out)
		return string(bs), nil
	case "set":
		if len(keys) != 1 {
			return "", errors.New(`set needs one "key" and its "value"`)
		}
		v, has := a["value"]
		if !has {
			return "", errors.New(`set needs a "value" (any JSON: text, a number, a list, an object)`)
		}
		bs, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		st.Values[keys[0]] = bs
		if err := saveState(p, st); err != nil {
			return "", err
		}
		return fmt.Sprintf("Set %s in %s.", keys[0], name), nil
	case "delete":
		if len(keys) == 0 {
			return "", errors.New(`give "key" (or "keys") to delete`)
		}
		n := 0
		for _, k := range keys {
			if _, ok := st.Values[k]; ok {
				delete(st.Values, k)
				n++
			}
		}
		if n > 0 {
			if err := saveState(p, st); err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("Deleted %s from %s.", plural(n, "key", "keys"), name), nil
	case "list":
		names := make([]string, 0, len(st.Values))
		for k := range st.Values {
			names = append(names, k)
		}
		sort.Strings(names)
		var out strings.Builder
		fmt.Fprintf(&out, "%s: %s, %s seen", name, plural(len(names), "key", "keys"), plural(len(st.Seen), "item", "items"))
		if st.Updated != "" {
			fmt.Fprintf(&out, ", last changed %s", st.Updated)
		}
		out.WriteString("\n")
		for _, k := range names {
			fmt.Fprintf(&out, "%s = %s\n", k, textutil.Clip(compactJSON(st.Values[k]), 200))
		}
		return out.String(), nil
	case "seen":
		items := itemList(a["items"])
		if len(items) == 0 {
			return "", errors.New(`seen needs "items": the ids to check, e.g. ["INC-101", "INC-102"]`)
		}
		var fresh []string
		now := time.Now().UTC().Format(time.RFC3339)
		dup := map[string]bool{}
		for _, it := range items {
			if dup[it] {
				continue
			}
			dup[it] = true
			if _, ok := st.Seen[it]; !ok {
				fresh = append(fresh, it)
				if !a.flag("check_only") {
					st.Seen[it] = now
				}
			}
		}
		if len(fresh) > 0 && !a.flag("check_only") {
			if err := saveState(p, st); err != nil {
				return "", err
			}
		}
		bs, _ := json.Marshal(map[string]any{"new": orEmpty(fresh), "seen_before": len(dup) - len(fresh)})
		return string(bs), nil
	case "clear":
		if !a.flag("confirm") {
			return "", errors.New(`clear forgets every key and seen item of the store: pass confirm=true`)
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return fmt.Sprintf("Cleared %s.", name), nil
	}
	return "", fmt.Errorf("action %q: want get, set, delete, list, seen or clear", action)
}

// itemList reads seen's items: a list, or text as a flow's tool step gives
// it (a JSON array, or one id per line, or ids separated by commas).
func itemList(v any) []string {
	text, ok := v.(string)
	if !ok {
		return args{"items": v}.strs("items")
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "[") {
		var list []any
		if json.Unmarshal([]byte(text), &list) == nil {
			var out []string
			for _, x := range list {
				if s := strings.TrimSpace(fmt.Sprint(x)); s != "" && x != nil {
					out = append(out, s)
				}
			}
			return out
		}
	}
	sep := ","
	if strings.Contains(text, "\n") {
		sep = "\n"
	}
	var out []string
	for _, s := range strings.Split(text, sep) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// compactJSON is a value on one line (the file keeps it indented).
func compactJSON(v json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, v) != nil {
		return string(v)
	}
	return b.String()
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
