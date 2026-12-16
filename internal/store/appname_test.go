package store

import "testing"

func TestIsAppName(t *testing.T) {
	for _, c := range []struct {
		name, self string
		want       bool
	}{
		{"headless", "FlowWright", true}, // the app sees the command-line runner
		{"headless", "WorkflowStudio", true},
		{"WorkflowStudio", "headless", true},
		{"FlowWright", "headless", true},   // and the other way round
		{"store.test", "store.test", true}, // this program
		{"flowwright-dev-", "flowwright-dev-build", true},
		{"bash", "FlowWright", false}, // a reused process id
		{"", "FlowWright", false},
		{"WorkflowStudio.exe", "store.test.exe", true}, // Windows names
		{"store.test.exe", "store.test.exe", true},
		{"cmd.exe", "WorkflowStudio.exe", false},
	} {
		if got := isAppName(c.name, c.self); got != c.want {
			t.Errorf("isAppName(%q, %q) = %v", c.name, c.self, got)
		}
	}
}
