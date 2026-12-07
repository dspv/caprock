---
kind: Fixed
---
- **hooks:** on Windows a Claude Code session is recorded with Claude Code's
  own process again, not the Git Bash each hook runs in, which is gone a
  moment later. The session no longer reads as ended while it runs, and its
  agent's `whoami` finds it, so `neighbours` and `tell_session` can name the
  sender (#1299).
- **hooks:** `caprock hooks status` no longer says `exists: false` for the
  `caprock hook` command an install without a separate `caprock-hook` uses
  (the desktop app, WinGet) while that program is there.
