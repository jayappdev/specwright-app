// stepIndex: a step index that is safe to read wf.steps with. The selected
// step (S.sel) can be unset, -1 (currentStep of a workflow with no steps)
// or past the end (after switching to a kind of work with fewer steps);
// each of these used to crash the Run tab (stepState read steps[k].status).
// Returns -1 only when there are no steps.
export function stepIndex(sel, n) {
  if (!n) return -1;
  const k = Number.isInteger(sel) ? sel : 0;
  return Math.max(0, Math.min(k, n - 1));
}
