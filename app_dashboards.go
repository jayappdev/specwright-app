package main

// App methods: dashboards and the datasets they show (internal/dashboard,
// internal/core/dashboards.go).

import (
	"fmt"
	"workflowstudio/internal/features"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"workflowstudio/internal/core"
	"workflowstudio/internal/dashboard"
)

// Dashboards lists the project's dashboards.
func (a *App) Dashboards() ([]dashboard.Summary, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.Dashboards())
}

// LoadDashboard reads a dashboard's design.
func (a *App) LoadDashboard(id string) (*dashboard.Dashboard, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.LoadDashboard(id))
}

// NewDashboard makes an empty dashboard.
func (a *App) NewDashboard(name string) (*dashboard.Dashboard, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.NewDashboard(name))
}

// SaveDashboard checks and stores a dashboard's design.
func (a *App) SaveDashboard(d dashboard.Dashboard) (*dashboard.Dashboard, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.SaveDashboard(d))
}

// DeleteDashboard removes a dashboard.
func (a *App) DeleteDashboard(id string) error {
	if err := gate(features.Dashboards); err != nil {
		return err
	}
	return a.hub.DeleteDashboard(id)
}

// DashboardView reads one page of a dashboard with its data now.
func (a *App) DashboardView(id, page string, s dashboard.Scope) (core.DashboardView, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashboardView{}, err
	}
	return ok(a.hub.DashboardView(id, page, s))
}

// DashboardPreview is a page of an unsaved draft with its data now.
func (a *App) DashboardPreview(d dashboard.Dashboard, page string, s dashboard.Scope) (core.DashboardView, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashboardView{}, err
	}
	return ok(a.hub.DashboardPreview(d, page, s))
}

// DashboardRows is one page of a table tile's rows.
func (a *App) DashboardRows(id, tile string, q dashboard.RowQuery, s dashboard.Scope) (dashboard.RowPage, error) {
	if err := gate(features.Dashboards); err != nil {
		return dashboard.RowPage{}, err
	}
	return ok(a.hub.DashboardRows(id, tile, q, s))
}

// DashboardSnapshot saves the dashboard as one file (HTML, PDF or PNG) in
// the project's dashboards/snapshots folder and returns its path.
func (a *App) DashboardSnapshot(id string, o core.SnapshotOptions) (string, error) {
	if err := gate(features.Dashboards); err != nil {
		return "", err
	}
	return ok(a.hub.DashboardSnapshot(id, o))
}

// DraftSendFlow makes a flow that sends the dashboard's snapshot on a
// schedule (off until you turn it on) and returns the flow's id.
func (a *App) DraftSendFlow(id string, p core.SendPlan) (string, error) {
	if err := gate(features.Dashboards); err != nil {
		return "", err
	}
	return ok(a.hub.DraftSendFlow(id, p))
}

// DashboardAlerts lists a dashboard's alerts with their state and history.
func (a *App) DashboardAlerts(id string) ([]core.AlertView, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardAlerts(id))
}

// SnoozeDashboardAlert quiets an alert for a number of minutes (0 ends it).
func (a *App) SnoozeDashboardAlert(id, alertID string, minutes int) error {
	if err := gate(features.Dashboards); err != nil {
		return err
	}
	return a.hub.SnoozeDashboardAlert(id, alertID, minutes)
}

// AckDashboardAlert says you have seen a firing alert.
func (a *App) AckDashboardAlert(id, alertID string) error {
	if err := gate(features.Dashboards); err != nil {
		return err
	}
	return a.hub.AckDashboardAlert(id, alertID)
}

// FlowAlertTriggers lists the dashboard alerts that start a flow.
func (a *App) FlowAlertTriggers(flowID string) ([]core.AlertRef, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.FlowAlertTriggers(flowID))
}

// Datasets lists the datasets the project's flows publish.
func (a *App) Datasets() ([]core.DatasetInfo, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.Datasets())
}

// DashboardRunPlan says which flows Run again would start (for a whole
// dashboard, page and tile ""; a page; or a tile) and what it may cost.
func (a *App) DashboardRunPlan(id, page, tile string, s dashboard.Scope) (core.DashRunPlan, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashRunPlan{}, err
	}
	return ok(a.hub.DashboardRunPlan(id, page, tile, s))
}

// DashboardRunAgain starts those flows in the background and returns the
// runs it started.
func (a *App) DashboardRunAgain(id, page, tile string, inputs map[string]map[string]string) (core.DashRunStarted, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashRunStarted{}, err
	}
	return ok(a.hub.DashboardRunAgain(id, page, tile, inputs))
}

// DashboardRunFlow runs, in the background, a flow a dashboard's click
// names, with values from the clicked row.
func (a *App) DashboardRunFlow(id, flowID string, inputs map[string]string) (string, error) {
	if err := gate(features.Dashboards); err != nil {
		return "", err
	}
	return ok(a.hub.DashboardRunFlow(id, flowID, inputs))
}

