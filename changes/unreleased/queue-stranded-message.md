---
kind: Fixed
---
- **queue:** a message waiting for a session that already sits at its prompt
  no longer hangs there. The queue typed a message in on one try after the
  turn's Stop; when that try found the turn still running, the message and
  every one sent after it waited for a Stop that never came. Now the next
  message sent takes the oldest in at once, and a sweep every 30 seconds types
  a waiting message into any session at its prompt.
