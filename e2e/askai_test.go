//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/core"
)

// An Ask AI turn runs on the CLI, and the run is recorded: in the run
// history, its digest, full-text history search, its events and its
// results folder.
func TestAskAIAndHistory(t *testing.T) {
	a := newApp(t, map[string]string{"price.go": "package shop\n\nfunc Total(c, d int) int { return c * (100 - d) / 100 }\n"})
	const answer = "Total applies a percent discount: zanzibar-pricing."
	script(t, Rule{Match: []string{"What does Total do?"}, Reply: answer})

	id, err := a.RunPrompt("What does Total do?", core.PromptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if e := a.waitEvent(t, id, "run.end"); e.Str("state") != "done" {
		t.Fatalf("run ended %v", e.Data)
	}
	cs := calls(t)
	if len(cs) != 1 || cs[0].Rule != 0 || cs[0].Dir != a.ws && !strings.HasSuffix(cs[0].Dir, a.ws) {
		t.Fatalf("calls %+v", cs)
	}

	// the run history
	eventually(t, "the run is recorded", func() string {
		runs, err := a.Runs(10)
		if err != nil {
			return err.Error()
		}
		for _, r := range runs {
			if r.ID == id {
				if r.State != "done" {
					return "state " + r.State
				}
				return ""
			}
		}
		return "not in Runs"
	})
	digests, err := a.RecentRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	var d *core.RunDigest
	for i := range digests {
		if digests[i].ID == id {
			d = &digests[i]
		}
	}
	if d == nil || d.Kind != "playground" || d.State != "done" || d.Model != "fake-sonnet" || d.Usage.CostUSD <= 0 {
		t.Fatalf("recent run %+v", d)
	}
	// the conversation, as the run's page shows it
	thread, err := a.Thread(id)
	if err != nil || len(thread) != 1 || !strings.Contains(thread[0].Answer, "zanzibar-pricing") || thread[0].Ask != "What does Total do?" {
		t.Fatalf("thread %+v %v", thread, err)
	}
	evs, err := a.RunEvents(id)
	if err != nil {
		t.Fatal(err)
	}
	var text bool
	for _, e := range evs {
		if e.Type == "model.text" && strings.Contains(e.Str("text"), "zanzibar-pricing") {
			text = true
		}
	}
	if !text {
		t.Fatalf("the answer is not in the run's events (%d events)", len(evs))
	}

	// full-text search over history finds the answer
	eventually(t, "history search finds the answer", func() string {
		hits, err := a.SearchHistory("zanzibar", 10)
		if err != nil {
			return err.Error()
		}
		for _, h := range hits {
			if h.Run.ID == id {
				return ""
			}
		}
		return "no hit"
	})

	// its results folder is written in the project
	res, err := a.Results(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res.Abs); err != nil || !strings.HasPrefix(res.Abs, a.ws) {
		t.Fatalf("results %+v: %v", res, err)
	}
	if len(res.Files) == 0 {
		t.Fatalf("no result files in %s", res.Abs)
	}
	var all strings.Builder
	for _, f := range res.Files {
		b, _ := os.ReadFile(filepath.Join(res.Abs, filepath.FromSlash(f)))
		all.Write(b)
	}
	if !strings.Contains(all.String(), "zanzibar-pricing") {
		t.Fatalf("the answer is not in the results %v", res.Files)
	}

	// the usage is counted in the metrics
	eventually(t, "the metrics count the run", func() string {
		m, err := a.Metrics()
		if err != nil {
			return err.Error()
		}
		if m.AllTime.Usage.CostUSD <= 0 {
			return "no cost recorded"
		}
		return ""
	})
}
