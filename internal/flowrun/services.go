package flowrun

import (
	"context"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
)

// What running a flow needs from the app, in small pieces. Core provides
// them all (for one project); tests use fakes. None of them knows about the
// others: the Runner ties them together.

// Publisher tells the app what a run is doing.
type Publisher interface {
	// Publish sends one event of the run
	Publish(r *Run, typ, summary string, data map[string]any)
	// State saves and publishes the run's state
	State(r *Run)
}

// SecretResolver keeps secret values out of what a run shows and passes on.
type SecretResolver interface {
	// PromptSecrets asks for the secret inputs a run asks for once it has
	// started (FlowRunOptions.AskSecrets) and puts them in the run's options
	PromptSecrets(ctx context.Context, r *Run) error
	// Redact masks secret values in s; RedactArgs in a tool's arguments
	Redact(s string) string
	RedactArgs(args map[string]any) map[string]any
	// Env is {{env.NAME}}'s values for a run of f
	Env(f *flow.Flow, o FlowRunOptions) map[string]string
}

// ResultsSink keeps a run's files and records it when it ends.
type ResultsSink interface {
	// InputFile keeps a step's input (steps/<step>/input.txt) and returns
	// its absolute path, or ""; OutputFile the same for its output
	// ({{<step>.output_file}}); ItemFile one loop item's result
	InputFile(r *Run, step, text string) string
	OutputFile(r *Run, step, out string) string
	ItemFile(r *Run, step string, index int, out string)
	// SaveOutput writes an output step's "save" action (a path in the
	// project) and returns the path it wrote
	SaveOutput(rel, content string) (string, error)
	// Copy puts an output on the clipboard; false when there is none
	Copy(text string) (bool, error)
	// Finish records a run that ended (history, the usage ledger) and
	// starts what follows it
	Finish(r *Run, final, reason string)
}

// Input is what a tool receives from the steps connected into it: on
// standard input, and the same as a file ($SPECWRIGHT_INPUT_FILE).
type Input struct {
	Text string
	File string
}

// ToolRunner runs tools and commands for a step.
type ToolRunner interface {
	// Tool runs the tool name for step with args (connector: the project
	// connector whose configuration and credentials it runs with, or "";
	// its configuration is added to args)
	Tool(ctx context.Context, r *Run, step, name, connector string, args map[string]any, timeout time.Duration, in Input) (string, error)
	// Command runs an approved shell command with stdin
	Command(ctx context.Context, r *Run, step, command, stdin string) (string, error)
	// SQL runs a SQL transform over the steps before it
	SQL(ctx context.Context, f *flow.Flow, n *flow.Node, d flow.Data) (string, error)
}

// AgentRunner is the AI side of a run: asking the agent, the prompts it
// gets, and the steps that are mostly the agent's work.
type AgentRunner interface {
	// Ask runs one prompt for step and returns the agent's answer
	Ask(ctx context.Context, r *Run, step, prompt, model string) (string, store.Usage, error)
	// StepPrompt is what an AI step sends; Suffix what every AI prompt of
	// a step ends with (context, skills, preferences, safety)
	StepPrompt(f *flow.Flow, n *flow.Node, d flow.Data, parents int) string
	Suffix(f *flow.Flow, n *flow.Node, d flow.Data) string
	// Skills is {{skills}} for a run of f
	Skills(f *flow.Flow) string
	// ToolArgs has the agent build a tool step's arguments from request
	// (fixed: the ones the step sets itself); it returns them and why
	ToolArgs(ctx context.Context, r *Run, n *flow.Node, request string, fixed map[string]any, d flow.Data) (map[string]any, string, store.Usage, error)
	// Decide is a Decision the AI decides: the paths it takes
	Decide(ctx context.Context, r *Run, n *flow.Node, d flow.Data, in string) ([]string, store.Usage, error)
	// Context runs a Context step; Improve an Improve step
	Context(ctx context.Context, r *Run, n *flow.Node, d flow.Data, parents []string) (string, store.Usage, error)
	Improve(ctx context.Context, r *Run, n *flow.Node, d flow.Data, parents int) (string, store.Usage, error)
}

// Reviewer has a person review a step's output.
type Reviewer interface {
	// Review returns the output to use (maybe changed), or an error that
	// ends the run
	Review(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item, out string) (string, error)
}
