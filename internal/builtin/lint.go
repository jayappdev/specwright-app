package builtin

// lint_format: runs the project's own linters and formatters and gives
// the issues with file and line, and the files a formatter would change;
// get_problems covers compile errors only. The tools are found from the
// project's files (go.mod, package.json, pyproject.toml, Cargo.toml, a
// Maven or Gradle build that sets up Spotless or Checkstyle); each runs
// without a shell, and one that is not installed is skipped and named.
// fix applies the formatters' and linters' own fixes, then checks again.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/procutil"
	"workflowstudio/internal/safeenv"
)

// LintIssue is one problem a linter found.
type LintIssue struct {
	Tool     string `json:"tool"`
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Severity string `json:"severity,omitempty"` // error or warning
	Rule     string `json:"rule,omitempty"`
	Message  string `json:"message"`
}

// LintResult is what lint_format found.
type LintResult struct {
	Dir         string      `json:"dir"`
	Ran         []string    `json:"ran"`
	Skipped     []string    `json:"skipped,omitempty"` // not installed, with why
	Issues      []LintIssue `json:"issues"`
	Unformatted []string    `json:"unformatted"`
	Fixed       []string    `json:"fixed,omitempty"` // the tools whose fixes ran
	OK          bool        `json:"ok"`
	Note        string      `json:"note,omitempty"`
}

// linter is one check: a command, how to read its output, and how to fix
// what it finds.
type linter struct {
	name   string
	format bool // a formatter (reports files) rather than a linter (reports issues)
	argv   []string
	files  bool // takes file names (for changed); else runs on the project
	exts   []string
	fix    []string // the command that fixes; files are appended when files is set
	parse  func(out, dir string) ([]LintIssue, []string)
	need   string // the program that must be installed ("" = argv[0])
}

func lintFormat(ctx context.Context, b *Box, a args) (string, error) {
	abs, rel, err := b.resolve(firstStr(a.str("path"), "."))
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", rel)
	}
	timeout := time.Duration(a.num("timeout_seconds", 300, 10, 1800)) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	linters := detectLinters(abs)
	if len(linters) == 0 {
		return "", fmt.Errorf("no linter or formatter found for %s (looked for go.mod, package.json with eslint or prettier, pyproject.toml or setup.cfg, Cargo.toml, a Maven or Gradle build with Spotless or Checkstyle)", rel)
	}
	var changed []string
	if a.flag("changed") {
		if changed, err = b.changedFiles(ctx, nil, strings.TrimSpace(a.str("since")), rel); err != nil {
			return "", err
		}
		if len(changed) == 0 {
			return "Nothing changed, so nothing to check.", nil
		}
	}
	res := LintResult{Dir: rel, Issues: []LintIssue{}, Unformatted: []string{}}
	if a.flag("fix") {
		for _, l := range linters {
			if l.fix == nil || !installed(l, abs) {
				continue
			}
			argv, ok := withFiles(l, l.fix, changed)
			if !ok {
				continue
			}
			if l.format && l.files {
				// Format only the files the formatter's own check lists, so
				// nothing it would skip (vendored code, say) is rewritten.
				check, _ := withFiles(l, l.argv, changed)
				out, _ := b.runIn(ctx, abs, check)
				_, files := l.parse(out, abs)
				if len(files) == 0 {
					continue
				}
				argv = append(append([]string{}, l.fix...), files...)
			}
			_, _ = b.runIn(ctx, abs, argv)
			res.Fixed = append(res.Fixed, l.name)
		}
	}
	for _, l := range linters {
		if !installed(l, abs) {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s (%s is not installed)", l.name, firstStr(l.need, l.argv[0])))
			continue
		}
		argv, ok := withFiles(l, l.argv, changed)
		if !ok {
			continue
		}
		out, err := b.runIn(ctx, abs, argv)
		if ctx.Err() != nil {
			res.Note = fmt.Sprintf("stopped after %s (timeout_seconds) while running %s", timeout, l.name)
			break
		}
		res.Ran = append(res.Ran, l.name)
		issues, files := l.parse(out, abs)
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s (%v)", l.name, err))
			continue
		}
		if err != nil && len(issues) == 0 && len(files) == 0 {
			// It failed without saying where: show its words rather than
			// pass silently.
			issues = []LintIssue{{File: ".", Message: lastLines(out, 6)}}
		}
		for i := range issues {
			issues[i].Tool = l.name
		}
		res.Issues = append(res.Issues, issues...)
		res.Unformatted = append(res.Unformatted, files...)
	}
	if len(changed) > 0 {
		keep := map[string]bool{}
		for _, c := range changed {
			keep[c] = true
		}
		var is []LintIssue
		for _, i := range res.Issues {
			if keep[i.File] || i.File == "." {
				is = append(is, i)
			}
		}
		res.Issues = orEmptyIssues(is)
		var fs []string
		for _, f := range res.Unformatted {
			if keep[f] {
				fs = append(fs, f)
			}
		}
		res.Unformatted = orEmpty(fs)
	}
	sort.SliceStable(res.Issues, func(i, j int) bool {
		x, y := res.Issues[i], res.Issues[j]
		if x.File != y.File {
			return x.File < y.File
		}
		return x.Line < y.Line
	})
	res.Unformatted = dedupe(res.Unformatted)
	// Paths relative to the workspace, so they go straight to read_file.
	if rel != "." {
		for i := range res.Issues {
			if res.Issues[i].File != "." {
				res.Issues[i].File = rel + "/" + res.Issues[i].File
			}
		}
		for i := range res.Unformatted {
			res.Unformatted[i] = rel + "/" + res.Unformatted[i]
		}
	}
	res.OK = len(res.Issues) == 0 && len(res.Unformatted) == 0 && res.Note == ""
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(res), nil
	}
	return lintText(res, a.num("max_issues", 100, 1, 2000)), nil
}

