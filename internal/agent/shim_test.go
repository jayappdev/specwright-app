package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// npm's cmd-shim output for @github/copilot, as installed on Windows.
const copilotShim = `@ECHO off
GOTO start
:find_dp0
SET dp0=%~dp0
EXIT /b
:start
SETLOCAL
CALL :find_dp0

IF EXIST "%dp0%\node.exe" (
  SET "_prog=%dp0%\node.exe"
) ELSE (
  SET "_prog=node"
  SET PATHEXT=%PATHEXT:;.JS;=;%
)

endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & "%_prog%"  "%dp0%\node_modules\@github\copilot\npm-loader.js" %*
`

func TestNpmShimScript(t *testing.T) {
	got, ok := npmShimScript("/npm", copilotShim)
	want := filepath.Join("/npm", "node_modules", "@github", "copilot", "npm-loader.js")
	if !ok || got != want {
		t.Fatalf("got %q %v, want %q", got, ok, want)
	}
	if _, ok := npmShimScript("/npm", "@echo off\r\nC:\\tools\\copilot.exe %*\r\n"); ok {
		t.Fatal("a shim that runs no script was read as one")
	}
}

// A multi-line prompt must not go through cmd.exe: the shim is replaced by
// node and its script, which take the arguments as they are.
func TestShimTarget(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "node_modules", "@github", "copilot", "npm-loader.js")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("//"), 0o644); err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(dir, "node.exe")
	if err := os.WriteFile(node, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "copilot.cmd")
	if err := os.WriteFile(shim, []byte(copilotShim), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, pre := shimTarget(shim)
	if bin != node || len(pre) != 1 || pre[0] != script {
		t.Fatalf("got %q %q", bin, pre)
	}
	// anything else runs as it is
	if bin, pre := shimTarget(filepath.Join(dir, "copilot.exe")); bin != filepath.Join(dir, "copilot.exe") || pre != nil {
		t.Fatalf("got %q %q", bin, pre)
	}
	os.Remove(script) // a shim whose script is gone: leave it to the shim
	if bin, _ := shimTarget(shim); bin != shim {
		t.Fatalf("got %q", bin)
	}
}

// Copilot answering in plain text (it did not take --output-format json)
// still gives the run its answer.
func TestCopilotJSONPlainAnswer(t *testing.T) {
	var texts []string
	p := &copilotJSON{emit: func(e Event) {
		if e.Type == "model.text" {
			texts = append(texts, e.Data["text"].(string))
		}
	}, names: map[string]string{}, started: map[string]time.Time{}}
	for _, l := range []string{"Hello there.", "", "Second paragraph.\r"} {
		p.line(l)
	}
	p.plainAnswer()
	if want := "Hello there.\n\nSecond paragraph."; p.res.Text != want || len(texts) != 1 || texts[0] != want {
		t.Fatalf("text %q, events %q", p.res.Text, texts)
	}
	// with a JSON answer, stray plain lines are not the answer
	p = &copilotJSON{emit: func(Event) {}, names: map[string]string{}, started: map[string]time.Time{}}
	p.line("warning: something")
	p.line(`{"type":"assistant.message","data":{"content":"The answer"}}`)
	p.plainAnswer()
	if p.res.Text != "The answer" {
		t.Fatalf("text %q", p.res.Text)
	}
}
