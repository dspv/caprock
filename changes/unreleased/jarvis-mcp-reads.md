---
kind: Added
---
- **mcp:** one agent can now see the whole fleet. Five new read-only tools in
  `caprock mcp`: `fleet` lists every live session across projects, with what
  it is doing and what it waits on you for; `project_state` shows one
  project's current decisions, open questions, newest passage, live sessions
  and CI; `whoami` tells the agent which session it is and whether Caprock
  controls it; `limits` shows the plan's usage windows; `session_plan` shows
  a session's own task list. They are short by default and take
  `detail: "long"` for more. None of them can type into a session.
