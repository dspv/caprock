---
kind: Added
---
- **computers:** a new computer sets itself up from one key. Under Settings →
  Computers → Add a computer you tick what it needs — Git, Node.js, the
  GitHub CLI and Python, installed for that user only with no administrator
  prompt on Windows; your Git and GitHub/GitLab sign-ins, through the
  end-to-end encrypted link; Claude Code's bypass warning, only when you
  tick *I accept*; repositories to clone — and the key carries it. On a
  Windows PC you paste one PowerShell line once: it installs Caprock and
  joins. Your main computer's Caprock then runs every step there by itself,
  without its page open; the PC's terminal prints one line per step and
  ends *Done. You can close this window; the rest is on the main
  computer.*, and the PC's page on the main computer shows the same steps
  live. `caprock machines key` takes `--tool`, `--sign-ins`,
  `--accept-bypass` and `--repo`; `caprock setup install node|gh` installs
  either for the user from its maker's archive, SHA-256 checked (#1095).
