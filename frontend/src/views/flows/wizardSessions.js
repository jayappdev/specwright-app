// The flow wizard's previous sessions (WizardSessions.jsx): which match the
// search and the phase filter, and how far each got.

export const WIZ_PHASES = [
  ["requirements", "Requirements"],
  ["clarify", "Clarify"],
  ["plan", "Plan"],
  ["drafts", "Drafts"],
  ["applied", "Applied"],
];

// filterSessions: by words in the title (all of them, any order) and phase
export function filterSessions(list = [], q = "", phase = "") {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  return list.filter(
    (x) => (!phase || x.phase === phase) && words.every((w) => (x.title || "").toLowerCase().includes(w)),
  );
}

// phaseStep: 1-based position of a phase (0 when unknown)
export const phaseStep = (phase) => WIZ_PHASES.findIndex(([k]) => k === phase) + 1;

// phaseCounts: [phase, label, how many] for the filter chips
export const phaseCounts = (list = []) =>
  WIZ_PHASES.map(([k, l]) => [k, l, list.filter((x) => x.phase === k).length]);
