# Building on Caprock

Caprock is meant to be built on. Another program — a voice assistant, a
dashboard of your own, a team tool, an agent that supervises other agents —
can use four parts of it, each a versioned contract:

1. **The MCP server** (`caprock mcp`): read Caprock's 2nd Brain, sessions,
   prose, cost, CI, loop alerts and the live fleet of agents from any MCP
   client.
2. **The model pricing table** (`pricing/pricing.json`): the per-model
   token prices Caprock itself prices with, sourced and dated.
3. **The relay** (`relay/`): the meeting point for access from anywhere,
   which you can run on your own Cloudflare account or as one binary.
4. **Reusable Go packages** under Apache-2.0: secret redaction, the loop
   detector, the API-error classifier behind auto-continue.

The decision that makes these contracts is
[ADR-116](../.ai/08-decisions.md); the full protocol details are in
[.ai/03-contracts.md](../.ai/03-contracts.md).

## The compatibility promise

It holds for the MCP tools, the pricing table's format and the relay wire:

- **Additions are free.** New tools, new arguments (never required), new
  answer keys, new pricing rows and new optional fields can appear in any
  release. **Ignore what you do not know**: a consumer that rejects an
  unknown key will break on an ordinary release.
- **Nothing is renamed or removed without a deprecation period.** A rename
  is a new name beside the old one. If removing something is ever
  unavoidable, it is first marked deprecated — in the MCP tool's description
  and under *Deprecated* in [CHANGELOG.md](../CHANGELOG.md) — and kept for at
  least **two minor releases and at least 60 days**, whichever is longer.
  Only then is it removed, and the version number below goes up.
- **The version numbers.** MCP: `contract_version` in the server's
  `initialize` answer. Pricing table: the top-level `schema` field. Relay:
  the Noise prologue `caprock-remote-v1` and the proof context
  `caprock-relay-host-v1`, plus `ProtocolVersion` in the handshake payloads.
  Each moves only on a breaking change, never on an addition.
- **Tests hold it.** `internal/mcp/testdata/contract.json` is the MCP
  contract; `TestMCPContract` fails when a tool, argument or answer key in it
  disappears or changes type, and this page's tool reference is generated
  from the same file (`TestIntegrationDocTools`), so the two cannot differ.
  The relay's bytes are pinned by known-answer vectors (below).

