---
kind: Added
---
- **cli:** `caprock cost` prints tokens (input, output, cache write, cache read)
  and estimated cost per project, session, agent, model or day, over any range,
  as a table or `--json`.
- **cli:** `caprock search "words"` finds what your agents wrote, across every
  project and agent, and prints the command that resumes the session. `--agent`,
  `--project`, `--since` and `--limit` narrow it.
