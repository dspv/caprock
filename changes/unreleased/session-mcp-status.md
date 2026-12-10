---
kind: Added
---
- **agents:** Caprock reads a session's MCP servers and claude.ai connectors,
  with whether each is connected, failed or needs a sign-in, from `claude mcp
  list` on the computer the session runs on, in its folder and on its
  subscription (`GET /v1/sessions/{id}/mcp`). This is the groundwork: the
  Inspector shows it next, with a Connect button (#1345).
