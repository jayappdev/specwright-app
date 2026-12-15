package core

// Flow runs: secret inputs — resolving them at start and asking for the
// ones that must be typed in when the run reaches them.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// secretInput gets a secret input's value: what was typed in the run form
// (saved to the keychain when asked), else from where the input says.
func (h *Hub) secretInput(in flow.Input, typed string, o *FlowRunOptions) (string, error) {
	label, src, ref := textutil.FirstNonEmpty(in.Label, in.Name), in.SecretSource(), in.KeychainFor()
	if typed != "" {
		if slices.Contains(o.SaveSecrets, in.Name) {
			if err := h.SaveToKeychain(ref, typed); err != nil {
				return "", fmt.Errorf("%s: %v", label, err)
			}
		}
		return typed, nil
	}
	fromKeychain := func() (string, bool) {
		if !keychainUsable() {
			return "", false
		}
		return kcGetRef(ref)
	}
	switch src {
	case "keychain":
		if v, ok := fromKeychain(); ok {
			return v, nil
		}
		return "", fmt.Errorf("%s: nothing found in %s. Type it in the run form (tick “Save to Keychain” to keep it), or add it with %s", label, describeRef(ref), keychainApp())
	case "env":
		if v, ok := lookupEnv(in.Env); ok && v != "" {
			return v, nil
		}
		return "", fmt.Errorf("%s: the environment variable %s is not set", label, in.Env)
	case "auto":
		if v, ok := fromKeychain(); ok {
			return v, nil
		}
		if in.Env != "" {
			if v, ok := lookupEnv(in.Env); ok && v != "" {
				return v, nil
			}
		}
		if in.Required {
			where := describeRef(ref)
			if in.Env != "" {
				where += " or $" + in.Env
			}
			return "", fmt.Errorf("%s: not found in %s; type it in the run form", label, where)
		}
	case "prompt":
		o.AskSecrets = append(o.AskSecrets, in)
	}
	return "", nil
}

// promptSecrets asks for the run's "prompt" secrets in a dialog (or on the
// terminal, headless), once the run has started; a value remembered for
// this session is used without asking.
func (h *Hub) promptSecrets(ctx context.Context, fr *flowRun) error {
	o := fr.St.Options
	if len(o.AskSecrets) == 0 {
		return nil
	}
	key := func(in flow.Input) string { return "flow:" + fr.Flow.ID + ":" + in.Name }
	var ask []extension.Secret
	vals := map[string]string{}
	for _, in := range o.AskSecrets {
		if v, _ := h.sec.sessionValue(key(in)); v != "" {
			vals[in.Name] = v
			continue
		}
		ask = append(ask, extension.Secret{Name: in.Name, Desc: textutil.FirstNonEmpty(strings.TrimSpace(in.Label+" "+in.Description), in.Name), Source: "ask"})
	}
	if len(ask) > 0 {
		asker := h.sec.asker()
		h.flowPublish(fr, "flow.secrets", fmt.Sprintf("Waiting for %d secret value(s)", len(ask)), nil)
		got, err := asker(withFlowStep(ctx, fr.St.ID, "start"), SecretRequest{Tool: fr.Flow.Name, Secrets: ask, Reason: "The flow " + fr.Flow.Name + " needs these to run."})
		if err != nil {
			return err
		}
		for _, s := range ask {
			if v := got[s.Name]; v != "" {
				vals[s.Name] = v
				// "remember for this session": kept for this flow's input, not as a tool secret
				h.sec.moveSessionValue(s.Name, key(flow.Input{Name: s.Name}), v)
			}
		}
	}
	for _, in := range o.AskSecrets {
		if vals[in.Name] == "" && in.Required {
			return fmt.Errorf("%s was not provided", textutil.FirstNonEmpty(in.Label, in.Name))
		}
	}
	fr.Update(func(st *FlowRunState) {
		if st.Options.Secrets == nil {
			st.Options.Secrets = map[string]string{}
		}
		for k, v := range vals {
			h.Store.Redactor().Add(v)
			st.Options.Secrets[k] = v
			if v != "" {
				st.Options.Inputs[k] = flow.SecretMask
			}
		}
		st.Options.AskSecrets = nil
	})
	h.keepRunSecrets(runRoot(fr.St), vals)
	return nil
}

// runRoot: the run a trial's values belong to (its first base run)
func runRoot(st FlowRunState) string {
	if st.Trial != nil && st.Trial.BaseRun != "" {
		return st.Trial.BaseRun
	}
	return st.ID
}

// keepRunSecrets remembers a run's secret input values for this app
// session (never saved), for trials on the run.
func (h *Hub) keepRunSecrets(root string, vals map[string]string) { h.sec.keepRun(root, vals) }

// runSecret is a value keepRunSecrets kept.
func (h *Hub) runSecret(root, name string) string { return h.sec.runValue(root, name) }
