package core

// Independent reviews: when a Spec workflow step's run pauses for approval,
// each of the step's supporting personas reviews its work in a read-only
// run of its own and gives ranked findings. The approver sees them at the
// gate; an open CRITICAL finding stops the approval until the approver
// dismisses it with a reason or asks for changes (harness/review.go).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/trace"
)

const (
	reviewTimeout  = 10 * time.Minute
	maxReviewChars = 40000 // of the step's document, in the review's prompt
)

// reviewsPath is where a step's reviews are kept (next to its record).
func (h *Hub) reviewsPath(step string) string {
	_, _, rec := h.recordFor(step)
	return harness.ReviewsPath(rec)
}

// stepReviews are a step's latest reviews, one per persona. A review the
// app is no longer running (it stopped while it ran) reads as interrupted.
func (h *Hub) stepReviews(step string) []harness.Review {
	rs, err := harness.LoadReviews(h.reviewsPath(step))
	if err != nil {
		return []harness.Review{}
	}
	latest := harness.LatestReviews(rs, step)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for i, r := range latest {
		if r.State == harness.ReviewRunning && !h.reviewing[r.ID] {
			latest[i].State = harness.ReviewInterrupted
		}
	}
	return latest
}

// reviewBlocks is why a step cannot be approved yet because of its
// reviews (nil: nothing stops it).
func (h *Hub) reviewBlocks(step string) error {
	if ps := harness.Blocking(h.stepReviews(step)); len(ps) > 0 {
		return errors.New(h.stepTitle(step) + " cannot be approved yet: " + strings.Join(ps, "; "))
	}
	return nil
}

// ReviewsRunning tells whether any of the step's latest reviews is still
// running (an unattended approval waits for them: cmd/headless).
func (h *Hub) ReviewsRunning(step string) bool {
	for _, r := range h.stepReviews(step) {
		if r.State == harness.ReviewRunning {
			return true
		}
	}
	return false
}

// onGate starts the reviews when a step's run pauses for approval.
func (h *Hub) onGate(step, runID string) {
	h.mu.RLock()
	run := h.runs[runID]
	h.mu.RUnlock()
	if run != nil && run.Session.Reason() != "waiting for approval" {
		return // a loop pause: no work to review yet
	}
	if _, err := h.startReviews(step, runID, true); err != nil && !errors.Is(err, errNoReviewers) {
		h.Bus.Publish(bus.Event{Type: "harness.changed", Step: step, Summary: "reviews not started: " + err.Error()})
	}
}

var errNoReviewers = errors.New("the step has no reviewers")

// ReviewStep runs a step's reviews again (its work changed, or a review
// failed), for the step's latest run.
func (h *Hub) ReviewStep(step string) (HarnessView, error) {
	h.mu.RLock()
	run := ""
	if h.wf != nil {
		if i := h.wf.Index(step); i >= 0 {
			run = h.wf.Steps[i].LastRun
		}
	}
	h.mu.RUnlock()
	if _, err := h.startReviews(step, run, false); err != nil {
		return HarnessView{}, err
	}
	return h.SpecHarness("")
}

