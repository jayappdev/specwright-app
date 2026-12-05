// Tools › Describe: what the tool should do, where it runs and what it
// connects to; the AI writes it from this.
import { ModelPicker } from "../../ModelPicker.jsx";
import { update } from "../../store.js";
import { Icon, Chip } from "../../ui.jsx";
import { AiProgress } from "../../AiProgress.jsx";
import {
  EXAMPLES,
  CONNECTS,
  RUNS_IN,
  installed,
  PRIORITY,
  generate,
  manualDraft,
  GEN_PHASES,
} from "./model.jsx";

export function DescribeStage({ tb, set }) {
  return (
    <div className="card">
      <h3>What should the tool do?</h3>
      <p className="wf-desc">
        Describe it in plain language. The AI writes the script, the parameters and the list of secrets it
        needs. You review everything before it is saved.
      </p>
      <textarea
        rows={4}
        placeholder={"e.g. " + EXAMPLES[0]}
        disabled={!!tb.gen}
        value={tb.prompt}
        onChange={(e) => set("prompt", e.target.value)}
      />
      <div className="chips" style={{ marginTop: 8 }}>
        {EXAMPLES.map((e) => (
          <Chip key={e} onClick={() => set("prompt", e)}>
            {e.split(" ").slice(0, 5).join(" ")}…
          </Chip>
        ))}
      </div>
      <div className="two-col" style={{ marginTop: 12 }}>
        <div>
          <h4 style={{ marginTop: 0 }}>Connects to</h4>
          <div className="chips">
            {CONNECTS.map(([v, l]) => (
              <Chip
                key={v}
                on={tb.connects.includes(v)}
                onClick={() => {
                  if (v === "none") tb.connects = ["none"];
                  else {
                    tb.connects = tb.connects.filter((c) => c !== "none");
                    tb.connects = tb.connects.includes(v)
                      ? tb.connects.filter((c) => c !== v)
                      : [...tb.connects, v];
                    if (!tb.connects.length) tb.connects = ["none"];
                  }
                  update();
                }}
              >
                {l}
              </Chip>
            ))}
          </div>
        </div>
        <label className="field">
          <h4 style={{ marginTop: 0 }}>Runs in</h4>
          <select value={tb.runsIn} onChange={(e) => set("runsIn", e.target.value)}>
            {RUNS_IN.map((r) => (
              <option key={r} value={r}>
                {r === "Auto"
                  ? `Auto (${installed()[0] || "Bash"})`
                  : installed().includes(r) || r === "Python"
                    ? r
                    : r + " (not installed)"}
              </option>
            ))}
          </select>
          <small className="muted">
            Auto prefers {PRIORITY.join(" → ")} and uses the first one installed on this computer.
          </small>
        </label>
      </div>
      <div className="row-actions">
        <button className="btn primary" disabled={!!tb.gen} onClick={() => generate(false)}>
          {tb.gen ? "Generating…" : "Generate tool with AI"}
        </button>
        <ModelPicker
          value={tb.genModel || ""}
          onChange={(v) => set("genModel", v)}
          label="Model for writing the tool"
          disabled={!!tb.gen}
        />
        <button
          className="btn secondary"
          onClick={() => {
            tb.draft = manualDraft();
            tb.stage = "review";
            tb.test = null;
            tb.direct = false;
            tb.direct = false;
            update();
          }}
        >
          Write the script myself
        </button>
      </div>
      {tb.gen && (
        <div className="transcript" style={{ minHeight: 0, marginTop: 10 }}>
          <div className="transcript-inner">
            {tb.gen.lines.map((l, k) => (
              <div className="row note" key={k}>
                <Icon.check />
                <span>{l}</span>
              </div>
            ))}
            <AiProgress phases={GEN_PHASES} />
          </div>
        </div>
      )}
    </div>
  );
}
