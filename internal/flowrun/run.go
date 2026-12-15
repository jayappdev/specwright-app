package flowrun

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// Run is one flow run in progress: its state (St, guarded by Mu), the flow
// it runs, and what its steps hand each other while it goes.
type Run struct {
	Mu     sync.Mutex
	St     FlowRunState
	Flow   *flow.Flow
	Cancel context.CancelFunc
	Decide chan FlowDecision
	Done   chan struct{}
	Seq    int
	T0     time.Time
	// SavedKey and SavedAt: the last "flow.state" written to the run's
	// history (core.flowState saves only checkpoints)
	SavedKey string
	SavedAt  time.Time
	NoReview bool
	// refSecrets: {{project_secret.X}} and {{keychain.X}}, looked up at
	// the start (memory only)
	RefSecrets map[string]string
	Gathered   map[string][]flow.ItemResult // a Gather's results, for execStep
	// toolArgs: the arguments each tool step last ran with (secrets in
	// place; memory only), for an Improve step that runs it again
	ToolArgs map[string]map[string]any
	// paired: an Improve step's tool step's last result, for runNodes
	Paired map[string]PairedResult
	// CostStop: why the run was stopped at its cost limit; CostWarned: it
	// was warned that it nears the limit (costlimit.go; guarded by Mu)
	CostStop   string
	CostWarned bool
}

type PairedResult struct {
	Out, Err string
}

// ErrStopped ends a run the user stopped.
var ErrStopped = errors.New("stopped")

// MaxStateText: how much of a step's output the run's state keeps
const MaxStateText = 24 << 10

// Clip cuts s to MaxStateText; true when it was cut
func Clip(s string) (string, bool) {
	if len(s) <= MaxStateText {
		return s, false
	}
	return s[:MaxStateText], true
}

// StepStates lists a flow's steps in run order, all pending
func StepStates(f *flow.Flow) []FlowStepState {
	order, _ := f.Order()
	out := make([]FlowStepState, 0, len(order))
	for _, id := range order {
		n := f.Node(id)
		out = append(out, FlowStepState{ID: n.ID, Title: textutil.FirstNonEmpty(n.Title, n.ID), Type: n.Type, Tool: n.Tool, Status: "pending"})
	}
	return out
}

func (fr *Run) Snapshot() FlowRunState {
	fr.Mu.Lock()
	defer fr.Mu.Unlock()
	b, _ := json.Marshal(fr.St)
	var c FlowRunState
	_ = json.Unmarshal(b, &c)
	return c
}

func (fr *Run) Step(id string) *FlowStepState {
	for i := range fr.St.Steps {
		if fr.St.Steps[i].ID == id {
			return &fr.St.Steps[i]
		}
	}
	return nil
}

func (fr *Run) Update(fn func(st *FlowRunState)) {
	fr.Mu.Lock()
	fn(&fr.St)
	fr.Mu.Unlock()
}

// Events is how many events the run has published (they are counted under
// Mu, from whichever goroutine publishes).
func (fr *Run) Events() int {
	fr.Mu.Lock()
	defer fr.Mu.Unlock()
	return fr.Seq
}
