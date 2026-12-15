// Keeping the Playground's and History's run lists tidy: search, Active /
// Archived, groups, and selecting several runs to archive, restore or group.
// Runs are archived automatically after the days set under Settings › Runs ›
// Housekeeping.
import { useEffect, useState } from "react";
import { backend } from "./api/backend.js";
import { S, update, toast, errMsg } from "./store.js";
import { askText } from "./Dialog.jsx";
import { latestGroups } from "./lib/runOrder.js";

// the per-list state: hk("playground") / hk("history")
export const hk = (area) =>
  ((S.hk ||= {})[area] ||= { view: "active", q: "", selecting: false, picked: [], collapsed: {} });

export async function loadHousekeeping() {
  if (S.housekeeping) return;
  S.housekeeping = (await backend.Housekeeping().catch(() => null)) || { playgroundDays: 0, historyDays: 0 };
  update();
}

// visibleRuns: the runs of the chosen view matching the search, by group,
// the latest first: the group with the latest run first, and in each
// group the latest run first
export function visibleRuns(area, runs, text) {
  const h = hk(area),
    q = h.q.trim().toLowerCase();
  const list = runs.filter(
    (r) =>
      !!r.archived === (h.view === "archived") &&
      (!q || (text(r) + " " + (r.group || "")).toLowerCase().includes(q)),
  );
  const groups = new Map();
  for (const r of list) {
    const g = r.group || "";
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push(r);
  }
  return latestGroups(groups.entries());
}

