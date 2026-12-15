# Spec workflow: personas, named approvals, Confluence review and an audit record

Status: in progress. Date: 2026-12-08.

**Built** (branch `feature/spec-harness`): the harness (section 0), people and named approvals (2), the record and versions (6), OBSOLETE (7). **Next:** personas (1), waiting for the persona rules; then knowledge bases (4), Confluence (3), assignees and QA sign-off (5).

## Goal

Make the Spec workflow accountable from end to end:

1. Each step is done by a **persona**: Product Owner, Architect, Developer, DevOps, Tech Writer, Reviewer or QA Engineer.
2. Each step names **who is responsible and who approves**. The workflow does not move on until that person approves.
3. The spec, and optionally the plan, are **published to Confluence**, and the step waits for approval there.
4. **Plan** can draw on chosen **knowledge bases**.
5. Every step and item is **recorded**: date, version, persona, name, item, description.
6. An item replaced by a conflicting statement is **marked OBSOLETE**, never deleted, and ignored from then on.

## What exists today

- **Steps** (`internal/workflow/workflow.go`): Constitution, Specify, Clarify, Plan, Tasks, Analyze, Implement, then Verify, FlowWright's own testing step (`/flowwright.verify`).
- **Approval:** a step's `Gate` pauses it for approval when it ends. The approval is anonymous: queue items are accepted or waived with `By: "you"` (`internal/core/queue.go`).
- **Traceability** (`internal/trace`):
  - items: requirements FR-###, success criteria SC-###, clarifications CLR-###, designs DES-### and tasks T###, linked by `**Satisfies**:` and `[FR-…]` tags;
  - each item has `Added`, `Changed` and `Removed` times, and a hash;
  - export to ReqIF;
  - no version, owner, persona or obsolete status.
- **Knowledge bases** (Knowledge screen, `search_knowledge`) are used by flows (Context step) and chats. Spec workflow steps only get rules and tools (`RunContext`).
- **Confluence:** no integration. `browse_page` (PR 65) is read-only, so it cannot publish.

## Design

### 0. Two layers: the harness and the personas

The workflow is split in two. The **harness** decides _what happens and in what order_, and enforces the rules. The **personas** decide _how a step's work is done_. A persona never changes what the harness enforces.

| Harness (code, enforced)                                          | Persona (data, editable)                         |
| ----------------------------------------------------------------- | ------------------------------------------------ |
| The steps and their order                                          | Name and role                                    |
| Gates: no step moves on without the named approval (section 2)     | Instructions and point of view                   |
| Who is asked to be responsible and to approve                      | Which tools, knowledge bases and skills it may use |
| Publishing to Confluence and waiting there (section 3)             | Model                                            |
| The record: date, version, persona, person, item (section 6)       | What it must produce (a checklist for its output) |
| OBSOLETE statuses, versions and traceability ids (section 7)       | How it reviews another persona's draft           |
| Rules on outward actions (a publish needs a click)                 |                                                  |
| Which persona leads and supports each step (the table in section 1) |                                                  |

**Rules between the two:**

- **Rules can't be prompted away.** Approvals, the record and OBSOLETE marking are done by the harness in code, never by asking the AI. A badly written or edited persona cannot skip a gate or lose a record entry.
- **One place joins them.** The step → lead and support personas table belongs to the harness's settings. A persona does not name the steps it runs, and holds no workflow logic ("after this, go to Plan"). Such logic belongs in the harness.
- **A persona can't approve.** Personas draft and review; only a named person approves (section 2).
- **Personas are versioned.** Each persona file has a version, and the record notes it next to the persona, e.g. `architect@3`. A change to a persona is visible in the audit.
- **The harness provides, the persona narrows.** The harness decides which tools and knowledge bases a step may have at all. A persona can only use a subset of those, never add to them.
- **Tested apart:** harness tests check gates, versions and the record using a stub persona. Personas are judged by their output, e.g. against their checklist and the step's Rubric.
- **Teams change personas, not the harness:** adding a Security Reviewer or renaming Tech Writer is a new or edited persona file, with no code change.

### 1. Personas

