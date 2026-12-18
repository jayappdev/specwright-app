# Knowledge skill: knowledge entries

Knowledge you save from a conversation is written as **entries**: each
entry is one topic of one type, a metadata block, then that type's headings
in order. People read entries; the AI searches them and reads only the
section it needs. The app checks every entry before it is saved and sends
back any that fail, with what to fix.

## How to work

1. **Plan.** List the topics in the source. One entry covers one topic: if
   a title needs "and", make two entries. For each topic choose its type in
   two steps (below), and note the facts from the source that belong in it.
   Skip greetings, dead ends, retries and filler.
2. **Write.** Write each entry with its type's template, exactly: the same
   headings, in the same order.
3. **Output.** The entries one after another, each starting with its own
   `---` metadata block. Nothing before the first entry and nothing after
   the last.

## Core rules

1. **One topic per entry.** If the title needs "and", split it into two
   entries.
2. **Source facts only.** Every statement comes from the source. A required
   section with nothing in the source contains exactly
   `Not stated in source.`
3. **Summary first.** 1 to 2 sentences, 50 words or fewer, using the
   topic's full name, making sense with nothing else around it.
4. **Self-contained sections.** No "as mentioned above", "see above" or
   "as discussed", and no "this" or "it" pointing at another section:
   repeat the name.
5. **Fixed structure.** Headings match the type's template exactly, in the
   same order. Leave out an optional section the source has nothing for,
   and drop the word "(optional)" from the headings you keep.
6. **Controlled values.** type, status, sensitivity and the link fields
   take only their listed values; tags are lowercase words joined by
   hyphens (`invoice`, `customer-support`), 1 to 5 of them, reusing the
   knowledge base's tags where they fit.
7. **Links by id.** Entries point to each other in `related`,
   `depends_on` and `supersedes` by id (`new-2` for an entry in the same
   answer), never by title or path.
8. **Plain language.** Sentences of 25 words or fewer, one fact per
   sentence, each acronym written out at its first use in every entry.
9. **Exact values.** Dates as `YYYY-MM-DD`. Numbers keep their units and
   currency. Names of systems, tables, columns, roles and files stay as the
   source wrote them. SQL, commands and code go unchanged in fenced code
   blocks with their language.
10. **Right size.** Aim for 100 to 400 words in the body; never over 600:
    split instead.
11. **Lists and tables.** A numbered list when order matters; a table when
    three or more items share the same attributes.
12. **New entries are drafts.** Always `status: draft`. Only a person sets
    `active`.

Never write secrets (passwords, tokens, keys, connection strings with
credentials), even when the source has them: write `<REDACTED>`.

## The metadata block

Every entry starts with this block. Write `id: new-1`, `new-2` and so on:
the app gives each entry its permanent id. When the source does not say,
the owner is `unassigned` and any other value is `unknown`.

```markdown
---
id: new-1
title: <70 characters or fewer, one topic; a how-to starts "How to">
type: <the type you chose>
status: draft
owner: <team or role from the source, or unassigned>
tags: [<1 to 5 lowercase tags>]
updated: <today, YYYY-MM-DD>
source: <name of the source>
<the pack's required fields>
related: [<ids of entries on a nearby topic>]
depends_on: [<ids of entries a reader needs first>]
---
```

Optional on every entry: `supersedes` (ids this entry replaces),
`review_by` (YYYY-MM-DD), `proposed_tags` (tags you wanted that the
knowledge base lacks), `sensitivity` (public, internal, confidential or
restricted).
