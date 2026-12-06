package core

// A connector's own credentials. Two connectors may run the same tool —
// FB_production and process_tracking on one postgres-query — and reach
// different databases: each keeps its credentials under its own name,
// <SECRET>.<connector id> (DATABASE_URL.fb-production), for the session or
// saved for the project. Without one, the tool's own credential is used
// (shared by every connector of that tool), as before.

import (
	"context"
	"fmt"
	"strings"

	"codegen/internal/extension"
)

// connectorSecretName is the name a connector's own credential is kept
// under.
func connectorSecretName(id, name string) string { return name + "." + id }

// connectorSecrets: the connector's own credentials that are set (session
// first, then saved for the project), by the tool's secret names.
func (h *Hub) connectorSecrets(id string, e extension.Extension) map[string]string {
	out := map[string]string{}
	root := h.Root()
	inProject := h.projectSecretNames()
	for _, s := range e.Secrets {
		if extension.IsSecretFamily(s) {
			continue
		}
		n := connectorSecretName(id, s.Name)
		h.sec.mu.RLock()
		v, ok := h.sec.values[n]
		h.sec.mu.RUnlock()
		if !ok && inProject[n] && root != "" {
			if pv, err := h.projectSecret(root, n); err == nil {
				v, ok = pv, true
			}
		}
		if ok && v != "" {
			out[s.Name] = v
			h.Store.Redactor().Add(v)
		}
	}
	return out
}

// resolveConnectorSecrets: all of a connector's credentials, its own first,
// then the tool's (asked for when missing, as any tool's).
func (h *Hub) resolveConnectorSecrets(ctx context.Context, id string, e extension.Extension) (map[string]string, error) {
	own := h.connectorSecrets(id, e)
	rest := e
	rest.Secrets = nil
	for _, s := range e.Secrets {
		if _, ok := own[s.Name]; !ok {
			rest.Secrets = append(rest.Secrets, s)
		}
	}
	got, err := h.ResolveSecrets(ctx, rest)
	if err != nil {
		return nil, err
	}
	for k, v := range own {
		got[k] = v
	}
	return got, nil
}

// ConnectorCredential is one of a connector's credentials and where its
// value comes from.
type ConnectorCredential struct {
	SecretState
	// Own: the connector has its own value (Via is session or project);
	// otherwise the tool's credential is used, shared with the tool's
	// other connectors
	Own bool `json:"own,omitempty"`
}

// ConnectorCredentials says where each credential of a connector (or, for
// one not saved yet, of its tool) comes from.
func (h *Hub) ConnectorCredentials(id, tool string) ([]ConnectorCredential, error) {
	if id != "" {
		root, err := h.need()
		if err != nil {
			return nil, err
		}
		list := h.loadConnectors(root)
		i := connectorIndex(list, id)
		if i < 0 {
			return nil, fmt.Errorf("no connector %q", id)
		}
		tool = list[i].Tool
	}
	e, err := h.connectorTool(tool)
	if err != nil {
		return nil, err
	}
	inProject := h.projectSecretNames()
	out := []ConnectorCredential{}
	for _, st := range h.SecretInfo(e.Secrets) {
		c := ConnectorCredential{SecretState: st}
		if id != "" && !st.Optional {
			n := connectorSecretName(id, st.Name)
			h.sec.mu.RLock()
			_, inSession := h.sec.values[n]
			h.sec.mu.RUnlock()
			switch {
			case inSession:
				c.Via, c.Own = "session", true
			case inProject[n]:
				c.Via, c.Own = "project", true
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// SetConnectorSecret keeps a connector's own credential: for this session
// ("session") or saved, encrypted, for the project ("project"). An empty
// value removes the session's.
func (h *Hub) SetConnectorSecret(id, name, value, scope string) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	list := h.loadConnectors(root)
	i := connectorIndex(list, id)
	if i < 0 {
		return fmt.Errorf("no connector %q", id)
	}
	c := list[i]
	e, err := h.connectorTool(c.Tool)
	if err != nil {
		return err
	}
	known := false
	for _, s := range e.Secrets {
		known = known || (s.Name == name && !extension.IsSecretFamily(s))
	}
	if !known {
		return fmt.Errorf("%s is not a credential of the tool %s", name, c.Tool)
	}
	n := connectorSecretName(id, name)
	if scope == "project" {
		if strings.TrimSpace(value) == "" {
			return nil
		}
		return h.SetProjectSecret(n, value, "The connector "+c.Name+" ("+c.Tool+")")
	}
	h.SetSecret(n, value)
	return nil
}
