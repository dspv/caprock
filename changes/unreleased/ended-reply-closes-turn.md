---
kind: Fixed
---
- **chat:** a session whose agent has finished and is waiting for your answer
  no longer says *No reply from Claude… The request may have stalled* when its
  Claude Code started before Caprock's hooks were installed (an Orca session
  on a station, for one): the reply that ended the turn now ends it, in the
  chat and in the sidebar's *no reply*.
