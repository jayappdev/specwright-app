package builtin

// affected_tests: runs only the tests the current changes can affect, for
// quick feedback between edits; the full test_runner pass stays at the
// gate. Go asks the toolchain which packages import a changed one; Jest
// and Vitest find related tests themselves; for pytest, Maven and Gradle
// the tests are those named after a changed file or that mention it. The
// selection leans towards running too much: a change to the build files
// runs everything.

import (
	"bytes"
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
	"strings"
	"time"

	"workflowstudio/internal/procutil"
	"workflowstudio/internal/safeenv"
)

const (
	affectedMaxTargets = 300 // past this, the selection is no faster than a full run
	affectedMaxScan    = 1 << 20
)

// AffectedPick is one test target and why it was chosen.
type AffectedPick struct {
	Target string `json:"target"`
	Why    string `json:"why"`
}

// AffectedResult is what affected_tests found and, unless dry_run, the
// test results.
type AffectedResult struct {
	Tool     string         `json:"tool"`
	Changed  []string       `json:"changed"`
	All      bool           `json:"all,omitempty"` // everything runs
	Selected []AffectedPick `json:"selected"`
	Note     string         `json:"note,omitempty"`
	Tests    *TestResult    `json:"tests,omitempty"`
}

// selection is what a tool's selector decided.
type selection struct {
	all   string // why everything runs ("" when narrowed)
	picks []AffectedPick
	argv  []string
	junit string
	note  string
}

func affectedTests(ctx context.Context, b *Box, a args) (string, error) {
	abs, rel, err := b.resolve(firstStr(a.str("path"), "."))
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", rel)
	}
	tool := strings.ToLower(strings.TrimSpace(a.str("tool")))
	if tool == "" || tool == "auto" {
		tool = detectTests(abs)
	}
	if tool == "" {
		return "", fmt.Errorf("no test tool found in %s; give tool, or path to the project folder", rel)
	}
	filter := strings.TrimSpace(a.str("filter"))
	if filter != "" && !filterRE.MatchString(filter) {
		return "", fmt.Errorf("filter %q: use test names, * and . only", filter)
	}
	since := strings.TrimSpace(a.str("since"))
	if err := checkRef("since", since); err != nil {
		return "", err
	}
	timeout := time.Duration(a.num("timeout_seconds", 600, 10, 3600)) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()

	changed, err := b.changedFiles(ctx, a.strs("files"), since, rel)
	if err != nil {
		return "", err
	}
	res := AffectedResult{Tool: tool, Changed: changed, Selected: []AffectedPick{}}
	asJSON := strings.EqualFold(a.str("format"), "json")
	if len(changed) == 0 {
		res.Note = "nothing changed, so no tests to run"
		if since == "" && len(a.strs("files")) == 0 {
			res.Note += " (uncommitted changes; give since, e.g. main, to include commits)"
		}
		return affectedOut(res, asJSON), nil
	}

	var sel selection
	switch tool {
	case "go":
		sel, err = b.goAffected(ctx, abs, changed)
	case "pytest":
		sel, err = b.pyAffected(abs, changed)
	case "npm":
		sel, err = jsAffected(abs, changed)
	case "maven", "gradle":
		sel, err = b.javaAffected(abs, tool, changed)
	default:
		return "", fmt.Errorf("affected_tests can choose go, pytest, npm (Jest or Vitest), Maven and Gradle tests; for %s, run test_runner", tool)
	}
	if err != nil {
		return "", err
	}
	if sel.junit != "" {
		defer os.Remove(sel.junit)
	}
	res.Selected, res.Note = sel.picks, sel.note
	if sel.all != "" {
		res.All = true
		res.Note = strings.TrimSpace(res.Note + " Running everything: " + sel.all + ".")
	} else if len(sel.picks) == 0 {
		res.Note = strings.TrimSpace(res.Note + " The changes reach no tests.")
		return affectedOut(res, asJSON), nil
	}
	if filter != "" {
		sel.argv = withFilter(tool, sel.argv, filter)
	}
	if a.flag("dry_run") {
		res.Note = strings.TrimSpace(res.Note + " Not run (dry_run): " + strings.Join(sel.argv, " "))
		return affectedOut(res, asJSON), nil
	}
	tr, err := b.runTests(ctx, tool, sel.argv, abs, rel, sel.junit, timeout, start)
	if err != nil {
		return "", err
	}
	res.Tests = &tr
	return affectedOut(res, asJSON), nil
}

