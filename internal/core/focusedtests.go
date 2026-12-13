package core

// Fix rounds of Next slice rerun the failing tests first. The whole suite
// on every round of fixing costs a big project minutes per round; the
// agent used to rerun only what failed. So after a failure the app reads
// which tests failed from the test command's output, reruns just those
// (with the build) while the agent fixes them, and the whole suite once
// they pass. It does so only for a single test command of a tool it
// knows (Maven, Gradle, go test, pytest, Jest, Vitest); anything else,
// or no test names found, runs the whole command as before.

import (
	"regexp"
	"sort"
	"strings"
)

// maxFocused: more failing tests than this, and the whole suite is as
// quick to run again.
const maxFocused = 40

type testTool struct {
	name  string
	is    *regexp.Regexp // the command runs this tool
	fails []*regexp.Regexp
	// only: the command that runs just these tests
	only func(command string, names []string) string
}

func quoted(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "'" + strings.ReplaceAll(n, "'", `'\''`) + "'"
	}
	return out
}

var testTools = []testTool{
	{
		name: "maven",
		is:   regexp.MustCompile(`(^|[\s/])mvnw?(\s|$)`),
		fails: []*regexp.Regexp{
			// [ERROR]   OrderTest.total:42 expected:<1> but was:<2>
			regexp.MustCompile(`(?m)^\[ERROR\]\s+(?:[\w$]+\.)*([A-Z][\w$]*)\.(\w+)(?::\d+)?\b`),
			// Tests run: 3, Failures: 1, … <<< FAILURE! -- in com.shop.OrderTest
			regexp.MustCompile(`(?m)<<< (?:FAILURE|ERROR)!.*?\bin (?:[\w$]+\.)*([A-Z][\w$]*)\s*$`),
		},
		only: func(c string, ns []string) string {
			return c + " -Dtest=" + strings.Join(ns, ",") + " -Dsurefire.failIfNoSpecifiedTests=false -DfailIfNoTests=false"
		},
	},
	{
		name: "gradle",
		is:   regexp.MustCompile(`(^|[\s/])gradlew?(\s|$)`),
		// OrderTest > total() FAILED
		fails: []*regexp.Regexp{regexp.MustCompile(`(?m)^\s*([\w$.]+) > .*\bFAILED\s*$`)},
		only: func(c string, ns []string) string {
			return c + " --tests " + strings.Join(quoted(ns), " --tests ")
		},
	},
	{
		name: "go",
		is:   regexp.MustCompile(`(^|\s)go test(\s|$)`),
		// --- FAIL: TestOrders (0.00s), and its subtests (TestOrders/empty)
		fails: []*regexp.Regexp{regexp.MustCompile(`(?m)^\s*--- FAIL: (Test\w*)`)},
		only: func(c string, ns []string) string {
			return c + " -run '^(" + strings.Join(ns, "|") + ")$'"
		},
	},
	{
		name: "pytest",
		is:   regexp.MustCompile(`(^|[\s/])pytest(\s|$)`),
		// FAILED tests/test_orders.py::test_total - assert 1 == 2
		// ERROR tests/test_orders.py - ImportError …
		fails: []*regexp.Regexp{regexp.MustCompile(`(?m)^(?:FAILED|ERROR) (\S+\.py(?:::\S+)?)`)},
		only: func(c string, ns []string) string {
			return c + " " + strings.Join(quoted(ns), " ")
		},
	},
	{
		name: "jest",
		is:   regexp.MustCompile(`(^|[\s/])(jest|vitest)(\s|$)`),
		// FAIL src/orders.test.js  /   FAIL  src/orders.test.ts > total
		fails: []*regexp.Regexp{regexp.MustCompile(`(?m)^\s*(?:FAIL|×|❯)\s+(\S+\.(?:test|spec)\.[cm]?[jt]sx?)\b`)},
		only: func(c string, ns []string) string {
			return c + " " + strings.Join(quoted(ns), " ")
		},
	},
}

// singleCommand: a command that runs one program (no chains or pipes),
// so the test names can go at its end.
func singleCommand(c string) bool {
	return !strings.ContainsAny(c, ";|&`\n") && !strings.Contains(c, "$(")
}

// failingTests: the tests the output says failed, for the tool command
// runs ("" when it is not one the app knows or not a single command).
func failingTests(command, output string) (string, []string) {
	if !singleCommand(command) {
		return "", nil
	}
	for _, t := range testTools {
		if !t.is.MatchString(command) {
			continue
		}
		seen := map[string]bool{}
		var names []string
		for _, re := range t.fails {
			for _, m := range re.FindAllStringSubmatch(output, -1) {
				n := m[1]
				if t.name == "maven" && len(m) > 2 && m[2] != "" {
					n += "#" + m[2]
				}
				if t.name == "maven" { // a class listed whole covers its methods
					cls := strings.SplitN(n, "#", 2)[0]
					if seen[cls] {
						continue
					}
				}
				if !seen[n] {
					seen[n] = true
					names = append(names, n)
				}
			}
		}
		if t.name == "maven" { // the class wins over one of its methods
			var keep []string
			for _, n := range names {
				if cls, _, ok := strings.Cut(n, "#"); ok && seen[cls] {
					continue
				}
				keep = append(keep, n)
			}
			names = keep
		}
		sort.Strings(names)
		return t.name, names
	}
	return "", nil
}

// focusedCommand: test, running only names, or false when it cannot.
func focusedCommand(test CheckCommand, names []string) (CheckCommand, bool) {
	if len(names) == 0 || len(names) > maxFocused || !singleCommand(test.Command) {
		return test, false
	}
	for _, t := range testTools {
		if t.is.MatchString(test.Command) {
			f := test
			f.Command = t.only(test.Command, names)
			f.Label = test.Label + " (the failing tests)"
			return f, true
		}
	}
	return test, false
}
