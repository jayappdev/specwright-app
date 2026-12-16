package core

// Dashboard alerts: rules on tiles' data, checked when a run that feeds
// the tile has saved its datasets (and, for "is older than", once an hour
// by the scheduler). An alert fires once, tells you (held through the
// dashboard's quiet hours) and can start a flow with an "alert" trigger;
// it stays quiet until the data is back to normal. Snooze and Acknowledge
// are on the dashboard's Alerts list.

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/fsutil"
	"workflowstudio/internal/textutil"
)

// alertMu keeps alert state files from being written by two checks at once.
var alertMu sync.Mutex

// alertSweeps: when each project's alerts were last checked by the clock.
var alertSweeps sync.Map

// alertSweepEvery is how often the clock checks "is older than" alerts.
var alertSweepEvery = time.Hour

func alertStatePath(root, id string) string {
	return apphome.ProjectDir(root, "dashboards", "alerts", id+".json")
}

func loadAlertStates(root, id string) map[string]*dashboard.AlertState {
	out := map[string]*dashboard.AlertState{}
	if b, err := os.ReadFile(alertStatePath(root, id)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func saveAlertStates(root, id string, s map[string]*dashboard.AlertState) {
	b, _ := json.MarshalIndent(s, "", "  ")
	p := alertStatePath(root, id)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
		err = fsutil.WriteFileAtomic(p, b, 0o644)
		if err != nil {
			slog.Warn("dashboard alerts: state not saved", "dashboard", id, "err", err)
		}
	}
}

// checkAlertsFor checks the alerts on tiles that read flowID's datasets,
// after a run of it (runID) has saved them.
func (h *Hub) checkAlertsFor(root, flowID, runID string) {
	h.sweepAlerts(root, func(d *dashboard.Dashboard, a dashboard.Alert, t *dashboard.Tile) (string, bool) {
		return runID, t.Data.Flow == flowID
	})
}

// checkAlertsByClock checks the "is older than" alerts, and sends the
// notifications quiet hours held, at most once an hour.
func (h *Hub) checkAlertsByClock(root string) {
	now := triggerNow()
	if last, ok := alertSweeps.Load(root); ok && now.Sub(last.(time.Time)) < alertSweepEvery {
		return
	}
	alertSweeps.Store(root, now)
	h.sweepAlerts(root, func(d *dashboard.Dashboard, a dashboard.Alert, t *dashboard.Tile) (string, bool) {
		return "", a.When == "older"
	})
}

// sweepAlerts checks each alert pick chooses (giving the run its data
// came from), fires those that now hold, and sends held notifications
// whose quiet hours are over.
func (h *Hub) sweepAlerts(root string, pick func(*dashboard.Dashboard, dashboard.Alert, *dashboard.Tile) (string, bool)) {
	list, err := dashboard.List(root)
	if err != nil {
		return
	}
	now := triggerNow()
	for _, sum := range list {
		d, err := loadDashboardForReading(root, sum.ID)
		if err != nil || len(d.Alerts) == 0 {
			continue
		}
		alertMu.Lock()
		states := loadAlertStates(root, d.ID)
		changed := false
		for _, a := range d.Alerts {
			t := d.Tile(a.Tile)
			if t == nil || t.ID != a.Tile || t.Data == nil {
				continue
			}
			st := states[a.ID]
			if st == nil {
				st = &dashboard.AlertState{}
				states[a.ID] = st
			}
			if st.Held && !d.QuietHours.Quiet(now) && st.Firing {
				st.Held = false
				h.alertNotify(d, a, st.Text)
				changed = true
			}
			run, ok := pick(d, a, t)
			if !ok {
				continue
			}
			hist := dashboard.History(root, t.Data.Flow, t.Data.Dataset, 2)
			if run == "" && len(hist) > 0 {
				run = hist[0].Run
			}
			f := dashboard.Evaluate(a, *t, hist, now)
			if st.Step(a, f, run, now) {
				h.fireAlert(d, a, st, now)
			}
			changed = true
		}
		if changed {
			saveAlertStates(root, d.ID, states)
		}
		alertMu.Unlock()
		if changed {
			h.publishDashboard(d.ID)
		}
	}
}

// fireAlert does what an alert says when it fires: tell you (unless
// snoozed; held in quiet hours) and start its flow (unless snoozed).
func (h *Hub) fireAlert(d *dashboard.Dashboard, a dashboard.Alert, st *dashboard.AlertState, now time.Time) {
	if now.Before(st.Snoozed) {
		st.Log(now, "snoozed", "Snoozed: nothing sent.")
		return
	}
	if a.Notify {
		if d.QuietHours.Quiet(now) {
			st.Held = true
			st.Log(now, "held", "Held for quiet hours.")
		} else {
			h.alertNotify(d, a, st.Text)
		}
	}
	if a.Flow == "" {
		return
	}
	t := d.Tile(a.Tile)
	vals := map[string]string{"text": st.Text, "value": st.Value, "tile": textutil.FirstNonEmpty(t.Title, t.ID), "dashboard": d.Name, "severity": a.Severity}
	in := map[string]string{}
	for k, tpl := range a.Inputs {
		in[k] = dashboard.FillAlert(tpl, vals)
	}
	run, err := h.RunFlow(a.Flow, FlowRunOptions{Inputs: in, Background: true,
		Trigger: &RunTrigger{Kind: "alert", ID: "alert:" + d.ID + "/" + a.ID, Name: d.Name + ": " + alertName(a, t)}})
	if err != nil {
		st.Log(now, "failed", "The flow did not start: "+err.Error())
		slog.Warn("dashboard alert: flow did not start", "dashboard", d.ID, "alert", a.ID, "flow", a.Flow, "err", err)
		return
	}
	st.Log(now, "flow", "Started "+run.FlowName+" ("+run.ID+").")
}

var severityWord = map[string]string{"note": "ⓘ Note", "warning": "▲ Warning", "critical": "✕ Critical"}

func alertName(a dashboard.Alert, t *dashboard.Tile) string {
	if a.Name != "" {
		return a.Name
	}
	if t != nil && t.Title != "" {
		return t.Title
	}
	return "an alert"
}

func (h *Hub) alertNotify(d *dashboard.Dashboard, a dashboard.Alert, text string) {
	_ = h.desktopNotify(severityWord[a.Severity]+": "+alertName(a, d.Tile(a.Tile)), textutil.Clip(text, 200), "dashboard:"+d.ID)
}

// AlertView is one alert on the dashboard's Alerts list.
type AlertView struct {
	Alert     dashboard.Alert      `json:"alert"`
	TileTitle string               `json:"tileTitle"`
	State     dashboard.AlertState `json:"state"`
	Snoozed   bool                 `json:"snoozed,omitempty"`
}

// DashboardAlerts lists a dashboard's alerts with their state and history.
func (h *Hub) DashboardAlerts(id string) ([]AlertView, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	d, err := loadDashboardForReading(root, id)
	if err != nil {
		return nil, err
	}
	alertMu.Lock()
	states := loadAlertStates(root, id)
	alertMu.Unlock()
	now := time.Now()
	out := []AlertView{}
	for _, a := range d.Alerts {
		v := AlertView{Alert: a}
		if t := d.Tile(a.Tile); t != nil {
			v.TileTitle = textutil.FirstNonEmpty(t.Title, t.ID)
		}
		if st := states[a.ID]; st != nil {
			v.State, v.Snoozed = *st, now.Before(st.Snoozed)
		}
		out = append(out, v)
	}
	return out, nil
}

// SnoozeDashboardAlert keeps an alert from telling you or starting its
// flow for a while (minutes; 0 ends a snooze).
func (h *Hub) SnoozeDashboardAlert(id, alertID string, minutes int) error {
	return h.changeAlert(id, alertID, func(st *dashboard.AlertState, now time.Time) {
		if minutes <= 0 {
			st.Snoozed = time.Time{}
			st.Log(now, "snoozed", "Snooze ended.")
			return
		}
		st.Snoozed = now.Add(time.Duration(min(minutes, 7*24*60)) * time.Minute)
		st.Log(now, "snoozed", "Snoozed until "+st.Snoozed.Format("Mon 15:04")+".")
	})
}

// AckDashboardAlert says you have seen a firing alert.
func (h *Hub) AckDashboardAlert(id, alertID string) error {
	return h.changeAlert(id, alertID, func(st *dashboard.AlertState, now time.Time) {
		if st.Firing && !st.Acked {
			st.Acked = true
			st.Log(now, "acknowledged", "Acknowledged.")
		}
	})
}

func (h *Hub) changeAlert(id, alertID string, change func(*dashboard.AlertState, time.Time)) error {
	root, err := h.need()
	if err != nil {
		return err
	}
	d, err := dashboard.Load(root, id)
	if err != nil {
		return err
	}
	found := false
	for _, a := range d.Alerts {
		found = found || a.ID == alertID
	}
	if !found {
		return errors.New("no such alert on this dashboard")
	}
	alertMu.Lock()
	states := loadAlertStates(root, id)
	st := states[alertID]
	if st == nil {
		st = &dashboard.AlertState{}
		states[alertID] = st
	}
	change(st, time.Now())
	saveAlertStates(root, id, states)
	alertMu.Unlock()
	h.publishDashboard(id)
	return nil
}

// tileAlerts is the worst firing alert of each tile, for the page view.
func tileAlerts(root string, d *dashboard.Dashboard) map[string]*dashboard.TileAlert {
	if len(d.Alerts) == 0 {
		return nil
	}
	alertMu.Lock()
	states := loadAlertStates(root, d.ID)
	alertMu.Unlock()
	rank := map[string]int{"note": 1, "warning": 2, "critical": 3}
	now := time.Now()
	out := map[string]*dashboard.TileAlert{}
	for _, a := range d.Alerts {
		st := states[a.ID]
		if st == nil || !st.Firing {
			continue
		}
		if cur := out[a.Tile]; cur == nil || rank[a.Severity] > rank[cur.Severity] {
			out[a.Tile] = &dashboard.TileAlert{Severity: a.Severity, Text: st.Text, Acked: st.Acked, Snoozed: now.Before(st.Snoozed)}
		}
	}
	return out
}

// AlertRef is a dashboard alert that starts a flow (the flow's Triggers
// screen lists them).
type AlertRef struct {
	Dashboard     string `json:"dashboard"`
	DashboardName string `json:"dashboardName"`
	Alert         string `json:"alert"`
	Name          string `json:"name"`
	Severity      string `json:"severity"`
}

// FlowAlertTriggers lists the dashboard alerts that start a flow.
func (h *Hub) FlowAlertTriggers(flowID string) ([]AlertRef, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	list, err := dashboard.List(root)
	if err != nil {
		return nil, err
	}
	out := []AlertRef{}
	for _, s := range list {
		d, err := loadDashboardForReading(root, s.ID)
		if err != nil {
			continue
		}
		for _, a := range d.Alerts {
			if a.Flow == flowID {
				out = append(out, AlertRef{Dashboard: d.ID, DashboardName: d.Name, Alert: a.ID, Name: alertName(a, d.Tile(a.Tile)), Severity: a.Severity})
			}
		}
	}
	return out, nil
}
