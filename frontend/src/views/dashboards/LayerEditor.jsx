// The dashboard editor's settings for picture, card and HTML tiles: the
// picture and its layers (where each goes, what it shows, when, and its
// colour rules), a card's heading and fields, an HTML tile's template, and
// the status rules a stat, a card or an HTML tile takes from its data.
import { backend } from "../../api/backend.js";
import { toast, errMsg } from "../../store.js";
import { STATUS } from "./Tiles.jsx";
import { ClickSettings } from "./FilterEditor.jsx";

const KINDS = [
  ["fill", "Fill a shape", "shape"],
  ["outline", "Outline a shape", "shape"],
  ["level", "Fill a shape part-way (level)", "shape"],
  ["rotate", "Turn a shape (a needle, a dial)", "shape"],
  ["text", "Set a text's words", "shape"],
  ["show", "Show a shape only when…", "shape"],
  ["motion", "Moving line while on", "shape"],
  ["pin", "Pin", "point"],
  ["label", "Label", "point"],
  ["card", "Card", "point"],
  ["bubble", "Bubble (sized by a value)", "point"],
  ["heat", "Heat spot", "point"],
  ["html", "HTML box", "point"],
];
const onShape = (k) => KINDS.find((x) => x[0] === k)?.[2] === "shape";

// a list of status rules: the first whose condition holds gives the status
export function Rules({ list, onChange, hint, columns }) {
  const rules = list || [];
  const set = (next) => onChange(next.length ? next : undefined);
  return (
    <div className="db-rules">
      {rules.map((r, i) => (
        <div key={i} className="db-ed-row">
          <input
            className="mono"
            aria-label={"Rule " + (i + 1) + " condition"}
            placeholder="(always)"
            value={r.when || ""}
            list={columns?.length ? "db-cols" : undefined}
            onChange={(e) => set(rules.map((x, j) => (j === i ? { ...x, when: e.target.value } : x)))}
          />
          <span aria-hidden="true">→</span>
          <select
            aria-label={"Rule " + (i + 1) + " status"}
            value={r.status}
            onChange={(e) => set(rules.map((x, j) => (j === i ? { ...x, status: e.target.value } : x)))}
          >
            {Object.entries(STATUS).map(([k, [icon, word]]) => (
              <option key={k} value={k}>
                {icon} {word}
              </option>
            ))}
          </select>
          <button
            className="link"
            aria-label="Remove the rule"
            onClick={() => set(rules.filter((_, j) => j !== i))}
          >
            ×
          </button>
        </div>
      ))}
      <button className="link" onClick={() => set([...rules, { when: "", status: "warning" }])}>
        + Add a rule
      </button>
      {hint && <small className="muted">{hint}</small>}
    </div>
  );
}

const svgIds = (svg) => [...new Set([...String(svg || "").matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]))];

