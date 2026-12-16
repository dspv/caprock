---
kind: Fixed
---
- **machines:** setting up a brand-new Mac from your laptop no longer turns
  the checklist red. Each step now waits for what it needs — your Git name
  and email for Git, the GitHub and GitLab sign-ins for their CLIs, the SSH
  key for the sign-ins, the CLIs and Node.js for Homebrew — showing a grey
  *Waits for …* with no button, and runs by itself once that is there. Before,
  they ran at once and failed with *gh is not installed here* or opened
  Apple's installer from `git config`.
- **machines:** the two steps only you can do on a new Mac — clicking Install
  in Apple's Command Line Tools window, and installing Homebrew (brew.sh's
  one line, with Copy) — are one numbered **Needs you** list at the top,
  naming the computer, instead of three rows saying *Install Homebrew there
  first*. The checklist reads top to bottom: Needs you, Runs by itself (with
  its progress bar), then *Later, on <name>'s own screen*.
- **machines:** Claude Code's install no longer reads *Finished, but not done
  yet:* and the installer's own line, emoji and all. The install had worked; the row had moved
  on to putting `~/.local/bin` on the PATH, and the finished install run was
  taken for that step, so it never ran. A run now carries the step it started
  at, the PATH step runs by itself, and the computer reads its login shell
  again as soon as a run ends.
- **machines:** a step's status is never a run's raw output: no shell prompt,
  no emoji, no escape codes. Known outcomes are a short sentence; the output
  stays behind **Show output**. *Run again* is offered only on a step that
  failed for a reason of its own.
- **machines:** **Setting up <name>** has a progress bar (*3 of 8*), says *It
  runs on <name> by itself — you can switch tabs or close this.*, and says
  *is set up* only when every step is done (*<name> is almost ready · 2 things
  need you* otherwise). Once over with steps left, it points to the live
  checklist below instead of staying a frozen list.
