---
kind: Changed
---
- **daemon:** the automatic move at a plan limit, and the move back after the
  reset, no longer stop a session's background work silently. A session
  running background subagents, shells or monitors is not moved: its limit
  strip warns *Dspv hit its limit. Moving to Zen would stop: 2 shells, 1
  monitor.* with **Move now** and **Wait**, and the desktop app shows a
  notification. Move now moves at once; Wait, or no answer, moves it once
  that work has ended. A session with no background work moves as before.
