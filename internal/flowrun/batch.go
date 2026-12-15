package flowrun

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

// ItemAnswer is one entry of a PerItem AI step's result.
type ItemAnswer struct {
	Item   json.RawMessage `json:"item"`
	Answer json.RawMessage `json:"answer"`
}

// perItemStep runs an AI step that answers each item of its input on its
// own, flow.BatchSizeOf(n) items to a prompt. Items the AI leaves out of a
// reply are asked again once in a batch of their own; a step whose items
// still go unanswered fails, so the steps after it never get a list with
// holes they cannot see.
func (x *Runner) perItemStep(ctx context.Context, fr *Run, n *flow.Node, d flow.Data, parents int) (string, store.Usage, error) {
	var u store.Usage
	items, err := flow.SplitItems(d.Input, flow.ItemNode(*n))
	if err != nil {
		return "", u, fmt.Errorf("the items to answer: %v", err)
	}
	if len(items) == 0 {
		return "[]", u, nil
	}
	// The prompt says what to do with each item; the items go below it,
	// so the whole input is not sent again with every batch.
	base := *n
	base.OutputSchema = nil
	dd := d
	dd.Input = ""
	head := x.Agent.StepPrompt(fr.Flow, &base, dd, parents)
	model := textutil.FirstNonEmpty(n.Model, fr.St.Options.Model)
	answers := make([]json.RawMessage, len(items))
	size := flow.BatchSizeOf(*n)
	batches := (len(items) + size - 1) / size
	ask := func(idx []int, round string) error {
		bctx, cancel := context.WithTimeout(ctx, StepTimeout(fr.St.Options, n))
		defer cancel()
		reply, bu, err := x.Agent.Ask(bctx, fr, n.ID, batchPrompt(head, n, items, idx), model)
		u.Add(bu)
		if err != nil {
			return err
		}
		got := parseBatch(reply, idx)
		for i, a := range got {
			answers[i] = a
		}
		x.Pub.Publish(fr, "flow.step", fmt.Sprintf("%s: answered %d of %d items%s", textutil.FirstNonEmpty(n.Title, n.ID), len(got), len(idx), round), map[string]any{"_step": n.ID, "node": n.ID, "kind": n.Type, "status": "running"})
		return nil
	}
	for b := 0; b < batches; b++ {
		var idx []int
		for i := b * size; i < min(len(items), (b+1)*size); i++ {
			idx = append(idx, i)
		}
		fr.Update(func(st *FlowRunState) {
			s := fr.Step(n.ID)
			s.Iteration, s.Iterations = idx[0]+1, len(items)
		})
		x.Pub.State(fr)
		if err := ask(idx, fmt.Sprintf(" (batch %d of %d)", b+1, batches)); err != nil {
			return "", u, err
		}
	}
	var missing []int
	for i, a := range answers {
		if a == nil {
			missing = append(missing, i)
		}
	}
	for start := 0; start < len(missing); start += size { // one more try for what was left out
		if err := ask(missing[start:min(len(missing), start+size)], " (asked again)"); err != nil {
			return "", u, err
		}
	}
	var left []string
	out := make([]ItemAnswer, len(items))
	for i, it := range items {
		if answers[i] == nil {
			left = append(left, fmt.Sprint(i+1))
		}
		out[i] = ItemAnswer{Item: itemJSON(it), Answer: answers[i]}
	}
	if len(left) > 0 {
		return "", u, fmt.Errorf("the AI gave no answer for item %s of %d", strings.Join(left, ", "), len(items))
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return string(b), u, nil
}

// batchPrompt is head followed by the items idx, numbered, and how to reply.
func batchPrompt(head string, n *flow.Node, items []string, idx []int) string {
	var b strings.Builder
	b.WriteString(head)
	fmt.Fprintf(&b, "\n\n## Items\nDo the above for each of these %d items on its own. Each item is between its <item n=\"…\"> tags.\n\n", len(idx))
	for _, i := range idx {
		fmt.Fprintf(&b, "<item n=\"%d\">\n%s\n</item>\n", i+1, items[i])
	}
	shape := `the answer for that item as text`
	if n.OutputSchema != nil && n.OutputSchema.Known() {
		shape = "the answer for that item as JSON in this shape: " + n.OutputSchema.Compact()
	}
	fmt.Fprintf(&b, "\nReply with only a JSON array, with no explanation and no code fences: one entry per item, {\"n\": <the item's number>, \"answer\": %s}.", shape)
	return b.String()
}

// parseBatch reads a batch reply: the answers by item index, for the items
// in idx only (an AI that numbers its own way gives nothing, and those
// items are asked again).
func parseBatch(reply string, idx []int) map[int]json.RawMessage {
	var rows []struct {
		N      json.Number     `json:"n"`
		Answer json.RawMessage `json:"answer"`
	}
	got := map[int]json.RawMessage{}
	if json.Unmarshal([]byte(JSONReply(reply)), &rows) != nil {
		return got
	}
	want := map[int]bool{}
	for _, i := range idx {
		want[i] = true
	}
	for _, r := range rows {
		k, err := r.N.Int64()
		i := int(k) - 1
		if err != nil || !want[i] || len(r.Answer) == 0 || string(r.Answer) == "null" {
			continue
		}
		got[i] = r.Answer
	}
	return got
}

// itemJSON is an item as it goes into the result: JSON when it is (a row
// of a JSON array or CSV), else a string.
func itemJSON(it string) json.RawMessage {
	t := strings.TrimSpace(it)
	if (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(t)) {
		return json.RawMessage(t)
	}
	b, _ := json.Marshal(it)
	return b
}
