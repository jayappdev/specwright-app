// Package dashboard is dashboards and the datasets they show. A flow step
// that publishes a dataset (flow.Publish) leaves one Record per run that
// gave a usable result, and one Attempt for every run, good or not, so a
// dashboard can show the last good data and say why it is not newer.
//
// Everything lives in the project's Flow Studio folder:
//
//	datasets/<flow>/<name>/<run>.json   the results kept (Keep of them)
//	datasets/<flow>/<name>/attempt.json the last run's outcome
//	dashboards/<id>.json                a dashboard's design
package dashboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
)

// Record is one run's result of a dataset.
type Record struct {
	Flow   string    `json:"flow"`
	Name   string    `json:"name"`
	Step   string    `json:"step"`
	Run    string    `json:"run"`
	At     time.Time `json:"at"`
	Format string    `json:"format"` // rows | value | text
	// Columns and Rows: a rows dataset, as a table (each row's values by
	// column, objects in their own key order)
	Columns []string         `json:"columns,omitempty"`
	Rows    []map[string]any `json:"rows,omitempty"`
	// Value: a value dataset (a number when it reads as one)
	Value any `json:"value,omitempty"`
	// Text: a text dataset
	Text string `json:"text,omitempty"`
	// Inputs: the flow inputs the run had (dashboards filter by them later)
	Inputs map[string]string `json:"inputs,omitempty"`
}

// Attempt is how the last run that should have given a dataset went.
type Attempt struct {
	Run    string    `json:"run"`
	At     time.Time `json:"at"`
	Status string    `json:"status"` // done | failed | skipped | bad-shape | stopped
	Error  string    `json:"error,omitempty"`
	// StepTitle: the publishing step's name, for messages
	StepTitle string `json:"stepTitle,omitempty"`
}

// MaxRows is the most rows a dataset keeps from one result.
const MaxRows = 100_000

func datasetDir(root, flowID, name string) string {
	return apphome.ProjectDir(root, "datasets", flowID, name)
}

func okIDs(flowID, name string) error {
	if !flow.IDRE.MatchString(flowID) || !flow.DatasetNameRE.MatchString(name) {
		return fmt.Errorf("no dataset %s/%s", flowID, name)
	}
	return nil
}

// Build turns a step's output into a dataset record of format; an error
// says why the output does not fit (a rows dataset that is not a list).
func Build(out, format string) (Record, error) {
	r := Record{Format: format}
	switch format {
	case "value":
		s := strings.TrimSpace(out)
		var v any
		if json.Unmarshal([]byte(s), &v) == nil {
			switch x := v.(type) {
			case float64, string, bool:
				r.Value = x
				return r, nil
			case map[string]any: // {"value": 42} or an object with one field
				if len(x) == 1 {
					for _, only := range x {
						r.Value = only
					}
					return r, nil
				}
			}
			return r, errors.New("a value dataset needs one number or word, not a list or an object")
		}
		if f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64); err == nil {
			r.Value = f
		} else {
			if strings.Contains(s, "\n") {
				return r, errors.New("a value dataset needs one number or word, not several lines")
			}
			r.Value = s
		}
		return r, nil
	case "text":
		r.Text = out
		return r, nil
	}
	rows, asText, err := flow.ParseRows(out, "auto")
	if err != nil {
		return r, err
	}
	if asText && len(rows) > 0 && strings.TrimSpace(out) != "" {
		// plain lines: a one-column table, which is what a list of lines is
		r.Columns = []string{"value"}
	}
	if len(rows) > MaxRows {
		rows = rows[:MaxRows]
	}
	seen := map[string]bool{}
	for _, row := range rows {
		m := map[string]any{}
		switch x := row.(type) {
		case *flow.Obj:
			for _, k := range x.Keys {
				if !seen[k] {
					seen[k] = true
					r.Columns = append(r.Columns, k)
				}
				m[k] = plain(x.Vals[k])
			}
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if !seen[k] {
					seen[k] = true
					r.Columns = append(r.Columns, k)
				}
				m[k] = plain(x[k])
			}
		default:
			if !seen["value"] {
				seen["value"] = true
				r.Columns = append(r.Columns, "value")
			}
			m["value"] = plain(x)
		}
		r.Rows = append(r.Rows, m)
	}
	if r.Rows == nil {
		r.Rows = []map[string]any{}
	}
	return r, nil
}

// plain makes a cell a value a table shows: nested lists and objects
// become their JSON.
func plain(v any) any {
	switch x := v.(type) {
	case nil, string, float64, bool, int, int64:
		return x
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// SaveRecord keeps a run's record and drops the oldest beyond keep.
func SaveRecord(root string, r Record, keep int) error {
	if err := okIDs(r.Flow, r.Name); err != nil {
		return err
	}
	if !flow.IDRE.MatchString(safeRun(r.Run)) {
		return fmt.Errorf("bad run id %q", r.Run)
	}
	dir := datasetDir(root, r.Flow, r.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := fsutil.WriteJSON(filepath.Join(dir, safeRun(r.Run)+".json"), r, 0o644); err != nil {
		return err
	}
	recs := recordFiles(dir)
	for len(recs) > max(1, keep) {
		_ = os.Remove(filepath.Join(dir, recs[0].name))
		recs = recs[1:]
	}
	return nil
}

// SaveAttempt keeps how the last run went.
func SaveAttempt(root, flowID, name string, a Attempt) error {
	if err := okIDs(flowID, name); err != nil {
		return err
	}
	dir := datasetDir(root, flowID, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return fsutil.WriteJSON(filepath.Join(dir, "attempt.json"), a, 0o644)
}

// LastAttempt is how the last run went (nil: never run).
func LastAttempt(root, flowID, name string) *Attempt {
	if okIDs(flowID, name) != nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(datasetDir(root, flowID, name), "attempt.json"))
	if err != nil {
		return nil
	}
	var a Attempt
	if json.Unmarshal(b, &a) != nil {
		return nil
	}
	return &a
}

// safeRun: a run id as a file name (run ids are already plain; this keeps
// it so even if one is not).
func safeRun(id string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(id) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
			b.WriteRune(c)
		} else {
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 60 {
		s = s[len(s)-60:]
	}
	return s
}

type recFile struct {
	name string
	mod  time.Time
}

// recordFiles: the records in dir, oldest first.
func recordFiles(dir string) []recFile {
	ents, _ := os.ReadDir(dir)
	var out []recFile
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == "attempt.json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, recFile{e.Name(), info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].mod.Equal(out[j].mod) {
			return out[i].mod.Before(out[j].mod)
		}
		return out[i].name < out[j].name
	})
	return out
}

// History is up to n of the dataset's records, newest first (n <= 0: all).
func History(root, flowID, name string, n int) []Record {
	if okIDs(flowID, name) != nil {
		return nil
	}
	dir := datasetDir(root, flowID, name)
	files := recordFiles(dir)
	var out []Record
	for i := len(files) - 1; i >= 0 && (n <= 0 || len(out) < n); i-- {
		b, err := os.ReadFile(filepath.Join(dir, files[i].name))
		if err != nil {
			continue
		}
		var r Record
		if json.Unmarshal(b, &r) == nil {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

// Latest is the newest record (nil: none yet).
func Latest(root, flowID, name string) *Record {
	h := History(root, flowID, name, 1)
	if len(h) == 0 {
		return nil
	}
	return &h[0]
}
