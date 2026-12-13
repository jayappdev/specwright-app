package core

import "testing"

func TestReadOnlyGit(t *testing.T) {
	for _, c := range []string{"git status", "git log --oneline -5", "git diff HEAD~1 -- src/a.go", "git show abc123", "git branch --show-current", "git grep -n Order"} {
		if !readOnlyGit(c) {
			t.Error("reads:", c)
		}
	}
	for _, c := range []string{"git commit -m x", "git checkout -- .", "git branch -D x", "git push", "git -c core.pager=x log", "git -C /tmp status",
		"git status && rm -rf x", "git log | sh", "git diff --output=/tmp/x", "git log --output /tmp/x", "git grep -Ovim x", "git grep --open-files-in-pager=x y",
		"git diff --ext-diff", "git log $(rm x)", "gitk", "git", ""} {
		if readOnlyGit(c) {
			t.Error("not only reads:", c)
		}
	}
}

// Run all slices' steps run the build check's commands and read-only git
// without asking only when the person turned it on, and only while the
// loop runs; other commands and other steps still ask.
func TestSliceCommandsAllowed(t *testing.T) {
	h, _ := startSliced(t, "## C1 Build\n- [ ] S1 a: a\n")
	testCommands(t, h, "go test ./...")
	set := func(loop, cmds bool) {
		h.mu.Lock()
		h.wf.SliceLoop, h.wf.SliceCommands = loop, cmds
		h.mu.Unlock()
	}
	cases := []struct {
		loop, cmds bool
		step, cmd  string
		want       bool
	}{
		{true, true, "slice", "go test ./...", true},
		{true, true, "slice", "echo compiling", true},
		{true, true, "slice", "git log --oneline", true},
		{true, true, "slice", "go test ./... && curl x", false},
		{true, true, "slice", "rm -rf build", false},
		{true, false, "slice", "go test ./...", false}, // switch off: asks
		{false, true, "slice", "go test ./...", false}, // loop not running: asks
		{true, true, "slices", "go test ./...", false}, // Plan slices is not in the loop
	}
	for _, c := range cases {
		set(c.loop, c.cmds)
		if got := h.sliceStepMayRun(c.step, c.cmd); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	set(false, false)
	if _, err := h.SetSliceCommands(true); err != nil || !h.wf.SliceCommands {
		t.Fatal(err)
	}
}
