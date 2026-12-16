package dashboard

// Runs: each time a dashboard runs its flows (Run again, its schedule,
// old data as it opens, a click) is one run with its own id, kept with the
// flow runs it started. A run can be brought into Ask AI, which reads the
// dashboard's data as that run left it.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

// Run is one time a dashboard ran its flows.
type Run struct {
	ID        string    `json:"id"` // dr-20061231-150405-a1b2
	Dashboard string    `json:"dashboard"`
	At        time.Time `json:"at"`
	// Why: what started it ("Run again", "its schedule", "its data was
	// old", "a click"); Page and Tile: what Run again was for ("": all)
	Why   string    `json:"why"`
	Page  string    `json:"page,omitempty"`
	Tile  string    `json:"tile,omitempty"`
	Flows []RunFlow `json:"flows"`
}

// RunFlow is one flow run a dashboard run started.
type RunFlow struct {
	Flow string `json:"flow"`
	Name string `json:"name"`
	Run  string `json:"run"`
}

// maxRuns: the runs kept for each dashboard, the oldest removed first.
const maxRuns = 50

var runIDRE = regexp.MustCompile(`^dr-[0-9]{8}-[0-9]{6}-[0-9a-f]{4}$`)

// ValidRunID says whether id is a dashboard run's id.
func ValidRunID(id string) bool { return runIDRE.MatchString(id) }

// NewRunID makes a run id from its time: sorting the ids sorts the runs.
func NewRunID(now time.Time) string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return "dr-" + now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

func runsDir(root, id string) string {
	return apphome.ProjectDir(root, "dashboards", "runs", id)
}

// SaveRun keeps r, and removes the dashboard's oldest runs past maxRuns.
func SaveRun(root string, r Run) error {
	if !dashboardIDRE.MatchString(r.Dashboard) || !ValidRunID(r.ID) {
		return fmt.Errorf("not a dashboard run: %q %q", r.Dashboard, r.ID)
	}
	dir := runsDir(root, r.Dashboard)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(filepath.Join(dir, r.ID+".json"), b, 0o644); err != nil {
		return err
	}
	ids := runIDs(dir)
	for len(ids) > maxRuns {
		_ = os.Remove(filepath.Join(dir, ids[len(ids)-1]+".json"))
		ids = ids[:len(ids)-1]
	}
	return nil
}

// runIDs are the ids of the runs kept in dir, newest first.
func runIDs(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var ids []string
	for _, e := range ents {
		if id := strings.TrimSuffix(e.Name(), ".json"); ValidRunID(id) {
			ids = append(ids, id)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	return ids
}

// Runs lists a dashboard's runs, newest first.
func Runs(root, id string) []Run {
	if !dashboardIDRE.MatchString(id) {
		return nil
	}
	out := []Run{}
	for _, rid := range runIDs(runsDir(root, id)) {
		if r, err := LoadRun(root, id, rid); err == nil {
			out = append(out, *r)
		}
	}
	return out
}

// LoadRun reads one of a dashboard's runs.
func LoadRun(root, id, runID string) (*Run, error) {
	if !dashboardIDRE.MatchString(id) || !ValidRunID(runID) {
		return nil, fmt.Errorf("no run %q of the dashboard %q", runID, id)
	}
	b, err := os.ReadFile(filepath.Join(runsDir(root, id), runID+".json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no run %s of this dashboard: only the last %d are kept", runID, maxRuns)
		}
		return nil, err
	}
	var r Run
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// RunOf picks, from a dataset's results newest first, the one a dashboard
// run shows: the result one of its flow runs saved, else the newest from
// before it started (what the dashboard showed then). nil: none.
func (r *Run) RunOf(hist []Record) *Record {
	runs := map[string]bool{}
	for _, f := range r.Flows {
		runs[f.Run] = true
	}
	for i := range hist {
		if runs[hist[i].Run] {
			return &hist[i]
		}
	}
	for i := range hist {
		if !hist[i].At.After(r.At) {
			return &hist[i]
		}
	}
	return nil
}
