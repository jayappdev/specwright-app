// The Flow designer's start page (FlowIntro.jsx): which way a request goes.
//   answer     a question or a one-time ask: answered at once, in a chat
//   build      work that repeats or runs on its own: a few questions, then the flow wizard
//   ask        unsure: the first question (once or many times?) decides

const REPEAT =
  /\b(every|each (day|week|month|morning|time|night)|daily|weekly|monthly|hourly|nightly|whenever|on a schedule|schedule[ds]?|automate[ds]?|automatic(ally)?|automation|workflow|pipeline|recurring|regularly|repeatedly|monitor|keep an eye|watch for|notify me|alert me|remind me|each new|new (tickets?|issues?|files?|emails?|rows?|orders?))\b/i;
const QUESTION =
  /^(what|what's|why|how|who|whom|whose|when|where|which|can|could|is|are|was|were|does|do|did|should|would|will|explain|tell me|define|describe|compare|summari[sz]e|translate|give me|list|show me)\b/i;

// routeOf: where a request goes (answer | build | ask); "" when empty
export function routeOf(text = "") {
  const t = String(text).trim();
  if (!t) return "";
  if (REPEAT.test(t)) return "build";
  if (/\?\s*$/.test(t) || QUESTION.test(t)) return "answer";
  return "ask";
}

// intentOf: the answers to the start page's questions, as the wizard takes
// them (core.WizIntent)
export function intentOf(a = {}) {
  return { often: a.often === "once" ? "once" : "many", noAI: a.noAI === true, chat: a.chat === true };
}

// answerOf: a run's answer so far (its model text)
export const answerOf = (evs = []) =>
  evs
    .filter((e) => e.type === "model.text")
    .map((e) => e.text)
    .join("\n\n");

// ended: a run's end state, or "" while it runs
export const endOf = (evs = []) => [...evs].reverse().find((e) => e.type === "run.end")?.state || "";
