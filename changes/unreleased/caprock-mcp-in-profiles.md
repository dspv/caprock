---
kind: Added
---
- **subscriptions:** sessions on an added Claude Code subscription
  (Settings → Subscriptions) now get Caprock's `caprock` MCP server — 2nd
  Brain's search_memories, session_prose and the rest — like sessions on your
  own sign-in. Connect for Claude Code in Settings → 2nd Brain registers it in
  each subscription too, Disconnect removes it there, and a subscription added
  while your own Claude Code is connected gets it on that click. It runs the
  same `claude mcp add`, pointed at the subscription's folder, and copies
  nothing else of your config: no other MCP servers, permissions, hooks or
  secrets. The 2nd Brain row shows which subscriptions have it and offers
  *Connect Work* for one that does not. Nothing runs at start-up, and nothing
  is sent anywhere.
