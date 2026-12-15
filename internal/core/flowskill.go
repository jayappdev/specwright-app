package core

// A flow that agents outside the app can call, without MCP: "Publish as a
// skill" writes a Claude Code skill (.claude/skills/<name>/SKILL.md) and a
// Copilot one (.github/skills/<name>/SKILL.md) that tell the agent what the
// flow does, its inputs and outputs, and the headless command that runs it.
// Inside Workflow Studio an agent has run_flow for the same job.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
)

// FlowSkillResult says where a flow's skills are.
type FlowSkillResult struct {
	Name  string   `json:"name"`  // the skill's name
	Paths []string `json:"paths"` // workspace-relative SKILL.md files that exist
}

// flowSkillDirs are where each agent CLI reads a project's skills.
var flowSkillDirs = []string{".claude/skills", ".github/skills"}

// flowSkillMark is in every skill Workflow Studio writes, so it only ever
// replaces or removes its own.
const flowSkillMark = "<!-- Written by Workflow Studio from the flow "

func flowSkillName(id string) string {
	n := "flow-" + strings.Trim(sanitizeSkill(id), "-")
	if len(n) > 64 {
		n = strings.TrimRight(n[:64], "-")
	}
	return n
}

func sanitizeSkill(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return b.String()
}

// FlowSkills says which of a flow's skills exist.
func (h *Hub) FlowSkills(id string) (FlowSkillResult, error) {
	root, err := h.need()
	if err != nil {
		return FlowSkillResult{}, err
	}
	name := flowSkillName(id)
	res := FlowSkillResult{Name: name, Paths: []string{}}
	for _, d := range flowSkillDirs {
		rel := d + "/" + name + "/SKILL.md"
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil && strings.Contains(string(b), flowSkillMark+id+" ") {
			res.Paths = append(res.Paths, rel)
		}
	}
	return res, nil
}

// PublishFlowSkill writes the flow's skills for Claude Code and Copilot
// (again, when they exist). A skill folder of that name Workflow Studio
// did not write is left alone.
func (h *Hub) PublishFlowSkill(id string) (FlowSkillResult, error) {
	root, err := h.need()
	if err != nil {
		return FlowSkillResult{}, err
	}
	f, err := h.LoadFlow(id)
	if err != nil {
		return FlowSkillResult{}, err
	}
	if f.IsChatflow() {
		return FlowSkillResult{}, errors.New("a Chatflow runs as a conversation in the app; it cannot be published as a skill")
	}
	name := flowSkillName(f.ID)
	body := flowSkillText(f, name, headlessCommand())
	for _, d := range flowSkillDirs {
		p := filepath.Join(root, filepath.FromSlash(d), name, "SKILL.md")
		if b, err := os.ReadFile(p); err == nil && !strings.Contains(string(b), flowSkillMark) {
			return FlowSkillResult{}, fmt.Errorf("%s/%s/SKILL.md exists and was not written by Workflow Studio; rename or remove it first", d, name)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return FlowSkillResult{}, err
		}
		if err := fsutil.WriteFileAtomic(p, []byte(body), 0o644); err != nil {
			return FlowSkillResult{}, err
		}
	}
	return h.FlowSkills(f.ID)
}

// RemoveFlowSkill deletes the skills Workflow Studio wrote for the flow.
func (h *Hub) RemoveFlowSkill(id string) (FlowSkillResult, error) {
	root, err := h.need()
	if err != nil {
		return FlowSkillResult{}, err
	}
	cur, err := h.FlowSkills(id)
	if err != nil {
		return cur, err
	}
	for _, rel := range cur.Paths {
		dir := filepath.Dir(filepath.Join(root, filepath.FromSlash(rel)))
		if err := os.Remove(filepath.Join(dir, "SKILL.md")); err != nil {
			return cur, err
		}
		_ = os.Remove(dir) // only when it is empty now
	}
	return h.FlowSkills(id)
}

// headlessCommand is how the skill runs headless: its full path when a
// headless program sits next to Workflow Studio, else its name on PATH.
func headlessCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return "headless"
	}
	for _, n := range []string{"headless", "headless.exe"} {
		p := filepath.Join(filepath.Dir(exe), n)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return "headless"
}

// flowSkillText is the SKILL.md of a flow.
func flowSkillText(f *flow.Flow, name, headless string) string {
	var b strings.Builder
	title := textOr(f.Name, f.ID)
	desc := strings.Join(strings.Fields(f.Description), " ")
	if desc == "" {
		desc = "A Workflow Studio flow of this project."
	}
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\n---\n\n", name,
		yamlLine(fmt.Sprintf("Run the Workflow Studio flow %q of this project: %s Use it instead of redoing that work yourself.", title, strings.TrimSuffix(desc, ".")+".")))
	fmt.Fprintf(&b, "%s%s -->\n\n", flowSkillMark, f.ID)
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", title, desc)
	b.WriteString("## Run it\n\nFrom the project's folder:\n\n```bash\n")
	cmd := quoteShell(headless) + " -workspace . -flow " + quoteShell(f.ID)
	var inputs []string
	for _, in := range f.Inputs {
		if in.Type == "secret" {
			continue
		}
		v := "<" + in.Name + ">"
		if in.Default != "" {
			v = in.Default
		}
		inputs = append(inputs, " -input "+quoteShell(in.Name+"="+v))
	}
	fmt.Fprintf(&b, "%s%s -approve stop -json\n```\n\n", cmd, strings.Join(inputs, ""))
	b.WriteString("- `-input name=value` fills an input; `name=@file` reads the value from a file.\n")
	b.WriteString("- `-approve stop` stops at a point where a person must review (exit code 3): tell the user to finish the run in Workflow Studio (Flows › Runs). Do not use `-approve auto` unless the user asks.\n")
	b.WriteString("- With `-json` every event is a JSON line; the last one is `{\"type\":\"flow.result\",\"status\":…,\"state\":…}` and holds the outputs (`state.outputs[].content`).\n")
	b.WriteString("- Exit codes: 0 done; 1 it could not start (an input is missing or unknown, or a command step is not approved yet in the app); 2 the run failed or was stopped; 3 stopped for a review.\n")
	b.WriteString("- Inside Workflow Studio (the app's own agents), use its `run_flow` tool with `flow_id` " + "`" + f.ID + "` instead.\n\n")
	b.WriteString("## Inputs\n\n")
	if len(f.Inputs) == 0 {
		b.WriteString("None.\n\n")
	} else {
		b.WriteString("| Name | What it is | Type | Required |\n|---|---|---|---|\n")
		for _, in := range f.Inputs {
			what := textOr(in.Description, in.Label)
			switch {
			case in.Type == "secret":
				what += " (a secret: taken from its environment variable or the keychain; never put it on the command line)"
			case len(in.Options) > 0:
				what += " (one of: " + strings.Join(in.Options, ", ") + ")"
			}
			if in.Default != "" {
				what += "; default " + in.Default
			}
			req := "no"
			if in.Required {
				req = "yes"
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", in.Name, mdCell(what), textOr(in.Type, "text"), req)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Outputs\n\n")
	n := 0
	for _, nd := range f.Nodes {
		if nd.Type == "output" {
			n++
			fmt.Fprintf(&b, "- **%s** (%s)\n", mdCell(textOr(nd.Title, nd.ID)), textOr(nd.Format, "text"))
		}
	}
	if n == 0 {
		b.WriteString("None: the flow works by its steps' effects.\n")
	}
	return b.String()
}

func yamlLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

func mdCell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
}

// quoteShell quotes a word for a POSIX shell when it needs it.
func quoteShell(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=@:", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
