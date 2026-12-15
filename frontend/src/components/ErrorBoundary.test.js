import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { ErrorBoundary } from "../ErrorBoundary.jsx";

// the boundary as it renders with an error caught (server rendering does
// not run boundaries, so its render is called with that state)
const shown = (props, state) => {
  const b = new ErrorBoundary(props);
  b.state = { ...b.state, ...state };
  const el = b.render();
  return el ? renderToString(el) : "";
};

describe("ErrorBoundary", () => {
  it("a floating box can always be closed", () => {
    const h = shown({ floating: true, name: "The prompts" }, { error: new Error("boom") });
    expect(h.replace(/<!-- -->/g, "")).toContain("The prompts ran into a problem");
    expect(h).toContain('aria-label="Close"');
    expect(h).toContain(">Close</button>");
  });
  it("stays closed while the same error comes back, and shows a new one", () => {
    expect(shown({ floating: true }, { error: new Error("boom"), closed: "boom" })).toBe("");
    expect(shown({ floating: true }, { error: new Error("other"), closed: "boom" })).toContain("other");
  });
  it("a view's own box has Try again, not Close", () => {
    const h = shown({ name: "Runs" }, { error: new Error("boom") });
    expect(h).toContain("Try again");
    expect(h).not.toContain(">Close</button>");
  });
});
