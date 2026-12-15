package core

import (
	"context"
	"testing"

	"workflowstudio/internal/flow"
)

// A trial on an earlier run whose secret input is gone (secrets are never
// saved: the app restarted) asks for it when the trial starts, instead of
// failing; a value from where the input says is used without asking.
func TestTrialAsksForAMissingSecret(t *testing.T) {
	h, _ := designHub(t)
	f := pipeFlow()
	f.Inputs = append(f.Inputs, flow.Input{Name: "token", Label: "API token", Type: "secret", Required: true})
	asked := 0
	h.SetSecretAsker(func(_ context.Context, r SecretRequest) (map[string]string, error) {
		asked++
		if len(r.Secrets) != 1 || r.Secrets[0].Name != "token" {
			t.Errorf("asked for %+v", r.Secrets)
		}
		return map[string]string{"token": "s3cret-again"}, nil
	})
	st, _ := runFlowTest(t, h, f, map[string]string{"version": "1.2", "suffix": "!", "token": "s3cret"})
	if st.Status != "done" || asked != 0 {
		t.Fatalf("%s asked=%d", st.Status, asked)
	}
	// the run leaves memory, as after a restart: its secret value is gone
	h.mu.Lock()
	delete(h.flowRuns, st.ID)
	h.mu.Unlock()
	base, err := h.FlowRun(st.ID)
	if err != nil || base.Options.Secrets["token"] != "" || base.Options.Inputs["token"] != flow.SecretMask {
		t.Fatalf("the saved run must not keep the secret: %+v %v", base.Options, err)
	}

	// the same app session: the value given for the run is used, not asked
	r0, err := h.RerunFromStep(RerunRequest{RunID: st.ID, StepID: "tag"})
	if err != nil {
		t.Fatal(err)
	}
	if r0 = waitFlow(t, h, r0.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" }); r0.Status != "done" || asked != 0 {
		t.Fatalf("same session: %s asked=%d", r0.Status, asked)
	}
	// after a restart nothing is left: asked once when the trial starts
	h.sec.mu.Lock()
	h.sec.runs = nil
	h.sec.mu.Unlock()
	r, err := h.RerunFromStep(RerunRequest{RunID: st.ID, StepID: "tag"})
	if err != nil {
		t.Fatalf("the trial must start and ask, not fail: %v", err)
	}
	r = waitFlow(t, h, r.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if r.Status != "done" || asked != 1 || stepsOf(r)["md"].Output != "Result: [V1.2]!" {
		t.Fatalf("%s asked=%d %q", r.Status, asked, stepsOf(r)["md"].Output)
	}
	// a trial of that trial, while the app keeps it: not asked again
	r2, err := h.RerunFromStep(RerunRequest{RunID: r.ID, StepID: "md"})
	if err != nil {
		t.Fatal(err)
	}
	r2 = waitFlow(t, h, r2.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if r2.Status != "done" || asked != 1 {
		t.Fatalf("%s asked=%d", r2.Status, asked)
	}

	// a secret read from the environment is found again without asking
	t.Setenv("PIPE_TOKEN", "from-env")
	f.Inputs[len(f.Inputs)-1].Source, f.Inputs[len(f.Inputs)-1].Env = "env", "PIPE_TOKEN"
	st2, _ := runFlowTest(t, h, f, map[string]string{"version": "2", "suffix": "?"})
	h.mu.Lock()
	delete(h.flowRuns, st2.ID)
	h.mu.Unlock()
	h.sec.mu.Lock()
	h.sec.runs = nil
	h.sec.mu.Unlock()
	r3, err := h.RerunFromStep(RerunRequest{RunID: st2.ID, StepID: "tag"})
	if err != nil {
		t.Fatal(err)
	}
	r3 = waitFlow(t, h, r3.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if r3.Status != "done" || asked != 1 {
		t.Fatalf("env: %s asked=%d", r3.Status, asked)
	}
}
