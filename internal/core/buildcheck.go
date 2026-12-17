package core

// Build check: before a track step changes code (Reproduce, Characterize,
// Fix, Implement, a slice), the project must build. The app reads the
// project's build files (no AI): the stacks it uses, the tools and versions
// they need, which are installed, how to install the missing ones on this
// computer, and the commands that install its dependencies, build it and
// test it. A person runs those commands from the step (they are shown
// first, and can be changed); the result is kept, and the code-changing
// steps wait for a passing one, unless the person goes ahead without it
// (recorded, with why). The agent is told the result.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/safeenv"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// BuildStack is a build system found in the project.
type BuildStack struct {
	ID   string `json:"id"` // go | node | python | maven | gradle | dotnet | rust | ruby | php | make
	Name string `json:"name"`
	File string `json:"file"` // the file that shows it
}

// BuildTool is a program the build needs.
type BuildTool struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	For     string        `json:"for"`            // the stack
	Need    string        `json:"need,omitempty"` // the lowest version the project asks for
	NeedWhy string        `json:"needWhy,omitempty"`
	Found   bool          `json:"found"`
	Version string        `json:"version,omitempty"`
	OK      bool          `json:"ok"`
	Problem string        `json:"problem,omitempty"`
	Install []InstallStep `json:"install,omitempty"` // on this computer's OS
	Link    string        `json:"link,omitempty"`    // the official download page
}

// InstallStep is one way to install a tool.
type InstallStep struct {
	Label   string `json:"label"` // Homebrew | winget | apt | npm…
	Command string `json:"command"`
}

// CheckCommand is one command of the check: deps, build or test.
type CheckCommand struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Command string `json:"command"`
}

// CheckResult is what one command did.
type CheckResult struct {
	ID      string  `json:"id"`
	Command string  `json:"command"`
	Exit    int     `json:"exit"`
	Seconds float64 `json:"seconds"`
	Output  string  `json:"output"` // its last lines
	OK      bool    `json:"ok"`
	// failing: the tests a failed test command's whole output names
	// (focusedtests.go), for a rerun of just those
	failing []string
}

// BuildRun is one run of the check.
type BuildRun struct {
	At      time.Time     `json:"at"`
	By      string        `json:"by,omitempty"`
	Results []CheckResult `json:"results"`
	OK      bool          `json:"ok"`
}

// BuildSkip: a person went ahead without a working build.
type BuildSkip struct {
	At  time.Time `json:"at"`
	By  string    `json:"by"`
	Why string    `json:"why"`
}

// BuildCheck is the project's build check.
type BuildCheck struct {
	Project  string         `json:"project"` // workspace-relative ("" = the workspace)
	Stacks   []BuildStack   `json:"stacks"`
	Tools    []BuildTool    `json:"tools"`
	Commands []CheckCommand `json:"commands"`
	Edited   bool           `json:"edited,omitempty"` // the commands are the person's own
	Ready    bool           `json:"ready"`            // every tool is installed and new enough
	Running  string         `json:"running,omitempty"`
	Last     *BuildRun      `json:"last,omitempty"`
	Skip     *BuildSkip     `json:"skip,omitempty"`
	OS       string         `json:"os"`
}

// buildState is what is kept per project in .codegen/build-check.json.
type buildState struct {
	Commands []CheckCommand `json:"commands,omitempty"`
	Last     *BuildRun      `json:"last,omitempty"`
	Skip     *BuildSkip     `json:"skip,omitempty"`
}

var buildMu sync.Mutex // the state file, and one run at a time

var buildRunning sync.Map // project dir → the command running now

func buildStatePath(root string) string {
	return apphome.ProjectDir(root, "build-check.json")
}

