---
kind: Fixed
---

- **sessions:** a permission dialog in a session Caprock started gets its Yes/No
  card again when no hook kept it there. A background subagent's prompt was
  cleared by the main thread's turn ending while its dialog was still on the
  screen, and Claude Code's shell-parsing safety check ("can't rule out a
  dangerous removal"), which asks even in bypass, could show with no card. A
  subagent's prompt now stays until the screen shows no menu, and a "Do you
  want to proceed?" dialog with nothing queued is read off the terminal into a
  card that says so; Yes and No answer it as any other.
