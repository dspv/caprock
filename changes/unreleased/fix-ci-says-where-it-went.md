---
kind: Fixed
---
- **ui:** Fix CI in the right panel's CI section says where it went. After
  Confirm, a line of its own reads *Sent to caprock — it starts after its
  current turn* while the session finishes its turn, *Sent to caprock* once
  typed in, or *Started a new agent: #1042 CI* with a link to its tab; a
  toast says the same with Show, the session's sidebar row and tab carry a
  queued mark while the message waits, and the button reads Sent, disabled,
  until the CI changes, so a second click never sends twice. A refusal says
  why with Retry, and an error the daemon gave as an object no longer reads
  "[object Object]". Master's Fix in the Release section says it the same way.
