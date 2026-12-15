// An AI step that answers each item of its input on its own, several items
// to a prompt, instead of a Loop that starts one AI call per item
// (internal/flowrun/batch.go). Its result is a JSON array of
// {item, answer}.
import { SPLIT_MODES } from "./model.jsx";

const SPLITS = SPLIT_MODES.filter(([m]) => m !== "regex");

export function PerItemEditor({ n, set }) {
  return (
    <div className="field fl-field fl-peritem">
      <label className="check">
        <input
          type="checkbox"
          checked={!!n.perItem}
          onChange={(e) => set("perItem", e.target.checked || undefined)}
        />{" "}
        Answer each item of the input on its own
      </label>
      {n.perItem && (
        <>
          <small className="muted">
            Faster and cheaper than a Loop around this step: several items go in one prompt. Say in the prompt
            what to do with each item; the items are added below it. The result is a list of each item with
            its answer.
          </small>
          <span className="fl-trigger-every">
            Split
            <select
              value={n.split || "auto"}
              aria-label="Split the input into items"
              onChange={(e) => set("split", e.target.value === "auto" ? undefined : e.target.value)}
            >
              {SPLITS.map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </span>
          <span className="fl-trigger-every">
            <input
              type="number"
              min={1}
              max={100}
              value={n.batchSize || 20}
              aria-label="Items per prompt"
              onChange={(e) => set("batchSize", Math.max(1, Math.min(100, +e.target.value || 20)))}
            />
            items per prompt
          </span>
        </>
      )}
    </div>
  );
}
