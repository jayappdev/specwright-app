package main

// App methods: Flow runs, their results and continuing conversations. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"workflowstudio/internal/core"
	"workflowstudio/internal/store"
)

// --- flow runs ---

// FlowCommands lists a flow's command steps and whether each is approved.
func (a *App) FlowCommands(id string) ([]core.FlowCommand, error) { return ok(a.hub.FlowCommands(id)) }

// ApproveFlowCommands approves the commands of these steps for the open project.
func (a *App) ApproveFlowCommands(id string, steps []string) ([]core.FlowCommand, error) {
	return ok(a.hub.ApproveFlowCommands(id, steps))
}

// FlowAIActions / SetFlowAIActions: what a flow's AI steps may do without
// asking (flowaiapprovals.go).
func (a *App) FlowAIActions(id string) (core.FlowAIActions, error) {
	return ok(a.hub.FlowAIActions(id))
}
func (a *App) SetFlowAIActions(id string, kinds []string) (core.FlowAIActions, error) {
	return ok(a.hub.SetFlowAIActions(id, kinds))
}

// RunFlow starts a flow run.
func (a *App) RunFlow(id string, o core.FlowRunOptions) (core.FlowRunState, error) {
	return ok(a.hub.RunFlow(id, o))
}

// FlowRun returns a run's current or final state.
func (a *App) FlowRun(id string) (core.FlowRunState, error) { return ok(a.hub.FlowRun(id)) }

// FlowRuns lists recorded flow runs.
func (a *App) FlowRuns(limit int) ([]store.Run, error) { return ok(a.hub.FlowRuns(limit)) }

// DecideFlow answers a run waiting for review.
func (a *App) DecideFlow(runID string, d core.FlowDecision) error { return a.hub.DecideFlow(runID, d) }

// StopFlowRun stops a run.
func (a *App) StopFlowRun(runID string) error { return a.hub.StopFlowRun(runID) }

// FlowCredentials lists the secrets a flow's tools need.
func (a *App) FlowCredentials(id string) ([]core.FlowCredential, error) {
	return ok(a.hub.FlowCredentials(id))
}

// SaveSecretToKeychain keeps a secret in the system keychain.
func (a *App) SaveSecretToKeychain(name, value string) error {
	return a.hub.SaveSecretToKeychain(name, value)
}

// RemoveSecretFromKeychain deletes a stored secret.
func (a *App) RemoveSecretFromKeychain(name string) error {
	return a.hub.RemoveSecretFromKeychain(name)
}

// ProjectSecrets lists the project's encrypted secrets (names only).
func (a *App) ProjectSecrets() ([]core.ProjectSecret, error) { return ok(a.hub.ProjectSecrets()) }

// SetProjectSecret saves a project secret ({{project_secret.NAME}}); an
// empty value changes only its description.
func (a *App) SetProjectSecret(name, value, desc string) error {
	return a.hub.SetProjectSecret(name, value, desc)
}

// DeleteProjectSecret removes a project secret.
func (a *App) DeleteProjectSecret(name string) error { return a.hub.DeleteProjectSecret(name) }

// SecretRefUses lists the project and keychain secrets the flows read.
func (a *App) SecretRefUses() ([]core.SecretRefUse, error) { return ok(a.hub.SecretRefUses()) }

// KeychainAvailable reports whether the system keychain can be used.
func (a *App) KeychainAvailable() bool { return core.KeychainAvailable() }

// --- run results and continuing conversations ---

// RunResults returns a run's results folder (written when the run ended).
func (a *App) RunResults(id string) (core.RunResults, error) { return ok(a.hub.Results(id)) }

// RunThread returns the runs id continues from, oldest first, ending with id.
func (a *App) RunThread(id string) ([]core.RunDigest, error) { return ok(a.hub.Thread(id)) }

// RecentRuns lists recent runs of every kind (to continue from).
func (a *App) RecentRuns(limit int) ([]core.RunDigest, error) { return ok(a.hub.RecentRuns(limit)) }

// RevealPath shows a project path in the file manager.
func (a *App) RevealPath(rel string) error { return a.hub.RevealPath(rel) }

// PreviewFile returns a file's content for the quick-preview panel.
func (a *App) PreviewFile(path string) (core.FilePreview, error) { return ok(a.hub.PreviewFile(path)) }

// SaveAttachment stores a pasted, dropped or picked file (base64) in the
// workspace for a test question.
func (a *App) SaveAttachment(name, dataB64 string) (core.Attachment, error) {
	return ok(a.hub.SaveAttachment(name, dataB64))
}