Releases are tagged `vX.Y.Z`; the [releases page](https://github.com/dspv/caprock/releases)
and [CHANGELOG.md](../CHANGELOG.md) say what each one changed. Pin a tag
when you vendor or download anything from this repository.

## 1. The MCP server

`caprock mcp` is a read-only [Model Context Protocol](https://modelcontextprotocol.io)
server. Setup for Claude Code, Codex, Claude Desktop and the plugin is in
[docs/mcp.md](mcp.md); this section is for a program of your own.

### Connecting

- **Transport: stdio only.** Start `caprock mcp` as a child process and speak
  newline-delimited JSON-RPC 2.0 on its stdin and stdout (MCP's stdio
  transport). There is no HTTP or SSE form of the MCP server, and it opens no
  port. Caprock itself must be running (`caprock up`, or the desktop app);
  while it is not, every tool answers `isError: true` saying so, and the
  session stays usable.
- **Finding the binary.** `caprock` on the `PATH`, or the desktop app's copy:
  `~/Library/Application Support/caprock/bin/caprock` on macOS (also inside
  `/Applications/Caprock.app/Contents/MacOS`), `~/.config/caprock/bin` on
  Linux, `%APPDATA%\caprock\bin\caprock.exe` on Windows, or
  `$CAPROCK_DATA_DIR/bin` when that is set. The plugin's launcher
  (`plugins/caprock/scripts/caprock-mcp`) is a working example of the search.
- **Methods.** `initialize`, `ping`, `tools/list`, `tools/call`;
  `resources/list` and `prompts/list` answer empty. Protocol versions
  `2025-11-25`, `2025-06-18`, `2025-03-26` and `2024-11-05` are answered as
  asked.
- **The contract version.** The `initialize` answer carries it:

  ```json
  {"serverInfo": {"name": "caprock", "title": "Caprock", "version": "<release>", "contract_version": 1}}
  ```

  Check `contract_version` once per connection. A number higher than the one
  you were written against means a deprecated tool or key was removed; the
  CHANGELOG names which.
- **Answers.** Each `tools/call` result is one `text` content block holding
  compact JSON. Parse it; the keys below are the contract. Lists default to
  10 items and stop at 50, long prose is clipped, and one answer is at most
  48 KiB (cut answers end with `[cut at N bytes: ask for fewer items]`).
  Credentials and payment details are replaced with `[redacted: <kind>]`.
- **Which repository.** Tools about "this repository" use the directory the
  server was started in, unless given `repo`. A program that is not in a
  project should pass `repo` (a path) or `all_repos: true`, and `project`
  for 2nd Brain.
- **Read-only, with four exceptions.** `tell_session` leaves another session
  a message, and types it in when Caprock started that session and it is
  idle; `inbox` marks messages read; `hand_over` asks the user to approve a
  task; `start_teammate` starts an agent on the Team the user set up. No tool
  can stop a session, write a memory or change a setting. The server talks
  only to the local daemon on `127.0.0.1`: `GET`, and `POST` for those four.

A minimal session, one JSON object per line:

```text
→ {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"my-app","version":"1"}}}
← {"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"caprock","contract_version":1,...},...}}
→ {"jsonrpc":"2.0","method":"notifications/initialized"}
→ {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"cost","arguments":{"all_repos":true,"days":7}}}
← {"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"{\"days\":7,\"total\":{\"cost_usd\":...},...}"}]}}
```

Costs are Caprock's own figures at API list prices (what the usage would
cost on the API, not what a Pro or Max plan billed); `cost` names the
pricing table it used.

### The tools

Each tool lists its arguments (all optional unless marked required) and the
answer keys the contract guarantees. `a[]` is a list of objects and
`a[].b` a key in each; `a.b` is a key of the object `a`. Answers may carry
more keys than listed — those may still change; only the listed ones are
promised. `tools/list` gives each tool's full description and JSON Schema.

<!-- mcp-tools:begin — generated from internal/mcp/testdata/contract.json; `go test ./internal/mcp -run TestIntegrationDocTools -update-doc` rewrites it -->

Contract version **1**, 27 tools.

### `ci_status`

CI status.

- **Input:** `repo` (string).
- **Output:** free-form; no key is part of the contract yet.

### `cost`

Cost and tokens.

- **Input:** `all_repos` (boolean), `days` (integer), `repo` (string), `whole_team` (boolean).
- **Output:** `days`, `project`, `total`, `total.cost_usd`, `total.tokens`, `by_day`, `by_day[].day`, `by_day[].cost_usd`, `by_day[].tokens`, `by_model`, `by_model[].model`, `by_model[].cost_usd`, `by_model[].tokens`, `note`, `pricing_version`, `partial`.

### `current_decisions`

Current decisions.

- **Input:** `limit` (integer), `project` (string).
- **Output:** `project`, `decisions`, `decisions[].id`, `decisions[].kind`, `decisions[].title`, `decisions[].created_at`.

### `fleet`

Every live agent.

- **Input:** `detail` (string), `project` (string).
- **Output:** `generated_at`, `headline`, `headline.live`, `headline.working`, `headline.waiting_you`, `headline.stuck`, `headline.sessions_today`, `headline.cost_today_usd`, `needs_you`, `needs_you[].kind`, `needs_you[].session_id`, `needs_you[].project`, `needs_you[].title`, `needs_you[].since`, `needs_you[].controllable`, `agents`, `agents[].session_id`, `agents[].project`, `agents[].agent`, `agents[].title`, `agents[].state`, `agents[].now`, `agents[].waits_on_you`, `agents[].stuck`, `agents[].controllable`, `projects`, `projects[].name`, `projects[].live`, `projects[].waiting`.

### `get_memory`

Read one memory.

- **Input:** `id` (integer, required).
- **Output:** `memory`, `memory.id`, `memory.kind`, `memory.title`, `memory.summary`, `links`, `links[].relation`, `links[].id`, `links[].kind`, `links[].title`.

### `hand_over`

Ask the user to hand a session a task.

- **Input:** `task` (string, required), `to` (string, required), `why` (string).
- **Output:** `id`, `status`, `approved_by_owner`, `to`, `to_name`, `task`, `task_sha256`.

### `hand_over_status`

What became of a hand-over.

- **Input:** `id` (integer, required).
- **Output:** `id`, `status`, `approved_by_owner`, `from`, `to`, `asked_by_this_session`, `progress`.

### `inbox`

Messages left for this session.

- **Input:** none.
- **Output:** `session_id`, `messages`.

### `limits`

Plan limits.

- **Input:** none.
- **Output:** `note`.

### `loop_alerts`

Loop alerts.

- **Input:** none.
- **Output:** `alerts`, `running_sessions`, `alerts[].session_id`, `alerts[].loop`, `alerts[].loop.tool`, `alerts[].loop.count`.

### `memory_topics`

2nd Brain topics.

- **Input:** `project` (string).
- **Output:** `memories`, `topics`, `topics[].title`, `topics[].memories`, `projects`, `projects[].project`, `projects[].count`.

### `module_doc`

Read a module's document.

- **Input:** `collection` (string), `id` (string), `module` (string).
- **Output:** `module`, `collection`, `id`, `created_at`, `updated_at`, `data`.

### `module_docs`

A module's published documents.

- **Input:** `collection` (string), `limit` (integer), `module` (string).
- **Output:** `modules`, `modules[].id`, `modules[].name`, `modules[].about`, `modules[].collections`, `note`.

### `neighbours`

Sessions in this repository.

- **Input:** `query` (string), `scope` (string).
- **Output:** `on`, `session_id`, `checkout`, `neighbours`, `notes`.

### `next_session_handoff`

What the next session gets.

- **Input:** `repo` (string).
- **Output:** `project`, `current_decisions`, `memories`, `max_memories`.

### `omi_conversation`

Read an Omi conversation.

- **Input:** `cursor` (string), `id` (integer, required), `transcript` (boolean).
- **Output:** `title`, `summary`, `category`, `started_at`, `finished_at`, `omi_note`, `transcript`, `next_cursor`.

### `project_state`

One project's state.

- **Input:** `detail` (string), `project` (string), `repo` (string).
- **Output:** `project`, `repo`, `decisions`, `decisions[].id`, `decisions[].title`, `decisions[].created_at`, `open_questions`, `live_sessions`, `live_sessions[].session_id`, `live_sessions[].state`, `needs_you`, `newest_passage`, `newest_passage.session_id`, `newest_passage.at`, `newest_passage.text`, `ci`.

### `recent_sessions`

Recent sessions.

- **Input:** `all_repos` (boolean), `limit` (integer), `repo` (string).
- **Output:** `repo`, `project`, `sessions`, `sessions[].id`, `sessions[].status`, `sessions[].title`, `sessions[].cost_usd`, `sessions[].tokens`, `sessions[].turns`, `sessions[].tool_calls`, `sessions[].files_touched`.

### `search_memories`

Search 2nd Brain.

- **Input:** `limit` (integer), `project` (string), `query` (string).
- **Output:** `total`, `returned`, `memories`, `term_matches`, `term_matches[].term`, `term_matches[].exact`, `term_matches[].close`, `memories[].id`, `memories[].kind`, `memories[].title`, `memories[].summary`, `memories[].project`, `memories[].session_id`, `memories[].created_at`, `memories[].topics`, `memories[].match`, `memories[].matched_words`.

### `search_prose`

Search what agents wrote.

- **Input:** `limit` (integer), `query` (string, required).
- **Output:** `notes`, `notes[].session_id`, `notes[].at`, `notes[].text`.

### `session_plan`

A session's task list.

- **Input:** `session_id` (string, required).
- **Output:** `session_id`, `items`, `done`, `total`, `current`, `updated_at`.

### `session_prose`

What a session wrote.

- **Input:** `limit` (integer), `session_id` (string, required).
- **Output:** `session_id`, `notes`, `notes[].session_id`, `notes[].at`, `notes[].text`.

### `session_summary`

What a session did.

- **Input:** `session_id` (string, required).
- **Output:** `session`, `session.id`, `session.status`, `files`, `pull_requests`.

### `start_teammate`

Start a teammate for its part.

- **Input:** `agent` (string, required), `task` (string, required).
- **Output:** `session_id`, `agent`, `name`, `note`.

### `tell_session`

Message a session on this computer.

- **Input:** `message` (string, required), `to` (string, required).
- **Output:** `sent`.

### `verify_assignment`

Check an assignment's hand-over.

- **Input:** `id` (integer, required).
- **Output:** `id`, `status`, `approved_by_owner`.

### `whoami`

Which session am I.

- **Input:** none.
- **Output:** `session_id`, `matched_by`, `project`, `repo`, `cwd`, `agent`, `title`, `status`, `branch`, `started_by_caprock`, `controllable`, `caprock_offers`.

<!-- mcp-tools:end -->

## 2. The pricing table

`pricing/pricing.json` is the table Caprock prices every turn with: one row
per model, read from each vendor's own pricing page, with the source and the
date in the file's `notes`. A daily job (`scripts/pricing-watch.py`,
`.github/workflows/pricing-watch.yml`) compares it with the vendors' pages
and opens an issue when they differ, with the change prepared on a branch
(`scripts/pricing-propose.py`); a person checks it against the pages and
merges it.

