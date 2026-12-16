package core

import (
	"time"

	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/textutil"
)

// followVersions points each flow a dashboard reads at the version of it
// with the newest data, for this read only (nothing is saved).
//
// A flow that Ask AI fixes, or the designer improves, is saved as a new
// version beside the original ("… (v2)"), and the original stays as it
// was. A dashboard made from the original would otherwise go on showing
// the original's last, failed, run while the fixed version's results sit
// unused. Data wins over a newer failed attempt, so a version that only
// failed does not hide another's good results; with no data in any
// version, the newest attempt decides, so its failure is what is shown.
func followVersions(root string, d *dashboard.Dashboard) {
	if d == nil {
		return
	}
	list, err := flow.List(root)
	if err != nil {
		return
	}
	family := map[string]string{}
	members := map[string][]string{}
	for _, s := range list {
		fam := textutil.FirstNonEmpty(s.Parent, s.ID)
		family[s.ID] = fam
		members[fam] = append(members[fam], s.ID)
	}
	read := map[string][]string{} // flow → the datasets the dashboard reads from it
	for _, b := range d.Datasets() {
		read[b.Flow] = append(read[b.Flow], b.Dataset)
	}
	to := map[string]string{}
	for id, names := range read {
		fam, ok := family[id]
		if !ok || len(members[fam]) < 2 {
			continue
		}
		best := id
		bestData, bestTry := newestResults(root, id, names)
		for _, m := range members[fam] {
			data, try := newestResults(root, m, names)
			if data.After(bestData) || (bestData.IsZero() && data.IsZero() && try.After(bestTry)) {
				best, bestData, bestTry = m, data, try
			}
		}
		if best != id {
			to[id] = best
		}
	}
	if len(to) == 0 {
		return
	}
	sw := func(id string) string {
		if n, ok := to[id]; ok {
			return n
		}
		return id
	}
	for pi := range d.Pages {
		for ti := range d.Pages[pi].Tiles {
			t := &d.Pages[pi].Tiles[ti]
			if t.Data != nil {
				b := *t.Data
				b.Flow = sw(b.Flow)
				t.Data = &b
			}
			if len(t.Flows) > 0 {
				ids := make([]string, len(t.Flows))
				for i, id := range t.Flows {
					ids[i] = sw(id)
				}
				t.Flows = ids
			}
		}
	}
	for fi := range d.Filters {
		ins := make([]dashboard.FilterInput, len(d.Filters[fi].Inputs))
		for i, in := range d.Filters[fi].Inputs {
			in.Flow = sw(in.Flow)
			ins[i] = in
		}
		d.Filters[fi].Inputs = ins
	}
}

// newestResults: when a flow last gave one of the datasets (data), and
// when it last tried to (try, good or not).
func newestResults(root, flowID string, names []string) (data, try time.Time) {
	for _, n := range names {
		if r := dashboard.Latest(root, flowID, n); r != nil && r.At.After(data) {
			data = r.At
		}
		if a := dashboard.LastAttempt(root, flowID, n); a != nil && a.At.After(try) {
			try = a.At
		}
	}
	return data, try
}

// loadDashboardForReading loads a dashboard to show, check or run, with
// its flows' newest versions followed (followVersions). Never save what it
// returns: the switch is for reading only.
func loadDashboardForReading(root, id string) (*dashboard.Dashboard, error) {
	d, err := dashboard.Load(root, id)
	if err == nil {
		followVersions(root, d)
	}
	return d, err
}
