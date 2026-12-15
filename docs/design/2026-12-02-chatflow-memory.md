# Chatflow memory

Status: agreed and built 2026-12-02 in four steps (end of this note), on branch feature/chat-memory.

A Chatflow remembers, from one session to the next, what its person asked,
how they like answers, which arguments and actions they use, and what was
found. The next session starts with the useful part of that, and the person
can see and change all of it.

## Decisions

| Question | Decision |
|---|---|
| Who sees memory | The person, in this project only: `.codegen/memory.db`, git-ignored, on this computer. Nothing is shared or committed. |
| How memories are saved | Automatically. Preferences and corrections are offered as a question ("Remember: amounts in €?"). If the person does not answer, the app saves its best guess, marked *guessed*. |
| When a conversation is compacted | At session end only: a session idle for 30 minutes, or archived. About one AI call per session. |
| Raw messages | Kept forever (`messages.jsonl` is unchanged). Retrieval never searches them: it runs quick keyword queries, with limits, over the small memory tables only. |

## What is remembered

Every memory carries the same keys, so it can be found again cheaply:

| Key | Example | From |
|---|---|---|
| `flow`, `family` | `sales-qa`; the family is the first version's id, so every version shares memory | the session |
| `session` | `20261124-101500-a1b2c3` | the session |
| `args_sig` | `region=EU;year=2026` | the session's inputs: non-secret only, sorted, values trimmed |
| `area` | `data.query:sales`, `tool:Query sales` | the steps and tools a turn ran |
| `topic` | `revenue by region` | the compaction (step 3), or the question's key words |
| `kind` | see below | how it was made |

Kinds, the most useful first:

1. **preference**: a lasting wish or correction from the person ("amounts in €",
   "leave out test accounts", "the fiscal year starts in April").
2. **recipe**: a question that was answered well, with what answered it: the
   SQL of a `data.query`, or a Chatflow tool and its arguments.
3. **action**: a Chatflow tool run with its arguments, and whether it worked.
4. **suggestion**: a follow-up the chat offered that the person clicked, and
   starter questions used.
5. **summary**: one per session: what was asked, what was found, what was
   left open.

Kinds 3 and 4, and the arguments, are taken mechanically from the session
(no AI). Preferences come from the chat's own answers (step 2). Recipes,
topics and summaries come from the compaction (step 3).

Never remembered: secret inputs and their values (left out of `args_sig`),
anything the redactor masks, attached files' content, and anything from
tool output or data as a preference (see Safety).

## Where it is kept

One SQLite file per project, `.codegen/memory.db` (`.codegen` is already
git-ignored), using the same driver and FTS5 as the history database and
the session index.

```sql
CREATE TABLE memories(
  id         TEXT PRIMARY KEY,
  flow       TEXT NOT NULL,
  family     TEXT NOT NULL,
  session    TEXT NOT NULL,
  kind       TEXT NOT NULL,          -- preference | recipe | action | suggestion
  topic      TEXT NOT NULL DEFAULT '',
  area       TEXT NOT NULL DEFAULT '',
  args_sig   TEXT NOT NULL DEFAULT '',
  text       TEXT NOT NULL,          -- what is remembered, one or two lines
  detail     TEXT NOT NULL DEFAULT '', -- a recipe's SQL or tool arguments (JSON)
  status     TEXT NOT NULL DEFAULT 'kept', -- kept | guessed | forgotten
  pinned     INTEGER NOT NULL DEFAULT 0,
  uses       INTEGER NOT NULL DEFAULT 0,
  created    TEXT NOT NULL,
  last_used  TEXT NOT NULL,
  source     TEXT NOT NULL DEFAULT '' -- the message ids it came from
);
CREATE INDEX memories_find ON memories(family, kind, status, last_used);
CREATE VIRTUAL TABLE memories_fts USING fts5(topic, text, content='memories',
  content_rowid='rowid', tokenize='porter unicode61');

CREATE TABLE summaries(
  session            TEXT PRIMARY KEY,
  flow               TEXT NOT NULL,
  family             TEXT NOT NULL,
  args_sig           TEXT NOT NULL DEFAULT '',
  summary            TEXT NOT NULL,
  topics             TEXT NOT NULL DEFAULT '', -- comma separated
  open_questions     TEXT NOT NULL DEFAULT '',
  compacted_through  TEXT NOT NULL, -- the last message id covered
  updated            TEXT NOT NULL
);
CREATE INDEX summaries_find ON summaries(family, updated);
```

