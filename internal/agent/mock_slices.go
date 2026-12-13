package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The mock agent's slice loop (Modernize, Migrate), for testing Run all
// slices without a real agent: Next slice ticks the slice the guide names
// under "This run" and logs it; Verify slice checks the last slice logged.
// A slice whose line in slices.md says [mock:failcheck] fails its first
// check and passes once fixed; [mock:nocompile] is never finished (not
// ticked) and fails every check; [mock:wrongcheck] is never finished, and
// its check looks at the last slice ticked instead.

var (
	mockWorkFolder = regexp.MustCompile(`The work's folder is ([^\s:]+?)/[:\s]`)
	mockThisRun    = regexp.MustCompile(`This run: (?:fix )?S(\d+) `)
	mockLogSlice   = regexp.MustCompile(`(?m)^\W*(S\d+)\b.*$`)
	mockLessonTo   = regexp.MustCompile(`add what you learned to (\S+) \(`)
)

// mockSliceStep does the slice step's work in dir; false when prompt is
// not a slice step.
func mockSliceStep(dir, prompt string) (string, bool) {
	slice := strings.HasPrefix(prompt, "/flowwright.slice ")
	check := strings.HasPrefix(prompt, "/flowwright.verify-slice ")
	m := mockWorkFolder.FindStringSubmatch(prompt)
	if !slice && !check || m == nil {
		return "", false
	}
	work := filepath.Join(dir, filepath.FromSlash(m[1]))
	b, err := os.ReadFile(filepath.Join(work, "slices.md"))
	if err != nil {
		return "no slices.md", true
	}
	lines := strings.Split(string(b), "\n")
	logPath := filepath.Join(work, "slices-log.md")
	if slice {
		r := mockThisRun.FindStringSubmatch(prompt)
		if r == nil {
			return "every slice is done", true
		}
		for i, l := range lines {
			if strings.HasPrefix(l, "- [ ] S"+r[1]+" ") && !strings.Contains(l, "[mock:nocompile]") && !strings.Contains(l, "[mock:wrongcheck]") {
				lines[i] = "- [x] " + strings.TrimPrefix(l, "- [ ] ")
			}
		}
		_ = os.WriteFile(filepath.Join(work, "slices.md"), []byte(strings.Join(lines, "\n")), 0o644)
		f, _ := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if f != nil {
			fmt.Fprintf(f, "S%s\n", r[1])
			_ = f.Close()
		}
		// a fix: what it learned, as a lesson
		if l := mockLessonTo.FindStringSubmatch(prompt); l != nil && strings.Contains(prompt, "This run: fix S"+r[1]) {
			path := filepath.Join(dir, filepath.FromSlash(l[1]))
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			if lf, _ := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); lf != nil {
				fmt.Fprintf(lf, "## javax imports left after the Spring Boot 3 upgrade\n- Symptom: package javax.servlet does not exist\n- Cause: Spring Boot 3 moved to Jakarta EE\n- Fix: replace javax.* imports with jakarta.*, then build\n- Applies to: Java 17+, Spring Boot 3\n- Seen in: S%s\n\n", r[1])
				_ = lf.Close()
			}
		}
		return "Did S" + r[1] + " and ticked it.", true
	}
	lb, _ := os.ReadFile(logPath)
	// each entry starts with its slice, as the app reads it (core/appcheck.go);
	// the app's own lines after a passing run count as the same try
	var logged []string
	for _, m := range mockLogSlice.FindAllStringSubmatch(string(lb), -1) {
		if n := len(logged); n == 0 || logged[n-1] != m[1] || !strings.Contains(m[0], "run by the app") {
			logged = append(logged, m[1])
		}
	}
	if len(logged) == 0 {
		return "no slice done yet", true
	}
	last := logged[len(logged)-1]
	tries := 0
	for _, s := range logged {
		if s == last {
			tries++
		}
	}
	verdict := "VERIFIED"
	for _, l := range lines {
		if !strings.Contains(l, " "+last+" ") {
			continue
		}
		if strings.Contains(l, "[mock:failcheck]") && tries < 2 || strings.Contains(l, "[mock:nocompile]") || strings.HasPrefix(l, "- [ ] ") && !strings.Contains(l, "[mock:wrongcheck]") {
			verdict = "NOT VERIFIED"
		}
		if strings.Contains(l, "[mock:wrongcheck]") { // checks the last slice ticked
			for _, m := range lines {
				if f := strings.Fields(m); strings.HasPrefix(m, "- [x] S") && len(f) > 2 {
					last = f[2]
				}
			}
		}
	}
	_ = os.WriteFile(filepath.Join(work, "verify-"+last+".md"), []byte("Build and suite (mock).\n\n"+verdict+"\n"), 0o644)
	return last + ": " + verdict, true
}
