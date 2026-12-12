---
kind: Fixed
---
- **perf:** the daemon reads far less of its database with the window open.
  2nd Brain's status is counted again only when 2nd Brain changes, the
  settings or the day change, or every 30 seconds, instead of on every ask
  (the sidebar, the 2nd Brain screen and Settings each asked every 4 seconds
  while a build waited); counting the sessions that used Caprock's tools
  reads 3.4 MB instead of 310 MB on a 2.9 GB test database; projects' activity
  is summed at most every 15 seconds while agents work; summaries reuse the
  session list for 15 seconds; and subscription spend is kept five minutes.
  `caprock doctor` no longer says a fix that reads less is in progress.
