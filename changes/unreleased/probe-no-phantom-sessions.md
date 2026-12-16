---
kind: Fixed
---
- **hooks:** Caprock no longer records its own `claude` runs as your sessions.
  Claude Code fires the session start and end hooks even for `claude mcp
  list`, which the inspector's Connectors section runs about once a minute
  per folder, so an empty session that began and ended in the same second
  kept appearing in every folder with a live session. Every short run Caprock
  makes for itself (`claude mcp list`, `claude mcp add/remove`, `--version`,
  `codex login status`, the 2nd Brain and Mail calls) now carries
  `CAPROCK_PROBE=1`, and the hook shim drops the events of a run that has it,
  silently. Sessions you start, or ask Caprock to start, are recorded as
  before.
