---
kind: Fixed
---
- **teams:** `caprock team join` against a server whose certificate this
  computer does not trust (behind Caddy's local CA, or a company's own) now
  says so and names the fix: *If your company uses its own certificate
  authority, add --ca-file <its PEM file>*. With a `--ca-file` that does not
  vouch for the server, it says that file is the wrong one.
