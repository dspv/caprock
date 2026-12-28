# How do I review what a coding agent changed before I commit?

Read the diff first, stage only what you have read, then commit. In Claude Code, `/diff` shows the changes in the
working tree. In any terminal, `git add -p` walks through them one by one. For a visual way, Caprock, a free, open-source
desktop app for macOS, Windows and Linux, shows the diff of the git worktree an agent works in, and sends your notes on
its lines back to that agent.

## With git alone

```bash
git status
git diff
git add -p
git diff --staged
```

`git status` lists the files: one you did not expect is the first to open. `git diff` shows the changes, and `git add -p`
asks about each one. Both leave out files the agent created: open those, then add them by name. The last command shows
exactly what the commit will hold.

## With Caprock

[Install it](install.md). In the panel beside a session, click **Review and commit**, or press ⇧⌘G (Ctrl+Shift+G on Windows
and Linux). It works for any agent in a git repository, because it reads the worktree and not the agent.

1. **Read.** Files are listed as *Staged*, *Changes* and *Conflicts*, new files included. The diff is unified or side by
   side (press **v**).
2. **Leave notes.** Click a line number to write a note on it, ⇧-click another one for a range. **Send to agent** types
   all the notes into the agent working in that worktree as one message, each with its file, lines and code. If no agent
   started by Caprock runs there, it offers to start one with the notes.
3. **Stage.** A whole file, or one hunk of it. Discarding a file's changes asks first.
4. **Commit**, or commit and push. With nothing staged, *Commit* takes every change. Your git hooks run. If a hook
   refuses, you see what it printed, and **Fix with agent** hands that to the agent.
5. **Open the pull request** from the same view, and follow its checks there. This needs GitHub connected.

**Several attempts at one task.** A new agent can start as 2, 3 or 4 attempts, each in its own copy. *Compare attempts*
shows how many files and lines each one changed and what it cost, with *Review changes* on each.

## Limits

- Caprock shows the changes and does not judge them. Run your tests, and use your agent's own review command if it has one.
- Caprock types only into sessions it started, and not while one waits on a permission prompt. A session in your own
  terminal gets no notes: a new agent does.
- Costs are estimates at API list prices, not a bill.

More: [run several agents in parallel](run-agents-in-parallel.md) ·
[see which agent works on which branch](agents-board.md) · [the app](app.md) ·
[what each pull request cost](cost-per-pull-request.md)
