package main

// App methods: dashboards and the datasets they show (internal/dashboard,
// internal/core/dashboards.go).

import (
	"workflowstudio/internal/core"
	"workflowstudio/internal/dashboard"
)

// Dashboards lists the project's dashboards.
func (a *App) Dashboards() ([]dashboard.Summary, error) { return ok(a.hub.Dashboards()) }

// LoadDashboard reads a dashboard's design.
func (a *App) LoadDashboard(id string) (*dashboard.Dashboard, error) {
	return ok(a.hub.LoadDashboard(id))
}

// NewDashboard makes an empty dashboard.
func (a *App) NewDashboard(name string) (*dashboard.Dashboard, error) {
	return ok(a.hub.NewDashboard(name))
}

// SaveDashboard checks and stores a dashboard's design.
func (a *App) SaveDashboard(d dashboard.Dashboard) (*dashboard.Dashboard, error) {
	return ok(a.hub.SaveDashboard(d))
}

// DeleteDashboard removes a dashboard.
func (a *App) DeleteDashboard(id string) error { return a.hub.DeleteDashboard(id) }

// DashboardView reads one page of a dashboard with its data now.
func (a *App) DashboardView(id, page string) (core.DashboardView, error) {
	return ok(a.hub.DashboardView(id, page))
}

// DashboardRows is one page of a table tile's rows.
func (a *App) DashboardRows(id, tile string, q dashboard.RowQuery) (dashboard.RowPage, error) {
	return ok(a.hub.DashboardRows(id, tile, q))
}

// DashboardSnapshot saves the dashboard as one static HTML file and
// returns its project path.
func (a *App) DashboardSnapshot(id string) (string, error) { return a.hub.DashboardSnapshot(id) }

// Datasets lists the datasets the project's flows publish.
func (a *App) Datasets() ([]core.DatasetInfo, error) { return ok(a.hub.Datasets()) }

// DashboardRunPlan says which flows Run again would start (for a whole
// dashboard, page and tile ""; a page; or a tile) and what it may cost.
func (a *App) DashboardRunPlan(id, page, tile string) (core.DashRunPlan, error) {
	return ok(a.hub.DashboardRunPlan(id, page, tile))
}

// DashboardRunAgain starts those flows in the background and returns the
// runs it started.
func (a *App) DashboardRunAgain(id, page, tile string) ([]string, error) {
	return ok(a.hub.DashboardRunAgain(id, page, tile))
}

// DashboardRunStale runs, in the background, the flows of tiles whose data
// is old, when the dashboard says to as it opens.
func (a *App) DashboardRunStale(id string) ([]string, error) { return ok(a.hub.DashboardRunStale(id)) }
