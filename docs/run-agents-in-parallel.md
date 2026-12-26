# How do I run several coding agents in parallel?

Give each agent its own git worktree, so that two agents never edit the same files on disk, and keep one place that
shows which of them is waiting for you. You can do both by hand in a terminal, or in Caprock, a free desktop app for
macOS, Windows and Linux.

## By hand

A worktree is a second folder of the same repository, on its own branch:

```bash
git worktree add ../shop-login -b login
cd ../shop-login && codex
```

Claude Code can make one itself with `claude --worktree login`
([its docs](https://code.claude.com/docs/en/worktrees)). Open a terminal for each agent, and look at each one to see
whether it asked something.

## With Caprock

[Install it](install.md), then for each task:

1. Press **New agent** and pick the project and the agent: Claude Code, Codex, OpenCode, Gemini CLI or
   [another one you have installed](agents.md).
2. Under *Where*, choose **New copy from a branch**. Caprock makes the worktree and its branch, and copies the ignored
   files your repository lists in `.worktreeinclude`, such as `.env`.
3. Write the task and start. Each agent gets its own terminal tab, and you can split the screen.

**Who is waiting.** Sessions that need you come first. For Claude Code sessions started in Caprock you can answer Yes or
No in the app, from a notification or on your phone. Other agents ask in their own terminal tab.

**Sessions you started in another terminal** show up too. Caprock shows what they do and what they cost, and never types
into them.

**When the work is done,** Caprock can remove the copies it made once their branch is merged and pushed. It never
removes worktrees you made yourself.

## Limits

- Worktrees keep agents out of each other's files. They do not prevent merge conflicts: two branches that change the
  same lines still conflict when you merge them.
- A worktree shares nothing outside the repository. Agents that use the same port, database or container still collide.
- Every agent uses up your plan or your API budget. Caprock shows [how much of the plan is left](costs.md).
- Costs are estimates at API list prices, not a bill. `caprock cost --by agent` prints them in a terminal
  ([the command](command-line.md#what-did-it-cost)).

More: [the app](app.md) · [use your other computers](machines.md) · [hand work from one session to another](mcp.md#the-tools)
