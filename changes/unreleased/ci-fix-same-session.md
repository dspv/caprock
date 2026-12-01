---
kind: Fixed
---
- **ci:** Fix beside *master failed* goes to the session whose panel it is
  in, not a new agent: it asks *Ask caprock to fix master's CI?*, types the
  failed job and the end of its log into that session's chat (the bubble
  shows at once, *from CI · Fix master at a1f2189*) with the task to fix it
  on a new branch and open a pull request, never pushing to master, and the
  line says *Sent to caprock* or *Queued for caprock*. A new agent starts
  only when there is no session in front or Caprock can't type into it,
  and the confirm then says why first (*This session was started outside
  Caprock, so Caprock can't type into it — start a new agent instead?*).
  Fix CI and Resolve conflict on a pull request now name who gets them the
  same way.
