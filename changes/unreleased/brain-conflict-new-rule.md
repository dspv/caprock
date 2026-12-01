---
kind: Added
---
- **brain:** a 2nd Brain conflict can now be settled with *Write a new
  rule*, next to *Keep A*, *Keep B* and *Dismiss*. The editor opens at
  once with a draft that merges both decisions, written by the same agent
  and model as the reads and within the same daily limit; save it in one
  click or edit it first, and the rule replaces both decisions. With no
  agent, the limit reached or reading off, the editor opens empty with
  both decisions quoted. Older decisions, kept before conflicts were
  checked, are now checked when they are used — handed to a new session,
  brought to a prompt, or returned by `search_memories`,
  `current_decisions` or `get_memory` — in the background, only from what
  the daily limit leaves and never delaying the session or the answer; a
  pair is checked once unless one side changes. The screen shows at most
  two conflicts at a time, the rest waiting their turn. Nothing is sent
  anywhere the reads do not already go.
