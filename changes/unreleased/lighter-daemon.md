---
kind: Changed
---
- **daemon:** less memory and fewer git processes beside an open window. The
  list of a session's changed files no longer carries every patch: a patch is
  read when you open its file. A repository's address and branch are asked of
  git only when the repository changed, and in a very large checkout `git
  status` rests longer between an agent's edits.
