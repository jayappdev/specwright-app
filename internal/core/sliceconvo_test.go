package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/agent"
)

// sliceAgent is an agent for one work folder: it ticks the slice it is
// told to (unless tick is false), names a conversation, and remembers the
// requests it got.
type sliceAgent struct {
	folder string
	n      int
	tick   bool
	fail   func(agent.Request) error
	reqs   []agent.Request
	usage  []map[string]any // run.usage it reports, one per run
	soFar  bool
}

func (a *sliceAgent) Name() string { return "claude" }
func (a *sliceAgent) Status(context.Context) agent.Status {
	return agent.Status{Name: "claude", Available: true}
}
func (a *sliceAgent) Run(_ context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	a.reqs = append(a.reqs, req)
	if a.fail != nil {
		if err := a.fail(req); err != nil {
			return agent.Result{}, err
		}
	}
	if a.tick {
		_ = setTick(filepath.Join(a.folder, "slices.md"), a.n, true)
	}
	if i := len(a.reqs) - 1; i < len(a.usage) {
		emit(agent.Event{Type: "run.usage", Summary: "Copilot: usage", Data: a.usage[i]})
	}
	sid := req.SessionID
	if sid == "" {
		sid = "new-" + string(rune('a'+len(a.reqs)))
	}
	return agent.Result{SessionID: sid, UsageSoFar: a.soFar && req.Resume}, nil
}

