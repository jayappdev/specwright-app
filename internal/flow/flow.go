// Package flow is Flow Studio's flow model: user-designed pipelines that
// string tools together. A flow has inputs (free text, files, clipboard),
// a custom context, skill files, steps (tools, AI prompts, merges and
// transforms) connected by edges, and one or more outputs, each with a
// format (md, txt, html, csv, json) and actions (save a file, call a tool,
// copy, show).
//
// Steps read data through templates: {{inputs.name}}, {{steps.<id>}} (a
// step's output), {{steps.<id>.json.path}} (a value from JSON output),
// {{context}} and {{skills}}. Edges decide the order and which steps'
// outputs are available to a step (its ancestors).
//
// Flows are stored as JSON under <workspace>/.codegen/flows/<id>.json and
// can be exported as one portable file with their skill and context files
// embedded.
package flow

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

// Flow is one designed flow.
type Flow struct {
	Version     int    `json:"version"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Group is where the flow is listed; Tags are labels to find it (tags.go)
	Group   string   `json:"group,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Inputs  []Input  `json:"inputs"`
	Context Context  `json:"context"`
	// NoPreferences: the person's and the project's preferences are not
	// given to this flow's AI (a flow that must not depend on who runs it)
	NoPreferences bool    `json:"noPreferences,omitempty"`
	Skills        []Skill `json:"skills"`
	Nodes         []Node  `json:"nodes"`
	Edges         []Edge  `json:"edges"`
	// Triggers start the flow by themselves (a schedule…); see trigger.go
	Triggers []Trigger `json:"triggers,omitempty"`
	// Tests are saved tries of the flow with sample data (flowtests.go):
	// run with the dry run on save, in the designer and with headless -test.
	Tests []FlowTest `json:"tests,omitempty"`
	// A Chatflow's environment (see chatflow.go): variables with values,
	// and secrets by name, resolved when a chat session starts.
	Vars    []Var       `json:"vars,omitempty"`
	Secrets []SecretVar `json:"secrets,omitempty"`
	// MinutesSaved is the manual work one successful run replaces (for
	// Metrics); 0 means "estimate from the steps".
	MinutesSaved int `json:"minutesSaved,omitempty"`
	// CostLimit stops a run that uses more AI than this (costlimit.go)
	CostLimit *CostLimit `json:"costLimit,omitempty"`
	// ReviewMinutes: the time a person spends checking one run's output,
	// taken off hours saved for the net figure (Metrics)
	ReviewMinutes int       `json:"reviewMinutes,omitempty"`
	Updated       time.Time `json:"updated,omitzero"`
	// Versions: a flow saved as a new version of another (by the AI
	// designer's "improve", or by hand) names the flow it came from and its
	// number in that family (the original is 1).
	Parent   string `json:"parent,omitempty"`
	Revision int    `json:"revision,omitempty"`
	// Designed says how the flow was made, e.g. "AI designer: <request>".
	Designed string `json:"designed,omitempty"`
	// Rev identifies the file's content when the flow was loaded or saved
	// (not stored in the file): a save of an older Rev is refused, so an
	// editor never writes stale data over a change made elsewhere (an
	// agent, another window, a git checkout).
	Rev string `json:"rev,omitempty"`
	// Repairs: the file did not fit the flow format (an outside edit) and
	// was read leniently; what was changed to read it (not stored).
	Repairs []string `json:"repairs,omitempty"`
}

// StepMinutes is the manual work each kind of step is assumed to replace,
// for a flow whose owner did not set MinutesSaved (Metrics' hours saved; the
// help page shows this table).
var StepMinutes = map[string]int{
	"ai": 20, "improve": 20, // an AI step: write, analyze, improve
	"context": 15, // gather documents, code, sources
	"tool":    10, // call a system, run a command
	"merge":   5, "transform": 5, "loop": 5, "gather": 5,
	"output": 5, // produce a file or report
}

// EstimatedMinutes is MinutesSaved, or an estimate from the steps.
func (f *Flow) EstimatedMinutes() int {
	if f.MinutesSaved > 0 {
		return f.MinutesSaved
	}
	m := 0
	for _, n := range f.Nodes {
		m += StepMinutes[n.Type]
	}
	return m
}

// Input is a value the flow asks for when it runs.
type Input struct {
	Name        string   `json:"name"`  // used as {{inputs.name}}
	Label       string   `json:"label"` // shown to the user
	Type        string   `json:"type"`  // text | multiline | secret | number | boolean | date | datetime | choice | multichoice | file | files | clipboard
	Required    bool     `json:"required,omitempty"`
	Default     string   `json:"default,omitempty"`
	Files       []string `json:"files,omitempty"`   // default files (workspace paths)
	Options     []string `json:"options,omitempty"` // for choice and multichoice
	Accept      string   `json:"accept,omitempty"`  // for file inputs, e.g. ".pdf,image/*"
	Description string   `json:"description,omitempty"`
	// Secret inputs only: where the value comes from (see SecretSources).
	// The flow file keeps only where to look, never the value.
	Source   string       `json:"source,omitempty"`
	Keychain *KeychainRef `json:"keychain,omitempty"` // source keychain / auto
	Env      string       `json:"env,omitempty"`      // source env / auto: the environment variable
}

// SecretSources: where a secret input's value comes from.
//
//	ask       typed in the run form, masked (the default)
//	keychain  read from the system keychain when the run starts
//	env       read from an environment variable (CI, headless runs)
//	auto      keychain, then the environment variable, else the run form
//	prompt    asked in a dialog once the run has started (scheduled and
//	          headless runs ask when they get there)
var SecretSources = []string{"ask", "keychain", "env", "auto", "prompt"}

// DefaultKeychainService is the keychain service of Flow Studio's entries:
// the app's name before it was renamed, kept so saved entries are found.
const DefaultKeychainService = "SpecWright"

// KeychainRef names a keychain entry: a password stored under a service
// and account (Kind "generic", the default), or an internet password stored
// for a server (Kind "internet", macOS; Service is the server, e.g.
// github.com).
type KeychainRef struct {
	Service string `json:"service,omitempty"`
	Account string `json:"account,omitempty"`
	Kind    string `json:"kind,omitempty"` // generic | internet
}

// Normalized fills in the defaults: Flow Studio's service, and account as
// the account when none is given.
func (r KeychainRef) Normalized(account string) KeychainRef {
	r.Service, r.Account, r.Kind = strings.TrimSpace(r.Service), strings.TrimSpace(r.Account), strings.TrimSpace(r.Kind)
	if r.Service == "" {
		r.Service = DefaultKeychainService
	}
	if r.Account == "" {
		r.Account = account
	}
	if r.Kind != "internet" {
		r.Kind = ""
	}
	return r
}

// Describe names the entry for people.
func (r KeychainRef) Describe() string {
	if r.Kind == "internet" {
		return "Keychain internet password · " + r.Service + " / " + r.Account
	}
	return "Keychain · " + r.Service + " / " + r.Account
}

// KeychainFor is the keychain entry of a secret input.
func (in Input) KeychainFor() KeychainRef {
	var r KeychainRef
	if in.Keychain != nil {
		r = *in.Keychain
	}
	return r.Normalized(in.Name)
}

// SecretSource is a secret input's source (default: ask).
func (in Input) SecretSource() string {
	if in.Source == "" {
		return "ask"
	}
	return in.Source
}

// EnvRE is a valid environment variable name.
var EnvRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// PasswordParamRE: a tool parameter that most likely takes a password.
var PasswordParamRE = regexp.MustCompile(`(?i)(pass(word|wd|phrase)?|secret|token|api[_-]?key|private[_-]?key|credential|auth)`)

// builtinSecretNames: built-in tool parameters that match PasswordParamRE
// but never hold a password: the name of a secret (auth_secret), or how it
// is sent (auth_scheme). A flow writes them as plain text.
var builtinSecretNames = map[string]bool{"auth_secret": true, "auth_scheme": true, "token_secret": true, "webhook_secret": true}

