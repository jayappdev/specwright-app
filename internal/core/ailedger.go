package core

// Every use of the AI goes into the usage ledger, so Activity › Metrics
// counts it: spec workflow steps and prompts (Ask AI, Flows › Start) in the
// workflow runner, flow runs in execFlow, and the rest here: chat answers,
// the flow designer, chat memory, writing and testing tools and scripts,
// and the AI a tool uses itself outside any run.

import (
	"strings"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/chatusage"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

// The ledger's Workflow for what is not a spec workflow.
const (
	ledgerChat      = "chat:" // + the Chatflow's id
	ledgerDesigner  = "flow-designer"
	ledgerMemory    = "chat-memory"
	ledgerTools     = "tools"     // writing or testing a tool, writing a script
	ledgerToolAI    = "tool-ai"   // a tool's own AI, outside any run
	ledgerKnowledge = "knowledge" // condensing knowledge bases
	ledgerFeedback  = "feedback"  // proposals from feedback on an answer
)

// Metrics sources, in the order Metrics shows them.
const (
	srcWorkflow  = "workflow"
	srcAsk       = "ask"
	srcFlows     = "flows"
	srcChats     = "chats"
	srcDesigner  = "designer"
	srcMemory    = "memory"
	srcTools     = "tools"
	srcKnowledge = "knowledge"
)

var sourceOrder = []string{srcWorkflow, srcAsk, srcFlows, srcChats, srcDesigner, srcMemory, srcTools, srcKnowledge}

// SourceLabels name the sources for people.
var SourceLabels = map[string]string{
	srcWorkflow:  "Spec workflow",
	srcAsk:       "Ask AI and Flows › Start",
	srcFlows:     "Flow runs",
	srcChats:     "Chats",
	srcDesigner:  "Flow designer",
	srcMemory:    "Chat memory",
	srcTools:     "Tools and scripts",
	srcKnowledge: "Knowledge bases",
}

// sourceOf is where a ledger entry's AI was used.
func sourceOf(e store.LedgerEntry) string {
	switch w := e.Workflow; {
	case strings.HasPrefix(w, "flow:"):
		return srcFlows
	case strings.HasPrefix(w, ledgerChat):
		return srcChats
	case w == PlaygroundStep, w == ledgerFeedback:
		return srcAsk
	case w == ledgerDesigner:
		return srcDesigner
	case w == ledgerMemory:
		return srcMemory
	case w == ledgerTools, w == ledgerToolAI:
		return srcTools
	case w == ledgerKnowledge:
		return srcKnowledge
	}
	return srcWorkflow
}

// aiMeter totals one agent run from its events (the chat's meter: a total
// the driver reports at the end is trusted over the per-call events).
type aiMeter struct{ chatusage.Meter }

func (m *aiMeter) usage(res agent.Result, took time.Duration) store.Usage {
	u := storeUsage(m.Meter.Usage(res))
	u.DurationMS = took.Milliseconds()
	return u
}

// storeUsage is a chat's usage as the ledger counts it.
func storeUsage(c chat.Usage) store.Usage {
	return store.Usage{InputTokens: c.InputTokens, OutputTokens: c.OutputTokens, CachedTokens: c.CachedTokens,
		PremiumRequests: c.PremiumRequests, ModelCalls: c.ModelCalls, CostUSD: c.CostUSD,
		ToolCalls: c.AgentTools, ToolErrors: c.ToolErrors, DurationMS: c.DurationMS}
}

// ledgerAI records one use of the AI outside the workflow runner and flow
// runs; nothing when it used nothing.
func (h *Hub) ledgerAI(root, workflow, step, model string, failed bool, u store.Usage) {
	if u == (store.Usage{DurationMS: u.DurationMS}) {
		return
	}
	h.mu.RLock()
	name := h.agentName
	model = textutil.FirstNonEmpty(model, h.model)
	h.mu.RUnlock()
	state := "done"
	if failed {
		state = "failed"
	}
	now := time.Now()
	_ = h.Store.Ledger(store.LedgerEntry{At: now, RunID: strings.TrimSuffix(workflow, ":") + "-" + step + "-" + now.UTC().Format("20060102T150405.000"),
		Workspace: root, Workflow: workflow, Step: step, Agent: name, Model: model, State: state, Usage: u})
}
