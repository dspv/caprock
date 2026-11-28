---
kind: Changed
---
- **brain:** every agent session now knows 2nd Brain exists and searches it
  before guessing. A new Claude Code session gets a short preamble at its
  start — one shared memory across all projects, search it with
  `search_memories` before saying a name or decision is unknown — also in a
  repository with no history, again after `/clear` or a compaction, and in
  the handoff experiment's held-back group. Codex and Grok sessions Caprock
  starts get the same lines with their instructions. The MCP server's
  instructions are now that standing rule, and each tool says when to call
  it. A search marks every memory `exact` or `close` with the words it
  matched, counts each word's exact and close hits, and says when a word has
  no exact match ("werk" finding "work"), so near spellings no longer pass
  for real hits. An unknown project name is an error listing the known ones,
  and `cost` reports its `pricing_version` and whether it is `partial`.