### Getting it

Pin a release tag, so a price change reaches you when you choose:

```text
https://raw.githubusercontent.com/dspv/caprock/vX.Y.Z/pricing/pricing.json
```

`master` instead of a tag gets edits before they are released. Every
release tag carries the table its binaries were built with. Go programs can
import `github.com/dspv/caprock/pricing` (the raw bytes, `pricing.JSON`) and
`github.com/dspv/caprock/internal/cost` is the reference reader — but
`internal/` packages cannot be imported from another module, so vendor the
file or the reader (see § 4).

### Fields

Top level:

- **`schema`** (integer): the file's format version. A file without it is
  schema 1. Refuse a schema higher than the one you were written for; never
  refuse unknown fields.
- **`version`** (string, `YYYY-MM-DD.N`): the table's version, the
  `pricing_version` Caprock reports beside every cost. It changes with every
  edit — a row, a note, a correction — and only goes up.
- **`source`**, **`fetched_at`**: the main page read, and when.
- **`currency`**: `USD`. **`unit`**: `per_million_tokens` — every price
  below is US dollars per one million tokens.
- **`notes`** (strings): per version, what changed and where each figure
  was read, newest first. For people; do not parse.
- **`corrections`** (list of `{model, from?, reason}`): turns an earlier
  version priced *wrongly* (as opposed to a price that changed). `model` is a
  prefix of a model id, `from` a UTC day `YYYY-MM-DD` (absent = all turns).
  Caprock reprices those stored turns once per table version; a consumer
  that stores its own costs may do the same, or ignore the list.
