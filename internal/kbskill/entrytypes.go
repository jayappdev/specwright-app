package kbskill

// The knowledge entry templates ("template packs"): every piece of
// knowledge the AI writes from a conversation (Flows › Start › Save as
// knowledge, Ask AI, Chats and flow steps through save_knowledge) is one or
// more entries, each one topic of one type, with a fixed metadata block and
// the type's headings in order. The table below is what the checks read
// and what the templates handed to the AI are made from, so the two never
// drift apart.

import (
	"fmt"
	"slices"
	"strings"
)

// Pack is a group of entry types that share rules and extra fields.
type Pack struct {
	Name  string
	Label string // for people: "Rules and policy"
	// Choose: the question that picks this pack, in the order packs are
	// tried (the first that matches wins)
	Choose string
	// Required and Optional: the pack's own metadata fields, on top of the
	// base ones
	Required []string
	Optional []string
	// Rules: the pack's writing rules, one line each
	Rules []string
}

// Section is one heading of a type's template.
type TemplateSection struct {
	Title    string
	Optional bool
	Help     string // what goes in it, shown in angle brackets
}

// EntryType is one type of entry.
type EntryType struct {
	Name string
	Pack string
	// Pick: the planning line that tells this type apart within its pack
	Pick     string
	Sections []TemplateSection
	// MinWords, MaxWords: the body's size (0: the base rule, at most 600)
	MinWords, MaxWords int
	// ByPerson: only a person writes it (the AI never picks it)
	ByPerson bool
}

// Kind is the kind (business or technical) an entry of this type is filed
// under in the index, search and Confluence pages.
func (t EntryType) Kind() string {
	if t.Pack == "technical" || t.Pack == "connector" || t.Name == "runbook" {
		return Technical
	}
	return Business
}

// Packs, in the order the AI tries them when it picks a type.
var Packs = []Pack{
	{Name: "episodic", Label: "Episodic", Choose: "Does it record a dated event: a decision taken, a meeting, an incident?",
		Required: []string{"event_date"}, Optional: []string{"participants", "decided_by", "severity"},
		Rules: []string{
			"One event and one date per entry; event_date is the day it happened (YYYY-MM-DD).",
			"Past tense. The Summary says who, what and when.",
			"Views are attributed to the role that held them; reasons are recorded.",
			"Every action has an owner and, when stated, a due date.",
			"Append-only: a later correction goes in a Corrections section, or a new entry with supersedes.",
			"Roles over personal names; causes, not blame.",
			"A meeting that took a decision with reasons also gets a separate decision entry, linked in related.",
		}},
	{Name: "rules", Label: "Rules and policy", Choose: "Does it say what must, must not or may be done?",
		Required: []string{"effective", "authority"}, Optional: []string{"expires", "applies_to", "enforcement"},
		Rules: []string{
			"Number the rules R1, R2… and use only the words must, must not, may and should.",
			"Condition first: \"If a refund is over $500, a finance manager must approve it.\"",
			"Exact thresholds, and the source's own strength (do not turn should into must).",
			"Name the approver of each exception. Conflicts between rules stay visible.",
			"effective: the date it applies from; authority: who issued it (unknown when not stated).",
		}},
	{Name: "procedural", Label: "Procedural", Choose: "Does it say how to do something, step by step?",
		Required: []string{"actor"}, Optional: []string{"trigger", "systems", "frequency"},
		Rules: []string{
			"One action per step, starting with a verb; at most 9 steps (split longer tasks).",
			"Name who acts (actor). Branches stay flat: \"If …, go to step N.\"",
			"A warning goes on its own line before the step, starting \"Warning:\".",
			"Say what to do, not why; the ending is something a person can check.",
			"Exact names of screens, buttons, fields and systems.",
		}},
	{Name: "technical", Label: "Technical", Choose: "Does it say how a system is built or connected: components, interfaces, data?",
		Required: []string{"system", "version"}, Optional: []string{"environment", "repo"},
		Rules: []string{
			"Exact identifiers in backticks; nothing invented.",
			"No secrets: write <REDACTED> in place of any password, token or key.",
			"Pin versions; state the environment. Link to code longer than 30 lines instead of copying it.",
			"One system, interface or data set per entry; every field it lists is described.",
		}},
	{Name: "metadata", Label: "Metadata", Choose: "Is it about data itself: who owns it, how sensitive it is, where it comes from and where it goes?",
		Required: []string{"data_set"}, Optional: []string{"system_of_record", "steward", "retention"},
		Rules: []string{
			"One data set per entry (a table, file, report or group of fields); data_set names it as its system does.",
			"Owners and stewards are roles or teams; name the system of record when the source does.",
			"Sensitivity is one of public, internal, confidential or restricted; say how to handle it and how long to keep it.",
			"Lineage in order: where the data comes from, each job or step that changes it, where it goes. Exact job and system names.",
			"Describe the data; never copy its values.",
		}},
	{Name: "factual", Label: "Factual", Choose: "Is it values to look up: lists, rates, limits, contacts, attributes?",
		Required: []string{"as_of"}, Optional: []string{"valid_until", "system_of_record", "refresh"},
		Rules: []string{
			"Units on every number; one fact per table cell; ranges written \"5 to 7\".",
			"as_of: the date the values were true. Name the system of record when known.",
			"Only slow-changing facts (monthly or slower); no arithmetic of your own.",
			"At most 30 rows; the same key column and wording in every row.",
		}},
	{Name: "semantic", Label: "Semantic", Choose: "Does it say what something is or means?",
		Optional: []string{"synonyms", "acronym", "broader", "narrower"},
		Rules: []string{
			"One preferred name; other names go in synonyms, the short form in acronym.",
			"Definition: \"A [name] is a [broader thing] that [what makes it different].\" Never circular.",
			"Draw the boundary with similar terms in Not to be confused with.",
			"Wider and narrower terms go in broader and narrower (ids). A metric carries its formula.",
			"Where sources disagree on a meaning, keep both, each with its source.",
		}},
	{Name: "connector", Label: "Connector", Choose: "Written by a person only: describes a live system the AI asks for fresh data.",
		Required: []string{"system", "access", "freshness"}, Optional: []string{"data_owner"},
		Rules: []string{
			"Describe the system, never copy its data; no credentials.",
			"Say when to use it and when not; define its key fields.",
			"State freshness, permissions, limits and what to do when it is unavailable.",
		}},
}

