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
| Antigravity | see 31-antigravity.md                             | see 31-antigravity.md       | see 31-antigravity.md     |
| T3 Code     | `~/.t3/userdata/state.sqlite`                     | `%APPDATA%\T3 Code (Alpha)` | `~/.t3/userdata`          |
| Conductor   | `~/Library/Application Support/com.conductor.app` | no app                      | no app                    |
| cmux        | `/Applications/cmux.app`                          | no app                      | no app                    |

How sure each row is:

- **Orca** — macOS seen, Orca 1.4.224 (`profiles/<profile>/orca-data.json`,
  schema version 1; also `~/.orca/agent-hooks` and worktrees under
  `~/orca/workspaces`). Windows and Linux: Electron's default `userData` for an
  app named `orca`, docs, not run. Its SQLite stores below: from its source at
  v1.4.329 (2026-12-31), not run.
- **Claude app** — macOS seen, 3.1623.4 (`claude-code-sessions/` held only
  scheduled tasks; its Code tab's sessions are Claude Code transcripts under
  `~/.claude/projects`). The `claude-desktop` entrypoint the scan looks for is
  not on that machine: unverified. Windows from docs.
- **Codex app** — macOS seen: it ships as `ChatGPT.app` 26.1117.41037 (bundle id
  `com.openai.codex`) and writes into the same `~/.codex` as the CLI, marking
  its threads with originator `Codex Desktop` or `codex_work_desktop`. Windows
  path is an assumption.
- **Claude Code, Codex CLI, OpenCode** — seen, the files Caprock reads already.
- **T3 Code** — from source at commit `78f3c7da6db3` (2026-12-04), not run
  with a live chat; not installed here. Its store is
  `<base>/userdata/statev2.sqlite`, base being `$T3CODE_HOME` or `~/.t3`
  (`apps/server/src/config.ts`; the older `state.sqlite` is its v1 store,
  migrated from and not read here). It drives Claude Code through the Claude
  Agent SDK and Codex through `codex app-server`, with `~/.claude` and
  `~/.codex` as their homes unless its settings give either one of its own
  (`apps/server/src/provider/Drivers/ClaudeHome.ts`, `CodexHomeLayout.ts`),
  so its chats are in the agents' own files. The desktop build's
  `T3 Code (Alpha)` folder is from a third-party guide.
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
- **Orca keeps its state in SQLite since 1.4.214**
  (`profiles/<profile>/profile-state.db`, schema 3). It imports
  `orca-data.json` once and never refreshes it, so where both are there the
  database alone is read; an older Orca, with the JSON alone, is read as
  before. Each top-level key of the old file is a row of
  `profile_state_documents`; the large maps may be split one row per entry in
  `profile_state_document_parts`, which count only while
  `parts_meta.legacy_revision` is the document's `revision`.
- **Orca's own chats are in `agent-session-domain.db`**, beside `profiles`.
  One chat can go on from agent to agent: `providerHandleChain` lists each
  agent conversation it has been, `pastConversations` those it left, and each
  is a session in that agent's own files.
- **Orca keeps no copy of the transcripts Caprock reads.** Its `ai-vault/session-search.sqlite`
  (schema 6) is a search index over the same agent folders Caprock reads
  (`~/.claude/projects`, `~/.codex/sessions`, OpenCode's store, `~/.gemini`,
  `~/.grok`), not proof of where a session ran, and is not read.

## Attribution: only what the tool proves

- **The agents** count every session they wrote that Caprock did not start.
- **Orca** counts a session its state file names (an open tab's
  `aiVaultTitle.sessionId`, a pane's `providerSession.id`, a live
  `claudeLivePtySessionIds` entry) and a session whose folder is a worktree
  Orca created (`worktreeMeta` entry with `orcaCreatedAt`). Every agent
  conversation of one of its chats counts too, under the chat's name and
  workspace, so a chat that went from Codex to Claude Code shows as both
  sessions, named alike. A chat on another host (`location.executionHostId`)
  or one the user deleted there is not counted. A session named by
  Orca that Caprock does not hold is counted as not read, with why.
- **The Claude and Codex apps** count a session whose transcript head carries
  their marker: Claude Code's `entrypoint: claude-desktop`, Codex's
  `originator` containing `desktop`. Only sessions active in the last 30 days
  are checked (the head of up to 3,000 new files a scan, each read once per
  daemon run); older ones stay under their agent.
- **The Codex app** also counts a thread Codex's own list
  (`state_<n>.sqlite`, `threads.originator`) marks as the app's, whatever its
  age.
- **T3 Code** counts a session its store binds to one of its chats
  (`orchestration_v2_projection_provider_threads.payload_json`
  `$.nativeThreadRef.nativeId`, joined to a thread not deleted). Without its
  v2 store it is detected only, and the card says so.
- **Conductor** is detected, not read: it is closed source, not installed
  here, and no public source gives its store's format, so nothing is guessed.
  Anything its bundled agents saved in their own folders counts under them.
