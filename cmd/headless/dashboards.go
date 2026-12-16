package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"workflowstudio/internal/core"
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

// snapshot writes a dashboard as one static HTML file (or to stdout).
func snapshot(h *core.Hub, ref, out string, stdout io.Writer) int {
	id := ref
	if list, err := h.Dashboards(); err == nil {
		for _, s := range list {
			if strings.EqualFold(s.Name, ref) {
				id = s.ID
			}
		}
	}
	html, err := h.SnapshotHTML(id)
	if err != nil {
		return fail(err)
	}
	if out == "-" {
		_, _ = io.WriteString(stdout, html)
		return 0
	}
	if out == "" {
		out = id + ".html"
	}
	if err := os.WriteFile(out, []byte(html), 0o644); err != nil {
		return fail(err)
	}
	fmt.Fprintln(stdout, "Wrote", out)
	return 0
}