// Context is text and files every AI step and tool in the flow is given.
type Context struct {
	Text  string   `json:"text,omitempty"`
	Files []string `json:"files,omitempty"` // workspace paths
}

// Skill is a skill file the flow follows: a project or corporate library,
// or a file attached to the flow.
type Skill struct {
	Path string `json:"path"`           // workspace path of the SKILL.md / .md file
	Name string `json:"name,omitempty"` // display name
	// Mode: "" (always: read it before answering) or "demand" (only its
	// name and description are listed; the AI reads it when it needs it).
	Mode string `json:"mode,omitempty"`
	// Version: a saved version of a project skill (Library › Skills) to use
	// instead of its folder's; "" = the current one.
	Version string `json:"version,omitempty"`
}

// Node is one step on the canvas.
type Node struct {
	ID    string  `json:"id"`
	Type  string  `json:"type"` // start | tool | ai | improve | context | merge | transform | loop | gather | decision | filter | aggregate | output | chat
	Title string  `json:"title,omitempty"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Note  string  `json:"note,omitempty"`
	// Review pauses the run after this step so the user can accept,
	// iterate or stop.
	Review bool `json:"review,omitempty"`
	// Publish makes the step's result a dataset dashboards can show
	// (publish.go); nil: it is not published.
	Publish *Publish `json:"publish,omitempty"`
	// What happens when the step fails (tool, ai, context and an AI
	// decision; see retry.go): Retries runs it again up to this many times,
	// waiting RetryDelay seconds before the first retry and twice as long
	// before each one after it. OnError "continue" then lets the run go on
	// with ErrorOutput (a template; {{error}} is the error) as the step's
	// result instead of stopping the steps after it.
	Retries     int    `json:"retries,omitempty"`
	RetryDelay  int    `json:"retryDelay,omitempty"`
	OnError     string `json:"onError,omitempty"`
	ErrorOutput string `json:"errorOutput,omitempty"`

	// tool
	Tool string            `json:"tool,omitempty"`
	Args map[string]string `json:"args,omitempty"` // parameter → template
	// Connector: the step runs a connector (Knowledge › Connectors) of
	// Tool: its fixed configuration overrides Args, and its own credentials
	// are used (two connectors of one tool reach different databases)
	Connector string `json:"connector,omitempty"`
	// Instruction is a free-form request ("the 10 customers with the most
	// orders last month"): when set, the agent investigates the project and
	// fills the arguments that Args leaves empty, then the tool runs.
	Instruction string `json:"instruction,omitempty"`

	// ai
	Prompt string `json:"prompt,omitempty"`
	Model  string `json:"model,omitempty"`
	// Instructions and Skills shape what this AI step answers (ai, improve,
	// an AI decision or transform, a tool step whose arguments the AI
	// fills): its own guidance (variables allowed) and skill files, added
	// to the flow's context and skills. FlowSkillsOff leaves the flow's
	// skills out for this step.
	Instructions  string  `json:"instructions,omitempty"`
	Skills        []Skill `json:"skills,omitempty"`
	FlowSkillsOff bool    `json:"flowSkillsOff,omitempty"`
	// OutputSchema is the JSON an AI step is expected to reply with: the
	// designer shows it to the steps after it, and the agent is asked to
	// reply in that shape (the only shape metadata the AI is sent).
	OutputSchema *Schema `json:"outputSchema,omitempty"`
	// PerItem: the AI step answers each item of its input (split as a
	// loop splits: Split, Field, Max) on its own, BatchSize items to a
	// prompt, instead of starting one AI call per item in a Loop. Its
	// result is a JSON array of {"item", "answer"} (see batch.go).
	PerItem   bool `json:"perItem,omitempty"`
	BatchSize int  `json:"batchSize,omitempty"`

	// improve (see improve.go; Prompt, Model and OutputSchema as for ai,
	// ContinueOnError: keep the last result when it never gets there)
	Pair    string `json:"pair,omitempty"`    // before | after: the tool step it runs with
	Goal    string `json:"goal,omitempty"`    // when the result is good enough
	Rounds  int    `json:"rounds,omitempty"`  // at most this many rounds (0: DefaultImproveRounds)
	Approve string `json:"approve,omitempty"` // none | done | each: when a person confirms

	// context (see context.go; Goal: what the context is for)
	Sources  []CtxSource `json:"sources,omitempty"`
	Budget   int         `json:"budget,omitempty"`   // tokens (0: DefaultCtxBudget)
	Condense bool        `json:"condense,omitempty"` // an AI pass condenses the pack for the purpose

	// merge
	Mode      string `json:"mode,omitempty"`      // concat | json-object | json-array | template
	Separator string `json:"separator,omitempty"` // concat
	Template  string `json:"template,omitempty"`  // template merge, transform template, output content

	// transform
	Op      string `json:"op,omitempty"`      // see Ops
	Expr    string `json:"expr,omitempty"`    // path, pattern, …
	Replace string `json:"replace,omitempty"` // regex-replace
	Source  string `json:"source,omitempty"`  // template for the input (default: the upstream output)

	// loop (Source and Expr are shared with transform; see loop.go)
	Split  string `json:"split,omitempty"`  // auto | lines | json | csv | regex
	Filter string `json:"filter,omitempty"` // keep items matching this pattern
	// Field: for JSON input, the path of the list ("stocks", "data.items");
	// empty: the object's only field, or its only list
	Field           string `json:"field,omitempty"`
	Max             int    `json:"max,omitempty"`    // at most this many items (0 = MaxLoopItems)
	Unique          bool   `json:"unique,omitempty"` // drop repeated items
	ContinueOnError bool   `json:"continueOnError,omitempty"`
	// Parallel: how many items the loop runs at once (0 or 1: one at a
	// time; at most MaxParallel); see parallel.go
	Parallel int `json:"parallel,omitempty"`
	// gather uses Mode (GatherModes), Separator and Template

	// decision: the paths out of it (Mode: first | all); see rows.go
	Branches []Branch `json:"branches,omitempty"`
	// Decide "ai": the AI chooses the path (Prompt: the question; Model;
	// Confidence: below it the step is unsure, Unsure: ask | else |
	// accept); see decide_ai.go
	Decide     string `json:"decide,omitempty"`
	Confidence int    `json:"confidence,omitempty"`
	Unsure     string `json:"unsure,omitempty"`
	// filter: the rows to keep (Mode: keep | drop; Unique, Max, OrderBy);
	// filter and aggregate read their rows as Split (RowFormats)
	Cond *Cond `json:"cond,omitempty"`
	// aggregate (Mode: group | window; Max)
	GroupBy  []string  `json:"groupBy,omitempty"`
	Measures []Measure `json:"measures,omitempty"`
	OrderBy  []string  `json:"orderBy,omitempty"` // "field" or "-field" (descending)

	// chat (see chatflow.go; Instructions and Model as for ai): questions
	// shown on an empty session, and a cost limit per session (USD; 0: the
	// project's budget)
	Starters  []string `json:"starters,omitempty"`
	CostLimit float64  `json:"costLimit,omitempty"`

	// output
	Format  string   `json:"format,omitempty"` // md | txt | html | csv | json
	Actions []Action `json:"actions,omitempty"`
}

// Action is something an output does with its content.
type Action struct {
	Type string            `json:"type"`           // save | tool | clipboard | show
	Path string            `json:"path,omitempty"` // save: workspace path template, e.g. out/{{inputs.ticket}}.md
	Tool string            `json:"tool,omitempty"` // tool: name
	Args map[string]string `json:"args,omitempty"` // tool: parameter → template ({{output}} is the content)
}

// Edge connects one step's output to another step.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Branch is, for a connection out of a Decision step, the branch it
	// belongs to (a Branch id, or "else"): it is followed only when the
	// decision takes that branch.
	Branch string `json:"branch,omitempty"`
}

// NodeTypes, transform operations, merge modes and output formats.
var (
	NodeTypes   = []string{"start", "tool", "ai", "improve", "context", "merge", "transform", "loop", "gather", "decision", "filter", "aggregate", "output", "chat"}
	MergeModes  = []string{"concat", "json-object", "json-array", "template"}
	Formats     = []string{"md", "txt", "html", "csv", "json"}
	InputTypes  = []string{"text", "multiline", "secret", "number", "boolean", "date", "datetime", "choice", "multichoice", "file", "files", "clipboard"}
	ActionTypes = []string{"save", "tool", "clipboard", "show"}
)

// IDRE is a valid flow id (file name) and InputRE a valid input name.
var (
	IDRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)
	InputRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,39}$`)
	nodeRE  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,39}$`)
)

// New returns an empty flow with a start node.
func New(id, name string) *Flow {
	return &Flow{Version: 1, ID: id, Name: name, Inputs: []Input{}, Skills: []Skill{},
		Nodes: []Node{{ID: "start", Type: "start", Title: "Inputs", X: 40, Y: 120}}, Edges: []Edge{}}
}

// Slug turns a name into an id.
func Slug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	if s == "" {
		s = "flow"
	}
	return s
}

// Node looks a step up by id.
func (f *Flow) Node(id string) *Node {
	for i := range f.Nodes {
		if f.Nodes[i].ID == id {
			return &f.Nodes[i]
		}
	}
	return nil
}

// Parents returns the ids of the steps that feed id, in edge order.
func (f *Flow) Parents(id string) []string {
	var out []string
	for _, e := range f.Edges {
		if e.To == id {
			out = append(out, e.From)
		}
	}
	return out
}

// Ancestors returns every step upstream of id.
func (f *Flow) Ancestors(id string) map[string]bool {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(n string) {
		for _, p := range f.Parents(n) {
			if !seen[p] {
				seen[p] = true
				walk(p)
			}
		}
	}
	walk(id)
	return seen
}

// Order returns the steps in run order (a topological sort, stable by
// position), or an error naming a cycle.
func (f *Flow) Order() ([]string, error) {
	in := map[string]int{}
	for _, n := range f.Nodes {
		in[n.ID] = 0
	}
	for _, e := range f.Edges {
		in[e.To]++
	}
	var ready []string
	for _, n := range f.Nodes {
		if in[n.ID] == 0 {
			ready = append(ready, n.ID)
		}
	}
	pos := func(id string) (float64, float64) {
		if n := f.Node(id); n != nil {
			return n.X, n.Y
		}
		return 0, 0
	}
	var out []string
	for len(ready) > 0 {
		sort.SliceStable(ready, func(i, j int) bool {
			xi, yi := pos(ready[i])
			xj, yj := pos(ready[j])
			if xi != xj {
				return xi < xj
			}
			return yi < yj
		})
		n := ready[0]
		ready = ready[1:]
		out = append(out, n)
		for _, e := range f.Edges {
			if e.From == n {
				if in[e.To]--; in[e.To] == 0 {
					ready = append(ready, e.To)
				}
			}
		}
	}
	if len(out) != len(f.Nodes) {
		var stuck []string
		for _, n := range f.Nodes {
			if in[n.ID] > 0 {
				stuck = append(stuck, n.ID)
			}
		}
		return out, fmt.Errorf("the flow has a loop through %s", strings.Join(stuck, ", "))
	}
	return out, nil
}

// --- validation -------------------------------------------------------------

// Issue is one problem found by Validate.
type Issue struct {
	Node    string `json:"node,omitempty"` // step id, or "" for the flow
	Level   string `json:"level"`          // error | warning
	Message string `json:"message"`
}

// ToolInfo is what Validate needs to know about an available tool.
type ToolInfo struct {
	Name   string
	Params []ToolParam
	Output *Schema // the shape of what it prints, when declared
	// OutputBy: the shape when an argument has a value (format → json → shape)
	OutputBy map[string]map[string]*Schema
}

// ToolParam is one parameter of a tool.
type ToolParam struct {
	Name     string
	Required bool
}

var varRE = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// onlyInputRE is a template that is exactly one input: {{inputs.name}}.
var onlyInputRE = regexp.MustCompile(`^\s*\{\{\s*inputs\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}\s*$`)

// Vars lists the template variables in s.
func Vars(s string) []string {
	var out []string
	for _, m := range varRE.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

// Validate checks a flow against the available tools. Errors stop a run;
// warnings are advice.
func Validate(f *Flow, tools []ToolInfo) []Issue {
	c := &validator{f: f, tools: tools}
	c.add = func(node, level, format string, a ...any) {
		c.is = append(c.is, Issue{Node: node, Level: level, Message: fmt.Sprintf(format, a...)})
	}
	f.checkTriggers(c.add)
	f.CostLimit.check(c.add)
	if strings.TrimSpace(f.Name) == "" {
		c.add("", "error", "Give the flow a name.")
	}
	c.checkInputs()
	c.chatFilled = map[string]bool{} // steps after a Chat step: the chat's AI fills their empty fields
	if ch := f.ChatNode(); ch != nil {
		c.chatFilled = f.descendants(ch.ID)
	}
	c.toolByName = map[string]ToolInfo{}
	for _, t := range tools {
		c.toolByName[t.Name] = t
	}
	c.checkSteps()
	f.checkChat(c.add)
	c.checkEdges()
	if _, err := f.Order(); err != nil {
		c.add("", "error", "%s. Remove one of its connections.", strings.ToUpper(err.Error()[:1])+err.Error()[1:])
	}
	var loopIssues []Issue
	c.loops, loopIssues = f.Loops()
	c.is = append(c.is, loopIssues...)
	// templates may only use inputs, context, skills and upstream steps
	c.names, _ = f.StepNames()
	c.checkShapes()
	for _, n := range f.Nodes {
		c.checkNode(n)
	}
	c.checkTests()
	c.is = append(c.is, secretIssues(f)...)
	return c.is
}

// validator is one run of Validate: the flow, what it found so far, and
// what the checks of each step look up.
type validator struct {
	f          *Flow
	tools      []ToolInfo
	is         []Issue
	add        func(node, level, format string, a ...any)
	inputs     map[string]bool     // the flow's input names
	ids        map[string]bool     // its step ids
	chatFilled map[string]bool     // steps whose empty fields a Chat step's AI fills
	toolByName map[string]ToolInfo // the tools available
	loops      LoopInfo            // the loops each step runs inside
	names      map[string]string   // step titles and tool names → ids
}

// checkInputs: the Inputs step's fields: names, types, choices, dates and
// secrets.
func (c *validator) checkInputs() {
	f, add := c.f, c.add
	c.inputs = map[string]bool{}
	for _, in := range f.Inputs {
		switch {
		case !InputRE.MatchString(in.Name):
			add("start", "error", "Input %q: use letters, digits and _ (it becomes {{inputs.name}}).", in.Name)
		case c.inputs[in.Name]:
			add("start", "error", "Two inputs are called %q.", in.Name)
		}
		c.inputs[in.Name] = true
		if !slices.Contains(InputTypes, in.Type) {
			add("start", "error", "Input %q has an unknown type %q.", in.Name, in.Type)
		}
		if (in.Type == "choice" || in.Type == "multichoice") && len(in.Options) == 0 {
			add("start", "error", "Input %q is a choice but has no options.", in.Name)
		}
		if in.Type == "date" || in.Type == "datetime" {
			if _, err := DateInput(in.Type, in.Default, time.Now()); err != nil {
				add("start", "error", "Input %q: the default value %v.", in.Name, err)
			}
		}
		if in.Type == "secret" {
			if in.Default != "" {
				add("start", "error", "Input %q is a secret: remove its default value, which would be saved in the flow file.", in.Name)
			}
			src := in.SecretSource()
			if !slices.Contains(SecretSources, src) {
				add("start", "error", "Secret %q: unknown source %q (use one of: %s).", in.Name, src, strings.Join(SecretSources, ", "))
			}
			if (src == "env" || (src == "auto" && in.Env != "")) && !EnvRE.MatchString(in.Env) {
				add("start", "error", "Secret %q reads an environment variable: give a valid name (letters, digits and _), e.g. %s.", in.Name, strings.ToUpper(in.Name))
			}
			if k := in.Keychain; k != nil && k.Kind == "internet" && strings.TrimSpace(k.Service) == "" {
				add("start", "error", "Secret %q reads a Keychain internet password: name the server (e.g. github.com).", in.Name)
			}
		}
	}
}

// checkSteps: step ids and types, one Inputs step, and an output.
func (c *validator) checkSteps() {
	f, add := c.f, c.add
	c.ids = map[string]bool{}
	starts, outputs := 0, 0
	for _, n := range f.Nodes {
		if !nodeRE.MatchString(n.ID) {
			add(n.ID, "error", "Step id %q is not valid.", n.ID)
		}
		if c.ids[n.ID] {
			add(n.ID, "error", "Two steps have the id %q.", n.ID)
		}
		c.ids[n.ID] = true
		switch n.Type {
		case "start":
			starts++
		case "output":
			outputs++
		}
		if !slices.Contains(NodeTypes, n.Type) {
			add(n.ID, "error", "Unknown step type %q.", n.Type)
		}
	}
	if starts != 1 {
		add("", "error", "A flow needs exactly one Inputs step.")
	}
	if outputs == 0 && !f.IsChatflow() { // a Chatflow's answers are its output
		add("", "warning", "Add an output so the flow produces something.")
	}
}

// checkEdges: connections between steps that exist, in the right direction.
func (c *validator) checkEdges() {
	f, add := c.f, c.add
	for _, e := range f.Edges {
		if !c.ids[e.From] || !c.ids[e.To] {
			add("", "error", "A connection points at a step that no longer exists (%s → %s).", e.From, e.To)
		}
		if e.From == e.To {
			add(e.From, "error", "A step cannot feed itself.")
		}
		if n := f.Node(e.To); n != nil && n.Type == "start" {
			add("start", "error", "Nothing can feed the Inputs step.")
		}
		if n := f.Node(e.From); n != nil && n.Type == "output" {
			add(e.From, "error", "An output is the end of a path; it cannot feed another step.")
		}
	}
}

// checkShapes: the fields the flow uses, against the shapes worked out
// for it.
func (c *validator) checkShapes() {
	f, tools := c.f, c.tools
	toolOut, toolsBy := map[string]*Schema{}, map[string]map[string]map[string]*Schema{}
	for _, t := range tools {
		if t.Output != nil {
			toolOut[t.Name] = t.Output
		}
		if t.OutputBy != nil {
			toolsBy[t.Name] = t.OutputBy
		}
	}
	c.is = append(c.is, f.checkPaths(f.Shapes(ShapeHints{Tools: toolOut, ToolsBy: toolsBy}))...)
}

// byID: steps are referred to by id; which id a title or tool name means.
func (c *validator) byID(head string) string {
	if id := c.names[head]; id != "" {
		return fmt.Sprintf(" Steps are referred to by their id: use %q (the id of %s).", id, label(*c.f.Node(id)))
	}
	return ""
}

// checkVars: a template uses only what the step can see: inputs, context,
// skills, the steps before it, and in loops and JSON templates what those
// give.
func (c *validator) checkVars(n Node, what, tpl string) {
	f, add := c.f, c.add
	anc := f.Ancestors(n.ID)
	for _, v := range Vars(tpl) {
		head, rest, _ := strings.Cut(v, ".")
		if e, ok := strings.CutPrefix(v, "#each "); ok { // {{#each this.lines}}: check its list
			v = strings.TrimSpace(e)
			head, rest, _ = strings.Cut(v, ".")
		}
		if store, ok := refHead(head); ok {
			switch {
			case !RefNameRE.MatchString(rest):
				add(n.ID, "error", "%s uses {{%s}}: name the %s after the dot (letters, digits, _ . -).", what, v, map[bool]string{true: "variable", false: "secret"}[store == RefEnv])
			case store == RefEnv && !f.hasVar(rest):
				add(n.ID, "warning", "%s uses {{%s}}, which is not one of this flow's variables: it is read from the environment the app runs in (empty when it is not set).", what, v)
			}
			continue
		}
		switch head {
		case "inputs":
			name, _, _ := strings.Cut(rest, ".")
			if !c.inputs[name] {
				add(n.ID, "error", "%s uses {{%s}}, but there is no input called %q.", what, v, name)
			}
		case "steps":
			sid, _, _ := strings.Cut(rest, ".")
			if !c.ids[sid] {
				add(n.ID, "error", "%s uses {{%s}}, but there is no step %q.", what, v, sid)
			} else if !anc[sid] {
				add(n.ID, "error", "%s uses {{%s}}, but %q does not run before this step. Connect it first.", what, v, sid)
			}
		case "context", "skills", "input", "input_file", "output", "flow", "date", "now":
		case "chat": // a Chatflow's tool: what the chat passes on, and its last query's rows
			if rest != "message" && rest != "result" {
				add(n.ID, "warning", "%s uses {{%s}}: a chat gives {{chat.message}} and {{chat.result}}.", what, v)
			}
		case "this", "this_index", "parent", "root":
			if head == "this" && (n.Type == "decision" || n.Type == "filter" || n.Type == "aggregate") {
				break // {{this.<path>}}: the data being compared
			}
			if n.Type != "transform" || n.Op != "json-template" {
				add(n.ID, "warning", "%s uses {{%s}}, which only means something in a JSON → JSON (template) step.", what, v)
			}
		case "item", "item_index", "item_count":
			if len(c.loops.Stack[n.ID]) == 0 && n.Type != "loop" && n.Type != "gather" {
				add(n.ID, "warning", "%s uses {{%s}}, but it is not inside a loop.", what, v)
			}
		default:
			if IsLoopField(rest) { // {{<loop id>.item}}: a loop this step runs inside
				ln := f.Node(head)
				switch {
				case ln == nil:
					add(n.ID, "error", "%s uses {{%s}}, but there is no step with the id %q.%s", what, v, head, c.byID(head))
				case ln.Type != "loop":
					add(n.ID, "error", "%s uses {{%s}}, but %s is not a Loop step.", what, v, label(*ln))
				case !slices.Contains(c.loops.Stack[n.ID], head):
					add(n.ID, "error", "%s uses {{%s}}, but it does not run inside the loop %s (only the steps between it and its Gather do).", what, v, label(*ln))
				}
				break
			}
			if !IsStepField(rest) {
				add(n.ID, "warning", "%s uses {{%s}}, which is not a known variable.", what, v)
				break
			}
			switch {
			case !c.ids[head]:
				add(n.ID, "error", "%s uses {{%s}}, but there is no step with the id %q.%s", what, v, head, c.byID(head))
			case head == n.ID:
				add(n.ID, "error", "%s uses {{%s}}: a step cannot read its own output.", what, v)
			case !anc[head]:
				add(n.ID, "error", "%s uses {{%s}}, but %q does not run before this step. Connect it first.", what, v, head)
			}
		}
	}
}

// checkNode: one step's own checks, by its type.
func (c *validator) checkNode(n Node) {
	f, add := c.f, c.add
	parents := f.Parents(n.ID)
	if n.Type != "start" && len(parents) == 0 {
		add(n.ID, "warning", "%s is not connected to anything before it.", label(n))
	}
	switch n.Type {
	case "tool":
		c.checkToolStep(n, parents)
	case "ai":
		if strings.TrimSpace(n.Prompt) == "" {
			add(n.ID, "error", "%s needs a prompt.", label(n))
		}
		c.checkVars(n, label(n), n.Prompt)
		c.checkPerItem(n)
	case "improve":
		f.checkImprove(n, add)
		c.checkVars(n, label(n), n.Prompt)
		c.checkVars(n, label(n)+" › done when", n.Goal)
	case "context":
		c.checkContextStep(n, parents)
	case "merge":
		c.checkMergeStep(n, parents)
	case "transform":
		c.checkTransformStep(n, parents)
	case "loop":
		c.checkLoopStep(n, parents)
	case "gather":
		c.checkGatherStep(n, parents)
	case "decision":
		c.checkDecisionStep(n, parents)
	case "filter":
		c.checkFilterStep(n, parents)
	case "aggregate":
		c.checkAggregateStep(n, parents)
	case "output":
		c.checkOutputStep(n, parents)
	}
	c.checkOnError(n)
	c.checkParallel(n)
	c.checkPublish(n)
}

// checkToolStep: a Tool step: its tool, its required parameters, and that it uses what comes before it.
func (c *validator) checkToolStep(n Node, parents []string) {
	f, add := c.f, c.add
	t, ok := c.toolByName[n.Tool]
	if n.Tool == "" {
		add(n.ID, "error", "Choose a tool for %s.", label(n))
	} else if !ok {
		add(n.ID, "error", "The tool %q is not available in this project.", n.Tool)
	} else if strings.TrimSpace(n.Instruction) == "" {
		for _, p := range t.Params {
			// in a Chatflow's tools, the chat's AI fills the fields left empty
			if p.Required && strings.TrimSpace(n.Args[p.Name]) == "" && !c.chatFilled[n.ID] {
				add(n.ID, "error", "%s: the required parameter %q is empty (fill it in, or describe the step and let AI build it).", label(n), p.Name)
			}
			// only an optional input with no default fills it: empty when the input is left empty
			if m := onlyInputRE.FindStringSubmatch(n.Args[p.Name]); p.Required && m != nil {
				for _, in := range f.Inputs {
					if in.Name == m[1] && !in.Required && strings.TrimSpace(in.Default) == "" && len(in.Files) == 0 && in.Type != "secret" {
						add(n.ID, "warning", "%s: the required parameter %q comes from the input %q, which is optional and has no default, so the step fails when it is left empty. Give the input a default or make it required.", label(n), p.Name, in.Name)
					}
				}
			}
		}
	}
	c.checkVars(n, label(n)+" › request", n.Instruction)
	for k, v := range n.Args {
		c.checkVars(n, label(n)+" › "+k, v)
	}
	// (a step after the Chat step gets the chat's message: it need not use it)
	if work := nonStart(f, parents); len(work) > 0 && strings.TrimSpace(n.Instruction) == "" && !UsesUpstream(n, f) && !fedByChat(f, parents) {
		first := titles(f, work[:1])[0]
		add(n.ID, "warning", "None of %s's fields use the result of %s. It is still piped in, which only helps tools that read piped data. To use it in a field, click “← %s” next to that field, or describe the step and let AI fill the fields.",
			label(n), strings.Join(titles(f, work), " and "), first)
	}
}

// checkContextStep: a Context step: its sources and purpose.
func (c *validator) checkContextStep(n Node, parents []string) {
	c.f.checkContext(n, parents, c.add)
	c.checkVars(n, label(n)+" › purpose", n.Goal)
	for _, s := range n.Sources {
		c.checkVars(n, label(n)+" › "+CtxLabel(s), strings.Join(s.Paths, " ")+" "+s.Text+" "+s.Query+" "+s.URL)
	}
}

// checkMergeStep: a Merge step: how it merges, and what.
func (c *validator) checkMergeStep(n Node, parents []string) {
	add := c.add
	if !slices.Contains(MergeModes, n.Mode) {
		add(n.ID, "error", "%s: choose how to merge.", label(n))
	}
	if len(parents) < 2 {
		add(n.ID, "warning", "%s merges fewer than two steps.", label(n))
	}
	c.checkVars(n, label(n), n.Template)
}

// checkTransformStep: a transformation step: its operation and its fields.
func (c *validator) checkTransformStep(n Node, parents []string) {
	add := c.add
	op, ok := Ops[n.Op]
	if !ok {
		add(n.ID, "error", "%s: choose a transformation.", label(n))
	} else if op.check == nil {
	} else if err := op.check(n); err != nil {
		add(n.ID, "error", "%s: %v", label(n), err)
	}
	if tpl := n.Template; op.Data { // a query is not a template: {{…}} in it is text
		c.checkVars(n, label(n), n.Source+" "+n.Expr)
	} else {
		c.checkVars(n, label(n), n.Source+" "+tpl+" "+n.Expr)
	}
}

// checkLoopStep: a Loop step: how it splits its list, and where the list comes from.
func (c *validator) checkLoopStep(n Node, parents []string) {
	add := c.add
	if !slices.Contains(SplitModes, firstNonEmptyStr(n.Split, "auto")) {
		add(n.ID, "error", "%s: choose how to split the list.", label(n))
	}
	if n.Split == "regex" {
		if _, err := regexp.Compile(n.Expr); err != nil || n.Expr == "" {
			add(n.ID, "error", "%s: the pattern is not a valid regular expression.", label(n))
		}
	}
	if n.Filter != "" {
		if _, err := regexp.Compile(n.Filter); err != nil {
			add(n.ID, "error", "%s: the filter is not a valid regular expression.", label(n))
		}
	}
	if len(parents) == 0 && strings.TrimSpace(n.Source) == "" {
		add(n.ID, "error", "%s: connect the step whose output is the list, or set the list.", label(n))
	}
	c.checkVars(n, label(n), n.Source)
}

// checkGatherStep: a Gather step: how it gathers the loop's items.
func (c *validator) checkGatherStep(n Node, parents []string) {
	add := c.add
	if !slices.Contains(GatherModes, firstNonEmptyStr(n.Mode, "concat")) {
		add(n.ID, "error", "%s: choose how to gather.", label(n))
	}
	if n.Mode == "template" && strings.TrimSpace(n.Template) == "" {
		add(n.ID, "error", "%s: write the template for each item.", label(n))
	}
	c.checkVars(n, label(n), n.Template)
}

// checkDecisionStep: a Decision step: its paths, their conditions and connections.
func (c *validator) checkDecisionStep(n Node, parents []string) {
	f, add := c.f, c.add
	if !slices.Contains(DecisionModes, firstNonEmptyStr(n.Mode, "first")) {
		add(n.ID, "error", "%s: choose whether to take the first matching path or every one.", label(n))
	}
	if len(n.Branches) == 0 {
		add(n.ID, "error", "%s: add a path (a condition and where it leads).", label(n))
	}
	bids := map[string]bool{ElseBranch: true}
	for _, b := range n.Branches {
		name := firstNonEmptyStr(b.Label, b.ID)
		switch {
		case b.ID == "" || b.ID == ElseBranch:
			add(n.ID, "error", "%s: the path %q needs an id other than %q.", label(n), name, ElseBranch)
		case bids[b.ID]:
			add(n.ID, "error", "%s: two paths have the id %q.", label(n), b.ID)
		}
		bids[b.ID] = true
		if AIDecides(n) { // the AI chooses: no conditions
			continue
		}
		if err := b.When.Check(); err != nil {
			add(n.ID, "error", "%s › %s: %v", label(n), name, err)
		}
		for _, t := range b.When.Templates() {
			c.checkVars(n, label(n)+" › "+name, t)
		}
	}
	used := map[string]bool{}
	for _, e := range f.Edges {
		if e.From != n.ID {
			continue
		}
		switch {
		case e.Branch == "":
			add(n.ID, "warning", "%s: the connection to %s is not on a path, so it always runs. Click it to choose its path.", label(n), titles(f, []string{e.To})[0])
		case !bids[e.Branch]:
			add(n.ID, "error", "%s: the connection to %s is on a path that no longer exists (%s). Click it to choose a path.", label(n), titles(f, []string{e.To})[0], e.Branch)
		}
		used[e.Branch] = true
	}
	for _, b := range n.Branches {
		if b.ID != "" && !used[b.ID] {
			add(n.ID, "warning", "%s: nothing is connected to the path %q, so nothing runs when it is taken.", label(n), firstNonEmptyStr(b.Label, b.ID))
		}
	}
	c.checkVars(n, label(n), n.Source)
	if AIDecides(n) {
		f.checkAIDecision(n, add)
		c.checkVars(n, label(n)+" › question", n.Prompt)
	}
}

// checkFilterStep: a Filter step: keep or drop, the row format and the condition.
func (c *validator) checkFilterStep(n Node, parents []string) {
	add := c.add
	if !slices.Contains(FilterModes, firstNonEmptyStr(n.Mode, "keep")) {
		add(n.ID, "error", "%s: choose whether to keep or drop the matching rows.", label(n))
	}
	if !slices.Contains(RowFormats, firstNonEmptyStr(n.Split, "auto")) {
		add(n.ID, "error", "%s: unknown row format %q.", label(n), n.Split)
	}
	if err := n.Cond.Check(); err != nil {
		add(n.ID, "error", "%s: %v", label(n), err)
	}
	for _, t := range append(n.Cond.Templates(), n.Source) {
		c.checkVars(n, label(n), t)
	}
}

// checkAggregateStep: an Aggregate step: its measures and the row format.
func (c *validator) checkAggregateStep(n Node, parents []string) {
	add := c.add
	if err := CheckAggregate(n); err != nil {
		add(n.ID, "error", "%s: %v", label(n), err)
	}
	if !slices.Contains(RowFormats, firstNonEmptyStr(n.Split, "auto")) {
		add(n.ID, "error", "%s: unknown row format %q.", label(n), n.Split)
	}
	if n.Mode == "window" {
		for _, m := range n.Measures {
			if (m.Fn == "rank" || m.Fn == "dense_rank" || m.Fn == "lag" || m.Fn == "lead" || strings.HasPrefix(m.Fn, "running_")) && len(n.OrderBy) == 0 {
				add(n.ID, "warning", "%s: %s follows the rows' order; set “Order by” to choose it.", label(n), measureName(m))
			}
		}
	}
	c.checkVars(n, label(n), n.Source)
}

// checkOutputStep: an Output step: its format and its actions.
func (c *validator) checkOutputStep(n Node, parents []string) {
	add := c.add
	if !slices.Contains(Formats, n.Format) {
		add(n.ID, "error", "%s: choose a format (md, txt, html, csv or json).", label(n))
	}
	c.checkVars(n, label(n), n.Template)
	for _, a := range n.Actions {
		switch a.Type {
		case "save":
			if strings.TrimSpace(a.Path) == "" {
				add(n.ID, "error", "%s: the save action needs a file path.", label(n))
			} else if p := a.Path; filepath.IsAbs(p) || strings.Contains(p, "..") {
				add(n.ID, "error", "%s: save inside the project (a relative path without ..).", label(n))
			}
			c.checkVars(n, label(n)+" › save", a.Path)
		case "tool":
			if _, ok := c.toolByName[a.Tool]; !ok {
				add(n.ID, "error", "%s: the tool %q is not available.", label(n), a.Tool)
			}
			for k, v := range a.Args {
				c.checkVars(n, label(n)+" › "+a.Tool+" › "+k, v)
			}
		case "clipboard", "show":
		default:
			add(n.ID, "error", "%s: unknown action %q.", label(n), a.Type)
		}
	}
}

// secretIssues warns where a secret could leak: into an AI prompt (it is
// sent to the model), or a password typed into a tool's arguments (it is
// saved in the flow file).
func secretIssues(f *Flow) []Issue {
	var is []Issue
	secret := map[string]bool{}
	for _, in := range f.Inputs {
		if in.Type == "secret" {
			secret[in.Name] = true
		}
	}
	secretVar := map[string]bool{} // a Chatflow's secrets, read as {{env.NAME}}
	for _, s := range f.Secrets {
		secretVar[s.Name] = true
	}
	uses := func(tpl string) string {
		for _, m := range varRE.FindAllStringSubmatch(tpl, -1) {
			h, r, ok := strings.Cut(strings.TrimSpace(m[1]), ".")
			if !ok {
				continue
			}
			if h == "inputs" && secret[strings.SplitN(r, ".", 2)[0]] {
				return strings.SplitN(r, ".", 2)[0]
			}
			if store, isRef := refHead(h); isRef && (store != RefEnv || secretVar[r]) {
				return store + "." + r
			}
		}
		return ""
	}
	for _, n := range f.Nodes {
		switch n.Type {
		case "ai", "improve":
			if s := uses(n.Prompt + " " + n.Goal); s != "" {
				is = append(is, Issue{Node: n.ID, Level: "warning", Message: fmt.Sprintf("%s sends the secret %q to the AI model. Give secrets to tools instead.", label(n), s)})
			}
		case "tool":
			if s := uses(n.Instruction); s != "" {
				ref := "{{inputs." + s + "}}"
				if strings.Contains(s, ".") {
					ref = "{{" + s + "}}"
				}
				is = append(is, Issue{Node: n.ID, Level: "warning", Message: fmt.Sprintf("%s: the description sends the secret %q to the AI model. Put %s into the argument that needs it instead; the AI does not see it there.", label(n), s, ref)})
			}
			for k, v := range n.Args {
				v = strings.TrimSpace(v)
				if v != "" && PasswordParamRE.MatchString(k) && !varRE.MatchString(v) && !(strings.HasPrefix(n.Tool, "builtin:") && builtinSecretNames[k]) {
					is = append(is, Issue{Node: n.ID, Level: "warning", Message: fmt.Sprintf("%s › %s: this looks like a password typed into the flow file. Use a Secret input (asked when the flow runs, or read from the Keychain) and put {{inputs.<name>}} here.", label(n), k)})
				}
			}
		}
	}
	return is
}

// reservedVars cannot be step names in {{<step>.output_file}}.
var reservedVars = map[string]bool{"env": true, "project_secret": true, "keychain": true, "inputs": true, "steps": true, "input": true, "input_file": true, "output": true, "context": true, "skills": true, "flow": true, "date": true, "now": true,
	"item": true, "item_index": true, "item_count": true, "this": true, "this_index": true, "parent": true, "root": true}

// StepNames maps the other names a step goes by to its id: the tool it
// runs and its title (lowercase, words joined by -), when only one step has
// that name; ambiguous lists names shared by several steps. Templates refer
// to steps by id only: these names are for moving older flows over to ids
// (useStepIDs) and for hints.
func (f *Flow) StepNames() (names map[string]string, ambiguous map[string]bool) {
	names, ambiguous = map[string]string{}, map[string]bool{}
	ids := map[string]bool{}
	for _, n := range f.Nodes {
		ids[n.ID] = true
	}
	add := func(name, id string) {
		if name == "" || reservedVars[name] || ids[name] || ambiguous[name] {
			return
		}
		if prev, ok := names[name]; ok && prev != id {
			delete(names, name)
			ambiguous[name] = true
			return
		}
		names[name] = id
	}
	for _, n := range f.Nodes {
		if n.Type == "tool" {
			add(ToolRef(n.Tool), n.ID)
		}
		if strings.TrimSpace(n.Title) != "" {
			add(Slug(n.Title), n.ID)
		}
	}
	return names, ambiguous
}

// ToolRef is the name a tool step goes by in templates: the tool's name,
// without the "builtin:" of a built-in tool ({{read_file.buffer_output}}).
func ToolRef(tool string) string { return strings.TrimPrefix(tool, "builtin:") }

// UsesUpstream reports whether a step's templates read any of the steps
// connected into it ({{steps.<parent>}}) or {{input}}.
func UsesUpstream(n Node, f *Flow) bool {
	texts := []string{n.Prompt, n.Template, n.Source, n.Expr, n.Instruction}
	for _, v := range n.Args {
		texts = append(texts, v)
	}
	parents := map[string]bool{}
	for _, p := range f.Parents(n.ID) {
		parents[p] = true
	}
	for _, t := range texts {
		for _, v := range Vars(t) {
			head, rest, _ := strings.Cut(v, ".")
			id, _, _ := strings.Cut(rest, ".")
			if head == "item" && func() bool { // a loop's output is its item
				for p := range parents {
					if pn := f.Node(p); pn != nil && pn.Type == "loop" {
						return true
					}
				}
				return false
			}() {
				return true
			}
			if head == "input" || head == "input_file" || (head == "steps" && parents[id]) || (head == "inputs" && parents["start"]) {
				return true
			}
			if (IsStepField(rest) || IsLoopField(rest)) && parents[head] {
				return true
			}
		}
	}
	return false
}

func label(n Node) string {
	if n.Title != "" {
		return n.Title
	}
	return n.ID
}

// --- storage ----------------------------------------------------------------

// Dir is where flows live in a workspace.
const Dir = apphome.ProjectDirName + "/flows"

// AssetsDir holds files that came with imported flows.
const AssetsDir = apphome.ProjectDirName + "/flows/assets"

// Path of a flow file.
func Path(root, id string) string { return filepath.Join(root, filepath.FromSlash(Dir), id+".json") }

// Summary is a flow in a list.
type Summary struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Steps       int       `json:"steps"`
	Outputs     int       `json:"outputs"`
	Updated     time.Time `json:"updated"`
	Parent      string    `json:"parent,omitempty"`
	Revision    int       `json:"revision,omitempty"`
	Group       string    `json:"group,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	// Keywords: the steps' names and tools, for searching the lists
	Keywords []string `json:"keywords,omitempty"`
	// Chat: it is a Chatflow (it has a Chat step): chatted with, not run
	Chat bool `json:"chat,omitempty"`
}

