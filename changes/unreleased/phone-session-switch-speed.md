---
kind: Changed
---
- **phone:** switching between sessions no longer sits on *loading…*. The
  phone asks for a session's conversation together with its header instead
  of after it (one round trip through the relay, not two), asks for a
  lighter header without the events and files the chat does not use, keeps
  the last ten conversations on the device so going back to one shows it at
  once while the newest messages load behind it, and fetches the top five
  sessions of the home's Continue list ahead while it is on screen. A phone
  on an older computer works as before. Forgetting or unpairing the
  computer clears what was kept.
