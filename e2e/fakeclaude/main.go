//go:build e2e

// Command fakeclaude stands in for the Claude Code CLI in the e2e smoke
// tests: the tests build it as "claude", put it first on PATH, and the app
// drives it exactly as it drives the real one (`claude -p --output-format
// stream-json --verbose ...`, the prompt on stdin).
//
// It prints canned stream-json and spends nothing. What it says and which
// files it writes come from rules.json next to the executable: the first
// rule whose every "match" string is in the prompt wins. Every call is
// appended to calls.jsonl there, so tests can check what the app sent.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Rule is one canned answer.
type Rule struct {
	Match  []string          `json:"match"`            // all must be in the prompt ([] = any prompt)
	Writes map[string]string `json:"writes,omitempty"` // relative to the working directory
	Reply  string            `json:"reply"`
	Fail   bool              `json:"fail,omitempty"` // report an error result
}

// Call is what the app sent, as logged.
type Call struct {
	Args   []string `json:"args"`
	Dir    string   `json:"dir"`
	Prompt string   `json:"prompt"`
	Rule   int      `json:"rule"` // index of the rule used, -1 = the default
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-v") {
		fmt.Println("9.9.9 (Claude Code, e2e fake)")
		return
	}
	if len(args) > 0 && args[0] != "-p" { // help, config, …: nothing to say
		return
	}
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	home := filepath.Dir(exe)
	in, _ := io.ReadAll(os.Stdin)
	prompt := string(in)
	dir, _ := os.Getwd()

	var rules []Rule
	if b, err := os.ReadFile(filepath.Join(home, "rules.json")); err == nil {
		if err := json.Unmarshal(b, &rules); err != nil {
			fail(fmt.Errorf("rules.json: %w", err))
		}
	}
	used := -1
	rule := Rule{Reply: "Done."}
	for i, r := range rules {
		if matches(prompt, r.Match) {
			used, rule = i, r
			break
		}
	}
	logCall(home, Call{Args: args, Dir: dir, Prompt: prompt, Rule: used})

	model := "fake-sonnet"
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			model = args[i+1]
		}
	}
	out := json.NewEncoder(os.Stdout)
	emit := func(v any) { _ = out.Encode(v) }
	emit(map[string]any{"type": "system", "subtype": "init", "model": model})

	paths := make([]string, 0, len(rule.Writes))
	for p := range rule.Writes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for i, p := range paths {
		id := fmt.Sprintf("toolu_%d", i)
		abs := filepath.Join(dir, filepath.FromSlash(p))
		emit(assistant(fmt.Sprintf("msg_w%d", i), model, []any{map[string]any{"type": "tool_use", "id": id, "name": "Write", "input": map[string]any{"file_path": abs}}}))
		res, isErr := "File written", false
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			res, isErr = err.Error(), true
		} else if err := os.WriteFile(abs, []byte(rule.Writes[p]), 0o644); err != nil {
			res, isErr = err.Error(), true
		}
		emit(map[string]any{"type": "user", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": id, "content": res, "is_error": isErr}}}})
	}
	emit(assistant("msg_end", model, []any{map[string]any{"type": "text", "text": rule.Reply}}))
	subtype := "success"
	if rule.Fail {
		subtype = "error_during_execution"
	}
	emit(map[string]any{"type": "result", "subtype": subtype, "is_error": rule.Fail, "result": rule.Reply,
		"total_cost_usd": 0.0012, "duration_ms": 5, "num_turns": len(paths) + 1,
		"usage": map[string]any{"input_tokens": 100, "output_tokens": 40}})
}

func assistant(id, model string, content []any) map[string]any {
	return map[string]any{"type": "assistant", "message": map[string]any{"id": id, "model": model, "content": content,
		"usage": map[string]any{"input_tokens": 50, "output_tokens": 20}}}
}

func matches(prompt string, all []string) bool {
	for _, m := range all {
		if !strings.Contains(prompt, m) {
			return false
		}
	}
	return true
}

func logCall(home string, c Call) {
	f, err := os.OpenFile(filepath.Join(home, "calls.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(c)
	_, _ = f.Write(append(b, '\n'))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fakeclaude:", err)
	os.Exit(1)
}
