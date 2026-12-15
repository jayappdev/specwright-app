package builtin

// coverage: which lines the tests run, for the whole project, for the
// lines changed since the last commit, or for the files given (in Verify,
// the files a requirement's tasks changed, so spec_report gets a coverage
// figure per requirement). It reads the coverage tools' own reports (a Go
// profile, lcov, Cobertura XML, JaCoCo XML), or runs the tests with
// coverage first.

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CoverageCount is a number of lines and how many of them the tests ran.
type CoverageCount struct {
	Covered int     `json:"covered"`
	Lines   int     `json:"lines"`
	Percent float64 `json:"percent"`
}

// FileCoverage is one file's coverage.
type FileCoverage struct {
	File string `json:"file"`
	CoverageCount
	Uncovered string `json:"uncovered,omitempty"` // line ranges, "40-41, 55"
}

// CoverageResult is what coverage found.
type CoverageResult struct {
	Tool    string         `json:"tool,omitempty"`
	Report  string         `json:"report"`
	Tests   *TestResult    `json:"tests,omitempty"`
	Total   CoverageCount  `json:"total"`
	Scope   string         `json:"scope"`            // all, changed or files
	Scoped  *CoverageCount `json:"scoped,omitempty"` // the changed lines or the files given
	Files   []FileCoverage `json:"files"`
	Missing []string       `json:"notInReport,omitempty"` // files in scope the report does not cover
	Note    string         `json:"note,omitempty"`
}

// lineCov is per file (workspace-relative), per line: whether the tests
// ran it. Only lines that hold code are in it.
type lineCov map[string]map[int]bool

func (c lineCov) mark(file string, line int, hit bool) {
	m := c[file]
	if m == nil {
		m = map[int]bool{}
		c[file] = m
	}
	m[line] = m[line] || hit
}