- **`models`** (list of rows), below.

Each row in `models`:

- **`id`**: the model id as agents report it (`claude-opus-5`,
  `gpt-6-sol`). **`display`**: a human name.
- **`input`**, **`output`**: price of fresh input and of output tokens.
- **`cache_read`**: price of input read from the prompt cache.
- **`cache_write_5m`**, **`cache_write_1h`**: price of writing to the prompt
  cache with a 5-minute or a 1-hour lifetime. A vendor with one write price
  has it in both; the notes say which lifetime a vendor actually has.
- **`context_window`**: the model's context window in tokens; `0` when the
  vendor does not state one.
- **`until`** (optional, `YYYY-MM-DD`, UTC, inclusive): the last day this
  row's prices applied. A model can have several rows, oldest first; the
  current one has no `until`. Price a turn by the row in force on the
  turn's own date — never restate history at today's price.
- **`tiers`** (optional list, lowest threshold first): prices for a larger
  prompt, each `{above_prompt_tokens, input, cache_write_5m, cache_write_1h,
  cache_read, output}`. When a request's prompt (fresh input + cache reads +
  cache writes) is **more than** `above_prompt_tokens`, the whole request is
  billed at that tier's prices; every column is given, none inherited.

**Matching an id.** A row prices an id that is the row's `id`, or the `id`
followed by a suffix naming the same model: a dated snapshot `-YYYYMMDD`
(optionally followed by a Bedrock `-v1:0`), a Bedrock version `-vN` or
`-vN:N`, a bracket such as `[1m]`, or `:` and anything after it. The longest
matching `id` wins. Anything else is a different model: report it as
unpriced, never as free and never as a nearby model's price. Caprock first lower-cases the id and
strips what a gateway adds (Bedrock's `us.anthropic.`, Vertex's `@date`,
a vendor before a `/` such as `openai/`), and prices ids ending in `-free` or `:free` at zero;
`normalizeModel` and `matchesID` in `internal/cost/cost.go` are the
reference.

