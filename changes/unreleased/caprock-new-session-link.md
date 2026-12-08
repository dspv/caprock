---
kind: Added
---
- **cli:** `caprock new` starts a session from a script — in a folder, with a
  name and a first prompt (`--prompt`, `--prompt-file`, or standard input
  with `--prompt-file -`), an agent, a permission mode and a subscription by
  id or label — and prints a link that opens it in Caprock on your phone
  while access from anywhere is on, plus its address on this computer.
  `--json` for programs; distinct exit codes for Caprock not running (3),
  bypass needing its consent (4) and a wrong flag or folder (2).
- **phone:** a session link (`#/session/<id>?machine=…`) opens that session
  on the computer it names, switching to it first; a phone or browser not
  paired with that computer says so and how to fix it — including that
  Slack's and Mail's own browsers keep no pairing. In the iOS app the link
  opens the app (needs the next app build).