async function act(area, runs, kind, ids) {
  const h = hk(area);
  ids = ids || h.picked;
  if (!ids.length) return toast("Select runs first.");
  try {
    if (kind === "archive" || kind === "restore") {
      const n = await backend.ArchiveRuns(ids, kind === "archive");
      for (const r of runs) if (ids.includes(r.id)) r.archived = kind === "archive";
      const back = kind === "archive" ? "restore" : "archive";
      toast(`${kind === "archive" ? "Archived" : "Restored"} ${n} run${n === 1 ? "" : "s"}.`, "info", {
        label: "Undo",
        run: () => act(area, runs, back, ids),
      });
    } else {
      const known = [...new Set(runs.map((r) => r.group).filter(Boolean))];
      const name = await askText("Group", {
        label: `Group for ${ids.length} run${ids.length === 1 ? "" : "s"} (empty: no group)${known.length ? ". Existing: " + known.join(", ") : ""}`,
        value: runs.find((r) => ids.includes(r.id))?.group || "",
        ok: "Save",
      });
      if (name == null) return;
      await backend.GroupRuns(ids, name);
      for (const r of runs) if (ids.includes(r.id)) r.group = name.trim();
      toast(
        name.trim()
          ? `Put ${ids.length} run${ids.length === 1 ? "" : "s"} in “${name.trim()}”.`
          : "Removed from the group.",
      );
    }
    h.picked = [];
    h.selecting = false;
    update();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// The bar above a run list.
export function RunListBar({ area, runs }) {
  const h = hk(area),
    days = S.housekeeping?.[area === "playground" ? "playgroundDays" : "historyDays"] || 0;
  useEffect(() => {
    loadHousekeeping();
  }, []);
  const archived = runs.filter((r) => r.archived).length;
  const set = (k, v) => {
    h[k] = v;
    update();
  };
  return (
    <div className="hk-bar">
      <input
        className="hk-search"
        type="search"
        value={h.q}
        placeholder="Search runs and groups"
        aria-label="Search runs"
        onChange={(e) => set("q", e.target.value)}
      />
      <div className="hk-row">
        <div className="seg hk-seg" role="group" aria-label="Show">
          <button
            type="button"
            aria-pressed={h.view === "active"}
            onClick={() => {
              set("view", "active");
              h.picked = [];
            }}
          >
            Active
          </button>
          <button
            type="button"
            aria-pressed={h.view === "archived"}
            onClick={() => {
              set("view", "archived");
              h.picked = [];
            }}
          >
            Archived{archived ? ` · ${archived}` : ""}
          </button>
        </div>
        <button
          className="link"
          onClick={() => {
            h.selecting = !h.selecting;
            h.picked = [];
            update();
          }}
        >
          {h.selecting ? "Cancel" : "Select"}
        </button>
      </div>
      {h.selecting && (
        <div className="hk-actions">
          <span className="muted">{h.picked.length} selected</span>
          {h.view === "active" ? (
            <button
              className="btn secondary small"
              disabled={!h.picked.length}
              onClick={() => act(area, runs, "archive")}
            >
              Archive
            </button>
          ) : (
            <button
              className="btn secondary small"
              disabled={!h.picked.length}
              onClick={() => act(area, runs, "restore")}
            >
              Restore
            </button>
          )}
          <button
            className="btn secondary small"
            disabled={!h.picked.length}
            onClick={() => act(area, runs, "group")}
          >
            Group…
          </button>
        </div>
      )}
      <small className="muted hk-note">
        {days
          ? `Finished runs are archived after ${days} day${days === 1 ? "" : "s"}`
          : "Runs are not archived automatically"}{" "}
        ·{" "}
        <button
          className="link"
          onClick={() => {
            S.view = "appearance";
            S.settingsTab = "runs";
            S.scrollTo = "housekeeping";
            update();
          }}
        >
          change
        </button>
      </small>
      {h.view === "active" && archived > 0 && archived === runs.length && (
        <p className="hk-all-archived" role="status">
          All {archived} are archived, so none show here.{" "}
          <button
            className="link"
            onClick={() => {
              set("view", "archived");
              h.picked = [];
            }}
          >
            Show archived
          </button>
        </p>
      )}
    </div>
  );
}

// A group heading (collapsible) for a run list.
export function RunGroup({ area, name, count, children }) {
  const h = hk(area),
    key = name || "\u0000",
    closed = !!h.collapsed[key];
  if (!name && !count) return null;
  return (
    <div className="hk-group">
      {name ? (
        <button
          className="hk-group-head"
          aria-expanded={!closed}
          onClick={() => {
            h.collapsed[key] = !closed;
            update();
          }}
        >
          {closed ? "▸" : "▾"} {name} <span className="muted">· {count}</span>
        </button>
      ) : (
        <div className="hk-group-head plain muted">Not in a group · {count}</div>
      )}
      {!closed && children}
    </div>
  );
}

// The checkbox on a run item while selecting.
export function PickBox({ area, id }) {
  const h = hk(area);
  if (!h.selecting) return null;
  const on = h.picked.includes(id);
  return (
    <input
      type="checkbox"
      className="hk-pick"
      aria-label="Select this run"
      checked={on}
      onClick={(e) => e.stopPropagation()}
      onChange={() => {
        h.picked = on ? h.picked.filter((x) => x !== id) : [...h.picked, id];
        update();
      }}
    />
  );
}

// Archive / Restore and Group for the open run.
export function RunActions({ area, runs, run }) {
  if (!run) return null;
  return (
    <>
      <button
        className="btn secondary"
        title="Group this run with others"
        onClick={() => act(area, runs, "group", [run.id])}
      >
        {run.group ? `Group: ${run.group}` : "Group…"}
      </button>
      <button
        className="btn secondary"
        onClick={() => act(area, runs, run.archived ? "restore" : "archive", [run.id])}
      >
        {run.archived ? "Restore" : "Archive"}
      </button>
    </>
  );
}

// Settings › Runs › Housekeeping: after how many days runs are archived.
// what the last pass deleted for good, for a toast
const freedNote = (h) =>
  h?.lastDeleted
    ? ` Deleted ${h.lastDeleted} archived item${h.lastDeleted === 1 ? "" : "s"}, freeing ${mb(h.lastFreed || 0)}.`
    : "";

// measure: what the work area takes (null while measuring)
function measure(set) {
  set(null);
  backend
    .WorkAreaSpace()
    .then(set)
    .catch(() => set(false)); // not offered (an older backend, the browser mock)
}

export function HousekeepingCard() {
  const [space, setSpace] = useState(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    loadHousekeeping();
    measure(setSpace);
  }, []);
  useEffect(() => {
    if (S.scrollTo === "housekeeping") {
      document.getElementById("housekeeping")?.scrollIntoView({ block: "start" });
      S.scrollTo = "";
    }
  }, []);
  const s = S.housekeeping;
  if (!s) return null;
  const save = async () => {
    try {
      S.housekeeping = await backend.SaveHousekeeping({
        playgroundDays: +s.playgroundDays || 0,
        historyDays: +s.historyDays || 0,
        resultsDays: +s.resultsDays || 0,
        deleteArchivedDays: +s.deleteArchivedDays || 0,
        archiveFolderDays: +s.archiveFolderDays || 0,
      });
      const { lastArchived: a = 0, lastPruned: d = 0 } = S.housekeeping;
      toast(
        "Saved." +
          (a ? ` Archived ${a} run${a === 1 ? "" : "s"} now.` : "") +
          (d ? ` Deleted the results folders of ${d} run${d === 1 ? "" : "s"}.` : "") +
          freedNote(S.housekeeping),
      );
      measure(setSpace);
      for (const a of ["playground", "history"]) hk(a);
      S.pg && (S.pg.loaded = false);
      update();
    } catch (e) {
      toast(errMsg(e), "error");
    }
  };
  const cleanNow = async () => {
    setBusy(true);
    try {
      S.housekeeping = await backend.CleanUpNow();
      toast("Cleaned up." + (freedNote(S.housekeeping) || " Nothing was old enough to delete."));
      for (const a of ["playground", "history"]) hk(a);
      measure(setSpace);
    } catch (e) {
      toast(errMsg(e), "error");
    }
    setBusy(false);
  };
  const after = (k, label, note) => (
    <label className="field">
      <span className="muted">{label}</span>
      <div className="hk-days">
        <input
          type="number"
          min="0"
          max="3650"
          aria-label={label}
          value={s[k] ?? 0}
          onChange={(e) => {
            s[k] = e.target.value;
            update();
          }}
        />
        <span className="muted">{note}</span>
      </div>
    </label>
  );
  const days = (k, label) => (
    <label className="field">
      <span className="muted">{label}</span>
      <div className="hk-days">
        <input
          type="number"
          min="0"
          max="3650"
          value={s[k] ?? 0}
          onChange={(e) => {
            s[k] = e.target.value;
            update();
          }}
        />
        <span className="muted">days after a run ends (0: never)</span>
      </div>
    </label>
  );
  return (
    <div className="card" id="housekeeping">
      <h3>Housekeeping</h3>
      <p className="muted u-m-0-0-8">
        Archive finished runs automatically to keep the lists short. Archived runs are hidden, not deleted:
        open <b>Archived</b> above a list to find or restore them. Running runs are never archived.
      </p>
      <div className="two-col">
        {days("playgroundDays", "Ask AI questions")}
        {days("historyDays", "History (workflow steps and flow runs)")}
      </div>
      <label className="field">
        <span className="muted">
          Delete run results folders (in Workflow Studio&apos;s files for this project)
        </span>
        <div className="hk-days">
          <input
            type="number"
            min="0"
            max="3650"
            aria-label="Delete run results folders after this many days"
            value={s.resultsDays ?? 0}
            onChange={(e) => {
              s.resultsDays = e.target.value;
              update();
            }}
          />
          <span className="muted">
            days after the run&apos;s day (0: never). The files are deleted for good; the runs stay in
            History. A day with a run still going is kept.
          </span>
        </div>
      </label>
      <h4 style={{ margin: "14px 0 4px" }}>Free up space</h4>
      <p className="muted u-m-0-0-8">
        Delete what has been archived for a while, for good. Leave a few days to restore something archived by
        mistake.
      </p>
      {after(
        "deleteArchivedDays",
        "Delete archived runs",
        "days after they were archived (0: never). Their log, their History entry and their results folder go; the usage and cost figures stay.",
      )}
      {after(
        "archiveFolderDays",
        "Delete archived tools (in Workflow Studio's files for this project)",
        "days after they were archived (0: never), with the packages installed for them.",
      )}
      <SpaceUsed space={space} />
      <div className="row-actions">
        <button className="btn primary" onClick={save}>
          Save and apply now
        </button>
        <button className="btn secondary" disabled={busy} onClick={cleanNow}>
          {busy ? "Cleaning up…" : "Clean up now"}
        </button>
        {s.lastRun && (
          <span className="muted">
            Last checked {new Date(s.lastRun).toLocaleString()}
            {s.lastArchived ? ` · archived ${s.lastArchived}` : ""}
            {s.lastPruned ? ` · deleted ${s.lastPruned} results folders` : ""}
            {s.lastDeleted
              ? ` · deleted ${s.lastDeleted} archived item${s.lastDeleted === 1 ? "" : "s"} (${mb(s.lastFreed || 0)})`
              : ""}
            . Checked again every 6 hours while the app is open.
          </span>
        )}
      </div>
    </div>
  );
}

const mb = (n) =>
  n >= 1 << 30
    ? `${(n / (1 << 30)).toFixed(2)} GB`
    : n >= 1 << 20
      ? `${(n / (1 << 20)).toFixed(1)} MB`
      : `${Math.max(1, Math.round(n / 1024))} KB`;

// SpaceUsed: what the open project's .codegen and Workflow Studio's data folder
// take, largest first.
function SpaceUsed({ space }) {
  if (space === false) return null;
  if (!space) return <p className="muted">Measuring the space used…</p>;
  const rows = [...(space.project || []).filter((u) => u.bytes >= 1 << 20), space.data];
  return (
    <details className="hk-space" open>
      <summary>
        Space used: <b>{mb(space.total)}</b>
      </summary>
      <table className="hk-space-table">
        <tbody>
          {rows.map((u) => (
            <tr key={u.path + u.name}>
              <td>
                <code className="inline-code" title={u.path}>
                  {u.name}
                </code>
              </td>
              <td style={{ textAlign: "right" }}>{mb(u.bytes)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  );
}

// The history database (store/db.go, store/backup.go): its size, what it
// holds, and its daily copies.
export function HistoryDBCard() {
  const [info, setInfo] = useState(null);
  const [busy, setBusy] = useState(false);
  const load = () =>
    backend
      .HistoryDBInfo()
      .then(setInfo)
      .catch(() => {});
  useEffect(() => {
    load();
  }, []);
  if (!info) return null;
  const last = info.backups?.[0];
  return (
    <div className="card" id="history-db">
      <h3>History database</h3>
      {info.open ? (
        <p className="muted u-m-0-0-8">
          {mb(info.bytes)} · {info.runs} runs · {info.lessons} lessons · {info.toolCalls} tool calls recorded
          {info.queued ? ` · ${info.queued} runs waiting` : ""}. Lessons, tool records and waiting runs are
          only here, so a copy is made every day while the app is open (the newest 7 are kept).
        </p>
      ) : (
        <div className="banner error">
          Not in use: {info.error || "it could not be opened"}. History works from its files; search, lessons,
          tool records and the trigger queue are off.
        </div>
      )}
      <p className="muted" style={{ margin: "0 0 8px", overflowWrap: "anywhere" }}>
        <code className="inline-code" data-nofile>
          {info.path}
        </code>
      </p>
      {info.open && (
        <>
          <div className="row-actions">
            <button
              className="btn secondary"
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                try {
                  const b = await backend.BackupHistoryNow();
                  toast(`Copied to ${b.name} (${mb(b.bytes)}).`);
                  load();
                } catch (e) {
                  toast(errMsg(e), "error");
                }
                setBusy(false);
              }}
            >
              {busy ? "Copying…" : "Make a copy now"}
            </button>
            <span className="muted">
              {last ? `Last copy ${new Date(last.at).toLocaleString()} (${mb(last.bytes)})` : "No copy yet"}
              {info.backups.length > 1 ? ` · ${info.backups.length} kept` : ""}
            </span>
          </div>
          <p className="muted fl-help" style={{ overflowWrap: "anywhere" }}>
            Copies are in {info.folder}. To go back to one, quit Workflow Studio and put it in place of
            history.db.
          </p>
        </>
      )}
    </div>
  );
}
