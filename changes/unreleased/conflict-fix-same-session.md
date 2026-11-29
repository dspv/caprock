---
kind: Fixed
---
- **ci:** *Resolve conflict* now asks the session you are in, as *Fix CI*
  does, instead of opening a new session; a new agent starts only when no
  session can be asked. When that session's checkout is on another branch,
  it is told to switch to the PR's branch first.
- **ci:** *agent fixing…* no longer outlives the fix: it goes once the
  session the fix went to has ended or been closed, or has stopped working,
  and once the conflict is gone or the checks run again.
