---
kind: Added
---
- **mcp:** hand-overs: when you ask an agent to pass a task to another
  session on your behalf, it calls the new `hand_over` tool instead of
  sending a note. Caprock shows the task, the agent's reason and your own
  latest prompt to it on a card on the computer and on your paired phone;
  you approve it on the phone with one tap (and may trust the same two
  sessions for an hour). Only then is the task typed into the other session
  as your own message, numbered, with an *approved by you* mark in its chat,
  and the receiving agent can check the number with `verify_assignment`.
  The approval is signed with a key made and kept on the phone, so nothing
  on the computer — not an agent, not a script with Caprock's files, not the
  dashboard itself — can approve one. The computer can only decline.
