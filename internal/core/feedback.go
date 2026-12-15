package core

// Feedback on an answer (Ask AI, Flows › Start): a thumbs up or down and a
// comment. One AI call turns it into proposals the person reviews:
//
//   - for a knowledge base (what to do): a fact, a correction or a
//     decision, added to its "Corrections and decisions" notes file and
//     indexed, so the next search finds it;
//   - for a skill (how to do): a rule or a step, added to a project skill
//     as a new version (Library › Skills keeps the one before). An
//     organisation's skill is read-only: its proposals go to a project
//     skill of its own.
//
// Every feedback is kept in .codegen/feedback/feedback.jsonl.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

const (
	feedbackLog       = apphome.ProjectDirName + "/feedback/feedback.jsonl"
	feedbackAnswerMax = 8000 // characters of the answer the AI reads
	feedbackSkillMax  = 4000 // characters of each connected skill
	feedbackMax       = 4    // proposals
	correctionsTitle  = "Corrections and decisions"
	learnedHeading    = "## Learned from feedback"
)

// FeedbackRequest is a person's feedback on one answer.
type FeedbackRequest struct {
	Rating   string   `json:"rating"` // "up" | "down" | ""
	Comment  string   `json:"comment"`
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	KBs      []string `json:"kbs,omitempty"`    // the knowledge bases the conversation had
	Skills   []string `json:"skills,omitempty"` // the skills it had (their paths)
	From     string   `json:"from,omitempty"`   // "Ask AI", "Flows › Start"
	Run      string   `json:"run,omitempty"`
}

// FeedbackProposal is one change the AI proposes; the person may edit it.
type FeedbackProposal struct {
	Kind       string `json:"kind"`       // "knowledge" | "skill"
	Target     string `json:"target"`     // the knowledge base's id, or the project skill's name
	TargetName string `json:"targetName"` // to show
	New        bool   `json:"new,omitempty"`
	Title      string `json:"title"`
	Text       string `json:"text"` // Markdown to add
	Why        string `json:"why,omitempty"`
	Question   string `json:"question,omitempty"` // what it came from (for the notes)
}

// FeedbackProposals is what the AI proposed.
type FeedbackProposals struct {
	Proposals []FeedbackProposal `json:"proposals"`
	Note      string             `json:"note,omitempty"` // when it proposes nothing: why
	Usage     store.Usage        `json:"usage"`
}

// FeedbackApplied says where a proposal went.
type FeedbackApplied struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Name    string `json:"name"`
	File    string `json:"file"`              // the notes file or the SKILL.md
	Version string `json:"version,omitempty"` // the skill's new version
}

// feedbackCall is the AI call (tests replace it).
var feedbackCall = func(h *Hub, root, prompt string) (string, store.Usage, error) {
	return h.designAgent(root, prompt, "")
}

const feedbackPrompt = `A person gave feedback on an AI answer. Turn it into proposals that make the next answers better. Reply with JSON only:
{"proposals":[{"kind":"knowledge"|"skill","target":"<id or name>","title":"<short>","text":"<Markdown>","why":"<one line>"}],"note":"<when none: why>"}

Kinds:
- "knowledge": WHAT is true: a fact, a correction, a definition, a limit, a decision. target: one of the knowledge bases below by its id, or "new:<a name>" for a new one.
- "skill": HOW to do it: a rule to follow, a step, a check, an order of steps, a command. target: a skill below by its name, or "new:<a-name>" (lowercase, dashes) for a new one.

Rules:
- Use only what the feedback and the answer say; invent nothing. Keep numbers, names, IDs and code exactly.
- text is what to add, short and precise, as bullet points or numbered steps; say what was wrong when correcting.
- At most %d proposals; none when the feedback gives nothing to learn (then say why in note). Praise with nothing new: none.

FEEDBACK: %s
COMMENT: %s
FROM: %s

QUESTION:
<<<
%s
>>>

ANSWER:
<<<
%s
>>>

KNOWLEDGE BASES (id: name: what it holds):
%s
SKILLS (name, scope: what it is for):
%s`

