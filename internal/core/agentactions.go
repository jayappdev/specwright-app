package core

// What an AI may do only with a person's yes
// (docs/security/2026-11-26-security-review.md, item 2). Anything the AI
// reads (a web page, a Confluence page, a file, a tool's output) can carry
// instructions; an AI steered that way should not be able to run commands
// or change the project's flows and tools on its own. So these built-ins,
// called by an agent through the bridge, are asked in the app first (with
// "Allow for this run", as Claude's and Copilot's own prompts). Flow steps
// that use them directly were approved with the flow and are not asked;
// a person trying a built-in on the Tools screen is not asked either.

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/textutil"
)

// askBefore: the built-ins an agent needs a person's yes for, and what
// they would do.
var askBefore = map[string]string{
	"run_command":    "run a shell command",
	SaveFlowTool:     "save a flow (a new version)",
	RunFlowTool:      "run a flow",
	ScheduleFlowTool: "schedule a flow",
	SaveToolTool:     "save a tool",
	// commit and branch; push and pull_request are asked as sending out
	"git_commit": "commit or create a branch in the project's git repository",
	// These run the project's own scripts and build files (package.json
	// scripts, ./gradlew, conftest.py, eslint.config.js), which a cloned
	// repository or the AI's own file edits control: as good as a command.
	"test_runner":      "run the project's tests (its own test scripts)",
	"affected_tests":   "run the tests the changes touch (the project's own test scripts)",
	"coverage":         "run the project's tests to measure coverage",
	"lint_format":      "run the project's linters and formatters",
	"dependency_audit": "run the project's package tools to audit its dependencies",
	"get_problems":     "build the project to list its problems",
}

type byPersonKey struct{}

// byPerson marks a context as a person's own action (not an agent's).
func byPerson(ctx context.Context) context.Context {
	return context.WithValue(ctx, byPersonKey{}, true)
}

// agentActionAllowed asks a person before an agent's built-in call runs a
// command or changes flows and tools.
func (h *Hub) agentActionAllowed(ctx context.Context, name string, args map[string]any) error {
	what, ok := askBefore[name]
	if !ok || ctx.Value(byPersonKey{}) != nil || h.preApproved(ctx, aiKindOf(name)) {
		return nil
	}
	if sends, _ := builtin.SendsOut(name, args); sends {
		return nil // agentOutwardAllowed has asked already
	}
	agent := h.askingAgent(ctx)
	input := map[string]any{"description": "The AI wants to " + what}
	for k, v := range args {
		if k == "flow" { // a whole flow's JSON: too long to show; its name says enough
			if m, ok := v.(map[string]any); ok {
				input["flow"] = m["name"]
			}
			continue
		}
		input[k] = v
	}
	ans := h.AskPermission(ctx, extension.PermissionRequest{Agent: agent, Tool: name, Input: input})
	if !ans.Allow {
		return fmt.Errorf("not allowed: %s", textutil.FirstNonEmpty(ans.Message, "the person did not let the AI "+what))
	}
	return nil
}

// agentNetworkAllowed asks a person before an agent's fetch_webpage,
// http_request, http_batch or html_extract reaches this computer or a
// private network (item 4: SSRF):
// a page the AI read could steer it to a local admin page or an intranet
// service. Flow steps were approved with the flow and are not asked;
// link-local and cloud metadata addresses are refused for everyone
// (builtin/netguard.go).
func (h *Hub) agentNetworkAllowed(ctx context.Context, name string, args map[string]any) error {
	switch name {
	case "fetch_webpage", "http_request", "http_batch", "html_extract":
	default:
		return nil
	}
	if ctx.Value(byPersonKey{}) != nil {
		return nil
	}
	if sends, _ := builtin.SendsOut(name, args); sends {
		return nil // agentOutwardAllowed has asked already
	}
	// Every address the call opens; one question names all the private
	// ones (a batch may hold many).
	var private []string
	seen := map[string]bool{}
	for _, raw := range builtin.URLsOf(name, args) {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || seen[u.Host] {
			continue // the tool reports a bad URL itself
		}
		seen[u.Host] = true
		if in, _ := builtin.PrivateHost(ctx, u.Hostname()); in {
			private = append(private, u.Host)
		}
	}
	if len(private) == 0 || h.preApproved(ctx, AILocalNet) {
		return nil
	}
	agent := h.askingAgent(ctx)
	what := "open " + private[0] + ", an address on this computer or a private network"
	if len(private) > 1 {
		what = "open " + strings.Join(private, ", ") + ": addresses on this computer or a private network"
	}
	input := map[string]any{"description": "The AI wants to " + what}
	if raw, ok := args["url"].(string); ok {
		input["url"] = raw
	}
	ans := h.AskPermission(ctx, extension.PermissionRequest{Agent: agent, Tool: name, Input: input})
	if !ans.Allow {
		return fmt.Errorf("not allowed: %s", textutil.FirstNonEmpty(ans.Message, "the person did not let the AI "+what))
	}
	return nil
}
