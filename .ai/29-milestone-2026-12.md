# Where Caprock stands — 0.222.0 (2026-12-08)

An interim summary at a milestone, not a post-mortem: where the product started,
how much has shipped since, and what is still open. Every figure below was
measured on 2026-12-09 from the repository and GitHub; each names its source.
This page is a snapshot dated by its version, not a live status — for that,
see [14-build-status.md](14-build-status.md), `git describe` and
[CHANGELOG.md](../CHANGELOG.md) ([rule 9](../CLAUDE.md)).

## The start

- **First commit on master:** 2026-08-18 (`git log --reverse origin/master`).
- **First tagged release:** v0.1.0 on 2026-08-19 — Phase 0, Observe. Phase 1
  (Control, v0.2.0) and Phase 2 (Orchestrate, v0.3.0) were tagged the same day.
- **This milestone:** v0.222.0, tagged 2026-12-08.

## The numbers since then

All measured 2026-12-09; the window is v0.1.0 (2026-08-19) to v0.222.0
(2026-12-08) inclusive.

| Measure                         | Value | Source                                                   |
| ------------------------------- | ----- | -------------------------------------------------------- |
| Days, v0.1.0 to v0.222.0        | 111   | tag dates                                                |
| Releases (tags)                 | 390   | `git for-each-ref refs/tags`                             |
| Minor releases (x.Y.0)          | 222   | tags ending in `.0`                                      |
| Patch releases (x.y.Z)          | 168   | tags not ending in `.0`                                  |
| Published GitHub releases       | 383   | `gh release list`                                        |
| Merged pull requests            | 1222  | `gh pr list --state merged`, all into master             |
| Commits reachable from v0.222.0 | 2309  | `git rev-list --count v0.222.0`                          |
| ADRs                            | 127   | `## ADR-` headings in [08-decisions.md](08-decisions.md) |
| Database migrations             | 111   | `internal/store/migrations/`                             |
| Changelog versions              | 378   | `## [x.y.z]` sections in CHANGELOG.md                    |
| Changelog entries               | 1909  | top-level bullets under those sections                   |
| … of them Added                 | 586   | `### Added`                                              |
| … of them Fixed                 | 767   | `### Fixed`                                              |
| … of them Changed               | 515   | `### Changed`                                            |

The tag count and the published-release count differ by seven, and the
changelog has twelve fewer version sections than there are tags: some tags
were cut without a GitHub release or a section of their own.

## Per-month pace

Measured 2026-12-09 from tag dates and `mergedAt` on merged pull requests.
August starts on 2026-08-18; December stops at 2026-12-08. Early work landed
mostly as direct commits, which is why August has many releases and few pull
requests.

| Month   | Releases | Minor | Merged PRs | Commits |
| ------- | -------- | ----- | ---------- | ------- |
| 2026-08 | 90       | 40    | 7          | 372     |
| 2026-09 | 54       | 21    | 84         | 140     |
| 2026-10 | 159      | 108   | 715        | 1143    |
| 2026-11 | 67       | 38    | 290        | 453     |
| 2026-12 | 20       | 15    | 126        | 201     |

The README draws the releases and merged pull requests from this table as a
chart, `docs/readme/pace.svg` and `docs/readme/pace-light.svg`. To redraw it
with today's figures, run `python3 scripts/pace-chart.py` (it asks `gh` for the
merged pull requests; pass a saved `gh pr list --json mergedAt` file instead to
work offline, and `--today YYYY-MM-DD` to cut at a date), then update the
`alt` text in README.md to the numbers it prints. Its first drawing, on
2026-12-09, counted 127 merged pull requests in December where the table above
has 126: one more merged on the 9th.

## What appeared

Grouped by theme; the version is the first one whose CHANGELOG section
records the feature. Scannable, not exhaustive — CHANGELOG.md is the full list.

### Observe

- **Every `claude` session, live, with token burn and cost, on-device** — hook
  shim, transcript tailing, one event stream in SQLite: 0.1.0.
- **Loop detector** with an alert banner: 0.1.0.
- **Now, Session Detail, Cost and History screens:** 0.1.0.
- **Plan-limit windows** (5-hour and 7-day) from the status line: 0.4.0.
- **Per-project spend on Now:** 0.7.0.
- **Attention strip** (live loops, errors, sessions waiting on you): 0.8.0.
- **Answers** — the prose Claude wrote, searchable across sessions: 0.9.0.
- **Per-directory breakdown inside a repository's cost:** 0.20.1.
- **The memory handoff** — a session opening a known repository is told where
  the last one stopped: 0.51.0.
- **The context tax** — what re-sending the conversation costs, priced: 0.56.0.
- **Week card** of what the agents shipped: 0.70.0.
- **CI/CD section** — Actions minutes, red and stuck runs, pull requests: 0.116.0.
- **`caprock doctor`** — what Caprock itself costs the machine: 0.113.0.

### Other agents on the same screens

- **OpenCode:** 0.21.0.
- **Gemini CLI** — started at 0.44.0, observed through OpenTelemetry at 0.44.4.
- **Codex:** 0.54.0; started and continued from Caprock at 0.70.0.
- **DeepSeek Harness:** 0.58.0.
- **Grok Build and custom agents** (started, not observed): 0.99.0.
- **Hermes Agent:** 0.122.0.
- **Cursor** (editor chats and `cursor-agent`): 0.177.0.
- **Claude Code on DeepSeek, Kimi or another sign-in when a plan limit hits:**
  0.171.0; on OpenRouter: 0.216.0.

### Control

