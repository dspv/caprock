---
kind: Added
---
- **mcp:** hand-overs: when you ask an agent to pass a task to another
  session on your behalf, it calls the new `hand_over` tool instead of
  sending a note. Caprock shows the task, the agent's reason and your own
  latest prompt to it on a card on the computer and on your paired phone;
  you approve it with one tap (and may trust the same two sessions for an
  hour). Only then is the task typed into the other session as your own
  message, numbered, with an *approved by you* mark in its chat, and the
  receiving agent can check the number with `verify_assignment`. On the
  phone the approval is signed with a key made and kept there; no MCP tool
  can approve one.
