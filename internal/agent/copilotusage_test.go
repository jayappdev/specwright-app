package agent

import (
	"database/sql"
	"path/filepath"
	"testing"

	"workflowstudio/internal/sqlitex"
)

// The latest recorded multiplier of each model, from Copilot's store.
func TestCopilotMultipliers(t *testing.T) {
	p := filepath.Join(t.TempDir(), "session-store.db")
	db, err := sql.Open("sqlite", sqlitex.DSN(p, ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE assistant_usage_events (id INTEGER PRIMARY KEY AUTOINCREMENT, model TEXT NOT NULL, request_multiplier REAL)`,
		`INSERT INTO assistant_usage_events (model, request_multiplier) VALUES ('m1', 1), ('m2', 0.33), ('m1', 3), ('m3', NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	got := readCopilotMultipliers(p)
	if len(got) != 2 || got["m1"] != 3 || got["m2"] != 0.33 {
		t.Fatal(got)
	}
	if len(readCopilotMultipliers(filepath.Join(t.TempDir(), "none.db"))) != 0 {
		t.Fatal("no store: none")
	}
}
