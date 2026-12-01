---
kind: Fixed
---
- **ui:** the right panel's CI block fits the inspector: the *PRs · Ring · By
  OS* switch goes under the age instead of being cut at the edge, and *Nothing
  in flight · no releases here: work ships when it merges* wraps onto two
  lines instead of ending in an ellipsis.
- **ci:** a session shows the pull request of the branch it works on wherever
  that checkout lives: a session started in one repository that edits a
  worktree of another outside its folder now finds that branch's open (or
  lately merged) pull request and its CI, labelled with the other
  repository's name; a quiet `git -C <dir> push -q origin <branch>` is
  recorded as a push too.
- **ui:** *Resolve conflict* and *Fix CI* are never silent: the row and a
  toast say where the message went, naming the session — *Sent to caprock*,
  or *Queued for caprock, goes in when its turn ends* until it goes in — or
  why it did not; and the message shows at once in that session's chat as
  your bubble, with where it came from (*from CI · Resolve conflict on
  #1201*).
