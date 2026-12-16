// Settings › About this build: which edition this build of the app is, and
// which optional features it has (internal/features). They are chosen when
// the app is built; nothing here changes them.
import { S } from "../store.js";
import { Icon } from "../ui.jsx";

const SAYS = {
  "Owner edition": "Every feature, in a build signed with the Product Owner’s key.",
  Development: "A development build: every feature is on.",
  Core: "The core app: designing and running flows, tools and the Spec workflow.",
  Custom: "The core app and the features below.",
};

export function EditionAbout() {
  const e = S.edition;
  if (!e) return <p className="muted">Reading what this build has…</p>;
  return (
    <div className="card edition-about">
      <h3>{e.name}</h3>
      <p className="muted">{SAYS[e.name] || ""}</p>
      {e.problem && (
        <p className="banner warn" role="status">
          {e.problem}
        </p>
      )}
      <ul className="edition-list" aria-label="Optional features">
        {(e.all || []).map((f) => {
          const on = e.on.includes(f.id);
          return (
            <li key={f.id} className={on ? "on" : "off"}>
              {on ? <Icon.check /> : <Icon.minus />} {f.label}
              {!on && <small className="muted"> · not in this build</small>}
            </li>
          );
        })}
      </ul>
      <p className="muted">
        Features are chosen when the app is built, not here. For more of them, ask whoever gave you the app
        for another build.
      </p>
      {e.commit && (
        <p className="muted">
          Built from <code className="inline-code">{e.commit.slice(0, 12)}</code>
          {e.commit.endsWith("+changes") ? " with changes not yet committed" : ""}
        </p>
      )}
    </div>
  );
}