func orEmptyIssues(xs []LintIssue) []LintIssue {
	if xs == nil {
		return []LintIssue{}
	}
	return xs
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// withFiles adds the changed files a linter takes to its command; false
// when it takes files and none of the changed ones are its kind.
func withFiles(l linter, argv []string, changed []string) ([]string, bool) {
	out := append([]string{}, argv...)
	if !l.files {
		return out, true
	}
	if changed == nil {
		return append(out, "."), true
	}
	n := 0
	for _, c := range changed {
		for _, e := range l.exts {
			if strings.HasSuffix(c, e) {
				out = append(out, c)
				n++
				break
			}
		}
	}
	return out, n > 0
}

func installed(l linter, dir string) bool {
	prog := firstStr(l.need, l.argv[0])
	if strings.HasPrefix(prog, "./") {
		_, err := os.Stat(filepath.Join(dir, prog))
		return err == nil
	}
	if strings.HasPrefix(prog, "node_modules/") {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(prog)))
		return err == nil
	}
	_, err := exec.LookPath(prog)
	return err == nil
}

// runIn runs a command in dir without a shell, with the box's
// environment and no secrets, and returns its output.
func (b *Box) runIn(ctx context.Context, dir string, argv []string) (string, error) {
	c := procutil.CommandContext(ctx, argv[0], argv[1:]...)
	c.Dir = dir
	c.Env = append(safeenv.Clean(os.Environ()), b.boxEnv()...)
	c.Env = append(c.Env, "CI=1", "NO_COLOR=1", "TERM=dumb", "FORCE_COLOR=0")
	out := &ring{n: 4 << 20}
	c.Stdout, c.Stderr = out, out
	c.WaitDelay = 2 * time.Second
	err := c.Run()
	return out.String(), err
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// --- which tools ------------------------------------------------------------------

func detectLinters(dir string) []linter {
	has := func(n string) bool { _, err := os.Stat(filepath.Join(dir, n)); return err == nil }
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(dir, n)); return string(b) }
	var ls []linter
	if has("go.mod") {
		ls = append(ls,
			linter{name: "gofmt", format: true, argv: []string{"gofmt", "-l"}, files: true, exts: []string{".go"}, fix: []string{"gofmt", "-w"}, parse: parseFileList("")},
			linter{name: "go vet", argv: []string{"go", "vet", "./..."}, parse: parseLines},
		)
		if _, err := exec.LookPath("staticcheck"); err == nil {
			ls = append(ls, linter{name: "staticcheck", argv: []string{"staticcheck", "./..."}, parse: parseLines})
		}
	}
	if has("package.json") {
		pkg := read("package.json")
		var p struct{ Dependencies, DevDependencies map[string]string }
		_ = json.Unmarshal([]byte(pkg), &p)
		dep := func(n string) bool { _, a := p.DevDependencies[n]; _, b := p.Dependencies[n]; return a || b }
		js := []string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts", ".vue", ".svelte"}
		if dep("eslint") {
			ls = append(ls, linter{name: "eslint", argv: []string{"npx", "--no-install", "eslint", "-f", "json"}, files: true, exts: js,
				fix: []string{"npx", "--no-install", "eslint", "--fix"}, parse: parseESLint, need: "node_modules/.bin/eslint"})
		}
		if dep("prettier") {
			ls = append(ls, linter{name: "prettier", format: true, argv: []string{"npx", "--no-install", "prettier", "--list-different"}, files: true,
				exts: append(js, ".json", ".css", ".scss", ".md", ".html", ".yml", ".yaml"),
				fix:  []string{"npx", "--no-install", "prettier", "--write"}, parse: parseFileList(""), need: "node_modules/.bin/prettier"})
		}
	}
	if has("pyproject.toml") || has("setup.cfg") || has("setup.py") || has("ruff.toml") || has(".flake8") {
		py := []string{".py", ".pyi"}
		if _, err := exec.LookPath("ruff"); err == nil {
			ls = append(ls,
				linter{name: "ruff", argv: []string{"ruff", "check", "--output-format=concise", "--no-fix"}, files: true, exts: py, fix: []string{"ruff", "check", "--fix"}, parse: parseLines},
				linter{name: "ruff format", format: true, argv: []string{"ruff", "format", "--check"}, files: true, exts: py, fix: []string{"ruff", "format"}, parse: parseFileList("Would reformat: ")},
			)
		} else {
			ls = append(ls,
				linter{name: "flake8", argv: []string{"flake8"}, files: true, exts: py, parse: parseLines},
				linter{name: "black", format: true, argv: []string{"black", "--check", "-q"}, files: true, exts: py, fix: []string{"black", "-q"}, parse: parseFileList("would reformat ")},
			)
		}
	}
	if has("Cargo.toml") {
		ls = append(ls,
			linter{name: "cargo fmt", format: true, argv: []string{"cargo", "fmt", "--check"}, fix: []string{"cargo", "fmt"}, parse: parseCargoFmt},
			linter{name: "clippy", argv: []string{"cargo", "clippy", "--quiet", "--message-format=short"}, parse: parseLines},
		)
	}
	pom := read("pom.xml")
	gradle := read("build.gradle") + read("build.gradle.kts")
	switch {
	case pom != "":
		mvn := "mvn"
		if has("mvnw") {
			mvn = "./mvnw"
		}
		if strings.Contains(pom, "spotless-maven-plugin") {
			ls = append(ls, linter{name: "spotless", format: true, argv: []string{mvn, "-B", "-q", "spotless:check"}, fix: []string{mvn, "-B", "-q", "spotless:apply"}, parse: parseSpotless})
		}
		if strings.Contains(pom, "maven-checkstyle-plugin") {
			ls = append(ls, linter{name: "checkstyle", argv: []string{mvn, "-B", "checkstyle:check"}, parse: parseMavenLint})
		}
	case gradle != "":
		g := "gradle"
		if has("gradlew") {
			g = "./gradlew"
		}
		if strings.Contains(gradle, "spotless") {
			ls = append(ls, linter{name: "spotless", format: true, argv: []string{g, "spotlessCheck", "--console=plain"}, fix: []string{g, "spotlessApply", "--console=plain"}, parse: parseSpotless})
		}
		if strings.Contains(gradle, "checkstyle") {
			ls = append(ls, linter{name: "checkstyle", argv: []string{g, "checkstyleMain", "checkstyleTest", "--console=plain"}, parse: parseMavenLint})
		}
	}
	return ls
}

