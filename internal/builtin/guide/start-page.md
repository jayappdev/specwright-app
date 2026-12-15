# What's on your mind? (Flows › Start)

The quickest way in: type what you want.

- **A question or a one-time ask** ("What is…?") is answered at once, in
  a small chat on the page, with your preferences, memory, the
  Workflow Studio guide and whatever you added with the **+** button (files,
  web pages, folders, databases, tools; see Connectors and sources). Ask follow-ups;
  **Continue in Ask AI** moves the conversation there, with everything
  it used: the sources (connectors, knowledge bases, files, tools), the
  switches, and what ran (each tool call's arguments and output), so
  Ask AI and its **Automate this as a flow** keep building on them.
- **When it is not clear** (the request could mean several things, or the
  knowledge base and other sources do not settle it), the AI asks first:
  a few multiple-choice questions (`ask_user`), the likeliest answers
  already chosen. Change what you want, or write your own, and send; it
  then answers with what you chose.
- **Permissions**: the shield beside the model picks what the AI may do
  without asking (Ask every time; Allow reads and web, the default; Allow
  all in this project). See Permissions in the runs guide.
- **The model**: the pill beside **+** picks the AI model for this
  conversation (Default is the app's model, Settings). The flow wizard
  started from it and **Continue in Ask AI** use the same model.
- **Work that repeats** ("Every Monday…", "Notify me when…") opens
  **Automate this as a flow**, a quick wizard:
  1. How often will this run? **Once, now** (the AI does it in this
     conversation, with the project's tools, asking before changes) or
     **Again and again** (a flow).
  2. What starts it? **On demand** (you press Run), **On a schedule**
     (daily, weekly or every few minutes, hours or days), **When files
     change** (file patterns, in the project or a folder outside it) or
     **After another flow** (when one of your flows completes).
  3. Should it work when AI is unavailable? (tools and rules only)
  4. Will you want to chat about the results afterwards? (a Chatflow too)
  5. Review: reword the request, then **Design the flow**.

**Design the flow** opens the **flow wizard**: it lists the requirements,
asks about what is unclear, writes a plan, builds draft flows tried with
sample data, and applies the one you choose. Your answers are kept: no
AI steps when it must work without AI, and a "Chat about <flow>" Chatflow
when you want to chat afterwards. A flow that starts by itself is designed
to run with nobody there (inputs with default values, no step waiting for
a person, the result saved or sent), and applying it adds the trigger,
switched on: a file trigger fills its `changed_files` input with the
changed files, an after-flow trigger its `previous_output` input with that
run's output. Change it, or add an end date or retries, in Flow Designer ›
Inputs › Triggers.

**It is built on what the conversation used.** The flow wizard's AI is
given the conversation's sources, and the conversation itself, shortened:
- **A connector:** a tool step that names the connector
  (`"connector": "<id>"`), so it runs with the connector's fixed
  configuration and its own credentials; the values it decides per run
  (the SQL, the link) are taken from the conversation or made inputs.
  Several connectors of one tool (two Postgres databases) each get their
  own step, never merged.
- **A project tool:** a tool step with the arguments the conversation
  used. What changes between runs becomes an input.
- **Credentials:** each one is checked:
  - one saved for the project (or in the environment or keychain) is
    found when the flow runs;
  - one set only for that session is asked for when the flow runs, unless
    you save it for the project;
  - a credential's value never goes into the flow.
- **A knowledge base, files, a folder or a web page:** a Context step
  source, so the AI steps get their content.
- **A skill:** added to the flow's skills.

The review step lists these sources, and the flow wizard shows them at
the top.
