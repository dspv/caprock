# Caprock: usage, limits and waiting agents for Claude Code and Codex

Claude Code usage, Codex limits and which agent waits for you, in the status bar.

![The status bar item with its details open (demo data)](https://raw.githubusercontent.com/dspv/caprock/master/editor/vscode/images/status-bar.png)

*Demo data.*

- **Who waits for you.** The number of agent sessions that need an answer: a permission, a question, a plan to approve.
- **Limits.** How much of Claude's and Codex's plan limits is used, the fuller window of the two. Point at the item for both windows and their resets.
- **Today's cost.** Every agent Caprock sees on this computer, not only Claude Code and Codex. An estimate at API list prices, also when you pay by subscription.

Click it: one waiting session opens in the Caprock dashboard in your browser, several show a short list first, none opens the dashboard.

## What it needs

[Caprock](https://caprock.dev/install/?ref=vscode), free for one person and open source, running on your computer (macOS, Windows or Linux). Caprock is a desktop app that shows your coding agents in one window: what each is doing, which one waits for you, and what they cost. It keeps the figures; this extension only shows them, and does not read your agents' files itself.

When Caprock is not installed or not running, the item says so quietly, and a click takes you to the install page or starts it. Starting it from here does not change your agents' settings.

## What it sends

Nothing leaves your computer. The extension asks one local address, `127.0.0.1`, every 10 seconds while the window is in front and once a minute otherwise. No telemetry. It never asks another computer, whatever the settings say, and it does not show your prompts or the agents' replies: only a session's project, title and why it waits.

## Remote-SSH, WSL and containers

The extension runs on the computer your window is on and shows the Caprock there. Agents that run on the SSH server, inside WSL or in a container are not counted, unless that Caprock knows about them.

## Settings

- `caprock.show`: which of `waiting`, `limits` and `cost` to show.
- `caprock.address`: where your Caprock answers, if it is not found by itself.

## Commands

- **Caprock: Open what waits for you**, the same as a click.
- **Caprock: Open the dashboard**

Source and issues: [github.com/dspv/caprock](https://github.com/dspv/caprock/tree/master/editor/vscode). Apache-2.0.

Caprock is an independent project, not affiliated with Anthropic, OpenAI or Microsoft.
