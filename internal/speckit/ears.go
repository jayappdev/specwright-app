package speckit

// The EARS spec template (docs/design/2026-12-03-spec-traceability.md
// §3.2): Spec Kit's own spec-template.md with its Functional Requirements
// written in EARS, keywords in capitals. It is a project override
// (.specify/templates/overrides/spec-template.md), which Spec Kit's
// resolve-template.sh puts above presets and the core template, so
// /speckit-specify uses it without any change to Spec Kit. It is built
// from the installed core template, so it follows Spec Kit's version.

import (
	"errors"
	"os"
	"path/filepath"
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

// EARSInstalled reports whether a project's spec template is FlowWright's
// EARS one.
func EARSInstalled(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(EARSOverride)))
	return err == nil && strings.Contains(string(b), earsMarker)
}

// EnsureEARS installs (or refreshes) the EARS spec template in a Spec Kit
// project. An override the project wrote itself is left alone. It reports
// whether it wrote the file.
func EnsureEARS(root string) (bool, error) {
	core, err := os.ReadFile(filepath.Join(root, ".specify", "templates", "spec-template.md"))
	if err != nil {
		return false, nil // not a Spec Kit project (yet)
	}
	want, err := EARSTemplate(string(core))
	if err != nil {
		return false, err
	}
	p := filepath.Join(root, filepath.FromSlash(EARSOverride))
	if have, err := os.ReadFile(p); err == nil {
		if !strings.Contains(string(have), earsMarker) || string(have) == want {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(p, []byte(want), 0o644)
}