func coverageTool(ctx context.Context, b *Box, a args) (string, error) {
	abs, rel, err := b.resolve(firstStr(a.str("path"), "."))
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", rel)
	}
	since := strings.TrimSpace(a.str("since"))
	if err := checkRef("since", since); err != nil {
		return "", err
	}
	timeout := time.Duration(a.num("timeout_seconds", 900, 10, 3600)) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res := CoverageResult{Files: []FileCoverage{}, Scope: "all"}
	var cov lineCov
	if rp := strings.TrimSpace(a.str("report")); rp != "" {
		rabs, rrel, err := b.resolve(rp)
		if err != nil {
			return "", err
		}
		cov, err = readCoverage(b, abs, rabs)
		if err != nil {
			return "", fmt.Errorf("%s: %v", rrel, err)
		}
		res.Report = rrel
		if fi, err := os.Stat(rabs); err == nil {
			res.Note = staleNote(b, abs, fi.ModTime())
		}
	} else {
		tool := strings.ToLower(strings.TrimSpace(a.str("tool")))
		if tool == "" || tool == "auto" {
			// A package folder inside a project: the tool is the
			// project's, found in the nearest folder above with one.
			for d := abs; tool == ""; d = filepath.Dir(d) {
				tool = detectTests(d)
				if d == b.Root() || filepath.Dir(d) == d {
					break
				}
			}
		}
		if tool == "" {
			return "", fmt.Errorf("no test tool found in %s or above it; give tool, or report: a coverage report to read", rel)
		}
		tr, rabs, cleanup, err := b.runCoverage(ctx, tool, abs, rel, timeout)
		defer cleanup()
		if err != nil {
			if tr != nil && tr.OutputTail != "" {
				err = fmt.Errorf("%v\n\nOutput (end):\n%s", err, tr.OutputTail)
			}
			return "", err
		}
		res.Tool, res.Tests = tool, tr
		if cov, err = readCoverage(b, abs, rabs); err != nil {
			return "", fmt.Errorf("reading the coverage report: %v", err)
		}
		res.Report = "(written by " + tr.Command + ")"
	}
	res.Total = countAll(cov, nil)

	// Scope: the files given, the changed lines, or both.
	var scope map[string]map[int]bool // file → lines (nil: every line)
	var given []string
	for _, f := range a.strs("files") {
		_, frel, err := b.resolve(f)
		if err != nil {
			return "", err
		}
		given = append(given, frel)
	}
	if a.flag("changed") || since != "" {
		res.Scope = "changed"
		scope, err = b.changedLines(ctx, since)
		if err != nil {
			return "", err
		}
		if rel != "." {
			for f := range scope {
				if !strings.HasPrefix(f, rel+"/") {
					delete(scope, f)
				}
			}
		}
		if len(given) > 0 {
			keep := map[string]map[int]bool{}
			for _, g := range given {
				if l, ok := scope[g]; ok {
					keep[g] = l
				}
			}
			scope = keep
		}
	} else if len(given) > 0 {
		res.Scope = "files"
		scope = map[string]map[int]bool{}
		for _, g := range given {
			scope[g] = nil
		}
	}
	if scope != nil {
		sc := countAll(cov, scope)
		res.Scoped = &sc
		for f := range scope {
			if _, ok := cov[f]; !ok && codeFile(f) {
				res.Missing = append(res.Missing, f)
			}
		}
		sort.Strings(res.Missing)
	}

	maxFiles := a.num("max_files", 30, 1, 1000)
	for f, lines := range cov {
		var want map[int]bool
		if scope != nil {
			l, ok := scope[f]
			if !ok {
				continue
			}
			want = l
		}
		fc := FileCoverage{File: f}
		var miss []int
		for n, hit := range lines {
			if want != nil && !want[n] {
				continue
			}
			fc.Lines++
			if hit {
				fc.Covered++
			} else {
				miss = append(miss, n)
			}
		}
		if fc.Lines == 0 {
			continue
		}
		fc.Percent = pct(fc.Covered, fc.Lines)
		sort.Ints(miss)
		fc.Uncovered = lineRanges(miss, 12)
		res.Files = append(res.Files, fc)
	}
	sort.Slice(res.Files, func(i, j int) bool {
		x, y := res.Files[i], res.Files[j]
		if x.Percent != y.Percent {
			return x.Percent < y.Percent
		}
		return x.File < y.File
	})
	if len(res.Files) > maxFiles {
		res.Note = strings.TrimSpace(res.Note + fmt.Sprintf(" Showing the %d files with the lowest coverage of %d.", maxFiles, len(res.Files)))
		res.Files = res.Files[:maxFiles]
	}
	if strings.EqualFold(a.str("format"), "json") {
		return toJSON(res), nil
	}
	return coverageText(res), nil
}

func pct(c, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(int(float64(c)*1000/float64(n)+0.5)) / 10
}

func countAll(cov lineCov, scope map[string]map[int]bool) CoverageCount {
	var c CoverageCount
	for f, lines := range cov {
		var want map[int]bool
		if scope != nil {
			l, ok := scope[f]
			if !ok {
				continue
			}
			want = l
		}
		for n, hit := range lines {
			if want != nil && !want[n] {
				continue
			}
			c.Lines++
			if hit {
				c.Covered++
			}
		}
	}
	c.Percent = pct(c.Covered, c.Lines)
	return c
}

