package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workflowstudio/internal/core"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/textutil"
)

// listDashboards prints each dashboard and the datasets its tiles read,
// with how old their newest data is.
func listDashboards(h *core.Hub, w io.Writer) int {
	list, err := h.Dashboards()
	if err != nil {
		return fail(err)
	}
	if len(list) == 0 {
		fmt.Fprintln(w, "No dashboards yet.")
	}
	sets, _ := h.Datasets()
	for _, s := range list {
		fmt.Fprintf(w, "%-24s %s (%d pages, %d tiles)\n", s.ID, s.Name, s.Pages, s.Tiles)
		d, err := h.LoadDashboard(s.ID)
		if err != nil {
			continue
		}
		for _, b := range d.Datasets() {
			when := "no data yet"
			for _, ds := range sets {
				if ds.Flow == b.Flow && ds.Name == b.Dataset && !ds.At.IsZero() {
					when = "newest " + ds.At.Local().Format("Mon Jan 2 15:04")
				}
			}
			fmt.Fprintf(w, "  %s/%s   %s\n", b.Flow, b.Dataset, when)
		}
	}
	return 0
}

// dashboardID finds a dashboard by its id or name.
func dashboardID(h *core.Hub, ref string) string {
	if list, err := h.Dashboards(); err == nil {
		for _, s := range list {
			if strings.EqualFold(s.Name, ref) {
				return s.ID
			}
		}
	}
	return ref
}

// refresh reads a dashboard's data again and prints each tile in one line;
// with run, it first runs the dashboard's flows and waits for them.
func refresh(ctx context.Context, h *core.Hub, ref string, run bool, w io.Writer) int {
	id := dashboardID(h, ref)
	d, err := h.LoadDashboard(id)
	if err != nil {
		return fail(err)
	}
	code := 0
	if run {
		plan, _ := h.DashboardRunPlan(id, "", "", dashboard.Scope{})
		fmt.Fprintln(w, plan.Say)
		for _, f := range plan.Flows {
			if f.Skip != "" {
				fmt.Fprintf(w, "  %s: not run, %s\n", f.Name, f.Skip)
			}
		}
		started, err := h.DashboardRunAgain(id, "", "", nil)
		if err != nil {
			return fail(err)
		}
		if started.ID != "" {
			fmt.Fprintf(w, "  Run %s\n", started.ID)
		}
		for _, r := range started.Runs {
			for {
				st, err := h.FlowRun(r)
				if err != nil || (st.Status != "running" && st.Status != "review" && st.Status != "scheduled") {
					if err == nil {
						fmt.Fprintf(w, "  %s: %s\n", st.FlowName, st.Status)
						if st.Status != "done" {
							code = 2
						}
					}
					break
				}
				select {
				case <-ctx.Done():
					return 2
				case <-time.After(300 * time.Millisecond):
				}
			}
		}
	}
	for _, p := range d.Pages {
		v, err := h.DashboardView(id, p.ID, dashboard.Scope{})
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(w, "%s › %s\n", d.Name, p.Title)
		for _, t := range v.Page.Tiles {
			what := t.Value
			switch {
			case t.Table != nil:
				what = fmt.Sprintf("%d rows", t.Table.Total)
			case len(t.Points) > 0:
				what = fmt.Sprintf("%d points", len(t.Points))
			case t.Type == "text":
				what = textutil.Clip(strings.Join(strings.Fields(t.Text), " "), 60)
			}
			line := fmt.Sprintf("  %-24s %s", textutil.FirstNonEmpty(t.Title, t.FlowName, t.Type), what)
			if t.Ago != "" {
				line += "  (" + t.Ago + ")"
			}
			if t.Note != "" {
				line += "  ! " + t.Note
			}
			fmt.Fprintln(w, line)
		}
	}
	return code
}

// snapshot writes a dashboard as one file (or to stdout): HTML, or a PDF
// or PNG when out ends in .pdf or .png.
func snapshot(h *core.Hub, ref, out string, stdout io.Writer) int {
	id := dashboardID(h, ref)
	format := "html"
	if ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(out), ".")); ext == "pdf" || ext == "png" {
		format = ext
	}
	b, _, err := h.SnapshotBytes(context.Background(), id, core.SnapshotOptions{Format: format})
	if err != nil {
		return fail(err)
	}
	if out == "-" {
		_, _ = stdout.Write(b)
		return 0
	}
	if out == "" {
		out = id + ".html"
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return fail(err)
	}
	fmt.Fprintln(stdout, "Wrote", out)
	return 0
}