**Cost of one request** = (input × `input` + cache reads × `cache_read` +
5-minute cache writes × `cache_write_5m` + 1-hour cache writes ×
`cache_write_1h` + output × `output`) / 1,000,000, with the tier chosen by
the prompt size.

`pricing/actions.json` is the same kind of table for GitHub-hosted Actions
runner minutes (`unit: per_minute`), under the same promise.

## 3. The relay

Access from anywhere ([ADR-058](../.ai/08-decisions.md)) works through a
relay: a Caprock machine dials out to it and waits, a phone (or another
Caprock) dials the same relay naming that machine, and the relay splices
the two. Everything it carries is end-to-end encrypted between them; it
cannot read or alter a byte and stores nothing.

**It is self-hostable as it is.** Two implementations speak the same wire:

- **Cloudflare Worker** (`relay/`): one Durable Object per machine, on the
  Workers Free plan. `npx wrangler deploy --env selfhost` deploys it to your
  own account with no hostname or account id of Caprock's in it.
- **One binary**: `caprock remote relay --addr 127.0.0.1:8787`, behind TLS
  (Caddy, a load balancer) on any server.

Point a Caprock at yours with `caprock remote on --relay wss://your-relay`
(remembered across restarts; the phone learns the relay from the pairing
link). [relay/README.md](../relay/README.md) has the deploy steps, the
configuration, the protocol — framing, the machine's proof of its id, the
Noise handshake, what the relay sees — and the known-answer vectors another
implementation checks itself against:
[`testdata/remote/relay-vector.json`](../testdata/remote/relay-vector.json)
and [`testdata/remote/noise-vector.json`](../testdata/remote/noise-vector.json).

## 4. Reusable pieces

Caprock is Apache-2.0. These packages have few dependencies and can be
copied into another codebase. Go's `internal/` rule means you **vendor**
them (copy the files) rather than import them. When you do: keep the
Apache-2.0 licence text ([LICENSE](../LICENSE)) with the copy, keep each
file's content attributable to Caprock (a line saying where it came from and
from which tag), and mark the files you changed — Apache-2.0 § 4. Caprock
ships no `NOTICE` file today; if a future tag has one, carry it along.

- **Secret redaction — [`internal/redact`](../internal/redact/redact.go).**
  Standard library only. `redact.Text(s)` replaces API keys (Anthropic,
  OpenAI, GitHub, Slack, AWS, Google, Stripe, Telegram), JWTs, bearer
  values, private keys, Luhn-valid card numbers, valid IBANs and labelled
  passwords or account numbers with `[redacted: <kind>]`, and counts what it
  replaced. Copy `redact.go` and `redact_test.go` together.
- **Loop detector — [`internal/loop`](../internal/loop/loop.go).** Flags a
  session that makes K similar tool calls within T minutes, one alert per
  episode, with input normalisation that ignores what differs between
  otherwise identical calls. It imports two small Caprock packages,
  `internal/event` (the event type) and `internal/toolcmd` (shell command
  parsing): vendor them with it, or replace the event type with your own.
- **API-error classifier behind auto-continue —
  [`internal/ingest/apierror.go`](../internal/ingest/apierror.go).** Reads
  the synthetic line Claude Code writes when its own retries of an API call
  are spent, and says whether typing "continue" can get past it (overloaded,
  5xx, network, timeout) or not (usage limit, sign-in, billing, other 4xx).
  It returns `store.APIError`, a plain struct you can copy. The watcher that
  acts on it, [`internal/daemon/apiresume.go`](../internal/daemon/apiresume.go)
  (one minute, five, fifteen; three tries per incident; the user's own input
  hands the session back), is bound to Caprock's daemon — read it as the
  reference for the schedule rather than vendor it.

Questions or a change you need in a contract: open an issue on
[github.com/dspv/caprock](https://github.com/dspv/caprock/issues).
