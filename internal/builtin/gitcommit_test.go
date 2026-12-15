package builtin

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitRepoWithRemote is a box whose workspace is a git repository on main
// with a bare repository as origin.
func gitRepoWithRemote(t *testing.T) (*Box, string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"} {
		t.Setenv(k, v)
	}
	b, root := box(t)
	gitCommitAll(t, root)
	remote := filepath.Join(t.TempDir(), "origin.git")
	gitIn(t, filepath.Dir(remote), "init", "-q", "--bare", "-b", "main", remote)
	gitIn(t, root, "remote", "add", "origin", remote)
	gitIn(t, root, "push", "-q", "origin", "main")
	return b, root, remote
}

func TestGitCommitBranchPush(t *testing.T) {
	b, root, remote := gitRepoWithRemote(t)

	out := call(t, b, "git_commit", map[string]any{"action": "branch", "branch": "feature/orders"})
	if !strings.Contains(out, "Created the branch feature/orders") {
		t.Fatal(out)
	}
	writeFiles(t, root, map[string]string{"web/app.ts": "export const x = 1\n", "notes.txt": "keep out\n"})
	if err := callErr(t, b, "git_commit", map[string]any{"action": "commit"}); err == nil || !strings.Contains(err.Error(), "message") {
		t.Fatalf("want message required, got %v", err)
	}
	if err := callErr(t, b, "git_commit", map[string]any{"action": "commit", "message": "x"}); err == nil || !strings.Contains(err.Error(), "nothing to commit") {
		t.Fatalf("nothing staged: got %v", err)
	}
	out = call(t, b, "git_commit", map[string]any{"action": "commit", "message": "Place orders by id", "files": []any{"web/app.ts"}})
	if !strings.Contains(out, "Committed on feature/orders:") || !strings.Contains(out, "Place orders by id") || !strings.Contains(out, "1 file changed") {
		t.Fatal(out)
	}
	if st := gitIn(t, root, "status", "--porcelain"); !strings.Contains(st, "notes.txt") {
		t.Fatalf("a file not named was committed: %q", st)
	}

	out = call(t, b, "git_commit", map[string]any{"action": "push"})
	if out != "Pushed feature/orders to origin." {
		t.Fatal(out)
	}
	if got := gitIn(t, remote, "log", "-1", "--format=%s", "feature/orders"); got != "Place orders by id" {
		t.Fatalf("remote has %q", got)
	}

	// A push the remote refuses is reported, never forced.
	other := filepath.Join(t.TempDir(), "other")
	gitIn(t, filepath.Dir(other), "clone", "-q", "-b", "feature/orders", remote, other)
	writeFiles(t, other, map[string]string{"other.txt": "x\n"})
	gitIn(t, other, "add", "-A")
	gitIn(t, other, "commit", "-q", "-m", "someone else")
	gitIn(t, other, "push", "-q", "origin", "feature/orders")
	call(t, b, "git_commit", map[string]any{"action": "commit", "message": "mine", "all": true})
	err := callErr(t, b, "git_commit", map[string]any{"action": "push"})
	if err == nil || !strings.Contains(err.Error(), "the remote has commits this branch does not") {
		t.Fatalf("got %v", err)
	}
	if got := gitIn(t, remote, "log", "-1", "--format=%s", "feature/orders"); got != "someone else" {
		t.Fatalf("the remote's commit was overwritten: %q", got)
	}

	for _, bad := range []map[string]any{
		{"action": "branch", "branch": "-D"},
		{"action": "branch", "branch": "a..b"},
		{"action": "push", "remote": "--force"},
		{"action": "push", "remote": "nowhere"},
		{"action": "push", "branch": "no-such-branch"},
		{"action": "rebase"},
	} {
		if err := callErr(t, b, "git_commit", bad); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

func TestGitCommitRefusesSecrets(t *testing.T) {
	b, root, _ := gitRepoWithRemote(t)
	key := "sk_live_" + "4eC39HqLyjWDarjtT1zdp7dc"
	writeFiles(t, root, map[string]string{"config.js": "const stripe = \"" + key + "\"\n"})
	err := callErr(t, b, "git_commit", map[string]any{"action": "commit", "message": "config", "all": true})
	if err == nil || !strings.Contains(err.Error(), "config.js:1") || strings.Contains(err.Error(), key) {
		t.Fatalf("want a refusal naming the line without the value, got %v", err)
	}
	if n := gitIn(t, root, "rev-list", "--count", "HEAD"); n != "1" {
		t.Fatalf("a commit was made: %s commits", n)
	}
}

func TestGitPullRequest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as gh")
	}
	b, root, _ := gitRepoWithRemote(t)
	call(t, b, "git_commit", map[string]any{"action": "branch", "branch": "fix-total"})
	writeFiles(t, root, map[string]string{"web/app.ts": "export const total = 2\n"})
	call(t, b, "git_commit", map[string]any{"action": "commit", "message": "Fix the total", "all": true})

	if err := callErr(t, b, "git_commit", map[string]any{"action": "pull_request", "title": "x", "branch": "main"}); err == nil || !strings.Contains(err.Error(), "into itself") {
		t.Fatalf("got %v", err)
	}

	bin := t.TempDir()
	argsFile := filepath.Join(bin, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\necho https://github.com/acme/shop/pull/42\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gitPath, _ := exec.LookPath("git")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Dir(gitPath))
	out := call(t, b, "git_commit", map[string]any{"action": "pull_request", "title": "Fix the total", "body": "Totals were off by one.", "draft": true})
	if !strings.Contains(out, "Pushed fix-total to origin.") || !strings.Contains(out, "Opened the pull request: https://github.com/acme/shop/pull/42") {
		t.Fatal(out)
	}
	got, _ := os.ReadFile(argsFile)
	for _, want := range []string{"--title\nFix the total\n", "--base\nmain\n", "--head\nfix-total\n", "--draft"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("gh got %q, want %q in it", got, want)
		}
	}
}

func TestCompareURL(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:acme/shop.git":      "https://github.com/acme/shop/compare/main...fix?expand=1",
		"https://github.com/acme/shop":      "https://github.com/acme/shop/compare/main...fix?expand=1",
		"https://gitlab.com/acme/shop.git":  "",
		"/tmp/origin.git":                   "",
		"https://github.com/acme/shop/more": "",
	} {
		if got := compareURL(remote, "main", "fix"); got != want {
			t.Errorf("%s: got %q, want %q", remote, got, want)
		}
	}
}

func TestGitCommitSendsOut(t *testing.T) {
	for a, want := range map[string]bool{"commit": false, "branch": false, "push": true, "pull_request": true} {
		if got, _ := SendsOut("git_commit", map[string]any{"action": a}); got != want {
			t.Errorf("%s: sends out %v, want %v", a, got, want)
		}
	}
	_, desc := SendsOut("git_commit", map[string]any{"action": "pull_request", "branch": "fix", "base": "main", "title": "Fix it"})
	if desc != `push fix to origin and open a pull request into main: "Fix it"` {
		t.Errorf("got %q", desc)
	}
}
