package core

// Next slice continues the agent's conversation across the slices of a
// capability. Each run of Next slice used to start a new conversation, so
// before every slice the agent read the plan, slices.md, conventions.md
// and the log again and searched the code for where to change it: several
// model round trips before the first edit. Now, when the slice before
// passed and is of the same capability (the "## C<n>" heading in
// slices.md), with the same agent and model, the next one continues that
// conversation: it has read them already. A new capability, a slice that
// did not pass, another agent or model, a long pause or a long
// conversation (sliceConvoMax slices) start a new one; so does a
// conversation the agent cannot continue (then the slice runs again in a
// new one).

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/agent"
)

// sliceConvoMax: the slices one conversation works on before a new one
// starts, so it never grows past what the agent keeps in mind.
const sliceConvoMax = 6

// sliceConvoIdle: after this long without a slice, a new conversation.
const sliceConvoIdle = 4 * time.Hour

// sliceConvo is the conversation Next slice continues in a work's folder.
type sliceConvo struct {
	ID         string
	Agent      string
	Model      string
	Capability string
	Slices     []int // the slices it worked on, in order
	At         time.Time
}

// usageTotals is what an agent reported as a conversation's usage so far.
type usageTotals struct {
	Premium         int
	In, Out, Cached int
	Cost            float64
}

// sliceConvos keeps the conversations Next slice continues, by work
// folder, and the usage each conversation reported last.
type sliceConvos struct {
	mu     sync.Mutex
	byWork map[string]sliceConvo
	totals map[string]usageTotals // by conversation
}

func newSliceConvos() *sliceConvos {
	return &sliceConvos{byWork: map[string]sliceConvo{}, totals: map[string]usageTotals{}}
}

func (c *sliceConvos) get(folder string) (sliceConvo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.byWork[folder]
	return v, ok
}

func (c *sliceConvos) put(folder string, v sliceConvo) {
	c.mu.Lock()
	c.byWork[folder] = v
	c.mu.Unlock()
}

func (c *sliceConvos) drop(folder string) {
	c.mu.Lock()
	delete(c.byWork, folder)
	c.mu.Unlock()
}

// continues says whether slice s, run by agent with model, continues c.
func (v sliceConvo) continues(s Slice, agentName, model string, now time.Time) bool {
	return v.ID != "" && v.Capability == s.Capability && v.Agent == agentName && v.Model == model &&
		len(v.Slices) < sliceConvoMax && now.Sub(v.At) < sliceConvoIdle
}

// sliceWarm stands in front of the agent (and the app's testing) for one
// run of Next slice.
type sliceWarm struct {
	agent.Driver
	convos *sliceConvos
	folder string // the work's folder
	slice  Slice
	now    func() time.Time
}

func (w *sliceWarm) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	fresh := req
	c, ok := w.convos.get(w.folder)
	warm := ok && c.continues(w.slice, w.Name(), req.Model, w.now())
	if warm {
		req.SessionID, req.Resume = c.ID, true
		req.Prompt += "\n\n" + warmNote(c, w.slice) // after: the prompt starts with the step's command
		emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("S%d continues the agent's conversation from %s: it has read the plan, the conventions and the code already", w.slice.N, sliceList(c.Slices)),
			Data: map[string]any{"conversation": c.ID, "slices": c.Slices}})
	}
	res, err := w.Driver.Run(ctx, req, emit)
	if warm && err != nil && ctx.Err() == nil {
		// it could not continue that conversation (gone, or the agent failed in it): a new one
		w.convos.drop(w.folder)
		emit(agent.Event{Type: "app.check", Summary: fmt.Sprintf("The agent could not continue its conversation (%s): S%d runs again in a new one", oneLine(err.Error(), 160), w.slice.N)})
		warm, req = false, fresh
		res, err = w.Driver.Run(ctx, req, emit)
	}
	if err != nil || ctx.Err() != nil || res.SessionID == "" || !sliceTicked(w.folder, w.slice.N) {
		w.convos.drop(w.folder) // the next slice starts afresh
		return res, err
	}
	next := sliceConvo{ID: res.SessionID, Agent: w.Name(), Model: req.Model, Capability: w.slice.Capability, Slices: []int{w.slice.N}, At: w.now()}
	if warm {
		next.Slices = append(append([]int{}, c.Slices...), w.slice.N)
		if c.Slices[len(c.Slices)-1] == w.slice.N { // the same slice again (a fix)
			next.Slices = c.Slices
		}
	}
	w.convos.put(w.folder, next)
	return res, nil
}

