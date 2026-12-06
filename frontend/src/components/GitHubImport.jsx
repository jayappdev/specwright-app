// Import skills from GitHub: a repository or a folder in it is fetched, its
// skills (folders with a SKILL.md) are listed, and the chosen ones are
// copied into the project's skills (.codegen/skills/project/<name>/).
//   openGitHubImport({ onDone: (libs) => … })
import { useEffect, useRef, useState } from "react";
import { backend } from "../backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon } from "../ui.jsx";
import { parseGitHub, GITHUB_HINT } from "../github.js";

export function openGitHubImport(o = {}) {
  S.ghImport = { onDone: o.onDone, key: Date.now() };
  update();
}

export function GitHubImportDialog() {
  const k = S.ghImport;
  const [link, setLink] = useState("");
  const [busy, setBusy] = useState(""); // "find" | "import"
  const [list, setList] = useState(null);
  const [chosen, setChosen] = useState(new Set());
  const [replace, setReplace] = useState(false);
  const [err, setErr] = useState("");
  const field = useRef(null);
  useEffect(() => {
    if (!k) return;
    setLink("");
    setList(null);
    setChosen(new Set());
    setReplace(false);
    setErr("");
    setTimeout(() => field.current?.focus(), 20);
  }, [k?.key]);
  useEffect(() => {
    if (!k) return;
    const key = (e) => {
      if (e.key === "Escape" && !busy) {
        e.preventDefault();
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  }, [k?.key, busy]);
  if (!k) return null;
  const close = () => {
    S.ghImport = null;
    update();
  };
  const find = async () => {
    const g = parseGitHub(link);
    if (!g) return setErr(`That is not a GitHub link: use ${GITHUB_HINT}.`);
    setErr("");
    setBusy("find");
    setList(null);
    try {
      const l = await backend.GitHubSkills(g.link);
      setList(l);
      // the new ones are ticked; one the project already has waits for Replace
      setChosen(new Set(l.skills.filter((x) => !x.exists && !x.problem).map((x) => x.name)));
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy("");
    }
  };
  const skills = list?.skills || [];
  const picked = skills.filter((x) => chosen.has(x.name));
  const clash = picked.filter((x) => x.exists);
  const scripts = picked.reduce((n, x) => n + (x.scripts || 0), 0);
  const toggle = (name) => {
    const n = new Set(chosen);
    n.has(name) ? n.delete(name) : n.add(name);
    setChosen(n);
  };
  const usable = skills.filter((x) => !x.problem);
  const all = usable.length > 0 && usable.every((x) => chosen.has(x.name));
  const doImport = async () => {
    if (!picked.length) return;
    if (clash.length && !replace)
      return toast(
        `The project already has ${clash.map((x) => x.name).join(", ")}: tick Replace, or untick ${clash.length === 1 ? "it" : "them"}.`,
        "error",
      );
    setBusy("import");
    try {
      const libs = await backend.ImportGitHubSkills({
        link: list.source,
        names: picked.map((x) => x.name),
        replace,
      });
      if (S.ws && libs) S.ws.libraries = libs;
      S.knSkills = (libs || []).filter((x) => x.kind === "skill");
      toast(
        `Imported ${picked.length === 1 ? "the skill " + picked[0].name : picked.length + " skills"} from ${parseGitHub(list.source)?.label || "GitHub"}.`,
      );
      k.onDone?.(libs);
      close();
    } catch (e) {
      toast(errMsg(e), "error");
      setBusy("");
    }
  };
  const label = list && parseGitHub(list.source)?.label;
  return (
    <div
      className="modal-backdrop dlg-backdrop"
      onMouseDown={(x) => x.target === x.currentTarget && !busy && close()}
    >
      <div
        className="dlg ct-dlg ghi-dlg"
        role="dialog"
        aria-modal="true"
        aria-label="Import skills from GitHub"
      >
        <header className="ct-head">
          <span className="ct-icon" aria-hidden="true">
            <Icon.repo />
          </span>
          <div>
            <h3>Import skills from GitHub</h3>
            <p className="muted">
              A repository or a folder in it. Each folder with a <code className="inline-code">SKILL.md</code>{" "}
              becomes a project skill. A private repository uses your own git sign-in.
            </p>
          </div>
        </header>

        <form
          className="ghi-find"
          onSubmit={(e) => {
            e.preventDefault();
            if (!busy) find();
          }}
        >
          <input
            ref={field}
            value={link}
            aria-label="GitHub link"
            placeholder="https://github.com/owner/repo/tree/main/skills"
            onChange={(e) => (setLink(e.target.value), setErr(""))}
            disabled={!!busy}
          />
          <button className="btn secondary" type="submit" disabled={!!busy || !link.trim()}>
            {busy === "find" ? (
              <>
                <span className="spinner" aria-hidden="true" /> Fetching…
              </>
            ) : (
              <>
                <Icon.search /> Find skills
              </>
            )}
          </button>
        </form>
        {err && (
          <p className="ghi-err" role="alert">
            {err}
          </p>
        )}

        {list && (
          <section className="ct-sec">
            <div className="ct-sec-head">
              <h4>
                {skills.length} skill{skills.length === 1 ? "" : "s"} in {label}
                {list.commit && <span className="muted ghi-commit"> @ {list.commit.slice(0, 7)}</span>}
              </h4>
              {usable.length > 1 && (
                <label className="ghi-all">
                  <input
                    type="checkbox"
                    checked={all}
                    onChange={() => setChosen(all ? new Set() : new Set(usable.map((x) => x.name)))}
                  />
                  All
                </label>
              )}
            </div>
            <ul className="ghi-list">
              {skills.map((x) => (
                <li key={x.name} className={x.problem ? "off" : ""}>
                  <label>
                    <input
                      type="checkbox"
                      disabled={!!x.problem || !!busy}
                      checked={chosen.has(x.name)}
                      onChange={() => toggle(x.name)}
                    />
                    <span className="ghi-main">
                      <span className="ghi-name">
                        <b>{x.name}</b>
                        {x.exists && (
                          <span
                            className="badge badge-warn"
                            title="The project already has a skill with this name"
                          >
                            in the project
                          </span>
                        )}
                        {x.scripts > 0 && (
                          <span className="badge" title="Review scripts before an AI runs them">
                            {x.scripts} script{x.scripts === 1 ? "" : "s"}
                          </span>
                        )}
                      </span>
                      {x.desc && <span className="ghi-desc">{x.desc}</span>}
                      <span className="ghi-meta muted">
                        {x.path || "(the root)"} · {x.files?.length || 0} file
                        {x.files?.length === 1 ? "" : "s"}
                      </span>
                      {x.problem && <span className="ghi-err">{x.problem}</span>}
                    </span>
                  </label>
                </li>
              ))}
            </ul>
            {clash.length > 0 && (
              <label className="ghi-replace">
                <input type="checkbox" checked={replace} onChange={(e) => setReplace(e.target.checked)} />
                <span>
                  Replace {clash.map((x) => x.name).join(", ")} (the project's{" "}
                  {clash.length === 1 ? "copy goes" : "copies go"} to the trash)
                </span>
              </label>
            )}
            {scripts > 0 && (
              <p className="ghi-warn">
                <Icon.warn /> {scripts} script{scripts === 1 ? "" : "s"} come{scripts === 1 ? "s" : ""} with{" "}
                {picked.length === 1 ? "this skill" : "these skills"}: read {scripts === 1 ? "it" : "them"}{" "}
                before an AI runs {scripts === 1 ? "it" : "them"}.
              </p>
            )}
          </section>
        )}

        <div className="row-actions dlg-actions">
          <button className="btn secondary" onClick={close} disabled={!!busy}>
            Cancel
          </button>
          <button className="btn primary" onClick={doImport} disabled={!!busy || !picked.length}>
            {busy === "import" ? (
              <>
                <span className="spinner" aria-hidden="true" /> Importing…
              </>
            ) : (
              <>
                <Icon.download /> Import{picked.length ? ` ${picked.length}` : ""}
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  );
}
