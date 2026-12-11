import { update, toast, saveWorkflow } from "../../store.js";
import { FileDrop, saveDropped } from "../../Attachments.jsx";
import { OPTS } from "./actions.js";

// the heading the step's input lists dropped files under
const FILES_HEAD = "Files (saved in the project; read them):";

// the step's inputs (with dropped files), its instructions for the agent and what it may use (rules, skills, tools)
export function StepEditor({ edit, editable, opts, st }) {
  return (
    <div className="two-col">
      <FileDrop
        className="card"
        disabled={!editable}
        label="Drop files to give them to this step"
        onFiles={async (files) => {
          // saved in the project; the input lists them, so the agent opens them
          const saved = await saveDropped(files);
          if (!saved.length) return;
          const list = saved.map((f) => "- `" + f.path + "`").join("\n");
          const now = st.input.trimEnd();
          edit(
            "input",
            now.includes(FILES_HEAD)
              ? now + "\n" + list
              : (now ? now + "\n\n" : "") + FILES_HEAD + "\n" + list,
          );
          toast(
            saved.length === 1
              ? `${saved[0].name} is saved in the project and listed in the ${st.title} step's input.`
              : `${saved.length} files are saved in the project and listed in the ${st.title} step's input.`,
          );
        }}
      >
        <div className="card-head">
          <span className="card-index">1</span>
          <h3>Inputs</h3>
          {st.input.trim() ? (
            <span className="badge badge-ok">collected</span>
          ) : (
            <span className="badge">needed</span>
          )}
        </div>
        <p className="wf-desc">
          {st.ask}. Passed to <code className="inline-code">{st.cmd}</code> as its argument. Drop files here
          to give them to the step.
        </p>
        <textarea
          rows={5}
          placeholder={st.placeholder}
          disabled={!editable}
          value={st.input}
          onChange={(e) => edit("input", e.target.value)}
        />
      </FileDrop>
      <div className="card">
        <div className="card-head">
          <span className="card-index">2</span>
          <h3>Instructions for the agent</h3>
          {st.template && (
            <button className="link" onClick={() => edit("instructions", st.template)}>
              Use template
            </button>
          )}
        </div>
        <p className="wf-desc">
          How the agent should work on this step. Sent with the command; not part of the spec.
        </p>
        <textarea
          rows={5}
          placeholder={st.template}
          disabled={!editable}
          value={st.instructions}
          onChange={(e) => edit("instructions", e.target.value)}
        />
        <ul className="lib-list">
          {OPTS.map(([k, l, d]) => (
            <li key={k}>
              <input
                type="checkbox"
                id={"opt-" + k}
                checked={!!opts[k]}
                disabled={!editable}
                onChange={(e) => {
                  opts[k] = e.target.checked;
                  update();
                  saveWorkflow();
                }}
              />
              <label className="grow" htmlFor={"opt-" + k}>
                {l}
                <small>{d()}</small>
              </label>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