// List returns the workspace's flows, newest first.
func List(root string) ([]Summary, error) {
	ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(Dir)))
	if errors.Is(err, os.ErrNotExist) {
		return []Summary{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		f, err := Load(root, strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			continue
		}
		s := Summary{ID: f.ID, Name: f.Name, Description: f.Description, Updated: f.Updated, Parent: f.Parent, Revision: f.Revision,
			Group: NormGroup(f.Group), Tags: NormTags(f.Tags), Keywords: f.keywords()}
		s.Chat = f.IsChatflow()
		for _, n := range f.Nodes {
			switch n.Type {
			case "output":
				s.Outputs++
			case "start":
			default:
				s.Steps++
			}
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

// Load reads a flow.
func Load(root, id string) (*Flow, error) {
	if !IDRE.MatchString(id) {
		return nil, fmt.Errorf("no flow %q", id)
	}
	b, err := os.ReadFile(Path(root, id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no flow %q", id)
		}
		return nil, err
	}
	f, err := Parse(b)
	if err != nil {
		// an outside edit (an agent, by hand) that does not fit the format:
		// read it leniently rather than losing the flow, and say what changed
		g, notes, lerr := ParseDesigned(b)
		if lerr != nil {
			return nil, fmt.Errorf("flow %s does not fit the flow format: %v", id, err)
		}
		f = g
		f.Repairs = append([]string{"The file did not fit the flow format (" + err.Error() + "); it was read leniently."}, notes...)
	}
	f.Rev = FileRev(b)
	if f.ID == "" {
		f.ID = id
	}
	return f, nil
}

// FileRev is the revision of a flow file's content.
func FileRev(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:10])
}

// DiskRev is the revision of the flow id's file now ("" when there is none).
func DiskRev(root, id string) string {
	if !IDRE.MatchString(id) {
		return ""
	}
	b, err := os.ReadFile(Path(root, id))
	if err != nil {
		return ""
	}
	return FileRev(b)
}

// Parse decodes and normalizes a flow.
func Parse(b []byte) (*Flow, error) {
	var f Flow
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("not a flow file: %v", err)
	}
	f.normalize()
	return &f, nil
}

