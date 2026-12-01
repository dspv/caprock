---
kind: Added
---
- **brain:** 2nd Brain now catches decisions that contradict each other.
  After its reads, it compares each new decision with the project's current
  decisions on the same topics or names (at most 10, with the same model and
  daily limit as the reads, its tokens in the same token line): the same
  thing or a clear update replaces the older one as before, and a
  contradiction becomes a conflict. The 2nd Brain screen lists open
  conflicts with their count and reason, each with *Keep A*, *Keep B* and
  *Dismiss*; a dismissed pair is never raised again. Each memory in one says
  *Conflicts with …*, and `search_memories` and `current_decisions` name the
  other memory so an agent asks you instead of guessing. Nothing is sent
  anywhere the reads do not already go.
