# What's on your mind? (the Flow designer's start page)

Status: built 2026-12-03 on branch feature/flow-intro. First step of a new
Flow designer layout.

Flows has three tabs: **Start** (this page), **Library** (the project's
flows and samples) and **Runs** (runs and history). Start asks one
question: **What's on your mind?** The person types; the app picks a route.

## Routes (frontend/src/views/flows/intro.js)

- **answer**: a question or a one-time ask ("What is…?", ends with "?").
  Answered at once in a small chat on the page: Ask AI (RunPrompt) with
  the person's preferences and the memory that holds everywhere
  (`PromptOptions.Memory`). Follow-ups continue the conversation;
  **Continue in Ask AI** opens it there. Under the answer, **Automate
  this as a flow** opens the quick wizard (AI, chat, review).
- **build**: work that repeats or runs on its own ("every", "daily",
  "notify me", "automate"…). Three questions, then the flow wizard.
- **ask**: unsure. The questions, with nothing chosen: the first decides.

## The quick wizard

A card, "Automate this as a flow", that opens in place: a step bar, one
question at a time (picking an option moves on), then a review where the
request can be reworded ("say when it runs and where the result goes")
with the answers as chips, and **Design the flow** (or **Do it now**).


1. How often will this run? **Once, now** (the AI does it here, with the
   project's tools, asking before changes) or **Many times** (a flow).
2. Should it work when AI is unavailable? Yes: tools and rules only.
3. Will you want to chat about the results afterwards? Yes: a Chatflow too.

## What the answers do (internal/core/flowintent.go)

They are the wizard session's `Intent` (`WizardStartWith`):

- every wizard prompt says them ("HOW THE USER WANTS IT TO RUN");
- **without AI**: drafts are asked for with no AI step, and a draft that
  has one (ai, improve, context, Ask AI transform, an AI-filled field)
  gets an error, so the repair round replaces it;
- **chat afterwards**: Apply also saves "Chat about <flow>", a Chatflow
  made from the flow (`flow.ChatflowFrom`): the same steps, its outputs
  replaced by a Chat step, so a chat runs them once and answers about the
  results. The wizard's Apply page links to it.

The wizard header shows the answers as chips.

## Not built yet

- The AI deciding the route (the words decide; the person can switch).
- Tools for the chat (branches after the Chat step): the Chatflow only
  talks about the setup's data until some are added in the designer.
- Scheduling from the questions ("every Monday" still goes through the
  wizard's requirements, then Triggers).

## Launch animation (frontend/src/Splash.jsx)

For 3 seconds at launch, while the app loads behind it, the app icon is
drawn stroke by stroke (start, line, AI step, spark, line, chat, dots),
a light runs along the flow, and the name appears; then it fades into the
app. A click or a key skips it; reduced motion gets a short fade; runner
windows skip it.

## Once, now

Picking **Once, now** in the quick wizard ends it: no flow, no wizard. The
AI does the work in the current conversation (a new turn, with the
project's tools; it asks before it changes anything).

## Sources (the conversation's context)

A **Sources** row under the box and above the follow-up: **Your
preferences** and **Memory** (switches), and what is connected with
**+ Connect**: files or folders, a database or data files, web pages, and
project tools (the way to reach other databases and APIs). They are sent
with every turn (`sourcesBlock`), so they stay in context for the whole
conversation; a new question keeps them. The AI uses its read tools
quietly (no prompts); each answer lists the tools it used.

`query_data` (internal/builtin/data.go), a read-only built-in: an SQLite
file, or CSV, TSV, JSON and JSON-lines files (a file, or a folder: one
table each). Without `sql` it lists the tables; with it, one SELECT. The
database is opened read-only and only inside the project.

## The FlowWright guide (internal/builtin/guide/*.md)

The app's own documentation, built into the app: overview, flows, steps,
Chatflows, connectors and sources, tools, memory and preferences, the
Start page, spec workflow and runs, glossary — concepts with examples.
`app_guide` (a read-only built-in, so every AI the app runs has it)
searches it: it is split into sections and indexed once on first use;
`query` returns the best sections, `topic` a whole page. On the Start
page **FlowWright guide** is a source switch (on), so questions about the
app are answered from it. Keep the guide current when features change.

## Look

One look for the Start page's cards: hairline border, soft shadow, one
radius and padding. The composer (box, sources, send) is the same at the
top and in a conversation; the conversation is a card with a header
(Continue in Ask AI, New question), the thread, and the composer as its
footer.