func (f *Flow) normalize() {
	if f.Version == 0 {
		f.Version = 1
	}
	if f.Inputs == nil {
		f.Inputs = []Input{}
	}
	if f.Skills == nil {
		f.Skills = []Skill{}
	}
	if f.Edges == nil {
		f.Edges = []Edge{}
	}
	hasStart := false
	for _, n := range f.Nodes {
		if n.Type == "start" {
			hasStart = true
		}
	}
	if !hasStart {
		f.Nodes = append([]Node{{ID: "start", Type: "start", Title: "Inputs", X: 40, Y: 120}}, f.Nodes...)
	}
	f.useStepIDs()
}

// useStepIDs rewrites references made by a step's title or tool name
// ({{find-todos.output_file}}, from flows saved before steps were referred
// to by id only) to the step's id ({{todos.output_file}}).
func (f *Flow) useStepIDs() {
	names, _ := f.StepNames()
	if len(names) == 0 {
		return
	}
	ids := map[string]bool{}
	for _, n := range f.Nodes {
		ids[n.ID] = true
	}
	fix := func(s string) string {
		if !strings.Contains(s, "{{") {
			return s
		}
		return varRE.ReplaceAllStringFunc(s, func(m string) string {
			v := strings.TrimSpace(m[2 : len(m)-2])
			head, rest, _ := strings.Cut(v, ".")
			if id := names[head]; id != "" && !ids[head] && (IsStepField(rest) || IsLoopField(rest)) {
				return "{{" + id + "." + rest + "}}"
			}
			return m
		})
	}
	for i := range f.Nodes {
		n := &f.Nodes[i]
		n.Prompt, n.Template, n.Source, n.Expr, n.Instruction = fix(n.Prompt), fix(n.Template), fix(n.Source), fix(n.Expr), fix(n.Instruction)
		for k, v := range n.Args {
			n.Args[k] = fix(v)
		}
		for j := range n.Actions {
			a := &n.Actions[j]
			a.Path = fix(a.Path)
			for k, v := range a.Args {
				a.Args[k] = fix(v)
			}
		}
	}
}

