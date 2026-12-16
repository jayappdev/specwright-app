package dashboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"workflowstudio/internal/apphome"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/fsutil"
)

// Dashboard is a saved design: pages of tiles, each tile showing a dataset.
type Dashboard struct {
	Version     int    `json:"version"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Style: a presentation style's name (its colours and typefaces); ""
	// follows the app's theme
	Style string `json:"style,omitempty"`
	Pages []Page `json:"pages"`
	// Refresh: what the dashboard does by itself while it is open
	Refresh *Refresh `json:"refresh,omitempty"`
	// Schedule: when the dashboard runs its flows by itself (in the
	// background, as a flow's schedule trigger does)
	Schedule *Schedule `json:"schedule,omitempty"`
	// Filters: the filter bar, the same on every page (filter.go);
	// FilterBar: top (the default) | left; ApplyByButton: changes wait
	// for Apply (for flows that are slow to query) instead of applying as
	// you change them
	Filters       []Filter `json:"filters,omitempty"`
	FilterBar     string   `json:"filterBar,omitempty"`
	ApplyByButton bool     `json:"applyByButton,omitempty"`
	// Alerts: rules on tiles' data (alert.go); QuietHours hold their
	// notifications
	Alerts     []Alert     `json:"alerts,omitempty"`
	QuietHours *QuietHours `json:"quietHours,omitempty"`
	Updated    time.Time   `json:"updated,omitzero"`
}

// Refresh is what an open dashboard does by itself.
type Refresh struct {
	// RunWhenStale: on open, run the flows of tiles whose data is older
	// than the tile's FreshHours (in the background; reading again is
	// always done)
	RunWhenStale bool `json:"runWhenStale,omitempty"`
	// Every: read again this many minutes apart while it is open (for a
	// wall screen); 0: only when a run starts or ends
	Every int `json:"every,omitempty"`
}

// Schedule runs a dashboard's flows at set times. It is a flow schedule
// (flow.Schedule), so it has the same modes, catch-up and limits.
type Schedule struct {
	Enabled  bool          `json:"enabled"`
	Schedule flow.Schedule `json:"schedule"`
	// CatchUp: a time missed while the app was closed runs once when it
	// is back
	CatchUp bool `json:"catchUp,omitempty"`
	// ForEach: a filter whose typed choices the flows run for, once each
	// ("every Monday, for each team"); "" runs them once with defaults
	ForEach string `json:"forEach,omitempty"`
}

// Trigger is the schedule as a flow trigger, so the scheduler's code (its
// state, next time and catch-up) is the same for both.
func (s Schedule) Trigger() flow.Trigger {
	sc := s.Schedule
	return flow.Trigger{ID: "schedule", Kind: "schedule", Enabled: s.Enabled, Schedule: &sc, CatchUp: s.CatchUp}
}

// Page is one screen of a dashboard, its tiles in reading order.
type Page struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Hidden: not in the tabs; opened by a click that drills down to it
	// (a "Ticket" page opened with ticket = the row's id)
	Hidden bool   `json:"hidden,omitempty"`
	Tiles  []Tile `json:"tiles"`
}

// Tile is one box on a page.
type Tile struct {
	ID    string `json:"id"`
	Type  string `json:"type"` // TileTypes
	Title string `json:"title,omitempty"`
	// W: width in twelfths of the page (3, 4, 6, 8, 12); H: height in rows
	W    int      `json:"w,omitempty"`
	H    int      `json:"h,omitempty"`
	Data *Binding `json:"data,omitempty"`
	// Value: what a stat shows, and a chart's measure: count(), sum(col),
	// avg(col), min(col), max(col), or a column (its first row's value).
	// Empty: a value dataset's value, else count().
	Value string `json:"value,omitempty"`
	// Chart: bar (categories) | column | line | trend (Value over the
	// dataset's past results); By: the column that names each bar
	Chart string `json:"chart,omitempty"`
	By    string `json:"by,omitempty"`
	// Columns: a table's columns (empty: all of them)
	Columns []string `json:"columns,omitempty"`
	// Text: a text tile's markdown, with {{value}}, {{count}}, {{at}}
	// and {{row.<column>}} (the first row); empty: the dataset's text
	Text string `json:"text,omitempty"`
	// Flows: a status tile's flows (empty: those of the page's tiles)
	Flows []string `json:"flows,omitempty"`
	// FreshHours: data older than this says how old it is (0: never)
	FreshHours int `json:"freshHours,omitempty"`
	// Missing: with no new data, keep the last good data with a note
	// (last-good, the default), show the note only (message), or hide the
	// tile (hide)
	Missing string `json:"missing,omitempty"`
	// Empty: what to say when the dataset has no rows
	Empty string `json:"empty,omitempty"`
	// Asset and Layers: a picture tile's picture (one of the dashboard's
	// files) and the data drawn over it (picture.go)
	Asset  string  `json:"asset,omitempty"`
	Layers []Layer `json:"layers,omitempty"`
	// HTML: an html tile's template ({{row.col}}, {{#each}}…{{/each}})
	HTML string `json:"html,omitempty"`
	// Heading and Fields: a card tile's title (a template) and the columns
	// it lists (none: all)
	Heading string   `json:"heading,omitempty"`
	Fields  []string `json:"fields,omitempty"`
	// Rules: a status from the data, the first that holds: a stat's (its
	// row is {value}), a card's, an html tile's {{status.*}}
	Rules []StatusRule `json:"rules,omitempty"`
	// Click: what clicking a bar, a row or the card does (drill.go)
	Click *Click `json:"click,omitempty"`
	// Follow: the tile narrows to the page's selection (a click that
	// selects, on another tile)
	Follow bool `json:"follow,omitempty"`
	// Compare: what a stat's change is against: last (the result before,
	// the default) | week (the newest a week older or more) | first (the
	// oldest kept)
	Compare string `json:"compare,omitempty"`
}

// Binding is the dataset a tile reads.
type Binding struct {
	Flow    string `json:"flow"`
	Dataset string `json:"dataset"`
}

// Tile types, chart kinds and what to do without new data.
var (
	TileTypes     = []string{"stat", "table", "chart", "text", "status", "picture", "html", "card"}
	ChartKinds    = []string{"bar", "column", "line", "trend"}
	CompareModes  = []string{"last", "week", "first"}
	MissingModes  = []string{"last-good", "message", "hide"}
	TileWidths    = []int{3, 4, 6, 8, 12}
	Dir           = apphome.ProjectRel("dashboards")
	errNoName     = errors.New("a dashboard needs a name")
	maxTiles      = 60
	maxPages      = 20
	dashboardIDRE = flow.IDRE
	styleNameRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
)

// Path of a dashboard file.
func Path(root, id string) string { return apphome.ProjectDir(root, "dashboards", id+".json") }

// Summary is a dashboard in a list.
type Summary struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Pages   int       `json:"pages"`
	Tiles   int       `json:"tiles"`
	Updated time.Time `json:"updated"`
}

// List returns the project's dashboards, by name.
func List(root string) ([]Summary, error) {
	ents, err := os.ReadDir(apphome.ProjectDir(root, "dashboards"))
	if errors.Is(err, os.ErrNotExist) {
		return []Summary{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for _, e := range ents {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if e.IsDir() || !ok {
			continue
		}
		d, err := Load(root, id)
		if err != nil {
			continue
		}
		s := Summary{ID: d.ID, Name: d.Name, Pages: len(d.Pages), Updated: d.Updated}
		for _, p := range d.Pages {
			s.Tiles += len(p.Tiles)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// Load reads a dashboard.
func Load(root, id string) (*Dashboard, error) {
	if !dashboardIDRE.MatchString(id) {
		return nil, fmt.Errorf("no dashboard %q", id)
	}
	b, err := os.ReadFile(Path(root, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no dashboard %q", id)
	}
	if err != nil {
		return nil, err
	}
	var d Dashboard
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("dashboard %s is not readable: %v", id, err)
	}
	if d.ID == "" {
		d.ID = id
	}
	d.Normalize()
	return &d, nil
}

// New is an empty dashboard with one page, under an id not yet used.
func New(root, name string) (*Dashboard, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errNoName
	}
	base := flow.Slug(name)
	if base == "" {
		base = "dashboard"
	}
	id := base
	for i := 2; ; i++ {
		if _, err := os.Stat(Path(root, id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
	d := &Dashboard{Version: 1, ID: id, Name: name, Pages: []Page{{ID: "p1", Title: "Overview", Tiles: []Tile{}}}}
	return d, Save(root, d)
}

// Save checks and stores a dashboard.
func Save(root string, d *Dashboard) error {
	d.Normalize()
	if issues := Check(d); len(issues) > 0 {
		return errors.New(strings.Join(issues, " "))
	}
	d.Version = 1
	d.Updated = time.Now()
	if err := os.MkdirAll(filepath.Dir(Path(root, d.ID)), 0o755); err != nil {
		return err
	}
	return fsutil.WriteJSON(Path(root, d.ID), d, 0o644)
}

// Delete removes a dashboard.
func Delete(root, id string) error {
	if !dashboardIDRE.MatchString(id) {
		return fmt.Errorf("no dashboard %q", id)
	}
	err := os.Remove(Path(root, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Normalize fills defaults: sizes, ids, a first page.
func (d *Dashboard) Normalize() {
	d.Name = strings.TrimSpace(d.Name)
	if len(d.Pages) == 0 {
		d.Pages = []Page{{ID: "p1", Title: "Overview"}}
	}
	pageIDs := map[string]bool{}
	for i := range d.Pages {
		p := &d.Pages[i]
		if p.ID == "" || pageIDs[p.ID] {
			p.ID = freeID("p", pageIDs)
		}
		pageIDs[p.ID] = true
		if strings.TrimSpace(p.Title) == "" {
			p.Title = fmt.Sprintf("Page %d", i+1)
		}
		if p.Tiles == nil {
			p.Tiles = []Tile{}
		}
	}
	tileIDs := map[string]bool{}
	for i := range d.Pages {
		for j := range d.Pages[i].Tiles {
			t := &d.Pages[i].Tiles[j]
			if t.ID == "" || tileIDs[t.ID] {
				t.ID = freeID("t", tileIDs)
			}
			tileIDs[t.ID] = true
			if !slices.Contains(TileWidths, t.W) {
				t.W = defaultWidth(t.Type)
			}
			t.H = min(max(t.H, 1), 8)
			if t.Type == "chart" && t.Chart == "" {
				t.Chart = "bar"
			}
			layerIDs := map[string]bool{}
			for k := range t.Layers {
				if t.Layers[k].ID == "" || layerIDs[t.Layers[k].ID] {
					t.Layers[k].ID = freeID("l", layerIDs)
				}
				layerIDs[t.Layers[k].ID] = true
			}
		}
	}
}

func defaultWidth(typ string) int {
	switch typ {
	case "stat":
		return 3
	case "status", "card":
		return 4
	case "picture":
		return 8
	}
	return 6
}

func freeID(prefix string, used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("%s%d", prefix, i)
		if !used[id] {
			return id
		}
	}
}

// Check lists what is wrong with a dashboard, in words for the person.
func Check(d *Dashboard) []string {
	var out []string
	if !dashboardIDRE.MatchString(d.ID) {
		out = append(out, fmt.Sprintf("The id %q is not usable as a file name.", d.ID))
	}
	if d.Name == "" {
		out = append(out, "A dashboard needs a name.")
	}
	if d.Style != "" && !styleNameRE.MatchString(d.Style) {
		out = append(out, fmt.Sprintf("%q is not a style's name.", d.Style))
	}
	if d.Refresh != nil && (d.Refresh.Every < 0 || d.Refresh.Every > 1440) {
		out = append(out, "Read again every 1 to 1,440 minutes (0: only when a run starts or ends).")
	}
	if d.Schedule != nil && d.Schedule.Enabled {
		if msg := d.Schedule.Schedule.Check(); msg != "" {
			out = append(out, "The schedule: "+msg)
		}
	}
	out = append(out, checkFilters(d)...)
	out = append(out, checkAlerts(d)...)
	if d.FilterBar != "" && d.FilterBar != "top" && d.FilterBar != "left" {
		out = append(out, "The filter bar goes at the top or on the left.")
	}
	if d.Schedule != nil && d.Schedule.ForEach != "" && !slices.ContainsFunc(d.Filters, func(f Filter) bool {
		return f.ID == d.Schedule.ForEach && len(f.Choices) > 0 && len(f.Inputs) > 0
	}) {
		out = append(out, "The schedule runs for each choice of a filter that has typed choices and fills a flow input.")
	}
	if len(d.Pages) > 0 && !slices.ContainsFunc(d.Pages, func(p Page) bool { return !p.Hidden }) {
		out = append(out, "At least one page is shown in the tabs.")
	}
	if len(d.Pages) > maxPages {
		out = append(out, fmt.Sprintf("A dashboard has at most %d pages.", maxPages))
	}
	for _, p := range d.Pages {
		if len(p.Tiles) > maxTiles {
			out = append(out, fmt.Sprintf("The page %q has more than %d tiles.", p.Title, maxTiles))
		}
		for _, t := range p.Tiles {
			name := t.Title
			if name == "" {
				name = t.Type + " tile"
			}
			if !slices.Contains(TileTypes, t.Type) {
				out = append(out, fmt.Sprintf("%q is not a kind of tile.", t.Type))
				continue
			}
			if t.Type != "status" && t.Data != nil && (!flow.IDRE.MatchString(t.Data.Flow) || !flow.DatasetNameRE.MatchString(t.Data.Dataset)) {
				out = append(out, fmt.Sprintf("The tile %q reads a dataset that is not named properly.", name))
			}
			if t.Type == "chart" && !slices.Contains(ChartKinds, t.Chart) {
				out = append(out, fmt.Sprintf("The tile %q: %q is not a kind of chart.", name, t.Chart))
			}
			if t.Missing != "" && !slices.Contains(MissingModes, t.Missing) {
				out = append(out, fmt.Sprintf("The tile %q: %q is not a choice for missing data.", name, t.Missing))
			}
			if _, _, err := parseMeasure(t.Value); err != nil {
				out = append(out, fmt.Sprintf("The tile %q: %v.", name, err))
			}
			for _, r := range t.Rules {
				if _, err := ParseExpr(r.When); err != nil {
					out = append(out, fmt.Sprintf("The tile %q: %v.", name, err))
				}
				if !slices.Contains(Statuses, r.Status) {
					out = append(out, fmt.Sprintf("The tile %q: %q is not a status (good, info, warning, serious, critical).", name, r.Status))
				}
			}
			if t.Type == "picture" && t.Asset != "" && (!assetNameRE.MatchString(t.Asset) || AssetKind(t.Asset) != "picture") {
				out = append(out, fmt.Sprintf("The tile %q: %q is not one of the dashboard's pictures.", name, t.Asset))
			}
			if len(t.Layers) > 40 {
				out = append(out, fmt.Sprintf("The tile %q has more than 40 layers.", name))
			}
			for _, l := range t.Layers {
				if !slices.Contains(LayerKinds, l.Kind) {
					out = append(out, fmt.Sprintf("The tile %q: %q is not a kind of layer.", name, l.Kind))
				}
				if _, err := ParseExpr(l.When); err != nil {
					out = append(out, fmt.Sprintf("The tile %q, layer %q: %v.", name, textOr(l.Name, l.Kind), err))
				}
				for _, r := range l.Rules {
					if _, err := ParseExpr(r.When); err != nil {
						out = append(out, fmt.Sprintf("The tile %q, layer %q: %v.", name, textOr(l.Name, l.Kind), err))
					}
					if !slices.Contains(Statuses, r.Status) {
						out = append(out, fmt.Sprintf("The tile %q, layer %q: %q is not a status.", name, textOr(l.Name, l.Kind), r.Status))
					}
				}
			}
			if t.Click != nil {
				if msg := checkClick(d, *t.Click); msg != "" {
					out = append(out, fmt.Sprintf("The tile %q: %s", name, msg))
				}
			}
			for _, l := range t.Layers {
				if l.Click != nil {
					if msg := checkClick(d, *l.Click); msg != "" {
						out = append(out, fmt.Sprintf("The tile %q, layer %q: %s", name, textOr(l.Name, l.Kind), msg))
					}
				}
			}
			if t.Compare != "" && !slices.Contains(CompareModes, t.Compare) {
				out = append(out, fmt.Sprintf("The tile %q: %q is not something to compare with.", name, t.Compare))
			}
			for _, f := range t.Flows {
				if !flow.IDRE.MatchString(f) {
					out = append(out, fmt.Sprintf("The tile %q names a flow %q that cannot exist.", name, f))
				}
			}
		}
	}
	return out
}

// ClickFlows lists the flows a dashboard's clicks run.
func (d *Dashboard) ClickFlows() []string {
	var out []string
	add := func(c *Click) {
		if c != nil && c.Do == "run" && !slices.Contains(out, c.Flow) {
			out = append(out, c.Flow)
		}
	}
	for _, p := range d.Pages {
		for _, t := range p.Tiles {
			add(t.Click)
			for _, l := range t.Layers {
				add(l.Click)
			}
		}
	}
	return out
}

// Datasets lists the datasets a dashboard reads (flow/name), once each.
func (d *Dashboard) Datasets() []Binding {
	var out []Binding
	for _, p := range d.Pages {
		for _, t := range p.Tiles {
			if t.Data != nil && !slices.Contains(out, *t.Data) {
				out = append(out, *t.Data)
			}
		}
	}
	return out
}

// Flows lists the flows whose datasets a dashboard's tiles read, once
// each: of one tile, of one page, or (both "") of every page.
func (d *Dashboard) Flows(page, tile string) []string {
	var out []string
	for _, p := range d.Pages {
		if page != "" && p.ID != page {
			continue
		}
		for _, t := range p.Tiles {
			if tile != "" && t.ID != tile {
				continue
			}
			if t.Data != nil && !slices.Contains(out, t.Data.Flow) {
				out = append(out, t.Data.Flow)
			}
		}
	}
	return out
}

// Page returns the page with id (the first when id is "" or unknown).
func (d *Dashboard) Page(id string) *Page {
	for i := range d.Pages {
		if d.Pages[i].ID == id {
			return &d.Pages[i]
		}
	}
	// else the first page in the tabs (a hidden page needs values)
	for i := range d.Pages {
		if !d.Pages[i].Hidden {
			return &d.Pages[i]
		}
	}
	if len(d.Pages) == 0 {
		return nil
	}
	return &d.Pages[0]
}

// Tile finds a tile on any page.
func (d *Dashboard) Tile(id string) *Tile {
	for i := range d.Pages {
		for j := range d.Pages[i].Tiles {
			if d.Pages[i].Tiles[j].ID == id {
				return &d.Pages[i].Tiles[j]
			}
		}
	}
	return nil
}
