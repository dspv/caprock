---
kind: Fixed
---
- **team:** On Windows, leaving a Caprock Teams server could fail with "the
  process cannot access the file because it is being used by another process"
  when the daemon was reading `team.json` at that moment. Removing it and
  saving it over itself now wait for that read to finish.