func withFilter(tool string, argv []string, filter string) []string {
	switch tool {
	case "go":
		return append(argv[:4:4], append([]string{"-run", filter}, argv[4:]...)...)
	case "pytest":
		return append(argv, "-k", filter)
	case "npm":
		return append(argv, "-t", filter)
	}
	return argv // Maven and Gradle select by class already
}

func affectedOut(r AffectedResult, asJSON bool) string {
	if asJSON {
		return toJSON(r)
	}
	var s strings.Builder
	s.WriteString("Changed: " + plural(len(r.Changed), "file", "files"))
	if len(r.Changed) > 0 {
		s.WriteString(" (" + clipList(r.Changed, 8) + ")")
	}
	s.WriteString("\n")
	if !r.All && len(r.Selected) > 0 {
		fmt.Fprintf(&s, "Tests chosen (%d):\n", len(r.Selected))
		for i, p := range r.Selected {
			if i == 40 {
				fmt.Fprintf(&s, "- … and %d more\n", len(r.Selected)-40)
				break
			}
			fmt.Fprintf(&s, "- %s: %s\n", p.Target, p.Why)
		}
	}
	if r.Note != "" {
		s.WriteString(r.Note + "\n")
	}
	if r.Tests != nil {
		s.WriteString("\n" + testText(*r.Tests))
	}
	return strings.TrimRight(s.String(), "\n")
}

func clipList(xs []string, n int) string {
	if len(xs) <= n {
		return strings.Join(xs, ", ")
	}
	return strings.Join(xs[:n], ", ") + fmt.Sprintf(", … %d more", len(xs)-n)
}

