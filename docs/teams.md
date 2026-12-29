# Caprock Teams: a self-hosted dashboard for a team's coding agents

Caprock Teams tracks Claude Code and Codex spend across a whole engineering team. It is a server your company runs: each
developer's Caprock reports its usage counters to it, and the team sees the estimated cost per repository, per branch and
per merged pull request.

It is free for up to 5 developers. The server is a commercial product, not open source; the app that reads the sessions is
Apache-2.0. [Product page and prices](https://caprock.dev/teams/?ref=gh-docs-teams)

## What the team sees

- **Pull requests and releases:** the estimated cost of each one merged or tagged, with its sessions and commits.
- **Repositories, branches, agents and models:** what each cost, by day and by week.
- **Work that no merged pull request holds,** shown as *not linked*.
- **Loops:** the repository, the agent, the tool and how many times it was called.
- **Every computer that joined,** and when it last reported.
- **A monthly budget, if you set one:** an alert goes to the team's chat when the month's spend passes 75% of the amount,
  and again at 100%. It is only a message: no session is stopped.
- **A summary in the chat every Monday:** last week's spend, the pull requests merged and the costliest repository.

The chat can be Slack, Microsoft Teams or Discord, through an incoming webhook. The messages hold totals and one
repository's name, never a person, a branch or a prompt.

Developers can have a view-only sign-in. It opens these figures and none of the settings.

People who run the server can each have an account: an admin does everything, a maintainer keeps the rules and the team's
memories. An audit log says who changed what on the server, and when. A change made with the shared admin token or through
single sign-on carries no person's name.

It counts Claude Code, Codex, OpenCode and [the other agents Caprock reads](agents.md), and prices them the same way however
the company pays: API keys, seats, Bedrock or Vertex. Costs are estimates at API list prices, not a bill.

A computer reports every five minutes when something changed. This is a record of usage and cost, not a remote control: the
server never connects to a developer's computer. The team can also write rules on the server; each developer's Caprock
fetches them and gives them to the agents there, unless the developer turns that off.

## Memories the team shares

A developer can propose a decision, a convention or a finding from their own 2nd Brain. Someone the team chose approves it,
edits it or says no, with a reason the developer sees. Only then do the other developers' agents find it, marked as the
team's, when they search 2nd Brain. Nothing is proposed by itself, and the
developer's own memory stays as it was.

Before a memory goes, the developer's own agent reads it beside the team's memories. If it contradicts one, the form says
which and why, and so does the server's screen: the person approving picks which holds, or that both do. Left open, it
stays listed as a conflict, and an agent that finds one of the two is given the other and told to ask.

## Rules, starting from the files you have

`caprock team rules import` reads a repository's CLAUDE.md, AGENTS.md, GEMINI.md, Cursor rules or Copilot instructions,
splits them into rules and shows each one. The developer picks which to propose; none is in force before someone on the
server approves it. The files stay as they are. In a session, *Started with 4 team rules* opens to the words the agent was
given, so nobody has to guess what it knew.

## What leaves a developer's computer

- **Usage, per session, model and hour:** the agent, turns, tokens, cost, and loops by tool name.
- **Where the work happened:** the repository's address, the branch, the folder's name, the Git email and commit hashes.
- **From the developer's own git:** the numbers and times of merged pull requests, and release tags. The server needs no
  access to GitHub.
- **When the developer connected GitHub in Caprock:** which cloud agent opened a merged pull request, so its cost here can
  say that it leaves that agent's own spend out.
- **About the computer:** the Caprock version, the operating system, and two random codes: one for the computer, one that
  counts a developer's computers as one person.
- **Only when a developer confirms who they are in a teammate's shared session:** a hash of that session's link. The server
  learns neither the link nor anything in the session.

- **Only when a developer proposes one:** a memory from their 2nd Brain, after a form showed its whole text. It carries no
  session, path or name. If it contradicts a team memory, which one and why goes with it.
- **Only when a developer picks them:** rules from a repository's instructions files, such as CLAUDE.md, after each was shown
  in full.

Prompts, replies, code, diffs, commands, commit messages and full paths have no field in the report, so they stay on the
computer.

A computer sends nothing until its developer joins. Joining sums up what the first report would hold, and asks first. On a
computer where Caprock is new, it offers to start it and waits until the sessions there are read:

```bash
caprock team join <address>   # the address and token come from the team's admin
caprock team preview          # once joined: every byte the next report sends
caprock team leave            # stop, and ask the server to delete this computer's data
```

A developer can hash branch and folder names, leave the email out, exclude a repository or folder, or turn reporting off.
By default the figures are for repositories, branches, agents and models, never a person. If an admin turns the per-person
view on, every screen says so. An admin can also write whose computer each one is, so that person can work in a teammate's
shared session; that name shows on the list of computers, not in the figures.

[Every field, one by one](https://caprock.dev/what-caprock-teams-records/)

## Where the server runs

On your own infrastructure: Docker Compose, a systemd service, Kubernetes with Helm, Terraform or Ansible. It keeps its data
in one SQLite file. It sends no telemetry and checks its licence offline. It calls out only for what you turn on: single
sign-on calls your identity provider, automatic HTTPS calls Let's Encrypt, and messages to the chat go to the webhook you
gave.

[Install it](https://caprock.dev/teams/install/) · [Kubernetes](https://caprock.dev/teams/kubernetes/) ·
[Single sign-on](https://caprock.dev/teams/single-sign-on/) · [Click through a sample team](https://caprock.dev/teams/demo/)

## When another tool fits better

- **You need figures per person from one vendor.** Anthropic's and OpenAI's own admin consoles have them.
- **You already send OpenTelemetry to Grafana or Datadog.** Claude Code can export its usage there.
- **You need agents in a vendor's cloud or in CI.** Caprock reads the sessions on computers it is installed on.
- **You work alone.** The free app shows the same costs for [your own pull requests](cost-per-pull-request.md).

[Questions people ask before they install it](teams-questions.md): alerts, sign-in, backups, seats, Kubernetes and more.

Your own question: [hi@caprock.dev](mailto:hi@caprock.dev?subject=Caprock%20Teams%20question), subject `Caprock Teams question`.