// DashboardRunStale runs, in the background, the flows of tiles whose data
// is old, when the dashboard says to as it opens.
func (a *App) DashboardRunStale(id string) ([]string, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardRunStale(id))
}

// DashboardRuns lists a dashboard's runs, newest first, with how each went.
func (a *App) DashboardRuns(id string) ([]core.DashRunView, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardRuns(id))
}

// LoadDashboardCSS reads a dashboard's own CSS, its files and the class
// names it can style.
func (a *App) LoadDashboardCSS(id string) (core.DashboardCSS, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashboardCSS{}, err
	}
	return ok(a.hub.LoadDashboardCSS(id))
}

// SaveDashboardCSS cleans and keeps a dashboard's own CSS, and says what
// it removed.
func (a *App) SaveDashboardCSS(id, css string) (core.DashboardCSS, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashboardCSS{}, err
	}
	return ok(a.hub.SaveDashboardCSS(id, css))
}

// PickDashboardFile lets the person choose a file to take into a dashboard:
// kind css (added to its own CSS, with the fonts and pictures it names),
// font, or picture. A zero result means they cancelled.
func (a *App) PickDashboardFile(id, kind string) (core.ImportedFile, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.ImportedFile{}, err
	}
	filters := map[string]runtime.FileFilter{
		"css":     {DisplayName: "Style sheets", Pattern: "*.css"},
		"font":    {DisplayName: "Fonts", Pattern: "*.woff2;*.woff;*.ttf;*.otf"},
		"picture": {DisplayName: "Pictures", Pattern: "*.svg;*.png;*.jpg;*.jpeg;*.gif;*.webp"},
	}
	f, ok := filters[kind]
	if !ok {
		return core.ImportedFile{}, fmt.Errorf("%q is not a kind of file a dashboard takes", kind)
	}
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a file for the dashboard", Filters: []runtime.FileFilter{f}})
	if err != nil || p == "" {
		return core.ImportedFile{}, err
	}
	return a.hub.ImportDashboardFile(id, p)
}

// DashboardVersions lists a dashboard's kept versions, newest first.
func (a *App) DashboardVersions(id string) ([]dashboard.Version, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardVersions(id))
}

// RestoreDashboardVersion makes a kept version the dashboard's design again.
func (a *App) RestoreDashboardVersion(id, version string) (*dashboard.Dashboard, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.RestoreDashboardVersion(id, version))
}

// DashboardNotes lists every note on a dashboard.
func (a *App) DashboardNotes(id string) ([]dashboard.Note, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardNotes(id))
}

// AddDashboardNote leaves a note on a tile.
func (a *App) AddDashboardNote(id string, n dashboard.Note) (dashboard.Note, error) {
	if err := gate(features.Dashboards); err != nil {
		return dashboard.Note{}, err
	}
	return ok(a.hub.AddDashboardNote(id, n))
}

// RemoveDashboardNote takes a note away.
func (a *App) RemoveDashboardNote(id, noteID string) error {
	if err := gate(features.Dashboards); err != nil {
		return err
	}
	return a.hub.RemoveDashboardNote(id, noteID)
}

// DashboardPins is what Home shows: pinned tiles and pages with their data.
func (a *App) DashboardPins() ([]core.PinView, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardPins())
}

// PinDashboard pins a tile, or a whole page, to Home.
func (a *App) PinDashboard(p core.Pin) error {
	if err := gate(features.Dashboards); err != nil {
		return err
	}
	return a.hub.PinDashboard(p)
}

// UnpinDashboard takes a pin off Home.
func (a *App) UnpinDashboard(p core.Pin) error {
	if err := gate(features.Dashboards); err != nil {
		return err
	}
	return a.hub.UnpinDashboard(p)
}

// DashboardChatflow makes the Chatflow behind "Ask about it" and returns
// its id.
func (a *App) DashboardChatflow(id string) (string, error) {
	if err := gate(features.Dashboards); err != nil {
		return "", err
	}
	return ok(a.hub.DashboardChatflow(id))
}

// DescribeDashboard has the AI draft a dashboard from a description and
// saves it as a new one.
func (a *App) DescribeDashboard(prompt string) (core.DashboardDraft, error) {
	if err := gate(features.Dashboards); err != nil {
		return core.DashboardDraft{}, err
	}
	return ok(a.hub.DescribeDashboard(prompt))
}

// DashboardFromFlow makes a dashboard for the datasets a flow's steps
// publish (no AI) and returns it.
func (a *App) DashboardFromFlow(flowID string) (*dashboard.Dashboard, error) {
	if err := gate(features.Dashboards); err != nil {
		return nil, err
	}
	return ok(a.hub.DashboardFromFlow(flowID))
}
