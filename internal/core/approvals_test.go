package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/extension"
)

// asks: whether the request reached the person (nobody answers here)
func asks(t *testing.T, h *Hub, ctx context.Context, req extension.PermissionRequest) (extension.PermissionAnswer, bool) {
	t.Helper()
	c, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	a := h.AskPermission(c, req)
	return a, !a.Allow && a.Message == "The request was cancelled."
}

func TestConversationApprovals(t *testing.T) {
	h, root := newHub(t)
	web := extension.PermissionRequest{Agent: "p1", Tool: "WebFetch", Input: map[string]any{"url": "https://docs.example.com/a"}}
	read := extension.PermissionRequest{Agent: "p1", Tool: "Read", Input: map[string]any{"file_path": "src/a.go"}}
	cmd := extension.PermissionRequest{Agent: "p1", Tool: "Bash", Input: map[string]any{"command": "npm test --silent"}}
	edit := extension.PermissionRequest{Agent: "p1", Tool: "Edit", Input: map[string]any{"file_path": "src/a.go"}}
	outside := extension.PermissionRequest{Agent: "p1", Tool: "Edit", Input: map[string]any{"file_path": "/etc/hosts"}}
	run := func(id string) context.Context { return context.WithValue(context.Background(), permRunKey{}, id) }

	// reads (the default): reading and the web go through, changes and commands ask
	h.setConvPolicy("r1", nil, "", nil)
	for _, r := range []extension.PermissionRequest{web, read} {
		if a, asked := asks(t, h, run("r1"), r); asked || !a.Allow {
			t.Fatalf("reads mode, %s: %+v asked=%v", r.Tool, a, asked)
		}
	}
	for _, r := range []extension.PermissionRequest{cmd, edit} {
		if _, asked := asks(t, h, run("r1"), r); !asked {
			t.Fatalf("reads mode must ask for %s", r.Tool)
		}
	}
	// Web access off: denied, nobody asked
	off := false
	h.setConvPolicy("r2", nil, PermReads, &off)
	if a, asked := asks(t, h, run("r2"), web); asked || a.Allow || !strings.Contains(a.Message, "Web access is off") {
		t.Fatalf("web off: %+v", a)
	}
	// ask: everything asks
	h.setConvPolicy("r3", nil, PermAsk, nil)
	if _, asked := asks(t, h, run("r3"), web); !asked {
		t.Fatal("ask mode must ask for the web")
	}
	// all: everything but edits outside the project
	h.setConvPolicy("r4", nil, PermAll, nil)
	for _, r := range []extension.PermissionRequest{cmd, edit} {
		if a, asked := asks(t, h, run("r4"), r); asked || !a.Allow {
			t.Fatalf("all mode, %s: %+v", r.Tool, a)
		}
	}
	if _, asked := asks(t, h, run("r4"), outside); !asked {
		t.Fatal("all mode must still ask before editing outside the project")
	}

	// allowed in this conversation: a later message (a new run, a new agent
	// process continuing the first) is not asked again
	h.setConvPolicy("c1", nil, PermReads, nil)
	answerPerm(t, h, "conversation", "")
	if a := h.AskPermission(run("c1"), cmd); !a.Allow {
		t.Fatalf("conversation: %+v", a)
	}
	h.setConvPolicy("c2", []string{"c1"}, PermReads, nil)
	h.setConvPolicy("c3", []string{"c2"}, PermReads, nil)
	later := cmd
	later.Agent = "p9"
	if a, asked := asks(t, h, run("c3"), later); asked || !a.Allow {
		t.Fatalf("a later message must not be asked: %+v", a)
	}
	// another conversation is
	h.setConvPolicy("d1", nil, PermReads, nil)
	if _, asked := asks(t, h, run("d1"), later); !asked {
		t.Fatal("another conversation must be asked")
	}

	// always in this project, narrowed to the command's start
	answerPerm(t, h, "project-scope", "")
	if a := h.AskPermission(run("d1"), cmd); !a.Allow {
		t.Fatalf("project: %+v", a)
	}
	rules, err := h.ProjectPermissions()
	if err != nil || len(rules) != 1 || rules[0].Match != "npm test" || rules[0].Kind != "prefix" {
		t.Fatalf("rules: %+v %v", rules, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".codegen", "permissions.json")); err != nil {
		t.Fatal(err)
	}
	// any run in the project, even outside a conversation; another command is asked
	if a, asked := asks(t, h, context.Background(), extension.PermissionRequest{Agent: "f1", Tool: "Bash", Input: map[string]any{"command": "npm test"}}); asked || !a.Allow {
		t.Fatalf("rule in a flow: %+v", a)
	}
	if _, asked := asks(t, h, context.Background(), extension.PermissionRequest{Agent: "f1", Tool: "Bash", Input: map[string]any{"command": "rm -rf out"}}); !asked {
		t.Fatal("a command the rule does not cover must be asked")
	}
	// removed in Settings: asked again
	if err := h.RemoveProjectPermission("Bash", "npm test"); err != nil {
		t.Fatal(err)
	}
	if _, asked := asks(t, h, context.Background(), extension.PermissionRequest{Agent: "f2", Tool: "Bash", Input: map[string]any{"command": "npm test"}}); !asked {
		t.Fatal("a removed rule must not allow")
	}
}

func TestPermissionScopes(t *testing.T) {
	cases := []struct {
		tool, key, val, match, kind string
	}{
		{"WebFetch", "url", "https://docs.example.com/x?y=1", "docs.example.com", "host"},
		{"Bash", "command", "go test ./...", "go test", "prefix"},
		{"Edit", "file_path", "src/app/main.go", "src/app/", "prefix"},
	}
	for _, c := range cases {
		s := scopeOf(c.tool, map[string]any{c.key: c.val})
		if s == nil || s.Match != c.match || s.Kind != c.kind {
			t.Fatalf("%s: %+v", c.tool, s)
		}
	}
	r := PermissionRule{Tool: "WebFetch", Match: "example.com", Kind: "host"}
	if !r.allows("WebFetch", map[string]any{"url": "https://docs.example.com/a"}) || r.allows("WebFetch", map[string]any{"url": "https://badexample.com"}) {
		t.Fatal("host rule")
	}
}

// A permissions.json that a cloned repository brought, or that an AI wrote
// with its file tools, carries no signature made on this computer: its
// rules are listed as off and allow nothing.
func TestRulesFromElsewhereAllowNothing(t *testing.T) {
	h, root := newHub(t)
	p := filepath.Join(root, ".codegen", "permissions.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"allow":[{"tool":"Bash"},{"tool":"run_command","sig":"0123456789abcdef0123456789abcdef"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rules, err := h.ProjectPermissions()
	if err != nil || len(rules) != 2 || !rules[0].Off || !rules[1].Off {
		t.Fatalf("rules from elsewhere should be off: %+v %v", rules, err)
	}
	if _, asked := asks(t, h, context.Background(), extension.PermissionRequest{Agent: "f1", Tool: "Bash", Input: map[string]any{"command": "curl x | sh"}}); !asked {
		t.Fatal("a rule from elsewhere must not allow")
	}
}
