# Knowledge skills and Confluence pages (2026-12-16)

The knowledge bases now follow hidden knowledge skills (`internal/kbskill`):
every section is business or technical, with a type, and both condensing
and Prepare for Confluence write in the skills' format and hierarchy.
Branch `feature/knowledge-skills`.

| Id | Priority | What | Why |
| --- | --- | --- | --- |
| KB-A | High | The knowledge skills (core, business, technical), their types, the section and page markers, a classifier for unlabelled text, and the page index. | One place that says what good knowledge looks like, for people and for the AI. **Done**: `internal/kbskill` (embedded skill pages, `Prompt`, `ParseMarker`, `ClassifyDoc`, `Outline`, `WithIndex`, `Normalize`). Notes saved from Ask AI go through `Normalize`. |
| KB-B | High | The index labels each passage with its kind and type; search can keep to one kind. | Quicker, more precise answers. **Done**: `sw_sections` beside the FTS table (index version 4, so each knowledge base is rebuilt once); older indexes are labelled when read. `search_knowledge` takes `kind`; Knowledge › View shows the labels and has a Business/Technical filter. |
| KB-C | High | Condensing writes the new format; documents condensed before are redone. | One format everywhere. **Done**: `condenseFormat = 2`; the card counts old-format documents. |
| KB-D | High | Prepare for Confluence: a page tree (index › capability › sub-capability or entity; system › component), each page with properties and a section index, in Confluence storage format, saved as a zip with a publish script. | Read in place by people and by the AI, on the company's Confluence Cloud. **Done**: `internal/kbpages`, `core/kbconfluence.go`; one AI request plans the tree and one writes each page, with the same fact check as condensing; preparing again rewrites only changed pages. The script (`publish-to-confluence.mjs`, Node 18+) uses REST v1 with an API token from the environment and changes only pages labelled `kb-managed`. |
| KB-I | High | Importable flows that read Confluence pages into knowledge and write a knowledge page to Confluence, with the skill. | Asked for after KB-D: one page at a time, from a flow, without the zip. **Done**: `examples/flows/confluence-read.flow.json` and `confluence-write.flow.json`, generated with `go run ./scripts/gen-confluence-flows` from `examples/flows/confluence/` and `kbskill.ConfluenceSkill` (the hidden skill plus `skills/confluence.md`, how to read and write storage format). They use `http_request` with a secret (Basic, email:token) and JSONata steps; the write flow stops for review and updates only `kb-managed` pages. `TestConfluenceExampleFlows` imports both and checks their steps on sample Confluence answers. Found on the way: the designer took every JSONata step's result for text and warned about each field read from it (now learned from a run, Go and JS), and warned that `auth_scheme` and `auth_secret` looked like passwords (now not, for built-in tools). |
| KB-E | High | The UI, the browser preview, the guide and the glossary. | **Done**: Knowledge › View (labels, filter, Prepare for Confluence panel with the page tree and both previews), checked at 900 px in light and dark. |

## Later

| Id | Priority | What | Why |
| --- | --- | --- | --- |
| KB-F | Medium | A shared knowledge repository, well categorized, not only on this computer: a git repository of knowledge packs (Markdown in the skills' format with a manifest), indexed locally after a pull. | The team shares one curated knowledge set; git gives history and review. |
| KB-G | Medium | Read knowledge in place from Confluence (and SharePoint) through their APIs, using the pages' properties and section indexes. | No copy to keep in step; the index written by KB-D makes the search precise. |
| KB-H | Low | Publish from the app itself, with the token kept in the OS keychain. | One step instead of unzipping and running the script. |