// ProposeFeedback asks the AI for proposals from one feedback, and keeps
// the feedback.
func (h *Hub) ProposeFeedback(r FeedbackRequest) (FeedbackProposals, error) {
	root, err := h.need()
	if err != nil {
		return FeedbackProposals{}, err
	}
	r.Comment = strings.TrimSpace(r.Comment)
	if r.Comment == "" && r.Rating != "down" {
		return FeedbackProposals{}, errors.New("say what was right or wrong, so the AI knows what to propose")
	}
	logFeedback(root, map[string]any{"at": time.Now(), "rating": r.Rating, "comment": r.Comment, "from": r.From, "run": r.Run, "question": fbClip(r.Question, 500)})
	kbs := h.loadKBs(root)
	libs, _ := h.Libraries()
	var kbList strings.Builder
	connected := map[string]bool{}
	for _, id := range r.KBs {
		connected[id] = true
	}
	for _, k := range kbs { // the connected ones first
		if connected[k.ID] {
			fmt.Fprintf(&kbList, "- %s: %s: %s (connected)\n", k.ID, k.Name, k.Desc)
		}
	}
	for _, k := range kbs {
		if !connected[k.ID] {
			fmt.Fprintf(&kbList, "- %s: %s: %s\n", k.ID, k.Name, k.Desc)
		}
	}
	if kbList.Len() == 0 {
		kbList.WriteString("(none yet)\n")
	}
	var skList strings.Builder
	used := map[string]bool{}
	for _, p := range r.Skills {
		used[p] = true
	}
	for _, l := range libs {
		if l.Kind != "skill" {
			continue
		}
		scope := "project"
		if l.Scope != "project" {
			scope = "organisation, read-only"
		}
		fmt.Fprintf(&skList, "- %s (%s): %s\n", l.Name, scope, l.Note)
		if used[l.Path] {
			if b, err := os.ReadFile(skillAbs(root, l.Path)); err == nil {
				fmt.Fprintf(&skList, "  It was used; its content:\n  <<<\n%s\n  >>>\n", fbClip(string(b), feedbackSkillMax))
			}
		}
	}
	if skList.Len() == 0 {
		skList.WriteString("(none yet)\n")
	}
	rating := map[string]string{"up": "thumbs up (good)", "down": "thumbs down (wrong or not good enough)"}[r.Rating]
	if rating == "" {
		rating = "a comment"
	}
	from := textutil.FirstNonEmpty(r.From, "Ask AI")
	prompt := fmt.Sprintf(feedbackPrompt, feedbackMax, rating, textutil.FirstNonEmpty(r.Comment, "(none)"), from,
		fbClip(r.Question, 3000), fbClip(r.Answer, feedbackAnswerMax), kbList.String(), skList.String())
	out, u, err := feedbackCall(h, root, prompt)
	h.ledgerAI(root, ledgerFeedback, "propose", "", err != nil, u)
	if err != nil {
		return FeedbackProposals{Usage: u}, err
	}
	res, err := parseProposals(out)
	if err != nil {
		return FeedbackProposals{Usage: u}, err
	}
	res.Usage = u
	q := strings.SplitN(strings.TrimSpace(r.Question), "\n", 2)[0]
	var ok []FeedbackProposal
	for _, p := range res.Proposals {
		if p, good := h.checkProposal(root, kbs, libs, p); good {
			p.Question = fbClip(q, 200)
			ok = append(ok, p)
		}
		if len(ok) == feedbackMax {
			break
		}
	}
	res.Proposals = ok
	if len(ok) == 0 && res.Note == "" {
		res.Note = "The AI found nothing to add from this feedback."
	}
	return res, nil
}

func parseProposals(out string) (FeedbackProposals, error) {
	s := strings.TrimSpace(out)
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var res FeedbackProposals
	if err := json.Unmarshal([]byte(s), &res); err != nil {
		return res, fmt.Errorf("the AI's reply was not the proposals asked for: %s", fbClip(strings.TrimSpace(out), 200))
	}
	if res.Proposals == nil {
		res.Proposals = []FeedbackProposal{}
	}
	return res, nil
}

// checkProposal fills in a proposal's target, or drops it.
func (h *Hub) checkProposal(root string, kbs []KnowledgeBase, libs []workflow.Library, p FeedbackProposal) (FeedbackProposal, bool) {
	p.Kind, p.Title, p.Text = strings.TrimSpace(p.Kind), strings.TrimSpace(p.Title), strings.TrimSpace(p.Text)
	if p.Text == "" {
		return p, false
	}
	t := strings.TrimSpace(p.Target)
	newName, isNew := strings.CutPrefix(t, "new:")
	switch p.Kind {
	case "knowledge":
		if !isNew {
			for _, k := range kbs {
				if strings.EqualFold(k.ID, t) || strings.EqualFold(k.Name, t) {
					p.Target, p.TargetName, p.New = k.ID, k.Name, false
					return p, true
				}
			}
			newName = t
		}
		if newName = strings.TrimSpace(newName); newName == "" {
			newName = "Corrections"
		}
		p.Target, p.TargetName, p.New = "", newName, true
		return p, true
	case "skill":
		name := t
		if isNew {
			name = newName
		}
		for _, l := range libs {
			if l.Kind == "skill" && l.Name == name {
				if l.Scope == "project" {
					p.Target, p.TargetName, p.New = l.Name, l.Name, false
					return p, true
				}
				name += "-project" // an organisation's skill: a project skill of its own
				break
			}
		}
		name = skillSlug(name)
		for _, l := range libs { // that one may exist already
			if l.Kind == "skill" && l.Scope == "project" && l.Name == name {
				p.Target, p.TargetName, p.New = name, name, false
				return p, true
			}
		}
		p.Target, p.TargetName, p.New = name, name, true
		return p, true
	}
	return p, false
}

