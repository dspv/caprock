# The Caprock record — export schema

Six coding agents write their history in six formats. None of them
promises a stable format, and each changes with the agent's releases. Caprock reads all of them and
stores one record with one set of columns, whichever agent wrote the source.
`caprock export` writes that record out:

```bash
caprock export --since 30d > events.tsv               # every turn and tool call, 30 days
caprock export sessions --format csv --out s.csv      # one row per session
caprock export --agent codex --format jsonl --payload # with the raw source payload
```

It reads the database read-only, so it works with the daemon stopped, and it
never writes. Formats are `tsv` (the default), `csv` and `jsonl`.

The export holds what this computer's Caprock holds, not a linked computer's
sessions. After `export sessions` to a file or a pipe, one line on the terminal
says so and links to Caprock for Teams; it is never in the data, and never shown
with `--agent` or on a computer in a Teams server.

## Where the rows come from

| Agent        | `agent`       | `source`             | Read from                                                                                    |
| ------------ | ------------- | -------------------- | -------------------------------------------------------------------------------------------- |
| Claude Code  | `claude`      | `hook`, `transcript` | Hooks via the shim, and `~/.claude/projects/**/*.jsonl`                                      |
| Codex        | `codex`       | `codex`              | `$CODEX_HOME/{sessions,archived_sessions}` rollouts (`~/.codex`)                             |
| OpenCode     | `opencode`    | `opencode`           | OpenCode's own SQLite database, read-only                                                    |
| Gemini CLI   | `gemini`      | `gemini`             | The telemetry file Caprock asks Gemini to write when it starts it                            |
| DeepSeek     | `deepseek`    | `deepseek`           | `<dsh-home>/sessions/**/session*.jsonl.zstd`                                                 |
| Antigravity  | `antigravity` | `antigravity`        | `brain/<id>/.system_generated/logs/` transcripts under `~/.gemini` and Orca's `agy-sessions` |
| Hermes Agent | `hermes`      | `hermes`             | Hermes's own SQLite database (`~/.hermes/state.db`), read-only                               |
| Cursor       | `cursor`      | `cursor`             | Cursor's `state.vscdb`, read-only; `cursor-agent` through Cursor's hooks                     |

A Claude Code session is seen twice, live through hooks and again in its
transcript. The two planes share dedupe keys, so a turn or tool call is one row
whichever arrived first.

## `events` — one row per turn, tool call or lifecycle event

| Column           | Type    | Meaning                                                                                  |
| ---------------- | ------- | ---------------------------------------------------------------------------------------- |
| `ts`             | time    | When it happened, RFC 3339 UTC with milliseconds                                         |
| `session_id`     | text    | The agent's own session id                                                               |
| `agent`          | text    | `claude`, `codex`, `opencode`, `gemini`, `deepseek`, `antigravity`, `hermes` or `cursor` |
| `subagent_id`    | text    | Set on a subagent's events; empty for the main agent                                     |
| `source`         | text    | Which reader produced the row (table above)                                              |
| `kind`           | text    | See the kinds below                                                                      |
| `tool`           | text    | For `tool.*`: `Bash`, `Edit`, `Read`, `mcp__…`                                           |
| `model`          | text    | The model that answered, as the agent named it                                           |
| `tokens_in`      | integer | Fresh input tokens on an assistant turn                                                  |
| `tokens_out`     | integer | Output tokens                                                                            |
| `cache_read`     | integer | Input tokens read from the prompt cache                                                  |
| `cache_write`    | integer | Tokens written to the cache, both lifetimes                                              |
| `cache_write_1h` | integer | The part of `cache_write` with a 1-hour lifetime                                         |
| `cost_usd`       | real    | The turn at list price; OpenCode's own figure for OpenCode                               |
| `tool_bytes`     | integer | Size of what a tool call returned (on `tool.post`)                                       |
| `touch_dir`      | text    | Directory of the file a tool touched, slash-separated                                    |
| `project`        | text    | The session's project name                                                               |
| `repo_root`      | text    | The session's repository root                                                            |
| `msg_id`         | text    | The provider's message id on an assistant turn                                           |
| `payload`        | JSON    | Only with `--payload`, jsonl only: the raw source record                                 |

Kinds:

- **`turn.user`, `turn.assistant`** — a prompt and a reply. Tokens and cost sit
  on `turn.assistant`.
