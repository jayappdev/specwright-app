// Tools › Test: test a tool by asking the AI to use it, with attachments,
// and fix it automatically when the test fails.
import { DecisionLog, openToolInPlayground } from "./DecisionLog.jsx";
import { ModelPicker } from "../../ModelPicker.jsx";
import { ContentView } from "../../ContentView.jsx";
import { S, update } from "../../store.js";
import { Icon, Pill } from "../../ui.jsx";
import { AttachBar, AttachmentChips, DropZone, onPasteAttach } from "../../Attachments.jsx";
import { Linkify } from "../../FileLinks.jsx";
import { AiProgress } from "../../AiProgress.jsx";
import { testAndMaybeFix, MAX_FIX, fromPaths, TEST_PHASES, refineAndTest, autoFix } from "./model.jsx";

export function TestTabs({ tb }) {
  const tab = tb.testTab || "args";
  return (
    <div className="tabs" role="tablist" aria-label="How to test">
      {[
        ["args", "Run with arguments"],
        ["ai", "Test with AI"],
        ["guide", "Guide & examples"],
      ].map(([k, l]) => (
        <button
          key={k}
          role="tab"
          className="tab"
          aria-selected={tab === k}
          onClick={() => {
            tb.testTab = k;
            update();
          }}
        >
          {l}
        </button>
      ))}
    </div>
  );
}