func skillSlug(s string) string {
	s = flow.Slug(strings.ToLower(s))
	if s == "" {
		s = "learned"
	}
	if len(s) > 60 {
		s = strings.TrimRight(s[:60], "-")
	}
	return s
}

// ApplyFeedback adds an accepted proposal to its knowledge base or skill.
func (h *Hub) ApplyFeedback(p FeedbackProposal) (FeedbackApplied, error) {
	root, err := h.need()
	if err != nil {
		return FeedbackApplied{}, err
	}
	p.Title, p.Text = strings.TrimSpace(p.Title), strings.TrimSpace(p.Text)
	if p.Text == "" {
		return FeedbackApplied{}, errors.New("there is nothing to add")
	}
	var out FeedbackApplied
	switch p.Kind {
	case "knowledge":
		out, err = h.applyKnowledge(root, p)
	case "skill":
		out, err = h.applySkill(root, p)
	default:
		return out, fmt.Errorf("a proposal is for knowledge or a skill, not %q", p.Kind)
	}
	if err == nil {
		logFeedback(root, map[string]any{"at": time.Now(), "applied": out.Kind, "to": out.Target, "file": out.File, "title": p.Title})
	}
	return out, err
}

// the entry a proposal adds: its title, when and what from, its text
func feedbackEntry(p FeedbackProposal, level string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n\n", level, textutil.FirstNonEmpty(p.Title, "From feedback"))
	from := time.Now().Format("2006-01-02")
	if p.Question != "" {
		from += ", from feedback on: " + p.Question
	}
	fmt.Fprintf(&b, "_%s_\n\n%s\n", from, p.Text)
	return b.String()
}

func (h *Hub) applyKnowledge(root string, p FeedbackProposal) (FeedbackApplied, error) {
	n := KnowledgeNotes{Title: correctionsTitle}
	md := "# " + correctionsTitle + "\n\nWhat people corrected or decided, from their feedback on answers. Where it differs from other documents, this is the newer.\n"
	if p.Target != "" {
		list := h.loadKBs(root)
		i := slicesIndex(list, p.Target)
		if i < 0 {
			return FeedbackApplied{}, fmt.Errorf("no knowledge base %q", p.Target)
		}
		n.KB, n.File = p.Target, kbNotesDir+"/corrections-"+p.Target+".md"
		if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(n.File))); err == nil {
			md = strings.TrimRight(string(b), "\n") + "\n"
		}
	} else {
		n.Name = textutil.FirstNonEmpty(strings.TrimSpace(p.TargetName), "Corrections")
		n.Desc = "Corrections and decisions from feedback on answers"
	}
	n.Markdown = md + "\n" + feedbackEntry(p, "##")
	kb, file, err := h.SaveKnowledgeNotes(n)
	if err != nil {
		return FeedbackApplied{}, err
	}
	if p.Target == "" { // a new knowledge base: its notes file follows its id
		want := kbNotesDir + "/corrections-" + kb.ID + ".md"
		if file != want && os.Rename(filepath.Join(root, filepath.FromSlash(file)), filepath.Join(root, filepath.FromSlash(want))) == nil {
			for i, s := range kb.Sources {
				if s.Value == file {
					kb.Sources[i].Value = want
				}
			}
			if kb, err = h.SaveKnowledgeBase(kb); err == nil {
				kb, err = h.IndexKnowledgeBase(kb.ID)
			}
			file = want
		}
	}
	return FeedbackApplied{Kind: "knowledge", Target: kb.ID, Name: kb.Name, File: file}, err
}

func (h *Hub) applySkill(root string, p FeedbackProposal) (FeedbackApplied, error) {
	name := skillSlug(p.Target)
	l, err := h.projectSkill(root, name)
	var content, old string
	if err == nil {
		b, err := os.ReadFile(skillAbs(root, l.Path))
		if err != nil {
			return FeedbackApplied{}, err
		}
		content, old = strings.TrimRight(string(b), "\n")+"\n", l.Path
	} else {
		content = fmt.Sprintf("---\nname: %s\ndescription: Rules and steps learned from feedback on answers\n---\n\n# %s\n", name, name)
	}
	if !strings.Contains(content, learnedHeading) {
		content += "\n" + learnedHeading + "\n\nRules and steps people asked for in their feedback on answers. Follow them.\n"
	}
	content += "\n" + feedbackEntry(p, "###")
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: name, Content: content, OldPath: old}); err != nil {
		return FeedbackApplied{}, err
	}
	out := FeedbackApplied{Kind: "skill", Target: name, Name: name}
	if l, err := h.projectSkill(root, name); err == nil {
		out.File = l.Path
		out.Version = skillVersionList(root, l).Current
	}
	return out, nil
}

func skillAbs(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

func logFeedback(root string, e map[string]any) {
	f := filepath.Join(root, filepath.FromSlash(feedbackLog))
	if os.MkdirAll(filepath.Dir(f), 0o755) != nil {
		return
	}
	w, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer w.Close()
	b, _ := json.Marshal(e)
	_, _ = w.Write(append(b, '\n'))
}

func fbClip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
