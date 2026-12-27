---
kind: Fixed
---
- **codex:** tokens Codex writes to the prompt cache are counted once. They
  were also in the input, so on models with a cache-write price a turn cost too
  much. Stored turns are recounted once, with their session and day.
