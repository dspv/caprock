---
kind: Added
---
- **phone:** a message sent while the agent works shows in the chat at once
  as your bubble — *Sending…*, then *Queued — goes in after the current
  turn* — and becomes the session's own message once it is recorded, never
  twice. The daemon now keeps what it typed into a session until Claude
  Code records it (`typed` on the queue), so a phone page that was put to
  sleep or reloaded still shows it; a message that did not reach Caprock
  stays as its bubble, *Not sent* with Retry, Edit and Dismiss, across a
  reload. An older daemon gets the previous behaviour.