// Save writes a flow (its id must be valid).
func Save(root string, f *Flow) error {
	if !IDRE.MatchString(f.ID) {
		return fmt.Errorf("flow id %q: use lowercase letters, digits and -", f.ID)
	}
	f.normalize()
	f.Group, f.Tags = NormGroup(f.Group), NormTags(f.Tags)
	f.Updated = time.Now().UTC().Truncate(time.Second)
	f.Rev = ""
	repairs := f.Repairs
	f.Repairs = nil
	defer func() { f.Repairs = repairs }()
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	defer func() { f.Rev = FileRev(b) }()
	p := Path(root, f.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(p, b, 0o644)
}

// Delete removes a flow file (its imported assets stay).
func Delete(root, id string) error {
	if !IDRE.MatchString(id) {
		return fmt.Errorf("no flow %q", id)
	}
	return os.Remove(Path(root, id))
}

// UniqueID returns id, or id-2, id-3, … if a flow with that id exists.
func UniqueID(root, id string) string {
	cand := id
	for i := 2; ; i++ {
		if _, err := os.Stat(Path(root, cand)); errors.Is(err, os.ErrNotExist) {
			return cand
		}
		cand = fmt.Sprintf("%s-%d", id, i)
	}
}

// --- import / export --------------------------------------------------------

// Bundle is the portable export format: the flow plus the files it refers
// to (skills, context files, default input files), embedded.
type Bundle struct {
	Format   string            `json:"format"` // "specwright-flow"
	Version  int               `json:"version"`
	Exported time.Time         `json:"exported"`
	Flow     *Flow             `json:"flow"`
	Files    map[string]string `json:"files,omitempty"` // workspace path → base64 content
	Missing  []string          `json:"missing,omitempty"`
}

const bundleFormat = "specwright-flow"

// maxEmbed is the largest file embedded in an export.
const maxEmbed = 10 << 20

// Export packs a flow and its files.
func Export(root string, f *Flow) ([]byte, error) {
	b := Bundle{Format: bundleFormat, Version: 1, Exported: time.Now().UTC().Truncate(time.Second), Flow: f, Files: map[string]string{}}
	for _, p := range f.referencedFiles() {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || len(data) > maxEmbed {
			b.Missing = append(b.Missing, p)
			continue
		}
		b.Files[p] = base64.StdEncoding.EncodeToString(data)
	}
	return json.MarshalIndent(b, "", "  ")
}

func (f *Flow) referencedFiles() []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = filepath.ToSlash(filepath.Clean(p))
		if p == "." || p == "" || seen[p] || filepath.IsAbs(p) || strings.HasPrefix(p, "..") {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, s := range f.Skills {
		add(s.Path)
	}
	for _, n := range f.Nodes {
		for _, s := range n.Skills {
			add(s.Path)
		}
	}
	for _, p := range f.Context.Files {
		add(p)
	}
	for _, in := range f.Inputs {
		for _, p := range in.Files {
			add(p)
		}
	}
	return out
}

// Import reads an exported bundle (or a bare flow JSON), writes its
// embedded files under .codegen/flows/assets/<id>/ (unless the same file
// already exists in the project), points the flow at them, gives it a free
// id and saves it.
func Import(root string, data []byte) (*Flow, []string, error) {
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, nil, fmt.Errorf("not a flow file: %v", err)
	}
	if b.Format != bundleFormat || b.Flow == nil {
		f, err := Parse(data) // a bare flow
		if err != nil || len(f.Nodes) == 0 || f.Name == "" {
			return nil, nil, errors.New("not a Flow Studio flow (export one from Flows › Designer)")
		}
		b = Bundle{Flow: f}
	}
	f := b.Flow
	f.normalize()
	if f.Name == "" {
		f.Name = "Imported flow"
	}
	if !IDRE.MatchString(f.ID) {
		f.ID = Slug(f.Name)
	}
	f.ID = UniqueID(root, f.ID)
	var notes []string
	moved := map[string]string{}
	for p, enc := range b.Files {
		data, err := base64.StdEncoding.DecodeString(enc)
		clean := filepath.ToSlash(filepath.Clean(p))
		if err != nil || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			notes = append(notes, "skipped "+p)
			continue
		}
		if cur, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(clean))); err == nil && string(cur) == string(data) {
			continue // already here, unchanged
		}
		dst := AssetsDir + "/" + f.ID + "/" + clean
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(dst))), 0o755); err != nil {
			return nil, nil, err
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(dst)), data, 0o644); err != nil {
			return nil, nil, err
		}
		moved[clean] = dst
	}
	re := func(p string) string {
		if m, ok := moved[filepath.ToSlash(filepath.Clean(p))]; ok {
			return m
		}
		return p
	}
	for i := range f.Skills {
		f.Skills[i].Path = re(f.Skills[i].Path)
	}
	for i := range f.Nodes {
		for j := range f.Nodes[i].Skills {
			f.Nodes[i].Skills[j].Path = re(f.Nodes[i].Skills[j].Path)
		}
	}
	for i := range f.Context.Files {
		f.Context.Files[i] = re(f.Context.Files[i])
	}
	for i := range f.Inputs {
		for j := range f.Inputs[i].Files {
			f.Inputs[i].Files[j] = re(f.Inputs[i].Files[j])
		}
	}
	if len(moved) > 0 {
		notes = append(notes, fmt.Sprintf("%d file(s) added under %s/%s/", len(moved), AssetsDir, f.ID))
	}
	for _, m := range b.Missing {
		notes = append(notes, "not included in the export: "+m)
	}
	if err := Save(root, f); err != nil {
		return nil, nil, err
	}
	return f, notes, nil
}

