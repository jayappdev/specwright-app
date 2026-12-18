# Knowledge skill: technical knowledge

Technical knowledge says how the systems work, so that an engineer, or an
AI, can find the right component, call its interfaces, configure it and fix
it.

## Hierarchy

    Technical
    └── System                 an application or platform (Billing platform)
        └── Component          a service, module, job or database (Refund service)
            └── Sections: interfaces, data, configuration, runbooks…

- Each system is a page; each of its components is a page of its own under
  it; their details are sections of those pages.
- A system or component names the business capabilities it implements, so
  a business question reaches the system that answers it, and the reverse.

## Types

| Type | Use it for |
|---|---|
| system | a system page's overview: purpose, capabilities served, owners |
| component | a component's overview: what it does, where it runs, its code |
| api | an interface: endpoints, operations, events, their inputs and outputs |
| data-model | tables, fields, messages, files and what each holds |
| integration | how it connects to another system: direction, protocol, data |
| config | settings: name, meaning, default, where set |
| runbook | how to do an operational task, step by step |
| troubleshooting | symptoms, causes and fixes |
| convention | coding, naming or design rules to follow |
| reference | other technical facts |
| interface | a knowledge entry: an API, event or file interface |
| data-dictionary | a knowledge entry: the fields of a table, file or message |
| connector | a knowledge entry, written by a person: a live system to ask for fresh data |

The knowledge entries' types (and system, runbook) are the templates for
knowledge saved from a conversation: see the entries skill.

## A system page

1. **Purpose** (system): what the system does, in two or three sentences.
2. **Capabilities served** (system): the business capabilities it
   implements, by name.
3. **Environments** (reference): a table, Environment | URL or location |
   Notes.
4. **Integrations** (integration): a table, System | Direction | Protocol |
   Data.
5. **Owners and contacts** (reference).

## A component page

1. **Purpose** (component): what it does, where it runs, where its code is
   (paths and repositories in backticks).
2. **Interfaces** (api): a table, Method | Path or name | What it does,
   then a section for each interface that needs more: its inputs, outputs,
   errors and an example request in a code block.
3. **Data** (data-model): a table, Field | Type | Meaning.
4. **Configuration** (config): a table, Setting | Meaning | Default.
5. **How to** (runbook): one section per task, numbered steps, commands in
   code blocks with their language.
6. **Troubleshooting** (troubleshooting): a table, Symptom | Cause | Fix.
7. **Conventions** (convention).

## Writing technical sections

- Names of code, paths, settings, tables and endpoints exactly, in
  backticks.
- Commands, code, SQL and configuration unchanged, in fenced code blocks
  with their language.
- Versions and environments stated where the source gives them.
