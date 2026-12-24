---
kind: Added
---
- **handover:** the session that asked for a hand-over now hears what became
  of it without asking: Caprock tells it at its next step when you approve or
  decline it, when it reaches the other session (typed in, or at its next
  step), when that session takes it on and when it finishes, with the last
  line it wrote; the closing news is typed in at its prompt if it is waiting.
  A new MCP tool, `hand_over_status`, reads a hand-over's whole record by its
  number, and the app shows *Approved 12:27 · delivered 12:28 · taken on
  12:29 · finished 12:55* for the hand-overs you approved lately.
