// Pages and filters for the app's lists (Tools, Flows › Designer, Runs,
// Chats, Ask AI, History).
//   paginate(id, items, sig)    one page of a flat list
//   pageGroups(id, groups, sig) one page of a grouped list ([key, items, …]):
//                               paged over the flat order, regrouped
//   <Pager id pg compact />     "1–25 of 132", the pages, and how many per page
//   <FilterChips …/>            one choice of several, with counts ("All 32")
// A list's page size is remembered per list (this browser); a change of
// its filters (sig) goes back to the first page.
import { S, update } from "./store.js";
import { slice, regroup, pageList, countBy } from "./lib/pager.js";

export { countBy };

export const SIZES = [10, 25, 50, 100];
const KEY = "fw.pageSize.";

function readSize(id, def) {
  try {
    const n = Number(localStorage.getItem(KEY + id));
    return SIZES.includes(n) ? n : def;
  } catch {
    return def;
  }
}

const st = (id, def = 25) => ((S.pager ||= {})[id] ||= { page: 1, size: readSize(id, def), sig: "" });

// paginate: the page of items to show, and where it is
export function paginate(id, items, sig = "", def) {
  const p = st(id, def);
  if (p.sig !== sig) {
    p.sig = sig;
    p.page = 1;
  }
  const r = slice(items, p.page, p.size);
  p.page = r.page;
  return { id, ...r };
}

// pageGroups: groups ([key, items, ...rest]) cut to one page, in order
export function pageGroups(id, groups, sig = "", def) {
  const pg = paginate(
    id,
    groups.flatMap((g, gi) => g[1].map((x) => [gi, x])),
    sig,
    def,
  );
  return { groups: regroup(groups, pg.items), pg: { ...pg, items: undefined } };
}

function go(id, page) {
  st(id).page = page;
  update();
  // back to the top of the list
  requestAnimationFrame(() =>
    document.querySelector(`[data-pager="${id}"]`)?.closest(".ftree, .fview, .view")?.scrollTo?.({ top: 0 }),
  );
}

function setSize(id, size) {
  const p = st(id);
  p.size = size;
  p.page = 1;
  try {
    localStorage.setItem(KEY + id, String(size));
  } catch {
    /* per-browser convenience only */
  }
  update();
}

export function Pager({ pg, compact, noun = "items" }) {
  if (!pg || pg.total === 0) return null;
  const { id, page, pages, start, size, total } = pg;
  const end = Math.min(total, start + size);
  if (pages === 1 && total <= SIZES[0])
    return (
      <div className={"pager" + (compact ? " is-compact" : "")} data-pager={id}>
        <span className="pager-count">
          {total} {total === 1 ? noun.replace(/s$/, "") : noun}
        </span>
      </div>
    );
  return (
    <nav className={"pager" + (compact ? " is-compact" : "")} aria-label="Pages" data-pager={id}>
      <span className="pager-count">
        <b>{end > start + 1 ? `${start + 1}–${end}` : end}</b> of {total}
      </span>
      {pages > 1 && (
        <span className="pager-pages">
          <button
            className="pager-btn"
            disabled={page <= 1}
            aria-label="Previous page"
            onClick={() => go(id, page - 1)}
          >
            ‹
          </button>
          {compact ? (
            <span className="pager-of">
              {page} / {pages}
            </span>
          ) : (
            pageList(page, pages).map((n, i) =>
              n === "…" ? (
                <span key={"e" + i} className="pager-gap">
                  …
                </span>
              ) : (
                <button
                  key={n}
                  className={"pager-btn" + (n === page ? " on" : "")}
                  aria-current={n === page ? "page" : undefined}
                  onClick={() => go(id, n)}
                >
                  {n}
                </button>
              ),
            )
          )}
          <button
            className="pager-btn"
            disabled={page >= pages}
            aria-label="Next page"
            onClick={() => go(id, page + 1)}
          >
            ›
          </button>
        </span>
      )}
      <label className="pager-size">
        {!compact && <span>Per page</span>}
        <select
          value={size}
          aria-label="How many per page"
          onChange={(e) => setSize(id, Number(e.target.value))}
        >
          {SIZES.map((n) => (
            <option key={n} value={n}>
              {n}
              {compact ? " / page" : ""}
            </option>
          ))}
        </select>
      </label>
    </nav>
  );
}

// FilterChips: one choice of several ("" is All), each with its count;
// choices with no items are left out (unless chosen)
export function FilterChips({ label, value = "", options, total, onChange }) {
  const shown = options.filter(([v, , n]) => n > 0 || v === value);
  if (shown.length < 2 && !value) return null;
  return (
    <div className="fchips" role="group" aria-label={label}>
      {label && <span className="fchips-label">{label}</span>}
      <button className={"fchip" + (!value ? " on" : "")} aria-pressed={!value} onClick={() => onChange("")}>
        All <span className="fchip-n">{total}</span>
      </button>
      {shown.map(([v, l, n]) => (
        <button
          key={v}
          className={"fchip" + (value === v ? " on" : "")}
          aria-pressed={value === v}
          title={l}
          onClick={() => onChange(value === v ? "" : v)}
        >
          <span className="fchip-l">{l}</span> <span className="fchip-n">{n}</span>
        </button>
      ))}
    </div>
  );
}