// lineRanges writes 3, 4, 5, 9 as "3-5, 9", at most max ranges.
func lineRanges(ns []int, max int) string {
	var parts []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		if len(parts) == max {
			parts = append(parts, "…")
			break
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d-%d", ns[i], ns[j]))
		} else {
			parts = append(parts, strconv.Itoa(ns[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// codeFile: a changed file a coverage report would be expected to cover.
func codeFile(p string) bool {
	if strings.Contains(p, "_test.") || strings.Contains(p, ".test.") || strings.Contains(p, ".spec.") || strings.HasPrefix(filepath.Base(p), "test_") {
		return false
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".go", ".js", ".jsx", ".ts", ".tsx", ".mjs", ".py", ".java", ".kt", ".cs", ".rs":
		return true
	}
	return false
}

// staleNote warns when a report is older than the newest change in the
// project, so its numbers may not match the code.
func staleNote(b *Box, abs string, made time.Time) string {
	newest := time.Time{}
	_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipCovDir(d.Name()) && p != abs {
				return filepath.SkipDir
			}
			return nil
		}
		if codeFile(p) {
			if fi, err := d.Info(); err == nil && fi.ModTime().After(newest) {
				newest = fi.ModTime()
			}
		}
		return nil
	})
	if newest.After(made.Add(time.Second)) {
		return "The report is older than the latest code change, so it may not match the code; leave report out to run the tests with coverage."
	}
	return ""
}

func skipCovDir(n string) bool {
	switch n {
	case "node_modules", "vendor", "target", "build", "dist", "out", "bin", "obj", "__pycache__", ".venv", "venv", "coverage", "htmlcov":
		return true
	}
	return strings.HasPrefix(n, ".")
}

// changedLines is git's changed lines: the added and changed lines of
// tracked files (uncommitted, and with since every commit since the branch
// left that revision), and every line of untracked files (nil).
func (b *Box) changedLines(ctx context.Context, since string) (map[string]map[int]bool, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, errors.New("git is not installed; give files instead of changed")
	}
	if out, err := b.git(ctx, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
		return nil, errors.New("the workspace is not a git repository; give files instead of changed")
	}
	diff := []string{"diff", "-U0", "--no-color", "--no-ext-diff", "--relative", "HEAD"}
	if since != "" {
		diff = []string{"diff", "-U0", "--no-color", "--no-ext-diff", "--relative", "--merge-base", since}
	}
	out, err := b.git(ctx, diff...)
	if err != nil && since != "" {
		return nil, err
	}
	lines := map[string]map[int]bool{}
	for _, h := range addedLines(out) {
		m := lines[h.path]
		if m == nil {
			m = map[int]bool{}
			lines[h.path] = m
		}
		for i := range h.lines {
			m[h.first+i] = true
		}
	}
	untracked, err := b.git(ctx, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, p := range strings.Split(untracked, "\x00") {
		if p != "" {
			lines[filepath.ToSlash(p)] = nil
		}
	}
	return lines, nil
}

// --- running the tests with coverage ------------------------------------------

func (b *Box) runCoverage(ctx context.Context, tool, abs, rel string, timeout time.Duration) (*TestResult, string, func(), error) {
	tmp, err := os.MkdirTemp("", "specwright-coverage-*")
	if err != nil {
		return nil, "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	start := time.Now()
	report := ""
	var argv []string
	junit := ""
	has := func(n string) bool { _, err := os.Stat(filepath.Join(abs, n)); return err == nil }
	switch tool {
	case "go":
		report = filepath.Join(tmp, "cover.out")
		argv = []string{"go", "test", "-json", "-count=1", "-coverprofile=" + report, "./..."}
	case "npm":
		pkg, _ := os.ReadFile(filepath.Join(abs, "package.json"))
		report = filepath.Join(tmp, "lcov.info")
		switch {
		case strings.Contains(string(pkg), `"vitest"`):
			argv = []string{"npx", "--no-install", "vitest", "run", "--coverage.enabled", "--coverage.reporter=lcov", "--coverage.reportsDirectory=" + tmp}
		case strings.Contains(string(pkg), `"jest"`):
			argv = []string{"npx", "--no-install", "jest", "--coverage", "--coverageReporters=lcov", "--coverageDirectory=" + tmp}
		default:
			return nil, "", cleanup, errors.New("coverage runs Jest or Vitest, and package.json lists neither; give report: the lcov.info your tests write")
		}
	case "pytest":
		report = filepath.Join(tmp, "coverage.xml")
		junit = filepath.Join(tmp, "junit.xml")
		py := "python3"
		if _, err := exec.LookPath(py); err != nil {
			py = "python"
		}
		argv = []string{py, "-m", "pytest", "-q", "--junitxml=" + junit, "--cov", "--cov-report=xml:" + report}
	case "maven":
		mvn := "mvn"
		if has("mvnw") {
			mvn = "./mvnw"
		}
		// The plugin by its full name needs no set-up in the pom.
		argv = []string{mvn, "-B", "-q", "-Dmaven.test.failure.ignore=true", "org.jacoco:jacoco-maven-plugin:prepare-agent", "test", "org.jacoco:jacoco-maven-plugin:report"}
	case "gradle":
		build, _ := os.ReadFile(filepath.Join(abs, "build.gradle"))
		kts, _ := os.ReadFile(filepath.Join(abs, "build.gradle.kts"))
		if !strings.Contains(string(build)+string(kts), "jacoco") {
			return nil, "", cleanup, errors.New("the Gradle build does not apply the jacoco plugin; add id 'jacoco' with XML reports turned on, or give report")
		}
		g := "gradle"
		if has("gradlew") {
			g = "./gradlew"
		}
		argv = []string{g, "test", "jacocoTestReport", "--continue", "--console=plain"}
	case "dotnet":
		argv = []string{"dotnet", "test", "--collect", "XPlat Code Coverage", "--results-directory", tmp}
	case "cargo":
		report = filepath.Join(tmp, "lcov.info")
		argv = []string{"cargo-llvm-cov", "llvm-cov", "--lcov", "--output-path", report}
	default:
		return nil, "", cleanup, fmt.Errorf("tool must be go, npm, pytest, maven, gradle, dotnet or cargo, not %q", tool)
	}
	if !strings.HasPrefix(argv[0], "./") {
		if _, err := exec.LookPath(argv[0]); err != nil {
			why := argv[0] + " is not installed"
			if tool == "cargo" {
				why += " (install it with cargo install cargo-llvm-cov)"
			}
			return nil, "", cleanup, errors.New(why)
		}
	}
	tr, err := b.runTests(ctx, tool, argv, abs, rel, junit, timeout, start)
	if err != nil {
		return nil, "", cleanup, err
	}
	switch tool {
	case "maven", "gradle":
		report = newestReport(abs, start, func(p string) bool {
			return strings.HasSuffix(p, "jacoco.xml") || (strings.Contains(p, "jacoco") && strings.HasSuffix(p, ".xml"))
		})
	case "dotnet":
		report = newestReport(tmp, start, func(p string) bool { return strings.HasSuffix(p, "coverage.cobertura.xml") })
	}
	if report == "" {
		report = filepath.Join(tmp, "missing")
	}
	if _, err := os.Stat(report); err != nil {
		why := "the tests ran but wrote no coverage report"
		switch tool {
		case "pytest":
			why += " (is pytest-cov installed? pip install pytest-cov)"
		case "npm":
			why += " (Vitest needs @vitest/coverage-v8)"
		case "gradle":
			why += " (turn on XML: jacocoTestReport { reports { xml.required = true } })"
		case "dotnet":
			why += " (the test project needs the coverlet.collector package)"
		}
		return &tr, "", cleanup, errors.New(why)
	}
	return &tr, report, cleanup, nil
}

// newestReport finds a report written since start under dir.
func newestReport(dir string, start time.Time, match func(string) bool) string {
	found := ""
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if match(filepath.ToSlash(p)) {
			if fi, err := d.Info(); err == nil && !fi.ModTime().Before(start.Add(-time.Second)) && found == "" {
				found = p
			}
		}
		return nil
	})
	return found
}

// --- reading reports ---------------------------------------------------------------

// readCoverage reads a report in any of the formats, with its file paths
// made workspace-relative; files outside the workspace are left out.
func readCoverage(b *Box, proj, path string) (lineCov, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	pr := newCovPaths(b, proj)
	h := strings.TrimSpace(string(head))
	switch {
	case strings.HasPrefix(h, "mode:"):
		return readGoProfile(f, pr)
	case strings.HasPrefix(h, "<") && strings.Contains(h, "<report"):
		return readJaCoCo(f, pr)
	case strings.HasPrefix(h, "<"):
		return readCobertura(f, pr)
	case strings.Contains(h, "SF:") || strings.HasPrefix(h, "TN:"):
		return readLcov(f, pr)
	}
	return nil, errors.New("not a coverage report this tool reads (a Go profile, lcov, Cobertura XML or JaCoCo XML)")
}

// covPaths turns a report's file names into workspace-relative paths.
type covPaths struct {
	b      *Box
	proj   string   // absolute project folder
	module string   // the Go module path, from go.mod
	modDir string   // the folder go.mod is in
	bases  []string // Cobertura <source> folders
	index  []string // workspace-relative files, for suffix matching; built when needed
	built  bool
}

func newCovPaths(b *Box, proj string) *covPaths {
	p := &covPaths{b: b, proj: proj}
	// The go.mod may be in a folder above (a package folder was given).
	for d := proj; ; d = filepath.Dir(d) {
		if gm, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, l := range strings.Split(string(gm), "\n") {
				if f := strings.Fields(l); len(f) >= 2 && f[0] == "module" {
					p.module, p.modDir = strings.Trim(f[1], `"`), d
					break
				}
			}
			break
		}
		if d == b.Root() || filepath.Dir(d) == d {
			break
		}
	}
	return p
}

