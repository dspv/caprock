---
kind: Fixed
---
- **phone:** a message Claude Code takes into the turn it is running no
  longer vanishes from the chat 15 s after the turn ends. Claude Code
  records such a message only as a queued-command line in its transcript,
  which Caprock skipped; it is now the session's own message in the chat,
  where it was taken in, and your bubble gives way to it. A message no
  record ever carries ends as *Sent — not shown in the transcript*, with
  Dismiss, instead of disappearing.
- **chat:** a message the session has just recorded no longer shows twice for
  a moment, as its own message and as your bubble beside it.
- **phone:** the *Sent* and *Queued* bubbles of what Caprock typed in survive
  a restart of the daemon: the list is kept in the database, so a phone that
  reloads afterwards still shows them.