func loadBuildStates(root string) map[string]buildState {
	m := map[string]buildState{}
	if b, err := os.ReadFile(buildStatePath(root)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func saveBuildState(root, project string, st buildState) error {
	m := loadBuildStates(root)
	m[project] = st
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(buildStatePath(root)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(buildStatePath(root), b, 0o644)
}

// BuildCheck reads the project's build files and checks the tools.
func (h *Hub) BuildCheck() (BuildCheck, error) {
	root, err := h.need()
	if err != nil {
		return BuildCheck{}, err
	}
	dir, project := h.trackProjectDir(root)
	// "running" first, then the saved result: a run that ends in between
	// then shows as still running (the next event reads again), never as
	// over with the result before it
	running := ""
	if r, ok := buildRunning.Load(dir); ok {
		running = r.(string)
	}
	buildMu.Lock()
	st := loadBuildStates(root)[project]
	buildMu.Unlock()
	c := detectBuild(dir)
	c.Project, c.OS = project, runtime.GOOS
	checkTools(h.ctx, c.Tools)
	c.Ready = true
	for _, t := range c.Tools {
		if !t.OK {
			c.Ready = false
		}
	}
	if len(st.Commands) > 0 {
		c.Commands, c.Edited = st.Commands, true
	}
	c.Last, c.Skip, c.Running = st.Last, st.Skip, running
	return c, nil
}

// SaveBuildCommands keeps the person's own commands (none: the detected
// ones again).
func (h *Hub) SaveBuildCommands(cmds []CheckCommand) (BuildCheck, error) {
	root, err := h.need()
	if err != nil {
		return BuildCheck{}, err
	}
	_, project := h.trackProjectDir(root)
	var keep []CheckCommand
	for _, c := range cmds {
		if c.Command = strings.TrimSpace(c.Command); c.Command != "" {
			keep = append(keep, c)
		}
	}
	buildMu.Lock()
	st := loadBuildStates(root)[project]
	st.Commands = keep
	err = saveBuildState(root, project, st)
	buildMu.Unlock()
	if err != nil {
		return BuildCheck{}, err
	}
	return h.BuildCheck()
}

// RunBuildCheck runs the check's commands in the project folder, one after
// another, in the background ("buildcheck.changed" events say how it goes).
// The first that fails stops it.
func (h *Hub) RunBuildCheck() (BuildCheck, error) {
	c, err := h.BuildCheck()
	if err != nil {
		return c, err
	}
	if c.Running != "" {
		return c, errors.New("the build check is running already")
	}
	if len(c.Commands) == 0 {
		return c, errors.New("there is nothing to run: no build files were found; add the commands that build and test the project")
	}
	root := h.Root()
	dir, project := h.trackProjectDir(root)
	buildRunning.Store(dir, c.Commands[0].Label)
	by := h.me()
	go func() {
		// "running" is cleared once, just before the last event: a deferred
		// clear could land after the next run has started
		run := BuildRun{At: time.Now(), By: by, OK: true}
		for _, cmd := range c.Commands {
			if cmd.ID == formatID { // the files a slice changed: Next slice runs it (formatslice.go)
				continue
			}
			buildRunning.Store(dir, cmd.Label)
			h.Bus.Publish(bus.Event{Type: "buildcheck.changed", Summary: cmd.Label + ": " + cmd.Command})
			r := runCheckCommand(h.ctx, dir, cmd, h.Store.Redactor().String)
			run.Results = append(run.Results, r)
			if !r.OK {
				run.OK = false
				break
			}
		}
		buildMu.Lock()
		st := loadBuildStates(root)[project]
		st.Last = &run
		if run.OK {
			st.Skip = nil // it builds: going ahead without one no longer applies
		}
		_ = saveBuildState(root, project, st)
		buildMu.Unlock()
		sum := "The project builds and its tests pass"
		if !run.OK {
			last := run.Results[len(run.Results)-1]
			sum = fmt.Sprintf("Build check failed at %s (exit %d)", last.ID, last.Exit)
		}
		buildRunning.Delete(dir)
		h.Bus.Publish(bus.Event{Type: "buildcheck.changed", Summary: sum})
	}()
	c.Running = c.Commands[0].Label
	return c, nil
}

const buildTimeout = 20 * time.Minute

func runCheckCommand(ctx context.Context, dir string, c CheckCommand, redact func(string) string) CheckResult {
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	cmd := builtin.ShellCommand(ctx, c.Command)
	cmd.Dir = dir
	cmd.Env = append(safeenv.Clean(os.Environ()), "CI=1", "NO_COLOR=1", "TERM=dumb", "PAGER=cat")
	cmd.WaitDelay = 2 * time.Second
	start := time.Now()
	out, err := cmd.CombinedOutput()
	r := CheckResult{ID: c.ID, Command: c.Command, Seconds: time.Since(start).Seconds(), Output: tailLines(redact(string(out)), 60, 8000)}
	if err != nil {
		_, r.failing = failingTests(c.Command, string(out))
		r.Exit = -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			r.Exit = ee.ExitCode()
		}
		if ctx.Err() == context.DeadlineExceeded {
			r.Output += "\n(stopped after " + buildTimeout.String() + ")"
		} else if r.Exit == -1 {
			r.Output += "\n" + err.Error()
		}
	}
	r.OK = err == nil
	return r
}

// tailLines: the last n lines of s, at most max bytes.
func tailLines(s string, n, max int) string {
	s = strings.TrimRight(s, "\n")
	ls := strings.Split(s, "\n")
	if len(ls) > n {
		ls = append([]string{fmt.Sprintf("… %d lines before", len(ls)-n)}, ls[len(ls)-n:]...)
	}
	s = strings.Join(ls, "\n")
	if len(s) > max {
		s = "…" + s[len(s)-max:]
	}
	return s
}

// SkipBuildCheck: go ahead with the code-changing steps without a working
// build, saying why (kept, and told to the agent).
func (h *Hub) SkipBuildCheck(why string) (BuildCheck, error) {
	root, err := h.need()
	if err != nil {
		return BuildCheck{}, err
	}
	if why = strings.TrimSpace(why); why == "" {
		return BuildCheck{}, errors.New("say why the steps may go ahead without a working build")
	}
	_, project := h.trackProjectDir(root)
	buildMu.Lock()
	st := loadBuildStates(root)[project]
	st.Skip = &BuildSkip{At: time.Now(), By: h.me(), Why: why}
	err = saveBuildState(root, project, st)
	buildMu.Unlock()
	if err != nil {
		return BuildCheck{}, err
	}
	h.Bus.Publish(bus.Event{Type: "buildcheck.changed", Summary: "Going ahead without a working build: " + why})
	return h.BuildCheck()
}

// needsBuild: the track steps that change code or run the tests.
func needsBuild(cmd string) bool {
	switch cmd {
	case workflow.ReproduceCmd, workflow.CharacterizeCmd, workflow.FixCmd, workflow.ChangeDoCmd, workflow.SliceCmd:
		return true
	}
	return false
}

// buildGate: why a code-changing track step may not start yet ("" = it
// may): the project has build files, and no passing check or skip.
func (h *Hub) buildGate(cmd string) string {
	if !needsBuild(cmd) {
		return ""
	}
	root := h.Root()
	if root == "" {
		return ""
	}
	dir, project := h.trackProjectDir(root)
	buildMu.Lock()
	st := loadBuildStates(root)[project]
	buildMu.Unlock()
	if st.Skip != nil || st.Last != nil && st.Last.OK {
		return ""
	}
	if len(st.Commands) == 0 && len(detectBuild(dir).Stacks) == 0 {
		return "" // nothing to build (no build files, no commands of the person's)
	}
	if st.Last == nil {
		return "the project's build check has not run yet: run it on the step (Build check), or go ahead without a working build"
	}
	return "the project's build check failed: fix the build (the step's Build check shows what failed), or go ahead without a working build"
}

// buildBrief tells a code-changing step's agent how the project builds.
func buildBrief(root, project, cmd string) string {
	if !needsBuild(cmd) && cmd != workflow.DiscoverCmd {
		return ""
	}
	buildMu.Lock()
	st := loadBuildStates(root)[project]
	buildMu.Unlock()
	var b strings.Builder
	switch {
	case st.Last != nil:
		state := "passed"
		if !st.Last.OK {
			state = "failed"
		}
		fmt.Fprintf(&b, "The project's build check (%s, by %s) %s:", st.Last.At.Format("2006-01-02 15:04"), textutil.FirstNonEmpty(st.Last.By, "the person"), state)
		for _, r := range st.Last.Results {
			if r.OK {
				fmt.Fprintf(&b, "\n- %s: `%s` works (%.0fs)", r.ID, r.Command, r.Seconds)
			} else {
				fmt.Fprintf(&b, "\n- %s: `%s` failed (exit %d); its last lines:\n```\n%s\n```", r.ID, r.Command, r.Exit, tailLines(r.Output, 15, 2000))
			}
		}
		b.WriteString("\nUse these commands to build and test; tests that failed before your change are not yours to fix unless the work says so, but say which they are.")
	case len(st.Commands) > 0:
		b.WriteString("The person's commands to build and test the project:")
		for _, c := range st.Commands {
			fmt.Fprintf(&b, "\n- %s: `%s`", c.ID, c.Command)
		}
	}
	if st.Skip != nil {
		fmt.Fprintf(&b, "\n%s went ahead without a working build: %q. Do what you can without building; say clearly what you could not build or run.", st.Skip.By, st.Skip.Why)
	}
	return strings.TrimSpace(b.String())
}

// ---- detection ----

func detectBuild(dir string) BuildCheck {
	has := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	glob := func(p string) string {
		m, _ := filepath.Glob(filepath.Join(dir, p))
		if len(m) > 0 {
			return filepath.Base(m[0])
		}
		return ""
	}
	exe := func(unix, win string) string {
		if runtime.GOOS == "windows" {
			return win
		}
		return unix
	}
	c := BuildCheck{Stacks: []BuildStack{}, Tools: []BuildTool{}, Commands: []CheckCommand{}}
	stack := func(id, name, file string) { c.Stacks = append(c.Stacks, BuildStack{ID: id, Name: name, File: file}) }
	tool := func(id, forStack, need, why string) {
		for _, t := range c.Tools {
			if t.ID == id {
				return
			}
		}
		t := toolInfo(id)
		t.For, t.Need, t.NeedWhy = forStack, need, why
		c.Tools = append(c.Tools, t)
	}
	command := func(id, cmd string) {
		label := checkLabels[id]
		c.Commands = append(c.Commands, CheckCommand{ID: id, Label: label, Command: cmd})
	}

	if has("go.mod") {
		stack("go", "Go", "go.mod")
		need := firstMatch(read("go.mod"), `(?m)^go\s+(\d+\.\d+)`)
		tool("go", "Go", need, "go.mod")
		command("deps", "go mod download")
		command("build", "go build ./...")
		command("test", "go test ./...")
		command(formatID, "gofmt -w {files:.go}")
	}
	if has("package.json") {
		stack("node", "Node.js", "package.json")
		var pj struct {
			Engines map[string]string `json:"engines"`
			Scripts map[string]string `json:"scripts"`
		}
		_ = json.Unmarshal([]byte(read("package.json")), &pj)
		need, why := firstMatch(pj.Engines["node"], `(\d+(?:\.\d+)?)`), "package.json engines"
		if v := firstMatch(read(".nvmrc"), `(\d+(?:\.\d+)?)`); v != "" {
			need, why = v, ".nvmrc"
		}
		tool("node", "Node.js", need, why)
		pm, install := "npm", "npm install"
		switch {
		case has("pnpm-lock.yaml"):
			pm, install = "pnpm", "pnpm install --frozen-lockfile"
		case has("yarn.lock"):
			pm, install = "yarn", "yarn install --frozen-lockfile"
		case has("bun.lockb") || has("bun.lock"):
			pm, install = "bun", "bun install"
		case has("package-lock.json"):
			install = "npm ci"
		}
		if pm != "npm" {
			tool(pm, "Node.js", "", "")
		} else {
			tool("npm", "Node.js", "", "")
		}
		command("deps", install)
		if pj.Scripts["build"] != "" {
			command("build", pm+" run build")
		}
		if t := pj.Scripts["test"]; t != "" && !strings.Contains(t, "no test specified") {
			command("test", pm+" test")
		}
		if usesPrettier(read("package.json"), has) {
			run := map[string]string{"npm": "npx", "pnpm": "pnpm exec", "yarn": "yarn", "bun": "bunx"}[pm]
			command(formatID, run+" prettier --write --ignore-unknown {files:.js,.jsx,.mjs,.cjs,.ts,.tsx,.vue,.svelte,.css,.scss,.less,.html,.json}")
		}
	}
	if has("pyproject.toml") || has("requirements.txt") || has("setup.py") {
		file := textutil.FirstNonEmpty(map[bool]string{true: "pyproject.toml"}[has("pyproject.toml")], map[bool]string{true: "requirements.txt"}[has("requirements.txt")], "setup.py")
		stack("python", "Python", file)
		need, why := firstMatch(read("pyproject.toml"), `requires-python\s*=\s*"[^\d]*(\d+\.\d+)`), "pyproject.toml"
		if v := firstMatch(read(".python-version"), `(\d+\.\d+)`); v != "" {
			need, why = v, ".python-version"
		}
		tool("python", "Python", need, why)
		py := exe(".venv/bin/python", `.venv\Scripts\python`)
		venv := exe("python3", "python") + " -m venv .venv"
		switch {
		case has("uv.lock"):
			tool("uv", "Python", "", "")
			command("deps", "uv sync")
			py = "uv run python"
		case has("poetry.lock"):
			tool("poetry", "Python", "", "")
			command("deps", "poetry install")
			py = "poetry run python"
		case has("requirements.txt"):
			command("deps", venv+" && "+py+" -m pip install -r requirements.txt")
		default:
			command("deps", venv+" && "+py+" -m pip install -e .")
		}
		command("build", py+" -m compileall -q .")
		pyText := read("pyproject.toml") + read("requirements.txt") + read("requirements-dev.txt")
		switch {
		case strings.Contains(pyText, "[tool.ruff") || has("ruff.toml") || has(".ruff.toml"):
			command(formatID, py+" -m ruff format -q {files:.py}")
		case strings.Contains(pyText, "[tool.black") || cachedRE(`(?m)^black\b`).MatchString(pyText):
			command(formatID, py+" -m black -q {files:.py}")
		}
		if has("pytest.ini") || has("conftest.py") || has("tests") || strings.Contains(read("pyproject.toml")+read("requirements.txt"), "pytest") {
			command("test", py+" -m pytest")
		} else {
			command("test", py+" -m unittest discover")
		}
	}
	javaNeed := func(text string) string {
		return firstMatch(text, `<(?:maven\.compiler\.release|maven\.compiler\.source|java\.version|release)>\s*(?:1\.)?(\d+)`)
	}
	if has("pom.xml") {
		stack("maven", "Java (Maven)", "pom.xml")
		tool("java", "Java (Maven)", javaNeed(read("pom.xml")), "pom.xml")
		mvn := "mvn"
		if has("mvnw") {
			mvn = exe("./mvnw", `mvnw.cmd`)
		} else {
			tool("maven", "Java (Maven)", "", "")
		}
		command("build", mvn+" -B -q -DskipTests package")
		command("test", mvn+" -B test")
		if strings.Contains(read("pom.xml"), "spotless-maven-plugin") {
			command(formatID, mvn+" -B -q spotless:apply -DspotlessFiles={regex:.java,.kt}")
		}
	}
	if g := textutil.FirstNonEmpty(map[bool]string{true: "build.gradle.kts"}[has("build.gradle.kts")], map[bool]string{true: "build.gradle"}[has("build.gradle")]); g != "" {
		stack("gradle", "Java/Kotlin (Gradle)", g)
		tool("java", "Java/Kotlin (Gradle)", firstMatch(read(g), `(?:languageVersion\.set\(JavaLanguageVersion\.of\(|JavaVersion\.VERSION_(?:1_)?|sourceCompatibility\s*=\s*['"]?)(\d+)`), g)
		gradle := "gradle"
		if has("gradlew") {
			gradle = exe("./gradlew", `gradlew.bat`)
		} else {
			tool("gradle", "Java/Kotlin (Gradle)", "", "")
		}
		command("build", gradle+" build -x test")
		command("test", gradle+" test")
	}
	if f := textutil.FirstNonEmpty(glob("*.sln"), glob("*.csproj"), glob("*.fsproj")); f != "" {
		stack("dotnet", ".NET", f)
		need, why := firstMatch(read("global.json"), `"version"\s*:\s*"(\d+\.\d+)`), "global.json"
		if need == "" {
			need, why = firstMatch(read(f), `<TargetFramework>net(\d+\.\d+)`), f
		}
		tool("dotnet", ".NET", need, why)
		command("deps", "dotnet restore")
		command("build", "dotnet build --no-restore")
		command(formatID, "dotnet format --no-restore --include {files:.cs,.vb,.fs}")
		command("test", "dotnet test --no-build")
	}
	if has("Cargo.toml") {
		stack("rust", "Rust", "Cargo.toml")
		tool("cargo", "Rust", firstMatch(read("Cargo.toml"), `rust-version\s*=\s*"(\d+\.\d+)`), "Cargo.toml")
		command("build", "cargo build")
		command("test", "cargo test")
	}
	if has("Gemfile") {
		stack("ruby", "Ruby", "Gemfile")
		need := firstMatch(read(".ruby-version"), `(\d+\.\d+)`)
		tool("ruby", "Ruby", need, ".ruby-version")
		tool("bundler", "Ruby", "", "")
		command("deps", "bundle install")
		if has("spec") {
			command("test", "bundle exec rspec")
		} else if has("Rakefile") {
			command("test", "bundle exec rake test")
		}
	}
	if has("composer.json") {
		stack("php", "PHP", "composer.json")
		tool("php", "PHP", firstMatch(read("composer.json"), `"php"\s*:\s*"[^\d]*(\d+\.\d+)`), "composer.json")
		tool("composer", "PHP", "", "")
		command("deps", "composer install")
		if has("phpunit.xml") || has("phpunit.xml.dist") {
			command("test", exe("vendor/bin/phpunit", `vendor\bin\phpunit`))
		}
	}
	if len(c.Stacks) == 0 && hasPySources(dir) {
		// Python with no manifest: its sources, and pytest when the project
		// or its tests name it (else unittest), in a virtual environment
		stack("python", "Python", "*.py files")
		tool("python", "Python", firstMatch(read(".python-version"), `(\d+\.\d+)`), ".python-version")
		py := exe(".venv/bin/python", `.venv\Scripts\python`)
		venv := exe("python3", "python") + " -m venv .venv"
		usesPytest := strings.Contains(read("README.md")+read("README"), "pytest") || has("conftest.py") || has("pytest.ini")
		if !usesPytest {
			tests, _ := filepath.Glob(filepath.Join(dir, "tests", "*.py"))
			for _, f := range tests {
				if b, _ := os.ReadFile(f); strings.Contains(string(b), "pytest") {
					usesPytest = true
					break
				}
			}
		}
		if usesPytest {
			command("deps", venv+" && "+py+" -m pip install pytest")
			command("build", py+" -m compileall -q .")
			command("test", py+" -m pytest")
		} else {
			command("build", exe("python3", "python")+" -m compileall -q .")
			command("test", exe("python3", "python")+" -m unittest discover")
		}
	}
	if has("Makefile") && len(c.Stacks) == 0 {
		stack("make", "Make", "Makefile")
		tool("make", "Make", "", "")
		mk := read("Makefile")
		if cachedRE(`(?m)^build:`).MatchString(mk) {
			command("build", "make build")
		} else {
			command("build", "make")
		}
		if cachedRE(`(?m)^test:`).MatchString(mk) {
			command("test", "make test")
		}
	}
	// one deps, build and test each, in that order, when stacks share them
	var sorted []CheckCommand
	for _, id := range checkIDs {
		var parts []string
		for _, x := range c.Commands {
			if x.ID == id {
				parts = append(parts, x.Command)
			}
		}
		if len(parts) > 0 {
			sorted = append(sorted, CheckCommand{ID: id, Label: checkLabels[id], Command: strings.Join(parts, " && ")})
		}
	}
	if sorted == nil {
		sorted = []CheckCommand{}
	}
	c.Commands = sorted
	return c
}

// usesPrettier: package.json depends on Prettier, or a Prettier config
// is there.
func usesPrettier(pkg string, has func(string) bool) bool {
	if strings.Contains(pkg, `"prettier"`) {
		return true
	}
	for _, f := range []string{".prettierrc", ".prettierrc.json", ".prettierrc.js", ".prettierrc.cjs", ".prettierrc.mjs", ".prettierrc.yaml", ".prettierrc.yml", "prettier.config.js", "prettier.config.mjs"} {
		if has(f) {
			return true
		}
	}
	return false
}

// checkLabels: the build check's commands, by ID, in the order they run
// (format runs only on a slice's files, formatslice.go)
var (
	checkIDs    = []string{"deps", "build", "test", formatID}
	checkLabels = map[string]string{"deps": "Install dependencies", "build": "Build", "test": "Test", formatID: "Format a slice's files"}
)

var reCache sync.Map // pattern → *regexp.Regexp (the detectors' fixed patterns)

func cachedRE(pat string) *regexp.Regexp {
	if r, ok := reCache.Load(pat); ok {
		return r.(*regexp.Regexp)
	}
	r := regexp.MustCompile(pat)
	reCache.Store(pat, r)
	return r
}

// hasPySources: Python files in the folder or one level down (not in a
// virtual environment, dependencies or hidden folders).
func hasPySources(dir string) bool {
	if m, _ := filepath.Glob(filepath.Join(dir, "*.py")); len(m) > 0 {
		return true
	}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		n := e.Name()
		if !e.IsDir() || strings.HasPrefix(n, ".") || n == "venv" || n == "node_modules" || n == "__pycache__" {
			continue
		}
		if m, _ := filepath.Glob(filepath.Join(dir, n, "*.py")); len(m) > 0 {
			return true
		}
	}
	return false
}

func firstMatch(s, re string) string {
	if s == "" {
		return ""
	}
	if m := cachedRE(re).FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// ---- tools ----

type toolSpec struct {
	name, exe, winExe string
	args              []string
	brew, winget, apt string
	other             []InstallStep // the same on every OS
	link              string
}

var toolSpecs = map[string]toolSpec{
	"go":       {name: "Go", exe: "go", args: []string{"version"}, brew: "go", winget: "GoLang.Go", apt: "golang-go", link: "https://go.dev/dl/"},
	"node":     {name: "Node.js", exe: "node", args: []string{"--version"}, brew: "node", winget: "OpenJS.NodeJS.LTS", apt: "nodejs npm", link: "https://nodejs.org/en/download"},
	"npm":      {name: "npm", exe: "npm", args: []string{"--version"}, link: "https://nodejs.org/en/download"}, // comes with Node.js
	"pnpm":     {name: "pnpm", exe: "pnpm", args: []string{"--version"}, other: []InstallStep{{Label: "Corepack (Node.js)", Command: "corepack enable pnpm"}}, link: "https://pnpm.io/installation"},
	"yarn":     {name: "Yarn", exe: "yarn", args: []string{"--version"}, other: []InstallStep{{Label: "Corepack (Node.js)", Command: "corepack enable yarn"}}, link: "https://yarnpkg.com/getting-started/install"},
	"bun":      {name: "Bun", exe: "bun", args: []string{"--version"}, brew: "oven-sh/bun/bun", link: "https://bun.sh/docs/installation"},
	"python":   {name: "Python", exe: "python3", winExe: "python", args: []string{"--version"}, brew: "python", winget: "Python.Python.3.12", apt: "python3 python3-venv python3-pip", link: "https://www.python.org/downloads/"},
	"uv":       {name: "uv", exe: "uv", args: []string{"--version"}, brew: "uv", winget: "astral-sh.uv", link: "https://docs.astral.sh/uv/getting-started/installation/"},
	"poetry":   {name: "Poetry", exe: "poetry", args: []string{"--version"}, other: []InstallStep{{Label: "pipx", Command: "pipx install poetry"}}, link: "https://python-poetry.org/docs/#installation"},
	"java":     {name: "Java (JDK)", exe: "java", args: []string{"-version"}, brew: "--cask temurin", winget: "EclipseAdoptium.Temurin.21.JDK", apt: "openjdk-21-jdk", link: "https://adoptium.net/"},
	"maven":    {name: "Maven", exe: "mvn", args: []string{"-v"}, brew: "maven", apt: "maven", link: "https://maven.apache.org/install.html"},
	"gradle":   {name: "Gradle", exe: "gradle", args: []string{"--version"}, brew: "gradle", link: "https://gradle.org/install/"},
	"dotnet":   {name: ".NET SDK", exe: "dotnet", args: []string{"--version"}, brew: "--cask dotnet-sdk", winget: "Microsoft.DotNet.SDK.8", apt: "dotnet-sdk-8.0", link: "https://dotnet.microsoft.com/download"},
	"cargo":    {name: "Rust (cargo)", exe: "cargo", args: []string{"--version"}, brew: "rustup", winget: "Rustlang.Rustup", link: "https://rustup.rs/"},
	"ruby":     {name: "Ruby", exe: "ruby", args: []string{"--version"}, brew: "ruby", winget: "RubyInstallerTeam.Ruby.3.2", apt: "ruby-full", link: "https://www.ruby-lang.org/en/documentation/installation/"},
	"bundler":  {name: "Bundler", exe: "bundle", args: []string{"--version"}, other: []InstallStep{{Label: "RubyGems", Command: "gem install bundler"}}, link: "https://bundler.io/"},
	"php":      {name: "PHP", exe: "php", args: []string{"--version"}, brew: "php", apt: "php-cli", link: "https://www.php.net/downloads"},
	"composer": {name: "Composer", exe: "composer", args: []string{"--version"}, brew: "composer", link: "https://getcomposer.org/download/"},
	"make":     {name: "Make", exe: "make", args: []string{"--version"}, apt: "build-essential", link: "https://www.gnu.org/software/make/", other: nil},
}

func toolInfo(id string) BuildTool {
	s := toolSpecs[id]
	t := BuildTool{ID: id, Name: s.name, Link: s.link}
	switch runtime.GOOS {
	case "darwin":
		if s.brew != "" {
			t.Install = append(t.Install, InstallStep{Label: "Homebrew", Command: "brew install " + s.brew})
		}
		if id == "make" {
			t.Install = append(t.Install, InstallStep{Label: "Xcode command line tools", Command: "xcode-select --install"})
		}
	case "windows":
		if s.winget != "" {
			t.Install = append(t.Install, InstallStep{Label: "winget", Command: "winget install -e --id " + s.winget})
		}
	default:
		if s.apt != "" {
			t.Install = append(t.Install, InstallStep{Label: "apt (Debian, Ubuntu)", Command: "sudo apt install " + s.apt})
		}
	}
	t.Install = append(t.Install, s.other...)
	return t
}

var (
	versionRE     = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)
	javaVersionRE = regexp.MustCompile(`version "(\d+(?:\.\d+)*)`)
)

// checkTools finds each tool on the PATH and asks its version.
func checkTools(ctx context.Context, ts []BuildTool) {
	var wg sync.WaitGroup
	for i := range ts {
		wg.Add(1)
		go func(t *BuildTool) {
			defer wg.Done()
			s := toolSpecs[t.ID]
			name := s.exe
			if runtime.GOOS == "windows" && s.winExe != "" {
				name = s.winExe
			}
			p, err := exec.LookPath(name)
			if err != nil {
				t.Problem = "not installed (no `" + name + "` on the PATH)"
				return
			}
			t.Found = true
			cx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			cmd := procutil.CommandContext(cx, p, s.args...)
			cmd.Env = safeenv.Clean(os.Environ())
			out, _ := cmd.CombinedOutput()
			t.Version = versionOf(t.ID, string(out))
			t.OK = true
			if t.Need != "" && t.Version != "" && versionLess(t.Version, t.Need) {
				t.OK = false
				t.Problem = fmt.Sprintf("version %s is older than the %s the project needs (%s)", t.Version, t.Need, t.NeedWhy)
			}
		}(&ts[i])
	}
	wg.Wait()
}

// versionOf: the tool's version from its output (java's first line names
// it in quotes: "17.0.2" or "21").
func versionOf(id, out string) string {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		l := sc.Text()
		if id == "java" {
			if m := javaVersionRE.FindStringSubmatch(l); m != nil {
				v := m[1]
				v = strings.TrimPrefix(v, "1.") // 1.8.0 is Java 8
				return v
			}
			continue
		}
		if m := versionRE.FindString(l); m != "" {
			return m
		}
	}
	return ""
}

// versionLess: a is older than b (numbers compared part by part; b may be
// "17" or "1.22").
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range pb {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		y, _ = strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return false
}
