# Sessions from other apps

Someone who already works in another agent tool — Orca above all, the Claude
and Codex apps, Claude Code or Codex in a terminal, OpenCode, Cursor, T3 Code,
Conductor, cmux — starts Caprock and finds their work already here. The owner,
2026-12-05 (translated): "Carrying over the active and the recently closed
sessions is the key: it is how we onboard people who already use something."

Caprock reads the agents' own files (Claude Code, Codex, OpenCode, Cursor,
Gemini CLI), so a session started inside any app that runs those agents is
already in its history. Nothing said so. This feature says it, attributes each
session to the app that started it where that app's data proves it, and puts
the recent ones one click from continuing.

Code: `internal/otherapps` (the scan), `store.SessionsStartedElsewhere`,
`GET /v1/other-apps` ([03-contracts.md § Sessions from other apps](03-contracts.md#sessions-from-other-apps)),
`ui/src/components/OtherApps.tsx` (the card and the Settings section;
[04-ui.md § Sessions from other apps](04-ui.md#sessions-from-other-apps)).

## Where each tool keeps its data

Checked 2026-12-05 on the owner's Mac. **Seen** means looked at on that
machine, read-only, at the version given; **docs** means from the tool's
documentation or source, not run.

| Tool        | macOS                                             | Windows                     | Linux                     |
| ----------- | ------------------------------------------------- | --------------------------- | ------------------------- |
| Orca        | `~/Library/Application Support/orca`              | `%APPDATA%\orca`            | `~/.config/orca`          |
| Claude app  | `~/Library/Application Support/Claude`            | `%APPDATA%\Claude`          | no app                    |
| Codex app   | `~/.codex` (shared with the CLI)                  | `~/.codex`                  | no app                    |
| Claude Code | `~/.claude/projects`                              | `~/.claude/projects`        | `~/.claude/projects`      |
| Codex CLI   | `~/.codex/sessions`                               | `~/.codex/sessions`         | `~/.codex/sessions`       |
| OpenCode    | `~/.local/share/opencode`                         | see 16-opencode.md          | `~/.local/share/opencode` |
| Cursor      | see 25-cursor.md                                  | see 25-cursor.md            | see 25-cursor.md          |
| T3 Code     | `~/.t3/userdata/state.sqlite`                     | `%APPDATA%\T3 Code (Alpha)` | `~/.t3/userdata`          |
| Conductor   | `~/Library/Application Support/com.conductor.app` | no app                      | no app                    |
| cmux        | `/Applications/cmux.app`                          | no app                      | no app                    |

How sure each row is:

- **Orca** — macOS seen, Orca 1.4.224 (`profiles/<profile>/orca-data.json`,
  schema version 1; also `~/.orca/agent-hooks` and worktrees under
  `~/orca/workspaces`). Windows and Linux: Electron's default `userData` for an
  app named `orca`, docs, not run.
- **Claude app** — macOS seen, 3.1623.4 (`claude-code-sessions/` held only
  scheduled tasks; its Code tab's sessions are Claude Code transcripts under
  `~/.claude/projects`). The `claude-desktop` entrypoint the scan looks for is
  not on that machine: unverified. Windows from docs.
- **Codex app** — macOS seen: it ships as `ChatGPT.app` 26.1117.41037 (bundle id
  `com.openai.codex`) and writes into the same `~/.codex` as the CLI, marking
  its threads with originator `Codex Desktop` or `codex_work_desktop`. Windows
  path is an assumption.
- **Claude Code, Codex CLI, OpenCode** — seen, the files Caprock reads already.
- **T3 Code** — docs only (its repository's `AGENTS.md` names
  `~/.t3/userdata/state.sqlite`; a third-party guide names the desktop build's
  `T3 Code (Alpha)` folder). Not installed here.
- **Conductor** — docs only: local chat history in
  `~/Library/Application Support/com.conductor.app`, with its own bundled
  Claude Code and Codex in `bin/`. Not installed here.
- **cmux** — a macOS terminal; the agents it runs keep their own files. Not
  installed here; its own data folder is not verified.

## What is installed there, and already in Caprock

On the same Mac, checked read-only against Caprock's database on 2026-12-05:

| Tool        | Installed | In Caprock already                                    |
| ----------- | --------- | ----------------------------------------------------- |
| Orca        | yes       | yes: the sessions its tabs name, as agent transcripts |
| Claude Code | yes       | yes                                                   |
| Codex CLI   | yes       | partly: threads whose files Codex deleted are not     |
| Claude app  | yes       | yes, as Claude Code transcripts; none marked recently |
| Codex app   | yes       | partly: its threads whose files were deleted are not  |
| OpenCode    | data only | yes                                                   |
| Cursor      | yes       | yes                                                   |
| T3 Code     | no        | n/a                                                   |
| Conductor   | no        | n/a                                                   |
| cmux        | no        | n/a                                                   |

- **Codex keeps threads after their files are gone.** Its `state_5.sqlite`
  lists threads whose transcript file no longer exists, their history kept
  only in `thread_history_1.sqlite`. Caprock reads
  the transcript files, so a thread whose file went before Caprock saw it is
  not here. The scan counts them ("not read") rather than hiding them.
- **Orca keeps no copy of its own.** Its `ai-vault/session-search.sqlite`
  (schema 6) is a search index over the same agent folders Caprock reads
  (`~/.claude/projects`, `~/.codex/sessions`, OpenCode's store, `~/.gemini`,
  `~/.grok`), not proof of where a session ran, and is not read.

## Attribution: only what the tool proves

- **The agents** count every session they wrote that Caprock did not start.
- **Orca** counts a session its state file names (an open tab's
  `aiVaultTitle.sessionId`, a pane's `providerSession.id`, a live
  `claudeLivePtySessionIds` entry) and a session whose folder is a worktree
  Orca created (`worktreeMeta` entry with `orcaCreatedAt`). A session named by
  Orca that Caprock does not hold is counted as not read, with why.
- **The Claude and Codex apps** count a session whose transcript head carries
  their marker: Claude Code's `entrypoint: claude-desktop`, Codex's
  `originator` containing `desktop`. Only sessions active in the last 30 days
  are checked (the head of up to 3,000 new files a scan, each read once per
  daemon run); older ones stay under their agent.
- **T3 Code and Conductor** are detected, not read. Both keep their own list
  of chats; whether every chat is also in the agents' own files is not
  verified, so the card says their chats are not imported yet, and anything
  those agents saved themselves is counted under the agent.
- **cmux** is detected; it is a terminal, and its sessions are the agents'.
- Anything else is not attributed: a session started in a terminal is
  Claude Code's or Codex's, not a guess at which app's terminal it was.

## Still running in the other app

A recent session is marked running when Orca lists it as live, or when it has
not ended and its agent wrote to it in the last 10 minutes. The card says so
before Continue, and Continue then opens a copy beside it (`fork`), the same
choice the session page makes ([04-ui.md § Continue, and why not](04-ui.md#continue-and-why-not)):
never two writers on one conversation.

## Limits kept

- Read-only outside Caprock's own data. SQLite is opened `mode=ro&immutable=1`,
  which writes not even a `-shm` file beside another tool's database.
- No secret is read into memory as a value or kept: each file is decoded into
  the named fields only. Orca's state file also holds environment values and
  a cookie in its settings; the decoder skips them. Codex's thread list is
  queried for `id`, `rollout_path` and `originator` only.
- Nothing is written into another tool's folder or into `~/.claude`.
- A switch per tool in Settings → Sessions from other apps
  (`other_apps_off`): Orca, the Claude app, Codex's thread list, the Codex
  app, T3 Code, Conductor, cmux. Off, nothing in that tool's folder is read
  and its sessions count under their agent.
- Orca's format changes often: each part of its file is decoded on its own,
  and a part that no longer parses is named on the card, not fatal.

## Not built yet (stage 2)

- **Orca's own names, pinned marks and worktree grouping.** Nearly free: the
  tab titles (`aiVaultTitle.title`) and worktree names (`worktreeMeta.*.
  displayName`, `displayNameIsPinned`) are in the same file the scan already
  reads. Showing them needs a place to keep an imported name beside the
  session's own (`sessions.name` is the user's), so a migration and a
  contract change: estimated a day with tests.
- **Codex threads whose files are gone.** Reading them means reading
  `thread_history_1.sqlite` (`thread_items.item_json`), a second Codex parser
  next to the rollout one: estimated two to three days, and the format is
  Codex's internal one.
- **The Codex app's names, archive and pins.** `threads.name`, `archived`,
  `is_pinned` in `state_5.sqlite`: the same kind of work as Orca's names.
- **T3 Code and Conductor stores.** Each needs the tool installed to see its
  schema first (T3 Code's `state.sqlite` is open source; Conductor's is not),
  then a reader of the chat list and a match to the agents' sessions by id:
  estimated two days each once the format is seen.
