package extension

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A tool's files are kept with Workflow Studio's, in .codegen, which may be a
// link into ~/.flowwright/projects; it works in the Spec workflow's folder
// and finds its own files from there.
func TestToolWorksInTheSpecFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash tool")
	}
	root := t.TempDir()
	kept := filepath.Join(t.TempDir(), "flowwright", "projects", "ws-1234")
	if err := os.MkdirAll(filepath.Join(kept, "tools", "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kept, filepath.Join(root, ".codegen")); err != nil {
		t.Fatal(err)
	}
	code := filepath.Join(root, "legacy-billing")
	_ = os.MkdirAll(code, 0o755)
	_ = os.WriteFile(filepath.Join(code, "VERSION"), []byte("7.1\n"), 0o644)
	s := NewStore(root)
	e, err := s.Save(Extension{Name: "where", Desc: "Where it runs.", Lang: "Bash", Command: "bash .codegen/tools/where.sh",
		Script: "#!/usr/bin/env bash\necho \"dir=$(pwd -P)\"\necho \"version=$(cat VERSION)\"\necho \"ws=$FLOWWRIGHT_WORKSPACE\"\n"})
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(code)
	for i := 0; i < 2; i++ { // the same every time
		res := Exec(context.Background(), root, e, nil, nil, []string{WorkDirEnv + "=" + code}, 10*time.Second)
		if res.Error != "" || res.ExitCode != 0 {
			t.Fatalf("%+v", res)
		}
		for _, want := range []string{"dir=" + real, "version=7.1", "ws=" + root} {
			if !strings.Contains(res.Output, want) {
				t.Fatalf("no %q in:\n%s", want, res.Output)
			}
		}
		if strings.Contains(res.Command, root) {
			t.Fatalf("the command shown should stay as saved: %s", res.Command)
		}
	}
	// no work folder, or one outside the workspace: the workspace itself
	for _, env := range [][]string{nil, {WorkDirEnv + "=" + t.TempDir()}, {WorkDirEnv + "=relative"}} {
		res := Exec(context.Background(), root, e, nil, nil, env, 10*time.Second)
		rr, _ := filepath.EvalSymlinks(root)
		if !strings.Contains(res.Output, "dir="+rr+"\n") {
			t.Fatalf("%v: %s %s", env, res.Output, res.Error)
		}
	}
}

func TestAnchor(t *testing.T) {
	root := filepath.FromSlash("/ws")
	sep := string(os.PathListSeparator)
	got := Anchor(root, []string{"java", "-cp", ".codegen/tools/project/x/lib/*" + sep + "./.codegen/y", "--file=.codegen/z.json", "src/.codegen", "{\"a\":1}", ".codegenx"})
	want := []string{"java", "-cp", filepath.Join(root, ".codegen/tools/project/x/lib/*") + sep + filepath.Join(root, ".codegen/y"),
		"--file=" + filepath.Join(root, ".codegen/z.json"), "src/.codegen", "{\"a\":1}", ".codegenx"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %q, want %q", i, got[i], want[i])
		}
	}
}
