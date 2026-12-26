---
kind: Fixed
---
- **ui:** Home's *What should we work on?* and Quick chat start an agent this
  computer has. They started Claude Code even where only Codex was installed
  and showed the raw error. With no agent installed the box offers the
  install and keeps what was typed.
- **ui:** A chat whose Claude Code or Codex is not signed in says so and
  opens its sign-in screen, and the task it was started with stays on
  screen. It read *No messages yet*.
- **cli:** `caprock up` with nobody at a terminal (`</dev/null`, as agents,
  cron and services run it) no longer takes the silence for a yes and edits
  `~/.claude/settings.json`.
