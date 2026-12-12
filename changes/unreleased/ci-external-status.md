---
kind: Added
---
- **ci:** a pull request that failed on a check outside GitHub Actions —
  Cloudflare Pages, Vercel, Netlify, any commit status or other app's check
  run — now says why under its row in the CI panel, with *Open log* to its
  build log, and Fix CI hands the agent that check's name, reason and log
  link (for Cloudflare Pages, how to reach the log with wrangler) instead of
  a message about flaky checks. The reason and link are what GitHub already
  returns; Caprock asks those services nothing.
