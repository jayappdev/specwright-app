# Glossary

- **Flow (workflow)**: steps connected on a canvas that run again and
  again, by hand, on a schedule or on a trigger.
- **Chatflow**: a flow with a Chat step: setup steps, then a conversation
  about their data, with tools the chat can run.
- **Step**: one unit of a flow (Inputs, Tool, AI prompt, Transform,
  Filter, Aggregate, Decision, Loop, Gather, Merge, Output, Chat…).
- **Tool**: a script, command or API call the AI and flows can run;
  project, built-in or managed.
- **Core tools / tool index**: the AI gets a few tools with their full
  arguments on every turn (reading, searching and editing files, running
  commands, the guide, knowledge, connectors, ask_user); the others are
  an index it searches with `find_tools` and runs through
  `extension_managed`.
- **Connector / source**: something a conversation is connected to:
  files, a database, a web page, a project tool, preferences, memory.
- **Tool category**: Connector (fetch or post data: web, APIs,
  databases), Data transformer (diagrams ⇄ text, Markdown → HTML,
  charts), Knowledge (find and read what the project knows) or Action
  (edit, run).
- **Knowledge base**: named, indexed sources (folders, web pages, GitHub, a
  connector's export) the AI searches with `search_knowledge`.
- **Skill**: a file of instructions agents follow.
- **Trigger**: what starts a flow by itself: a schedule, another flow
  finishing, files changing.
- **Run**: one execution (of a flow, a prompt or a workflow step), with a
  results folder.
- **Review**: a pause in a run so you can accept, edit or refine a step.
- **Memory**: what Chatflows learn across sessions.
- **Your preferences**: how you like answers, given to every AI.
- **Flow wizard**: designs a flow with you: requirements, questions,
  plan, drafts tried with sample data, apply.
- **Secret**: a password or token: masked, never saved in flows, never
  shown to the AI.
- **Agent**: the AI CLI that does the work (Claude Code or GitHub Copilot
  CLI).
