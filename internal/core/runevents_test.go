package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/bus"
)

func TestBriefEvents(t *testing.T) {
	long := strings.Repeat("é", 5000) // more than max, in characters and bytes
	answer := strings.Repeat("answer ", 2000)
	evs := []bus.Event{
		{Seq: 1, Type: "prompt.compose", Data: map[string]any{"prompt": long, "round": 1}},
		{Seq: 2, Type: "tool.result", Data: map[string]any{"tool": "read", "output": map[string]any{"text": long, "lines": []any{long, "ok"}}}},
		{Seq: 3, Type: "model.text", Data: map[string]any{"text": answer}},
		{Seq: 4, Type: "run.end", Data: map[string]any{"state": "done"}},
	}
	got := briefEvents(evs, 100)
	p := got[0].Data["prompt"].(string)
	if !strings.HasPrefix(p, strings.Repeat("é", 100)+"\n…(4900 more characters") || got[0].Data["clipped"] != true || got[0].Data["round"] != 1 {
		t.Fatalf("prompt not cut at 100 characters: %q…", p[:min(len(p), 260)])
	}
	out := got[1].Data["output"].(map[string]any)
	if len(out["text"].(string)) > 400 || len(out["lines"].([]any)[0].(string)) > 400 || out["lines"].([]any)[1] != "ok" {
		t.Fatal("nested values not cut")
	}
	if got[2].Data["text"] != answer {
		t.Fatal("the answer was cut")
	}
	if _, ok := got[3].Data["clipped"]; ok {
		t.Fatal("a short event is marked clipped")
	}
	if len(evs[0].Data["prompt"].(string)) != len(long) {
		t.Fatal("the recorded events were changed")
	}
}
