# Chatflows

A **Chatflow** is a flow with a **Chat** step: instead of running to an
end, it opens a conversation about its data.

- The steps **before** the Chat step are the **setup**: they run once when
  a chat starts (load sales rows, fetch tickets, read a spec). Their
  results are the chat's data, kept for the whole session.
- Each path **after** the Chat step is a **tool the chat can run**
  (a query, a fetch, a chart). Its first step names it.
- The Chat step holds the assistant's instructions, starter questions,
  the model and a cost limit.

Use it on the **Chats** screen: pick the Chatflow, fill its inputs, chat.

## What a chat can do

- **Query its data with SQL**: table-shaped setup results become tables
  (`setup_<step>`); the AI asks `data.query` for exact numbers.
- **Search documents**: text results are indexed for search.
- **Draw charts and tables** with a chart tool.
- **Remember**: preferences and findings are kept in **Memory** for the
  next sessions of the same Chatflow (see Memory and preferences).
- **Become a flow**: a chat's useful steps can be saved as a flow
  ("chat feeds automation").

## Example: chat about sales

1. Inputs: `year`.
2. Tool `sales-export --year {{inputs.year}}` → CSV rows (setup).
3. Chat step: "Answer questions about the sales rows. Use tables or charts."
4. After the Chat step: a path "Draw a chart" (chart tool with
   `{{chat.result}}`, the rows of the last query).

Ask: "Which region sold most in Q3?" → the AI queries `setup_sales`,
answers with a table, and can draw it.

## Flow or Chatflow?

- A **flow** runs to the end and gives results: reports, files, messages.
- A **Chatflow** sets up data and then answers questions about it.
- The flow wizard can make both: answer "Yes" to "chat about the results
  afterwards" and applying it also makes "Chat about <flow>".
