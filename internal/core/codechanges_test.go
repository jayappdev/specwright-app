package core

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/workflow"
)

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// A piece of work's code changes: since it started (committed, not yet
// committed and new files), one capability's commit, and a file side by
// side. The work's own documents are not code.
func TestCodeChanges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	h, ws := newHub(t)
	if _, err := h.SwitchTrack(workflow.TrackModernize); err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(ws, p)), 0o755)
		if err := os.WriteFile(filepath.Join(ws, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitT(t, ws, "init", "-q")
	write("pricing/pricing.go", "package pricing\n\nfunc A() int64 { return 1 }\n\nfunc B() int64 { return 2 }\n")
	write("old.go", "package x\n")
	gitT(t, ws, "add", "-A")
	gitT(t, ws, "commit", "-q", "-m", "start")
	write("notes.txt", "mine\n") // the person's own change before the work

	// the first step of new work notes the start; the step makes the folder
	start := gitStart(ws, "changes")
	if start == nil || len(start.Dirty) == 0 || start.Dirty[0] != "notes.txt" {
		t.Fatal("start", start)
	}
	recordStart(ws, "changes", start) // no work folder yet: nothing
	write("changes/001-money/slices.md", "## C1 Money type\n- [x] S1 Money: type\n")
	recordStart(ws, "changes", start)
	if !fileExists(filepath.Join(ws, "changes/001-money", startFile)) {
		t.Fatal("start.json")
	}

	// a capability's commit, then more not yet committed, and a new file
	write("pricing/pricing.go", "package pricing\n\ntype Money int64\n\nfunc A() Money { return 1 }\n\nfunc B() int64 { return 2 }\n")
	_ = os.Remove(filepath.Join(ws, "old.go"))
	gitT(t, ws, "add", "-A", "pricing", "old.go")
	gitT(t, ws, "commit", "-q", "-m", "Money type")
	capCommit := gitT(t, ws, "rev-parse", "--short", "HEAD")
	write("pricing/pricing.go", "package pricing\n\ntype Money int64\n\nfunc A() Money { return 1 }\n\nfunc B() Money { return 2 }\n")
	write("pricing/rules_test.go", "package pricing\n\n// a test\n")
	write("baseline/conventions.md", "money is Money\n")

	// the file preview compares with the work's start too: the committed
	// change still shows (with HEAD, only the uncommitted line would)
	fd, err := h.FileChanges("pricing/pricing.go")
	if err != nil || fd.Since != "this work started" {
		t.Fatal(err, fd)
	}
	adds := 0
	for _, r := range fd.Rows {
		if r.Op == "add" || r.Op == "chg" {
			adds++
		}
	}
	if adds < 3 {
		t.Fatalf("since the start: %+v", fd.Rows)
	}
	c, err := h.CodeChanges("", "")
	if err != nil || !c.Git || c.Since != "start" || c.From != start.Commit {
		t.Fatal(err, c)
	}
	got := map[string]ChangedFile{}
	for _, f := range c.Files {
		got[f.Path] = f
	}
	if len(got) != 4 || got["pricing/pricing.go"].Status != "modified" || got["old.go"].Status != "deleted" ||
		got["pricing/rules_test.go"].Status != "added" || got["pricing/rules_test.go"].Added != 3 || !got["notes.txt"].Before {
		t.Fatalf("since the start, work documents left out: %+v", c.Files)
	}
	if f := got["old.go"]; f.Removed != 1 { // the first file listed: counted too
		t.Fatalf("line counts %+v", f)
	}
	if f := got["pricing/pricing.go"]; f.Added != 4 || f.Removed != 2 {
		t.Fatalf("line counts %+v", f)
	}

	one, err := h.CodeChanges("", capCommit)
	if err != nil || one.Since != "commit" || len(one.Files) != 2 {
		t.Fatalf("one capability's commit: %v %+v", err, one)
	}
	if _, err := h.CodeChanges("", "HEAD; rm -rf /"); err == nil {
		t.Fatal("only a commit's hash goes to git")
	}

	d, err := h.FileCompare("", "pricing/pricing.go", "")
	if err != nil || d.Note != "" {
		t.Fatal(err, d)
	}
	var ops []string
	for _, r := range d.Rows {
		ops = append(ops, r.Op)
	}
	if strings.Join(ops, ",") != "same,same,chg,same,chg,add,add" { // as git lines it up
		t.Fatalf("side by side: %s\n%+v", strings.Join(ops, ","), d.Rows)
	}
	if r := d.Rows[2]; r.Left != "func A() int64 { return 1 }" || r.Right != "type Money int64" || r.L != 3 || r.R != 3 {
		t.Fatalf("a changed line: %+v", r)
	}
	if d, _ := h.FileCompare("", "old.go", ""); len(d.Rows) != 1 || d.Rows[0].Op != "del" {
		t.Fatal("a deleted file", d)
	}
	if d, _ := h.FileCompare("", "pricing/pricing.go", capCommit); len(d.Rows) == 0 || d.Rows[len(d.Rows)-1].Right != "func B() int64 { return 2 }" {
		t.Fatal("the file in one commit", d)
	}
	if _, err := h.FileCompare("", "../secret", ""); err == nil {
		t.Fatal("only the project's files")
	}

	// a work without start.json is compared with the baseline's commit
	_ = os.Remove(filepath.Join(ws, "changes/001-money", startFile))
	write("baseline/commit.txt", start.Commit+"\n")
	if c, _ := h.CodeChanges("", ""); c.Since != "baseline" || len(c.Files) != 4 {
		t.Fatal("from the baseline", c)
	}
	b, _ := json.Marshal(CodeChanges{Files: []ChangedFile{}})
	if strings.Contains(string(b), "null") {
		t.Fatal(string(b))
	}
}

// Git's diff of a file becomes rows side by side: a removal followed by
// an addition is a changed line; line numbers count on each side.
func TestParseUnified(t *testing.T) {
	out := "diff --git a/x b/x\nindex 1..2 100644\n--- a/x\n+++ b/x\n@@ -1,3 +1,4 @@\n a\n-b\n+B\n c\n+d\n\\ No newline at end of file\n"
	rows, bin, note := parseUnified(out)
	var got []string
	for _, r := range rows {
		got = append(got, r.Op+":"+r.Left+"|"+r.Right)
	}
	if bin || note != "" || strings.Join(got, " ") != "same:a|a chg:b|B same:c|c add:|d" || rows[3].R != 4 || rows[3].L != 0 {
		t.Fatal(got, rows)
	}
	if _, bin, _ := parseUnified("diff --git a/x b/x\nBinary files a/x and b/x differ\n"); !bin {
		t.Fatal("binary")
	}
	if rows, _, note := parseUnified(""); rows != nil || note == "" {
		t.Fatal("no change says so")
	}
}
