package extension

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A built-in tool's call goes straight to /builtin: no list of every tool first.
func TestToolCLIBuiltinCallIsOneRequest(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.Method+" "+r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/builtin":
			var req struct{ Name string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(BuiltinResult{Output: "ran " + req.Name})
		case "/builtins":
			_ = json.NewEncoder(w).Encode([]BuiltinInfo{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CODEGEN_BRIDGE_URL", srv.URL)
	t.Setenv("CODEGEN_BRIDGE_TOKEN", "t")
	var out, errb bytes.Buffer
	if code := RunToolCLI([]string{"read_file", `{"path":"a.txt"}`}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "ran read_file") {
		t.Fatalf("output: %q", out.String())
	}
	if len(paths) != 1 || paths[0] != "POST /builtin" {
		t.Fatalf("requests: %v, want one POST /builtin", paths)
	}
}