func (p *covPaths) rel(abs string) (string, bool) {
	r, err := filepath.Rel(p.b.Root(), abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(r), true
}

func (p *covPaths) exists(abs string) bool {
	fi, err := os.Stat(abs)
	return err == nil && !fi.IsDir()
}

// resolve finds the file a report names, or "".
func (p *covPaths) resolve(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		if r, ok := p.rel(filepath.Clean(name)); ok && p.exists(name) {
			return r
		}
		return p.bySuffix(name)
	}
	if p.module != "" && strings.HasPrefix(name, p.module+"/") {
		if r, ok := p.rel(filepath.Join(p.modDir, filepath.FromSlash(strings.TrimPrefix(name, p.module+"/")))); ok {
			return r
		}
	}
	for _, base := range append([]string{p.proj}, p.bases...) {
		cand := filepath.Join(base, filepath.FromSlash(name))
		if !filepath.IsAbs(base) {
			cand = filepath.Join(p.proj, base, filepath.FromSlash(name))
		}
		if p.exists(cand) {
			if r, ok := p.rel(cand); ok {
				return r
			}
		}
	}
	return p.bySuffix(name)
}

// bySuffix matches com/acme/Order.java to src/main/java/com/acme/Order.java
// when exactly one file in the project ends that way.
func (p *covPaths) bySuffix(name string) string {
	if !p.built {
		p.built = true
		_ = filepath.WalkDir(p.proj, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != p.proj && skipCovDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if r, ok := p.rel(path); ok && len(p.index) < 200000 {
				p.index = append(p.index, r)
			}
			return nil
		})
	}
	suffix := "/" + strings.TrimPrefix(filepath.ToSlash(name), "/")
	found := ""
	for _, r := range p.index {
		if strings.HasSuffix("/"+r, suffix) {
			if found != "" {
				return "" // more than one: not sure which
			}
			found = r
		}
	}
	return found
}

