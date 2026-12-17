package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/procutil"
	"workflowstudio/internal/workflow"
)

// The tracks for an existing project (workflow/tracks.go). Two kinds of
// folder in the project:
//
//	baseline/            the project as it is now, shared by every change
//	                     (Discover): current-state.md, requirements.md
//	                     (EARS, ids EX-…), conventions.md, code-units/
//	                     (a page per module: each unit's purpose and what
//	                     is special), index.md (every unit), glossary.md,
//	                     commit.txt (codemap.go reads and checks them)
//	bugs/NNN-<slug>/     one bug (Bugfix): report, repro, cause, fix, verify
//	changes/NNN-<slug>/  one change (Change, Refactor, Modernize, Migrate):
//	                     change or characterize, plan, tasks, inventory or
//	                     mapping, slices, verify…
//
// A folder is the current piece of work until it is closed: Start the
// next one writes .done in it (a verified bug's verify.md closes it too).

const (
	baselineDir = "baseline"
	doneMark    = ".done"
)

var workFolderRE = regexp.MustCompile(`^(\d{3,})-[a-z0-9][a-z0-9-]*$`)

func folderNum(name string) int {
	n, _ := strconv.Atoi(workFolderRE.FindStringSubmatch(name)[1])
	return n
}

// workFolders are a kind's folders (bugs | changes), oldest first.
func workFolders(dir, kind string) []string {
	ents, _ := os.ReadDir(filepath.Join(dir, kind))
	var out []string
	for _, e := range ents {
		if e.IsDir() && workFolderRE.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return folderNum(out[i]) < folderNum(out[j]) })
	return out
}

// currentWork is the folder of the piece of work under way ("" when none:
// the track's first step that asks for input starts one).
func currentWork(dir, kind string) string {
	l := workFolders(dir, kind)
	if len(l) == 0 {
		return ""
	}
	last := filepath.Join(dir, kind, l[len(l)-1])
	if fileExists(filepath.Join(last, doneMark)) || (kind == "bugs" && fileExists(filepath.Join(last, "verify.md"))) {
		return ""
	}
	return l[len(l)-1]
}

func nextWorkNumber(dir, kind string) int {
	n := 0
	for _, f := range workFolders(dir, kind) {
		n = max(n, folderNum(f))
	}
	return n + 1
}

// closeWork marks the current piece of work done (Start the next one).
func closeWork(dir, kind string) {
	if cur := currentWork(dir, kind); cur != "" {
		_ = os.WriteFile(filepath.Join(dir, kind, cur, doneMark), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o644)
	}
}

