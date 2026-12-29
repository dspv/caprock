---
kind: Added
---
- **teams:** share what you know with your team. On a computer that joined a
  Caprock Teams server, a memory's card in 2nd Brain has *Propose to <team>…*:
  it shows every word that would go, you can edit it, and a maintainer on your
  team's server approves it, edits it or says no with a reason. Approved
  memories reach every teammate's agents, marked as the team's, when they
  search 2nd Brain. `caprock team propose` and `caprock team memories` do the
  same in a terminal. Needs a Teams server that takes proposals.
- **teams:** a memory that contradicts one of the team's says so before you
  propose it. Your own agent compares them and names the reason; the
  maintainer on your server sees both and picks which holds. Until then an
  agent that finds one is given the other too and asks you.
- **teams:** `caprock team rules import` turns the CLAUDE.md, AGENTS.md or
  Cursor rules a repository already has into proposed team rules. It shows each
  one, and only those you pick go to your team's server for approval.
- **teams:** a session in a team shows which team rules its agent was given at
  the start, with their words and whether they changed since.
