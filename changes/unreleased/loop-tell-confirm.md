---
kind: Changed
---
- **ui:** a loop alert's **Tell the agent** no longer opens a box of text to
  read and edit. It asks once, *Tell the agent? Confirm · Cancel*, the way
  Fix CI does; Confirm sends the same `[Caprock]` heads-up into the session's
  queue (the exact words on hover) and the card says *Sent to the agent*,
  *Will send when it finishes this turn* or *Not sent:* and why.
