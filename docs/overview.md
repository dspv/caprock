# Caprock in more detail

What it does, what it stores and how it works. The short version is the [README](../README.md).

## What it is

Claude Code runs in a terminal. Caprock is the app that terminal lives in,
and the window into what it does. One local daemon, with an app and a browser
dashboard on top. Your session data stays on your computer by default; see
[what leaves the machine](../SECURITY.md#what-leaves-the-machine).

**What that database holds.** Everything Claude Code read and wrote: your
prompts, its replies, and the full output of every tool call. That output is
where secrets end up — an API key printed by a command, a token in a `.env`
file that got read. The file is `0600` and nothing sends it anywhere, but it
is inside your backups, so treat it as you would your shell history: do not
put it in a bug report, and do not hand it to anyone debugging an issue for
you. `caprock down` and deleting the data directory removes all of it.

## The main features

### Every pull request, from agent to release

The Pipeline shows the repository's pull requests with every check per job and OS,
how long they took and what the agents spent on them. A red run, a conflict or
a branch behind master gets *Fix CI with agent*, *Fix conflict with agent* or
*Update branch* from the pull request, or from its row beside the agent; the Changes view stages, commits and pushes
without leaving the window.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="readme/pipeline-light.webp">
  <img alt="The Pipeline: what needs a fix, merges a day and agent spend over 14 days above; below, the next release with each open pull request's progress, its CI state per OS, what the agents spent on it and its age" src="readme/pipeline.webp">
</picture>

<picture>
  <source media="(prefers-color-scheme: light)" srcset="readme/changes-light.webp">
  <img alt="The Changes view on a feature branch: the pull request with its three failed Go checks and Fix with agent, the changed files, a diff, and Commit all and Commit and Push" src="readme/changes.webp">
</picture>

### Nothing waits on you unseen

Sessions stuck on a permission prompt come first. For the ones Caprock
started, answer *Yes* or *No* from the card, a notification, the menu bar or
your phone. A notification carries **Approve** only when it shows the whole
request, so you never answer a command you have not read.

<p>
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="readme/menubar-light.webp">
    <img alt="The menu bar popover: one session needs you to approve a git push, five are running, with today's spend and the Claude 5-hour and weekly bars" src="readme/menubar.webp" width="380">
  </picture>
  &nbsp;
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="readme/phone-light.webp">
    <img alt="Caprock on a phone: a session waiting on you with Yes and No for the command it wants to run, and the sessions to continue" src="readme/phone.webp" width="300">
  </picture>
</p>

### Every agent in a real terminal tab

Claude Code, Codex, OpenCode and Gemini CLI in tabs and split panes, per
project and per git worktree, with a shell beside them. The sessions you start
in your own terminal show up too. Keep a work and a personal Claude Code or
Codex account side by side and pick which one each new session runs on. You can
keep as many sign-ins as you use, for free.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="readme/tabs-light.webp">
  <img alt="An agent's terminal above a shell open in a git worktree of the same project, with the agent panel on the right" src="readme/tabs.webp">
</picture>

### What each repository costs, and how close the limit is

Every turn priced at API list prices, per repository and per service in a
monorepo — an estimate of what the same work would cost through the API, not a
bill. Your Claude and Codex plan windows sit beside it, with a warning before
you hit the limit.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="readme/limits-light.webp">
  <img alt="Plan limits: Claude's 5-hour window at 85% with the time it will run out, the weekly window at 72%, Codex's weekly window at 8%, and a note suggesting Codex until Claude resets" src="readme/limits.webp" width="760">
</picture>

### And the rest

- **Your history, kept.** Every session stays searchable after Claude Code's
  30-day cleanup deletes the transcript — including what the agent wrote.
- **Runaway agents caught.** Loop alerts on repeated tool calls, and an opt-in
  task runner for Claude Code that calls a task done only when your own test
  commands pass.
- **One card after `/clear`.** A `/clear` or a fork starts a new session id;
  Caprock links it to the one before, so the conversation stays one card with
  its earlier parts a click away. Claude itself starts that part with an empty
  context ([details](app.md#the-window)).
- **Bring your Obsidian notes.** Import a vault into 2nd Brain without
  changing its files. Links and tags join the graph; letting agents use the
  notes is a separate choice, off by default ([guide](obsidian.md)).
- **Your agents can ask it.** `caprock mcp` lets Claude Code, Codex or any MCP
  client read 2nd Brain, past sessions and what they wrote, cost and CI —
  read-only; for Claude Code it is also a plugin
  ([details](command-line.md#ask-caprock-from-your-agents)).
- **On your phone, from anywhere.** Pair once with a QR code; an encrypted
  relay carries only ciphertext ([details](phone.md)).
- **Local-first.** Session data stays on your computer by default. No Caprock
  account or telemetry; optional services and integrations connect when used.

In August the author ran [$5,898 of Claude Code on a $200 Max plan — 29× at
API list prices](https://caprock.dev/blog/claude-code-cost-per-month/), and
found out only because Caprock counted it.

## The desktop app

The app opens on your terminals, not on charts. The sidebar starts with
today's spend and what is running and waiting; each project in it opens to
its agent sessions and shells, with a dot for what every session is doing,
and whatever is waiting on you sits at the top.
⌘T opens a shell, ⇧⌘N an agent, ⌘O adds, creates or clones a project. Tabs
come back when you reopen it. Closing an agent's tab ends it if it is idle,
its conversation kept, and asks first if it is working. An agent's tab switches between its terminal
and a chat view of the same conversation.

Outside the window: the menu bar shows your plan limits, today's spend and
the sessions waiting for approval; the Dock badge counts them; ⌃⌥⌘C brings
the window up from anywhere. When an agent stops on a permission prompt, a
macOS notification carries **Approve** and **Deny** — Approve only when the
notification shows the whole request, so you never answer a command you have
not read. Every dashboard screen below is inside it too.

The whole tour is in [app.md](app.md). Voice mode says "No audio
detected from microphone"? See
[Voice mode and the microphone](app.md#voice-mode-and-the-microphone).

## Why

- **See it** — live activity, tokens, cost, and loop alerts per session, plus
  what each repository costs you and who is working in it.
- **Find what Claude said** — the reasoning and the "here's what changed, here's
  what I still need from you" that otherwise lives only in terminal scrollback,
  searchable across every session.
- **Keep what matters** — 2nd Brain: drop an answer, or a line of your own,
  into a graph of ideas, decisions and findings, each linked to its project,
  its topics and the moment in the session it came from — or let your own
  `claude` build it from finished sessions, once you say yes. Free.
  Kept on this machine.
- **Pick up where you left off** — a new session in a folder you have worked in
  is handed the last thing the previous one said there (on by default, off in
  settings). You can measure whether that helps: an opt-in setting holds it back
  from one new session in four and the Memory screen compares the two.
- **See what it went on** — not just which model or which repository, but what
  the money was doing: running commands, writing code, reading and searching, or
  turns that called no tool at all.
- **Know what it's worth** — your measured usage priced at the API rate, against
  what your plan actually costs.
- **1-click terminal** — the Terminal button on a project opens the session
  Caprock is running there, picks up one started elsewhere, or starts a new one.
  A running card on Home opens in its terminal too. Session pages and projects
  link to the repository and the pull requests a session opened.
- **Steer it** — spawn, pause, and kill sessions from the dashboard, and continue
  one that has ended. Each card says what the session was about and when it was
  worked in, says why when it cannot be continued, and ended sessions are
  searchable. After a reboot the Home screen lists the sessions it interrupted,
  each with continue.
- **Trust it** — an opt-in task runner whose tasks finish only when the checks
  Caprock runs come back green.
- **Local-first** — session data is stored on your computer by default, with no
  Caprock account or telemetry. Optional integrations and services connect when
  you use them. A limited automatic check asks whether ready servers are on sale
  when the computer is overloaded; it sends no user data. See
  [what leaves the machine](../SECURITY.md#what-leaves-the-machine). Caprock may ask you about
  a feature it is considering; your answer reaches caprock.dev only if you
  press Send, and the card says exactly what it sends. A bug report you write
  in Caprock goes privately to Caprock support at caprock.dev, not GitHub,
  only when you press Send to support, and the sheet lists what it sends.

What your usage is actually worth — the same work priced at the API rate,
against what your plan costs — is on the Cost screen, and everything you have
ever run through it on Lifetime: measured, not estimated.

## How it works

- **Observe** — watches every `claude` session via hooks + transcripts, and
  draws the last hour as a pulse: bar height is how much happened that minute,
  colour is what it cost.
- **Control** — run and drive sessions from the browser. When a session is
  waiting on you, **what did it ask?** shows the last thing Claude said without
  a trip to the terminal.
- **Orchestrate** — run queued tasks unattended, with a test gate; a task is done
  only when green. Opt-in, off by default — see below.

Nothing to change in your workflow — it starts by watching the sessions you already run.

## Project map

This repo (**[`dspv/caprock`](https://github.com/dspv/caprock)**) is the home of the
Caprock binary and its docs. The rest of the project:

| Where                                                         | What                                                                              |
| ------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| **[caprock.dev](https://caprock.dev)**                        | Website — landing, install guide, changelog                                       |
| **[dspv/homebrew-tap](https://github.com/dspv/homebrew-tap)** | Homebrew: formula `caprock` (macOS / Linux), cask `caprock-app` (the desktop app) |
| **[dspv/scoop-bucket](https://github.com/dspv/scoop-bucket)** | Scoop bucket (Windows) — `scoop install caprock`                                  |
| **[Releases](https://github.com/dspv/caprock/releases)**      | Prebuilt binaries for every OS/arch                                               |

The Homebrew formula, the app's cask and the Scoop manifest are generated and
pushed from here on each release ([RELEASING.md](RELEASING.md)); the website lives in its
own repo and deploys to caprock.dev.
