// The Presentation step's style: a small slide per style, drawn in its
// colours and typefaces (core PresentationStyles: the built-in styles and
// the person's own).
import { backend } from "../../api/backend.js";
import { update } from "../../store.js";

let loaded = null; // { styles, dir, problems }
let loading = false;

function load() {
  if (loaded || loading) return;
  loading = true;
  backend
    .PresentationStyles()
    .then((r) => {
      loaded = r || { styles: [] };
    })
    .catch(() => {
      loaded = { styles: [] };
    })
    .finally(() => {
      loading = false;
      update();
    });
}

// reloadDeckStyles: read the styles again (a file was added to the folder)
export function reloadDeckStyles() {
  loaded = null;
  load();
}

export function DeckStylePick({ value, onChange }) {
  load();
  const styles = loaded?.styles || [];
  const current = value || styles[0]?.name || "";
  // a value written by hand or filled from another step ({{…}}) stays editable
  const known = !value || styles.some((s) => s.name === value);
  return (
    <div className="deck-styles">
      <div className="deck-style-row" role="radiogroup" aria-label="Presentation style">
        {styles.map((s) => {
          const c = s.colors || {};
          return (
            <button
              key={s.name}
              type="button"
              role="radio"
              aria-checked={known && s.name === current}
              className={"deck-style" + (known && s.name === current ? " on" : "")}
              title={s.about}
              onClick={() => onChange(s.name)}
            >
              <span
                className="deck-style-slide"
                style={{ background: c.paper, color: c.ink, fontFamily: s.body }}
              >
                <span className="deck-style-cover" style={{ background: c.deep, color: c["on-deep"] }}>
                  <b style={{ fontFamily: s.display }}>Aa</b>
                  <i style={{ background: c["accent-on-deep"] }} />
                </span>
                <span className="deck-style-body">
                  <b style={{ fontFamily: s.display }}>Title</b>
                  <i style={{ background: c.accent }} />
                  <i style={{ background: c.soft }} />
                </span>
              </span>
              <span className="deck-style-name">
                {s.name}
                {s.custom ? " · yours" : ""}
              </span>
            </button>
          );
        })}
      </div>
      {!known && (
        <input
          type="text"
          className="u-mono"
          value={value}
          aria-label="Style"
          onChange={(e) => onChange(e.target.value)}
        />
      )}
      {loaded?.dir && (
        <p className="hint">
          Your own style: a .json file in <code className="inline-code">{loaded.dir}</code>, such as{" "}
          <code className="inline-code" data-nofile>
            {'{"base": "studio", "colors": {"accent": "#d4002a"}}'}
          </code>
          .{" "}
          <button type="button" className="link" onClick={reloadDeckStyles}>
            Reload styles
          </button>
        </p>
      )}
      {(loaded?.problems || []).map((p) => (
        <p key={p} className="hint deck-style-problem">
          Not read: {p}
        </p>
      ))}
    </div>
  );
}
