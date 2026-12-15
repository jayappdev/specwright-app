# Workflow Studio at a glance

Workflow Studio is a desktop app for getting work done with AI and with your own
tools. You ask questions, build **flows** that run again and again,
**chat** with data in **Chatflows**, and turn a written spec into code. AI
runs through the Claude Code CLI or the GitHub Copilot CLI on your
computer, and the app asks you before anything risky.

## The screens

- **Home**: what needs you (approvals, waiting runs), recent work.
- **Spec workflow**: turns a written spec into code with GitHub Spec Kit,
  step by step, with an approval after every step.
- **Flows**, in tabs:
  - **Start**: "What's on your mind?" Ask a question (answered at once)
    or describe work that repeats (it becomes a flow).
  - **Designer**: the project's flows and samples; open one to edit it.
  - **Runs**: run a flow, see its runs and history.
  - **Chats**: conversations with Chatflows.
  - **Ask AI**: free conversations with the AI about the project, with a
    list of earlier ones, the Context panel (sources, instructions,
    tools, model, usage) and the composer.
- **Library**, in tabs: what flows and the AI build on.
  - **Tools**: the project's tools (scripts, APIs, commands) and the
    built-in ones, in categories: Connectors, Data transformers,
    Knowledge, Actions.
  - **Knowledge**: knowledge bases the AI searches, connectors it queries
    live, and skills it follows.
  - **Files**: the project's files, with Ask AI on a file.
- **Activity**, in tabs: what happened.
  - **History**: every run (prompts, flow runs, workflow steps).
  - **Metrics**: runs, AI usage, cost and time saved.
- **Settings**: appearance, account and models, **Your preferences**,
  secrets, packages and proxy.
- **Admin**: tools and policies an organisation publishes.

## Where things are kept

Everything about a project lives in its `.codegen` folder: flows
(`.codegen/flows/<id>.json`), tools (`.codegen/extensions.json`), run
results (`.codegen/runs/<date>/<run id>/`), memory (`.codegen/memory.db`)
and the project's preferences (`.codegen/preferences.md`). Your own
preferences are kept with the app, for every project.

## Where to start

- A question: **Flows › Start**, type it, press Enter.
- Something that repeats: describe it on **Flows › Start**, answer the
  quick questions, and the flow wizard builds it with you.
- Chat about data: make a Chatflow (a flow with a Chat step), then use
  **Chats**.

## Asking about the app

Any chat (the Start page, Ask AI, Chats) can answer questions about
Workflow Studio: the AI reads this guide, the **Flow step guide** (every step
type with settings and worked examples, as in Help) and the guides of
the project's own tools, through `app_guide`.
