// Library › Skills: the project's skills and the organisation's, each with
// its files and, for project skills, its saved versions
// (core/skillversions.go). Importing from GitHub and editing SKILL.md save
// a version; "Use" puts a saved one back in the skill's folder. The Spec
// workflow chooses, per skill, "always" or "on demand" and a version
// (Wizard › Project skills); Flows › Start connects one from the + menu.
import { useEffect, useState } from "react";
import { backend } from "../api/backend.js";
import { S, update, toast, errMsg } from "../store.js";
import { Icon, EmptyState } from "../ui.jsx";
import { confirmDialog } from "../Dialog.jsx";
import { ago } from "../lib/time.js";
import { openGitHubImport } from "../components/GitHubImport.jsx";
import { openLibraryEditor, deleteLibrary } from "./LibraryEditor.jsx";
import { NeedWorkspace, SkillFiles } from "./Wizard.jsx";
import { FileDrop } from "../Attachments.jsx";
import { TagRow, TagFilter, loadItemTags, itemTags, skillTagKey } from "../ItemTags.jsx";
import { UseInSpec } from "../components/UseInSpec.jsx";

// dropped files: a skill's text, or a reason it is not one
const SCRIPT_RE = /\.(sh|bash|zsh|py|js|mjs|cjs|ts|rb|ps1|bat|cmd|go|pl)$/i;
const safeName = (n) => n.replace(/[^A-Za-z0-9._-]+/g, "-").replace(/^-+|-+$/g, "") || "file";
async function readText(f) {
  if (f.size > 2 << 20) throw new Error(`${f.name} is larger than 2 MB`);
  const t = await f.text();
  if (t.includes("\u0000")) throw new Error(`${f.name} is not a text file`);
  return t;
}

