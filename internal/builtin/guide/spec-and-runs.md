# Spec workflow, Ask AI, runs and history

## Spec workflow
Turns a written spec into working code with GitHub Spec Kit:
constitution → specify → clarify → plan → tasks → implement, each step run
by the AI with an approval gate after it. Tabs: Setup (the development
wizard: language, libraries, rules), Input (the spec), Run.

## Ask AI
A free conversation with the AI about the project, with the project's
tools. Add files, folders, web pages or earlier runs as context; continue
any earlier run; the AI asks before it edits files or runs commands.

## Runs, history and results
Every run (a prompt, a flow run, a workflow step) has an id and a results
folder, `.codegen/runs/<date>/<run id>/`: `summary.md`, the prompt, the
answer, each tool call's input and output, and for flows each step's
input and output. **History** lists them all; **Metrics** counts runs, AI
calls, tokens, cost and hours saved.

## Permissions
When the AI wants to do something it has no standing permission for
(edit outside the project, run a command), the app asks: allow once,
allow for this run, or deny.
