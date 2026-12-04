---
kind: Added
---
- **ui:** in the right panel, a merged pull request's row now shows how long
  its CI ran beside its agent cost: the last green `ci.yml` run, from its
  start to its end. A release just out shows its `release.yml` run the same
  way. Hover for every run with its result and time. Nothing is shown until a
  green run has finished, and no new GitHub request is made: the times come
  from the runs list Caprock already reads.
