# Caprock — Build Status

The running log: what is done, what is not, what is next. **Update this file and § Current State in [00-index.md](00-index.md) whenever the state of the world changes.** Dates in absolute form, never "last week". What "done" means per task is defined in [09-execution-plan.md](09-execution-plan.md).

**Last updated: 2026-11-07** · Phase **2 — Orchestrate, complete** · every phase is tagged and published (`brew install dspv/tap/caprock`, or Scoop on Windows via `dspv/scoop-bucket`). The live unattended orchestrator run — the Phase 2 tag gate — is done: a real `claude` orchestrator assigned a task, spawned a worker, and drove it to green verification with nobody watching.

**What shipped in which release is answered by `CHANGELOG.md`, `git describe` and the releases page, and is deliberately not restated here.** This paragraph used to carry a hand-written list of them; it stopped at v0.10.0 and stayed there for eighty-four releases, which is [rule 9](../CLAUDE.md) demonstrating itself. What belongs here is the state of the world, not its version history.

Since Orchestrate closed, the product has grown one observation surface across six agents (Claude Code, OpenCode, Gemini CLI, Codex, DeepSeek Harness and Hermes Agent), paid plans on an offline licence key ([ADR-022](08-decisions.md)), a daily spend cap, the ability to pick up a session Caprock did not start, or continue one that has ended, and a memory handoff that tells a new session what the last one left in its folder ([ADR-030](08-decisions.md)) — measurable since 2026-09-30 with an opt-in holdout. Next: the consolidated open-work list in [09-execution-plan.md § Open work](09-execution-plan.md#open-work). The orchestration graph shipped but did not earn a nav slot; see [04-ui.md § Graph](04-ui.md).

## Progress by track

Percentages are deliberately coarse — they answer "is this track started, half-built, or done", nothing finer. "90%" means "works, not hardened"; never 100% for anything that has not run in the environment it was built for.

| Track                           | Progress | State                                                                                                               |
| ------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------- |
| Documentation (`.ai/`)          | 90%      | Corpus built, audit green, kept current with code                                                                   |
| Phase 0 — Observe (T0–T10)      | 100%     | Works on macOS + CI (macos/ubuntu/windows); v0.1.0 tagged + published                                               |
| Phase 1 — Control (T11–T16)     | 100%     | v0.2.0 tagged + published; green on the 3-OS CI matrix                                                              |
| Phase 2 — Orchestrate (T17–T25) | 100%     | v0.3.0 tagged + published; live unattended run with hooks passed                                                    |
| Phase 3 — Delight               | 0%       | No plan by design                                                                                                   |
| Desktop app (ADR-038)           | 80%      | P0 merged, shipped from 0.77.0; real-device checks open                                                             |
| Other computers (ADR-067)       | 85%      | Phases 1–3 built (2026-11-07); Phase 4 token binding built, frame coalescing not; OQ-17–OQ-20 on real hardware open |
| iOS app (ADR-083)               | 70%      | 1.0 built, signed upload workflow ready; owner uploads and submits; push in 1.1                                     |

## Milestone status

| #       | Milestone                    | Status                                                                 |
| ------- | ---------------------------- | ---------------------------------------------------------------------- |
| M0      | Spec migration + loss audit  | done                                                                   |
| T0      | ConPTY spike                 | done (informational; ptyspike job)                                     |
| T1      | Repo bootstrap               | done                                                                   |
| T2      | store + migrations           | done                                                                   |
| T3      | hookd + shim + installer     | done                                                                   |
| T4      | ingest                       | done                                                                   |
| T5      | rollup + pricing             | done (parity vs formula; OQ-01 resolved)                               |
| T6      | api + live WS                | done                                                                   |
| T7      | UI: Now + Session Detail     | done                                                                   |
| T8      | UI: Cost                     | done (plan-limit windows shipped via statusline; OQ-03 resolved)       |
| T9      | Loop detector                | done                                                                   |
| T10     | Release hardening → v0.1.0   | done (v0.1.0 tagged + published 2026-08-19; cask in dspv/homebrew-tap) |
| T11–T16 | Phase 1 (Control) → v0.2.0   | done                                                                   |
| T17–T25 | Phase 2 (Orchestrate)→v0.3.0 | done                                                                   |

## What is true right now

- **All three phases are built and green.** The Go module + `ui/` exist and are exercised by `make check` (Go tests, `go vet`, `golangci-lint`, docs gates, and the UI typecheck/vitest/build) on the 3-OS CI matrix. Phase 2's orchestration loop has been driven end to end by a real `claude` orchestrator (see the Phase 2 log entry). **every phase is tagged and published** (Homebrew formula in `dspv/homebrew-tap`).
- The Python measurer (`~/dev/caprock-legacy`, PyPI `caprock` up to 0.3.0; later versions there are this Caprock, [RELEASING.md](../docs/RELEASING.md)) is frozen ([ADR-007](08-decisions.md#adr-007--the-harness-is-caprock-new-go-codebase-in-dspvcaprock-python-measurer-frozen)); the Go binary shipped its first release as **v0.1.0** on 2026-08-19.
- **Six agent sources share the observation screens.** Claude Code remains the
  full Observe → Control → Orchestrate path. Caprock can also start, type into,
  continue and stop Codex and OpenCode TUIs, linked to the record their own
  files keep ([ADR-031](08-decisions.md)), and Hermes Agent's chat, linked to
  its row in Hermes's database ([ADR-069](08-decisions.md)); DeepSeek Harness
  is observation-only, and the task runner works with Claude Code only. Gemini
  sessions started by Caprock are observed through OpenTelemetry, prompts
  included. Hermes's cron and gateway runs are shown apart on the Cost screen.
  The Now filter is `all / claude / opencode / gemini / codex / deepseek /
  hermes`. See [16-opencode.md](16-opencode.md), [19-codex.md](19-codex.md),
  [20-deepseek.md](20-deepseek.md) and [24-hermes.md](24-hermes.md).
- **Free for one person, all of it** (owner, 2026-11-27;
  [ADR-022](08-decisions.md) amended). The daily spend cap (`internal/cap`),
  the plan-window pause, the weekly report, Ask Gemini on the user's own key,
  the tool drill-down, any number of subscriptions, custom agents, Telegram
  and Second Brain need no licence. Paid is the team tier only; the offline
  licence code is kept for it. One repository, one binary, everything
  Apache-2.0.
- **Context cost is visible rather than implied.** The session card states what
  the next call's cache read costs, Lifetime breaks out the context tax, and a
  loop alert prices the repeated context reads it can attach to turns. Unlinked
  calls are excluded and counted rather than guessed.
- **The default port is 22776 on a fresh install** (4173 — Vite Preview's
  default — is preserved for installs that predate the change); the
  one-server-one-port shape is unchanged ([ADR-011](08-decisions.md)).
- **Codex's `codex-auto-review` is classified as background machinery**, kept
  out of user-work totals and reported as a quiet "background usage" line rather
  than as an unresolvable unpriced-cost warning. See
  [19-codex.md](19-codex.md).
- Toolchain versions in [10-infrastructure.md](10-infrastructure.md) were checked on 2026-08-18 and are now exercised in CI.

## Log

### 2027-01-01 — 0.255.0: a current Orca, Antigravity, and your own API for 2nd Brain

One user's bug report, taken whole. Sessions run in a current Orca are found again, from the SQLite stores it moved to (#1653). Google Antigravity's sessions are read (#1655). 2nd Brain can read with the user's own OpenAI-compatible API ([ADR-138](08-decisions.md), #1656). The *Continue in…* brief names the earlier session, so an agent connected to Caprock can read more of it (#1654); the same conversation still cannot move between agents. Grok under the name `cursor-agent` is no longer taken for Cursor (#1652).

Orca and Antigravity are read from what Orca's source says of their formats, with made-up data; neither was tried on a live install. The own API was tried against a stand-in server, not a real provider.

### 2026-12-30 — 0.254.1: a notification's click opens the session's tab

A fix out of band, reported by the owner minutes after it happened. A click on a notification of a finished turn opened the Dashboard's page of that session, because the click event only knew the tabs of sessions in the inbox. It now opens the tab as a row on Home does. The macOS log of that click shows the app received it; the fix itself is tested in the page's tests, not by a click on a real notification.

### 2026-12-30 — 0.254.0: the Telegram bot sends files

Out of band, because the owner waited for a report as one PDF in the chat and the bot could send words and a share card only. `POST /v1/telegram/document` sends one file of up to 10 MB to the paired chat; from a computer with no bot it goes through the one that holds it, only between *My computers* ([ADR-047](08-decisions.md) amended). Tested between real daemons through a local relay with a stand-in for Telegram.

### 2026-12-30 — 0.253.1: pairs linked by hand count as the user's own, and a Nix copy keeps its path

Fixes. *Link them with each other* left out a pair linked by hand before, so the far computer did not know the near one was the user's ([ADR-067](08-decisions.md), #1645). A copy installed with Nix wrote its store path into the login item, which an update leaves on the old version; it now writes the profile's link. That one was found by reading the code and is tested with a made-up store, not on a machine with Nix.

### 2026-12-30 — 0.253.0: agents and one phone reach all of your computers

The rest of *My computers*. A phone ticked once reaches every one of them, offline ones shown grey with the reason ([ADR-067](08-decisions.md) amended, #1641). `tell_session`, `neighbours` and `hand_over` reach sessions on them, a task still approved by the user where it was asked ([ADR-123](08-decisions.md) and [ADR-127](08-decisions.md) amended, #1642). Computers that share a 2nd Brain draw one picture: each kept names its own way, and a reader now keeps the home's ([ADR-118](08-decisions.md) amended, #1643). Tested on four daemons through a local relay, a linked computer nobody ticked among them; not yet between real computers.

### 2026-12-29 — 0.252.0: 2nd Brain goes only to the computers you tick, and your own computers all reach each other

Released the same day as 0.251.0, out of band: a linked computer got a copy of the user's whole 2nd Brain by being linked. The owner found theirs on a work stand, where agents had answered from it. Each computer now has its own tick, off for old links too, checked by the side that sends and by the side that takes ([ADR-118](08-decisions.md) amended, #1636); until it is ticked nothing moves, and Settings and the 2nd Brain screen say so. Sharing itself had stood still for five days after a restart and now does not need a screen opened (#1635). *My computers* links the ones the user ticks with each other in one press, and removes one from all of them ([ADR-067](08-decisions.md) amended, #1637); tested on four daemons through a local relay, not yet on real computers over the internet. A phone still pairs with each computer on its own.

### 2026-12-29 — 0.251.0: a team's memories and rules, and voice input on Windows ten times faster

A Windows user said dictation was slow: whisper.cpp had been compiled for Windows without optimisation (8.8 s for a phrase against 0.8 s on Linux, measured on GitHub's runners with synthetic voices; [ADR-104](08-decisions.md) amended). The same work found that a cancel never reached the recogniser and that it could stop by chance (#1631); not tried with a real microphone or on a laptop. Esc now cancels dictation wherever the focus is (#1629). For a team ([ADR-120](08-decisions.md) amended): memories proposed to it and approved, contradictions named before proposing, rules imported from CLAUDE.md and its like, and the rules a session was given shown on it (#1625–#1628, #1630). App and server were run together; the comparison of two memories was answered by a stand-in, not by a real model. It is the second release of the day, at the owner's word.

### 2026-12-29 — 0.250.15: a link to 2nd Brain Cloud's Subscribe dialog, and the terminal's own symbols

The Subscribe buttons on caprock.dev led to Settings, two presses short of paying: `#/settings/brain/subscribe-year` and `subscribe-month` open the dialog on that period, and nothing is sent until *Subscribe* is pressed (#1622). The bundled fonts moved to their next major release, whose files are cut differently, so the terminal now loads every part up front, arrows, boxes and key symbols included (#1617); old and new were compared on a test page, not in a terminal on Windows or Linux. Also: pages on reviewing agents' changes, the board, and Caprock Teams (#1616, #1618, #1619, #1621), and the npm, PyPI and VS Code pages (#1620).

### 2026-12-28 — 0.250.14: a Codex session's model and effort, and a number on every tab

The same Windows user asked where a Codex session's effort is: it is now picked beside the message field, as Claude Code's is, for that session only (#1610, [ADR-135](08-decisions.md) amended). Codex has no command for it, so Caprock walks its `/model` menu; tried against a real Codex on a Mac with a stand-in for its API, not by hand on Windows. The owner could not reach his tenth session: tabs past nine have numbers typed as two digits, and the letters on ⇧⌘Space, which showed nothing on his Mac, are gone (#1612). Also: quiet links to the Teams page in the tray, the Help menu, Computers and the report (#1609), and *Send to my lead* in the Teams window (#1539).

### 2026-12-28 — 0.250.13: voice in a session on another computer, and a model switch that is not a prompt

Two more reports from the same Windows user (#1607). The mic in a session on a server listened, but the shell says the words to the app's window and the chat listened in its own frame; found by reading the code, not yet tried on a real Windows machine. The caveat Claude Code writes before a slash command showed as a message with Claude thinking about it; checked against that session's transcript. Also: an iPhone build GitHub gave no Mac is started again by itself, and messages forwarded to the Telegram bot together are one question on a slow disk too (#1606).

### 2026-12-28 — 0.250.12: sessions on another computer, and the iPhone app asks for a rating

Three reports from a Windows user whose sessions run on a Linux server. Links in such a session now open through the app's window around its frame; Attach there takes any file up to 1 GB, and what is dropped on its chat is sent there; an older Caprock that cannot switch the model says so (#1603). The cause of the dead links was found by reading the code, not reproduced on Windows. The iPhone app has *Rate Caprock* and asks for a rating after a few days of answering from the phone (#1604); the sheet itself was not seen on a phone.

### 2026-12-28 — 0.250.11: where a team's server is, in two quiet places

The introduction in `caprock --help` and the Claude Desktop extension's description each end with one line about the shared Teams server, tagged so the site can tell which brought a reader (#1594). Also a test that failed only in the first minutes of a day and stopped the 0.250.10 build once at 00:00 UTC; that build was started again from the same tag.

### 2026-12-28 — 0.250.10: "is out" waits for every build

The owner's screenshot had the Release section saying *0.250.9 is out* while its Mac app was still building and no update was offered. The tag starts three workflows, two of them seconds-long phone checks, and the daemon read the newest alone. A tag's state is now taken over all of its workflows, and *last release …* in the CI section waits too (#1593). Tested on a fixture with the shape of that tag's runs; the first live case is the release after this one is installed.

### 2026-12-28 — 0.250.9: Free up memory leaves a working agent's server alone

The owner's screenshot showed *Free up memory* offering to stop a web server that a live session had started. Helpers and MCP servers were judged by their parent alone; they are now asked whether the agent named in their environment still runs (#1591, [ADR-059](08-decisions.md) amended). Tried on a Mac with a detached server of a running session: the released app lists it, this one does not. The README and the install page now name PyPI, npm and the Marketplace, all three live since 0.250.8. The first release npm takes by Trusted Publishing instead of a token, once the seven packages are linked; not confirmed when this was written.

### 2026-12-28 — 0.250.8: the year card without the wait, npm and VS Code

A patch the owner asked for after the year card opened on an empty window on their Windows PC: its first count took 9.4 s there. The year now reads only the commands that opened or merged a pull request, before the click, and any longer count shows how much is read and how long is left (#1588, #1589). Cold-disk times are from a Linux container with a 305 MB copy, 1.3 s to 0.4 s; the PC itself is not measured again yet. The first release `release.yml` sends to npm, as `@caprock/cli` because npm refused `caprock` (#1587), and to the VS Code Marketplace (#1585); the extension was not tried in Cursor, over Remote-SSH, in WSL or in containers.

### 2026-12-27 — 0.250.7: `caprock cost` without the daemon, and the way to PyPI

A small patch the owner asked for, so that the page on PyPI can promise `uvx caprock cost`. The command reads the agents' own files once when nothing runs; on the owner's history it came to $2,075 against the running daemon's $2,074, in 46 s. A copy uv, pipx, pip or npm installed names its own update command, and one run from a cache refuses what lasts (#1581). Wheels of it were tried on clean Debian and Alpine (arm64) and on a Mac; Windows and x64 by `pypi.yml` before it publishes. The phone app is built with Xcode 27 (#1578).

### 2026-12-27 — 0.250.6: costs counted once, and per pull request in a terminal

A patch the owner asked for. Tokens Codex writes to its cache were billed twice and are recounted once at start (#1577); no such turn was at hand, so only tests show it. A session that worked in two repositories was in the pull requests of both; on a copy of the owner's database the rows now equal the linked spend, $820.40, where they came to $856 (#1580). `caprock cost --by pr` and a page on what a pull request cost (#1579). The daily price check prepares the change itself (#1576). Windows and Linux by CI only.

### 2026-12-27 — 0.250.5: a new chat starts on the newest model

A patch the owner asked for. A chat's model was saved by exact version, so a pick of Opus 5.5 outlived its place in the list; a saved model no longer offered now moves to the newest of its family (#1573). The daily price watch reports a dated price the table lacks, Anthropic's notes included; against the makers' pages of the day it was clean.

### 2026-12-27 — 0.250.4: less work for the same screens

A patch the owner asked for, speed first. The window keeps its date formatters instead of building one per string (#1569), and the list of sessions keeps the name a session's prompts give it: 190 → 32 ms on a copy of the owner's database (#1570). The desktop app ships `caprock-hook`, which starts in about half the time of `caprock hook`, and an update moves the hooks to it; that brought out that our own hook was not recognised on a path with a space (#1572). The update was acted out on an isolated copy: ten hooks moved, both forms delivered. Measured on one Mac ([10-infrastructure.md](10-infrastructure.md)); Windows and Linux by CI only.

### 2026-12-27 — 0.250.3: a lighter window, and memory that outlives a compaction

A patch by the owner's choice, though part of it is new. The window reads far less from the daemon and the 2nd Brain graph costs less to open; *Last 30 days* shows 30 and the Week card's buttons stay on screen (#1565). A session gets its memories back after Claude Code compacts it, and questions with known answers check the search (#1566). An open question closes once a later memory answers it (#1567). The last was tried with haiku on a copy of a real memory; a compaction in a live `claude` was not, only by tests. Windows and Linux by CI only.

### 2026-12-27 — 0.250.2: a failed agent install says so

A patch the owner asked for, after a first run of 0.250.1 on a clean Linux. An agent install that fails says it did not install, with the installer's last line and its terminal one click away; a newcomer without a project keeps the task box after a restart; two settings saved at once are both kept; the install commands in `docs/install-agent.md` are whole again, and `scripts/align-tables.py` refuses the rows it used to cut (#1563). Checked in an Ubuntu container; Windows by CI only.

### 2026-12-26 — 0.250.1: a new user's totals are right at once

A patch the owner asked for the same day. The totals counted as the daemon starts, before any session is stored, were served for a minute and once more after it; each importer's first read now drops them when it ends (#1561). Cost's plan-limits hint links to the setting, which can now turn the status line on. Checked on made-up homes on a Mac; Windows and Linux by CI only.

### 2026-12-26 — 0.250.0: cost and search in a terminal, Gemini counted once, the renamed Cursor read

The owner asked for it the same day. `caprock cost` and `caprock search` (#1555). Gemini's cached tokens were priced twice and Gemini CLI's thinking tokens not at all; stored turns are recounted once at start (#1556). Cursor's editor became Grok Build and moved a chat's message list, its folder and its reply ids (#1557, #1558), checked on one real chat in 3.36.4 on a Mac: no tool calls in it, and no tokens or cost recorded by the app. Also the first run's snags (#1552), `caprock report` on an unfinished first read (#1551) and the packages' descriptions (#1554).

### 2026-12-26 — 0.249.1: the permission card stays in view

A patch the owner asked for the same day: with the right panel scrolled down, the Yes / No card was scrolled away and a waiting session showed none (#1547). Also the plugin's and the extension's descriptions (#1546).

### 2026-12-26 — The plugin says what it can do, and its mirror has a script

The plugin's descriptions said read-only after `tell_session`, `hand_over` and `start_teammate` came; they, the MCP bundle and docs/mcp.md now say what an agent can do beyond reading. `scripts/sync-plugin-mirror.py` brings `dspv/caprock-plugin` up to this repository, by hand. Nothing was pushed there.

### 2026-12-26 — 0.249.0: a session moves to another computer, a lighter daemon

A Claude Code session continues on another of the user's computers (#1540, ADR-137), less memory and fewer git processes (#1541), a quicker start (#1542), the release checks' card and the Recent tools heading (#1543). The move between two physical computers is still to be checked, on the released build.

### 2026-12-26 — The daemon holds less memory beside an open window

The session diff comes without patches until a file is opened, from one git instead of ten; repository addresses are asked of git only when the repository changed; git status rests where it is slow; the collector runs at `GCPercent` 50. Footprint on the stand 157–189 → 98–100 MB, the window's page 209 → 153 MB, figures and method in [10-infrastructure.md § Profiling the daemon](10-infrastructure.md). Not measured on Windows or Linux.

### 2026-12-26 — A Claude Code session continues on another computer

*Continue on <name>…* on a session's menu moves the conversation, the commits the other computer lacks and the uncommitted changes into a new worktree there, and back the same way (ADR-137, migration 0122). Run over two real daemons and the relay in `internal/smoke/movesession_test.go`, and the resumed conversation against a stand-in API with Claude Code 2.1.358. Not built: other agents, folders without git. Not yet run between two physical computers.

### 2026-12-26 — 0.248.0: the model from its chip, a cloud agent's mark, two themes less

A running session's model and effort from its chip (#1535, ADR-135), *+ cloud* beside a cloud agent's pull request (#1536, ADR-136), Night and Sunlight removed (#1537).

### 2026-12-26 — Night and Sunlight are gone

The two palettes are removed from the app and from the terminal's colours (owner). A kept choice falls to Dark Pastel or Book.

### 2026-12-26 — A cloud agent's pull request says its cost is not whole

The Pipeline, the Work rows, the cockpit's CI rows, Most expensive, the CI/CD section, the copied cost line and the work report mark a pull request an agent opened from the cloud (ADR-136, migration 0121). Not built: the same mark in the Teams server's figures, and a cost for the cloud part.

### 2026-12-26 — A running session's model and effort change from its chip

The cockpit's model chip is a menu for a Claude Code session Caprock started (ADR-135): Claude Code's own `/model`, for that session only. Run end to end with Claude Code 2.1.358 against a stand-in API. Codex is not built. *Dashboard* is gone from the cockpit's actions.

### 2026-12-26 — 0.247.0: a work report to show whoever pays, and Caprock alone over SSH

*Work report* in the Pipeline's head (#1533, ADR-134); *Only install Caprock, change nothing else* for a Linux machine somebody already uses (#1530, ADR-133, first step); the Teams window's new words (#1531) and the README's first picture retaken (#1532).

### 2026-12-25 — Work report: a page to show whoever pays for the agents

*Work report* in the Pipeline's head (ADR-134): merged pull requests an agent here worked on, their average cost, by repository and agent, and the spend tied to none, over 7, 30 or 90 days. A picture or text, made on the computer and sent nowhere.

### 2026-12-25 — Only install Caprock over SSH, change nothing else (ADR-133, first step)

*I already have a server* has a second choice for a Linux machine somebody already uses: Caprock for the user who logs in, without root, in one `ssh` command. It stops where other people can log in unless the user says they are trusted, and nothing is set up on that computer by itself afterwards. Run against Ubuntu 24.04 and Rocky Linux 9 with systemd in containers. A Mac over SSH, a host picker and Windows are not built.

### 2026-12-25 — Decided: no mode without Caprock on the other computer (ADR-133)

Orca and herdr install their own server over SSH as well, so there is no agentless mode to match. Instead Caprock is to install itself there in one step, for the user alone and without root. Nothing is built yet; the first step is one choice in *I already have a server*.

### 2026-12-25 — 0.246.0: a teammate can suggest, control and drive a shared session

Phases 2 and 3 of the live link (#1511, ADR-132). They need a team server that speaks contract 1.4 and an admin who named the teammate's computer there; with an older server a link stays watch-only and Caprock says so.

### 2026-12-25 — Suggest, control and drive a shared session (phases 2 and 3)

The owner can let a person their team's server confirmed suggest messages, control the session or drive it; every input carries a name and goes to a log on the owner's computer first. The team server's half (contract 1.4) is written too: its admin names each computer, and it signs a pass for a named one only. Run end to end before the merge with the real team server, two Caprocks and relay.caprock.dev: refused while unnamed, then named, confirmed, suggested, controlled, answered a permission question, drove, and lost it when the owner took it back. What is left is listed in [30-share-live.md](30-share-live.md).

### 2026-12-25 — 0.245.0: a session shared live by a link

*Share live view…* makes a read-only link to one session: people open it in a browser, type a name and watch (#1507, ADR-132 phase 1). Before the release the whole flow was run through relay.caprock.dev with this build's page served locally under m.caprock.dev's address: two viewers, a live update, a reload, one removed, sharing stopped; a planted key arrived redacted. The WebSocket library went to 1.8.17 (#1504).

### 2026-12-25 — 0.244.2: Resolve conflict on any pull request; a hand-over that arrives says nothing

The card that told every step of an approved hand-over came over the tabs each time and asked nothing of the owner (translated: "this bar is getting on my nerves"). Now only a hand-over that could not be delivered is told, with its reason, until it is closed; the asking session still hears each step (#1523). The CI panel offered *Resolve conflict* only on a pull request the session had opened itself; now any open one of the repository that conflicts has it, on the folded line too (#1524).

### 2026-12-25 — 0.244.1: the phone chat's field stays at the bottom; each hand-over on the card closes on its own timer

A hotfix from two owner screenshots. On the phone, with two computers paired, the page was a screen tall plus the computer switcher, so a chat scrolled to its end left the message field well above the bottom; the page no longer scrolls past the chat (#1520). The card that says what became of a hand-over brought every earlier one back with each new step, on one timer nobody could read; now only the one with news shows, and each closes on its own ring, the shared `CloseRing` the *Updated to* line has (#1521).

### 2026-12-24 — 0.244.0: one button to start in a project; a project's Team

A non-developer could not tell how to continue a project that already had agents, did not know what a shell is, and did not see why Caprock asked her to install Claude Code and Codex in a terminal (translated). The project page now leads with one *Start an agent here* button beside the agent picker; *New shell* reads *New terminal* everywhere and a newcomer's project page leaves it out; an agent that is not installed says why in one line and offers *Install*, this computer's own setup-checklist install (#1517). A project's Team says which agent does what; *Give the team a task* starts the lead, which starts its teammates for their parts with `start_teammate` (ADR-131, #1518).

### 2026-12-24 — A project's Team

Built, not yet released. A non-developer (translated): they write Claude and Codex their instructions separately and babysit each separately, and want to say in one window that Codex does data scraping and content and Claude builds and deploys landing pages. The project's page gains a *Team* card: rows of an installed agent and what it is responsible for, one the lead. Every Claude Code, Codex, Grok and Hermes session started in the project is told the team, its own part and the teammates running now. *Give the team a task* starts the lead with the task; the lead starts each teammate for its part with the new caprock MCP tool `start_teammate` — only agents on that team, in the same folder and mode, one level deep, at most four at once — and the teammates report back with `tell_session` (migration 0119, [ADR-131](08-decisions.md)). Nothing leaves the computer.

### 2026-12-24 — 0.242.0: a newcomer's one box; the Night theme; a hand-over's asker hears what became of it

New users found Caprock hard to start (translated: *I need there to be one button*). A newcomer's first open now leads with one box, *What should we work on?*, which starts a chat with no folder to choose, and then a four-step *Start here* checklist that ticks itself; an install already in use sees nothing new (#1510). Night is a new dark theme from caprock.dev's night look (#1509). A session that hands over a task is told, at its next step, when the owner approves or declines it, when it is delivered, taken on and finished, and `hand_over_status` asks by number (#1508). The hand-over card reads on every theme and on the phone, and a chat message sent with photos no longer sticks as *not shown in the transcript* (#1506).

### 2026-12-24 — A hand-over's asker hears what became of it

Built, not yet released. The owner, about hand-over 32 (translated): the sending session had only *pending* and could not tell whether its hand-over was approved, delivered or taken on. Caprock now records each step after the decision on the row (migration 0118) and tells the asking session by itself through the neighbours' delivery path, one line in Caprock's voice per step: approved or declined (or expired), delivered (typed in, at the next step, or from the queue), taken on (the receiver's first tool call after it got the task, or its `verify_assignment` call), finished (its turn's Stop, with its last line quoted, Codex's `task_complete`, or its session ending). The closing notices are also typed in at an idle asker's prompt. The new MCP tool `hand_over_status` reads the record by number, for the asker or the receiver only; the app lists the same line for hand-overs approved in the last two hours ([ADR-127](08-decisions.md), amended 2026-12-24). Hand-overs stay between sessions on one computer, so a team-enrolled computer works the same and sends nothing more to its team server. Not checked against live sessions: the steps are covered by daemon tests that drive the hooks.

### 2026-12-24 — A session shared live by a link (phase 1)

Built; the owner had it released on 2026-12-25, and phases 2 and 3 stay proposed (ADR-132). *Share live view…* makes a read-only link to one session: people open it in a browser, type a name and watch it go. Each link has its own relay id and keys and a handler of three routes, so nothing else of the machine is behind it. The owner sees who watches, removes one or stops; links end after 24 hours unless changed. The watch page is part of the phone's page, so links open there once the next release has deployed it. Phases 2 and 3 are designed in [30-share-live.md](30-share-live.md).

### 2026-12-23 — The release check asks caprock.dev, which counts the copies that ask

Built, not yet released. The owner, paraphrased: we cannot tell how many people really use Caprock. The release check now asks `caprock.dev/api/release/latest` and falls back to GitHub when that gives no usable answer; the request is unchanged and still off by default. caprock.dev counts the copies that ask each day without storing the IP address, and the screens that switch the check on say so ([ADR-130](08-decisions.md)). The endpoint is caprock-web's; until it is live every check takes the fallback.

### 2026-12-23 — 0.241.6: answers from the phone work again; sign Codex in again

Three fixes from one day of live use. Answering a session's question from the phone or the dashboard was refused for every session (*caprock did not start this session*): the daemon had lost its answer method in the Jarvis V2 revert (#917), and the API's tests use a fake that has it; it is back with compile-time checks (#1501). The same station user's Codex exited at once: OpenAI refused its saved ChatGPT sign-in (*refresh token was already used… Please log out and sign in again*), while its auth.json still made Codex and the setup checklist read it as signed in, so nothing offered a new sign-in. The exit card now reads that message and offers *Sign in to Codex again*, which runs Codex's sign-in by code there; `POST /v1/setup/run` gains `again` for it (#1500). And Settings → Appearance's *Faces and ducks* is *Every set* (#1501); the phone's Continue heads the sessions running with no tab *Running, no tab*, as the Mac's sidebar does, so the rows above are exactly the Mac's tabs (#1502).

### 2026-12-23 — 0.241.5: Home's Quick chat goes where the sidebar's does

Found live-checking 0.241.4 on a Mac linked to a station: the sidebar's Quick chat started on the station and opened as a chat, but Home's own Quick chat button, beside *+ New session*, still started on the computer in front of the user. In the app it now calls the same start as the sidebar (#1498).

### 2026-12-23 — 0.241.4: a quick chat on the station opens as a chat

Two more from the same Orca user on 0.241.3. A quick chat started on her linked station opened as a remote tab on its terminal, which she read as the chat gone; it now opens on the conversation. And the version panel said *You're on the latest version* above the app's own *Update to v0.241.3 — Restart*, because it read only the daemon's release check, which had run before the release; it now takes the newer of that and what the app's updater found (#1496).

### 2026-12-23 — 0.241.3: quick chat where the user works

The same Orca user opened a quick chat after 0.241.2. It ran on her Windows PC, where Claude Code was not signed in, and her message read *Queued* with no turn running. Quick chat now starts on the computer the last agent started on, as New agent opens, with a Machine field in the chooser (#1494). A message a new session never took in says so, with *Show terminal*, instead of *Queued* (#1493). Also in it: the release check, when the user has turned it on, asks caprock.dev first and GitHub when caprock.dev does not answer (#1492).

### 2026-12-23 — 0.241.2: the hand-over card on a phone

On an iPhone the hand-over card sat under the status bar, its first line cut off. Below 640 px it is now a sheet at the bottom over a dimmed screen, inside the safe area (#1490). 0.241.1 was never marked Latest: GitHub gave its macOS app build no runner twice, so this release carries its fix to the desktop apps too.

### 2026-12-23 — 0.241.1: a quick chat in Bypass on a computer that has not accepted it

A patch for the same Orca user. Her new sessions start in Bypass, and she had accepted Claude Code's one-time warning on her station only. A quick chat starts on the computer whose window asked, her Windows PC, so it was refused there with a toast and no way to accept. The quick chat now shows the warning with *Accept and start*, as New agent does (#1488). #1471 still waits for a macOS runner.

### 2026-12-22 — 0.241.0: the first Orca user's report, and plan limits for the default sign-in

The first user moving from Orca (a station with Claude Code next to Orca, and a Windows PC linked to it) reported four things. All four are in this release:
- A finished reply ends the turn even when no Stop hook came, so no false *may have stalled*.
- New agent opens on the computer the last agent started on.
- Orca's `::orca-visual` pages are drawn in the reply.
- Tool calls in a row fold into one line.

The other changes:
- The sign-in in `~/.claude` now reports plan limits in the desktop app; the app's Install hooks had never added the status line there.
- The hand-over card leads with the task's first sentence.
- The CI section says *GitHub not connected · Connect* instead of vanishing.
- Kimi K3.2 Flash is priced.

The UI dependency bump (#1471, jsdom held at 31.2.0) waits for a macOS runner for its iOS build.

### 2026-12-22 — 0.240.1: an agent that dies on its own closes its tab

When an agent ends and nobody asked it to (a signal or a crash), its tab closes and a toast names the session, the time and the cause. Before, it became an empty shell under the session's name and stayed under Open. The session stays on Recently closed, where reopening it resumes it. Shells already left that way close on load when nobody used them.

### 2026-12-22 — 0.240.0: Opus 5.6 and Sonnet 5.6 are priced and are what new sessions start on

Claude Opus 5.6 and Claude Sonnet 5.6 are priced at Anthropic's list prices (read 2026-12-22), and turns already recorded on them, unpriced until now, are priced on the next start. New agent and quick chat start Claude Code on Opus 5.6 and offer Opus 5.6 and Sonnet 5.6 in place of the 5.5 models; Codex and OpenCode on OpenRouter start on Opus 5.6. A session on another computer can be renamed from this one. A one-press question asks how many developers on a team run coding agents, and the team-needs thanks links the next step for that size.

### 2026-12-20 — 0.239.1: a moved session that closes can be brought back

A session that closes within minutes of moving to another subscription keeps its name in the tab and offers Resume, instead of leaving a nameless terminal. The *shares checkout with…* card lists one session a line. Gemini Helium and MiniMax M4 Highspeed are priced, and the daily price check reads Google's page again. The Teams window says the team server is free for up to 5 developers.

### 2026-12-19 — 0.239.0: what your wearables heard, in 2nd Brain; notifications you notice and can act on

Omi conversations and to-dos, Limitless and Bee exports and Pocket recordings' summaries come into 2nd Brain, each in a project of its own, and OpenClaw can ask it. A notification that needs you starts with a sign and is said once more after 2 minutes; a scheduled `claude -p` run, which nobody can answer, no longer raises one. Not tried with a real Omi or Pocket account, a real Limitless or Bee export, or OpenClaw on Windows.

### 2026-12-19 — Pocket recordings into 2nd Brain (ADR-128 amended)

Built, not yet released. Settings → Pocket takes a Pocket API key and reads the summaries of the user's recordings every 30 minutes, through Pocket's documented Public API, never the transcript; each is a memory in the project Pocket under the rules Omi's have. No real Pocket account was tried. Plaud was looked at and not built: its MCP server signs in like Omi, but what its tools return is undocumented and needs a real account.

### 2026-12-18 — Limitless and Bee exports into 2nd Brain (ADR-128 amended)

Built, not yet released. *Import Limitless or Bee…* on the 2nd Brain screen reads the text export the user picks: titles, summaries and confirmed facts, each source in its own project under the rules Omi's memories have. The formats come from Omi's importer and `bee-cli`'s source; no export from a real account was tried.

### 2026-12-18 — Omi conversations and to-dos; OpenClaw connects (ADR-128 amended)

Built, not yet released. The owner asked for the gaps left after Omi (translated: "we do all of it"). Omi conversations are read into 2nd Brain as title and summary under the rules memories have; transcripts are read from Omi when opened and not stored, so a search does not look inside them. Omi's to-dos show on the 2nd Brain screen, read only, and one becomes a GitHub issue only on the user's click. Connections made before ask nothing new until *Also read conversations and to-dos*. OpenClaw joined the agents that connect to `caprock mcp` with one click. Not tried: a real Omi account, and an OpenClaw agent calling the tools.

### 2026-12-17 — 0.238.0: a new computer sets up clearly; carry the terminal and cloud profiles

Linking a second Mac, the owner could not tell which code went where or which step ran on which computer. Connecting is one code typed once, the computer is named once and everywhere, setup is one card that says what needs you and what runs by itself, and the terminal look and the AWS, Hetzner and Cloudflare profiles can be carried over with two ticks.

### 2026-12-16 — 0.237.0: one Connect a computer; a calmer menu; no phantom sessions

Setting up a second Mac, the owner found Computers confusing, the dashboard menu too big, and Recently closed full of empty "new session" rows. Connecting is now one screen either side can type into, Servers sit apart, the menu is one row, and Caprock no longer records its own claude mcp list probes as sessions.

### 2026-12-16 — 0.236.0: a calmer first launch; Omi kept apart

The owner, setting up a new Mac, found the first launch asked too much and the phone banner kept returning; first launch is now one Welcome screen and the banner ends once a phone is paired. After connecting his Omi he asked for its noise to be filtered and kept apart from coding work.

### 2026-12-16 — One Connect a computer, either side types; Servers apart (ADR-108 amended)

Built, not yet released. The owner, translated: "the Computers section is a mess … I don't understand the difference between Add a computer and Link this computer to another … only big strokes and choices", and Computers apart from Servers; he approved the design. **+ Connect a computer** opens one screen, the same on both computers (`components/ConnectComputer.tsx`): this computer's code in big type, shown at once and renewed by itself, and a field for the other's. Either side may type: after CPace each tells the other its standing, sealed, and `peers.ChooseHost` decides who hosts (already linked together, or both linked to others: stop with a sentence; one linked: it hosts, unless it is only reached; two new: not the one opened with *I use Caprock on another computer*; else the showing side). The reverse direction is one more rendezvous route (`/v1/code/give`) handing the showing side's key back sealed; `/v1/code/end` carries a stop. Older Caprocks: the typing side hosts as before; an older typing side against a showing side linked to others is refused with one sentence (update, or a key). Settings → Computers is big rows with **More** and **Advanced**; **Settings → Servers** holds server rows (`machines.json` `server`, set by a server's key or *Move to Servers*), ready-server orders, Get a ready server and New server. Tests: the rule's table, the showing side hosting, two new computers with the welcome answer, a stop that counts no try, and both older sides (`internal/peers/joincode_roles_test.go`); the routes (`internal/api/joincode_test.go`); `SetServer` and the server key's mark (`internal/peers`); two real daemons linked with the code typed the other way, an older typing side refused, and an older showing side hosted (`internal/smoke/join_code_test.go`); vitest for the screens; `e2e/connect-computer.spec.ts`. Verified with two preview daemons and a loopback relay through Playwright, both directions. Not verified: two real computers through the hosted relay, and the desktop app's window on Windows.

### 2026-12-16 — Omi memories sorted apart, noise skipped (ADR-128 amended)

Built, not yet released. After connecting his Omi the owner said (translated) it records nearly everything, so much is garbage that needs filtering or a separate place; his agent's search showed Omi memories with no project and no mark. Omi memories now live in the 2nd Brain project `Omi` (migration 0115 moves earlier ones), every MCP read marks them `from: "Omi"` with an `omi_note`, and Caprock never puts them into a session itself — handoff, prompt recall and a Talk's grounding leave them out; a search finds them, after the user's own on a tie. The import skips locked, removed (deleted, dismissed, rejected in Omi), outdated, screen-activity, too-short and duplicate memories, recorded in `brain_omi.skipped`, and Settings → Omi says *N read · M skipped as noise*. Categories are all kept: Omi's `system` is the facts about the user. Tests in `internal/omi/sorting_test.go`, `internal/store/brainomi_test.go`, `internal/mcp/omi_test.go`, `OmiSetting.test.tsx`, `BrainNext.test.tsx` and `e2e/omi-connect.spec.ts`. Not verified against a real Omi account.

### 2026-12-16 — A first launch with one welcome screen

Built, not yet released. The owner, translated: a fresh install's first launch asks far too much at once. The app's own first page (`app/fallback`) is now the one welcome: the background switch, a **Check for updates** switch (on, saying what it sends), and *This is my first Caprock* / *I use Caprock on another computer*, either of which starts Caprock; the shell hands the update switch and the answer to the dashboard once (`app_welcome`), which turns the release check on and, for the second answer, opens straight on the short code. The separate update card waits while a welcome is up and never follows the app's page. Moved later: the ⌘1–9 line until two tabs are open (`keysHintDue`), and *How do you pay for Claude?* with Plan limits' and Plan value's asks until a session with a cost has started since the welcome (`usePlanCostSeen`). *Take Caprock with you* was already gated on real use (#1435). Tests: the hand-over once and its ACL (`cargo test`), the welcome in and out of the app and the update card staying away (`FirstRun.test.tsx`), the plan gate (`PlanAsk.test.tsx`), the keys line (`AppShell.test.tsx`), and `e2e/first-launch-welcome.spec.ts`. Not verified: the fallback page inside a real app window.

### 2026-12-16 — 0.235.0: Omi in 2nd Brain; a plan for Codex sign-ins

The owner bought an Omi wearable and asked for a near-seamless way to bring its memories into 2nd Brain: one Connect button, read-only, off by default (ADR-128). He also noticed a Codex subscription could not choose its plan; it now picks from ChatGPT presets.

### 2026-12-16 — Omi memories in 2nd Brain (ADR-128)

Built, not yet released. The owner asked for the user's Omi memories in 2nd Brain, then (translated) for it to be near-seamless: one button. Settings → Omi → **Connect Omi** opens Omi's own consent page (OAuth 2.1, PKCE S256, Caprock's Client ID Metadata Document at `https://caprock.dev/oauth/omi-client.json`, a loopback redirect to the daemon on any port); approved, the first read starts at once. *Paste a key instead* takes an Omi MCP key. Because Omi takes an OAuth token only on its JSON-RPC endpoint, both credentials read through MCP `tools/call get_memories` (`internal/omi`); memories are filed as findings marked `imported_from = 'omi'` and deduplicated by Omi id (migration 0114, `internal/store/brainomi.go`), kept out of brain sync and the cloud backup. Read-only toward Omi; Disconnect deletes the credential and offers to remove the memories. Tests: a fake Omi for the key and the sign-in, paging, edits, tombstones, locked memories, token renewal and rotation, a dropped token, revocation, a refused grant, an SSE answer, a 429, disconnect both ways, and that Omi memories stay out of the backup and sync pages (`internal/omi/omi_test.go`); the routes, the cross-site callback and machine-only gating (`internal/api/omi_test.go`); `e2e/omi-connect.spec.ts` with the fake site playing api.omi.me. Not verified: a real Omi account — the client document is not yet live on caprock.dev, and no request has been made to api.omi.me.

### 2026-12-16 — 0.234.0: 2nd Brain Cloud on the card; a Windows shutdown hang

The owner asked to fit the cloud backup offer into the sidebar 2nd Brain card: one quiet status line under the count. And PR #1425 hit a 10-minute Windows timeout: fsnotify v1.10.1 loses the Close wake-up when an Add races it; our watcher now serialises Add, Remove and Close.

### 2026-12-16 — 0.233.0: add a computer with a short code

The owner, translated, setting up a new MacBook: adding a computer should be dead simple. He picked variant B of three mock-ups: the new computer shows a 9-symbol code, the old one types it after + Add a computer. CPace over the relay with the code, then the usual join key sealed; the long key stays as a fallback. Not yet tried on two real computers through the hosted relay at release time.

### 2026-12-15 — Add a computer by a short code (variant B; ADR-108 amended)

Built, not yet released. The owner, translated: "this should be dead simple … there's no heading that says this adds a new computer". A new install's first open asks *This is my first Caprock* / *I use Caprock on another computer*; the second shows a nine-symbol code (`components/FirstRun.tsx`, `AddComputer.tsx` `ShowCode`; later Settings → Computers → *Link this computer to another*). On the computer the user works on, **+ Add a computer** atop Settings → Computers and the sidebar's + beside *Computers* open one panel: the code, the plan's ticks folded, **Add**, then the join's progress; the key is folded under *Or use a key instead*, and the role cards moved under *More ways to link*. The two meet at a relay id derived from the code's 3-symbol nameplate and run CPace (`filippo.io/cpace`) with its 5-symbol password; only after the other side's confirmation checks does the typing side make a join key with the plan and send it sealed, and the new computer joins with it as `caprock join` does (`internal/remote/joincode.go`, `internal/peers/joincode.go`, `internal/api/joincode.go`). Three exchanges per code; 15 minutes; no relay change. Tests: the code's format, typo check and exchange (`internal/remote/joincode_test.go`), a link through a test relay, an impostor that knows only the nameplate, burning after three, expiry, withdrawal and older Caprocks (`internal/peers/joincode_test.go`), the routes (`internal/api/joincode_test.go`), two real daemons linked by a code with a wrong try first and nothing logged (`internal/smoke/join_code_test.go`), the panel, the code screen, the welcome and the sidebar + (vitest), and `e2e/add-computer-code.spec.ts`. Not verified: two real computers through the hosted relay, and the code's screen in the desktop app on Windows.

### 2026-12-15 — 0.232.4: the app keeps looking for its update

The owner, translated, on Windows: v0.232.3 is being prepared, and nothing more. latest.json now follows a release by up to half an hour (the macOS build runs after publishing: 20m41s for v0.232.3), and the re-check ran only with the version panel open and stopped at 16 minutes. It now runs from the status strip, every 2 minutes then every 10, for up to a day.

### 2026-12-15 — 0.232.3: Codex subagents in the cockpit, the Spend period kept

Three owner reports, translated. A Codex session's subagents never showed in the right panel: the read was gated to Claude, and a finished Codex subagent had no stop recorded; both fixed. The Spend section's period went back to start on every update; it is now kept per session. The status strip's agent cpu/ram was the one item that opened on hover; it now opens on a click like the others (#1419, #1420, #1421).

### 2026-12-15 — 0.232.2: Dismiss on the chat's no-reply card

The owner, translated: the banner that the agent has not answered for a long time shows up a lot on the phone without much use and needs a dismiss. The stalled card now has Dismiss, which leaves one faint line for that quiet stretch and keeps the card away when the chat is opened again (#1417).

### 2026-12-15 — 0.232.1: the plan-limit battery's gaps are even

The owner, translated: the gaps between the battery's segments still differ. The app opens at 110%, so on a 2x screen a CSS pixel is 2.2 device pixels and each edge rounded its own way (6 and 7 device pixels side by side). The segments are now placed in device pixels with every gap the same (#1413, closes #1411). Measured in WebKit and Chromium at 1x to 2.2x; the real app at 90/100/110% is the owner's hand check.

### 2026-12-15 — 0.232.0: a pull request's agent cost to copy, shorter Teams lines

PR #1401: a pull request's agent cost can be copied; the dash under a teammate's row is explained; MCP cost says whose sessions it counts; a Team seat line under Plan limits; a line after a sessions export. Both Teams lines were cut to one short sentence at the owner's ask. The same PR fixes a mail-engine deadlock: Stop held the engine lock while waiting for an account lock that a sync held while waiting for the engine lock; it timed out the Windows test job. #1410 prices gpt-6.3-astra (OpenAI page read 2026-12-14). Dependabot Go and UI bumps (#1408, #1409) also landed.

### 2026-12-13 — 0.231.1: a queued message no longer sits at an idle session

The owner, translated: messages sent from the phone were queued and never sent. The queue typed a waiting message in only once, about 0.7 s after a turn's Stop; a missed try left it, and everything behind it, waiting at an idle session. Now the next send to an idle session types the oldest waiting message at once, and a 30 s sweep types it into any idle session Caprock runs (#1406). The owner's log shows no end-of-turn delivery after 2026-12-12 19:50; whether this was the cause there is not proven.

### 2026-12-13 — 0.231.0: a local process can take part in neighbour notes

A bot or runner on the computer that is not an agent session can post a note under a name (POST /v1/neighbours/tell with from_name) to a session, a name or repo:<repository>, never to all, and poll the notes sessions address to that name (POST /v1/neighbours/inbox with name). Receivers see it labelled a local process, not a session, carrying no user authority; loopback only (#1402).

### 2026-12-12 — 0.230.0: a link to check for a free reset; script runs that finished before an update leave

Anthropic sometimes offers a free usage reset, redeemed only on claude.ai → Settings → Usage, and Caprock cannot know whether one is on offer. When a Claude limit has under 5% left, Plan limits shows one muted line, *Check for a free reset*, opening that page; nothing is sent (owner chose the shortest wording and the 5% threshold; #1398). `codex exec` runs that finished before an update no longer stay live for a day: the first importer pass after a start re-reads the skipped files of live exec runs and ends the finished ones (#1399).

### 2026-12-12 — 0.229.1: no queue block under the terminal; hand-overs arrive at the next step

The owner, translated: a long queued hand-over under the terminal was "ugly and inconvenient". On the desktop a held message is now a chip at the terminal's top-right corner with a small popover (three lines, a "Hand-over N · from <session>" label instead of the machine preamble, Edit / Cancel / Send now), nothing under the terminal (#1395). Typing mid-turn stays rejected: the Enter can answer a prompt that comes up. A hand-over to a working Claude Code session no longer waits in the queue: it is given at the session's next step through the hook channel neighbour notes use, and typed at once to an idle one (#1396).

### 2026-12-12 — 0.229.0: a lighter daemon, script runs that leave, leftover processes you can stop, external CI checks

The owner's Mac crawled with the window open: the daemon read about 25 GB an hour. 2nd Brain status is recounted only on change or every 30 s instead of on each 4 s poll from three places, the tool-usage query reads an index instead of every row of the week (310 MB to 3.4 MB a call), and project activity, session infos and subscription spend are reused for a short while (#1390). Finished `codex exec` / `claude -p` runs a script started end at once instead of after a day of silence, and live ones fold into one sidebar row per project (#1391). The Resources panel lists each leftover process with its own Stop instead of "Looking at them now" forever: its answer was discarded as stale on a loaded machine (#1392). A failed external check (Cloudflare Pages, Vercel) shows its reason and log link, and Fix CI works from them (#1389). The Teams line on Cost says *Free for up to 5 developers* and opens the plans, since a Teams trial is now a chosen plan with a card (#1393).

### 2026-12-12 — unreleased: runs a script started fold into one row and leave when they finish

The owner's sidebar listed seven identical *Shorten website meta strings* rows under *Running, no tab*: `codex exec` runs a translation script in another repository started, one per language, already finished, yet counted live in the fleet (22). Cause: a `codex exec` run has no process of Caprock's to watch, so only a day of silence ended it. Now the Codex importer ends a run on the read that finds its request ended (`Ingester.endExec`, `rollup.Recorder.EndSession`), the list marks a live `codex exec` or `claude -p` run `script_run` (`daemon.scriptRun`), and the sidebar folds a project's two or more into one row, *7 background runs · caprock-web*, with a spinner while any works and the rows a click away (`lib/scriptRuns.ts`); an ended one goes neither to the list nor to Recently closed. Tests: a finished exec run ends and a running one and a TUI session do not (`internal/codex/exec_test.go`), which sessions are script runs (`internal/daemon/scriptruns_test.go`), the grouping, opening, ending and a waiting run left out in both sidebar modes (`SidebarScriptRuns.test.tsx`), and Recently closed (`recentlyClosed.test.ts`). Other agents' non-interactive runs are not told apart: they write nothing Caprock reads to say so.

### 2026-12-12 — 0.228.0: one developer's machines count once in Teams

Teams contract 1.3: the first `caprock team join` makes a random person code (16 bytes, base64url, no name or email) and the developer's other machines join with it (`--same-as` or the join link's `person=`), so a team server counts developers, not computers (owner-approved rule 4 amendment, ADR-120; #1387). `caprock team` on a computer that has joined no server says where one comes from, free for up to 5 developers (#1385). The README opens with a TL;DR (#1386).

### 2026-12-12 — 0.227.1: the subagents header and a phone chat that stops following

The subagents header in Now shows what the working subagents cost beside their run time, and the session-wide figure only when none works, labelled *this session* (owner, translated: a header of $853.75 beside 22m read as what the running subagent cost; #1380). A phone chat no longer stops following a few hundred pixels short of the bottom when the keyboard eases down while the newest reply grows: useStickToBottom asks whether the visible bottom moved up, not the scroll position alone (#1382).

### 2026-12-11 — 0.227.0: cost per pull request in Caprock Teams, and a steadier phone link

A joined computer tells its Caprock Teams server which merged pull requests and tags on each repository's default branch hold the commits it reported, numbers, hashes and times only, so the server shows cost per pull request and per release (contract 1.2, rule 4 amended; #1378). Cost ends with a quiet *Working in a team?* line after seven days with spend (#1363). The phone's link through the relay comes back in seconds after a blip: the daemon's attempt deadline is 8 s and its backoff caps at 10 s, and a phone that was open retries every 1.5 s for a minute (#1377). Also: a phone starts a session in a new or any folder (#1373); a new agent tab opens last while a new shell opens beside the tab in front (#1372); a plan window that reset since its last reading shows as full (#1374) and the limits bar's ten segments are one width (#1375); Cursor's Muse Ember 1.1 is priced (#1376).

### 2026-12-11 — 0.226.0: a new chat on the phone opens an empty chat screen

From the owner's iPhone (translated: "two New chat buttons, a tiny field; make it like the ChatGPT app"): New chat opens an empty chat screen with the model chip in its bar and the chat's own composer, Save moved under +, and Home lists only active chats with Earlier a tap away (variant A, step 1). A Codex request refused for its model ends the turn at once, says why and offers Switch model; pickers list only the models the sign-in can run (#1366). The microphone stays beside an attachment (#1364); a phone chat has no empty space above its bar and back goes Home (#1365); a used-up limit reads *Back tomorrow 02:00* (#1362).

### 2026-12-10 — 0.225.0: agents on a remote computer for people who do not use a terminal

For a person whose agent runs on a remote Linux computer linked to their laptop (owner, translated: "this could be a whole new layer of customers"): files and folders dropped onto a session there go there (#1352); the Inspector shows a session's MCP servers and connectors with Connect (#1348, #1354); Codex installs there without Node and signs in from the laptop by code (#1353, #1360); Codex can be Claude's helper in a project (#1357). Also: a shorter hand-over card with three keyed buttons (#1347), queued messages under the terminal with Edit and Cancel (#1358, a user's report), a calmer Dashboard row with no NEW marks and Jarvis off it (#1355), a just-joined computer's page no longer racing its key's setup (#1356), and rule 4 naming the tool downloads and dropped files (#1359). Walked on an isolated stand before release.

### 2026-12-10 — Files and folders dropped on a session on another computer (issue #1346)

Built, not yet released. A drop on a session that runs on another computer could only ever give it the laptop's path, which does not exist on that computer — and in the app, read in the code, the drop never reached the remote tab's frame at all: the main window's router found no terminal there and showed *Drop a file onto a terminal*, or typed the path into a local terminal on screen beside it. Now the main window passes a drop over a remote tab's frame into it; the frame's terminal asks this daemon to send the files (`POST /v1/m/{id}/drop`, `internal/api/dropsend.go`), which reads them and sends them through the link in 1 MiB parts to that computer's `/v1/drop` (`drop.go`, on the computer allowlist), into the session's folder under `dropped/`, numbered rather than overwriting; the paths there are typed as a local drop's. A browser's drop sends its bytes the same way from the page (`ui/src/lib/remoteDrop.ts`). Folders keep their structure, links are left out, at most 1 GB and 10,000 files; a pill in the terminal's corner shows progress; a too-old Caprock on either side is named. Tests: the round trip from paths here to files there with numbering, empty files and folders and a link left out, an older computer answering 404 and 403, a failed part cancelling there, the limits, the receiving side's checks and idle sweep (`internal/api/drop_test.go`), the allowlists (`computer_test.go`), and the page's decision — a remote terminal sends and types the paths there, a local one types its own (`ui/src/lib/xtermInput.test.ts`, `remoteDrop.test.ts`). Not verified across a real two-computer link or with a real Finder drag.

### 2026-12-10 — unreleased: a session's MCP servers and connectors, read on the computer it runs on (#1345, groundwork)

`GET /v1/sessions/{id}/mcp` runs `claude mcp list` in the session's folder on its sign-in, on the computer the session runs on (a linked computer's sessions through `/v1/m/{id}/…`), kept a minute per folder and sign-in, concurrent asks sharing one run, cut at 20 s, parsed so an unknown line is a server of unknown kind and state ([03-contracts.md § A session's MCP servers and connectors](03-contracts.md#a-sessions-mcp-servers-and-connectors), which also holds what Claude Code's docs say about connectors and OAuth on a remote computer). The Inspector that shows it, with Connect, is next; its UI is being chosen from variants.

### 2026-12-10 — 0.224.1: one session on the desktop and a phone no longer flickers

A terminal's own answers to the program (Codex asks for the cursor after each resize) claimed the PTY, so a desktop and a phone on one session took its size from each other without end (user bug report on 0.224.0). Those answers no longer claim (#1343).

### 2026-12-10 — 0.224.0: a new computer from one key, Mail as its own app, Pipeline inside the Dashboard

A new computer sets itself up from one join key: the key carries the ticked tools, sign-ins, bypass acceptance and repositories, Windows tools install per user with no administrator prompt, and the main computer drives every step without its page open (#1340, issue #1095, owner). After a first-time user's review (owner, translated: only minimal changes): Caprock Mail leaves Caprock's window for its own, the Jarvis row leaves the sidebar for now, and the Pipeline opens inside the Dashboard tab with *Pin as tab* for the old way (#1341).

### 2026-12-10 — Codex on a linked Linux computer: no Node.js, signed in from the laptop (ADR-108 amended)

Built, not yet released. Codex's Install on Linux (and on a Mac with no npm) is `caprock setup install codex`: OpenAI's standalone package from the latest github.com/openai/codex release, SHA-256 checked against the release's `codex-package_SHA256SUMS`, unpacked into `~/.local/share/caprock/codex`, `~/.local/bin/codex` linked to it, no root (`internal/userinstall/codex.go`, `agentcat.CodexInstall`). Codex's sign-in run from the laptop is `codex login --device-auth || codex login`; the code and page are read off the screen and shown on the laptop like the GitHub CLI's, with a `note` when it fell back (`internal/api/setuprun.go`, `subs.CodexDeviceLogin`, `RemoteSetup.tsx`). Tests: the target per OS and processor, the install from a fake release with checksum, path and link refusals, the PATH hint (`internal/userinstall`), the install command per OS (`internal/agentcat`), the device-auth transcript, the old-Codex and sign-in-off fallbacks (`internal/api/setuprun_test.go`), the code on the laptop (`RemoteSetup.test.tsx`). Not verified: a real download and run of the package on a Linux server, and a real device-code sign-in. CLAUDE.md rule 4 does not name the Codex download yet.

### 2026-12-10 — A new computer set up from one key (#1095, variant A; ADR-108, ADR-041, ADR-113 amended)

Built, not yet released. The owner picked variant A of the mockup, "one command does everything": on the main computer Add a computer ticks what the new one needs (tools for that user only, the Git and GitHub sign-ins, the bypass warning on an explicit *I accept*, repositories), the key carries that plan (kept with its hash on the issuer, told to the new computer over the rendezvous, never in the key string), and after the join the issuer's daemon drives every step there through the link and posts its progress, which `caprock join` prints line by line and the computer's page shows live (`internal/joinplan`, `internal/api/joinsetup.go`). Windows installs no longer ask for an administrator: Git and Python through winget's `--scope user`, Node.js and the GitHub CLI through `caprock setup install` from their makers' portable archives, SHA-256 checked, into `%LOCALAPPDATA%\Programs` and the user PATH (`internal/userinstall`, `userenv.AddUserPath`). Tests: the plan and its steps, the bypass tick required (`internal/joinplan`, `internal/api/joinsetup_test.go`), the per-user install from a fake vendor with checksum and zip-slip refusals, the user-PATH edit (`internal/userinstall`, `internal/userenv`), the per-user commands (`internal/readiness`), `caprock join`'s printing, and the two-daemon smoke join with a planned key (bypass accepted, an unreachable clone failed and said in one line). Not verified on a real Windows PC: winget's per-user Git and Python without a prompt, the portable tools running from `%LOCALAPPDATA%\Programs`, Explorer-started terminals seeing the new PATH, and the one PowerShell line reaching `%LOCALAPPDATA%\Caprock\caprock.exe` while the app starts.

### 2026-12-10 — 0.223.0: status signs in the sidebar, a shell tab folded to its icon

A sidebar row shows its state as a 14px sign instead of a word — a spinning ring working, a check done, a grey point idle, an amber ! needs you, a red × failed — so session titles get about 50px back (#1338, owner). A shell's tab is folded to its `>_` icon with only its name or what runs in it beside it, its × on the tab in front only (#1336, owner). A shell, file or page row no longer wears the default subscription's colour stripe (#1337, owner).

### 2026-12-09 — 0.222.1: lighter when idle, a used-up limit says when it comes back, strip cards open where clicked

A used-up limit window reads *Used up · back <reset>* instead of a runs-out time already passed (#1331, owner). From a read-only performance audit: live-session reads use a partial index instead of scanning every session ever stored, the idle check takes the write lock only when a session is due, the pull-request tracker no longer sums project activity every 15 s, the Hermes, OpenCode and Codex readers skip a pass when the other tool's store has not moved, and the Talks outbox sleeps until its next retry (#1332); the session page, the phone's lists and the cost page refetch at most every 2 s, the session timeline keeps live rows and earlier pages across a refetch, unchanged answers are not rewritten to local storage, finished shared requests are freed, and seven timers pause while the window is hidden (#1333). Every card the status strip opens appears above the item clicked, and the free-up panel fits its card (#1334, owner). Docs: a milestone page and a pace chart in the README (#1329, #1330).

### 2026-12-08 — 0.222.0: hand-overs on the user's behalf, `caprock new` with a phone link, open on start, the sessions-here pill

Hand-overs: a session passes another a task on the user's behalf that cannot be forged, approved on the paired phone or with one click on the computer, with standing *Always allow* rules (ADR-127, #1324, #1327); `tell_session` bodies arrive quoted. `caprock new` starts a session from the command line and prints a link that opens it on the phone (ADR-126, #1323); `open_tab` on `POST /v1/agents` and `caprock new --open` open it as a background tab, deferred until the app is open (#1326). The neighbours line on the right gave way to a small *N here* pill after the folder, its menu listing what each one does and where they overlap (#1322, owner). Every release's notes end with one fixed line about Caprock for Teams (#1318).

### 2026-12-08 — Hand-overs approved on the computer too, and standing rules (ADR-127 amended)

Built, not yet released. The owner (translated): "approving on the phone every time is inconvenient, bro." The computer's card now approves with one click, accepted only from the dashboard's browser-shaped same-origin request (no device or bearer token, nothing forwarded); *Always allow A → B* or *anything in a repository* on the card sets a standing rule (migration 0111, keyed by repository root and session name), listed with Remove in Settings → Sessions in one repository; a phone's signature covers the rule it sets. `verify_assignment` reports `approved_via`: `phone`, `computer`, `trust` or `rule`. The ADR names the accepted risk: an agent that runs shell commands could fake the browser marks and approve; T1 (text and MCP only) still cannot. Tests: browser-shaped approval accepted and every non-browser shape refused, a rule from the MCP shape refused (`internal/api/handovers_test.go`); computer approval, its trust, rule delivery, removal, a phone's unsigned rule refused (`internal/daemon/handovers_test.go`); the card's buttons and the Settings list (vitest). Not verified by hand: a click in the desktop app's webview (its `Sec-Fetch-Site` on WebKitGTK and WebView2).

### 2026-12-08 — Hand-overs: a task passed on the user's behalf, approved on the phone (ADR-127)

Built, not yet released. The owner asked for a way for one session to give another a task on his behalf that the receiver can trust, and that cannot be forged; the receiver of a `tell_session` "on the owner's behalf" had rightly treated it as a note. `hand_over` (MCP) stores a pending hand-over (migration 0110); a card on the computer and the paired phone shows the task, the asker's reason and the owner's own latest prompt to the asker; the phone approves with an Ed25519 key it makes and keeps, and only from its own transport (network, or the relay's in-process mark), never loopback; the task is then typed into the receiver (a session Caprock started) as the owner's message, numbered, and `verify_assignment` confirms the number. An hour's trust for one pair is part of the signed text. `tell_session` bodies now arrive quoted line by line, closing with the rule that only a verified hand-over carries the owner's authority. Tests: forgery attempts in `internal/api/handovers_test.go` (runtime token, a stolen device token with `Via`, a forged relay mark, the computer's own LAN address, a viewer, another computer — all refused), signature and key pinning in `internal/daemon/handovers_test.go`, a Go/TypeScript known-answer vector for the signed text. Not built: approving in the desktop app with Touch ID (the ADR's next step). Not verified by hand: an approval from a real phone over the relay.

### 2026-12-08 — 0.221.2: Recently closed keeps every closed conversation, More… only what was hidden, the move question fits

Recently closed now lists an agent conversation however it went while the window was open — hidden from a row with no tab, stopped, `/exit`, a crash or a kill elsewhere, the idle end — not only a closed tab; the owner lost a session he hid from a row with no tab (#1320). More… at the end of the sidebar holds only the projects and rows hidden by hand, and is gone when nothing is; other projects are a ⌘K or History away (#1320, owner). Picking another subscription from the session's name no longer squeezes the inspector into half its width while it asks to move: the question carried `col-span-2` into a one-column grid (#1319, owner).

### 2026-12-08 — 0.221.1: Claude's own pid on Windows, leaving a team on Windows, GPT-5.6 Sol's price, no pumpkins out of season

On Windows, Claude Code runs hooks through Git Bash, so the pid the shim reported was a short-lived bash: the session was ended while still running and the MCP server's `whoami` matched nothing. The daemon now climbs past the shells to the agent (#1314, refs #1299, reported by the Ops session); `caprock hooks status` no longer says the shim is missing on installs without a separate `caprock-hook`. Removing or rewriting `team.json` on Windows waits out a reader's open handle, which had failed `caprock team leave` and a CI test (#1313). Pricing `2026-12-08.1`: GPT-5.6 Sol's promotion ends on 2026-11-30 (OQ-28 closed), MiniMax M4 and Cursor's Muse Spark 1.3 priced (#1315). Outside October the face menu no longer shows the Pumpkins tab because a session wears one, only for a pumpkin default (#1317, owner); and an unsubscribe mail's Sent copy no longer makes the list's address a contact on sync, found as a flaky `TestUnsubscribeFlow` (#1317).

### 2026-12-07 — 0.221.0: answer an agent's question from the chat, a holiday table, module documents for agents, calmer tabs

An agent's question with options is answered from its card in the session's chat, on the phone as on the Mac (#1306). A Holiday table set of New Year's Eve faces; the pumpkins are offered in October only (#1307). A shell's tab shows a faint `>_`; ⌘T and ⇧⌘N open next to the tab in front, and closing a tab returns to the one before it (#1308, owner). The MCP tools `module_docs` and `module_doc` read the store collections a module names in its `module.json` (#1309, asked by the Ops session). On macOS and Linux, switching back to the window is no longer taken for a notification click, which had jumped to another session (#1310); a mouse's Back and Forward buttons do nothing in the desktop app (#1311, owner).

### 2026-12-07 — 0.220.0: message the developer, a Teams line in the monthly report, a simpler ready server offer

Send feedback became *Message the developer* (#1293, #1294): *Message Dima* by default, through the support route with an optional email or Telegram name, or a GitHub issue as before. The first weekly report of a month ends with one line about Caprock for Teams (#1292). The ready server banner no longer waits for no computer to be linked, and its Settings switch is gone (#1297, owner); the plan menu opens above when there is no room below, and the folded Context line while compacting stays inside the panel. The macOS app build no longer races on `capabilities.json` between its two architectures (#1295).

### 2026-12-06 — 0.219.1: the import card greets only a new install

A hotfix (#1290): 0.219.0 showed *Found Orca, Claude Code, Codex…: N sessions are already here* to every install that updated, over the work of people already using Caprock. It now greets only a new install's first open (the daemon had kept no answer to any card or question) or an app with no session at all.

### 2026-12-06 — 0.219.0: a startup screen with the mark alive, and instant session switching on the phone

The app's startup screen (#1287): Caprock's mark large, the C drawing itself and the green dot beating, *Caprock* in big type, the current step and three stage bars, sized to the window. On the phone, the last ten conversations left keep following the live link, so going back to one shows it at once and asks nothing for it (back to a session: 4 requests and 308 KB before, 3 and 1 KB after, by `SessionSwitchCost.test.tsx`); not yet measured on a real phone through the relay.

### 2026-12-06 — 0.218.1: plan limits never jump up on their own, and every percent names its window

A hotfix (#1285). With several Claude Code sessions on one subscription an idle one's older, lower figure replaced the current one, so what is left rose with no reset; within a window the used percent now only grows. The folded line, the tiles and the account switch name the window (*5h left*, *week left*), so the move from the 5-hour figure to the weekly one when the 5-hour window reopens is visible.

### 2026-12-05 — 0.218.0: Codex and OpenCode on the OpenRouter key (ADR-125); projects from Orca and the Codex app

The OpenRouter key saved for Claude Code also starts Codex and OpenCode:
*OpenRouter* in New agent's Subscription picker for both. Codex gets a model
provider for the run with `-c` (OpenRouter's Responses API, the key read from
`OPENROUTER_API_KEY`); OpenCode its built-in openrouter provider with the key
referenced as `{env:OPENROUTER_API_KEY}` in `OPENCODE_CONFIG_CONTENT`. Both
start on Claude (`anthropic/claude-opus-5.5`, or the launcher's Claude pick).
Checked with a real key on 2026-12-05 on `anthropic/claude-haiku-5.5`: codex-cli
0.163.0 and OpenCode 1.15.10 each answered and ran a shell command; a key
in the user's own `opencode.json` would win over the variable alone, so the
reference is needed. OpenCode's own cost is not kept on OpenRouter: Claude
turns are priced from the table, others unpriced. Not done: OpenCode 2 not
run on it; Codex has no in-session way to another OpenRouter model; the
billed figure (OQ-38, what it would take is written there).

### 2026-12-05 — 0.217.0: sessions from other apps, on the first open and in Settings; the team question in the Teams window and for a heavy week

Built: `internal/otherapps` scans, read-only, for the sessions Caprock already holds from other agent tools — Orca (its state file's tabs, live panes and the worktrees it created), the Claude and Codex apps (the marker at the top of their agent's transcript; Codex's thread list), T3 Code (its v2 store), Claude Code, Codex, OpenCode, Cursor, Gemini CLI — and detects Conductor and cmux. Orca's, the Codex app's and T3 Code's names are carried into Caprock once (`other_app_names`, migration 0109); their pins, archive and Orca's workspaces show on the card and in Settings; *Open what was open in Orca* resumes the set of tabs; Codex threads whose files are gone are readable as history (`GET /v1/other-apps/codex-history/{id}`). `GET /v1/other-apps`; the first open's card and Settings → Sessions from other apps, with Continue (a copy when still running elsewhere) and a switch per tool (`other_apps_off`). Not built: Conductor's store, a live-chat check of T3 Code, settings carried from other tools ([28-other-apps.md § Not built yet](28-other-apps.md#not-built-yet)).

### 2026-12-04 — 0.216.1: the release commit starts no macOS jobs

A CI-only patch (#1278): the release commit's push to master skips the four macOS legs, so the tag's macOS app build gets a runner at once. This release is the first one to exercise it.

### 2026-12-04 — 0.216.0: how did you find Caprock, send it to a colleague, the year card, OpenRouter, sessions that message across repositories

A minor release. A first-run question asks how the user found Caprock, one
answer and no email (#1180); Settings and the share sheet send Caprock to a
colleague (#1179); the share card is offered at a moment of pride, and the
2026 year card is in Share from 15 December (#1178, part); the team question
comes after an invite and at weekly use (#1269); one bottom strip a day, and
opening Mail starts no pause. Claude Code on OpenRouter (below, #1270).
`tell_session` reaches a session in another repository on the same computer
(#1268). The iPhone app opens on iOS 15: no regex lookbehind (#1274). The
Pipeline panel shows how long CI ran next to a merged PR's cost and a
release's (#1275). CI: e2e system libraries from cached `.deb` files (#1265),
the universal macOS app's two architectures compiled at once (#1271).

### 2026-12-04 — 0.216.0 part: Claude Code on OpenRouter (ADR-124)

OpenRouter joins DeepSeek and Kimi as a provider on the user's own key
(`dev.caprock.openrouter`): Settings → Subscriptions block, a limit-strip and
automatic continue-on target, New chat, the secret share. Claude Code starts
on Claude (Opus 5.5 with no model named, measured with a real key on
2026-12-04); other models come from `/model` through Claude Code's gateway
discovery, with no Caprock-side list. OpenRouter's dotted Claude ids are
priced from the Claude rows (table `2026-12-04.1`, `:batch` excluded); other
models stay unpriced and are counted in the seven-day line (*+ N unpriced
turns*). The status line hides Claude Code's own cost guess off Claude and
on OpenRouter. Not done: OpenRouter's billed figure for unpriced turns
(OQ-38), the key for Codex or OpenCode, the key's limit and spend.

### 2026-12-04 — 0.215.0: a plan limits bar that shows the part of a segment

A minor release. The plan limits bar fills its last segment to its share:
36% left shows three whole segments and six tenths of the fourth, in the same
calm, amber or red, instead of four whole ones (#1263, closes #1262). CI
behind it: macOS legs run on pull requests only for macOS code, e2e retries
once and lists what passed only on retry, a release whose macOS build lost its
runner is rerun (#1260); the patched wry and tao stay in the Rust cache, so
app builds stop rebuilding Tauri (#1261).

### 2026-12-03 — 0.214.0: a pace line that says whether the limit lasts, a shorter New agent, a tab that closes when its session ends elsewhere

A minor release. The plan limits' pace line says what the pace so far means
(*~20% to spare*, *Just enough until the reset*, *Runs out Sat ~13:00*), the
measured figures in its tooltip; the bars lose the time tick and turn amber
or red only when the limit runs out before its reset; other subscriptions'
tiles say *41% left* with the same line. New agent is shorter with the same
fields, the instructions one box under *What the agent reads first*. The
neighbours line reads *Sessions here: …* and closes with ×. A rename reaches
the session and its neighbours at once (#1254). People who commit with others
are asked once what their team needs (#1252). Confirm stays where Fix CI
was; the memory card no longer scrolls sideways on Windows. A session ended
on the phone or in another window closes its desktop tab (`ExitReport.stopped`,
in memory only); the watch asks `GET /v1/agents/{id}/exit?quiet=1`, 204 with
no report. CI: e2e built once and run in four shards balanced by time,
vitest in vmThreads, Windows Go tests split three ways, release PRs skip code
CI.

### 2026-12-03 — unreleased: sessions in one repository see and message each other across subscriptions (ADR-123)

Claude Code's own peer messaging stops at its config directory, and each
subscription is its own. Now every live session in a checkout is told, at
SessionStart and at a prompt whose neighbours changed, who else works there
(name, agent, subscription, branch, latest typed prompt, files edited in 30
minutes; at most 1,500 bytes, 583 for one neighbour in the tests); a write to
a file a neighbour edited in the last 10 minutes brings one warning at
PreToolUse; the MCP server gains `neighbours`, `tell_session` and `inbox`,
messages handed over once at the recipient's next prompt or main-thread
PostToolUse, or typed in through the queue when Caprock started it and it
sits at its prompt (`internal/daemon/neighbours.go`, migration 0108). The
shim prints a tool hook's JSON answer on the budget it already had. The
inspector names a session's neighbours; the chat shows each message as a
quiet line; Settings → *Sessions in one repository*. Tested in go test
(two subscriptions in one repository, dedupe by hash, delivery once at a
prompt and after a tool call and never to a subagent, wake only of a session
Caprock started, warning throttle, switch off, expiry), vitest and one
Playwright spec over the stand's daemon with hook-only sessions. **Open: the
PreToolUse and PostToolUse replies are not yet checked against a real
`claude`** — one session told by another, then ask it to quote the message.

### 2026-12-03 — 0.213.0: project instructions that keep themselves current, sessions on different subscriptions that see each other, a plain pace line

A minor release. Project instructions get *Draft* / *Update*: one read with
2nd Brain's reader writes short project-specific instructions from the
project's decisions, shown for review with a diff, the why of each change
and the reported cost, saved only on Save; *Suggest updates after new
decisions* drafts one at most once a day after a session added a decision
(ADR-122). Sessions in one checkout see and message each other across
subscriptions through Caprock's hooks and MCP (`neighbours`,
`tell_session`, `inbox`), with a warning before editing a file a neighbour
just edited (ADR-123). The plan limits' pace line reads *On track: 20% used,
80% of the week gone* / *Using fast: …*, truncating instead of widening a
narrowed inspector. A prune test that waited 50 ms now waits for the prune.

### 2026-12-03 — 0.212.0: Plan limits says what is left, moves that keep the session's mode and ask before stopping work, a phone that says why

A minor release. The inspector's Plan limits shows the tighter window's
percent left big, with a tick at the share of time still to run and an
Ahead/Behind line; it folds per session, and Ultra has no 5-hour line. A
move to another subscription estimates the first reply's uncached cost,
warns what background work stops, and keeps the session's name, effort and
own permission mode (Resume and relay too); the automatic move at a limit
holds a session with background work and asks Move now or Wait. Fix CI says
where its message went, with a queued mark on the session. The Next release
list reads newest first. On the phone a session opens on its header and
message skeletons, and an unreachable computer is named with when it was
last seen. Two flaky tests (release burst position, recall lint) fixed.

### 2026-12-02 — 0.211.0: a colour per subscription, Plan limits led by the session's own, faster phone switching

A minor release. Each subscription has its own colour: a stripe on sidebar
session rows when more than one is in use, a dot wherever it is named. The
inspector's Plan limits leads with the session's own subscription and a plan
button (Pro to Team Premium, saved as Settings → Plan saves it), the others
on one quiet line, nothing growing on hover. The move menu lists sign-ins by
provider with each agent's icon, under a visible outlined button. On the
phone a session opens in one round trip (a light `?light=1` detail beside the
chat page), reopens from kept chats with none, and the top of Continue is
prefetched; the *Needs you* card names a session as its Continue row does.
`caprock team join` names `--ca-file` when a server's certificate is not
trusted. Two flaky tests (talks notice, rollup backfill on a busy BEGIN)
fixed at the cause.

### 2026-12-02 — 0.210.0: Team plan seats, the plan Claude Code reports, a right-panel layout per session

A minor release. The plan picker has the Team plan's two seats, Team
Standard and Team Premium, and Settings → Plan offers the plan Claude Code
reports for a sign-in (*Claude Code reports: Team Premium — use it?*), set
only on Use. The right panel keeps its block order, folds and CI view per
session, shown at once on a switch, with Reset layout and Make default; its
width and ⌘I stay global. CI: master's ci runs that GitHub never gave a
macOS runner are re-run by `rerun-no-runner.yml`, at most twice. The plugin
version, left at 0.208.0 by the 0.209.0 release commit, is current again.

### 2026-12-01 — the Team plan's two seats (next release)

The plan picker's single *Team seat* ($25) is two presets, *Team Standard*
($25 a month, $20 billed annually) and *Team Premium* ($125, $100 annually),
from claude.com/pricing and the help centre, read 2026-12-01; Claude Code is
in both. A *Team seat* at $25 stored before reads back as *Team Standard*.
The plan question under a hero cost has a fifth choice, *Team*, that opens
the two seats; Plan limits' heading names a Team plan (*Claude Team
Premium*); Settings search finds Plan by *team* and *seat*. A Team seat's
status line sends `five_hour` and `seven_day` (measured 2026-12-01). The
weekly allowance of either seat is unpublished, so no multiple is shown
(`OQ-37`).

The plan Claude Code names is suggested, never set: `internal/subs` reads
`organizationType`, `seatTier` and `planDisplayName` from a sign-in's
`.claude.json` beside the e-mail (`claude_team` + `team_tier_1` is Team
Premium, `team_standard` Team Standard, `claude_max` its display name such
as Ultra; anything else nothing), `GET /v1/subscriptions` carries it as the
optional `suggested_plan`, and Settings → Plan offers *Claude Code reports:
Team Premium — use it?* with Use and Dismiss. Tests: the mapping table, the
file read, the API key's presence and absence, the daemon list, the UI
component, and an e2e on the stand with a fake Team profile.

### 2026-12-01 — 0.209.0: move a conversation to another subscription, 2nd Brain conflicts, Caprock Teams, Codex workers

A minor release. The inspector names the session's subscription beside its
name and moves the same conversation, with its full history, to another
Claude Code sign-in from there or from a Plan limits row (Codex from a
summary); voice, language and other personal settings follow you to every
added sign-in, which fixes hold-Space dictation there. 2nd Brain reads only
the last 14 days by default, catches decisions that contradict each other,
and settles them with Keep A, Keep B or a drafted new rule, checking older
decisions when they are used. Caprock Teams joins a computer to a team's own
server. Codex exec workers a session drives show in Now's subagent tree.
The plan limits moved to the right panel, one line per subscription. Fix
beside *master failed*, Fix CI and Resolve conflict ask the session in front
and show the message in its chat. The phone keeps a message sent mid-turn
in the chat and dictation on the iPhone learns your words. Also: distinct
tab colours, ⌥⌘← → through every tab, keys on the close-agent question, the
version as its own status-strip segment, the quick-reply row removed.
CI: one golden file per query plan, macOS legs only on PRs that touch macOS
code with a `ci verdict` check, and the recurring flaky tests fixed at the
root (CLAUDE.md rule 13).

### 2026-12-01 — 0.208.0: outcome cards in Talks, Fix beside master failed, a calmer sidebar and status bar

A minor release. A Talk can end in an outcome card — the decision, open
points, who does what and the sources — agreed only when both sides accept
the same version, with Copy for Slack and Keep in 2nd Brain. Sessions on an
added Claude Code subscription get the `caprock` MCP server. Beside *master
failed* the Release section offers Fix (an agent on a new branch, never the
default branch) or Re-run when GitHub gave a job no machine; its notes fold
behind one row and its checks are drawn as one square per job. The sidebar's
2nd Brain card is the graph and one number, private modules are buttons
beside Settings, and the status bar's load figures are labelled groups at
the right. Fixed: an answered permission dialog coming back after a restart,
the plan's week reset wording, Gemini 4 Neon pricing, and `caprock join`
with text that is not a key.

### 2026-11-30 — 0.207.0: 2nd Brain Cloud, ready server recommendations, a phone for a linked computer

A minor release. 2nd Brain Cloud, the paid cloud service ($4 a month or
$36 a year), keeps 30 days of daily copies of 2nd Brain and syncs it between
the user's computers, encrypted on the machine under a recovery key that
never leaves it; caprock.dev keeps only ciphertext and checks a paid
subscription by a token's hash, keeps the copies at least 30 and at most 90
days after a subscription ends, and Delete from the cloud removes every copy
(ADR-119). Get a ready server recommends a size from this Mac's last week,
and an overloaded Mac gets a banner whose *Details and price…* opens a short
dialog (ADR-114). A phone can be paired with a linked computer from that
computer's page. An answered permission card no longer flashes back, a
dialog with no hook gets its card from the screen, a computer's sessions fold
in the sidebar, and the 2nd Brain card, the resources panel and the settings
menu read without cut words.

### 2026-11-29 — 0.206.1: the phone chat follows a long reply, limits land on Claude

A patch release. The chat follows a long reply to its last line again: in
the iOS app the chat's height eases as the keyboard rises, a late scroll event
read that as the reader leaving the bottom, and every later reply stayed below
the screen; now only a scroll that moved up leaves it, and a row growing by
layout alone is followed. Every tap on the plan limits lands on Plan limits
with Claude's figures in view, not only the first one.

### 2026-11-29 — 0.206.0: 2nd Brain in every agent and on every computer, yearly servers

A minor release. 2nd Brain reaches every agent through its own CLI's
mechanism, whatever the model, and one 2nd Brain is shared across the user's
own linked computers. Older memories get their names filled in at night, and
Caprock records whether an agent used what 2nd Brain brought. A copy of 2nd
Brain can be written into an Obsidian vault, one way, into its own folder.
Caprock's integration surface is now a versioned contract (ADR-116). A ready
server can be paid yearly, two months free. Resolve conflict on the CI board
asks the session it belongs to, as Fix CI does, and "agent fixing…" goes with
that session.

### 2026-11-29 — unreleased: one 2nd Brain across the user's computers (ADR-118)

The computer that linked the others is the brain's home; every 3 minutes
it posts `POST /v1/brain/sync` to each computer it links through the
existing link, sending its changes and taking theirs (`internal/brainsync`).
Every node has a `uid`; `brain_changes` (triggers, migration 0102) is the
ordered log and the queue; each side keeps the other's cursor in
`brain_sync_peers`. Readers answer recall, the handoff and the MCP tools
from their own copy (the tools add `brain_home`, offline after 10 min).
Settings → Computers → *One 2nd Brain across my computers* (on); the 2nd
Brain screen's *Home: …* / *Also learning from: …* line. Proven by unit
tests (fake link, offline queue, lost answer, recall under 150 ms during a
1,200-memory round) and by the two-daemon smoke through a relay.

**Open:** not run between two real computers; an unlink does not carry;
the relay cost of a round every 3 minutes is an estimate until the
`traffic` counters are read on a real pair.

### 2026-11-29 — unreleased: 2nd Brain reaches every agent (ADR-115)

Each agent Caprock starts gets the 2nd Brain preamble and the `caprock` MCP
server through its own documented per-launch mechanism: Claude Code
`--mcp-config`, Codex `-c mcp_servers.caprock…`, Gemini CLI a system
settings file of Caprock's own (with SessionStart and BeforeAgent hooks,
so Gemini also gets prompt recall), OpenCode `OPENCODE_CONFIG_CONTENT`
(preamble as an instructions file), Hermes `HERMES_EPHEMERAL_SYSTEM_PROMPT`
(which also carries a project's instructions now), Grok `--rules`, Cursor
its `sessionStart` hook's `additional_context` once its hooks are on.
Connect also covers Gemini CLI, Grok Build and Cursor (`~/.cursor/mcp.json`,
merged). The chat composer does not add memories to typed text (ADR-115
says why). Codex, OpenCode, Grok, Hermes and Cursor get no per-prompt
recall: no documented per-launch hook that can add context.

**Open:** every new reply shape and flag was built from the CLIs' docs
(read 2026-11-29) and tested against fakes; none was run against a real
`claude --mcp-config`, Codex `-c mcp_servers`, Gemini CLI hooks, OpenCode 1
or 2 inline config, Hermes's ephemeral prompt or Cursor's sessionStart
answer. Cursor and Grok also read Claude Code's `~/.claude/settings.json`
hooks; how Caprock's Claude Code shim behaves inside them is not measured.

### 2026-11-29 — unreleased: names backfill for older memories; whether agents used what 2nd Brain brought

The names backfill (ADR-112, amended): the memories up to the newest at
migration 0100 with no `mentions` edge are sent 40 at a time for the
entities they name (`internal/brain/names.go`, `store/brainnames.go`),
kept and merged as a read's, with `brain_runs` rows `caprock:names` as
its cursor; only in a wake with no session waiting, after the re-tag,
01:00–06:00 local, no session active for 10 minutes, and with room left
under the limit above the reads' busiest day of the week. Status
`names`, switch `names_on` (Settings → *Find names in older memories*).
Use (ADR-111, amended): handoff memories are `brain_injections` rows of
kind `handoff`; every row is judged after its turn
(`store.JudgeBrainInjections`: `get_memory` id, `search_memories` name or
keyword, quoted answer; nothing the user typed counts); status `use`
counts the week and, per agent, sessions that called Caprock's tools; the
tokens card has one line for it. Tested in go test with fixtures and a
fake reader, vitest for the lines. **Open:** not run against a real reader
or a real brain, so the tokens per batch are the ADR's estimate and the
quoted signal's precision is unmeasured.

### 2026-11-29 — 0.205.0: a linked computer sets itself up; a ready server joins by itself

A minor release. A linked computer's page runs its installs by itself and
brings this Mac's Git name and email and GitHub and GitLab CLI sign-ins over
the end-to-end link, on by default in Settings → Computers and removable there
(ADR-113); the server script adds the GitHub and GitLab CLIs; agent sign-ins
and the bypass consent are the only clicks left. And a ready server
(ADR-114):
Settings → Computers → Add a computer → **Get a ready server** (24 GB $39,
48 GB $59 a month): the daemon makes an order and a 24-hour key kept across
restarts, registers the order and its setup script with caprock.dev, and
opens Stripe; the site's webhook creates the Contabo server with that script
as its user data and deletes it after the create; the laptop shows the
order's progress until the server joins, then it is an ordinary computer
with *stops on <date>* once cancelled. The blank server by email stays only
for a payment without an order. Built and tested end to end against
stand-ins (smoke test with a daemon restart); the site's `SERVERS_ENABLED`
is off, and Contabo's handling of the user data and a real order are not
yet seen. Site half: caprock-web `feat/ready-server-invisible`.

### 2026-11-29 — 0.204.0: one agent sees the fleet, Mail unsubscribes, recall on names only

A minor release. Five read-only MCP tools let one agent see every session
across projects: whoami, fleet, project_state, limits and session_plan.
Caprock Mail offers Unsubscribe on a mailing list's letter, one-click where
the sender supports it, only on the user's click and after an in-page confirm.
Prompt recall fires on names only and never on text the harness injected, and
drops a memory far weaker than the best. The sidebar's weekly-limit bar lands
on open Plan limits; a linked computer's Set up list folds its done steps; a
session idle after its subagent reads "done". A session resumed under its own
id the moment its previous run ended no longer reads as exited, and a Red Hat
server's setup no longer stops when Cisco's openh264 mirror is down.

### 2026-11-28 — 0.203.0: Second Brain reaches every session

A minor release. Every Claude Code session now starts with a short note that it
runs in Caprock and that 2nd Brain is one memory across every project, to be
searched before a name is called unknown; Codex and Grok launches get the same
note, and the MCP instructions and tool descriptions say when to search. A
prompt that names something 2nd Brain knows brings up to three matching
memories from any project, inside a 400 ms budget and silent past it (ADR-111,
switch in Settings). Search says when it found only near spellings, an unknown
project is an error, and cost says when part of it is unpriced. 2nd Brain keeps
people, products and companies with their spellings (ADR-112), reads a pasted
document up to 12,000 characters, links a read to other projects' memories, and
finds a Latin keyword from a Cyrillic query. The MCP tools are a guarded
contract: they change by addition only.

### 2026-11-28 — unreleased: 2nd Brain remembers names, keeps long pastes, finds Cyrillic queries (ADR-112)

Stacked on prompt recall. A read's answer gains `entities` (name, type,
aliases, what, memories), stored as person or topic nodes — or the project
node of that name — with `entity_type` and aliases as keywords, linked by
the new edge `mentions` (migration 0099, `internal/store/brainentities.go`,
`brain.keepEntities`); kept even from a read with no memory, behind a short
stop-list of tools and roles. Prompt recall triggers on aliases. A prompt is
clipped at 12,000 characters, a read keeps up to 15 memories, keywords carry
proper names as written and in Latin letters. A chunk naming a known entity
is shown up to 12 of other projects' memories about it, linkable by id
(`store.BrainCrossFor`). Search looks for a Cyrillic word's Latin forms and
the search column carries them (fold version 2, `braintranslit.go`). Tested
in go test with fixtures (an alias merges, a Cyrillic query finds Latin
keywords, a read is shown another project's memory, a malformed entity
costs nothing). **Open:** not tried with a real reader, so entity quality
and the per-read tokens are unmeasured (ADR-112 gives an estimate); no
backfill of entities from existing memories; the screens do not show
`entity_type` yet.

### 2026-11-28 — unreleased: a prompt that names something 2nd Brain knows brings it (ADR-111)

Stacked on the preamble above. Claude Code's `UserPromptSubmit` now waits
for an answer (shim budget 400ms, daemon deadline 150ms): a prompt naming,
whole, a rare memory keyword, project, or linked person or topic (at most 25
memories carry it) gets up to three of those memories as
`additionalContext`, one per source session, another project's first, in
600 runes, each memory and name once per session and at most 8 prompts a
session (`internal/store/brainrecall.go`, `internal/daemon/recall.go`). The
vocabulary is held in the daemon and rebuilt on `brain` frames. Every
injection is a `brain_injections` row (migration 0098), counted in the 2nd
Brain status's `handoff`; the handoff holdout's held-back group gets none;
Settings → Memory between sessions → *Bring matching memories into my
prompts* (on by default). Tested with fixtures in go test (a caprock prompt
naming LuxRea gets app-onboard-1's findings; "Werk" and "work" get nothing;
once per session across a restart; a slow daemon is silence inside the
budget). **Open: the reply's shape is not yet checked against a real
`claude`** — one `UserPromptSubmit` in a live session naming a known
memory, then confirm the model saw the text (ask it to quote the header).

### 2026-11-28 — unreleased: every session knows 2nd Brain and trusts its search (ADR-063, ADR-078 amended)

An agent answered "never heard of" a product 2nd Brain held from another
project, and a search for "Werk" returned 180 near spellings of "work" that
read as hits. Every new Claude Code session now opens with
`store.BrainPreamble` (one shared memory, search it first, the tool names),
also with no history, in the holdout's held-back group and alone after
`/clear` and compaction (`internal/daemon/handoff.go`); Codex and Grok get it
after the project's instructions (`internal/agents/agents.go`). The MCP
server's instructions are that rule and each tool says when to call it;
the graph read's search gained `matched` per memory and `term_hits` per word
(`internal/store/brainsearch.go`), which `search_memories` carries as
`match`, `matched_words`, `term_matches` and a hint for a word with no exact
match; an unknown project is an error naming the known ones; `cost` carries
`pricing_version` and `partial`. `internal/mcp/testdata/contract.json` and
`TestMCPContract` hold the tools to additive change. Tested in go test
against the in-memory store and the daemon's API; not yet tried with a real
`claude`, `codex` or `grok`, so whether the agents follow the preamble is not
measured.

### 2026-11-28 — 0.202.0: Talks, a server that is Caprock-native, a remote tab like a local one

A minor release. Talks (ADR-110): two people link their Caprocks with one
invite, and their agents talk toward a one-line goal, grounded in each side's
Second Brain; every message passes the never-share check and redaction, a hit
is held for Send, Edit or Drop, caps stop a Talk at 12 messages or $5 a side,
and What left this machine lists every word sent. A new server (ADR-109) is set
up from blank by one script on the Debian family (Kali included) and the Red Hat
family, checked on eight images: its own locked user, firewall, automatic
updates, verified release, joined with a single-use key; "I already have a
server" types the user's own ssh command into a terminal tab and holds no
password. A linked computer's tab is the local tab, its touch keys only on a
phone. The phone can send a red CI to Fix. Off macOS the sidebar's keys fit, the
shared Ctrl+Shift written once. Done there keeps a setup mark again; cache
savings use each model's own rates; /v1/premium is the licence only.

### 2026-11-27 — 0.201.0: free for one person, a join key for a new computer

A minor release. Caprock no longer sells anything to one person: subscriptions
(any number), custom agents, talking back from Telegram, Second Brain, the daily
spend cap, the plan-window pause, the weekly report, Ask Gemini and the tool
drill-down are all free, with no licence key; the team tier is the only paid
product (ADR-022 amended). A new computer joins with one single-use key from
`caprock machines key` and `caprock join <key>` (ADR-108). A dropped PDF or
other file shows as a chip, not its path. Recently closed lists every closed
tab, newest close first, and a reopened tab goes back to the place it closed
from. On the phone, a session waiting on background work reads as working, not
done. A join-key race and a slow-test flake are fixed at their cause.

### 2026-11-27 — unreleased: no paid plan for one person (ADR-022 amended)

Owner (translated): "nobody paid, I gave everyone keys free; good time." The
rest of Premium follows the four features above: the daily cap, the
plan-window pause, the weekly report, Ask Gemini and the tool drill-down are
free. The daemon drops every licence gate (`POST /v1/gemini/ask`'s `402`,
the weekly report's and the window stop's checks, the drill's `locked` and
`teaser`; `licensed` leaves `GET /v1/gemini` and `GET /v1/window-stop`). The
dashboard drops `Locked`, `PremiumModal`, the header and strip chips, the
Premium banner, hints, nudges and the Lifetime cap hint, and Settings →
Plan & licence becomes Plan with no key field (an admin key's state stays,
set by `caprock license set`). `internal/license`, `caprock license`,
`GET /v1/premium` and `TestPricingMatchesTheSite` stay for the team
licence. `Paywall.test.tsx` now asserts that nothing is locked. The site
still sells Premium until caprock-web changes.

### 2026-11-27 — unreleased: subscriptions, custom agents, Telegram and Second Brain are free (Orca parity)

Owner decision (translated): "we must be no worse than Orca: if Orca has no
limits, we have none; whatever Orca gives free, we give free." Three
Premium features lose their gate in the daemon and the dashboard: the
three-per-agent subscription limit (`subs.FreePerAgent`, the `402` on
`POST /v1/subscriptions`, `licensed` and `free_per_agent` in its list), the
licence on custom agents (`PUT /v1/agents/custom`'s `402`, the spawn
refusal, the catalog's `licensed` and `locked`), and the licence on two-way
Telegram (`Host.Licensed()`; the *Let my paired chat talk to sessions*
switch alone decides). Second Brain was already free with no cap since
2026-10-14 and is confirmed so. `PaidFeature` is now the daily cap, the
plan-window pause, the weekly report, Ask Gemini and the tool drill-down;
`Paywall.test.tsx` fails if one of the four is sold again. ADR-046, ADR-047
and ADR-048 amended, ADR-063 reaffirmed. The site still sells them until
caprock-web changes.

### 2026-11-27 — 0.200.0: one Telegram bot for every computer, secrets sent without SSH

A minor release. A second computer linked through the relay sends its alerts and
approval questions through the computer that holds the Telegram bot, so one bot
serves every machine. Each message names the computer it came from, and a press
goes back to the computer that asked. Messages wait while that computer is
offline, and the bot moves between computers without a new one. The machine page
sends chosen secrets (the GitHub token Caprock keeps, the DeepSeek and Kimi keys)
to a linked computer over the end-to-end encrypted link. Every way of starting a
Claude Code session in Bypass now shows Claude's warning instead of exiting.
Windows finds tools installed after Caprock started, and `caprock url` prints the
local address. The sidebar's Today line is the plan limit alone, as a wide bar.

### 2026-11-27 — unreleased: send secrets to a linked computer (ADR-107)

One slice of #1095: a computer's page has *Send secrets* — the GitHub token
Caprock keeps, the DeepSeek and Kimi keys, each ticked by hand and sent on
**Send** through the computer's end-to-end encrypted link (`POST
/v1/machines/{id}/secrets` here, `POST /v1/secrets/receive` there, a
computer-only route), written straight into that computer's secret store and
named, never shown, in its Settings → Computers. No SSH for credentials any
more. Walked end to end by the two-daemon smoke test over a loopback relay,
which also checks the value is in no log, answer or other file on either
machine. Not done: the rest of #1095 (tools from the join key, PATH, the
port).

### 2026-11-27 — unreleased: one Telegram bot for all computers (ADR-047, amended; #1100)

A computer with no bot sends its Telegram messages through the bot of a
computer it reaches (`telegram_via`): the holder posts each under the
sender's name, and presses and replies go back to the sender, which acts on
them by its own licence, switch and rule 7 (`internal/telegram/hub.go`,
`via.go`, `hubhttp.go`; `internal/daemon/telegramvia.go`). Messages wait in
the sender's `telegram_outbox` (migration 0096, 200 rows, a day) while the
holder is out of reach, and Settings → Telegram says so; *Make this computer
the holder* moves the token, chat and offset over the encrypted link. Tested
with two bridges against the fake Telegram in one process (the link served
by `ServeHub`), the daemon's queue with a link the test cuts, the hub routes
through the real device gate, and the screen in vitest. Not yet run between
two real daemons over a relay (the machines smoke does not include Telegram)
or against the real Telegram API.

### 2026-11-26 — unreleased: a session refused a guarded folder (ADR-106)

Sessions on 0.197.0 were refused `~/Downloads` with no prompt, and an image
dragged from there typed as a path. Measured on the owner's Mac: helper
holders' `claude` answers to Caprock Terminal, a pre-helper holder's to
its per-version binary; the helper had no folder usage strings. It now
has five (`check-app-mic.sh` checks them); the app copies an image
dropped from a guarded folder into the paste directory
(`keep_for_session`); a terminal showing `Operation not permitted` for a
guarded place gets a strip naming the System Settings entry
(`GET /v1/sessions/{id}/privacy`, `tcc.Responsible`) and **Open
Settings** (`POST …/privacy/open`, Full Disk Access pane, on the click).
To verify on the first signed release: whether a new terminal's `ls
~/Downloads` now prompts as Caprock Terminal (ADR-106 § Unverified has
the steps), and that a Downloads image dropped in the app arrives as
`[Image #N]`.

### 2026-11-26 — unreleased: resume after an API error (ADR-105)

A Claude Code session Caprock started whose turn ended on a transient API
error, once Claude Code's own ten retries were spent, gets "continue" typed
in by itself: a minute later, then five, then fifteen, three tries per
incident (`internal/daemon/apiresume.go`). The transcript's synthetic
`isApiErrorMessage` line is the signal (`ingest.APIErrorLine`,
`ClassifyAPIError`; migration 0095); limits, sign-ins, billing, prompts too
long and other 4xx are never retried. A user's message or a key in the
terminal hands it back. The failed turn's alert is held while Caprock
answers it and goes for the give-up; the terminal gets a line saying which
try or that it gave up (`ApiErrorStrip.tsx`), the chat marks each try, and
Settings → *After an API error* switches it off (on by default). Tested on
unit level and the setting through e2e; not yet seen against a real
overload — the line's shape is the limit line's, observed 2026-10/11, with
the category and status Claude Code documents for `StopFailure`.

### 2026-11-22 — unreleased: terminals answer to macOS as Caprock Terminal (ADR-101)

The `tccd` log showed `claude`'s microphone grant keyed on its per-version
path, so each Claude Code update lost it, and a shell tab could not prompt.
The app now carries `Caprock Terminal.app` (`dev.caprock.terminal`,
`app/src-tauri/helper/`, `scripts/terminal-helper.sh`) in
`Contents/Helpers/`, installs it in `<data_dir>/bin/` (`install_helper`),
and the daemon starts holders in it disclaimed; the helper does not
disclaim its child (`ptyhost.EnableDisclaim`,
`disclaim.ResponsibleFor`). Release signing, `check-app-mic.sh` and
`check-app-signature.sh` cover it. Without the helper nothing changes.
`helper_darwin_test.go` checks the attribution and that running sessions
survive the helper's reinstall. To verify by the owner on the first signed
release: the prompt names Caprock Terminal and voice records.

### 2026-11-20 — unreleased: an unexpected end says so, with Resume (ADR-100)

An owned agent session killed by a signal (the owner's "ops", when he quit
Chrome) or exiting non-zero, not stopped by Caprock, now records
`unexpected` with its exit (`agents.Unexpected`, migration 0086). The shell
that takes its tab keeps its name and shows *… ended unexpectedly at 19:58
(killed by a signal)* with Resume and a × (`EndedNotice.tsx`,
`lib/endedAgent.ts`), and the session goes on Recently closed.

### 2026-11-20 — unreleased: adding a computer is a checklist (ADR-099)

After the owner's first MacBook → Windows PC test. `GET /v1/setup`
(`internal/readiness`, `internal/daemon/setup.go`): Git, an agent, its
sign-in, a project, the link, each with what to do and the command;
readable by a linked computer. Settings → Computers' target side is the
checklist (`SetupChecklist.tsx`), Install / Sign in typed into a shell tab;
Home shows what is left; `caprock setup [--link]` in a terminal. The laptop
reads each computer's readiness (`MachineReadiness.tsx`) with **Start an
agent there**; the sidebar's computer rows have Open and Rename. The user's
PATH is read again (Windows: the registry), and Claude Code not found at
start is looked for again, so an install shows without a restart. Seen in a
browser against two linked preview daemons as a Windows browser at 1100
px. **Not detected:** Codex's sign-in in the system keyring (`unknown`), an
expired Claude Code sign-in; the real Windows registry read is covered by a
Windows-only test, not seen on the owner's PC yet.

### 2026-11-18 — unreleased: faster on a large database

Branch `perf/large-db`. Every GET the main screens call on load and on poll
(61 requests: Now, Cost, Week, the sessions list, a session's page, search,
Pipeline, Work, Brain) was timed on a copy of the owner's database (2.06 GB,
1,092,541 events, 9,963 sessions) by an isolated daemon, cold and five times
warm. Most answer in milliseconds, or from the answer caches after one cold
read. The slowest were the prose search, the Cursor overhead report, a
session's overhead estimate, the session search and the cockpit's calls; the
relay brief (`/v1/sessions/{id}/relay`, 1.0–1.5 s, its `relay.PullRequests`
decompressing every Bash result of the session) is opened by a click, not on
load, and is left for later. Fixed: the prose search reads a new index,
`idx_events_prose` (migration 0085, § Prose search DDL), and looks up a
reply's prompt only where it can match; `ContextOverhead` finds each
session's first priced turn by a seek instead of `MIN(id)` over every
assistant turn, and Cursor's estimates by their kind; `SessionOverheadFor`
finds a chat's estimate by its kind; `SessionCalls` walks
`idx_events_attr_work`; the session search no longer tries an ASCII search
again capitalised, which LIKE already folds. Warm median / slowest of five
(load average 20–30 from other work on the machine; single figures move by
about a third):

| Endpoint                           | Before           | After        |
| ---------------------------------- | ---------------- | ------------ |
| `/v1/notes?q=covering index`       | 3,135 / 4,329 ms | 311 / 333 ms |
| `/v1/notes?q=` a phrase in nothing | 2,044 / 2,100 ms | 176 / 217 ms |
| `/v1/notes?q=résumé`               | 2,147 / 3,004 ms | 351 / 373 ms |
| `/v1/cursor/overhead?range=30d`    | 454 / 467 ms     | 202 / 214 ms |
| `/v1/sessions/{id}/overhead`       | 70 / 73 ms       | 0.4 / 0.4 ms |
| `/v1/sessions?q=release`           | 360 / 522 ms     | 197 / 207 ms |
| `/v1/sessions?q=covering index`    | 464 / 538 ms     | 260 / 261 ms |
| `/v1/sessions/{id}/calls` (10,222) | 424 / 428 ms     | 354 / 428 ms |
| `/v1/notes?q=index`                | 38 / 39 ms       | 44 / 45 ms   |

The session overhead estimate was a long session's 82 ms cold, 1 ms after.
Not changed: the aggregates behind Now, Cost and Week (`/v1/week`,
`/v1/glance`, `/v1/history`, `/v1/tools/drill`, `/v1/repos/activity`) cost
1–4 s on their first read after a start and under a millisecond after, from
their stale-while-revalidate caches; `/healthz` and `/v1/status` are another
branch's (`fix/daemon-stalls`). `store.ProseSince`, read by `/v1/status`,
still walks every assistant turn; named in `idx_events_prose`'s terms it
could be read from the index (not measured).

### 2026-11-18 — unreleased: the status check answers while the database is busy

Branch `fix/daemon-stalls`. The desktop app's `app.log` on the owner's Mac
held 53 "brief failure" lines from 2026-10-29 to 2026-11-18, 48 of them
ending in `/v1/status` missing the app's 0.8 s timeout. 45 of the 48 fall
within 3 s of `HandoffCoverage` or `HandoffEffect` in the daemon's log: the
memory figures `/v1/status` worked out inside the request once a minute,
under a mutex every other status caller waited on. Of 1,091 such queries
logged as slow since 2026-10-13, 447 took 0.8 s or more and 105 were cut at
the 2 s limit they ran under, which left the status with no memory figures
for that minute. The other 3 fell on single-row `meta` reads taking
0.8–2.7 s while the dashboard's aggregates held the pool's connections. A
15-minute probe of the running daemon showed the same: `/v1/status` p50
12 ms, and 0.36–2.03 s once a minute, each with those two queries.

Everything the status reads from SQLite now comes from a snapshot renewed in
the background (`internal/daemon/statusdb.go`, contract in
[03-contracts.md](03-contracts.md)). Measured on a copy of that database
(1.09M events) with three dashboards' worth of heavy reads at once, 150 s:
`/v1/status` max 2,173 ms, p99 2,130 ms before; max 161 ms, p99 158 ms
after, the same as `/healthz` under that load (156 ms). The 5 `/healthz`
misses (2026-10-29 twice, 11-02, 11-17, 11-18) fell inside machine-wide
stalls — a one-row `INSERT` taking 3.5 s, a `meta` read 0.7 s — not
inside a handler; the app's 20 s grace for timeouts keeps the window on the
dashboard through them, and the timeout is unchanged.

### 2026-11-16 — unreleased: Cursor (ADR-095)

Branch `feat/cursor-agent`. Cursor's editor chats are read from its
`state.vscdb`, read-only, with Cursor's own cost by model: on the owner's
database the 22 of 58 chats Cursor priced import to the cent of a direct sum
of Cursor's records; the other 36 chats are unpriced, their tokens shown.
`cursor-agent` is started and continued from Caprock (`--model`, `--force`,
`--resume`), and observed through Cursor's hooks, merged into
`~/.cursor/hooks.json` only from the Cost screen's button. Each chat carries
an estimate of what Cursor sends beyond the conversation (median 88,458 tokens
on claude-4-sonnet over 7 clean chats, smallest 13,395), shown beside Claude
Code's first request (median 30,848 on claude-opus-5-5 over 8,278 sessions).
Pricing table 2026-11-16.1 adds Cursor's Composer 2.5 rows. Not verified
against a real `cursor-agent` chat: the owner is not signed in to the CLI,
so its hooks, chat metadata and resume run on fixtures from Cursor's docs and
the real `--help`. Details: [25-cursor.md](25-cursor.md).

### 2026-11-15 — unreleased: the Jarvis digest (ADR-094), daemon half

Branch `feat/jarvis-digest`. `GET /v1/jarvis` answers one deterministic
digest for the Jarvis screen: the headline counts, what needs you
(permission, question, approval, loop), every live agent with its state,
what it is doing now, its plan and today's cost, and the projects with live
sessions. No model call. Built on the session summary and its
per-generation cache; 7.1 ms median warm on a 1.81 GB copy of the owner's
database with 16 live sessions. The screen itself is a separate branch.

### 2026-11-06 — unreleased: compressed tool output (ADR-093, #672 stage 2)

Branch `feat/compress-tool-output`. Status → Storage gains *Compress tool
output*, off by default: with it on, the idle-time job stores the payloads
of `tool.pre`/`tool.post` rows older than a day as a zstd frame in a JSONB
string envelope, in the same column; prose stays plain. Readers of tool rows
decompress through `store.ZPayload`; `TestEveryPayloadReadKnowsCompression`
holds every statement that names the column to it. Turned off, the job
restores the rows when the disk has room. Migration 0080 is the downgrade
fence (ADR-082). No dictionary: 2.40× without against 3.07× with one trained
per install, about 130 MiB on the owner's file. Measured on a copy of the
owner's 2,524 MiB database: 818 MiB of payload saved in 52 s of steps, file
1,945 MiB after incremental vacuum and 1,511 MiB after the one VACUUM; every
reader compared gave identical results. Next: the owner turns it on and we
measure on his machine before the default changes.

### 2026-11-05 — unreleased: the Morning summary (ADR-092)

Branch `feat/morning-summary`. One Telegram message a day through the
bridge's bot, off until switched on in Settings → Telegram (08:00 local by
default): Mail's important conversations by sender and subject (from the
triage's stored labels, no model call), the sessions that ended per project
with those at a usage limit or exited with an error, and the sessions and
tasks waiting for the owner. Sent once a day, on waking until noon after
sleep; `meta.morning_day` written before the send. A test button.

- **Checked:** unit tests for the text (golden), the window and the once-a-day
  marker across a restart, the settings round trip; a preview daemon with a
  stand-in Telegram API sent it from the Settings button.
- **Not done:** failed CI and pull requests waiting for the owner's review
  (both would be a new scheduled GitHub call); a real bot and phone.

### 2026-11-03 — unreleased: continue a session on another provider at a usage limit (ADR-090)

Backend and API only (branch `feat/continue-on-limit`); the strip and the
settings card are the owner's V1 and V3, not built yet.

- **Limit detection:** the transcript's synthetic refusal is stored on the
  session as `limit_hit {at, resets_at?, window?}` (migration 0078) and
  cleared by the next real reply.
- **Kimi:** a provider entry beside DeepSeek, key in the secret store
  (`dev.caprock.kimi`), Moonshot's published Claude Code set.
- **Continue-on:** `POST /v1/sessions/{id}/continue-on` — fork in the same
  directory for DeepSeek and Kimi, a copied transcript for another Claude
  sign-in, the relay brief for Codex; the original is ended; a `continued`
  frame for the toast and Undo.
- **Automatic:** `limit_action` ask / auto / wait, `limit_fallbacks`,
  `limit_return_after_reset`; the return is in memory only.
- **Not done:** the UI; a live end-to-end run against real `claude` on a
  second account; Kimi's Haiku tier under Claude Code (OQ-25).

### 2026-10-27 — unreleased: the iOS app, 1.0 ready for the App Store

Phase 1 (2026-10-22, branch `feat/ios-app`) merged onto master as
`feat/ios-app-store`, with the owner's call to go straight to the App Store
without a TestFlight round and without push (ADR-083, amended 2026-10-27).

- **What 1.0 is:** a Capacitor 8 project in `ios-app/` (bundle id
  `dev.caprock.ios`, iPhone, portrait) around today's remote build of `ui/`;
  pairing by the official barcode scanner or a pasted link; dictation by
  Apple's recognition with on-device required; an optional Face ID lock; the
  pairing's durable copy in the Keychain; the first-launch screen and
  **Try it without a Mac** on bundled sample data; the app's own Settings;
  nothing for sale. No notification permission and no push entitlement.
- **Checked in the iOS Simulator** (Xcode 27, iOS 27, iPhone 18 Pro Max,
  1320 × 2868), screen by screen with a throwaway XCUITest walk: first
  launch, paste a link (a wrong one is refused with its line), the scanner,
  the demo's home, a session, dictation, the app's Settings, the chats,
  leaving the demo, and the Face ID lock (on, the lock screen, off). Not
  checkable there: the camera scanner (the Simulator has no camera; the
  button waits) and on-device English dictation (the Simulator has no
  on-device model, so the app says so, as designed). The demo's sample now has the Needs you reasons and the
  sample Mac's open tabs that today's phone home reads, and the dashboard's
  sticky headers sit under the demo strip instead of leaving a blank band.
- **Release:** `.github/workflows/ios-release.yml`, manual only, in the
  `ios-release` environment: archive unsigned, then `xcodebuild
  -exportArchive` (method `app-store-connect`, destination `upload`) signs and
  uploads with the App Store Connect API key, version 1.0, build number the
  run number. Cloud signing needs an Admin key; with the owner's App Manager
  key, an Apple Distribution certificate in two more secrets is the other
  way (ios-app/README.md § Signing). Not run yet: nothing has been uploaded.
- **Listing:** `ios-app/store/` (name, subtitle, texts, keywords, URLs,
  category, age rating, App Privacy: Data Not Collected, review notes);
  `ios-app/scripts/check-store.mjs` keeps each field inside Apple's limits.

### 2026-11-07 — unreleased: answer and count across computers (ADR-067, Phase 3)

The owner picked variant A of each question on the prototype (2026-11-07,
translated: "all variant A"); built on `feat/machines-phase3`:

- **Approve and Deny on another computer's notification.** The app hands the
  shell that prompt's session, id, actions and `machine`; its buttons post
  to `/v1/m/{id}/v1/agents/{sid}/permission` on the local daemon, answered
  there through the link; a click opens the session there; a prompt answered
  there first withdraws it (the `machines` frame's `answered`). macOS and
  Linux; Windows keeps click-to-open.
- **Cost: This Mac / All computers.** `?machines=all` on `GET
  /v1/stats/summary` and `GET /v1/sessions`: each computer asked at once,
  kept 30 s in memory, summed only when it answered, named with why when it
  did not, priced by its own table. The Cost screen's toggle and *All
  computers* panel (`components/CostAcross.tsx`).
- **The token bound to the controller's key** with no step (Phase 4's item):
  `KindProve` as the first frame, `X-Caprock-Peer` on what the Host
  replays, `key` on the device in `devices.json`, `bound` in `GET
  /v1/pair/state`.
- **The relay's latency:** [docs/machines.md](../docs/machines.md) now says
  what the hosted relay measured (2026-11-06), how to run one's own and when
  it is worth it, and the steps for OQ-17 to OQ-20 on two real computers.

Contract changes in [03-contracts.md](03-contracts.md) (§ Other computers,
§ Notify frame); no migration (nothing about another computer in SQLite).
Proven by unit tests (`internal/remote/prove*_test.go`,
`internal/api/machinesall_test.go`, the binding in `computer_test.go`, the
shell's `notify.rs`, `notify.test.tsx`, `CostAcross.test.tsx`) and the
two-daemon smoke, and seen in a browser against two linked preview daemons.
**Left for the owner:** OQ-19 and OQ-20 on two real computers (steps in
docs/machines.md); a mixed-OS pair; frame coalescing only if OQ-14 asks.

### 2026-11-06 — unreleased: other computers audited and hardened (ADR-067)

The owner approved (2026-11-06, translated) "Machines Phase 2 — do what you
can where I'm not needed". An audit of ADR-067's phases against master:

- **Phase 1** (PR1 #678, PR2 #690, PR3 in #741): built as written. The
  New-agent *busy* line is not drawn, as the ADR says, because OQ-19 has no
  measurement to set its thresholds.
- **Phase 2** (#849, amended 2026-10-28): the Machine picker, the one list,
  the watch and the tagged notifications are built and in the three-OS
  smoke. Permission buttons, the queue, Changes, diff and PR for a remote
  session are the ordinary Session view on the machine page. A *mixed-OS*
  pair (a Windows target with a Mac controller) is not in any test: CI runs
  each OS on its own runner.
- **Phase 3**: the merged list and notifications moved into Phase 2; the
  rest — `?machines=all` on the session list and the cost summary, and
  Approve/Deny on a remote notification — is not started.
- **Phase 4**: frame coalescing and the token bound to the controller's key
  are not started. The relay counters existed but were in no answer.

Found and fixed (each with tests, contracts in the same commit):

- After the other computer restarted, the watch asked it for frames past
  its new count, got a `reset` on every reconnect and lost what was said
  while the link was down: it now resumes from that computer's own
  position. A socket let in and dropped at once backs off instead of being
  re-dialled every 2 s.
- After Allow on the other computer, this one said *pending* until
  Settings → Computers was opened, and looked again only after 60 s. A
  computer that lets this one in is now asked again by itself, and a
  pending one is looked at after 5 s doubling; the smoke now waits for the
  laptop to learn of the Allow unasked (2.8 s on a loaded Mac).
- A prompt said there while the one list was being read could be missed
  for 10 s: such a read is no longer kept as fresh.
- `GET /v1/machines` carries each computer's relay `traffic` (OQ-14), and
  `bench/peer.mjs --idle N` measures a window left open.
- A test holds that a Windows target's folder (`C:\Users\…`, a space, an
  accent) crosses the proxy as the string it is, in a query and in a start.

Measured: a keystroke's echo through `relay.caprock.dev` with both ends on
one Mac (the same-home case for a Mac served from Tel Aviv) — 132 ms
median, against 1.5 ms through a loopback relay
([21-app.md](21-app.md), OQ-17/OQ-18).

**Next, no owner decision needed:** the Host's relay counters in `GET
/v1/pair/state`; OQ-14 over an hour through the hosted relay, the target side counted too (10 min on loopback: about 620 messages an hour);
frame coalescing only if OQ-14 says so. **Needs
the owner:** Approve/Deny on a remote notification, the cross-computer
cost view, what to do about the hosted relay's same-home latency, how the
token gets bound to the controller's key for computers already paired, and
a real task on two of his computers for OQ-19/OQ-20.

### 2026-10-28 — unreleased: start an agent on another computer (ADR-067, Phase 2)

The owner's goal (2026-10-27, translated): "put Caprock on a desktop at home
and drive it from the laptop — agents run on the home machine". New agent's
**Machine** picker (with a computer linked) lists This Mac and each computer,
one that cannot take a start disabled with why; picking one opens *New agent
on <name>*, whose folders, folder check and agents are read from that computer
through `/v1/m/{id}/…` and whose Start is its `POST /v1/agents`; refusals are
said in words (offline, not allowed yet, removed, folder not there, the
agent's bypass warning). **One list:** `GET /v1/machines/sessions` reads each
computer once for every window (kept 10 s); the controller holds `/v1/live?types=notify,permission`
on each computer while one of its own windows is open, and re-publishes its
notifications (with `machine`, `machine_name`) and a `machines` frame, both
local only, so a phone paired with the laptop never hears the home computer.
The sidebar sorts a remote session that needs you first, Now gains *On other
computers*, and the app's notification names the computer and opens the
session there. Contract: `?types=` on `/v1/live`, the `machines` frame, the
notify fields, `GET /v1/machines/sessions` (03-contracts.md); no migration.
Proven without the owner by `internal/smoke/machines_phase2_test.go` (two real
daemons, relaysrv on loopback, fake claude: pair, list, start on home from the
laptop, type, needs-you on the laptop, home gone → offline; about 6 s, in CI's
smoke on three OS) and a preview with screenshots. Tester's script:
[docs/machines.md](../docs/machines.md). Left: Approve/Deny on a remote
notification, cross-computer cost (Phase 3), coalescing and the token bound to
the controller's key (Phase 4); OQ-17/OQ-18 still unmeasured on two real
computers.

### 2026-10-27 — unreleased: what the window's script keeps

The owner's window was about 490 MB after four hours (peak about 700 MB).
Measured in Chromium's headless shell against the live daemon, read-only, 30
minutes moving through the workspace, a long session, History, Pipeline and
Home: the JS heap went 8.1 → 51.9 MB, and most of it was the Live pulse
holding every tool's whole answer for up to 4,000 events a track. Slim pulse
events, a copying clip (a `slice` keeps its source string alive), a chat that
keeps its newest 120 messages while following, a session timeline capped at
1,000 live events, and cockpit results held without their bodies: the same
run ends at 29.5 MB, strings 28.5 → 7.3 MB. Table and method in
[04-ui.md](04-ui.md) § What the window keeps in memory. WebKit's own share of
the footprint (layers, caches, WebGL atlases) was not measured.

### 2026-10-24 — unreleased: Second Brain reads only what matters

- **Two filters before the read** ([ADR-063](08-decisions.md), amended).
  `POST /v1/agents {automation: true}` marks a scheduled job's session,
  which Second Brain never reads and hands nothing; Settings → Second Brain
  → *Never read these folders* (`brain.exclude`) skips every session in a
  folder, recorded with the reason, and keeps those projects out of the
  graph, search and the handoff unless opened by name. Measured first on
  the owner's database: 140 scout sessions in a week had given 188
  memories of run chatter. The instructions now also say to skip what is
  true only of this run. No migration: the mark is a `brain_runs` row.

### 2026-10-23 — unreleased: Mail sign-in recovery

Started 2026-10-18 and left unfinished; ported onto the current Mail code.

- **OAuth.** The add-account sign-in follows `GET /v1/mail/oauth/flow`
  instead of waiting for a new account id, so a refusal or an expired
  attempt comes back with its reason and a re-sign-in of an existing
  address finishes. A callback in progress stays `pending` after its
  single-use state is consumed. Settings has *Sign in again* for OAuth
  accounts, keeping their mail; Edit no longer offers them a password field.
  A build without a provider's client ID says browser sign-in is not set up.
  The Google and Azure registrations remain the owner's step
  ([docs/mail-oauth.md](../docs/mail-oauth.md)).
- **Timeouts.** A server that stops answering names the host and the 30 s
  bound and what to check, without socket traces or the old guess about
  connection limits. A failed check keeps known server settings folded and
  offers *Try again* and the provider's help link.
- **iCloud.** A credentials refusal becomes *iCloud rejected this sign-in*
  with a link to make a new app-specific password; the server's answer is
  folded under *Why this can happen*.

### 2026-10-22 — unreleased: memory of the window and the daemon

After four hours the owner's window was about 600 MB and the daemon about
400 MB, and a user's Mac froze when memory ran out. Measured on throwaway
stands (never the live install):

- **Window.** Every tab kept 10,000 lines of xterm scrollback, 12 bytes a
  cell: ten full tabs held 103 MB of buffers at 118 columns. A tab out of
  sight ten minutes now trims to 1,000 lines and gets 10,000 back when shown;
  the same ten tabs then hold 24 MB (renderer footprint 294 → 193 MB). Not
  disposing and rebuilding from the ring was deliberate: the ring starts
  mid-frame. Table and method in [04-ui.md](04-ui.md) under *Scrollback is
  10,000 lines*; audit F9.
- **Daemon.** Under 30 minutes of heavy synthetic ingest the live Go heap
  stayed at about 20 MB (no leak); the footprint grew 25 → 152 MB as Go's
  headroom (up to 86 MB mapped) and SQLite's page caches (69 MB, bounded by
  `cache_size`) grew. Fixed what grows without bound: dashboard answer
  caches dropped no key, so yesterday's ranges stayed for the daemon's life
  (now swept once a minute when too old to show); an owned session that
  crashed kept up to 64 tool inputs. A soft 256 MiB `SetMemoryLimit` on
  Go's memory, a ceiling the load never reached. `/debug/caprock/mem` on the
  profiling listener splits Go from SQLite. See
  [10-infrastructure.md](10-infrastructure.md) § Profiling the daemon.

### 2026-10-22 — unreleased: the machine's memory on the status bar

A user's Mac froze with agents holding all its memory while the status bar
said only what the agent in front used. The bar now shows the machine's
memory — green, amber when the OS warns or 85% is used, red when the
pressure is critical or swap keeps growing — read on each resource sample
(7.4 µs on an M1 Pro: host_statistics64 and two sysctls; `/proc/meminfo` and
PSI on Linux; GlobalMemoryStatusEx on Windows). A click lists who holds it
and offers to end the idle agents Caprock started, through End as a closed
tab does; agents started elsewhere are never touched, and a paired phone gets
totals without other apps' names. An agent whose one process passes
max(3 GiB, a fifth of the machine), or grows steadily for hours, is flagged
in the popover and its inspector with Restart it fresh (End, then continue
with --resume). See [03-contracts.md](03-contracts.md)
§ System memory.

### 2026-10-22 — unreleased: Second Brain's privacy filter

A memory is handed to later sessions, other projects' screens and agents
over MCP, so a credential in one spreads. `internal/redact` now replaces
keys, tokens, PEM private keys, Luhn-checked card numbers, checksum-checked
IBANs and labelled passwords, secrets and bank accounts with `[redacted:
<kind>]` before a memory is saved, in the prose a read sends to the model,
in Obsidian excerpts and in MCP answers (which used `internal/mcp`'s own
shorter list before); the extraction's instructions forbid recording them,
and the memories kept before are scrubbed once on start
(`meta.brain_secrets_scrubbed`; 03-contracts.md § Second Brain, *Privacy
filter*). No migration. Measured on a copy of the owner's database on
2026-10-22: none of 1,468 nodes held a value the filter finds (the memory
the audit flagged holds a home address and a bank's support numbers, not
an account or card; the instructions now forbid addresses, the filter does
not look for them). Over all 210,504 typed prompts and answers stored, it
matched 21 values, every one a credential, and no ordinary text.

### 2026-10-22 — unreleased: Second Brain re-tags memories without keywords

Migration 0069 gave each new memory English keywords, but the memories kept
before it have none, so an English query still missed the ones titled in
another language (#877). The extraction now re-tags them on its own while it
is on and no session waits to be read: 40 memories a call, lowest id first,
within the same daily token limit, as `brain_runs` rows of their own
(`session_id` `caprock:retag`), resumable and giving up on a batch after four
failures; the status carries `retag: {done, total}` (03-contracts.md § Second
Brain, *Re-tag*). No migration. Measured on a copy of the owner's database
on 2026-10-22: 1,228 memories without keywords, 954 (78%) with a Cyrillic
title, about 335,000 characters as the re-tag sends them, so 31 calls. Token
estimate, not a measurement: 260,000–300,000 (a quarter of the characters,
or half for the Cyrillic ones, plus 4,300 overhead and about 1,400 answer
tokens a call) — about one day of the default 300,000 limit.

### 2026-11-27 — 0.199.0: a phone chat you can read and type in, the microphone kept across updates

A minor release. On the phone, replies render as Markdown: code blocks with
their language and a Copy button, lists, headings, tables with a header row,
and a fade where something scrolls sideways. The keyboard goes away on a
drag of the conversation, after Send, or from its own button, and the iOS
app shows the Done bar again. Return makes a new line and Send sends. The
composer is one row (+, the field, mic or Send), text is 16px in one font,
holding a reply offers Copy text, Copy code and Drop into 2nd Brain, the
Chat and Terminal views are full-size targets, a swipe from the left edge
goes back, and a tap on the terminal no longer raises the keyboard. On the
Mac, terminals run from a staged copy of Caprock Terminal, so a Caprock
update no longer takes the microphone from sessions left open through it.

### 2026-11-26 — 0.198.0: set up a linked computer from its page, its sessions as your own

A minor release. A linked computer's page lists what it still needs and runs
each step there on a click: installs, the GitHub sign-in with its code shown
here, Claude's bypass warning and Claude in Chrome on by default. Sessions on
a linked computer are followed by their transcript path and open as tabs with
a Chat view, and a Bypass start there reads that computer's own consent. A
session that ends on an API error can be resumed. The Downloads permission is
named in the terminal with a button to open Settings, and dropped images from
guarded folders are copied first. Fixed: a chat reply that arrived with its
row stayed blank, the New agent sheet shifted when the Project list opened,
the Effort picker wrapped, a computer showed offline while online, the
Release stepper marked the wrong step, a new PR was missing from the CI list.
The Teams card covers 14 days.

### 2026-11-26 — 0.197.0: computers at a glance, videos in chat

A minor release, #1078. Other computers read at a glance: each sidebar row
shows the OS, memory and how many agents run there, a computer's page is a
card with memory and processor meters and what is ready there, and All
computers lays them out side by side. A video dropped into a session shows
as its first frame and opens in the system player on a click. The Release
panel names one next version. The Mac mail preview opens the browser only
on a click. The daemon keeps less in memory and reads the disk less, and
the documented screenshots are retaken.

### 2026-11-25 — 0.196.0: lighter, steadier, and a new install window

A minor release, #1070. The app uses less memory: a terminal tab hidden for
half a minute packs its old scrollback and puts it back exactly when shown,
and session lists, events and the Work board are cached. The first Week and
At a glance after a restart answer sooner. An AppKit exception under an event
no longer closes the app, and every panic is logged in full. New agent fits
one 1440x900 screen with the same look, and the .dmg opens on a new,
Retina-sharp window with a Caprock volume icon.

### 2026-11-24 — 0.195.0: switching tabs is instant

A minor release, #1061. Going back to one of the last four session tabs shows
it at once, with no "Reading…" and nothing fetched first: those tabs stay
built while hidden, paused after half a minute out of sight, and refresh
behind what they show. Hovering a tab starts reading it early.

### 2026-11-24 — 0.194.2: dictation on the iPhone keeps every phrase

A patch release, #1059. Dictating on an iPhone kept only the last phrase:
Apple's recogniser starts over after a pause and its next guess holds only
the new words. Caprock now keeps what was heard before each new phrase, on
the phone page in Safari and, from its next build, in the iOS app.

### 2026-11-24 — 0.194.1: the released pill when the section is open

A patch release, #1057. The expanded Release section shows the same green
"released" pill, age and agent cost as the folded line, and no longer says
"released" twice; the burst plays once per release in either view. A
compression library is updated.

### 2026-11-24 — 0.194.0: a release you can see land

A minor release, #1055. For the hour after a release the cockpit's folded
Release line is a green pill, "✓ 0.194.0 released", with its age and what
agents spent on its pull requests, as Caprock recorded it; a small burst
plays once when it first appears.

### 2026-11-24 — 0.193.1: background work ends when Claude Code says it has

A patch release, #1053. Now's "Waiting on background work" no longer lists
work that ended hours ago: a script killed from outside, which Claude Code
never sends a notification for, and an agent whose last note said it was
waiting on its own work. Caprock reads the list of running tasks Claude
Code sends with every stop; what is missing from it has ended.

### 2026-11-24 — 0.193.0: voice input on Windows and Linux

A minor release, #1030. The desktop app takes voice input on Windows and Linux,
recognised on the computer by whisper.cpp inside the app, with a voice model
downloaded once from Settings → Voice input and checked against a SHA-256
built into Caprock; the voice never leaves the computer (ADR-104). Two
screenshots dropped into a Claude Code session no longer arrive glued
together as one long path when Claude Code keeps them as text.

### 2026-11-24 — 0.192.1: Now says when work runs in the background

A patch release, #1049. A session whose turn ended while its background agents,
shells or monitors still run now reads "Waiting on background work" in Now,
listing each item and how long it has run, instead of "Done"; a background
agent waiting on its own work no longer counts as done, and the idle end
never closes a session mid background command. The checks popover stays
inside the window, scrolling its list when it is taller than the room, and
the Release section's Added, Changed and Fixed groups fold with a chevron,
their counts in one column.

### 2026-11-23 — 0.192.0: 2nd Brain reads through any agent, effort at start

A minor release, #1045. 2nd Brain no longer needs Claude Code: it reads
sessions through whichever agent is installed and signed in — Claude Code,
Codex, Cursor or Gemini CLI — picked automatically or under Settings → 2nd
Brain → Read with, and when it has nothing to read with it says so in one
sentence instead of showing an old date. Starting an agent now offers its
reasoning effort on the Model row, with the agent's own default already
picked; another computer gets the same model picker as this one. Codex lists
only models your sign-in can run, remembers one the server refused, and an
agent that exits at once over it says to pick another model.

The cockpit's CI block no longer disappears when GitHub refuses a read: with
nothing in flight it says so and names the last merge, and Fix CI shows on
any open pull request whose checks failed, not only the session's own. A
released version's stepper shows its release PR as done. A subagent cut off
by a restart reads "stopped" instead of working forever, and the per-OS
check tiles show the system's own mark instead of M, W and L.

### 2026-11-23 — 0.191.0: a dash says why, and the release panel tells the truth

A minor release, #1040. Wherever an agent does not save a figure — a Cursor CLI
chat's tokens and cost, Cursor's cache — the "—" now has a small info mark
that says so, on hover or tap. The release panel counts only what master
holds (an open feature PR no longer moves the next version), says when
master's checks are still running, draws its stages as labelled steps across
the panel with the state whole underneath, lists the PRs still waiting as
rows with their checks, and always shows the PR it is waiting for. A
subagent's latest steps say what each command was for ("Run full vitest
suite"), not "cd /Users/…". The folded Spend sits on two lines — figures on
top, a full-width chart under them — and its numbers never spill past the
edge. The update popover no longer offers an older version under a newer
heading, re-checks until the app update is published, and never shows
terminal commands while the app is updating itself. The CI block's Pipeline
link sits in the middle.

### 2026-11-23 — 0.190.1: a Cursor CLI chat says it has no cost, not $0.00

A patch release, #1031. Cursor's command-line agent records no tokens and no
cost, so its sessions showed "0 tok · $0.00" and read as free. The inspector,
the session screen, the Now card and the Live rows now show "—" there, with
"Cursor doesn't record a cost for this chat" on hover. Editor chats Cursor
priced are unchanged.

### 2026-11-23 — 0.190.0: dictate into the chat, and one tree for your agents

A minor release, #1028. On a Mac, hold the new microphone in the chat or the
composer and speak: the words appear as you talk, recognised on the Mac
itself, and stay in the field until you send them. The inspector's Now block
holds the session's subagents as one tree, each opening to its latest steps,
with a Rows · Cards switch. The menu bar panel can show itself when an agent
Caprock started needs you (off by default). The release panel says which
version the open pull requests would make and shows each one's checks per
system. Second Brain is now 2nd Brain, with a mark of dots and links and the
screen's own graph in the sidebar card. The phone marks sessions that stopped
replying, and the voice restart strip finds a failure already on screen.

### 2026-11-23 — 0.189.1: a session tab reads only what changed

A patch release, #1019. Opening a session's tab no longer reads the whole
session again whenever anything in it was rewritten: compressing old payloads
moves nothing, and the calls a tab shows are rebuilt from the rows that
changed (on a synthetic 6,000-call session, 154 MB to 0.1 MB per open). The
compaction figure stops walking Cursor chats for a turn it always excluded,
and Caprock resources names thirty disk readers instead of ten.

### 2026-11-23 — 0.189.0: what the plan covers, and who got no reply

A minor release, #1010. Where no plan is stated, the cost figure asks once how
you pay for Claude (Pro, Max, Ultra or an API key); on a flat plan it then
reads *Work at API prices* and says the Claude Code work is covered by the
plan, and Plan value compares this month's work with the plan's price. A
session whose last message got no reply for 15 minutes, with no call
running, is marked *no reply 2h* in the sidebar and the phone's Continue
rows; a long command no longer reads as stalled in the chat. Free up memory
drops what it freed at once and reads the figures again when it has gone.

### 2026-11-22 — 0.188.1: a stalled chat says so

A patch release, #1006. A message whose request never came back left the chat
saying *Claude is thinking…* indefinitely; one session showed a 48-hour
clock. After 15 minutes with no event from the agent the chat now says when
it last answered and how long it has been quiet, with **Send again**, which
types the message in at once, and **Open terminal**.

### 2026-11-22 — 0.188.0: one microphone answer for every Caprock terminal

A minor release, #1004. On macOS, voice in a Caprock terminal recorded silence:
each program a terminal started answered to macOS for itself, so the
microphone answer belonged to one Claude Code version and was lost on its next
update, and a shell tab could not ask at all. Terminals now run inside a small
signed helper, *Caprock Terminal*: macOS asks once, and the answer survives
Caprock and Claude Code updates (ADR-101). Sessions open before the update keep
running; if one records silence, its tab offers *Restart here*, which resumes
the same conversation in the same tab once the agent is idle. Also: an
optional *Always ask* before closing an idle agent's tab, and fewer disk reads
(an index for the handoff check, unchanged module lists answered without a
read, kept cost figures refreshed at most every 15 s).

### 2026-11-22 — 0.187.0: New project makes the folder you typed

A minor release, #999. The New project wizard used to stop at "is not a
folder" when the typed path did not exist yet. Now, when the folder above it
exists, it says "New folder — Caprock will create <path>" and the button reads
*Create folder & continue*: one empty folder, no git, no parents, made only on
that press. A missing parent is named and nothing is created.

### 2026-11-22 — 0.186.5: a large history is no longer a warning

A patch release, #997. The Resources screen stopped calling a large Caprock
history a problem: keeping everything is the point, so it warns only when the
disk under the database is nearly full. ⌘W, Ctrl+Shift+W, the Close Tab menu
item and the tab's × are now tested to close an agent's tab the same way, and
the Storage link's scroll retries no longer throw once the page is gone.

### 2026-11-21 — 0.186.4: Caprock says what reads the disk, and an open session tab reads far less

A patch release, #993. 0.186.1 did not bring the owner's daemon reads down, so
this one measures before it cuts: `caprock doctor` and `GET /v1/footprint`
(`disk_io.by_source`) now name the top readers of the last hour, and the
*Disk reads* warning names the largest. The readers it found were an open
session tab's per-session queries, re-run every few seconds:
`LastPermissionMode` read every event of the session, payload included, and
the session's cost line re-scanned its whole range. Two partial indexes
(migrations 0088, 0089) give the same rows; on the seeded stand with the cache
evicted every 30 s, reads fell from 21,283 to 11,745 MB an hour.

### 2026-11-21 — 0.186.3: Cost shows what Cursor did record, and calls the rest in Cursor plan

A patch release, #990 and #991. A model priced in some chats and not others
read *unpriced* in Cost's model mix, hiding the money Cursor did record
($153.13 of `claude-4-sonnet` on the owner's machine); History's Numbers table
showed it as $0.00. Both now read *$153.13 + in Cursor plan*, with the
unpriced tokens and why on hover; the share, the order and the total count the
priced part alone, and nothing is estimated (ADR-095). A Cursor model with no
recorded cost reads *in Cursor plan* rather than *unpriced*: such a chat is
most often one the Cursor plan covers.

### 2026-11-21 — 0.186.2: the unpriced note says which tokens are Cursor's and why

A patch release, #987 and #988. *Partial cost* hovers now put Cursor's names on
their own line, *Cursor recorded no cost: …*, each with a reason in plain
words (Cursor's Auto does not say which model ran; Cursor publishes no
per-token price for its own models), and no longer offer to report them as
unknown models: none is missing from Caprock's table (ADR-095 keeps Cursor
chats off it). The e2e suite fails a test that leaves a session or shell
running, on that test instead of the next one; it caught seven.

### 2026-11-21 — 0.186.1: the daemon reads six to seven times less from disk

A patch release, #985. The summary figures behind the dashboard (spend by
turn, kinds, sparkline, tools) were re-read over every event in their range
whenever anything new was written. They are now kept per session, and only
the sessions that moved are read again; the status strip's event count and a
session's calls list are kept the same way. Measured on a seeded 1.6 GB
database with the file pushed out of memory on a timer: 24,361 MB of reads an
hour fell to 3,489, and a cold seven-day history request from 572 MB to 5 MB.
Every figure shown is unchanged. Migration 0087 widens one index.

### 2026-11-21 — 0.186.0: Permissions as three buttons, a cockpit CI and Release that fit, a Resources panel that says what to do

A minor release, #983. The New agent sheet's Permissions dropdown is three
buttons, all visible: Plan ●○○ *changes nothing*, Accept edits ●●○ *asks
before commands*, Bypass ●●● *never asks*, safer to the left, more on its own
to the right. The cockpit's confirms fit one line, there is one Pipeline link,
the Release section says only where a running release is, and a CI copy kept
from earlier is drawn faint until a fresh read lands, which now happens on
focus too. Resources is wider, its idle agents are one line each, and *Disk
reads* and *History is large* say what they mean and what to do.

### 2026-11-20 — 0.185.3: an agent in a shell gets its own inspector, a readable red button, a close question that says what it stops

A patch release, #977. While an agent session the owner started at a shell's
prompt runs there, the inspector shows that session's full panel, with *Runs
in Shell 1* and the shell's own actions below. The close question names the
session, lists what runs in the shell with its memory, and has keys: Enter
keeps it running, ⌘Enter (Ctrl+Enter on Windows and Linux) stops it, Esc
cancels. Every filled red button gets a label colour that reads on it
(`--color-on-danger`): white on Dark Pastel's light red was 2.1:1.

### 2026-11-20 — 0.185.2: a session that dies on its own says so, shell tabs take a name, limits name their day

A patch release, #972, #974 and #975. The owner's Caprock-started session died
when he quit Chrome (killed by a signal); its tab silently became a shell and
the session was nowhere. Now such a tab keeps the session's name and says
*ops ended unexpectedly at 19:58 (killed by a signal)* with **Resume**, and the
session is listed in Recently closed (ADR-100). A shell running an agent he
started himself (`claude --resume …`) carries that session's name and renames
it, and a plain shell can be renamed. Plan limits say *runs out tomorrow
17:11* instead of a bare time read as already past, and countdowns read
*2d 16h*.

### 2026-11-20 — 0.185.1: starting an agent on another computer shows its folders, the checklist finished on Windows, a release status in plain words

A patch release, #966–#971, from the second pass of the two-computer run on
the owner's Windows PC. New agent on another computer now shows that
computer's projects and a browser of its folders, and with none there offers
**Clone a repository** into its `dev` folder from the laptop; Cancel and Start
stay on one row. The setup checklist opens the shell tab on the first Install
click, lists agents as switches (each with its next step), adds **Add to
PATH** when an agent is installed but terminals cannot find it, clones into
`~/dev` by default, and makes the project optional. The cockpit's Release
section says its state in words with one colour per meaning (*Ready to release
· not started*), its notes count each kind and fold, the folded CI line says
*✓ Merged · goes out in 0.185.1*, and the *Updated to* line closes itself.

### 2026-11-20 — 0.185.0: a setup checklist for adding a computer, Windows fixes from the first real two-computer run

A minor release, #964 with #958–#963. The first real run with a MacBook driving
a Windows PC got lost in four places; each is fixed. The computer that runs
agents now has a checklist in Settings → Computers (Git, an agent, sign-in, a
project, the link), each with its own button, and `caprock setup` prints the
same list over SSH; the laptop shows whether each linked computer is ready
and offers *Start an agent there* (ADR-099). The role cards say *Run agents
for another computer* and *This is where I work*, and a line beside Turn on
says the link is end-to-end encrypted and nothing gets in without Allow. On
Windows the Settings menu and its search fit, the sidebar no longer draws
lighter than the window, and New agent on another computer says when no agent
is installed there. The phone's message field keeps the keyboard's
autocorrect, capitals and spelling.

### 2026-11-19 — 0.184.2: Release stages as dots, Spend header on one line

A patch release, #955 with #953 and #954. The Release section draws its five
stages as dots and names only the current one, with hairlines between its
parts. The Spend header holds the period chip and Chart | Numbers on one
line from 280px; whose spend moved beside the burn figure as *this session ▾*
/ *all sessions ▾*. The New agent project list leads with the projects worked
in last, and a chat page revealed at the top is no longer trimmed away.

### 2026-11-19 — 0.184.1: session actions two by two, folded CI draws a segmented bar

A patch release, #951. The session panel's four full-width action rows sit
two by two in short words (*Dashboard*, the editor, *Close tab* ⌘W, *Stop
session…*), each named in full on hover. Folded, CI's second line draws a
segmented bar, one segment per check — failed, no runner, passed, running —
and a count: *1/1 passed*, *11/13 · 2 running*, *1 failed · 12/13*.

### 2026-11-19 — 0.184.0: Release reads as release notes, Spend switches this session / all sessions

A minor release, #949. The cockpit's *Release* section leads with the next
version, why it bumps that way and the changelog entries it will carry,
read from the open batch pull request before it merges; the batch is one
*via* line, the stages strip is always drawn, and folded it says the next
step (*next: merge #949*). Spend's period chip is split into whose
(*session | all*) and when (*since start · today · 7d · 30d*), so three
tabs on 30 days no longer draw the same Caprock-wide chart; big figures
read $7.92k and 13.71B instead of being cut off. A pull request a session
opened in another repository no longer shows as this repository's: it is
labelled with its repository in CI and left out of Release. Folded, CI's
second line starts under the word *CI*.

### 2026-11-19 — 0.183.0: CI tells GitHub's missing machines apart, every sign-in on Plan limits, faster on a large database

A minor release, #940–#945 and #946. Cursor chats read their context as a
percentage; a subscription can be added where an agent starts; any dropped
file attaches by its short name; *Running, no tab* folds. The cockpit draws
CI at once on a tab switch, folds it into two lines whose counts match the
unfolded view, and says where a release is. A job GitHub never gave a
machine reads *no runner* with Rerun, and an opt-in setting reruns it once.
`/v1/status` answers from a snapshot: the per-minute handoff queries had
timed the app's 0.8 s check out (45 of 48 logged failures; 2173 → 161 ms
max under load on a copy of the owner's 1.09M-event database). Prose search
for a rare phrase went 3.1 s → 0.31 s on the same copy. With more than one
sign-in, Plan limits lists each with what is left; the choice stays the
user's (ADR-048, reconfirmed 2026-11-18). An update no longer opens a stray
Caprock Mail browser tab; the Lifetime daily chart draws on *all*; the
screenshot scrub runs in one pass and closed three leaks.

### 2026-11-18 — 0.182.4: the Updated to line closes itself

A patch release, one PR (#938). The *Updated to X · What's new* line after an
update stayed until closed by hand; it now closes after 10 seconds, a ring
round its × showing the time left, the count held while the pointer is on
it or the window is in the background. The cockpit's CI section says *now*
for a fresh read and keeps that time on one line, where *just now* wrapped
in a narrow panel (owner screenshots, 2026-11-18).

### 2026-11-17 — 0.182.3: drop a file on a chat, GPT-6.2 priced

A patch release, one PR (#936). A file dropped on an open chat attaches as
the Attach button does: in a browser it uploads behind a *Drop to attach*
outline; in the app an image is read as a picked photo and another file goes
by its real path, and the terminal under the chat no longer also types it.
OpenAI's `gpt-6.2-astra` and `gpt-6.2-sol` have rows from OpenAI's pricing
page, read 2026-11-17 (table `2026-11-17.4`).

### 2026-11-17 — 0.182.2: Cursor's cost chart, Cursor model names, Mail's DeepSeek default

A patch release, one PR (#934). The session's "Cost, cumulative" chart summed
only the last 60 events, so a Cursor chat, whose cost sits on one reconciled
row, read $0.00 beside a priced Cost tile; the session detail now carries a
`cost_series` over every priced turn. Cursor's Grok 4.5–4.7 and Muse Wonder
have rows from Cursor's models page, and its `gemini-3.1-pro` and `sonnet-4`
map to existing rows (table `2026-11-17.3`). Caprock Mail's DeepSeek default
moved from the discontinued `deepseek-chat` to `deepseek-flash` (OQ-29).

### 2026-11-17 — 0.182.1: the folded CI line shows the open PR's checks

A patch release, one PR (#932). Folded, the CI block showed the session's own
newest PR, so it read "#930 merged" while the repository's release PR #931,
opened by a script, had CI running. It now shows the repository's open PR's
checks when the session's own is merged or closed; the session's own open PR
still wins.

### 2026-11-17 — 0.182.0: Cursor part 2: compactions, turn ends, old chats, hooks, modes

A minor release, one PR (#930). Cursor's summaries are compactions, its turns
end and show done or waiting, the nine old-format chats are read, tool names
and relative paths match the other agents, turn ends carry request and
thinking time, cursor-agent's observational hooks are registered (no
`user_email` stored), and Plan, Ask and auto-run modes and accept or reject
decisions are read. A one-time pass repairs stored chats; on a copy of the
owner's data the cost stayed $882.16.

### 2026-11-17 — 0.181.0: Cursor counts like every agent; a wider price watch; face tabs

A minor release, one batch PR (#928) of four branches. Cursor turns carry the
model Cursor billed and Cursor's own context reading, and its tool calls get
result rows, so its sessions find PRs, branches, CI and failed calls; a
one-time pass repairs stored rows with totals unchanged. Cursor and Hermes
usage records count as requests, not turns. One per-agent map says what an
agent does not record, in one sentence and one slot. The daily price watch
reads eight more sources and a test keeps every offered model priced (table
2026-11-17.2). The face menu's tabs show each set's face and a short name.

### 2026-11-17 — 0.180.0: model prices audited; a daily watch of the pricing pages

A minor release, one PR (#926). An audit of every provider Caprock prices
against the official pages (read 2026-11-17) found Claude Fable 5.2 and
Mythos 5.2 priced as Fable 5 by prefix, prompt-size tiers missing (Haiku 5.5
above 100k, GPT-6 and GPT-5.6 above 272K), Kimi unpriced and a stale DeepSeek
V4 Pro row. Model ids now match exactly (unpriced beats mispriced), rows can
carry tiers and dated changes ahead, the table is 2026-11-17.1 with
corrections, and `scripts/pricing-watch.py` runs daily in Actions and files a
"Pricing drift" issue when a page and the table disagree.

### 2026-11-17 — 0.179.1: the CI cell finds a PR by the branch the session pushed

A patch release, one PR (#924). The deck's PRs and CI cells knew a session's
pull requests only from its `gh pr` commands, so a PR opened by a script left
the CI cell on an older one (the owner saw #915 while his PR was #917). The
session's pushes (Claude Code's `gitOperation.push.branch`) are now kept in
`session_branches` (migration 0084, backfilled once), and the cells add the
pull request of each of the latest pushed branches from the repository's one
kept pull list, so no request per branch.

### 2026-11-17 — 0.179.0: New Year and Doberman faces; subagents wear every set

A minor release, one PR (#922), from the owner's approved mockup. Two new
face groups of eight, each with its own tab and pool in Settings →
Appearance and the face menu: New Year (Santa, snowman, reindeer, tree, elf,
bauble, Santa duck, gingerbread) and Dobermans (black, red, blue and fawn,
each with rust markings, plus floppy ears, tongue out, cool and sleepy).
`FACES` and the faces-and-ducks pool are unchanged, so no session's face
moved. A subagent under any random pool now draws from every set.

### 2026-11-16 — 0.178.2: the Cost screen at a glance; the Release section stays

A patch release, one batch PR (#920), from the owner's notes on his own Cost
screen. The total is whole dollars and the token tiles three significant
figures, exact on hover. Per project folds agents' throwaway folders into one
row per stem, chats and bare folders into a row each, and long lists show
eight rows. Cursor's overhead table splits each figure from its sample count.
The right panel's Release section no longer vanishes when nothing is new
since the last tag.

### 2026-11-16 — 0.178.1: Jarvis V2 withdrawn

A patch release, one PR (#917). The owner tried Jarvis V2 the day it shipped
and found it hard to understand next to V1; it was reverted whole (ADR-098)
and Jarvis is the V1 digest again. Migrations 0082 and 0083 stay, their
tables unused.

### 2026-11-16 — 0.178.0: Jarvis V2 — decision cards, Handled for you, one chat, hold to talk, and a brain on the user's own subscription

A minor release, one batch PR (#915). From the owner's approved mockup (2026-11-16). **Decision cards** (ADR-096): a question need carries its options, the agent's recommended one first with a star, and one tap presses it in a session Caprock started (`POST /v1/jarvis/answer`, after reading the dialog off the screen; keys read from Claude Code 2.1.325's bundle, verified end to end with the fake claude only); permissions and plans answer from the card; Later and Dismiss per browser. **Handled for you** (`jarvis_handled`, migration 0082): limit moves and returns, end when done, idle ends, the morning summary, and the new resume after a usage limit resets (`limit_auto_resume`, on by default). **Chat** (migration 0083 `jarvis_thread`, `POST /v1/jarvis/say`): `@project` optional, the target shown before sending, "Done:" messages when an agent finishes. **Hold to talk**: ⌥Space on macOS, Ctrl+Shift+Space elsewhere, the mic in the browser and the macOS app. **The brain** (ADR-097): the user's own Claude Code (default) or Codex, headless and without tools, on the sign-in they choose, off until chosen once from a card that says what is sent; it routes plain speech and answers routine single-select questions behind a deny-word guard, each written to Handled. Not yet seen on a live Claude Code question dialog: a wrong screen read refuses with 409 rather than mistyping.

### 2026-11-16 — 0.177.0: Cursor joins as an agent, with its cost and its overhead

A minor release, one batch PR (#913). **Cursor** (ADR-095, `.ai/25-cursor.md`) is observed, started and costed like the other agents: editor chats are imported read-only from Cursor's chat database onto Now, Session Detail, Cost, prose search and Second Brain, with the cost Cursor itself recorded per chat and model (tokens without a recorded cost stay unpriced and totals say they are partial); `cursor-agent` is in New agent and the picker, with a typed model, Bypass as `--force` and Continue as `--resume`; its CLI chats are seen through Cursor's hooks once the user turns them on from the Cost screen (merged into `~/.cursor/hooks.json`, others' entries kept, removable byte for byte). **Overhead**: per chat, the first request Cursor measured minus everything readable before it, shown on Session Detail and per model on Cost beside Claude Code's first-request figure, labelled an estimate. Pricing 2026-11-16.1 adds Composer 2.5 and Composer 2.5 Fast for that estimate. Not covered: tokens for CLI chats (the hooks carry none). Also: the ui and Go dependency groups, with the ios-app Capacitor plugins matched to ui.

### 2026-11-15 — 0.176.0: Jarvis, Caprock in the MCP Registry, the iPhone app pairs again

A minor release, one batch PR (#909) and #908. **Jarvis** (ADR-094) is a new screen over every agent on the machine: a plain summary sentence, what needs you first (always shown), the agents at work grouped by project with what each is doing and its plan, the finished ones folded, and a command line, `@project what to do`, that hands a task to that project's agent or starts one. It reads a deterministic digest, `GET /v1/jarvis`; no model is asked. **The MCP Registry**: each stable release attaches `caprock.mcpb`, a launcher that runs the installed `caprock mcp` (one-click install in Claude Desktop), and publishes `io.github.dspv/caprock` to registry.modelcontextprotocol.io from a non-fatal job. **iOS pairing**: in the app's web view the reload after a scanned pairing link dropped the link, so nothing happened (owner report, 2026-11-15); the link is now kept across the reload. The iPhone app ships the fix as 1.2 through App Review.

### 2026-11-12 — 0.175.2: the updated line steps aside for the version panel

A patch release, one PR (#906). The *Updated to X · What's new* line was drawn over the open version panel in the same corner, which says the same thing (owner screenshot, 2026-11-12); it now steps aside while the panel is open, as the update card already did.

### 2026-11-11 — 0.175.1: a long terminal link opens whole, fields keep their own width

A patch release, one batch PR (#904). A long URL in a terminal opened cut at the first line on ⌘-click: Claude Code breaks a URL wider than the screen onto the next line itself, and the web-links addon matched each row as its own link (owner report, 2026-11-11). Caprock's own link provider now reads the rows of one URL together, across xterm's wrap and Claude Code's break, and leaves prose at the edge and a border under a URL apart. A text field given its own width keeps it, so the daily spend cap's label stays on one line. Dependency updates #901–#903 (jsdom 31) landed on master since 0.175.0.

### 2026-11-07 — 0.175.0: compression while agents work, packing the database on request, cost and approvals across computers

A minor release, one batch PR (#899). Compressed tool output (ADR-093, amended) never ran on the owner's Mac: every idle-time database job waited for 30 quiet minutes, and agents working around the clock left at most 11. Row compression, payload compaction and incremental vacuum now run in small steps after a 5-second pause in writes, at most a tenth of one core, yielding to any write; on a copy of the owner's database (2,596 MiB) that compressed 552,525 rows for 838 MiB in 48 s of steps. The window's status bar gains a database item with the progress and a user-started Pack now (`/v1/storage/pack`) with a measured time estimate and a real progress bar; events wait in memory during a pack and none were lost in the test. Linked computers (ADR-067, amended): Approve/Deny on a remote session's notification, This Mac / All computers on Cost (a computer that did not answer is named, never counted as $0), the controller's token bound to its key automatically, and how to run your own relay. OQ-17–20 stay open.

### 2026-11-07 — 0.174.1: the agent's portrait back in the hero, linked computers that recover by themselves

A patch release, one batch PR (#895). The Agent panel's matrix look draws the session's character portrait in its tile again — the face picker kept, the agent's mark as a badge on the corner — and the picture block and the figures share one height. Linked computers: a restarted computer no longer loses the prompts raised while the link was down, a computer let in with Allow stops reading "waiting for Allow" by itself, a stale session list read during a prompt is no longer cached, and `GET /v1/machines` reports each computer's relay traffic; the hosted relay was measured at 132 ms median per keystroke between two machines in one home.

### 2026-11-06 — 0.174.0: the agent's pictures left and its figures right, a richer file viewer, an unknown cost said as unknown, Caprock as a Claude Code plugin

A minor release, one batch PR (#892). The Agent panel's header puts the agent's tile and its subagents' faces as a grid on the left and the figures on the right, the new default look. A file tab shows Markdown and HTML side by side with their source, highlights code in a chunk loaded only when a code file is open, draws CSV as a table and shows pictures. A session on a model with no price shows its cost as unknown, or as a partial figure with a "+", never $0.00. The return to the original provider after a usage limit resets survives a restart (migration 0081). Caprock's MCP server installs as a Claude Code plugin from this repository's marketplace, with a launcher that finds the app's binary or says where to get it. Two tests that failed under load were made deterministic, and the Go dependencies were bumped (SQLite among them).

### 2026-11-06 — 0.173.0: older tool output stored compressed when switched on, the iPhone app offered where iPhones arrive, a compact subagent block

A minor release, one batch PR (#889). Older tool output can be stored zstd-compressed while Caprock is idle, off until switched on under Settings → Storage, with the saving measured on the user's own database and a quiet hint in the sidebar footer when it would free 300 MB or more ([ADR-093](08-decisions.md)); on the owner's database it took 2.5 GB to 1.5 GB. The Context meter shows a compaction running, how long it usually takes and the size before it, including one started from the terminal. The subagent block in the Agent panel is about half as tall, with three compact layouts. On the phone, Attach offers Photos and Files. Desktop Settings use the phone's large, clear controls. Use on your phone offers Caprock for iPhone as a QR that opens the App Store; m.caprock.dev shows Safari's App Store banner; the pairing link opens the iOS app from its next build.

### 2026-11-06 — 0.172.0: a new chat on the phone picks who works and where, a morning summary in Telegram, a calmer sidebar

A minor release, one batch PR (#887). On the phone, Chats → New chat asks who works (Claude, another sign-in, DeepSeek or Kimi when a key is set, Codex) and where (just a chat, a recent folder tagged Work or Personal, or another folder), then opens the chat with a line naming the folder it sees and the provider that gets what it reads ([ADR-091](08-decisions.md)); the Chats list filters by the tag. A morning summary in Telegram, off by default, sends once a day at the time the user sets: important mail, what agents did overnight per project, and what waits for the user, with buttons to the phone page when it is reachable ([ADR-092](08-decisions.md)). The sidebar puts the actions in one band, lists the open tabs with their phase (working, needs you, done, failed, idle) and their ⌘ digit, folds projects and recently closed, and makes the Today line one hideable row. The pairing screen links the iPhone app on the App Store.

### 2026-11-03 — 0.171.0: continue at a usage limit on another provider, Claude's new plan names

A minor release, one batch PR (#884). When a Claude Code session Caprock started stops at its 5-hour or weekly limit, a quiet line under the terminal says when the limit reopens and offers to continue on another Claude sign-in, DeepSeek or Kimi — the same conversation, resumed with its full context — or Codex, a new session that starts from a summary ([ADR-090](08-decisions.md)). Settings → When a limit is reached can do it automatically in an order the user sets, with a note and Undo, and move the session back after the reset. Kimi joins DeepSeek as a Claude Code provider on the user's own key (api.moonshot.ai, the model ids from Moonshot's Claude Code guide, no price shown because none is published). Checked live with a Kimi key on 2026-11-03: a session continued on Kimi answered with what was said before the move. Claude's plans read Max and Ultra (formerly Max 5× and Max 20×), and an account with no five-hour window shows the week alone. A session on a model with no published price shows its cost as unknown rather than $0.00.

### 2026-11-02 — 0.170.1: the macOS installer window, styled at last

A patch release, one batch PR (#882). Tauri's bundler skips the Finder AppleScript that lays out the .dmg window whenever `CI=true`, so no .dmg built on GitHub (0.97.0 to 0.170.0, all checked) carried a `.DS_Store`: Finder showed neither the background nor the icon layout. The .dmg is now built with dmgbuild (pinned with hashes), which writes `.DS_Store` directly from `bundle.macOS.dmg`; `scripts/app-dmg.sh check` parses it on the mounted image in CI and in the release, and fails without the window size, the background and both icon positions. Also a test race in At a glance's share test fixed.

### 2026-11-02 — 0.170.0: the installer window with the characters, the all-time strip as tiles

A minor release, one batch PR (#877) of #876 and feat/dmg-crew. The macOS `.dmg` opens on graphite, headed *Your agents are waiting* / *Drag Caprock onto Applications*, with four of the app's characters round the dotted arrow and a pale plate under each icon's name, since Finder draws the names in black (owner's pick of three looks, 2026-11-01). The all-time strip on Now is a row of tiles like Cost's Totals, sized by its own width, with the buttons wrapping under it on a phone; the empty subagent frame says *no subagents · 1h* on one line.

### 2026-10-31 — 0.169.0: subagents as faces, the update card updates in place, share never hangs

A minor release, one batch PR (#874). The Agent panel's subagent frame is drawn with the brand characters: Chart of faces (the default — the hour as twelve five-minute columns of stacked faces, the peak with its time, one face standing for several above a peak of six), Crew and Numbers, switched by three dots and remembered per viewer. In the desktop app the "Caprock vX is available" card on Now is the status strip's one click — Update — Restart with a progress bar, Try again on a failure — instead of a link to the release page. The session chip reads *uptime 8d*. The share sheet no longer hangs on Drawing…: it waits at most 6 s for the period's figures and says so, embeds fonts from the page instead of fetching them from the daemon, and every share drawing gives up after 30 s with a message; At a glance, All time, Last 30 days, Compactions, Hermes Agent and the Lifetime panels gain the panel share button.

### 2026-10-31 — 0.168.0: cost and saving of every compaction, Sonnet 5.5 cache-read price

A minor release, one batch PR (#872) of #870 and #871. Every compaction is stored as a stat (migration 0077): its estimated cost (the context before, read from the cache when the last call was within the cache's life and sent again in full when not, plus the summary as output, at the session model's list prices) and its estimated saving since (the dropped tokens at each later call's cache-read price until the next boundary), both marked ≈ because Claude Code records no usage for the summary call. Compactions already recorded are filled in once on the first start. The Agent panel's Context shows the latest one on one line with a curve of the saving since; Cost and Week gain a Compactions panel (count, cost, saved, net). New `GET /v1/stats/compactions`; `GET /v1/sessions/{id}/compaction` gains `estimate`. The pricing table (2026-10-31.1) prices Claude Sonnet 5.5 cache reads at $0.10 per million tokens from 2026-10-07 with a one-time correction, and adds a GPT-6.1 Terra row.

### 2026-10-30 — 0.167.0: reasoning effort in the Agent panel, cleaner shared panel images

A minor release, one batch PR (#868) of #866, #867 and #865. The daemon keeps the newest reasoning effort Claude Code's hooks report per session (migration 0076) and returns it with the session; the Agent panel shows it beside the model ("Opus 5.5 · xhigh"), nothing when unknown. A shared panel picture leaves out the panel's controls (fold chevrons, help, hide and share buttons, hover-only links), and with project names hidden it also hides name parts (folder, repository and GitHub slug), branch names and, in activity lines, file paths and file names. The shim's timing test starts the built binary once untimed first, so a first-launch scan on Windows is not counted as the shim's time.

### 2026-10-30 — 0.166.0: fold folders in the Files tab, plan limits as bars when folded, a compact Agent panel header with a subagent chart

A minor release, one batch PR (#863) of #860, #861 and #862. The Files tab opens a folder in place with → and folds it with ← (← inside a folder jumps to it), with a chevron for the mouse; nested rows keep git marks, compare tints, marks and every action by their path from the root. The Plan limits panel, folded, keeps one small bar per limit window in its header row (label, percent, reset; labels and resets drop first on narrow widths) instead of an empty row. The Agent panel's header is about half as tall: the agent's own small icon (which opens the face picker), the name once, state and permission on the name row, burn rate beside a framed chart of subagents per minute over the last hour (`GET /v1/sessions/{id}/subagents?hour=1`, no migration), and model, context and start as chips; the separate "no subagents running" line is gone.

### 2026-10-29 — 0.165.1: the app keeps a running daemon through brief check failures

A patch release, one PR (#858). The desktop app showed "the daemon stopped" and back dozens of times a day while the same daemon ran for 15 h on a loaded Mac: any refused or reset `/healthz` probe, or a slow `/v1/status`, counted as a stop on the first try. A daemon found running is now kept through a run of failures shorter than 5 s (`ERROR_GRACE`), or 20 s of slow answers (`SLOW_GRACE`); `/v1/status` no longer decides anything. A real stop is still seen at once: `runtime.json` gone or naming another daemon, or, on macOS and Linux, its pid no longer alive. Every transition to stopped writes its reason to `app.log`; recovered hiccups are summed into one line per 10 minutes.

### 2026-10-28 — 0.165.0: a two-panel Files tab that sees what an agent changed, share any panel, the session's configuration in the cockpit

A minor release, one batch PR (#856). The Files tab (ADR-089): two panels, the main checkout beside an agent's worktree, Compare tinting what differs and what is on one side only, a "what <agent> changed" filter, a quick view with a main → worktree diff, and copy, move, new folder and delete to the system Trash only (macOS Trash, Windows Recycle Bin, the freedesktop trash on Linux — the real Recycle Bin move ran on Windows CI), each behind a confirm; confined to the project's own folder and its linked worktrees, with every write refused for paired devices; a Norton look per viewer; ⇧⌘X. Every figures panel on the dashboard can be copied or saved as a picture or Markdown with project names hidden by default; posting reuses the share-card flow, no new outbound call. The tab in front is framed in the accent, the Dashboard tab stays findable, the Pipeline tab closes from behind and stays closed; the cockpit shows the model, context fill and live subagents by type instead of a large agent name. Also the CI speed-up (the Windows go leg split in three, code jobs skipped on docs-only PRs), the iOS export-compliance fix and the Repos panel's last column kept inside the panel.

### 2026-10-28 — 0.164.1: a terminal tab left in the background gives its GPU memory back

A patch release, one PR (#851). Measured in the real app window (snapshot build, preview daemon, a read-only copy of the database, eight `bench/fake-claude` terminal tabs, a long chat and the Dashboard): a terminal pane hidden for five minutes (`HIDDEN_WEBGL_MS`) now drops its WebGL renderer even when it is one of the three kept hidden, and every dropped renderer gives its context back at once through `WEBGL_lose_context` (`lib/termgl` `disposeWebgl`), in both terminal components. After 25 minutes idle the WebContent graphics memory went from 125 to 80 MB and the whole app from 478 to 432 MB; coming back to a tab redraws in the frame it appears. The measurement scripts are in `bench/window-memory/`, the breakdown and the proposals left open in `.ai/04-ui.md` § What the window keeps in memory.

### 2026-10-28 — 0.164.0: start an agent on another computer, and the iOS app ready for the App Store

A minor release, one batch PR (#849). My machines Phase 2 (ADR-067 amended): New agent gains a Machine picker when another computer is linked — folders, folder check, agents and models come from that computer and the agent runs under its daemon, with offline, not-allowed, missing-folder and bypass-consent answers in words; the sidebar's Computers, Now's *On other computers* and notifications tagged *· on <name>* make one list, with prompts pushed over the relay channel while a window is open (no remote Approve/Deny yet). Contract: `GET /v1/live?types=`, `GET /v1/machines/sessions` (loopback-only), a `machines` frame, notify frames with `machine`; frames from another computer never reach a paired device; no migration. Proven by a smoke test with two real daemons, temp HOMEs, a local relay running the hosted relay's code and the fake `claude`: pair, list, folders, spawn, type, a needs-you prompt in 52 ms, offline — on all three OSes in CI; not yet on two physical computers (OQ-17/18). The iOS app (ADR-083 amended: 1.0 without push) is merged: it bundles today's phone page, the demo matches today's phone home, `ios-release.yml` signs and uploads by hand once the owner supplies an Admin key or a distribution certificate, and `ios-app/store/` holds the listing; nothing is uploaded yet, and the camera scanner and on-device dictation are unverified outside a real iPhone.

### 2026-10-28 — 0.163.1: a slow daemon is not a stopped one

A patch release, one PR (#845). On the owner's Mac at load average 280–330 (an Xcode build beside test runs) the app's `/healthz` recheck exceeded its 800 ms timeout, and the window flipped to *The Caprock daemon stopped* dozens of times in an evening while one daemon (the same pid) ran for 8.5 hours. `discovery::recheck` now keeps a daemon whose check times out for 20 s (`SLOW_GRACE`); a refused connection is still gone at once, and silence past the grace is gone too. Covered by a test with a listener that accepts and never answers.

### 2026-10-27 — 0.163.0: a queued message survives its session, a dev server opens on a phone, and the window keeps less

A minor release, one batch PR (#841) of five branches. Queued messages (ADR-053 amended, migration 0075, `POST /v1/agents/{id}/queue/resend`): a process that ends keeps what it was never sent as *Not sent: the session ended* with Send to a new session (resume when possible, else a fresh session in the same folder), Copy and Delete, cleaned after 7 days; SessionEnd alone no longer touches the queue, and `/clear` or a compaction moves it to the successor — before, a `/clear` dropped every message behind it. Checked with a real `claude` on a preview daemon that an exit keeps the message; the resend path is covered by Go tests and an e2e run with the fake `claude`. *Open on my phone* (ADR-087): the phone-mode device bar shares one local dev server on the Mac's Wi-Fi address behind a 32-byte token, through a proxy that rewrites Host, Origin and absolute localhost URLs; HTTP and live reload checked with Vite 6 and Next 15 in headless Chromium, not yet on a physical phone; stops on demand, after 30 min idle or 8 h. The window keeps slim Live pulse events, copies sliced strings and bounds the chat, timeline and agent-panel lists: JS heap after 30 minutes 51.9 → 29.5 MB in headless Chromium against the same live daemon (the WebKit footprint is not yet measured). A pull request with red checks no longer reads *ready to merge*, and the folded CI line says *merged* for a finished one. Two flaky tests fixed: AppShell's *Continue here* raced the session list, and the brain-write time bound is skipped on Windows runners.

### 2026-10-27 — 0.162.0: the shared post shows the chosen card, the phone shares it, and the upgrade says what it skipped

A minor release, three PRs. #836 (ADR-086, migration 0074): pressing X, Threads or LinkedIn uploads the exact card the user chose, through the daemon (`POST /v1/share/card`), to caprock.dev (`POST /api/card`, caprock-web #219), and the post carries the card's link, so the site's preview is that card — rule 4 now lists it as the third on-click send to caprock.dev. Copy, Save, Share… and Telegram never upload; a failed upload falls back to the clipboard and ⌘V; a shared picture can be removed from the after-post box or Settings → Privacy. The phone home gains Share your week, which hands the card to the OS share sheet with no upload. Checked against the live site on 2026-10-27: an upload returned a `/c/<id>` page with `og:image` 1200×630 and `summary_large_image`, and the delete answered 204 then 404; the preview inside Threads and X is not yet seen. #837 records when migration 0073 skipped its safety copy (free vs needed) and shows it on Now, Status and `caprock status` for 30 days, and History, Memory and session pages say older history is still loading while the move runs. #838 deflakes two ChatView wall-clock tests and the git-maintenance race in `internal/projects` tests.

### 2026-10-27 — 0.161.0: compact a session's context, and events name their session by an integer

A minor release, two PRs. #834 adds the free Compact context button (ADR-085, superseding "compaction is the paid lever"): it types Claude Code's own `/compact` through the message queue into a session Caprock started, and shows the measured before → after from the transcript's `compact_boundary` line (`preTokens`, `postTokens`), stored as a `context.compacted` event. Checked on a real Claude Code session on 2026-10-27: 41.4k → 10.1k tokens, the conversation carried on. #768 (an outside contribution) makes `sessions.sid` the integer key events carry (migration 0073); events move from `events_legacy` in the background. On a copy of the owner's 2.26 GB database the first start took 11.9 s (10.6 s of it the safety copy) and the move about 3 min 15 s, with every compared figure identical.

### 2026-10-26 — 0.160.0: the share post says the figures

A minor release, one feature PR (#829) plus three Dependabot bumps (#830 Go modules, #831 GitHub Actions, #832 vite). The share sheet writes the post from the period's figures (postText in ui/src/lib/week.ts): the card's headline, its other counts, the active days and the agents that did the work, with no dollars and no link. After X, Threads or LinkedIn opens, a box lists the steps — the card is on the clipboard, the post is open, press ⌘V (Ctrl+V off macOS) in the post — since a web post box cannot be handed a picture (owner, 2026-10-25: he expected the card in the post).

### 2026-10-25 — 0.159.1: the post gets the card the user chose

A patch release, one PR (#827). X, Threads and LinkedIn posts no longer carry a caprock.dev link, which made Threads draw the site's dark preview in place of the paper card the owner chose; the card itself says caprock.dev. After the site opens, a large line under the destinations says the card is on the clipboard and to press ⌘V (Ctrl+V off macOS) in the post.

### 2026-10-25 — 0.159.0: an honest week card to share, plan dollars and limit share, one Free up memory button

A minor release, one PR (#825). The week card counts pull requests from GitHub (a one-time backfill reads the period's missing pages), puts the plan multiple beside the PR count, and shows the same figures in landscape and portrait; it is shared from a session, the File menu and the sidebar, with a Sunday reminder. Every API-price figure carries what it is in plan dollars and as a share of a week's limit (ADR-084), and a pull request a script made is charged to the session that ran it, so releases show their cost (0.158.0: – before, $32.09 after). One Free up memory button replaces Clean up and End idle agents, and a tab whose agent it ended shows the conversation with Continue at once. Caprock Mail is no longer offered as a process to stop, and a row's ⋯ menu is no longer clipped by its list.

### 2026-10-24 — 0.158.0: Pipeline counts a closed pull request right, Second Brain skips root and home sessions

A minor release, one PR (#823). A pull request closed without a merge is no longer drawn in flight as open, its number is not printed twice, and its cost counts once and in the 14-day agent total; with no merge or no cost in 14 days the Flow says "–" and why instead of 0.0/day or $0.00. Second Brain never reads a session started at the disk root or in the home folder itself — scheduled jobs, 975 of them on the owner's machine — and its sidebar line at the daily limit fits a 14-inch screen. The README leads with what Caprock lets you watch.

### 2026-10-24 — 0.157.0: Second Brain skips automation, a session that exits at once says why

A minor release, one PR (#821). Second Brain no longer reads sessions a scheduled job marks `automation` when it starts, nor folders listed under Settings → Second Brain *Never read these folders* (a scout every 15 minutes had put 348 run notes into it in a week). A session Caprock starts that exits at once keeps its exit code and last lines (`session_exits`, migration 0072) and its tab shows them with Try again, instead of retrying a connection to a process that is gone; *Continue here* starts in the folder the conversation began in. Lifetime offers to keep Claude Code's transcripts past its 30-day default (`cleanupPeriodDays`).

### 2026-10-24 — 0.156.0: the status strip holds service things only

A minor release, one PR (#817). The app's status strip holds service things only: the session in front's model, context, next-call price and cost, and today's spend left it (the cockpit and the sidebar's Today strip carry them); what the session's processes use stays. On a 15-inch screen the update offer and its download no longer wrap onto two lines, and a paid plan reads *Premium*, the plan and its end date in its tooltip.

### 2026-10-23 — 0.155.0: any file from the phone, a visible way to the full dashboard

A minor release, one PR (#814). The phone's attach buttons (session chat, Home dock, Save sheet) take every file type Caprock's paste endpoint accepts — Markdown, text, PDF, office, data and source files as well as photos — and send a document into a session by its path, as a file dropped on the desktop is; a refused file gets one short line. The faint *Full dashboard* link at the bottom of the phone's Home is a row that says what is behind it: a new session, every project and session, settings.

### 2026-10-23 — 0.154.2: the phone preview, checked in the real app

A patch release, one PR (#812). Phone mode was checked in a real macOS build of the app with window snapshots, and three defects found there are fixed: a new tab on an address nothing answers no longer flashes a white rectangle first, the page is shown only while it fits inside the window (shrinking a rotated phone drew it past the edge), and the page lays out at exactly the device's CSS size (393×681, not 393×680; 393 wide side by side, not 392).

### 2026-10-23 — 0.154.1: 0.154.0 as published

A patch release, one PR (#810). v0.154.0 was tagged but never published: a local `ui/node_modules` link had been committed with it, and goreleaser stopped on the dirty tree. The link is removed and `.gitignore` ignores `node_modules` as a link too; the tag stays where it is. This release carries everything listed for 0.154.0.

### 2026-10-23 — 0.154.0: Second Brain spend in the Dashboard's style, a folded CI line that is never stale, the phone preview fits its tab

A minor release, one PR (#808). Second Brain's *Last 14 days* is built from the Dashboard's pieces: big figures, its bar-chart style, and a top-5 projects list with shares. The folded cockpit CI line is read while folded and drawn only from a fresh read; it had shown a pull request merged 11 h earlier as still running. Phone mode draws the page scaled to fit the tab instead of past the window, and a page nothing answers shows that, with Retry, instead of a white page. A late Telegram button-press mark can no longer overwrite a module's newer edit, and two Windows tests that measured the runner now assert the property itself.

### 2026-10-23 — 0.153.0: the most expensive work over a month or all time, Second Brain spend by project

A minor release, one PR (#804). The Pipeline's Most expensive reads local data, not only the board's newest 50 pull requests: the pull requests agents recorded, the repository's own v-tags (a release's pull requests are the `(#N)` merges since the tag before it), and the pull request headers GitHub already sent, kept in the new `github_prs` table (migration 0071). A switch shows the last 30 days (the default) or all time. Second Brain's 14-day spend chart stacks each day by its three biggest projects and Other, and each project row carries a bar of its share.

### 2026-10-23 — 0.152.1: Second Brain stops re-reading a project-less session

A patch release, one PR (#803). Sessions started at the filesystem root had the project "/", which normalised to an empty name; the rejection failed the whole read and wiped its record, so the same sessions were sent to Claude about every 30 s for 13 hours on the owner's machine, outside the daily token limit. Such sessions are now read with no project, one bad item never fails a read, a read that cannot be saved is recorded with its tokens, and the strip says failures in plain words.

### 2026-10-23 — 0.152.0: drags you can see, the costliest work, Mail sign-in recovery

A minor release, one PR (#801). A dragged tab or sidebar row follows the pointer and its neighbours open the slot it will land in; the Pipeline page lists the five most expensive pull requests and releases of its window by recorded agent cost; Mail recovers failed or expired OAuth sign-ins, reconnects an account from Settings without removing its mail, and explains timeouts and iCloud refusals; the memory item reads "This Mac".

### 2026-10-22 — 0.151.0: tool statistics without reading payloads

A minor release, one PR (#798). Migration 0070 adds tool_fields: what the Tools screen and the subagent rows need from a tool call is stored once when the call is written, so neither reads the payload JSON any more, which unblocks payload compression (#672). Calls stored earlier are filled in the background, newest first; until then the readers take those rows from their payloads as before, and open stays fast.

### 2026-10-22 — 0.150.0: a page on three phones at once, quieter alerts, secrets kept out of Second Brain

A minor release, one batch PR (#797). A local dev-server address in a terminal gets "Preview on phone", which opens the page beside the terminal in Phone mode with Touch on, and "Side by side" shows it on iPhone SE, iPhone 16 and Pixel 9 widths at once with a cut-off mark where the page overflows. The update card folds into a status-bar item. Second Brain removes card numbers, IBANs, keys, tokens and labelled passwords before anything is sent or saved, and scrubs stored memories once. Print-mode runs are no longer offered for Continue after a restart, browser observation steps no longer count as loops, the weekly report panel stops showing a stale failure, the memory popover never shows an app larger than its group, and the Week screen shows the subagent saving as figures.

### 2026-10-22 — 0.149.0: the Mac's memory on the status bar, no crash on a drop, a self-repairing start

A minor release, one batch PR (#794). The status bar shows the machine's memory and pressure, flags an agent grown past max(3 GB, a fifth of RAM), and offers to end idle agents Caprock started or restart a heavy one fresh, conversation kept. A Finder drop of an iCloud item no longer aborts the app (wry and tao unwrapped the dragged names; patched copies until upstream fixes it). The app adopts a daemon the login service already started instead of dead-ending, tabs of sessions whose process is gone stop reconnecting and offer Continue, and a release daemon refreshes its hook shim and repoints Caprock's own hook and statusline entries. Each inspector opens on its own session's spend. Hidden terminal tabs trim their scrollback after ten minutes, the daemon sweeps stale answer-cache keys and gets a soft memory limit.

### 2026-10-22 — 0.148.0: the phone mirrors the tabs, Second Brain finds and keeps current decisions

A minor release, one batch PR (#792). The phone's Continue list shows the Mac app's open tabs in tab order (`GET /v1/tabs`) and rows no longer move with activity. Second Brain reads long sessions in chunks instead of keeping only the newest part, catches up on text skipped before, leaves machine-made turns out, adds English keywords (and re-tags older memories), ranks search by whole words with synonyms, marks a decision a newer one supersedes, hands new sessions the current decisions, and shows its own token spend. `caprock mcp` can be connected to Claude Code and Codex with one click. Modules can edit and pin their Telegram messages and show a count in their sidebar chip. "What happened" is back, new shells hint at ⌘T/⌘W, Hermes sessions continue in a tab, and a file dropped from a temporary place is copied off the main thread.

### 2026-10-22 — 0.147.0: modules on Telegram, a clear Telegram status, Apple Mail import

A minor release, one batch PR (#790). A module can send a message through the owner's paired Telegram bot, with buttons and replies written to its own store (`POST /v1/x/<id>/telegram`), and show a Caprock notification that opens it (`POST /v1/x/<id>/notify`); ADR-076 is amended. Saving a bot token clears the last alert failure and says to send a test alert, and an idle bot explains that it reads nothing. Mail's import says plainly when macOS keeps Apple Mail's account list from Caprock (Full Disk Access) and offers iCloud through a guided app-specific password. The inspector's folded rows shorten instead of clipping mid-word, and the Codex race tests no longer time out.

### 2026-10-22 — 0.146.0: needs you or done, memories moving, /clear keeps the tab

A minor release, one batch PR (#788). A session whose turn ended is now Needs you (a permission prompt, a question, a plan to approve, a stop on an error, or a last message that asks, marked as a guess) or Done, and Home, the sidebar, the tray, notifications and the phone follow it; a guess can be corrected with "needs me?". Second Brain shows memories moving: one silver-thread wisp per read and per handoff, throttled and only on real events, and the faces on its card are the agents read in the last 24 hours with their counts. After `/clear` an open tab follows the session that continues it, with the earlier part above a divider. ADR-083 records the native iOS app direction.

### 2026-10-21 — 0.145.0: phone mode for browser tabs, a clearer phone

A minor release, one batch PR (#785). An in-app browser tab can show its page at a phone's size (iPhone 16, iPhone SE, Pixel 9, Galaxy S24 or custom) with that phone's user agent, rotation, bars and touch, behind Settings → In-app browser. The phone home folds its sections, keeps New chat filled, and shows a Limits line from the new `GET /v1/stats/limits`. A phone that loses its network says so in large type and reconnects by itself; Pair again shows only when the phone was removed. Every http(s) link in a chat is tappable, and a terminal attached at a narrower size waits for the program to redraw before its repaint, so glyphs no longer go missing.

### 2026-10-21 — direction: a native iOS app (ADR-083)

The owner decided to build a native iOS app now; Android stays on
`m.caprock.dev` for later. The app is the free phone remote (the `ui/` screens
built with `--mode remote`) in a Capacitor shell, with camera pairing,
on-device voice, Face ID and push in the first version; no in-app purchase;
a demo mode on sample data for review; TestFlight to the owner, then the App
Store; builds on GitHub's macOS runners. A docs-only spike compared Tauri v2
iOS and Capacitor plugin by plugin and chose Capacitor (push and its
Notification Service Extension, speech, keyboard). Open: what a push may
carry (`OQ-24`, recommendation end-to-end ciphertext) and review risk
(`RISK-11`). Nothing is built yet.

### 2026-10-21 — unreleased: idle untabbed sessions end by themselves

What `end_when_done` left open: nothing ended a session Caprock started that
no tab holds — a chat from Chats, Now or the phone, a Telegram `/new` or
forward, a continue, a relay, an attempt. The daemon now ends one that has
sat idle for `end_idle_after` (12 h by default; Settings → New sessions),
through the same End, and marks the row (migration 0067) so it reads *Ended
after 12 h idle — continue* instead of vanishing; a click, opening the chat
or a Telegram reply continues it with `--resume`. Tabs live in the browser,
so the app reports them (`PUT /v1/tabs`, kept in `open-tabs.json`). See
[03-contracts.md](03-contracts.md) § Ending idle sessions.

### 2026-10-21 — unreleased: `end_when_done` on `POST /v1/agents`

A script on the owner's machine started a Codex session with a prompt every
30 minutes; each did its job in about 4 minutes and then sat idle, because an
interactive TUI never exits by itself — 27 sessions, 94 processes, about 2 GB
in a day, and the Mac swapped. `end_when_done: true` (Claude Code and Codex,
with a prompt) ends the session the way End does once its turn finishes with
nothing waiting: Claude Code's Stop hook, Codex's `task_complete` read by the
importer (`codex.Ingester.OnTurnDone`). Opt-in per request, so no screen
changes. An idle limit for sessions the dashboard, the phone or Telegram start
followed the same day (the entry above). See
[03-contracts.md](03-contracts.md) § `end_when_done`.

### 2026-10-21 — unreleased: a database from a newer Caprock is refused (ADR-082)

`store.Open` reads `meta.schema_version` read-only before it sets a pragma
and refuses a database migrated past the binary's last migration: nothing
migrated, written or deleted, the file byte-identical (tested in WAL and
rollback-journal mode). The one-line refusal names both numbers and reaches
`caprock up`, the desktop app's failure screen and `caprock doctor`
(`database_newer`). Ships in its own release ahead of PR #768's layout
migration. See [ADR-082](08-decisions.md) and `RISK-10`.

### 2026-10-21 — unreleased: the phone walkie-talkie bar removed

Owner, 2026-10-21 (translated): "that panel with AI;DR, Stop etc. — we don't
use them and they only get in the way for now". Removed, unused and in the
way: the phone chat's one-row bar of 0.128.0 (speaker switch, + sheet,
hold-to-talk) and the latest answer's card (AI;DR, Read aloud, Continue,
Stop), with `lib/holdToTalk.ts`, `lib/readAloud.ts`, `lib/tldr.ts` and their
tests. The phone chat uses the desktop chat's field again (Keys, Photo,
language chip, microphone, Send). Report a bug is ⌘K only now; New chat is
on the phone home. The daemon's `POST /v1/events/{id}/tldr` and
`POST /v1/support` stay. See [04-ui.md](04-ui.md), the phone chat.

### 2026-10-20 — unreleased: Chat or Terminal in an agent tab

An agent tab in the app has a **Chat | Terminal** switch in the strip in
place of the single Chat button. Quick chats and other chats open on Chat,
project sessions on Terminal; a switch is remembered per session in this
window's storage. Chat is the existing `ChatView` (no second renderer) with
a reading column, plain-words tool lines and the raw keys folded; a question
with options and several prompts at once point to **Open in Terminal**. The
terminal stays mounted and hidden under the chat, so switching restarts and
types nothing. See [Chat or Terminal](04-ui.md) under § Chat.

### 2026-10-18 — unreleased: distinct Codex and ChatGPT identities

Restored Codex's original square-C glyph and cream terminal character at the
owner's request. ChatGPT imports use the existing OpenAI Blossom rather than
a generic speech bubble, in black or white. The DOM and share-card canvas
share the Codex stroke path. See [ADR-080](08-decisions.md#adr-080--codex-keeps-its-original-glyph-and-character-chatgpt-uses-the-openai-blossom).

### 2026-10-22 — unreleased: what Second Brain spends

A strip on top of Second Brain: the reads' tokens in the last 24 hours of
the daily limit, a silver bar, and their share of all Claude tokens Caprock
recorded; a catch-up line from the status's generic `catch_up` (fed today by
the backfill). A click opens 14 days per day and per project from the new
`GET /v1/brain/spend`. Dollars stay labelled API list price, as elsewhere:
the app has no way to tell API billing from a subscription. See
[04-ui.md § Second Brain](04-ui.md#2nd-brain) and
[03-contracts.md § Second Brain](03-contracts.md#2nd-brain).

### 2026-10-18 — unreleased: projects on the tablet home

The browser and installed web app expose Projects before Home's figures at
all widths, including tablets. Saved projects without sessions remain
visible; expansion opens live and recent sessions, including multi-repo
members. Archived projects and chats stay out. Navigation performs only
reads, with explicit retry states. Rotating to phone width no longer lets
the kept phone home clear the open session's address. See [Projects in the browser](04-ui.md#projects-in-the-browser).

### 2026-10-18 — unreleased: Mail folder cleanup

Spam gains a reviewed bulk move to Trash. Trash gains permanent cleanup by message age and local spam score, scoped to an account or all accounts. Preview and execution cover all synced messages and preserve the reviewed ID snapshot; scoped expunge refuses servers that cannot delete individual UIDs safely. Behaviour and API are documented in [04-ui.md](04-ui.md#mail-folder-cleanup) and [03-contracts.md](03-contracts.md).

### 2026-10-18 — unreleased: Second Brain graph display

- The graph uses the full canvas with a collapsible inspector, gentler
  centring, clearer links and display controls that preserve node positions.
  See [04-ui.md § Second Brain](04-ui.md#2nd-brain) for the interaction.

### 2026-10-18 — unreleased: Obsidian vaults in Second Brain (ADR-079)

Completed the paused import: machine-only management endpoints and a sheet on
Second Brain, automatic refresh, source markers and excerpts, separate note
counts and a per-vault choice to let agents use them, off by default. MCP
reads now apply that consent to graph search, node ids, neighbours and project
lists; mixed private sources are hidden from MCP rather than exposing their
search excerpts. Handoff keeps original session summaries while excluding
private note nodes; extraction excludes private imported topics.

Rooted reads refuse symlink escapes; unreadable walks preserve prior imports.
Manual refresh rereads files even when metadata stayed unchanged. Removing an
import preserves original memories, other sources and independent links,
including links adopted after import. Source files are never modified.
Migration 0062 preserves the existing graph while adding note provenance.

Local `make check` passed, including 3,439 UI tests and 20 script tests.
Changed Go packages passed race checks and three runs of changed tests;
Windows vet/test compilation and all 13 headless golden paths passed.
Setup and boundaries: [docs/obsidian.md](../docs/obsidian.md). Tests and the
synthetic measurement command: [13-testing.md](13-testing.md#obsidian-imports).

Measured 2026-10-18 on Apple M1 Pro, macOS/arm64, Go 1.27.1, with a synthetic
5,000-note disk vault (45,919 imported links). An initial whole-import sample
was 8.372 s and did not isolate the transaction. Three instrumented runs then
measured 4.149–6.511 s overall and 2.606–4.206 s for the scan transaction,
including begin and commit (`Result.write_ms`). Idle refresh was 72–96 ms,
a one-edit refresh 724–1,117 ms and removal 1.039–1.828 s. Each instrumented
transaction stayed below the five-second handoff gate, so this change keeps
one transaction. Timings varied with the machine's other work; these are
synthetic observations on this Mac, not a guarantee for another vault or OS.

### 2026-10-18 — unreleased: readable resource doctor

The resource popover now uses a 420 px layout, a short verdict, labelled
memory and disk totals, larger row text and values, and shorter explanations.
Values and Stop actions have a separate line so long titles do not squeeze
them. Technical details and the full breakdown stay collapsed. Process-stop
selection, confirmation and force-stop behaviour are unchanged.

Local `make check` passed, including 3,434 UI tests and 20 script tests.
A synthetic browser preview also passed at desktop and 390 px widths.

Validation also reproduced the unchanged large-diff pagination test timing
out at its default five seconds. Its three renders of up to 1,000 DOM rows
now have a per-test 15-second budget; all pagination assertions remain.

### 2026-10-18 — unreleased: agents can read Caprock through MCP (ADR-078)

Built `caprock mcp`, a free read-only stdio server with eleven tools for
Second Brain, handoff, recent sessions, summaries and prose, costs, GitHub
CI and loop alerts. It reads the running daemon's existing loopback API;
there is no new listener or write tool. Answers contain selected fields,
bounded text and credential-shape redaction. Settings has copyable Claude
Code and Codex commands, a full-path option and the disclosure that answers
enter the agent's conversation and reach its model. Status carries the
stable executable path. Setup: [docs/mcp.md](../docs/mcp.md); protocol:
[03-contracts.md](03-contracts.md#mcp-server); coverage and remaining
real-client checks: [13-testing.md](13-testing.md#agents-reading-caprock-over-mcp).

Local validation on macOS: `golangci-lint run ./...`,
`GOOS=windows go vet ./...`, `VITEST_MAX_WORKERS=2 make pr-check` and
`VITEST_MAX_WORKERS=2 make check` passed. The UI suite passed 3,434 tests in
358 files, and the headless-browser run passed all 12 golden paths. The
three-OS CI matrix remains for the release pull request; this branch was
pushed without a pull request.

### 2026-10-18 — unreleased: Mail's OAuth, ready for a real account

Sign-in with Google and Microsoft (PKCE, loopback redirect, XOAUTH2 for IMAP
and SMTP, refresh, the release wiring of the client IDs) shipped on
2026-10-14 (#552). Added now: removing a Google account revokes its grant at
Google (Microsoft has no endpoint for it; the confirmation says where), a Go
test that walks one account's whole life against a fake provider and fake
servers, and in [docs/mail-oauth.md](../docs/mail-oauth.md) the owner's
checklist and the real-account test. Still not done: the owner's Google and
Azure registrations and the three repository secrets, so release builds offer
app passwords only; no real Gmail or Outlook account has signed in yet.

### 2026-10-18 — unreleased: other computers in the app (ADR-067, Phase 1 PR3)

The last of Phase 1's three pull requests: from the MacBook, see and type
into the Mac mini's sessions. The app's sidebar lists each linked computer
and the sessions running there, tagged by its name; with none linked, one
quiet *+ Add a machine* row opens Settings → Computers (the owner's install
hook). A computer's screen (`#/m/<id>`) lists its running and recent
sessions; one opens in a frame of this dashboard whose `/v1/…` requests and
sockets are rewritten to `/v1/m/<id>/…` (the machine page), so the Session
view and its terminal are the ordinary ones. Settings → Computers: add by
link, rename, forget, check, offline / waiting for Allow / removed there /
refused in words, the steps for the other computer (install, `caprock remote
on`, `caprock pair --computer`, allow), and a link for another computer to
reach this one. `/v1/resources` gains `machine` (cores, one-minute load,
total and available memory; rule 8, contract in the same commit); the
New-agent *"This Mac is busy"* line is **not** drawn, because OQ-19 has not
been measured and nothing sets its thresholds. `bench/peer.mjs` measured
keystroke-to-echo through the local relay (2026-10-18, [21-app.md](21-app.md));
two real computers and the hosted relay remain OQ-17/OQ-18. Verified end to
end with two real daemons in sandboxes, `caprock remote relay` on loopback,
the branch's UI and Playwright's headless shell — pair, allow, the tagged
row, typing and the echo, a relay restart under the open terminal (it
reopened and resumed), offline, revoked, forget ([04-ui.md](04-ui.md) §
Other computers). Phase 2 is next: the Machine picker in New agent.

### 2026-10-17 — unreleased: import chats from Claude.ai and ChatGPT (ADR-074)

The owner (translated): his Claude.ai and ChatGPT conversations in one place
with Caprock's chats, "try to build chat sync". Researched first (OQ-22,
sources dated): neither service has a supported API that reads a consumer
account's history, and both companies' terms forbid automated access, so a
live sync is not built. Built: *Import from Claude.ai or ChatGPT…* on the
Chats screen (machine only) and `POST /v1/chats/import`, which reads the
export's .zip or conversations.json on this machine (`internal/chatimport`)
and files each conversation as a read-only chat marked with its service,
deduplicated by the service's conversation and message ids; deleted chats
stay deleted. No migration: the session's `agent`, `native_id` and the
events' `internal` flag carry it. Verified: Go tests on synthetic fixtures
(`testdata/chatimport`, both formats, a zip, re-import, delete), the API
route and the role table, the UI tests. Not yet checked against a real
export: the owner's own, on his machine.

### 2026-10-17 — unreleased: AI;DR, the daemon side (ADR-072)

The owner asked for an "AI;DR" button under an answer on the phone: the
answer squeezed to at most two short sentences. Built the daemon side: `POST
/v1/events/{id}/tldr` runs Second Brain's headless `claude -p` runner as a
plain-text request (Haiku, the answer on stdin, no session written), keeps
the reply in `event_tldr` (migration 0060) so a second tap makes no call,
shares one call between taps on the same answer, answers a short answer
with itself, and is open to a controller phone. The button itself is the
UI's, on its own branch.

### 2026-10-16 — unreleased: Chats, a kind of session (ADR-071)

The owner (translated): plain chats on the phone, stored, with the files they
make viewable; Quick chat one button with at most a model choice; chats
stored apart, marked, counted, hideable and searchable. The audit first:
Quick chat (⌥⌘N) opened a vendor/model chooser and then a terminal tab;
`<data_dir>/chats/<stamp>` held one folder per chat, but nothing in the
database said a session was a chat (the UI guessed from the path); the phone
home's composer always needed a project and a controller was refused
`chat`, so a phone could not start a plain chat; every list mixed chats in
with the work; there was no chat list, count, search, archive or delete.
Built: migration 0059 (`sessions.chat`, `archived_at`, backfilled from the
folder name); `/v1/chats` (list with counts and search, archive, delete that
stops Caprock's own process and removes the folder, files, one file served
sandboxed); `?chats=exclude` on the work lists; a phone may start, continue,
archive and delete chats (ADR-034 and ADR-037 amended for chats only);
`#/chats` and `#/chats/<id>` (ChatView, messenger layout, Files and a viewer
for Markdown, sandboxed HTML, PDF, images, with Download); a Chats section on
the phone home and a dock that starts a chat in one tap; ⌥⌘N and Quick chat
start at once and open on the conversation (*Quick chat with…* keeps the
chooser). Verified: Go tests (store, agents, api), the UI tests, an e2e
golden path (start, conversation, files, sandboxed HTML, archive, delete),
and screenshots at 390 px and desktop from a sandboxed daemon, looked at.
A chat's field says *Message…* and leaves out the coding quick replies (Run
tests, Commit). Left: sync with Claude.ai / ChatGPT is OQ-22 (plan only).

### 2026-10-16 — unreleased: feedback is one box

The owner (translated): "I want the feedback button as short as humanly
possible: just type what's wrong, maybe drop a screenshot, and send." The
form's three kind cards, required title and description became one focused
*What's wrong?* box whose first line is the title; the whole sheet takes a
dropped or pasted image (and the app's dropped paths); **Send** (⌘↩). The
kind, diagnostics, *Choose image…* and *Capture window* moved behind
*Details*. The draft is kept per viewer until sent; a sent report says
*Opened on GitHub — thanks* and closes; a browser that cannot be opened
keeps the words and offers Retry. The destination is unchanged — a
prefilled GitHub issue the user submits — because rule 4 allows a send to
caprock.dev only for a survey answer (ADR-062). Verified by the component
tests (type and send, ⌘↩ and Ctrl+Enter, paste, drop, the drop-paths event,
the draft after Esc, Retry); not yet opened in the real app.

### 2026-10-15 — unreleased: computers in the daemon (ADR-067, Phase 1 PR2)

The second of Phase 1's three pull requests. **The target:** a code *for a
computer* (`POST /v1/pair/code {kind: "machine"}`, `caprock pair
--computer`, which turns access from anywhere on and prints the link)
pairs a device stored with `kind: "machine"` that waits, `pending`, until
the owner allows it by name — the dashboard's card (`ComputerAsks`, the one
piece of UI in this PR), the prompt of `caprock pair --computer`, or
`caprock machines allow <name>` over SSH (`pending`, `deny`, `revoke` too).
Allowed, it passes the gate on `computerRoutes`, and the phone limits
(`phoneLimited`) are lifted for it; settings, pairing, the doctor's stop,
shutdown, update, hooks install and window-opening routes stay the
machine's. `DELETE /v1/pair/me` lets a device withdraw itself, and a
device's sockets — `/v1/live` included — close with 1008 the moment it is
removed or its role changes. **The controller:** `internal/daemon` opens
`internal/peers` on first use; `GET/POST /v1/machines`, `PATCH/DELETE
/v1/machines/{id}` and the `/v1/m/{id}/{path…}` proxy (ReverseProxy on the
channel, sockets bridged, the device subprotocol never echoed) are
loopback-only and on no device allowlist; `caprock machines ls|add|forget`.
On Linux, `caprock service install` and `pair --computer` say when
lingering is off. Tested by unit tests on every route for an allowed and a
waiting computer, the proxy against a stand-in, and
`internal/smoke/machines_daemons_test.go`: two real daemons in their own
homes, data directories and ports, a relay in the test on loopback, the
controller pairing by link, the target allowing it from its CLI, the fake
claude started, typed into and echoed through `/v1/m/{id}/…`, then a revoke
on the target closing the terminal with 1008 and the proxy answering
`revoked`. PR3 (the app) follows.

### 2026-10-15 — unreleased: Hermes Agent, observed and started (ADR-069)

A user asked for Hermes Agent. `internal/hermes` reads Hermes's
`state.db` read-only (`mode=ro`, busy timeout, never `immutable`), every five
seconds: sessions, prompts, replies and tool calls, and Hermes's own cost —
the provider's figure when Hermes says it is real, its estimate otherwise,
labelled by `cost_basis`, never re-priced. Hermes keeps usage on the session
row, so each pass records the difference from what Caprock holds; totals
equal Hermes's and a re-read adds nothing. Delegated subagents are filed in
their parent; branches, resets and compression continuations are sessions of
their own. Cron and gateway runs are marked background and split out on the
Cost screen's new Hermes panel. *New agent → Hermes* starts `hermes chat`
(argv from the real `hermes chat --help`, 0.21.6), linked to its row by folder
and the start time Hermes's id carries; `hermes model` is shown as the user's
own step when no model is set. Hermes gets its own glyph and teal, drawn here.
Tested on a fixture built from Hermes's own CREATE statements — mapping, cost
bases, subagents, background sources, linking, a missing and a locked
database; no real Hermes conversation was run and no real `state.db` row was
read (the owner's machine has none yet). Not read: a second Hermes profile,
per-model splits. See [24-hermes.md](24-hermes.md).

### 2026-10-15 — unreleased: one computer reaches another through the relay (ADR-067, Phase 1 PR1)

The first of Phase 1's three pull requests for *Caprock on every machine*:
the Go side of the phone's channel, so a daemon can be a relay client to
another daemon. `internal/remote/client.go` (`Client`: `RoundTrip`,
`OpenWS`, on demand with a 90 s idle close, backoff, states, relay counters;
`ParsePairLink`) and `internal/peers` (`machines.json` at 0600, a `Manager`
that pairs by link, carries requests and sockets as the paired device,
notices a revoke). The Host counts relay messages and bytes too (OQ-14).
Tested on a real relay and Host in-process, and by
`internal/smoke/machines_test.go`: the real binary as the target in its own
home and data directory, a relay in the test on loopback, the fake claude
started and typed into through the channel, the relay restarted under an
open terminal, and a revoke closing it with 1008. Nothing user-visible yet:
no route, no CLI, no UI, no daemon wiring — PR2 (computers in the daemon,
the target's computer pairing) and PR3 (the app) follow.
ADR-067 also records, from the parallel design in #677: a headless target
allows a computer with `caprock machines allow <name>` over SSH (and needs
`loginctl enable-linger` on Linux); PR3's install hook (*+ Add a machine*,
and "This Mac is busy — run it on …" once, from machine-wide figures in
`/v1/resources`); OQ-17–OQ-20, measured before any public claim, with the
pitch "this Mac stays responsive", not "faster"; and linking is free with no
machine limit, a hosted machine of ours parked.

### 2026-10-15 — unreleased: one changelog fragment per change

With eight to ten pull requests in flight, every one edited CHANGELOG.md's
`[Unreleased]` section. Git conflicted on them, and three times today merged
an entry silently into a section already released (#633/#634/#636 into
0.117.5, #649 and #651 into 0.118.0) because the release PR had shifted the
context lines; the landing queue's union merge of the section once left a
broken half-line. Now a pull request adds `changes/unreleased/<slug>.md`
(`kind:` front matter, then its bullets; format in `changes/README.md`) and
never touches CHANGELOG.md. `scripts/changelog.py` checks the fragments
(`make docs-check`), previews the next section, and at release assembles
them into `## [X.Y.Z] - date`, grouped in Keep a Changelog order, ordered
within a kind by when git first added each file, and deletes them. The two
entries that were under `[Unreleased]` are fragments now; assembled, they
are the section they were. The Work board's next-release list reads the
fragments at the default branch too (`relplan.Fragments`, one `ls-tree` and
one `cat-file --batch`), so Caprock's own repository does not go blank there.
A process change, not a product decision: recorded here and in
[06-engineering-rules.md](06-engineering-rules.md), no ADR.
### 2026-10-21 — 0.144.0: private modules on a paired controller phone

A minor release, one PR (#783). A private module (ADR-076) now opens on a paired phone the owner made a controller, over Wi-Fi or through the relay: the dashboard fetches the module's files itself and runs them in a sandboxed frame whose `fetch()` and images it forwards, only to that module's own files and store. A viewer phone gets nothing of modules; the admin key and installing stay on the machine.

### 2026-10-21 — 0.143.0: idle chats end, one-job agents end when done

A minor release, one batch PR (#781). An agent session Caprock started that no tab shows is ended after 12 hours with nothing typed, drawn or waiting (Settings → New sessions → End idle chats after: 2 h, 12 h, 24 h or Never); its conversation stays in the lists and continues from where it stopped. `POST /v1/agents` takes `end_when_done`, which ends a one-job Claude Code or Codex session once its turn finishes and nothing waits on it; on the owner's machine a script's Codex runs had left 27 idle sessions holding about 2 GB. The release workflow restores a Rust build cache warmed on master.

### 2026-10-21 — 0.142.0: the Mac app signed by Apple

A minor release, one batch PR (#779). The macOS app is signed with the Developer ID of CYBRIX LLC and notarized by Apple, so it opens without the unidentified-developer warning; macOS asks once more for the microphone and folder access the self-signed build had, because those grants follow the signature. A database a newer Caprock migrated is refused before any write (ADR-082), ahead of the storage-layout change in PR #768. The phone chat loses the walkie-talkie bar and the latest answer's AI;DR card and uses the desktop chat's field again.

### 2026-10-21 — 0.141.0: Recently closed, one view icon, no deck

A minor release, one batch PR (#777). The sidebar lists the last tabs closed under Recently closed, and ⇧⌘T brings the newest back, continuing an ended conversation where it stopped; the theme picker moves to ⌥⌘P and private modules open with ⇧⌘1–9 on a Mac. Running, no tab keeps the sessions the user started, and scouts, ops runs, temporary-folder and untitled sessions fold under one Background · N row. One quiet icon flips an agent tab between chat and terminal; the session deck and ⌘B are gone, its pull-request action, cost line and Pipeline link now in the inspector and the default branch's CI on the Pipeline page. The daemon reads less with a dashboard open (F17, F18: the Work board, plan pace, the status Memory line, subscription spend and task lists; migration 0066 adds a task-list index). On a phone, fields are 16px and the file viewer and reply tables stay inside the screen. Smoke tests no longer write a test token into the macOS login keychain.

### 2026-10-20 — 0.140.2: the app comes back by itself

A patch release, one batch PR (#775). After an in-app update on macOS the new version is started through LaunchServices, as a Dock click does, so its window comes to the front instead of waiting behind other apps. A white window recovers on its own: the webview reloads when macOS ends its content process, a page load that never finishes is retried, and a page that drew nothing shows Reconnecting to Caprock with a Reload button; each cause is written to the local app.log. A terminal whose WebGL context is lost falls back to the DOM renderer at once instead of showing a frozen screen, and the input box hint clears when the window loses focus.

### 2026-10-20 — 0.140.1: dependency updates

A patch release, one batch PR (#772) folding Dependabot's #757, #758 and #759: Go modules (purego, klauspost/compress, x/text, x/sync), the goreleaser action, and the dashboard's React, Vitest, jsdom and Playwright. No behaviour change.

### 2026-10-20 — 0.140.0: a chat that looks like a chat, Computers in three steps

A minor release, one batch PR (#770). An agent tab has a Chat | Terminal switch: quick chats open as a chat (bubbles, readable replies, one quiet line per tool call), project sessions on the terminal, the choice kept per session. Settings → Computers lists the connected computers first, asks what this computer is, and adds one in three numbered steps, the relay explanation behind (i). Closing a project's tabs ends its quick chats as ⌘W does, a tabless chat leaves the sidebar ten minutes after its last answer, and a chat's row carries its title and start time. On Windows and Linux a sidebar row shows one tooltip, not a key chip and a tooltip. PR progress bars end at merged, a release a quiet word after them. With a dashboard open, the 7-day, 30-day and all-time histories are counted at most once a minute instead of on every poll, which cut the database reads on a test stand by 63%. Lifetime's daily cost is drawn on a calendar (#769, thanks @SergeAx).

### 2026-10-19 — 0.139.0: a compact Release panel

A minor release, one PR (#766). The sidebar's Release panel gives a pull request's title the full width on up to two lines, says where it stands in words (CI 1/3, CI failed, ready, merged · not released) instead of five blocks, puts a blocked PR first, folds the branches that already sit inside a PR into its "+N branches", and lists only the branches without a PR, collapsed (owner, 2026-10-19: the titles were cut to a few letters).

### 2026-10-19 — 0.138.0: pick the subagents' model, a quieter app window, release branches that are really pending

A minor release, landed as one batch PR (#764). New agent gains "Subagents run on" (same as the session, Haiku, Sonnet, Opus) through CLAUDE_CODE_SUBAGENT_MODEL, with a Week-screen estimate of what Haiku would have cost (migration 0065). The app window was measured ([docs/app-window-footprint-2026-10-19.md](../docs/app-window-footprint-2026-10-19.md)): a hidden window stops receiving terminal frames, a flooding terminal paints at most every 33 ms with every byte kept, and footprint and shells come over the live socket. The release plan hides branches already on master (squash and batch merges included) and reads in two lines per branch. A brain write during a backfill no longer fails with SQLITE_BUSY, and a terminal holder exits on SIGTERM.

### 2026-10-19 — 0.137.0: forward Telegram messages to a session; key hints that read on Windows

A minor release, landed as one batch PR (#762). Messages forwarded to the paired Telegram bot go to a session Caprock started, or a new chat, as one message after one question (ADR-081, migration 0064), marked "from Telegram" in the chat; the agent's reply comes back to Telegram only when asked. On Windows and Linux the key hints no longer read "Ctrl@1" (a glyph the fonts lack) and no longer cover labels: a row shows its key on hover, and holding Ctrl shows them all.

### 2026-10-19 — 0.136.0: the phone fixed — Home as in 0.134, dictation never lost, chats show the agent thinking

A minor release, landed as one batch PR (#760). The phone Home is back to the active sessions (the project list is for tablets), with a Chats row and a one-tap New chat; nothing is wider than the screen. Dictation is never lost (seven paths fixed, a Not sent row with Retry) and its language can be picked; Send always sends, a busy agent's message going in by itself when the turn ends. A chat shows the agent thinking or waiting for permission, each message's Sending / Sent state, pasted text as a quiet block, and a reply whose words come on a later line at once (an "event_update" frame). AI;DR works through the relay. The release plan's status is one line. Performance: transcript and Codex backfills write in batches on the recorder's own connection (F7, F15), and a Codex turn's text no longer doubles after a failed pass.

### 2026-10-18 — 0.135.0: caprock mcp, Obsidian vaults in Second Brain, a lighter daemon on large histories

A minor release because it carries features, landed as one batch PR (#755) on top of the pull requests merged since 0.134.0. Coding agents can query Caprock through a read-only MCP server on stdio (ADR-078); Obsidian vaults are read into Second Brain, shared with agents per vault and off by default (ADR-079); the Second Brain graph gains layout and display controls; Mail gets a reviewed Spam and Trash cleanup; tablet Home shows projects and sessions. The Pipeline's Flow row is three cards (now, speed, agents); the release plan's rows read in plain words; a photo attached on the phone shows as a chip and goes in as the desktop's paste. Performance, from the post-0.134.0 profile: all-time history totals scan once and refresh in proportion to their cost (F13), and each session's summary reads are cached by its newest event and a change counter (F14, migration 0063).

### 2026-10-18 — 0.134.0: the first three fixes of the resource usage audit

A minor release of its own for performance, landed as one batch PR (#743); findings F1–F3 of [the 2026-10-18 audit](../docs/resource-usage-audit-2026-10-18.md). A Claude transcript record is read in bounded fragments (a 32 MiB record allocated 67 MB, now 17 MB); the terminal scrollback ring is a fixed circular array that allocates nothing per write when no terminal waits; a growing Codex rollout is parsed from its last checkpoint instead of from the start. Allocation figures are the evidence; timings were taken on a loaded Mac and are not claimed. F4–F12 are not started.

### 2026-10-18 — 0.133.0: other computers in the app, multi-repo projects, settings search, several subscriptions

A minor release because it carries features, landed as one batch PR (#741). Another computer's sessions open and take typing through the relay (ADR-067 Phase 1 PR3); a project can be made of chosen repositories (ADR-077); Settings gains a search and Telegram a three-step setup; several Claude and Codex sign-ins run side by side; the doctor watches Codex and old-install orphans; merged is the last step where a repository cuts no releases, and the release plan lists pushed branches and working subagents; a Codex terminal scrolls again after a reconnect; Codex is drawn with OpenAI's mark.

### 2026-10-17 — 0.132.0: copy an agent's update command, queued messages always submit, At a glance shows trends

A minor release because it carries features, landed as one batch PR (#738). An agent's update banner gets a bar to copy the command and open a terminal beside it; nothing from the terminal is run. Every message Caprock types into a session goes as a bracketed paste when the session enables it, with Enter as its own write and one checked retry (a Codex session kept a Tell the agent heads-up unsent). At a glance marks which way each share is moving, last 7 days against the 7 before.

### 2026-10-17 — 0.131.0: a slot for private modules

A minor release because it carries a feature (#733). The public build gains a generic slot for private modules: a signed admin key (Ed25519, ADR-076) opens it, a module installed from a local folder shows as a screen of its own and gets a document store (migration 0061). Without a valid key nothing is drawn, and every module route answers this machine only.

### 2026-10-17 — 0.130.0: the in-app browser returns as a beta, the Second Brain graph unfolds

A minor release because it carries features, landed as one batch PR (#734). The in-app browser returns off by default, as a window of its own over the tab instead of a child webview (ADR-075 records the 0.124.0 crash analysis), with Open in Caprock in the link chooser while it is on. The Second Brain graph unfolds from its card into a project-coloured graph with a side panel, and new thoughts fly in from their session. Highlight where you type gets a switch and a key. Release-plan rows open their session, and the Next release header speaks in plain words.

### 2026-10-17 — 0.129.0: hide a CI/CD repo, choose a browser for a link, import chats

A minor release because it carries features, landed as one batch PR (#731). CI/CD repositories hide in one click with Undo, and Repos rows open for more. "git could not be read" on busy repositories is gone: commits are listed without diffs and lines are diffed in kept batches under a budget. Shift-cmd-click on a terminal link chooses the browser it opens in. Closing a working agent's tab offers two equal, explained choices. Claude.ai and ChatGPT data exports import as read-only chats, on the machine only (ADR-074).

### 2026-10-17 — 0.128.1: 0.128.0, published

A patch release carrying 0.128.0 (#729). The v0.128.0 release run failed in its UI check on a phone Releases test that read a line before the data under it had arrived, so v0.128.0 was tagged but never published. The test now waits; the tag stays where it is.

### 2026-10-17 — 0.128.0: the phone walkie-talkie bar, AI;DR, report a bug, Halloween pumpkins

A minor release because it carries features, landed as one batch PR (#727). The phone gets a slim walkie-talkie bar: hold to talk, answers read aloud, and AI;DR / Read aloud / Continue / Stop on the latest answer. AI;DR squeezes one answer through the user's own claude, cached (ADR-072). Report a bug sends a report the user wrote to Caprock support, only on their click after the sheet names every field (ADR-073; rule 4 amended with the owner's OK). In October Claude's portrait can wear a pumpkin.

### 2026-10-16 — 0.127.0: end sessions from the phone, a release status on Pipeline

A minor release because it carries features, landed as one batch PR (#725). Every live row Caprock started can be ended from the phone (menu or swipe), and a chat from its sheet; when ending is not allowed the row says why. Pipeline's Next release panel opens with the release's own status: the version and why, its stages from merged PRs to published, unknown stages left neutral, and the last release. The version panel can check again right after a check.

### 2026-10-16 — 0.126.0: Chats, ⌘W closes the tab, and Waiting rows jump to the terminal

A minor release because it carries features, landed as one batch PR (#723). Chats are a kind of session (ADR-071): a list of their own with search, rename, archive and delete, one tap to start on the phone and the desktop, and the files a chat made shown beside it — kept out of the work lists. ⌘W closes the tab in front, not the window. A Waiting for you row opens that session's terminal in one click and names the session. The version panel says you are on the latest version and shows one button; the Premium chips are big enough to see.

### 2026-10-16 — 0.125.0: Premium shows the whole plan, Second Brain leads with what your next session gets, and Mail grows up

A minor release because it carries features, landed as one batch PR (#720). The Premium dialog shows the feature clicked, then the other seven as chips. Second Brain opens on what a new session in a repository would be handed, then recent memories; the graph is a card that opens full-screen. Update checks run every 15 minutes and when the window comes to the front, and their result shows beside the version. Every dashboard page names itself and leads back; every link that leaves is marked. The right panel's CI lists what is in flight, and the release plan uses its width with cost, CI per OS and what each PR waits for. Mail: the keyboard, AI sorting, a local junk filter, and a window of its own. `make e2e` runs the golden paths in a headless browser against a sandboxed daemon.

### 2026-10-16 — 0.124.1: no more crashes, drops always land, links in your browser

A patch release. On macOS 27 the app crashed twice in eight minutes: WebKit killed a page process at its pasteboard check and the app faulted shutting it down — both since 0.123.0's Page tab made the dashboard a child webview. The Page tab is withdrawn (ADR-070), so ⌘-click opens a link in the default browser again; the shell hears a drop as both the window's and the webview's event; a drop beside a terminal goes to the one used last, and one with nowhere to go says so (#715).

### 2026-10-16 — 0.124.0: every tab has a row, a Today card that folds away, and two more flakes gone

A minor release because it carries a change in behaviour. Every open tab now has a row in the sidebar, in Tree and Flat: a project or session hidden by hand shows while its tab is open, and hiding a project closes its tabs (#705). The sidebar's Today card has no Share button, folds to one line or hides from its × (#706). Two flaky tests turned out to be product bugs and were fixed at the root — a second machine check now waits for the one in flight, so a revoked computer is told so at once, and the template sheet keeps the card clicked before it finished loading — and `make pr-check` runs the whole UI suite (#709).

### 2026-10-16 — 0.123.1: a dropped file reaches the terminal again

A patch release. 0.123.0 turned on Tauri's `unstable` feature for the Page tab, which makes the dashboard a child webview of its window; Tauri then reports a drop to the webview, not the window, and the app listened on the window, so no file dragged onto a terminal arrived (#707).

### 2026-10-16 — 0.123.0: a Page tab, and CI that stops failing on its own

A minor release because it carries a feature. A web page opens inside Caprock in a Page tab, apart from the agents, in its own webview with no access to Caprock's commands; a hidden page is unloaded after five minutes; memory measured and recorded in ADR-070 (#702). The dashboard's commands are now granted to the dashboard's own view only, not to the whole window. Four flaky tests were fixed at the root — the daemon now waits for its background work before closing the database, a running clone stops on close, and a revoke reaches a relayed terminal while someone types — and `make pr-check` runs the race detector and a Windows build on what a branch changed (#701).

### 2026-10-16 — 0.122.0: Hermes Agent, a Markdown reader, Second Brain's progress, and a doctor in plain words

A minor release because it carries features. Hermes Agent is observed and started (ADR-069, #691). Markdown files read comfortably, with contents, copy-path and `@path` for another agent (#697). Second Brain shows its stage, N of M with a bar and what it gives (#698). "Caprock on this computer" says what is wrong in one line with one Clean up (ADR-059 amended, #695). The Pipeline shares its figures (#686), shows cost per agent-hour and team size (#687) and its count tiles open their pull requests with the reason (#694); the Second Brain graph looks like a knowledge graph (#688). One selected tab in the strip, and closing a tab asks only when an agent is working (#689). Live Pulse keeps money in one column and Telegram is always a share choice (#696). The phone shows release bars (#692) and can end a session under a pinned header (#693). Computers in the daemon, ADR-067 Phase 1 PR2 (#690); the dashboard bundle is built on master (ADR-068, #679).

### 2026-10-15 — 0.121.0: one selected row in the sidebar, a quiet Second Brain card

A minor release because it carries features. The sidebar's session rows are bigger, and only the tab in front looks selected — a waiting session is an amber dot and word, never a bar or a fill (a user report: "which tab am I working in?"); the Today card folds to one line or hides (#684). Second Brain's sidebar card is folded and quiet by default and says where its data is kept; the right panel's CI bars name their stages; a subagent's edits no longer raise a loop alert on its parent; the first click on an unfocused macOS window reaches the page (#682). The groundwork for reaching your other computers, ADR-067 Phase 1 PR1, ships with nothing user-visible (#678).

### 2026-10-15 — 0.120.0: Second Brain you watch being built, release plan, updates on their own

A minor release because it carries features. Second Brain starts in one click and shows its build live, with the living brain in the sidebar card (#656, #658, #668); the release plan with progress bars on the Pipeline, in the right panel and on Work, and right-panel sections that move (#664); hourly update checks, *Update automatically* in the desktop app and a *You're up to date* answer (#666, ADR-042 amended); the resource popover (#663); quick replies under owned sessions (#670); *Couldn't reach GitHub* in words plus a GitHub Status check (#669, ADR-066); the setup strip cut to two buttons (#665); the Pipeline picker lists only GitHub repositories (#667); the theme picker walks with the arrows (#671); a UTF-8 locale for every child process, so an agent's pbcopy keeps non-Latin text (#673); four superseded indexes dropped, 125 MiB on a contributor's 1 GB database, a first external contribution (#675); flaky UI tests fixed at their causes (#674). The first release assembled from `changes/unreleased/` fragments (#654); one entry merged before fragments existed (#656) had stayed under *Unreleased* and is moved into 0.120.0.

### 2026-10-15 — 0.119.0: Mail's assistant on your own subscription, projects from a template

Mail's AI assistant works with what you already have: your Claude Code,
Codex or Gemini CLI sign-in, an Anthropic, OpenAI, OpenRouter or DeepSeek
key, or a local model; *Automatic* picks the first one the computer has, and
one line says where the mail text goes. New project can start from a
template. Every Pipeline figure shows its last 14 days, the Pipeline has its
own tab again, and a paired phone finds its way back with an address, a QR
and Add to Home Screen.

### 2026-10-15 — New project from a template: the dialog

`TemplateProjectSheet.tsx` (Template · Project · Brief, [04-ui.md § New
project from a template](04-ui.md)), opened from New project's footer or ⌘K;
the job in `lib/useTemplateJob.ts` starts the agent when the operation is
done, with the sheet open or hidden, and saves a new template only then.
Settings → Project templates. The app's `read_dropped_text` takes a dropped
`.md` or `.txt` as the brief, only from the latest drop. Tested with vitest
(the steps, the disclosure on both paths, frames, Retry, the spawn, both
drops) and `cargo test` for the command and its ACL; rendered in a preview
daemon with a fake `claude` and no real `gh`.

### 2026-10-15 — New project from a template: the daemon side

`internal/templates` and seven routes ([03-contracts.md § Project
templates](03-contracts.md#project-templates), [ADR-065](08-decisions.md)):
the user's own template list in `project-templates.json`, inspecting a
template (its `TEMPLATE.md` marker, a `docs/<x>.md` it names, or the
defaults), and making a project from one through the user's own `gh` or as
a local copy, the brief written and committed, with retry and clean-up that
never deletes a GitHub repository. The op machinery is the clone's,
exported (`StartOp`, `UpdateOp`, `FinishOp`). Tested against a fake `gh`
(`testdata/fakegh`); the dialog followed (above).
(`testdata/fakegh`); the screen in the app is the next PR.

### 2026-10-15 — 0.118.0: Work, Pipeline in the dashboard, Sunlight, and keys named after what they open

A minor release because it carries features (owner rule, 2026-10-15: a feature is a minor release, fixes are patches). The Work page (`#/work`, ⇧⌘W) lists every piece of work on its way to a release, from `GET /v1/work` (ADR-064); the Pipeline is a page of the dashboard; Home's session rows take you into the running session and end an idle one Caprock started; the Sunlight theme, a theme picker that is never clipped, readable footer key chips, ⌘D/⌘P/⇧⌘T/⇧⌘W, a quieter Get premium and Second Brain drawn as a brain made of a graph. The changelog entries for #633, #634 and #636 had been merged into the 0.117.5 section by the landing queue's union merge; they are moved to 0.118.0, where they shipped.

### 2026-10-15 — unreleased: Work in the dashboard, and keys named after what they open

Work (PR C of the Work board) is a page of the dashboard: `#/work`, second
in its nav, kept mounted like the other screens, with Home's Work strip
above the Live pulse and *Open Work* in the palette. In the app a session
row brings its tab forward; a pull request's title opens the Pipeline with
its detail open (`&pr=`). It reads `GET /v1/work`, which lands with the
daemon half of the board: against a daemon without it the page says it
cannot reach the daemon and Home's strip draws nothing.

The keys follow the owner's ask to name them after what they open: ⌘D the
Dashboard (⌘0 stays), ⌘P the Pipeline (⇧⌘B kept as a silent alias), ⇧⌘W
Work, ⇧⌘T the theme picker; ⌘F and ⌘T stay Find and New shell. Off macOS
Ctrl+Shift+D, Ctrl+Shift+P, Ctrl+Alt+Shift+W and Ctrl+Alt+Shift+T. The
every-shortcut-on-every-OS suite presses each, and a new test fails when
two listed keys read the same off macOS. In the sidebar footer the new
keys go through the measured chip fit (a chip with no room is left out
whole), and ⇧⌘T opens the portalled theme picker.

### 2026-10-15 — 0.117.5: Mail on its own, a check that always ends, no console flashes on Windows

Mail opens on its own at `?mail=1` — the inbox and nothing else of Caprock —
and `app/mail-mac` builds a Mac preview app around it with Caprock's icon and
an envelope for the dot (local, not shipped by CI). Adding a mail account can
no longer hang on *Checking…*: a server that goes quiet ends the check within
30 seconds and says which one. Caprock no longer flashes console windows on
Windows, and typing a name in New project filters the folders. Second Brain says when it reads next, and its sidebar block and
*How it works* are shorter.

### 2026-10-15 — 0.117.4: terminals that draw right, a dashboard that keeps its place, Second Brain by name

A terminal no longer draws from a glyph atlas another tab rebuilt, and it
measures its font again once the font has loaded, so the app no longer opens
on a terminal with stretched letters after an update. The dashboard keeps its
scroll and open rows when you switch away and back; ⌘0 again goes to Home,
the screen once called Now. A loop alert says what happened and can tell the
agent. Brain is called Second Brain, with its own icon and one line on what
it is.

### 2026-10-14 — 0.117.3: Pipeline, and Second Brain for everyone

The PRs & CI page is now Pipeline: one list of pull requests with full
titles, labels and the journey Open → CI → Merged → Released, the cockpit
shows each as a four-step bar, and ⇧⌘B opens the page as a tab. The board no
longer freezes on a slow GitHub read and always says how fresh it is. Second
Brain is free: no cap on memories, and the automatic build for anyone who
says yes ([ADR-063](08-decisions.md)).

### 2026-10-14 — Second Brain is free

Owner decision ([ADR-063](08-decisions.md), § Free): no cap on memories
dropped in by hand and no licence for the automatic build. The daemon drops
`brainFreeManual`, the `402`s and the engine's licence check; the status
loses `licensed`, `free_max` and `free_left`. The yes-first consent, the
daily limit and the 30-day backfill with its estimate are unchanged. The
dashboard drops the lock, the free-allowance banner and every Premium
dialog around Brain; the sidebar block starts unfolded and *How it works*
is a free explainer. The retired pre-order sale (ADR-062) is removed from
the offer strip, not just hidden.

### 2026-10-14 — 0.117.2: Second Brain complete, a phone that stays paired, updates that keep the microphone

Second Brain is whole: it builds itself from finished sessions once you say
yes, draws memories as a graph and has a Brain block in the sidebar
([ADR-063](08-decisions.md)); the pre-order strip is retired. A paired phone
stays paired through a relay restart, a daemon restart or a stray frame, and
one phone hanging up no longer drops the others. The macOS app is signed with
one stable identity, so the microphone answer survives updates after one last
prompt. The status moves the moment you answer, Today shows a 14-day trend,
Mail imports every account the mail apps on the computer can read, the phone
session bar is one 44px line with a dictation language chip, and selected text
stays readable in every theme.

### 2026-10-14 — 0.117.2: Second Brain drawn, and in the sidebar

The `#/brain` screen opens on a force-directed graph (`lib/forcegraph.ts`,
Barnes–Hut; `components/BrainGraphCanvas.tsx`, a cached layer redrawn only
on change) with the list a click away, and the app's sidebar has a Brain
block: the newest thirty as a small graph where new memories drop in, the
three newest titles, the count, folded with a lock without a licence.
Measured on a preview stand with 3,011 memories in headless Chromium: a
median 9.2 ms a frame while settling, 8.4 ms while zooming. A graph read
with a limit no longer returns every entity, and a filtered read no longer
pulls in memories that a selected one relates to. `SECOND_BRAIN_BUILT` is
set, so the pre-order strip (ADR-062) no longer offers Second Brain.

### 2026-10-14 — 0.117.2: Second Brain builds itself

The automatic extraction ([ADR-063](08-decisions.md)): `internal/brain`
reads a session quiet for ten minutes through the user's own `claude -p`
(Haiku, no tools, no transcript, hooks off), keeps up to eight memories per
read with the cited passage as their source, records every read in
`brain_runs`, and holds a daily token limit. Off until the user says yes —
a card on the Brain screen, the switch in Settings → Second Brain — and
only with a licence. `PUT /v1/brain/settings`, `POST /v1/brain/backfill`
(an estimate before *Build from my last 30 days*), and the handoff carries
up to five of a repository's memories. Tested with the fake `claude`'s new
print mode, which refuses a call without the flags that keep hooks and the
transcript off; one real call checked the argv and the answer's shape.

### 2026-10-14 — 0.117.1: Second Brain, a phone that pairs ready to type and never hangs on Connecting

Second Brain arrives: keep answers worth keeping as memories linked to their
project, topics and session moment, searchable on the Brain screen
([ADR-063](08-decisions.md)). A phone now pairs with its role chosen on the
computer, ticked to type by default, and both sides show a checklist of what
is done and what is left. A sleeping computer no longer leaves the phone on
Connecting forever: the relay drops a silent host and the phone retries with
backoff and says what is wrong. CI/CD lists recent repositories only, splits a
shared session's cost across its pull requests, and shows tokens beside cost.

The live feed on the dashboard is now What happened: edits, tests, commits,
pull requests and subagents as moments rather than every command.

### 2026-10-14 — 0.117.1: Second Brain, by hand

Memories kept as a graph ([ADR-063](08-decisions.md)): migration 0055
(`brain_nodes`, `brain_edges`, `brain_runs`), `/v1/brain*`, the `brain`
live frame, *Drop into Second Brain* on Memory, a session's Answers and the chat
view, the quick capture (⇧⌘H, ⌘K *Add to Second Brain…*) and the `#/brain` screen
(search, project, span, a memory's detail with edit, pin, link and delete).
Twenty memories by hand are free; the twenty-first is `402` from the
daemon. The graph read measured 45–50 ms for 5,000 memories and 15,000 edges
(`TestBrainGraphReadsFiveThousandNodesQuickly`).

### 2026-10-14 — 0.117.0: Mail one key away, a cockpit you arrange, new projects in three steps, the phone from anywhere only

Mail has its own button and tab (⇧⌘M) and opens on a sample inbox until an
account is added; the crash on a mail client with no accounts is fixed. Every
cockpit section folds and can be put in your own order; Recent tools and CI
say more. New project is a three-step wizard that finds one or many
repositories, and New agent shows what a project's agents are told. A phone
pairs one way, from anywhere, and m.caprock.dev says where you are. Closing
an agent's tab asks whether to end it; rubber ducks join the faces; tab
names fit; three Windows flakes were real or test bugs and are fixed.

### 2026-10-14 — 0.116.1: the sidebar keeps the view you had, and the spend chart holds still

A patch on the night batch. 0.116.0 had moved everyone who never touched
the sidebar toggle to the flat list; they get the project tree back, and the
toggle is now a worded switch, Projects | Tabs. The spend chart's top line
has a fixed height, so hovering it no longer moves the bars.

### 2026-10-14 — 0.116.0: tabs by the order you open them, the PR board, Mail's full set, and a lighter daemon

The night batch. Tabs: ⌘1–⌘9 follow the order tabs were opened, every tab
shows its key, Dashboard shows ⌘0, the tab dots are gone and a tab is marked
only when it waits on you or failed; Flat or Tree sidebar (#550, #561). The
deck expands to a PRs & CI tab with a Board by stage, releases and agent cost
per pull request, and Now gains a CI/CD section (#553, #560). The cockpit:
subagent rows keep their places and pick their figures, context and plan
limits sit high in a compact look, eight faces for Claude with state and mode
under the portrait, chips in fives (#555, #563, #570). Live pulse rows keep
fixed places and point out two sessions in one checkout (#559). Mail: Google
and Microsoft sign-in, settings for about forty services, import from
Thunderbird and Apple Mail, a first-run screen (#552, #554, #556, #557).
Phone: reach from anywhere through the relay (#543) and a panel that says
where the phone works and can stay on across restarts (#562). Fixes: no font
blink on a tab switch (#566), no black window when a screen fails (#558), an
app chord's arrow never reaches the terminal (#564), a no-pid session whose
files are gone ends at once (#569), scrollback no longer garbles (#521), the
version panel has a × and tooltips stay off open panels (#565). The doctor
lists abandoned processes (#551). Store: migration 0054's partial indexes
take the subagent reads from 224–303 ms to 25–37 ms on a copy of a real
database (#571).

### 2026-10-14 — unreleased: the subagent rows and the summary read less

With nine live sessions, several running five to nine background subagents,
the installed daemon sat at 20–60% CPU, and its slow-query log (over 300 ms)
named in under two hours `describeSubagents` 441 times, `SubagentsSpend` 312,
`turnSpendBySession` 217 and `SummarizeSparkFor` 126. The first two are the
cockpit's subagent rows (`GET /v1/sessions/{id}/subagents`, read again every
two seconds per open cockpit while subagents work); they walked every row of
the parent session and read each from the table, payload overflow pages
included. Migration 0054 adds three partial indexes those reads use alone —
the Agent results' agent id and description as indexed expressions, the
subagents' priced turns, and the subagent rows by time — and
`typeSubagents` stops at each agent's newest typed event
([03-contracts.md § Subagent reads DDL](03-contracts.md#subagent-reads-ddl-migration-0054)).
The summary's per-turn attribution (`turnSpendBySession`) scanned its whole
index for every range, because the index leads on the session: ranges within
48 hours now find the sessions with rows in range first and seek each. The
burn tile beside today's cost computed a whole summary of the last ten
minutes on every request; it reads one covering aggregate
(`store.RecentSpend`).

On a copy of the owner's 2.4 GB database (517,000 events; the busiest
session 95,706, 75,855 of them its subagents'), warm, Go driver, medians of
five over interleaved runs:

| Read                                  | Before     | After    |
| ------------------------------------- | ---------- | -------- |
| Subagent rows, one refresh (s0)       | 224–303 ms | 25–37 ms |
| Subagent descriptions                 | 61–82 ms   | 0.1 ms   |
| `SubagentsSpend`                      | 75–97 ms   | 10–14 ms |
| Agent types of 30 finished            | 276 ms     | 1.5 ms   |
| `turnSpendBySession`, today           | 69–79 ms   | 42–59 ms |
| `turnSpendBySession`, last 10 minutes | 41–46 ms   | 14–20 ms |
| Burn tile (10-minute summary)         | 67–79 ms   | 10–15 ms |

A refresh of the subagent rows is `SubagentsNow`, `SubagentsDone` and
`SubagentsSpend` together. 7- and 30-day ranges keep the full scan: seeking
session by session was slower there (7 days 114 ms scanned against 139 ms
sought, 30 days 225 against 325). The indexes are about 30 MB on that copy
and took 8.7 s to build, once. Not done: `SessionCalls` (read once when a
cockpit opens, 110–160 ms for that session) and `countSubagentCalls`, which
still read call payloads for their `tool_use_id`.

### 2026-10-13 — 0.115.1: mail connects first time, terminal glyphs survive a sleep

Two fixes on 0.115.0. iCloud and Gmail sign in the first time and one
malformed IMAP answer no longer stops a folder (#542, from the Mail session).
The agent terminal no longer paints squashed, half-cut letters after a sleep,
a display change or a long hide: WebKit drops the WebGL glyph atlas without
a contextlost event, so the pane rasterises again on show, on visibility and
on a pixel-ratio change (#541; the owner saw it on 0.112.4).

### 2026-10-13 — 0.115.0: the rest of the afternoon list, the phone, and Mail

Everything the owner asked for that missed 0.114.0. The sidebar lists every
agent session under its project with no "+N more", one *More…* row, a *Group
by project* toggle, rows that keep their places, and one ⌘N numbering shared
with the tab strip; ⌥⌘ arrows walk sessions and projects (#532). A session
renames from its tab or row (#539). The deck opens on every PR with its check
circles, and the cockpit has a CI block with three views (#538); a Repos table
on Now (#531); burn rate per active hour on the spend chart with a pace line
(#533); Dark Pastel as the default dark palette (#535). The phone gets a home
of its own (bottom bar to start a chat or save, Continue, Saved, what waits)
and an Inbox the Mac shows in Quick chat; Settings → phone and Telegram land
where the sidebar says (#537). Caprock Mail, built in a parallel session
(#536). Release notes: the 0.114.0 section was restored to the tagged text;
entries that merges had dropped into it moved here.

### 2026-10-13 — unreleased: the phone home, the Inbox, and a findable phone section

- **Phone home** (ADR-056, 04-ui.md § The phone home): at phone width `#/`
  opens on what waits on you, Continue, Saved and a docked field with
  Save and Start chat; the full Now is `#/now`. New chat and Save sheets;
  a one-time Add to Home Screen hint; manifest shortcuts and a GET share
  target that wait for `https`.
- **Inbox** (migration 0053, 03-contracts.md § Inbox): `GET/POST
  /v1/inbox`, `DELETE /v1/inbox/{id}`, thumbnails at `…/files/{n}`, an
  `inbox` live frame; a controller saves and deletes, a viewer reads. On
  the Mac it is *Saved* in the Quick chat chooser, with Start a chat and
  Delete.
- **Settings → Use on your phone**: the sidebar's *phone* and *Telegram*
  words open their sections; deep links `#/settings/phone`,
  `#/settings/telegram`.
- **Removed** `internal/pairing/addr.go`: an unused address picker that
  still rejected Tailscale's 100.64/10; the daemon binds through
  `internal/lan`, which admits and prefers it.

### 2026-10-13 — unreleased: Caprock Mail

An IMAP/SMTP mail client inside the daemon ([ADR-057](08-decisions.md)):
`internal/mail` with its own `mail.db`, `/v1/mail/*`, the `#/mail` screen,
a *Mail · new* item in the dashboard's screen row and a one-time offer strip.
Verified against in-process IMAP and SMTP servers (`internal/mail/fakemail`:
sync, search, attachment, archive, trash and expunge, send with a Sent copy,
threading, IDLE push) and in a browser on a preview daemon with
`CAPROCK_MAIL_DEMO=1`. Not verified against a real Gmail or iCloud account
yet. Not built: OAuth, server-side drafts, notifications, rules, Mail on a
paired phone.

### 2026-10-13 — 0.114.0: the owner's afternoon list, and a lighter Now

Cut while more of the same list was still in flight, because the owner kept
meeting bugs master had already fixed. In it: Claude Code on DeepSeek through
the Subscription picker (#522; the live run reached DeepSeek and got 402 for
an empty balance, so the transcript model name is still unverified, OQ-13);
subagent rows that say what each one is doing (#523); the spend chart under
Now with cost, tokens and turns (#524); the cockpit headline against the
viewer's own usual (#525); a Hidden status line that keeps plan limits coming
(#526); old base64 payloads stripped and free space returned on idle (#527;
2.2 GB to 1.38 GB on a copy of the owner's database); the sidebar listing
only active sessions (#529); the Now screen batching its refreshes, about
700 to about 100 requests a minute (#530); and pull requests and CI, large,
in a tab (#528). Still to come: the Repos table, burn rate and a usual line
on the chart, project keys with fixed row order, the phone home and Inbox,
Dark Pastel as the default.

### 2026-10-13 — unreleased: old payloads compacted, free space returned

The rows stored before `event.CapToolField` kept their base64, and SQLite
never gave freed pages back. Owner's mandate: necessary safe optimisations run
automatically on every machine. Now, on the idle check (nothing recorded and
no write request for 30 minutes), `daemon/compact.go` runs three steps, each
standing down the moment anything is to be written: base64 in older events
becomes CapToolField's marker (`event.StripBinary`; text never clipped;
resumable through `meta.payload_compact_cursor`, bounded by
`payload_compact_until`, finished once); then one VACUUM that switches the
database to `auto_vacuum=INCREMENTAL`, only with free disk of 2.2 × the used
size (measured peak 1.94 ×), 10-minute limit, interrupted by the recorder's
`OnWrite` or any non-GET request and rolled back unchanged; then
`incremental_vacuum` 4 MiB at a time. New databases are incremental from the
first table (DSN pragma). Footprint `actions` say each step; the Storage panel
lost its manual `sqlite3 … VACUUM` advice and reads `returns_free_space`. On
a copy of the owner's 2.2 GB database: 4,181 rows, 750 MB of payload, 79 s;
VACUUM 2,176 → 1,384 MB in 21 s; a concurrent 20 ms writer never failed
(slowest commit 38 ms); an interrupted VACUUM let the writer in after 2 ms.
Figures in [03-contracts.md § Payload compaction and
auto-vacuum](03-contracts.md#payload-compaction-and-auto-vacuum-no-migration).

### 2026-10-13 — unreleased: Claude Code on DeepSeek

A user asked to run Claude Code sessions from Caprock on DeepSeek's models
(owner, 2026-10-13; free). Built as a subscription entry, `deepseek`
(ADR-048, amended): the user pastes a DeepSeek key in Settings →
Subscriptions, *DeepSeek · your API key* appears in New agent's and Quick
chat's Subscription picker, and a session started on it gets DeepSeek's
published variables and the key in its own environment, with
`ANTHROPIC_AUTH_TOKEN` replacing the claude.ai login for that process. It
runs in the user's own `~/.claude`, records `subscription = deepseek`, is
priced at a new `deepseek-flash` row (table `2026-10-13.1`, off-peak list
price) and is kept out of the Claude plan windows and the plan-window stop.
Verified live on 2026-10-13 with the owner's key: the endpoint accepts the
key as a bearer token, and a real `claude -p` with exactly these variables
reached DeepSeek with no sign-in prompt and no Keychain dialog — and got
`402 Insufficient Balance`, so no reply has yet shown which model id
DeepSeek reports in a transcript ([OQ-13](12-risks.md#open-questions)).

### 2026-10-13 — 0.113.0: what Caprock costs this computer, and less of it

A user's machine felt slow and the owner could not say whether it was
Caprock. Measured on his Mac first: about 1 GB of memory once the app's
WebKit helpers are counted (they were not), a 2.2 GB database half of which
was verbatim tool output and screenshots from hooks, and the whole database
read every 30 minutes by the storage figures and on every start by the share
dialog's warm-up. Shipped together: `caprock doctor` and `GET /v1/footprint`,
the same report one click from the status bar, one daemon per data
directory, an orphan sweep every 10 minutes that also stops other installs'
idle holders, hook payloads clipped like transcript ones (841 MB less on a
copy of his database), storage measured on demand, a slow-query log, a daily
idle sweep of old pastes and leftovers, a hidden window that does no work,
and a pull requests panel that opens on what it last knew. Also: burn rate
as the cockpit's default headline, the spend chart's hovered figure in full,
and a phone put away gives the PTY back. Every cleanup runs on its own on a
user's machine (owner, 2026-10-13); old rows are not rewritten yet.

### 2026-10-13 — unreleased: a hidden window does no work

The owner measured the app's page at about 3% of a core with nothing
happening and more while sessions streamed. Profiled headless (nine tabs,
four agents at work) and fixed: live frames are held while the page is hidden
and applied together every 2 s, at once for a notification, a prompt or an
alert, and on showing; polls and clocks clear their timers while hidden; one
debounce timer per pace for `useLiveTick`, set only for a new tick; CSS
animations pause; the tab in front holds its output and stops blinking while
hidden; clocks tick per second only while something shown is under a minute
old; live screens apply events in 250 ms batches; the timeline's rows are
memoised; a closed popover is not re-rendered. Rule in
[04-ui.md § A hidden window does no work](04-ui.md#a-hidden-window-does-no-work),
findings in [21-app.md](21-app.md#a-hidden-window-does-no-work-2026-10-13).
Tests: `ui/src/lib/visible.test.ts`, `live.test.tsx`, `framebatch.test.ts`,
`useNow.test.tsx`.
### 2026-10-13 — unreleased: store what the screens read, read the database less

The owner's database was 2.2 GB, 1.1 GB of it hook tool results stored
verbatim (screenshots as base64, whole files), and the daemon twice read over
a gigabyte within a minute with nothing saying why. Now: the hook copy of a
tool call goes through the transcript parser's cap (one shared function,
`event.CapToolField`; 841 MB less for the same history on a copy, 6,099 of
134,099 rows changed; `tool_bytes` keeps the original size). Every statement
is timed and one over 300 ms is logged with its caller — on a copy it named
the culprits at once: the storage measurement (a 5.5 s `dbstat` walk of the
whole file, a minute after start and every 30 minutes) and `Server.Warm`'s
30-day and all-time Weeks (`scanToolPosts` reading every Bash/Edit/Write
result payload, 1–4 s per slice). The measurement now runs when the Storage
panel finds it a day old or once a day while idle; Warm leaves the long
Weeks to the dialog. `journal_size_limit` is 64 MiB, and an idle daily sweep
removes old pastes, empty unused chat folders, ended Gemini telemetry and
the stale `launchd.log` ([02-architecture.md § Retention and
cleanup](02-architecture.md#retention-and-cleanup)). Not done: rewriting the
rows stored before the cap — their payloads still cost a full read whenever
a whole-history scan touches them.

### 2026-10-14 — unreleased: the doctor's Orphans, and the Advanced stop (ADR-059)

The footprint's `orphans` lists other Caprock daemons, unreachable holders
of any install, stray caprock commands, a `claude` whose session ended or
whose parent exited, MCP servers whose parent exited, and what a Claude Code
session started that outlived it — each with why, never anything with a
terminal, in a live session, of another user, younger than two minutes or
in an app bundle (a framework Python's `Python.app` is not one). Taken on
demand (`?orphans=1`, the open panel, `caprock doctor`); the 10-minute sweep
keeps the count. The panel's Clean up (since 2026-10-15; Advanced mode before) and `caprock doctor --stop <pid>`
stop one listed process on a confirmed click, pid and start time checked
before SIGTERM and SIGKILL; rule 7 now names this as its one exception. On
the owner's Mac (read-only, 2026-10-14) the doctor listed a Python
`http.server` 46 hours old started from a Claude Code session; the 7-day-old
Homebrew holder is still registered with a live claude in it, so it is a
session, not an orphan. Verified on a preview daemon with two stand-in
processes this session started, stopped from the panel.

### 2026-10-13 — unreleased: `caprock doctor` and what Caprock costs this machine

`GET /v1/footprint` and `caprock doctor` ([03-contracts.md § Footprint](03-contracts.md#footprint)):
memory and CPU of the daemon, the app, the app's window (macOS WebKit
helpers found through `responsibility_get_pid_responsible_for_pid`; the
owner's measured 290–360 MB WebContent + 60–70 MB GPU + 14 MB Networking
were uncounted) and the holders; the data directory split; the daemon's own
disk I/O from a 60-reading in-memory ring; other daemons, extra apps and
holders from another install; verdicts; and the log of what the daemon did
on its own. One daemon per data directory (`caprock.lock`). The orphan sweep
now stops every reapable holder every 10 minutes: the owner's 11 orphans
were idle shells whose registry was a deleted preview stand's `$TMPDIR`
data directory, skipped because the sweep took only its own directory's. A
WAL over 256 MiB is checkpointed on its own. The per-event "model not in
pricing table" flood (46,652 lines on 2026-09-27/29) had already been cut to
once per model in #99; a test now pins it. Verified on a preview daemon (temp
HOME and data dir, spare port; stopped before its first sweep) and with
`caprock doctor` against the owner's running install, read-only.

### 2026-10-13 — unreleased: a phone put away gives the PTY back

Vova again: with a session open on the laptop and then on the phone, the
laptop's terminal shrank to the phone's width and stayed there after the
phone was closed, until the session was reopened. The 0.111.1 rule held only
while the phone's socket lived, and a phone put away does not close it: a
frozen page is taken for dead after 25–35 s, and a browser that keeps
answering pings in the background never is. A terminal going out of sight now
says `{"blur":true}` (visibility hidden, `pagehide`, an app tab hidden), and
the daemon hands the PTY at once to the terminal in sight used most recently,
which also becomes the owner, so the phone reconnecting on unlock does not
take it back. Every desktop claim re-sends the terminal's size, and focus in
the app pane's composer claims too. Tests: `internal/api/termsize_test.go`,
`ui/src/lib/termv2.test.ts`, `Terminal.test.tsx`, `TerminalPane.test.tsx`.

### 2026-10-13 — 0.112.4: the model on its own line

The cockpit's agent row is name / model / state, so a wide figure at the
right never cuts the model to *Opus …*; the subagent count leads the chips'
row. Picked by the owner from three variants on a local compare page
before release, rather than shipped and corrected. Also the UI toolchain
bump (vite 8.3.4, jsdom 30.1.2).

### 2026-10-13 — 0.112.3: the cockpit's hero holds one layout in every state

The agent's row with the headline figure fixed at its right, a detail row
(permission mode and start; the two smaller figures), and one line of
subagent chips that fits as many groups of four as the inspector is wide.
Working, waiting, background, idle, looping and ended only recolour; nothing
moves. The below/beside switch for the smaller figures is gone.

### 2026-10-13 — 0.112.2: a shorter status line, a subagent row that keeps its place

Settings → *Status line* picks Full, Short or Off for the line Caprock puts
under Claude Code (Full stays the default; Off removes only Caprock's own
entry); the cockpit's subagent row always holds its place and says *no
subagents running* when there are none; and on Windows a shell tab at its
prompt no longer claims to run `csrss`, because a child must also have
started after the shell (this was the flaky `fgproc` test on CI).

### 2026-10-13 — 0.112.1: hide works, actions you can see, other terminals' sessions in a tab

Hiding a project always moves it under *Hidden* (it came straight back when
it was in front or had an agent at its prompt); every open pull request in
the deck shows a direct *Fix* / *Re-run* / *Update* beside its one problem
chip and one status word (*in work*, *waiting*, *queued*); a session started
in another terminal opens in its own app tab with *Continue here* (a new
`--resume` process) and *Hide*; finished copies clean themselves up, asking
first; and Lifetime's Top projects donut no longer draws over its table.

### 2026-10-13 — 0.112.0: one row per project, figures beside the agent, PRs that say what blocks them

From a day of the owner's and two testers' feedback: each project shows one
sidebar row with the rest under *+N more*; three figures beside the agent,
each chosen, and Spend on its chart again; the deck's pull requests show
conflict / behind / review / draft and which agent is on them, with fix,
re-run and update-branch from the row; any subscription can be the default,
with a plan per subscription; big figures never clip, a Dark Pastel theme,
plainer Projects-folder and Memory copy; an optional composer under the
agent's terminal (off by default); and faster CI (app builds only when the
app changes, per-OS caches, a parallel release verify — the first release
on that pipeline).

### 2026-10-12 — unreleased: Make default, and a plan per subscription

A tester's two complaints about ADR-048 (translated): the default account
could not be changed without signing it in again, and one plan stood for
accounts on different plans. Settings → Subscriptions gets *Make default*
(`default_subscription` in `config.json`; Caprock's choice of directory for
the sessions it starts, `~/.claude` untouched) and a renamable own sign-in;
Plan & licence a row per Claude Code account (`subscriptions[].plan`), the
main plan staying the own sign-in's and the fallback. The cockpit shows a
session's account plan and windows; the inspector offers a relay onto
another account. No migration: all of it is in `config.json`. Verified on a
preview daemon with fake profiles and the fake `claude`; no real second
sign-in was run.

### 2026-10-13 — unreleased: finished copies clean themselves up

A copy Caprock made that is merged (or its pull request is), pushed, clean
and idle is listed on the project's page and the deck's Branches view with
one-click *Clean up* (Ask, the default), or removed a day later (Auto), or
left alone (Off; Settings → Worktrees). Branches are kept 7 days with Undo
and Restore; the copies sheet gains *Recently removed* and a *stale* tag.
Checked on a session ending in a copy, a pull request seen merged and once a
day; no poll. State in `worktree-cleanup.json`, no migration. Verified on a
preview daemon with the fake `claude`: 3 merged copies found, a dirty and an
unmerged one left, removed and restored.

### 2026-10-12 — 0.111.3: the headline figure back beside the agent, a plainer update button

Owner feedback on 0.111.1: the cockpit's headline figure stays on the
agent's row in a narrow inspector (it shrinks there instead of dropping to
the chips' row), and the version panel's update button is *Update to v…*
with the restart note in small type under it.

### 2026-10-12 — 0.111.2: donuts read in full on a 14-inch screen

Every donut's legend and centre caption wrap instead of truncating; the
legend moves under its chart below about 400px and the At a glance row stacks
below 720px; hovering or focusing a slice or legend row lights it and puts its
name, share and dollars in the centre, without a popup.

### 2026-10-12 — 0.111.1: one PTY for two screens, spend as numbers or a chart, a foldable open job

Feedback on 0.111.0, the same day. A session open on the desktop and a phone
is sized by whichever terminal is in use (typing, focus, a click), tmux's
"latest client", instead of the last resize received, so the phone no longer
leaves the desktop's agent in a narrow column (a user's report). The
cockpit's Spend block is Numbers or Chart, the owner's pick, with each figure's
metric chosen from its label; the headline figure no longer hangs alone on a
line in a narrow inspector. An open CI job in the deck keeps its line at the
top with *Fold* and Esc, its steps scrolling under it.

### 2026-10-12 — unreleased: the terminal in use sizes the PTY

Vova reported the desktop app drawing the agent in a ~45-column strip after
he typed into the same session from his phone: every attached terminal's
resize went to the one PTY, the last sender won, and the desktop sent a size
only when its own box changed. The daemon now keeps each socket's size and
applies the one in use (`internal/api/termsize.go`): input, a `focus` frame,
being the only terminal, or being the tab that last claimed it. A phone
attaching repaints at the desktop's size instead of shrinking it; the desktop
claims the PTY back on window focus, visibility, tab shown, a click or a key
(a touch device only by typing). Verified on a preview stand with two
headless pages, 1400px app workspace and 390px phone: before, the PTY went
100x37 → 46x27 when the phone merely opened the Terminal tab and stayed
there after the desktop was focused and clicked; after, it stayed 100x37
until the phone typed, went 46x27, and came back to 100x37 on the
desktop's focus and click.

### 2026-10-12 — 0.111.0: CI cost and branches, a dense deck, compact spend

The v0.110.0 tag's release run failed its verify job (an app test asserted
no request to `/shells` at all, and a background read could land; a session
with no cache figures tripped the cache line), so nothing was published;
#470 fixed both and 0.111.0 ships 0.110.0's changes with the rest. New here:
multi-repo projects (below), runner cost and a Branches view in the deck's
*Pull requests & CI* cell (below), the cell's jobs flowing into as many
columns as the deck is wide, the cockpit's Spend block Compact by default
with a session/today/7d/30d chip, and closing a quick chat ending its
process (asking first only while it is answering).

### 2026-10-12 — 0.110.0: pull requests and CI in one deck cell, a queue, subagents opened

The deck's Branch, CI and Pull requests cells became one *Pull requests &
CI* cell: the session's PRs with GitLab-style pipelines, durations against
the median of past runs, Release and Main views and runner cost (a sourced,
versioned rate table). Tasks gained a Queue (rough ranges, backtested in
RISK-08); the cockpit opens a subagent's task, calls and answer, puts the
spend beside the agent with a chosen headline, and reads the permission-mode
menu at a glance. Quick chats end cleanly; Dark Side is neon purple; the
Dock refreshes its icon after an update. Not verified against a real
GitHub billing report or a real `claude` mode switch.

### 2026-10-12 — 0.111.0: multi-repo projects (ADR-055)

Add project on a folder holding several git repositories asks once: one
project of N repositories (default) or N separate projects, with the
repositories found as checkboxes. A multi-repo project stores its folder and
its members (migration 0050); sessions in a member count toward it, with a
per-repository split of today's spend and sessions on the project page, each
member's branch, changes and open pull requests, and an editor to rename,
add or remove members, rescan, merge repository projects in and split.
Agents start in the folder; one started inside a member gets the others as
`--add-dir=` (Claude Code), `--add-dir` (Codex) or `--include-directories=`
(Gemini). Every Claude Code `--add-dir` is now the `=` form: the flag is
variadic, and a first message after Caprock's own `--add-dir` folders was
taken as a directory. Members are not watched; git runs per member on add,
edit, start, an agent's edit and the page opening. Verified in a headless
browser against a preview daemon on the fake `claude` with a temp home of
three repositories: the sheet's question, *Add 1 project*, the sidebar row,
the per-repository split with two transcripts, the editor's Rescan, and an
agent started in `web` getting `--add-dir=` for `api` and `infra` with its
first message last. **Not verified against the real `claude`** (Keychain
dialog from tests): `--add-dir` and its parser were read from 2.1.296's
`--help` and binary.

### 2026-10-12 — unreleased: runner cost in the deck, and a Branches view

The deck's *Pull requests & CI* cell shows the runner cost the daemon
prices: per job, per run, on *runner* and on each PR row, *$0 · public repo*
when free, *unpriced* for self-hosted and unknown runners, the rate table's
version and source in every tooltip; the Main view adds what GitHub billed
for Actions this month, or the token permission that needs. A fourth view,
**Branches** (`GET /v1/sessions/{id}/branches`, `internal/branches`,
migration 0051), lists the repository's branches with ahead and behind,
last commit, PR and mini pipeline, Caprock's spend and sessions on each,
and a stale mark. Verified against a fake GitHub and a demo repository in a
preview daemon; the usage line not yet against a real account's report.

### 2026-10-12 — unreleased: what a CI run cost, backend only

A versioned runner rate table, `pricing/actions.json` (`2026-10-12.1`), read
from GitHub's *Actions runner pricing* reference on 2026-10-12, prices each
CI job the deck reads: the SKU from its labels (or a larger runner's name),
its time rounded up to the whole minute, free for standard runners in a
public repository, unpriced for self-hosted and unknown runners. Each job,
run and commit carries `cost`; `GET /v1/github/actions-usage` reads what
GitHub itself billed this month when the token may read billing, and says
which permission is missing when it may not. Shown in the deck since the
entry above; not checked against a real account's billing report.

### 2026-10-12 — unreleased: the Queue view

Tasks gained a *Board | Queue* switch. The Queue (`#/queue`, `GET /v1/queue`)
lists what each agent Caprock started is doing (its task list item, how long
the turn has run), every queued message in order with a rough start and done
range, and the turns finished in the last three hours; *Add to queue* sends to
a chosen session or whichever of a project's sessions is free first. The
estimates come from the project's newest 200 finished Claude Code turns,
through a new partial covering index (migration 0048, 1 ms per project). The
backtest on the owner's database (RISK-08) says they are rough — median miss
55 s against a typical 48 s turn, 49% inside the p25–p75 range — so the view
shows ranges and its basis, never a time. A queued message's finished turn
notifies at once through the existing finished alert. Not built: a per-item
estimate for the agent's own task list (the task tools give no per-item
timing cheaply), and estimates for agents other than Claude Code.

### 2026-10-12 — 0.109.1: a large filled triangle for the Dock icon

The app icon is a large filled amber triangle on a dark tile on the macOS
icon grid, chosen by the owner from four variants (amber on dark, dark on
amber, blue, white). Source and renderer in `app/icon-src/`.

### 2026-10-11 — 0.109.0: seven themes, live permission modes, a sidebar without the waiting block

Seven themes with plain names (Dark Warm, Dark Cold, Dark Side, Light,
Light Cold, Book, Light Side) from one table, each with its own terminal
palette; Dark Cold's terminal is cool. A running Claude Code session's
permission mode changes from a chip (Shift+Tab presses, or a confirmed
restart with `--resume` where the process cannot reach the mode; ADR-054).
Sessions Caprock starts get a UTF-8 locale when none is set (pasted
non-Latin text was garbled under launchd's bare env). The sidebar drops
*Waiting on you* and marks the waiting row; every nested row can be closed
or hidden and brought back. The feedback form picks its kind from three
cards, 1 2 3 on any layout. Not verified against the real `claude` for the
mode switch, or on a machine without a locale for the paste fix.

### 2026-10-11 — The permission mode changes in a running session (ADR-054)

A chip in the session header and the agent cockpit says the mode a session
runs in, and for a Claude Code session Caprock started it is a menu:
default, accept edits, plan, bypass (when the process can reach it) and
auto are reached by Shift+Tab typed in and confirmed on the footer; the rest
by *Restart in …*, which resumes the same conversation under its own id in
the same tab after a confirm, at the prompt only, with the bypass consent
where it applies. New Claude Code sessions carry
`--allow-dangerously-skip-permissions` where that consent was given. New
`GET /v1/sessions/{id}/permission-mode`, `POST
/v1/agents/{id}/permission-mode`; the terminal's exit frame says `restart`.
The fake `claude` draws the footer and cycles on Shift+Tab when started with
a permission flag. Verified in a headless browser against a preview daemon
on the fake: switch to plan, restart into bypass with the consent, back to
accept edits by keys, the cockpit and a 390 px phone. **Not verified against
the real `claude`** (it opens a Keychain dialog from tests): the cycle, the
footer words and the allow flag's behaviour were read from 2.1.296's
`--help` and bundled source.

### 2026-10-11 — unreleased: feedback picked from big cards with 1 2 3

The owner asked for a livelier feedback form. Bug, Idea and Question are
three large cards with an icon, a line and a key; 1, 2, 3 pick by physical
key and put focus in the title, Enter moves to the description, ⌘↩ / Ctrl+Enter
creates the issue, and each kind asks its own question. Checked in a headless
browser on Graphite, Slate, Paper and White at 1440×900 and at phone width;
the dialog is 10px shorter than before. Nothing else about the issue changed.

### 2026-10-11 — 0.108.1: 0.108.0, published

The v0.108.0 tag stopped at the release workflow's golangci-lint (two
findings in a new test helper that the PR run did not report), so nothing
was published; the tag stays where it is and 0.108.1 ships the same
changes with the helper fixed.

### 2026-10-11 — 0.108.0: CI in the deck, four themes, the phone chat-first, the agent's task list

Ships the phone entry below, plus: the deck's first cell is live GitHub
Actions with Investigate; four themes with a hover-to-try picker (Slate is
new); the cockpit lists the agent's own tasks (`GET /v1/sessions/{id}/todos`);
the sidebar draws each project's last hour and counts projects; plan windows
say in one line whether they last; quick Settings; Cmd+C and the permission
card's keys work on any layout; a pasted image reaches Claude Code as
`[Image #N]`; shorter Lifetime figures; one banner design; a Tasks screen
with templates; the update card reads *Update A → B*. Not verified on a real
iPhone or against a real failing GitHub Actions run with Investigate typed
into a live `claude`.

### 2026-10-11 — unreleased: the phone is chat first, with voice

From the owner's report (his partner on an iPhone: a laggy terminal, no chat
found, no way into a session, Wi-Fi only). Now leads with the running
sessions on a phone, one tap into the chat; the session screen drops the page
header there, puts **Chat | Terminal** first as one 44px switch, fills the
screen with the conversation (field at the bottom, above the keyboard), folds
the raw keys behind **Keys**, and says why when there is no field, with
branch or continue. A microphone dictates through the browser's speech
recognition where the page is https and says to use the keyboard's dictation
key where it is not (every phone address today; `OQ-12`). A touch device gets
a lighter terminal: no WebGL, no blink, 2,000 lines, output at most every
100 ms — measured 3.2 → 0.6 s of main-thread time per 10 s on a synthetic
busy session (04-ui.md § From a phone). Pairing says beside the code that
anywhere means Tailscale on both. Verified on a preview stand (fake claude)
at 390×844 in both themes. Not verified: real iOS Safari, its speech
recognition, and the keyboard rising over the chat.

### 2026-10-11 — 0.107.7: a Settings menu, tabs named by their repo

Settings gets a sticky sections menu with icons; a session tab is named by
its repository; Feedback is an amber bug; At a glance sits above All time
and its folded agents are larger with a hint card; key chips are drawn
darker. ⇧⌘E and ⇧⌘0 get their own Ctrl+Alt+Shift spelling off macOS, and a
test presses every listed shortcut as each OS spells it (CLAUDE.md rule 12).
The keep-awake mark stays when off and the PTY resize test handshakes — both
merged after 0.107.6 was tagged.

### 2026-10-11 — 0.107.6: the keep-awake mark stays when off

The status bar's keep-awake mark reads *awake off* instead of vanishing. The
PTY resize spike test handshakes instead of sleeping (flaked on macOS CI).

### 2026-10-11 — 0.107.5: the deck's faint accent edge back

The session deck's top edge returns to 0.107.3's faint accent line; 0.107.4's
grey hairline lost the division.

### 2026-10-11 — 0.107.4: spend by time, ⇧⌘G for the diff

The inspector's spend spark opens, on a click, the session's spend by time
(bars follow the clock; a stretch reads when, cost, calls, top tools). ⇧⌘G
opens the diff of the session in front. The deck's top edge is a hairline.
The repository now squash-merges and deletes merged branches.

### 2026-10-11 — 0.107.3: deck PRs in columns, CI opens the run

The deck's PR rows line up (CI, then state); a click on the CI opens the
failing or running job, else the PR's Checks tab. The deck's edge glows less.

### 2026-10-11 — 0.107.2: a large Tasks page before the runner is on

Tasks with the task runner off is a headline, three big numbered steps and a
filled *Turn on the task runner* button.

### 2026-10-11 — 0.107.1: a lower, plainer session deck

The deck is a third lower and shows context, branch and PRs with CI (CI on
merged ones too); Now and Spent left it, so it holds no session events. An
accent top edge frames the prompt; *Hide ⌘B* sits on it. The inspector no
longer overflows its right edge.

### 2026-10-11 — 0.107.0: pull requests and CI in the session deck

The session deck shows the session's latest three PRs with CI and review
(`GET /v1/sessions/{id}/prs`, `github.PullByURL` kept per PR) and the branch
with what is not committed or pushed; one click connects GitHub through `gh`.
The minute chart and the plan windows left the deck.

### 2026-10-11 — 0.106.1: the daemon follows the app everywhere

On Windows and Linux the app now replaces its own daemon when an update
brings a new one (`should_adopt` was macOS-only; moving a Homebrew daemon
still is). When the two still differ, an amber dot on the version and a line
in its panel say so. The Keep awake popover is short, large and closable; the
session deck's button reads *Deck ⌘B* and its chart is 44px.

### 2026-10-11 — 0.106.0: folding panels, an update panel, links on Windows

Dashboard panels fold to their titles (remembered); the agents row folds to
icons. Plan limits and the daily cap lead Cost; Daily cost has a time axis
and a weekday readout. The status bar's version opens an update panel (last
checked, one-click update, notes, Check now). In the app every link meant
for the browser goes through the shell's opener, which fixes *download it*
on Windows. Open: on Windows and Linux an app update can leave an older
daemon of the app's own running, since adoption is macOS-only (ADR-040).

### 2026-10-11 — 0.105.0: lighter daemon, session deck, drawn charts

Resource use became the focus (owner, 2026-10-11). The whole-history Week
reads only the fields it counts and normalises inputs in one pass: on a copy
of a 1.9 GB database the daemon's footprint 90 s after a start fell from
678 MB to 85 MB. Whole-history answers are renewed while no event was
written, cutting the daemon's CPU with the dashboard open from 11.5 s to
4.7 s over two minutes. The session deck (⌘B) sits under an agent's
terminal; ⌘0 opens the Dashboard; Cost and Lifetime draw donuts and share
bars; the keep-awake mark says whether it holds the computer now.

### 2026-10-11 — 0.104.0: queued messages, / and @ pickers

A message sent mid-turn from the chat field (phone or desktop) waits in a
daemon-side queue and goes in one per turn, on the session's Stop hook,
never into a prompt on screen (ADR-053). The chat field gains / (commands
and skills) and @ (files) pickers. The desktop app compares its bundled
daemon in chunks instead of reading it whole.

### 2026-10-11 — unreleased: queued messages and the `/` and `@` pickers

The chat field's two Orca gaps, phone first ([ADR-053](08-decisions.md)).
Send goes to `POST /v1/agents/{id}/queue`: typed in at once at the prompt,
otherwise held in `queued_messages` (migration 0047) and typed in after the
session's own `Stop` hook (main thread, not continued by the Stop-loop,
700 ms settle, state read again), one per turn, never into a permission
prompt or a question; Edit, Cancel and Send now on each bubble; a `queue`
frame on every change; cleared when the process exits. Only Claude Code
with hooks recording says when a turn ends, so other agents are typed into
at once. `hookd.Handler.AfterMain` is the new hook-in. Pickers:
`GET /v1/sessions/{id}/commands` (`internal/slashcmd`: built-ins, the
folder's, repository root's and `~/.claude`'s commands and skills; Codex
prompts) and `GET /v1/sessions/{id}/files` (`projects.ListDirFiles`).
Verified on a preview stand (fake claude, turns driven through
`/v1/hook`) at 1400×900 and 390×844 in both themes: the `/` and `@` lists,
keyboard and tap picks, two messages queued mid-turn, the first in the
terminal only after `Stop` and the second only after the next one, a
permission prompt holding the queue with Send now refused (409), and the
queue dropped when the session was killed. Not built: reordering the
queue, delivery after a turn interrupted with Esc (no hook says so; Send
now covers it), the queue for the terminal's own keys bar (it answers
what is on the screen), and commands of plugins.

### 2026-10-11 — 0.103.0: start from GitHub, lighter terminals

New agent starts from a GitHub issue or pull request (picker, branch
named from it, the PR's head fetched for forks too). Each terminal's
holder is now its own small binary, caprock-pty-host (ADR-033 amended):
4.7 MB instead of 11.2 MB per terminal, measured 2026-10-11.

### 2026-10-11 — unreleased: start an agent from a GitHub issue or pull request

New agent → *From a GitHub issue or pull request…* and ⌘K → *New agent
from issue…* (the Orca gap analysis). One new read,
`GET /v1/projects/{id}/github/items`, through the existing GitHub
connection (`internal/github/issues.go`, kept 60 s, never polled); one new
spawn field, `worktree_pr`, which fetches `refs/pull/<n>/head` with git
and the user's own credentials and makes the copy from it, a fork's pull
request included. No ADR: it reuses ADR-039's connection and ADR-052's
attempts unchanged. Verified on a preview stand (fake claude, fake `gh`,
a loopback fake GitHub API, a local bare remote holding a fork-only
`refs/pull/41/head`) in both themes: the palette command, search, an issue
started with its text as the first message, a pull request started at its
head with the fetched ref removed afterwards. Not built: pushing back to a
pull request's own branch (the copy is `caprock/pr-…`, and the docs say so).

### 2026-10-11 — 0.102.0: the Orca-gap batch

From the 2026-10-11 gap analysis against Orca: Caprock keeps the computer
awake while agents work (ADR-049); a new copy brings its `.worktreeinclude`
files and runs the project's setup command first (ADR-050); saved prompts
and commands, also as phone chips (ADR-051); one prompt in up to four
copies with a Compare view by changes and cost (ADR-052); review notes on
the diff sent to the agent; Fix with agent on a refused hook, conflicts and
failing checks; Clean up copies with each worktree's state and size.

### 2026-10-11 — unreleased: Fix with agent

The Changes view hands a failure to the worktree's agent through the review
notes' handoff: a hook's refusal of a commit or push, files in conflict, the
pull request's failing checks and its conflicts with the base
(`lib/fixPrompts.ts`). No API change; check logs are not fetched (the prompt
names the checks, links them and says how to read them with `gh`). Verified
on the preview stand with the fake claude: a pre-commit hook's refusal sent
into the running session and arriving in its terminal, and a merge conflict
in the main checkout opening New agent on *This folder* with the prompt.
The GitHub cases are covered by tests only (the stand has no GitHub).

### 2026-10-11 — unreleased: review notes on the diff

Changes view: a note on a line or range of the diff, kept per worktree in
localStorage, sent to the agent as one prompt (`ReviewNotes.tsx`,
`lib/reviewNotes.ts`, `AgentHandoff.tsx`, `lib/handoff.ts`). It types only
into a running session Caprock started in that worktree, and not while a
permission prompt waits; otherwise New agent opens there with the prompt.
No API change. Verified on a preview stand with the fake claude: notes in
both layouts and both themes, the prompt arriving in the session's terminal,
and a new agent started in the worktree with it as the first message.

### 2026-10-11 — 0.101.3: hide a project in one click, Outside projects

A project hides in one click from its hover actions, and Hidden now wins
over running: only the current project or one waiting on you comes back
out. Other folders reads Outside projects.

### 2026-10-11 — 0.101.2: running projects stay open, hide in one click, Settings you can find

Every project where something runs or waits stays open in the sidebar with
its sessions listed. Settings is a named row with a gear, Dashboard and
Settings are outlined, the palette has *Connect Telegram*, a project hides in one click and Other folders reads Outside projects.

### 2026-10-11 — 0.101.2: running projects stay open, Settings you can find

Every project where something runs or waits stays open in the sidebar with
its sessions listed. Settings is a named row with a gear, Dashboard and
Settings are outlined, and the palette has *Connect Telegram*.

### 2026-10-11 — 0.101.1: Telegram in three steps, Claude Code by default, shares drawn

Settings → Telegram leads with three step cards, *Open @BotFather* and one
*Connect* button. New agent starts on the default agent (Claude Code until
*Make default*), not on the last one used. Key chips on sheet buttons are
larger and solid on the primary button. At a glance → Numbers draws each
share as bars.

### 2026-10-11 — 0.101.0: Telegram both ways, several sign-ins, a resource meter, readable sizes

Ships the three unreleased entries below (the Telegram bridge, subscriptions,
the resource meter and a lighter daemon), plus readable key chips on sheet
buttons, a larger feedback dialog, the app's interface size (native webview
zoom, 110% by default) and the setup strip for phone access and Telegram.
Not verified against the real Telegram API or a real second `claude auth
login`; both are listed in their entries.

### 2026-10-10 — unreleased: subscriptions (several sign-ins per agent)

Settings → Subscriptions (ADR-048): Claude Code and Codex sign-ins in
`<data dir>/profiles/<id>/`, selected with `CLAUDE_CONFIG_DIR` / `CODEX_HOME`;
`/v1/subscriptions`; migration 0044 (`sessions.subscription`); each
directory's transcripts read and its plan windows stored under `sub:<id>:`;
a Subscription picker in New agent and Quick chat with a near-limit note
that picks another for the next session only. Three per agent free, the
fourth Premium (402). Verified on a preview stand with the fake claude: the
spawned process carries the directory, the session records it, trust is
written to the profile's `.claude.json`. Not verified: a real second
`claude auth login` / `codex login` (opens a browser and the Keychain — the
owner's to run), and that Claude Code writes `oauthAccount` into
`<dir>/.claude.json` and shows no first-run screens in a directory that only
`auth login` has touched.

### 2026-10-10 — unreleased: the Telegram bridge

The alerts' bot became two-way (ADR-047, `internal/telegram`): a guided setup
(token checked with `getMe`, chat paired with a one-time code), `getUpdates`
long polling only while something needs answering, a paced outbox (1 msg/s,
429 back-off, bursts joined), and every message headed with the agent,
project and session. Free: alerts, Mute, Open on phone, `/mute`. Premium plus
a switch: replies typed into sessions Caprock started, `/sessions`, `/new`,
`/stop`, Approve/Deny through the card's own answer path, and a conversing
session's reply sent the moment its turn ends. Tested against a fake Bot API
(`telegramtest`): pairing, other chats ignored, reply routing, the rule-7
refusal, licence gating, 429s, the token kept out of logs and responses.
Also end to end on the real binary (`internal/smoke/telegram_test.go`: fake
`claude`, fake Bot API). Not verified against the real Telegram API: no test
ever calls it.

### 2026-10-10 — unreleased: a resource meter, orphaned holders stopped, a lighter daemon

The daemon samples each live session's process tree (`internal/procstat`:
sysctl on macOS, gopsutil elsewhere; own memory = phys_footprint / RssAnon +
RssShmem / private bytes) every 5 s while a UI client is connected and
publishes `GET /v1/resources` plus a `resources` frame. Terminal holders are
classified against their registry (`CAPROCK_PTYHOST_REGISTRY` in the host's
env); dead and unreachable-idle ones of our own registry are reaped 5 min after
start and hourly, and Settings can stop the rest. Profiling showed three
costs: every fsnotify write stat'ed all transcripts, the 30-minute storage
breakdown sorted payloads through temp files, and 8 × 64 MiB SQLite caches;
all three are fixed (method and figures in the CHANGELOG entry). Opt-in pprof:
`CAPROCK_PPROF`.

### 2026-10-10 — 0.100.0: a new copy from a fresh main, the phone section at a glance

New agent's Where leads with *New copy from a branch*: a branch search with
the main branches first, pulled from the remote first (`GET
/v1/projects/{id}/branches`, `worktree_base` / `worktree_pull`). The phone
section of Settings is three large steps and one readable button, and after a
restart leads with *Turn on*.

### 2026-10-10 — 0.99.0: find a project by typing, Grok, custom agents

New agent's Project field searches added projects, recent folders and git
repositories under the default folder (`GET /v1/browse/repos`); Add a project
suggests as you type and says "did you mean". Every agent shows whether it is
installed and ready and how to set it up (`GET /v1/agents/catalog`); OpenCode
lists its connected providers' models; agents installed under nvm, Volta or
bun are found. Grok Build starts from Caprock (not observed). Custom agents
are Premium (ADR-046).

### 2026-10-10 — unreleased: project search, agents that say what they lack, Grok, custom agents

New agent's Project field and Add a project search projects, recent folders
and the repositories under the default folder (`GET /v1/browse/repos`).
The agent pickers read `GET /v1/agents/catalog` (ADR-046): every agent,
installed or not, with its models and the fix for what is missing, typed
into a shell tab rather than run. OpenCode lists its connected providers'
models or says none is connected. Grok Build is a sixth agent, started but
not observed (23-grok.md). Custom agents are Premium, gated on the server.
Not built: reading Grok's sessions (no sourced prices), resuming Grok or a
custom agent from the session screen.

### 2026-10-10 — 0.98.1: voice mode can use the microphone on macOS

The app and its daemon are signed with the audio-input entitlement and the
app carries a microphone purpose string, so an agent's `/voice` in a Caprock
terminal gets macOS's prompt instead of silence (ADR-045).

### 2026-10-10 — 0.98.0: the phone set up from the app, jump keys on tabs, each platform's keys

The phone section of Settings sits under Appearance and its steps run to the
end (control, home screen, carrying on from Chat, after a restart); the
palette opens it. Tabs show ⌘1–⌘9; every key label is written for the
platform it runs on; the status bar shows the session in front (model,
context, next call, cost) and opens the running release's notes. Feedback is
a labelled row with a speech bubble, not a volume icon.

### 2026-10-10 — 0.97.0: a share card worth posting, feedback with screenshots, Paper is the site

The Figures card leads with one figure (cost at API list prices, or the
multiple of a flat plan for a week or a month), three facts, the agent mix
and *What's yours? caprock.dev*, in Dark or Paper. Feedback takes a type, a
title and up to four screenshots, with Capture window and the real clipboard
in the desktop app. Paper uses caprock.dev's palette in full; the .dmg opens
on a branded window. Fixed: a long branch hiding the session title, old
sessions in other terminals missing from the sidebar, a drop on a dialog
typing into the terminal.

### 2026-10-10 — 0.96.0: a share sheet, offers that answer something, dialogs you can close

Share shows the card itself with four ranges and copy, save and post; a
star strip asks once after three days and ten sessions; Premium and Teams
are offered only when a plan window, a heavy day or a second committer makes
them relevant, one at a time, dismissals kept by the daemon. Every dialog
gets the same ×, backdrop click and Esc through one shared Dialog; Settings
gets its own × and Esc; Feedback is a labelled button and a sidebar icon,
and opens the prefilled issue through the app's own link path.

### 2026-10-09 — 0.95.0: scrub a session's spend, Quick chat on any agent

The cockpit's spend spark opens into a scrubber that reads one model call at
a time (time, model, cost, tokens, tools) from a new per-call endpoint, and
the header shows a chip per subagent. Claude Code writes a worktree agent's
branch onto the parent's own transcript lines, so recent lines now take the
branch from their folder's checkout. Quick chat starts at once on the last
agent and model, or offers every installed agent and its models in two
clicks. Add project starts on a default folder, browses folders properly,
says whether the target exists before you act, and carries shortcuts. The
tab strip marks the active tab and the Dashboard, and "+" opens a menu.

### 2026-10-09 — 0.94.2: typing stays quick beside busy agents

The owner felt typing lag in the app. Part of it was the machine: parallel
agent builds pushed the load average to about 83. The app's own share was
measured on a quiet machine with a busy stand (nine tabs, a chatty hidden tab,
four agents sending hooks): every live event re-rendered the window and all
terminal panes, hidden tabs kept drawing, and CSS pulses repainted the main
thread every frame. Fixing the three took keystroke-to-echo p50 from about 7
to about 4 ms; p95 did not move. Closing a shell tab now ends an idle shell
and asks when a program runs, shells name their program, agents show their
own marks instead of letter badges, and the status bar drops the terminal
protocol and size.

### 2026-10-09 — 0.94.1: close from the sidebar, links that open

Each tab and project in the sidebar closes with one ×, each row says its
state in a word, and sessions started in other terminals fold into one line.
Terminal links open on Cmd+click. The prompts macOS showed under Caprock's
name came from commands sessions ran (a `find /` walked into Music and
/Volumes); children now start disclaimed, so macOS asks in their own name,
and background reads skip Music, Movies, Pictures, iCloud and /Volumes.

### 2026-10-09 — 0.94.0: a project list you can read, one tab strip

The first user moved from the browser to the app and lost his place: picking
another project hid the tabs of the first, and the sidebar listed every
worktree, branch and old session. The sidebar is now an accordion of projects
whose rows are the current project's tabs, one tab strip holds every
project's tabs, Dashboard opens as a tab, the terminal takes the app's
colours and Quick chat has a button. A session whose background agents are
still working no longer reads as waiting on you, a subagent no longer moves
its session to its worktree, subagents show their model and cost, and the
New agent sheet keeps focus where you put it.

### 2026-10-09 — 0.93.1: OpenCode on a fresh machine, Codex calls that end

A Linux run of OpenCode 2 in Docker (Debian 12, @opencode/cli 2.0.26, a stub
provider) confirmed reading, starting and the live stream, and found that a
daemon started before OpenCode's database existed never read it; the daemon
now waits for it (#325). A Codex call cut off by an interrupted turn shows
"interrupted" instead of "running", and Codex `exec` calls read as their
command everywhere, not only in Chat (#326).

### 2026-10-09 — 0.93.0: OpenCode 2

OpenCode 2 shipped beside OpenCode 1 and is what opencode.ai, plain Homebrew
and Arch now install; Caprock read none of its sessions and started it with
flags it no longer has. Caprock now reads `session_v2`/`session_message` (and
upgraded v1 databases without double counting), follows the v2 service's
event stream, and starts the v2 TUI with `--standalone --session <id>`,
config through `OPENCODE_CONFIG_CONTENT` and the first message typed once the
TUI is ready (#322). Linux and Windows are CI-only for v2.

### 2026-10-09 — 0.92.0: the sidebar's figures, the plan-limit stop, files in a tab

Five changes from one night's owner feedback. The sidebar gains a Today strip
(spend, running, waiting, plan windows) and a per-project menu (hide, close its
tabs, open in an editor, remove), with an outlined New agent button and
readable shortcut hints (#316). Premium's plan-window stop pauses the Claude
Code sessions Caprock started at a chosen share of the 5-hour or weekly window
and resumes them after the reset; off until chosen (#317). Codex chats show the
user's prompts, readable commands and finished calls (#318). The cockpit names
a subagent's permission prompt, offers Yes/No only when exactly one prompt is
outstanding, lists running subagents, and keeps a busy parent's own recent
tools (#319). Files open read-only in a tab, markdown rendered (#320).

### 2026-10-08 — 0.91.0: a New agent button, a shorter project list

The owner could not find how to start something new or how to hide the
projects piling up in the sidebar. The sidebar now opens with an accent
*New agent* button and *Add project* under it; projects idle for a week fold
under *Quiet*, and any project can be hidden into *Hidden* and brought back
(#312). Hidden ids live in the browser's storage: the daemon has no
per-project hide flag, only unlisting.

### 2026-10-08 — 0.90.0: the agent cockpit

A user found the terminal excellent and everything around it bare. Beside an
agent's terminal the inspector is now a cockpit, open by default: the agent's
character and state, the session's cost and per-call bars, the context bar
and what each call re-reads, the tool running now, recent tools with
durations, changes, plan windows and a live loop alert (#313). Every figure
comes from data the app already loaded; nothing an agent does not report is
shown as zero.

### 2026-10-08 — 0.89.0: adding a project, and buying from the right page

The owner could not find the add-project control, a pasted clone URL left
the destination empty, a full destination was refused as "not a folder", and
text typed into the instructions field never started an agent. The sidebar
now says *Add*; the destination follows the URL as `git clone` names it;
missing parents are made and `~` expands; a *First task* starts an agent
(#310). The Premium dialog tags its checkout with the feature and opens that
feature's entry on the site; README's example key is a placeholder; the
plan-window stop is planned as Premium work (#309).

### 2026-10-08 — 0.88.1: the DeepSeek filter answers

`?agent=deepseek` on the stats endpoints returned 400 though the dashboard
offers the filter (#307). README no longer sells the $5/month price the site
dropped, and links OpenCode at its new repo (#306).

### 2026-10-08 — 0.88.0: Claude Haiku 5.5

Haiku 5.5 priced at list (table 2026-10-08.1, lower tier of its two) and
offered in New agent after it answered the real `claude` (#304); its turns
were unpriced before. README no longer says Caprock cannot start Codex or
OpenCode sessions (#302).

### 2026-10-08 — 0.87.0: Linux notifications checked on a real server

The 0.86.0 Linux app was run on dunst and XFCE in a container against a real
daemon: Approve, Deny and click-to-open worked; approvals expired after ~10 s,
stale ones stayed up with live-looking buttons, and XFCE drew Open twice. All
three fixed and re-run there (#299). Also a keyboard shortcuts sheet, no
stale "Waiting for you" banners on Now, and the inspector's path cut from the
left (#301); refreshed screenshots (#300). Raising the window on GNOME/KDE
under Wayland is still unverified.

### 2026-10-08 — 0.86.1: harness notices out of the chat

A background task's notification, a reminder or a slash command's output
showed in Chat as the user's message, raw XML; now one quiet line (#297).
The screenshot guard lets one session's own $0.00 through.

### 2026-10-08 — 0.86.0: past sessions from the palette, one way back in

The rest of the app walkthrough (#295): ⌘K searches session history on the
daemon and lists it under *History*; a past session in the app opens on its
chat with *Resume in a tab* as the one button, the other ways in under
*More*.

### 2026-10-08 — 0.85.0: the app, walked as a user

A pass over the desktop app's main scenarios (#293). A project with no tab
open lists its recent agent sessions with *Continue*; Settings opens with
⌘, from a sidebar button and from the palette, and leads with how agents
start; a worktree from New agent no longer shows as a change in the main
checkout; its name is optional; Waiting on you folds turns older than 12h;
⌘T opens in the tab's folder; tabs are named after their agent; the
dashboard in the app drops the website's chrome.

### 2026-10-08 — 0.84.1: card buttons and terminals after a restart

After the owner's app restart every button on a permission card answered
*not on the prompt*, and a Claude Code tab showed its status rows as bare
numbers. Both came from replaying a ring that starts mid-frame. A card now
also reads the dialog from the bytes drawn since its hook, with room for six
rows under the menu (#289); a terminal's first size is applied as one row
less and back, so the session repaints in full (#287).

### 2026-10-08 — 0.84.0: a new install asks before running commands

With no saved preference, new sessions start in *Accept edits · asks first*
rather than bypass, and the mode picked in the New agent sheet or the spawn
dialog is kept for the next agent (ADR-043, #285). The owner's preference
was saved as bypass before the change, so his sessions keep running as they
did.

### 2026-10-08 — 0.83.0: notifications that answer on Linux

A notification on Linux now goes through the desktop's notification server
over D-Bus: a click opens the session, and a permission request carries
Approve and Deny where the server draws actions (#281). The dashboard header
drops the *mission control* tagline (#282). Dependencies: modernc.org/sqlite
1.60.1, Vite 8.3.2 (#283).

### 2026-10-07 — 0.82.0: instructions for Codex, no privacy prompts on open, a readable menu bar

A project's instructions now reach Codex as `-c developer_instructions=…`,
checked against the real codex-cli 0.161.0 (#278). Opening the dashboard
no longer runs git in folders macOS guards (Desktop, Documents, Downloads,
iCloud Drive, `/Volumes`); the per-repository panel had made macOS ask for
Documents and Downloads after each ad-hoc signed update (#277). The menu bar
says *2 waiting*, not a bare *2* (#276).

### 2026-10-07 — 0.81.0: project instructions, the badge, the stuck card

A project carries instructions for its agents (`defaults.system_prompt`),
set as it is added or from the New agent sheet; every Claude Code session
Caprock starts or resumes in it gets them through `--append-system-prompt`,
other agents not yet (#274). The Dock badge and the menu bar count
everything waiting on you, and the menu bar names a plan window only at 80%
or more (#273). A permission card whose question is gone can be closed, and
a button pressed with no menu on screen drops it (#272). The card on the
session screen names no keys (#271). A screenshot dragged from its corner
thumbnail is copied where the session can read it (#270). `/exit` leaves one
shell however many windows show the session (#268).

### 2026-10-07 — 0.80.0: the update card, reload on upgrade, PTY drain

A newer version now announces itself in a card at the bottom right of the
app, once per version, with *Update and restart* (the WP-21 updater) (#265).
After an upgrade the app no longer runs the old UI: it picks its daemon
before loading a page, and a page reloads itself when its daemon's version
changes, unless text is typed into an open sheet (#263). ptyman waits for
the output pump to reach EOF, at most 2 s, before closing a finished
process's PTY; a short command's last output was being lost on Linux (#266).
`/exit` was then seen with the real `claude` on 0.80.0 (the tab becomes a
shell); the same check found every window showing the tab starting its own
shell, now one via `replaces` on `POST /v1/shells` (#268).
Parked, not deleted: the voice engine (`feat/voice-input`) and an unfinished
cost-first home page in the site repo (`feat/home-cost-first`); `~/dev/wt`
is empty.

### 2026-10-07 — Owner blockers: bypass that never asks, keys, consent

A day of real use gave five blockers (`09-execution-plan.md § Owner
blockers`). The prompt flood in bypass was the opt-in read perimeter
(`blockReadsOutsideWorkingDirectories`), not the flag — the two bypass
spellings are one mode (#264). Bypass spawns `--dangerously-skip-permissions`
and is the default for a new session, with `--add-dir` for Caprock's own folders (#257). The model list
names exact versions (Opus 5.5, not "Opus 5") with a test against
`pricing.json`; `/exit` turns the tab into a shell (#257). The permission
card is back under the terminal and Y/A/N answer it from there (#258). The
New agent sheet needs no mouse (#259). The first bypass session asks for
consent in Caprock instead of Claude Code's warning whose default is
*No, exit* (#260, ADR-041). WP-21 app updates landed the same day (#249,
ADR-042) with the signing secrets set. Open: `/exit` seen in the built app
with the real `claude`; Developer ID signing for one TCC identity; voice
input, of which only the engine exists (`feat/voice-input`, no UI or spec).

### 2026-10-06 — One permission question, answered by what is on screen

The owner saw every approval twice: Claude Code's own menu in the terminal
and Caprock's card over it, sometimes for a different request. Its "Yes, for
the rest of this session" button typed `2`, which in auto mode's two-option
menu is *No*, so his approvals came back as rejections. The card is no longer
drawn over a terminal in front (#251). An answer now reads the menu from the
pty-host's screen and presses that option's number, or refuses with 422 when
the option is not there (#253). Prompts queue per tool call and subagent
(migration 0042) instead of one per session, and the card takes Y/A/N keys.
The status strip re-reads the daemon version on reconnect. ADR-035
amendments in [08-decisions.md](08-decisions.md); DDL in
[03-contracts.md](03-contracts.md).

### 2026-10-06 — `make app-local`: try a change in the installed app

The owner wanted to iterate on the Mac app without a release per change.
`make app-local` builds this Mac's architecture only and swaps it into
/Applications. The app quits as on Cmd+Q and its daemon is replaced. Sessions
survive through the pty-host. A rebuild after a change takes about 30–40 s on
the M1 Pro, measured 2026-10-06. The app now also replaces its own daemon
when the bundled one differs (ADR-040 amendment). See
[21-app.md](21-app.md) and `app/README.md`.

### 2026-10-06 — A continue keeps the session's permission mode

The owner runs Claude Code with permissions skipped; continuing a session from
Caprock started it in the default mode, which then asked before every command,
because `POST /v1/agents` with `resume` carried no mode. The daemon now fills
an absent `permission_mode` on a resume or relay with the mode the session's
own hooks last reported (`store.LastPermissionMode` over the stored payloads;
no migration — every hook payload already carries `permission_mode`), and
otherwise with a new setting, `spawn_permission_mode` (Settings → New
sessions), which the two new-session dialogs also open on; they did not
remember a mode before. `resume.permission_mode` says the mode in advance, and
the continue controls show it and let it be changed. The trust prompt is
independent of the mode and was already pre-accepted for every Claude Code
launch. Contracts in [03-contracts.md](03-contracts.md), screens in
[04-ui.md § Continue, and why not](04-ui.md#continue-and-why-not).

### 2026-10-06 — One-click signed app updates (WP-21, F20)

The app updates itself: **Update to vX.Y.Z — Restart** in the status strip
downloads with progress, verifies a minisign signature and the version it
was signed for, installs and restarts; the relaunched app moves its own
daemon onto the new bundled one ([ADR-042](08-decisions.md#adr-042--the-app-updates-itself-in-one-click-a-minisign-signed-bundle-one-channel-checked-only-when-the-release-check-is-on-or-the-user-asks),
[21-app.md § Updates](21-app.md#updates)). Releases carry the signed bundles
and `latest.json` once the two signing secrets are set. Verified for real on
macOS 27 (M1 Pro), 0.0.1-test → 0.0.2-test from a loopback server, isolated
HOME and data dir: a manifest with the wrong signature was refused ("did not
verify", the bundle untouched); the right one installed and restarted the
app in about a second; the daemon moved from 0.0.1-test to 0.0.2-test while
a shell's pty-host and process stayed alive; the new `Caprock.app` had no
`com.apple.quarantine` attribute (only `com.apple.provenance`), and opened
through LaunchServices (`open`) with no Gatekeeper prompt, `syspolicyd`
logging an allowed scan. `bench/update.mjs` then checks the owner's bar end
to end: tabs, order, front tab, split and sizes, sidebar, window, scroll
position, a half-typed line and every session process are the same after
the update — 12 of 12 checks passed on 2026-10-06 with 3 fake agents and a
split shell, and the scroll check failed as it should with the saved place
removed.

### 2026-10-06 — Benchmarks (WP-16)

`bench/` measures every row of [21-app.md § Budgets](21-app.md#budgets) with
one command per OS (`bench/run-macos.sh`; `run-linux.sh` and
`run-windows.ps1` written, not yet run), against a throwaway daemon with the
fake `claude`. The app is a `--features snapshot` copy under its own bundle id,
launched in the background and placed off screen; a page hook run before the
page's scripts types through the page and times paints, and the terminals
register with it only when it is present (`ui/src/lib/benchhook.ts`). The
phone harness drives headless Chrome at 390 px through a TCP proxy that drops,
stalls and slows the network. Ported from the Tauri spike's `bench/`.
Three runs on the M1 Pro before any fix (`bench/results-2026-10-06/`) failed
memory with one tab in RSS (the footprint was 198 MB), CPU with the window
hidden (about 1% against 0.2%) and a 71–154 ms stall when the first tab of a
launch opens. Memory budgets are now stated in physical footprint (owner's
decision, RSS kept as a column). Fixed in the same package: the shell checks
the daemon every 5 s while hidden, the page stops polling while hidden (the
live socket stays), slower tray polling while visible, a terminal warmed up
after start, replays written in 16 KB slices, and a ping after 20 s of
silence for half-open connections. Three runs after the fixes
(`bench/results-2026-10-06-fixes/`, load 2.3–6.8): 15 rows pass; CPU hidden
still fails (0.30–0.34%), the first-tab stall is 69–134 ms (2 of 3 runs over
100 ms), echo p50 is 12–13 ms against 12. Next steps are in 21-app.md.
Orca (1.4.220) runs are scripted and not run.
### 2026-10-06 — GitHub: connect, clone, pull requests, checks and reviews (WP-19, F14)

Built overnight without the owner; the product decisions are listed in the
PR. Auth is [ADR-039](08-decisions.md#adr-039--github-the-daemon-talks-to-the-api-with-the-gh-login-a-pasted-token-or-a-device-flow-token-that-never-leaves-it),
the contract [03-contracts.md § GitHub](03-contracts.md#github).

- **Daemon.** `internal/github`: a `net/http` client that refuses any host
  but the API's, with an ETag cache (a `304` costs no rate limit), rate
  limits read from the headers and a pause per resource until
  `Retry-After` or the reset, and every failure classified (`auth`,
  `scope` naming the missing scope or permission, `not_found`,
  `rate_limit`, `exists`, `network`, …) with what was being done. Token
  sources: `gh auth token` on demand, a pasted token, the device flow when
  `github_client_id` is set. Repositories (yours, an owner's, search),
  owners, create a repository (remote added, pushed through the Changes
  push), open a pull request (pushed first), and a tracker that follows
  each worktree's pull request: at most once a minute per repository,
  doubling to 8 minutes, live `github` frames, `ci`/`review` notify frames
  on transitions. Routes in `internal/api/github.go`; reads on the viewer
  list, PR and refresh on the controller list, the rest machine-only.
- **UI.** Settings → GitHub, the clone picker in ⌘O and the phone's Start
  work, *Create a GitHub repository…*, the Changes view's GitHub strip and
  pull request sheet, the sidebar's pull-request icon, the phone's pull
  request card.
- **Incident and fix.** A live run of a throwaway daemon with a scratch
  `$HOME` stored a pasted token through `security add-generic-password`
  without naming a keychain; macOS found no default keychain under that
  `$HOME` and showed the owner "Keychain Not Found" with *Reset To
  Defaults* (cancelled; nothing was written). Since then the Keychain
  backend refuses to run without the login keychain's path, read from the
  OS user record rather than `$HOME`; a missing keychain or a failing
  `security` falls back to the `0600` file with a note in Settings; the
  store is read at startup only when a stored token is in use;
  `CAPROCK_SECRET_STORE=file` forces the file and every test and throwaway
  daemon sets it; the backend is tested by its argv only.
- **Tests.** Go against an `httptest` fake GitHub: connect, 401 (and the
  `gh` login re-read once), 403 missing scope for classic and fine-grained
  tokens, 404, 422 pull request exists (linked), a secondary rate limit
  with `Retry-After`, a spent primary limit, the network down, `304`s,
  search, the device flow (disabled, approved, denied), push before a pull
  request and a failed push, following and notifications, worktrees found
  after startup, create repository, the token never sent to another host,
  the keychain argv and its fallbacks, roles through the API. vitest for
  the settings, picker, pull request form, status and phone card.
  Headless Chrome at 1440×900 and 390 px against a throwaway daemon and a
  fake GitHub.

### 2026-10-06 — Changes: review, commit and push without a terminal (F14 groundwork)

The worktree's Changes view in the app and a commit panel on the phone's
Changes tab, decided without the owner (the decisions are in the PR). It is
the git half WP-19 builds the pull request on.

- **Daemon.** `internal/projects/changes.go`: status (porcelain v2 `-z`,
  numstat per side, remotes from one `git config` call), one file's diff
  (1 MB cap, binary and rename aware), stage and unstage of files or one
  hunk (`git apply --cached`, guarded by the patch's token), a two-step
  discard (a token over the files' status, size and mtime), commit (hooks
  run, their output returned; a refusal keeps the index), push (same-named
  branch, upstream set when not yet tracking it, never forced), pull
  (`--ff-only`), fetch. Fixed argv, `--literal-pathspecs` for path
  commands, timeouts per kind, writes serialised per worktree, failures
  classified (`auth`, `network`, `rejected`, `diverged`, `hook`, …). Routes
  in `internal/api/changes.go`; reads on the viewer list, writes on the
  controller list (ADR-034 amended), under home from a device.
- **Tests.** Go against temp repositories and a local bare remote: status,
  diffs, path escapes (absolute, `..`, patterns, a link out of the
  worktree), hunk staging with a stale token, discard's two steps and a
  stale confirm, a refusing pre-commit hook, first push setting the
  upstream on a branch made to track the trunk, a rejected push left
  unforced, fetch and a diverged pull, an HTTP remote answering 401 named
  as `auth`, a linked worktree, viewer 403 and controller-only-under-home
  through the API. The discard and hunk tokens, the upstream on first push
  and the hook classification were each seen to fail with the check removed.
  vitest for the view, the diff layouts, the commit flows and the phone
  panel.
- **Verified in use** on a throwaway daemon (temp HOME and data directory,
  a demo repository with a bare remote) in headless Chrome at 1440×900 and
  390 px: open from the sidebar's ±N, stage with **s**, stage a hunk,
  discard with confirmation, Commit & Push publishing the branch; on the
  phone, tap to stage and Commit & Push. A 6,000-line rewrite scrolled at
  16.7 ms a frame in both layouts. No horizontal page scroll at either
  width.
- **Fixed on the way:** a project with one linked worktree and nothing
  running read as a single checkout named after the linked branch; the main
  checkout now keeps its row.

### 2026-10-06 — Find, open in editor, terminal look, update notice (F16, F18, F21, F12)

Four app features from WP-20, WP-23 and F12, each with its tests and each
decided without the owner (the decisions are listed in the PR).

- **Find in scrollback (F16).** ⌘F opens a bar over the focused pane, on the
  official `@xterm/addon-search` (0.16.0, the release paired with xterm
  6.0.0 — the one new dependency); its highlights are decorations, so the
  app terminal now sets `allowProposedApi`.
- **Open in editor (F18).** Daemon-side, mirroring open-in-terminal:
  `internal/editor` finds VS Code, Cursor, Zed and nine JetBrains IDEs once
  per run and opens a path with an argv (`open -a`, or the bundle's CLI for a
  line); `GET /v1/editors` and `POST /v1/editors/open` refuse anything not
  local in the handler as well as at the device gate. Settings → Editor is
  the daemon's `editor`. Windows has none yet. No editor was launched on a
  real screen in testing: the argv and the refusals are unit-tested, the
  launch itself is a manual check.
- **Terminal themes and fonts (F21).** Caprock, Paper, Catppuccin Mocha,
  Tokyo Night and Solarized Dark (licences checked: all MIT); faces measured
  on a canvas; size, line height, cursor; per browser; every pane re-themed
  in place. A light palette lifts dim text to 4.5:1, which is the fix for
  the 2026-10-04 "grey on cream" report applied where it can be.
- **Update notice (F12).** The status strip's *vX.Y.Z is out*, with
  `app_command` (the cask) beside `command` (the formula). The checker now
  runs at most every 6 hours on an hourly tick, with an ETag (hourly on a
  five-minute tick since 2026-10-15, ADR-042 as amended).

The dashboard's own terminal (`Terminal.tsx`) keeps its fixed graphite
palette: the settings are the app workspace's.

### 2026-10-06 — Docs for the desktop app (WP-18, repo side)

The README now leads with the app: what it is, the cask and the daemon's
install side by side, a screenshot of the workspace, and a short section on
the window, the menu bar, the hotkey and notifications; the daemon, the
dashboard and every CLI section stay. [docs/app.md](../docs/app.md) is the
new user page — the layout, the keys, the menu bar and badge, the hotkey,
notifications (when Approve is offered), pairing with the Tailscale QR, and
starting work from the phone — linked from
[docs/install-app.md](../docs/install-app.md). [04-ui.md](04-ui.md) gained
the tab strip, the outside-the-window surfaces, Settings → Global shortcut,
the pairing address picker and Start work.

The screenshots (`docs/shot-app.png`, `docs/shot-app-light.png`) use demo
data only: a throwaway daemon with its own HOME and data directory, four git
repositories and five synthetic transcripts made up for the picture, hook
payloads for the live and waiting states, and a shell tab running
`git log` and `go test` in the demo repository, captured in a headless Chrome
at `/?app=1#/app`. They show no path, name or figure from a real machine.
The site's download page is WP-18's other half, in the private site repo.

### 2026-10-06 — App UX from Orca; the menu bar popover

The best of the reference app's workspace at the least cost, picked by value
per effort against what already existed ([04-ui.md § The app
workspace](04-ui.md#the-app-workspace)): split panes (F15, on the pane tree
WP-04 stored; ⌘E, ⇧⌘E, ⌘[ ⌘], ⇧Enter in the palette, draggable and
keyboard dividers), ⌘J to the next session waiting on you, and a palette that
ranks matches, lists what waits first and turns unmatched text into a new
agent in a new worktree. Not taken: a changes view with commit and pull
request (GitHub is P1 under decision 4, and it needs new daemon write
endpoints); unread markers (the amber dot and the inbox already say "your
turn"); search in scrollback (needs `@xterm/addon-search`, a new
dependency). On macOS a left click on the menu bar icon now opens a popover
window (`app/src-tauri/src/popover.rs`, page `#/tray`, capability `tray` with
`tray_open`, `tray_hide`, `tray_fit`, `hotkey_status` only; ACL tests); a
right click keeps the WP-10 menu. The status strip's plan percentage now
rounds as Now does (it floored: 41% beside Now's 42%). Checked in headless
Chrome against an isolated daemon with fake sessions at 1440×900 and
1280×800, light and dark (splits, palette, the new-task sheet; no
horizontal scroll, no console errors), and the popover page at 380 px in both
themes. The popover is a non-activating `NSPanel`: in a background run of
the app (`--features snapshot`, its `popover` hook toggling it as a click
would, the app first hidden and shown again without activation), the front
application stayed the one the user was in, the main window stayed behind
it, and after closing nothing of Caprock's was above it; the control run
with an ordinary window switched the front application to Caprock and left
its main window on top and key. Not exercised: clicking the real menu bar
icon or a button in the panel (input on a desktop in use), Windows and
Linux.

### 2026-10-06 — Phone resilience client (WP-13)

One reconnect policy for `/v1/live` and every terminal
(`ui/src/lib/reconnect.ts`, [03-contracts.md § Client reconnect policy](03-contracts.md#client-reconnect-policy)),
the honest state indicator (`ConnectionState`) in the header, the app's
status strip and over the terminal, and the keys bar's offline queue
([21-app.md § Phase A](21-app.md#phase-a--resilience-and-starting-work-p0)).
Tests: fake timers and a fake network playing the MVP list's 20 events
(Wi-Fi off and on, Wi-Fi to cellular over Tailscale, 60 s of airplane mode,
5% loss at 300 ms, plus 30–40 s stalls and a 10–30 minute sleep) against both
clients, as an Android and an iOS profile: every event recovers with no call
from outside, the announced ones within 1 s, median 100 ms in the simulation;
every key typed exactly once; 10,000 inputs across 50 forced disconnects
(1006, 1011, half-open) echoed once each. Each was seen to fail against a
broken build (no wake binding, no resend, a trusted stale socket, a late
deadline, no prompt check, raw keys queued). Verified in headless Chrome at
390 and 320 px against a throwaway daemon with the fake `claude`, through a
TCP proxy that resets, refuses and black-holes connections (2026-10-06, one
run): Wi-Fi off and on with a held message, live and delivered 107 ms after
the network returned; half-open detected after 23.8 s of silence; a 40 s
stall live 103 ms after it ended; 300 ms each way with every connection reset,
live in 1.7 s; five more Wi-Fi cycles 102–206 ms; a 30 s frozen page live
1.5 s after it woke; every message echoed once. Not yet run on a real iPhone
or Android phone over LAN and Tailscale, which the Phone v2 definition of
done requires.

### 2026-10-06 — The chat view (WP-14)

A session as a conversation, on the session page (Chat tab, the default at
phone width) and in the app workspace (a tab's chat button). Built from
stored events through the existing endpoints, merged by id and ordered by
`(ts, id)`; input through `POST /v1/agents/{id}/input`. No new endpoint; one
fix to `?before=`, which skipped rows sharing the cursor's millisecond. Tests:
50 messages out of order plus 10 duplicates over the live socket render in
server order, once; a reset refetches in place; 200 streamed while scrolled
up and older pages revealed keep the first visible message (jsdom geometry).
In headless Chrome on a preview daemon with a synthetic 2,000-message
session: at 1400×900, 390 px and 320 px the first visible message moved
0 px while 200 messages streamed (sampled every frame) and 0–0.5 px across
eight older-page reveals; the pill read "↓ 200 new"; following at the
bottom, no frame over 17 ms; the Chat tab painted the newest window in
26–45 ms and a cold page load reached it in 328–352 ms; no horizontal
scroll. Typing from the chat at 390 px reached a fake `claude` session
(`you-said:` echoed Greek, Japanese and emoji).

### 2026-10-06 — The notify frame and OS notifications (WP-09)

`internal/alerts` gains a second sender: each decision is also a `notify`
frame on `/v1/live` (plain text, `prompt_id` and `allow`/`deny` for an owned
Claude Code prompt), under the same rules, cooldown and hourly cap as
Telegram, with its own switches (approval on, finished off by default;
Telegram unchanged, off). The desktop app shows it through the official
`tauri-plugin-notification` (`notify` command, daemon origin only), quiet for
the session in front of a focused window and for a prompt no longer waiting;
the click opens the session with its prompt card. Smoke test on the real
binary and the fake `claude`: the frame arrived 2 ms after the
PermissionRequest hook; a stale prompt id 409, the waiting one 204, a second
press 409. In the debug app (hidden window, `CAPROCK_APP_NOTIFY_LOG`, a
throw-away daemon): nothing within 30 s while WKWebView's background
throttling was on, 0.03–0.12 s over six prompts with it off (one outlier of
2.9 s right after launch); a focus event opened the session and its prompt
card's Yes answered the prompt. Notification buttons wait for a decision on a non-plugin crate
([21-app.md § Notifications](21-app.md#notifications)). Not verified with a
real OS notification on screen: the owner's machine was in use.

### 2026-10-06 — Menu bar / tray, badge, global hotkey (WP-10)

The shell gained a menu bar item (tray on Windows and Linux), the Dock or
taskbar badge and one global hotkey ([app/README.md § Menu bar, badge and
global hotkey](../app/README.md#menu-bar-badge-and-global-hotkey)). The page
computes the tray's rows with the dashboard's own formatting
(`ui/src/lib/tray.ts`): Claude's and Codex's plan windows from
`/v1/stats/summary`, asked on the live tick and every 5 s as Now asks it,
today's spend, and the sessions with a permission prompt pending, from the
live socket's `permission` frames; the shell draws them and clears both when
the daemon stops. After a live `reset` (WP-12) or a reconnect without replay,
every live owned session's prompt is asked again (test). Four commands for the daemon's origin only (`set_tray`,
`set_badge`, `hotkey_status`, `register_hotkey`), refused elsewhere (test).
Plugin added: `tauri-plugin-global-shortcut`. The default hotkey is ⌃⌥⌘C on
macOS and Win+Alt+C elsewhere, not the ⌥⌘C / Ctrl+Alt+C first proposed
(Finder and browser conflicts; AltGr on Windows); Settings → Global shortcut
records, resets or turns it off. Checked on the owner's Mac against an
isolated daemon, launched without focus and with an obscure hotkey so no
key of his was taken: hotkey registered (log), a 5-hour window posted
through `/v1/statusline` reached the tray in 4.95 s (the summary's 5 s
interval, as on Now; status-line posts send no live frame), the tray said
"The daemon is not running" when the daemon was stopped and returned with
it, a change from the Settings command was registered and kept, `KeyC` alone
was refused, the badge set and cleared, and the open-session event opened
the session route. Not exercised live, because each needs a key press or a
click on a desktop in use: pressing the hotkey, clicking a tray row, the
badge with a real permission prompt, Windows and Linux.

### 2026-10-05 — The app workspace (WP-04, WP-06, WP-11 interface)

`#/app` is a terminal-first workspace: sidebar (inbox, projects, worktrees,
sessions), per-project tabs on the WP-03 terminal client (`TermClient`), an
inspector, a status strip and the keyboard map ([04-ui.md § The app
workspace](04-ui.md#the-app-workspace)). Projects and shells use the
engine's `/v1/projects` and `/v1/shells` (#213), with sessions-derived
projects for an older daemon; sessions in folders that are not listed
repositories sit under *Other folders*. Verified on a preview daemon (copy of
the owner's database): 22 seeded projects with branches and worktrees, a ⌘T
shell in caprock listed under its checkout and alive after a daemon restart,
`octocat/Hello-World` cloned from ⌘O with progress and selected when listed,
~/Downloads/caprock under Other folders as `Downloads/caprock`. Measured in headless Chrome against a
preview daemon with the fake `claude` (2 runs × 100 keys each, 2026-10-05):
echo p50 5.7–11.2 ms on the app route against 16.1–16.4 ms on the dashboard's
terminal at load 0, and 19.0–19.1 against 19.2–19.4 ms at 1,000 lines/s.
Headless numbers are not comparable with the spike's headed or WKWebView
figures; the WKWebView run waits for the Tauri shell.


### 2026-10-05 — The desktop app: shell, supervisor and CI (WP-01, WP-02)

`app/` is the Tauri v2 shell: one window, native chrome on macOS (overlay
title bar, inset traffic lights, sidebar vibrancy), size and position
remembered, links to the system browser, downloads through a save dialog. It
loads the dashboard from the daemon at `/?app=1#/app`, or a bundled fallback
page when no compatible daemon answers. The supervisor uses a running daemon
whoever installed it, refuses one below `MIN_API_LEVEL` with its upgrade
command (or **Update** for a daemon the app installed), and on a first run
asks once with the background-service switch on, then copies the bundled
daemon to `<data_dir>/bin` and runs `caprock service install` or `caprock up`.
Commands are granted per origin; tests check that the daemon's pages cannot
start, update or reconfigure the daemon and that other origins get nothing.
The daemon gained `api_level` (`/v1/status`, `runtime.json`), `exe` in
`runtime.json`, and `CAPROCK_SERVICE_LABEL` so an isolated install never
touches the real login agent. CI builds, tests and bundles the app on three
OS. Checked against isolated daemons on the owner's Mac without taking focus:
first run with the service on, reuse of a running daemon (one process),
`caprock down` and `kill -9` (fallback in 2.0 s, back 0.6 s after the service
restarted it), a Homebrew 0.74.0 daemon refused with `brew update && brew
upgrade caprock`, and an outdated app-installed daemon updated in place.
Launch to the dashboard: 0.44–0.59 s. Not exercised live: the external-link
and download handlers and the menu switch, which would have opened a browser
or a dialog on a desktop in use.

### 2026-10-05 — Terminal protocol v2 (WP-03)

The terminal socket gained version 2 beside version 1
([contract](03-contracts.md#terminal-socket-protocol-v2)): byte offsets
counted in the pty-host and carried across a daemon restart, resume from
`since` without a repaint, numbered input applied once per tab (the table in
the pty-host, frames `J`/`K`), acks, ping/pong with a 25 s deadline, the exit
code before the close, and a ring the daemon reads per client instead of a
queue. The dashboard's terminal speaks it (`ui/src/lib/termv2.ts`): it
reconnects forever with backoff, resends unacknowledged keys, and shows a
pill instead of writing into the terminal. Tests: 10,000 inputs across 50
forced drops and a daemon restart against a real pty-host arrive exactly once
and the client's output is byte-identical to the terminal's; resume inside
and past the ring; a stalled client never slows the output or another
client; holders and daemons from before v2 against new ones. Checked in a
headless Chromium on a preview daemon: `kill -9` of the daemon mid-word and
25 s of network loss mid-word, and the program received each word once. Left
for WP-04: the hidden-tab close after 30 s and the mode reset on exit.

### 2026-10-05 — Projects, shell tabs and worktrees in the daemon (WP-05, WP-07, WP-08 engine)

Migration 0041 (`projects`), `internal/projects` (list, seeding, fsnotify git
watcher, clone ops), `agents.AddWorktree`/`RemoveWorktree` and
`agents.SpawnShell`, the `/v1/projects` and `/v1/shells` endpoints and the
`project`/`op` live frames; ADR-034 amended for the phone. A shell writes no
session row at all (rather than a row flagged `internal`), so no query can
forget to leave it out. Verified on a preview daemon (temp HOME, copy of the
owner's database, fake `claude`, port 4637): 22 repositories seeded from the
sessions table, every one with git state, `GET /v1/projects` in 19 ms; no git
process in 30 s idle with 22 projects watched (801 watcher descriptors, 253 of
them one repository with 24 worktrees); `octocat/Hello-World` cloned with
progress frames, a repeated `op_id` returned the same op; a checkout in a
terminal reached a `project` frame in 0.32 s; worktrees on a remote-only
branch (tracking), a new branch, a branch checked out elsewhere refused with
git's message, a dirty one refused, a clean one removed with its branch kept;
a shell survived a SIGTERM restart of the daemon, its screen repainted and
typed into after it, with no session row. Not done here: the sidebar (WP-06),
the New shell action in the UI, and Windows run only in CI.

### 2026-10-05 — The desktop app, planned before any code

Owner decision: a desktop app on Tauri v2 — a thin Rust shell around the
existing React UI and xterm.js, with the Go daemon as the only engine — for
macOS, Windows and Linux, mobile later from the same code ([ADR-038](08-decisions.md)).
It supersedes the Swift plan of PR #180, whose measurements stand. The product
spec is [21-app.md](21-app.md) (features P0–P2, performance budgets, terminal
protocol v2, projects, notifications, phone v2, security, distribution, open
decisions); the execution plan with milestones from 2026-10-06 to the MVP on
2026-12-01, work packages and definitions of done is
[22-app-plan.md](22-app-plan.md). The Tauri spike's numbers go into the
`SPIKE` slots of 21-app.md. The competitor teardown moved to the private site
repo. Nothing is built.

### 2026-10-05 — Permission prompts survive a restart; removing a session

ADR-035 amended, ADR-037. The prompt an owned session waits on is stored
(migration 0039) and restored on reattach under the same id; a prompt whose
session moved on since is dropped. Sessions can be removed — events, rollups,
day totals — with a tombstone (migration 0040) the recorder honours, from the
session page (machine only) or `caprock sessions rm` (dry run unless `--yes`).
Verified on a preview daemon (temp HOME, DB copy, fake `claude`, port 4791):
a fake session's prompt came back with its buttons after a SIGTERM restart,
Yes typed `1` into the reattached terminal; the 31 scratchpad sessions came out
with every total dropping by exactly their $24.5953297 and the counts by 31; a
transcript written afterwards for a removed id was not recorded while one for a
new id was. The smoke test now carries a prompt across the restart. Not
verified: a real `claude` dialog across a real `launchctl` restart.

### 2026-10-04 (night) — Permission buttons and photos from the phone

ADR-035. A Claude Code permission prompt in an owned session shows as Yes /
the offered second option / No under the command, found by the
`PermissionRequest` hook (now registered; existing installs see one missing
hook and one-click Install adds it) and answered with `1`, `2` or Esc — keys
measured on Claude Code 2.1.289. The phone's keys bar gains Photo (camera or
library, downscaled to 2048 px). Verified on an isolated daemon (real HOME so
a real `claude` could log in, separate data dir with a DB copy, `--no-hooks`,
port 4611; the PermissionRequest hook registered only in the test project's
`.claude/settings.local.json`): a real Claude Code session hit Bash and Write
prompts; through the LAN address as a controller at 390px, Yes ran the
command, No rejected the write, *Yes, and don't ask again* saved
`Bash(python3 *)`; a 4032×3024, 11.6 MB photo arrived as a 2048×1536, 1.6 MB
JPEG whose path was typed in. Demoted to viewer, the same page saw the prompt
without buttons and got 403 on answering and on paste. No horizontal overflow
at 320–390px. Not verified: a real phone's camera, Codex/OpenCode (no
buttons: neither reports approvals in a structured way).

### 2026-10-04 (night) — Fully working from the phone

Owner, the same evening: "I want to be able to fully work from the phone."
ADR-034 amended: a controller may start in bypass mode (the phone asks once,
inline), in any folder under home or a new one there (symlinks resolved), and
browse folders under home. `command`, `args`, `chat` and paths outside home
stay refused. Verified on an isolated daemon (temp HOME, DB copy, fake
`claude`): over the LAN address a controller token started a fake Claude Code
with `--permission-mode bypassPermissions` in a folder it made under home;
`/private/tmp` (a known project outside home), a symlink to `/etc` and `..`
out of home were refused; Browse and Recent listed only folders under home. In
Chrome at 320–390px the dialog showed Browse, the inline bypass confirm and a
16px path field with nothing past the edge. The keys bar field, meant to be
16px since the controller shipped, measured 12px (`.input` outranked the
utility) and is fixed. Not verified: a real phone on Wi-Fi.

### 2026-10-04 (late) — The phone as a controller

The owner's top priority: work from the phone, on his own network. A paired
device now holds a role ([ADR-034](08-decisions.md)): pairing makes a viewer,
and **Let it control sessions** in Settings makes that one device a controller,
which may start a session in a known project (Claude Code, Codex, OpenCode),
type into it, answer approvals and stop it; **Take control away** undoes it on
the next request and the next keystroke. Every registered route is tested for
the machine, a viewer and a controller (`internal/api/controller_test.go` reads
the routes out of `api.go`). Verified on an isolated daemon at the LAN address:
a 390px phone (Playwright, mobile emulation) paired as a viewer got 403 on every
mutating call and no controls; promoted, it started a Claude Code session in a
known project, typed a prompt through the keys bar (recorded as the session's
`turn.user`), sent Esc/Tab/↑/Ctrl+C as `1b`/`09`/`1b 5b 41`/`03`, and killed it;
demoted, it lost the controls and its open terminal closed. Real Chrome over the
LAN address rendered the terminal and the typed line. The 390px pass also
fixed Now and the session page running past the right edge (implicit grid
columns, an unshrinkable truncate, the Panel's centred control). Not verified:
a model's reply — the preview HOME has no Claude login.

### 2026-10-04 (later) — Settings in plain words, and the phone by QR code

The owner on the Settings screen, translated: "honestly, NOTHING here is
understandable, and it should be easy and simple" — above all the block for
reading Caprock from a phone. It is now sections with plain titles and a
one-line description per option; the phone is three steps and one button that
turns network access on and shows a QR code drawn in the browser
(`ui/src/lib/qr.ts`). Scanning it pairs the phone with no typing. Verified on an
isolated daemon: the rendered code decoded to the pairing link, a second
browser on the LAN address paired from that link alone and read the dashboard,
and Remove (while on and while off) took it out. Three defects found on the
way: the CGNAT range was admitted as Tailscale on any interface (now only on
Tailscale's own), the off state reported no devices although `devices.json`
kept them, and the header was 882px wide on a 390px phone. See
[04-ui.md § Settings](04-ui.md#settings) and [03-contracts.md](03-contracts.md).
### 2026-10-04 (night) — Feedback round on Now

- Owner feedback on the preview, all on Now: bigger agent tiles with the ring
  labelled "of spend"; Live pulse rows open in place (today's cost and
  tokens, live sessions with state, terminal / Open repo / Open session),
  remembered per browser; the pulse's agent indicator at reading size with a
  state pill; plan-limit rings that show only what is used, a forecast as
  one sentence from the new `limit_at`, and a one-line explainer; the hooks
  banner installs hooks itself (`POST /v1/hooks/install`, the CLI's code
  path), names the settings file and can be dismissed.

### 2026-10-04 — Sessions Caprock starts survive a Caprock restart

The owner upgraded, Caprock restarted through `launchctl kickstart`, and the
session he had started from the dashboard was gone — `claude` exited 143, the
SIGTERM the daemon's own shutdown sent it. He expected to come back to it
running. Now each owned session runs under a `caprock pty-host` process that
holds its PTY and scrollback and outlives the daemon; the next daemon
reattaches it at startup, repaints the terminal from the holder's ring, and
typing carries on. Pause, kill and resize go through the holder; the session's
pid is still the agent's. The plist gains `AbandonProcessGroup` and the systemd
unit `KillMode=process` — existing installs pick them up on `caprock service
install`. The "terminal went with that run" panel is rewritten for what is left
(sessions from older releases, a holder that died) with **Continue it here** as
the primary action. A smoke test runs the real binary with a fake `claude`,
stops the daemon (SIGTERM, then a hard kill), starts a new one, and types into
the same session, on all three OSes. Honest limit: a session started by the
release before this one is in that daemon's PTY, so the upgrade that installs
this still ends it. See [ADR-033](08-decisions.md#adr-033--an-owned-session-outlives-the-daemon-its-terminal-lives-in-a-pty-host)
and [03-contracts.md § Terminal holders](03-contracts.md#terminal-holders-caprock-pty-host).
### 2026-10-04 — Open a session in your own terminal

The owner finds typing in the web terminal uncomfortable. A session now opens
in the terminal application the user already has — **Open in Ghostty ↗** on
the session's title row beside Open repo, and on the Projects `>_` menu — running the
agent's own resume command in its folder, and Caprock goes on watching it
through hooks and the transcript like any session started by hand. Ownership
decides what is offered: an ended session resumes; one Caprock runs can be
moved (its process stopped first, then the window opened, then `owned`
cleared) or forked; one running elsewhere can only be forked, and only Claude
Code forks without a copy of the cost. Verified for real on the owner's Mac:
Terminal.app (a `.command` file, no Automation prompt) and iTerm2 3.6.6
(AppleScript), each opening a folder named `w dir $HOME 'q' "dq"` and running
a harmless `echo`. Ghostty, WezTerm and kitty are written from their
documentation (none installed there), Warp is best effort (installed, never set
up), and Linux and Windows argv are tested as data, not run. iTerm2 asks
"OK to run …?" for every `.command`, which is why it is driven over AppleScript.
No migration. See [02-architecture.md § Native terminals](02-architecture.md#native-terminals),
[03-contracts.md](03-contracts.md) and [04-ui.md](04-ui.md#open-in-my-terminal).

### 2026-10-04 (evening) — The terminal takes the keyboard first; repo links; kept figures

The owner reported that opening a session's terminal froze the browser and
typing lagged. Profiled in headless Chrome against a `.backup` copy, with a
fake `claude` printing 4000 coloured lines and a 12 fps spinner:

- **Before.** The WebGL addon was loaded synchronously before the socket was
  created (context creation 1455 ms in the owner's Chrome; shader linking
  420 ms of self time in one headless run). The terminal mounted only after
  the session detail (about 500 KB) arrived, and that detail was refetched on
  every live event. Nothing took focus, so keys typed on open went nowhere
  until a click. First echo 1.2–1.6 s after navigation, with a click; a key's
  dispatch blocked for up to 200–290 ms.
- **After.** Focus and the socket first, WebGL after the first output and
  1.5 s with no typing, the terminal mounted before the detail, and the detail
  polled every 30 s on the Terminal tab. First echo 0.4–0.8 s with no click
  (one cold-cache run 2.9 s); dispatch blocked for 13–94 ms. Steady echo once
  WebGL is in is unchanged (20–70 ms).

Also in this run, all in [04-ui.md](04-ui.md): the Projects row's terminal is a
full-size button that says what it does (the faint `>_` from PR #137 was never
found); the session header and project rows link the repository and the pull
requests a session opened (migration 0035, `internal/gitremote`); slow
figures show their last value, marked, while they refresh; and a starting
terminal says so, with Retry after 30 s. Owned sessions still die when the
daemon restarts (they exit with 143); that is a separate issue, not addressed
here.

### 2026-10-04 (later) — Answers kept, read from the session, and a dark terminal

The owner opened a session full of long Russian replies and its Answers tab
showed one line, slowly. Measured on a `.backup` copy of his database: the
notes query walked `idx_events_kind_id` — every assistant turn on the machine,
payload and all — instead of the session's own index, 3.3 s cold for 21 turns;
it is 20 ms with the kind index taken out of the planner's hands, and a plan
test holds it. The emptiness was the write path: Claude Code now writes a
thinking line first on every response, the store keeps the first line of a
message id, and the prose after it was dropped as a duplicate — 93% of turns
stored after 2026-09-29 had no text. Later lines are now folded into the row
(parser v4) and a background repair filled 745 turns on the copy. The
terminal's palette is graphite in both themes and no longer read once at
mount, and `/v1/status` reuses its two bulk reads (0.26 s event count, 0.64 s
handoff coverage, cold) for a minute. See
[03-contracts.md](03-contracts.md) and [04-ui.md § The terminal](04-ui.md#the-terminal).

### 2026-10-04 — Click a tool for what it did

- On Lifetime a tool's row opens into its calls grouped by command, file,
  domain, query or MCP action (`GET /v1/tools/drill`). Groups, calls and
  shares are free; output, failure rate, trend per group and hints are
  Premium, removed by the daemon without a licence, with the strongest hint
  sent in full as a teaser. The server gate is written into ADR-022. On the
  owner's database, Bash all time: 1,191 failures in 53,905 results.

### 2026-10-04 — Plan limits in plain words

- Owner feedback: from a "limit at 95%" alert he reached Cost and "did not
  understand anything" (translated). Every window is now a ring plus a
  sentence (used, reset clock, countdown in minutes under an hour, what 100%
  means), a "what these are" line, and advice when a live window passes 85%
  (wait for the reset, or switch to Codex when it has room). One
  `PlanLimitsPanel` on Now and Cost; the alert links to
  `#/cost?section=limits` and the screen scrolls to it. The desktop app's
  stale reading stays off this panel.

### 2026-10-04 — Lifetime, in the site's reading style

- The money leads at display size, then cost per active day and per session
  (exact divisions), the cache, and the counts. Top projects first as a donut
  and a table with shares; tool usage and the model mix as donuts with the
  tail as "other", or as tables (Charts | Numbers). No endpoint changed.

### 2026-10-04 — Share: a Story card, and no empty wait

- The share dialog has a **Story** style: the Week card for today, 7 days,
  30 days or all time (`GET /v1/week?period=`), landscape or portrait.
- **No empty wait.** The owner reported the preview took very long to appear,
  and `/v1/stats/summary` was 4.7 s on his live database. Server speed is a
  separate branch; here the dialog draws the last figures it kept at once,
  shows the card's outline with per-range progress when it has none, warms
  the default card on hover, and shares one round of requests between the
  preview and the save.
- `WeekStats` runs its two payload readers beside the rest and no longer has
  SQLite sort the loop replay's payloads: all time went from 18.8 s to about
  11 s on a copy of the owner's database. Most of what is left is page reads:
  the same loop query took 1.8 s warm in the sqlite3 shell and 0.46 s with
  `PRAGMA mmap_size`, which is a store-wide setting and was left to the
  endpoint-speed work.

### 2026-10-04 — Now: At a glance, plan-limit gauges, who is working

- **At a glance** (after All time) draws the all-time cost by model, the bill
  by token type and tool calls as hand-drawn SVG donuts, with an agents row
  and a Charts | Numbers switch. New `GET /v1/glance`; the agent split moved
  into `store.AgentSplit`, which the Week uses too.
- **Plan limits** moved from a Today cell to a full-width panel of ring
  gauges under Today, grouped by agent, with reset countdowns; the forecast
  stays the daemon's and Codex's stays absent.
- **Live pulse** rows show the model name and live subagents ("×N").
  `SessionSummary` gained `model_display` and `live_subagents`.
- **Migration 0031** (`idx_events_turn_agent`): the first `/v1/glance` took
  81 s on a copy of the owner's database, almost all of it one sidechain
  lookup per session that SQLite planned on the `kind` index. Forced onto
  `idx_events_session_ts` and with both all-time reads covered, it takes
  0.44 s cold.
- Verified on a copy of the owner's database with a near-limit fixture (82%
  with a forecast, 64%, a stale 91%) in both themes and at 390px. At 390px
  the page header and the All time tables still overflow sideways, as they
  did before; the new blocks fit.

### 2026-10-04 — Week: a card of what the agents shipped

A **Week** tab draws one week of this machine's work as a card to post —
landscape 1200×675 or portrait 1080×1350, in the dashboard's own theme —
from `GET /v1/week`. Pull requests opened and merged, commits, files and
≈lines are read from the agents' own successful tool calls; nothing asks
GitHub. On a copy of the owner's database the week of 2026-09-27 in UTC came
to 131 opened (all 131 confirmed on GitHub), 128 merged locally with 3
unreadable merges left out (GitHub: 126 of the 131 merged, plus Dependabot and
`shots/*` merges the agents also ran), 235 commits and $474.40 — the same
figures the hand count produced. The longest loop is found by the live
detector's rule and priced by the same function as the alert
(`contexttax.PriceSeries`, extracted for it).

### 2026-10-04 — Continue in another agent

"Continue in… ▾" on a session page starts a new session in any agent Caprock
can start, in the same folder, with a brief as its first message: the last
substantial passage, the working tree now, and the PRs the session opened
([ADR-032](08-decisions.md), `internal/relay`). The user reads and edits the
brief before it is sent, and the dialog says first that this is a new session
with a summary, not the same conversation. The two sessions name each other
(`sessions.relay_from`, migration 0036). The brief goes on the agent's command
line — every one of the four takes a first message there — so nothing races a
TUI that has not drawn yet. The handoff's clip and age helpers moved into
`internal/relay` and are shared. Verified on an isolated daemon at no cost:
relayed into Codex pointed at a closed port (the multi-line brief arrived as
its first message, intact) and into OpenCode (`--prompt`, linked exactly),
from a seeded Claude Code session whose transcript was gone — the case where
plain continue cannot help. PRs are found only for Claude Code, which records
them; the others' are not guessed from command text.

### 2026-10-04 — Choose the agent when starting a session

The New session dialog starts Codex and OpenCode as well as Claude Code and
Gemini CLI, offering only the agents whose binary the daemon finds (the login
shell's PATH, then the installers' directories), and remembering the last
choice per viewer. The argv per agent is a table (`internal/agents/argv.go`),
which [ADR-026](08-decisions.md) asked for once a third CLI arrived, built from
`codex --help` (0.160.0) and `opencode --help` (1.15.10) and then run, not from
memory: the dotted `-c` trust override that looked right in the docs did
nothing, and an inline table did ([19-codex.md](19-codex.md)).

The half that took the time was the observer. A spawned Codex or OpenCode
session would otherwise appear twice — a terminal with no cost, a cost with no
terminal — because neither CLI can be told an id. `internal/sessionlink` joins
them: OpenCode exactly, from `session.created` on the TUI's own server
([16-opencode.md](16-opencode.md)); Codex by a stated heuristic on folder,
originator and thread start time ([19-codex.md](19-codex.md)). The link is
stored as `sessions.native_id` (migration 0032) and the importers file the
agent's events under Caprock's session, so one page has the terminal and the
cost; "continue here" now works for Codex and OpenCode sessions that have
ended. Verified end to end on an isolated daemon with a scratch HOME, at no
cost: Codex pointed at a closed local port, OpenCode's free tier refusing this
version.

Two smaller defects surfaced while using it. A session with no events showed
"idle 739892d ago" — Go's zero time read as a timestamp. And an owned Codex or
OpenCode row would have been ended by the clock while its process ran, because
the staleness sweep treated every row of those agents as history; it now
judges an owned one by its pid like any other session Caprock started.

### 2026-10-04 — Documents dropped into the terminal arrive, by name

The owner dragged documents from Finder into a session and nothing usable
happened. Measured against the live daemon: `text/markdown` and an empty type
both came back 415, and a browser gives an empty type for `.md`, `.csv`,
`.json`, `.yaml`, `.log` and source files. Only the first dropped file was
sent, and it was stored as `<timestamp>-<rand>.<ext>`, so Claude saw a
meaningless name. Now the name travels with the bytes, the daemon decides by
extension from an allow-list (MIME as the fallback), keeps the sanitised name
in a directory of its own per paste, and the terminal sends every file in order
and says which types are accepted when it refuses one. See
[04-ui.md § The terminal](04-ui.md#the-terminal) and
[03-contracts.md](03-contracts.md).

### 2026-10-01 — `caprock export`: the record, out

A stranger on Threads read Caprock as "parsing heavy JSON" and proposed one
normalized table for every agent (FB-041). That table is the `events` table;
what was missing was a way out of it. `caprock export` writes `events` or
`sessions` as TSV, CSV or JSON lines with a fixed, documented column set
([docs/schema.md](../docs/schema.md), [03-contracts.md § Export](03-contracts.md)),
reading the database read-only so it works with the daemon down.

### 2026-09-30 — Reliable under load, and picking up after a restart

The dashboard stalled on a busy machine: every panel refetched on each live
frame without waiting for the last request, so summary queries piled up behind
one another. Requests now wait their turn; migration 0026 put `internal` back
into the covering indexes (every aggregate filters on it since 0024, so none of
them covered any more — `/v1/history?range=all` took 9s on 300k events), and a
test now fails CI if a hot query's plan stops using its index. Hook events are
no longer lost when the database is busy (41 in the owner's log, each "context
canceled"), the log file is capped at 64MB (it had reached 4.6GB of one
repeated warning, now logged once per model), and a restart reads only the
Codex transcripts that changed (it re-read 161 files, 1.1GB, each time). The
login-shell environment for spawned sessions retries after a failure and
`caprock status` says which environment sessions get (FB-033).

Vova lost his sessions after an OS update (FB-037–040). Ended cards now say
when the session was worked in, not when it closed — on the owner's database 7
of 101 ended Claude Code sessions showed a time more than 10 minutes after
their last work (`sessions.worked_at`, migration 0027, filled for 289 of 304).
After a stop of Caprock or the machine, Now lists the sessions it cut off,
each with continue: checked on a copy of the owner's database with a
simulated stop, it named exactly the two sessions closed at that moment and
none of the live ones. `/clear` and fork chains fold into one card, joined only
by recorded links (4 on that database). A session last heard from before the
machine booted is ended whatever its pid answers — a reboot hands old pids to
other programs, which kept such sessions "live" with an empty terminal — and a
session Caprock started before its own restart offers continue instead of an
empty terminal.

`gpt-6-astra` and `gpt-6.1-sol` were priced (27 astra turns had shown as
"Partial cost"), and the gpt-6 rows carry OpenAI's 1.25x cache-write rate,
which Codex reports no tokens for. The memory handoff became measurable: on
the owner's database a session continuing the previous day's work reached its
first edit no faster than one starting cold (17 vs 16 minutes, 24 vs 23 tool
calls, 18 and 19 Claude Code sessions) with the handoff already on, so an
opt-in holdout now records which sessions got it and the Memory screen compares
the two groups (OQ-11 in [12-risks.md](12-risks.md)).

### 2026-09-29 (evening) — Ended sessions say what they were, and whether they continue

Vova could not tell ended sessions apart, and could not tell why some continued
and some did not (FB-035, FB-036). Cards now carry a description — Claude
Code's `ai-title` (stored in `sessions.title`, migration 0025, backfilled once
from transcripts on disk: 22 sessions on the owner's machine), OpenCode's
title, Codex's thread name ([19-codex.md § Names](19-codex.md#names)), else
the first substantive prompt. On a copy of the owner's database, of 298 ended
sessions 176 showed a title and 77 a prompt: Claude Code 85 of 116 (the blank
ones are empty probes), Codex 99 of 110, OpenCode 67 of 70. The same copy showed 5,788
Codex turns (`gpt-6-sol`, `gpt-6-luna`) stored unpriced — $96.69 outside every
total; the rows were added from OpenAI's list prices and such turns are now
priced on start, with session and daily totals moving in the same transaction.
And `daily_stats` read $3.68 and 7.9M tokens above the events on five Codex
days: migrations 0022/0023 re-imported Codex without taking the first import
out of the daily table. Rebuilt once from events; afterwards events,
`session_stats` and `daily_stats` agree exactly on that copy.
Continue is decided on the server from the disk: of the 116 ended Claude Code
sessions on the same copy, 43 offer a resume that works (12 of them Caprock's
own, which used to hide it), 52 say their transcript was deleted and 21 that
their folder is gone — 65 of those 73 had offered a button that failed. Ended cards now
say when they ended (they read "waiting at the prompt"), carry continue
themselves, and the ended list is searchable on the server — every prompt of a
session, not only its card — and pages past the 200 it used to stop at. See
[04-ui.md](04-ui.md) and [03-contracts.md](03-contracts.md).

### 2026-09-29 (later) — A paste goes in once, and collapses after a reconnect

Vova: a short paste doubled "half the time", and a long one sometimes showed in
full instead of collapsing (FB-034). Two faults. The paste keys read the
clipboard and pasted, and returning `false` from xterm's key handler does not
cancel the browser's own paste, which xterm also handles — driven in real
Chrome over CDP, master sent `ESC[200~hello short ESC[201~` twice for one
Cmd+V, this change once. And the terminal modes: Claude Code sends
`ESC[?2004h` once at startup (182 KB of redraws measured without a second
one), so a terminal that attached after 256 KB of output had bracketed paste
off. After this change the 256 KB snapshot's only `?2004h` is the restored
prefix. Keyboard image paste never reached our handler (xterm stops the event)
and now listens in the capture phase. See [04-ui.md § The terminal](04-ui.md#the-terminal).

### 2026-09-29 — Sessions start with the user's environment, not launchd's

Vova's blocker: an agent in a Caprock session could not reach BigQuery, while
`claude` started from his terminal could (FB-033). Not credentials — the
environment. A session inherited the daemon's, and under launchd autostart
that is `PATH=/usr/bin:/bin:/usr/sbin:/sbin` and nothing from the profile.
Reproduced on the owner's machine: under that environment `claude` could not
find `gcloud` or `bq`; with `internal/userenv` resolving the login shell it
found both and read the active account. Resolving an interactive zsh with a
framework measured 1.5–2.2s here, so it is warmed at daemon start and
refreshed in the background rather than paid per spawn. Verification commands
had the same fault (`go`, `npm` and `make` are not on launchd's PATH) and use
the same environment. See [02-architecture.md § Components](02-architecture.md#components).

### 2026-09-11 (later) — DeepSeek Harness is the fifth agent on the same screen

The owner runs DeepSeek Harness beside Claude Code, OpenCode and Codex, and
Caprock watched none of it — its spend sat outside the one screen that is
supposed to add every agent up. It is now the fifth observation source.

**It is the easiest of the five to read, and the import is a translation.** DSH
writes one append-only JSONL transcript per session, Zstandard-compressed, at
`~/.dsh/sessions/<cwd>/<id>/session.v3.jsonl.zstd`; a `session` header carries
the id and cwd, `assistant/message` carries the per-turn model and `usage`,
`tool/call` and `user/message` carry the calls and prompts. No shim, no config
injection, nothing signalled — the same shape as Codex.

**The token split needed no correction, which is the difference from Codex.**
DSH reports fresh input and cache read separately (`inputTokens` +
`cacheReadTokens` + `outputTokens == totalTokens` on real samples), so the delta
is taken straight through. Codex's input total embeds the cached part and had to
have it subtracted; passing DSH's figures through unchanged is the honest
reading, not an oversight. Cache writes stay zero — DSH reports reads and no
write counterpart, the same as Gemini.

**Cost was already possible.** DSH names `deepseek-v4-pro`, which arrived in the
pricing table with the OpenCode third-party rows, so no pricing change was
needed. A turn whose model has no row is stored with its real tokens and no cost
rather than a guess.

**Verified on the real machine, not only in tests.** `internal/deepseek`'s
live-check parses every transcript under the owner's `~/.dsh`, and the importer
records turns, tool calls and user prompts keyed by the transcript's monotonic
`seq` so a re-poll is a no-op. The zstd decode uses `klauspost/compress` (pure
Go, no cgo), keeping the no-CGO rule intact. See [20-deepseek.md](20-deepseek.md).

### 2026-09-11 — The reviewer Codex runs in the background, and the port it collided with

Two defects, one of them invisible until the owner read his own dashboard and
the other a bind collision waiting for the first `vite preview` on the same
machine.

**Codex's own approval reviewer was being billed to the user as ordinary work.**
Codex writes a normal rollout transcript for `codex-auto-review`, its hidden
"Automatic approval review model". Treated as user work it raised the
unpriced-cost warning — correctly, since OpenAI publishes no price for the id —
and it was a warning no user could act on, because the model was never the
user's choice. The fix separates the two states the warning had been conflating:
a genuinely unknown public model is still a "partial estimate" with a prefilled
report issue; known internal machinery is **background usage**, excluded from
every user-work total (turns, tokens, cost, model mix, projects roll-up, the
daily cap, the weekly report) and reported beside them as a quiet "background
usage" line with no dollar value. Raw events stay for auditability; only the
aggregates exclude them.

**The first pass got the granularity wrong, and running the daemon on the real
machine proved it.** The review turns were written into the *same* session as
the `gpt-5.6-sol` turns being reviewed — Codex reuses the reviewed session's id
— so the first session-level flag hid 8.1 million tokens of real work to get rid
of 190k tokens of review. Classification is therefore **per-event**
(`events.internal`, migration 0024) via `internal/modelclass` (explicit
allow-list, not a prefix match), and the session's real model is preserved so a
review turn cannot overwrite it. A future id must be investigated before
Caprock hides it. Pinned by sabotage: `TestCodexAutoReviewIsBackgroundUsage`
(the mixed session keeps its real work), `TestInternalEventMigrationBackfillsAndRemovesUserRollups`,
and the UI `Unpriced.test.tsx`.

**The default port moved from 4173 to 22776.** 4173 is Vite Preview's default,
so a developer running `vite preview` beside Caprock hit a bind collision on the
very machine the product is built for. 22776 is unassigned by IANA, spells CAPRO
on a phone keypad, and sits below the common ephemeral range. An existing
install that never wrote `config.json` keeps its old 4173 origin — the presence
of `caprock.db` is the durable evidence it predates the change, and a port is
part of a browser origin, so silently moving it would strand bookmarks and
LAN-pairing tokens in localStorage. See [ADR-011](08-decisions.md)'s amendment;
the one-server-one-port shape is unchanged.

### 2026-09-06 — The session's own numbers in the status line (FB-032)

Dima sent a screenshot of the DeepSeek harness's status bar and asked whether
Caprock could put that kind of line into Claude Code and OpenCode. Caprock has
owned Claude Code's `statusLine.command` since v0.17.0, so this was a question
about which figures go on a line we already print.

The screenshot split three ways by where each number would come from. Turns,
steps, cache hit rate and token totals are already columns on `session_stats`
— shipped, behind `--rich`. Time to first token, tokens per second and the
model-versus-tool split have no source at all; the derivation from hook
timestamps that looks obvious counts the user's own thinking time as inference,
so under rule 6 they are off the line until measured. And OpenCode is not a
surface we can write to — it exposes no `statusLine.command`, and Caprock reads
its database read-only rather than extending it.

**The interesting part was not the data but the ordering.** The statusline's
safety contract is that it prints from stdin *first* and only then talks to the
daemon, fire-and-forget, so a slow or absent daemon can never be felt as a slow
prompt. Showing the counters inverts that: the read has to happen before the
print. So it is bounded at 150ms — inside Claude Code's own 300ms debounce —
and every failure path (down, slow, erroring, junk response) falls through to
byte-for-byte the plain line. That equivalence is what the tests assert, rather
than asserting the happy path twice.

`GET /v1/statusline/{id}` is deliberately lean: one indexed `session_stats`
row, no narration, no pricing lookup, no event load. The existing session-detail
endpoint carries the same numbers but pulls sixty events, a hundred file paths
and a pricing lookup to do it — fine for a screen, wrong for something that
runs on every assistant message.

Two details that would have failed quietly. `splitCommand` required the
registered command to be exactly two words, so `… statusline --rich` read as a
*stranger's* statusLine: `install` would have offered to add a second one and
`uninstall` would have refused to remove what we ourselves wrote. And the line
is fitted to the terminal by rank — counters dropped first, plan windows never
— measuring runes with the ANSI colour codes discounted, since counting the
escape bytes is what would make a coloured line wrap.

**The line now carries the mark.** It was an anonymous row of figures, which
is a strange thing for the one Caprock surface a user sees all day. The legacy
Python tool led with an amber ⛰; the mark survived the pivot — it is what the
favicon draws — so this is the existing identity, not a revival of something
dropped. The glyph alone, no wordmark: on a line that reprints after every
assistant message the word costs ten columns and says nothing the mark does
not, and at 80 columns ten columns is precisely one counter. Ranked essential
rather than decoration and never dropped at any width — a badge that
disappears exactly when the line gets tight is not a badge.

**Then the flag itself turned out to be the problem.** Walking the install
paths in a fake HOME showed the feature was undiscoverable: a new user silently
got the plain form, an existing user saw an upgrade change nothing, and the
only route to `--rich` was reading the changelog. The first answer was a tip
printed by `up`. The better answer was to ask what the flag was protecting
against and measure it, which turned out to be very little: the endpoint is one
indexed row over loopback and answers in **0.6ms**; a stopped daemon (no
runtime.json) never opens a socket; a dead one is refused instantly. Only a
daemon that accepts and never replies costs anything, and that is bounded.

So the counters are **on by default**, the budget dropped from 150ms to 40ms
(~60× the measured latency, and the worst realistic case now measures ~55ms per
line against ~10ms otherwise), and `--plain` is the way out. `--rich` survives
as a hidden no-op: a settings.json written while it was a real flag must not
start failing because the flag moved. An existing registration needs no rewrite
and no prompt — it simply starts showing the counters. That deleted the tip,
`RetargetStatusline`, `StatuslineCommand` and the two-form command builder;
the install path is one form again.

**The green suite shipped the wrong cache metric, and only the terminal said
so.** The obvious figure was the hit rate, and the tests were happy with it. Run
against the real database it printed `cache 100%` — for every session on this
machine, because real sessions read cached tokens in the billions against tens
of thousands of uncached input. A number identical for everybody is decoration,
and it was eating width the useful counters needed. It now reports what the
cache cut off the bill via the same `cost.ComputeSavings` the Cost screen uses
(so the two cannot drift): 83–90% across those same sessions, and no segment at
all when writes dominate and the cut is zero — rather than claiming a saving
that was not made. Two more things only the terminal showed: the counters were
one rank, so a standard 80-column terminal dropped all four to save one column
(they now degrade one at a time), and the first run after the fix still printed
the old figure because the binary had not been rebuilt.

### 2026-09-03 (later) — The loop banner sold a cap that could not act

The owner read his own dashboard and asked a fair question: a loop alert
offering "a cap that stops this" beside `$58.85`, and no idea what he was
supposed to do about either. The answer was that he could do nothing, and that
both halves of the row were our fault rather than his.

**The cap could not have acted on that session.** It pauses only sessions
Caprock started ([rule 7](../CLAUDE.md)), and the count settles it: of the
sessions on this machine that did real work, **122 were started by hand and 5
by Caprock**. So the button was, nearly every time it appeared, an offer to
stop something it cannot reach — and the failure mode is a person paying for
the cap, enabling it, and watching the next loop in a terminal session run on.
It now reads "a cap covers sessions Caprock starts" and offers "what a cap
does" unless the session is owned. Unknown ownership counts as not owned: a
promise made on a guess is the thing being fixed. The button stays, because the
feature is real and the sessions where it applies are the ones someone wants it
for.

**The cost was the session's, not the loop's.** Bare beside "Stuck in a loop",
`$58.85` reads as the price of the repetition. The obvious fix — charge the
loop's own window — measured worse: on the real two-hour loop that prompted
this, the window held 176 repeated calls billing **$0.00** (a Bash call carries
no tokens) alongside 389 assistant turns billing **$47.64**, which was the
useful work happening at the same time. Attributing that to the loop swaps one
wrong number for a less obviously wrong one, and a plausible wrong number is
harder to argue with (rule 6). The figure keeps its meaning and now carries a
visible `session total` label instead of explaining itself only on hover.

**The detector was right and is untouched.** It caught a genuine polling
loop — an agent re-checking CI that a monitor was already watching — which is
how the two labels around it came to be read closely at all. Both fixes are
pinned by sabotage: dropping the ownership carry, or defaulting `canAct` to
true, each turns the suite red.

### 2026-09-03 — One editor, two working sessions: what `/clear` actually does

A screenshot of the owner's own dashboard showed his repository twice: one card
`working` at $0.00 with an unreadable context, another `working` at $1,062.36
with a 95%-full context and the phrase "compacting context". He had just run
`/clear`, and asked whether the data had stopped updating.

It had not — the figures were three minutes old and correct, and the new
session filled in seconds. Everything else on the screen was wrong.

**`/clear` does not end a session and does not reuse its id.** Claude Code
keeps the process and starts a **new** session id inside it. So two rows shared
one live pid, and [ADR-028](08-decisions.md#adr-028--a-session-ends-when-its-process-does)
judges a session by whether its process is alive — the old row's process was
not merely alive, it was the very process now serving its replacement. Nothing
could ever retire it. The replacement is now recorded explicitly, keyed off the
`SessionStart` whose source is `clear`: only the start names the session meant
to survive, and keyed off the `SessionEnd` beside it the first attempt retired
the live one.

**Three smaller lies shipped with it.** `/clear` was stored as
`context.compact`, a different event — a compact keeps the substance of the
context, `/clear` discards it — so the dashboard reported a compaction that
never happened at the one moment the owner is deciding whether to wait; it and
the reasons that continue a session without touching the context now have their
own kinds, and neither may be `session.end`, which rollup reads as "retire
this". An empty Context stat was captioned `unknown model` **beside a Cost stat
reading `claude-opus-5`** — the dashboard naming the model and denying it knew
it, in the same row; the server now says which of the two reasons applies.
And the model picker omitted Fable 5, the most capable model on the machine,
while `claude --help` names it beside `opus` and `sonnet`.

**Every model id was checked against the real binary, and it mattered.**
`claude-mythos-5` is in `pricing.json` and is *not* in the list: the binary
answers "it may not exist or you may not have access to it". Being priceable
means we can cost a model, never that the account can call it — the same lesson
the Gemini list learned twice.

**Fixing the writer was half the fix.** Shipped as v0.52.1, and the owner's
dashboard still said "compacting context" on 17 sessions, because the rows
already stored kept the old kind — and all 18 of them were the *last* event of
their session, which is the phrase the card shows. The first answer given was
that a migration "would lie about what was actually observed"; that was a
rationalization, and the opposite was true. `events.payload` is stored
verbatim, so every row already names the hook that produced it: the migration
**reads** the observation rather than inventing one. v0.52.2
(`0021_reclassify_clear_events.sql`) corrects them, leaving genuine
`PreCompact` rows alone.

**No figure moved, and that was checked rather than asserted.** The rewritten
rows carry no cost and no tokens; totals compared on a copy of the real 665MB
database before and after came to `13420.050393` both times, identical to the
cent (rule 6).

**Tests proven by sabotage.** Dropping the `PreCompact` guard makes the suite
report `real-compact: kind "session.continue", want "context.compact"` — the
one destruction worth fearing, reproduced as a failure. The supersede, the
narration, the `context_note` and both UI surfaces are pinned the same way; the
UI half was missed on the first pass, where the new kinds rendered as a raw
kind string in the timeline and vanished from the activity feed entirely.

**Verified in a browser on the released binary**, not only in tests: a real
`/clear` through the installed shim records `context.clear`, leaves exactly one
live session, and the card that started this now reads "context cleared".

### 2026-09-02 (evening) — An hour is lunch

A user left his terminal, went to lunch, came back an hour later and found the
session closed. It was this morning's change: `EndAfter` cut from twelve hours
to one, with a comment reading *"an hour outlasts lunch"*. That comment was the
whole bug — an hour does not outlast lunch, it **is** lunch, and the threshold
was placed exactly on the most common interruption of a working day.

Measured before fixing, on a real database: 44 sessions had paused for more
than an hour and then continued, with 86 of those pauses between one and three
hours. So this was not an edge case; it was the normal shape of a day.

Eight hours now, and the reasoning is written where the number is. The
threshold exists only for a session that ends without saying so — `kill -9`, a
closed terminal, a crashed host — because `SessionEnd` handles every ordinary
ending immediately. A backstop can afford to be slow. And the two errors are
not symmetric, which is the general form of several of today's fixes: a stale
row costs a line in a list, while a wrongly closed session disappears from the
dashboard while somebody is still working in it.

The lesson is narrower than "test more". The comment asserted something about
human behaviour — how long lunch is — and nobody checked it against the data
sitting in the same repository, which answers it in one query.

### 2026-09-02 (later still) — Gemini is observed, and a real key found the fourth wrong model

**Caprock sees Gemini sessions now.** The entry below ends by naming the gap:
Caprock started a Gemini session and then observed nothing, because Gemini has
no hooks and no transcript. It does have OpenTelemetry, and
`GEMINI_TELEMETRY_OUTFILE` makes it write that to a file we name — which turns
out to be the same arrangement as a transcript. A spawned session now reports
turns, tokens and cost like any other. [ADR-027](08-decisions.md) has the
reasoning; verified end to end on a live session: a real question, a real answer
from Google, `turns 1 · tokens_in 10867 · cost $0.0033 · model
gemini-3.5-flash-lite` on the session screen.

**A real key found a fourth wrong model.** The list was checked against the CLI
bundle *and* the pricing table after the last correction, and both said it was
fine. Google disagreed about two of three: `gemini-2.5-flash-lite` is closed to
new keys, and `gemini-3.1-pro-preview` is quota-barred on a free key
(`limit: 0`). Three passes over three strings — memory, then bundle, then a live
call — and only the third was right. A model existing in a bundle says nothing
about whether Google will serve it to this key today.

**Two things were verified rather than assumed, deliberately.**
`GEMINI_TELEMETRY_LOG_PROMPTS=false` really does drop the prompt and keep
`prompt_length` — checked on a live session, not by finding the flag in the
bundle. And the telemetry field names in the parser were read off a real file,
not off the source: a token count silently read as zero is exactly the failure
this whole feature exists to prevent, and it would look like a working feature.

**Cache writes stay zero for Gemini**, because Gemini reports cache reads and
has no counterpart to Claude's cache-write figure. Rule 6 applies with more
force on a screen whose entire promise is that its figures are measured.

### 2026-09-02 (later) — Ten minutes with the real binary broke four assumptions

The entry below ends by admitting the Gemini launch was verified against a fake
binary, and that the first real run would be the user's. He asked for the CLI to
be installed and tested instead. Every one of the four things the release
assumed about `gemini` was wrong:

- It **refuses to start in an untrusted directory** and waits for confirmation —
  invisible inside a PTY. The same trap Claude Code sets, already handled there,
  not looked for here. Fixed with `--skip-trust`, which is honest because
  Caprock only launches the folder the user picked.
- **Two of the three models did not exist.** `gemini-3.5-flash-lite` and
  `gemini-3.7-flash` were written from memory. The session opens a terminal and
  dies at the binary — the worst shape of failure, because it looks like it
  worked.
- **`--approval-mode` exists**, with four values covering Claude's six. The
  dialog greyed the control out as "not used by Gemini" and discarded a real
  choice.
- **`--session-id` is accepted.** Omitted on the assumption it was not, which
  cost the link between our row and the agent's own session.

The general lesson is not about Gemini. A fake binary tests the code that builds
the argv and nothing about whether the argv is right, so it validates the half
that was never in doubt. `gemini --help` was available the whole time and would
have answered all four questions before any of them shipped. This is the same
finding as verifying in a browser rather than in a green suite: the suite was
green here too.

A fifth thing surfaced only from running it: **Gemini had been added to the
launcher and to nothing else.** The session appeared in the list with no badge,
no filter chip, and an empty state naming it Claude Code, because
`agent === 'opencode'` was copied into three components as the test for "not
Claude". One helper now decides the badge and the name. The general form of this
bug is worth naming: a new agent touches the observer as much as the launcher,
and only the launcher had a test.

**What Caprock does not do for Gemini, stated rather than discovered:** it starts
the session and then sees nothing. No hooks, no transcript, so turns, tokens and
cost are all absent — the filter chip finds a live session with zero of
everything. That is an honest boundary between control and observation, and the
README says so on the same line as the feature.

Still unverified: a live call with a real key. The stored key is empty, so the
model ids are confirmed against the CLI bundle and `pricing.json` rather than
against a response from Google.

### 2026-09-02 — The key starts a session, not a conversation about the bill

**We built the wrong Gemini feature first.** Yesterday's entry describes a panel
that answers questions about your own spending, and it is a fine panel. It is
not what a user with a Gemini key was looking for. He updated, went to start a
session with the model he pays Google for, could not find one anywhere, and
asked where it was — and the honest answer was that we had given him a chat box
about his own invoice. The lesson is not about Gemini: a feature built from the
key we had rather than from the job somebody wanted done will pass every test
and still be the wrong thing.

**Gemini CLI is now a third agent in the New Session dialog**, and nothing after
the spawn is special-cased — same PTY, same terminal, same cost stream, same
sessions list, subject to the cap and to graceful shutdown like anything else
Caprock starts. What is special-cased is the argv: Gemini takes `-m` and has no
permission mode or caller-assigned session id, so the picker swaps the model
list and disables Permissions rather than sending flags the binary rejects. It
is hidden entirely when no `gemini` is on PATH — a choice that fails on click is
worse than no choice. [ADR-026](08-decisions.md) has the reasoning; the key
reaches the child from config, never from the browser, because `GeminiKey` on
the spawn request is `json:"-"`.

**Unproven, and worth saying plainly:** this machine has no `gemini` installed,
so the launch was verified against a fake binary on PATH and by tests, not by a
real Gemini session. The first real run is the user's.

**A debounce timer that outlived its component** cost a release for the second
time — the same failure mode, a timer waking into a torn-down jsdom with all 483
tests green. Twice it was patched where it surfaced. The actual defect was that
`useDebouncedValue` never cancelled on unmount, which also means any screen
closed inside the 400 ms window was setting state on a component that was gone.
The test added with the fix fails without it; the two earlier guards treated the
symptom.

### 2026-09-01 — A second model, on a key we refuse to hold

**Gemini is the second paid feature, and the shape of it is one decision:
the key is not ours.** It is read from `GEMINI_API_KEY` in the daemon's
environment at call time — never written to `config.json`, never accepted by
`PUT /v1/settings`, never returned by any endpoint, and sent in a header rather
than a query string so nothing that logs a URL can capture it. The objection
this answers was already written down in [17-teams.md](17-teams.md): *"a bug in
Caprock shows a wrong number, and with a vault a bug in Caprock leaks
credentials."* A key held in the environment cannot leak from a database Caprock
does not write. The price is a worse first run — set a variable, restart — and
the panel says so rather than hiding a missing field.

**The licence is checked on the server, which the spend cap deliberately does
not do.** [ADR-022](08-decisions.md) made the key a convenience rather than a
lock, and the cap follows it: a free user who sets the threshold by curl gets a
working cap, because a cap spends nothing. This spends the user's Gemini quota
and opens an outbound connection, so the check runs in the handler before the
request leaves. A test asserts an unlicensed ask never reaches the client.
[ADR-023](08-decisions.md) keeps the precedent narrow on purpose: server-side
gates belong to features that spend money or reach the network, not to features
that draw a panel.

**What makes it worth paying for is the context, not the chat box.** Asked "what
did I spend yesterday" with no figures, a model can only explain what spending
is. Every question now carries today's and the week's totals, the top models and
projects, and what is running — all already computed. What it does *not* carry
is prompts, replies, tool output and file paths, each pinned by its own test:
the database holds the prose Claude wrote and every command it ran, and none of
that belongs in a request the user did not specifically ask for.

**The model is chosen and priced before it is spent.** A question costs 0.04
cents on Flash Lite and 1.00 cent on Pro — twenty-five times, on the user's own
card — so being locked to whichever default we picked was our choice made with
their money. The list is built from the pricing table, so one place adds a model
and the price shown is the price charged. Sub-cent figures render in cents:
`fmtUSD` prints `$0.002` as `$0.00`, and a reader who believes a question is
free will believe it fifty times.

**Two traps worth recording.** A `useApi` poll on the status endpoint outlived
the test that mounted it and fired into a torn-down jsdom — the key comes from
the environment and cannot change while the daemon runs, so the timer bought
nothing and was removed. And five minutes went into a model list that stayed
empty on a scratch daemon: a process from 21 August was still holding port 4199,
and every request was being answered by a binary three weeks old. The handler
test had been green the whole time.


### 2026-08-31 — The first paid feature, a folder picker, Shift+Enter on the fourth attempt, and a session that ended half a day late

**The daily spend cap is built** (`internal/cap`) — the first thing Caprock does rather than shows. A limit for the day; when the day crosses it, the sessions Caprock started are paused. Four rules, each with a test verified by breaking it: only owned sessions (`agents.PauseOwned` refuses any id the manager did not spawn, so [rule 7](../CLAUDE.md) lives in the thing holding the process handles); paused rather than killed, so a resume keeps the conversation; once a day, with the day claimed under a mutex before any signal; and fails open, because a missed pause costs money while a spurious one stops work that was fine. The suggested limit is twice the reader's median day — the median rather than the mean, since one runaway day would drag an average up and produce a ceiling that never fires, which is exactly the day the feature exists for.

**Four defects in that feature were found by opening it in a browser, not by the tests.** `cap_usd_per_day` was missing from the settings PUT decoder, so the panel said "saved" and stored nothing; `omitempty` dropped a zero from the response, so the cap could be switched on but never off; the field seeded from a render where the response was still undefined, leaving an empty box beside "on $280"; and the input stripped the minus sign before validating, so `-5` saved as `5`. All four would have shipped on a green suite.

**A folder picker replaced typing an absolute path** (`/v1/browse`, `/v1/recent-dirs`). Recent directories come from the sessions table; browsing walks from a configurable root. This is the one endpoint that reads the filesystem for a web page, so the boundary is the feature: directories and names only, symlinks resolved *before* the containment check, dotfiles never listed, and an identical 404 for "outside the root" and "does not exist" so it cannot be used as an existence oracle. The Windows CI job added earlier this week caught a real hole on its first run against it — `\Windows\System32` has no volume, so `filepath.IsAbs` is false and the path was being joined onto the root instead of refused.

**Shift+Enter took four attempts, and the fourth was a different bug from the first three.** CSI u needs the kitty protocol negotiated. `5c 6e` misread the iTerm2 binding, whose Send Text *interprets* the escape rather than sending both characters — so a message arrived as `first line\n`. A bare line feed looked right against an **empty** prompt and submits the moment anything is typed, which was the original symptom. The real answer is `ESC CR`, **and that was still not enough**: returning `false` from the key handler stops xterm interpreting the key, but the browser kept delivering it to xterm's hidden textarea, which emitted its own carriage return — the socket carried `[27,13]` and then `[13]`, and Claude Code submitted on the second. `preventDefault` was the missing half.

**A session ended twelve hours after it ended, and the live pulse showed the consequence.** The Now screen counted a whole day's finished sessions as live — "14 sessions, 0 active" — and the pulse drew a row per known session, so a day in one repository was six identical `caprock` rows over six flat hairlines. `rollup`'s own comment said `ended` came from "SessionEnd/kill", but **nothing had ever registered that hook**: the only path to `ended` was the 12-hour staleness sweep. The comment described an intention, and for months nobody read it against `internal/hooks.Events`. The shim now registers `SessionEnd`, and the sweep drops to an hour as the backstop it should always have been — the case where the hook never fired (`kill -9`, a closed terminal, a dead host). Ending early is cheap because the session upsert revives an ended session on its next event, the same rule that already stopped a daemon restart from burying a working agent.

**The pulse now draws only what it can draw**, and its cost column answers the question the bars ask. Ended sessions and tracks with no events in the window are dropped — an hour of flat hairline says only that a session exists, and six of them read as a broken chart rather than as silence. The row's figure was the session's *lifetime* cost sitting beside an hour of bars: `$4,053.39` next to a `$101.85` day, two true numbers answering different questions. It now sums the window, with the lifetime on hover. A pinned test on the hook list caught the intended change and had to be updated deliberately, which is exactly what that pin is for.

**Caprock was killing the work it exists to watch.** Restarting the daemon SIGKILLed every session it had spawned — so *upgrading Caprock* destroyed whatever the user had running under it, mid-turn, with nothing flushed and no warning. It surfaced by accident: a `make reload` during this session killed the user's live agent in another repository, and the daemon log timestamped the two events to the same tenth of a second. The fix is the obvious one and was never written: ask (`SIGTERM`), wait five seconds so Claude Code can write out its transcript, kill only what refuses. The grace period is spent once for all sessions rather than once per session, and a paused session is resumed first — it cannot act on a signal otherwise, so it would sit out the whole window and be killed anyway. The upgrade banner now names how many sessions will close, and only when there are any; sessions the user started themselves were never affected. Both tests fail if the polite request is swapped back for the kill.

**Two lessons worth keeping.** Testing a newline key against an empty prompt makes wrong answers look right, because there is nothing to submit. And three fixes in a row argued about *which bytes to send* while nothing watched what else went down the wire afterwards — the bug was found by logging every frame the socket sent during one real key press. The user's observation that Ctrl+Enter worked while Shift+Enter did not is what ruled out the bytes entirely.

### 2026-08-28 — A terminal you can live in, and two tests that proved nothing

The written milestone diagnosed its own root cause — input is line-buffered,
submitting on Enter — and told us to treat that as true until disproved.
Checking first was the whole value of the day: `term.onData` had always sent
every keystroke straight to the PTY. What was broken was the **size**.
`Resize` was declared on the agents interface and called from nowhere, so a
PTY kept 120×40 for its entire life while Claude Code laid its menus out to
it. Arrow keys moved a selection that was off screen, which is precisely what
a user means by *"only Enter works"*.

**Shift+Enter took two wrong answers before the right one.** CSI u
(`ESC [ 13 ; 2 u`) is sent only after negotiating the kitty keyboard protocol,
which this terminal never does, so it did nothing. A bare line feed looked
safe — the documentation says Ctrl+J works everywhere and Ctrl+J *is* a line
feed — but Claude Code reads a lone line feed as **submit**. Vova's report
contained the tell: on an empty prompt it looked like a newline, because there
was nothing to submit. The answer was on disk the whole time: `/terminal-setup`
writes a binding into iTerm2 that sends `5c 6e` — a backslash and the letter
n. **When a product configures a terminal for itself, read the configuration
instead of inferring the protocol from prose.**

Shipped with it: copy/paste on VS Code's rule (Ctrl+C copies with a selection,
interrupts without), WebGL rendering with a canvas fallback, scrollback 5k →
10k, and paste-a-file — bytes to `POST /v1/paste`, path typed into the session.

**Two tests passed while proving nothing, and both were caught by breaking the
code they covered.** The WebGL fallback test matched on `constructor.name`,
and the real addon minifies to `l`, so the branch never fired — the component
would have died on every machine without WebGL and passed here. The text-paste
test asserted no upload happened rather than that the event was not swallowed,
so intercepting *every* paste passed it. A test that cannot fail is worse than
no test: it is a claim of coverage.

**And a security decision that arrived as a failing test.** `POST /v1/paste`
first took a raw body with the image's own content type, and its test returned
403 — the forgery guard working exactly as designed. `image/png` is a *simple*
content type, so a raw endpoint would have been reachable by any page in the
browser without a preflight; an endpoint that writes files to disk must not be
that. Base64 inside JSON costs a third more bytes and keeps it behind the same
guard as everything else.

### 2026-08-27 — The share card, decided by looking at it

The card was a poster: a heading, one enormous number, three figures and a
disclaimer. Nobody shares a poster about their own work — what people post is a
screenshot of the thing working, which is what the owner said and what the
rebuild follows.

**Three layouts were drawn on real figures and looked at, not described.** The
one that read as a cropped screenshot was rejected on sight — panels of
differing heights, bars running under their own numbers — and the one that won
is the dashboard's own shape: eight tiles over two breakdowns.

**What the card does not carry is the part worth remembering.** The
instantaneous burn rate read $7.33 one minute and $33.54 the next; a figure
true for ninety seconds does not belong on an image that lives in a feed for
weeks. Turns and tool calls went because nobody has a feel for them, and the
session count went because it was the same problem in another unit — replaced
by cost per million tokens, the only tile that answers *dear or cheap*.

**Three defects were found by looking at the real output rather than a
mockup**: thin bars drew as hooks (a corner radius wider than the bar), the
caveat had been dropped in the rewrite, and gateway model ids carry a slash
that on a posted image is indistinguishable from a repository path. The SVG
mockups showed none of them — canvas rounds corners differently, and the
mockups used ids that happened to have no slash.

The button that produces it was the word "share" in 11px grey between
"feedback" and "status". It is now in the ALL TIME panel beside the figures,
and the nudging moved to a separate control that waits for an occasion — a
button that renames itself to shout about a milestone is one people stop
recognising.

### 2026-08-27 — The paid tier gets a boundary, and gives one feature back

Three things, and the middle one is the one worth keeping.

**Keys can be issued by hand.** The Stripe webhook was the only thing that
could mint one, which meant no way to serve a customer who paid another way, a
refund reissued, or a friend at a conference. `caprock license issue` closes
that. Building it found two defects: a key with no random suffix was rejected
although its date was complete — so one dictated over the phone would not have
worked — and `license set` stored whatever it was given, turning a typo into a
support email instead of an error message.

**A feature was removed from the paid tier because it became free.**
Third-party pricing was going to be sold: DeepSeek and MiniMax arrive through
OpenCode as usage nobody could cost, and $155 of the owner's own spend sat
outside his total. Then adding the providers' published prices turned out to be
an afternoon's work, less than building a paywall around them would have been.
Charging for something the free version performs is how a paid tier becomes a
hostage, so the feature was deleted from the list rather than kept as a claim.

That is now a rule with a test behind it ([ADR-022](08-decisions.md)): a lock
may only cover a feature that does not exist yet, never a panel showing
measured data. It has already been decided against us twice — the cap's preview
was blurring out today's real spend, a figure the same screen gives away for
free.

**The unpriced warning was lying.** It fired on turns recorded with explicit
zero tokens, because the query tested for NOT NULL rather than for a number
greater than zero. The dashboard told users their total was missing money when
it was missing nothing.

### 2026-08-26 — The payment path, end to end

Money can now reach us and produce a working feature, which it could not that
morning: the page thanking a buyer promised an email nothing sent, and there
was no key for it to carry.

**Licensing is decided and built** ([ADR-022](08-decisions.md)): a key with its
own expiry, checked offline, seven days of grace. The reasoning is in the ADR;
the short version is that a check in an Apache-2.0 binary is deletable in five
minutes whatever it costs to build, so the thing worth engineering against is
not theft but a customer paying and receiving nothing.

Three defects came out of building it rather than reasoning about it: the
expiry day itself was not covered, taking a day the customer paid for; the
grace message named the day features stop rather than the last day they work;
and `PUT /v1/settings` decodes a named allow-list, so `license_key` was
accepted with a 200 and silently discarded — a payment that appeared to work
and did nothing.

**Three tiers**: free, $30/year or $5/month, and $100 once. Lifetime is an
ordinary key with a date in 2076 rather than a flag, so the daemon keeps one
code path.

**The welcome email works**, verified by running the real webhook code with the
real key and reading what arrived. Getting there found a fault no amount of
reading would have: the Resend key belonged to a different workspace, so the
dashboard showed `caprock.dev` verified while the API refused every send. A
domain looks the same from both sides right up until you try it.

**What is not verified**: no real purchase has been made. Everything either
side of Stripe is exercised; the transaction itself is not.

### 2026-08-26 — Selling from inside the product, and a panel that was slow

The owner read the dashboard as a buyer would and found nothing to buy. Three
things came out of it, and the first is the one worth remembering.

**The banner was invisible because of a rule I wrote.** It was kept off Now to
avoid interrupting people at work, which sounds right and meant that a user
with no loop and no runaway session never learned a paid version exists. The
caution was so complete it removed the offer. Judgement about restraint is
still judgement about the product, and it can be wrong in the direction of
doing nothing.

**Selling through a locked feature beats selling through a sentence.** The
daily cap now sits in its real place on the Cost screen, behind glass, with
the reader's own figures under it. It is honest in a way a feature list is
not: the thing is visibly not working yet, which is exactly true.

**A slow panel was reported by eye before it was measured.** The owner said
the ALL TIME panel took too long; `GET /v1/history?range=all` was 0.76–1.17s
against 0.15s elsewhere, and `ToolDistribution` was 60% of it — an index that
matched `(kind, ts)` and did not carry `tool`, so ~80k rows were read from the
table for one column. Covering index, 139 ms → 46 ms warm.

The site changed with it: the landing page's final call to action offered
`caprock up` to people who had not installed anything, the terminal — the
feature that let the first full-time user drop the Claude Code IDE — had never
been mentioned, and the teams page argued across ten sections before offering
a call. It is three now: what you get, where it runs, book the call.

### 2026-08-26 — A user moved in, and told us what was wrong

The first person to use Caprock as his main working surface replaced the Claude
Code IDE with it. The terminal is what made that possible — which reframes a
Phase 1 control feature as the thing that makes Caprock somewhere a person can
live, and makes a font defect in it not cosmetic.

What he asked for, and what happened:

- **JetBrains Mono in the terminal.** Not a missing font: it was already
  bundled with all six subsets. xterm.js paints to a canvas and was handed the
  literal string `var(--font-mono)`, which a canvas context cannot resolve, so
  every glyph fell back to the system monospace — invisible in Latin, ugly in
  Cyrillic. Two adjacent defects: the cell was measured against the fallback
  and never re-measured, and no subset was ever fetched because subsets load
  when a matching character enters the DOM and canvas text never does.
- **The new-session button, and creating the folder.** Both done. The button
  was at the bottom of Now in 11px grey; `create` on `POST /v1/agents` makes
  the directory, opt-in and one level deep.
- **Quick chat.** A session with no repository at all, one directory per chat
  under `<data_dir>/chats/`.
- **Plan limits he could not find.** They existed, on the Cost screen, under a
  thirty-day chart — and the panel vanished when there was no data, so the one
  screen that could explain the absence explained nothing. Now also a line on
  Now, plus alerts at 90%.
- **Third-party models** and **paying for models through Caprock** are open:
  both readings of the first are weeks apart, and the second would make us a
  payment intermediary for someone else's API. Recorded in
  `.fdck/` (now in the private site repo), not guessed at.

He also priced it, unprompted: $20/month for what exists, $50 with other
models, $100 with Claude and GPT. Then found the real price — $30 a year — and
said he would buy after payday. **No money has changed hands**, so this is one
person's stated intent and not a measurement; it is the first time anyone
reached the card, which is why it is written down.

`.fdck/` exists as of this entry: the feedback that moved this product used to
arrive in chat logs and live nowhere, and both the Windows hook break and the
install-prompt rewrite were reconstructed from memory after the fact.

Two defects found while fixing his, neither reported by anyone: a directory
counted as two projects when one of its sessions started outside a repository,
and the screenshot scrubber renamed projects but not the directories above
them, so published images carried this machine's layout.

### 2026-08-25 — OpenCode ships, and the filter that made it usable

The reading half went in overnight and released as v0.21.0. What followed was
a day of a user's questions turning into defects, which is the pattern worth
recording: each one looked like a small omission and was actually a thing that
made the feature not work.

A user upgraded, saw his OpenCode projects appear, and asked how to switch
between the two agents — because there was nothing to switch between. The
agent label existed on exactly one surface, the session card at the bottom of
Now, while the live pulse and the projects list showed OpenCode work unmarked
(v0.21.3). Marking the rows was still not the ask: he wanted to see each agent
on its own, so the projects panel gained `both / claude / opencode` (v0.21.4).
That left a filtered list beside an unfiltered total — the way a reader ends up
quoting a number that means something other than what the heading says — so the
filter moved to the screen and reached every panel (v0.22.0). Then the control
itself proved unreadable at 11px in a bordered strip, and 'both' would become a
lie the moment a third agent arrives (v0.22.1, v0.22.2).

Two defects were found by writing tests rather than by using the product.
`touch_dir` is derived from the payload by the store, so the ingester emitting
OpenCode's own field names left every tool call unplaced and per-directory
cost silently empty. And spend from a session the filter excluded fell into
the "orphan" row, which exists for deleted sessions — under a filter that row
collected the *other* agent's money and showed it, unlabelled, under this
agent's heading.

Coverage of `internal/opencode` was 2.3% in CI before the fixtures, because
both tests needed a real OpenCode installation. It is 89% now, identical with
and without OpenCode present, and checked by mutation.

### 2026-08-24 — OpenCode: measured, decided, deliberately not finished

A user asked whether Caprock could watch OpenCode sessions. Rather than estimate
from documentation, the question was answered against a real installation: 70
sessions, 10,923 messages and $156 of usage already sitting in
`~/.local/share/opencode/opencode.db` on the owner's machine.

The finding that set the plan is that OpenCode is **easier to observe than Claude
Code**, not harder. It keeps one SQLite database in which `cost`, the four token
counts, `directory` and `model` are already columns — no shim, no config
injection, no transcript parsing, and no pricing table, because OpenCode prices
its own turns. `internal/opencode` was written and verified against that database
in about an hour: per-repository cost, tool-name normalisation (`bash`→`Bash`,
`task`→`Agent`), and file-path extraction for per-directory attribution all
work on real data.

Two things were measured that a later implementation would otherwise get wrong.
Subagent sessions are separate rows carrying their own cost, so a naive
`SUM(cost)` overstates a project by 1.4% ($156.25 against $154.06 root-only) —
47 of the 70 sessions are children. And OpenCode's cost is modelled from
models.dev list rates rather than billed, the same caveat Caprock already states
about its own figures.

The owner decided the shape: **one screen over both agents** rather than a mode
switch, because a machine running both has its spend split across two tools that
each see half of it, and nothing else shows the whole bill. Breadth first — Now,
Cost and History from the database — with the live SSE stream (`opencode serve`
exposes one, verified) as a later pass.

Work stopped at the groundwork on purpose: the remaining ~7 hours are scheduled
for a night the owner will nominate. See [16-opencode.md](16-opencode.md).

### 2026-08-24 — Projects: the directory breakdown becomes a tree, and a click that went nowhere

Expanding a repository listed every touched directory as a full path, ranked by cost: **43 rows at depths 0 to 4** on the owner's `caprock`, with `/ui/src/components`, `/ui/src/screens` and `/ui/src/lib` sitting beside `/ui` and nothing saying the first three live inside the fourth. It answered "what is most expensive" and could not answer "what does `/ui` cost". It is now a **tree, one level at a time**, capped at **three levels** — expanding shows the **9 rows** under the root, `/ui/src/screens` is the deepest reachable, and the first level is 9 rows instead of 43. Behaviour and the reasoning for each choice in [04-ui.md](04-ui.md); the arithmetic in `ui/src/lib/pathtree.ts`.

**The tree is built in the client, and the contract did not change.** The flat list already carries cost, tokens and turns per path, so the tree is arithmetic over data on the wire. The depth cap is a display choice — encoding it in the API would make every future consumer inherit one panel's layout budget and turn a stylesheet-sized decision into a contract change (rule 8). Keeping the flat list as the single truth also makes `sum(tree) === sum(flat)` a unit test rather than a property of two independent aggregations.

**Spend deeper than the cap is charged to the deepest visible row, and the row says so** (`+1 deeper`). Dropping it would stop the parts summing to the whole, and giving it a row is what the cap forbids — so it is absorbed **visibly**, because a number that quietly swallows its children is what rule 6 exists to prevent. A parent's **own** spend is stated apart from the roll-up (`$0.39 here · $390.35 in 1 subdirectory`): the two are the same number only on a leaf. A pass-through directory **collapses into its child**, but only when it has no spend of its own — an unconditional collapse loses real money, and the totals test catches it.

**The click that "landed nowhere" was never a link.** The owner clicked a directory row and arrived at `#/session/5c987068-…`, a session in `acme-blockyard` — a different repository. No breakdown row has ever had an `onClick` or an `href`. Expanding a repository injected dozens of rows and grew the panel far past the **Live activity** feed beside it in the two-column grid; the next click landed on a feed row, every one of which *is* a link to a session, and `5c987068` was the feed's top entry. Both halves are fixed: the tree removes the rows that caused the overshoot, and a breakdown row is explicitly inert — no anchor anywhere in the panel, asserted by a test. A row is a figure, not a link.

**The two non-directory rows lost their italic.** `outside the repository` and `repository-wide work` rendered in a slanted face the panel has nowhere else, which separated them from the table by making them look like a different product rather than by saying what they are. They are siblings of the directory rows — real spend, part of the repository total — so they now read as table rows and are separated by **role**: a small-caps `not a directory` heading over the pair, and the path column's monospace dropped, which is the difference that is actually true.

**Tests: 19 in `pathtree.test.ts`, 5 added to `Projects.test.tsx`, all 22 existing green unchanged.** Twelve mutations were run and every one turned a test red — dropping spend past the cap ($5 vanished, totals mismatch), removing the cap (depth 7 rendered), double-counting a parent's own spend ($107 for a $100 repository), collapsing unconditionally ($7 lost), letting the buckets into the hierarchy, not lifting the root, restoring the italic, removing the `not a directory` heading, linking a row to a session, removing `+N deeper`, removing the own-spend sub-line, and rendering every descendant at once.

### 2026-08-23 — What the money went on, and a measurement that was an artifact

The Cost screen could say how much, on which model and where, but not **on what**. `work` on `/v1/stats/summary` and a third panel beside the model mix now answer it: one row per kind of work each turn did — writing code, running commands, reading and searching, web research, MCP tools, other tools, no tool call — ranked by cost, each turn charged **whole** to one row so the rows sum exactly to the total. `caprock report` carries the same rows. Rule, categories and timings in [03-contracts.md § Work attribution DDL](03-contracts.md#work-attribution-ddl-migration-0014); the panel in [04-ui.md](04-ui.md).

**The finding that started this was an artifact, and checking it was the whole job.** A prior measurement on the owner's database reported *78.4% of spend on turns with no tool at all* and *0.0% on commands* — the shape of a publishable finding. It reproduces exactly, and it is wrong. It joins tool calls to turns on `msg_id`, and `msg_id` is present on **96.1%** of tools that name a file but **0.1%** of those that do not (measured 2026-08-23): `ingest.BackfillToolMessageIDs` deliberately filters on `touch_dir IS NOT NULL`, because per-directory attribution never needed the others, and the hook plane's `PreToolUse` payload carries no message id at all. So Bash — 35025 calls, half of all tool use — was structurally invisible, and its money landed in "no tool". Recovering the linkage from the transcripts (which still hold it: every unlinked row has a `tool_use_id`, and the project-root walk resolves **53744 of 53763**, 99.96%) inverts the result: **commands 54.0%, no tool call 8.4%** (all time). The lesson is the one rule 6 encodes — a number that already looks like a headline is the one to re-derive, not the one to publish.

**The filter is now gone (OQ-10, resolved 2026-08-23).** The backfill covers every unlinked tool call, not only the ones naming a file: **53948 of 53967** recovered on the owner's database, and the 30-day breakdown moved from **86.5%** unlinked to **0.004%**, putting `command` at **59.1%** of spend where it had read **0.0%**. Widening it took the pass from ~3 s to **~30 s** over a 1 GB transcript tree, so it no longer runs before the port opens — `Daemon.backfillToolLinks` runs detached once the daemon is serving, in id batches with a resume cursor committed after each. A retry cannot corrupt anything: a `tool_use` id maps to exactly one assistant message (checked across all 1560 transcripts, 69552 ids, no duplicates), and all 53313 pathless links written were verified against transcript ground truth with zero mismatches.

**Because that failure is invisible, its size is still published.** An unlinked tool call leaves its turn looking exactly like a turn that called nothing, so `work_unlinked_calls` travels with the breakdown: the dashboard warns above 1% of the range's tool calls, and `caprock report` **withholds the breakdown entirely** above 5% and prints why — that output is written to be pasted in public, where a wrong ranking becomes someone else's headline.

**The labels are the design.** Each has to survive "is that true of every turn in this row?". A turn that called no tool is labelled **"no tool call"**, never "conversation", "thinking" or "planning": such a turn may have been reasoning, planning, answering a question or writing prose, and the capture records which tools ran, not what a turn was doing. Precedence (`store.WorkKindRule`) settles a turn that mixed kinds — writing beats running a command beats reading — ordered by strongest evidence, never by cost, which would let the ranking rewrite itself. It moves little money regardless: only 4.4% of tool-using turns mix kinds, carrying 2.2% of spend.

**Performance: no query of its own.** The rows needed are exactly the rows the carry-forward scan already reads, so the classification rides along in it. Summary end-to-end (30d, Go driver, best of fifteen, 191k events): **249 ms → 279 ms (+30 ms)**. A separate aggregate cost **292 ms** by itself — ten times as much for the same seven numbers. `tool` had to enter the covering index or the scan fell onto the table (**~578 ms** against **~80 ms**), so migration **0014** widens `idx_events_attr` into `idx_events_attr_work` and drops the original; SQLite cannot add a column to an index in place, and a stale duplicate would tax every write for nothing.

Tests: rows sum to the total across every category, a no-tool turn does not inherit the previous turn's kind, a turn that edited and read is counted once by the stated rule, kinds never cross a session boundary, an empty database yields no rows rather than a divide-by-zero, and the report withholds on poor linkage. Each was mutation-checked.

### 2026-08-23 — Six defects from a security audit: the hive trusted what a worker wrote

A security audit of v0.17.0 found six defects with one root cause: **files written by a worker Claude session were treated as trusted input.** A worker runs with `--dangerously-skip-permissions` and is the designed author of mailbox messages and task files, so none of these needs an attacker — a confused or prompt-injected worker is enough. Decisions and rationale are in [ADR-020](08-decisions.md); the behaviour is documented in [03-contracts.md](03-contracts.md) and [05-orchestration.md](05-orchestration.md).

- **Arbitrary file write outside the hive (highest).** `Send` validated its `to`; `Deliver` re-parsed the message off disk and did not, so `to: ../../../pwned` made `MkdirAll` + write land anywhere on the machine — reproduced writing three levels above the hive root. Overwriting `~/.claude/settings.json` or `~/.zshrc` with partly-controlled content is code execution as the user. `validID` now runs on both `to` and `from` at delivery, backed by a `withinRoot` containment check; a refused message moves to the sender's `rejected/` and is ledgered as `mail.rejected` rather than being dropped, retried forever, or failing the whole pass.
- **`git worktree add -B` destroyed user commits (high).** `-B` force-reset an existing branch; worker names are predictable and nothing removed branches, so a second run silently dropped a user's commits to the reflog. Now `-b`, with a refusal naming the branch and the fix, and reattachment to a worktree Caprock already owns. **Worktrees are deliberately still not auto-removed** — removing one would delete unmerged work and contradict the visible-output rule.
- **Path traversal via task ids (medium).** `CreateTask` validated; `GetTask`/`UpdateTask` did not, and `ListTasks` reads the id from *inside* a task file, making a hand-written file a write primitive on the next update. Both validate now.
- **`trustFolder` rewrote the whole of `~/.claude.json` (medium-high).** A `map[string]any` round-trip sorted the user's 204KB config alphabetically and truncated integers past 2^53 (`9007199254740993` → `…992`, both reproduced). It now uses the ordered-JSON codec the settings installer already had. Grants are recorded in `<data_dir>/trust-grants.json` so `hooks uninstall` revokes exactly what Caprock granted — never a folder the user trusted themselves, and never one that was already trusted when Caprock found it.
- **The settings.json backup never refreshed, and nothing restored (medium).** `backupOnce` returned early if any backup existed: the owner's only snapshot was dated 10 July for a file last edited 20 August. It now backs up when the content is not already captured, disambiguates a same-second collision (which would have silently overwritten a snapshot), keeps the oldest plus the most recent four, and `caprock hooks restore` lists and restores them — snapshotting the current file first, so a restore is undoable.
- **`pruneLoop` could have deleted every event (low, catastrophic).** The goroutine is gated on `RetentionDays > 0` at startup but `prune()` re-reads config live; at 0, `AddDate(0,0,0)` is now and the whole database goes. Unreachable today, one refactor from catastrophic — guarded with `if days <= 0 { return }`.

Every fix is covered by a test that demonstrates the attack or the loss, each verified to go red when the guard is removed: the traversal tests assert on files *outside* the hive root, and the worktree test asserts the user's commit is still reachable from the branch. Test isolation was itself a finding — the package's spawn tests reached the real `~/.claude.json` and data dir, so `internal/agents` now redirects both in `TestMain`.

### 2026-08-22 — `caprock report`, and the pulse tiers the light theme flattened

**A published number that cannot be re-run goes stale silently.** The launch figures were hard-coded constants read on one day, which is the one failure mode a page premised on honest numbers cannot survive. `caprock report` re-reads the same measures from the same capture — total at API list prices, the plan multiple, turns, sessions, projects, cache hit rate and what the cache cut, the date window with its active-day count, top projects and models, and the pricing-table version — in three shapes: a block for a post, `--markdown`, and `--json` shaped to regenerate the site's facts block. Re-running it against the owner's live daemon on the day of writing already reads **$9,688 over 33 active days across 26 projects**, against the $9,660.51/34-day/26-project constants recorded a day earlier — the drift the command exists to make visible.

**It reads the daemon, not the database.** The CLI has never opened SQLite (`internal/store`: "Nothing else in Caprock issues SQL"), the daemon holds the pricing table and the plan settings the figures are computed against, and going through the API means the report cannot contend for a write lock on a database a live daemon is using. It issues only GETs, pinned by a test. Active days come from `/v1/history`'s own indexed `daily_stats` count rather than being re-derived from daily rows: that count has been got wrong once already (32 real days reported as 21), and a second implementation in the CLI would be a second chance to get it wrong.

**The caveat is output, not documentation.** The wording is lifted from `CostBasis`/`PlanValue` rather than newly written, so the CLI, the dashboard and the site say the same thing — three different phrasings of the same disclaimer is how a caveat stops being believed. It is the second line rather than a footnote, so quoting the headline visibly cuts something off. The multiple is **refused** when no plan fee is stated, and prorated to the measured window when one is (the same arithmetic `PlanValue` uses), with the fee printed beside it so the division can be checked. An empty database gets one honest sentence; figures that cannot be measured are omitted from `--json` rather than sent as `0`, because a consumer cannot otherwise tell a real zero from a missing value.

**The raw token counts came back after the site lost them.** The /numbers page had carried the cache-read against fresh-input contrast, and dropped it when it switched to `caprock report` as its only source — correctly refusing to publish a figure the command does not print. The report now prints them: one line in the human output, own fields in `--json`, own rows in `--markdown`. They are counts only; no ratio is derived from them, because the hit-rate and cost-cut percentages already state what the cache did. The prorated fee also gained cents in the same pass — it is the denominator of the printed multiple, and `$233` rounded from `$233.33` made the reader's own division disagree with the printed 41.5 in the first decimal.

**The pulse's cost tiers were the same colour in the light theme.** The bar colours were hardcoded rgba lifted from the dark palette, so composited against a white panel `around it` and `well above it` came out at a contrast ratio of **1.05** — indistinguishable — while the legend went on naming them as different things. Every bar was also nearly invisible on white (1.46–1.68 against the panel) and the idle hairline sat at 1.13. The tiers now resolve through the design tokens the rest of the dashboard already uses (the pattern `Projects.tsx`'s `SparkCanvas` had already adopted, in a comment that named Pulse as the holdout), each with its own alpha. Each theme supplies its own hue: dark climbs in brightness, light climbs in depth, because light's `--color-accent-strong` is *darker* than `--color-accent`, so "high = brightest" could not be ported naively.

**Verified by measurement, not by eye.** Sampling the real rendered canvas in a browser in both themes: the same bars read `rgb(255,203,133)` in dark and `rgb(143,88,8)` in light, worst adjacent-tier separation now **1.93 in light** (from 1.05) and 1.59 in dark, every tier above 1.9 against its panel, and idle visible (1.40) yet still the quietest thing on the track. Two related defects fell out of the same work: a theme switch left the canvas painted in the old theme's colours until its next event (it now repaints on the theme attribute), and the legend swatches were a second hardcoded copy that had already drifted — the idle chip drawn at alpha 0.35 against the canvas's 0.16.

**Tests.** Proven by mutation. Removing both fee guards makes the multiple `NaN×` and fails `TestReportRefusesAMultipleWithoutAPlanFee` (either guard alone still covers a zero fee, so neither is individually load-bearing — the redundancy is deliberate); deleting the caveat line fails all three plan shapes with "human output carries no caveat"; removing the empty-database early return panics on a nil window; forcing `months := 1.0` fails the prorating test with "got $200.00 over a 60-day span, want $400.00"; counting daily rows instead of the daemon's total reports 2 active days instead of 20. The later additions are pinned the same way: deleting the raw-token line fails "the raw cache/fresh token counts are missing from the human output"; adding a derived `×  more cached than fresh` line fails the no-ratio test on the phrasing *and* on there being more than one `×` in the output; dropping the four token assignments fails `--json`; and printing the fee without cents fails a test that parses the report's own printed figures, divides them the way a reader would, and checks the result against the printed multiple. On the UI side, collapsing the three tiers onto one token fails four cases including "tiers share a token", and keeping the tokens but restoring the old alphas fails **only** in light — "below median" and "around it" at 1.21 against a 1.25 floor — which is the original bug reproduced as a test failure.

### 2026-08-22 — First-contact defects: the panic on `caprock up`, and three numbers that lied

A first-contact audit walked the first five minutes of a stranger's install. Eight defects, all fixed; the four that mattered are below. The security findings from the same audit are the entry after this one.

**`caprock up` panicked with a stack trace (the worst possible first impression).** `hooksObject(root, true)` returns `nil` when the existing `hooks` key is not a JSON object, and that `nil` went straight into `hasOurEntry`, which calls `.Get` on it — a full SIGSEGV on the very first command a new user runs. Every trigger is realistic: `{"hooks": null}`, `{"hooks": []}` or `{"hooks": "…"}`, written by a user who tried hooks and cleared them, or by another tool. `Inspect` already nil-checked correctly, so only the write path was exposed. `Install` now returns an error naming the file and the key's actual JSON kind, in the style of the existing malformed-JSON message, and never overwrites the user's value.

**Unpriced models rendered as a confident `$0.00` (rule 6).** The event layer is right — the rollup leaves `CostUSD` nil and logs "model not in pricing table; cost left unknown" — but every aggregate flattened it with `COALESCE(SUM(cost_usd),0)`, so 61k tokens of an unpriced model displayed as `$0.00`, indistinguishable from free. This bites the day a model ships newer than the pricing table, and on any gateway whose model ids do not normalise. `/v1/stats/summary` and `/v1/history` now carry `unpriced` — `{turns, tokens, models[]}`, omitted when everything was priced — and the Now, Cost and History screens report the volume beside the total. The models are **named**: an unknown model id is something a user can act on; "some tokens are unpriced" is not.

**A fatal ingest failure was invisible.** The tailer runs in a goroutine whose error was logged and swallowed. With a read-only `~/.claude` the daemon reported healthy, `caprock status` said `ingest: 0 transcripts … backfill done`, and the dashboard showed "No sessions yet — start `claude` in any terminal" forever. The user follows that instruction and nothing ever appears. The terminal error is now stored, carried on `/v1/status` as `ingest_error`, and reported by `caprock status`, the Now screen (a warning bar beside the hooks one) and Status.

**A new user's first screen was a wall of `$0.00` under a warning tile.** Before any session exists the summary endpoints return Go zero values, so Today rendered a `$0.00` hero, `Sessions 0`, `Turns 0` — and `Cache hit 0%` toned `warn`, because the fault threshold (`< 0.9`) is true of a zero. The only coloured element on a new user's first screen was a warning about a cache that had never been used. Now, Cost and History all distinguish "nothing measured yet" (em dash, no tone) from a measured zero, which still shows `$0.00`.

**Four smaller ones.** The `claude`-not-found explanation existed in `SpawnDialog` and was unreachable, because the only thing that opened the dialog was a button hidden when `claude` was absent — the control is now always shown and the dialog does the explaining, with a `claude:` line added to `caprock status` and the Status screen. `Error: 501 Not Implemented` replaced a server payload that said what to do about it; a shared `errText` helper now surfaces `error` **and** `detail` at every call site (Tasks had three, SpawnDialog dropped `detail`). `caprock statusline install` printed nothing and exited 0 when another statusLine was set, because its explanatory line sat behind `if !yes` and the subcommand passes `yes=true`. And the first-run backup could contain Caprock's own hooks: with no `settings.json`, `Install` created one and the statusline install then "backed up" the file we had just written — a `.caprock-backup-*` that was our own output misnamed as the user's restore point.

**Tests.** Each of the four main defects is pinned by a test proven by mutation: reverting the nil guard reproduces the original SIGSEGV inside `TestInstallRefusesNonObjectHooksKey`; dropping the `unpriced` wiring fails `TestSummarizeAndHistoryCarryUnpricedVolume`; dropping the stored error fails `TestStatusReportsATerminalIngestError`; and restoring the `summary.data ?` truthiness check fails two cases in the new `Now.test.tsx` with `expected 'Cache hit0%0% input cost cut' to contain '—'`.

### 2026-08-22 — Pre-launch security: cross-site RCE closed, the database made owner-only

A launch-readiness audit found the loopback API reachable from any web page the user happened to visit, and the SQLite database world-readable. Both are fixed; a third finding is reported, not fixed.

**Cross-site request forgery → remote code execution (the blocker).** The `/v1` guard was `if o := r.Header.Get("Origin"); o != "" && !isLoopbackOrigin(o)`. The `o != ""` clause meant a request with **no** `Origin` skipped the check — and browsers omit `Origin` precisely on cross-site *simple* requests (an HTML form POST, `fetch` with `text/plain`). So any page could reach `POST /v1/agents`, which takes `command` from the body and executes it, plus `/input`, `/signal`, `/orchestrator/start`, `/hive`, `PUT /v1/settings` and `POST /v1/tasks` — all unauthenticated. The comment above it ("Browser same-origin protects the API") was the mistaken premise: same-origin stops a page *reading* a response, not *sending* a request. Replaced with a layered `checkOrigin` (`internal/api/csrf.go`): `Sec-Fetch-Site` first (unforgeable by script, and now refused cross-site on reads too), then a loopback `Origin`, then a loopback `Host` for browser-shaped requests (DNS rebinding), then a bearer token *or* `Content-Type: application/json` for anything with no browser provenance. A missing `Origin` is never trusted on a state-changing method. Contract in [03-contracts.md § Cross-site request protection](03-contracts.md).

Two further holes surfaced while testing the fix. `isLoopbackOrigin` prefix-matched, so `http://localhost.evil.example` — a hostname anyone can register — passed as loopback; it now parses the URL and compares the host. And the WebSocket routes were already correct (`OriginPatterns` rejects a missing `Origin`), which is what the REST surface was measured against.

Every in-repo client was checked against its **real** request shape rather than an idealised one, and each has a test: the hook shim and `caprock statusline` (JSON + bearer), `caprock down` (bearer, **no body and so no Content-Type** — the reason a bearer token alone is sufficient), `caprock task create` (JSON), `caprock tasks`/`status`/`healthz` (plain reads), the dashboard's one mutation helper in `ui/src/lib/api.ts` (already JSON), and bare `curl`. `make smoke` is unaffected — it only reads.

**The database was 0644.** `caprock.db` holds prompts and responses in cleartext (that is what makes the Answers screen searchable) yet was left at the process umask, while `config.json` beside it had always been 0600. `store.secureDBFiles` now sets 0600 on the database and its `-wal`/`-shm` siblings on **every** `Open` — not only at creation, because existing databases keep 0644 until something changes them and SQLite recreates the siblings under the umask. A `chmod` the filesystem refuses is a logged warning, not a failed start. Windows is a deliberate no-op (no POSIX modes; `os.Chmod` there only toggles read-only) and the tests skip there with that reason, keeping rule 2 green.

**Secrets in the database — reported, not fixed.** Verified on a `.backup` snapshot, never the live file. The audit's headline (524 matching events, 9 in typed prompts) does not reproduce: it came from `payload LIKE '%ghp_%'`, where SQL `LIKE` treats `_` as a single-character wildcard, so `ghp_` matched every "graph" and inflated 11 to 478. Counted literally with `instr()`: **53 distinct events** match any of the four patterns, of which most are the audit conversation quoting its own pattern list back into the database. The real finding is smaller and sharper — **11 events hold 2 distinct full-length `sk-ant-api03-` keys, all captured from *tool output* (10 `tool.post`, 1 `tool.pre`), none typed by the user**. Redaction is a design decision for the owner, not a pre-launch patch, so nothing was built; the honest disclosure was missing and is now in [SECURITY.md](../SECURITY.md), which previously said nothing about cleartext storage or file modes.

Also confirmed and left in place for the owner to decide on: the audit's own demonstration wrote a real row into the live database — session `42d16cbf-92c1-4128-a2ee-a131c16d1977`, `owned=1`, zero events, `spawn_command` = `/bin/echo --session-id … pwned`. It is the only row in the database with `owned=1` or a non-null `spawn_command`, and it is direct evidence that the forgery path reached the spawn handler.

Tests are mutation-verified — each was shown red against the code it covers, including restoring the original `o != ""` guard (13 assertions fail, spawn answers 501 instead of 403) and removing the `chmod` (a fresh database comes out 0644, exactly the mode found on the live machine).


### 2026-08-22 — Orchestration explains itself and shows its output

The owner's verdict on a feature he built months ago: *"I still don't understand what it is or what it's for."* A five-person panel traced that to one fact rather than to thin docs — **the feature had no visible output.** Workers did the work on `caprock/worker-N` inside `.caprock-worktrees/`, and the product never showed the diff, never named the branch, and never helped land it. A panelist put it exactly: *"A session diff exists but the task card never links to it."* `GET /v1/sessions/{id}/diff` had shipped in v0.1.0; `Tasks.tsx` had zero references to it.

**Show the work.** A task with an assignee is now clickable and opens to four answers, in the order they are asked: what changed (the diff, via the newest session attributed to the task), what proved it (the latest verification round's commands and exit codes), where the work is (branch, worktree, repo, stated plainly), and how to take it (`git merge --no-ff caprock/<worker>`, copyable). The card itself carries the branch, so the board answers "where did that go?" without opening anything. The merge command is text, not a button: it writes to the user's repository, and running git on someone's branch from a web page is not a thing a local-first tool should do. `GET /v1/tasks/{id}` grew a derived `work` block (branch, worktree, repo, sessions, verifications) plus `done_criteria` read back off the hive file, assembled in the daemon's `boardAdapter` — the only layer that knows the repo — so `internal/board` was untouched.

**Explain itself.** `grep -- "--hive" README.md docs/` returned zero hits before this: the feature was undiscoverable from the front door. Added a README section under How it works — the real command, the tree it creates, a complete example task file, `done_criteria` explained as shell commands Caprock runs (and that they leave build artifacts behind, because they run in a real checkout), and the three things to know before turning it on. A fresh hive is now seeded with a `README.md` and an example task, so the directory documents itself instead of being three empty folders. The off-state was rewritten to carry the three facts that decide whether anyone runs this — separate worktree, Caprock runs the checks, the directory is new — instead of naming a flag and the word "hive".

**Report and control it.** The hive appears in `caprock status`, `/v1/status` (`hive`, `repo`), the startup line and the daemon log; it was reported in none of them, so there was no way to ask a running daemon what it was orchestrating. `caprock task create` is new (title, budget, repeatable done-criteria, body) — the queue could previously only be filled from a form. `caprock tasks` now rejects unknown arguments (`caprock tasks create` used to ignore its argument and print the board, a fake success) and measures the id column instead of a hard-coded `%-14s` that misaligned every row against 17-character ids. "Phase 2" is gone from every user-facing string, CLI and API alike.

**The framing.** Adopted the panel's recommendation: the honest description is **an unattended task runner with a test gate**, not "a multi-agent hive" — the closest thing a user knows is a git worktree plus a shell loop, and what this adds is that a worker cannot stop early, failures bounce back with output attached, spend is attributed per task against a budget, and there is a board. Also documented, rather than left to be discovered: it only suits **independent** tasks, because nothing merges branches or notices two workers editing the same file. Per the owner's instruction it stays an advanced opt-in and is **not** promoted to a headline; the headline remains cost observability. See [05-orchestration.md § How we describe it to users](05-orchestration.md).

Thirteen new tests, each proved by a mutation that restores the original behaviour and turns it red: six on the CLI (argument rejection, column alignment, create round-trip, the criteria guard, both status branches, no "Phase 2" in any help text), five on the enriched task detail (branch/worktree, `done_criteria`, verifications, session link, and no invented branch before assignment), two on hive seeding (a parsable example; never overwriting an existing hive), and six in the UI's first `Tasks.test.tsx` — seven mutations there, since the drawer test is pinned independently by the diff panel and the merge command.

### 2026-08-22 — Eight orchestration safety defects: the verification claim made true, every loop bounded, a stop button

A five-person user panel audited Phase 2 and found eight confirmed defects, all in the machinery that is supposed to make unattended agents safe. Every one is fixed, and every fix is proved by a test that goes red when the old code is put back.

- **Empty `done_criteria` was an unconditional pass.** `verify.go` had `if len(t.DoneCriteria) == 0 { res.Passed = true }` with the comment "trust the worker", nothing validated criteria at creation, and the UI sent `[]` for an empty textarea — while the same screen promised "Nothing reaches Done until its `done_criteria` pass". The headline claim was false for the easiest task to create. Now: `POST /v1/tasks` requires at least one non-blank command, the UI refuses to submit without one, and a criteria-less task that reaches verification escalates to `needs_you` instead of passing.
- **The orchestrator had no forced-continue guard.** The counter is keyed per (session, task), `TaskForAgent` always returns `""` for the orchestrator, so `n` stayed 1 and `n > MaxForcedContinues` was never true — and its inbox was never drained (`drainConsumedAssignments` iterated workers only). One stuck escalation pinned an unattended `--dangerously-skip-permissions` session in an unbounded loop. Now: a session with no task counts under the reserved key `/no-task` under the same limit, and the orchestrator's inbox drains by the same rule as a worker's.
- **The wake loop had no ceiling.** `WakeThrottle` bounded the rate, not the total: a message an agent never cleared cost one typed kick — one Claude turn — every 20 seconds, forever. Now `MaxConsecutiveWakes` (10) bounds it; past the ceiling the router stops waking, marks the agent stalled, parks its task and escalates. Clearing the inbox resets the budget.
- **Budget parked a file but never stopped the process.** `OverBudget` rewrote markdown; there was no `Signal()` anywhere in the path, so the session kept its turn and kept spending. And `budget_usd <= 0` meant unlimited while tasks defaulted to 0 — the safe default was the unsafe one. Now the router kills the worker session first and parks the task second, and a task created without a budget gets `board.DefaultBudgetUSD` ($5).
- **The `CanTransition` silent-no-op, again.** The Stop-guard escalation was wrapped in `if hive.CanTransition(...)`, so an illegal hop (`assigned → needs_you`) was dropped in silence: the task stayed live and the router kept the worker alive and kept waking it. Replaced with `board.moveTo`, the route-walking fix this codebase already made once in `verify.go`.
- **Verification could run in the wrong directory and still pass.** A `cwd` that did not stat as a directory left `cmd.Dir` empty, so the checks ran wherever the daemon sat. Auditing this turned up a **second, subtler half the panel did not name**: `VerifyTask` fell back to `RepoCwd` when an assigned worker's worktree was missing, and because `RepoCwd` exists nothing downstream could tell — the criteria ran against a clean main repo and the task passed for work nobody inspected. Both are closed: a bad cwd escalates rather than passing, `runCommand` refuses to run instead of falling back, and an assigned task is verified in its worker's worktree or not at all (an unassigned task still uses the repo).
- **Verification output was discarded.** `RecordVerification` was called with `""` for `output_path` while the docs promised the path was recorded, so a green result carried no evidence. Output is now persisted to `<hive>/verifications/<task>/round-<n>-cmd-<i>.log` and the path stored.
- **There was no stop-everything.** `POST /v1/orchestrator/stop` kills the orchestrator and every worker in one call and latches the router so it does not respawn them next tick (without the latch the stop lasted two seconds); `start` clears the latch. Task files are untouched. The per-agent `signal` 400 now names the `action` field, not only its values.

Sixteen mutations were run to prove the tests, each restoring the original defect: the two most telling are the wake ceiling (**50 wakes in 50 ticks** without it, 3 with) and the orchestrator guard (**50 of 50 Stop hooks still blocked** without it). One fix immediately caught something else: the Phase 2 e2e smoke test — the scenario that exists to prove the flow works — never created the worker's worktree and edited the main repo directly, so it had been exercising the wrong-directory defect rather than the real path. It now stands up the worktree the router creates and the worker fixes the build there. Docs updated in the same commit per rules 8 and 9: [03-contracts.md](03-contracts.md) (the new endpoint, `done_criteria` required, the budget default, the reserved counter key, the real `output_path`) and [05-orchestration.md](05-orchestration.md) (unverifiable-is-never-verified, the wake ceiling, budget kills the process, stop everything). Deliberately **not** changed, as owner calls rather than bugs: `--dangerously-skip-permissions`, the env inheritance in `childEnv`, and the `trustFolder` global write.

### 2026-08-22 — Projects: carry-forward attribution (the strict rule replaced)

The per-directory rule shipped earlier the same day was **rejected by the owner on his real data**, and correctly so. Strict attribution charged a directory only when *every* file a turn touched was in it, which produced the monorepo $1735.42 with `/app` at 9.4% and **87.6% ($1520.52) "repository-wide work"**. He asked what a service costs and seven eighths of the answer was "we could not tell". Technically defensible, practically worthless.

**What it missed:** work happens in **stretches**, not in isolated tool calls. You say "finish /app", and Claude edits a file, runs the tests, reads the output, greps, edits again — for an hour. That whole stretch is work on `/app`. The strict rule counted only the minutes containing a direct file edit and discarded the rest, which is why Bash-heavy turns (half of all tool calls) fell out.

- **The rule now: carry-forward.** A turn belongs to the directory of the **most recent file touch at or before it, within the same session**, carrying forward until a touch elsewhere moves it. No cost is split, pro-rated, or modelled — each turn's price goes **whole** to one row and the rows still sum exactly to the repository total (verified on real data: reconciliation diff **0.000000**). What changed is the rule for deciding *which* row, and it is stated to the user on hover. It is **not** measured file-by-file attribution and is never described as such (rule 6).
- **Outside the repository is its own row**, not folded into the root and not dropped. It is **25.8%** of the monorepo and **28.7%** of `caprock` — not other people's work but work on *this* project whose files live elsewhere: `~/.claude/projects/<project>/memory` ($378), agent scratchpads under `/private/tmp/claude-501/…` ($251), `/private/tmp/a monorepo-e2e-results` ($126). It deliberately does **not** try to separate "another checkout" from "scratch space": the only test available is whether the path sits under some other repository root the database happens to know, and that is unstable — `caprock-web` is a real repository on disk that no session was ever launched from, so the same path would classify one way today and another tomorrow.
- **Turns before any touch stay in the repository-wide row** rather than carrying *backward* from the session's first touch. Measured both ways: backward moves **$2.39 of $3426** in the monorepo and **$11.45 of $1729** in `caprock` (0.1% / 0.7%) — far too little to justify a second rule pointing the opposite way. That row now means one narrow thing (a session's opening turns) and is **omitted when it cost $0**.
- **The carry never crosses a session**, or one piece of work would be charged to another's directory.
- **Performance: one ordered scan, and it got faster.** Carry-forward is sequential, so tool calls and turns are read together in event order with the carry threaded in Go — replacing the two queries the strict rule used. A window function was rejected: deciding whether the carried directory is inside the repository needs the same path normalization the ingest path uses, and re-doing that in SQL would be a second, silently diverging definition. Ordering by `(session_id, ts, id)` over the old index sorts 90271 rows in a temp B-tree (**~290 ms**); migration **0013**'s `idx_events_attr` puts the order in the index and covers every column read → **~93 ms**, no sort. Nothing in the daemon runs `ANALYZE`, so the query pins the index with `INDEXED BY`. End-to-end summary (30d, Go driver): **~250 ms before → ~243 ms after**.
- **On the owner's real data** (all time, 2026-08-22): the monorepo $3426.15 = `/app` **$2090.67 (61.0%)**, `/.ai` $233.96, `/app/tests` $94.95, `/deploy` $42.53, `/db` $35.76, outside the repository $883.96, repository-wide $2.39. `caprock` $1729.30 = `/internal/smoke` $247.86, `/ui/src/components` $231.38, `/.ai` $201.90, `/` $110.16, 30 more directory rows, outside $496.80, repository-wide $11.45.
- **Tests.** Every attribution test was re-proved by mutation. The ones whose expectations the rule genuinely changed were rewritten and say so in their doc comments: `TestMultiDirectoryTurnIsNotSplit` → `TestTurnGoesWholeToTheLastDirectoryTouched` (the no-split promise is unchanged; only the destination moved), `TestTouchOutsideRepositoryIsNotCharged` → `TestCarriedDirectoryOutsideRepositoryGetsItsOwnRow`, `TestTurnWithNoTouchesIsUnattributed` → `TestCarryForwardCoversTurnsWithNoTouches`, and `TestUnlinkableToolCallDoesNotAttribute` → `TestHookPlaneTouchWithNoMessageIDStillAttributes` (carry-forward does not need `msg_id`, so a hook-plane session no longer collapses into the bucket).
- **A latent ordering fact surfaced:** a turn and its own tool calls often share a millisecond, and the turn row is written first. So a turn is placed by the touches of *earlier* turns — the file Claude was working on when it produced that turn — which is what the rule intends. Only **4 of 15516** touches sort before a same-millisecond turn on the owner's database.

### 2026-08-22 — Projects: cost per directory, charged by the files Claude touched

The Projects breakdown keyed its per-directory rows on the **session's cwd**, which answers "where was the terminal", not "which service costs what". In a monorepo nobody launches Claude from `/services/api` to work on it — they open the root and let it edit across services — so on the owner's real database **only one repository expanded at all**. The breakdown is now charged by **which files each turn touched**.

- **The linkage is the assistant `message_id`, and it is exact.** A `tool_use` block and the usage billed for it are content blocks of the *same* message, so they share its id by construction. It had to be written at ingest: one API response is written as several assistant lines (thinking / text / tool_use) that each repeat the same usage, the store keeps only the first (key `msg:<id>`), and the tool_use blocks arrive on a later line whose turn row was deduped away — so the tool rows land *after* the next distinct turn. Measured against transcript ground truth, ordering by id recovers the true message id for only **1981 of 5115** tool calls (38.7%): a systematic one-turn shift, which is why the read-time fallback was rejected rather than merely disliked. **Assumption:** that the transcript keeps tool_use blocks in the message that requested them. It degrades safely — a tool call with no `msg_id` (the hook plane never carries one) is reported unattributed, never guessed.
- **Strict attribution, chosen over completeness** — **superseded the same day; see the carry-forward entry above.** A turn's cost reached a directory only when *every* file it touched was in that one directory. The no-split half of this decision survives; the refusal to place a turn at all did not.
- **The touch rule:** a tool that names a **file** touches its directory (`Read`, `Edit`, `Write`). `Bash` does not, even with a path in the command — `grep -r foo /services` reads a tree, `cd /services/api && go build ./...` names one directory and touches many. Bash is **32581 of 65915** tool calls on the owner's database, so this is why the repository-wide row is large; the panel states it rather than redistributing it.
- **That row is named for the work, not for the bookkeeping.** It first shipped as *"unattributed"*, which describes caprock's failure to place the spend rather than what the user actually did — and since it is normally the biggest number on screen, it invited the conclusion that the panel is broken. It is not: the tool calls behind it are overwhelmingly Bash (**17382 of 27158** calls in the monorepo, **5246 of 6743** in `caprock`, measured 2026-08-22) — test runs, `git log`, tree-wide greps, builds. It now reads **"repository-wide work"**, with the reason on hover.
- **Directory depth: the full path, not the first segment.** `/services/api` and `/services/web` are the two rows a monorepo owner opens this to compare; collapsing to `/services` would hide exactly the distinction the feature exists for.
- **Columns, not JSON on read.** `/v1/stats/summary` is polled. Measured through the Go driver (not the sqlite3 shell — they differ by orders of magnitude): the summary was **~152 ms** warm; `json_extract` over the 48212 `tool.pre` rows in a 30d range costs **~215 ms** alone, versus **~9 ms** for the indexed column. The summary is now **~250 ms**, the added cost being the per-turn scan attribution needs (~89 ms). Migration 0012 adds `msg_id` and `touch_dir` with their indexes.
- **Backfill.** `touch_dir` is derived in Go (SQLite has no `reverse`, and the dirname must use the same normalization as the ingest path). `msg_id` on historical tool calls was **not in the database at all**, so it is read back from the transcripts still on disk — **53948 of 53967** unlinked tool calls recovered on the owner's database (99.96%), pathless ones included since OQ-10. It runs detached after the daemon is serving, in batches with a resume cursor. Rows whose transcript is gone stay unattributed.
- **On the owner's real data** (30d, re-measured 2026-08-22), every repository now expands. `caprock` shows `/.ai` $31.10, `/ui/src/screens/orchestration` $13.51, `/internal/store` $6.46 and 36 more rows; the monorepo shows `/app` $233.10 (12.2%) with **85.2% ($1628.06) repository-wide** — honest, because only 7816 of its 26384 turns touch a file at all, and 99.5% of those that do touch exactly one directory.
- Each row states tokens, its **share of the repository total including the repository-wide row** (so the column sums to 100%), and cost. Percentages floor; a real-but-tiny share shows `<0.1%` rather than a zero beside a non-zero dollar figure.

### 2026-08-22 — Projects: the measure toggle removed, both figures shown

The `$ / tokens` toggle shipped hours earlier is **gone**. Owner review killed it on the ground that it solved the wrong half of the problem: the complaint was never "I cannot see tokens", it was "the second number is a whisper", and a toggle answers that by making the reader re-decide which half to see on every visit. The row has room for two numbers, so it shows two.

**Tokens lead, cost follows, both legible.** Tokens at 17px accent; cost directly beneath at 13px `text-fg-muted` — the size Pulse gives a per-session cost and the tone the product uses for text meant to be read. The old sub-line was 11px `text-fg-faint`, which is the chrome tone used for session counts and timestamps; that is precisely what made it unreadable. Tokens lead because on a flat plan dollars are a proxy for consumption rather than a bill, and because the panel header already carries the dollar total — a dollar-led row would state the same thing twice while consumption appeared nowhere large. The header now states both in the same relationship, and an expanded directory row states both on one line rather than stacked, so the breakdown does not grow taller than the thing it breaks down.

**Sparkline basis: tokens**, named once as `SPARK_BASIS` rather than spelled at four call sites. It matches the figure that leads the row; a picture scaled on cost under a tokens headline would be a second, silently different ranking. The choice is close to free — for one project the two curves have near-identical shape, since its model mix barely moves within a range — but the shared ceiling and the share bar compare *across* projects, which is exactly where the two orderings diverge, so matching the headline is the deliberate call. The contract is unchanged: `spark.cost` and `spark.tokens` both still ship, because re-basing the picture must never cost a round-trip on a polled endpoint.

**A latent bug the removal exposed.** The directory breakdown scaled its bars on `paths[0]`, assuming the first row is the largest. The daemon sorts `paths` by **cost**, so under a tokens basis the first row is not the one with the most tokens and another row could render past 100% — reproduced at 900% under mutation. The maximum is now computed.

**Dead code removed:** `MEASURES`, the `MEASURE_KEY` localStorage key and its `initialMeasure` reader, the persistence `useEffect`, the `measure` state, and the `measure` prop threaded through `ProjectRow`, `PathRow` and `SparkCanvas`. `Measure`/`seriesOf` stay in `lib/spark.ts` — both series still ship and the module stays parametric so the basis is a one-word change.

Tests: the seven `ProjectsPanel measure toggle` cases described behaviour that no longer exists and were deleted; eight `ProjectsPanel figures` cases replace them, each verified **red** under a deliberate mutation — restoring the 11px faint sub-line (two cases red), paying a fixed cost instead of the row's, dropping the cost half of the header total, flipping `SPARK_BASIS` to cost, scaling the share bar on cost, dropping the cost half of a directory row (two cases red), scaling directory bars on `paths[0]` again, and re-adding a pair of toggle buttons.

### 2026-08-22 — Projects: a measure toggle, a sparkline, and a truncation bug the test found

The Projects panel made cost the headline and tokens an 11px afterthought. On a **flat plan the dollar figure is not money owed** — it is a proxy for consumption — so a `$ / tokens` toggle now swaps which is large, and drives the sparkline and the share bar with it. A bar still scaled on cost under a tokens headline would contradict the figure beside it, and the two orderings genuinely differ: a cheap model burns tokens cheaply.

The share-of-the-largest bar was **replaced** rather than joined. It restated the ranking the sorted numbers already gave — the widest bar sits on the top row by construction — so it spent the row's only free horizontal space on information the reader already had. When the spend happened is in no number on the row: $40 in one afternoon and $40 across three weeks are the same row until you draw them.

**Rejected: `daily_stats` as the source.** It is keyed `(day, project, model)` where `project` is the **label**, and labels collide — on the owner's database one label (`repo`) maps to two distinct roots. Serving the sparkline from it would reintroduce the exact bug the repository-grouping rewrite fixed, one level down, and it cannot answer `today` at all (no sub-day resolution). The series instead comes from the scan the summary already makes, with one extra `GROUP BY` column keyed on `repo_root`.

**Cost, measured through the Go driver on the owner's 191k-event database, best of six:** `30d` 142.4ms → 154.0ms (+11.6ms), `today` 25.9 → 26.6 (+0.8), `7d` 46.1 → 48.6 (+2.5), `all` 197.6 → 215.7 (+18.1). Well inside the ~30ms budget, so no rollup table was needed. The 10-minute burn window calls plain `Summarize`, which builds no series and pays nothing.

**The bug the test found.** SQLite's integer division truncates **toward zero**, so `(ts - from) / width` for an event *before* the grid yields `-0` — bucket 0 — and its spend was painted onto the first column. Reachable whenever the bucket grid starts after the range does. `TestSummarizeSparkSumsToRowTotal` was written with a grid offset one hour into the range specifically to separate "the row total" from "the sum of the columns", and failed on the real code before any mutation was applied. Fixed with a `CASE WHEN ts < from THEN -1` guard; out-of-grid spend still counts toward the row, because dropping it would understate the bill (rule 6).

Tests, each verified **red** under a deliberate mutation before being accepted: `TestSparkSpecBucketBoundaries` (clamping an out-of-range bucket into the last), `TestSummarizeSparkKeepsEmptyBuckets` (allocating a zero-length series), `TestSummarizeSparkSumsToRowTotal` (dropping out-of-grid spend from the row; and reverting the truncation guard), `TestSummarizeSparkPathsStillSumToRepo` (dropping tokens from the path roll-up), `TestSummarizeWithoutSparkCarriesNoSeries` (making the burn path build series). UI: seven `ProjectsPanel measure toggle` cases and twelve in `ui/src/lib/spark.test.ts`, mutated by pinning the headline to cost, scaling the bar on cost, plotting only cost, dropping persistence, freezing the panel total in dollars, removing the empty-bucket flag, removing the gamma, and scaling each row to itself. Two tests were **strengthened after surviving their mutation** — `peak` had its maximum moved to the last row, and the row-total test given an offset grid.

`ui/src/test-setup.ts` now stubs `ResizeObserver`, which jsdom does not implement; without it any canvas component throws inside React's commit phase. Contract and UI docs updated in the same commit ([03-contracts.md](03-contracts.md), [04-ui.md](04-ui.md)). No DDL change and no migration: the series is computed from `events`, not stored.

### 2026-08-22 — `caprock service`: the daemon survives a reboot

Until now the daemon died on reboot and the user had to run `caprock up` by hand. There was no autostart of any kind — a monitoring tool you must restart manually is one you stop trusting inside a week. `caprock service install|uninstall|status` registers the daemon with the OS's own login supervisor. New package `internal/service` + `cmd/caprock/service.go`; contract in [03-contracts.md § Autostart service files](03-contracts.md#autostart-service-files), user-facing section in [README.md](../README.md).

- **One mechanism per OS, all user-level:** a launchd agent (`~/Library/LaunchAgents/dev.caprock.daemon.plist`, `launchctl bootstrap gui/<uid>`), a systemd **user** unit (`~/.config/systemd/user/caprock.service`, `systemctl --user enable --now`), and a Startup-folder `.cmd` on Windows. No root, no installer, nothing written outside the user's own home — and never in `~/.claude/`.
- **Why the Startup folder over `schtasks`.** A Scheduled Task cannot be generated into a temp dir for a test; verifying it means creating a real logon task in the runner's Task Scheduler store, and a test that mutates machine state is exactly how rule 2 gets broken. The Startup script is a plain user-owned file, so its generation is unit-tested on all three OSes like the plist and the unit. The cost — no per-user crash supervisor without admin rights, so Windows restarts at logon but not mid-session — is stated in the README rather than papered over.
- **The shape of the package is what makes it testable.** `Plan` → pure `Render()`/`Path()`/`Installed()`/`Write()`/`Remove()`; only `Load`/`Unload`/`Registered` shell out. So one machine's tests assert all three platforms' file contents, and the Windows CI job runs the same suite with no skips and no platform tool.
- **Details that fail silently if wrong, each pinned by a test:** `--foreground` on every platform (all three supervisors track the process they start, so the normal detach reads as an instant exit → restart forever); `KeepAlive.SuccessfulExit=false` / `Restart=on-failure` so a deliberate `caprock down` is not fought; XML escaping in the plist (a `&` in a path makes launchd refuse to parse it); systemd `%`-escaping and quoting; `StartLimit*` in `[Unit]` not `[Service]` (v229+ ignores them under `[Service]` with only a log warning); `start "" /b` and CRLF in the .cmd; `os.Executable()` rather than a bare `caprock` (a login agent has no shell `PATH`); `CAPROCK_DATA_DIR` carried through, or a custom data dir yields a second empty database at each boot. `--no-hooks` is deliberate: hook and statusline registration stays an interactive consent decision, never something a login agent does.
- **Idempotent by construction.** Install rewrites and re-registers, so twice = one file, identical bytes; a file differing from what the current binary would write reads "installed, stale" and install refreshes it. Uninstall with nothing installed is a clean no-op with the path it looked in. `status` reports file state and supervisor registration separately, because they can legitimately disagree.

Every test was verified real by mutation — 16 deliberate breakages of the production code, each confirmed to turn the suite red and then reverted. Two of them exposed weak tests, both since strengthened: an `IsAbs` assertion that a bare `"caprock"` also satisfied (now pinned to `os.Executable()` itself), and the `StartLimit*` section, which nothing checked until it was pinned to `[Unit]`.

### 2026-08-21 — three orchestration defects: $0 tasks, stranded tasks, a decorative budget

The three follow the same shape as the earlier "green test, dead feature" finds: each was covered by a test that asserted the wrong thing.

- **Per-task cost was $0 for every task — again.** The 2026-08-19 fix wired `OpenAssignment` into the router keyed on the worker's **session** id (correct: `AttributeTaskCost` joins `events.session_id`), but verification closed the window with `updated.Assignee` — the hive **agent** id (`worker-1`). The keys never matched, the `UPDATE` touched no row, and the window stayed open forever. An open window has no upper bound, so a finished task silently absorbed everything that session did next: in the regression test the task ends up billed $9.42 for $0.42 of work. Fix: `store.CloseTaskAssignments` closes every open window **by task** — the identifier both sides already agree on, and correct when a task was worked by more than one session (reassignment, or a worker respawned after a crash). Verification also mirrors before attributing, since `AttributeTaskCost` writes onto the `tasks` row and `UpsertTask` does not carry `cost_usd`. The two tests that hid this are fixed: `TestTickOpensAssignmentWindow` now asserts the window's `session_id` **equals the spawned session id** (not just that a row exists), and the smoke e2e helper no longer passes the agent id as both the window key and the event's session id — a join that succeeded on a key production never uses. `store.CloseAssignment` (close one (task, session) window) was left with no caller by the fix and is deleted rather than kept as the next trap of this exact kind.
- **Verifying from an illegal status stranded the task.** The failure path wrapped both transitions in `CanTransition` guards; from `inbox`, neither `needs_you` nor `in_progress` is legal, so both no-opped and the task stayed put — and the next verify hard-errored `illegal task transition inbox → done`. The success path's "force the legal step" had the same hole (it set `done` unconditionally after a guarded hop). Fix: `hive.TransitionRoute` returns the shortest legal path, and `board.moveTo` walks it one step at a time, so verification always lands the task somewhere the board can act on; a genuinely unreachable target is a returned error, never a silent no-op.
- **`budget_usd` was decorative.** Validated, stored, mirrored and rendered red in the UI, but nothing ever compared it to spend — and with cost stuck at $0 it could not have fired anyway. The router's reconciler tick now re-attributes cost for every live task and parks one that has outspent its budget in `needs_you` with the reason recorded on the task, which is what [05-orchestration.md § Approvals](05-orchestration.md) has always promised. Attribution on the tick is also what makes the number live: it previously only ran when verification finished a task, so a runaway worker was invisible until it was done. A budget of 0 or unset means no limit.

Tests (each verified to go **red** against the unfixed code, then green): `TestVerifyClosesAssignmentWindowBySession`, `TestVerifyFromIllegalStatusDoesNotStrand`, `TestOverBudgetParksTaskWithReason`, `TestTickEscalatesTaskOverBudget`, `TestTickLeavesTaskUnderBudgetAlone`, `TestTickZeroBudgetMeansNoLimit`, `TestTickOverBudgetUsesInjectedSeam`, `TestTransitionRoute`, plus the strengthened `TestTickOpensAssignmentWindow`. No DDL or contract change: the escalation reason is appended to the task body (which the UI already renders) rather than added as a column.

### 2026-08-20 — Live Orchestration Graph (the "wow" view) — MVP complete

The Phase-3 "delight" visualization, chosen over a radar / activity-river by a 5-persona ICP panel (3-1-1, including the adversarial skeptic) because the picture **is** the differentiator: the orchestrator pinned center, workers on a stable ring, tasks flowing through a **verify gate** that turns green only after `done_criteria` pass — the verified-team story the competitor's office can't show. Built in 8 focused commits under `ui/src/screens/orchestration/`: (1) plumbing — the WS `task` frame was emitted but the client dropped it; now handled, plus route + nav; (2) fixed radial layout — a node's slot is its index in the ever-seen sorted registry (grows only) so nothing ever reshuffles (the panel's #1 anti-jitter constraint, **never force-directed**, enforced by test); (3) model reducer; (4) static SVG renderer; (5) the money shot — verify gate + dot go `--color-ok` green with a CSS pop on verifying→done; (6) damped rAF motion — dots glide toward their status target, overshoot-free, a mid-flight verify bounce re-aims smoothly; (7) empty-state — no hive degrades to your live sessions on the ring (never blank); (8) ambient breathing polish. Pure theme-aware SVG (light+dark free), reads the existing live frames + `/v1/tasks`,`/v1/sessions` — **no backend change**. 42 UI tests green. Fast-follows (deferred): real mailbox-pulse frame, cumulative-spend arc, click-through. Docs: [04-ui.md § Graph](04-ui.md).

### 2026-08-21 — hunting bugs instead of writing tests

With coverage closed, the remaining defects were the ones tests do not reach: wrong numbers, missing validation, and behaviour that only shows on a real database. Eight were found and fixed. The methods mattered more than the count.

**Comparing every displayed number against the database.** Take each figure an endpoint returns and query the same thing directly. Five of six matched on History; "active days" read 21 where 32 days had events, because it counted distinct session *start* dates — a session that ran twelve days contributed one. The sixth, `files_touched`, was not wrong but was mislabelled: it sums distinct files per session, so a file edited in three sessions counts three times (1,703 shown against 1,502 distinct paths). Both readings are defensible; showing one under the other's name is not, so the tile now says "summed per session".

**Summing one endpoint against another.** `/v1/stats/daily` and `/v1/stats/summary` disagreed by $1,603 on the same range, because an out-of-range `days` clamped to the *default* of 30 rather than to the ceiling. The dashboard always asks for 30, so no user saw it; the endpoint was still wrong.

**Fuzzing every mutating endpoint on a running daemon.** Twelve endpoints, eight hostile bodies each. No 5xx anywhere and the daemon survived, but the tasks endpoint accepted a task with no title, a hundred-thousand-character title, a negative budget, and `1e308`; and `PUT /v1/settings` treated an absent field as a cleared one, so `PUT {}` answered 200 while resetting the stated plan and switching the release-check opt-in off. Both are now validated, and settings are a patch rather than a replace.

**A linter for what no test can reach.** Three loops iterated rows without checking `rows.Err()`, so a query that stopped early returned what it managed to read as though it were everything — twice followed by an UPDATE that changed every matching row. `QueryContext` fails on the context before iteration begins, so no test can drive that path; `rowserrcheck` is now in the linter instead. Its companion `sqlclosecheck` is deliberately not enabled, and the config says why.

Three things worth keeping.

**A fix can be a regression.** Counting active days correctly made History four times slower (0.37s → 1.63s) by scanning every event. Reading the same answer from `daily_stats` costs 0.38ms. Measured through the Go driver, not `sqlite3(1)`, where the shell reports 12ms vs 58ms and understates the gap by three orders of magnitude.

**Test setup can be weaker than production.** `:memory:` gives every pooled connection its own empty database, so concurrency surfaced as "no such table" — a convincing impersonation of a product bug. Each `Open` now names its own shared in-memory database. That also switched `foreign_keys` on, which immediately failed a test writing `session_stats` for a session that did not exist: the on-disk database has always enforced this, so the tests had been running in a weaker mode than the product.

**Most alarms were false.** Three apparent defects — a session count of 56 against 51, an identical burn rate across every range, sixty concurrent requests all returning `000` — were errors in the checking, not the code. Verifying the check before reporting the bug is the cheaper order.

### 2026-08-20 — tests where a bug reaches the user's machine

`internal/shim` (0% → 88.7%) and `internal/ptyman` (0% → 81.9%) are the two packages where a defect does not degrade Caprock but breaks something of the user's: the shim runs inside every hook of every session, and ptyman owns the processes Caprock spawns.

The tests cover failure paths, not the happy path the smoke suite already drives end to end — no daemon, a stale `runtime.json` pointing at a dead port, malformed and oversized stdin, a daemon that hangs, a non-200, a non-JSON reply, a panic inside `Run`; and for ptyman: an empty command, a missing binary, a non-zero exit, concurrent `Wait`, the paused input-hold, a double `Close`, context cancellation.

**Two real defects surfaced, both in production code rather than in the tests.**

`session.Close()` returned `file already closed` whenever the process had already exited — the `Wait` goroutine closes the PTY first, so an ordinary ending reported an error. Any caller that checked would log a failure for a session that finished exactly as intended. `os.ErrClosed` now maps to nil.

More seriously, `-race` found a genuine data race: both the `Wait` goroutine and an explicit `Close()` call `pty.Close()`, and go-pty's implementation mutates the handle without a lock. Four races on a single run. The PTY now closes through a `sync.Once`.

**Three tests were written, passed, and turned out to prove nothing.** Each was caught by deliberately breaking the code and watching the suite stay green.

- The panic test in the shim passed with `recover()` deleted. Rewritten to drive a panic through a failing reader.
- The paused-write test asserted only the returned `(n, err)` — which a Write that forwards straight to the PTY also satisfies. Rewritten to feed a shell that echoes what it reads, so the assertion is whether the child ever saw the input.
- The kill test waited on `Wait()`, but closing the PTY ends a POSIX child in ~100ms on its own (measured), so it passed with the kill removed. No POSIX test can isolate the explicit SIGKILL from the hangup that follows teardown; the test now asserts the property the product needs — no process left in the OS — and says plainly what it cannot prove.

Worth keeping: coverage says a line executed, not that it was checked. Every one of these was green while testing nothing, and only breaking the code on purpose told them apart.

**`internal/daemon` followed** (6.5% → 22.8% in unit tests). The number understates it: `daemon.Run` — `newDaemon` plus `run`, 200 lines of opening the database, binding the port and starting the goroutines — is driven by the smoke suite on all three OSes, which the default `-cover` run does not count. Measured together, the package is at **58.7%**.

What the new tests pin is the logic the daemon alone owns: a loop alert stops being reported once the detector's window has passed (and is deleted rather than merely hidden, so the map cannot grow for the life of the process); settings survive a round trip to disk, since a dropped field would price usage against the wrong plan; the release-check opt-in follows the user exactly and stays revocable (rule 4); changing the plan does not disturb it; and the background workers return on context cancellation rather than holding the process open at shutdown. Each was verified against a deliberately broken daemon.

The rest of the uncovered surface is adapter plumbing — one-line methods forwarding to `board` and `agents`, already exercised through those packages. Testing them here would assert that a forwarding call forwards.

**`internal/config` (62.8% → 72.3%) and `internal/agents` (67.7% → 75.0%) followed.** The two things worth pinning were the atomic write and the terminal fan-out. `WriteFileAtomic` is what keeps `runtime.json` readable while it is being rewritten — the shim reads that file on every hook, so a torn one silently stops every session from being recorded; the test runs concurrent readers against alternating payload sizes and fails if any of them sees a size that is neither. `Subscribe`/cancel is where a "send on closed channel" would panic the whole daemon rather than fail one request, since `pump` broadcasts while `wait` closes every subscriber and a browser tab can unsubscribe at any moment.

**`internal/store` (72.1% → 80.3%) and `internal/api` (71.1% → 72.9%) closed the round.** Pinned: a session is only marked ended once it has actually gone quiet, and the sweep does not re-report what it already ended (the daemon emits an event per returned id); `EventsAfter` returns strictly what a reconnecting browser has not seen, since a repeat duplicates feed rows and a miss loses one forever; `WithTx` rolls back rather than leaving a half-applied write; and the Answers endpoints return Claude's prose verbatim, answer `[]` rather than `null` for a session with none, and treat a typed `%` or `_` as text instead of a LIKE wildcard.

Two of these took three attempts to make meaningful, and the pattern was the same both times: the example chosen was one where the bug could not show. The wildcard test searched for `100%`, but `100` already narrows the result to a single note, so dropping `escapeLike` changed nothing — the assertion had to be on a bare `%`, which as a wildcard matches everything. The page-cap test lived at the endpoint with a handful of rows, where every limit looks identical; it moved into the store with more rows than the cap. Both now fail when the guard is removed.

Another test proved less than it claimed, found the same way. `TestRingSnapshotIsACopy` was meant to catch `snapshot()` handing out the ring's internal slice — but it passed with the copy deleted, because `write` rebuilds the slice with `append` rather than editing in place (confirmed by printing the backing pointer: it moves on overflow). A stale reference is therefore never corrupted, and the copy is defence in depth rather than the thing keeping the test green. Rewritten to assert what is actually true — that mutating a snapshot cannot reach into the ring — and the comment now says which of the two it proves.

### 2026-08-20 — v0.9.8: hierarchy, and four numbers that were quietly wrong

The dashboard was asked to look like the site — large figures, clear at a glance — and the exercise turned up four honesty defects that the redesign itself had nothing to do with.

**A cost with no basis reads as a bill.** Shown to five readers, three took a hero figure for an amount owed. The qualifier existed on Now and nowhere else: History said `API-equivalent`, our own jargon; Cost and Session said nothing beside the number. The wording now comes from one component so the four screens cannot drift, and it follows the stated plan, because no single sentence is honest for everyone — on a flat plan the figure is explicitly not a bill, on metered billing it *is* approximately the bill, and with no plan stated it names the basis and claims nothing further.

**A percentage that rounds up invents a perfect score.** A 99.5% cache hit displayed as `100%` is a number the data does not support. `fmtPct` floors.

**Cache hit was tinted green permanently.** It sits near 99% forever on Claude Code, so a colour that is always on points attention away from the money rather than at anything. It speaks up only below 90%, where a drop means something broke.

**A liveness label that stops updating is worse than none.** The header dot computed the age of the last frame only when a frame arrived — and on an idle machine no frame arrives *by definition*, so it froze at `live · now` and kept saying it for hours. Exactly the reading someone glancing from across the room relies on, and the one case where it was wrong.

Also: an attention rule for sessions with many turns and few files, and note search that matches the prompt that produced an answer, not only the answer's own text.

Two things worth keeping.

**The rule was reworded after the owner could not judge his own session.** It said "Spent with little to show" — a verdict. Asked whether the flagged session had actually gone wrong, the person who was there said he did not know. If they cannot tell from the outside, the dashboard certainly cannot; it now reports what it counted ("Lots of turns, few files") and leaves the judgement alone.

**Two defects were found only by looking at the rendered page against a real 342MB database.** The Cost subtitle truncated once the basis was appended to the session count — cutting off precisely the part the change existed to add — and the Session tile could not fit the basis beside the model name at one-sixth width. Both invisible to a passing test suite.

An "all clear" banner was considered for the empty attention strip and rejected: an always-on banner is what trains people to stop reading the space where the real warning will appear.

### 2026-08-20 — v0.9.7: the desktop app's plan usage, and the case for building less

B3 closed in about an hour instead of the 7-9 estimated, because reading the actual file changed what was worth building. `plan-usage-history.json` holds a timestamp and two window percentages — no tokens, no cost, no content. So the charted, stored version originally sketched would have answered a question the data cannot answer ("what did the desktop app cost") and invited exactly the invented number rule 6 forbids. One line on the status screen answers the question the user actually had: did my plan go somewhere other than Claude Code.

Two properties of the source shape the presentation. It is written only while the app runs — 27 samples in a day on this machine against ~290 at its five-minute interval — so the reading carries its age and says "app closed since" rather than passing an old figure off as current. And most people do not use the desktop app at all, so absence returns nothing rather than an error, and the row simply does not appear.

Worth keeping: the estimate that killed the expensive version came from opening the file, not from reasoning about the feature. Twenty minutes of looking saved most of a day.

### 2026-08-20 — v0.9.6: the dashboard on a large history

Three to ten times faster on the author's 184k-event, 306MB database. Session list 240ms → 23ms, Answers 156ms → 2ms, Cost (all) 818ms → 230ms, History (all) 828ms → 340ms.

One shape caused most of it: every aggregate filters by `kind` and then by time, but only `ts` was indexed — so each query read the whole range and discarded ~70% of it, since `tool.pre` and `tool.post` are two thirds of the table. Migrations 0006–0009 add `(kind, ts)`, a covering variant carrying `model` and the token/cost columns, `(session_id, id)` for the per-session lookup behind Now, and `(kind, id)` for the id-ordered note queries. Two totals that summed `CASE` expressions — which no index can help — group by kind instead.

Three things worth keeping for whoever profiles this next.

**Profile through the driver, not the shell.** The model-mix query timed 83ms in `sqlite3` and 1.26s through Go, because `model` sat outside the covering index and the driver pays per row to reach it. Timing SQL in a shell would have missed the single biggest win.

**Know whether a number is warm.** The first summary after startup costs ~1.2s and every one after ~345ms. Chasing the cold figure would have sent someone optimising the wrong thing.

**Two optimisations were rejected for being wrong rather than slow.** Replacing `COUNT(DISTINCT session_id)` with a count from `sessions` is faster but disagrees — 51 against 56 — because sessions exist with no assistant turn. And an FTS5 index answers note search in 6ms against ~165ms, but matches whole words: `chestr` finds 394 rows with LIKE and 0 with FTS. People search their sessions for fragments, so the scan stays.

### 2026-08-20 — v0.9.2: what only shows up when you run the thing

The v0.9.1 sweep read the code. This one ran the daemon against hostile transcripts and rendered the dashboard with malformed data, and the difference in what it found is the lesson.

The worst was a compound failure no single reading would catch. A transcript line stamped year 9999 rolls past year 10000 in a positive UTC offset; `time.Time` refuses to marshal that; `json` aborts the *entire array* rather than the one element; and `writeJSON` wrote 200 before encoding and discarded the error. Result: `/v1/sessions` returned HTTP 200 with a zero-byte body while five healthy sessions sat in the database, the dashboard threw parsing it, and nothing appeared in the logs. The event persists, so it survived restarts with no recovery path. Three independently reasonable pieces of code combined into silent, permanent corruption — fixed at all three layers, because each was wrong on its own terms.

The UI equivalent: `toFeedItem` threw on a wrong-typed tool argument, and the throw surfaced inside `ws.onmessage` — outside React, where no ErrorBoundary sees it — starving every later subscriber and stopping the tick that drives refetching. The dashboard froze on stale numbers showing no error. Both halves were fixed: coerce the leaves (Go's narrator already did this with a typed struct; the TypeScript port trusted its types), and isolate a throwing subscriber.

A pre-release check then caught the thing that would have made this release a lie: the built dashboard is committed to the repo so `go install` works without Node, and the committed bundle was several commits stale — so v0.9.2 would have shipped a UI with none of the fixes above while the changelog claimed all of them. The Go half was in the binary; only the UI half was missing, which is the hardest version of this to notice. `dist-check` existed to catch exactly that and had two holes: it was never added to `make check`, and it used `git diff`, which ignores untracked files — a rebuild emits a new hashed filename, so it saw a clean tree while the old bundle sat committed beside it. Both closed.

Also worth recording from the run: reads are capped at ~70 req/s because the store holds a single connection, and `/v1/stats/summary?range=all` costs ~580ms on 183k events and grows linearly with `retention_days` defaulting to keep-forever. Neither is a bug today; both are on the clock.

### 2026-08-20 — v0.9.1: a sweep for numbers that lie and controls that lead nowhere

Prompted by a user report that hovering the daily-cost bars did nothing — the bars carried a native `title` tooltip, which is a real answer that arrives after a browser delay in the OS font, long enough to read as broken. That framing turned out to name a whole class, and two parallel audits found eleven more instances of it.

The pattern worth remembering: **every finding was invisible from the code alone and obvious against real data.** "files touched" reported 1690 for today, for 30 days and for all time — the SQL had no WHERE clause, which reads as fine until you run all three. `notes?limit=5001` returned 200 rows where `limit=5000` returned 2372, at a one-unit boundary. A five-hour window claimed it resets in 2030, and the test fixture had encoded that very value as expected behaviour. History counted active days in UTC while the chart beside it used local time, so "21 active days" sat above 31 bars.

Two lifetime bugs were the most serious: starting the orchestrator and running verification both used the HTTP request's context. The PTY itself was already protected with `context.WithoutCancel`, but the ownership write thirteen lines later was not — so a browser disconnect could leave a real `claude` process running with no row recording that Caprock owned it, which is exactly the state rule 7 exists to prevent. `go test -race` was clean before and after; all of these are latent until the timing lands.

### 2026-08-20 — v0.9.0: Answers — the prose was always there, and always hidden

An early user asked where Claude's actual answers were: the timeline showed `turn.assistant → Bash` and a 200-character slice, never the paragraph. Checking the data settled it in minutes — `payload.text` had carried the prose all along. The feature was therefore a presentation defect, and the reason it matters is that for many sessions the deliverable is the conclusion rather than the diff: "done, but I couldn't verify X — ask the team". That paragraph lived only in scrollback, so people kept a notepad beside the terminal.

A parallel audit of 12k events said the data would support it and named four things to fix first, all of which turned out to be real. The worst was self-inflicted: the parser capped text at 2000 **bytes** and sliced at an arbitrary offset, halving Cyrillic prose and corrupting a fifth of clipped rows — hardest on the closing summaries the whole feature is about. Fixing the parser only helps new lines, so a one-time repair re-derives damaged rows from the transcripts on disk; on this machine 452 corrupted rows became 3.

Building that repair taught more than the audit could: a session's recorded `transcript_path` is frequently **not** where its messages live (Claude Code records whichever file the last line arrived on, so main-thread turns land under a subagent path and vice versa, nested arbitrarily deep), an arbitrary 200-file sweep cap silently left rows unrepairable in a project holding 916 transcripts, and `ParseLine` returns a `Line` whose `Message` pointer is nil for system lines — dereferencing it panicked the daemon at startup, which would have hit every user with an older database on upgrade. All three were only visible by running against real data rather than fixtures.

### 2026-08-20 — v0.8.1: the update notice, and rule 4 stated honestly

B2 is closed, but not as originally sketched. The owner asked whether the UI could just have an "update" button; it cannot, and the reasons are worth keeping: upgrading replaces the running binary, so the daemon would be killing the process executing its own upgrade — a race whose failure mode is a user left with no working Caprock and no clear message; running a package manager on the user's behalf from a web page opens exactly the surface a local-first tool should not; and a large share of installs (`go install`, a downloaded binary, a source build) have no package manager to drive. So the notice names the exact command for how *this copy* was installed, inferred from the executable's path, and the user runs it in their own terminal.

The check is the first genuine outbound call in the codebase, which made the honest half of the work documentation rather than code. Rule 4 ("no outbound calls") was true and is no longer literally true, so it now reads "no outbound calls except the release check the user explicitly turns on" in `00-index.md`, `06-engineering-rules.md`, `01-product.md`, the README and `CLAUDE.md` — a promise quietly outgrown is worse than one restated. The opt-in is enforced server-side (`POST /v1/update/check` is 403 while checks are off) rather than only in the UI, reading status performs no I/O at all, and a `dev` or `git describe` build is never nagged.

### 2026-08-20 — v0.8.0: the three surfaces that make the data speak

Everything here was already being collected; none of it was being said. The live activity feed turns the event stream into one readable column of what every session is doing — the surface that makes the dashboard feel alive rather than like a table that occasionally changes. Plan value answers the question nobody can answer for themselves ("what would this have cost through the API?") and required deciding what Caprock is allowed to claim: it cannot detect a plan, so the user states it in a header chip, and the framing changes with the billing model — a multiple on a flat plan, no multiple at all on metered billing where the API-list figure is roughly the real bill. It never says "you saved $X", because without the plan the usage would not have happened; a test pins that the word never appears. The attention strip generalises the lone loop banner into a set of rules with two disciplines built in: no "all clear" state (an always-on banner trains people to ignore the space), and cost alone is never a reason to fire (spending is the job; only waste is news).

The owner's framing drove all three: the graph had been the candidate "wow" and was judged to convey nothing in its empty state, so the effort moved to surfaces that state facts the user cares about — what is happening, what it is worth, and what is going wrong.

### 2026-08-22 — Projects group by repository, and expand into it

The Projects panel had been grouping by the **basename of the session's cwd**, which is not a project. On the owner's own database that produced `caprock` and `ui` as separate repositories, `app` as a project (it is a directory of the monorepo), `worker-1` and `outbox` as projects (they are Caprock's own agent plumbing), and — the failure that matters, because it is silent rather than merely untidy — two different `testrepo` paths and two different `repo` paths each summed into a single row of unrelated work.

A row is now the repository. The root is resolved by walking up for `.git`, once per distinct directory behind a cache, **at ingest**, and stored on the session (`repo_root`, `repo_path`, migration 0011) rather than derived on read. Storing it is the decision that carries the feature: historical sessions point at scratchpad directories that are already gone, so a read-time walk would relabel yesterday's spend according to what happens to be on disk today, and `/v1/stats/summary` is polled on an interval, where a filesystem walk per row would be a syscall storm. Existing databases are backfilled on first open. A `.git` **file** is followed to the repository that owns the worktree, so an agent's spend lands on the repository it is working on; a submodule is left as its own repository. Nothing outside a repository is given an invented repository name — such rows are keyed on their own cwd, so two `scratch` directories stay two rows, and labels that would collide are widened with parent segments (`livegraph/repo` vs `orch-live/repo`) only when they actually collide.

The second level is the point of the first. Knowing `caprock` cost $1,662 raises the question the number cannot answer, so each row expands to spend per top-level directory inside the repository — `ui`, `internal`, and a `(repo root)` row for work at the top. A repository with one directory has no breakdown, because it would restate the row's own total. Both levels come out of one pass over the events, aggregated per session and grouped in Go: measured on the owner's 190k-event database through the Go driver, best of six, the whole summary went from 210ms to 193ms, so the added level is free.

### 2026-08-20 — v0.7.0: per-repo spend on the landing screen; the graph loses its nav slot

Owner review drove both halves of this release. Per-project cost already existed but was buried in History behind a range picker, so Now opens with a Projects roll-up: measured spend, tokens, and session count per repository, a share-of-largest bar, and a live dot when a session is running in that repo. It answers the question a session list structurally cannot — what a repo costs and who is working in it — and it needed one contract addition, `sessions` (distinct sessions per project) in `/v1/stats/summary`. On the same review the type scale was corrected: a stat value at 17px against its own 10px label had to be read up close rather than scanned.

The orchestration graph came out of the top nav. Shown its real empty state — five session ids in a ring around a `caprock` hub — the owner's verdict was that it conveys nothing, and that is a design fault rather than a polish gap: the graph draws **topology** (which processes exist, something the user already knows) when the interesting question is **what is happening and how it ends**, which is about time, not space; and putting our hub at the centre frames the picture around Caprock instead of the user's work. It still reads well while an orchestrator is running, so the route stays at `#/graph`, Tasks links to it while any task is assigned and unfinished, and it earns a nav slot back only if the framing is reworked. Agreed next, in order: a live activity feed, a plan-value screen (API-priced usage against the subscription price), and an attention feed for loops and stalls.

### 2026-08-20 — v0.6.0: light theme + `go install`

Two shipped-ready additions. **Light theme:** a header toggle (sun/moon) flips the dashboard between dark and light; the light palette redefines the same semantic tokens under `[data-theme="light"]`, so every screen and the xterm terminal follow along (the terminal reads the CSS vars at mount). The choice persists to localStorage and follows `prefers-color-scheme` when unset; an inline pre-paint script avoids a flash. The site got the same treatment — because the landing uses CSS UI primitives (not screenshots), it adapted for free with no images to redo. **`go install`:** the built dashboard is now committed under `internal/api/dist/` (596K, deterministic Vite output) so `go install …/cmd/caprock@latest` embeds a real UI instead of the placeholder; a `make dist-check` + CI step rebuild the UI and fail if the commit is stale. Also: `paceForecast` now uses the injectable daemon clock (consistent + testable, with a Rule-6 honesty test), and `statuslineCommandStr` quotes only the path so a spaced install location registers correctly.

### 2026-08-20 — v0.5.1 shipped (Scoop live); test coverage + a spaced-path fix

v0.5.1 published — the full Windows chain worked end to end: tag → verify gate → goreleaser → the Scoop manifest (`caprock.json`, both `.exe`s, 64bit + arm64) auto-pushed to `dspv/scoop-bucket` (the newly-scoped token works), and the Homebrew formula bumped to 0.5.1. Local daemon `brew upgrade`d to 0.5.1, `hooks: 8/8`. Then a round of improvements: CLI tests for `lastLogError` (port-in-use / error / panic / clean / missing-file), the statusline subcommand wiring, and `statuslineCommandStr`; a `post()` test asserting the **whitelist promise** (only rate-limits + session_id leave — no prompt/model/cost); and a real correctness fix — `statuslineCommandStr` now quotes only the path (not the whole command), so a caprock under a spaced path (`/Users/My Name/bin/caprock`) registers as `"…/caprock" statusline` instead of one broken quoted token. Coverage: cmd/caprock 13.5→18%, statusline 62.5→80.6%, hooks →82.3%. Whole project green under `-race`.

### 2026-08-20 — Windows install via Scoop; site/README Windows instructions

Windows users had no package-manager path — the site and README named "macOS / Linux / Windows" but only gave a `brew` command and a "download the zip" fallback, so a Windows user had to place binaries on PATH by hand. Added a `scoops` block to `.goreleaser.yaml` (manifest pushed to the new public **`dspv/scoop-bucket`** repo on release, skipped on prerelease), and Windows instructions everywhere: README quickstart, the site's `/install` page and `/install.md`. `scoop bucket add dspv https://github.com/dspv/scoop-bucket` then `scoop install caprock`. The `HOMEBREW_TAP_TOKEN` PAT was granted `Contents: write` on `dspv/scoop-bucket` too, so the Scoop push works (verified on v0.5.1 — see the next entry). All project repos now cross-link through a README project map, and all are on `master`. winget deferred (needs a PR into `microsoft/winget-pkgs` + their review) until there's real Windows traffic.

### 2026-08-20 — v0.5.0 published; the CI-gate caught a broken release before it shipped

v0.5.0 is tagged and published. The first tag failed the new `verify` gate — golangci-lint ran before the UI build, so `internal/api/ui.go`'s `//go:embed all:dist` had nothing to embed ("no matching files") — and goreleaser was correctly **skipped**: nothing reached `brew install`. This is exactly what the gate is for. Fixed by building the UI first in the `verify` job, re-tagged, and the second run published cleanly: `verify` green → goreleaser green → the tap formula auto-bumped to 0.5.0 in `Formula/` (both binaries), no manual step. Verified live: `brew upgrade` → `caprock 0.5.0`, `caprock up` offers hooks **and** statusLine, `caprock status` reads `hooks: 8/8`, statusLine set, ~179k events / 52 sessions of history intact.

### 2026-08-20 — Distribution polish: statusLine auto-install, honest port errors, CoC, MCP names, release CI gate

Prepping for public distribution — a read-only audit plus a live look surfaced five gaps, all fixed. **(1) Release didn't gate on CI.** `release.yml` fired on a tag with no dependency on `ci.yml` (which runs on branches/PRs, not tags), so a tag on a red commit would build + publish + push the formula — while the docs claimed it waited for CI. Added a `verify` job (npm ci + golangci-lint + `make check` + Windows cross-build on the tagged commit) that goreleaser now `needs:`. **(2) statusLine wasn't installable.** The plan-limit feature needed the user to hand-edit `~/.claude/settings.json`; new users never got it. `caprock up` now offers it under the same consent contract as hooks (TTY prompt / `--yes`), plus `caprock statusline install|uninstall`; idempotent, backs up once, never clobbers a user's own statusLine (`internal/hooks/statusline.go`, tests). **(3) Port-in-use hid behind a timeout.** On a detached-start timeout `caprock up` now tails the real cause from `caprock.log` — the common "address already in use" becomes an actionable message. **(4) No CODE_OF_CONDUCT.** Added Contributor Covenant 2.1, linked from CONTRIBUTING. **(5) Long MCP tool names truncated** in History's Tool Usage — `mcp__server__tool` now renders as `server·tool` with the full name on hover (`fmtTool`, tests). All green under `make check` + 3-OS cross-build; `caprock.dev` homepage in the formula verified live (serves the OSS site).

### 2026-08-19 — v0.4.1: Homebrew install ships the hook shim; status/uninstall see the self-hook form

Found by installing v0.4.0 via `brew` on a real machine. Two linked bugs. **(1) The formula installed only `caprock`, not `caprock-hook`** — my `bin.install` stanza omitted the shim, so `hooks install` fell back to the `…/caprock hook` self-command. **(2) `Inspect`/`Uninstall` only recognized the dedicated `caprock-hook` shim**, not the self-hook form, so `caprock status` (which the daemon computes against the data-dir shim path) read `0/8` for a working install, and `hooks uninstall` silently no-op'd, producing duplicate hook entries on the next install. Fix: goreleaser + the tap formula now install both binaries; `isOurEntry` also matches a `…/caprock hook` command (base `caprock` + single arg `hook`). Tests: `TestInspectRecognisesSelfHookForm`, `TestUninstallRecognisesSelfHookForm`. Verified live: after the fix, `caprock status` reads `hooks: 8/8`, backfill done (1463 transcripts), no duplicates. The daemon binds 127.0.0.1:4173; the shim is never the daemon.

### 2026-08-19 — Orchestrator lifecycle fixes: workers stop cleanly, restart is idempotent

Two live-reproduced bugs found while capturing a real tasks-board screenshot (four tasks driven to `done` by a live orchestrator, real per-task cost). **(1) Workers looped instead of stopping.** An `assign` is a fire-once instruction, but nothing drained it from the worker's inbox after it acted; `InboxCount` stayed >0, so the Stop hook forced continuation forever and the router re-kicked the worker into an endless inbox-poll (`loop detected`). Fix: the reconciler now archives a worker's assign to its `processed/` dir once the task moves past `assigned` (new `Hive.ArchiveInbox`; deterministic on task status, not on the agent's own file housekeeping). `result`/`question` mail is never touched. **(2) Restarting the orchestrator spawned a duplicate.** `Start` was not idempotent — a second call spawned another orchestrator session (leaking the first) and started a second router loop racing the first on the same hive, so newly-queued tasks were never assigned. Fix: `Start` re-kicks the live session instead of respawning; a dead session is replaced normally. Verified live end to end: three tasks (one added mid-run and picked up after a re-kick) reached `done` with `assign archived`×3, `loop detected`×0, `guard tripped`×0. Tests: `TestArchiveInbox`, `TestTickDrainsConsumedAssignment`, `TestTickKeepsUnpickedAssignment`, `TestStartIdempotent`, all green under `-race`. Docs: [05-orchestration.md](05-orchestration.md) reconciler steps + the two invariants.

### 2026-08-18 — Phase 2 complete: orchestrator, verification runner, cost attribution, e2e (T21–T25)

The trust gap is closed end to end. `internal/orchestrator` spawns the orchestrator as a real `claude` session with a hive-aware system prompt (`.ai/07-orchestrator.md`, embedded + kept in sync by a test), spawns workers into per-worker git worktrees, and runs the mailbox router; the daemon maps a session id back to its hive agent so the Stop-loop checks the right inbox. `internal/board`'s verification runner runs a task's `done_criteria` in the assigned worker's worktree — all green ⇒ `done` (and cost is attributed to the task via the assignment windows), any red ⇒ bounce the failing output to the worker, escalate to `needs_you` after R=3 rounds. Verified two ways at the time: live on macOS (`caprock up --hive` → `POST /v1/orchestrator/start` spawns a real orchestrator that registers in the hive and gets its prompt), and a scripted `-tags smoke` e2e on a fixture repo (task → assign → failing build → verify fails → bounce → worker fixes → verify passes → done, cost attributed). New endpoints: `POST /v1/orchestrator/start`, `POST /v1/tasks/{id}/verify`; `--hive`/`--repo` flags. The full unattended run followed the next day (see below).

### 2026-08-19 — OQ-03 resolved: rate-limit windows via the statusline

The last open question is answered with a real feature. Claude Code exposes plan-limit state (`rate_limits.{five_hour,seven_day}.{used_percentage,resets_at}`, Pro/Max only) to the **statusline** command — not to hooks or transcripts — so Caprock now ships `caprock statusline` (new `internal/statusline`, mirrors the shim's safety contract: print from stdin first, fire-and-forget POST ≤300ms, silent-drop if the daemon is down, always exit 0, never the whole JSON — only the rate-limit numbers + session id). It POSTs `/v1/statusline`; the daemon stores a latest-per-window row + a throttled history sample (migration 0005: `rate_limit_latest`, `rate_limit_history`). The Cost screen shows the current window ("5h: 23% · resets 15:40", threshold-coloured) and an "at current pace" forecast **only** when the measured slope is rising and would hit the limit before the window resets (≥2 same-window samples ≥60s apart) — otherwise the fact alone, never a guess. The absolute plan threshold is never emitted by Claude Code and is deliberately not shown. Tests: statusline render/safety (malformed/empty/no-rate-limits all safe), store record/latest/pace with the honesty gate (flat and across-reset produce no forecast), and the `/v1/statusline` → summary endpoint. Also: the user's `~/.claude/settings.json` had a `caprock statusline` line pointing at the retired Python tool (pipx `caprock` 0.1.25, which shadowed the Go binary in PATH) — uninstalled it so the Go command takes effect. Contract/DDL/UI in this commit per Rule 8.

### 2026-08-19 — Docs-vs-code-vs-tests audit: close a dead feature and untested rules

A three-agent audit checked every doc-claimed capability against the code and its tests (does it work? is it covered by a *real* test, not a mock?). Phase 0 and the Phase 2 reconciler came out well-covered; the audit found one more "green test, dead feature" of the same class as the earlier dead loop, plus several product rules with no test. Fixed:

- **Cost attribution was dead in production.** `store.OpenAssignment` had no non-test caller, so `task_assignments` was always empty and every task's `cost_usd` was 0 — the tests passed only because their helpers opened the window themselves. The router now opens the assignment window when it spawns a worker for a task (`OpenAssignment` made idempotent per open (task, session) so it is safe every tick), and a new `TestTickOpensAssignmentWindow` drives the real tick and asserts the window exists — catching the regression the old tests missed.
- **"The shim never breaks a session" — the worst path was untested.** All shim-timeout tests used a dead port (fast dial failure). Added `TestShimHungDaemonExitsWithinBudget`: a listener that accepts then never replies (a wedged daemon) — the shim must still exit 0, silently, within budget. This covers the `ResponseHeaderTimeout` path that actually protects the session.
- **"We never signal a process we did not start" was tested only for input.** Added `TestControlRefusedForNonOwnedSession` — pause/resume/kill/resize on a non-owned session are all asserted refused.
- **Spawn hygiene, previously untested:** `TestSpawnStripsNestingEnv` (the daemon's `CLAUDE_CODE_CHILD_SESSION`/`CLAUDECODE`/`CLAUDE_CODE_ENTRYPOINT` markers are stripped so a spawned session is a normal top-level one) and `TestSpawnPreacceptsFolderTrust` (spawn writes `hasTrustDialogAccepted` for its cwd, so a refactor dropping the call is caught).
- **Endpoints and dispatch with no HTTP/CLI test:** the whole Phase 2 API (`/v1/tasks/{id}/verify`, `/v1/orchestrator/start`, approve/**reject**, the 409 error path, the 501-when-disabled path), `GET /v1/history`, the `/term` terminal WebSocket (snapshot-on-connect + streaming), auto-pause (owned-only + opt-in, extracted to `Daemon.maybeAutoPause`), the `cmd/caprock` CLI dispatch (all subcommands incl. the hidden `hook` fallback, `shimCommand`), and a pin on the exact 8 hook events. Net: ~19 new tests (116 test functions total), all green on the 3-OS matrix.

### 2026-08-19 — Tag gate met: real orchestrator drives a task to green, autonomously

The unattended run is done. With hooks installed in a real `~/.claude/settings.json`, `POST /v1/orchestrator/start` spawned a real `claude` orchestrator that read the task board, set `assignee`+`status: assigned`, and wrote an `assign` message; the router materialized that intent — spawned `worker-1` into its worktree, the worker wrote the missing function, reported a `result`, and the orchestrator moved the task to `verifying`; the router ran `go build`/`go vet`, both passed, and the task reached `done` — start to finish with no human input. Getting there closed three real gaps the earlier "complete" hid: (1) the router ran under the per-request context and died the instant `/orchestrator/start` returned — now it runs under the daemon-lifetime `BaseCtx`; (2) a freshly-spawned interactive `claude` waits for a first message and does not react to inbox files landing, so `SpawnWorker` was never triggered and verification was never driven — the router is now a reconciler that spawns a worker per assigned task, runs verification for each `verifying` task (in-flight-guarded), and re-kicks (throttled) any idle session with unread mail; the orchestrator/worker each get one initial typed "kick" to start their first turn; (3) the folder-trust dialog (which `--dangerously-skip-permissions` does not suppress) is pre-accepted in `~/.claude.json` (`hasTrustDialogAccepted`) before spawn, so a session starts in its main loop instead of blocking. Design was decided by an agent council per `.ai/06-engineering-rules.md § Council quorum`. See `.ai/05-orchestration.md § Design decisions`.

### 2026-08-18 — Phase 2 (Orchestrate) foundation: hive, board, Stop-loop, approvals (T17–T20)

The trust-gap machinery's base is in and tested. `internal/hive` is the on-disk source of truth (agents/tasks/mailboxes/ledger, single writer, atomic writes, a dependency-free YAML reader/writer for the fixed task schema, validated kanban transitions). `internal/board` bridges it to the SQLite mirror and the API and answers the worker's Stop hook — forcing continuation while the inbox is non-empty, with the N=10 guard escalating to `needs_you`. Approve/reject move the task and notify the orchestrator by mailbox. `caprock up --hive <dir>` turns it on; the task endpoints return 501 otherwise. Verified live on macOS: tasks created via the API become `tasks/*.md` files and render on the kanban. A costly lesson this session: an accidental `git add -A` while Phase 2 files sat in the tree leaked them onto the Phase 1 branch and broke its CI on all three OS; the fix was to reset the branch to its last clean commit and re-apply only the intended changes — a reminder to stage explicitly when multiple phases share a working tree. Phase 1 merged to master green on the matrix (PR #2); Phase 0's T7/T8 merged as PR #1.

### 2026-08-18 — Phase 1 (Control) lands on a branch: spawn, terminal, control, auto-pause, History

Verified end-to-end on macOS: from the dashboard I spawned a real `claude` session into a demo repo, typed a task into its live xterm.js terminal, watched Claude create a file, and controlled it with owned-only pause/resume/kill. `internal/ptyman` (the T0 backend) drives it; `internal/agents` owns spawn/stream/input/signal/exit with `claude --session-id <uuid>` so hooks and transcript land under the id Caprock already knows, and strips inherited Claude/Caprock nesting env so an owned session is a normal top-level session. Two subtle bugs found and fixed while dogfooding: `/v1/status` never populated `claude_available` (spawn worked but the UI showed observe-only), and Spawn used the HTTP request context so the process was killed the instant the response was sent (`signal: killed`) — now `context.WithoutCancel`. Auto-pause is opt-in and owned-only. History (T15) reports lifetime sessions/turns/tool-calls/files/avg-duration/cache-hit/cost plus tool distribution, model mix and top projects. New endpoints: `POST /v1/agents`, `/v1/agents/{id}/input|signal`, `WS /v1/agents/{id}/term`, `GET /v1/history`. Migration 0003 adds `owned`, `worktree`, `throttle_observations` (verbatim) + spawn bookkeeping.

### 2026-08-18 — Phase 0 backend + first UI cut land on master (T1–T6, T9; T7/T8/T10 half)

One evening from empty repo to a working observe-only mission control: `store` (pure-Go SQLite, DDL v1 verbatim + additive v2), `cost` (versioned pricing, cache-savings formula ported from `_savings.py`), `rollup` (single write path), `hookd` + `internal/shim` + `caprock-hook`, `hooks` installer (ordered-JSON merge — the user's key order survives), `ingest` (fsnotify + poll tailer, schema-versioned parser, golden fixtures), `loop` (episode-based, normalized signatures), `narrate` (phrase/health/plan), `gitdiff`, `api` (REST + WS + embed), `daemon`, the `caprock` CLI (`up` detached, `down` via token-gated shutdown, `status`, `hooks`), the smoke DoD scenario, and a React 19 / Vite 8 / TS 7 dashboard with Now, Session Detail (timeline / live diff / files) and Cost. Two facts learned from real transcripts that the spec could not know: one API response is written as several assistant lines repeating the same usage (dedupe by `message.id`, verified across 16k groups), and `<synthetic>` model lines are not turns. Everything except the OS matrix is green locally: `go test ./...`, `golangci-lint`, `tsc`, `vitest`, `make docs-check docs-links`, `go test -tags smoke`.

### 2026-08-18 — Corpus built from the hand-off spec; repo prepared for development

The template repo (`corpus`) was turned into Caprock's home: `CaprockV2-SPEC.md` decomposed into eleven `.ai/` files with zero information loss, audited by parallel reviewer subagents ([docs/migration-audit.md](../docs/migration-audit.md)), then deleted; MIT license replaced with Apache-2.0; template-only files (`TEMPLATE.md`, `CONTRIBUTING.md`) removed; README, CLAUDE.md, AGENTS.md rewritten. While preparing, three facts surfaced that the spec did not know: (1) Claude Code now ships a native `type: "http"` hook — rejected in favour of the shim because it shows a transcript error when the daemon is down ([ADR-009](08-decisions.md#adr-009--hook-transport-is-the-caprock-hook-shim-binary-not-claude-codes-native-http-hook-type)); (2) the legacy repo has no `pricing.json` or transcript fixtures, so the pricing table is authored from the Anthropic pricing page and T5 parity is redefined ([ADR-015](08-decisions.md#adr-015--pricing-source-anthropic-first-party-pricing-page-versioned-the-legacy-repo-has-no-pricingjson), `OQ-01`); (3) the current Stop-hook output shape differs from the spec's (`OQ-06`). Toolchain pinned to latest stable ([ADR-017](08-decisions.md#adr-017--toolchain-go-126-moderncorgsqlite-coderwebsocket-fsnotify-cobra-react-19--vite-8--typescript-7-native-tailwind-4-vitest)).
