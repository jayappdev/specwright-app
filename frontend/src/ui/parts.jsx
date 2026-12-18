// Shared parts: the small pieces every screen draws the same way. Each part
// takes words and data, never colours or sizes; a variant is a prop, not a
// new class. The style (Workbench, Spatial canvas, …) decides how a part
// looks, so a screen that uses one gets every style's look for free.
// scripts/parts-check.mjs (part of `npm run lint`) stops new hand-made
// badges, spinners, tab rows and dialog scrims.
//
// This file imports nothing from ../ui.jsx, which re-exports these, so the
// two never import each other.
import { useEffect, useId, useState } from "react";
import { windowOf } from "../lib/windowing.js";
import { useLayer } from "../shortcuts.js";

const cx = (...c) => c.filter(Boolean).join(" ");

// The tones a badge can take. "new" marks something new in this release.
export const BADGE_TONES = ["ok", "warn", "info", "danger", "new"];

// Badge: a short label beside a title (a kind, a count, a state).
//   tone: one of BADGE_TONES; none for a plain grey label
//   className: extra classes a screen still needs for placement
export function Badge({ tone, className, children, ...rest }) {
  return (
    <span className={cx("badge", BADGE_TONES.includes(tone) && "badge-" + tone, className)} {...rest}>
      {children}
    </span>
  );
}

// Spinner: something is being worked on. Beside words that say what, it is
// decoration and hidden from screen readers; on its own, give it a label.
export function Spinner({ label, className }) {
  return label ? (
    <span className={cx("spinner", className)} role="status" aria-label={label} />
  ) : (
    <span className={cx("spinner", className)} aria-hidden="true" />
  );
}

// Kbd: a key or key combination, as a shortcut hint ("⌘K", "Ctrl+Enter").
export function Kbd({ children }) {
  return <kbd>{children}</kbd>;
}

// Field: a label above a control, with a hint or an error under it. The
// label points at the control by id, so a click on it focuses the control.
//   children: (id) => control, or a control that takes the given id itself
export function Field({ label, hint, error, className, children }) {
  const id = useId();
  const hintId = hint || error ? id + "-hint" : undefined;
  return (
    <div className={cx("field", error && "has-error", className)}>
      <label htmlFor={id}>{label}</label>
      {typeof children === "function" ? children(id, hintId) : children}
      {(error || hint) && (
        <span id={hintId} className={error ? "field-msg field-error" : "field-msg muted"}>
          {error || hint}
        </span>
      )}
    </div>
  );
}

// ListRow: one row of a list: an icon, a title, a line under it and
// something at the end (a badge, a time, buttons). With onClick the row is
// a button; `selected` marks the one shown in a details panel.
export function ListRow({ icon, title, sub, trailing, selected, onClick, className }) {
  const body = (
    <>
      {icon && (
        <span className="lrow-icon" aria-hidden="true">
          {icon}
        </span>
      )}
      <span className="lrow-text">
        <span className="lrow-title">{title}</span>
        {sub && <span className="lrow-sub muted">{sub}</span>}
      </span>
      {trailing && <span className="lrow-end">{trailing}</span>}
    </>
  );
  const cls = cx("lrow", selected && "on", className);
  return onClick ? (
    <button type="button" className={cls} aria-current={selected ? "true" : undefined} onClick={onClick}>
      {body}
    </button>
  ) : (
    <div className={cls}>{body}</div>
  );
}

// StateView: what a list or panel shows when it has nothing to show yet:
// loading, an error with Try again, or empty with the next thing to do.
// With none of those it shows its children.
//   loading: true while the first load runs
//   error: the message when it failed; onRetry adds Try again
//   empty: { title, text, action: [label, onClick] } when there is nothing
export function StateView({ loading, error, onRetry, empty, children }) {
  if (loading)
    return (
      <div className="state-view" aria-busy="true">
        <Spinner /> <span className="muted">Loading…</span>
      </div>
    );
  if (error)
    return (
      <div className="state-view banner error" role="alert">
        <span>{error}</span>
        {onRetry && (
          <button type="button" className="btn secondary" onClick={onRetry}>
            Try again
          </button>
        )}
      </div>
    );
  if (empty)
    return (
      <div className="state-view empty-state compact" role="status">
        {empty.title && <b className="empty-title">{empty.title}</b>}
        {empty.text && <p className="muted">{empty.text}</p>}
        {empty.action && (
          <button type="button" className="btn primary" onClick={empty.action[1]}>
            {empty.action[0]}
          </button>
        )}
      </div>
    );
  return children;
}

// Stepper: numbered steps, done ones ticked. A step is a button when
// onPick is given and the step may be opened (done, current, or `open`).
//   steps: [{ id, label, done, open }]
export function Stepper({ steps, current, onPick, label = "Steps" }) {
  return (
    <ol className="stepper" aria-label={label}>
      {steps.map((s, i) => {
        const on = s.id === current;
        const state = on ? "current" : s.done ? "done" : "next";
        const can = onPick && !on && (s.done || s.open);
        const inner = (
          <>
            <span className="stepper-n" aria-hidden="true">
              {s.done && !on ? "✓" : i + 1}
            </span>
            <span className="stepper-label">{s.label}</span>
          </>
        );
        return (
          <li key={s.id} className={"stepper-step " + state} aria-current={on ? "step" : undefined}>
            {can ? (
              <button type="button" onClick={() => onPick(s.id)}>
                {inner}
              </button>
            ) : (
              inner
            )}
          </li>
        );
      })}
    </ol>
  );
}

