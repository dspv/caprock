---
kind: Changed
---
- **perf:** an idle daemon does less. The reads of live sessions (resource
  meter, idle and end sweeps, keep-awake, the summary's active count, the
  projects page) go through a new index of the sessions not ended instead of
  reading every session ever recorded (migration 0112), and the idle sweep
  takes the write lock only when a session is due. The pull request tracker
  no longer sums every project's sessions and spend every 15 s, and those
  sums are kept for a few seconds while nothing moved. The Hermes and
  OpenCode readers skip a poll while the other tool's database is unchanged;
  the Codex reader walks every transcript folder at most every 45 s, looking
  only at files written lately and today's folder in between. The Talks
  outbox sleeps until its next retry instead of waking every 2 s.
