package speckit

// The EARS spec template (docs/design/2026-12-03-spec-traceability.md
// §3.2): Spec Kit's own spec-template.md with its Functional Requirements
// written in EARS, keywords in capitals. It is a project override
// (.specify/templates/overrides/spec-template.md), which Spec Kit's
// resolve-template.sh puts above presets and the core template, so
// /speckit-specify uses it without any change to Spec Kit. It is built
// from the installed core template, so it follows Spec Kit's version.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// EARSOverride is the override's path in a project.
const EARSOverride = ".specify/templates/overrides/spec-template.md"

const earsMarker = "<!-- flowwright:ears v1 -->"

const earsBlock = `### Functional Requirements

Write every functional requirement in EARS form: precondition → trigger → system response, the keywords in CAPITALS, one SHALL per requirement, keeping the FR-### ids.

- Ubiquitous: THE SYSTEM SHALL <response>
- Event-driven: WHEN <trigger>, THE SYSTEM SHALL <response>
- State-driven: WHILE <state>, THE SYSTEM SHALL <response>
- Optional feature: WHERE <feature is included>, THE SYSTEM SHALL <response>
- Unwanted behaviour: IF <condition>, THEN THE SYSTEM SHALL <response>
- Complex: clauses in this order (WHERE, WHILE, then WHEN or IF … THEN), or a timing clause (WITHIN <number> <unit> of <event>), then THE SYSTEM SHALL <response>

Use THE SYSTEM, or the system name below, in every requirement. Say how much, how fast and which: no "fast", "appropriate", "user-friendly", "etc." or "and/or". Write errors and edge cases as IF … THEN requirements rather than SHALL NOT. Mark anything unknown as [NEEDS CLARIFICATION: question].

- **System name**: [THE SYSTEM, or the system's name in capitals, e.g. VALUATION SERVICE]

- **FR-001**: WHEN [trigger, e.g. "a visitor submits the sign-up form"], THE SYSTEM SHALL [response, e.g. "create the account and send a confirmation email"]
- **FR-002**: IF [unwanted condition, e.g. "the email address is already registered"], THEN THE SYSTEM SHALL [response, e.g. "reject the sign-up with error EMAIL_TAKEN"]
- **FR-003**: WHILE [state, e.g. "the account is locked"], THE SYSTEM SHALL [response, e.g. "refuse sign-in and show when it unlocks"]
- **FR-004**: THE SYSTEM SHALL [always-on behaviour, e.g. "store passwords hashed with bcrypt, cost factor 12"]
- **FR-005**: WHERE [optional feature, e.g. "single sign-on is enabled"], THE SYSTEM SHALL [response, e.g. "accept tokens from the configured identity provider"]
- **FR-006**: WITHIN [time, e.g. "2 seconds"] of [event, e.g. "a password reset request"], THE SYSTEM SHALL [response, e.g. "send the reset email"]

*Example of marking unclear requirements:*

- **FR-007**: THE SYSTEM SHALL authenticate users via [NEEDS CLARIFICATION: auth method not specified - email/password, SSO, OAuth?]
- **FR-008**: THE SYSTEM SHALL retain user data for [NEEDS CLARIFICATION: retention period not specified]

`

// EARSTemplate builds the EARS spec template from Spec Kit's core one: its
// Functional Requirements block replaced, everything else kept.
func EARSTemplate(core string) (string, error) {
	start := strings.Index(core, "### Functional Requirements")
	if start < 0 {
		return "", errors.New("Spec Kit's spec template has no Functional Requirements section")
	}
	end := strings.Index(core[start+4:], "\n### ")
	if end < 0 {
		return "", errors.New("Spec Kit's spec template ends after Functional Requirements")
	}
	end += start + 5
	return strings.TrimRight(core[:start]+earsBlock+core[end:], "\n") + "\n\n" + earsMarker + "\n", nil
}

// EARSInstalled reports whether a project's spec template is Workflow Studio's
// EARS one.
func EARSInstalled(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(EARSOverride)))
	return err == nil && strings.Contains(string(b), earsMarker)
}

// EnsureEARS installs (or refreshes) the EARS spec template alone. It
// reports whether it wrote the file.
func EnsureEARS(root string) (bool, error) {
	return ensureOverride(root, "spec-template.md", EARSOverride, earsMarker, EARSTemplate)
}

// ---- the plan and tasks templates (M2: traceability) ----

// PlanOverride and TasksOverride are the other two templates' paths.
const (
	PlanOverride  = ".specify/templates/overrides/plan-template.md"
	TasksOverride = ".specify/templates/overrides/tasks-template.md"
)

const traceMarker = "<!-- flowwright:trace v1 -->"

