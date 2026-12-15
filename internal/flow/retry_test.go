package flow

import (
	"strings"
	"testing"
)

func TestValidateOnError(t *testing.T) {
	f := sample()
	j := f.Node("jira")
	j.Retries, j.RetryDelay, j.OnError, j.ErrorOutput = 2, 5, "continue", "Not found: {{error}} ({{inputs.ticket}})"
	if errs := errorsOf(Validate(f, tools)); len(errs) != 0 {
		t.Fatal(errs)
	}
	j.Retries, j.RetryDelay, j.OnError, j.ErrorOutput = 9, 600, "later", ""
	f.Node("pick").Retries = 1
	var all []string
	for _, i := range Validate(f, tools) {
		all = append(all, i.Node+": "+i.Message)
	}
	got := strings.Join(all, "\n")
	for _, want := range []string{"retries must be between 0 and 5", "between 0 and 60 seconds", "not \"later\"", "pick: Summary cannot be retried"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	j.Retries, j.RetryDelay, j.OnError, j.ErrorOutput = 0, 0, "continue", "{{inputs.nope}}"
	if errs := strings.Join(errorsOf(Validate(f, tools)), "\n"); !strings.Contains(errs, "result when it fails uses {{inputs.nope}}") {
		t.Fatal(errs)
	}
}
