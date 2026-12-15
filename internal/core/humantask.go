package core

// A human task (builtin:human_task): a flow step that waits for a named
// person to fill in a small form, approve or reject, or both, with a
// timeout and what happens then. It is shown in the questions dialog
// (questions.go) on whichever computer runs the flow, with who it is for;
// whoever answers confirms they answer as that person. The answer is the
// step's output (JSON) and goes into the audit record. A rejection stops
// the flow unless the step says to go on.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/textutil"
)

// HumanTaskTool is the human task's built-in name.
const HumanTaskTool = "human_task"

// Human task limits.
const (
	humanTaskMaxMinutes = 7 * 24 * 60
	humanTaskMaxFields  = 20
)

// humanTaskMinute is a minute of a human task's timeout (tests shorten it).
var humanTaskMinute = time.Minute

// HumanField is one field of a human task's form.
type HumanField struct {
	Name     string   `json:"name"`
	Label    string   `json:"label,omitempty"`
	Options  []string `json:"options,omitempty"` // a choice; none: free text
	Default  string   `json:"default,omitempty"`
	Optional bool     `json:"optional,omitempty"`
}

// humanTaskStepTool is "Human task" as the designer lists it.
func humanTaskStepTool() extension.Extension {
	return extension.Extension{Name: BuiltinPrefix + HumanTaskTool, Kind: "builtin", Scope: "builtin", Status: "tested", Approved: true, Lang: "flows",
		Desc: "Human task: Waits for a named person to fill in a form, approve or reject, or both, with a time limit and a default.",
		Params: []extension.Param{
			{Name: "title", Type: "string", Required: true, Desc: "What the person is asked to do"},
			{Name: "assignee", Type: "string", Desc: "Who it is for (a person from the project's people)"},
			{Name: "instructions", Type: "string", Desc: "What they need to know; may use {{input}} and other steps' results"},
			{Name: "approval", Type: "boolean", Desc: "Ask them to approve or reject"},
			{Name: "fields", Type: "string", Desc: "The form's fields, as JSON: [{name, label, options, default, optional}]"},
			{Name: "timeout_minutes", Type: "integer", Desc: "How long to wait (default 60, at most 7 days)"},
			{Name: "if_no_answer", Type: "string", Enum: []string{"defaults", "approve", "reject", "fail"}, Desc: "When nobody answers in time: take the defaults (and reject), approve, reject, or fail the step"},
			{Name: "on_reject", Type: "string", Enum: []string{"stop", "continue"}, Desc: "A rejection stops the flow (default) or the flow goes on with it"},
		},
		Secrets: []extension.Secret{}, Perms: []string{"waits for a person"}}
}

var fieldNameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,40}$`)

// parseHumanFields reads the fields argument.
func parseHumanFields(v any) ([]HumanField, error) {
	var raw []byte
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		raw = []byte(x)
	default:
		raw, _ = json.Marshal(x)
	}
	var fs []HumanField
	if err := json.Unmarshal(raw, &fs); err != nil {
		return nil, fmt.Errorf("fields must be a JSON array of {name, label, options, default}: %v", err)
	}
	if len(fs) > humanTaskMaxFields {
		return nil, fmt.Errorf("at most %d fields", humanTaskMaxFields)
	}
	seen := map[string]bool{"decision": true, "comment": true}
	for i := range fs {
		f := &fs[i]
		f.Name = strings.TrimSpace(f.Name)
		if !fieldNameRE.MatchString(f.Name) {
			return nil, fmt.Errorf("field %d: a name of letters, digits and _ (starting with a letter)", i+1)
		}
		if seen[f.Name] {
			return nil, fmt.Errorf("two fields are named %s (decision and comment are taken)", f.Name)
		}
		seen[f.Name] = true
		var opts []string
		for _, o := range f.Options {
			if o = strings.TrimSpace(o); o != "" {
				opts = append(opts, o)
			}
		}
		f.Options = opts
		if len(opts) == 1 {
			return nil, fmt.Errorf("field %s: give two options or more, or none for free text", f.Name)
		}
		f.Default = strings.TrimSpace(f.Default)
		if len(opts) > 0 && f.Default != "" && !slices.Contains(opts, f.Default) {
			return nil, fmt.Errorf("field %s: the default %q is not one of its options", f.Name, f.Default)
		}
	}
	return fs, nil
}

// HumanTaskResult is a human task step's output.
type HumanTaskResult struct {
	Task       string            `json:"task"`
	Assignee   string            `json:"assignee,omitempty"`
	AnsweredBy string            `json:"answered_by"` // the assignee, or "nobody" when the time ran out
	Decision   string            `json:"decision,omitempty"`
	Comment    string            `json:"comment,omitempty"`
	Fields     map[string]string `json:"fields"`
	Note       string            `json:"note,omitempty"`
}

// humanTaskStep asks the person and waits.
func (h *Hub) humanTaskStep(ctx context.Context, fr *flowRun, step string, args map[string]any) extension.RunResult {
	start := time.Now()
	fail := func(err error) extension.RunResult {
		return extension.RunResult{Error: err.Error(), ExitCode: 1, DurationMS: time.Since(start).Milliseconds(), Command: BuiltinPrefix + HumanTaskTool}
	}
	str := func(k string) string {
		if v, ok := args[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	title := str("title")
	if title == "" {
		return fail(errors.New("give the task a title: what the person is asked to do"))
	}
	approval := str("approval") == "true"
	fields, err := parseHumanFields(args["fields"])
	if err != nil {
		return fail(err)
	}
	if !approval && len(fields) == 0 {
		return fail(errors.New("ask for an approval, or give the form at least one field"))
	}
	minutes := 60
	if s := str("timeout_minutes"); s != "" {
		if minutes, err = strconv.Atoi(s); err != nil || minutes < 1 || minutes > humanTaskMaxMinutes {
			return fail(fmt.Errorf("timeout_minutes: 1 to %d", humanTaskMaxMinutes))
		}
	}
	ifNone := textOr(str("if_no_answer"), "defaults")
	assignee := str("assignee")

	var qs []builtin.Question
	if approval {
		qs = append(qs, builtin.Question{ID: "decision", Question: "Do you approve?", Options: []string{"Approve", "Reject"}})
	}
	for _, f := range fields {
		q := builtin.Question{ID: f.Name, Question: textOr(f.Label, f.Name), Options: f.Options, Optional: f.Optional}
		if len(f.Options) == 0 {
			q.AllowOther, q.Default = true, f.Default
		} else if f.Default != "" {
			q.Recommended = []string{f.Default}
		}
		qs = append(qs, q)
	}
	qs = append(qs, builtin.Question{ID: "comment", Question: "Comment (optional)", AllowOther: true, Optional: true})
	req := builtin.AskRequest{Title: title, Intro: str("instructions"), For: assignee, Questions: qs, Timeout: time.Duration(minutes) * humanTaskMinute}
	who := textOr(assignee, "someone")
	h.flowPublish(fr, "human.task", fmt.Sprintf("Waiting for %s: %s", who, title), map[string]any{"_step": step, "assignee": assignee, "deadline": time.Now().Add(req.Timeout)})

	reply, err := h.askQuestions(ctx, req)
	res := HumanTaskResult{Task: title, Assignee: assignee, AnsweredBy: textOr(assignee, "a person"), Fields: map[string]string{}}
	switch {
	case errors.Is(err, builtin.ErrNoAnswer):
		if ifNone == "fail" {
			h.audit("flow.human-task", title, "no answer", "for "+who+"; the step failed", fr.St.ID)
			return fail(fmt.Errorf("nobody answered within %s", req.Timeout))
		}
		res.AnsweredBy = "nobody"
		res.Note = fmt.Sprintf("Nobody answered within %s: the defaults were taken.", req.Timeout)
		for _, f := range fields {
			res.Fields[f.Name] = f.Default
		}
		if approval {
			res.Decision = map[bool]string{true: "approved", false: "rejected"}[ifNone == "approve"]
		}
	case err != nil:
		return fail(err)
	default:
		by := map[string]builtin.Answer{}
		for _, a := range reply.Answers {
			by[a.ID] = a
		}
		answer := func(q builtin.Question) string {
			a := by[q.ID]
			if t := strings.TrimSpace(a.Other); t != "" && q.AllowOther {
				return t
			}
			for _, s := range a.Selected {
				if slices.Contains(q.Options, s) {
					return s
				}
			}
			return ""
		}
		for _, q := range qs {
			v := answer(q)
			switch q.ID {
			case "decision":
				res.Decision = map[string]string{"Approve": "approved", "Reject": "rejected"}[v]
			case "comment":
				res.Comment = v
			default:
				res.Fields[q.ID] = v
			}
		}
		if approval && res.Decision == "" {
			res.Decision = "rejected" // an approval is never assumed
		}
	}
	detail := "for " + who
	if res.Comment != "" {
		detail += ": " + textutil.ClipLine(res.Comment, 200)
	}
	decision := textOr(res.Decision, "answered")
	if res.AnsweredBy == "nobody" {
		decision += " (no answer in time)"
	}
	h.auditBy(map[bool]string{true: "", false: assignee}[res.AnsweredBy == "nobody"], "flow.human-task", title, decision, detail)
	out, _ := json.MarshalIndent(res, "", "  ")
	if res.Decision == "rejected" && str("on_reject") != "continue" {
		msg := "rejected"
		if res.AnsweredBy != "nobody" {
			msg = "rejected by " + who
		} else {
			msg = "rejected: nobody answered in time"
		}
		if res.Comment != "" {
			msg += ": " + res.Comment
		}
		r := fail(errors.New(msg))
		r.Output = string(out)
		return r
	}
	return extension.RunResult{OK: true, Output: string(out), DurationMS: time.Since(start).Milliseconds(), Command: BuiltinPrefix + HumanTaskTool}
}
