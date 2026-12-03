---
kind: Added
---
- **neighbours:** sessions in one repository see each other across
  subscriptions. Claude Code's own peer messaging reaches only sessions that
  share a config directory, and each subscription in Caprock is its own, so
  two sessions on two sign-ins in one folder could not see each other. Now
  each live session is told, at its own hooks, which other sessions work in
  the same checkout — name, agent, subscription, branch, what each is working
  on, the files each edited in the last half hour — once, and again only when
  that changes (at most 1.5 KB). Writing a file another session edited in the
  last ten minutes brings a one-line warning naming it. Caprock's MCP server
  gains `neighbours`, `tell_session` (a message of up to 2 KB, handed to the
  other session at its next prompt or tool call, or typed in when Caprock
  started it and it sits at its prompt) and `inbox`. The inspector names a
  session's neighbours, a click from their tabs, and the chat shows each
  message sent and received as a quiet line. Messages stay on this computer
  and are deleted after a day, or once both sessions end. Settings →
  *Sessions in one repository* turns it off.
