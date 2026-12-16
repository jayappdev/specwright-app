// The dashboard editor's filters (the bar above the tiles: what each one
// narrows, which flow inputs it fills, how it is shown) and what a click
// on a tile or a picture's layer does (drill down).

const KINDS = [
  ["one", "One choice"],
  ["many", "Several choices"],
  ["text", "Text (contains)"],
  ["date", "Date range"],
  ["number", "Number range"],
  ["bool", "Yes or no"],
  ["rating", "Rating (at least N of 5)"],
];
const CONTROLS = {
  one: [
    ["dropdown", "Drop-down"],
    ["segmented", "Segmented buttons"],
    ["radio", "Radio buttons"],
    ["search", "Search with suggestions"],
  ],
  many: [
    ["chips", "Chips"],
    ["checks", "Check boxes"],
  ],
  text: [["search", "Search box"]],
  date: [["dates", "Presets and dates"]],
  number: [
    ["range", "From – to"],
    ["slider", "Slider (a threshold)"],
    ["stepper", "Stepper (a small count)"],
  ],
  bool: [["switch", "Switch"]],
  rating: [["rating", "Stars"]],
};

const slug = (s, used) => {
  const base =
    String(s || "filter")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .replace(/^[^a-z]+/, "")
      .slice(0, 30) || "filter";
  let id = base;
  for (let i = 2; used.has(id); i++) id = base + "-" + i;
  return id;
};

