// Package flowrun runs flows: a run's state, and the walk over its steps.
package flowrun

import (
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
)

// RunTrigger says what started a run.
type RunTrigger struct {
	Kind string `json:"kind"` // schedule | flow | files
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Chain: the flows whose runs led to this one ("flow" triggers)
	Chain []string `json:"chain,omitempty"`
	// Attempt: a retry after a failed run (1, 2, …); Vars: what started the
	// run ({{trigger.x}}), kept so a retry gets the same values
	Attempt int               `json:"attempt,omitempty"`
	Vars    map[string]string `json:"vars,omitempty"`
}

// FlowTrial is a run that tried changed steps on an unsaved copy.
type FlowTrial struct {
	BaseRun string      `json:"baseRun"` // the run whose results it reused
	Steps   []TrialStep `json:"steps"`   // the changed steps (a trial of a trial adds to them)
	Reused  []string    `json:"reused"`  // the steps it did not run again
	Applied bool        `json:"applied,omitempty"`
	// Draft: a run of a flow wizard draft ("<session>/<draft>"), not saved as a flow
	Draft string `json:"draft,omitempty"`
	// From: run again from this step (flowrerun.go); Edited: the steps whose
	// result was changed by hand before it; InputsChanged: flow inputs changed
	From          string   `json:"from,omitempty"`
	Edited        []string `json:"edited,omitempty"`
	InputsChanged []string `json:"inputsChanged,omitempty"`
	// SavedAs: the new version the changes were saved as
	SavedAs string `json:"savedAs,omitempty"`
	// Against: a flow version tried on this earlier run (of AgainstFlow);
	// Changed: the steps that differ from the flow that run used
	Against     string   `json:"against,omitempty"`
	AgainstFlow string   `json:"againstFlow,omitempty"`
	Changed     []string `json:"changed,omitempty"`
}

// TrialStep is one changed step.
type TrialStep struct {
	ID     string    `json:"id"`
	Before flow.Node `json:"before"`
	Node   flow.Node `json:"node"`
	Why    string    `json:"why,omitempty"`
}

// ImproveRound is one round of an Improve step, as the run shows it.
type ImproveRound struct {
	Round   int    `json:"round"`
	By      string `json:"by"` // ai | person
	Done    bool   `json:"done"`
	Reason  string `json:"reason,omitempty"`  // the AI's verdict, or the person's feedback
	Changes string `json:"changes,omitempty"` // what it changed for the next round
	File    string `json:"file,omitempty"`    // the round's result, in the run's results folder
}

// FlowChoice is a path a person can choose in a decision's review.
type FlowChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
}

// FlowRunOptions tune one run.
type FlowRunOptions struct {
	Inputs map[string]string `json:"inputs"`
	// Trigger: what started the run when it was not a person (a schedule)
	Trigger *RunTrigger `json:"trigger,omitempty"`
	// Files are files attached to an input (workspace paths): uploads for
	// file inputs, and pasted or dropped images, PDFs and documents for
	// clipboard and long-text inputs.
	Files              map[string][]string `json:"files,omitempty"`
	Review             string              `json:"review"` // none | marked | ai | each (default ai: AI steps and marked steps)
	Repeat             int                 `json:"repeat"`
	ForEach            *ForEach            `json:"forEach,omitempty"`
	TimeoutMinutes     int                 `json:"timeoutMinutes"`
	StepTimeoutSeconds int                 `json:"stepTimeoutSeconds"`
	StartAt            time.Time           `json:"startAt,omitzero"`
	Skip               []string            `json:"skip"`
	StopAfter          string              `json:"stopAfter"`
	Model              string              `json:"model"`
	// Reuse: steps that do not run again but give the output they gave in
	// an earlier run (trying a changed step: the steps before it are reused)
	Reuse map[string]ReusedStep `json:"reuse,omitempty"`
	// Secrets: the values of secret inputs. Kept in memory for the run only;
	// Inputs holds flow.SecretMask in their place, so the values never reach
	// the screen, run history or saved results.
	Secrets map[string]string `json:"-"`
	// Env: more environment for the run's tool steps (a Chatflow's
	// variables and secrets; secret values are redacted like Secrets)
	Env       map[string]string `json:"-"`
	EnvSecret []string          `json:"-"` // the Env names that are secrets
	// SaveSecrets: secret inputs whose typed value is also saved in the
	// system keychain (at the input's keychain entry) for later runs.
	SaveSecrets []string `json:"saveSecrets,omitempty"`
	// Chat: the run is part of a Chatflow: a session's setup, its setup
	// alone (to try it), or a tool the chat ran
	Chat *FlowRunChat `json:"chat,omitempty"`
	// AskSecrets: secret inputs asked in a dialog once the run has started
	// (never saved)
	AskSecrets []flow.Input `json:"-"`
	// Background: a person started it but does not watch it (Run in
	// background, a dashboard's Run again). It pauses only at steps marked
	// for review, and says how it ended as a notification.
	Background bool `json:"background,omitempty"`
}

