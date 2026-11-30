---
kind: Added
---
- **cockpit:** beside *master failed* in the Release section, a **Fix** that
  asks once and then starts a new agent in a fresh worktree from the default
  branch, with the failed jobs, the end of the failing log and the commit,
  to fix it on a new branch and open a pull request — never pushing to the
  default branch. It says *fixing…* until the default branch has new checks
  or the agent's session ends, and is never started twice for one failing
  commit while its agent runs. When no job really failed but GitHub gave one
  no machine, the line says *master checks not run* and offers **Re-run**,
  which re-runs that commit's failed jobs on GitHub.