// startReviews starts one review per supporting persona, one after the
// other in the background, and gives their ids. A new round of the step's
// run (again) supersedes reviews still running; a person asking for them
// waits until those end.
func (h *Hub) startReviews(step, run string, again bool) ([]string, error) {
	root := h.Root()
	if root == "" || !h.harnessOn() {
		return nil, errors.New("reviews run in the Spec workflow only")
	}
	rule, _ := harness.Rule(step)
	if len(rule.Support) == 0 {
		return nil, errNoReviewers
	}
	for _, r := range h.stepReviews(step) {
		if r.State == harness.ReviewRunning && !again {
			return nil, fmt.Errorf("the %s review of %s is still running", r.PersonaName, h.stepTitle(step))
		}
	}
	all, err := harness.LoadPersonas(root)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	var todo []harness.Review
	var personas []harness.Persona
	for _, id := range rule.Support {
		i := slices.IndexFunc(all, func(p harness.Persona) bool { return p.ID == id })
		if i < 0 {
			continue
		}
		p := all[i]
		todo = append(todo, harness.Review{ID: fmt.Sprintf("%s-%s-%s", step, p.ID, strconv.FormatInt(time.Now().UnixNano(), 36)), Step: step, Persona: p.ID, PersonaName: p.Name,
			PersonaVersion: p.Ref() + " " + p.Hash, Run: run, At: now, State: harness.ReviewRunning, Findings: []harness.Finding{}})
		personas = append(personas, p)
	}
	if len(todo) == 0 {
		return nil, errNoReviewers
	}
	// held before they are saved as running: a reader in between would
	// take a running review nobody holds for an interrupted one
	var ids []string
	h.mu.Lock()
	if h.reviewing == nil {
		h.reviewing = map[string]bool{}
	}
	for _, r := range todo {
		h.reviewing[r.ID] = true
		ids = append(ids, r.ID)
	}
	h.mu.Unlock()
	path := h.reviewsPath(step)
	if _, err := harness.UpdateReviews(path, func(rs []harness.Review) ([]harness.Review, error) { return append(rs, todo...), nil }); err != nil {
		h.mu.Lock()
		for _, id := range ids {
			delete(h.reviewing, id)
		}
		h.mu.Unlock()
		return nil, err
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Step: step, Summary: fmt.Sprintf("%d review(s) of %s started", len(todo), h.stepTitle(step))})
	// at once: each is a read-only run of its own, and the approver waits
	// for the slowest instead of the sum (saving them is locked)
	for i, r := range todo {
		go h.runReview(path, r, personas[i])
	}
	return ids, nil
}

// runReview runs one review and saves its findings, and records it.
func (h *Hub) runReview(path string, r harness.Review, p harness.Persona) {
	defer func() {
		h.mu.Lock()
		delete(h.reviewing, r.ID)
		h.mu.Unlock()
	}()
	h.keepPersona(&p)
	text, err := h.reviewAgent(r.Step, h.reviewPrompt(r.Step, p))
	r.Ended = time.Now().UTC().Truncate(time.Second)
	if err == nil {
		r.Summary, r.Findings, err = harness.ParseFindings(p.ID, text)
	}
	if err != nil {
		r.State, r.Error = harness.ReviewFailed, err.Error()
	} else {
		r.State = harness.ReviewDone
	}
	desc := fmt.Sprintf("%s review by the %s persona, v%d (%s): %s", h.stepTitle(r.Step), p.Name, p.Version, p.Source, r.CountText())
	if r.State == harness.ReviewFailed {
		desc = fmt.Sprintf("%s review by the %s persona failed: %s", h.stepTitle(r.Step), p.Name, r.Error)
	}
	// recorded before its findings show: once they do, the approver can
	// act on them, and that must come after the review in the record
	_, _, rec := h.recordFor(r.Step)
	_ = harness.Append(rec, harness.Entry{Step: r.Step, Persona: p.ID, PersonaVersion: r.PersonaVersion, Person: "AI", Run: r.Run, Item: r.ID,
		Action: harness.Reviewed, Description: desc})
	_, _ = harness.UpdateReviews(path, func(rs []harness.Review) ([]harness.Review, error) {
		for i := range rs {
			if rs[i].ID == r.ID {
				rs[i] = r
			}
		}
		return rs, nil
	})
	h.Bus.Publish(bus.Event{Type: "harness.changed", Step: r.Step, Summary: desc})
}