func sec(title, help string) TemplateSection { return TemplateSection{Title: title, Help: help} }
func opt(title, help string) TemplateSection {
	return TemplateSection{Title: title, Help: help, Optional: true}
}
func summary(help string) TemplateSection {
	return sec("Summary", "1 to 2 sentences, 50 words or fewer: "+help)
}
func sources() TemplateSection { return sec("Sources", "Source name, and section or page if known") }
func corrections() TemplateSection {
	return opt("Corrections", "Later corrections, each dated YYYY-MM-DD")
}

// EntryTypes: every type, by pack.
var EntryTypes = []EntryType{
	// episodic
	{Name: "decision", Pack: "episodic", Pick: "a choice that was made, with its reasons",
		Sections: []TemplateSection{summary("what was decided and when"), sec("Context", "The problem or situation that forced a choice"),
			sec("Decision", "The choice made, stated as a fact"), sec("Reasons", "One reason per line"),
			opt("Alternatives considered", "Each option not chosen and why"), sec("Consequences", "What changes because of the decision"),
			corrections(), sources()}},
	{Name: "meeting-summary", Pack: "episodic", Pick: "what a meeting decided and who does what next",
		Sections: []TemplateSection{summary("which meeting, when, and its outcome"), sec("Decisions", "One decision per line"),
			sec("Action items", "A table: Action | Owner | Due"), opt("Open questions", "One question per line"), corrections(), sources()}},
	{Name: "incident", Pack: "episodic", Pick: "something that went wrong, what it hit and how it was fixed",
		Sections: []TemplateSection{summary("what failed, when, and the impact"), sec("Timeline", "YYYY-MM-DD HH:MM, then what happened, one per line"),
			sec("Impact", "Who and what was affected, with numbers"), sec("Cause", "The cause, not who is to blame"),
			sec("Fix", "What restored service"), sec("Follow-up actions", "A table: Action | Owner | Due"), corrections(), sources()}},
	// rules
	{Name: "policy", Pack: "rules", Pick: "a policy: requirements people must follow",
		Sections: []TemplateSection{summary("the rule and who it covers"), sec("Rule", "R1, R2…: one requirement per line, using must, must not, may or should"),
			sec("Applies to", "Teams, roles, customers, products or regions covered"), opt("Exceptions", "Each exception and who can approve it"),
			sec("Effective date", "YYYY-MM-DD"), sources()}},
	{Name: "business-rule", Pack: "rules", Pick: "conditions and outcomes a system or process applies",
		Sections: []TemplateSection{summary("what the rules decide"), sec("Rules", "A table: Rule | Condition | Outcome | Approver, rules numbered R1, R2…"),
			opt("Definitions", "Terms the rules use and what each means"), sec("Effective date", "YYYY-MM-DD"), sources()}},
	// procedural
	{Name: "how-to", Pack: "procedural", Pick: "one task one person does; the title starts \"How to\"",
		Sections: []TemplateSection{summary("what the task achieves and who does it"), sec("When to use", "The situation that triggers this task"),
			sec("Prerequisites", "Access, approvals, tools or information needed before step 1"), sec("Steps", "1. One action per step, starting with a verb"),
			sec("Expected result", "What is true when the task is done, with timings if stated"),
			opt("If something goes wrong", "Problem, then what to do, one per line"), sources()}},
	{Name: "process", Pack: "procedural", Pick: "work that passes between several roles or stages",
		Sections: []TemplateSection{summary("what the process delivers and who takes part"), sec("Trigger", "What starts the process"),
			sec("Roles", "A table: Role | Responsible for"), sec("Stages", "A table: Stage | Role | Action | Time limit"),
			sec("End state", "What is true when the process is done"), opt("Exceptions", "Each exception and what happens then"), sources()}},
	{Name: "runbook", Pack: "procedural", Pick: "an operational task on a system: checks, actions, verify, escalate",
		Sections: []TemplateSection{summary("what the runbook fixes or does, and on which system"), sec("Trigger", "The alert or situation that calls for it"),
			sec("Checks first", "What to look at before acting"), sec("Actions", "1. One action per step; commands in fenced code blocks"),
			sec("Verify", "How to tell it worked"), sec("Escalate to", "Who to call when it did not, and how"), sources()}},
	// technical
	{Name: "system", Pack: "technical", Pick: "a system or application as a whole",
		Sections: []TemplateSection{summary("what the system does and for whom"), sec("Purpose", "What the system is for, in 2 to 3 sentences"),
			sec("Components", "A table: Component | What it does"), sec("Connects to", "A table: System | Direction | Data"),
			sec("Support", "Owning team and how to reach it"), sources()}},
	{Name: "interface", Pack: "technical", Pick: "an API, event, file or other interface",
		Sections: []TemplateSection{summary("what the interface does"), sec("Address", "Endpoint, topic, queue or path, in backticks"),
			sec("Inputs", "A table: Name | Type | Required | Meaning"), sec("Outputs", "A table: Name | Type | Meaning"),
			sec("Errors", "A table: Code | Meaning | What to do"), opt("Example", "A request and response in fenced code blocks"), sources()}},
	{Name: "data-dictionary", Pack: "technical", Pick: "the fields of a table, file or message",
		Sections: []TemplateSection{summary("what data set this is and where it lives"), sec("Fields", "A table: Field | Type | Required | Meaning"),
			opt("Keys and links", "Primary key, and the fields that link to other data"), opt("Notes", "Limits, caveats or how to read the fields"), sources()}},
	// metadata
	{Name: "data-ownership", Pack: "metadata", Pick: "who owns a data set, who looks after it, and its system of record",
		Sections: []TemplateSection{summary("what data this is and who owns it"), sec("Data", "The data set, and the fields or reports it covers"),
			sec("Ownership", "A table: Data | Owner | Steward | System of record"), opt("Decisions", "What the owner decides: access, changes, quality"), sources()}},
	{Name: "data-classification", Pack: "metadata", Pick: "how sensitive data is, how to handle it and how long to keep it",
		Sections: []TemplateSection{summary("what data this is and how sensitive"), sec("Data", "The data set, and the fields or reports it covers"),
			sec("Classification", "A table: Data | Sensitivity | Handling, sensitivity public, internal, confidential or restricted"),
			sec("Retention", "How long it is kept, and what happens then"), opt("Exceptions", "Each exception and who approved it"), sources()}},
	{Name: "data-lineage", Pack: "metadata", Pick: "where data comes from, what changes it, and where it goes",
		Sections: []TemplateSection{summary("what data this is and how it flows"), sec("Comes from", "A table: Source | What it gives"),
			sec("Changes", "1. Each job or step that changes it, in order, with its system"), sec("Goes to", "A table: Target | What it receives"),
			opt("Timing", "When it runs and how fresh the data is"), sources()}},
	// factual
	{Name: "reference", Pack: "factual", Pick: "a list or table of values: rates, limits, codes, contacts",
		Sections: []TemplateSection{summary("what facts this entry lists and what they are for"), sec("Data", "A table: Item | Attribute | Attribute, one row per item, values with units"),
			opt("Notes", "Limits, caveats or how to read the table"), sources()}},
	{Name: "profile", Pack: "factual", Pick: "the attributes of one thing: a product, supplier, team or site",
		Sections: []TemplateSection{summary("what the profile describes"), sec("Attributes", "A table: Attribute | Value"),
			opt("Notes", "Limits, caveats or context"), sources()}},
	// semantic
	{Name: "concept", Pack: "semantic", Pick: "an idea, business object or metric that needs explaining", MinWords: 100, MaxWords: 400,
		Sections: []TemplateSection{summary("what the concept is, using its full name"), sec("Definition", "A [name] is a [broader thing] that [what makes it different]; 2 to 4 sentences"),
			sec("Why it matters", "What the concept affects: money, customers, risk, work"), opt("Formula", "For a metric: the formula, its unit and its inputs"),
			sec("Example", "One concrete case from the source"), opt("Not to be confused with", "Similar terms and how each differs"), sources()}},
	{Name: "term", Pack: "semantic", Pick: "a word or acronym that needs only a short definition", MaxWords: 80,
		Sections: []TemplateSection{summary("A [term] is a [broader thing] that [what makes it different]"), opt("Usage", "How and where the term is used"), sources()}},
	// connector
	{Name: "connector", Pack: "connector", Pick: "a live system to ask for fresh data", ByPerson: true,
		Sections: []TemplateSection{summary("what the system holds and when to ask it"), sec("Holds", "The data it holds"), sec("Use it when", "Questions it answers"),
			sec("Do not use it for", "Questions it must not be asked"), sec("Key fields", "A table: Field | Meaning"), sec("How to ask", "The tool or query to use"),
			opt("Write actions", "Changes it can make, and who must approve"), sec("Limits", "Rate limits, size limits, permissions"),
			sec("If unavailable", "What to do instead"), sources()}},
}

