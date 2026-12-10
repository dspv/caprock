---
kind: Added
---
- **agents:** *Codex as a helper*, a switch in the Inspector's Connectors
  section, lets Claude Code ask Codex for help in that project, on your own
  ChatGPT sign-in. Use it for a second opinion or a draft such as an email.
  It registers Caprock's small `caprock mcp codex` server with Claude Code
  for that folder only (`claude mcp add -s local`), so nothing is written
  into the repository. It takes effect in a new session. Each Codex run
  shows under the Claude session that asked for it, with its cost. When
  Codex is not installed or not signed in on the session's computer, the
  row offers **Install** or **Sign in** instead. It works for a session on a
  linked computer too: there it installs Codex, or signs it in with a
  one-time code shown on your laptop. While the switch is on, the helper
  is not listed again as a server (#1351).
