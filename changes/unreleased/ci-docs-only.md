---
kind: Changed
---
- **ci:** a pull request that changes only documentation — Markdown outside
  the code trees (`README.md`, `docs/`, `.ai/`, `changes/`) and the pictures
  under `docs/` — runs no build or test job: they show as skipped, which
  `ci verdict` passes, and the docs checks (tables, links, no Cyrillic,
  changelog fragments) still run. The two Markdown files a test reads count
  as code.
- **e2e:** the Recently closed test with background runs no longer fails on a
  slow runner: it started its runs after the page opened and waited 15 s for
  a row the page learns of only on its 15 s fallback poll, so a spawn just
  after one tick missed the wait. The runs now start before the page opens.
