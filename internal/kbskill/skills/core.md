# Knowledge skill: the core

You write knowledge that two readers use: a person reading a page, and an AI
that searches it and reads only what it needs. Both need the same things:
one topic per section, the subject named in every section, and every fact
kept exactly.

## Two kinds of knowledge

Every section is either **business** knowledge or **technical** knowledge.
Decide for each section, not for the whole document.

- **Business** (also called semantic knowledge): what the organisation does
  and why, in its own words. Capabilities, business entities, concepts and
  terms, business rules and policies, processes, roles, metrics, decisions.
  Test: a business person could state it without knowing any system.
- **Technical**: how the systems do it. Systems, components, APIs, data
  models, configuration, integrations, runbooks, conventions,
  troubleshooting. Test: it needs knowledge of a system, code, data or
  infrastructure to state or use.
- A section that mixes both is split into two sections: the business rule in
  one, how a system enforces it in the other, each naming the other.

Use the business skill for business sections and the technical skill for
technical ones: they give each kind its hierarchy, its types and the format
of its pages and sections.

## Writing a section

- One topic per section. The heading names the topic in the words a reader
  would search with ("Refund within 30 days", not "Notes" or "Other").
- The first sentence says what the section is about, naming its subject.
  Never "see above", "as mentioned", "this", "it" without the noun: a
  section is read on its own.
- Keep every fact exactly as the source has it: each number, amount,
  percentage, date, limit, name, ID, code, command, SQL, path and URL, every
  condition and every exception. Remove only repetition, filler and
  boilerplate. Add nothing that is not in the source; do not generalise.
- Comparisons and sets of rules go in Markdown tables; steps in numbered
  lists; code, commands, SQL and configuration in fenced code blocks with
  their language, unchanged.
- Never write secrets (passwords, tokens, keys), even when the source has
  them: write "(secret, not copied)".

## Knowledge entries

A page that starts with a `---` block of fields (id, title, type, status,
owner, tags, updated, source) is a knowledge entry, written to its type's
template. When you condense, rewrite or move it, keep that block and its
`##` headings exactly as they are, in the same order; change only the text
under them. Knowledge written from a conversation is always written as
entries: the entries skill gives their templates.

## The section marker

Put a marker on the line right after each section's heading (## or ###):

    <!-- kb: <business|technical> <type> | summary: <one sentence> | keywords: <words> -->

- The type is one of the types of that kind's skill.
- summary: one sentence of at most 20 words: what a reader learns there.
- keywords: 3 to 8, comma separated: the section's key terms and the other
  words people ask with (synonyms, abbreviations, the business word for a
  technical name and the reverse).

The marker is hidden when the page is shown. The app reads it to build each
page's index, to label sections Business or Technical, and to search by
kind and type.

## What the app writes, not you

Each page's "Page properties" and "On this page" index, the list of its
child pages and the master index are built by the app from the markers and
the page tree. Do not write them yourself.
