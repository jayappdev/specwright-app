package core

// The approvals and admin actions that go into the audit record (audit.go):
// each wraps the method that does the work and adds an entry when it
// succeeds. Secret values never go in, only their names.

import (
	"sort"
	"strings"

	"workflowstudio/internal/browser"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/textutil"
)

// ApproveExtension approves a tool at its current contents.
func (h *Hub) ApproveExtension(name string) (extension.Extension, error) {
	e, err := h.approveExtension(name)
	if err == nil {
		h.audit("tool.approved", name, "approved", textutil.FirstNonEmpty(e.Kind, "script")+" tool, fingerprint "+shortHash(e.Fingerprint()), "")
	}
	return e, err
}

// DeleteExtension removes a project tool.
func (h *Hub) DeleteExtension(name string) error {
	err := h.deleteExtension(name)
	if err == nil {
		h.audit("tool.deleted", name, "", "", "")
	}
	return err
}

// ArchiveTool moves a tool to the archive.
func (h *Hub) ArchiveTool(name string) (ArchiveResult, error) {
	r, err := h.archiveTool(name)
	if err == nil {
		h.audit("tool.archived", name, "", "", "")
	}
	return r, err
}

// ImportMCPServer adds an MCP server's tools, approved.
func (h *Hub) ImportMCPServer(s extension.MCPServer) (MCPImportResult, error) {
	r, err := h.importMCPServer(s)
	if err == nil {
		h.audit("tool.mcp-imported", s.Name, "approved", s.Command, "")
	}
	return r, err
}

// RemoveMCPServer removes an MCP server's tools.
func (h *Hub) RemoveMCPServer(name string) ([]string, error) {
	r, err := h.removeMCPServer(name)
	if err == nil {
		h.audit("tool.mcp-removed", name, "", strings.Join(r, ", "), "")
	}
	return r, err
}

// SetFlowAIActions approves what a flow's AI steps may do unasked.
func (h *Hub) SetFlowAIActions(id string, kinds []string) (FlowAIActions, error) {
	r, err := h.setFlowAIActions(id, kinds)
	if err == nil {
		h.audit("flow.ai-actions", id, "approved", textOr(strings.Join(kinds, ", "), "none"), "")
	}
	return r, err
}

// ApproveFlowCommands approves a flow's command steps as they are now.
func (h *Hub) ApproveFlowCommands(id string, steps []string) ([]FlowCommand, error) {
	r, err := h.approveFlowCommands(id, steps)
	if err == nil {
		h.audit("flow.commands-approved", id, "approved", "steps "+strings.Join(steps, ", "), "")
	}
	return r, err
}

// DecideFlow answers a flow run's review.
func (h *Hub) DecideFlow(runID string, d FlowDecision) error {
	subject := ""
	h.mu.RLock()
	fr := h.flowRuns[runID]
	h.mu.RUnlock()
	if fr != nil {
		fr.Mu.Lock()
		subject = fr.St.FlowName
		if r := fr.St.Review; r != nil {
			subject += " › " + textOr(r.Title, r.Step)
		}
		fr.Mu.Unlock()
	}
	err := h.decideFlow(runID, d)
	if err == nil {
		detail := ""
		switch {
		case d.Branch != "":
			detail = "chose " + d.Branch
		case d.Prompt != "":
			detail = textutil.ClipLine(d.Prompt, 200)
		case d.Command != "":
			detail = textutil.ClipLine(d.Command, 200)
		}
		h.audit("flow.review", subject, d.Action, detail, runID)
	}
	return err
}

// ApproveQueueAs approves a Spec step's queue in a named person's name.
func (h *Hub) ApproveQueueAs(stepID, by string) error {
	err := h.approveQueueAs(stepID, by)
	if err == nil {
		h.auditBy(by, "spec.queue-approved", stepID, "approved", "")
	}
	return err
}

// AddProjectPermission saves an "always allow" rule.
func (h *Hub) AddProjectPermission(r PermissionRule) error {
	err := h.addProjectPermission(r)
	if err == nil {
		h.audit("permission.rule-added", r.Tool, "always allow", ruleWords(r.Match, r.Kind), "")
	}
	return err
}

