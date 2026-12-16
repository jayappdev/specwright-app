// The dashboard editor's side panel: the dashboard's name, its pages, the
// tiles of the page shown (add, order, remove), and the chosen tile's
// settings: its dataset, size, what it shows, and what to do when its data
// is missing. It edits a draft; Save checks and stores it.
import { update, toast, errMsg } from "../../store.js";
import { backend } from "../../api/backend.js";
import { TILE_ICON } from "./Tiles.jsx";
import { ScheduleFields } from "../flows/Triggers.jsx";
import { PictureSettings, CardSettings, HtmlSettings, Rules } from "./LayerEditor.jsx";
import { FilterSettings, ClickSettings } from "./FilterEditor.jsx";
import { AlertSettings, QuietHoursSettings } from "./Alerts.jsx";

const TYPES = [
  ["stat", "Stat", "One number, its change and a sparkline"],
  ["table", "Table", "Rows, paged, sortable, searchable"],
  ["chart", "Chart", "Bars by a column, or a line over runs"],
  ["text", "Text", "Markdown with values from the data"],
  ["status", "Status", "Which flows ran, when, and how"],
  ["picture", "Picture", "A picture or SVG with data over it"],
  ["card", "Card", "One row as a card"],
  ["html", "HTML", "Your own HTML, filled from the data"],
];
const CHARTS = [
  ["bar", "Bars (by a column)"],
  ["column", "Columns (by a column)"],
  ["line", "Line (by a column)"],
  ["trend", "Trend (over the last runs)"],
];
const MISSING = [
  ["last-good", "Keep the last good data, with a note"],
  ["message", "Show the note only"],
  ["hide", "Hide the tile"],
];
const WIDTHS = [
  [3, "Quarter"],
  [4, "Third"],
  [6, "Half"],
  [8, "Two thirds"],
  [12, "Full width"],
];

// a tile's binding {flow, dataset} and a listed dataset {flow, name}, as one key
const dsKey = (b) => (b ? b.flow + "/" + b.dataset : "");
const setKey = (x) => x.flow + "/" + x.name;