// FlowRunChat says how a run belongs to a Chatflow.
type FlowRunChat struct {
	Role    string `json:"role"`              // setup | setup-only | tool
	Session string `json:"session,omitempty"` // the chat session (setup, tool)
	Tool    string `json:"tool,omitempty"`    // the tool's title (tool)
}

// values: the inputs the steps get, secrets included.
func (o FlowRunOptions) Values() map[string]string {
	out := make(map[string]string, len(o.Inputs)+len(o.Secrets))
	for k, v := range o.Inputs {
		out[k] = v
	}
	for k, v := range o.Secrets {
		out[k] = v
	}
	return out
}

// ReusedStep is an earlier run's result of a step.
type ReusedStep struct {
	Output   string   `json:"output"`
	Branches []string `json:"branches,omitempty"` // a Decision's paths
}

// ForEach runs the flow once per item of an input.
type ForEach struct {
	Input  string `json:"input"`  // the input that holds the list
	Split  string `json:"split"`  // lines | json | csv
	Filter string `json:"filter"` // keep items matching this pattern ("" = all)
	Max    int    `json:"max"`    // at most this many items (0 = 100)
}

// FlowStepState is one step's progress.
type FlowStepState struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Type       string      `json:"type"`
	Tool       string      `json:"tool,omitempty"`
	Status     string      `json:"status"` // pending | running | review | done | failed | skipped
	Output     string      `json:"output,omitempty"`
	Truncated  bool        `json:"truncated,omitempty"`
	Error      string      `json:"error,omitempty"`
	Started    time.Time   `json:"started,omitzero"`
	Ended      time.Time   `json:"ended,omitzero"`
	DurationMS int64       `json:"durationMs"`
	Attempts   int         `json:"attempts"`
	Notes      []string    `json:"notes,omitempty"`
	Usage      store.Usage `json:"usage"`
	// in a loop: the item this step is on (1-based) and the item count; for
	// a Loop step itself, its progress through the list
	Iteration  int `json:"iteration,omitempty"`
	Iterations int `json:"iterations,omitempty"`
	Failed     int `json:"failedItems,omitempty"` // Loop: items that failed (with continue on error)
	// Rounds: an Improve step's rounds (Iteration / Iterations: the round)
	Rounds []ImproveRound `json:"rounds,omitempty"`
	// Args are the arguments a tool step ran with; Why says how the agent
	// chose them when the step was described in words.
	Args map[string]any `json:"args,omitempty"`
	Why  string         `json:"why,omitempty"`
	// Context: what the step gathered and kept (flowrun_context.go)
	Context *flow.CtxReport `json:"context,omitempty"`
	// Confidence: how sure the AI was of a decision (percent; Why is its reason)
	Confidence int `json:"confidence,omitempty"`
	// Decision: the paths it took (branch ids) and their names
	Branches []string `json:"branches,omitempty"`
	Path     string   `json:"path,omitempty"`
	// InputFile and OutputFile are the step's saved input and output
	// (workspace paths in the run's results folder).
	InputFile  string `json:"inputFile,omitempty"`
	OutputFile string `json:"outputFile,omitempty"`
}

