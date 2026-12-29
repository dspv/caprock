---
kind: Changed
---
- **teams:** `caprock team join` works the first time on a computer where
  Caprock was just installed. It offers to start Caprock, waits while the
  sessions there are read, then shows what would be sent and asks, instead of
  stopping with an error. The summary now waits for Codex, OpenCode, Cursor,
  Hermes and DeepSeek sessions too, not only Claude Code's.
