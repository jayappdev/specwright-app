package flowrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// Host is what the walk over a flow's steps needs from the app: run one
// step (and record its state), have a person review its output, keep files,
// and tell the app the run changed. Core's Hub provides it; tests use a fake.
type Host interface {
	// RunStep runs step n with data d and records the step's state
	RunStep(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item string) (string, error)
	// Review asks a person about a step's output; it returns the output to
	// use (maybe changed), or an error that ends the run
	Review(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item, out string) (string, error)
	// State saves and publishes the run's state; Publish sends one event
	State(r *Run)
	Publish(r *Run, typ, summary string, data map[string]any)
	// OutputFile keeps a step's output as a file ({{<step>.output_file}}),
	// or ""; ItemFile keeps one loop item's result
	OutputFile(r *Run, step, out string) string
	ItemFile(r *Run, step string, index int, out string)
	// Redact masks secrets in an error message
	Redact(s string) string
}

// Walk runs steps ids (in run order) with data d. A Loop step runs the
// steps inside it once per item (walkLoop); they are skipped here.
func Walk(ctx context.Context, h Host, fr *Run, ids []string, li flow.LoopInfo, d *flow.Data, status map[string]string, item string, stopped *bool) error {
	f := fr.Flow
	o := fr.St.Options
	skip := map[string]bool{}
	for _, s := range o.Skip {
		skip[s] = true
	}
	handled := map[string]bool{}
	var firstErr error
	for _, id := range ids {
		if *stopped {
			break
		}
		if handled[id] {
			continue
		}
		n := *f.Node(id) // a copy: retries may change it for this run only
		// after a Decision: only the steps on the path it took run
		var live []string
		if ps := f.Parents(id); len(ps) > 0 {
			live = f.LiveParents(id, func(p string) bool { return status[p] == "off" }, d.Branches)
			if len(live) == 0 && !slices.ContainsFunc(ps, func(p string) bool { return status[p] == "failed" }) {
				fr.Update(func(st *FlowRunState) {
					s := fr.Step(id)
					s.Status, s.Error = "skipped", "not on the path the flow took"
				})
				status[id] = "off"
				h.State(fr)
				continue
			}
		}
		blocked := ""
		fixing := n.Type == "improve" && flow.ImprovePair(n) == "before" // it runs a failed tool again
		for _, p := range f.Parents(id) {
			ran := false // the tool ran and failed (not skipped because a step before it failed)
			fr.Update(func(st *FlowRunState) { s := fr.Step(p); ran = s != nil && s.Status == "failed" })
			if status[p] == "failed" && !(fixing && ran) {
				blocked = "a step before it failed"
			}
		}
		if skip[id] || blocked != "" {
			why := textutil.FirstNonEmpty(blocked, "skipped by you")
			fr.Update(func(st *FlowRunState) { s := fr.Step(id); s.Status = "skipped"; s.Error = why })
			status[id] = "skipped"
			if blocked != "" || n.Type == "loop" {
				status[id] = "failed" // keep blocking the steps after it
			}
			if fixing { // the tool's result goes on as it is
				for _, p := range f.Parents(id) {
					d.Steps[id] = d.Steps[p]
					if status[p] == "failed" {
						status[id] = "failed"
						if firstErr == nil {
							firstErr = fmt.Errorf("%s failed, and %s, which runs it again, was skipped", textutil.FirstNonEmpty(f.Node(p).Title, p), textutil.FirstNonEmpty(n.Title, id))
						}
					}
				}
			}
			h.State(fr)
			continue
		}
		if r, ok := o.Reuse[id]; ok && d.ItemCount == 0 { // an earlier run's result, not run again
			reused := []string{id}
			if n.Type == "loop" { // the whole loop: its steps and its Gather
				body, g := li.Body(ids, id), li.Gather[id]
				for _, b := range append(body, g) {
					handled[b] = true
					status[b] = "done"
					if gr, ok := o.Reuse[b]; ok {
						d.Steps[b] = gr.Output
						reused = append(reused, b)
					}
				}
			}
			d.Steps[id] = r.Output
			if n.Type == "decision" {
				d.Branches = maps.Clone(d.Branches)
				if d.Branches == nil {
					d.Branches = map[string][]string{}
				}
				d.Branches[id] = r.Branches
			}
			for _, x := range reused {
				out := d.Steps[x]
				if p := h.OutputFile(fr, x, out); p != "" {
					d.Files[x] = p
				}
				fr.Update(func(st *FlowRunState) {
					s := fr.Step(x)
					s.Status, s.Output, s.Notes = "done", "", []string{"reused from the earlier run"}
					s.Output, s.Truncated = Clip(out)
					if x == id && n.Type == "decision" {
						s.Branches = r.Branches
					}
				})
				status[x] = "done"
			}
			h.State(fr)
			continue
		}
		if n.Type == "loop" {
			body, g := li.Body(ids, id), li.Gather[id]
			for _, b := range body {
				handled[b] = true
			}
			handled[g] = true
			err := walkLoop(ctx, h, fr, &n, body, g, li, d, status, item, stopped)
			if errors.Is(err, ErrStopped) {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil && firstErr == nil {
				firstErr = fmt.Errorf("%s failed: %v", textutil.FirstNonEmpty(n.Title, n.ID), err)
			}
			continue
		}
		partner := ""
		if n.Type == "improve" {
			partner, _ = f.ImprovePartner(n)
			if flow.ImprovePair(n) == "after" {
				handled[partner] = true // it runs inside the Improve step
			}
		}
		dd := *d
		dd.Live = live
		out, err := runStep(ctx, h, fr, &n, dd, item)
		if partner != "" { // the paired tool's last run is its result
			fr.Mu.Lock()
			pr, ok := fr.Paired[partner]
			delete(fr.Paired, partner)
			fr.Mu.Unlock()
			if ok {
				d.Steps[partner] = pr.Out
				if p := h.OutputFile(fr, partner, pr.Out); p != "" {
					d.Files[partner] = p
				}
			}
			status[partner] = map[bool]string{true: "failed", false: "done"}[err != nil]
			if err == nil {
				fr.Update(func(st *FlowRunState) {
					if s := fr.Step(partner); s != nil && s.Status == "failed" {
						s.Status = "done" // its error was the Improve step's to fix
					}
				})
			} else if flow.ImprovePair(n) == "after" {
				fr.Update(func(st *FlowRunState) {
					if s := fr.Step(partner); s != nil && s.Status == "pending" {
						s.Status, s.Error = "skipped", textutil.FirstNonEmpty(n.Title, n.ID)+" failed"
					}
				})
			}
		}
		if errors.Is(err, ErrStopped) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && n.Type == "decision" { // the paths it took
			var bs []string
			fr.Update(func(st *FlowRunState) { bs = fr.Step(id).Branches })
			d.Branches = maps.Clone(d.Branches)
			if d.Branches == nil {
				d.Branches = map[string][]string{}
			}
			d.Branches[id] = bs
		}
		if err != nil && flow.GoesOn(n) { // the run goes on with the step's fallback result
			out, err = carryOn(h, fr, &n, dd, err)
		}
		if err != nil {
			status[id] = "failed"
			if firstErr == nil && !fixedNext(f, id) {
				firstErr = fmt.Errorf("%s failed: %v", textutil.FirstNonEmpty(n.Title, n.ID), err)
			}
			continue
		}
		// review
		if WantsReview(fr, &n, d.ItemCount > 0) {
			out, err = h.Review(ctx, fr, &n, *d, item, out)
			if err != nil {
				return err
			}
		}
		d.Steps[id] = out
		if p := h.OutputFile(fr, ItemKey(id, *d), out); p != "" {
			d.Files[id] = p // {{<step>.output_file}}
		}
		if d.ItemCount > 0 { // each item's result is kept too
			h.ItemFile(fr, id, d.ItemIndex, out)
		}
		status[id] = "done"
		if o.StopAfter != "" && o.StopAfter == id {
			// mark the rest as skipped
			fr.Update(func(st *FlowRunState) {
				for i := range st.Steps {
					if st.Steps[i].Status == "pending" {
						st.Steps[i].Status, st.Steps[i].Error = "skipped", "the run stops after "+textutil.FirstNonEmpty(n.Title, n.ID)
					}
				}
			})
			h.State(fr)
			*stopped = true
			break
		}
	}
	return firstErr
}

// walkLoop splits the loop's list into items, runs body once per item and
// gathers the results with the Gather step g.
func walkLoop(ctx context.Context, h Host, fr *Run, n *flow.Node, body []string, g string, li flow.LoopInfo, d *flow.Data, status map[string]string, item string, stopped *bool) error {
	f := fr.Flow
	start := time.Now()
	title := textutil.FirstNonEmpty(n.Title, n.ID)
	setLoop := func(fn func(s *FlowStepState)) {
		fr.Update(func(st *FlowRunState) {
			if s := fr.Step(n.ID); s != nil {
				fn(s)
			}
		})
		h.State(fr)
	}
	fail := func(err error) error {
		err = errors.New(h.Redact(err.Error()))
		setLoop(func(s *FlowStepState) {
			s.Status, s.Error, s.Ended, s.DurationMS = "failed", err.Error(), time.Now(), time.Since(start).Milliseconds()
		})
		status[n.ID] = "failed"
		for _, b := range body {
			if status[b] == "" {
				status[b] = "failed"
			}
		}
		status[g] = "failed"
		fr.Update(func(st *FlowRunState) {
			if s := fr.Step(g); s != nil && (s.Status == "pending" || s.Status == "") {
				s.Status, s.Error = "skipped", "the loop "+title+" failed"
			}
		})
		h.Publish(fr, "flow.step", title+" failed: "+err.Error(), map[string]any{"_step": n.ID, "node": n.ID, "kind": "loop", "status": "failed"})
		return err
	}
	setLoop(func(s *FlowStepState) {
		s.Status, s.Started, s.Error, s.Attempts, s.Iteration, s.Failed = "running", start, "", s.Attempts+1, 0, 0
	})
	h.Publish(fr, "flow.step", "Running "+title, map[string]any{"_step": n.ID, "node": n.ID, "kind": "loop", "status": "running"})

	// the list: the connected steps' output, or the loop's own template
	var in []string
	for _, p := range f.LiveParents(n.ID, func(p string) bool { return status[p] == "off" }, d.Branches) {
		in = append(in, d.Steps[p])
	}
	src := strings.Join(in, "\n")
	if strings.TrimSpace(n.Source) != "" {
		dd := *d
		dd.Input = src
		src = flow.Render(n.Source, dd)
	}
	items, err := flow.SplitItems(src, *n)
	if err != nil {
		return fail(err)
	}
	list, _ := json.MarshalIndent(items, "", "  ")
	setLoop(func(s *FlowStepState) { s.Iterations = len(items); s.Output, s.Truncated = Clip(string(list)) })
	h.Publish(fr, "flow.loop", fmt.Sprintf("%s: %d item%s", title, len(items), map[bool]string{true: "", false: "s"}[len(items) == 1]), map[string]any{"_step": n.ID, "items": len(items)})

	gparents := f.Parents(g)
	// runItem runs the loop's steps for item i on copies of the data, so
	// items can run side by side.
	runItem := func(ctx context.Context, i int, stopped *bool) (flow.ItemResult, error) {
		it := items[i]
		di := *d
		di.Steps, di.Files, di.Branches = maps.Clone(d.Steps), maps.Clone(d.Files), maps.Clone(d.Branches)
		di.Steps[n.ID] = it // the loop's output, for the steps it feeds, is the item
		di.Item, di.ItemIndex, di.ItemCount = it, i+1, len(items)
		di.Loops = maps.Clone(d.Loops) // {{<loop>.item}}: outer loops' items stay readable
		if di.Loops == nil {
			di.Loops = map[string]flow.LoopItem{}
		}
		di.Loops[n.ID] = flow.LoopItem{Item: it, Index: i + 1, Count: len(items)}
		si := maps.Clone(status)
		si[n.ID] = "done"
		err := Walk(ctx, h, fr, body, li, &di, si, item, stopped)
		r := flow.ItemResult{Item: it}
		var parts []string
		for _, p := range gparents {
			if si[p] == "done" {
				parts = append(parts, di.Steps[p])
			}
		}
		r.Output = strings.Join(parts, "\n\n")
		return r, err
	}
	shortOf := func(i int) string {
		short := items[i]
		if len(short) > 60 {
			short = short[:60] + "…"
		}
		return short
	}
	announce := func(i int) {
		h.Publish(fr, "flow.loop", fmt.Sprintf("%s · item %d of %d: %s", title, i+1, len(items), shortOf(i)), map[string]any{"_step": n.ID, "item": i + 1, "items": len(items)})
	}
	par := flow.ParallelOf(*n)
	if why := f.SerialReason(body); par > 1 && why != "" {
		par = 1
		setLoop(func(s *FlowStepState) { s.Notes = append(s.Notes, "One item at a time: "+why+".") })
	}
	var results []flow.ItemResult
	failed := 0
	if par <= 1 {
		for i := range items {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			setLoop(func(s *FlowStepState) { s.Iteration = i + 1 })
			announce(i)
			r, err := runItem(ctx, i, stopped)
			if errors.Is(err, ErrStopped) {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				r.Error = h.Redact(err.Error())
				failed++
				setLoop(func(s *FlowStepState) { s.Failed = failed })
				if !n.ContinueOnError {
					return fail(fmt.Errorf("item %d of %d (%s): %s", i+1, len(items), shortOf(i), r.Error))
				}
			}
			results = append(results, r)
			if *stopped {
				break
			}
		}
	} else {
		var err error
		results, failed, err = runParallel(ctx, len(items), par, runItem, func(i int, started int) {
			setLoop(func(s *FlowStepState) { s.Iteration = started })
			announce(i)
		}, func(nfailed int) { setLoop(func(s *FlowStepState) { s.Failed = nfailed }) }, h.Redact, n.ContinueOnError, stopped)
		if errors.Is(err, ErrStopped) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ie, ok := err.(itemError); ok {
			return fail(fmt.Errorf("item %d of %d (%s): %s", ie.i+1, len(items), shortOf(ie.i), ie.msg))
		}
	}
	setLoop(func(s *FlowStepState) {
		s.Status, s.Ended, s.DurationMS = "done", time.Now(), time.Since(start).Milliseconds()
		if failed > 0 {
			s.Notes = append(s.Notes, fmt.Sprintf("%d of %d items failed; the loop went on", failed, len(items)))
		}
	})
	h.Publish(fr, "flow.step", fmt.Sprintf("%s done: %d item%s", title, len(items), map[bool]string{true: "", false: "s"}[len(items) == 1]),
		map[string]any{"_step": n.ID, "node": n.ID, "kind": "loop", "status": "done", "duration_ms": time.Since(start).Milliseconds()})
	status[n.ID] = "done"
	for _, b := range body {
		status[b] = "done"
	}
	d.Steps[n.ID] = string(list)

	// gather
	gn := *f.Node(g)
	fr.Mu.Lock()
	if fr.Gathered == nil {
		fr.Gathered = map[string][]flow.ItemResult{}
	}
	fr.Gathered[g] = results
	fr.Mu.Unlock()
	out, err := h.RunStep(ctx, fr, &gn, *d, item)
	if err != nil {
		status[g] = "failed"
		return err
	}
	d.Steps[g] = out
	if p := h.OutputFile(fr, g, out); p != "" {
		d.Files[g] = p
	}
	status[g] = "done"
	return nil
}

// fixedNext: the step after id is an Improve step that runs it again, so
// its failure is that step's to fix (it fails if it cannot).
func fixedNext(f *flow.Flow, id string) bool {
	cs := f.Children(id)
	if len(cs) != 1 {
		return false
	}
	c := f.Node(cs[0])
	return c != nil && c.Type == "improve" && flow.ImprovePair(*c) == "before"
}

func WantsReview(fr *Run, n *flow.Node, inLoop bool) bool {
	if fr.NoReview || n.Type == "start" || n.Type == "gather" || n.Type == "improve" { // an Improve step asks for approval itself
		return false
	}
	if inLoop && fr.St.Options.Review != "each" { // once per item would be too many: only marked steps
		return n.Review && fr.St.Options.Review != "none"
	}
	switch fr.St.Options.Review {
	case "none":
		return false
	case "each":
		return true
	case "marked":
		return n.Review
	}
	return n.Review || n.Type == "ai" || (n.Type == "transform" && n.Op == "ai")
}
