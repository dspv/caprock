---
kind: Fixed
---
- **projects:** on Windows, stopping the daemon could hang for good while a
  repository folder was being added to the git watcher at the same moment
  (fsnotify's Windows backend loses the wake-up its Close waits for). Adding,
  removing and closing are now one at a time. Found as a 10-minute test
  timeout on Windows CI.