- **cmux** is detected; it is a terminal, and its sessions are the agents'.
- Anything else is not attributed: a session started in a terminal is
  Claude Code's or Codex's, not a guess at which app's terminal it was.

## Still running in the other app

A Claude Code session is marked running when Orca lists it as live, or when
it has not ended and Claude Code wrote to it in the last 10 minutes. The card
says so before Continue, and Continue then opens a copy beside it (`fork`),
the same choice the session page makes ([04-ui.md § Continue, and why not](04-ui.md#continue-and-why-not)):
never two writers on one conversation.

That copy is Claude Code's only. Caprock continues a Codex, OpenCode, Cursor
or Hermes session only while nothing else runs it, because those agents'
forks copy the whole history with its cost, which Caprock would count twice.
Such a session read from the agent's files has no process of Caprock's
behind it (its status only turns *ended* after 24 hours of silence,
`MarkEndedSessions`), so the **process table** decides, never how long it has
been quiet (`internal/otherapps/live.go`, read through `internal/procstat`,
only this user's processes, only command line and working folder):

| Found                                     | Not ended | Ended    |
| ----------------------------------------- | --------- | -------- |
| A process of the agent with the id        | refused   | refused  |
| A process of the agent in its folder      | refused   | refused  |
| A host naming no session (`app-server`)   | refused   | Continue |
| A process whose argv or folder is unread  | refused   | Continue |
| No process of the agent                   | Continue  | Continue |
| No process table (platform or permission) | refused   | Continue |

Nothing found means Continue at once, even a minute after the last write.
The card's own "still running" mark reads the same answer, so the card and
Continue never disagree; without a table it falls back to the 10-minute
rule. Every refusal says why in words, with the app's name (*Still running
in the Codex app …*, *`codex app-server` is running … Caprock cannot tell
which sessions it holds*, *Caprock cannot read the running processes here
…*).

What the check sees, by host:

- **CLI in a terminal, and Orca's panes** (Orca runs the agents' own CLIs
  in its terminals): the agent's process, with `resume <id>` /
  `--session <id>` on its command line when it was resumed, and its working
  folder. Seen on all three OSes through `procstat`
  (`gopsutil`'s command line and working folder).
- **The Codex app, the IDE extensions and T3 Code** drive `codex
  app-server` (T3 Code from its source; the Codex app not seen running
  here), which names no thread and does not run in the session's folder.
  The check cannot tell which threads it holds, so while it runs every
  Codex session not ended is refused, with that reason.
- **OpenCode's server** (`opencode serve`, `web`, `acp`) the same way.
- **Not seen:** a process of another user, one inside a container or VM, or
  on another machine sharing the folder; an agent renamed past recognition.
  A process in the same folder holding a different session is refused all
  the same: the check cannot tell them apart.

## Limits kept

- Read-only outside Caprock's own data. SQLite is opened `mode=ro&immutable=1`,
  which writes not even a `-shm` file beside another tool's database. The
  exception is a database whose `-wal` and `-shm` are both there, as while its
  app runs: its newest rows are only in the `-wal`, which `immutable` skips,
  so it is opened `mode=ro` with a busy timeout, and still no file is made.
- No secret is read into memory as a value or kept: each file is decoded into
  the named fields only. Orca's state file also holds environment values and
  a cookie in its settings, and each pane's launch environment; the decoder
  skips them, and from its databases only the five keys used are queried,
  never `settings`. A chat's record is queried for its handles, name,
  workspace, host and whether it is live, never its launch arguments. Codex's thread list is queried for `id`, `rollout_path`,
  `originator`, `name`, `archived`, `is_pinned`, `cwd`, `title`,
  `updated_at`; its history store for typed text and the agent's answers
  only, never tool output; T3 Code's store for the columns named above.
- Nothing is written into another tool's folder or into `~/.claude`.
- A switch per tool in Settings → Sessions from other apps
  (`other_apps_off`): Orca, the Claude app, Codex's thread list, the Codex
  app, T3 Code, Conductor, cmux. Off, nothing in that tool's folder is read
  and its sessions count under their agent.
- Orca's format changes often: each part of its file is decoded on its own,
  and a part that no longer parses is named on the card, not fatal.

## What is carried over

| Tool       | Chats | Names | Pins | Archive | Grouping  | Open tabs | Continue        |
| ---------- | ----- | ----- | ---- | ------- | --------- | --------- | --------------- |
| Orca       | yes   | yes   | yes  | yes     | workspace | yes       | yes             |
| Codex app  | yes   | yes   | yes  | yes     | no        | n/a       | yes             |
| Codex CLI  | yes   | yes   | yes  | yes     | no        | n/a       | gone: read only |
| T3 Code    | yes   | yes   | yes  | yes     | no        | n/a       | yes             |
| Claude app | yes   | none  | none | none    | no        | n/a       | yes             |
| Conductor  | agent | no    | no   | no      | no        | n/a       | as its agent    |

- **Names** become the session's own name in Caprock, once and only while it
  has none (`other_app_names`, migration 0109): an Orca tab's `customTitle`,
  else its AI Vault title; a Codex thread's `name`; a T3 Code chat's title.
  A name the user clears or changes in Caprock is never put back; a rename in
  the other app follows while Caprock still shows the carried one. The daemon
  carries them 45 seconds after start and every 15 minutes.
- **Pins and archive** have no session counterpart in Caprock (a work session
  is neither pinned nor archived here), so they show where these sessions are
  listed: the card and Settings → Sessions from other apps, pinned first, an
  archived session left off the card's recent list and marked in Settings.
- **A chat of Orca's** gives its `conversationName` to each of its agent
  conversations; only the last is *open*, when a tab shows the chat.
- **Grouping**: Orca's workspaces (`worktreeMeta.displayName`) head the *Open
  in Orca* list, pinned workspaces first and pinned tabs first in each; a
  session's row names its workspace.
- **Open tabs**: *Open what was open in Orca* resumes each session Orca's
  tabs showed, the ordinary way (`POST /v1/spawn` with `resume`), one still
  running in Orca as a copy beside it. Nothing is typed into any of them, so
  no turn runs and nothing is spent by opening.
- **Codex threads whose transcript is gone** are listed in Settings as
  read-only history and read from Codex's `thread_history_<n>.sqlite`; no
  agent can continue them, and the list says so.
- **The Claude app** keeps no names, pins or archive for its Code tab on
  disk: its `claude-code-sessions/` holds only scheduled tasks and
  `git-worktrees.json` only worktree paths (seen, 3.1623.4). Nothing to read.

## Projects

Someone who comes from Orca or the Codex app finds their projects offered on
the first-run card and in Settings → Sessions from other apps: *Add 4
projects from Orca*, each listed with its folder and a box to leave it out.
Nothing is added before the click (`internal/otherapps/projects.go`,
`ProjectsOffer` in `components/OtherApps.tsx`; contract in
[03-contracts.md § Sessions from other apps](03-contracts.md#sessions-from-other-apps)).

- **Added the one way projects are added**: `POST /v1/projects` with `{path}`
  (or `{repos, name}`), as *Add a project* does, then `PATCH` for the other
  app's name, when it differs from the folder's, and Orca's pin. No second
  way to create a project.
- **Names and folders only.** Orca's repositories are decoded for `id`,
  `path`, `displayName`, `kind`, `connectionId`, `executionHostId` and
  `hiddenAt`, its projects for `displayName` and `sourceRepoIds`; their hooks,
  setup scripts, accounts and environment are never decoded. The Codex app's
  `projects` table is queried for `id`, `name`, `position`, its
  `project_roots` for `path`; `metadata` is not read.
- **Not offered again**: a folder that is a Caprock project, listed or
  removed, or a member repository of one. Removing an added project archives
  its row, so it is never offered again (`daemon.projectFolders`). Folders that
  no longer exist are not offered, and a folder both apps list is offered
  once, from Orca.

| Orca                     | Caprock                                          |
| ------------------------ | ------------------------------------------------ |
| Local repository         | a project at its folder (its repository's root)  |
| Project name             | the project's name                               |
| Pinned main workspace    | a pinned project                                 |
| Other workspaces         | none: Caprock lists them as git worktrees        |
| Pinned or archived ones  | none: Caprock has no pin or archive per worktree |
| Hidden repository        | not offered                                      |
| Repository on SSH/remote | not offered                                      |

An Orca project groups one repository's copies on several hosts
(`sourceRepoIds`), not several repositories, so it gives a name, not a
multi-repo project. The Codex app's project with several folders becomes one
project of those repositories (ADR-077). The Codex app keeps no pin or
archive for a project; its order (`position`) is the offer's.

## Not built yet

- **Conductor's store.** Closed source and not installed here; no public
  source documents its schema. With an installed copy: read its store's
  schema (`~/Library/Application Support/com.conductor.app`), find where a
  chat records its agent session id, then attribute and name its chats the
  way T3 Code's are. Estimated a day once the schema is seen.
- **T3 Code with a live chat.** Built from its source and migrations only; a
  run with a live chat would confirm that `nativeThreadRef.nativeId` equals
  the agents' session ids, and whether its desktop build keeps its store
  under `~/.t3` or the `T3 Code (Alpha)` folder.
- **Orca's other hosts.** Only the local profile's tabs are read; Orca's
  `workspaceSessionsByHostId` (SSH and paired hosts) is not.

## Settings worth carrying (not built)

| From    | What                                        | Estimate    |
| ------- | ------------------------------------------- | ----------- |
| Orca    | Per-project setup commands (`orca.yaml`)    | 1 to 2 days |
| Codex   | MCP servers (`config.toml`), names only     | 1 day       |
| T3 Code | Projects and their scripts                  | 1 day       |
| Claude  | MCP servers in `claude_desktop_config.json` | 1 day       |

Each would read names and commands only, never an environment value or a
token, and ask before adding anything to Caprock. Orca's repositories and
projects, its pinned workspaces, and the Codex app's projects are carried
now (§ Projects).