- **A persona** is: id, name, version, instructions, and optionally its tools, knowledge bases, skills and model (a subset of what the step allows, section 0).
- **Storage:** `.codegen/personas/<id>.md`, with front matter for the settings and the body as the instructions. They are edited in Library, like skills.
- **Built-in personas:** `product-owner`, `architect`, `developer`, `devops`, `tech-writer`, `reviewer`, `qa-engineer`.
- **On each step:** `Step.Lead` (one persona) and `Step.Support` (others), set in the harness's settings, not in the persona files. The defaults:

  | Step                | Lead          | Support   |
  | ------------------- | ------------- | --------- |
  | Constitution        | Architect     | Reviewer  |
  | Specify, Clarify    | Product Owner |           |
  | Plan                | Architect     | Developer |
  | Tasks               | Developer     | DevOps    |
  | Analyze             | Reviewer      |           |
  | Implement           | Developer     | DevOps    |
  | Verify              | QA Engineer   |           |
  | Document (optional) | Tech Writer   |           |

- **How a step runs:** the lead persona's instructions go into the step's prompt. Each supporting persona then runs a short review pass on the lead's draft, adding review notes that the lead's next run takes in. The review pass is a second AI call per supporting persona, so a step can switch it off.

### 2. People and named approvals (the foundation)

- **People:** the project keeps a list of people (name, email, roles), in `.codegen/people.json`, edited in Settings or from the step.
- **Asked at the start of each step:** who is _responsible_ (the author) and who _approves_. The answers are filled in from the last feature.
  - Specify asks for the Product Owner.
  - Plan asks for the Architect and Developer.
  - Implement asks for the Developer.
  - Verify asks for the Tester.
- **The step's gate becomes a named approval.** It records:
  - the approver;
  - the decision: approve, request changes or reject;
  - a comment;
  - the date;
  - the version and hash of the document approved.
- **Changing an approved document** (a new hash) invalidates the approval: the step must be approved again.
- **Nothing moves on without a recorded approval.** The AI can never approve, and no tool or flow can either.
- **About identity:** an approval made in the app records a typed name; it is _attested_, not proven. A Confluence approval (section 3) is _authenticated_: Confluence knows who signed in. A project setting can require authenticated approval for some steps.

### 3. Confluence: publish and wait for approval

- **Connector:** base URL, space key, parent page, and an API token or personal access token in the keychain. It uses the REST API, not the read-only browser. Publishing is an outward action: each publish shows what will be sent where, and needs a click.
- **What is published** after Specify, and optionally after Plan:
  - a page per document, titled `<feature> — Specification`;
  - a **Page Properties** macro at the top with Feature, Version, Persona, Author, Approver and Status;
  - a **Status** macro set to IN REVIEW;
  - the document's content converted to Confluence storage format, or inside a Markdown macro where the site has one.
