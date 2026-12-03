package chat

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
)

// OpenReadOnly opens an SQLite database file for reading only (the
// query_data tool): nothing is created or changed, and Query keeps its
// SELECT-only rule.
func OpenReadOnly(path string) (*Index, error) {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master`).Scan(&n); err != nil {
		db.Close()
		return nil, errors.New("not an SQLite database: " + err.Error())
	}
	return &Index{db: db}, nil
}

// Table is a table or view and its columns.
type Table struct {
	Name    string   `json:"name"`
	View    bool     `json:"view,omitempty"`
	Columns []Column `json:"columns"`
	Rows    int      `json:"rows"`
}

// Tables lists the database's tables and views (not the index's own).
func (x *Index) Tables(ctx context.Context) ([]Table, error) {
	rows, err := x.db.QueryContext(ctx, `SELECT name, type FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'sw_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var out []Table
	for rows.Next() {
		var t Table
		var kind string
		if err := rows.Scan(&t.Name, &kind); err != nil {
			rows.Close()
			return nil, err
		}
		t.View = kind == "view"
		out = append(out, t)
	}
	rows.Close()
	for i := range out {
		t := &out[i]
		cr, err := x.db.QueryContext(ctx, `SELECT name, type FROM pragma_table_info(?)`, t.Name)
		if err != nil {
			return nil, err
		}
		for cr.Next() {
			var c Column
			if err := cr.Scan(&c.Name, &c.Type); err == nil {
				c.Type = strings.ToUpper(c.Type)
				t.Columns = append(t.Columns, c)
			}
		}
		cr.Close()
		_ = x.db.QueryRowContext(ctx, `SELECT count(*) FROM `+quoteIdent(t.Name)).Scan(&t.Rows)
	}
	return out, nil
}
