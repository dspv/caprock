---
kind: Fixed
---
- **limits:** the sign-in Claude Code uses by default reports its plan limits
  in the desktop app too. The app's Install hooks never added Caprock's status
  line there, so Plan limits showed a dash for it while added sign-ins had
  figures; the daemon now adds it, unless Settings → Status line is Off or you
  set your own.
