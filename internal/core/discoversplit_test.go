package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"workflowstudio/internal/agent"
)

// files: n source files under each folder
func srcFiles(t *testing.T, dir string, n map[string]int) {
	t.Helper()
	for d, k := range n {
		for i := 0; i < k; i++ {
			p := filepath.Join(dir, filepath.FromSlash(d), "f"+string(rune('a'+i%26))+strings.Repeat("x", i/26)+".java")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("class X {}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestProjectModules(t *testing.T) {
	mvn := t.TempDir()
	writeFiles(t, mvn, map[string]string{"pom.xml": "<project><modules><module>orders</module><module> billing/api </module></modules></project>"})
	srcFiles(t, mvn, map[string]int{"orders/src": 3, "billing/api/src": 2})
	got := projectModules(mvn)
	if len(got) != 2 || got[0] != (discoverModule{"orders", "orders", 3}) || got[1] != (discoverModule{"billing-api", "billing/api", 2}) {
		t.Fatalf("%+v", got)
	}
	gr := t.TempDir()
	writeFiles(t, gr, map[string]string{"settings.gradle.kts": "rootProject.name = \"x\"\ninclude(\":app\", \":lib:core\")\ninclude 'web'\n"})
	if got := moduleNames(projectModules(gr)); got != "app, lib-core, web" {
		t.Fatal(got)
	}
	npm := t.TempDir()
	writeFiles(t, npm, map[string]string{"package.json": `{"workspaces":["packages/*"]}`, "packages/ui/index.ts": "x", "packages/api/index.ts": "x"})
	if got := moduleNames(projectModules(npm)); got != "packages-api, packages-ui" {
		t.Fatal(got)
	}
	gm := t.TempDir()
	writeFiles(t, gm, map[string]string{"go.mod": "module x\n", "internal/orders/a.go": "x", "cmd/app/main.go": "x", "web/a.go": "x", ".git/x.go": "x", "vendor/y/a.go": "x"})
	if got := moduleNames(projectModules(gm)); got != "cmd-app, internal-orders, web" {
		t.Fatal(got)
	}
}

func TestDiscoverParts(t *testing.T) {
	if p := discoverParts([]discoverModule{{"a", "a", 70}, {"b", "b", 5}}); p != nil {
		t.Fatal("a small project is one run:", p)
	}
	if p := discoverParts([]discoverModule{{"a", "a", 200}, {"b", "b", 0}}); p != nil {
		t.Fatal("one module with code is one run:", p)
	}
	var ms []discoverModule
	for i, n := range []int{100, 90, 50, 40, 30, 20, 10, 10, 5, 5} {
		ms = append(ms, discoverModule{Name: string(rune('a' + i)), Files: n})
	}
	parts := discoverParts(ms)
	if len(parts) != discoverMaxParts {
		t.Fatal(len(parts))
	}
	n, sizes := 0, []int{}
	for _, p := range parts {
		s := 0
		for _, m := range p {
			s += m.Files
			n++
		}
		sizes = append(sizes, s)
	}
	if n != 10 || sizes[0] != 100 || sizes[1] != 90 {
		t.Fatal(n, sizes)
	}
}

// fakeDiscover writes a part's pages, except those of a module named
// "broken"; it counts how many runs overlap.
type fakeDiscover struct {
	dir         string
	mu          sync.Mutex
	prompts     []string
	now, maxNow int32
}

func (f *fakeDiscover) Name() string                        { return "fake" }
func (f *fakeDiscover) Status(context.Context) agent.Status { return agent.Status{} }
func (f *fakeDiscover) Run(ctx context.Context, req agent.Request, emit func(agent.Event)) (agent.Result, error) {
	n := atomic.AddInt32(&f.now, 1)
	defer atomic.AddInt32(&f.now, -1)
	for {
		m := atomic.LoadInt32(&f.maxNow)
		if n <= m || atomic.CompareAndSwapInt32(&f.maxNow, m, n) {
			break
		}
	}
	f.mu.Lock()
	f.prompts = append(f.prompts, req.Prompt)
	f.mu.Unlock()
	emit(agent.Event{Type: "model.text", Data: map[string]any{"text": "Reading conventions and the code now."}})
	time.Sleep(20 * time.Millisecond)
	if strings.Contains(req.Prompt, "- broken:") {
		return agent.Result{}, errors.New("boom")
	}
	for _, l := range strings.Split(req.Prompt, "\n") {
		if strings.HasPrefix(l, "- ") && strings.Contains(l, ".md)") {
			name := strings.TrimPrefix(strings.SplitN(l, ":", 2)[0], "- ")
			p := filepath.Join(f.dir, baselineDir, "code-units", name+".md")
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			_ = os.WriteFile(p, []byte("### "+name+".X\n"), 0o644)
		}
	}
	return agent.Result{Text: "done"}, nil
}

// Discover on a project with several modules: the pages in parallel
// parts (3 at a time), each in a conversation of its own and its events
// marked, then the step's run, told which pages are there and which to
// write itself.
func TestDiscoverSplit(t *testing.T) {
	h, _ := newHub(t)
	dir := t.TempDir()
	mods := map[string]int{}
	pom := "<project><modules>"
	for _, m := range []string{"orders", "billing", "users", "catalog", "search", "broken", "audit"} {
		mods[m+"/src"] = 20
		pom += "<module>" + m + "</module>"
	}
	writeFiles(t, dir, map[string]string{"pom.xml": pom + "</modules></project>"})
	srcFiles(t, dir, mods)
	wrap := h.discoverSplitFor(dir, "baseline/", "the pricing rules")
	if wrap == nil {
		t.Fatal("not split")
	}
	fake := &fakeDiscover{dir: dir}
	var evs []agent.Event
	var emu sync.Mutex
	res, err := wrap(fake).Run(context.Background(), agent.Request{Prompt: "/flowwright.discover the step", SessionID: "convo-1"}, func(ev agent.Event) {
		emu.Lock()
		evs = append(evs, ev)
		emu.Unlock()
	})
	if err != nil || res.Text != "done" {
		t.Fatal(res, err)
	}
	if len(fake.prompts) != discoverMaxParts+1 || fake.maxNow > discoverParallel || fake.maxNow < 2 {
		t.Fatalf("%d runs, %d at once", len(fake.prompts), fake.maxNow)
	}
	last := fake.prompts[len(fake.prompts)-1]
	if !strings.HasPrefix(last, "/flowwright.discover the step") || !strings.Contains(last, "were written just now") ||
		!strings.Contains(last, "Write the pages of these modules yourself, as said above: broken (broken/).") {
		t.Fatal(last)
	}
	part := fake.prompts[0]
	if !strings.Contains(part, "write baseline/code-units/<module>.md: every code unit") || !strings.Contains(part, "Where to look closer, from the person: the pricing rules") ||
		!strings.Contains(part, "All the modules: ") || strings.HasPrefix(part, "/flowwright") {
		t.Fatal(part)
	}
	marked, failed := 0, false
	for _, ev := range evs {
		if p, _ := ev.Data["part"].(string); p != "" {
			marked++
		}
		if strings.Contains(ev.Summary, "failed (boom); the last run documents its modules") {
			failed = true
		}
	}
	if marked != discoverMaxParts || !failed {
		t.Fatalf("%d marked, failed noted %v", marked, failed)
	}
	// a baseline already there is updated in one run
	writeFiles(t, dir, map[string]string{baselineDir + "/requirements.md": "x"})
	if h.discoverSplitFor(dir, "baseline/", "") != nil {
		t.Fatal("split an update")
	}
}