// RemoveProjectPermission removes an "always allow" rule.
func (h *Hub) RemoveProjectPermission(tool, match string) error {
	kind := ""
	if rs, err := h.ProjectPermissions(); err == nil {
		for _, r := range rs {
			if r.Tool == tool && r.Match == match {
				kind = r.Kind
			}
		}
	}
	err := h.removeProjectPermission(tool, match)
	if err == nil {
		h.audit("permission.rule-removed", tool, "", ruleWords(match, kind), "")
	}
	return err
}

func ruleWords(match, kind string) string {
	switch {
	case match == "":
		return "any use"
	case kind == "host":
		return "only " + match
	}
	return "only " + match + "…"
}

// SaveTriggerSecrets keeps a trigger's secret inputs, encrypted.
func (h *Hub) SaveTriggerSecrets(flowID, triggerID string, values map[string]string) ([]string, error) {
	r, err := h.saveTriggerSecrets(flowID, triggerID, values)
	if err == nil {
		set, cleared := secretNames(values)
		h.audit("secret.trigger", flowID+"/"+triggerID, "", namesWords(set, cleared), "")
	}
	return r, err
}

// SetProjectSecret saves a project secret.
func (h *Hub) SetProjectSecret(name, value, desc string) error {
	err := h.setProjectSecret(name, value, desc)
	if err == nil {
		h.audit("secret.project-saved", name, "", "", "")
	}
	return err
}

// DeleteProjectSecret removes a project secret.
func (h *Hub) DeleteProjectSecret(name string) error {
	err := h.deleteProjectSecret(name)
	if err == nil {
		h.audit("secret.project-removed", name, "", "", "")
	}
	return err
}

// SaveSecretToKeychain saves a secret in the system keychain.
func (h *Hub) SaveSecretToKeychain(name, value string) error {
	err := h.saveSecretToKeychain(name, value)
	if err == nil {
		h.audit("secret.keychain-saved", name, "", "", "", true)
	}
	return err
}

// RemoveSecretFromKeychain removes a secret from the system keychain.
func (h *Hub) RemoveSecretFromKeychain(name string) error {
	err := h.removeSecretFromKeychain(name)
	if err == nil {
		h.audit("secret.keychain-removed", name, "", "", "", true)
	}
	return err
}

// ProtectSecretKey puts a passphrase on the key that encrypts saved secrets.
func (h *Hub) ProtectSecretKey(passphrase string) (SecretKeyStatus, error) {
	r, err := h.protectSecretKey(passphrase)
	if err == nil {
		h.audit("secret.key-protected", "the secrets key", "", "", "", true)
	}
	return r, err
}

// SavePackageSettings saves where packages come from.
func (h *Hub) SavePackageSettings(s extension.PackageSettings) error {
	err := h.savePackageSettings(s)
	if err == nil {
		h.audit("admin.packages", "package settings", "", "", "", true)
	}
	return err
}

// SetBrowserDomains sets the sites the browser tools may read.
func (h *Hub) SetBrowserDomains(domains []string) (browser.State, error) {
	r, err := h.setBrowserDomains(domains)
	if err == nil {
		h.audit("admin.browser-sites", "sites the browser may read", "", textOr(strings.Join(domains, ", "), "none"), "", true)
	}
	return r, err
}

// SetBrowserSignInHosts sets the sites the browser may sign in to.
func (h *Hub) SetBrowserSignInHosts(hosts []string) (browser.State, error) {
	r, err := h.setBrowserSignInHosts(hosts)
	if err == nil {
		h.audit("admin.browser-sign-in", "sites the browser may sign in to", "", textOr(strings.Join(hosts, ", "), "none"), "", true)
	}
	return r, err
}

// secretNames splits a secrets map into the names set and cleared.
func secretNames(values map[string]string) (set, cleared []string) {
	for k, v := range values {
		if v == "" {
			cleared = append(cleared, k)
		} else {
			set = append(set, k)
		}
	}
	sort.Strings(set)
	sort.Strings(cleared)
	return set, cleared
}

func namesWords(set, cleared []string) string {
	var p []string
	if len(set) > 0 {
		p = append(p, "saved "+strings.Join(set, ", "))
	}
	if len(cleared) > 0 {
		p = append(p, "forgot "+strings.Join(cleared, ", "))
	}
	return strings.Join(p, "; ")
}

func shortHash(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
