---
kind: Fixed
---

- **fix(ui):** a new chat starts on the newest version of the model you picked.
  The pick was kept by exact version, so whoever once chose Opus 5.5 stayed on
  it after Opus 5.6 came out. A saved model that is no longer offered now moves
  to the newest of its family: Opus to Opus, Sonnet to Sonnet.