export function AITestStage({ tb, d, set, missing }) {
  const t = tb.test;
  return (
    <>
      <TestTabs tb={tb} />
      <DropZone list={tb.attachments} className="card att-zone">
        <h3>Test with AI</h3>
        <p className="wf-desc">
          Ask something a developer would ask, and attach screenshots, PDFs or text if they help. The agent is
          offered only <code className="inline-code">{d.name}</code>, decides whether to use it, fills the
          arguments, runs it, and the result is checked.
        </p>
        <div className="setup-input">
          <input
            value={tb.testPrompt}
            placeholder={d.sampleTest}
            onPaste={onPasteAttach(tb.attachments)}
            onChange={(e) => set("testPrompt", e.target.value)}
          />
          <button className="btn primary" disabled={t?.running || tb.fix?.running} onClick={testAndMaybeFix}>
            {t?.running ? "Testing…" : t ? "Test again" : "Run test"}
          </button>
        </div>
        <AttachBar
          list={tb.attachments}
          disabled={t?.running}
          insertText={(x) => set("testPrompt", (tb.testPrompt ? tb.testPrompt + " " : "") + x)}
        />
        <div className="tb-model">
          <ModelPicker
            value={tb.testModel || ""}
            onChange={(v) => set("testModel", v)}
            label="Test with"
            disabled={t?.running}
          />
        </div>
        <label className="check" style={{ marginTop: 8 }}>
          <input
            type="checkbox"
            checked={tb.autoFix !== false}
            onChange={(e) => set("autoFix", e.target.checked)}
          />{" "}
          Fix automatically with AI when the test fails (up to {MAX_FIX} attempts)
        </label>
        {missing.length > 0 && (
          <p className="muted" style={{ marginTop: 8, color: "var(--warn)" }}>
            <Icon.warn /> {missing.map((s) => s.name).join(", ")} has no value. Set the environment variable,
            enter it under Review › Secrets, or switch it to “Ask me”.
          </p>
        )}
        {(d.secrets || []).some((s) => S.secretInfo[s.name]?.via === "ask") && (
          <p className="muted" style={{ marginTop: 8 }}>
            You will be asked for{" "}
            {(d.secrets || [])
              .filter((s) => S.secretInfo[s.name]?.via === "ask")
              .map((s) => s.name)
              .join(", ")}{" "}
            when the tool runs.
          </p>
        )}
      </DropZone>
      {t && (
        <div className="transcript" style={{ minHeight: 0 }}>
          <div className="transcript-inner">
            <div className="row note">
              <Icon.check />
              <span>You: {tb.testPrompt}</span>
            </div>
            {(t.steps || []).map((s, k) =>
              s.k === "attach" ? (
                <div key={k} className="row">
                  <div className="muted">Attached</div>
                  <AttachmentChips
                    list={fromPaths(s.v.split("\n")).map(
                      (a) => (tb.attachments || []).find((x) => x.path === a.path) || a,
                    )}
                  />
                </div>
              ) : s.k === "answer" ? (
                <div key={k} className="row assistant">
                  <div className="muted">Agent's answer</div>
                  <Linkify text={s.v} />
                </div>
              ) : s.k === "say" ? (
                <div key={k} className="row assistant">
                  <Linkify text={s.v} />
                </div>
              ) : s.k === "call" ? (
                <div key={k} className="row">
                  <div className="muted">Tool call</div>
                  <pre className="code">
                    <Linkify text={s.v} />
                  </pre>
                </div>
              ) : s.k === "install" ? (
                <div key={k} className="row">
                  <div className="muted">Installing dependencies</div>
                  <pre className="tool-result">
                    <Linkify text={s.v} />
                  </pre>
                </div>
              ) : s.k === "run" ? (
                <div key={k} className="row system">
                  <Linkify text={s.v} />
                </div>
              ) : (
                <div key={k} className="row">
                  <div className="muted">Output</div>
                  <ContentView title={(d?.name || "tool") + " output"} text={s.v} />
                </div>
              ),
            )}
            {t.running && <AiProgress phases={TEST_PHASES} />}
          </div>
        </div>
      )}
      {t && !t.running && (
        <div className="card" style={{ borderColor: `var(${t.pass ? "--ok" : "--error"})` }}>
          <div className="card-head">
            <h3>{t.pass ? "Test passed" : "Test failed"}</h3>
            <Pill s={t.pass ? "done" : "failed"} label={t.pass ? "Passed" : "Failed"} />
          </div>
          <ul className="checklist">
            {(t.checks || []).map((c) => (
              <li key={c.label} className={c.ok ? "ok" : ""}>
                {c.ok ? <Icon.check /> : <Icon.x />}
                <span>{c.label}</span>
              </li>
            ))}
          </ul>
          <p className="muted">
            <Linkify text={t.summary} />
          </p>
          {!tb.fix?.running && !tb.ro && (
            <div className="fix-ask">
              {!t.pass && missing.length > 0 ? (
                <p className="muted">
                  Give {missing.map((s) => s.name).join(", ")} a value first (environment variable, session
                  value or “Ask me”): the AI cannot supply secrets.
                </p>
              ) : (
                <>
                  <label className="field">
                    <span>
                      <b>{t.pass ? "Change something" : "Let the AI fix it"}</b>{" "}
                      <span className="muted">
                        {t.pass
                          ? "· say what to change; the AI revises the tool and tests it again"
                          : `· say what is wrong or what to do (optional); it also gets the failed checks and output, applies its fix and tests again (up to ${MAX_FIX} attempts)`}
                      </span>
                    </span>
                    <textarea
                      rows={3}
                      value={tb.fixAsk || ""}
                      placeholder={
                        t.pass
                          ? "e.g. also return the file count; sort the results by size"
                          : "e.g. the API wants the token in an Authorization header; dates are YYYY-MM-DD"
                      }
                      onChange={(e) => set("fixAsk", e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" && (e.metaKey || e.ctrlKey))
                          t.pass ? refineAndTest() : autoFix();
                      }}
                    />
                  </label>
                  <div className="row-actions">
                    {t.pass ? (
                      <button
                        className="btn secondary"
                        disabled={!(tb.fixAsk || "").trim()}
                        onClick={refineAndTest}
                      >
                        <Icon.spark /> Change and test again
                      </button>
                    ) : (
                      <button className="btn primary" onClick={autoFix}>
                        <Icon.spark /> Fix with AI
                      </button>
                    )}
                    <ModelPicker
                      value={tb.genModel || ""}
                      onChange={(v) => set("genModel", v)}
                      label="Model for changing the tool"
                    />
                    <button
                      className="btn secondary"
                      onClick={() => openToolInPlayground()}
                      title="Talk it through with the AI in Ask AI: it gets this tool, what was tried and the last test, and can read the project and try commands"
                    >
                      <Icon.playground /> Discuss in Ask AI
                    </button>
                  </div>
                </>
              )}
            </div>
          )}
        </div>
      )}
      {tb.fix && (
        <div className="card">
          <div className="card-head">
            <h3>{tb.fix.ask ? "AI change" : "Automatic fix"}</h3>
            {tb.fix.running ? (
              <span className="spinner" />
            ) : (
              <span className={"badge " + (t?.pass ? "badge-ok" : "badge-warn")}>
                {t?.pass
                  ? tb.fix.ask && !tb.fix.log.some((l) => l.startsWith("Attempt"))
                    ? "done"
                    : "fixed"
                  : "not fixed"}
              </span>
            )}
          </div>
          {tb.fix.ask && (
            <p className="muted">
              You asked: <i>{tb.fix.ask}</i>
            </p>
          )}
          <ul className="lib-list">
            {tb.fix.log.map((l, k) => (
              <li key={k}>{l}</li>
            ))}
          </ul>
          {!tb.fix.running && (
            <div className="row-actions">
              <button className="link" onClick={() => set("stage", "review")}>
                Review the changed script
              </button>
            </div>
          )}
        </div>
      )}
      <DecisionLog tb={tb} />
      <div className="row-actions">
        <button className="btn secondary" onClick={() => set("stage", "review")}>
          Back to review
        </button>
        {!tb.ro && (
          <button
            className="btn primary"
            disabled={!(tb.direct || (t && !t.running))}
            onClick={() => set("stage", "save")}
          >
            {tb.admin ? "Next: publish" : "Next: save"}
          </button>
        )}
      </div>
    </>
  );
}
