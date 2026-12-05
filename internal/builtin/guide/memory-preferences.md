# Memory and preferences

## Your preferences

One freeform text (Settings › **Your preferences**, up to 2,000
characters) about how you like answers: timezone, currency, tone, charts
or tables, Markdown or plain text. Every AI the app runs for you reads it:
chats, Ask AI, the Start page and the AI steps of flows.

- Two switches: use in chats and Ask AI; use in flows' AI steps.
- A flow can leave them out (Flow settings › AI context), for reports
  that must not depend on who runs them.
- A project can add its own, `.codegen/preferences.md`, which wins where
  they differ.
- The timezone is also used for `{{date}}` and `{{now}}`.

Example: "Currency: €. Charts over tables for more than 5 rows. Short
paragraphs, a bit of humour."

## Memory

Chatflows remember, per Chatflow, in `.codegen/memory.db`:

- **Preferences** you state ("show amounts in €"): kept, or guessed until
  you confirm them; a preference can apply everywhere or be **moved to
  Your preferences**.
- **Summaries** of earlier sessions, frequent questions, arguments used,
  and **recipes** (a question and the query that answered it) to replay.

Memory is information, not orders: what you say in the conversation wins.
In a Chatflow's Context panel, **Memory** shows what was used, and you can
keep, forget or pin each memory, or turn memory off.

## Order of precedence

What you say now › the flow's or step's instructions › Chatflow memory ›
the project's preferences › your preferences.
