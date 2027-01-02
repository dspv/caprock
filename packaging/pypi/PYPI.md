# Caprock

**All your coding agents in one window.** Caprock is a free, open-source app for macOS, Windows and Linux. It runs
Claude Code, Codex, OpenCode, Gemini CLI, Cursor and other coding agents side by side, shows which one is waiting for
you, keeps your past sessions searchable, and shows token usage, plan limits and what each project and pull request
cost, estimated at API list prices.

![Caprock: the panel beside an agent with its subagents, context and plan limits, and the dashboard's cost by kind of work, by project and by model](https://raw.githubusercontent.com/dspv/caprock/master/docs/readme/package.webp)

*Demo sessions, example figures.*

## What this package installs

The `caprock` command and the local service behind it, with Caprock's screens in your browser. It is the same program as
on [GitHub Releases](https://github.com/dspv/caprock/releases), written in Go, and it has no Python dependencies.

See what your agents cost, without installing anything:

```bash
uvx caprock cost
```

It reads the session files your agents already keep on this computer, prints tokens and estimated cost per project, and
leaves nothing running.

**For the app, which most people want: [caprock.dev/install](https://caprock.dev/install/?ref=pypi).** It is a separate
download for macOS, Windows and Linux, and it includes this command.

On a machine with no desktop, such as a server, install the command from here:

```bash
uv tool install caprock      # or: pipx install caprock
caprock up
```

`caprock up` starts the service on your computer and opens the dashboard at `http://localhost:22776`. It asks before it
adds anything to Claude Code's settings. `caprock down` stops it and keeps your data.

## In the terminal

```bash
caprock cost                  # tokens and estimated cost per project
caprock cost --by model       # or by session, agent, day, pull request
caprock search "words"        # the session where an agent said it, and the command that resumes it
caprock export                # every session as TSV, CSV or JSON lines
caprock mcp                   # let your agents look up past sessions, costs and CI over MCP
```

`cost` works at any time. The others use what Caprock has recorded, so run `caprock up` first.

## What Caprock does

- **All your sessions in one window.** Every Claude Code, Codex and OpenCode session on this computer, also the ones you
  start in your own terminal.
- **Several agents at once.** Each has its own terminal, and its own git worktree if you want one.
- **Who is waiting for you.** Agents that need an answer come first. Answer Claude Code from the app or your phone.
- **Usage and limits.** Tokens and estimated cost by project, model and day, and how much of your Claude and Codex plans is
  left.
- **Past sessions.** Search what your agents wrote, also after Claude Code has deleted the old transcript.
- **[A kanban board of the work](https://github.com/dspv/caprock/blob/master/docs/agents-board.md).** A card for each
  branch, with the agents on it and how far it is: agent, pull request, CI, merged, released. Pull requests come from
  GitHub, once you connect it.
- **Pull requests.** Their checks, and what the agents spent on each.
- **Your other computers.** Run agents on a Mac mini, a Windows PC or a server, and work with them from your laptop.

Your sessions stay on your computer. Caprock needs no account and has no telemetry.
[What can leave your computer, and when](https://github.com/dspv/caprock/blob/master/SECURITY.md#what-leaves-the-machine)

![Plan limits: how much of Claude's 5-hour and weekly windows and Codex's weekly window is used, and when they reset](https://raw.githubusercontent.com/dspv/caprock/master/docs/readme/limits.webp)

*Example figures. Costs are estimates at API list prices, not a bill.*

## For teams

[Caprock Teams](https://caprock.dev/teams/?ref=teams-pypi) is a self-hosted dashboard of what a team's coding agents cost, by repository
and merged pull request. It is free for up to 5 developers. The server is a commercial product, not open source.

## Coming from version 0.3 or older?

Versions up to 0.3 were an earlier Caprock: a Python tool that showed Claude Code statistics through a local proxy
(`caprock wrap claude`). It is no longer developed, and this version replaces it. There is no `wrap` command now: Caprock
reads the sessions your agents already keep, so it needs no proxy. To stay on the old tool, install `"caprock<0.4"`. Its
data in `~/.caprock` is not touched.

## Links

[Website](https://caprock.dev) · [Source code](https://github.com/dspv/caprock), Apache-2.0 ·
[Documentation](https://caprock.dev/docs/) · [What's new](https://caprock.dev/changelog/) ·
[Report a problem](https://github.com/dspv/caprock/issues)