// BaseRequired: the metadata fields every entry has, in order.
var BaseRequired = []string{"id", "title", "type", "status", "owner", "tags", "updated", "source"}

// BaseOptional: the optional fields every entry may have.
var BaseOptional = []string{"related", "depends_on", "supersedes", "review_by", "proposed_tags", "sensitivity", "schema"}

// Statuses and sensitivities: their closed values.
var (
	Statuses      = []string{"draft", "active", "deprecated"}
	Sensitivities = []string{"public", "internal", "confidential", "restricted"}
)

// LookupType finds an entry type by name.
func LookupType(name string) (EntryType, bool) {
	for _, t := range EntryTypes {
		if t.Name == name {
			return t, true
		}
	}
	return EntryType{}, false
}

// PackOf finds a pack by name.
func PackOf(name string) Pack {
	for _, p := range Packs {
		if p.Name == name {
			return p
		}
	}
	return Pack{}
}

// TypeNames lists the types the AI may choose (the person-only ones left
// out unless all).
func TypeNames(all bool) []string {
	var out []string
	for _, t := range EntryTypes {
		if all || !t.ByPerson {
			out = append(out, t.Name)
		}
	}
	return out
}

// fieldOrder: the order fields are written in, base fields first.
func fieldOrder(t EntryType) []string {
	out := slices.Clone(BaseRequired)
	p := PackOf(t.Pack)
	out = append(out, p.Required...)
	out = append(out, p.Optional...)
	for _, f := range BaseOptional {
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// Template is one type's whole template: its metadata block and its
// headings, ready to fill in.
func Template(name string) string {
	t, ok := LookupType(name)
	if !ok {
		return ""
	}
	p := PackOf(t.Pack)
	var b strings.Builder
	fmt.Fprintf(&b, "### %s (%s)\n\n", t.Name, strings.ToLower(p.Label))
	b.WriteString("```markdown\n---\nid: new-1\ntitle: <70 characters or fewer, one topic>\ntype: " + t.Name + "\nstatus: draft\nowner: <team or role from the source, or unassigned>\ntags: [<1 to 5 lowercase tags>]\nupdated: <today, YYYY-MM-DD>\nsource: <name of the source>\n")
	for _, f := range p.Required {
		fmt.Fprintf(&b, "%s: %s\n", f, fieldHelp(f))
	}
	b.WriteString("related: []\ndepends_on: []\n---\n")
	for _, s := range t.Sections {
		h := s.Title
		if s.Optional {
			h += " (optional)"
		}
		fmt.Fprintf(&b, "\n## %s\n<%s>\n", h, s.Help)
	}
	b.WriteString("```")
	if len(p.Optional) > 0 {
		fmt.Fprintf(&b, "\n\nOptional %s fields: %s.", strings.ToLower(p.Label), strings.Join(p.Optional, ", "))
	}
	if t.MaxWords > 0 || t.MinWords > 0 {
		switch {
		case t.MinWords > 0:
			fmt.Fprintf(&b, " Body: %d to %d words.", t.MinWords, t.MaxWords)
		default:
			fmt.Fprintf(&b, " Body: %d words or fewer.", t.MaxWords)
		}
	}
	return b.String()
}

func fieldHelp(f string) string {
	switch f {
	case "event_date", "effective", "as_of":
		return "<YYYY-MM-DD, or unknown>"
	case "authority":
		return "<who issued it, or unknown>"
	case "actor":
		return "<the role that does it, or unassigned>"
	case "system":
		return "<the system's name as the source writes it, or unknown>"
	case "version":
		return "<the version, or unknown>"
	case "data_set":
		return "<the data set, table or report, as its system names it>"
	case "access":
		return "<read | read-write>"
	case "freshness":
		return "<live | hourly | daily>"
	}
	return "<value, or unknown>"
}
