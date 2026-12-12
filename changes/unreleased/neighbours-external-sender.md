---
kind: Added
---
- **neighbours:** a local process that is not an agent session — a deploy bot,
  a local runner — can post a neighbour note under a name it gives
  (`POST /v1/neighbours/tell {from_name, to, text}`) and poll what sessions
  left for it (`POST /v1/neighbours/inbox {name}`). Sessions see the note at
  their next step as from "<name> (a local process, not a session)", never
  from you, answer it with `tell_session` by that name for 7 days, and find
  it listed under its own heading in `neighbours`. `to` also takes
  `repo:<repository>` for every live session of a repository, from a
  session too. Loopback only; a name a live session has is refused.
