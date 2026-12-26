# Caprock — Claude Code plugin

**Give Claude Code a memory of your own work.** This plugin lets Claude Code
ask [Caprock](https://caprock.dev), the free desktop app that records every
coding-agent session on your computer, instead of you pasting things in:

- *"What did we decide about the auth flow last week?"* — 2nd Brain
  memories and the decisions in force for this repository.
- *"Which session touched the billing code, and what did it say?"* — what
  past sessions did and wrote, searchable across all of them.
- *"How much has this repo cost this month, and on which model?"* — spend
  and tokens per repository, day and model.
- *"Is CI green on my PR?"* — GitHub Actions on the default branch and the
  open pull request.
- *"Is any agent stuck?"* — running sessions repeating the same tool call.

## Install

Install this plugin from Claude's plugin directory. It needs the Caprock app
on the same computer, running: get it free at
**https://caprock.dev/install** (macOS, Windows, Linux) and open it once.

This repository is also an extension for Gemini CLI, with the same tools.

## Tools

- **Memories:** search 2nd Brain, read one memory, the decisions in force for
  this repository, what a new session here is handed.
- **Sessions:** recent ones, one session's summary, what agents wrote, searched
  across every session.
- **Now:** every live session on this computer and what it waits on you for,
  stuck ones, plan limits, CI on the default branch and the open pull request.
- **Cost:** spend and tokens per day and model, for this repository or all.
- **Between sessions:** a short message to another of your sessions, a task you
  approve handing over, a teammate you set up.

Every tool, what it returns and what is redacted:
[docs/mcp.md](https://github.com/dspv/caprock/blob/master/docs/mcp.md).

Costs are Caprock's own figures at API list prices; on a Pro or Max plan they
are what the same usage would cost on the API, not what you were billed.

## Your data

- **It reads, and can do three things more.** One MCP server, `caprock mcp`.
  An agent can leave another of your sessions on this computer a short message,
  ask you to hand a session a task (you approve it in Caprock, or a rule you
  set does), and start a teammate from the Team you put on the project's page.
  No tool can stop a session, write a memory, change a setting or approve
  anything for you.
- **Local.** The server is a child process of Claude Code on stdin and
  stdout, opens no port, and reads the Caprock app on this computer over
  `127.0.0.1`.
- **Sends nothing anywhere.** No telemetry; nothing goes to Caprock or anyone
  else. What a tool returns goes into your Claude Code conversation, like your
  prompts and code. Credentials and payment details are redacted first. The CI
  tool reads GitHub only through the connection you set up in Caprock.

## What it runs

One program: the `caprock` you installed, started as `caprock mcp`. The small
script `scripts/caprock-mcp` (`caprock-mcp.cmd` on Windows) finds it: first by
name, then in the app's own folder and the usual folders for programs. If it
isn't there, the script says where to get the app and starts nothing. It
downloads nothing.

## More

- Full tool reference: https://github.com/dspv/caprock/blob/master/docs/mcp.md
- The app and its source: https://github.com/dspv/caprock
- Issues: https://github.com/dspv/caprock/issues

This repository mirrors `plugins/caprock` from
[dspv/caprock](https://github.com/dspv/caprock). Licence:
Apache-2.0.
