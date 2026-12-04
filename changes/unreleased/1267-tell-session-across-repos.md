---
kind: Added
---
- **neighbours:** `tell_session` now reaches a live session in another
  repository on the same computer, by its session id, the start of one or its
  name. A session in your own repository wins a name clash; a name that fits
  several sessions elsewhere answers with the candidates and sends nothing;
  `all` still means your repository only. The message names the session and
  repository it came from, so the other agent can answer, and arrives as any
  other: at that session's next step, or typed in at the prompt of a session
  Caprock started. `neighbours` with `scope: "computer"` lists the sessions of
  the other repositories, and the chat names a message's repository. Sessions
  are still told at their hooks only about their own repository.
