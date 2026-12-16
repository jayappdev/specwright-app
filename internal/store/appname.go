package store

import "strings"

// appNames are the programs that are Flow Studio besides this one: the app
// and the command-line runner share the history and the claims, so each
// must see the other as alive (a headless run marked the app's running
// runs interrupted, and took over its claims, when only this program's own
// name counted).
var appNames = []string{"WorkflowStudio", "FlowWright", "headless"} // FlowWright: a build from before the rename

// isAppName: name, as ps gives it, is this program (self) or one of
// appNames.
func isAppName(name, self string) bool {
	// Windows names end in .exe; ps on Unix gives none.
	name, self = trimExe(name), trimExe(self)
	if name == "" || name == "." {
		return false
	}
	for _, n := range append([]string{self}, appNames...) {
		if strings.HasPrefix(n, name) {
			return true
		}
	}
	return false
}

func trimExe(name string) string {
	if strings.HasSuffix(strings.ToLower(name), ".exe") {
		return name[:len(name)-len(".exe")]
	}
	return name
}