- **`tool.pre`, `tool.post`** — a tool call and its result.
- **`agent.spawn`, `agent.stop`** — a session or subagent starting and
  finishing a turn.
- **`session.end`** — the agent process exited.
- **`context.compact`, `context.clear`, `session.continue`** — compaction
  starting, `/clear`, and a `SessionEnd` that left the session running.
- **`context.compacted`** — a compaction that finished, from the transcript's
  `compact_boundary` line; `payload.pre_tokens` is the context before it and
  `payload.post_tokens`, when Claude Code wrote one, the context after.
- **`task.*`, `approval.requested`, `throttle`** — Caprock's own task runner
  and rate-limit observations.

Rules that hold for every row:

- **Cost is at list price, and `source` says who priced it.** Claude Code,
  Codex, Gemini and DeepSeek report tokens and no cost, so Caprock prices them
  from `pricing/pricing.json`. OpenCode and Hermes Agent report their own
  cost, and that figure is carried through unchanged — pricing the same tokens
  a second way would give one session two totals. A Hermes row that carries
  usage says in `payload.cost_basis` whether the figure is the provider's
  (`actual`), Hermes's `estimated` one, `included` in a subscription, or
  `unknown`; Hermes keeps usage per session, so it arrives on the newest reply
  or on a row marked `payload.usage_only`, and `payload.background` marks a
  cron or gateway run. A flat-plan user pays the plan, not this figure; it is
  what the work is worth at list price.
- **Empty means unknown, not zero.** A missing token count is an empty cell in
  TSV and CSV and `null` in jsonl.
- **What an agent wrote is `payload.text` on `turn.assistant`**, for Claude
  Code, OpenCode, DeepSeek Harness and Hermes Agent alike: visible prose only, never the
  model's reasoning, at most 16000 characters. A subagent's turn carries
  `payload.sidechain: true`.
- **Hidden product machinery is left out.** Codex's automatic review turns
  (`codex-auto-review`) are not work a person started and are not exported.

## `sessions` — one row per session

| Column           | Type    | Meaning                                                  |
| ---------------- | ------- | -------------------------------------------------------- |
| `session_id`     | text    | The agent's own session id                               |
| `agent`          | text    | As in `events`                                           |
| `model`          | text    | The last model the session used                          |
| `project`        | text    | Project name                                             |
| `repo_root`      | text    | Repository root, when the session ran inside one         |
| `repo_path`      | text    | Path of the working directory inside the repository      |
| `cwd`            | text    | Working directory                                        |
| `git_branch`     | text    | Branch at the start                                      |
| `worktree`       | text    | Worktree path, when the session ran in one               |
| `started_at`     | time    | First event                                              |
| `last_event_at`  | time    | Last event of any kind                                   |
| `worked_at`      | time    | Last prompt, reply or tool call; empty if never measured |
| `status`         | text    | `active`, `idle` or `ended`                              |
| `title`          | text    | The short description shown on the session card          |
| `parent_session` | text    | The session this one continues, when that is a fact      |
| `owned`          | integer | 1 if Caprock started the session                         |
| `agent_version`  | text    | The agent's version string                               |

`--since` filters sessions by `last_event_at`; `--agent` by `agent`.

## Formats

- **TSV** — a header row, then one row per line. A tab, newline, carriage
  return or backslash inside a value is written `\t`, `\n`, `\r`, `\\`, so a
  line is always a row for `cut`, `awk` and any loader.
- **CSV** — RFC 4180 quoting via Go's `encoding/csv`.
- **jsonl** — one object per line, keys in column order; `payload`, when asked
  for, is embedded as JSON rather than as a string.

## What is not exported, and why

- **The payload, by default.** It is the prose: prompts, replies, tool output.
  It is yours and it is on your disk; it is still not something to put in a
  spreadsheet by accident. `--payload` adds it, as jsonl only.
- **Rollup tables.** `session_stats`, `daily_stats` and the rest are sums of
  these rows; sum them yourself and the totals reconcile. `tool_fields` holds
  what the Tools screen reads from each tool call, derived from its payload.

## Querying `caprock.db` directly

`caprock export` is the stable way to read the record. To query the database
itself — `caprock.db` in the data directory, readable while the daemon runs —
open it read-only with any SQLite client. There an event names its session by
`sid`, the integer key of `sessions`, so the session's id is a join away:

```sql
SELECT s.session_id, e.ts, e.kind, e.tool, e.cost_usd
FROM events e JOIN sessions s USING (sid)
WHERE s.session_id = ?
ORDER BY e.ts, e.id;
```

Over many events, group by `e.sid` first and join `sessions` to the groups:
the join then runs once per session instead of once per event.

With **Compress tool output** on (Status → Storage, off unless turned on),
the `payload` of a `tool.pre` or `tool.post` row older than a day may be
stored compressed: a BLOB instead of JSON text. The daemon compresses them in
the background, a few hundred at a time, whenever its writes pause. `typeof(payload) = 'blob'`
finds those rows, and `substr(payload, 6)` is a standard zstd frame with no
dictionary, which `zstd -d` reads. To SQLite's JSON functions such a value
is a JSON string with no fields, so `json_extract(payload, '$.tool_input')`
on it is `NULL`. Prompts, replies and every other kind are always plain
JSON. `caprock export --payload` writes every payload as plain JSON, however
it is stored.

For a few minutes after the upgrade to this layout, `events` holds the newest
events only: the rest wait in `events_legacy`, in the old layout, and move
over in the background. `caprock status` shows how far it has come.

## Imported Obsidian sources

Migration 0062 adds kind `note` and `vault_id` to `brain_nodes`, preserving
existing nodes and edges. `brain_vaults` records selected folders and sharing
consent; `brain_vault_notes` maps each source file to a node and keeps its
own excerpt and metadata; `brain_vault_edges` records which graph links each
import owns. Notes are separate from agent-session memories and create no
session, event or cost records. The full schema and ownership rules live in
[the Obsidian contract](../.ai/03-contracts.md#obsidian-vaults-ddl-migration-0062).

## Memories brought into prompts

Migration 0098 adds `brain_injections`: one row per prompt that 2nd Brain
added memories to — the session, the time, the kind (`prompt`), the memory
ids and the names that brought them (both JSON arrays), the length of the
added text and how long the answer took. See
[the prompt recall contract](../.ai/03-contracts.md#prompt-recall-ddl-migration-0098).

## Names 2nd Brain knows

Migration 0099 adds `brain_nodes.entity_type` — `person`, `product`,
`company`, `project` or `service` on an entity the extraction named, `''`
otherwise; such an entity's `keywords` are its other names — and the edge
kind `mentions`, from a memory to a named entity it names. See
[the entities contract](../.ai/03-contracts.md#2nd-brain-entities-ddl-migration-0099).

## Whether agents used what was brought, and the names backfill

Migration 0100 adds `used`, `used_signal` and `used_ids` to
`brain_injections` — `NULL` until the turn an injection went into is
judged, then whether the agent used one of its memories, how, and which —
and the kind `handoff` for a new session's handoff memories. It records in
`meta.brain_names_upto` how far the names backfill reaches. See
[the contract](../.ai/03-contracts.md#2nd-brain-use-and-names-ddl-migration-0100).

## Copies of 2nd Brain in a vault

Migration 0101 adds `brain_exports`: one row per folder the user asked
Caprock to keep a Markdown copy of 2nd Brain in — the folder, the subfolder
Caprock owns inside it, whether the copy is on and includes personal
memories, when it was last written, how many memory files it holds, the files
it left alone and the last error. The files themselves are not listed; each
carries its own marker. See
[the contract](../.ai/03-contracts.md#2nd-brain-copies-ddl-migration-0101).

## One 2nd Brain across computers

Migration 0102 adds `brain_nodes.uid` — a node's id on every computer — and
`brain_nodes.origin`, the 2nd Brain id of the computer a memory came from
(`''` for this one), and keeps this brain's own id in `meta.brain_sync_id`.
`brain_changes`, kept by triggers on `brain_nodes` and `brain_edges`, holds
each live node's newest change and one row per deleted memory;
`brain_sync_peers` records, per other brain, how far its changes have been
taken in, when it was last heard and how many memories came from it. See
[the contract](../.ai/03-contracts.md#2nd-brain-across-computers-ddl-migration-0102).

## Compatibility

The column sets are a contract. A new column is added at the end of a table; a
column is never renamed, removed or moved. Changes are listed in
[`CHANGELOG.md`](../CHANGELOG.md).
