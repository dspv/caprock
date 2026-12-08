---
kind: Changed
---
- **perf:** the Session page, the phone home's lists and the Cost summary ask
  the daemon at most every 2 s instead of every 400 ms while agents work, and
  an unchanged answer redraws nothing. The Session timeline keeps the rows
  that arrived live and the pages loaded with "load earlier" when the page
  refreshes, instead of starting over. A kept answer equal to the last one is
  not rewritten to browser storage, shared answers are let go after half a
  second, timeline rows out of view are not laid out, and the last few
  timers (cockpit subagents, Compare attempts, PR fix checks, shared dev
  servers, Jarvis, a phone's role check) stop while the window is hidden.
