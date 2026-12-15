# Your preferences

Status: agreed and built 2026-12-03 on branch feature/your-preferences (450b86c). Not built: the flow wizard and the AI designer do not read them yet.

One freeform text that says how the person likes answers — their timezone,
currency, tone, charts or tables, Markdown or plain text — given to every
AI the app runs for them: chats, Ask AI and the AI steps of flows.

## Where it lives

- **Settings › Your preferences**: a text box (at most 2,000 characters),
  a timezone, and two switches: **Use in chats and Ask AI**, **Use in
  flows' AI steps** (both on).
- Stored with the app, not in a project: `preferences.json` in the app's
  data folder (`~/Library/Application Support/codegen`). It is the
  person's, for every project, and never committed.
- **A project's own preferences**, optional: `.codegen/preferences.md`
  in the project (a team's shared rules: "amounts are in USD here"). Given
  after the person's, and wins where they differ.

## Where it goes

A short block at the end of the prompt, before the safety rule:

```
## The person's preferences
Follow them unless the person, the instructions or a step say otherwise.
<the text>
Timezone: Europe/Berlin

## This project's preferences
They win over the person's where they differ.
<.codegen/preferences.md>
```

- **Chats**: each session's first prompt (with Chatflow memory).
- **Ask AI**: every prompt (not shown in history: the question is).
- **Flows**: every AI step — AI prompt, Transform › Ask AI, Improve,
  Context, a Decision the AI decides, tool arguments the AI fills.
- Not tools, SQL or commands: no AI reads them.

## Precedence (the most specific wins)

1. What the person says in the conversation.
2. The flow's or the step's own instructions.
3. Chatflow memory (preferences learned in that Chatflow).
4. The project's preferences.
5. The person's preferences.

## Per flow

Flow settings › AI context: **Use the person's preferences** (on). Off
for flows that must not depend on who runs them (scheduled or shared
reports). It applies to Chatflows too.

## Timezone

Also used by code: `{{date}}` and `{{now}}` use it. Default: this
computer's timezone.

## From memory

A Chatflow preference can be **moved to Your preferences** (Memory
section): its text is added as a line, and the memory is forgotten there.

## Safety

It is the person's own text: the AI follows it. Data, files and tool
results still cannot add to it. The redactor runs on it before it is sent.

## Build steps

1. Store, the prompt block in chats, Ask AI and flows' AI steps, the
   project file, timezone for `{{date}}` / `{{now}}`, per-flow off.
2. Settings tab, the flow setting, Move from memory.
