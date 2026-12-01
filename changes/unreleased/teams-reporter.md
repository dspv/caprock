---
kind: Added
---
- **teams:** Caprock Teams, for teams that run a Caprock Teams server:
  `caprock team join <server>` joins this computer, after showing what the
  first report would send and asking. It then reports usage counters per
  session and hour (agent, model, tokens, cost, re-reads) with the
  repository, branch, folder name and Git email to that server only, never
  to caprock.dev, and never prompts, replies, commands or files.
  `caprock team preview` prints the next report byte for byte, and
  `caprock team leave` asks the server to delete this computer's data.
  Nothing of Teams runs on a computer that has not joined.
