---
kind: Added
---
- **teams:** a computer that joined a Caprock Teams server and is connected to
  GitHub now also tells it which cloud agent (Claude, Codex, Copilot, Cursor,
  Devin or Jules) opened a merged pull request, so the server can say that the
  pull request's cost leaves that agent's own spend out. `caprock team preview`
  shows it as `cloud_agent`.
