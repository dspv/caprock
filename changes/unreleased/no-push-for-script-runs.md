---
kind: Fixed
---
- **app:** no more *Needs approval* for a `claude -p` run started by a script
  or a schedule. Claude Code refuses such a request by itself, so the
  notification opened a session with nothing to answer. Same for Telegram.
