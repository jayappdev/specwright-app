package flow

import "fmt"

// ChatflowFrom makes a Chatflow from f: the same inputs and steps, with
// f's outputs replaced by one Chat step. The steps that fed the outputs
// become the chat's setup, so a chat session runs them once and then
// answers questions about their results. Steps after the outputs are left
// out (an output ends a path). f is not changed.
func ChatflowFrom(f Flow, name string) Flow {
	c := f
	c.ID, c.Parent, c.Revision = "", "", 0
	c.Name = name
	c.Description = fmt.Sprintf("Chat about the results of %q: its steps run when a chat starts.", f.Name)
	outputs := map[string]bool{}
	for _, n := range f.Nodes {
		if n.Type == "output" {
			outputs[n.ID] = true
		}
	}
	after := map[string]bool{} // reached only through an output
	for changed := true; changed; {
		changed = false
		for _, e := range f.Edges {
			if (outputs[e.From] || after[e.From]) && !after[e.To] && !outputs[e.To] {
				after[e.To] = true
				changed = true
			}
		}
	}
	// a step also reached another way (not through an output) stays
	for _, e := range f.Edges {
		if !outputs[e.From] && !after[e.From] {
			delete(after, e.To)
		}
	}
	chatID := "chat"
	for k := 2; f.Node(chatID) != nil; k++ {
		chatID = fmt.Sprintf("chat%d", k)
	}
	c.Nodes = nil
	for _, n := range f.Nodes {
		if !outputs[n.ID] && !after[n.ID] {
			c.Nodes = append(c.Nodes, n)
		}
	}
	c.Nodes = append(c.Nodes, Node{ID: chatID, Type: "chat", Title: "Chat",
		Instructions: fmt.Sprintf("The steps before this one are the flow %q; their results are the data of this chat. Answer the person's questions about them, and say when the data does not have the answer.", f.Name),
		Starters:     []string{"Summarise the results", "What stands out?"}})
	c.Edges = nil
	fed := map[string]bool{}
	for _, e := range f.Edges {
		switch {
		case outputs[e.From] || after[e.From] || after[e.To]:
		case outputs[e.To]:
			if !fed[e.From] {
				fed[e.From] = true
				c.Edges = append(c.Edges, Edge{From: e.From, To: chatID, Branch: e.Branch})
			}
		default:
			c.Edges = append(c.Edges, e)
		}
	}
	if len(fed) == 0 { // nothing fed an output: the chat starts from the inputs
		c.Edges = append(c.Edges, Edge{From: "start", To: chatID})
	}
	c.Layout()
	return c
}
