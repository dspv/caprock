---
kind: Fixed
---
- **cli:** on a Homebrew install on Linux, the status line and the login item no
  longer store the path inside one version's folder, which the next upgrade
  deletes: they store the `bin/caprock` link. Run `caprock service install`
  once to rewrite a login item made by an earlier version.
