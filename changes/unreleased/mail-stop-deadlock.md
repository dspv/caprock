---
kind: Fixed
---
- **mail:** stopping the mail engine while an account was syncing could hang
  for good: the stop held the engine's lock while waiting for the account's,
  and the sync held the account's while waiting for the engine's. The stop now
  closes each account's connection after letting go of the engine's lock.
