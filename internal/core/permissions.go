package core

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/textutil"
)

// Permission prompts: when an agent wants a tool it has no standing
// permission for (Claude's WebFetch, a shell tool, an MCP tool that is not
// pre-allowed), the CLI calls agentbridge's permission_prompt tool, which
// lands here. The user answers in the app: allow once, allow that tool for
// the rest of the run, or deny (with an optional note for the model).
// Before this, -p mode denied such tools silently and setups went wrong.

// AskPermissionTimeout is how long a permission prompt waits for the user.
var AskPermissionTimeout = 10 * time.Minute

// PermissionDecision is how the user answered a "permission.request".
type PermissionDecision string

const (
	AllowOnce   PermissionDecision = "once" // this call only
	AllowForRun PermissionDecision = "run"  // this tool, for the rest of this run
	// AllowForConversation: this tool, for every later message of the
	// conversation (approvals.go); a run outside one: as AllowForRun
	AllowForConversation PermissionDecision = "conversation"
	// AllowForProject / AllowScopeForProject: always, in this project (any
	// use, or only the request's host, command start or folder)
	AllowForProject      PermissionDecision = "project"
	AllowScopeForProject PermissionDecision = "project-scope"
	Deny                 PermissionDecision = "deny"
)

type permAnswer struct {
	decision PermissionDecision
	note     string
}

// SetPermissionAsker replaces the UI prompt (the headless runner asks on
// the terminal).

// permissionState holds the permission prompts, apart from the hub's lock:
// pending UI questions by id, "allow for this run" answers by agent process
// and tool, and an optional non-UI asker (headless).
type permissionState struct {
	mu      sync.Mutex
	pending map[string]chan permAnswer
	allowed map[string]map[string]bool
	ask     func(context.Context, extension.PermissionRequest) extension.PermissionAnswer
	// conversations (approvals.go): each conversation run's policy, and the
	// tools allowed for a whole conversation
	policy      map[string]convPolicy
	convAllowed map[string]map[string]bool
}

func (h *Hub) SetPermissionAsker(f func(context.Context, extension.PermissionRequest) extension.PermissionAnswer) {
	h.perms.mu.Lock()
	h.perms.ask = f
	h.perms.mu.Unlock()
}

// AskPermission implements extension.Provider.
func (h *Hub) AskPermission(ctx context.Context, req extension.PermissionRequest) extension.PermissionAnswer {
	h.perms.mu.Lock()
	if h.perms.allowed[req.Agent][req.Tool] {
		h.perms.mu.Unlock()
		return extension.PermissionAnswer{Allow: true}
	}
	asker := h.perms.ask
	h.perms.mu.Unlock()
	// the conversation's mode and Web access, its earlier answers, the
	// project's rules (approvals.go)
	if ans, ok := h.decidePolicy(ctx, req); ok {
		return ans
	}
	if asker != nil {
		return asker(ctx, req)
	}
	return h.askPermissionUI(ctx, req)
}

func (h *Hub) askPermissionUI(ctx context.Context, req extension.PermissionRequest) extension.PermissionAnswer {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	ch := make(chan permAnswer, 1)
	h.perms.mu.Lock()
	if h.perms.pending == nil {
		h.perms.pending = map[string]chan permAnswer{}
	}
	h.perms.pending[id] = ch
	h.perms.mu.Unlock()
	defer func() { h.perms.mu.Lock(); delete(h.perms.pending, id); h.perms.mu.Unlock() }()

	// the input may carry a secret a tool printed earlier: redact before it
	// reaches the UI, the bus or history
	input := redactAny(h, req.Input)
	_, inConv := h.policyOf(ctx)
	data := map[string]any{"id": id, "tool": req.Tool, "input": input, "target": h.Store.Redactor().String(permTarget(req.Input)),
		"conversation": inConv}
	if s := scopeOf(req.Tool, req.Input); s != nil {
		s.Match, s.Label = h.Store.Redactor().String(s.Match), h.Store.Redactor().String(s.Label)
		data["scope"] = s
	}
	ev := bus.Event{Type: "permission.request", Summary: "Allow " + req.Tool + "? " + textutil.ClipLine(h.Store.Redactor().String(permTarget(req.Input)), 100),
		Data: data}
	if a := h.runOf(ctx); a != nil {
		ev.RunID, ev.Step = a.Session.ID, a.Session.Step
	} else if fr := h.onlyFlowRun(); fr != "" {
		ev.RunID = fr
	}
	h.Bus.Publish(ev)
	resolved := func(d PermissionDecision, why string) {
		h.Bus.Publish(bus.Event{Type: "permission.resolved", RunID: ev.RunID, Step: ev.Step, Summary: req.Tool + ": " + permWords[d],
			Data: map[string]any{"id": id, "tool": req.Tool, "decision": string(d)}})
		h.audit("permission.answered", req.Tool, permWords[d], strings.TrimSpace(textutil.ClipLine(h.Store.Redactor().String(permTarget(req.Input)), 200)+" "+why), ev.RunID)
	}
	t := time.NewTimer(AskPermissionTimeout)
	defer t.Stop()
	select {
	case a := <-ch:
		why := ""
		if n := strings.TrimSpace(a.note); n != "" && a.decision == Deny {
			why = "(" + textutil.ClipLine(n, 200) + ")"
		}
		resolved(a.decision, why)
		switch a.decision {
		case AllowForConversation:
			if h.allowInConversation(ctx, req.Tool) {
				return extension.PermissionAnswer{Allow: true}
			}
			h.allowForAgent(req)
			return extension.PermissionAnswer{Allow: true}
		case AllowForProject, AllowScopeForProject:
			if unapproved(req.Input) { // approved on the Tools screen, not by a rule
				return extension.PermissionAnswer{Allow: true}
			}
			r := PermissionRule{Tool: req.Tool}
			if s := scopeOf(req.Tool, req.Input); s != nil && a.decision == AllowScopeForProject {
				r.Match, r.Kind = s.Match, s.Kind
			}
			if err := h.AddProjectPermission(r); err != nil {
				h.Bus.Publish(bus.Event{Type: "notice", RunID: ev.RunID, Summary: "Could not save the approval for the project: " + err.Error()})
			}
			return extension.PermissionAnswer{Allow: true}
		case AllowForRun:
			h.perms.mu.Lock()
			if h.perms.allowed == nil {
				h.perms.allowed = map[string]map[string]bool{}
			}
			if h.perms.allowed[req.Agent] == nil {
				h.perms.allowed[req.Agent] = map[string]bool{}
			}
			h.perms.allowed[req.Agent][req.Tool] = true
			h.perms.mu.Unlock()
			return extension.PermissionAnswer{Allow: true}
		case AllowOnce:
			return extension.PermissionAnswer{Allow: true}
		}
		msg := "The user denied permission to use " + req.Tool + "."
		if n := strings.TrimSpace(a.note); n != "" {
			msg += " They said: " + n
		}
		return extension.PermissionAnswer{Message: msg}
	case <-t.C:
		resolved(Deny, "(no answer in time)")
		return extension.PermissionAnswer{Message: "No answer from the user within " + AskPermissionTimeout.String() + "; " + req.Tool + " was not run."}
	case <-ctx.Done():
		resolved(Deny, "(the run stopped before an answer)")
		return extension.PermissionAnswer{Message: "The request was cancelled."}
	}
}