// Toolbar: a row of controls above a list or a canvas. Search and filters
// sit at the start, actions at the end (`end`).
export function Toolbar({ children, end, label, className }) {
  return (
    <div className={cx("toolbar", className)} role="toolbar" aria-label={label}>
      <div className="toolbar-start">{children}</div>
      {end && <div className="toolbar-end">{end}</div>}
    </div>
  );
}

// SearchBox: a search field with its magnifier and a clear button.
export function SearchBox({ value, onChange, placeholder = "Search", label, className }) {
  return (
    <span className={cx("search-box", className)}>
      <svg viewBox="0 0 16 16" aria-hidden="true" className="search-box-icon">
        <circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" strokeWidth="1.5" />
        <path d="M10.5 10.5 14 14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
      </svg>
      <input
        type="search"
        value={value}
        placeholder={placeholder}
        aria-label={label || placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
      {value && (
        <button
          type="button"
          className="search-box-clear"
          aria-label="Clear the search"
          onClick={() => onChange("")}
        >
          ×
        </button>
      )}
    </span>
  );
}

// SidePanel: details beside a list or a canvas, with a title and Close.
// Under 900 px wide the style turns it into a drawer over the screen.
export function SidePanel({ title, onClose, actions, className, children }) {
  const id = useId();
  return (
    <aside className={cx("side-panel", className)} aria-labelledby={id}>
      <header className="side-panel-head">
        <h3 id={id}>{title}</h3>
        {actions}
        {onClose && (
          <button type="button" className="icon-btn" aria-label="Close" title="Close" onClick={onClose}>
            ×
          </button>
        )}
      </header>
      <div className="side-panel-body">{children}</div>
    </aside>
  );
}

// Window: the dimmed scrim and the box of a dialog that draws its own
// header (a prompt from a running step, a big editor). It is a layer
// (shortcuts.js), so Esc runs onClose wherever the focus is, and a11y.js
// keeps Tab inside it. Without onClose, Esc does nothing: the dialog must
// be answered. Use Modal (ui.jsx) for an ordinary dialog with a title bar.
//   as: "form" for a box that is a form (with onSubmit)
//   role: "alertdialog" for a question about something risky
//   bare: a box with only its own classes (a full-screen workspace such as
//     the Flow wizard), not a card
//   size: "s", "m" or "l": the width Spatial canvas gives it (440, 520 or
//     720 px); without it the box keeps the width its own classes give
export function Window({
  bare = false,
  size,
  as: Box = "div",
  className,
  role = "dialog",
  scrimClass,
  onClose,
  labelledBy,
  describedBy,
  children,
  ...rest
}) {
  useLayer(true, (e) => (onClose ? onClose(e) : false));
  return (
    <div className={cx("modal-scrim", scrimClass)} role="presentation">
      <Box
        className={cx(!bare && "card modal", size && "win-" + size, className)}
        role={role}
        aria-modal="true"
        aria-labelledby={labelledBy}
        aria-describedby={describedBy}
        {...rest}
      >
        {children}
      </Box>
    </div>
  );
}

// Drawer: a tall panel that slides over the screen from the right (edit a
// rule, a skill, a link). A click beside it or Esc runs onClose (return
// false to stay open, e.g. while the AI writes); keys are the extra
// shortcuts it takes while open (see useLayer in shortcuts.js).
export function Drawer({ className, labelledBy, onClose, keys, children }) {
  useLayer(true, (e) => onClose(e), keys);
  return (
    <div className="drawer-scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose(e)}>
      <aside className={cx("drawer", className)} role="dialog" aria-modal="true" aria-labelledby={labelledBy}>
        {children}
      </aside>
    </div>
  );
}

// useWindowed: for a list of `count` rows of `rowH` pixels, the rows to
// draw now (lib/windowing.js). ref goes on the list's own element; the
// hook follows whichever box around it scrolls. Short lists (under
// `from` rows) are drawn whole.
export function useWindowed(ref, count, rowH, from = 200) {
  const [win, setWin] = useState({ start: 0, end: Math.min(count, from), padTop: 0, padBottom: 0 });
  const on = count >= from;
  useEffect(() => {
    if (!on || !ref.current) return undefined;
    const el = ref.current;
    let box = el.parentElement;
    while (box && box !== document.body && !/(auto|scroll)/.test(getComputedStyle(box).overflowY))
      box = box.parentElement;
    const scroller =
      box && box !== document.body ? box : document.scrollingElement || document.documentElement;
    let frame = 0;
    const measure = () => {
      frame = 0;
      const offset =
        el.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop;
      setWin(windowOf({ scrollTop: scroller.scrollTop, viewH: scroller.clientHeight, offset, count, rowH }));
    };
    const later = () => (frame ||= requestAnimationFrame(measure));
    measure();
    scroller.addEventListener("scroll", later, { passive: true });
    window.addEventListener("resize", later);
    return () => {
      cancelAnimationFrame(frame);
      scroller.removeEventListener("scroll", later);
      window.removeEventListener("resize", later);
    };
  }, [on, count, rowH]);
  return on ? win : { start: 0, end: count, padTop: 0, padBottom: 0 };
}
