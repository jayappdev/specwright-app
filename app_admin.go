package main

// App methods: Admin, the secrets key, packages and the proxy. Split from app.go by area (M5); App
// itself, its start and its shutdown stay in app.go.

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"workflowstudio/internal/browser"
	"workflowstudio/internal/core"
	"workflowstudio/internal/extension"
)

// --- admin -----------------------------------------------------------------

func (a *App) AdminStatus() core.AdminStatus { return val(a.hub.AdminStatus()) }
func (a *App) CreateAdminKey(name, passphrase string) (core.AdminStatus, error) {
	return ok(a.hub.CreateAdminKey(name, passphrase))
}
func (a *App) UnlockAdmin(passphrase string) (core.AdminStatus, error) {
	return ok(a.hub.UnlockAdmin(passphrase))
}
func (a *App) LockAdmin() { a.hub.LockAdmin() }

// Workflow Studio's home (~/.flowwright) and the admin-only move to it
func (a *App) FlowWrightHome() core.HomeStatus { return a.hub.FlowWrightHome() }
func (a *App) RequestHomeMove() (core.HomeStatus, error) {
	return ok(a.hub.RequestHomeMove())
}
func (a *App) CancelHomeMove() (core.HomeStatus, error) { return ok(a.hub.CancelHomeMove()) }

// --- secrets key (item 8 of the security review) ---------------------------

func (a *App) SecretKeyStatus() core.SecretKeyStatus { return a.hub.SecretKeyStatus() }
func (a *App) ProtectSecretKey(passphrase string) (core.SecretKeyStatus, error) {
	return ok(a.hub.ProtectSecretKey(passphrase))
}
func (a *App) UnlockSecretKey(passphrase string) (core.SecretKeyStatus, error) {
	return ok(a.hub.UnlockSecretKey(passphrase))
}
func (a *App) LockSecretKey() core.SecretKeyStatus { return a.hub.LockSecretKey() }
func (a *App) AdminPolicySnippet() (string, error) { return ok(a.hub.AdminPolicySnippet()) }
func (a *App) TrustAdminKey(name, publicKey string) error {
	return a.hub.TrustAdminKey(name, publicKey)
}
func (a *App) UntrustAdminKey(id string) error     { return a.hub.UntrustAdminKey(id) }
func (a *App) ManagedTools() []extension.Extension { return val(a.hub.ManagedTools()) }
func (a *App) DeleteManagedTool(name string) error { return a.hub.DeleteManagedTool(name) }
func (a *App) SaveManagedTool(e extension.Extension) (extension.Extension, error) {
	return ok(a.hub.SaveManagedTool(e))
}

func (a *App) SetSecret(name, value string)                { a.hub.SetSecret(name, value) }
func (a *App) SecretStatus(names []string) map[string]bool { return val(a.hub.SecretStatus(names)) }

// Signed-in sites (core/browser.go): the domains browse_page may read,
// the sign-in window, and forgetting the sign-ins.
func (a *App) BrowserState() browser.State { return a.hub.BrowserState() }
func (a *App) SetBrowserDomains(domains []string) (browser.State, error) {
	return ok(a.hub.SetBrowserDomains(domains))
}
func (a *App) SetBrowserSignInHosts(hosts []string) (browser.State, error) {
	return ok(a.hub.SetBrowserSignInHosts(hosts))
}
func (a *App) BrowserSignIn(url string) error              { return a.hub.BrowserSignIn(url) }
func (a *App) BrowserSignOut() error                       { return a.hub.BrowserSignOut() }
func (a *App) BrowserTestRead(url string) core.BrowserTest { return a.hub.BrowserTestRead(url) }

// ReadLinkPage reads the page a clicked link points to, for the reader panel.
func (a *App) ReadLinkPage(url string) core.LinkPage { return a.hub.ReadLinkPage(url) }

// OpenURL opens a web (or mailto) address in the person's own browser: a
// link never takes over the app's window.
func (a *App) OpenURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return fmt.Errorf("only web and mail addresses open in the browser")
	}
	if a.ctx == nil {
		return fmt.Errorf("the app is not ready")
	}
	runtime.BrowserOpenURL(a.ctx, u.String())
	return nil
}

// SecretInfo says where each secret's value will come from (session, env, ask).
func (a *App) SecretInfo(secrets []extension.Secret) []core.SecretState {
	return val(a.hub.SecretInfo(secrets))
}

// ProjectPermissions are the project's "always allow" rules
// (.codegen/permissions.json), for Settings › Approvals.
func (a *App) ProjectPermissions() ([]core.PermissionRule, error) { return a.hub.ProjectPermissions() }

// RemoveProjectPermission removes an "always allow" rule.
func (a *App) RemoveProjectPermission(tool, match string) error {
	return a.hub.RemoveProjectPermission(tool, match)
}

// AuditRecord lists the record of approvals and admin actions, newest
// first, for Settings › Approvals.
func (a *App) AuditRecord(q core.AuditQuery) (core.AuditView, error) { return a.hub.AuditRecord(q) }

// ExportAudit asks where to save the record's entries that q picks, as
// csv or jsonl, and writes them. It gives the path ("" when the dialog
// was cancelled).
func (a *App) ExportAudit(q core.AuditQuery, format string) (string, error) {
	if format != "jsonl" {
		format = "csv"
	}
	name := "workflow-studio-audit-" + time.Now().Format("2006-01-02") + "." + format
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Title: "Export the record of approvals and admin actions"})
	if err != nil || p == "" {
		return "", err
	}
	if _, err := a.hub.WriteAudit(p, q, format); err != nil {
		return "", err
	}
	return p, nil
}

// AnswerPermission answers a "permission.request": decision is once, run,
// conversation, project, project-scope or deny.
func (a *App) AnswerPermission(id, decision, note string) error {
	return a.hub.AnswerPermission(id, decision, note)
}

// AnswerSecrets answers a "secret.request" event; remember keeps the values for the session.
func (a *App) AnswerSecrets(id string, values map[string]string, remember bool) error {
	return a.hub.AnswerSecrets(id, values, remember)
}

// CancelSecrets declines a "secret.request"; the tool call fails.
func (a *App) CancelSecrets(id string) error { return a.hub.CancelSecrets(id) }

// --- packages & proxy ----------------------------------------------------

func (a *App) PackageSettings() (core.PackageView, error) { return ok(a.hub.PackageSettings()) }
func (a *App) SavePackageSettings(s extension.PackageSettings) error {
	return a.hub.SavePackageSettings(s)
}
func (a *App) CheckRegistries() ([]extension.RegistryCheck, error) {
	return ok(a.hub.CheckRegistries())
}

// PickCAFile lets the user choose the corporate root CA bundle (PEM).
func (a *App) PickCAFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the corporate CA bundle",
		Filters: []runtime.FileFilter{{DisplayName: "Certificates", Pattern: "*.pem;*.crt;*.cer"}}})
}