// newSkillFrom: a Markdown file dropped on Project skills opens a new skill
// with it as its SKILL.md, named from its name: line or its file name
async function newSkillFrom(files) {
  const md = files.find((f) => /\.(md|markdown)$/i.test(f.name));
  if (!md)
    return toast(
      "Drop a skill's SKILL.md (or another .md file) here to make a skill; drop other files on a skill to add them to it.",
    );
  try {
    const text = await readText(md);
    const named = /^---\n[\s\S]*?^name:\s*["']?([^"'\n]+)/m.exec(text)?.[1]?.trim();
    const base = /^skill\.md$/i.test(md.name) ? "" : md.name.replace(/\.[^.]+$/, "");
    await openLibraryEditor("project", "skill", null);
    if (S.libEdit) {
      S.libEdit.content = text;
      S.libEdit.name = safeName((named || base).toLowerCase());
      update();
    }
    if (files.length > 1)
      toast("Made a skill from " + md.name + "; save it, then drop the other files on it.");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// addToSkill: files dropped on a skill are saved in its folder: scripts in
// scripts/, the rest in docs/
async function addToSkill(l, files) {
  const done = [];
  for (const f of files) {
    const path = (SCRIPT_RE.test(f.name) ? "scripts/" : "docs/") + safeName(f.name);
    try {
      await backend.SaveSkillFile({ skill: l.name, path, content: await readText(f), oldPath: "" });
      done.push(path);
    } catch (e) {
      toast(`${f.name}: ${errMsg(e)}`, "error");
    }
  }
  if (done.length) {
    toast(`Added ${done.join(", ")} to ${l.name}.`);
    refresh();
  }
}

const vers = () => (S.skVers ||= {});

async function refresh() {
  try {
    const l = await backend.Libraries();
    if (S.ws) S.ws.libraries = l || [];
    S.knSkills = (l || []).filter((x) => x.kind === "skill");
  } catch (e) {
    toast(errMsg(e), "error");
  }
  update();
}

// call one of the version actions, then show its list and the skill's state
async function act(name, fn) {
  try {
    vers()[name] = await fn();
    await refresh();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

const loadVersions = (name) => act(name, () => backend.SkillVersions(name));

// how the Spec workflow uses a skill (Wizard › Project skills)
function workflowUse(l) {
  const p = S.ws?.profile || {};
  if (!(l.scope === "global" ? p.global : p.project)?.includes(l.id)) return "";
  const u = p.skillUse?.[l.id] || {};
  return (u.mode === "demand" ? "on demand" : "always") + (u.version ? ` · version ${u.version}` : "");
}

export function Skills() {
  useEffect(() => {
    if (S.ws) {
      refresh();
      loadItemTags(true);
    }
  }, [S.ws?.root]);
  if (!S.ws) return <NeedWorkspace what="skills" />;
  const tag = S.skillTag || "";
  const libs = (S.ws.libraries || []).filter(
    (l) => l.kind === "skill" && (!tag || itemTags(skillTagKey(l)).includes(tag)),
  );
  const project = libs.filter((l) => l.scope === "project"),
    org = libs.filter((l) => l.scope === "global");
  return (
    <section className="view kn-view">
      <div className="kn">
        <header className="kn-head">
          <div>
            <h1>Skills</h1>
            <p className="muted">
              Instructions the AI follows: how to write, which conventions to keep, what to check, with their
              own docs and scripts. Every import and edit is kept as a version, so you can go back or pin one.
              Use them in the Spec workflow (Project skills: always or on demand) or connect one on Flows ›
              Start.
            </p>
          </div>
        </header>
        <TagFilter
          prefix="skill:"
          value={tag}
          onChange={(t) => {
            S.skillTag = t;
            update();
          }}
        />

        <FileDrop className="kn-section" label="Drop a SKILL.md to make a skill of it" onFiles={newSkillFrom}>
          <div className="kn-section-head">
            <h2>
              <Icon.spark /> Project skills
            </h2>
            {/* none yet: the empty state below has these buttons */}
            {(project.length > 0 || tag) && (
              <span className="kn-head-actions">
                <button
                  className="btn secondary"
                  title="Copy skills from a GitHub repository into the project"
                  onClick={() => openGitHubImport()}
                >
                  <Icon.repo /> Import from GitHub…
                </button>
                <button className="btn" onClick={() => openLibraryEditor("project", "skill", null)}>
                  <Icon.plus /> New skill
                </button>
              </span>
            )}
          </div>
          {project.length ? (
            <div className="sk-list">
              {project.map((l) => (
                <SkillCard key={l.id} l={l} />
              ))}
            </div>
          ) : tag ? (
            <EmptyState compact title={`No project skills tagged #${tag}`} />
          ) : (
            <EmptyState
              compact
              icon={<Icon.repo />}
              title="No project skills yet"
              actions={[
                ["New skill", () => openLibraryEditor("project", "skill", null), true],
                ["Import from GitHub…", () => openGitHubImport()],
              ]}
            >
              Each skill is a folder (
              <code className="inline-code">.codegen/skills/project/&lt;name&gt;/</code>) with its SKILL.md,
              docs and scripts.
            </EmptyState>
          )}
        </FileDrop>

        <section className="kn-section">
          <div className="kn-section-head">
            <h2>
              <Icon.lock /> Organisation skills
            </h2>
            {S.admin?.unlocked && (
              <button className="btn secondary" onClick={() => ((S.view = "wizard"), update())}>
                Publish and edit
              </button>
            )}
          </div>
          <p className="muted kn-section-desc">
            Published by your admin for every project, signed and read-only here. Each publish is a new
            version.
          </p>
          {org.length ? (
            <div className="sk-list">
              {org.map((l) => (
                <article key={l.id} className={"kn-card sk-card" + (isOpen(l) ? " open" : "")}>
                  <SkillRow
                    l={l}
                    state={
                      l.managed ? (
                        <span className="badge badge-ok" title={"Signed by " + l.managed.signer}>
                          version {l.managed.version}
                        </span>
                      ) : (
                        <span
                          className="badge"
                          title="A file in this project only, not published by an admin"
                        >
                          local copy
                        </span>
                      )
                    }
                  />
                  {isOpen(l) && (
                    <div className="sk-body">
                      <TagRow tagKey={skillTagKey(l)} label={l.name} />
                      {workflowUse(l) && <p className="kn-stats muted">Spec workflow: {workflowUse(l)}</p>}
                      {l.files?.length > 0 && <SkillFiles l={l} scope="global" canEdit={false} />}
                      <code className="inline-code" data-file={l.path}>
                        {l.path}
                      </code>
                    </div>
                  )}
                </article>
              ))}
            </div>
          ) : tag ? (
            <EmptyState compact title={`No organisation skills tagged #${tag}`} />
          ) : (
            <EmptyState compact title="No organisation skills yet">
              Your admin has not published any.
            </EmptyState>
          )}
        </section>
      </div>
    </section>
  );
}

// Each skill is one row (name, what it is, its state); clicking it opens
// the rest, one skill at a time, so the list fits on a screen.
const isOpen = (l) => S.skOpen === l.id;
function SkillRow({ l, state }) {
  const open = isOpen(l);
  return (
    <button
      className="kn-card-top sk-row"
      aria-expanded={open}
      onClick={() => {
        S.skOpen = open ? null : l.id;
        update();
      }}
    >
      <span className="sk-caret" aria-hidden="true">
        {open ? "▾" : "▸"}
      </span>
      <b>{l.name}</b>
      {l.note && <span className="muted sk-note">{l.note}</span>}
      {state}
    </button>
  );
}

function SkillCard({ l }) {
  const [open, setOpen] = useState(false);
  const v = vers()[l.name];
  const use = workflowUse(l);
  const state = l.version ? (
    <span className="badge badge-ok" title="The skill's folder holds this saved version">
      version {l.version}
    </span>
  ) : l.versions?.length ? (
    <span className="badge badge-warn" title="Changed since the last saved version">
      changed
    </span>
  ) : (
    <span className="badge" title="No version saved yet">
      not saved
    </span>
  );
  return (
    <FileDrop
      className={"kn-card sk-card" + (isOpen(l) ? " open" : "")}
      label={`Drop files to add them to ${l.name}`}
      onFiles={(files) => addToSkill(l, files)}
    >
      <SkillRow l={l} state={state} />
      {isOpen(l) && (
        <div className="sk-body">
          <TagRow tagKey={skillTagKey(l)} label={l.name} />
          {use && <p className="kn-stats muted">Spec workflow: {use}</p>}
          <SkillFiles l={l} scope="project" canEdit />
          <div className="kn-card-acts">
            <UseInSpec kind="skill" id={l.id} />
            <button className="btn secondary btn-sm" onClick={() => openLibraryEditor("project", "skill", l)}>
              Edit
            </button>
            <button
              className="btn secondary btn-sm"
              aria-expanded={open}
              onClick={() => {
                if (!open) loadVersions(l.name);
                setOpen(!open);
              }}
            >
              <Icon.history /> Versions{l.versions?.length ? ` (${l.versions.length})` : ""}
            </button>
            <button
              className="btn secondary btn-sm"
              onClick={async () => {
                await deleteLibrary("project", l);
                refresh();
              }}
            >
              Delete
            </button>
          </div>
          {open && <Versions l={l} v={v} />}
        </div>
      )}
    </FileDrop>
  );
}

function Versions({ l, v }) {
  const [label, setLabel] = useState(""),
    [note, setNote] = useState("");
  if (!v) return <p className="muted">Loading versions…</p>;
  return (
    <div className="sk-versions">
      {v.changed && (
        <form
          className="sk-save"
          onSubmit={(e) => {
            e.preventDefault();
            act(l.name, () => backend.SaveSkillVersion(l.name, label, note)).then(() => {
              setLabel("");
              setNote("");
            });
          }}
        >
          <span className="muted">
            {v.versions.length ? "Changed since the last version:" : "No version saved yet:"}
          </span>
          <input
            aria-label="Version name"
            placeholder={`v${v.versions.length + 1}`}
            value={label}
            onChange={(e) => setLabel(e.target.value)}
          />
          <input
            aria-label="What changed"
            className="grow"
            placeholder="What changed (optional)"
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
          <button className="btn btn-sm" type="submit">
            Save version
          </button>
        </form>
      )}
      {v.versions.length ? (
        <table className="sk-vtable">
          <tbody>
            {v.versions.map((x) => (
              <tr key={x.version} className={x.current ? "on" : ""}>
                <td>
                  <b>{x.version}</b>
                  {x.current && <span className="badge badge-ok">in use</span>}
                </td>
                <td className="muted" title={new Date(x.saved).toLocaleString()}>
                  {ago(x.saved)}
                </td>
                <td className="grow">
                  <Source s={x.source} />
                  {x.note && <span className="muted"> · {x.note}</span>}
                </td>
                <td className="sk-vacts">
                  <span className="link" role="link" tabIndex={0} data-file={x.path} title={"View " + x.path}>
                    View
                  </span>
                  {!x.current && (
                    <>
                      <button
                        className="link"
                        title="Put this version in the skill's folder (unsaved changes are saved as a version first)"
                        onClick={() => act(l.name, () => backend.UseSkillVersion(l.name, x.version))}
                      >
                        Use
                      </button>
                      <button
                        className="link"
                        onClick={async () => {
                          if (
                            await confirmDialog(
                              "It moves to Workflow Studio's trash. Steps pinned to it use the current version.",
                              {
                                title: `Delete version ${x.version} of ${l.name}?`,
                                ok: "Delete",
                                danger: true,
                              },
                            )
                          )
                            act(l.name, () => backend.DeleteSkillVersion(l.name, x.version));
                        }}
                      >
                        Delete
                      </button>
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
    </div>
  );
}

// where a version came from
function Source({ s }) {
  if (/^https:\/\/github\.com\//.test(s || ""))
    return (
      <span>
        imported from{" "}
        <a href={s} target="_blank" rel="noreferrer">
          {s.replace("https://github.com/", "")}
        </a>
      </span>
    );
  return <span>{s || "saved"}</span>;
}
