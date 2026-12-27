---
kind: Fixed
---
- **A release is called out only when all of it is built.** Where a tag starts
  several workflows, the right panel read the newest one alone, so it could say
  *is out* while the installers were still building and no update was offered
  yet.
