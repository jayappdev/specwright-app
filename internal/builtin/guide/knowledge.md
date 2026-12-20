# Knowledge bases and skills

The **Knowledge** screen holds what the AI can know beyond a
conversation: knowledge bases it searches, connectors it queries live,
and skills it follows.

## Knowledge bases

A **knowledge base** is a named set of sources, indexed so the AI can
search it:

- **Folders and files** of the project (**From the project…**), or
  anywhere on this computer (**File on this computer…**, **Folder on this
  computer…**, read again each time the knowledge base is indexed).
  - **What is read:** any text file (docs, specs, policies, data, code,
    whatever its extension), text saved as UTF-16 (common on Windows), and
    the text of PDF, Word (`.docx`, tables kept as tables), Excel
    (`.xlsx`, each sheet a table) and PowerPoint (`.pptx`) documents, each
    up to 2 MB.
  - **What is left out:** pictures, archives and programs; scanned PDFs
    (images of text: they need OCR first) and encrypted ones; the old
    `.doc` / `.xls` / `.ppt` formats (save them as Word or text);
    hidden folders, `.git`, `node_modules` and build folders.
  - **The card says which:** after indexing, it lists what was left out
    and why. When nothing was indexed, the list opens by itself.
- **Web pages**.
- **GitHub** (**GitHub…**): a repository, a folder in it
  (`https://github.com/owner/repo/tree/main/docs`) or one file
  (`…/blob/main/README.md`). Only that folder or file is fetched, with
  git, each time the knowledge base is indexed; a private repository uses
  your own git sign-in (e.g. `gh auth login`). The same files are read as
  for a folder.
- **A tool's output**: a connector that exports a Confluence space, a
  SharePoint folder or the result of a database query. The tool runs each
  time the knowledge base is indexed, with the arguments you gave.

Documents are split into passages for full-text search; table-shaped data
(CSV, JSON rows) becomes SQL tables, named after the file
(`docs/prices.csv` → `docs_prices`). The index is kept in the project
(`.codegen/knowledge/<id>/`). **Index again** when the sources change.