- **Spawn `claude` sessions into a worktree, with a live terminal:** 0.2.0.
- **Pause, resume and kill sessions Caprock started:** 0.2.0.
- **Quick chat** — a session with no repository: 0.28.0.
- **Daily spend cap:** 0.39.0.
- **Pick up a session Caprock did not start:** 0.47.0.
- **Read a session as a chat:** 0.76.0.
- **More than one sign-in (subscriptions):** 0.101.0.
- **Compact context in one click:** 0.161.0.
- **`caprock new`** — start a named session from a script: 0.222.0.

### Orchestrate

- **Hive, tasks board, approvals:** 0.3.0.
- **Orchestrator agent, Stop-loop autonomy, verification before done:** 0.3.0.
- **Task runner switched on from the dashboard:** 0.20.1.
- **Work board** answer (`GET /v1/work`): 0.118.0.

### Desktop app

- **Tauri shell and the terminal-first workspace:** 0.75.0.
- **Menu bar, badge, global hotkey, Approve and Deny in notifications:** 0.76.0.
- **Installers on every release** (macOS `.dmg` and cask, Windows, Linux): 0.77.0.
- **Offline voice input on Windows and Linux** (whisper.cpp): 0.193.0.

### Phone and the iOS app

- **Read Caprock from a tablet over the LAN:** 0.49.0.
- **The phone as a controller** — start sessions, type, approve: 0.71.0.
- **Phone alerts through the user's own Telegram bot:** 0.72.0.
- **Voice input in the phone's chat:** 0.108.0.
- **Access from anywhere** through the end-to-end encrypted relay: 0.116.0.
- **Caprock for iPhone 1.0** (camera pairing, on-device voice, Face ID): 0.164.0;
  approved by Apple on 2026-11-05 and linked from Settings at 0.172.0.

### Telegram and messages

- **Weekly report to the user's own bot:** 0.42.1.
- **Talk to agents from Telegram:** 0.101.0.
- **Forward messages, photos and voice notes to a session:** 0.137.0.
- **Report a bug** privately to Caprock support: 0.128.0.
- **Caprock Mail** — an IMAP client inside Caprock: 0.115.0.

### Other computers

- **Relay groundwork for reaching another computer:** 0.121.0.
- **One computer works on another's sessions:** 0.122.0.
- **Get a ready server** in Settings → Computers: 0.205.0.

### 2nd Brain

- **Second Brain** — memories linked to projects, topics and the session
  passage: 0.117.1; builds itself after a quiet session: 0.117.2.
- **Obsidian vaults imported into it:** 0.135.0.
- **Read with any signed-in agent** (Claude Code, Codex, Cursor, Gemini CLI):
  0.192.0.
- **One 2nd Brain across the user's computers; reaches every agent Caprock
  starts; a copy written into an Obsidian folder:** 0.206.0.
- **2nd Brain Cloud** — encrypted daily copies and sync through the cloud: 0.207.0.

### Agent access and sessions messaging

- **`caprock mcp`** — agents read 2nd Brain, history, cost, CI and loops: 0.135.0.
- **Caprock as a Claude Code plugin:** 0.174.0.
- **Neighbours** — sessions in one repository see each other across
  subscriptions: 0.213.0; `tell_session` reaches other repositories: 0.216.0.
- **Hand-overs** — a task passed on the user's behalf, signed on the phone or
  approved on the computer, with standing rules: 0.222.0.

### Jarvis

- **Jarvis**, one screen over every agent on the machine: 0.176.0.
- **Jarvis as a chat** that routes to the right agent and answers question
  cards: 0.178.0.

### Talks

- **Talks between two people's agents** over the relay, end-to-end encrypted:
  0.202.0.
- **The outcome card** both sides agree on: 0.208.0.

### Teams and plans

- **Free for one person, all of it, with no licence key:** 0.201.0.
- **Caprock Teams** — `caprock team join` reports usage counters to the
  team's own server and brings back its rules and approved memories: 0.209.0.
- **The Team plan's seats in the plan picker:** 0.210.0.

## What is open

Only items the source files state as open on 2026-12-09.

- **Tracks below done** ([14-build-status.md § Progress by
  track](14-build-status.md#progress-by-track)): the desktop app (real-device
  checks), other computers (frame coalescing; OQ-17–OQ-20 on real hardware),
  and the iOS app (push in 1.1).
- **Decisions that gate work** ([09-execution-plan.md § Open
  work](09-execution-plan.md#open-work)): what paid adds that free cannot,
  paying for models from inside Caprock, and token optimisation (held).
- **Buildable work in the same list:** API-key hygiene, OpenCode control
  through the task runner, a Slack alert channel, and measuring token-reduction
  plugins before any code.
- **Open questions** ([12-risks.md § Open
  questions](12-risks.md#open-questions)):
  - **Measurement:** whether the memory handoff helps (OQ-11), relay round trip
    and terminal echo between computers (OQ-17, OQ-18), what running work
    elsewhere frees and whether it is quicker (OQ-19, OQ-20), how often a
    Talk's guard lets a leak through (OQ-35), how well offline voice hears a
    real voice (OQ-30).
  - **Prices and plans:** DeepSeek, Kimi and `deepseek-chat` prices and model
    names (OQ-13, OQ-25, OQ-29), what an Ultra account reports (OQ-26), what a
    Team seat allows in a week (OQ-37), what OpenRouter billed for an unpriced
    model (OQ-38), whether "272K" means 272,000 tokens (OQ-27).
  - **Platform:** voice on the phone needs https (OQ-12), the hosted relay on
    Cloudflare's free plan (OQ-14), what an iOS push may carry (OQ-24), phone
    mode's bar heights (OQ-23).
  - **Product:** per-PR merge ranges (OQ-15), local release state freshness
    (OQ-16), a session's spend across repositories (OQ-21), live chat sync with
    Claude.ai and ChatGPT (OQ-22).