// headCommit is the project's current git commit ("" when it is not a
// git repository).
func headCommit(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := procutil.CommandContext(ctx, "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// baselineStatus says what Discover has to do: write the baseline, bring
// it up to date with the commits since, or only confirm it.
func baselineStatus(dir, at string) string {
	b, err := os.ReadFile(filepath.Join(dir, baselineDir, "commit.txt"))
	if err != nil || !fileExists(filepath.Join(dir, baselineDir, "requirements.md")) {
		return "There is no baseline yet: write it from the code, its tests and its history."
	}
	was := strings.TrimSpace(string(b))
	head := headCommit(dir)
	switch {
	case head == "" || was == "" || was == "none":
		return "A baseline exists (" + at + "): read it, check it against the code, and update what is no longer true."
	case strings.HasPrefix(head, was) || strings.HasPrefix(was, head):
		return "The baseline is up to date with the code (commit " + short(head) + "): read it, say so in one line, and change nothing unless something is plainly wrong."
	}
	return fmt.Sprintf("The baseline was written at commit %s; the code is now at %s. Update only what the commits since changed (git log --stat %s..HEAD): the code units of the changed files (code-units/ and index.md: rewrite changed units, add new ones, drop deleted ones), the requirements they do, new terms in glossary.md, and set commit.txt to the new commit.", short(was), short(head), short(was))
}

func short(c string) string {
	if len(c) > 10 {
		return c[:10]
	}
	return c
}

// unitPages: what a module's page in code-units/ holds (Discover, and
// its parts when it is split by module: discoversplit.go).
const unitPages = `every code unit in it (a class, a struct or type with its methods, a file of functions, a UI component, a job, a command or endpoint handler), each under its own heading "### <unit id>" (its qualified name, e.g. orders.OrderPricing, kept the same across updates) with:
  - Where: path:line, and its kind.
  - What it does: its behaviour, inputs and outputs, in a few lines.
  - Purpose: why it exists, the use case it serves, and its requirements (EX-…).
  - Special: what a change to it must know: side effects (database, files, network, messages), state, caching, concurrency, transactions and retries, security checks, configuration and feature flags, reflection, generated code or framework magic, workarounds and TODOs, performance traps. "Nothing special" when there is none.
  - Uses / used by: the units it calls and those that call it, as links to their headings.
  - Tests: the tests that cover it, or "no test".
  Data holders, constants and generated code get one line each under "Minor units", not a section.
`

// trackGuide is how to run a track step in this project.
func trackGuide(dir, project, track, cmd string) string {
	t := workflow.TrackByID(track)
	if t == nil {
		return ""
	}
	pre := ""
	if project != "" {
		pre = project + "/"
	}
	base := pre + baselineDir + "/"
	cur := currentWork(dir, t.Folder)
	folder := pre + t.Folder + "/" + cur + "/"
	// the folder: the track's first step that asks for input starts it
	starts := ""
	for _, s := range t.Steps {
		if strings.TrimSpace(s.Input) == "" {
			starts = s.Cmd
			break
		}
	}
	n := nextWorkNumber(dir, t.Folder)
	where := "The work's folder is " + folder + ": read what earlier steps wrote there first."
	if cmd == starts {
		if cur == "" {
			where = fmt.Sprintf("Start the work's folder %s%s/%03d-<short-slug>/ (a few words of it in kebab-case, e.g. %03d-store-credit).", pre, t.Folder, n, n)
		} else {
			where = "The work's folder is " + folder + " (started earlier): keep working in it."
		}
	} else if cur == "" && cmd != workflow.DiscoverCmd {
		where = "There is no work folder yet: the step that starts it has not run. Say so and stop."
	}
	common := "This project exists already: understand what is there before changing it, change only what this work needs, keep the project's conventions (" + base + "conventions.md when there is one), and never weaken or delete a test to make it pass. " + findUnits(base) + runCmds
	if track == workflow.TrackBugfix {
		common = "This is a bug in an existing project: change only what the bug needs, keep the project's style, structure and test framework, and never weaken or delete a test to make it pass. " + findUnits(base) + runCmds
		where = strings.Replace(where, "work's folder", "bug's folder", 1)
	}
	if cmd == workflow.DiscoverCmd {
		return common + baselineStatus(dir, base) + "\n\nThe baseline is in " + base + `, shared by every change to this project:
- current-state.md: what the system does (for whom, its main use cases), its modules and what each is for, its entry points (APIs, screens, jobs, commands), data stores and their main tables, integrations, how to build, test and run it (the exact commands, and whether they work now: run the build and the tests once and record the results: which pass, which fail), and its risky areas (no tests, complex, changed often: git log helps).
- requirements.md: what it does today, as EARS requirements grouped by module, each with an id (EX-001, EX-002…), the code that does it (file) and the tests that cover it, or "no test". Only behaviour the code or the tests show; mark a guess [UNSURE].
- conventions.md: the project's principles as its code shows them: language and framework versions, layout and layering, naming, error handling, logging, configuration, the test framework and style. Every change follows them.
- code-units/<module>.md, one page per module: ` + unitPages + `- index.md: the global index of the code. A table per module (module, path, what it is for, its page), then a table of every code unit: id (a link to its section in code-units/), kind, where (path:line), what it does in one line, its requirements (EX-…) and its tests. Every unit in code-units/ is in it, and every link resolves. End with "Coverage": the modules documented, and those not yet (with why); when the code is too large for one run, document first what the input asks for, then the entry points and the risky areas, and leave the rest listed there for the next Discover.
- glossary.md: the domain's words as the users and the code use them, in one table: term, what it means, its other names (synonyms, abbreviations, its names in the code), the code units that hold it (links to their sections in code-units/) and its requirements (EX-…). Every term a requirement or a unit page uses that a newcomer would not know.
- commit.txt: the commit you documented (git rev-parse HEAD), or "none" outside git.

Before you finish, check that every link in index.md, code-units/ and glossary.md resolves: each path:line exists, each link reaches its heading, each unit page is in index.md. The app checks them too and shows the code map.

In requirements.md, each requirement also names the code units that do it (their ids), so requirements and units link both ways. Read the code to write the unit pages, not only names and signatures; mark a guess [UNSURE]. If you generate pages or tables with a script, check its output: no field may say undefined, null or [object Object]; write what is missing from the code, or [UNSURE].

Change no code. Keep each file readable: sections per module, links to the code (path:line).`
	}
	g := guides(base)[cmd]
	if g == "" {
		return ""
	}
	if questionDocs[cmd] != "" {
		g += "\n\n" + askFirst // open questions (openquestions.go)
	}
	if cmd == workflow.SliceCmd && cur != "" {
		g += "\n\n" + sliceThisRun(filepath.Join(dir, filepath.FromSlash(t.Folder), cur), lessonsPath(strings.TrimSuffix(pre, "/")))
	}
	if track == workflow.TrackModernize && buildFirst[cmd] != "" {
		g += "\n\n" + buildFirst[cmd]
	}
	return common + where + "\n\n" + g
}

// sliceThisRun names the slice Next slice works on (sliceToWork) and why.
func sliceThisRun(dir, lessons string) string {
	w, why := sliceToWork(readSlices(dir))
	if w == nil {
		return "This run: every slice in slices.md is ticked and passed its check. Say so and change nothing."
	}
	name := fmt.Sprintf("S%d %s", w.N, w.Name)
	switch why {
	case "fix":
		return fmt.Sprintf("This run: fix %s. Its check failed (%s): read what failed there and in slices-log.md, and fix that, this slice only, on top of the changes already made (never roll them back). %s Do not start the next slice. %s", name, w.Check, fixSelfTicked, writeLesson(lessons))
	case "finish":
		return fmt.Sprintf("This run: %s again. It is ticked but not checked yet, so this is a rerun of it: read slices-log.md for what was done, then finish or correct it (with the notes and feedback given), this slice only. Do not start the next slice.", name)
	}
	return "This run: " + name + ", the first slice not ticked."
}

// How Next slice is tested. By itself, the agent runs the slice's tests
// as it goes and ticks it. When the project has build commands, the app
// runs them instead (slicetest.go): the agent edits and compiles, and the
// app swaps these passages for the app-tested ones.
const (
	sliceSelfTested = `Do it as the slice says, following conventions.md, running the related tests as you go. When its tests and the pinning tests (characterize.md) pass, tick it ("- [x]").
Append to slices-log.md: the slice, what changed (files), the tests' results. When you cannot make it build and pass, leave it unticked, append to slices-log.md the slice, "NOT DONE" and what fails (the command and the error), and stop: never start another slice. `
	sliceSelfRuns = quickRuns + `Build only the modules the slice touched and those they need, where the build tool can (e.g. mvn -pl <modules> -am), and run the tests of the code the slice changes and the pinning tests, not the whole suite: Verify slice runs that.`
	fixSelfTicked = `It is ticked ("- [x]") once it builds and its tests and the pinning tests pass; append to slices-log.md what you fixed.`

	sliceAppTested = `Do it as the slice says, following conventions.md. Do not build, compile or run the tests yourself, and do not tick the slice: when you stop, the app builds the project (which compiles the code and its tests) and runs the tests, without AI, and when the build or a test fails it gives you the failing command and its last lines here, in this conversation, to fix. It ticks the slice once they pass.
Append to slices-log.md: the slice and what changed (files). When you cannot do the slice at all, append to slices-log.md the slice, "NOT DONE" and why, and stop: never start another slice. `
	sliceAppRuns = `Leave the build and the tests to the app: run no build, compile or test command. Run a command only to learn something the code does not tell you (e.g. git log), and keep it short.`
	fixAppTicked = `Do not build or run the tests: the app does when you stop, and ticks it once they pass. Append to slices-log.md what you fixed.`
)

// Next slice of a Modernize work changes the build files first. By
// itself the agent builds then; app-tested, the app's build shows what
// still breaks.
const (
	sliceBuildFirstSelf = `When the slice changes the build files, make that change first and build before touching the code; then fix only what the slice's upgrade breaks, building and running the tests until they pass. Use an automated recipe (e.g. OpenRewrite) for a mechanical rewrite when inventory.md names one, and review what it changed.`
	sliceBuildFirstApp  = `When the slice changes the build files, make that change first; then change only what the slice's upgrade breaks (what inventory.md says it forces), and the app's build shows what still breaks. Use an automated recipe (e.g. OpenRewrite) for a mechanical rewrite when inventory.md names one, and review what it changed.`
)

// appTested swaps a Next slice prompt's self-testing passages for the
// app-tested ones.
func appTested(prompt string) string {
	return strings.NewReplacer(sliceSelfTested, sliceAppTested, sliceSelfRuns, sliceAppRuns, fixSelfTicked, fixAppTicked, sliceBuildFirstSelf, sliceBuildFirstApp).Replace(prompt)
}

// keepChanges: Next slice keeps what it changed, even when it does not
// build. Told to keep the build green, an agent that could not make a
// slice compile rolled its changes back: every slice ended unchanged and
// nothing was ever committed, while a failing slice's changes are what
// Verify slice reports and the next run fixes.
const keepChanges = "Keep every change the slice made applied in the working tree, even when it does not compile or its tests fail: never roll it back (no git checkout, restore, reset, stash or clean, and no undoing your edits by hand). A slice that fails with its changes in place is fixed from there by the next run; one rolled back is lost. "

// buildFirst: a modernization upgrades the build before the code that
// depends on it (a Java project: pom.xml or build.gradle first, then the
// classes). A version bump and the code changes it forces go in one slice:
// alone, the bump would leave the build red (Spring Boot 3 without javax
// to jakarta does not compile).
var buildFirst = map[string]string{
	workflow.InventoryCmd: `Build first: list the build files (pom.xml and every module's, the parent and BOMs, build.gradle, package.json…) and, for each version that changes, what it forces in the code (e.g. Spring Boot 3 forces javax to jakarta; Java 17+ removes some APIs). Say which changes can be made in the build alone and still compile, and which need code changes with them. For a multi-module build, list the modules in dependency order (those others depend on first). Name an automated recipe where one exists for a mechanical rewrite (e.g. OpenRewrite for Java and Spring upgrades).`,
	workflow.SlicesCmd: `Order the slices build first, then code:
- C1 Build tooling: what changes in the build files only and stays green on the current versions (build plugins such as the compiler and surefire, the enforcer rules, the toolchain, the wrapper). No production code.
- C2 Language version: the language level in the build (e.g. <release>25</release>), with only the code the new version breaks (removed APIs, illegal reflective access).
- Then one framework or library upgrade per slice, each with the code changes it forces in the same slice so the build stays green (e.g. Spring Boot 3 with javax to jakarta), the parent build file before the modules, and modules in dependency order (those others depend on first).
- Last, modernizing the code itself on the upgraded build (new language features, UI or framework migrations a screen or component at a time): never before the build it needs is green.
Never put a version bump in one slice and the fixes it forces in a later one.`,
	workflow.SliceCmd: sliceBuildFirstSelf,
}

// findUnits: the steps after Discover find code through its index of the
// code units (index.md, code-units/) before searching the code.
func findUnits(base string) string {
	return "Find the code through " + base + "index.md (every code unit: where it is, what it does, its requirements and tests) and its pages in " + base + "code-units/ (purpose, what is special, who uses it) when they exist, then read the code itself. "
}

// runCmds: how the steps run commands. The agent's own shell may be
// turned off (Flow Studio's run_command replaces Claude's Bash); a real run
// gave up on git log when Bash was refused.
const runCmds = "Run commands (the tests, the build, git log, git blame) with Flow Studio's run_command tool; when your own shell tool is refused, use run_command instead, and never skip a command this step asks for because one tool was refused. " + inParallel

// inParallel: a step does at once what does not depend on each other:
// it read one file per turn and waited out each build before reading on.
const inParallel = "Work in parallel where the work does not depend on each other: read or search several files in one turn (several tool calls at once, not one per turn); start a long build or test run in the background (run_command with background true) and read or write what does not depend on it meanwhile, then wait for it with get_command_output. Never run two builds or test runs in the same project at once (they share the build output), and never edit a file a running build or test uses. "

// freshTests: a check must run the tests, not repeat cached results (a
// real run's Verify reported Go's "(cached)").
const freshTests = "Run them afresh, not from a cache (e.g. go test -count=1, or the build tool's no-cache option), and say so. "

// quickRuns: the slice loop's builds kept short. Each slice ran the build
// and the suite with full logs (and often a clean build) in both steps;
// a modernization has many slices.
const quickRuns = "Keep builds short: no clean build unless the slice changed the build files; offline and in parallel where it can (e.g. mvn -B -o -T 1C) unless the slice changed dependencies; keep command output to the summary and the failures (quiet or batch mode, e.g. mvn -B -q), not the whole log. Run the tests in parallel where the project's tests allow it (e.g. Surefire -DforkCount=1C, or JUnit 5's parallel execution when the project turns it on); a test that fails only when run in parallel is rerun alone before it counts as a failure, and you say so. "

// impactMap: the impact.json the app shows (the Change report), written
// by the change plan and the slice plan. A real Modernize run had none.
const impactMap = `plain JSON, nothing around it:
{"requirements": [{"id": "CH-001", "kind": "ADD", "text": "When …, the system shall …", "files": ["src/…"], "tests": ["the test's file::name"]}],
 "files": [{"path": "src/…", "why": "…", "risk": "low"}]}`

// commitCapability: work done in slices is committed by capability, not
// per slice (the person's choice after a real Modernize run left its
// slices uncommitted): the check commits a capability once its last
// slice passes. Locally only; pushing stays the person's.
const commitCapability = "When this slice passed and, with it, every slice of its capability in slices.md (the \"## C<n> …\" heading it is under) is ticked and passed its check (its verify file says VERIFIED or MATCH; a slice set aside to revisit has not), the last of its capability to pass: commit that capability with git: one commit of every file its slices changed (and this work's documents), the message \"<capability>: <what the system does or how it is built now>\" with the slices on the next line (\"Slices S2-S3\"). Never push, never amend or rewrite earlier commits. Then add a line \"Commit: <hash>\" to verify-S<n>.md. When the slice did not pass, or a slice of its capability is not ticked or did not pass, commit nothing: the capability is committed once its last slice passes, revisited ones included. Outside git, say so and commit nothing. "

// baselineAfter: the last check of work done in slices brings the
// baseline up to date (a real Modernize run left conventions.md saying
// money was a bare int64 after the slices made it a Money type).
func baselineAfter(base string) string {
	return "When it is VERIFIED (or MATCH), bring the baseline up to date: " + base + "conventions.md and current-state.md for what the work changed (types, patterns, versions, where things live), code-units/, index.md and glossary.md for the units and terms it added, changed, moved or removed, requirements.md only where behaviour changed on purpose; set commit.txt to the current commit when the work is committed. The next change then starts from the truth."
}

// guides are the track steps' instructions (besides Discover).
func guides(base string) map[string]string {
	return map[string]string{
		workflow.ReproduceCmd: `1. Write report.md there: the bug as reported (keep the reporter's words, the ticket link, logs and stack traces), then the expected behaviour as one EARS requirement ("When <trigger>, the system shall <expected behaviour>.").
2. Find the code involved: read it, and the existing tests around it. Run the existing tests around it once to know which pass before anything changes.
3. Write ONE automated test, in the project's own test framework and next to the related tests, that fails because of this bug and will pass once it is fixed. Name it after the behaviour, e.g. discountOf100PercentGivesAFreeOrder.
4. Run it and show it fails for the reported reason (not a compile error or a missing fixture).
5. Write repro.md: the test's path and name, the command that runs it, its failing output (trimmed), and which existing tests passed or failed before any change.

Change no production code in this step. If you cannot reproduce it, say so plainly in repro.md: what you tried, and what is missing (data, a version, steps); ask the person for it (Questions, below) and try again with the answers; do not guess a fix.`,
		workflow.CauseCmd: `Read report.md and repro.md first. Read-only: change no file except cause.md.
1. Trace from the failing test to the cause: read the code it runs, the data it uses; use git log or blame on the code involved when it helps to know when and why it changed.
2. Write cause.md: the root cause (file and line), the evidence (what in the code, the test's output or the history shows it), why it happens, and other places with the same flaw.
3. End with the smallest fix: which lines change and how, its risks, and what else could be affected. When there are several ways, name them and the one you recommend.`,
		workflow.FixCmd: `Read report.md, repro.md and cause.md first.
1. Make the smallest change that fixes the cause, as cause.md recommends. No unrelated refactoring, renames or formatting.
2. When cause.md names other places with the same flaw, fix them too, each with a test.
3. Run the reproduction test (repro.md says how): it must pass now. Then run the tests around the change.
4. Write fix.md: what changed and why (file by file), and the tests' results.`,
		workflow.BugCheckCmd: `Read report.md, repro.md, cause.md and fix.md first.
1. Run the reproduction test, then the whole test suite (and the build and lint when the project has them). ` + freshTests + `
2. Compare with the tests that passed before the change (repro.md): a test that passed before and fails now is a regression; name it.
3. Write verify.md: each command and its result, any regression, then the verdict on its own line, FIXED or NOT FIXED. FIXED only when the reproduction test and the whole suite pass. End with a one-line release note for users ("Fixed: …").
4. When FIXED and the project has a baseline (` + base + `requirements.md), bring it up to date, briefly: add the bug to ` + base + `current-state.md under "## Known pitfalls" (the symptom, the cause, where the fix is, the reproduction test); in requirements.md add the expected behaviour as a requirement when none said it, with its test; bring code-units/ up to date for the units the fix changed; add a rule to conventions.md only when the fix shows one the code should follow everywhere. Set commit.txt to the current commit when the fix is committed.`,
		workflow.ChangeSpecCmd: `Read the baseline first (` + base + `current-state.md, requirements.md, conventions.md, glossary.md: write the change in its terms). No code in this step.
Write change.md:
1. The change as asked (keep the person's words), and why.
2. The requirements it touches, in EARS, each marked:
   - ADD: new behaviour, with a new id (CH-001, CH-002…);
   - CHANGE: an EX- requirement of the baseline, with its new wording;
   - REMOVE: an EX- requirement that goes, and why;
   - KEEP: the EX- requirements close to the change that must still hold (they protect what works).
3. What is out of scope.
4. Decisions and open questions, as the Questions paragraph below says.`,
		workflow.ChangePlanCmd: `Read the baseline (` + base + `) and the folder's change.md (or characterize.md for a refactoring: then behaviour must stay exactly the same). No code in this step.
The stack is fixed: follow conventions.md, reuse what the project has, and add no framework or dependency unless the change cannot be done without it (say why).
1. plan.md: the files and modules that change, each with why; the impact: the requirements touched and the tests that cover them, and the KEEP requirements with no test (tests to add first); the risks; how to roll it out, and back.
2. tasks.md: the work as a checklist in order, tests first, each task small (under half a day): "- [ ] T1 <what>: <files> (requirement ids)".
3. impact.json, the impact map the app shows: ` + impactMap + `
kind is ADD, CHANGE, REMOVE or KEEP (every requirement of change.md or characterize.md); tests are the existing tests that cover it ([] when none: a KEEP requirement without a test gets one first, in tasks.md); risk is low, medium or high.`,
		workflow.ChangeDoCmd: `Read plan.md and tasks.md first. Work through tasks.md in order (only the scope given, when one is):
for each task, write its test first when it has one, make the change, run the related tests, then tick it ("- [x]"). Stop at the first failure you cannot fix, and say why.
No unrelated changes. Write implement.md: per task, what changed (files) and the tests' results.`,
		workflow.ChangeCheckCmd: `Read change.md (or characterize.md), plan.md and implement.md first.
1. Run the build and the whole test suite (and lint when the project has it). ` + freshTests + `
2. Every ADD and CHANGE requirement has a test that passes; every KEEP requirement's tests still pass; for a refactoring every pinning test passes. A test that passed before (` + base + `current-state.md, characterize.md) and fails now is a regression: name it.
3. Write verify.md: a table requirement | tests | result, the regressions, then the verdict on its own line, VERIFIED or NOT VERIFIED, and a one-line release note.
   Then bring impact.json up to date: each requirement's tests are the tests that cover it now (those you ran for it), so the impact map shows the work as it ended, not as it was planned.
4. When VERIFIED, bring the baseline up to date: in ` + base + `requirements.md add the ADD requirements (as EX- ids), rewrite the CHANGE ones, drop the REMOVE ones, with their code units and tests; bring code-units/ and index.md up to date for the units the change added, changed or removed; set commit.txt to the current commit when it is committed. The next change then starts from the truth.`,
		workflow.CharacterizeCmd: `Read the baseline (` + base + `) first. Change no production code in this step.
1. Write characterize.md: the code in scope (files), and the behaviour that must not change, as EARS requirements marked KEEP (their EX- ids from the baseline, or new ones).
2. For each KEEP requirement without a test, write a characterization test that pins what the code does today, even when it looks wrong (record it in characterize.md as [ODD], do not fix it).
3. Run them all and show they pass on today's code. List them in characterize.md with the command that runs them.`,
		workflow.InventoryCmd: `Read the baseline (` + base + `) first. No code in this step.
Write inventory.md for the target given:
1. Current and target versions: the language, frameworks and libraries (from the build files), each dependency's upgrade path, and what has no upgrade (a replacement).
2. Deprecated or removed APIs the code uses, with the files and how many places.
3. Patterns to replace (configuration, injection, date handling, threading…), with examples.
4. The risky areas: no tests (baseline), complex, many places to change.
5. An estimate per area (S, M or L), and what must happen first.
6. Decisions and open questions (Questions, below): a choice of target or replacement only the person can make.`,
		workflow.MapCmd: `Read the baseline (` + base + `) first. No code in this step.
Write mapping.md for the migration given:
1. What moves, from what to what.
2. The data on both sides (schemas, tables, volumes) and the contracts (APIs, messages, files), with a mapping table old to new for each, and the transformations.
3. What has no equivalent on the new side, and the decision needed for each: ask the person (Questions, below).
4. How old and new will be compared (the inputs, what counts as the same), and how data moves at cutover.`,
		workflow.SlicesCmd: `Read inventory.md or mapping.md, and characterize.md, first. No code in this step.
Cut the work into slices (strangler fig: one module, path or table at a time), each small, shippable on its own, leaving the build and every test green.
The pinning tests are already written and passing (characterize.md): no slice only adds, runs or commits them. Every slice changes code; put a doc or comment update in the slice whose change needs it, so no slice can end up empty.
1. Write slices.md as a checklist in order, grouped by capability: what the system does, or how it is built, once a group's slices are done (e.g. "Money type", "Orders on PostgreSQL"). Each capability is a heading "## C1 <capability>" with its slices under it, "- [ ] S1 <name>: scope, files, done when …"; a capability's slices come one after another, and the slice numbers run on across capabilities. Each capability becomes one commit, so cut them so that each leaves the build and every test green and could ship alone.
2. Write impact.json, the impact map the app shows: ` + impactMap + `
kind is KEEP for each requirement of characterize.md (with its pinning tests), CHANGE only where behaviour changes on purpose; files are every file a slice changes, with the slice in why; risk is low, medium or high.
3. When mapping.md exists, also write cutover.md: the switch-over steps in order, how to roll back at each, the data to move and how to check it, and who confirms.`,
		workflow.SliceCmd: `Read slices.md, then inventory.md or mapping.md. Work on the slice named under "This run" below, and only that one (without it: the first slice not ticked).
` + sliceSelfTested + keepChanges + ` Do not commit: the check commits each capability when its last slice passes. When every slice is ticked already, say so and change nothing.
` + sliceSelfRuns,
		workflow.SliceCheckCmd: `Read slices.md and slices-log.md. Check the slice of the last entry in slices-log.md, ticked or not (one Next slice could not finish is not ticked: it is NOT VERIFIED).
1. Run the build and the whole test suite once; every pinning test (characterize.md) must pass. ` + freshTests + quickRuns + `When something fails, rerun only what failed to confirm it, not the whole suite.
   Check the slice's changes as they are in the working tree; never roll them back, even when they fail.
2. Write verify-S<n>.md for that slice: each command and its result, any regression, the verdict on its own line, VERIFIED or NOT VERIFIED. When NOT VERIFIED, add "## To fix": each failure with the command that shows it, the file and test, and the error in a line, so the next run of Next slice fixes exactly that.
   ` + commitCapability + `
3. Say how many slices are left. When none are, also write verify.md: the whole work's verdict and a one-line release note; bring impact.json's tests up to date with those that cover each requirement now. ` + baselineAfter(base),
		workflow.CompareCmd: `Read mapping.md, slices.md and slices-log.md. Compare for the slice of the last entry in slices-log.md, ticked or not (one Next slice could not finish is not ticked: it is MISMATCH).
1. Run old and new on the same inputs (the inputs given, the pinning tests' inputs, a sample of real cases) and diff the outputs.
2. Run the build and the whole test suite.
3. Write compare-S<n>.md for that slice: the inputs, each difference (explained as intended by mapping.md, or a defect), the suite's result, the verdict on its own line, MATCH or MISMATCH.
   ` + strings.ReplaceAll(commitCapability, "verify-S<n>.md", "compare-S<n>.md") + `
4. Say how many slices are left. When none are, also write verify.md: the whole migration's verdict, and whether cutover.md is ready to run; bring impact.json's tests up to date with those that cover each requirement now. ` + baselineAfter(base),
	}
}

// SwitchTrack opens the current project's workflow of track (Feature: the
// Spec workflow). The one being left keeps its progress.
func (h *Hub) SwitchTrack(track string) (*workflow.Workflow, error) {
	if track != workflow.TrackFeature && workflow.TrackByID(track) == nil {
		return nil, fmt.Errorf("no track %q", track)
	}
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	if a := h.activeRun(); a != nil && a.Session.Step != PlaygroundStep {
		return nil, errors.New("finish or cancel the running step before switching")
	}
	h.mu.Lock()
	if workflow.TrackOf(h.wf.ID) != track {
		h.saveWorkflowNoted(root, h.wf) // the one being left keeps its progress
		w, err := workflow.LoadTrack(root, h.profile.SpecProject, track, h.wf)
		if err != nil {
			h.mu.Unlock()
			return nil, err
		}
		interrupt(w)
		h.wf = w
		h.profile.Track = track
		if err := workflow.SaveProfile(root, h.profile); err != nil {
			h.mu.Unlock()
			return nil, err
		}
		if err := workflow.Save(root, h.wf); err != nil {
			h.mu.Unlock()
			return nil, err
		}
	}
	h.mu.Unlock()
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return h.Workflow()
}

// NextSlice sets a sliced track's loop (the slice and its check) back to
// pending, for the next slice; the work's folder and inputs stay.
func (h *Hub) NextSlice() error {
	root, err := h.need()
	if err != nil {
		return err
	}
	if h.activeRun() != nil {
		return errors.New("a step is still running")
	}
	if p, err := h.SliceProgress(); err == nil && len(p.Slices) > 0 && p.Left == 0 && p.Why != "fix" {
		if len(p.Aside) > 0 {
			return fmt.Errorf("every slice in %s/slices.md is done, but %d failed their check and are set aside: revisit them first", p.Folder, len(p.Aside))
		}
		return fmt.Errorf("all %d slices in %s/slices.md are done: start the next change, or add slices to slices.md first", len(p.Slices), p.Folder)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	t := workflow.TrackByID(workflow.TrackOf(h.wf.ID))
	if t == nil || t.SliceFrom == "" {
		return errors.New("this workflow is not done in slices")
	}
	i := h.wf.Index(t.SliceFrom)
	if i < 0 {
		return errors.New("no slice step")
	}
	for j := 0; j < i; j++ {
		if h.wf.Steps[j].Status != "done" {
			return fmt.Errorf("%s is not approved yet", h.wf.Steps[j].Title)
		}
	}
	for j := i; j < len(h.wf.Steps); j++ {
		h.wf.Steps[j].Status, h.wf.Steps[j].Feedback = "pending", ""
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed"})
	return workflow.Save(root, h.wf)
}

// resetTrack starts a track's next piece of work (ResetWorkflow): its
// folder is closed, the inputs go back to their defaults.
func (h *Hub) resetTrackLocked() {
	t := workflow.TrackByID(workflow.TrackOf(h.wf.ID))
	if t == nil {
		return
	}
	dir := h.root
	if p := h.profile.SpecProject; p != "" {
		dir = filepath.Join(h.root, filepath.FromSlash(p))
	}
	closeWork(dir, t.Folder)
	fresh := workflow.NewTrack(t.ID)
	for i := range h.wf.Steps {
		h.wf.Steps[i].Feedback = ""
		if j := fresh.Index(h.wf.Steps[i].ID); j >= 0 {
			h.wf.Steps[i].Input = fresh.Steps[j].Input
		}
	}
}
