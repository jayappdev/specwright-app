// SkillPicker: the skills a flow, an AI step or a chat uses, from Library ›
// Skills. Each chosen skill is read first ("Always") or only listed for the
// AI to read when it needs it ("On demand"), at its current version or a
// saved one (core skilluse.go). value: [{path, name, mode?, version?}].
// Skills chosen that are not in the library (an attached .md file) stay
// listed, to remove.
import { S } from "../store.js";
import { FileLink } from "../FileLinks.jsx";

export const skillLibrary = () => (S.ws?.libraries || []).filter((l) => l.kind === "skill");

export function SkillPicker({ value = [], onChange, empty = "No skills in this project yet." }) {
  const library = skillLibrary();
  const find = (p) => value.find((s) => s.path === p);
  const put = (path, patch) =>
    onChange(
      value.map((s) => {
        if (s.path !== path) return s;
        const n = { ...s, ...patch };
        if (!n.mode) delete n.mode;
        if (!n.version) delete n.version;
        return n;
      }),
    );
  const toggle = (l) =>
    onChange(
      find(l.path) ? value.filter((s) => s.path !== l.path) : [...value, { path: l.path, name: l.name }],
    );
  const others = value.filter((s) => !library.some((l) => l.path === s.path));
  return (
    <ul className="fl-checks sk-pick">
      {library.map((l) => {
        const s = find(l.path);
        return (
          <li key={l.id || l.path}>
            <label className="check" title={l.note}>
              <input type="checkbox" checked={!!s} onChange={() => toggle(l)} /> <b>{l.name}</b>{" "}
              <span className="muted">{l.scope === "global" ? "organisation" : "project"}</span>
            </label>
            {s && <SkillUse l={l} s={s} set={(patch) => put(l.path, patch)} />}
          </li>
        );
      })}
      {others.map((s) => (
        <li key={s.path}>
          <label className="check">
            <input
              type="checkbox"
              checked
              onChange={() => onChange(value.filter((x) => x.path !== s.path))}
            />{" "}
            <FileLink path={s.path}>{s.name || s.path}</FileLink> <span className="muted">attached</span>
          </label>
          <SkillUse s={s} set={(patch) => put(s.path, patch)} />
        </li>
      ))}
      {!library.length && !value.length && <li className="muted">{empty}</li>}
    </ul>
  );
}

// the mode and version of one chosen skill
function SkillUse({ l, s, set }) {
  const versions = l?.scope === "project" ? l.versions || [] : [];
  return (
    <span className="lib-use">
      <select
        aria-label={"How " + (s.name || s.path) + " is used"}
        title="Always: the AI reads it first. On demand: only its name and description are listed; the AI reads it when it needs it (less context)."
        value={s.mode || ""}
        onChange={(e) => set({ mode: e.target.value })}
      >
        <option value="">Always</option>
        <option value="demand">On demand</option>
      </select>
      {(versions.length > 0 || s.version) && (
        <select
          aria-label={"Version of " + (s.name || s.path)}
          title="Which saved version to use (Library › Skills)"
          value={s.version || ""}
          onChange={(e) => set({ version: e.target.value })}
        >
          <option value="">Current{l?.version ? ` (${l.version})` : ""}</option>
          {versions.map((v) => (
            <option key={v} value={v}>
              {v}
            </option>
          ))}
          {s.version && !versions.includes(s.version) && (
            <option value={s.version}>{s.version} (deleted: the current one is used)</option>
          )}
        </select>
      )}
    </span>
  );
}