var permWords = map[PermissionDecision]string{AllowOnce: "allowed once", AllowForRun: "allowed for this run",
	AllowForConversation: "allowed in this conversation", AllowForProject: "always allowed in this project",
	AllowScopeForProject: "always allowed in this project (narrowed)", Deny: "denied"}

// allowForAgent: "allow for this run", remembered for the agent process
func (h *Hub) allowForAgent(req extension.PermissionRequest) {
	h.perms.mu.Lock()
	defer h.perms.mu.Unlock()
	if h.perms.allowed == nil {
		h.perms.allowed = map[string]map[string]bool{}
	}
	if h.perms.allowed[req.Agent] == nil {
		h.perms.allowed[req.Agent] = map[string]bool{}
	}
	h.perms.allowed[req.Agent][req.Tool] = true
}

// AnswerPermission delivers the user's decision for a pending
// "permission.request"; note (optional) is passed to the model on deny.
func (h *Hub) AnswerPermission(id, decision, note string) error {
	d := PermissionDecision(decision)
	if _, ok := permWords[d]; !ok {
		return fmt.Errorf("unknown decision %q", decision)
	}
	h.perms.mu.Lock()
	ch := h.perms.pending[id]
	h.perms.mu.Unlock()
	if ch == nil {
		return errors.New("that request is no longer waiting (it may have timed out or the run stopped)")
	}
	select {
	case ch <- permAnswer{decision: d, note: note}:
		return nil
	default:
		return errors.New("already answered")
	}
}

func (h *Hub) onlyFlowRun() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if len(h.flowRuns) != 1 {
		return ""
	}
	for id := range h.flowRuns {
		return id
	}
	return ""
}

// permTarget is the one-line gist of what a tool wants to do.
func permTarget(in map[string]any) string {
	for _, k := range []string{"command", "url", "file_path", "path", "pattern", "query", "prompt", "description"} {
		if v, ok := in[k].(string); ok && v != "" {
			return v
		}
	}
	if len(in) == 0 {
		return ""
	}
	b, _ := json.Marshal(in)
	return string(b)
}

func redactAny(h *Hub, v map[string]any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal([]byte(h.Store.Redactor().String(string(b))), &out) != nil {
		return map[string]any{"input": h.Store.Redactor().String(string(b))}
	}
	return out
}

// TerminalPermissionAsker asks on the controlling terminal (headless):
// y = allow once, a = allow for this run, anything else denies.
func TerminalPermissionAsker(h *Hub) func(context.Context, extension.PermissionRequest) extension.PermissionAnswer {
	return func(ctx context.Context, req extension.PermissionRequest) extension.PermissionAnswer {
		tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return extension.PermissionAnswer{Message: req.Tool + " needs permission and there is no terminal to ask on."}
		}
		defer tty.Close()
		fmt.Fprintf(tty, "\nThe agent wants to use %s: %s\nAllow? [y]es once / [a]ll this run / [N]o: ", req.Tool, textutil.ClipLine(h.Store.Redactor().String(permTarget(req.Input)), 300))
		line, _ := bufio.NewReader(tty).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return extension.PermissionAnswer{Allow: true}
		case "a", "all":
			h.perms.mu.Lock()
			if h.perms.allowed == nil {
				h.perms.allowed = map[string]map[string]bool{}
			}
			if h.perms.allowed[req.Agent] == nil {
				h.perms.allowed[req.Agent] = map[string]bool{}
			}
			h.perms.allowed[req.Agent][req.Tool] = true
			h.perms.mu.Unlock()
			return extension.PermissionAnswer{Allow: true}
		}
		return extension.PermissionAnswer{Message: "The user denied permission to use " + req.Tool + "."}
	}
}
