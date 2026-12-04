---
kind: Changed
---
- **ci:** the macOS release compiles the desktop app for Apple silicon and
  Intel at the same time instead of one after the other
  (`scripts/app-universal-cargo.sh`, Tauri's runner in `app-release.sh`), so
  the universal `.dmg` is ready sooner; what ships is built and signed as
  before. The `app release cache (macos universal)` job can now be started by
  hand on a branch, where it always compiles.