- **Waiting:** the step shows _Waiting for approval in Confluence_. The app checks every few minutes (with the triggers' scheduler) and on _Check now_. A page counts as approved by one of these, chosen per project:
  - an approvals app's state (Comala Document Management and similar);
  - the Status macro set to APPROVED;
  - a label, e.g. `approved`;
  - an `Approved by` page property.
- **Recorded on approval:** the approver as Confluence reports them, the Confluence page version and the document's version.
- **A new version** of the document is published as a new page version, and needs approval again.

### 4. Plan with knowledge bases

- **Picker:** `Step.Knowledge` lists knowledge base ids, chosen in the Plan step's options.
- **Before the run:** the app searches each chosen knowledge base with the spec's requirements (one query per requirement group) and adds the best passages, with their sources, to the prompt. `search_knowledge` is also callable during the run.
- **Sources in the plan:** plan.md gets a **Sources** section. A design element may say `**Based on**: <kb>/<document>`.
- **In the record:** which knowledge bases were searched, which passages were used, and when each knowledge base was last indexed.

### 5. Implement (Developer) and Verify (QA)

- **Implement:** tasks get an **assignee** from People. The developer named at the start accepts each task; the phase's `By` becomes that person's name instead of "you".
- **Verify:** runs as QA Engineer and asks for the tester. QA signs off each requirement next to the test evidence already recorded (`Verified`, `Evidence`).
- **End to end:** requirement → design → task → code → test → each step's approver, in the Requirements matrix and the exports.

### 6. The record

- **The log:** add-only, `specs/<feature>/record.jsonl`, next to the spec and `trace.json` and committed with them (the constitution's is `.specify/memory/record.jsonl`). One entry per event:

  ```json
  {
    "at": "2026-12-08T10:12:00Z",
    "version": "1.1",
    "step": "specify",
    "persona": "product-owner",
    "personaVersion": 3,
    "person": "A. Example",
    "item": "FR-012",
    "action": "changed",
    "description": "Partial shipments allowed (CLR-003)",
    "run": "…",
    "doc": "spec.md",
    "hash": "…"
  }
  ```

  Actions: `created`, `changed`, `reviewed`, `approved`, `changes-requested`, `rejected`, `published`, `superseded`, `obsolete`, `accepted`, `waived`, `verified`.

- **Document control:** each document (spec.md, plan.md, tasks.md) gets a table in a section of its own at the end, so Spec Kit's commands read the documents as before. Columns: Version, Date, Persona, Author, Approver, Summary.
- **Versions:**
  - 0.1, 0.2… while drafting;
  - 1.0 when first approved;
  - 1.1, 1.2… for each later change, each needing approval again;
  - 2.0 when the scope changes (set by hand).
- **Where it shows:** the Requirements screen shows each item's version, owner, persona and status. The ReqIF and CSV exports and the Confluence page carry the same.

### 7. OBSOLETE: superseded and ambiguous statements

- **Statuses:** items are `active`, `superseded` or `obsolete`, with `SupersededBy`, `Reason`, `At` and `By`.
- **How a candidate is found:**
  - a Clarify answer that contradicts an existing requirement;
  - a conflict that Analyze reports;
  - a requirement rewritten so that its meaning changes. The earlier wording is kept as an obsolete version of the item, e.g. FR-004 v1 obsolete, v2 active.
  - an old vague statement (a `[NEEDS CLARIFICATION]`, or one the EARS check flags) that a clarification has resolved.
- **The AI proposes and a person confirms.** For example: "FR-004 is superseded by FR-012 (CLR-003)". The Product Owner confirms or declines; nothing is marked without that, and each decision is recorded.
- **Never deleted.** In spec.md the item stays, struck through and tagged:

  ```
  - ~~**FR-004**: Orders ship in one parcel.~~ **[OBSOLETE: superseded by FR-012 on 2026-12-08, CLR-003]**
  ```

  Or it moves to an `## Obsolete requirements` section, chosen per project.

- **Every step's prompt** says to ignore items marked OBSOLETE.
- **Traceability:**
  - obsolete items are not counted as coverage gaps;
  - a task, design or test still linked to one is flagged, e.g. "T014 implements obsolete FR-004";
  - exports include them, marked.

## Order of work

1. The harness (section 0), with people, named approvals and the record (sections 2 and 6): everything else uses them. Personas are stubbed until step 3.
2. OBSOLETE statuses in `internal/trace`, with the proposal and confirm flow (section 7).
3. Personas and which step uses which (section 1).
4. Knowledge bases in Plan (section 4).
5. The Confluence connector, publishing and waiting for approval (section 3).
6. Assignees, QA sign-off and the full traceability export (section 5).

## Open questions

1. **Confluence edition:** Cloud or Data Center/Server? The REST APIs and authentication differ.
2. **"As a macro":** a Markdown macro (needs a Marketplace app), Page Properties, an Excerpt, or something else?
3. **How approvers approve in Confluence:** an approvals app (which one), the Status macro, a label, or a comment?
4. **Identity:** is a typed name enough for Developer and QA sign-off, or must every approval come through Confluence or SSO?
5. ~~**Where the record lives:**~~ Decided: in the project, next to each spec, committed to git as part of the audit trail.
6. **Personas:** separate AI passes per persona (better results, more cost), or one combined prompt?
7. **Persona overrides:** can a project edit the built-in personas, or only copy them under a new id? Copying keeps the built-ins comparable across projects.
