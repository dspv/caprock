---
kind: Added
---
- **brain:** 2nd Brain reaches every agent Caprock starts, each through its
  own CLI's mechanism (ADR-115). The preamble now also goes to Gemini CLI
  (its SessionStart hook), OpenCode (an instructions file), Hermes (its
  ephemeral system prompt, which carries a project's instructions too) and
  Cursor (its sessionStart hook, once Caprock's Cursor hooks are on). The
  `caprock` MCP server is added for that session alone to Claude Code,
  Codex, Gemini CLI and OpenCode sessions, without touching their config,
  unless the agent already has it. Gemini CLI sessions also get the
  memories a prompt names, as Claude Code's do. Connect now covers Gemini
  CLI, Grok Build and Cursor. All of it follows Settings → Memory between
  sessions.