// reviewPrompt asks a persona to review a step's work, read-only, and
// answer with a findings block.
func (h *Hub) reviewPrompt(step string, p harness.Persona) string {
	title := h.stepTitle(step)
	var b strings.Builder
	fmt.Fprintf(&b, "You review the %s step of a spec-driven workflow as the %s persona. You only read: change no file, run no command that changes anything. "+
		"Another persona did the step's work; your review goes to the person who approves it.\n\n## Persona: %s\n%s\n", title, p.Name, p.Name, p.Body)
	if len(p.Knowledge) > 0 {
		if text, _ := h.searchKBs(p.Knowledge, h.standardsQueries(step), false); text != "" {
			b.WriteString("\n## Context from your knowledge bases\n" + text)
		}
	}
	b.WriteString("\n## What to review\n")
	b.WriteString(h.reviewMaterial(step))
	fmt.Fprintf(&b, "\n## How to answer\nCheck the work as your persona would: its checklist for the %s step (\"When you review …\"), and its \"never\" rules. "+
		"Report only real problems, each with where it is and why it matters; a choice you would have made differently is not a finding. "+
		"Severity: CRITICAL (it must not be approved: a requirement, the constitution or a standard is broken, or it cannot be built, run or released), "+
		"HIGH (likely to cause a defect or rework), MEDIUM (unclear or incomplete), LOW (wording or style).\n\n"+
		"End your answer with one fenced JSON block, exactly in this shape (an empty findings list when you find nothing):\n\n"+
		"```json\n{\"summary\": \"one or two sentences: your verdict\", \"findings\": [{\"severity\": \"HIGH\", \"where\": \"plan.md › Interfaces (DES-003)\", "+
		"\"finding\": \"what is wrong\", \"why\": \"why it matters\", \"fix\": \"the fix you recommend\", \"owner\": \"who should fix it (a role)\"}]}\n```\n", title)
	return b.String()
}

// reviewMaterial is what a step's review reads: its document, and for
// Implement the code its tasks changed.
func (h *Hub) reviewMaterial(step string) string {
	rule, _ := harness.Rule(step)
	project, f, _ := h.recordFor(step)
	var b strings.Builder
	rel := func(p string) string {
		if r, err := filepath.Rel(project, p); err == nil {
			return filepath.ToSlash(r)
		}
		return p
	}
	if p := docPath(project, f, rule.Doc); p != "" {
		if body, err := os.ReadFile(p); err == nil {
			text := string(body)
			if len(text) > maxReviewChars {
				text = text[:maxReviewChars] + "\n… (cut: read the rest of the file)"
			}
			fmt.Fprintf(&b, "The step wrote `%s`:\n\n<document path=%q>\n%s\n</document>\n", rel(p), rel(p), text)
		} else {
			fmt.Fprintf(&b, "The step's document `%s` does not exist yet: say so as a CRITICAL finding.\n", rel(p))
		}
	}
	if f.Dir != "" {
		var docs []string
		for _, d := range []string{"spec.md", "plan.md", "tasks.md"} {
			if d != rule.Doc {
				if p := docPath(project, f, d); p != "" {
					if _, err := os.Stat(p); err == nil {
						docs = append(docs, "`"+rel(p)+"`")
					}
				}
			}
		}
		if len(docs) > 0 {
			b.WriteString("\nRead for context, as you need: " + strings.Join(docs, ", ") + ", and the constitution `.specify/memory/constitution.md`.\n")
		}
	}
	if step == "implement" || step == "verify" {
		if code := h.changedCode(f); len(code) > 0 {
			b.WriteString("\nThe code the feature's tasks changed (read it):\n")
			for _, c := range code {
				b.WriteString("- `" + c + "`\n")
			}
		} else {
			b.WriteString("\nNo task has reported the files it changed: find the feature's code from tasks.md.\n")
		}
	}
	return b.String()
}

