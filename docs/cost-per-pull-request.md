# What did each pull request cost in Claude Code and Codex?

Caprock shows what your coding agents spent on each pull request: open the **Pipeline** in the app, or run
`caprock cost --by pr` in a terminal. It is free and open source, and it works from the session records on your own
computer. The figure is an estimate at API list prices, not a bill.

It covers Claude Code, Codex, OpenCode, Cursor and [the other agents Caprock reads](agents.md). When two agents worked
on one pull request, its cost has both.

## Where to see it

**In the app**, press ⌘P (Ctrl+Shift+P on Windows and Linux) for the Pipeline. Each pull request's row ends with its
agent cost and its age. Hover the cost for the sessions and agents behind it.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="readme/pipeline-light.webp">
  <img alt="The Pipeline with demo data: open pull requests, each with its progress, its CI state per OS, what the agents spent on it, such as $43.15, and its age" src="readme/pipeline.webp">
</picture>

*Demo data.*

- **Most expensive** lists the pull requests and releases with the highest cost over the last 14 or 30 days, or all time.
- **Copy cost for this PR**, in a pull request's details, copies one line for you to paste into it. Caprock posts nothing
  to GitHub itself.
- **Work report** makes a page about the pull requests merged in the last 7, 30 or 90 days and what they cost, to show to
  whoever pays. [More about it](costs.md#spend-controls-gemini-and-the-weekly-report)

**In a terminal**, the same figures, the most expensive first:

```bash
caprock cost --by pr                        # the last 30 days
caprock cost --by pr --since 90d
caprock cost --by pr --project shop --json
```

An example, with made-up figures:

```
PULL REQUEST     TITLE                      STATE                COST
ada/shop#412     Split the ledger           merged 2026-12-20  $46.20
ada/shop#418     Retry failed refunds       open               $12.85
ada/website#97   New pricing page           merged 2026-12-18   $3.61
No pull request  sessions linked to none                       $21.40

Pull requests merged, closed or active since 2026-11-27, each with all the agent work recorded for it, from before that day too.
Since 2026-11-27 agents cost $78.90 in all: $57.50 in sessions linked to a pull request, $21.40 in the rest.
An estimate at API list prices, not a bill.
```

The rows do not add up to the period's cost, because a pull request carries all the work recorded for it, from before
the period too. The line under the table splits the period itself into the two parts that do add up.

## How a session's cost is linked to a pull request

Caprock knows which branch each session was on last, and which `gh pr` commands your agents ran.

1. **By branch.** A session that was last on a pull request's branch counts for it whole, unless it opened or merged
   several (see 3).
2. **By what the session did.** A session that opened, pushed to or merged a pull request from another branch counts for it
   too.
3. **A session with several pull requests is cut between them.** Each one gets what the session spent since the one before
   it was opened. The newest also gets everything after, because that is where the follow-up fixes go.
4. **A pull request opened by a script** has no `gh pr` command to see. Once Caprock has read it from GitHub, it matches the
   minute it was opened or merged to the one session that was running a command then. If several were, it stays unlinked.

Subagents count with the session that started them.

## What is not counted

- **Work on another computer.** The figures are for the computer you look at.
- **Agents in the cloud.** When Claude, Codex, Copilot, Cursor, Devin or Jules opened the pull request from its own cloud,
  the Pipeline marks its cost *+ cloud* and the terminal names it. What it spent there is not in the figure.
- **Models without a known price.** Their tokens are counted, but add nothing to the cost. The terminal says how many
  tokens that was.
- **Work linked to no pull request**: questions, experiments, commits straight to the main branch. It is not hidden: the
  terminal gives it a line of its own.

Two more things to know. A session that worked in two repositories can be counted partly in both. And without GitHub
connected, Caprock knows the pull requests your agents opened, pushed to or merged, but not the ones made in a browser.

OpenCode, Hermes Agent and Cursor report a cost of their own, and Caprock shows theirs. For Claude Code and Codex it
prices the tokens itself. [How each agent is counted](agents.md#opencode-codex-and-deepseek-harness)

## For a team

[Caprock Teams](https://caprock.dev/teams/) adds this up across your developers' computers, on a server your team runs. It
shows the cost of each merged pull request and release, by repository and branch, whether the company pays by API key, seat,
Bedrock or Vertex. It links by the commits in the developers' own git, so it needs no access to GitHub, and what it cannot
link it shows as *not linked*. It is free for up to 5 developers. The server is a commercial product, not open source.