// FlowOutputState is one produced output.
type FlowOutputState struct {
	Node    string   `json:"node"`
	Title   string   `json:"title"`
	Format  string   `json:"format"`
	Content string   `json:"content"`
	Item    string   `json:"item,omitempty"`
	Saved   []string `json:"saved,omitempty"`
	Copied  bool     `json:"copied,omitempty"`
	Show    bool     `json:"show,omitempty"`
	Tools   []string `json:"tools,omitempty"`
	Errors  []string `json:"errors,omitempty"`
}

// FlowReview is what a paused run is waiting on.
type FlowReview struct {
	Step   string `json:"step"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Output string `json:"output"`
	// an Improve step: the round, the AI's verdict and the rounds so far
	Round   int            `json:"round,omitempty"`
	Rounds  int            `json:"rounds,omitempty"`
	Verdict string         `json:"verdict,omitempty"`
	Reason  string         `json:"reason,omitempty"`
	History []ImproveRound `json:"history,omitempty"`
	// a Decision the AI decides, unsure: the paths to choose from and the AI's
	// choice (flowrun_decide.go)
	Choices   []FlowChoice `json:"choices,omitempty"`
	Suggested string       `json:"suggested,omitempty"`
}

// FlowRunState is a run as the UI shows it.
type FlowRunState struct {
	ID           string            `json:"id"`
	FlowID       string            `json:"flowId"`
	FlowName     string            `json:"flowName"`
	Status       string            `json:"status"` // scheduled | running | review | done | failed | stopped | interrupted
	Error        string            `json:"error,omitempty"`
	Started      time.Time         `json:"started"`
	Ended        time.Time         `json:"ended,omitzero"`
	Options      FlowRunOptions    `json:"options"`
	Steps        []FlowStepState   `json:"steps"`
	Outputs      []FlowOutputState `json:"outputs"`
	Usage        store.Usage       `json:"usage"`
	Agent        string            `json:"agent"`
	Model        string            `json:"model,omitempty"`
	Pass         int               `json:"pass"`
	Passes       int               `json:"passes"`
	Item         int               `json:"item"`
	Items        int               `json:"items"`
	ItemLabel    string            `json:"itemLabel,omitempty"`
	Review       *FlowReview       `json:"review,omitempty"`
	Changes      []string          `json:"changes,omitempty"` // improvements saved to the flow
	MinutesSaved int               `json:"minutesSaved"`
	// MinutesFrom: "owner" (set in the flow) or "estimate" (from its steps)
	MinutesFrom string `json:"minutesFrom,omitempty"`
	// ReviewMinutes: the flow's review time per run, at its start
	ReviewMinutes int `json:"reviewMinutes,omitempty"`
	// Trial: this run tried changed steps on an unsaved copy of the flow
	Trial *FlowTrial `json:"trial,omitempty"`
}

// FlowDecision answers a review.
type FlowDecision struct {
	Action  string     `json:"action"` // continue | stop | refine | command | edit | retry | no-more-reviews | next (an Improve step: another round, Prompt the feedback) | choose (a Decision: Branch)
	Prompt  string     `json:"prompt,omitempty"`
	Command string     `json:"command,omitempty"`
	Output  string     `json:"output,omitempty"`
	Node    *flow.Node `json:"node,omitempty"`   // retry with these settings
	Save    bool       `json:"save,omitempty"`   // keep the improvement in the flow
	Branch  string     `json:"branch,omitempty"` // choose: the path a person chose (a Decision the AI decides)
}
