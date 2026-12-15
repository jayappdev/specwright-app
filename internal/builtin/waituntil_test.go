package builtin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func instantWaits(t *testing.T, each func()) {
	old := waitSleep
	waitSleep = func(ctx context.Context, d time.Duration) error {
		if each != nil {
			each()
		}
		return ctx.Err()
	}
	t.Cleanup(func() { waitSleep = old })
}

func TestWaitUntilAnAddress(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("method %s", r.Method)
		}
		switch n.Add(1) {
		case 1:
			w.WriteHeader(503)
		case 2:
			_, _ = w.Write([]byte(`{"build": {"state": "running"}}`))
		default:
			_, _ = w.Write([]byte(`{"build": {"state": "passed", "id": 7}}`))
		}
	}))
	defer srv.Close()
	instantWaits(t, nil)
	b, _ := box(t)
	out := call(t, b, "wait_until", map[string]any{"url": srv.URL + "/b/7", "json_path": "build.state", "in": []any{"passed", "failed"}})
	if !strings.HasPrefix(out, "Met after 3 checks") || !strings.Contains(out, "build.state = passed") {
		t.Fatalf("%s", out)
	}
	// a body is never sent
	n.Store(10)
	if err := callErr(t, b, "wait_until", map[string]any{"url": srv.URL, "method": "POST"}); err == nil || !strings.Contains(err.Error(), "only reads") {
		t.Fatal(err)
	}
}

func TestWaitUntilGivesUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"state": "running"}`))
	}))
	defer srv.Close()
	instantWaits(t, func() { time.Sleep(300 * time.Millisecond) })
	b, _ := box(t)
	a := map[string]any{"url": srv.URL, "json_path": "state", "not_equals": "running", "timeout_seconds": 1, "interval_seconds": 1}
	if err := callErr(t, b, "wait_until", a); err == nil || !strings.Contains(err.Error(), `state is still "running"`) {
		t.Fatal(err)
	}
	a["if_timeout"], a["format"] = "continue", "json"
	if out := call(t, b, "wait_until", a); !strings.Contains(out, `"met":false`) && !strings.Contains(out, `"met": false`) {
		t.Fatal(out)
	}
}

func TestWaitUntilAFile(t *testing.T) {
	b, root := box(t)
	checks := 0
	instantWaits(t, func() {
		checks++
		if checks == 2 {
			_ = os.WriteFile(filepath.Join(root, "out", "done.txt"), []byte("export finished: 42 rows"), 0o644)
		}
	})
	_ = os.MkdirAll(filepath.Join(root, "out"), 0o755)
	out := call(t, b, "wait_until", map[string]any{"path": "out/done.txt", "contains": "finished"})
	if !strings.HasPrefix(out, "Met after 3 checks") || !strings.Contains(out, "42 rows") {
		t.Fatal(out)
	}
	for _, a := range []map[string]any{{}, {"url": "http://x", "path": "y"}, {"path": "../outside"}, {"path": "a", "equals": "x"}} {
		if err := callErr(t, b, "wait_until", a); err == nil {
			t.Errorf("%v should fail", a)
		}
	}
}