func nonStart(f *Flow, ids []string) []string {
	var out []string
	for _, id := range ids {
		if n := f.Node(id); n != nil && n.Type != "start" {
			out = append(out, id)
		}
	}
	return out
}

func titles(f *Flow, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n := f.Node(id); n != nil {
			out = append(out, label(*n))
		}
	}
	return out
}

// SecretMask stands for a secret input's value wherever it is shown or kept:
// run history, the Input step's output, saved results.
const SecretMask = "••••••••"

// IsSecret reports whether the flow's input name is a secret.
func (f *Flow) IsSecret(name string) bool {
	for _, in := range f.Inputs {
		if in.Name == name {
			return in.Type == "secret"
		}
	}
	return false
}

// MaskSecrets returns inputs with every secret input's value masked.
func (f *Flow) MaskSecrets(inputs map[string]string) map[string]string {
	out := make(map[string]string, len(inputs))
	for k, v := range inputs {
		if v != "" && f.IsSecret(k) {
			v = SecretMask
		}
		out[k] = v
	}
	return out
}

// Designed flows: an AI writes JSON values where the flow format has text
// (a tool argument 20, a condition value true, a default 10) or text where
// it has a number ("max": "10"). ParseDesigned accepts those and returns the
// flow as Parse would; anything else that does not fit is still an error.
var (
	textKeys = map[string]bool{"id": true, "title": true, "type": true, "tool": true, "prompt": true, "model": true, "mode": true,
		"separator": true, "template": true, "op": true, "expr": true, "replace": true, "source": true, "split": true, "filter": true,
		"field": true, "value": true, "label": true, "name": true, "description": true, "default": true, "format": true, "path": true,
		"branch": true, "from": true, "to": true, "as": true, "fn": true, "pair": true, "goal": true, "approve": true,
		"instruction": true, "accept": true, "env": true, "note": true, "match": true}
	numberKeys = map[string]bool{"max": true, "rounds": true, "minutesSaved": true, "x": true, "y": true, "version": true, "revision": true}
	textLists  = map[string]bool{"options": true, "orderBy": true, "groupBy": true, "files": true, "perms": true}
)