const designBlock = `## Design Elements

Number every design element that satisfies a requirement: a component, a
contract, a data entity or a decision. One heading each, so a requirement
can be traced to its design and on to its tasks:

### DES-001: [Name, e.g. "PriceSource port"]

- **Kind**: [component | contract | entity | decision]
- **Satisfies**: [the requirements it serves, e.g. FR-001, FR-004]
- **Where**: [the module, file or contract, e.g. src/valuation/PriceSource.java, contracts/api.yaml]
- **Rationale**: [why this design, and what was rejected]

### DES-002: [Name]

- **Kind**: [component | contract | entity | decision]
- **Satisfies**: [FR-002]
- **Where**: [path]
- **Rationale**: [why]

Every functional requirement is satisfied by at least one design element.
Keep the ids stable when the plan changes; add new ones at the end.

`

const tasksFormat = `## Format: ` + "`[ID] [P?] [Story] [FR-###…] [DES-###…] Description`" + `

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- **[FR-###]**: The requirements this task builds or tests (one tag each, e.g. [FR-001] [FR-004]). Every task in a user story names at least one; shared setup, foundational and polish tasks may name none.
- **[DES-###]**: The design elements from plan.md it builds, where there are any
- Include exact file paths in descriptions
- **Tests**: every functional requirement has at least one test task, tagged with its [FR-###]

`

// planTemplate adds the Design Elements section to Spec Kit's plan
// template, before Complexity Tracking (or at the end).
func planTemplate(core string) (string, error) {
	if !strings.Contains(core, "## Technical Context") {
		return "", errors.New("Spec Kit's plan template has no Technical Context section")
	}
	at := strings.Index(core, "## Complexity Tracking")
	if at < 0 {
		at = len(core)
	}
	return strings.TrimRight(core[:at]+designBlock+core[at:], "\n") + "\n\n" + traceMarker + "\n", nil
}

var storyTagRE = regexp.MustCompile(`\[US(\d+)\]`)

// tasksTemplate rewrites the Format section of Spec Kit's tasks template
// and tags its example tasks with requirements.
func tasksTemplate(core string) (string, error) {
	start := strings.Index(core, "## Format:")
	if start < 0 {
		return "", errors.New("Spec Kit's tasks template has no Format section")
	}
	end := strings.Index(core[start+4:], "\n## ")
	if end < 0 {
		return "", errors.New("Spec Kit's tasks template ends after Format")
	}
	end += start + 5
	t := core[:start] + tasksFormat + core[end:]
	t = strings.ReplaceAll(t, "Tests are OPTIONAL - only include them if explicitly requested in the feature specification.", "Every functional requirement has at least one test task, tagged with its [FR-###].")
	t = storyTagRE.ReplaceAllString(t, "[US$1] [FR-00$1]")
	return strings.TrimRight(t, "\n") + "\n\n" + traceMarker + "\n", nil
}

// EnsureTemplates installs (or refreshes) Workflow Studio's three templates in a
// Spec Kit project: the EARS spec, the plan with design elements, the
// tasks tagged with requirements. A template the project overrode itself
// is left alone. It gives the paths it wrote.
func EnsureTemplates(root string) ([]string, error) {
	var wrote []string
	for _, t := range []struct {
		core, override, marker string
		build                  func(string) (string, error)
	}{
		{"spec-template.md", EARSOverride, earsMarker, EARSTemplate},
		{"plan-template.md", PlanOverride, traceMarker, planTemplate},
		{"tasks-template.md", TasksOverride, traceMarker, tasksTemplate},
	} {
		ok, err := ensureOverride(root, t.core, t.override, t.marker, t.build)
		if err != nil {
			return wrote, err
		}
		if ok {
			wrote = append(wrote, t.override)
		}
	}
	return wrote, nil
}

