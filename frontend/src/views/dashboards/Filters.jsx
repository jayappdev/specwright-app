// A dashboard's filter bar: one control per filter (drop-down, segmented,
// chips, slider, range, dates, stepper, search, switch, rating), the
// active filters as chips with ×, and Apply when changes wait for it.
// Values are what the backend's Scope takes (internal/dashboard/filter.go).

const isEmpty = (v) =>
  !v ||
  (!String(v.one || "").trim() &&
    !v.many?.length &&
    v.lo == null &&
    v.hi == null &&
    !v.days &&
    !v.from &&
    !v.to &&
    v.on == null);

const PRESETS = [
  [0, "Any time"],
  [7, "Last 7 days"],
  [30, "Last 30 days"],
  [90, "Last 90 days"],
  [-1, "This year"],
  [-2, "Between dates…"],
];

const num = (x) => (x == null ? "" : Math.round(x * 100) / 100);

// the value in words, for its chip
export function valueText(f, v) {
  if (isEmpty(v)) return "";
  switch (f.kind) {
    case "many":
      return v.many.length > 2
        ? `${v.many.slice(0, 2).join(", ")} and ${v.many.length - 2} more`
        : v.many.join(", ");
    case "number":
      if (v.lo != null && v.hi != null) return `${num(v.lo)} to ${num(v.hi)}`;
      return v.lo != null ? `at least ${num(v.lo)}` : `at most ${num(v.hi)}`;
    case "rating":
      return `at least ${v.lo} of 5`;
    case "bool":
      return v.on ? "Yes" : "No";
    case "date":
      if (v.days) return `last ${v.days} days`;
      return [v.from && "from " + v.from, v.to && "to " + v.to].filter(Boolean).join(" ");
    case "text":
      return `contains “${v.one}”`;
    default:
      return v.one;
  }
}

