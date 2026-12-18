# Knowledge skill: Confluence pages

This part applies when you read knowledge from Confluence Cloud pages or
write knowledge to them. Everything above still holds: one topic per
section, each section business or technical with its type, every fact kept
exactly. Here you also write what the app would otherwise add itself: the
page properties and the index of sections.

## Reading a page into knowledge

You are given pages as Confluence returns them: a title, an id, a link, the
page's ancestors and its body in Confluence storage format (XHTML). Write
each page as one Markdown knowledge document:

1. `# <page title>` on the first line, then the page marker:
   `<!-- kb-page: <kind> <type> | id: <slug of the title> | parent: <slug of the parent page, if it is knowledge too> -->`.
   Choose the page's kind and type from what most of it is about.
2. A properties table, `| Page property | Value |`, with at least
   **Source** (the page's link), **Confluence id**, **Space**, **Last
   version** (its version number and date), **Kind**, **Type**, and
   **Part of** (the parent page's title).
3. Each topic as a `##` section (`###` under it for parts), each heading
   followed at once by its section marker, with a one-line summary and the
   keywords people search with. A long page with several topics becomes
   several sections; a heading that holds two topics is split.
4. Convert the body, losing nothing:
   - headings, paragraphs, lists and tables as Markdown;
   - the code macro as a fenced block with its language;
   - info, note, warning and tip panels as a blockquote starting with
     **Note:**, **Warning:** or **Tip:**;
   - expand macros: their content, in place;
   - links to other pages (`ac:link` with `ri:page`) as the page title in
     bold; web links as Markdown links;
   - images and attachments as `[image: <file name>]` or
     `[attachment: <file name>]`;
   - Jira issue macros as the issue key;
   - the table of contents, page tree, children and other navigation
     macros: leave them out (they hold no knowledge).
5. If the page already follows this skill (it has a page properties table
   and an "On this page" table), keep its kinds, types, summaries and
   keywords, and drop the index table itself: the app makes its own.

Do not summarise away numbers, names, IDs, codes, links, limits, dates or
conditions. If the page says nothing useful (an empty page, a page of
links only), say so in one line under the title.

## Collating a topic from many pages

A topic is often scattered: a rule on one page, its exception on another,
the system that applies it on a third, an older version of it on a fourth.
To bring it together:

1. **Taking a page's part.** From each page, take only what is about the
   topic or a part of it, as knowledge sections, and keep it exact. Note
   what the page calls things: another page may use another word for the
   same thing.
2. **Entries, not pages.** Write what the pages say as knowledge entries,
   following "Knowledge skill: knowledge entries" below: plan the topic's
   parts, give each part one entry of the type that fits it (a policy, a
   process, a system, a term…), and write each with its type's template,
   exactly. Organise by the topic's own parts, never page by page. Where
   pages use different words for the same thing, use the most common one
   and give the others as synonyms or under the entry they belong to.
3. **Merge, do not repeat.** Say once what several pages say; keep every
   distinct fact, number, condition, exception, step and name.
4. **Sources.** Each entry's `source` is `Confluence: <topic>`, and its
   `## Sources` section lists the pages it comes from, as Markdown links
   with their version dates.
5. **Conflicts.** Where pages disagree (another number, rule, owner, step
   or name for the same thing), keep each version with its page and its
   date, in the entry it belongs to; say which is newer, but do not choose
   for the reader. List each disagreement for the person as well.
6. **Gaps.** A required section no page fills says `Not stated in
   source.`. List the questions the pages leave open for the person: they
   are what to ask the owners.
7. **Nothing added.** What no page says is not in the entries, however
   likely it seems.

## Writing a page

Write the page body in Confluence storage format. Use only these elements,
so that it renders as written and Confluence accepts it:

- `<h2>`, `<h3>`, `<h4>` for sections (the title is the page's own, so no
  `<h1>`); `<p>`, `<ul>`, `<ol>`, `<li>`, `<strong>`, `<em>`, `<code>`,
  `<br />`, `<a href="…">`;
- `<table><tbody><tr><th>…</th></tr><tr><td>…</td></tr></tbody></table>`;
- code: `<ac:structured-macro ac:name="code"><ac:parameter ac:name="language">sql</ac:parameter><ac:plain-text-body><![CDATA[…]]></ac:plain-text-body></ac:structured-macro>`;
- a note: `<ac:structured-macro ac:name="info"><ac:rich-text-body><p>…</p></ac:rich-text-body></ac:structured-macro>`
  (or `note`, `warning`, `tip`);
- an anchor on each section heading, so the index can link to it:
  `<h2><ac:structured-macro ac:name="anchor"><ac:parameter ac:name="">refund-window</ac:parameter></ac:structured-macro>Refund window</h2>`;
- a link to another page: `<ac:link><ri:page ri:content-title="Refund request" /></ac:link>`.

Escape `&`, `<` and `>` in text (`&amp;`, `&lt;`, `&gt;`), close every
element, and write no HTML comments: Confluence drops them, so section
markers are not used on a Confluence page. Instead the page carries them
in two tables at the top:

1. **Page properties**: a `details` macro holding a two-column table
   (Kind, Type, Domain or System, Part of, Purpose, Key terms, Implements
   or Implemented by, Owner, Last reviewed):
   `<ac:structured-macro ac:name="details"><ac:rich-text-body><table>…</table></ac:rich-text-body></ac:structured-macro>`.
2. **On this page**: `<p><strong>On this page</strong></p>` and a table
   with the columns Section, Kind, Type, Summary, Keywords: one row per
   section, its name linking to the section's anchor
   (`<ac:link ac:anchor="refund-window"><ac:plain-text-link-body><![CDATA[Refund window]]></ac:plain-text-link-body></ac:link>`),
   a sub-section's name starting with ↳.

Then the sections, in the order the kind's page format gives (a capability
page: Purpose, Scope, Actors and roles, Key terms, Business rules, Process,
Metrics, Decisions; a system page: Purpose, Components, Interfaces, Data,
Configuration, Operations). Each section starts with its subject named, so
it can be read alone. Keep every fact from the source; add nothing it does
not say. Where the source is silent on a section the format asks for,
leave the section out rather than invent it.

Label the page `kb-managed`, `kb-kind-<kind>` and `kb-type-<type>`, so the
team and the AI can find it with a label search.
