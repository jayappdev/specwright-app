import { createRoot } from "react-dom/client";
import { App } from "./App.jsx";
import { Splash } from "./Splash.jsx";
import { ErrorBoundary } from "./ErrorBoundary.jsx";
import { guardWindowDrops } from "./Attachments.jsx";
import "./fonts.css";
import "./styles.css";

guardWindowDrops();

// the last line of defence: never an empty window
createRoot(document.getElementById("root")).render(
  <ErrorBoundary name="FlowWright" full>
    <App />
    <Splash />
  </ErrorBoundary>,
);
