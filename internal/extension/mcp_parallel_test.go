package extension

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Read-only tool calls the AI makes at once are answered at once; a call
// that may change something still runs alone.
func TestMCPParallelReadOnlyCalls(t *testing.T) {
	var now, most atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := now.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(300 * time.Millisecond)
		now.Add(-1)
		_ = json.NewEncoder(w).Encode(BuiltinResult{Output: "ok"})
	}))
	defer srv.Close()
	t.Setenv("CODEGEN_BRIDGE_URL", srv.URL)
	t.Setenv("CODEGEN_BRIDGE_TOKEN", "t")
	call := func(id int, tool string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":{"path":"a"}}}`, id, tool)
	}
	run := func(lines ...string) (time.Duration, []string) {
		now.Store(0)
		most.Store(0)
		var out strings.Builder
		t0 := time.Now()
		if err := ServeMCP(strings.NewReader(strings.Join(lines, "\n")), &out); err != nil {
			t.Fatal(err)
		}
		return time.Since(t0), strings.Split(strings.TrimSpace(out.String()), "\n")
	}
	took, answers := run(call(1, "read_file"), call(2, "text_search"), call(3, "use_connector"), call(4, "list_directory"))
	if len(answers) != 4 || most.Load() != 4 || took > 900*time.Millisecond {
		t.Fatalf("4 read-only calls: %d answers, %d at once, %s", len(answers), most.Load(), took)
	}
	for id := 1; id <= 4; id++ {
		if !strings.Contains(strings.Join(answers, "\n"), fmt.Sprintf(`"id":%d,`, id)) {
			t.Fatalf("no answer to %d: %v", id, answers)
		}
	}
	took, answers = run(call(1, "edit_file"), call(2, "read_file"), call(3, "create_file"))
	if most.Load() != 1 || took < 850*time.Millisecond {
		t.Fatalf("edits must run alone: %d at once, %s", most.Load(), took)
	}
	for i, a := range answers { // in order: each runs after the one before
		if !strings.Contains(a, fmt.Sprintf(`"id":%d,`, i+1)) {
			t.Fatalf("answer %d out of order: %v", i+1, answers)
		}
	}
}

func TestParallelCall(t *testing.T) {
	for name, want := range map[string]bool{"read_file": true, "use_connector": true, "query_data": true,
		"edit_file": false, "run_command": false, "spec_report": false, ToolName: false, PermissionTool: false, "nope": false} {
		if got := parallelCall(json.RawMessage(fmt.Sprintf(`{"name":%q}`, name))); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
