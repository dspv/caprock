---
kind: Added
---
- **team:** a project's **Team**. On the project's page, say which agent is
  responsible for what (Codex for data scraping and content, Claude Code for
  landing pages and deploy); every Claude Code, Codex, Grok and Hermes
  session started in the project is then told the team, its own part and the
  teammates running now. *Give the team a task* starts the lead with the task;
  the lead does its part and starts each teammate for its part with the new
  caprock MCP tool `start_teammate`, limited to the agents on that team, in the
  same folder, one level deep and four at once. Teammates appear in the
  sidebar named for their part and report back with `tell_session`. Nothing
  leaves the computer (ADR-131).
