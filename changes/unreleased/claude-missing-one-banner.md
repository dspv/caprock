---
kind: Fixed
---
- **ui:** on a computer without Claude Code, Settings showed two problems at
  once — "Live activity is a few seconds late … run caprock hooks install" and
  "Claude Code was not found" — and it was not clear which to act on. It now
  shows one: "Claude Code isn't installed on this computer", the official
  install command, and a Connect button that installs Caprock's hooks so its
  sessions show live once it is in. Now no longer shows the hooks banner while
  Claude Code is missing. With Claude Code present and hooks missing, the
  Settings banner gets an Install hooks button instead of only the command.