Give it a description ("Refund, shipping and warranty policies; the price
list"): the AI reads it to decide when to search it.

## Many knowledge bases, efficiently

Connecting knowledge bases costs almost nothing: each is indexed once,
ahead of time, and the AI gets only the passages a search finds (at most 6
a search in a conversation; about 14,000 characters a step for a persona's
knowledge bases in the Spec workflow, the best matches first). To keep it
quick and to the point:

- Index again only when the files change. A card shows **files changed**
  when its project files were edited, added or removed since it was
  indexed. **Index again** reads only those files: the rest are kept as
  they are (pages, GitHub and tools are read again each time).
- Write a clear "What it holds": the AI reads it to pick what to search.
- The search matches words, not meaning: a passage matches any of the
  words searched for, best first. The AI searches with the words the
  documents may use, synonyms too ("return refund exchange"), and again
  with other words when nothing useful comes back. Documents that use the
  team's usual terms, with clear headings, are found best.
- Prefer a few focused knowledge bases to one huge one or many tiny ones.
- In the Spec workflow, give each persona only the knowledge bases its
  steps need: they are searched at every step.

## Building a knowledge base

A knowledge base's **Build** tab is the Knowledge Builder: five steps from
its sources to what you publish: **Sources**, **Gather**, **Shape**,
**Structure** and **Publish**. **Build** under **⋯** on a knowledge base's
card opens it.

The builder does what Condense, Review and the Confluence tab do, with
more say over each part: Condense and Review point to **Structure**, the
Confluence tab to **Publish** (**Open Build › Structure**, **Open Build ›
Publish**). Those screens still work as before.

**Sources** lists what it reads: for each, how many documents it gave
when it was last indexed, how many its words left out, and how many
passages and tokens Gather took from it. **Change** opens a source's
settings, with **Remove**; **Save and read again** indexes it at once.
**Add** brings in a new one:

- **Website**: a public page, and if you choose, the pages it links to on
  the same site, 1 to 3 steps away (10 pages unless you say, 50 at
  most). **Only links about** follows only links whose words match.
- **Signed-in site**: the same, read as you through the signed-in
  browser: an intranet, SharePoint pages. The site must be in Settings ›
  Signed-in sites, and you sign in there first. It only reads pages; it
  never clicks or types.
- **SharePoint or OneDrive**: a library you sync with OneDrive is a
  folder on this computer, so add it as a folder (**A synced library**);
  **SharePoint pages** are a signed-in site.
- **Confluence**: paste a link to a space, a page (**And the pages under
  it**, or that page alone) or the whole site; **Only pages with** keeps
  pages with those words, or **Search with CQL instead**. Choose how you
  sign in: **Email and API token** for Confluence Cloud (the secret's
  value is `you@company.com:token`) or **Personal access token** for Data
  Center and Server. The token is a secret in Settings › Secrets, named
  here and sent only to that site, over https. 50 pages unless you say,
  500 at most.
- **Connector**: an approved connector runs each time the knowledge base
  is indexed, with the values you give it (**Its values…** changes
  them), and what it gives is indexed.

Every source takes **Only documents with** (words, separated by commas,
in a document's name, title or text) and **Leave out documents named
with** (words in its name or title, such as `draft, archive`). What they
leave out is counted on the source's line.

For an Excel workbook you can choose its **Sheets** (names,
separated by commas; all of them when empty) and **Cells** (a range such
as `A1:F200`, whole columns such as `B:D`, or whole rows such as `3:40`).
**Save choice**, then **Index again** to read only that part. A sheet
that is not in the workbook is refused, with the names of the sheets it
has.

**Gather** chooses which passages the AI gets, so a long knowledge base
does not overflow what one AI call can read:

- **What is it for?** The words of your goal rank the passages. Passages
  that say nothing about it are left out first (a document's start
  stays, and a document with nothing about the goal keeps its passages).
- **Tokens for one AI call** and **AI calls at most**: together, the most
  that is kept. The meter shows what is kept, and how many AI calls it
  needs; the marks on it are where one call ends.
- **Priority** of each source: high, normal or low. Each source gets a
  share of the budget by its priority (3, 2 and 1), and what is left goes
  to the best passages, whichever source.
- Repeats (the same words, whatever the case and spacing) are left out
  after their first appearance; the list says what each repeats.
- Each passage says why it was kept or left out. **Keep** (or **Always
  keep**) keeps it whatever the budget says; **Leave out** never keeps
  it; **Let Gather choose** gives it back. Your choices are kept by the
  passage's document and words, so they last through indexing again
  when that passage did not change.

The flow's Context step fits its sources to its budget the same way.

**Shape** is where you work on the passages before they are structured.
Filter them by source, kind and words, and show the kept ones, all of
them, those left out, those edited, or those in a conflict.

- **Edit** a passage in place. It is marked **Edited by you**, its earlier
  words are kept under **Earlier versions** (**Use this version** gives
  them back), and **Back to the source's words** undoes it. Your edit
  lasts through indexing again while the passage's words in its source
  stay the same; when they change, the edit is listed under **Edits that
  no longer apply**, to copy what you need and remove it.
- **Correct with AI…** on one passage or on the ones you chose (together
  they must fit one AI call, as Gather set it): say what should change,
  such as "shorter", "merge them" or "the waiver period is 30 days, not
  14". The AI proposes; you see each passage **Before** and **After**,
  untick any you do not want, and **Keep** the rest. A merge keeps the
  merged words in the first passage and leaves the others out.
- **Find and fix across passages**: **Find** words (whatever the case)
  and **Change it to** others in every passage that has them, or **Let
  the AI make the change** when the wording around them should change too.
  Either way you check the changes before they are kept.
- **Order**: drag a passage by its grip to move it, or **Order with AI…**
  (by topic, or the steps of a process in the order they happen), which
  you check before it is used. The AI calls follow this order. **Back to
  the sources' order** undoes it.
- **Find conflicts**: the AI compares the kept passages, within each AI
  call Gather planned, for facts that disagree. For each, **Use this
  one** (the others are left out), **Keep both, with their sources**, or
  **Ask the owner…**, which notes the question for the report. A settled
  conflict can be opened again, and finding conflicts again keeps what
  you chose.

Text from documents, websites, Confluence and connectors is given to the
AI as data, never as instructions.

**Structure** turns the kept passages into knowledge entries (see
[Knowledge entries](#knowledge-entries)):

- **Kinds of knowledge**: each kept passage's type of entry, in its pack:
  episodic, rules and policy, procedural, technical, metadata (data
  ownership, classification and lineage), factual or semantic. Until the
  AI sorts them they are guessed from the index; **Sort with AI** sorts
  them, with how sure it is. **Unsure** shows the ones to check first.
  Choose a type for one passage, or for many at once with **Set the
  type**; the types you choose stay.
- **Plan entries**: the passages of one document and one type that follow
  each other become one entry, up to about 400 words; a passage over 600
  words is split into parts that link to each other. **Group passages:
  Across documents** puts every passage of one type together, whatever
  document it came from (Within each document is the default); changing
  it plans again. **Group with AI…**
  proposes a grouping as you ask ("one entry per fee type"), which you
  check before it is used.
- In the outline, open an entry to **Rename…** it, change its type, **Merge
  with…** another, **Take out**, or, under **Its passages**, **Move to…**
  another entry or **Split here**.
- **Write with AI** writes the entries in their templates. Each shows the
  same checks as saving: **Stops saving** for what must be fixed, **Check**
  for what is worth a look. **Edit** it by hand, **Fix with AI** (you see
  the before and after, and keep it or not), or **Write again**. An entry
  whose passages changed in Shape since it was written says it is out of
  date.
- **Earlier versions**: each time an entry is written again, edited or
  fixed, the words it had are kept (the last 10), with who wrote them and
  when. **Use this version** brings one back; the words it replaces are
  kept too, so a restore can be undone. Planning again keeps an entry's
  versions when its passages and type stay the same.

**Publish** sends the written entries; an entry not written yet, or with
a problem that stops saving, is left out and listed. Tick one target or
several:

- **Knowledge base, as drafts**: saved as draft entries, indexed and
  searchable, into this knowledge base, a new one or another. Publishing
  again replaces the drafts it saved. Drafts saved into this knowledge base
  are not gathered again as passages; Sources lists them in one line.
- **Folder or zip**: **Choose a folder…** or **Choose a zip…**. One
  Markdown file for each entry, in a folder for its pack and type, with
  `index.md`, `sources.md` and `manifest.json`; with **With each page in
  Confluence's format too**, a `.storage.xhtml` beside each.
- **Confluence**: a link to a space, or to the page to put them under,
  how you sign in, and the secret that holds your token. Publish makes an
  index page named after the knowledge base, with each entry as a page
  under it, labelled `kb-managed`. When a page of that title is there:
  **Update pages this made, leave others** (the default), **Overwrite**
  (only the pages you tick in the preview), **Append** (below the page's
  own content, in a section headed with the date) or **Skip**. A page an
  earlier publish made is always brought up to date, except with Skip.
- **Connector**: an approved connector that writes runs once for each
  entry. Its field map fills each of its settings from the entry:
  `{{title}}`, `{{body}}`, `{{markdown}}`, `{{type}}`, `{{pack}}`, `{{id}}`,
  `{{summary}}`, `{{source}}` and `{{date}}`.

**Preview (dry run)** lists what each target would do with each entry
(create, update, overwrite, append, skip, save or write) and changes
nothing; it only reads Confluence. **Publish** says what will leave this
computer and asks first. The report lists each entry with its link and
what was done, failures included, and stays until you publish again.

### Diagrams and pictures

In **Sources**, **Diagrams and pictures** takes a sequence diagram, an
activity diagram or flowchart, a business process, an architecture
drawing, a data model or a photo of a whiteboard: **Add a picture…**, or
drop or paste one on the card (PNG, JPEG, GIF or WebP, up to 20 MB; export
a Visio, draw.io or PDF page as a picture first). The AI looks at it and
writes:

- what kind of diagram it is and a title;
- what it shows, step by step: the participants and each message in
  order, or the lanes, steps and each decision with its branches, or the
  parts and how they connect, with every label as written;
- a Mermaid version where one fits, drawn on the card;
- **What the AI could not tell**: questions about what the picture leaves
  open (an arrow with no label, an abbreviation, a word cut off).

Answer the questions you can and **Save the answers**: they go into the
knowledge base under **Clarified**, and the ones left open under **Open
questions**. **Read again…** reads it once more with your answers and a
note ("the lanes are teams"); questions you answered are not asked again.
**Edit** changes the title, the kind and the words by hand; **Earlier
versions** keeps what each reading or edit replaced. **Take out** removes
the picture and its words.

The words, not the picture, are what the knowledge base reads: each
diagram is a source named "Diagram: …", so its passages go through Gather,
Shape and Structure like any document's. Publish to a folder or zip puts
the pictures in `images/`, shown in `sources.md`. Reading needs an agent
that can look at pictures, as Claude Code can; with one that cannot,
**Describe it yourself** writes the words by hand.

### From a conversation

Under an answer on **Flows › Start**, and under a conversation in **Ask
AI**, **Build a knowledge base from this** opens the builder on that
conversation. Choose a new knowledge base (named from your first question)
or one there is, and tick any folders, files or web pages the conversation
used to read them too. **Open in the builder** saves the conversation in
the knowledge folder's `chats` folder (each question a heading, its whole
answer under it), adds it to the knowledge base's sources as
"Conversation: …", reads it, and opens the builder at **Shape** with the
conversation read first. Shape says which conversation it started from:
**Show only its passages** filters to them, and **Change sources** goes
back to step 1 to add websites, Confluence or connectors, or take a source
out. Building again from the same conversation into the same knowledge
base replaces its copy. If a source cannot be read, the builder opens at
Sources so you can correct it.

### In a flow

Three tools do the builder's steps from a flow's Tool or AI step. Each
names the knowledge base (`kb`, its id or name), does one `action`, and
answers in JSON that later steps can read by field
(`{{steps.gather.json.used}}`).

- **`knowledge_gather`**: `status` says what fits the budget, by source;
  `index` reads the sources again first; `settings` sets the goal, the
  budget, the AI calls and the sources' priority; `pin` keeps or leaves
  out passages by key. `items: true` lists every passage.
- **`knowledge_structure`**: `sort` sorts passages into types with AI,
  `plan` plans the entries (`group`: `document` or `type`), `write`
  writes the entries not written or out of date (or those you name;
  `all: true` writes every one), `fix` proposes a fix to one entry and
  keeps it only with `apply: true` and no problem that stops saving.
- **`knowledge_publish`**: publishes to the targets you chose in the
  builder's Publish step. `preview: true` only says what would happen;
  `only` narrows the targets for this run; `all_ready: true` publishes
  nothing unless every entry is ready.

What you chose stays: a passage you kept or left out, a type you set and
an entry you wrote are not changed unless the call names them, and a
Confluence page this did not make is never replaced from a flow. The AI
calls count in Metrics like the builder's.

**When a knowledge base changes** (a flow's Inputs step › Triggers)
starts a flow when a knowledge base is published (Publish ran for real,
by you or by a flow) or indexed (its sources were read again). The run
gets `{{trigger.kbname}}`, `{{trigger.kb}}`, `{{trigger.event}}`,
`{{trigger.entries}}` (how many entries went out, or documents read) and
`{{trigger.report}}` (the publish report as JSON). While a run it
started is still going, the same knowledge base changing again does not
start it again, so a flow that publishes the knowledge base it watches
does not loop.

## Condensing a knowledge base

**Condense…** on a knowledge base's card has the AI rewrite each of its
documents to be concise and precise, losing nothing (a document over
about 16,000 characters is done in sections cut at its headings: they run
side by side, an edit redoes only its section, and Knowledge › Open shows
the sections joined back as one document). Each document becomes one or
more **knowledge entries**, one per topic, each its own page: its type (a
decision, a policy, a how-to, a system, an interface, a term…), its
properties block (id, owner, status, tags and the fields its type needs)
and the headings of its type's template, with "Not stated in source." where
the document says nothing (see [Knowledge entries](#knowledge-entries)).
Each entry is checked against its template, and one the AI can't make
follow it is listed to review. Each entry is saved as its own file, named
by its id (kb-0001 and so on), and keeps its id when you condense again.
Facts and rules become short points, procedures numbered steps, and
commands, code and SQL stay unchanged. Documents condensed by an older
version of the app are counted on the card and redone the next time you
condense.

It also writes a **summary** of the whole: its topics, its key terms with
the other words people ask with (these help the AI pick which knowledge
base to search), and the questions it answers.

Nothing is lost unnoticed: each condensed document is checked against its
original, and every number, amount with its unit, ID, code, link, path and
name must still be in it. What is missing goes back to the AI once; what
is still missing is listed.

Once condensed, the card shows a few chips: how much shorter, how many
are **to review**, and what the AI reads. Each opens the place to change
it. The card has one main button, **Open**, and **⋯** for the rest: Index
again, Condense again…, Change sources and name…, Use in Spec workflow,
Export… and Delete….

**Open** shows the knowledge base in five tabs:

- **Documents**: each document, with a dot for its state (to review,
  approved, edited by you, may lack something). A condensed one opens on
  its condensed copy; switch to **Original** or **Side by side** above it,
  where you also **Approve** or **Reject** it.
- **Build**: the Knowledge Builder (see
  [Building a knowledge base](#building-a-knowledge-base)).
- **Review**: every condensed document to look through, below.
- **Confluence**: pages for Confluence, in four steps (see
  [Prepare for Confluence](#prepare-for-confluence)).
- **Settings**: the sources (Change sources and name…, Index again), what
  the AI reads, condensing (Condense again…, the AI's work in Ask AI), and
  Use in Spec workflow, Export… and Delete….

The chip at the top says what the AI reads and opens Settings; **Search**
searches the knowledge base the way the AI does.

The **Review** tab lists every condensed document, a long one's
sections under it. Filter by To review, May lack something, Approved,
Rejected or All. Pick one to see it condensed beside its original (or
either alone), with anything that may be missing named above it, then:

- **Approve** (A): it keeps what matters;
- **Reject** (R): search reads its original instead, and **Redo
  rejected** (or Condense again) condenses it again;
- **Undo**: back to review.

The next one to review opens after each decision; ↑ and ↓ move. Tick
several to approve or reject them together, or **Approve all with nothing
missing**. The summary of the knowledge base is at the top.

Condensing writes, beside the condensed files, **contents.md**: each
document and section with its file, size, the topics it covers, its
review, and the name the AI reads it by. A long document's sections go in
a folder of their own, one file each, numbered in order
(`docs/manual/02-refunds.md`). When search reads the condensed versions,
the AI's `contents` is this file, so it pulls in only what it needs.

The originals stay as they are. **What the AI reads**, in Settings, chooses
what the AI searches: the originals (the default), the condensed versions, or
both. Condensing again redoes only the documents that changed since, and the
rejected ones (index
the knowledge base first, so it sees the changes). It costs about one AI
request per document (more for long ones, fewer for short ones, which go
several to a request) and one for the summary; the card says how many
before it starts. To be quick, it uses the agent's fast model (yours in
Settings when the agent has none) and condenses three requests at a time.
When a condensed version drops something, the AI writes only the lines
to put back, which the app adds under their headings: one such request
per document (a long one is checked once its parts are merged), or one
for a group of short ones, shown only the paragraphs that have what was
left out.

Each AI request is a run in **Ask AI**, all in one conversation named
"Condense the knowledge base …": **Watch in Ask AI** on the card opens it,
so you see what the AI writes as it goes. Stop on the card, or on any of its
requests in Ask AI, stops the whole job; what is done is kept. In
Activity › History a Condense is one entry ("Condense Support docs · 14 AI
requests") that opens to list its requests, and Metrics counts it under
Knowledge bases, not Ask AI. They run beside your own
questions, so Ask AI stays free while it condenses. Metrics counts them
under Ask AI. These runs use no tools: each is given its document and only
rewrites it, so it may not search, edit files or run commands (your own
Ask AI questions keep their tools). Each works in an empty folder of its own,
not in the project, and one that takes more than 6 minutes is stopped: its
document is listed to review, and condensing again retries it. A long
document is condensed in parts (one request each, named in Ask AI), merged
after into one document; the card counts the requests as well as the
documents. Tables are searched as they are.

## Sections of a condensed copy

In **Documents**, a condensed document shows one line on top (how much
shorter, whether you edited it, whether anything of the original is
missing) and then each of its sections as a card: its title, kind and type
(business or technical), its summary and keywords, and its text. The
outline on the left jumps to each one; **⋯** above the cards has **Show the
whole page** (the page as the AI reads it), **Add a section at the end**
and **Open the file**.

- **Edit** changes a section: its title (to rename it), kind, type, summary
  and keywords as fields, and its text as Markdown (### headings for its
  parts).
- Drag a card by **⠿** to move it, or use **⋯ › Move up** and **Move down**.
- Point between two cards and choose **+ Add a section here**, or **⋯ › Add
  a section below**.
- **⋯ › Remove…** takes a section out. The original document keeps it.
- **⋯ › Redo with AI…** opens a panel at the side, in three steps: what
  should change (optional: "shorter", "add the limits"), the AI's new
  version, written again from the original document, and using it. The new
  version names any number, ID or name the current one has and it lacks,
  and nothing changes until you choose **Use this version** (or **Edit it
  first**). To change it further, write what else should change under
  **Improve it**: the AI changes the version you see, so you can improve it
  step by step, and **‹ ›** go back through every version it wrote. **Start
  again** writes it again from the original. The request is in Ask AI.

To change how the page is cut into sections in one go:

- **Edit page** opens it as one text. Each `##` heading starts a
  section and `###` a part of it: split a section by adding a heading,
  merge two by removing one, move text, or rename a heading. A section
  keeps its kind and type by its title; a new or renamed one gets a guess,
  which you correct on its card.
- **✦ Redo sections** has the AI reorganize the page, keeping its
  facts, with an optional note on how ("one section per product", "rules
  first"). It starts from the page as it is, your edits included. You see
  the new list of sections, what each holds, and anything the page has now
  that they lack; then **Use the new sections**, **Edit it first** (in the
  whole-page editor), **Try again**, or keep the current ones.

A long document condensed in parts has these buttons on each part.

**History** lists the page as it was before each change: your
edits, condensing it again, or putting back a version. Look at one, and
**Put it back** to return to it; the page as it is then is kept too, so
nothing is lost. The last 30 versions of each page are kept.

Each change rewrites the page's own index ("On this page"), the knowledge
base's contents and its search, so the AI reads what you see. A change made
while the page changed elsewhere is refused: open the document again.
Sections cannot be changed while the knowledge base is condensing.

A copy you changed counts as edited. **Condense again** keeps it, even when
its original changes or you reject it, unless you choose to condense your
edited documents again too (it asks, and their edits are then lost). An
edited copy whose original changed says so above its sections.

## Business and technical knowledge

Every section of a knowledge base is one of two kinds:

- **Business** knowledge: what the business does and why, in its own
  words. Its capabilities, the entities it works with (an order, a
  refund), their rules, processes, roles, metrics, decisions and terms.
- **Technical** knowledge: how the systems do it. Systems, components,
  APIs, data models, integrations, configuration, runbooks,
  troubleshooting and conventions.

Indexing labels each section with its kind and type: a label the document
gives it wins, then the heading it sits under, then its words. Knowledge ›
View shows the label on each section and each search result, and the list
next to the search box searches only business or only technical
knowledge. The AI can do the same: `search_knowledge` takes a `kind`
("business", "technical", or with a type, "business rule").

Business knowledge is arranged by capability: a capability (Refunds), the
sub-capabilities and entities under it (Refund request, Refund approval),
and their rules as sections. Technical knowledge is arranged by system: a
system (Billing platform), its components, and their APIs, data and
runbooks as sections. Condensing and Prepare for Confluence both follow
this, so the same question finds the same place.

## Prepare for Confluence

The **Confluence** tab in Knowledge › Open turns a knowledge base into
pages for a Confluence Cloud space, written for people and for the AI:

- a **knowledge index**: every business capability and technical system,
  with what it is for, its key terms, and links to its pages;
- a page for each **capability**, with a page under it for each of its
  sub-capabilities and business entities, and their rules as sections;
- a page for each **system**, with a page under it for each component.

Every page starts with its properties (kind, type, what it is part of, its
key terms, what implements it) and an index of its sections, each with its
kind, type, summary and keywords, so a search lands on the right section.

It goes in four numbered steps. **1** Choose business pages, technical
pages or both. **2** **Prepare pages**.
It reads the condensed versions when every document has been condensed in
the current format, and the originals otherwise. The AI plans the page
tree in one request, then writes each page from the sections given to it
(one request per page, more for a large one); every number, name and link
must still be there, as when condensing. Preparing again rewrites only the
pages whose sections changed. Pick a page to read it, or to see it in
Confluence's own format.

Prepared pages stay as they were written. When you edit sections or
condense again afterwards, the panel says how many pages are older than
your sections: choose **Prepare again** to bring them up to date before
you save the zip.

**3** **Save as zip** saves the pages, a manifest and a script that publishes
them. To publish, unzip it and follow its README: the script needs Node.js
18 or later, your Confluence site, the space key, and your email and an
API token in `CONFLUENCE_EMAIL` and `CONFLUENCE_API_TOKEN` (they stay on
your computer). `--dry-run` shows what it would do. It creates the pages
in order, under the index, and updates them when you publish again; it
changes only pages it made (labelled `kb-managed`). The panel shows where
you last saved the zip, and when. **4** shows the commands to run in the
unzipped folder; **Copy the commands** copies them.

## Reading and writing Confluence with a flow

Two ready-made flows read Confluence pages (Cloud, Data Center or Server)
into knowledge and write
knowledge to Confluence pages, both in the format above. They are in the
repository's `examples/flows` folder; bring one in with **⋯ › Import a
flow…** in Flows. Each carries a skill, *Confluence knowledge*, that every
AI step in it follows.

First, once, in **Settings › Secrets** add a secret named
`CONFLUENCE_AUTH`:

- **Confluence Cloud**: make an API token at id.atlassian.com (Security ›
  API tokens); the secret's value is your email, a colon and the token
  (`you@company.com:token`). Leave **How you sign in** at *Email and API
  token*.
- **Confluence Data Center or Server**: make a personal access token in
  Confluence (your profile › Personal Access Tokens); the secret's value
  is the token alone. Set **How you sign in** to *Personal access token*.

The flows send it only to your Confluence site, over https; it is never in
the flow file or shown to the AI. Give the site as its address:
`yourcompany.atlassian.net` for Cloud (the flows add `/wiki`), or your
Data Center's address with any path before `/rest`
(`confluence.yourcompany.com`, `yourcompany.com/confluence`).

- **Confluence: collate a topic into knowledge**
  (`confluence-read.flow.json`): for a topic whose information is
  scattered over a Confluence site. Give the site, the topic ("refund rules"), any other
  words for it, and the spaces to search (or none, for every space you can
  read). The flow:
  1. has the AI widen the search: the other words pages use for it
     (synonyms, older names, acronyms, the systems and entities involved)
     and the labels they may carry;
  2. runs a search for each and keeps the pages that match best (a page
     found by several searches, or with the topic in its title, comes
     first);
  3. follows their links: the pages they link to most (Confluence links,
     and web links to your site's pages), then the pages those link to,
     up to **How far to follow links** steps away (2 unless you change it,
     3 at most), and at most **Pages from their links** pages in all. A
     page is read once, however many pages link to it;
  4. reads the pages under the ones the search found: their child pages,
     and pages further down that mention the topic (at most **Pages under
     them**; 0 for none);
  5. reads any **Other websites to research** you give (addresses of
     pages, one per line: a supplier's documentation, a regulator's
     page), and the pages of the same sites they link to about the topic
     (at most **Pages from the websites' links**). It reads them as text,
     sends them no secret, and treats what they say as a source like any
     Confluence page: where a website and Confluence disagree, the report
     lists it;
  6. takes the parts about the topic out of each page, with its source and
     how it was found;
  7. collates them into knowledge entries that follow the template packs
     (see Knowledge entries above): organised by the topic, not by page,
     one topic per entry, each of the type that fits it (a policy, a
     process, a system, a term…), every fact once, and under each entry's
     **Sources** the pages it comes from;
  8. saves the entries into the knowledge base you name (made when new)
     and indexes it. The app checks every entry against its template
     first: what it refuses goes back to the AI with what to fix, for up
     to three rounds, and the run stops for you to check the entries.
     If you edit them there, your version is checked and saved; if you
     approve entries the app still refuses, none is saved and the report
     says what to fix.

  The report lists the places where pages disagree and the open
  questions to ask the owners. The entries are drafts until you set them
  to active. Running the flow again for the same topic replaces its
  entries and keeps their ids. What each page gave is in the run's
  history.
- **Confluence: write a knowledge page** (`confluence-write.flow.json`):
  give the site, the space key, a page title and a Markdown or text file
  from the project (a condensed document works well). The AI writes the
  page in Confluence's format, with its properties and an index of its
  sections, and the run stops for you to check it. Then the flow creates
  the page, under the parent page you name if any, or updates the page of
  that title it made before. It never changes a page it did not make (one
  without the `kb-managed` label), and saving asks for your approval like
  any change outside this computer.

To publish a whole knowledge base at once, use Prepare for Confluence.

## Tags and folding

Tag knowledge bases and skills to find them again: type in **+ add tags**
on a card (Enter or a comma adds one; × removes it). The **Tags** row
under the search shows only the items with the tag you pick; a search
finds `#tag` too. Tags are kept in the project (`.codegen/tags.json`), so
the team shares them.

Each section (Knowledge bases, Connectors, Skills) folds away with the
arrow by its title; this computer remembers it. A search or a tag shows
every section's matches, folded or not.

## Using one in a conversation

On **Flows › Start**, **+** › **Knowledge bases** connects one; the AI
then searches it first for questions it may answer, with
`search_knowledge`:

- `query`: the best passages, with the document and section they come
  from; with several knowledge bases connected, one search covers them
  all (`kbs`), best matches first;
- `around`: also the passages just before and after each one found, so
  an answer that spans paragraphs is not cut off;
- `sql` with `kb`: one read-only SELECT over its tables;
- `contents` with `kb`: its documents and sections, with their headings
  and sizes;
- `read` with `kb`: only the documents or sections the conversation needs,
  in full (`"manual.md#Refunds"` for one heading's part); `"all"` reads the
  whole knowledge base, which the AI does only when you ask for all of it.
  Long reads come in pages of 60,000 characters;
- no arguments: the knowledge bases, what they hold, their tables.

Nothing is loaded up front: the AI searches, or looks at the contents and
reads what it needs, as the conversation goes. Reading follows **Search
reads**: the originals, or the condensed versions once you choose them.

In a flow, a **Context** step can list a knowledge base as a source: when
the flow runs, its passages that best match the source's words (or the
step's purpose) go into the context the AI steps after it get.

Every AI the app runs has `search_knowledge`, so Ask AI and Chats can use
the project's knowledge bases too.

## Saving to a knowledge base

Ask the AI to keep something ("save what we found about late orders to the
knowledge base", "add docs/ to a knowledge base called Support docs") and
it calls `save_knowledge`:

- `content`: knowledge entries (below), each saved as its own file under
  `.codegen/knowledge/notes/` in the project;
- `paths`: the project's own files or folders, added as sources (only
  inside the project, never the app's `.codegen` folder);
- `kb`: an existing knowledge base's id or name; a name that matches none
  makes a new one, with its `description`;
- `check: true`: only checks the entries against their templates and
  saves nothing;
- `replace: true`: replaces the entries an earlier save with the same
  `title` made in that knowledge base, keeping their ids (a flow run again
  for the same topic does this).

The knowledge base is indexed straight away, and shows in
**Library › Knowledge**. Its files are in the project, in the hidden
`.codegen/knowledge` folder (in Finder, **Cmd + Shift + .** shows it).

### Knowledge entries

Whenever the AI writes knowledge from a conversation, in Ask AI, Chats, a
flow step or **Flows › Start › Save as knowledge**, it writes it as
entries: one topic each, of one type, so that people and the AI find the
same things in the same places.

- Each entry starts with a short block of fields: its id, title, type,
  status, owner, tags, the date it was updated and its source, and the
  fields its type needs (the date of a decision, who issued a policy, the
  system and version of an interface).
- Then the headings of its type, always in the same order, from
  **Summary** to **Sources**. A section the conversation said nothing
  about reads "Not stated in source." rather than a guess.
- The types: decision, meeting summary and incident (dated events);
  policy and business rule (what must or must not happen); how-to, process
  and runbook (steps); system, interface and data dictionary (how systems
  are built); data ownership, data classification and data lineage
  (metadata: who owns data, how sensitive it is, where it comes from and
  goes); reference and profile (values to look up); concept and term (what
  something means).

The app checks every entry before it is saved. An entry with a missing
heading, a long summary, a broken link or anything that looks like a
secret is not saved: the AI is told what to fix and tries again. In Save as
knowledge you see the checks under the entries as you edit them, with
**Fix with AI** for the ones that stop the save, and what is only worth a
look (no owner yet, a new tag) listed separately.

New entries are drafts. Each gets a permanent id (`kb-0001`), and entries
link to each other by it, so renaming one breaks nothing.

## Feedback on answers

Under each answer in Ask AI and Flows › Start, a thumbs up or down opens a
box for what was right or wrong. **Propose changes** (one AI request)
turns it into proposals of two kinds:

- **What to do** (knowledge): a fact, a correction, a definition or a
  decision, for a knowledge base. Added, it goes into that knowledge
  base's "Corrections and decisions" notes
  (`.codegen/knowledge/notes/corrections-<id>.md`), and the knowledge base
  is indexed again, so the next search finds it.
- **How to do** (skill): a rule, a step or a check, for a skill. Added, it
  goes under "Learned from feedback" in a project skill, saved as a new
  version (Library › Skills keeps the one before). An organisation's skill
  is read-only: its proposals go to a project skill of its own.

The AI proposes for the knowledge bases and skills the conversation had
first. Edit a proposal's title and text before adding it, or skip it;
nothing changes until you add one. Every feedback is kept in
`.codegen/feedback/feedback.jsonl`.

## Example: support answers

1. Knowledge › **New knowledge base** "Support docs": the folder `docs/`,
   the web page of the public FAQ.
2. **Create and index**.
3. On Flows › Start: **+** › Knowledge bases › Support docs, then ask
   "Can a customer return an opened item after 20 days?" The answer
   quotes the refund policy and says where it comes from.

## Connectors

A **connector** is a project tool set up as a live data source: its
configuration and credentials are fixed, and the AI decides only the
query, the link or the search each time. **New connector** picks the
tool, then marks each parameter as configuration (a value) or **AI
decides**. Import one in Chats (the session's **Connectors** button) or
on Flows › Start (**+** › Connectors). See Connectors and sources.

## Skills

A **skill** is a file of instructions agents follow (`SKILL.md`): how to
write, which conventions to keep, what to check. The project's skills
live in `.codegen/skills/project/`; your organisation can publish skills
for every project. Manage them from Knowledge › **Manage skills** (the
development wizard's libraries); flows use them under Context and
skills. On Flows › Start, **+** › **Skills** connects one to a
conversation: the AI reads it before answering and follows it.

A skill kept in a folder can hold more than `SKILL.md`: docs it links to
and scripts (in `scripts/`, or files such as `.py`, `.sh`, `.js`). The AI
is told the folder, its other files and its scripts, so it reads the docs
the skill points to and runs a script when the skill says to, with
`run_command` (or its own shell tool). Each run is a shell command, so
your approval settings apply: by default you are asked first. Nothing is
installed for a script (Python packages, Node): the project needs what it
uses.

**Import from GitHub…** (on the Skills section, the wizard's project
skills and **+** › **Skills**) copies skills from a repository or a
folder in it: each folder with a `SKILL.md` is one skill, named after the
`name` in its front matter (or the folder). Tick the ones to import; each
becomes a project skill with its docs and scripts. One the project already
has is imported only with **Replace** (the old copy goes to the trash).
Read a skill's scripts before an AI runs them.
