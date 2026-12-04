---
kind: Changed
---
- **ci:** the e2e shards install the headless shell's system libraries from
  `.deb` files a master-only CI job keeps in a cache, instead of downloading
  them from the Ubuntu mirror on every shard, which at times served them so
  slowly that a 4-minute shard took up to 19 minutes. apt still resolves and
  hash-checks the same packages; a cache miss downloads them as before.
