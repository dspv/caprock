---
kind: Added
---
- **teams:** a joined computer also tells its Caprock Teams server which
  merged pull requests and tags on each repository's default branch hold the
  commits it reported (numbers, hashes and times read from its own git; no
  titles), so the server can show cost per pull request and per release
  without calling GitHub. Contract 1.2; older servers ignore it.
