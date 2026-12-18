// The shared parts draw the same markup wherever they are used: the classes
// the styles look for and the roles screen readers need.
import { describe, expect, it } from "vitest";
import { createElement as h } from "react";
import { renderToString } from "react-dom/server";
import {
  Badge,
  Drawer,
  Field,
  ListRow,
  SearchBox,
  SidePanel,
  Spinner,
  StateView,
  Stepper,
  Toolbar,
  Window,
} from "./parts.jsx";

const html = (el) => renderToString(el);

describe("Badge", () => {
  it("is a plain label without a tone", () => {
    expect(html(h(Badge, null, "bulk"))).toBe('<span class="badge">bulk</span>');
  });
  it("takes a known tone and the screen's own classes", () => {
    expect(html(h(Badge, { tone: "warn", className: "u-ml6", title: "why" }, "x"))).toBe(
      '<span class="badge badge-warn u-ml6" title="why">x</span>',
    );
  });
  it("ignores a tone it does not know, so colours stay in the styles", () => {
    expect(html(h(Badge, { tone: "#f00" }, "x"))).toBe('<span class="badge">x</span>');
  });
});

describe("Spinner", () => {
  it("is hidden from screen readers beside words", () => {
    expect(html(h(Spinner))).toBe('<span class="spinner" aria-hidden="true"></span>');
  });
  it("is a status with its label on its own", () => {
    expect(html(h(Spinner, { label: "Loading" }))).toContain('role="status" aria-label="Loading"');
  });
});

describe("Field", () => {
  it("ties the label and the hint to the control", () => {
    const out = html(
      h(Field, { label: "Name", hint: "Letters only" }, (id, hint) =>
        h("input", { id, "aria-describedby": hint }),
      ),
    );
    const id = /for="([^"]+)"/.exec(out)[1];
    expect(out).toContain(`id="${id}"`);
    expect(out).toContain(`aria-describedby="${id}-hint"`);
    expect(out).toContain("Letters only");
  });
  it("shows an error in place of the hint", () => {
    const out = html(h(Field, { label: "Name", hint: "Letters only", error: "Give a name" }, h("input")));
    expect(out).toContain("has-error");
    expect(out).toContain("Give a name");
    expect(out).not.toContain("Letters only");
  });
});

describe("ListRow", () => {
  it("is a button that marks the selected row when it can be opened", () => {
    const out = html(h(ListRow, { title: "TODO report", sub: "5 steps", selected: true, onClick: () => {} }));
    expect(out).toMatch(/^<button type="button" class="lrow on" aria-current="true">/);
    expect(out).toContain("5 steps");
  });
  it("is a plain row otherwise", () => {
    expect(html(h(ListRow, { title: "x" }))).toMatch(/^<div class="lrow">/);
  });
});

describe("StateView", () => {
  it("shows loading, then an error with Try again, then empty, then the content", () => {
    expect(html(h(StateView, { loading: true }, "rows"))).toContain('aria-busy="true"');
    const err = html(h(StateView, { error: "It failed", onRetry: () => {} }, "rows"));
    expect(err).toContain('role="alert"');
    expect(err).toContain("Try again");
    const empty = html(
      h(StateView, { empty: { title: "No runs yet", action: ["Run a flow", () => {}] } }, "rows"),
    );
    expect(empty).toContain("No runs yet");
    expect(empty).toContain("Run a flow");
    expect(html(h(StateView, {}, "rows"))).toBe("rows");
  });
});

describe("Stepper", () => {
  const steps = [
    { id: "a", label: "Setup", done: true },
    { id: "b", label: "Input" },
    { id: "c", label: "Run" },
  ];
  it("ticks done steps, marks the current one and links only the ones that can open", () => {
    const out = html(h(Stepper, { steps, current: "b", onPick: () => {} }));
    expect(out).toContain('class="stepper-step done"');
    expect(out).toContain('aria-current="step"');
    expect(out.match(/<button/g)).toHaveLength(1);
    expect(out).toContain("✓");
  });
});

describe("Toolbar, SearchBox, SidePanel", () => {
  it("draw their roles and labels", () => {
    expect(html(h(Toolbar, { label: "Runs", end: "x" }, "y"))).toContain('role="toolbar" aria-label="Runs"');
    const sb = html(h(SearchBox, { value: "abc", onChange: () => {}, placeholder: "Search runs" }));
    expect(sb).toContain('aria-label="Search runs"');
    expect(sb).toContain('aria-label="Clear the search"');
    expect(html(h(SearchBox, { value: "", onChange: () => {} }))).not.toContain("Clear the search");
    const sp = html(h(SidePanel, { title: "Details", onClose: () => {} }, "body"));
    expect(sp).toMatch(/^<aside class="side-panel" aria-labelledby=/);
    expect(sp).toContain('aria-label="Close"');
  });
});

describe("Window and Drawer", () => {
  it("are modal dialogs over a scrim", () => {
    const w = html(
      h(Window, { className: "perm-modal", role: "alertdialog", labelledBy: "t", onClose: () => {} }, "q"),
    );
    expect(w).toBe(
      '<div class="modal-scrim" role="presentation"><div class="card modal perm-modal" role="alertdialog" aria-modal="true" aria-labelledby="t">q</div></div>',
    );
    expect(html(h(Window, { bare: true, className: "fwz", "aria-label": "Flow wizard" }, ""))).toContain(
      '<div class="fwz" role="dialog" aria-modal="true" aria-label="Flow wizard">',
    );
    // a size is a class the style sizes; without one the box keeps its own width
    expect(html(h(Window, { size: "m", className: "q", labelledBy: "t" }, ""))).toContain(
      'class="card modal win-m q"',
    );
    const d = html(h(Drawer, { className: "lib-drawer", labelledBy: "t", onClose: () => {} }, "x"));
    expect(d).toContain(
      '<aside class="drawer lib-drawer" role="dialog" aria-modal="true" aria-labelledby="t">',
    );
  });
});