// --- reading the output -------------------------------------------------------------

// relTo makes a tool's path relative to the project folder, slashed.
func relTo(p, dir string) string {
	p = strings.TrimSpace(p)
	// Compared slashed: tools on Windows print either separator.
	if d := strings.TrimSuffix(filepath.ToSlash(dir), "/"); d != "" && strings.HasPrefix(filepath.ToSlash(p), d+"/") {
		return path.Clean(filepath.ToSlash(p)[len(d)+1:])
	}
	if filepath.IsAbs(p) {
		if r, err := filepath.Rel(dir, p); err == nil {
			p = r
		}
	}
	return path.Clean(filepath.ToSlash(strings.TrimPrefix(p, "./")))
}

// lineRE: file:line[:column]: message, what go vet, staticcheck, flake8,
// ruff (concise), clippy (short) and most compilers print.
var lineRE = regexp.MustCompile(`^(?:vet: )?([^\s:][^:\n]*?\.[A-Za-z0-9]+):(\d+)(?::(\d+))?:?\s*(?:(error|warning)(?:\[([^\]]+)\])?:\s*)?(.+)$`)

// ruleRE: a rule code at the start of the message (E501, F401, SA4006).
var ruleRE = regexp.MustCompile(`^([A-Z]{1,4}\d{2,5})\s+(.*)$`)

