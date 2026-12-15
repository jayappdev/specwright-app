package agent

// The multipliers Copilot itself recorded for its models: its CLI keeps
// every model call in its session store (~/.copilot/session-store.db,
// assistant_usage_events.request_multiplier). The cost estimates use the
// latest one of a model this account has run, so the person does not have
// to look it up and type it in Settings. Read only; a store that is
// missing, locked or laid out differently gives none.

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"time"

	"workflowstudio/internal/sqlitex"

	_ "modernc.org/sqlite" // the "sqlite" database/sql driver
)

var (
	cpMultMu   sync.Mutex
	cpMultAt   time.Time
	cpMultPath string
	cpMult     map[string]float64
)

// CopilotMultipliers: model → the multiplier of its latest recorded call
// (read at most once a minute).
func CopilotMultipliers() map[string]float64 {
	return copilotMultipliersIn(filepath.Join(copilotHome(), "session-store.db"))
}

func copilotMultipliersIn(path string) map[string]float64 {
	cpMultMu.Lock()
	defer cpMultMu.Unlock()
	if cpMultPath == path && time.Since(cpMultAt) < time.Minute {
		return cpMult
	}
	cpMultPath, cpMultAt, cpMult = path, time.Now(), readCopilotMultipliers(path)
	return cpMult
}

func readCopilotMultipliers(path string) map[string]float64 {
	out := map[string]float64{}
	if _, err := os.Stat(path); err != nil {
		return out
	}
	db, err := sql.Open("sqlite", sqlitex.DSN(path, "mode=ro&_pragma=busy_timeout(1000)"))
	if err != nil {
		return out
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT model, request_multiplier FROM assistant_usage_events
		WHERE id IN (SELECT max(id) FROM assistant_usage_events WHERE request_multiplier IS NOT NULL GROUP BY model)`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var m string
		var x float64
		if rows.Scan(&m, &x) == nil && m != "" && x >= 0 {
			out[m] = x
		}
	}
	return out
}
