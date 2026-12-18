// In Spatial canvas the inspector's sections sit under tabs; in the other
// styles they fold. Under a tab every section stays in the page (hidden),
// so what you typed in one is kept when you look at another.
import { afterEach, describe, expect, it } from "vitest";
import { createElement as h } from "react";
import { renderToString } from "react-dom/server";
import { S } from "../../store.js";
import { InspSection, InspTabs } from "./Inspector.jsx";

const items = [
  { id: "settings", label: "Settings" },
  { id: "data", label: "Data" },
  { id: "advanced", label: "Advanced" },
];
const sections = [
  h(InspSection, { key: "w", id: "step:what", title: "What it does", open: true }, "W"),
  h(InspSection, { key: "i", id: "step:input", title: "Input" }, "I"),
  h(InspSection, { key: "a", id: "step:advanced", title: "Advanced" }, "A"),
];
const render = () => renderToString(h(InspTabs, { kind: "step", items }, sections));
const skin = S.appearance.skin;

afterEach(() => {
  S.appearance.skin = skin;
  delete S.inspTab;
});

describe("InspTabs", () => {
  it("folds the sections in the other styles", () => {
    S.appearance.skin = "workbench";
    const out = render();
    expect(out).not.toContain('role="tab"');
    expect(out.match(/<details/g)).toHaveLength(3);
  });
  it("puts the sections under tabs in Spatial canvas, the first one shown", () => {
    S.appearance.skin = "spatial";
    const out = render();
    expect(out.match(/role="tab"/g)).toHaveLength(3);
    expect(out).not.toContain("<details");
    expect(out).toMatch(/<section class="insp-sec insp-tab-sec"><h4[^>]*>What it does/);
    expect(out).toMatch(/<section class="insp-sec insp-tab-sec" hidden="">.*Input/);
  });
  it("shows the tab picked before, and skips hidden tabs", () => {
    S.appearance.skin = "spatial";
    S.inspTab = { step: "advanced" };
    expect(render()).toMatch(/<section class="insp-sec insp-tab-sec"><h4[^>]*>Advanced/);
    S.inspTab = { step: "data" };
    const out = renderToString(
      h(InspTabs, { kind: "step", items: items.map((t) => ({ ...t, hidden: t.id === "data" })) }, sections),
    );
    expect(out.match(/role="tab"/g)).toHaveLength(2);
    expect(out).toMatch(/<section class="insp-sec insp-tab-sec"><h4[^>]*>What it does/);
  });
});
