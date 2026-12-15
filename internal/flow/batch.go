package flow

// An AI step can answer each item of a list on its own, several items to a
// prompt (Node.PerItem): a Loop around an AI step starts one AI call per
// item, which for a few hundred rows is most of the run's time and cost.

// Limits on the items sent in one prompt: more fit a long context, but a
// long batch makes the AI drop or merge items, and one bad reply then costs
// more to redo.
const (
	DefaultBatchSize = 20
	MaxBatchSize     = 100
)

// BatchSizeOf is how many items n sends per prompt.
func BatchSizeOf(n Node) int {
	if n.BatchSize <= 0 {
		return DefaultBatchSize
	}
	return min(n.BatchSize, MaxBatchSize)
}

// ItemNode is the loop settings an AI step's PerItem input is split with.
func ItemNode(n Node) Node {
	return Node{Type: "loop", Split: n.Split, Field: n.Field, Max: n.Max}
}

// AIOutput is the shape of an AI step's result: its OutputSchema, or for
// PerItem a list of {item, answer} with the schema as each answer.
func AIOutput(n Node) *Schema {
	if !n.PerItem {
		return n.OutputSchema
	}
	answer := n.OutputSchema
	if answer == nil || !answer.Known() {
		answer = &Schema{Type: "string", Description: "the answer for this item"}
	}
	return &Schema{Type: "array", Description: "one entry per item, in order", Items: &Schema{
		Type: "object",
		Properties: Props{
			{Name: "item", Schema: &Schema{Description: "the item as it came in"}},
			{Name: "answer", Schema: answer},
		},
		Required: []string{"item", "answer"},
	}}
}

// checkPerItem: an AI step's PerItem settings.
func (c *validator) checkPerItem(n Node) {
	if !n.PerItem {
		return
	}
	if n.BatchSize < 0 || n.BatchSize > MaxBatchSize {
		c.add(n.ID, "error", "%s: items per prompt must be between 1 and %d.", label(n), MaxBatchSize)
	}
	switch n.Split {
	case "", "auto", "lines", "json", "csv":
	default:
		c.add(n.ID, "error", "%s: the items can be split by line, as JSON or as CSV, not %q.", label(n), n.Split)
	}
	for _, v := range Vars(n.Prompt) {
		if v == "item" || v == "item_index" || v == "item_count" {
			c.add(n.ID, "warning", "%s answers several items in one prompt, so {{%s}} is empty: say what to do with each item, and the items are added below the prompt.", label(n), v)
		}
	}
}
