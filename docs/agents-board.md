# Is there a kanban board that shows which coding agent works on which branch?

Yes. The **Work** screen in Caprock, a free, open-source desktop app for macOS, Windows and Linux, has one row or card for
each branch, with the agents on it and how far it is: agent, pull request, CI, merged, released. It fills itself from git,
GitHub and the sessions on your computer. You do not move cards by hand.

## With git alone

```bash
git worktree list
```

prints each worktree with its branch. It does not say which agent runs there or whether it is waiting for you.

## With Caprock

[Install it](install.md) and press ⇧⌘W (Ctrl+Alt+Shift+W on Windows and Linux), or choose **Work** in the Dashboard's
menu. Then pick how to see it:

- **List:** rows in the groups *Next release*, *In review*, *In work*, *Planned* and *Released*.
- **Kanban:** the same work as cards in five columns: *Planned*, *In work*, *In review*, *Merged · waiting* and *Released*.
- **Release:** the next version of each repository, with a progress bar for each piece of work.

A row shows the branch, the agent and its model, whether Caprock or your own terminal started it, how long ago the work
began and what it cost. In each group, agents waiting for your approval or an answer come first, then the ones working. A
failed check or a conflict is red. Click a session to go to its tab, or a pull request to open its details.

**Two agents in one folder.** When two sessions work in the same folder, the Dashboard's Home and the panel beside each
session show a mark that names the other. It turns amber when both edited the same files in the last 30 minutes. *Move to a
worktree…* starts a new session in a separate copy, on its own branch.

## When you want a board you plan on

This board reports work that already runs. It is not a place to write down ideas and drag them between columns. Caprock
also has a [task runner](tasks.md), off by default: you write tasks, each one runs in its own worktree, and it is done
only when your own checks pass. If you want to plan by hand with a team, use the board of your issue tracker. For a GitHub
issue, start an agent from it: *New agent*, then *From a GitHub issue or pull request…*.

## Limits

- It covers the sessions on this computer, not on other computers you linked.
- An agent on the default branch, such as `main`, has a row of its own that does not name the branch.
- Agents with no pull request that sat at their prompt for over 30 minutes fold into one line, such as *3 idle*.
- Pull requests, CI and releases come from GitHub, once you connect it, for up to four repositories at a time. For a
  repository on another git host you see its agents and their branches.
- Costs are estimates at API list prices, not a bill.

More: [run several agents in parallel](run-agents-in-parallel.md) ·
[review what an agent changed](review-agent-changes.md) · [the app](app.md)
