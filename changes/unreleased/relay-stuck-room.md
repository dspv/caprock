---
kind: Fixed
---
- **relay:** when a computer's room on the hosted relay stops answering, the
  relay now says so within 5 seconds (a `503` both the computer and the phone
  retry within seconds) instead of leaving them on a connection that hangs for a
  minute or more, and closes any answer that comes too late. It also logs
  those failures, with the reason and timing only — no computer id and
  nothing of what it carries. This takes effect when the hosted relay is
  deployed.
