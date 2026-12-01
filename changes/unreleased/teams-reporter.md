---
kind: Added
---
- **teams:** Caprock Teams, for teams that run a Caprock Teams server:
  `caprock team join <server>` joins this computer, after showing what the
  first report would send and asking. It then reports usage counters per
  session and hour (agent, model, tokens, cost, re-reads) with the
  repository, branch, folder name and Git email to that server only, never
  to caprock.dev, and never prompts, replies, commands or files.
  Each hour also carries the hashes of commits you made and loops by tool
  name. `caprock team preview` prints the next report byte for byte, and
  `caprock team leave` asks the server to delete this computer's data.
  After joining, Settings gains a Teams section with every switch, the
  preview and Leave; joining and leaving take effect without a restart.
  Team rules your team's admin writes on the server reach your agents at
  session start, in the repositories each names (`caprock team rules` lists
  them; `caprock team set receive off` stops and removes them).
  Nothing of Teams runs or shows on a computer that has not joined.
