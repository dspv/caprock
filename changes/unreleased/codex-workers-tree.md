---
kind: Added
---
- **codex:** a Claude Code session that drives `codex exec` workers — itself
  or through a script one of its subagents runs — shows them in Now's
  subagent tree: one *Codex × N · K in parallel* row under that subagent,
  how many are done and, from three done on, when the rest should be (an
  estimate). Opened, a square per run or one lane per worker over time,
  coloured done, running, retried or failed, with the batch's tokens, cost
  and retries; a click on a run shows its times, tokens and cost and opens
  its Codex session. The runs no longer crowd the session list as sessions
  of their own; their cost still counts everywhere.
