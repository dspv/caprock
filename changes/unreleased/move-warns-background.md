---
kind: Added
---
- **ui:** moving a conversation to another subscription now warns first when
  the move ends a session that still runs background work: under the
  question, in its own warning line, *Its background work stops: 2 subagents,
  1 monitor.* Confirm stays available: a session whose turn ended and that
  only waits on background work may now be moved, where before it read
  *after this turn* until the work finished. A session Caprock did not start
  is left running with its work, so it gets no warning.