// ruleTailRE: a rule name at the end in brackets or parentheses
// (staticcheck's "(SA4006)").
var ruleTailRE = regexp.MustCompile(`^(.*?)\s+\(([A-Z]{1,4}\d{2,5})\)$`)

func parseLines(out, dir string) ([]LintIssue, []string) {
	var is []LintIssue
	for _, l := range strings.Split(out, "\n") {
		m := lineRE.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		line, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		iss := LintIssue{File: relTo(m[1], dir), Line: line, Column: col, Severity: m[4], Rule: m[5], Message: m[6]}
		if r := ruleRE.FindStringSubmatch(iss.Message); r != nil && iss.Rule == "" {
			iss.Rule, iss.Message = r[1], r[2]
		} else if r := ruleTailRE.FindStringSubmatch(iss.Message); r != nil && iss.Rule == "" {
			iss.Message, iss.Rule = r[1], r[2]
		}
		is = append(is, iss)
	}
	return is, nil
}

// parseFileList reads a formatter's list of files, one a line, after an
// optional prefix ("Would reformat: ").
func parseFileList(prefix string) func(string, string) ([]LintIssue, []string) {
	return func(out, dir string) ([]LintIssue, []string) {
		var files []string
		for _, l := range strings.Split(out, "\n") {
			l = strings.TrimSpace(l)
			if prefix != "" {
				if !strings.HasPrefix(strings.ToLower(l), strings.ToLower(prefix)) {
					continue
				}
				l = strings.TrimSpace(l[len(prefix):])
			}
			if l == "" || strings.HasPrefix(l, "[") || strings.Contains(l, " ") && !strings.Contains(l, "/") {
				continue // prettier's "[warn] …" summary, a sentence
			}
			files = append(files, relTo(l, dir))
		}
		return nil, files
	}
}

func parseESLint(out, dir string) ([]LintIssue, []string) {
	start := strings.Index(out, "[")
	if start < 0 {
		return nil, nil
	}
	var files []struct {
		FilePath string
		Messages []struct {
			RuleID   *string
			Severity int
			Message  string
			Line     int
			Column   int
		}
	}
	if json.NewDecoder(strings.NewReader(out[start:])).Decode(&files) != nil {
		return nil, nil
	}
	var is []LintIssue
	for _, f := range files {
		for _, m := range f.Messages {
			sev := "warning"
			if m.Severity >= 2 {
				sev = "error"
			}
			rule := ""
			if m.RuleID != nil {
				rule = *m.RuleID
			}
			is = append(is, LintIssue{File: relTo(f.FilePath, dir), Line: m.Line, Column: m.Column, Severity: sev, Rule: rule, Message: m.Message})
		}
	}
	return is, nil
}