// ParseDesigned reads a flow written by the AI designer (see above). A
// number field given a template ("max": "{{inputs.limit}}") cannot hold it:
// the value is left out and said in the notes.
func ParseDesigned(b []byte) (*Flow, []string, error) {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, nil, fmt.Errorf("not a flow: %v", err)
	}
	var notes []string
	fixed, err := json.Marshal(coerceDesign(v, "", &notes))
	if err != nil {
		return nil, nil, err
	}
	f, err := Parse(fixed)
	return f, notes, err
}

func coerceDesign(v any, key string, notes *[]string) any {
	text := func(x any) any {
		switch y := x.(type) {
		case string:
			return y
		case nil:
			return ""
		case float64, bool:
			return fmt.Sprint(y)
		}
		j, _ := json.Marshal(x)
		return string(j)
	}
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			switch {
			case k == "args" && key != "properties": // tool arguments: every value is a template (text)
				if m, ok := val.(map[string]any); ok {
					for ak, av := range m {
						m[ak] = text(av)
					}
					continue
				}
			case textKeys[k]:
				switch val.(type) {
				case float64, bool:
					x[k] = text(val)
					continue
				}
			case numberKeys[k]:
				if s, ok := val.(string); ok {
					var n float64
					if _, err := fmt.Sscan(strings.TrimSpace(s), &n); err == nil {
						x[k] = n
					} else {
						delete(x, k)
						id, _ := x["id"].(string)
						*notes = append(*notes, fmt.Sprintf("%s: %q takes a fixed number, not %q; it was left out (the step's default applies). Set it in the step if you need a limit.", firstNonEmptyStr(id, "a step"), k, s))
					}
					continue
				}
			case textLists[k]:
				if l, ok := val.([]any); ok {
					for i := range l {
						l[i] = text(l[i])
					}
					continue
				}
			}
			if k == "outputSchema" || k == "schema" || k == "mocks" { // JSON shapes and samples stay as they are
				continue
			}
			x[k] = coerceDesign(val, k, notes)
		}
		return x
	case []any:
		for i := range x {
			x[i] = coerceDesign(x[i], key, notes)
		}
		return x
	}
	return v
}
