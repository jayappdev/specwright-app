// Which of two states of the same flow run to keep on screen.
//
// A run's state reaches the screen two ways: as "flow.state" events while it
// runs, and as the reply of the call that started it (RunFlow, a trial, a
// re-run). A run that finishes in a few milliseconds sends its finished state
// before that reply arrives, and the reply, made when the run had just
// started, said "running": saved last, it left the run on "Running" until a
// reload. A finished state is never replaced by one that is not.

export const FINISHED = ["done", "failed", "stopped", "interrupted"];

// keepNewer: the state to keep, given the one on screen (had) and a new one
export function keepNewer(had, st) {
  if (!st) return had;
  if (had && FINISHED.includes(had.status) && !FINISHED.includes(st.status)) return had;
  return st;
}