function Control({ f, view, v, set }) {
  const control = view?.control || "dropdown",
    choices = view?.choices || [],
    label = f.label || f.id;
  const one = v?.one || "";
  switch (control) {
    case "segmented":
    case "radio":
      return (
        <div
          className={control === "segmented" ? "db-seg" : "db-radios"}
          role="radiogroup"
          aria-label={label}
        >
          {["", ...choices].map((c) => (
            <button
              key={c || "(all)"}
              type="button"
              role="radio"
              aria-checked={one === c}
              className={one === c ? "on" : ""}
              onClick={() => set(c ? { one: c } : undefined)}
            >
              {c || "All"}
            </button>
          ))}
        </div>
      );
    case "chips":
    case "checks": {
      const many = v?.many || [];
      const flip = (c) => {
        const next = many.includes(c) ? many.filter((x) => x !== c) : [...many, c];
        set(next.length ? { many: next } : undefined);
      };
      return control === "chips" ? (
        <div className="db-chips" aria-label={label}>
          {choices.map((c) => (
            <button
              key={c}
              type="button"
              aria-pressed={many.includes(c)}
              className={"chip" + (many.includes(c) ? " on" : "")}
              onClick={() => flip(c)}
            >
              {c}
            </button>
          ))}
        </div>
      ) : (
        <div className="db-checks" aria-label={label}>
          {choices.map((c) => (
            <label key={c} className="check">
              <input type="checkbox" checked={many.includes(c)} onChange={() => flip(c)} /> {c}
            </label>
          ))}
        </div>
      );
    }
    case "slider":
    case "stepper": {
      const atMost = f.op === "atmost",
        key = atMost ? "hi" : "lo",
        lo = view?.min ?? 0,
        hi = view?.max ?? 100,
        step = f.step || (hi - lo > 20 ? 1 : (hi - lo) / 20 || 1),
        cur = v?.[key];
      const put = (x) => set(x == null ? undefined : { [key]: Math.min(hi, Math.max(lo, x)) });
      return control === "slider" ? (
        <span className="db-slider">
          <input
            type="range"
            aria-label={label}
            min={lo}
            max={hi}
            step={step}
            value={cur ?? (atMost ? hi : lo)}
            onChange={(e) => put(+e.target.value)}
          />
          <span className="muted">{cur == null ? "Any" : (atMost ? "≤ " : "≥ ") + num(cur)}</span>
        </span>
      ) : (
        <span className="db-stepper" role="group" aria-label={label}>
          <button type="button" aria-label="Less" onClick={() => put((cur ?? lo) - step)}>
            −
          </button>
          <span>{cur == null ? "Any" : num(cur)}</span>
          <button type="button" aria-label="More" onClick={() => put((cur ?? lo) + step)}>
            +
          </button>
        </span>
      );
    }
    case "range": {
      const lo = v?.lo,
        hi = v?.hi;
      const put = (k, x) => {
        const next = { lo, hi, [k]: x === "" ? undefined : +x };
        set(next.lo == null && next.hi == null ? undefined : next);
      };
      return (
        <span className="db-range">
          <input
            type="number"
            aria-label={label + ", from"}
            placeholder={String(num(view?.min) || "from")}
            value={lo ?? ""}
            step={f.step || "any"}
            onChange={(e) => put("lo", e.target.value)}
          />
          <span aria-hidden="true">–</span>
          <input
            type="number"
            aria-label={label + ", to"}
            placeholder={String(num(view?.max) || "to")}
            value={hi ?? ""}
            step={f.step || "any"}
            onChange={(e) => put("hi", e.target.value)}
          />
        </span>
      );
    }
    case "dates": {
      const preset = v?.days
        ? v.days
        : v?.from && !v.to && /-01-01$/.test(v.from) && v.from.startsWith(String(new Date().getFullYear()))
          ? -1
          : v?.from || v?.to
            ? -2
            : 0;
      return (
        <span className="db-dates">
          <select
            aria-label={label}
            value={PRESETS.some((p) => p[0] === preset) ? preset : -2}
            onChange={(e) => {
              const p = +e.target.value;
              if (p === 0) set(undefined);
              else if (p === -1) set({ from: new Date().getFullYear() + "-01-01" });
              else if (p === -2) set({ from: v?.from || "", to: v?.to || "" });
              else set({ days: p });
            }}
          >
            {PRESETS.map(([d, l]) => (
              <option key={d} value={d}>
                {l}
              </option>
            ))}
          </select>
          {preset === -2 && (
            <>
              <input
                type="date"
                aria-label={label + ", from"}
                value={v?.from || ""}
                onChange={(e) => set({ from: e.target.value, to: v?.to || "" })}
              />
              <input
                type="date"
                aria-label={label + ", to"}
                value={v?.to || ""}
                onChange={(e) => set({ from: v?.from || "", to: e.target.value })}
              />
            </>
          )}
        </span>
      );
    }
    case "search":
      return (
        <>
          <input
            type="search"
            aria-label={label}
            placeholder={f.kind === "text" ? "Contains…" : "Type to pick"}
            list={choices.length ? "db-f-" + f.id : undefined}
            value={one}
            onChange={(e) => set(e.target.value ? { one: e.target.value } : undefined)}
          />
          {choices.length > 0 && (
            <datalist id={"db-f-" + f.id}>
              {choices.slice(0, 200).map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
          )}
        </>
      );
    case "switch":
      return (
        <label className="db-switch">
          <input
            type="checkbox"
            role="switch"
            aria-checked={!!v?.on}
            checked={!!v?.on}
            onChange={(e) => set(e.target.checked ? { on: true } : undefined)}
          />
          <span>{v?.on ? "On" : "Off"}</span>
        </label>
      );
    case "rating":
      return (
        <span className="db-rating" role="radiogroup" aria-label={label}>
          {[1, 2, 3, 4, 5].map((n) => (
            <button
              key={n}
              type="button"
              role="radio"
              aria-checked={v?.lo === n}
              aria-label={`At least ${n} of 5`}
              className={(v?.lo || 0) >= n ? "on" : ""}
              onClick={() => set(v?.lo === n ? undefined : { lo: n })}
            >
              ★
            </button>
          ))}
        </span>
      );
    default:
      return (
        <select
          aria-label={label}
          value={one}
          onChange={(e) => set(e.target.value ? { one: e.target.value } : undefined)}
        >
          <option value="">All</option>
          {one && !choices.includes(one) && <option>{one}</option>}
          {choices.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
      );
  }
}

// what a filter does, shown with it: narrows, or fills a flow input
const tag = (f) =>
  [f.column && "narrows " + f.column, ...(f.inputs || []).map((i) => "→ " + i.input)]
    .filter(Boolean)
    .join(" · ");

export function FilterBar({ filters, views, values, onSet, byButton, waiting, onApply, side }) {
  if (!filters?.length) return null;
  const byId = new Map((views || []).map((x) => [x.id, x]));
  return (
    <div className={"db-filters" + (side ? " side" : "")} role="search" aria-label="Filters">
      {filters.map((f) => (
        <div key={f.id} className="db-filter">
          <span className="db-filter-label">
            {f.label || f.id}
            <small className="muted" title="What this filter does">
              {tag(f)}
            </small>
          </span>
          <Control f={f} view={byId.get(f.id)} v={values[f.id]} set={(v) => onSet(f.id, v)} />
        </div>
      ))}
      {byButton && (
        <button className="btn primary db-apply" disabled={!waiting} onClick={onApply}>
          Apply
        </button>
      )}
    </div>
  );
}

// the active filters, the selection and a drill-down's values, as chips
export function ActiveChips({ filters, values, select, onClear, onClearSelect, onClearAll }) {
  const on = (filters || []).filter((f) => !isEmpty(values[f.id]));
  const sel = Object.entries(select || {});
  if (!on.length && !sel.length) return null;
  return (
    <div className="db-active" aria-label="Active filters">
      {on.map((f) => (
        <span key={f.id} className="chip on">
          {f.label || f.id}: {valueText(f, values[f.id])}
          <button className="link" aria-label={`Clear ${f.label || f.id}`} onClick={() => onClear(f.id)}>
            ×
          </button>
        </span>
      ))}
      {sel.map(([c, x]) => (
        <span key={"s" + c} className="chip on sel">
          Selected: {c} = {x}
          <button className="link" aria-label="Clear the selection" onClick={onClearSelect}>
            ×
          </button>
        </span>
      ))}
      {on.length + sel.length > 1 && (
        <button className="link" onClick={onClearAll}>
          Clear all
        </button>
      )}
    </div>
  );
}

export { isEmpty as emptyValue };
