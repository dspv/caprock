---
kind: Fixed
---
- **ci:** a session's CI block finds the pull request of a worktree it edits
  however the path is spelled: on Windows a file written under an 8.3 short
  name (`C:\Users\RUNNER~1\…`), with either slash or another drive-letter
  case, and on macOS under `/var` for `/private/var` or through a symbolic
  link, is matched to the same checkout, so the session's own checkout no
  longer takes one of the three places kept for the others it edits.
