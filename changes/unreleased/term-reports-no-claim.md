---
kind: Fixed
---
- **terminal:** A session open on the Mac and on a phone at once no longer
  flickers between the two sizes. Each terminal's automatic answer to the
  program (Codex asks where the cursor is after every resize) counted as
  typing and took the session's size for that device, so the two took it
  from each other without end. Those answers no longer count; typing,
  clicking or focusing a terminal still does.