func sliceFolder(t *testing.T, md string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "slices.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

const twoCaps = "## C1 Money\n- [ ] S1 a: a\n- [ ] S2 b: b\n## C2 Orders\n- [ ] S3 c: c\n"

func warmRun(t *testing.T, convos *sliceConvos, a *sliceAgent, n int, model string, now time.Time) agent.Request {
	t.Helper()
	var s Slice
	for _, x := range readSlices(a.folder) {
		if x.N == n {
			s = x
		}
	}
	a.n = n
	w := &sliceWarm{Driver: a, convos: convos, folder: a.folder, slice: s, now: func() time.Time { return now }}
	if _, err := w.Run(context.Background(), agent.Request{Prompt: "/flowwright.slice do it", SessionID: "runner-" + model, Model: model}, func(agent.Event) {}); err != nil {
		t.Fatal(err)
	}
	return a.reqs[len(a.reqs)-1]
}

// The slices of a capability continue one conversation; the next
// capability starts a new one.
func TestSliceConversationByCapability(t *testing.T) {
	a := &sliceAgent{folder: sliceFolder(t, twoCaps), tick: true}
	convos, now := newSliceConvos(), time.Now()
	r1 := warmRun(t, convos, a, 1, "m", now)
	if r1.Resume || r1.SessionID != "runner-m" {
		t.Fatalf("S1 starts a conversation: %+v", r1)
	}
	r2 := warmRun(t, convos, a, 2, "m", now)
	if !r2.Resume || r2.SessionID != "runner-m" {
		t.Fatalf("S2 continues S1's: %+v", r2)
	}
	if !strings.HasPrefix(r2.Prompt, "/flowwright.slice do it") || !strings.Contains(r2.Prompt, "This run continues the conversation of S1") || !strings.Contains(r2.Prompt, "go straight to S2") {
		t.Fatalf("the command stays first and the note says so: %q", r2.Prompt)
	}
	if c, _ := convos.get(a.folder); !reflect.DeepEqual(c.Slices, []int{1, 2}) {
		t.Fatal(c.Slices)
	}
	r3 := warmRun(t, convos, a, 3, "m", now)
	if r3.Resume || strings.Contains(r3.Prompt, "continues the conversation") {
		t.Fatalf("C2 starts afresh: %+v", r3)
	}
}

// Another model, a long pause, a long conversation or a slice that did
// not pass start a new conversation.
func TestSliceConversationStartsAfresh(t *testing.T) {
	now := time.Now()
	t.Run("model", func(t *testing.T) {
		a := &sliceAgent{folder: sliceFolder(t, twoCaps), tick: true}
		convos := newSliceConvos()
		warmRun(t, convos, a, 1, "m", now)
		if r := warmRun(t, convos, a, 2, "other", now); r.Resume {
			t.Fatal("another model: a new conversation")
		}
	})
	t.Run("pause", func(t *testing.T) {
		a := &sliceAgent{folder: sliceFolder(t, twoCaps), tick: true}
		convos := newSliceConvos()
		warmRun(t, convos, a, 1, "m", now)
		if r := warmRun(t, convos, a, 2, "m", now.Add(sliceConvoIdle+time.Minute)); r.Resume {
			t.Fatal("after a long pause: a new conversation")
		}
	})
	t.Run("not passed", func(t *testing.T) {
		a := &sliceAgent{folder: sliceFolder(t, twoCaps)}
		convos := newSliceConvos()
		warmRun(t, convos, a, 1, "m", now)
		if _, ok := convos.get(a.folder); ok {
			t.Fatal("S1 not ticked: nothing to continue")
		}
	})
	t.Run("long", func(t *testing.T) {
		md := "## C1 All\n"
		for i := 1; i <= sliceConvoMax+1; i++ {
			md += "- [ ] S" + string(rune('0'+i)) + " x: x\n"
		}
		a := &sliceAgent{folder: sliceFolder(t, md), tick: true}
		convos := newSliceConvos()
		var resumed []bool
		for i := 1; i <= sliceConvoMax+1; i++ {
			resumed = append(resumed, warmRun(t, convos, a, i, "m", now).Resume)
		}
		if resumed[0] || !resumed[sliceConvoMax-1] || resumed[sliceConvoMax] {
			t.Fatalf("%d slices per conversation: %v", sliceConvoMax, resumed)
		}
	})
}

// A conversation the agent cannot continue: the slice runs again in a new one.
func TestSliceConversationGone(t *testing.T) {
	a := &sliceAgent{folder: sliceFolder(t, twoCaps), tick: true}
	convos, now := newSliceConvos(), time.Now()
	warmRun(t, convos, a, 1, "m", now)
	a.fail = func(r agent.Request) error {
		if r.Resume {
			return errors.New("No conversation found with session ID")
		}
		return nil
	}
	r := warmRun(t, convos, a, 2, "m", now)
	if r.Resume || r.SessionID != "runner-m" || strings.Contains(r.Prompt, "continues the conversation") || len(a.reqs) != 3 {
		t.Fatalf("S2 again, afresh: %+v (%d runs)", r, len(a.reqs))
	}
}

// A continued conversation's usage totals count once.
func TestOwnUsageOfContinuedConversation(t *testing.T) {
	a := &sliceAgent{soFar: true, usage: []map[string]any{
		{"premium_requests": 3, "input_tokens": 1000, "output_tokens": 100, "cached_tokens": 0},
		{"premium_requests": 5, "input_tokens": 2500, "output_tokens": 160, "cached_tokens": 900},
	}}
	o := &ownUsage{Driver: a, convos: newSliceConvos()}
	var got []map[string]any
	emit := func(e agent.Event) {
		if e.Type == "run.usage" {
			got = append(got, e.Data)
		}
	}
	_, _ = o.Run(context.Background(), agent.Request{SessionID: "s1"}, emit)
	_, _ = o.Run(context.Background(), agent.Request{SessionID: "s1", Resume: true}, emit)
	want := []map[string]any{
		{"premium_requests": 3, "input_tokens": 1000, "output_tokens": 100, "cached_tokens": 0},
		{"premium_requests": 2, "input_tokens": 1500, "output_tokens": 60, "cached_tokens": 900},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

// The files a slice names: paths, bare file and type names that are one
// file in the project, and impact.json's files for the slice.
func TestSliceFiles(t *testing.T) {
	proj := t.TempDir()
	for _, f := range []string{"pom.xml", "src/main/java/shop/OrderService.java", "src/main/java/shop/PriceCalc.java",
		"src/main/java/shop/Money.java", "src/test/java/shop/Money.java", "src/main/java/shop/Cart.java", "README.md"} {
		p := filepath.Join(proj, filepath.FromSlash(f))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}
	// git itself, not through sh: a Windows path in a shell command loses
	// its backslashes
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		c := exec.Command("git", args...)
		c.Dir = proj
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	folder := t.TempDir()
	_ = os.WriteFile(filepath.Join(folder, "impact.json"), []byte(`{"files":[{"path":"src/main/java/shop/Cart.java","why":"S2: totals"},{"path":"README.md","why":"S3 docs"},{"path":"gone.txt","why":"S2"}]}`), 0o644)
	s := Slice{N: 2, Name: "Money type", Detail: "use BigDecimal in OrderService and PriceCalc.java, and Money (ambiguous); bump pom.xml; done when src/main/java/shop/OrderService.java compiles"}
	got := sliceFiles(proj, folder, s)
	want := []string{"src/main/java/shop/PriceCalc.java", "pom.xml", "src/main/java/shop/OrderService.java", "src/main/java/shop/Cart.java"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
	note := sliceFilesNote(got, []CodeUnit{{ID: "shop.PriceCalc", File: "app/src/main/java/shop/PriceCalc.java", Summary: "works out prices"}}, "app")
	if !strings.Contains(note, "- src/main/java/shop/PriceCalc.java (shop.PriceCalc: works out prices)") || !strings.Contains(note, "Read them all in one turn") {
		t.Fatal(note)
	}
	if sliceFilesNote(nil, nil, "") != "" {
		t.Fatal("no files: no note")
	}
}