var cargoDiffRE = regexp.MustCompile(`^Diff in (.+?)(?::\d+)? at line \d+:`)

func parseCargoFmt(out, dir string) ([]LintIssue, []string) {
	var files []string
	for _, l := range strings.Split(out, "\n") {
		if m := cargoDiffRE.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			files = append(files, relTo(m[1], dir))
		}
	}
	return nil, files
}

// parseSpotless reads the files Spotless lists as needing formatting.
func parseSpotless(out, dir string) ([]LintIssue, []string) {
	var files []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "[ERROR]"))
		l = strings.TrimSpace(strings.TrimPrefix(l, "-"))
		if (strings.HasSuffix(l, ".java") || strings.HasSuffix(l, ".kt") || strings.HasSuffix(l, ".kts") || strings.HasSuffix(l, ".groovy")) && !strings.Contains(l, " ") {
			files = append(files, relTo(l, dir))
		}
	}
	return nil, files
}

// mavenRE: [ERROR] /path/File.java:[12,5] (group) Rule: message, or
// Gradle's [ant:checkstyle] [ERROR] /path/File.java:12:5: message [Rule].
var mavenRE = regexp.MustCompile(`\[(ERROR|WARN(?:ING)?)\]\s+(\S+?\.[A-Za-z]+):\[?(\d+)(?:[,:](\d+))?\]?:?\s*(.*)$`)

var bracketRuleRE = regexp.MustCompile(`^(.*?)\s*\[(\w+)\]$`)

func parseMavenLint(out, dir string) ([]LintIssue, []string) {
	var is []LintIssue
	for _, l := range strings.Split(out, "\n") {
		m := mavenRE.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		line, _ := strconv.Atoi(m[3])
		col, _ := strconv.Atoi(m[4])
		sev := "warning"
		if m[1] == "ERROR" {
			sev = "error"
		}
		iss := LintIssue{File: relTo(m[2], dir), Line: line, Column: col, Severity: sev, Message: strings.TrimSpace(m[5])}
		if r := bracketRuleRE.FindStringSubmatch(iss.Message); r != nil {
			iss.Message, iss.Rule = r[1], r[2]
		}
		is = append(is, iss)
	}
	return is, nil
}

func lintText(r LintResult, max int) string {
	var s strings.Builder
	switch {
	case r.OK:
		fmt.Fprintf(&s, "No issues: %s found nothing.", strings.Join(r.Ran, ", "))
	default:
		fmt.Fprintf(&s, "%s, %s (ran %s).", plural(len(r.Issues), "issue", "issues"), plural(len(r.Unformatted), "file to format", "files to format"), strings.Join(r.Ran, ", "))
	}
	if len(r.Fixed) > 0 {
		s.WriteString("\nFixed first with " + strings.Join(r.Fixed, ", ") + "; what is left is below.")
	}
	if len(r.Unformatted) > 0 {
		s.WriteString("\n\nNot formatted (fix: true formats them):\n")
		for i, f := range r.Unformatted {
			if i == max {
				fmt.Fprintf(&s, "- … and %d more\n", len(r.Unformatted)-max)
				break
			}
			s.WriteString("- " + f + "\n")
		}
	}
	if len(r.Issues) > 0 {
		s.WriteString("\nIssues:\n")
		for i, is := range r.Issues {
			if i == max {
				fmt.Fprintf(&s, "- … and %d more\n", len(r.Issues)-max)
				break
			}
			loc := is.File
			if is.Line > 0 {
				loc += ":" + strconv.Itoa(is.Line)
				if is.Column > 0 {
					loc += ":" + strconv.Itoa(is.Column)
				}
			}
			rule := ""
			if is.Rule != "" {
				rule = " [" + is.Rule + "]"
			}
			fmt.Fprintf(&s, "- %s %s%s (%s)\n", loc, is.Message, rule, is.Tool)
		}
	}
	if len(r.Skipped) > 0 {
		s.WriteString("\nSkipped: " + strings.Join(r.Skipped, "; ") + ".")
	}
	if r.Note != "" {
		s.WriteString("\n" + r.Note + ".")
	}
	return strings.TrimRight(s.String(), "\n")
}