export function FilterSettings({ d, datasets, touch }) {
  const filters = d.filters || [];
  const columns = [...new Set(datasets.flatMap((x) => x.columns || []))].sort();
  const flows = [...new Map(datasets.map((x) => [x.flow, x.flowName])).entries()];
  const set = (next) => {
    d.filters = next.length ? next : undefined;
    touch();
  };
  const put = (i, k, v) =>
    set(
      filters.map((f, j) => {
        if (j !== i) return f;
        const n = { ...f };
        if (v === "" || v == null || (Array.isArray(v) && !v.length)) delete n[k];
        else n[k] = v;
        if (k === "kind") delete n.control;
        return n;
      }),
    );
  return (
    <details className="db-ed-settings">
      <summary>Filters{filters.length ? ` (${filters.length})` : ""}</summary>
      <p className="muted db-ed-hint">
        A filter narrows the rows of tiles that have its column, fills a flow input for Run again (and shows
        the results kept for that value), or both. What you pick is kept for you, not in the dashboard.
      </p>
      {columns.length > 0 && (
        <datalist id="db-all-cols">
          {columns.map((c) => (
            <option key={c} value={c} />
          ))}
        </datalist>
      )}
      {filters.map((f, i) => (
        <details key={f.id} className="db-layer">
          <summary>
            {f.label || f.id} · {KINDS.find((k) => k[0] === f.kind)?.[1]}
          </summary>
          <div className="db-ed-two">
            <label className="field">
              <span>Label</span>
              <input value={f.label || ""} onChange={(e) => put(i, "label", e.target.value)} />
            </label>
            <label className="field">
              <span>Kind</span>
              <select value={f.kind} onChange={(e) => put(i, "kind", e.target.value)}>
                {KINDS.map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <div className="db-ed-two">
            <label className="field">
              <span>Narrows the column</span>
              <input
                list="db-all-cols"
                value={f.column || ""}
                placeholder="(none)"
                onChange={(e) => put(i, "column", e.target.value)}
              />
            </label>
            <label className="field">
              <span>Shown as</span>
              <select value={f.control || ""} onChange={(e) => put(i, "control", e.target.value)}>
                <option value="">Suggested</option>
                {(CONTROLS[f.kind] || []).map(([k, l]) => (
                  <option key={k} value={k}>
                    {l}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {["one", "many"].includes(f.kind) && (
            <>
              <label className="field">
                <span>Choices (one a line; empty: the column’s values)</span>
                <textarea
                  rows={3}
                  value={(f.choices || []).join("\n")}
                  onChange={(e) =>
                    put(
                      i,
                      "choices",
                      e.target.value
                        .split("\n")
                        .map((x) => x.trim())
                        .filter(Boolean),
                    )
                  }
                />
              </label>
              <label className="field">
                <span>Its choices depend on</span>
                <select value={f.dependsOn || ""} onChange={(e) => put(i, "dependsOn", e.target.value)}>
                  <option value="">(nothing)</option>
                  {filters
                    .filter((x) => x.id !== f.id)
                    .map((x) => (
                      <option key={x.id} value={x.id}>
                        {x.label || x.id}
                      </option>
                    ))}
                </select>
              </label>
            </>
          )}
          {f.kind === "number" && (
            <div className="db-ed-two">
              <label className="field">
                <span>Lowest – highest (empty: the data’s)</span>
                <span className="db-ed-row">
                  <input
                    type="number"
                    aria-label="Lowest"
                    value={f.min ?? ""}
                    onChange={(e) => put(i, "min", e.target.value === "" ? undefined : +e.target.value)}
                  />
                  <input
                    type="number"
                    aria-label="Highest"
                    value={f.max ?? ""}
                    onChange={(e) => put(i, "max", e.target.value === "" ? undefined : +e.target.value)}
                  />
                </span>
              </label>
              {["slider", "stepper"].includes(f.control) && (
                <label className="field">
                  <span>Keeps rows</span>
                  <select value={f.op || "atleast"} onChange={(e) => put(i, "op", e.target.value)}>
                    <option value="atleast">At least the value</option>
                    <option value="atmost">At most the value</option>
                  </select>
                </label>
              )}
            </div>
          )}
          <fieldset className="field">
            <legend>Fills flow inputs</legend>
            {(f.inputs || []).map((x, j) => (
              <div key={j} className="db-ed-row">
                <select
                  aria-label="Flow"
                  value={x.flow}
                  onChange={(e) =>
                    put(
                      i,
                      "inputs",
                      f.inputs.map((y, k) => (k === j ? { ...y, flow: e.target.value } : y)),
                    )
                  }
                >
                  {flows.map(([id, name]) => (
                    <option key={id} value={id}>
                      {name}
                    </option>
                  ))}
                </select>
                <input
                  aria-label="Input name"
                  placeholder="input name"
                  value={x.input}
                  onChange={(e) =>
                    put(
                      i,
                      "inputs",
                      f.inputs.map((y, k) => (k === j ? { ...y, input: e.target.value } : y)),
                    )
                  }
                />
                <button
                  className="link"
                  aria-label="Remove"
                  onClick={() =>
                    put(
                      i,
                      "inputs",
                      f.inputs.filter((_, k) => k !== j),
                    )
                  }
                >
                  ×
                </button>
              </div>
            ))}
            {flows.length > 0 && (
              <button
                className="link"
                onClick={() => put(i, "inputs", [...(f.inputs || []), { flow: flows[0][0], input: f.id }])}
              >
                + Fill a flow input
              </button>
            )}
            <small className="muted">
              Run again runs the flow with the filter’s value, and the tiles show the results kept for it.
            </small>
          </fieldset>
          <button className="link danger" onClick={() => set(filters.filter((_, j) => j !== i))}>
            Remove the filter
          </button>
        </details>
      ))}
      <button
        className="link db-ed-add-layer"
        onClick={() => {
          const used = new Set(filters.map((x) => x.id));
          const col = columns.find((c) => !filters.some((x) => x.column === c)) || "";
          set([
            ...filters,
            {
              id: slug(col || "filter", used),
              label: col ? col[0].toUpperCase() + col.slice(1) : "Filter",
              kind: "one",
              column: col,
            },
          ]);
        }}
      >
        + Add a filter
      </button>
      {filters.length > 0 && (
        <>
          <label className="field">
            <span>Filters go</span>
            <select
              value={d.filterBar || "top"}
              onChange={(e) => {
                d.filterBar = e.target.value === "top" ? undefined : e.target.value;
                touch();
              }}
            >
              <option value="top">Across the top</option>
              <option value="left">On the left</option>
            </select>
          </label>
          <label className="check">
            <input
              type="checkbox"
              checked={!d.applyByButton}
              onChange={(e) => {
                d.applyByButton = !e.target.checked;
                touch();
              }}
            />{" "}
            Apply as I change them (off: an Apply button, for flows that are slow to read)
          </label>
        </>
      )}
    </details>
  );
}

const DO = [
  ["", "Nothing"],
  ["select", "Select it (tiles that follow the selection narrow to it)"],
  ["filter", "Set a filter"],
  ["page", "Open a page with it"],
  ["run", "Run a flow with it"],
  ["link", "Open a link"],
  ["card", "Show the row as a card"],
];

// values: {name: template} as "name = template" lines
const toLines = (m) =>
  Object.entries(m || {})
    .map(([k, v]) => k + " = " + v)
    .join("\n");
const fromLines = (s) =>
  Object.fromEntries(
    String(s)
      .split("\n")
      .map((l) => l.split("="))
      .filter((p) => p.length >= 2 && p[0].trim())
      .map(([k, ...v]) => [k.trim(), v.join("=").trim()]),
  );

export function ClickSettings({ click, onChange, d, cols, flows, picture }) {
  const c = click || {};
  const put = (k, v) => {
    if (k === "do" && !v) return onChange(undefined);
    const n = { ...c, [k]: v };
    if (v === "" || v == null) delete n[k];
    onChange(n);
  };
  return (
    <fieldset className="field">
      <legend>When clicked</legend>
      <select aria-label="When clicked" value={c.do || ""} onChange={(e) => put("do", e.target.value)}>
        {DO.filter(([k]) => k !== "card" || picture).map(([k, l]) => (
          <option key={k} value={k}>
            {l}
          </option>
        ))}
      </select>
      {["select", "filter"].includes(c.do) && (
        <label className="field">
          <span>By the column</span>
          <select value={c.column || ""} onChange={(e) => put("column", e.target.value)}>
            <option value="">(the first)</option>
            {cols.map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
        </label>
      )}
      {c.do === "filter" && (
        <label className="field">
          <span>The filter</span>
          <select value={c.filter || ""} onChange={(e) => put("filter", e.target.value)}>
            <option value="">Choose…</option>
            {(d.filters || []).map((f) => (
              <option key={f.id} value={f.id}>
                {f.label || f.id}
              </option>
            ))}
          </select>
        </label>
      )}
      {c.do === "page" && (
        <label className="field">
          <span>The page</span>
          <select value={c.page || ""} onChange={(e) => put("page", e.target.value)}>
            <option value="">Choose…</option>
            {d.pages.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
                {p.hidden ? " (hidden)" : ""}
              </option>
            ))}
          </select>
        </label>
      )}
      {c.do === "run" && (
        <label className="field">
          <span>The flow</span>
          <select value={c.flow || ""} onChange={(e) => put("flow", e.target.value)}>
            <option value="">Choose…</option>
            {flows.map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
      )}
      {["page", "run"].includes(c.do) && (
        <label className="field">
          <span>
            {c.do === "page"
              ? "Opens it with (column = value, one a line)"
              : "Its inputs (input = value, one a line)"}
          </span>
          <textarea
            className="mono"
            rows={2}
            defaultValue={toLines(c.values)}
            placeholder={cols[0] ? `${cols[0]} = {{row.${cols[0]}}}` : "ticket = {{row.id}}"}
            onBlur={(e) => put("values", fromLines(e.target.value))}
          />
        </label>
      )}
      {c.do === "link" && (
        <label className="field">
          <span>Link</span>
          <input
            className="mono"
            value={c.url || ""}
            placeholder="https://tracker.example.com/{{row.id}}"
            onChange={(e) => put("url", e.target.value)}
          />
          <small className="muted">A web address, a project file, or run:{"{{row.run}}"}.</small>
        </label>
      )}
    </fieldset>
  );
}
