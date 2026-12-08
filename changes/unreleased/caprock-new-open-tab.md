---
kind: Added
---
- **cli:** `caprock new --open` makes the session an open tab in the Caprock
  app at once, in the background — the tab you are on stays in front — so it
  is also under Continue on your phone, rather than a row under *Running, no
  tab*. With no Caprock window open, the tab opens the next time one does
  (within a day, unless the session ended first); with two windows open,
  only one opens it. `--json` reports `open_tab: true`. For scripts that call
  the daemon directly, `POST /v1/agents` takes `open_tab: true`.
