---
kind: Fixed
---
- **ui:** the sidebar's *Recently closed* lists only what you closed again.
  Sessions that never had a tab — a timer's run, a headless job, another
  tool's session — no longer land there as *new session* every minute and
  push your closed tab out of the five; entries they left are dropped. A
  row is named as its tab was, or by its project and the time it closed
  (*caprock · 15:42*) when it had no title yet. *Show all closed tabs*
  (it was *Show all in History*, which opened the Lifetime cost page) now
  opens the list of every kept closed tab, newest first, where a click
  reopens one.
- **ui:** empty sessions — a `claude` that started and ended at its prompt
  with no turn, no token, no tool call and no title — are left out of the
  sidebar and its counts, Recently closed, ⇧⌘T and Home's lists. They stay
  in the database and in search.
