# Knowledge skill: business knowledge

Business (semantic) knowledge says what the organisation does, in its own
words, so that a person new to it, or an AI, can answer "what is it", "what
are the rules" and "who decides".

## Hierarchy

    Business
    └── Domain                 a broad area (Payments, Customers, Supply)
        └── Capability         what the business is able to do (Refunds)
            └── Sub-capability or business entity   (Refund request, Refund method)
                └── Sections: rules, concepts, processes, metrics…

- Each capability is a page. Each of its sub-capabilities and business
  entities is a page of its own under it. Their rules are sections of those
  pages.
- A capability belongs to one domain. A concept used across capabilities
  lives where it is defined, and others link to it.

## Types

| Type | Use it for |
|---|---|
| capability | a capability page's overview: purpose, scope, actors |
| sub-capability | a part of a capability with its own rules |
| entity | a business entity (Order, Customer, Refund request): what it is, its attributes, its states |
| concept | a term or idea and what it means |
| rule | a business rule or policy: what must or must not happen |
| process | a business process: steps, who does each |
| role | a role or team: what it is responsible for, what it may decide |
| metric | a measure or KPI: definition, formula, unit, target |
| decision | a decision taken: what, when, why, what else was considered |
| glossary | a list of terms with their meanings and synonyms |
| term | a knowledge entry: a word or acronym with a short definition |
| how-to | a knowledge entry: one task one person does, step by step |
| policy | a knowledge entry: requirements people must follow |
| business-rule | a knowledge entry: conditions and outcomes, as a table |
| reference | a knowledge entry: values to look up (rates, limits, codes, contacts) |
| profile | a knowledge entry: the attributes of one thing |
| meeting-summary | a knowledge entry: what a meeting decided, and its actions |
| incident | a knowledge entry: what went wrong, its impact, cause and fix |
| data-ownership | a knowledge entry: who owns a data set, its steward and system of record |
| data-classification | a knowledge entry: how sensitive data is, how to handle and keep it |
| data-lineage | a knowledge entry: where data comes from, what changes it, where it goes |

The knowledge entries' types (and concept, process, decision) are the
templates for knowledge saved from a conversation: see the entries skill.

## A capability page

Sections, in this order, leaving out those the source has nothing for:

1. **Purpose** (capability): what the capability is for, in two or three
   sentences, and who it serves.
2. **Scope** (capability): what is in it and, as plainly, what is not.
3. **Actors and roles** (role): who takes part and what each may decide.
4. **Key terms** (glossary): a table, Term | Meaning | Also called.
5. **Business rules** (rule): the rules that apply to the whole
   capability (rules of one entity or sub-capability go on its page).
6. **Process** (process): the main flow, numbered, with the actor of each
   step.
7. **Metrics** (metric).
8. **Decisions** (decision).

## A sub-capability or business entity page

1. **Definition** (entity or sub-capability): what it is, in one paragraph.
2. **Attributes** (entity): a table, Attribute | Meaning | Allowed values.
3. **States** (entity): its lifecycle, as a table State | Meaning | Next
   states, when it has one.
4. One section per rule (rule), each written as:

        ### <The rule, named in a few words>
        <!-- kb: business rule | summary: … | keywords: … -->
        **Rule:** <what must or must not happen, one sentence, with its numbers>
        **Applies when:** <the conditions>
        **Exceptions:** <each exception, or "None stated">
        **Example:** <an example from the source, when it has one>

5. Processes, metrics and decisions specific to it, as on a capability
   page.

## The master index

The app builds one master index page from the page tree: a row per
capability with its domain, purpose, key terms, its sub-capabilities and
entities, and the technical systems that implement it. Give every
capability a one-line purpose and its key terms so that row reads well.