// warmNote ends the prompt of a slice that continues a conversation.
func warmNote(c sliceConvo, s Slice) string {
	return fmt.Sprintf("This run continues the conversation of %s: the instructions above are the ones you had, for this slice, and the plan, conventions.md and the code you read then are above too. "+
		"Do not read them again: read slices.md and slices-log.md for what changed, then go straight to S%d. "+
		"Files may have changed since (your fixes, the app's runs, the person): read a file again before you change it.", sliceList(c.Slices), s.N)
}

func sliceList(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = fmt.Sprintf("S%d", n)
	}
	return strings.Join(parts, ", ")
}

// sliceTicked: slice n is ticked in the folder's slices.md.
func sliceTicked(folder string, n int) bool {
	for _, s := range readSlices(folder) {
		if s.N == n {
			return s.Done
		}
	}
	return false
}

// ownUsage stands right in front of the agent and makes the usage it
// reports its own. An agent that reports a continued conversation's
// totals (Copilot) had them added to the run every time: continuing a
// conversation over several slices counted the earlier ones again and
// again. The totals it reported last are taken off.
type ownUsage struct {
	agent.Driver
	convos *sliceConvos
}

func (o *ownUsage) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	var held []agent.Event
	res, err := o.Driver.Run(ctx, req, func(e agent.Event) {
		if e.Type == "run.usage" { // the totals: once the agent's turn is over
			held = append(held, e)
			return
		}
		emit(e)
	})
	sid := res.SessionID
	if sid == "" {
		sid = req.SessionID
	}
	for _, e := range held {
		e = o.own(e, sid, res.UsageSoFar)
		emit(e)
	}
	return res, err
}

func (o *ownUsage) own(e agent.Event, sid string, soFar bool) agent.Event {
	got := usageIn(e.Data)
	o.convos.mu.Lock()
	last := o.convos.totals[sid]
	if soFar {
		o.convos.totals[sid] = got
	} else {
		o.convos.totals[sid] = usageTotals{Premium: last.Premium + got.Premium, In: last.In + got.In, Out: last.Out + got.Out, Cached: last.Cached + got.Cached, Cost: last.Cost + got.Cost}
	}
	o.convos.mu.Unlock()
	if !soFar || last == (usageTotals{}) || sid == "" {
		return e
	}
	minus := func(v, p int) int {
		if v >= p {
			return v - p
		}
		return v // went down: the conversation started again
	}
	own := usageTotals{Premium: minus(got.Premium, last.Premium), In: minus(got.In, last.In), Out: minus(got.Out, last.Out), Cached: minus(got.Cached, last.Cached), Cost: got.Cost}
	if got.Cost >= last.Cost {
		own.Cost = got.Cost - last.Cost
	}
	d := map[string]any{}
	for k, v := range e.Data {
		d[k] = v
	}
	setUsage(d, own)
	e.Data = d
	e.Summary += fmt.Sprintf(" so far in this conversation; this run: %d", own.Premium)
	return e
}

func usageIn(d map[string]any) usageTotals {
	c, _ := d["cost_usd"].(float64)
	return usageTotals{Premium: toInt(d["premium_requests"]), In: toInt(d["input_tokens"]), Out: toInt(d["output_tokens"]), Cached: toInt(d["cached_tokens"]), Cost: c}
}

// setUsage writes u over the keys d has.
func setUsage(d map[string]any, u usageTotals) {
	for k, v := range map[string]any{"premium_requests": u.Premium, "input_tokens": u.In, "output_tokens": u.Out, "cached_tokens": u.Cached, "cost_usd": u.Cost} {
		if _, ok := d[k]; ok {
			d[k] = v
		}
	}
}

// sliceWarmFor: the conversation keeping for this run of Next slice, or
// nil when there is no slice to work on.
func (h *Hub) sliceWarmFor() func(agent.Driver) agent.Driver {
	p, err := h.SliceProgress()
	if err != nil || p.Folder == "" || p.Work == nil {
		return nil
	}
	dir, _ := h.trackProjectDir(h.Root())
	folder := filepath.Join(dir, filepath.FromSlash(p.Folder))
	s := *p.Work
	return func(d agent.Driver) agent.Driver {
		return &sliceWarm{Driver: d, convos: h.slices.convos, folder: folder, slice: s, now: time.Now}
	}
}
