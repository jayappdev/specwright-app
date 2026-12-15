package flowrun

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
)

var itemTagRE = regexp.MustCompile(`<item n="(\d+)">\n([^\n]*)\n</item>`)

// upperAnswers answers every item in a batch prompt with the item in
// capitals, except the item numbers in skip (once each).
func upperAnswers(skip map[string]bool, prompts *[]string) func(step, prompt string) (string, error) {
	return func(step, prompt string) (string, error) {
		*prompts = append(*prompts, prompt)
		var rows []string
		for _, m := range itemTagRE.FindAllStringSubmatch(prompt, -1) {
			if skip[m[1]] {
				delete(skip, m[1])
				continue
			}
			ans, _ := json.Marshal(strings.ToUpper(m[2]))
			rows = append(rows, fmt.Sprintf(`{"n": %s, "answer": %s}`, m[1], ans))
		}
		return "```json\n[" + strings.Join(rows, ",") + "]\n```", nil
	}
}

func perItemFlow(batch int) *flow.Flow {
	return line(
		flow.Node{ID: "list", Type: "transform", Op: "trim", Source: "{{inputs.rows}}"},
		flow.Node{ID: "tag", Type: "ai", Prompt: "Shout it", PerItem: true, BatchSize: batch},
	)
}

func TestPerItemAnswersInBatches(t *testing.T) {
	a := newFakeApp()
	var prompts []string
	a.answerFn = upperAnswers(map[string]bool{}, &prompts)
	st := exec(t, a, perItemFlow(2), FlowRunOptions{Review: "none", Inputs: map[string]string{"rows": "a\nb\nc\n\nd\ne"}})
	if st.Status != "done" {
		t.Fatalf("status %s %q", st.Status, st.Error)
	}
	if len(prompts) != 3 || !strings.HasPrefix(prompts[0], "Shout it") || strings.Contains(prompts[0], "[in]a") {
		t.Fatalf("prompts %q", prompts)
	}
	var got []ItemAnswer
	if err := json.Unmarshal([]byte(stepIn(st, "tag").Output), &got); err != nil || len(got) != 5 {
		t.Fatalf("%v %s", err, stepIn(st, "tag").Output)
	}
	if string(got[0].Item) != `"a"` || string(got[4].Answer) != `"E"` {
		t.Fatalf("%s %s", got[0].Item, got[4].Answer)
	}
	if s := stepIn(st, "tag"); s.Usage.ModelCalls != 3 {
		t.Fatalf("usage %+v", s.Usage)
	}
}

func TestPerItemAsksAgainForLeftOutItems(t *testing.T) {
	a := newFakeApp()
	var prompts []string
	a.answerFn = upperAnswers(map[string]bool{"2": true}, &prompts)
	st := exec(t, a, perItemFlow(0), FlowRunOptions{Review: "none", Inputs: map[string]string{"rows": `[{"id":1},{"id":2},{"id":3}]`}})
	if st.Status != "done" || len(prompts) != 2 {
		t.Fatalf("status %s %q, %d prompts", st.Status, st.Error, len(prompts))
	}
	if !strings.Contains(prompts[1], `<item n="2">`) || strings.Contains(prompts[1], `<item n="1">`) {
		t.Fatalf("second prompt %q", prompts[1])
	}
	var got []ItemAnswer
	_ = json.Unmarshal([]byte(stepIn(st, "tag").Output), &got)
	var item bytes.Buffer
	_ = json.Compact(&item, got[1].Item)
	if len(got) != 3 || item.String() != `{"id":2}` || string(got[1].Answer) != `"{\"ID\":2}"` {
		t.Fatalf("%s", stepIn(st, "tag").Output)
	}
}

func TestPerItemFailsWhenAnItemStaysUnanswered(t *testing.T) {
	a := newFakeApp()
	a.answerFn = func(step, prompt string) (string, error) {
		return `[{"n": 1, "answer": "x"}, {"n": 9, "answer": "y"}]`, nil
	}
	st := exec(t, a, perItemFlow(5), FlowRunOptions{Review: "none", Inputs: map[string]string{"rows": "a\nb"}})
	if st.Status != "failed" || !strings.Contains(st.Error, "no answer for item 2 of 2") {
		t.Fatalf("status %s %q", st.Status, st.Error)
	}
}

func TestBatchPromptAsksForTheShape(t *testing.T) {
	n := &flow.Node{OutputSchema: &flow.Schema{Type: "object", Properties: flow.Props{{Name: "label", Schema: &flow.Schema{Type: "string"}}}}}
	p := batchPrompt("Classify", n, []string{"x", "y", "z"}, []int{1, 2})
	if !strings.Contains(p, "these 2 items") || !strings.Contains(p, "<item n=\"3\">\nz\n</item>") || !strings.Contains(p, "{label: string}") || strings.Contains(p, "\nx\n") {
		t.Fatal(p)
	}
}
