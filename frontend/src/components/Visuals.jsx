// Visuals: the charts, tables and pages an answer made, shown under it —
// each drawn from its saved file, with Open (the side preview) — so a
// request for charts shows them, not only where they were saved.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { Icon } from "../ui.jsx";
import { RenderPreview } from "../ContentView.jsx";
import { openPreview } from "../FileLinks.jsx";

const SHOWN = /\.(svg|html?)$/i;

function Visual({ path }) {
  const [text, setText] = useState(null);
  useEffect(() => {
    let on = true;
    backend
      .ReadFile(path)
      .then((t) => on && setText(t || ""))
      .catch(() => on && setText(""));
    return () => {
      on = false;
    };
  }, [path]);
  const name = path.split("/").pop();
  return (
    <figure className="vis">
      <div className="vis-frame">
        {text === null ? (
          <span className="spinner" aria-label="Loading" />
        ) : text ? (
          <RenderPreview text={text} format="html" />
        ) : (
          <p className="muted">Could not read {name}.</p>
        )}
      </div>
      <figcaption className="vis-cap">
        <span className="vis-name" title={path}>
          {name}
        </span>
        <button
          className="vis-open"
          onClick={() => openPreview(path)}
          title={"Open " + path + " in the preview"}
        >
          <Icon.panelR /> Open
        </button>
      </figcaption>
    </figure>
  );
}

// files: saved paths (activity.js savedFiles); PNG copies of an SVG are
// listed as links, not drawn twice
export function Visuals({ files }) {
  const shown = (files || []).filter((f) => SHOWN.test(f));
  const others = (files || []).filter((f) => !SHOWN.test(f));
  if (!shown.length && !others.length) return null;
  return (
    <div className="visuals">
      {shown.length > 0 && (
        <div className={"vis-grid" + (shown.length === 1 ? " is-one" : "")}>
          {shown.map((f) => (
            <Visual key={f} path={f} />
          ))}
        </div>
      )}
      {others.length > 0 && (
        <div className="vis-others">
          {others.map((f) => (
            <button key={f} className="vis-file" onClick={() => openPreview(f)} title={"Open " + f}>
              <Icon.file /> {f.split("/").pop()}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
