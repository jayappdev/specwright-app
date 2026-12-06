// PermMode: a conversation's permission mode (Ask AI, Flows › Start), next
// to its model. What needs no question (core/approvals.go):
//   ask   – everything without standing permission asks (as before)
//   reads – reading and, with Web access on, the web; asks before changes
//           and commands (the default)
//   all   – everything, except changes to files outside the project
import { Icon } from "../ui.jsx";

export const PERM_MODES = [
  ["ask", "Ask every time", "Asks before any tool without standing permission."],
  [
    "reads",
    "Allow reads and web",
    "Reading files and, with Web access on, the web need no question; asks before changes and commands.",
  ],
  [
    "all",
    "Allow all in this project",
    "Commands and changes in the project need no question; changes outside it still ask.",
  ],
];

export function PermMode({ value = "reads", onChange }) {
  const cur = PERM_MODES.find(([k]) => k === value) || PERM_MODES[1];
  return (
    <label className={"perm-mode perm-mode-" + cur[0]} title={cur[1] + ": " + cur[2]}>
      <Icon.shield aria-hidden="true" />
      <select
        aria-label="What the AI may do without asking"
        value={cur[0]}
        onChange={(e) => onChange(e.target.value)}
      >
        {PERM_MODES.map(([k, label]) => (
          <option key={k} value={k}>
            {label}
          </option>
        ))}
      </select>
    </label>
  );
}
