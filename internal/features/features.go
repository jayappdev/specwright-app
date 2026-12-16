// Package features says which of the app's optional features this build
// has. The list is fixed when the app is built (build scripts pass it with
// -ldflags), so a person with only the app cannot turn a feature on: there
// is no setting, file or environment variable for it.
//
// A build for release (the production build tag, which `wails build` sets)
// that names no features has none of them: the core app only. A build
// with every feature (the Product Owner's) is accepted only with a
// signature from the owner's key (owner.go); without one it falls back to
// the core app. Development builds, `go run` and tests have every feature.
package features

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
)

// The optional features. Flows (designing by hand, running), Tools, the
// Spec workflow and the rest of the app are in every build.
const (
	Dashboards = "dashboards" // the Dashboards screen and everything that makes or shows one
	Knowledge  = "knowledge"  // making and changing knowledge bases (the Knowledge screen)
	Chats      = "chats"      // Chatflows: the Chats screen
	AskAI      = "askai"      // the Ask AI screen
	Automate   = "automate"   // "Automate this as a flow": the wizard on Flows › Start
	Designer   = "aidesigner" // the AI Flow Designer
)

// Info describes one feature for the UI and the build scripts.
type Info struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// All lists every optional feature, in the order they are shown.
var All = []Info{
	{Dashboards, "Dashboards"},
	{Knowledge, "Knowledge base creation"},
	{Chats, "Chats"},
	{AskAI, "Ask AI"},
	{Automate, "Automate this as a flow"},
	{Designer, "AI Flow Designer"},
}

// Set at build time with -ldflags "-X workflowstudio/internal/features.list=…"
// (scripts/edition prints the flags). list: feature ids separated by
// commas, or "all". sig: the owner's signature of an all-features build.
// commit: the source the build was made from, which the signature covers.
var (
	list   string
	sig    string
	commit string
)

// Edition is what this build has, for the UI (Settings) and the logs.
type Edition struct {
	Name    string   `json:"name"`    // "Owner edition", "Core", or "Custom"
	On      []string `json:"on"`      // the features this build has
	All     []Info   `json:"all"`     // every optional feature, to show what is left out
	Signed  bool     `json:"signed"`  // an owner build whose signature checked out
	Problem string   `json:"problem"` // why the build has fewer features than it names
	Commit  string   `json:"commit"`  // the source it was built from, when the build said
}

var (
	once sync.Once
	cur  Edition
	// testOn, when set by tests (SetForTest), replaces the build's list.
	testMu sync.RWMutex
	testOn *[]string
)

// Current is this build's edition, worked out once.
func Current() Edition {
	testMu.RLock()
	t := testOn
	testMu.RUnlock()
	if t != nil {
		return editionOf(*t, false, "")
	}
	once.Do(func() { cur = resolve(list, sig, commit, production, ownerKeys) })
	return cur
}

// On reports whether this build has feature id.
func On(id string) bool { return slices.Contains(Current().On, id) }

// ErrOff is the error every feature that is not in this build returns.
type ErrOff struct{ ID string }

func (e ErrOff) Error() string {
	return LabelOf(e.ID) + " is not part of this edition of Flow Studio."
}

// Need returns ErrOff when this build does not have feature id.
func Need(id string) error {
	if On(id) {
		return nil
	}
	return ErrOff{id}
}

// IsOff reports whether err says a feature is not in this build.
func IsOff(err error) bool {
	var e ErrOff
	return errors.As(err, &e)
}

// LabelOf is a feature's name, as the UI shows it.
func LabelOf(id string) string {
	for _, f := range All {
		if f.ID == id {
			return f.Label
		}
	}
	return id
}

// Parse reads a list as the build scripts take it: ids separated by
// commas or spaces, "all", or "" (none). Unknown ids are an error, so a
// typo in a build option does not quietly leave a feature out.
func Parse(s string) ([]string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "all" {
		return ids(), nil
	}
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if !slices.Contains(ids(), p) {
			return nil, errors.New("no feature " + p + " (the features: " + strings.Join(ids(), ", ") + ")")
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

func ids() []string {
	out := make([]string, len(All))
	for i, f := range All {
		out[i] = f.ID
	}
	sort.Strings(out)
	return out
}

// IsAll reports whether on has every feature (an owner build).
func IsAll(on []string) bool { return len(on) == len(All) }

// Canonical is the list as signed and as passed to the build: sorted,
// comma-separated, "all" for every feature.
func Canonical(on []string) string {
	if IsAll(on) {
		return "all"
	}
	return strings.Join(on, ",")
}

// resolve works out the edition from what the build was given. Outside a
// production build, an empty list means every feature (development); in
// one, it means none. An all-features production build needs the owner's
// signature over the list and the commit.
func resolve(list, sig, commit string, production bool, keys [][]byte) Edition {
	if !production && strings.TrimSpace(list) == "" {
		e := editionOf(ids(), false, commit)
		e.Name = "Development"
		return e
	}
	on, err := Parse(list)
	if err != nil {
		e := editionOf(nil, false, commit)
		e.Problem = "This build was given a feature list it cannot read (" + err.Error() + "), so it has the core app only."
		return e
	}
	if production && IsAll(on) {
		if err := Verify(keys, Canonical(on), commit, sig); err != nil {
			e := editionOf(nil, false, commit)
			e.Problem = "This build names every feature but is not signed with the owner's key (" + err.Error() + "), so it has the core app only."
			return e
		}
		return editionOf(on, true, commit)
	}
	return editionOf(on, false, commit)
}

func editionOf(on []string, signed bool, commit string) Edition {
	if on == nil {
		on = []string{}
	}
	name := "Custom"
	switch {
	case IsAll(on):
		name = "Owner edition"
	case len(on) == 0:
		name = "Core"
	}
	return Edition{Name: name, On: on, All: All, Signed: signed, Commit: commit}
}

// SetForTest gives a test a build with only the features on (nil: back to
// the build's own list). It returns a function that undoes it.
func SetForTest(on []string) func() {
	testMu.Lock()
	prev := testOn
	if on == nil {
		testOn = nil
	} else {
		c := slices.Clone(on)
		testOn = &c
	}
	testMu.Unlock()
	return func() {
		testMu.Lock()
		testOn = prev
		testMu.Unlock()
	}
}