export function Editor({ ed, page, datasets, view, onSave, onCancel, onChange }) {
  const d = ed.draft,
    p = d.pages.find((x) => x.id === page) || d.pages[0],
    t = p?.tiles.find((x) => x.id === ed.sel);
  const touch = () => {
    ed.dirty = true;
    update();
    onChange?.();
  };
  const addTile = (type) => {
    const used = new Set(d.pages.flatMap((x) => x.tiles.map((y) => y.id)));
    let n = 1;
    while (used.has("t" + n)) n++;
    const first =
      datasets.find((x) => (type === "stat" || type === "text" ? true : x.format === "rows")) || datasets[0];
    const tile = {
      id: "t" + n,
      type,
      title: "",
      w: { stat: 3, status: 4, card: 4, picture: 8 }[type] || 6,
      h: type === "stat" ? 2 : type === "picture" ? 6 : 4,
    };
    if (type !== "status" && first) tile.data = { flow: first.flow, dataset: first.name };
    if (type === "chart") tile.chart = "bar";
    p.tiles.push(tile);
    ed.sel = tile.id;
    touch();
  };
  const move = (by) => {
    const i = p.tiles.indexOf(t),
      j = i + by;
    if (j < 0 || j >= p.tiles.length) return;
    [p.tiles[i], p.tiles[j]] = [p.tiles[j], p.tiles[i]];
    touch();
  };
  const set = (k, v) => {
    if (v === "" || v == null || (Array.isArray(v) && !v.length)) delete t[k];
    else t[k] = v;
    touch();
  };
  const ds = t && datasets.find((x) => setKey(x) === dsKey(t.data));
  const flows = [...new Map(datasets.map((x) => [x.flow, x.flowName])).entries()];
  const cols = ds?.columns || [];
  return (
    <aside className="db-editor" aria-label="Dashboard editor">
      <div className="db-ed-actions">
        <button className="btn primary" onClick={onSave} disabled={ed.saving}>
          {ed.saving ? "Saving…" : "Save"}
        </button>
        <button className="btn secondary" onClick={onCancel}>
          {ed.dirty ? "Discard changes" : "Done"}
        </button>
      </div>
      {ed.error && (
        <p className="db-note error" role="alert">
          {ed.error}
        </p>
      )}
      <label className="field">
        <span>Name</span>
        <input
          value={d.name}
          onChange={(e) => {
            d.name = e.target.value;
            touch();
          }}
        />
      </label>

      <details className="db-ed-settings">
        <summary>Refresh and schedule</summary>
        <label className="field">
          <span>While it is open, read again every (minutes; empty: only when a run starts or ends)</span>
          <input
            type="number"
            min="0"
            max="1440"
            value={d.refresh?.every || ""}
            onChange={(e) => {
              d.refresh = { ...d.refresh, every: Math.max(0, Math.min(1440, +e.target.value || 0)) };
              touch();
            }}
          />
        </label>
        <label className="check">
          <input
            type="checkbox"
            checked={!!d.refresh?.runWhenStale}
            onChange={(e) => {
              d.refresh = { ...d.refresh, runWhenStale: e.target.checked };
              touch();
            }}
          />{" "}
          When it opens, run the flows of tiles whose data is old (tiles with “Say how old after”)
        </label>
        <label className="check">
          <input
            type="checkbox"
            checked={!!d.schedule?.enabled}
            onChange={(e) => {
              d.schedule = d.schedule || { schedule: { mode: "weekly", time: "08:00", days: ["mon"] } };
              d.schedule.enabled = e.target.checked;
              touch();
            }}
          />{" "}
          Run its flows on a schedule, in the background
        </label>
        {d.schedule?.enabled && <ScheduleFields t={d.schedule} onChange={touch} />}
        {d.schedule?.enabled && (d.filters || []).some((f) => f.choices?.length && f.inputs?.length) && (
          <label className="field">
            <span>Run them</span>
            <select
              value={d.schedule.forEach || ""}
              onChange={(e) => {
                d.schedule.forEach = e.target.value || undefined;
                touch();
              }}
            >
              <option value="">Once, with their defaults</option>
              {d.filters
                .filter((f) => f.choices?.length && f.inputs?.length)
                .map((f) => (
                  <option key={f.id} value={f.id}>
                    Once for each {f.label || f.id} ({f.choices.length})
                  </option>
                ))}
            </select>
          </label>
        )}
        <small className="muted">AI steps in those flows cost as usual each time they run.</small>
      </details>

      <LookSettings ed={ed} touch={touch} />
      <FilterSettings d={d} datasets={datasets} touch={touch} />
      {d.alerts?.length > 0 && <QuietHoursSettings draft={d} onChange={touch} />}

      <h4>Pages</h4>
      <div className="db-ed-pages">
        {d.pages.map((x, i) => (
          <div key={x.id} className="db-ed-row">
            <input
              aria-label={"Page " + (i + 1) + " name"}
              value={x.title}
              onChange={(e) => {
                x.title = e.target.value;
                touch();
              }}
            />
            <label className="check" title="Not in the tabs: a click that drills down opens it">
              <input
                type="checkbox"
                checked={!!x.hidden}
                onChange={(e) => {
                  x.hidden = e.target.checked || undefined;
                  touch();
                }}
              />{" "}
              Hidden
            </label>
            <button
              className="link"
              title="Remove this page and its tiles"
              disabled={d.pages.length < 2}
              onClick={() => {
                const gone = new Set(x.tiles.map((y) => y.id));
                d.pages.splice(i, 1);
                if (d.alerts) d.alerts = d.alerts.filter((a) => !gone.has(a.tile));
                touch();
              }}
            >
              Remove
            </button>
          </div>
        ))}
        <button
          className="link"
          onClick={() => {
            const used = new Set(d.pages.map((x) => x.id));
            let n = d.pages.length + 1;
            while (used.has("p" + n)) n++;
            d.pages.push({ id: "p" + n, title: "Page " + (d.pages.length + 1), tiles: [] });
            touch();
          }}
        >
          + Add a page
        </button>
      </div>

      <h4>Add a tile to “{p?.title}”</h4>
      <div className="db-ed-add">
        {TYPES.map(([k, l, hint]) => (
          <button key={k} className="btn secondary" title={hint} onClick={() => addTile(k)}>
            <span aria-hidden="true">{TILE_ICON[k]}</span> {l}
          </button>
        ))}
      </div>
      {!datasets.length && (
        <p className="muted db-ed-hint">
          No flow publishes a dataset yet. In Flows › Designer, open a step and turn on{" "}
          <b>Publish as a dataset</b> in its Advanced settings; its next run gives the tiles their data.
        </p>
      )}

      {!t ? (
        <p className="muted db-ed-hint">Click a tile to change it.</p>
      ) : (
        <div className="db-ed-tile">
          <h4>
            {TILE_ICON[t.type]} {TYPES.find((x) => x[0] === t.type)?.[1]} tile
          </h4>
          <div className="db-ed-row">
            <button className="link" onClick={() => move(-1)} disabled={p.tiles.indexOf(t) === 0}>
              ↑ Earlier
            </button>
            <button
              className="link"
              onClick={() => move(1)}
              disabled={p.tiles.indexOf(t) === p.tiles.length - 1}
            >
              ↓ Later
            </button>
            <button
              className="link danger"
              onClick={() => {
                p.tiles.splice(p.tiles.indexOf(t), 1);
                if (d.alerts) d.alerts = d.alerts.filter((a) => a.tile !== t.id);
                ed.sel = "";
                touch();
              }}
            >
              Remove
            </button>
          </div>
          <label className="field">
            <span>Title</span>
            <input
              value={t.title || ""}
              placeholder="(the dataset's flow)"
              onChange={(e) => set("title", e.target.value)}
            />
          </label>
          {t.type !== "status" && (
            <label className="field">
              <span>Data</span>
              <select
                value={dsKey(t.data)}
                onChange={(e) => {
                  const [flow, dataset] = e.target.value.split("/");
                  set("data", flow ? { flow, dataset } : null);
                }}
              >
                <option value="">Pick a dataset…</option>
                {datasets.map((x) => (
                  <option key={setKey(x)} value={setKey(x)}>
                    {x.flowName} › {x.label || x.stepTitle} (
                    {x.format === "rows" ? (x.at ? x.rows + " rows" : "table") : x.format})
                  </option>
                ))}
                {t.data && !ds && <option value={dsKey(t.data)}>{dsKey(t.data)} (not published now)</option>}
              </select>
              {ds && (
                <small className="muted">
                  {ds.at
                    ? "Newest " +
                      new Date(ds.at).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })
                    : "No data yet"}
                  {ds.columns?.length ? " · columns " + ds.columns.join(", ") : ""}
                  {ds.value ? " · now " + ds.value : ""}
                </small>
              )}
            </label>
          )}
          <div className="db-ed-two">
            <label className="field">
              <span>Width</span>
              <select value={t.w || 6} onChange={(e) => set("w", +e.target.value)}>
                {WIDTHS.map(([v, l]) => (
                  <option key={v} value={v}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Height</span>
              <select value={t.h || 2} onChange={(e) => set("h", +e.target.value)}>
                {[1, 2, 3, 4, 5, 6, 8].map((v) => (
                  <option key={v} value={v}>
                    {v} {v === 1 ? "row" : "rows"}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {t.type === "chart" && (
            <>
              <label className="field">
                <span>Chart</span>
                <select value={t.chart || "bar"} onChange={(e) => set("chart", e.target.value)}>
                  {CHARTS.map(([v, l]) => (
                    <option key={v} value={v}>
                      {l}
                    </option>
                  ))}
                </select>
              </label>
              {t.chart !== "trend" && (
                <label className="field">
                  <span>One bar for each</span>
                  <select value={t.by || ""} onChange={(e) => set("by", e.target.value)}>
                    <option value="">
                      {cols[0] ? cols[0] + " (the first column)" : "(the first column)"}
                    </option>
                    {cols.map((c) => (
                      <option key={c}>{c}</option>
                    ))}
                  </select>
                </label>
              )}
            </>
          )}
          {(t.type === "stat" || t.type === "chart") && (
            <label className="field">
              <span>{t.type === "stat" ? "Shows" : "Measure"}</span>
              <input
                className="mono"
                value={t.value || ""}
                placeholder={ds?.format === "value" ? "(the value)" : "count()"}
                onChange={(e) => set("value", e.target.value)}
              />
              <span className="db-ed-chips">
                {[
                  "count()",
                  ...(ds?.numbers || []).flatMap((c) => [`sum(${c})`, `avg(${c})`]).slice(0, 6),
                ].map((x) => (
                  <button key={x} className="chip" onClick={() => set("value", x)}>
                    {x}
                  </button>
                ))}
              </span>
              <small className="muted">
                count(), sum(column), avg(column), min(column), max(column), or a column (its first row).
              </small>
            </label>
          )}
          {t.type === "table" && cols.length > 0 && (
            <fieldset className="field">
              <legend>Columns</legend>
              <div className="db-ed-cols">
                {cols.map((c) => (
                  <label key={c} className="check">
                    <input
                      type="checkbox"
                      checked={!t.columns?.length || t.columns.includes(c)}
                      onChange={(e) => {
                        const now = t.columns?.length ? t.columns : cols;
                        const next = e.target.checked
                          ? cols.filter((x) => now.includes(x) || x === c)
                          : now.filter((x) => x !== c);
                        set("columns", next.length === cols.length ? [] : next);
                      }}
                    />{" "}
                    {c}
                  </label>
                ))}
              </div>
            </fieldset>
          )}
          {t.type === "text" && (
            <label className="field">
              <span>Text (markdown)</span>
              <textarea
                rows={5}
                value={t.text || ""}
                placeholder={
                  "**{{count}}** open; the oldest {{max.age}} days.\n(empty: the dataset's own text)"
                }
                onChange={(e) => set("text", e.target.value)}
              />
              <small className="muted">
                {
                  "{{value}}, {{count}}, {{at}}, {{row.column}} (first row), {{sum.column}}, {{avg.column}}, {{min.column}}, {{max.column}}"
                }
              </small>
            </label>
          )}
          {t.type === "stat" && (
            <label className="field">
              <span>Its change is against</span>
              <select
                value={t.compare || "last"}
                onChange={(e) => set("compare", e.target.value === "last" ? "" : e.target.value)}
              >
                <option value="last">The run before</option>
                <option value="week">A week before</option>
                <option value="first">The oldest result kept</option>
              </select>
            </label>
          )}
          {["table", "chart", "card"].includes(t.type) && (t.type !== "chart" || t.chart !== "trend") && (
            <ClickSettings
              click={t.click}
              onChange={(c) => set("click", c)}
              d={d}
              cols={cols}
              flows={flows}
            />
          )}
          {t.data && (d.pages.some((x) => x.tiles.some((y) => y.click?.do === "select")) || t.follow) && (
            <label className="check">
              <input type="checkbox" checked={!!t.follow} onChange={(e) => set("follow", e.target.checked)} />{" "}
              Follow the page’s selection (narrow to what a click selects)
            </label>
          )}
          {t.type === "picture" && (
            <PictureSettings t={t} ed={ed} view={view} cols={cols} set={set} touch={touch} flows={flows} />
          )}
          {t.type === "card" && <CardSettings t={t} cols={cols} set={set} />}
          {t.type === "html" && <HtmlSettings t={t} set={set} />}
          {["stat", "card", "html"].includes(t.type) && (
            <fieldset className="field">
              <legend>Status</legend>
              <Rules
                list={t.rules}
                columns={cols}
                onChange={(v) => set("rules", v)}
                hint={
                  t.type === "stat"
                    ? "Say how the number is doing: value > 10 → Warning. The first rule that holds is shown, with its word."
                    : "From the row: status = 'down' → Critical. The first rule that holds is shown, with its word."
                }
              />
            </fieldset>
          )}
          {t.type === "status" && (
            <fieldset className="field">
              <legend>Flows</legend>
              <small className="muted">None ticked: the flows of this page's other tiles.</small>
              <div className="db-ed-cols">
                {[...new Map(datasets.map((x) => [x.flow, x.flowName]))].map(([id, name]) => (
                  <label key={id} className="check">
                    <input
                      type="checkbox"
                      checked={!!t.flows?.includes(id)}
                      onChange={(e) =>
                        set(
                          "flows",
                          e.target.checked
                            ? [...(t.flows || []), id]
                            : (t.flows || []).filter((x) => x !== id),
                        )
                      }
                    />{" "}
                    {name}
                  </label>
                ))}
              </div>
            </fieldset>
          )}
          {t.data && <AlertSettings draft={d} tile={t} onChange={touch} />}
          {t.type !== "status" && (
            <>
              <h4>When the data is missing or old</h4>
              <label className="field">
                <span>If the newest run gave no data</span>
                <select
                  value={t.missing || "last-good"}
                  onChange={(e) => set("missing", e.target.value === "last-good" ? "" : e.target.value)}
                >
                  {MISSING.map(([v, l]) => (
                    <option key={v} value={v}>
                      {l}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span>Say how old after (hours; empty: never)</span>
                <input
                  type="number"
                  min="0"
                  value={t.freshHours || ""}
                  onChange={(e) => set("freshHours", Math.max(0, +e.target.value || 0) || "")}
                />
              </label>
              <label className="field">
                <span>When there is nothing to show</span>
                <input
                  value={t.empty || ""}
                  placeholder="No rows."
                  onChange={(e) => set("empty", e.target.value)}
                />
              </label>
            </>
          )}
        </div>
      )}
    </aside>
  );
}

// the dashboard's look: a presentation style (one style for decks and
// dashboards), and CSS of your own, cleaned and kept inside the dashboard
function LookSettings({ ed, touch }) {
  const d = ed.draft,
    c = ed.css;
  const take = async (kind) => {
    try {
      const r = await backend.PickDashboardFile(d.id, kind);
      if (!r?.name) return;
      const now = await backend.LoadDashboardCSS(d.id);
      ed.css = { ...ed.css, text: kind === "css" ? now.css : ed.css.text, files: now.files };
      toast(
        (kind === "css" ? "Added to your CSS" : `Added ${r.name}`) +
          (r.removed?.length ? ". Taken out: " + r.removed.join("; ") : ""),
        "ok",
      );
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  return (
    <details className="db-ed-settings">
      <summary>Look</summary>
      <label className="field">
        <span>Style</span>
        <select
          value={d.style || ""}
          onChange={(e) => {
            d.style = e.target.value || undefined;
            touch();
          }}
        >
          <option value="">Follow the app’s theme</option>
          {ed.styles.map((s) => (
            <option key={s.name} value={s.name}>
              {s.name}
              {s.custom ? " (yours)" : ""}
            </option>
          ))}
        </select>
        <small className="muted">
          The same styles as presentations, so a deck and its dashboard look alike. Light and dark follow the
          app.
        </small>
      </label>
      {c && (
        <>
          <label className="field">
            <span>Your own CSS</span>
            <textarea
              className="mono"
              rows={6}
              value={c.text}
              placeholder={".db-stat-value { color: #0b6; }\n.db-tile { border-radius: 4px; }"}
              onChange={(e) => {
                c.text = e.target.value;
                c.dirty = true;
                touch();
              }}
            />
            <small className="muted">
              It applies inside this dashboard only. Nothing is loaded from the internet: @import and links to
              other sites are taken out when you save.
            </small>
          </label>
          <div className="db-ed-row">
            <button className="link" onClick={() => take("css")}>
              Import a CSS file…
            </button>
            <button className="link" onClick={() => take("font")}>
              Add a font…
            </button>
          </div>
          {c.files?.length > 0 && <small className="muted">Files it can use: {c.files.join(", ")}</small>}
          <details className="db-ed-classes">
            <summary className="muted">Names you can style</summary>
            <ul>
              {(c.classes || []).map(([sel, what]) => (
                <li key={sel}>
                  <code>{sel}</code> {what}
                </li>
              ))}
            </ul>
          </details>
        </>
      )}
    </details>
  );
}
