// Package loop detects an agent that is stuck repeating itself: the same
// tool call with the same arguments getting the same answer, or the same
// reply, over and over. A call repeated while its answer changes (a file
// read again after an edit, a build polled until it ends) is progress, not
// a loop.
package loop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Config tunes the detector. Zero values pick the defaults.
type Config struct {
	MaxRepeat int // identical consecutive actions before tripping (default 3)
	Window    int // actions remembered (default 12)
	MaxInWin  int // identical actions anywhere in the window (default 5)
}

// Detector is fed every tool call and reply of one run. Not safe for
// concurrent use; the runner owns one per session.
type Detector struct {
	cfg    Config
	recent []string
	labels map[string]string
	streak int
	// what each call (tool and arguments) last got back, and the call each
	// pending id is for
	answer  map[string]string
	pending map[string]string
}

// New returns a detector with cfg (defaults filled in).
func New(cfg Config) *Detector {
	if cfg.MaxRepeat <= 0 {
		cfg.MaxRepeat = 3
	}
	if cfg.Window <= 0 {
		cfg.Window = 12
	}
	if cfg.MaxInWin <= 0 {
		cfg.MaxInWin = 5
	}
	return &Detector{cfg: cfg, labels: map[string]string{}, answer: map[string]string{}, pending: map[string]string{}}
}

// Verdict explains a detected loop.
type Verdict struct {
	Action string `json:"action"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
}

// ToolCall records a tool call. It returns a verdict when a loop is found.
// A call that came without its arguments (an agent that does not report
// them) is not counted: two such calls cannot be told apart, and taking
// them for the same one paused real work (three edits in a row).
func (d *Detector) ToolCall(name string, args any) *Verdict { return d.Call("", name, args) }

// Call records a tool call with its id, so that Result can tell what it
// got back: the same call only counts as the same action when its last
// answer was the same too.
func (d *Detector) Call(id, name string, args any) *Verdict {
	if Bookkeeping(name) {
		return nil
	}
	b, _ := json.Marshal(args)
	if s := string(b); s == "null" || s == "{}" || s == `""` {
		return nil
	}
	call := "tool:" + name + ":" + string(b)
	if id != "" {
		d.pending[id] = call
	}
	return d.observe(call+"|"+d.answer[call], fmt.Sprintf("%s %s", name, trim(string(b), 80)))
}

// Result records what the call with id got back (its output and whether it
// worked). A result for a call it did not see is ignored.
func (d *Detector) Result(id string, ok bool, output string) {
	call, seen := d.pending[id]
	if !seen {
		return
	}
	delete(d.pending, id)
	h := sha256.Sum256([]byte(fmt.Sprint(ok) + "\x00" + output))
	d.answer[call] = hex.EncodeToString(h[:8])
}

// Reply records a model reply text.
func (d *Detector) Reply(text string) *Verdict {
	if len(text) < 12 { // short acknowledgements repeat legitimately
		return nil
	}
	return d.observe("say:"+text, "reply “"+trim(text, 60)+"”")
}

func (d *Detector) observe(key, label string) *Verdict {
	h := sha256.Sum256([]byte(key))
	k := hex.EncodeToString(h[:8])
	d.labels[k] = label
	if n := len(d.recent); n > 0 && d.recent[n-1] == k {
		d.streak++
	} else {
		d.streak = 1
	}
	d.recent = append(d.recent, k)
	if len(d.recent) > d.cfg.Window {
		d.recent = d.recent[len(d.recent)-d.cfg.Window:]
	}
	if d.streak >= d.cfg.MaxRepeat {
		return &Verdict{Action: label, Count: d.streak, Reason: fmt.Sprintf("same action %d times in a row", d.streak)}
	}
	c := 0
	for _, r := range d.recent {
		if r == k {
			c++
		}
	}
	if c >= d.cfg.MaxInWin {
		return &Verdict{Action: label, Count: c, Reason: fmt.Sprintf("same action %d times in the last %d", c, len(d.recent))}
	}
	return nil
}

// Reset forgets history (after the user resumes past a loop gate).
func (d *Detector) Reset() { d.recent = nil; d.streak = 0 }

// Recent describes the actions remembered, oldest first: what led to a
// verdict, for the person deciding what to do about it.
func (d *Detector) Recent() []string {
	out := make([]string, 0, len(d.recent))
	for _, k := range d.recent {
		out = append(out, d.labels[k])
	}
	return out
}

// bookkeeping: tools an agent calls to say what it is doing or to keep its
// to-do list, not to do the work. Copilot reports the same intent
// ("Exploring codebase") before many of its calls and gets the same "ok":
// counted, that stopped every step a few calls in.
var bookkeeping = map[string]bool{
	"report_intent": true, "think": true, "update_todo": true, "todo_write": true, "todowrite": true,
	"todoread": true, "read_todos": true, "write_todos": true, "task_complete": true,
}

// Bookkeeping says whether a tool only reports or plans (never a loop).
func Bookkeeping(name string) bool { return bookkeeping[strings.ToLower(name)] }

func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