export function PictureSettings({ t, ed, view, cols, set, touch, flows }) {
  const pictures = (ed.css?.files || []).filter((f) => /\.(svg|png|jpe?g|gif|webp)$/i.test(f));
  const ids = svgIds(view?.picture?.svg);
  const isSVG = /\.svg$/i.test(t.asset || "");
  const addPicture = async () => {
    try {
      const r = await backend.PickDashboardFile(ed.draft.id, "picture");
      if (!r?.name) return;
      const now = await backend.LoadDashboardCSS(ed.draft.id);
      if (ed.css) ed.css.files = now.files;
      set("asset", r.name);
      toast(
        `Added ${r.name}` +
          (r.ids?.length ? ` (${r.ids.length} shapes with ids)` : "") +
          (r.removed?.length ? ". Taken out: " + r.removed.join("; ") : ""),
        "ok",
      );
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const layers = t.layers || [];
  const setLayers = (next) => set("layers", next.length ? next : undefined);
  const put = (i, k, v) =>
    setLayers(
      layers.map((l, j) => {
        if (j !== i) return l;
        const n = { ...l };
        if (v === "" || v == null || (Array.isArray(v) && !v.length)) delete n[k];
        else n[k] = v;
        return n;
      }),
    );
  const open = ed.layerOpen ?? -1;
  const firstCol = cols[0] || "name";
  return (
    <>
      <label className="field">
        <span>Picture</span>
        <select value={t.asset || ""} onChange={(e) => set("asset", e.target.value)}>
          <option value="">Choose a picture…</option>
          {pictures.map((f) => (
            <option key={f}>{f}</option>
          ))}
        </select>
        <button className="link" onClick={addPicture}>
          Add a picture… (SVG, PNG, JPG)
        </button>
        <small className="muted">
          An SVG’s own shapes can be coloured by the data, by their ids (a floor plan, a map, a diagram). Over
          a photo, data goes on top: pins, labels, cards, bubbles. Without a dataset, the picture shows as it
          is.
        </small>
      </label>
      {cols.length > 0 && (
        <datalist id="db-cols">
          {cols.map((c) => (
            <option key={c} value={c} />
          ))}
        </datalist>
      )}
      {ids.length > 0 && (
        <datalist id="db-shape-ids">
          {cols.map((c) => (
            <option key={"c" + c} value={`{{row.${c}}}`} />
          ))}
          {ids.map((id) => (
            <option key={id} value={id} />
          ))}
        </datalist>
      )}
      <h4>Layers</h4>
      <p className="muted db-ed-hint">
        Click the picture to add a pin where you clicked. A layer that uses the row (
        <code>{"{{row.x}}"}</code>) is drawn once for each row.
      </p>
      {layers.map((l, i) => (
        <details
          key={l.id || i}
          className="db-layer"
          open={open === i}
          onToggle={(e) => {
            if (e.currentTarget.open) ed.layerOpen = i;
            else if (ed.layerOpen === i) ed.layerOpen = -1;
          }}
        >
          <summary>
            {l.name || KINDS.find((k) => k[0] === l.kind)?.[1] || l.kind}
            {l.shape ? " · " + l.shape : l.x ? ` · ${l.x}, ${l.y}` : ""}
          </summary>
          <div className="db-ed-two">
            <label className="field">
              <span>Kind</span>
              <select value={l.kind} onChange={(e) => put(i, "kind", e.target.value)}>
                {KINDS.filter((k) => isSVG || k[2] === "point").map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Name</span>
              <input
                value={l.name || ""}
                placeholder="(its kind)"
                onChange={(e) => put(i, "name", e.target.value)}
              />
            </label>
          </div>
          {onShape(l.kind) ? (
            <label className="field">
              <span>On the shape with the id</span>
              <input
                className="mono"
                list="db-shape-ids"
                value={l.shape || ""}
                placeholder={`{{row.${firstCol}}} or an id`}
                onChange={(e) => put(i, "shape", e.target.value)}
              />
            </label>
          ) : (
            <div className="db-ed-two">
              <label className="field">
                <span>Across (%)</span>
                <input
                  className="mono"
                  value={l.x || ""}
                  placeholder="40 or {{row.x}}"
                  onChange={(e) => put(i, "x", e.target.value)}
                />
              </label>
              <label className="field">
                <span>Down (%)</span>
                <input
                  className="mono"
                  value={l.y || ""}
                  placeholder="60 or {{row.y}}"
                  onChange={(e) => put(i, "y", e.target.value)}
                />
              </label>
            </div>
          )}
          {l.kind === "html" ? (
            <label className="field">
              <span>HTML (no scripts; values are escaped)</span>
              <textarea
                className="mono"
                rows={3}
                value={l.html || ""}
                placeholder="<b>Cooling down</b> since {{row.since}}"
                onChange={(e) => put(i, "html", e.target.value)}
              />
            </label>
          ) : ["text", "pin", "label", "card", "bubble", "motion"].includes(l.kind) ? (
            <label className="field">
              <span>{l.kind === "motion" ? "Words while on (always said, not only shown)" : "Shows"}</span>
              <input
                value={l.text || ""}
                placeholder={l.kind === "motion" ? "Pump on" : `{{status.icon}} {{row.${firstCol}}}`}
                onChange={(e) => put(i, "text", e.target.value)}
              />
            </label>
          ) : null}
          <label className="field">
            <span>{l.kind === "show" ? "Shown when" : "Only when (empty: always)"}</span>
            <input
              className="mono"
              list={cols.length ? "db-cols" : undefined}
              value={l.when || ""}
              placeholder="status != 'good'"
              onChange={(e) => put(i, "when", e.target.value)}
            />
          </label>
          {["level", "rotate", "bubble", "heat", "outline", "fill", "motion"].includes(l.kind) && (
            <div className="db-ed-two">
              <label className="field">
                <span>{l.kind === "motion" ? "On when" : "By the value of"}</span>
                <select value={l.value || ""} onChange={(e) => put(i, "value", e.target.value)}>
                  <option value="">—</option>
                  {cols.map((c) => (
                    <option key={c}>{c}</option>
                  ))}
                </select>
              </label>
              {l.kind !== "motion" && (
                <label className="field">
                  <span>From – to</span>
                  <span className="db-ed-row">
                    <input
                      type="number"
                      aria-label="Lowest"
                      value={l.min ?? ""}
                      onChange={(e) => put(i, "min", e.target.value === "" ? undefined : +e.target.value)}
                    />
                    <input
                      type="number"
                      aria-label="Highest"
                      value={l.max ?? ""}
                      onChange={(e) => put(i, "max", e.target.value === "" ? undefined : +e.target.value)}
                    />
                  </span>
                </label>
              )}
            </div>
          )}
          {l.kind === "rotate" && (
            <label className="field">
              <span>Angle at the lowest – at the highest (degrees)</span>
              <span className="db-ed-row">
                <input
                  type="number"
                  aria-label="Angle at the lowest"
                  value={l.from ?? 0}
                  onChange={(e) => put(i, "from", +e.target.value || 0)}
                />
                <input
                  type="number"
                  aria-label="Angle at the highest"
                  value={l.to ?? 0}
                  onChange={(e) => put(i, "to", +e.target.value || 0)}
                />
              </span>
            </label>
          )}
          {["fill", "outline", "level", "pin", "label", "card", "bubble", "heat"].includes(l.kind) && (
            <fieldset className="field">
              <legend>Status from the row</legend>
              <Rules
                list={l.rules}
                columns={cols}
                onChange={(v) => put(i, "rules", v)}
                hint="temp > limit → Critical; status = 'down' → Critical; (always) → Good. Only status colours are used, each with its word."
              />
            </fieldset>
          )}
          <ClickSettings
            click={l.click}
            onChange={(c) => put(i, "click", c)}
            d={ed.draft}
            cols={cols}
            flows={flows || []}
            picture
          />
          <div className="db-ed-row">
            <button className="link" disabled={i === 0} onClick={() => setLayers(swap(layers, i, i - 1))}>
              ↑ Under
            </button>
            <button
              className="link"
              disabled={i === layers.length - 1}
              onClick={() => setLayers(swap(layers, i, i + 1))}
            >
              ↓ Over
            </button>
            <button className="link danger" onClick={() => setLayers(layers.filter((_, j) => j !== i))}>
              Remove the layer
            </button>
          </div>
        </details>
      ))}
      <button
        className="link db-ed-add-layer"
        onClick={() => {
          ed.layerOpen = layers.length;
          setLayers([
            ...layers,
            isSVG
              ? { kind: "fill", shape: `{{row.${firstCol}}}`, rules: [{ when: "", status: "good" }] }
              : { kind: "label", x: "50", y: "50", text: `{{row.${firstCol}}}` },
          ]);
          touch();
        }}
      >
        + Add a layer
      </button>
      {view?.picture?.missing?.length > 0 && (
        <p className="db-note warn">
          Rows with no shape in the picture: {view.picture.missing.join(", ")}. Check the ids, or add the
          shapes.
        </p>
      )}
      {ids.length > 0 && (
        <small className="muted">
          Shape ids in the picture: {ids.slice(0, 30).join(", ")}
          {ids.length > 30 ? ` and ${ids.length - 30} more` : ""}
        </small>
      )}
    </>
  );
}

const swap = (xs, i, j) => {
  const n = [...xs];
  [n[i], n[j]] = [n[j], n[i]];
  return n;
};

export function CardSettings({ t, cols, set }) {
  return (
    <>
      <label className="field">
        <span>Heading</span>
        <input
          value={t.heading || ""}
          placeholder={cols[0] ? `{{row.${cols[0]}}}` : "{{row.name}}"}
          onChange={(e) => set("heading", e.target.value)}
        />
        <small className="muted">
          The first row, or the row picked on the page (with a click that selects).
        </small>
      </label>
      {cols.length > 0 && (
        <fieldset className="field">
          <legend>Fields</legend>
          <div className="db-ed-cols">
            {cols.map((c) => (
              <label key={c} className="check">
                <input
                  type="checkbox"
                  checked={!t.fields?.length || t.fields.includes(c)}
                  onChange={(e) => {
                    const now = t.fields?.length ? t.fields : cols;
                    const next = e.target.checked
                      ? cols.filter((x) => now.includes(x) || x === c)
                      : now.filter((x) => x !== c);
                    set("fields", next.length === cols.length ? [] : next);
                  }}
                />{" "}
                {c}
              </label>
            ))}
          </div>
        </fieldset>
      )}
    </>
  );
}

export function HtmlSettings({ t, set }) {
  return (
    <label className="field">
      <span>HTML</span>
      <textarea
        className="mono"
        rows={7}
        value={t.html || ""}
        placeholder={
          "<h3>{{row.team}}</h3>\n<ul>{{#each}}<li>{{row.title}}: {{row.age}} days</li>{{/each}}</ul>"
        }
        onChange={(e) => set("html", e.target.value)}
      />
      <small className="muted">
        {"{{row.column}}"} reads the first row; {"{{#each}}…{{/each}}"} repeats for every row (up to 200).{" "}
        {"{{status.icon}} {{status.word}}"} come from the rules below. Values are escaped; scripts, forms,
        frames and links to files are taken out.
      </small>
    </label>
  );
}
