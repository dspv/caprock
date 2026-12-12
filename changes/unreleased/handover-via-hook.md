---
kind: Fixed
---
- **handover:** an approved hand-over to a Claude Code session that is
  working no longer waits in its message queue until the turn ends: it
  reaches the session at its next step (its next tool call or prompt), the
  way a note from another session does, still marked with its number so
  `verify_assignment` confirms it. A session at its prompt is typed into at
  once as before, and one whose turn ends first gets it typed in then.
  Messages you send yourself, and hand-overs to Codex and other agents
  without hooks, keep the queue.