// changedFiles lists the changed files under the project folder proj
// (workspace-relative), relative to it: the files given, or git's
// uncommitted changes (and, with since, everything since the branch left
// that revision).
func (b *Box) changedFiles(ctx context.Context, given []string, since, proj string) ([]string, error) {
	var paths []string
	if len(given) > 0 {
		for _, f := range given {
			_, rel, err := b.resolve(f)
			if err != nil {
				return nil, err
			}
			paths = append(paths, rel)
		}
	} else {
		if _, err := exec.LookPath("git"); err != nil {
			return nil, errors.New("git is not installed; give files, the changed files")
		}
		if out, err := b.git(ctx, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(out) != "true" {
			return nil, errors.New("the workspace is not a git repository; give files, the changed files")
		}
		diff := []string{"diff", "--name-only", "-z", "--relative", "HEAD"}
		if since != "" {
			diff = []string{"diff", "--name-only", "-z", "--relative", "--merge-base", since}
		}
		out, err := b.git(ctx, diff...)
		if err != nil && since != "" {
			return nil, err
		}
		// A repository without a commit yet has no HEAD: its files are all
		// untracked, which ls-files lists.
		untracked, err2 := b.git(ctx, "ls-files", "--others", "--exclude-standard", "-z")
		if err2 != nil {
			return nil, err2
		}
		for _, p := range strings.Split(out+untracked, "\x00") {
			if p != "" {
				paths = append(paths, p)
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		p = filepath.ToSlash(p)
		if proj != "." && proj != "" {
			if !strings.HasPrefix(p, proj+"/") {
				continue
			}
			p = strings.TrimPrefix(p, proj+"/")
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// --- Go ------------------------------------------------------------------------

type goPkg struct {
	ImportPath, Dir                             string
	Deps, TestImports, XTestImports             []string
	TestGoFiles, XTestGoFiles                   []string
	EmbedFiles, TestEmbedFiles, XTestEmbedFiles []string
}

func (b *Box) goAffected(ctx context.Context, abs string, changed []string) (selection, error) {
	base := []string{"go", "test", "-json", "-count=1"}
	for _, f := range changed {
		if f == "go.mod" || f == "go.sum" || f == "go.work" {
			return selection{all: f + " changed", argv: append(base, "./...")}, nil
		}
	}
	if _, err := exec.LookPath("go"); err != nil {
		return selection{}, errors.New("go is not installed (needed to run the go tests)")
	}
	c := procutil.CommandContext(ctx, "go", "list", "-e", "-json=ImportPath,Dir,Deps,TestImports,XTestImports,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles", "./...")
	c.Dir = abs
	c.Env = append(safeenv.Clean(os.Environ()), b.boxEnv()...)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		return selection{}, fmt.Errorf("go list: %s", firstStr(strings.TrimSpace(errb.String()), err.Error()))
	}
	var pkgs []goPkg
	dec := json.NewDecoder(&out)
	for dec.More() {
		var p goPkg
		if err := dec.Decode(&p); err != nil {
			return selection{}, fmt.Errorf("go list: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	byDir := map[string]*goPkg{}
	byPath := map[string]*goPkg{}
	for i := range pkgs {
		byDir[filepath.Clean(pkgs[i].Dir)] = &pkgs[i]
		byPath[pkgs[i].ImportPath] = &pkgs[i]
	}
	// The packages a changed file belongs to: its folder's for Go code,
	// the package above for testdata, the embedding package for embedded
	// files. Only a change to the package's own code reaches the packages
	// that import it; test files and testdata matter to its tests alone.
	direct := map[string]string{} // import path → the file that made it
	code := map[string]bool{}     // packages whose code changed
	var outside []string
	for _, f := range changed {
		fa := filepath.Join(abs, filepath.FromSlash(f))
		var p *goPkg
		forCode := false
		if strings.HasSuffix(f, ".go") {
			p = byDir[filepath.Dir(fa)]
			forCode = !strings.HasSuffix(f, "_test.go")
		} else {
			p, forCode = goOwner(pkgs, byDir, abs, fa)
		}
		if p == nil {
			outside = append(outside, f)
			continue
		}
		direct[p.ImportPath] = firstStr(direct[p.ImportPath], f)
		if forCode {
			code[p.ImportPath] = true
		}
	}
	var sel selection
	for i := range pkgs {
		p := &pkgs[i]
		if len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 {
			continue
		}
		why := ""
		if f, ok := direct[p.ImportPath]; ok {
			why = f + " changed"
		} else if q := goReaches(p, byPath, code); q != "" {
			why = "uses " + q
		}
		if why != "" {
			sel.picks = append(sel.picks, AffectedPick{Target: p.ImportPath, Why: why})
		}
	}
	if len(outside) > 0 {
		sel.note = fmt.Sprintf("Not in a Go package: %s.", clipList(outside, 5))
	}
	if len(sel.picks) > affectedMaxTargets {
		sel.all, sel.picks = fmt.Sprintf("%d packages are affected", len(sel.picks)), nil
		sel.argv = append(base, "./...")
		return sel, nil
	}
	sel.argv = base
	for _, p := range sel.picks {
		sel.argv = append(sel.argv, p.Target)
	}
	return sel, nil
}

// goOwner finds the package a non-Go file belongs to: one that embeds it
// (in its code, or only in its tests), or the nearest package above a
// testdata folder holding it.
func goOwner(pkgs []goPkg, byDir map[string]*goPkg, root, fa string) (p *goPkg, forCode bool) {
	in := func(p *goPkg, list []string) bool {
		for _, e := range list {
			if filepath.Join(p.Dir, filepath.FromSlash(e)) == fa {
				return true
			}
		}
		return false
	}
	for i := range pkgs {
		p := &pkgs[i]
		if in(p, p.EmbedFiles) {
			return p, true
		}
		if in(p, p.TestEmbedFiles) || in(p, p.XTestEmbedFiles) {
			return p, false
		}
	}
	for d := filepath.Dir(fa); strings.HasPrefix(d, root) && d != filepath.Dir(d); d = filepath.Dir(d) {
		if filepath.Base(d) == "testdata" {
			return byDir[filepath.Dir(d)], false
		}
	}
	return nil, false
}

// goReaches says which package with changed code p's code or tests
// import, directly or not ("" for none).
func goReaches(p *goPkg, byPath map[string]*goPkg, direct map[string]bool) string {
	for _, d := range p.Deps {
		if direct[d] {
			return d
		}
	}
	for _, list := range [][]string{p.TestImports, p.XTestImports} {
		for _, t := range list {
			if direct[t] {
				return t
			}
			if q := byPath[t]; q != nil {
				for _, d := range q.Deps {
					if direct[d] {
						return d
					}
				}
			}
		}
	}
	return ""
}

// boxEnv is the environment the box adds to the commands it runs.
func (b *Box) boxEnv() []string {
	if b.env == nil {
		return nil
	}
	return b.env()
}

// --- pytest --------------------------------------------------------------------

var pyTestName = regexp.MustCompile(`(^|/)(test_[^/]*|[^/]*_test)\.py$`)

func (b *Box) pyAffected(abs string, changed []string) (selection, error) {
	f, err := os.CreateTemp("", "specwright-pytest-*.xml")
	if err != nil {
		return selection{}, err
	}
	f.Close()
	py := "python3"
	if _, err := exec.LookPath(py); err != nil {
		py = "python"
	}
	sel := selection{junit: f.Name(), argv: []string{py, "-m", "pytest", "-q", "--junitxml=" + f.Name()}}
	var modules []string // changed modules, as dotted names
	picked := map[string]bool{}
	pick := func(t, why string) {
		if !picked[t] {
			picked[t] = true
			sel.picks = append(sel.picks, AffectedPick{Target: t, Why: why})
		}
	}
	for _, c := range changed {
		switch {
		case pyTestName.MatchString(c):
			if _, err := os.Stat(filepath.Join(abs, c)); err == nil {
				pick(c, "changed")
			}
		case path.Base(c) == "conftest.py":
			pick(firstStr(path.Dir(c), "."), "conftest.py changed")
		case strings.HasSuffix(c, ".py"):
			modules = append(modules, c)
		case pyBuildFile(c):
			sel.all = c + " changed"
		}
	}
	if sel.all != "" {
		sel.picks = nil
		return sel, nil
	}
	if len(modules) > 0 {
		var tests []string
		b.walk(abs, walkOpts{}, func(fa, _ string, d os.DirEntry) bool {
			if !d.IsDir() && pyTestName.MatchString(filepath.ToSlash(fa)) {
				r, _ := filepath.Rel(abs, fa)
				tests = append(tests, filepath.ToSlash(r))
			}
			return len(tests) < 20000
		})
		for _, m := range modules {
			name := pyModule(m)
			leaf := name[strings.LastIndexByte(name, '.')+1:]
			byName := regexp.MustCompile(`(^|/)(test_` + regexp.QuoteMeta(leaf) + `|` + regexp.QuoteMeta(leaf) + `_test)\.py$`)
			// an import line naming the module, or its last part
			imp := regexp.MustCompile(`(?m)^\s*(from|import)\s[^\n]*\b(` + regexp.QuoteMeta(name) + `|` + regexp.QuoteMeta(leaf) + `)\b`)
			for _, t := range tests {
				if byName.MatchString(t) {
					pick(t, "named after "+m)
					continue
				}
				if src, err := readHead(filepath.Join(abs, t)); err == nil && imp.Match(src) {
					pick(t, "imports "+name)
				}
			}
		}
	}
	if len(sel.picks) > affectedMaxTargets {
		sel.all, sel.picks = fmt.Sprintf("%d test files are affected", len(sel.picks)), nil
		return sel, nil
	}
	for _, p := range sel.picks {
		sel.argv = append(sel.argv, p.Target)
	}
	return sel, nil
}

// pyModule makes a file path a dotted module name, without a leading src
// folder and with a package's __init__ as the package.
func pyModule(p string) string {
	p = strings.TrimSuffix(strings.TrimPrefix(p, "src/"), ".py")
	p = strings.TrimSuffix(p, "/__init__")
	return strings.ReplaceAll(p, "/", ".")
}

func pyBuildFile(p string) bool {
	switch path.Base(p) {
	case "pyproject.toml", "setup.py", "setup.cfg", "pytest.ini", "tox.ini", "requirements.txt", "poetry.lock", "uv.lock", "Pipfile.lock":
		return true
	}
	return false
}

func readHead(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, affectedMaxScan)
	n, _ := f.Read(buf)
	return buf[:n], nil
}

// --- Jest and Vitest -----------------------------------------------------------

var jsSource = regexp.MustCompile(`\.(js|jsx|ts|tsx|mjs|cjs|mts|cts|vue|svelte)$`)

func jsAffected(abs string, changed []string) (selection, error) {
	raw, err := os.ReadFile(filepath.Join(abs, "package.json"))
	if err != nil {
		return selection{}, fmt.Errorf("package.json: %v", err)
	}
	var pkg struct {
		Dependencies, DevDependencies map[string]string
	}
	_ = json.Unmarshal(raw, &pkg)
	has := func(n string) bool { _, a := pkg.DevDependencies[n]; _, b := pkg.Dependencies[n]; return a || b }
	var runner string
	switch {
	case has("vitest"):
		runner = "vitest"
	case has("jest"):
		runner = "jest"
	default:
		return selection{}, errors.New("affected_tests needs Jest or Vitest (in package.json) to find related tests; run test_runner instead")
	}
	var sel selection
	var files []string
	for _, c := range changed {
		base := path.Base(c)
		switch {
		case base == "package.json" || base == "package-lock.json" || base == "yarn.lock" || base == "pnpm-lock.yaml" ||
			strings.HasPrefix(base, "vitest.config.") || strings.HasPrefix(base, "vite.config.") || strings.HasPrefix(base, "jest.config.") ||
			strings.HasPrefix(base, "tsconfig") || strings.HasPrefix(base, "babel.config."):
			sel.all = c + " changed"
		case jsSource.MatchString(c):
			if _, err := os.Stat(filepath.Join(abs, c)); err == nil {
				files = append(files, c)
				sel.picks = append(sel.picks, AffectedPick{Target: c, Why: "changed; " + runner + " runs the tests that import it"})
			}
		}
	}
	if sel.all != "" {
		sel.picks = nil
		if runner == "vitest" {
			sel.argv = []string{"npx", "--no-install", "vitest", "run"}
		} else {
			sel.argv = []string{"npx", "--no-install", "jest", "--ci"}
		}
		return sel, nil
	}
	if runner == "vitest" {
		sel.argv = append([]string{"npx", "--no-install", "vitest", "related", "--run", "--passWithNoTests"}, files...)
	} else {
		sel.argv = append([]string{"npx", "--no-install", "jest", "--ci", "--passWithNoTests", "--findRelatedTests"}, files...)
	}
	return sel, nil
}

// --- Maven and Gradle ----------------------------------------------------------

var (
	jvmSource = regexp.MustCompile(`\.(java|kt|groovy|scala)$`)
	jvmTest   = regexp.MustCompile(`^(Test\w+|\w+(Test|Tests|IT|Spec))$`)
	javaIdent = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
)

func (b *Box) javaAffected(abs, tool string, changed []string) (selection, error) {
	var sel selection
	var classes []string // changed classes that are not tests
	picked := map[string]bool{}
	pick := func(t, why string) {
		if !picked[t] {
			picked[t] = true
			sel.picks = append(sel.picks, AffectedPick{Target: t, Why: why})
		}
	}
	for _, c := range changed {
		base := path.Base(c)
		switch {
		case base == "pom.xml" || strings.HasPrefix(base, "build.gradle") || strings.HasPrefix(base, "settings.gradle") || base == "gradle.properties":
			sel.all = c + " changed"
		case jvmSource.MatchString(c):
			name := strings.TrimSuffix(base, path.Ext(base))
			if !javaIdent.MatchString(name) {
				continue
			}
			if strings.Contains("/"+c, "/src/test/") && jvmTest.MatchString(name) {
				if _, err := os.Stat(filepath.Join(abs, c)); err == nil {
					pick(name, "changed")
				}
				continue
			}
			classes = append(classes, name)
		}
	}
	if sel.all == "" && len(classes) > 0 {
		type testFile struct{ name, rel string }
		var tests []testFile
		b.walk(abs, walkOpts{}, func(fa, _ string, d os.DirEntry) bool {
			r, _ := filepath.Rel(abs, fa)
			r = filepath.ToSlash(r)
			if !d.IsDir() && jvmSource.MatchString(r) && strings.Contains("/"+r, "/src/test/") {
				n := strings.TrimSuffix(path.Base(r), path.Ext(r))
				if jvmTest.MatchString(n) {
					tests = append(tests, testFile{n, r})
				}
			}
			return len(tests) < 20000
		})
		for _, cl := range classes {
			word := regexp.MustCompile(`\b` + regexp.QuoteMeta(cl) + `\b`)
			for _, t := range tests {
				switch t.name {
				case cl + "Test", cl + "Tests", "Test" + cl, cl + "IT", cl + "Spec":
					pick(t.name, "named after "+cl)
					continue
				}
				if src, err := readHead(filepath.Join(abs, t.rel)); err == nil && word.Match(src) {
					pick(t.name, "mentions "+cl)
				}
			}
		}
	}
	if len(sel.picks) > affectedMaxTargets {
		sel.all = fmt.Sprintf("%d test classes are affected", len(sel.picks))
	}
	if sel.all != "" {
		sel.picks = nil
	}
	switch tool {
	case "maven":
		mvn := "mvn"
		if _, err := os.Stat(filepath.Join(abs, "mvnw")); err == nil {
			mvn = "./mvnw"
		}
		sel.argv = []string{mvn, "-B", "-q", "test"}
		if sel.all == "" {
			var names []string
			for _, p := range sel.picks {
				names = append(names, p.Target)
			}
			sel.argv = append(sel.argv, "-Dtest="+strings.Join(names, ","), "-Dsurefire.failIfNoSpecifiedTests=false")
		}
	case "gradle":
		g := "gradle"
		if _, err := os.Stat(filepath.Join(abs, "gradlew")); err == nil {
			g = "./gradlew"
		}
		sel.argv = []string{g, "test", "--console=plain"}
		if sel.all == "" {
			for _, p := range sel.picks {
				sel.argv = append(sel.argv, "--tests", p.Target)
			}
		}
	}
	return sel, nil
}