// readGoProfile reads go test -coverprofile output:
// "workflowstudio/internal/x/a.go:12.34,14.2 3 1".
func readGoProfile(r io.Reader, pr *covPaths) (lineCov, error) {
	cov := lineCov{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	files := map[string]string{}
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "mode:") || l == "" {
			continue
		}
		colon := strings.LastIndex(l, ":")
		if colon < 0 {
			continue
		}
		f := strings.Fields(l[colon+1:])
		if len(f) != 3 {
			continue
		}
		name := l[:colon]
		file, ok := files[name]
		if !ok {
			file = pr.resolve(name)
			files[name] = file
		}
		if file == "" {
			continue
		}
		from, to, _ := strings.Cut(f[0], ",")
		a, _ := strconv.Atoi(strings.SplitN(from, ".", 2)[0])
		z, _ := strconv.Atoi(strings.SplitN(to, ".", 2)[0])
		count, _ := strconv.Atoi(f[2])
		if a <= 0 || z < a || z-a > 100000 {
			continue
		}
		for n := a; n <= z; n++ {
			cov.mark(file, n, count > 0)
		}
	}
	return cov, sc.Err()
}

func readLcov(r io.Reader, pr *covPaths) (lineCov, error) {
	cov := lineCov{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	file := ""
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(l, "SF:"):
			file = pr.resolve(l[3:])
		case strings.HasPrefix(l, "DA:") && file != "":
			parts := strings.Split(l[3:], ",")
			if len(parts) < 2 {
				continue
			}
			n, err1 := strconv.Atoi(parts[0])
			hits, err2 := strconv.ParseFloat(parts[1], 64)
			if err1 == nil && err2 == nil && n > 0 {
				cov.mark(file, n, hits > 0)
			}
		case l == "end_of_record":
			file = ""
		}
	}
	return cov, sc.Err()
}

