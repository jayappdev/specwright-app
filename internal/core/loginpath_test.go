package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUseLoginShellPathUsesKeptPathThenRefreshes(t *testing.T) {
	// PATH's separator: ; on Windows
	sep := string(os.PathListSeparator)
	j := func(dirs ...string) string { return strings.Join(dirs, sep) }
	dir := t.TempDir()
	file := filepath.Join(dir, "login-path")
	oldFile, oldShell := loginPathFile, loginShellPath
	t.Cleanup(func() { loginPathFile, loginShellPath = oldFile, oldShell })
	loginPathFile = func() string { return file }
	t.Setenv("PATH", "/usr/bin")

	// first start: nothing kept, so it waits for the shell and keeps its PATH
	loginShellPath = func() string { return j("/opt/a", "/usr/bin") }
	<-UseLoginShellPath()
	if got := os.Getenv("PATH"); got != j("/opt/a", "/usr/bin") {
		t.Fatalf("PATH after first start = %q", got)
	}
	if b, _ := os.ReadFile(file); string(b) != j("/opt/a", "/usr/bin") {
		t.Fatalf("kept = %q", b)
	}

	// next start: the kept PATH is in use before the shell answers
	t.Setenv("PATH", "/usr/bin")
	release := make(chan struct{})
	loginShellPath = func() string { <-release; return j("/opt/b", "/usr/bin") }
	done := UseLoginShellPath()
	if got := os.Getenv("PATH"); got != j("/opt/a", "/usr/bin") {
		t.Fatalf("PATH before the shell answered = %q", got)
	}
	close(release)
	<-done
	if got := os.Getenv("PATH"); !strings.HasPrefix(got, "/opt/b"+sep) || !strings.Contains(got, "/opt/a") {
		t.Fatalf("PATH after refresh = %q", got)
	}
	if b, _ := os.ReadFile(file); string(b) != j("/opt/b", "/usr/bin") {
		t.Fatalf("kept after refresh = %q", b)
	}
}
