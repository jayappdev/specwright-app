// Render smoke tests (M11): each large screen renders on an empty store
// without throwing. Server rendering runs no effects, so this checks the
// first render only: names that are undefined, a missing guard on data that
// has not loaded yet, a hook called in the wrong place.
import { describe, expect, it } from "vitest";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { Flows } from "./Flows.jsx";
import { Tools } from "./Tools.jsx";
import { Workflow } from "./Workflow.jsx";
import { Chats } from "./Chats.jsx";
import { Metrics } from "./Metrics.jsx";
import { Knowledge } from "./Knowledge.jsx";
import { Personas } from "./Personas.jsx";
import { Playground } from "./Playground.jsx";
import { Inputs } from "./Inputs.jsx";

const screens = { Flows, Tools, Workflow, Chats, Metrics, Knowledge, Personas, Playground, Inputs };

describe("large screens", () => {
  for (const [name, View] of Object.entries(screens)) {
    it(`${name} renders on an empty store`, () => {
      const html = renderToString(createElement(View));
      expect(html).toMatch(/<[a-z]/);
    });
  }
});
