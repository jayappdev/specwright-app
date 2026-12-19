# Knowledge Builder (2026-12-19)

The plan, with wireframes: `docs/design/2026-12-19-knowledge-builder.md`.
A knowledge base's **Build** tab, in five steps: Sources, Gather, Shape,
Structure, Publish. Built in the order of the plan's phases.

| Id | Priority | What | Why |
| --- | --- | --- | --- |
| KBB-1 | High | The builder's frame and workspace: the five steps, Sources with the existing kinds and an Excel sheet and cell choice, Gather with the goal, the budget per AI call, the most AI calls, priorities per source, the meter, the reasons, and keep or leave out by hand. | Bring many sources together without overflowing what the AI reads. **Done**: `internal/ctxfit` is the fitting the Context step used, now shared (its tests unchanged), with a reason for each part and pins; `internal/kbbuild` is the workspace (items keyed by document and words, so pins last through indexing again; batches planned in order); `core/kbbuild.go` reads the index into it and keeps the workspace in `.codegen/knowledge/.build/<id>.json` (removed with the knowledge base); App methods `KnowledgeBuild`, `SaveKnowledgeBuild`, `PinKnowledgeItems`; `views/KnowledgeBuild.jsx`. A file source of an Excel workbook takes `sheets` and `cells` (`kbfiles.ExcelRead`, `ParseRange`), checked when it is saved. Checked at 900 px in light and dark. |
| KBB-2 | High | New sources: SharePoint and OneDrive (synced folders, and pages through the signed-in browser), signed-in websites, Confluence by PAT or Cloud token (a space, a page and its children, or CQL), connectors; include and leave-out filters; refresh. | Sources from wherever the team keeps them. |
| KBB-3 | High | Shape: filters, edit, correct with AI (before and after), find and fix across items, reorder by hand or by AI, conflicts. | Refine what was gathered before it is structured. |
| KBB-4 | High | Structure: sort into the template packs, with a metadata pack (data ownership, classification, lineage); partition into entries; move, merge, split, change type; re-partition with AI; live template checks and fix with AI. | Each part of the knowledge in the template that fits it. |
| KBB-5 | High | Publish: drafts in the knowledge base, a folder or zip, Confluence (update the pages it made, overwrite with a list to confirm, append as a dated section below, or skip), a connector with a field map; a dry run and a report. | Put the result where people and the AI read it. |
| KBB-6 | Medium | Fold condensing, sections and editing into the builder's steps. | One place to work on a knowledge base. |
