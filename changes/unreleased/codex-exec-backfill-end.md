---
kind: Fixed
---
- **codex:** `codex exec` runs that finished before the update that ends them
  on completion no longer stay live for a day: when Caprock starts, a live
  run whose file already says it finished or failed is ended and leaves the
  list and the fleet's live count. A run still working stays, and keeps its
  place in its project's *background runs* row after a restart.