func ensureOverride(root, coreName, override, marker string, build func(string) (string, error)) (bool, error) {
	core, err := os.ReadFile(filepath.Join(root, ".specify", "templates", coreName))
	if err != nil {
		return false, nil // not a Spec Kit project (yet)
	}
	want, err := build(string(core))
	if err != nil {
		return false, err
	}
	p := filepath.Join(root, filepath.FromSlash(override))
	if have, err := os.ReadFile(p); err == nil {
		if !strings.Contains(string(have), marker) || string(have) == want {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(p, []byte(want), 0o644)
}

// ---- compatibility (design §8: Spec Kit upgrades) ----

// TestedMajor is the Spec Kit major version Workflow Studio's templates are
// tested with.
const TestedMajor = "1"

// Compat says what, if anything, keeps Workflow Studio's templates from working
// in a project's Spec Kit: its override stack (resolve-template, which
// reads .specify/templates/overrides/) missing, or a major version the
// templates were not tested with. "" when all is well (or no Spec Kit).
func Compat(root string) string {
	if _, err := os.Stat(filepath.Join(root, ".specify")); err != nil {
		return ""
	}
	var problems []string
	found := false
	for _, dir := range []string{"bash", "powershell"} {
		ents, _ := os.ReadDir(filepath.Join(root, ".specify", "scripts", dir))
		for _, e := range ents {
			b, err := os.ReadFile(filepath.Join(root, ".specify", "scripts", dir, e.Name()))
			if err == nil && strings.Contains(string(b), "templates/overrides") {
				found = true
			}
		}
	}
	if !found {
		problems = append(problems, "this Spec Kit has no template override stack (.specify/templates/overrides), so the EARS, design-element and tagged-task templates are not used: Specify, Plan and Tasks write Spec Kit's own formats")
	}
	if b, err := os.ReadFile(filepath.Join(root, ".specify", "init-options.json")); err == nil {
		var o struct {
			Version string `json:"speckit_version"`
		}
		if json.Unmarshal(b, &o) == nil && o.Version != "" && !strings.HasPrefix(strings.TrimPrefix(o.Version, "v"), TestedMajor+".") {
			problems = append(problems, "Spec Kit "+o.Version+" is newer than the "+TestedMajor+".x Workflow Studio's templates were tested with: check that Specify, Plan and Tasks still follow them")
		}
	}
	return strings.Join(problems, "; ")
}

// ---- the templates as a Spec Kit preset ----

// PresetID is the preset's id in .specify/presets/.
const PresetID = "flowwright-trace"

// presetReadme explains the preset to a team using Spec Kit without
// Workflow Studio.
const presetReadme = `# flowwright-trace: a Spec Kit preset

Spec Kit templates for requirements you can trace, made by Workflow Studio from Spec Kit %s's own templates:

- **spec-template.md**: functional requirements in EARS form, with the keywords in capitals (WHEN … THE SYSTEM SHALL …, IF …, THEN …, WHILE …, WHERE …, WITHIN … of …), keeping the FR-### ids.
- **plan-template.md**: a Design Elements section, one ` + "`### DES-001: Name`" + ` per component, contract, data entity or decision, each saying which requirements it satisfies.
- **tasks-template.md**: every task tagged with the requirements it builds or tests and the design elements it builds (` + "`[FR-001] [DES-002]`" + `), and a test task for every requirement.

## Install

1. Copy this folder into your project as ` + "`.specify/presets/flowwright-trace/`" + `.
2. Add it to ` + "`.specify/presets/.registry`" + ` (create the file if there is none):

` + "```json" + `
{"presets": {"flowwright-trace": {"priority": 5, "enabled": true}}}
` + "```" + `

Spec Kit's ` + "`/speckit-specify`" + `, ` + "`/speckit-plan`" + ` and ` + "`/speckit-tasks`" + ` then use these templates (a project's own ` + "`.specify/templates/overrides/`" + ` still win). Remove the folder, or set ` + "`\"enabled\": false`" + `, to go back to Spec Kit's.

## What needs Workflow Studio

The templates work in any agent that runs Spec Kit. Workflow Studio adds what templates cannot do on their own: the EARS check (no AI), the index of a feature's documents, the traceability matrix and its gaps, tracking each requirement and task through the phases, and the Verify step.
`

// WritePreset writes Workflow Studio's three templates as a Spec Kit preset in
// folder out (out/flowwright-trace/), built from a project's installed
// core templates, and gives the preset's folder.
func WritePreset(root, out string) (string, error) {
	dir := filepath.Join(out, PresetID)
	if err := os.MkdirAll(filepath.Join(dir, "templates"), 0o755); err != nil {
		return "", err
	}
	for _, t := range []struct {
		name  string
		build func(string) (string, error)
	}{
		{"spec-template.md", EARSTemplate},
		{"plan-template.md", planTemplate},
		{"tasks-template.md", tasksTemplate},
	} {
		core, err := os.ReadFile(filepath.Join(root, ".specify", "templates", t.name))
		if err != nil {
			return "", fmt.Errorf("this project has no Spec Kit %s to build the preset from: set up Spec Kit first", t.name)
		}
		text, err := t.build(string(core))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, "templates", t.name), []byte(text), 0o644); err != nil {
			return "", err
		}
	}
	version := "1.x"
	if b, err := os.ReadFile(filepath.Join(root, ".specify", "init-options.json")); err == nil {
		var o struct {
			Version string `json:"speckit_version"`
		}
		if json.Unmarshal(b, &o) == nil && o.Version != "" {
			version = o.Version
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(fmt.Sprintf(presetReadme, version)), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}
