---
kind: Changed
---
- **ios:** dictation in the iPhone app hears your words as written. Each
  dictation tells Apple's on-device recogniser up to 100 phrases to expect:
  product and developer terms (Caprock, Claude Code, Codex, worktree, rebase…),
  the names 2nd Brain knows (the current project's first, from the new
  `GET /v1/brain/dictation`), the current project, branch and session, your
  other projects and sessions, and words you corrected. When you edit
  dictated words before sending, the app learns the words you typed; a
  correction made twice is applied to later dictation. Settings → Voice
  shows the learned words with Forget. All of it stays on the phone and your
  computer.