// changedCode is every file the feature's tasks reported changing.
func (h *Hub) changedCode(f trace.Feature) []string {
	if f.Dir == "" {
		return nil
	}
	t, err := trace.Load(h.specDir(), f)
	if err != nil {
		return nil
	}
	var out []string
	for _, it := range t.Items {
		for _, c := range it.Code {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	slices.Sort(out)
	return out
}

// reviewAgent runs a review: read-only, no Workflow Studio tools, in the
// project folder.
func (h *Hub) reviewAgent(step, prompt string) (string, error) {
	h.mu.RLock()
	name, model, wfID := h.agentName, h.model, ""
	if h.wf != nil {
		model, wfID = h.reviewModel(textutil.FirstNonEmpty(h.wf.Model, h.model)), h.wf.ID
	}
	h.mu.RUnlock()
	drv, err := h.Agents.Get(name)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(h.ctx, reviewTimeout)
	defer cancel()
	var text strings.Builder
	var u store.Usage
	start := time.Now()
	res, err := drv.Run(ctx, agent.Request{Purpose: "review", Step: step, Prompt: prompt, Dir: h.specDir(), Model: model, Env: h.childEnv(), ReadOnly: true},
		func(ev agent.Event) {
			switch ev.Type {
			case "model.request":
				u.InputTokens += toInt(ev.Data["input_tokens"])
				u.CachedTokens += toInt(ev.Data["cached_tokens"])
				u.ModelCalls++
			case "model.response":
				u.OutputTokens += toInt(ev.Data["output_tokens"])
			case "model.text":
				if t, _ := ev.Data["text"].(string); t != "" {
					text.WriteString(t + "\n")
				}
			case "run.usage":
				if c, ok := ev.Data["cost_usd"].(float64); ok && c > 0 {
					u.CostUSD += c
				}
				u.PremiumRequests += toInt(ev.Data["premium_requests"])
			}
		})
	if res.CostUSD > 0 && u.CostUSD == 0 {
		u.CostUSD = res.CostUSD
	}
	if res.PremiumRequests > 0 && u.PremiumRequests == 0 {
		u.PremiumRequests = res.PremiumRequests
	}
	u.DurationMS = time.Since(start).Milliseconds()
	h.ledgerAI(h.Root(), textutil.FirstNonEmpty(wfID, "speckit"), step+".review", model, err != nil, u)
	out := strings.TrimSpace(res.Text)
	if out == "" || !strings.Contains(out, "```") {
		out = strings.TrimSpace(textutil.FirstNonEmpty(out+"\n"+text.String(), text.String()))
	}
	if err != nil {
		return out, err
	}
	if out == "" {
		return "", errors.New("the agent returned no answer")
	}
	return out, nil
}

// DismissFinding sets a review's finding aside, as the step's approver,
// with a reason (recorded).
func (h *Hub) DismissFinding(step, reviewID, findingID, by, reason string) (HarnessView, error) {
	by, reason = strings.TrimSpace(by), strings.TrimSpace(reason)
	if by == "" || reason == "" {
		return HarnessView{}, errors.New("say who dismisses the finding, and why")
	}
	_, _, rec := h.recordFor(step)
	if _, err := harness.Read(rec); err != nil {
		return HarnessView{}, err
	}
	a := h.stepAssignment(step)
	if a.Approver == "" {
		return HarnessView{}, fmt.Errorf("name %s's approver first: only they dismiss its findings", h.stepTitle(step))
	}
	if err := checkApprover(a, by, h.stepTitle(step)); err != nil {
		return HarnessView{}, err
	}
	var f harness.Finding
	var r harness.Review
	_, err := harness.UpdateReviews(h.reviewsPath(step), func(rs []harness.Review) ([]harness.Review, error) {
		for i := range rs {
			if rs[i].ID != reviewID {
				continue
			}
			for j := range rs[i].Findings {
				if rs[i].Findings[j].ID == findingID {
					if rs[i].Findings[j].Dismissed != nil {
						return nil, fmt.Errorf("%s is already dismissed", findingID)
					}
					rs[i].Findings[j].Dismissed = &harness.Dismissal{By: a.Approver, Reason: reason, At: time.Now().UTC().Truncate(time.Second)}
					f, r = rs[i].Findings[j], rs[i]
					return rs, nil
				}
			}
		}
		return nil, fmt.Errorf("there is no finding %s in that review", findingID)
	})
	if err != nil {
		return HarnessView{}, err
	}
	if err := harness.Append(rec, harness.Entry{Step: step, Persona: r.Persona, Person: a.Approver, Run: r.Run, Item: f.ID, Action: harness.FindingDismissed,
		Description: fmt.Sprintf("%s %s (%s review) dismissed: %s", f.Severity, f.ID, r.PersonaName, reason)}); err != nil {
		return HarnessView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "harness.changed", Step: step, Summary: f.ID + " dismissed by " + a.Approver})
	return h.SpecHarness("")
}
