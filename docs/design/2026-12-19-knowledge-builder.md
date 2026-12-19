# Knowledge Builder

A plan, with wireframes, for one place where you build a knowledge base step by step:

1. Bring in sources from many places.
2. Gather them without overflowing the AI's context.
3. Shape the content: filter, refine, edit, correct with AI, reorder.
4. Structure it: sort each part into its kind of knowledge, apply that kind's template, and split or merge it into entries.
5. Publish it as a folder or zip, as a draft, to Confluence, or through a connector.

It builds on what the app already does. Condensing, section editing, versions, review, the template packs and Prepare for Confluence all become steps of the Builder; none of them is replaced. Nothing it does is hidden: every step shows what it did and lets you change it (the app's rule that internal workings, where visible, are editable).

Status: plan only, no code yet. The decisions at the end are open.

## What exists today

| Area | Today | Where |
|---|---|---|
| Knowledge bases | Sources (folder, file, url, github, tool), index of passages and tables, search, knowledge brief | `internal/core/knowledge*.go` |
| Reading files | Text, PDF (no OCR), Word, Excel, PowerPoint | `internal/kbfiles` |
| Signed-in pages | `browse_page` reads a page of an allowed site as you, with single sign-on (Entra, Okta, Google) | `internal/browser`, Settings › Signed-in sites |
| Connectors | A project tool with fixed settings and its own secrets; MCP servers become tools | `connectors.go`, `connector_creds.go`, `mcpservers.go` |
| Condense | Each document rewritten into entries, one topic each, checked against the template packs, reviewed | `kbcondense*.go`, Review tab |
| Editing | Sections: edit, move, add, remove, redo with AI; whole page: split, merge, rename, resection with AI; versions with restore | `kbsections.go`, `kbpage.go`, `kbversions.go`, `KBSections.jsx` |
| Template packs | 15 entry types in packs: episodic, rules, procedural, technical, factual, semantic (+ connector, by a person only); checks and fixes | `internal/kbskill` |
| Context budget | Ranking, priorities and a token budget, but only in a flow's Context step | `internal/flow/context.go`, `flowrun_context.go` |
| Confluence | Prepare for Confluence (page tree), a zip with a Node script (Cloud email and token only); the read and write example flows (Cloud, Data Center, PAT) | `kbconfluence.go`, `internal/kbpages`, `examples/flows/confluence` |

What is missing, in short:

- **Sources:** no Confluence, signed-in-site, connector or SharePoint/OneDrive source kinds.
- **Context:** no budget for building a knowledge base.
- **Editing:** none across documents (filter, merge, find-and-fix, reorder).
- **Structure:** no step to sort content by kind of knowledge before templates are applied, and no metadata kind.
- **Publishing:** no plain zip or folder export, no direct upload to Confluence, no overwrite-or-append choice, no publishing through a connector.

## The idea

The Builder is a mode of a knowledge base: **Knowledge › a knowledge base › Build**. It has five steps along the top, and you can go back to any of them. Each step works on the knowledge base's **workspace**: the gathered material, kept as **items**. An item is a passage of a source, with its source, its place in the source, its size in tokens, its kind of knowledge and its status: kept, left out, or edited.

```
Sources  ──▶  Gather  ──▶  Shape  ──▶  Structure  ──▶  Publish
 where        what fits     what it     kinds, templates,  where it
 from         the budget    says        entries            goes
```

- A step's work is saved as it happens, so you can stop and come back.
- Changing an earlier step marks the later ones out of date. It never throws away your edits: a re-run keeps an edited item, as condensing does today with "keep edited".
- The existing tabs (Documents, Review, Confluence, Settings) stay. The Builder uses the same parts: section cards, the page editor, versions and the review list.

## 1. Sources

Every source kind, with what it takes and how it reads:

| Kind | You give | How it reads | New? |
|---|---|---|---|
| Folder or file | A folder or files. A OneDrive or SharePoint library synced to your computer is a folder, and works today | `kbfiles`: text, PDF, Word, Excel, PowerPoint | Exists |
| Excel workbook | A file, and optionally sheets and ranges | `internal/xlsx`: each sheet a table, each row kept with its headings | Sheet and range choice is new |
| Public website | Page addresses; optionally follow links on the same site that are about the topic, N pages, N steps | `http_batch as_text` (as the Confluence read flow does) | New kind (the flow has it) |
| Signed-in site (SSO) | Page addresses on a site in Settings › Signed-in sites; the same link-following | `browse_page`, as you, read only | New kind |
| Confluence | Site, sign-in (PAT for Data Center or Server, email and token for Cloud), then a space, a page and its children, or a search (CQL or words) | The Confluence REST API, in Go, the way the read flow does it | New kind |
| SharePoint / OneDrive online | A site, library, folder or file link | See decision 1 | New kind |
| Connector | A connector, and the values to ask it for | `RunConnector`; its output read as text, JSON or files | New kind (today only a "tool" source) |

Each source has:

- **Include and leave out:** words, paths, spaces or labels.
- **A refresh:** by hand, or when the knowledge base is indexed.
- **What it gave last time:** the number of items, and the skipped ones with their reasons.

Secrets are held by name only, as now. A signed-in site must be on the allowed list. Text from a website or a connector is treated as data, not instructions, as in the read flow.

```
┌ Build · Fees knowledge ───────────────────────────────────────────────┐
│ ● Sources   ○ Gather   ○ Shape   ○ Structure   ○ Publish              │
├───────────────────────────────────────────────────────────────────────┤
│ Sources                                                 [ + Add ▾ ]   │
│ ┌───────────────────────────────────────────────────────────────────┐ │
│ │ Confluence · confluence.acme.com (personal access token)          │ │
│ │ Space FEES, page "Fee exclusion" and its children · 42 pages       │ │
│ │ Read 10:24 · 3 skipped (no access)              [Edit] [Read now] │ │
│ ├───────────────────────────────────────────────────────────────────┤ │
│ │ Signed-in site · intranet.acme.com/fees (Entra)                    │ │
│ │ 3 pages, links about "fee" 1 step away · 9 pages   [Edit] [Read]  │ │
│ ├───────────────────────────────────────────────────────────────────┤ │
│ │ Excel · OneDrive/Fees/fee-codes.xlsx · sheets Codes, Waivers       │ │
│ │ 2 tables, 418 rows                                  [Edit] [Read] │ │
│ ├───────────────────────────────────────────────────────────────────┤ │
│ │ Website · regulator.example.org/fees · 4 pages      [Edit] [Read] │ │
│ └───────────────────────────────────────────────────────────────────┘ │
│ + Add: Folder or files · Excel · Website · Signed-in site ·           │
│        Confluence · SharePoint or OneDrive · Connector                │
│                                                  [ Next: Gather ▸ ]   │
└───────────────────────────────────────────────────────────────────────┘
```

## 2. Gather without overflowing the context

Everything read is kept on disk, all of it, however large. The AI only ever sees a part that fits. The budget logic of the flow Context step moves into a shared package, used by both the flow step and the Builder: chunking, removing repeats, ranking against a goal, priorities and fair shares.

- **A goal:** "Fee exclusion rules and how fees are calculated". It ranks items, as a Context step's goal does.
- **The budget:** how many tokens one AI call may get; the default follows the model. A meter shows what is gathered, what is kept for the next step, and what is over.
- **Priorities per source:** high, normal or low, as in the Context step. A source's unused share goes to the others.
- **Repeats** across sources are found and kept once; the item shows every place it came from.
- **Working in batches, never one big call:** a step that needs the AI (condense, sort by kind, structure) sends the items in batches that fit the budget. Then it brings the batch results together through an outline: the topics and where each is said. So 2,000 pages work like 20, only slower. This is how condensing already works, one document or unit at a time; the Builder plans the batches over the whole workspace instead.
- **Over the budget:** the meter says which items are left out of this pass, and why (low rank, a repeat, a low-priority source). You can raise the budget, keep an item by hand, or let the AI condense the overflow into a brief that keeps its source labels, as the Context step can.

```
│ ○ Sources   ● Gather   ○ Shape   ○ Structure   ○ Publish              │
│ Goal  [ Fee exclusion rules and how fees are calculated          ]    │
│ Budget per AI call [ 24 000 ] tokens   Batches planned: 7             │
│ ███████████████████░░░░░░░  gathered 161k · kept 148k · 13k left out  │
│                                                                       │
│ Source                 Priority   Items   Tokens   Kept   Left out    │
│ Confluence FEES        high ▾      214     96k     96k    —           │
│ intranet.acme.com      normal ▾     31     22k     20k    2k repeats  │
│ fee-codes.xlsx         normal ▾      2     31k     31k    —           │
│ regulator.example.org  low ▾         9     12k      1k    11k low rank│
│                                                     [Show left out]   │
```

## 3. Shape: filter, refine, edit, correct with AI, reorder

A list of the items, grouped by source or by topic, with filters by source, kind, status, words and rank.

- **Keep or leave out** an item, or many at once ("leave out everything from the 2019 archive").
- **Edit** an item in place. It is marked edited, a later re-run keeps it, and its earlier version stays.
- **Correct with AI**, on one item or a selection: rewrite, fix facts against another item, translate terms, shorten, split, merge. You type a note, see a before and after, and accept or reject each change.
- **Find and fix across items:** "the fee code is FX-12 everywhere, not FX12". The AI proposes the changes in the items it finds, shown as a list of changes to accept.
- **Reorder** by dragging, or with "Order by AI" (by topic, by process order), which you check before it takes effect.
- **Conflicts:** items that disagree are flagged side by side, as the read flow's report does. You choose one, keep both with their sources, or ask the owner (a gap, listed in the report).

This is the section-card editing of today, Edit, Move, Redo with AI and versions, made to work on any items across documents.

```
│ ○ Sources   ○ Gather   ● Shape   ○ Structure   ○ Publish              │
│ [Search…]  Source [All ▾]  Kind [All ▾]  Status [Kept ▾]   214 items  │
│ ☐ Select all          [Keep] [Leave out] [Correct with AI…] [Order ▾] │
│ ┌───────────────────────────────────────────────────────────────────┐ │
│ │ ⠿ ☐ Positions excluded from fee calculation      Confluence p.12  │ │
│ │       "A position is left out when its account is closed…"        │ │
│ │       rules · 210 tokens · ranked 0.92        [Edit] [AI] [⋯]     │ │
│ │ ⠿ ☐ ⚠ Waiver period: 30 days (Confluence) vs 14 days (intranet)    │ │
│ │       conflict                [Use one ▾] [Keep both] [Ask owner] │ │
│ │ ⠿ ☐ ✎ Fee codes FX-01…FX-40                     fee-codes.xlsx     │ │
│ │       edited by you · table, 40 rows           [Edit] [AI] [⋯]    │ │
│ └───────────────────────────────────────────────────────────────────┘ │
│ Find and fix across items: [ FX12 is written FX-12                ] ▸ │
```

## 4. Structure: kinds of knowledge, templates, segments

**Sort by kind.** The AI proposes, for each item, the kind of knowledge it is, from the template packs:

| Pack | Entry types | Holds |
|---|---|---|
| Episodic | decision, meeting summary, incident | What happened, and why |
| Rules | policy, business rule | What must or must not be done |
| Procedural | how-to, process, runbook | How to do it |
| Technical | system, interface, data dictionary | How it is built |
| Factual | reference, profile | Facts to look up |
| Semantic | concept, term | What things mean |
| Metadata | to define: see decision 3 | Data about the knowledge and the data: owners, systems of record, classifications, lineage, retention |
| Connector | connector (written by a person) | How to reach a system |

- Each item shows its proposed kind and type, with the AI's confidence.
- You can change any of them, alone or many at once.
- A filter shows the uncertain ones first.
- The rules the AI sorts by are in the skill, which you can read and edit, like every skill.

**Apply the templates and partition.** Items of one topic and type become one entry, in that type's template. The Builder proposes the partition: which items make which entry, with an entry's size kept to 100 to 400 words and never over 600, so a big part (a data dictionary of 400 rows) is split into several entries that link to each other. You can:

- move an item to another entry;
- merge two entries or split one;
- rename an entry, or change its type (the template follows);
- "Re-partition with AI" with a note ("one entry per fee type").

The template checks that `save_knowledge` runs today run here live. Each entry shows its problems, and **Fix with AI** fixes them; the same checks, so nothing passes here that the save would refuse.

```
│ ○ Sources   ○ Gather   ○ Shape   ● Structure   ○ Publish              │
│ Kinds   rules 38 · procedural 21 · technical 9 · semantic 44 ·        │
│         metadata 12 · factual 6 · unsure 7 ▸                          │
│ ┌ Outline ──────────────────┐ ┌ Entry ───────────────────────────────┐│
│ │ ▾ Rules                   │ │ Fee exclusion of closed accounts     ││
│ │   • Fee exclusion of …  ✓ │ │ business-rule · rules · 312 words    ││
│ │   • Waiver eligibility ⚠2 │ │ From 4 items (Confluence p.12, p.14, ││
│ │ ▾ Procedural              │ │ intranet /fees/closed, …)            ││
│ │   • Apply a fee waiver  ✓ │ │ ## Rule  … ## Exceptions  …           ││
│ │ ▾ Technical               │ │ ## Sources  …                        ││
│ │   • Fee codes (1 of 3)  ✓ │ │ [Edit] [Split] [Merge with ▾]        ││
│ │   • Fee codes (2 of 3)  ✓ │ │ [Change type ▾] [Fix with AI]        ││
│ │ ▾ Semantic …              │ └──────────────────────────────────────┘│
│ └───────────────────────────┘    [Re-partition with AI…]              │
```

## 5. Publish

Choose one target or several. Each is a preview first, then the real thing:

| Target | What happens |
|---|---|
| Knowledge base (draft) | The entries are saved into the knowledge base as drafts (`save_knowledge`, with replace), indexed and searchable; you set them active when checked. This is what the read flow does today |
| Folder or zip | Markdown entries (one file each, by pack and type), an index page, the sources list and a manifest, in a folder you choose or a zip. Optionally with the Confluence storage format and the publish script, as today's zip has |
| Confluence | Uploaded from the app, to a site, space and parent page you choose, with a PAT (Data Center or Server) or email and token (Cloud). See below |
| Connector | Any connector that writes (a CMS, a wiki, SharePoint through an MCP server): you map the entry's fields to its values once, and the Builder calls it for each entry |

**Confluence, when a page already exists** (found by title in that space):

- **Update pages this made, leave others** (the default, as today: pages labelled `kb-managed`).
- **Overwrite:** replace any page of that title. You confirm, with the list of pages that will be replaced.
- **Append:** add the entry under the page's current content, in a section marked with its date.
- **Skip:** leave the page; the report lists it.

Every write to Confluence or a connector is listed in the preview, and needs your approval, as any change outside this computer does. A dry run lists what would happen without changing anything. The report lists each page or item with its link and what was done: created, updated, appended, skipped or failed.

```
│ ○ Sources   ○ Gather   ○ Shape   ○ Structure   ● Publish              │
│ ☑ Knowledge base, as drafts                     138 entries           │
│ ☑ Zip   [ ~/Desktop/fees-knowledge.zip ]  ☑ with Confluence format    │
│ ☑ Confluence  confluence.acme.com · space FEES · under "Knowledge"    │
│      When a page exists:  (•) update pages this made, leave others    │
│                           ( ) overwrite   ( ) append   ( ) skip       │
│ ☐ Connector  [ Choose… ▾ ]                                            │
│                               [ Preview (dry run) ]   [ Publish ▸ ]   │
│ Preview: 112 new · 21 updates · 5 left (not made by this, kept)       │
```

## 6. Condense and editing become part of it

| Today | In the Builder |
|---|---|
| Condense a knowledge base | Structure, run over the workspace (per document as now, or across documents) |
| Review tab (approve or reject condensed pages) | The checks and the before and after in Structure; the Review tab stays for the existing flow |
| Section cards: edit, move, redo with AI | Shape (items) and Structure (entries) use the same cards |
| Page editor, resection with AI | Re-partition with AI, and the entry editor |
| Versions and restore | On every item and entry |
| Prepare for Confluence and the zip | Publish › Zip with the Confluence format, and Publish › Confluence |
| Confluence read flow | Sources › Confluence and Website; the flow stays, as the same steps in a flow |

The Knowledge screen gets **Build** on each knowledge base. A knowledge base that has never been built opens on Sources; one that has been built opens where you left it.

## Safety

- **Secrets:** by name only, never on disk or shown to the AI. A source's secret is sent only to that source's site, over https.
- **Signed-in sites:** only allowed domains, read only, as `browse_page` is today.
- **Untrusted text:** text from websites, connectors and Confluence is data, not instructions, in every AI prompt.
- **Overwrite** in Confluence needs a confirmation with the list of pages, and every outward write needs approval.
- **Storage:** everything stays in the project's Flow Studio folder (through `apphome`), with redaction of secrets in what the run records.

## Phases

Each phase ends usable, with its tests, guide pages and a check at 900 px in a light and a dark theme.

1. **Builder frame and workspace:** the five steps, items stored, Sources with the existing kinds and Excel sheets, Gather with the budget and meter (the shared context package).
2. **New sources:** Confluence (PAT and Cloud), public websites, signed-in sites, connectors. SharePoint and OneDrive as decided below.
3. **Shape:** filters, keep or leave out, edit, correct with AI with before and after, find and fix across items, reorder, conflicts.
4. **Structure:** sort by kind (with the metadata pack), partition into entries with live template checks, re-partition with AI.
5. **Publish:** knowledge base drafts, folder or zip, Confluence upload with overwrite, append or skip, connectors; the report.
6. **Fold in:** Build on every knowledge base; condense, review, Prepare for Confluence and the read flow reuse the Builder's parts; the guide.

## Decisions to make

1. **SharePoint and OneDrive online.**
   - (a) **Synced folders**, which work today: sync the library with OneDrive and add it as a folder.
   - (b) **Signed-in browser**, reading SharePoint pages and lists as you through single sign-on. It reads pages, not files.
   - (c) **Microsoft Graph** with a sign-in through Entra. It needs an app registration by your IT.
   - (d) **A Microsoft MCP server** as a connector.

   Recommended: (a) now, and (b) for SharePoint pages, with (c) or (d) later if IT agrees.
2. **Where it lives:** a Build mode inside a knowledge base (recommended), or a separate Knowledge Builder screen.
3. **Metadata knowledge:** what goes in it. For example:
   - owners and systems of record;
   - data classification and retention;
   - lineage (where data comes from and goes);
   - glossary links;
   - or the knowledge base's own metadata (sources, freshness).

   This decides its entry types and templates.
4. **Confluence append:** under the page's content with a dated section (as proposed), or at the top, or as a child page.
5. **Order of work:** as in the phases, or the publish targets (zip, Confluence upload with overwrite or append) first, since they are the smallest and most asked for.
