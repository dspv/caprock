---
kind: Fixed
---
- **daemon:** a conversation moved to another subscription runs in exactly the
  permission mode it ran in. A session in Claude Code's default mode stays in
  it, where before it started in the mode Settings sets for new agents, so a
  session that asked for permission could come back in bypass. The mode for
  new agents applies only to a session that never reported one.
