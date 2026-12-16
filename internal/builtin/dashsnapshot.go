package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"workflowstudio/internal/fsutil"
)

// SnapshotArgs is what dashboard_snapshot asks the app for.
type SnapshotArgs struct {
	Dashboard string   // its id or name
	Format    string   // html | pdf | png
	Pages     []string // page ids or titles; none: every page
	// Filters: filter id or label → a value (text) or values (a list)
	Filters map[string]any
	Dark    bool
}

// SnapshotResult is the file the app made.
type SnapshotResult struct {
	Data []byte
	Ext  string // html, pdf or png
	Name string // the dashboard's id, for the file's name
}

// dashboardSnapshot saves a picture of one of the project's dashboards
// (Flow Studio's Dashboards screen) in the workspace, so a scheduled flow
// can send it on.
func dashboardSnapshot(ctx context.Context, b *Box, a args) (string, error) {
	if b.snapshot == nil {
		return "", errors.New("dashboard snapshots are not available here")
	}
	ref, err := a.need("dashboard")
	if err != nil {
		return "", err
	}
	format := strings.ToLower(strings.TrimSpace(a.str("format")))
	if format == "" {
		format = "pdf"
	}
	sa := SnapshotArgs{Dashboard: strings.TrimSpace(ref), Format: format, Dark: a.flag("dark")}
	switch v := a["pages"].(type) {
	case nil:
	case []any:
		for _, p := range v {
			sa.Pages = append(sa.Pages, strings.TrimSpace(fmt.Sprint(p)))
		}
	default: // "Summary, Floor 2"
		for _, p := range strings.Split(fmt.Sprint(v), ",") {
			if p = strings.TrimSpace(p); p != "" {
				sa.Pages = append(sa.Pages, p)
			}
		}
	}
	if sa.Filters, err = filterArg(a); err != nil {
		return "", err
	}
	res, err := b.snapshot(ctx, sa)
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(a.str("path"))
	if path == "" {
		path = "out/dashboards/" + unsafeName.ReplaceAllString(res.Name, "-") + "-" + shotNow().Format("20060102-150405") + "." + res.Ext
	} else if filepath.Ext(path) == "" {
		path += "." + res.Ext
	}
	if !strings.EqualFold(strings.TrimPrefix(filepath.Ext(path), "."), res.Ext) {
		return "", fmt.Errorf("path must end in .%s, not %q", res.Ext, path)
	}
	abs, rel, err := b.resolve(path)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomic(abs, res.Data, 0o644); err != nil {
		return "", err
	}
	if a.str("output") == "json" {
		data, _ := json.Marshal(map[string]any{"path": rel, "bytes": len(res.Data), "format": res.Ext})
		return string(data), nil
	}
	return fmt.Sprintf("Saved %s (%d KB).", rel, (len(res.Data)+1023)/1024), nil
}

// DataArgs is what dashboard_data asks the app for.
type DataArgs struct {
	Dashboard string         // its id or name
	Dataset   string         // flow/name, or the name alone
	Filters   map[string]any // as dashboard_snapshot takes them
}

// dashboardData gives a dataset a dashboard reads, narrowed by the
// dashboard's filters: what a dashboard's "Ask about it" chat reads.
func dashboardData(ctx context.Context, b *Box, a args) (string, error) {
	if b.data == nil {
		return "", errors.New("dashboard data is not available here")
	}
	ref, err := a.need("dashboard")
	if err != nil {
		return "", err
	}
	ds, err := a.need("dataset")
	if err != nil {
		return "", err
	}
	filters, err := filterArg(a)
	if err != nil {
		return "", err
	}
	return b.data(ctx, DataArgs{Dashboard: strings.TrimSpace(ref), Dataset: strings.TrimSpace(ds), Filters: filters})
}

// filterArg reads the filters argument: an object, or its JSON text.
func filterArg(a args) (map[string]any, error) {
	var out map[string]any
	switch v := a["filters"].(type) {
	case nil:
	case map[string]any:
		out = v
	case string:
		if strings.TrimSpace(v) != "" {
			if err := json.Unmarshal([]byte(v), &out); err != nil {
				return nil, fmt.Errorf("filters must be an object such as {\"team\": \"Ops\"}: %v", err)
			}
		}
	default:
		return nil, errors.New("filters must be an object such as {\"team\": \"Ops\"}")
	}
	return out, nil
}
