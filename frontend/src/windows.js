// Several windows, one folder each (core/windows.go). Each window is its
// own copy of the app; a folder already open in a window brings that
// window forward instead of opening twice. In the browser preview a new
// window is a new tab (?folder=…).
import { backend } from "./api/backend.js";
import { S, update, toast, errMsg, openWorkspace } from "./store.js";
import { askText } from "./Dialog.jsx";

// S.recent: the folders opened lately, newest first (store.js keeps it)
export function forgetFolder(root) {
  S.recent = (S.recent || []).filter((r) => r !== root);
  update();
}

export const folderName = (p) =>
  String(p || "")
    .replace(/[\\/]+$/, "")
    .split(/[\\/]/)
    .pop() || p;

// open folder ("" = none) in a new window
export async function newWindow(folder = "") {
  try {
    const r = await backend.OpenNewWindow(folder);
    if (r?.focused) toast(`${r.name || folderName(folder)} was already open: its window is now in front`);
    else toast(folder ? `Opening ${folderName(folder)} in a new window…` : "Opening a new window…");
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ask for a folder, and open it here or in a new window
export async function chooseFolder(inNewWindow) {
  if (!inNewWindow && backend.kind === "desktop") return openWorkspace("", true);
  let dir = "";
  if (backend.kind === "desktop") dir = await backend.ChooseFolder().catch((e) => toast(errMsg(e), "error"));
  else
    dir = await askText(inNewWindow ? "Open a folder in a new window" : "Open a folder", {
      placeholder: "~/src/project",
      ok: "Open",
    });
  if (!dir) return;
  return inNewWindow ? newWindow(dir) : openWorkspace(dir);
}

// the desktop File menu (main.go appMenu)
export function listenToMenu() {
  backend.onMenu?.((what, msg) => {
    if (what === "openFolder") chooseFolder(false);
    else if (what === "openFolderNewWindow") chooseFolder(true);
    else if (what === "error") toast(msg, "error");
  });
}

// the folder this window opens with: one it was opened on, none for a
// New window, else the last one (null = decide as before)
export function startFolder() {
  const q = new URLSearchParams(typeof location === "undefined" ? "" : location.search);
  const folder = S.info?.startFolder || q.get("folder") || "";
  if (folder) return folder;
  if (S.info?.newWindow || q.has("newwindow")) return "";
  return null;
}
