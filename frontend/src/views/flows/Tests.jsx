// The flow's saved tests (core/flowtests.go): tries with sample inputs and
// stand-in results for its tool and AI steps, run on every save. A badge
// next to the problems says how they went; its list shows what failed and
// lets you remove a test. Runs › "Keep as a test" adds one.
import { useEffect } from "react";
import { backend } from "../../api/backend.js";
import { update } from "../../store.js";
import { Icon, usePopover } from "../../ui.jsx";
import { changed, fl } from "./model.jsx";

export function Tests() {
  const f = fl(),
    p = usePopover();
  const tests = f.flow?.tests || [];
  const key = f.flow ? f.flow.id + ":" + tests.map((t) => t.id).join(",") : "";
  // the results as the flow was opened (a save brings new ones: model.save)
  useEffect(() => {
    if (!f.flow || !tests.length) {
      f.testResults = [];
      return;
    }
    let gone = false;
    backend.TryFlowTests(f.flow).then((rs) => {
      if (!gone) {
        f.testResults = rs || [];
        update();
      }
    });
    return () => {
      gone = true;
    };
  }, [key]);
  if (!tests.length) return null;
  const rs = f.testResults || [];
  const failed = rs.filter((r) => !r.result?.ok);
  const label = !rs.length
    ? `${tests.length} test${tests.length === 1 ? "" : "s"}`
    : failed.length
      ? `${failed.length} of ${rs.length} test${rs.length === 1 ? "" : "s"} fail${failed.length === 1 ? "s" : ""}`
      : rs.length === 1
        ? "The test passes"
        : `${rs.length} tests pass`;
  const remove = (id) => {
    f.flow.tests = tests.filter((t) => t.id !== id);
    if (!f.flow.tests.length) delete f.flow.tests;
    f.testResults = rs.filter((r) => r.id !== id);
    changed();
  };
  return (
    <span className="fl-issues" ref={p.wrap}>
      <button
        ref={p.btn}
        className={"btn secondary fl-issue-btn" + (failed.length ? " has-errors" : "")}
        aria-haspopup="true"
        aria-expanded={p.open}
        title="The flow's saved tests, run with sample data each time it is saved"
        onClick={() => p.setOpen(!p.open)}
      >
        {failed.length ? <Icon.warn /> : <Icon.check />} {label} ▾
      </button>
      {p.open && (
        <div className="fl-issue-pop fl-tests-pop" role="list">
          <p className="muted fl-help">
            Each test runs the flow with its sample inputs, using the results it keeps for the tool and AI
            steps, and checks the outputs. Add one from a finished run: Runs › Keep as a test.
          </p>
          {tests.map((t) => {
            const r = rs.find((x) => x.id === t.id);
            const bad = (r?.result?.checks || []).filter((c) => !c.ok);
            return (
              <div key={t.id} role="listitem" className={"fl-issue " + (r && !r.result.ok ? "error" : "")}>
                <b>
                  {r ? (r.result.ok ? "✓ " : "✗ ") : ""}
                  {t.name || t.id}
                </b>
                {bad.map((c, k) => (
                  <div key={k} className="muted">
                    {c.label}
                    {c.note ? ` (${c.note})` : ""}
                  </div>
                ))}
                <button className="link" onClick={() => remove(t.id)}>
                  Remove
                </button>
              </div>
            );
          })}
        </div>
      )}
    </span>
  );
}
