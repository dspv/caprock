---
kind: Fixed
---
- **team:** `caprock team join` run before Caprock had read this computer's
  sessions said "Nothing new to send." and asked for a yes; up to five weeks
  of history nobody had been shown were sent afterwards. It now says it has
  not read the sessions yet and does not join: open Caprock or run
  `caprock up`, then run the same line again. With `--yes` it still joins,
  and says that it could not show the first report. `caprock team preview`
  says the same on such a computer instead of "Nothing new to send."
