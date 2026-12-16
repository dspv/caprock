# Caprock

### All your coding agents in one app.

See which agent is waiting for you, what each project costs, and how close you are to your plan limit.

Works with **Claude Code, Codex, OpenCode, Gemini CLI, Cursor** and [more](docs/agents.md).
Free and open source, for macOS, Windows and Linux. No Caprock account and no telemetry.

[![release](https://img.shields.io/github/v/release/dspv/caprock?color=6ea8fe)](https://github.com/dspv/caprock/releases)
[![license](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![CI](https://github.com/dspv/caprock/actions/workflows/ci.yml/badge.svg)](https://github.com/dspv/caprock/actions/workflows/ci.yml)
![platform](https://img.shields.io/badge/macOS%20·%20Linux%20·%20Windows-informational)
[![As seen on Open Source Alternatives](https://www.opensourcealternatives.to/badge-osa.svg)](https://www.opensourcealternatives.to)

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/hero-light.webp">
  <img alt="The Caprock app: six Claude Code sessions in tabs and in the sidebar, one of them waiting on you; the one in front runs background agents, and on the right are its cost per hour, context, plan limits, spend chart and running subagents" src="docs/readme/hero.webp">
</picture>

<sub>A real work session in this repository, replayed on a demo stand. Example figures.</sub>

## Install

**macOS**

```bash
brew install --cask dspv/tap/caprock-app
```

**Windows** (PowerShell)

```powershell
irm https://caprock.dev/win.ps1 | iex
```

**Linux**

```bash
curl -fsSL https://caprock.dev/linux.sh | sh
```

Or download it:
[macOS](https://github.com/dspv/caprock/releases/latest/download/Caprock-macOS.dmg) ·
[Windows](https://github.com/dspv/caprock/releases/latest/download/Caprock-Windows-setup.exe) ·
Linux [.AppImage](https://github.com/dspv/caprock/releases/latest/download/Caprock-Linux.AppImage),
[.deb](https://github.com/dspv/caprock/releases/latest/download/Caprock-Linux.deb),
[.rpm](https://github.com/dspv/caprock/releases/latest/download/Caprock-Linux.rpm)

Open Caprock. Your past sessions are already there.

[Browser version, updates and other ways to install](docs/install.md)

<a id="every-agent-in-a-real-terminal-tab"></a>

## Run your agents side by side

Each agent gets its own terminal tab. Split the screen, or give each agent its own git worktree.
Sessions you start in your own terminal show up too.

Have a work and a personal account? Use both, and pick one for each new session.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/tabs-light.webp">
  <img alt="An agent's terminal above a shell open in a git worktree of the same project, with the agent panel on the right" src="docs/readme/tabs.webp">
</picture>

<a id="nothing-waits-on-you-unseen"></a>
<a id="open-it-on-your-phone"></a>
<a id="from-anywhere-through-an-encrypted-relay"></a>

## See who is waiting for you

Agents that need your answer come first. For sessions you start in Caprock, answer Yes or No in the app,
from a notification, from the Mac menu bar or on your phone.

To connect your phone, scan a QR code. It works from anywhere, and the connection is end-to-end encrypted.
[Set up your phone](docs/phone.md)

<p>
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/readme/menubar-light.webp">
    <img alt="The menu bar popover: one session needs you to approve a git push, five are running, with today's spend and the Claude 5-hour and weekly bars" src="docs/readme/menubar.webp" width="380">
  </picture>
  &nbsp;
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/readme/phone-light.webp">
    <img alt="Caprock on a phone: a session waiting on you with Yes and No for the command it wants to run, and the sessions to continue" src="docs/readme/phone.webp" width="300">
  </picture>
</p>

<a id="what-each-repository-costs-and-how-close-the-limit-is"></a>

## Know your costs and limits

See what each project costs. Get a warning before you reach your Claude or Codex plan limit.

Costs are estimates at API list prices, not a bill. [How costs are counted](docs/agents.md#opencode-codex-and-deepseek-harness)

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/limits-light.webp">
  <img alt="Plan limits: Claude's 5-hour window at 85% with the time it will run out, the weekly window at 72%, Codex's weekly window at 8%, and a note suggesting Codex until Claude resets" src="docs/readme/limits.webp" width="760">
</picture>

<a id="every-pull-request-from-agent-to-release"></a>

## Follow every pull request

See its checks and what the agents spent on it. If a check fails, press **Fix CI with agent**.
You can also commit and push without leaving the app.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/pipeline-light.webp">
  <img alt="The Pipeline: what needs a fix, merges a day and agent spend over 14 days above; below, the next release with each open pull request's progress, its CI state per OS, what the agents spent on it and its age" src="docs/readme/pipeline.webp">
</picture>

<a id="and-the-rest"></a>
<a id="why"></a>
<a id="opencode-codex-and-deepseek-harness"></a>
<a id="hermes-agent"></a>
<a id="cursor"></a>
<a id="run-tasks-unattended-advanced-opt-in"></a>
<a id="ask-caprock-from-your-agents"></a>
<a id="spend-controls-gemini-and-the-weekly-report"></a>

## More you can do

- **[Find any past answer](docs/overview.md#and-the-rest).** Search what your agents wrote, even after Claude Code's 30-day cleanup deletes the transcript.
- **[Keep what matters](docs/obsidian.md).** Save decisions in 2nd Brain. Bring your Obsidian notes too.
- **[Let agents look things up](docs/command-line.md#ask-caprock-from-your-agents).** They can read past sessions, costs and CI through MCP.
- **[Stop at a limit](docs/costs.md#spend-controls-gemini-and-the-weekly-report).** Caprock can pause its Claude Code sessions before your plan runs out, and resume them after the reset.
- **[Talk to agents from Telegram](docs/telegram.md).** Get a message when Claude Code needs you, and reply to it.
- **[Use your other computers](docs/machines.md).** Run agents on a Mac mini and work with them from your laptop.
- **[Run tasks unattended](docs/tasks.md).** A task is done only when your own tests pass. Off by default.
- **[Catch agents that go in circles](docs/overview.md#and-the-rest).** Get an alert when one repeats the same call.
- **[Export your data](docs/command-line.md#take-the-record-out).** Get every session as CSV, TSV or JSON.

Details for each agent: [Codex, OpenCode, DeepSeek Harness](docs/agents.md#opencode-codex-and-deepseek-harness) ·
[Cursor](docs/cursor.md) · [Hermes Agent](docs/hermes.md) ·
[Claude Code on DeepSeek](docs/agents.md#claude-code-on-deepseek) ·
[Claude Code on OpenRouter](docs/agents.md#claude-code-on-openrouter)

## Your data stays with you

Your sessions are stored on your computer. Caprock does not need an account and has no telemetry.

Some features connect to a service when you use them, such as your phone or Telegram.
[See everything that can leave your computer](SECURITY.md#what-leaves-the-machine)

The database holds your prompts, the replies and the output of commands, so it can contain secrets.
Do not share it. [What is stored](docs/overview.md#what-it-is)

## For teams

[Caprock Teams](https://caprock.dev/?ref=gh-team) shows your whole team's agents on one screen, on a server your team runs.
Free for up to 5 developers.

## Contribute

<p align="center"><a href="docs/contributing-with-ai.md"><picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/contribute-light.svg">
  <img alt="Contribute with your AI: copy the prompt below, paste it into your agent, and it opens the pull request" src="docs/readme/contribute.svg" width="880">
</picture></a></p>

Paste this into your coding agent, in an empty folder:

```text
I want to contribute to Caprock. Run `gh repo fork dspv/caprock --clone`,
then read docs/contributing-with-ai.md in the clone and follow the prompt
under "The prompt" in it, step by step. Work on the smallest open issue
labelled "good first issue" unless I name another, and tell me which.
```

It runs the checks on your computer and opens the pull request. [How it works](docs/contributing-with-ai.md)

Found a bug? [Open an issue](https://github.com/dspv/caprock/issues). Like Caprock? Give it a star ⭐

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/pace-light.svg">
  <img alt="Merged pull requests per month: August 7, September 84, October 715, November 290, December 127 to the 9th. Releases per month: August 90, September 54, October 159, November 67, December 20 to the 9th. Measured from git tags and merged pull requests on 2026-12-09." src="docs/readme/pace.svg" width="800">
</picture>

## Docs

- **Use it:** [the app](docs/app.md) · [install and update](docs/install.md) · [phone](docs/phone.md) · [command line](docs/command-line.md) · [all features](docs/overview.md)
- **Build on it:** [API and MCP](docs/building-on-caprock.md) · [architecture](.ai/00-index.md) · [contributing](CONTRIBUTING.md) · [for AI agents](CLAUDE.md)
- **Project:** [website](https://caprock.dev) · [changelog](CHANGELOG.md) · [releases](docs/RELEASING.md) · [security](SECURITY.md) · [code of conduct](CODE_OF_CONDUCT.md)

Apache-2.0
