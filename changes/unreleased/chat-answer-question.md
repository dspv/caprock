---
kind: Added
---
- **chat:** a question an agent asks with options is answered from its card in
  the session's chat, on the phone as on the Mac: each option is a button, and
  *Other…* answers in words. A message queued behind the question can be sent
  as its answer instead of waiting for the terminal. Caprock reads the
  terminal first and presses nothing unless that question is on the screen;
  several questions at once, a multi-select, or a session Caprock did not
  start are still answered in the terminal (`POST /v1/agents/{id}/answer`).
