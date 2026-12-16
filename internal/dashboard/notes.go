package dashboard

// Notes: a few words a person leaves on a tile, or on one point of a
// chart ("the outage", "new pricing"). They are kept beside the dashboard,
// not in its design, so restoring a version neither loses nor brings back
// notes, and they can end on a date.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

// Note is a note on a tile.
type Note struct {
	ID   string `json:"id"`
	Tile string `json:"tile"`
	// Point: a chart's label the note is about (a bar, or a run's date on
	// a trend); "": the whole tile
	Point  string    `json:"point,omitempty"`
	Text   string    `json:"text"`
	Author string    `json:"author,omitempty"` // git's user.name when it was written
	At     time.Time `json:"at"`
	// Until: the last day it shows (YYYY-MM-DD); "": until it is removed
	Until string `json:"until,omitempty"`
}

var (
	noteIDRE  = regexp.MustCompile(`^n[0-9]{1,6}$`)
	maxNotes  = 200
	maxNoteLn = 2000
)

func notesPath(root, id string) string {
	return apphome.ProjectDir(root, "dashboards", "notes", id+".json")
}

// LoadNotes reads a dashboard's notes (none when there are none yet).
func LoadNotes(root, id string) []Note {
	var out []Note
	if !dashboardIDRE.MatchString(id) {
		return nil
	}
	if b, err := os.ReadFile(notesPath(root, id)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func saveNotes(root, id string, notes []Note) error {
	p := notesPath(root, id)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsutil.WriteJSON(p, notes, 0o644)
}

// AddNote checks a note and keeps it; it gets its id and time here.
func AddNote(root string, d *Dashboard, n Note, now time.Time) (Note, error) {
	n.Text = strings.TrimSpace(n.Text)
	switch {
	case n.Text == "":
		return n, errors.New("a note needs some words")
	case len(n.Text) > maxNoteLn:
		return n, fmt.Errorf("a note has at most %d characters", maxNoteLn)
	case d.Tile(n.Tile) == nil || d.Tile(n.Tile).ID != n.Tile:
		return n, errors.New("the note is on a tile that is not there")
	}
	if n.Until != "" {
		if _, err := time.Parse("2006-01-02", n.Until); err != nil {
			return n, errors.New("a note ends on a date such as 2027-01-31")
		}
	}
	notes := LoadNotes(root, d.ID)
	if len(notes) >= maxNotes {
		return n, fmt.Errorf("a dashboard has at most %d notes; remove some first", maxNotes)
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("n%d", i)
		if !slices.ContainsFunc(notes, func(x Note) bool { return x.ID == id }) {
			n.ID = id
			break
		}
	}
	n.Point = strings.TrimSpace(n.Point)
	n.At = now
	notes = append(notes, n)
	return n, saveNotes(root, d.ID, notes)
}

// RemoveNote takes a note away.
func RemoveNote(root, id, noteID string) error {
	if !noteIDRE.MatchString(noteID) {
		return errors.New("no such note")
	}
	notes := LoadNotes(root, id)
	i := slices.IndexFunc(notes, func(x Note) bool { return x.ID == noteID })
	if i < 0 {
		return errors.New("no such note")
	}
	return saveNotes(root, id, slices.Delete(notes, i, i+1))
}

// Shown reports whether a note still shows on day now.
func (n Note) Shown(now time.Time) bool {
	return n.Until == "" || n.Until >= now.Format("2006-01-02")
}

// TileNotes are the notes that show now, by tile, oldest first.
func TileNotes(notes []Note, now time.Time) map[string][]Note {
	out := map[string][]Note{}
	for _, n := range notes {
		if n.Shown(now) {
			out[n.Tile] = append(out[n.Tile], n)
		}
	}
	return out
}
