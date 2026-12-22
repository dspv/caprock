---
kind: Changed
---
- **ui:** when an agent dies on its own (a signal or a crash, not `/exit`),
  its tab now closes and a toast names the session, the time and the cause.
  Before, it became an empty shell under the session's name, which stayed
  under *Open*. The session is on Recently closed, and reopening it there
  continues the conversation. Shells already left that way close when the
  app loads, if nothing was typed into them: their line neither answered nor
  dismissed, and no program running in them.
