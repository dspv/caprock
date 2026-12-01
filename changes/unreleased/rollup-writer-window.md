---
kind: Fixed
---
- **rollup:** a write from the dashboard during a long first import (adding a
  project, keeping a memory) is certain to get its turn: once a second the
  import leaves the database free long enough for it, where before it got in
  only when a retry happened to fall in one of the short pauses between the
  import's batches.