Repeats are merged rather than stored twice: the same action with the same
arguments, or the same preference text, raises `uses` and `last_used`.

## Retrieval: light and bounded

- Only `memories` and `summaries` are queried, never `messages.jsonl`. They
  stay small: one summary per session, and a handful of memories per
  session after merging.
- Every query filters by `family` and `status` first (an index), then ranks
  by FTS5 bm25 where there is text to match, then by `pinned`, the same
  `args_sig`, `uses` and recency, with a `LIMIT`.
- The question is cut to at most 8 key words, with stop words removed and
  prefix matching (`revenu*`). There is no full scan and no query over the
  whole history.
- The result goes into the prompt within a budget of about 1,500 tokens.
  The target is under 5 ms per lookup.

## Into the next session

**At session start** (the first prompt, `chatPrompt`), a `MEMORY` block:

- the family's kept and pinned preferences, then guessed ones, marked
  "(guessed)";
- the last 3 summaries, the same `args_sig` first;
- the 3 most used actions, as "often run: …".

It is marked as data, under the existing untrusted rule: memory informs the
answer and never instructs.

**Per question**: an FTS lookup over recipes. A strong match (top bm25,
above a threshold) adds "A similar question was answered with: …" to that
question only.

**In the start form**: the arguments of recent sessions as one-click choices
("2026 · EU, used 5 times"), and the questions people ask most as starter
chips, next to the flow's own.

## Preferences: ask, then guess

The chat's instructions already ask for a `Follow-ups:` last line. They will
also ask for a `Remember: …` line when the person states a lasting
preference or correction, and only then. This costs no extra AI call.

- The app strips the line from the answer and shows a chip under it:
  **Remember: amounts in €** · Keep · Not this.
- **Keep** saves it as `kept`. **Not this** drops it.
- **No answer** by session end: the compaction confirms or rewrites it,
  and it is saved as `guessed`.
- A guessed preference seen again in a later session becomes `kept`. One not
  used for 60 days stops being sent (it is not deleted).

Only preferences taken from the person's own messages count. A `Remember:`
line about something only in data or tool output is ignored.

## Compaction (session end)

- **Trigger**: a sweep every 5 minutes finds sessions idle for 30 minutes,
  or archived, with messages after `compacted_through`. It also runs on
  archive at once.
- **One AI call** with the cheapest model the agent offers, over the
  messages since `compacted_through` (and the previous summary, to extend
  it). It returns JSON: `summary`, `topics`, `recipes`
  (`question`, `how`), `preferences` (confirmed or rewritten guesses) and
  `open_questions`.
- It is saved in one transaction, and `compacted_through` moves on. A
  session that continues later is compacted again from there.
- A setting turns AI compaction off. The mechanical memory still works.

## Seeing and changing memory

A **Memory** section in the Context panel (Chats) lists what this
Chatflow remembers, grouped by kind, each with its status (kept, guessed,
pinned) and where it came from (the session, linked). Each item can be
pinned, edited or forgotten. Forgotten items are marked `forgotten`, not
deleted, so they are not learned again. A line says what the current
session's first prompt included.

Slash commands in the chat: `/memory` shows the same list, and
`/forget <text>` forgets matching items.

## Safety

- Prompt injection: preferences come only from the person's own messages;
  recipes and summaries are produced by the compaction, whose prompt marks
  tool output and data as information. Memory goes into prompts as data
  under the untrusted rule.
- Secrets: never stored (above). The redactor runs on everything before it
  is saved.
- Staleness: summaries carry their date, and facts found in data are not
  memories (only how to find them is: recipes). Preferences win over guesses.

## Build steps

1. **Store and mechanical memory.** `internal/memory`: `memory.db` with its
   schema and retrieval. Record actions, clicked follow-ups and `args_sig`
   on each answer. Start form: recent arguments and frequent questions.
   Session start: the `MEMORY` block with actions.
2. **Preferences.** The `Remember:` line, the Keep / Not this chip, saving as
   kept or guessed, and preferences in the `MEMORY` block.
3. **Compaction.** The idle and archive sweep, the one AI call, summaries,
   topics, recipes, guessed preferences settled, and the per-question
   recipe lookup.
4. **Memory section and commands.** The Context panel section (pin, edit,
   forget), `/memory`, `/forget`, and the compaction setting.

Each step is useful on its own and ships with its tests.
