---
kind: Fixed
---
- **resources:** the Caprock resources panel lists leftover processes and
  offers Stop instead of saying *Looking at them now…* forever. On a busy
  computer the panel threw away every list that took over 30 seconds, so it
  never showed one; now it shows its own list whatever its age, the count,
  rows and list come from one check (the status bar's count follows it), and
  it says when the check is slow, why it failed with **Try again**, or that
  nothing is left to stop. Each leftover command, Claude or Codex process and
  helper is listed with its command, age, memory, the folder and session it
  came from, a sentence on whether stopping it is safe, and its own **Stop**,
  confirmed in the panel. The daemon's scan no longer holds the resource
  meter while it reads the database.
