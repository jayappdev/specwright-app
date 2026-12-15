package mcpclient

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"workflowstudio/internal/mcpclient/mcptest"
)

// TestMain lets the test binary act as an MCP server (mcptest), so the
// client is tested against a real process over standard input and output.
func TestMain(m *testing.M) {
	mcptest.Serve()
	os.Exit(m.Run())
}

func start(t *testing.T) *Client {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dir := t.TempDir()
	c, err := Start(ctx, Server{Argv: []string{exe}, Dir: dir, Env: append(os.Environ(), mcptest.Env, "FAKE_API_KEY=k1")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestListAndCall(t *testing.T) {
	c := start(t)
	if c.Info.Name != "fake" || c.Info.Version != "1.2" {
		t.Errorf("server info = %+v", c.Info)
	}
	ctx := context.Background()
	tools, err := c.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools {
		names = append(names, tl.Name)
	}
	if strings.Join(names, ",") != "echo,fail,roots" {
		t.Fatalf("tools = %v (both pages, sorted)", names)
	}
	r, err := c.CallTool(ctx, "echo", map[string]any{"text": "hi"})
	if err != nil || r.IsError || r.Text != "hi\nsecret=k1" {
		t.Fatalf("echo = %+v, %v", r, err)
	}
	r, err = c.CallTool(ctx, "fail", nil)
	if err != nil || !r.IsError || r.Text != "it went wrong" {
		t.Fatalf("fail = %+v, %v", r, err)
	}
	r, err = c.CallTool(ctx, "roots", nil)
	if err != nil || !strings.HasPrefix(r.Text, "file://") {
		t.Fatalf("roots = %+v, %v", r, err)
	}
}

func TestStartFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := Start(ctx, Server{Argv: []string{"no-such-mcp-server-xyz"}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing program: %v", err)
	}
	// a program that exits at once: the error says so, with its stderr
	sh := "/bin/sh"
	if _, err := os.Stat(sh); err != nil {
		t.Skip("no /bin/sh")
	}
	_, err := Start(ctx, Server{Argv: []string{sh, "-c", "echo boom >&2; exit 3"}})
	if err == nil || !strings.Contains(err.Error(), "stopped") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("exiting server: %v", err)
	}
}

func TestContentText(t *testing.T) {
	cases := map[string]string{
		`{"type":"image","mimeType":"image/png","data":"AAAA"}`:         "[image, image/png, 4 bytes base64]",
		`{"type":"resource","resource":{"uri":"x://a","text":"body"}}`:  "body",
		`{"type":"resource_link","uri":"file:///a.txt","name":"a.txt"}`: "[link a.txt: file:///a.txt]",
	}
	for in, want := range cases {
		if got := contentText(json.RawMessage(in)); got != want {
			t.Errorf("%s → %q, want %q", in, got, want)
		}
	}
}
