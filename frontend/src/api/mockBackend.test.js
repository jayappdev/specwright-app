import { describe, expect, it } from "vitest";
import { METHODS } from "./methods.generated.js";
import { createMockBackend } from "./mockBackend.js";

// Methods the browser preview's mock does not implement: they answer with
// "not available in the browser preview". A new backend method needs a mock
// (or a place on this list, on purpose).
const NOT_MOCKED = [
  "ArchiveChatSession",
  "CancelHomeMove",
  "CleanUpNow",
  "ExportChatSession",
  "FlowWrightHome",
  "OpenRunnerWindow",
  "RequestHomeMove",
  "WorkAreaSpace",
];

describe("the mock backend", () => {
  const api = createMockBackend(METHODS);
  it("implements every backend method but the known few", () => {
    expect(api.missing).toEqual(NOT_MOCKED);
  });
  it("has no method the backend does not", () => {
    const extra = Object.keys(api).filter((k) => !METHODS.includes(k) && k !== "kind" && k !== "on");
    expect(extra).toEqual([]);
  });
});

describe("the mock flow wizard", () => {
  it("makes a dashboard when the results go on one", async () => {
    const api = createMockBackend(METHODS);
    let s = await api.WizardStartWith("List the open TODOs by folder", "", {
      often: "many",
      noAI: false,
      chat: false,
      dashboard: true,
    });
    s = await api.WizardDraft(s.id, 1, "");
    const d = s.drafts[0];
    expect(d.flow.nodes.some((n) => n.publish?.name)).toBe(true);
    await api.WizardApply(s.id, d.id, "TODO board");
    s = await api.WizardLoad(s.id);
    const id = s.applied[0].dashboard;
    expect(id).toBeTruthy();
    expect((await api.Dashboards()).some((x) => x.id === id)).toBe(true);
  }, 20000);
});

describe("the mock dashboard runs", () => {
  it("keeps a run with an id for each Run again", async () => {
    const api = createMockBackend(METHODS);
    const started = await api.DashboardRunAgain("ops-this-week", "", "", null);
    expect(started.id).toMatch(/^dr-\d{8}-\d{6}-[0-9a-f]{4}$/);
    const runs = await api.DashboardRuns("ops-this-week");
    expect(runs[0].id).toBe(started.id);
    expect(runs[0].flows.map((f) => f.run)).toEqual(started.runs);
  });
});

describe("the build's features", () => {
  it("the preview has every one", async () => {
    const e = await createMockBackend(METHODS).Features();
    expect(e.on).toEqual(e.all.map((f) => f.id));
  });
  it("a screen of a feature the build has not is not shown", async () => {
    const { S, viewOn, featureOn } = await import("../store.js");
    S.edition = { on: ["chats"], all: [] };
    expect(viewOn("chats")).toBe(true);
    expect(viewOn("dashboards")).toBe(false);
    expect(viewOn("playground")).toBe(false);
    expect(viewOn("flows")).toBe(true); // in every build
    expect(featureOn("aidesigner")).toBe(false);
    S.edition = null;
    expect(featureOn("chats")).toBe(false); // nothing optional until the edition is known
  });
});

describe("the seeded past flow runs", () => {
  // They are listed under Flows › Runs, so opening one has to work too.
  it("open with a finished state", async () => {
    const api = createMockBackend(METHODS);
    const done = await api.FlowRun("flow-sample-1");
    expect(done.status).toBe("done");
    expect(done.steps.length).toBeGreaterThan(0);
    expect(done.steps.every((s) => s.status === "done")).toBe(true);
    const failed = await api.FlowRun("flow-sample-3");
    expect(failed.status).toBe("failed");
    expect(failed.steps.at(-1).status).toBe("failed");
  });
  it("still refuses a run that does not exist", async () => {
    const api = createMockBackend(METHODS);
    await expect(api.FlowRun("no-such-run")).rejects.toThrow(/no flow run/);
  });
});