func readCobertura(r io.Reader, pr *covPaths) (lineCov, error) {
	cov := lineCov{}
	dec := xml.NewDecoder(r)
	dec.Strict = false
	file := ""
	inSource := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "source":
				inSource = true
			case "class":
				file = pr.resolve(xmlAttr(t, "filename"))
			case "line":
				if file == "" {
					continue
				}
				n, err1 := strconv.Atoi(xmlAttr(t, "number"))
				hits, err2 := strconv.ParseFloat(xmlAttr(t, "hits"), 64)
				if err1 == nil && err2 == nil && n > 0 {
					cov.mark(file, n, hits > 0)
				}
			}
		case xml.CharData:
			if inSource {
				if s := strings.TrimSpace(string(t)); s != "" {
					pr.bases = append(pr.bases, s)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "source":
				inSource = false
			case "class":
				file = ""
			}
		}
	}
	return cov, nil
}

func readJaCoCo(r io.Reader, pr *covPaths) (lineCov, error) {
	cov := lineCov{}
	dec := xml.NewDecoder(r)
	dec.Strict = false
	// JaCoCo reports name a DTD; there is nothing to fetch.
	dec.Entity = map[string]string{}
	pkg, file := "", ""
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "package":
				pkg = xmlAttr(t, "name")
			case "sourcefile":
				name := xmlAttr(t, "name")
				if pkg != "" {
					name = pkg + "/" + name
				}
				file = pr.resolve(name)
			case "line":
				if file == "" {
					continue
				}
				n, err1 := strconv.Atoi(xmlAttr(t, "nr"))
				ci, err2 := strconv.Atoi(xmlAttr(t, "ci"))
				if err1 == nil && err2 == nil && n > 0 {
					cov.mark(file, n, ci > 0)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "sourcefile":
				file = ""
			case "package":
				pkg = ""
			}
		}
	}
	return cov, nil
}

func xmlAttr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func coverageText(r CoverageResult) string {
	var s strings.Builder
	if r.Tests != nil {
		mark := "passed"
		if !r.Tests.OK {
			mark = "FAILED"
		}
		fmt.Fprintf(&s, "Tests %s: %d passed, %d failed, %d skipped · %s\n", mark, r.Tests.Passed, r.Tests.Failed, r.Tests.Skipped, r.Tests.Command)
		for i, f := range r.Tests.Failures {
			if i == 5 {
				fmt.Fprintf(&s, "  … and %d more failures (test_runner lists them all)\n", len(r.Tests.Failures)-5)
				break
			}
			fmt.Fprintf(&s, "  ✗ %s\n", f.Name)
		}
	} else {
		fmt.Fprintf(&s, "Report: %s\n", r.Report)
	}
	fmt.Fprintf(&s, "Line coverage: %.1f%% (%d of %d lines)\n", r.Total.Percent, r.Total.Covered, r.Total.Lines)
	if r.Scoped != nil {
		what := "Changed lines"
		if r.Scope == "files" {
			what = "The files given"
		}
		if r.Scoped.Lines == 0 {
			fmt.Fprintf(&s, "%s: no lines with code the report covers.\n", what)
		} else {
			fmt.Fprintf(&s, "%s: %.1f%% (%d of %d lines)\n", what, r.Scoped.Percent, r.Scoped.Covered, r.Scoped.Lines)
		}
	}
	if len(r.Files) > 0 {
		s.WriteString("\nLowest first:\n")
		for _, f := range r.Files {
			fmt.Fprintf(&s, "- %s: %.1f%% (%d of %d)", f.File, f.Percent, f.Covered, f.Lines)
			if f.Uncovered != "" {
				s.WriteString("; not run: lines " + f.Uncovered)
			}
			s.WriteString("\n")
		}
	}
	if len(r.Missing) > 0 {
		s.WriteString("\nNot in the report (no test loads them): " + strings.Join(r.Missing, ", ") + "\n")
	}
	if r.Note != "" {
		s.WriteString("\n" + r.Note + "\n")
	}
	return strings.TrimRight(s.String(), "\n")
}