describe("the mock Knowledge Builder", () => {
  it("gathers within the budget, and keeps what you keep by hand", async () => {
    const api = createMockBackend(METHODS);
    const kb = await api.SaveKnowledgeBase({
      name: "Builder test",
      sources: [
        { kind: "url", value: "https://example.com/a" },
        { kind: "url", value: "https://example.com/b" },
      ],
    });
    await api.IndexKnowledgeBase(kb.id);
    let st = await api.KnowledgeBuild(kb.id);
    expect(st.workspace.step).toBe("sources");
    st = await api.SaveKnowledgeBuild(kb.id, "gather", { goal: "zzzz", budget: 1000, batches: 1 });
    const g = st.gathered;
    expect(st.workspace.step).toBe("gather");
    expect(g.cap).toBe(1000);
    expect(g.used).toBeLessThanOrEqual(g.cap);
    expect(g.items.length).toBeGreaterThan(0);
    const first = g.items[0];
    st = await api.PinKnowledgeItems(kb.id, [first.key], "drop");
    let it = st.gathered.items.find((x) => x.key === first.key);
    expect([it.kept, it.reason, it.pin]).toEqual([false, "left out by you", "drop"]);
    st = await api.PinKnowledgeItems(kb.id, [first.key], "keep");
    it = st.gathered.items.find((x) => x.key === first.key);
    expect([it.kept, it.reason]).toEqual([true, "kept by you"]);
    st = await api.PinKnowledgeItems(kb.id, [first.key], "");
    expect(st.workspace.pins).toEqual({});
    await expect(api.PinKnowledgeItems(kb.id, ["x"], "maybe")).rejects.toThrow();
  });
  it("shapes passages: edits with versions, proposals, order and conflicts", async () => {
    const api = createMockBackend(METHODS);
    const kb = await api.SaveKnowledgeBase({
      name: "Shape test",
      sources: [
        { kind: "url", value: "https://example.com/a" },
        { kind: "url", value: "https://example.com/b" },
      ],
    });
    await api.IndexKnowledgeBase(kb.id);
    let st = await api.KnowledgeBuild(kb.id);
    const [a, b] = st.gathered.items;
    let x = await api.KnowledgeItem(kb.id, a.key);
    await expect(api.SaveKnowledgeItem(kb.id, a.key, "New words.", "stale")).rejects.toThrow(/changed/);
    st = await api.SaveKnowledgeItem(kb.id, a.key, "New words.", x.stamp);
    expect(st.gathered.items.find((it) => it.key === a.key).edited).toBe("you");
    x = await api.KnowledgeItem(kb.id, a.key);
    expect([x.text, x.versions.length, x.versions[0].by]).toEqual(["New words.", 1, "source"]);
    st = await api.RestoreKnowledgeItem(kb.id, a.key, -1);
    expect(st.gathered.items.find((it) => it.key === a.key).edited).toBeUndefined();

    const ch = await api.CorrectKnowledgeItems(kb.id, [a.key, b.key], "merge them");
    expect(ch.changes.map((c) => !!c.remove)).toEqual([false, true]);
    st = await api.ApplyKnowledgeChanges(kb.id, ch.changes);
    expect(st.gathered.items.find((it) => it.key === b.key).pin).toBe("drop");
    expect(st.gathered.items.find((it) => it.key === a.key).edited).toBe("ai");
    await expect(api.ApplyKnowledgeChanges(kb.id, ch.changes)).rejects.toThrow(/changed since/);

    const keys = st.gathered.items.map((it) => it.key).reverse();
    st = await api.SaveKnowledgeOrder(kb.id, keys);
    expect(st.gathered.items[0].key).toBe(keys[0]);
    st = await api.SaveKnowledgeOrder(kb.id, []);
    expect(st.workspace.order).toBeUndefined();
    st = await api.FindKnowledgeConflicts(kb.id);
    expect(Array.isArray(st.gathered.conflicts)).toBe(true);
  });
  it("starts a flow when its knowledge base is indexed", async () => {
    const api = createMockBackend(METHODS);
    const kb = await api.SaveKnowledgeBase({
      name: "Trigger test",
      sources: [{ kind: "url", value: "https://example.com/a" }],
    });
    const f = (await api.Flows())[0];
    const full = await api.LoadFlow(f.id);
    full.triggers = [
      {
        id: "knowledge-1",
        kind: "knowledge",
        name: "When it changes",
        enabled: true,
        knowledge: { kb: kb.id, on: ["indexed"] },
        inputs: {},
      },
    ];
    await api.SaveFlow(full);
    let v = await api.FlowTriggers(f.id);
    expect(v[0].describe).toBe("when Trigger test is indexed");
    await api.IndexKnowledgeBase(kb.id);
    v = await api.FlowTriggers(f.id);
    expect(v[0].state.runs).toBe(1);
  }, 20000);
  it("reads a picture into words, asks, and reads it as a source", async () => {
    const api = createMockBackend(METHODS);
    const kb = await api.SaveKnowledgeBase({
      name: "Diagrams test",
      sources: [{ kind: "url", value: "https://example.com/a" }],
    });
    await expect(api.AddKnowledgeDiagram(kb.id, "a.txt", "data:text/plain;base64,aGk=")).rejects.toThrow(
      /PNG/,
    );
    let st = await api.AddKnowledgeDiagram(kb.id, "payment_sequence.png", "data:image/png;base64,iVBORw0K");
    let d = st.workspace.diagrams[0];
    expect([d.title, d.text]).toEqual(["Payment sequence", undefined]);
    st = await api.AnalyzeKnowledgeDiagram(kb.id, d.id, "");
    d = st.workspace.diagrams[0];
    expect(d.kind).toBe("sequence");
    expect(d.text).toMatch(/```mermaid/);
    expect(d.questions.length).toBe(2);
    expect(st.sources.some((x) => x.label === "Diagram: Payment sequence")).toBe(true);
    const qs = d.questions.map((q, i) => (i === 1 ? { ...q, a: "The payment service provider" } : q));
    st = await api.SaveKnowledgeDiagram(kb.id, d.id, {
      title: d.title,
      kind: d.kind,
      text: d.text,
      questions: qs,
    });
    st = await api.AnalyzeKnowledgeDiagram(kb.id, d.id, "");
    d = st.workspace.diagrams[0];
    expect(d.questions.filter((q) => q.a).length).toBe(1);
    expect(d.text).toMatch(/payment service provider/);
    expect(d.versions.length).toBe(1);
    st = await api.RestoreKnowledgeDiagram(kb.id, d.id, 0);
    expect(st.workspace.diagrams[0].text).not.toMatch(/payment service provider/);
    st = await api.RemoveKnowledgeDiagram(kb.id, d.id);
    expect(st.workspace.diagrams).toEqual([]);
    expect(st.sources.some((x) => x.label.startsWith("Diagram:"))).toBe(false);
  }, 20000);
  it("builds from a conversation: saved as a source, the builder at Shape", async () => {
    const api = createMockBackend(METHODS);
    const turns = [
      {
        run: "r1",
        q: "When are fees waived?",
        answer: "Fees are waived for 30 days.\n\n# Details\n\nAsk the fees team.",
      },
      { run: "r2", q: "Still going", answer: "" },
    ];
    await expect(api.KnowledgeFromChat({ name: "X", turns: [{ q: "Hi" }] })).rejects.toThrow(/no answers/);
    await expect(api.KnowledgeFromChat({ turns })).rejects.toThrow(/name/);
    const r = await api.KnowledgeFromChat({
      name: "Chat fees",
      turns,
      sources: [
        { kind: "url", value: "https://example.com/fees" },
        { kind: "kb", value: "other" },
      ],
    });
    expect(r.file).toBe(".codegen/knowledge/chats/when-are-fees-waived.md");
    expect(r.kb.sources.map((x) => x.kind)).toEqual(["file", "url"]);
    const st = await api.KnowledgeBuild(r.kb.id);
    expect(st.workspace.step).toBe("shape");
    expect(st.workspace.from).toMatchObject({
      title: "When are fees waived?",
      turns: 1,
      source: "file:" + r.file,
    });
    expect(st.sources[0].label).toBe("Conversation: When are fees waived?");
    expect(st.workspace.settings.priority["file:" + r.file]).toBe("high");
    const again = await api.KnowledgeFromChat({ kb: r.kb.id, file: r.file, turns });
    expect([again.file, again.kb.sources.length]).toEqual([r.file, 2]);
    await expect(api.KnowledgeFromChat({ kb: r.kb.id, file: "README.md", turns })).rejects.toThrow();
  });

  it("publishes the written entries: a dry run, drafts, files and Confluence", async () => {
    const api = createMockBackend(METHODS);
    const kb = await api.SaveKnowledgeBase({
      name: "Publish test",
      sources: [
        { kind: "url", value: "https://example.com/a" },
        { kind: "url", value: "https://example.com/b" },
      ],
    });
    await api.IndexKnowledgeBase(kb.id);
    let st = await api.KnowledgeBuild(kb.id);
    await api.SetKnowledgeTypes(
      kb.id,
      st.structure.items.map((x) => x.key),
      "term",
    );
    await api.PlanKnowledgeEntries(kb.id, "");
    await expect(api.PublishKnowledge(kb.id, {}, true, [])).rejects.toThrow(/where/);
    await expect(api.PublishKnowledge(kb.id, { drafts: true }, true, [])).rejects.toThrow(/no entries/);
    st = await api.WriteKnowledgeEntries(kb.id, []);
    const title = st.structure.entries[0].title;
    const n = st.structure.entries.filter((e) => e.markdown && !e.block).length;
    expect(n).toBeGreaterThan(0);
    const set = {
      drafts: true,
      into: "new",
      intoName: "Published",
      path: await api.ChooseKnowledgePublishPath("Publish test", "zip"),
      confluence: {
        on: true,
        link: "https://acme.atlassian.net/wiki/spaces/FEES",
        secret: "CONF",
        exists: "overwrite",
      },
    };
    // someone else's page of the same title
    let rep = await api.PublishKnowledge(kb.id, set, true, []);
    expect(rep.dry).toBe(true);
    expect([rep.counts.save, rep.counts.write]).toEqual([n, n]);
    expect((await api.KnowledgeBases()).some((k) => k.name === "Published")).toBe(false);
    rep = await api.PublishKnowledge(kb.id, set, false, []);
    expect(rep.counts.create).toBe(n + 1);
    st = await api.KnowledgeBuild(kb.id);
    expect(st.workspace.published.files.length).toBe(n);
    // again, with the settings kept: the pages it made are updated, and
    // the drafts replaced in the knowledge base made the first time
    st = await api.KnowledgeBuild(kb.id);
    expect(st.workspace.publish.into).toBe(st.workspace.published.kb);
    rep = await api.PublishKnowledge(kb.id, st.workspace.publish, false, []);
    expect(rep.counts.update).toBe(n + 1);
    expect((await api.KnowledgeBases()).filter((k) => k.name === "Published").length).toBe(1);
    expect(title).toBeTruthy();
  });

  it("structures passages: types, a plan, entries written and fixed", async () => {
    const api = createMockBackend(METHODS);
    const kb = await api.SaveKnowledgeBase({
      name: "Structure test",
      sources: [
        { kind: "url", value: "https://example.com/a" },
        { kind: "url", value: "https://example.com/b" },
      ],
    });
    await api.IndexKnowledgeBase(kb.id);
    let st = await api.KnowledgeBuild(kb.id);
    expect(st.structure.types.some((t) => t.name === "data-lineage" && t.pack === "metadata")).toBe(true);
    const keys = st.structure.items.map((x) => x.key);
    await expect(api.SetKnowledgeTypes(kb.id, keys, "connector")).rejects.toThrow();
    st = await api.SetKnowledgeTypes(kb.id, keys, "term");
    expect(st.structure.items.every((x) => x.type === "term" && x.by === "you")).toBe(true);
    st = await api.PlanKnowledgeEntries(kb.id, "");
    const perDoc = st.structure.entries.length;
    expect(perDoc).toBeGreaterThan(0);
    expect(st.structure.unplaced).toEqual([]);
    st = await api.PlanKnowledgeEntries(kb.id, "type");
    expect(st.workspace.group).toBe("type");
    expect(st.structure.entries.length).toBeLessThan(perDoc);
    const part = await api.RepartitionKnowledge(kb.id, "one per type");
    st = await api.SaveKnowledgePlan(kb.id, part.entries);
    expect(st.structure.entries.length).toBe(1);
    await expect(
      api.SaveKnowledgePlan(kb.id, [
        ...part.entries,
        { title: "Twice", type: "term", items: keys.slice(0, 1) },
      ]),
    ).rejects.toThrow(/two entries/);
    st = await api.WriteKnowledgeEntries(kb.id, []);
    const e = st.structure.entries[0];
    expect([st.structure.written, e.by, e.stale]).toEqual([1, "ai", false]);
    expect(e.markdown).toMatch(/^---\nid: new-\d+\ntitle: /);
    st = await api.SaveKnowledgeEntry(kb.id, e.id, e.markdown.replace(/## Sources[\s\S]*$/, ""), "");
    expect(st.structure.entries[0].block).toBe(true);
    const fix = await api.FixKnowledgeEntry(kb.id, e.id, "");
    expect(fix.problems.some((x) => x.block)).toBe(false);
    st = await api.SaveKnowledgeEntry(kb.id, e.id, fix.after, "ai");
    expect(st.structure.entries[0].block).toBe(false);
    // each rewrite keeps the words before it; a restore brings them back
    expect(st.structure.entries[0].versions.map((v) => v.by)).toEqual(["ai", "you"]);
    const broken = st.structure.entries[0].versions[1].text;
    st = await api.RestoreKnowledgeEntry(kb.id, e.id, 1);
    expect(st.structure.entries[0].markdown).toBe(broken);
    expect(st.structure.entries[0].versions.length).toBe(3);
  });
  it("checks the new sources and says what each gave", async () => {
    const api = createMockBackend(METHODS);
    const conf = { kind: "confluence", value: "https://acme.atlassian.net/wiki/spaces/FEES" };
    await expect(api.SaveKnowledgeBase({ name: "S", sources: [conf] })).rejects.toThrow(/secret/i);
    await expect(
      api.SaveKnowledgeBase({ name: "S", sources: [{ kind: "website", value: "acme" }] }),
    ).rejects.toThrow();
    const kb = await api.SaveKnowledgeBase({
      name: "Sources test",
      sources: [
        { ...conf, args: { secret: "CONFLUENCE_AUTH", exclude: "draft" } },
        { kind: "website", value: "https://example.com/docs", args: { follow: "1" } },
      ],
    });
    const done = await api.IndexKnowledgeBase(kb.id);
    expect(done.stats.sources).toEqual([
      { key: conf.kind + ":" + conf.value, documents: 14, filtered: 1 },
      { key: "website:https://example.com/docs", documents: 3 },
    ]);
  });
});
