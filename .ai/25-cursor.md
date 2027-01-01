# Cursor support

Caprock observes Cursor — the editor's Agent and Composer chats and the
`cursor-agent` CLI's — on the same screens as every other agent, carries
Cursor's own cost by model, starts and continues `cursor-agent` sessions, and
estimates how much Cursor sends on each request beyond what the person typed
([ADR-095](08-decisions.md)). Code: `internal/cursor` (reader, hooks,
installer), `internal/agents/cursor.go` (launch), `internal/agentcat/cursor.go`
(picker), `internal/store/cursor.go` (cost and overhead queries),
`internal/modelclass/family.go`, `ui/src/components/CursorSpend.tsx` and
`CursorOverhead.tsx`. Contracts: [03-contracts.md](03-contracts.md) § Cursor
and the Cursor ingest under § HTTP API.

## Why

The owner's ask (2026-11-16, translated): people who work in Cursor should be
able to use Caprock instead, with every model Cursor offers counted, and — if
it can be caught — the size of the prompt Cursor adds on its own, because
Claude on Cursor felt slower and hungrier for tokens than Claude Code.

## What Cursor gives us

Read on the owner's machine on 2026-11-16 (Cursor 2.3.41, `cursor-agent`
2025.09.12-4852336), read-only, the database opened `immutable=1`.

- **The editor's global database**, `<user dir>/globalStorage/state.vscdb`,
  6.6 GB on the owner's machine. The `cursorDiskKV` table holds:
  - `composerData:<chat id>` — one row per chat: `name`,
    `modelConfig.modelName` and `maxMode`, `unifiedMode` (agent, chat, plan),
    `status`, `createdAt` / `lastUpdatedAt` (ms),
    `fullConversationHeadersOnly` (the ordered message ids and types),
    `usageData` (`{<model>: {costInCents, amount}}`, Cursor's cost and request
    count per model — present on 22 of 58 chats with messages),
    `contextTokensUsed` / `contextTokenLimit` (Cursor's latest reading of
    the chat's context window) and `contextUsagePercent` (the same as a
    share). Chats from Cursor's November 2025 builds (composer-1 and Auto,
    10 of the owner's 58 chats with messages on 2026-11-18, all of his
    newest) keep only `contextUsagePercent`.
  - `bubbleId:<chat id>:<message id>` — one row per message: `type` (1 user,
    2 assistant), `text`, `thinking.text`, `modelInfo.modelName`,
    `tokenCount {inputTokens, outputTokens}` (only on the last reply of a
    turn, and it is that one request's size, not the turn's sum),
    `contextWindowStatusAtCreation {tokensUsed, tokenLimit,
    percentageRemaining, percentageRemainingFloat}` on a prompt (3,002 of
    3,956 prompts on 2026-11-17); a composer-1 or Auto prompt of the
    November 2025 builds keeps only the two percentages,
    `toolFormerData {name, rawArgs, result, status, error, userDecision,
    toolCallId, modelCallId}` — `result` is JSON text (`{output, exitCodeV2,
    rejected, outputRaw, …}` for a terminal command), `error` JSON text with
    `modelVisibleErrorMessage` — `lastTerminalCwd`, `createdAt`.
  - `ItemTable` holds the sign-in (`cursorAuth/accessToken`) among other
    settings. It is never read.
- **The newer layout**, read on 2026-12-26 from version 3.36.4, the Mac app
  renamed Grok Build on 2026-11-30 (`Grok Build.app`; its data folder is still
  `Cursor`, and `~/.cursor` too). Older chats keep the layout above; both are
  read.
  - A chat's `fullConversationHeadersOnly` is empty and `headerLog
    {chunkSize, chunkCount, count, generation}` stands in: the same entries
    are in `composerConvHeaders:<chat id>:<nnnnnn>` rows, arrays of up to
    `chunkSize` (256), numbered from 0. Rows from `chunkCount` up are left
    over from a rewrite and are not the chat's.
  - A reply's message id is its prompt's with `/s:<n>` after it, so a
    `bubbleId:` key holds a colon inside the id.
  - The one real chat read (grok-4.7, 2026-12-26) had an empty `usageData` and
    zero `tokenCount` on every message, so it has no tokens and no cost;
    `contextTokensUsed` / `contextTokenLimit` were there.
  - The global database has a `composerHeaders` table, a row a chat, with
    `workspaceId` (the `workspaceStorage` folder's name) and, in its JSON
    `value`, `workspaceIdentifier.uri`. A window's own `composer.composerData`
    no longer lists its chats.
- **Per-window databases**, `workspaceStorage/<hash>/state.vscdb`, whose
  `composer.composerData` lists a window's chats, with `workspace.json`
  naming the folder. Only about 7 of 193 chats on the owner's machine were
  listed there, so the folder usually comes from `lastTerminalCwd` (42 of 55
  chats) or from the first absolute path a tool touched (45 of 55).
- **The CLI's chats**, `<config dir>/chats/<md5 of the folder>/<chat
  id>/store.db` (config dir: `$CURSOR_CONFIG_DIR`, else
  `$XDG_CONFIG_HOME/cursor`, else `~/.cursor`). Its `meta` row (hex of JSON:
  `agentId`, `name`, `createdAt`, `mode`, `lastUsedModel`) is read to list
  models and to tell whether a chat can be resumed; its `blobs` are
  content-addressed protobuf and are not read. The owner has no CLI chats.
- **Hooks**, `~/.cursor/hooks.json` (`{"version": 1, "hooks": {<event>:
  [{command, timeout}]}}`), documented at cursor.com/docs (read 2026-11-16).
  Every event has `conversation_id`, `generation_id`, `model`,
  `hook_event_name`, `cursor_version`, `workspace_roots`. None carries tokens.

## How it maps

- **Editor chats** are read every 10 s, skipped when the database and its WAL
  are unchanged. Messages become `turn.user`, `turn.assistant` and `tool.pre`
  with keys under `cu-`; Cursor's tool names map to Claude Code's (`run_terminal_cmd`
  → `Bash`, `edit_file` → `Edit`, …) so the loop detector, Files and the
  timeline read them as they read any session. A restart re-reads only chats
  updated after the session's last event: about 3 s on the owner's database,
  against 21 s for the first pass.
- **The model a turn ran on** is the prompt's `modelInfo.modelName`; when
  the prompt names none (2,672 of 3,956 prompts on 2026-11-17) or names
  Auto (`default`), it is the one model `usageData` billed the chat for.
  When the bill names several, the turn's model is empty
  (`model_source: "unknown"`): which of them ran it is recorded nowhere.
  Only a chat with no bill falls back to the model picked in it now
  (`modelConfig`, `model_source: "picker"`). The picker is never taken over
  the bill: in 11 of the owner's 22 priced chats it named a model the bill
  did not, and in 4 it said `claude-4-sonnet` while every request was
  billed to `claude-4.1-opus-thinking`. Every row of a turn — prompt, reply,
  tool call, result — carries that model; the session is named by its
  newest turn's, else by the model it was billed most for.
- **The Context meter** reads Cursor's own measure: each prompt carries its
  `contextWindowStatusAtCreation` as `context_tokens` / `context_window` and
  as a share, `context_pct`, and the chat's last finished reply carries the
  composer's latest `contextTokensUsed` / `contextTokenLimit` and
  `contextUsagePercent`. The meter shows the newest of them (a 1M window in
  max mode, 176k or 200k otherwise) and never the turn's tokens, which are
  reconciled totals, not one request's size. A chat with no reading says
  "no context reading yet". No next-call price is shown for it: that is
  the table's arithmetic, and Cursor bills its own way.
- **A share alone.** Cursor's November 2025 builds stopped writing the
  tokens: a composer-1 or Auto prompt keeps `percentageRemaining` and
  `percentageRemainingFloat`, the composer `contextUsagePercent`, and
  nothing says how big the window was. Caprock read only the tokens, so
  every chat the owner had worked in since showed "no context reading yet"
  (10 of 10 composer-1 chats on 2026-11-18), and a chat that moved from
  Claude to Auto kept its last Claude prompt's 28.7% while Cursor said
  42.6%. The share is now the reading (`context_pct`, 100 minus
  `percentageRemainingFloat` on a prompt, `contextUsagePercent` on the last
  reply); the meter shows it with "Cursor doesn't save this chat's context
  in tokens on this computer" where the sizes go. No token count is made from the
  pricing table's window: the window Cursor measured against is not
  recorded, and it is not always the table's (Cursor gives Claude 176k or
  200k where the table has 1M).
- **The last reply's reading arrives late.** A live chat's newest reply is
  stored while Cursor is still writing it, before the composer has a
  reading, and a stored row is never recorded twice; the reading is set on
  that row when Cursor stops (`Ingester.latestReading`) and moved when it
  measures again, so the meter does not stay on the prompt's reading,
  taken before the turn ran. A turn that ends on a tool call, or on a
  prompt and reply with no words (not stored), puts it on the newest stored
  reply instead. Read from the owner's database into a throwaway store
  (2026-11-18), each of his 11 newest chats — 10 composer-1, one Auto —
  shows exactly Cursor's `contextUsagePercent`. Chats stored before the share was read are
  read once more for it on the first start that has it (meta
  `cursor_context_pct_repaired`).
- **Tool results** are `tool.post` rows (`cu-post:<message>`) in Claude
  Code's shape: `tool_use_id` (Cursor's `toolCallId`, also on the call),
  `tool_input`, `tool_response` — `{stdout: output}` for a terminal command,
  Cursor's result object otherwise, without the terminal's raw copy — and
  `is_error`. A call failed when Cursor's status is `error` (its message is
  the response), when the person rejected it (`rejected: true`), or when a
  terminal command exited non-zero (`exit_code`), as Claude Code marks a
  failed Bash. A cancelled call is `interrupted`; a running one gets its
  result on the pass after it finishes. So a Cursor chat's timeline shows
  outcomes and failures, loop alerts and tool sizes count them, and the
  pull-request readers find a `gh pr create` URL in the output and the
  branch a `git push` sent (`gitremote.PushFromOutput` reads git's `To
  <remote>` block when no `gitOperation` is recorded) — so `session_prs`,
  `session_branches` and the PR and CI cells fill as for Claude Code.
- **Chats stored before** the turn model, readings and results are read
  again once, on the first start that has them (meta
  `cursor_parity_repaired`): each stored
  row's model and payload are corrected in place, prompts gain their
  readings, calls their `tool_use_id`, and the results are added. When a
  chat's models change, its reconciled usage is taken back out of the rows,
  `session_stats` and `daily_stats` and recorded again from Cursor's totals
  under the right models, on rows dated the chat's last update — the chat's
  total tokens and cost do not move, only their split by model. On a copy
  of a store filled by the earlier reader from the owner's database
  (2026-11-17, 58 chats): tokens 194,039,241 and cost $882.16 before and
  after, in the rows, `session_stats` and `daily_stats` alike (equal to a
  direct sum of Cursor's `tokenCount` figures); `claude-4.1-opus-thinking`
  from 7 rows to 1,586 turns and `claude-4-sonnet` from 3,042 to 2,234; 729
  turns of chats billed to several models with no model; 17,196 results
  added, 1,382 of them failed; 913 prompts with a reading; 25 pull requests
  in 11 chats and 78 pushed branches. It took 2 min 19 s, once.
- **And again** for turn ends, compactions, legacy chats, names, paths, modes
  and decisions (meta `cursor_parity2_repaired`): the new rows are added by
  their keys, and stored calls get their corrected name, path (the touched
  files follow), mode and decision in place. On a copy of the owner's store
  after the first repair (2026-11-17): 3,193 turn ends added (3,078 timed,
  916 with thinking), 240 compactions, 6 chats and 1,126 tool calls from the
  legacy format, 10 MCP calls renamed, 5,650 decisions and 4,601 modes
  recorded; Cursor's cost $882.16 before and after, tokens 194,039,241 before
  and 238,621,721 after — the 44,582,480 difference exactly the legacy chats'
  `tokenCount`, read for the first time — in the rows, `session_stats` and
  `daily_stats` alike; no key twice. Run a second time it changed nothing.
  It took 24 s.
- **A turn ends** as Claude Code's Stop hook ends one, with an `agent.stop`:
  when the next prompt arrives, and for the newest turn when the composer's
  `status` says it stopped (`completed`, `aborted`, or `none`, which older
  builds left on 107 of the owner's 171 chats) and `generatingBubbleIds` is
  empty. So Now and the phone read "done" or "waiting for you" for a Cursor
  chat, from what Cursor wrote last, rather than going by the clock; while
  Cursor is still writing, the chat's newest rows say what it is doing. The
  stop carries the turn's timings where Cursor kept them: `duration_ms` from
  its first request sent to its last reply's end, `request_ms` the requests'
  own time (`timingInfo`, on 4,001 replies) and `thinking_ms`
  (`thinkingDurationMs`, on 6,077 rows). No other agent records a turn's
  time, so these are new fields, not a figure a screen shows yet; the
  thinking text itself is not stored (Codex's `reasoning` is a token count,
  not text).
- **Compactions.** A row whose `conversationSummary` names the last message
  it replaced (`truncationLastBubbleIdInclusive`) is a compaction Cursor made
  on its own, recorded as Claude Code's finished one (`context.compacted`,
  trigger `auto`): before is the reading of the prompt before it, after the
  reading of the prompt after it. Of 302 summary rows on the owner's machine,
  129 are in a chat's conversation (the rest belong to branches Cursor
  discarded) plus 111 in the legacy chats: 240 compactions in 35 chats, 75
  with a reading before and 74 after. They count in the Context look's last
  compaction and in the machine's typical share kept, but carry no cost or
  saving: those are priced from the table, which never prices Cursor, so the
  session says "Cursor doesn't save what a summary cost on this computer".
- **Legacy chats.** Cursor's spring-2025 builds kept a chat's messages inline
  in `composerData.conversation` and its tool calls in the composer's
  `capabilities` (`bubbleDataMap`), with no `bubbleId` rows. The 9 such chats
  on the owner's machine (April to June 2025, 4,471 messages, 1,370 tool
  calls) are read like any other: prompts, replies, tools, compactions and
  `tokenCount`. Their messages carry no `createdAt`, so each is dated by its
  request's `timingInfo`, else by the next dated message.
- **Tool names and paths.** `edit_file_v2_search_replace` and `reapply` are
  `Edit`; an MCP call (`mcp_<server>_<tool>`, or just `mcp`) is
  `mcp__<server>__<tool>` as Claude Code spells it, split by the server and
  tool Cursor recorded beside the call (the name alone is ambiguous: both
  parts hold `_` and `-`). A relative path that starts with the chat folder's
  own name (`kgpu/src/main.jsx` in `…/kgpu`, 1,303 of 1,611 relative file
  paths) had been filed a folder too deep; the segment is dropped unless the
  folder really holds such a subfolder.
- **Mode and decisions.** The session's mode is what Cursor recorded: `plan`
  and `ask` from the chat's `unifiedMode`; for an Agent chat, each terminal
  command says it — `autoRun` when Cursor ran it unasked
  (`reviewData.approvalType: "full_auto"`, 4,442 commands) and `default` when
  the person was asked (159). The chip on Session and Now shows it read-only
  ("auto-run" in the warning colour, "ask only"); it changes in Cursor. A
  call's `userDecision` (accepted 5,577, rejected 73) is on its result.
- **CLI chats** arrive through the hooks, when the user turns them on. A hook
  for a chat the editor database holds is dropped, so nothing is counted
  twice. A chat Caprock started is filed under its Caprock session through
  `CAPROCK_CURSOR_SESSION` in its environment. Besides prompts, replies,
  tools and stops, the hooks give a CLI chat its start (and mode, from
  `sessionStart`'s `composer_mode`; a chat Caprock started with `--force` is
  bypass), its end (`sessionEnd` with `completed` or `user_close`; any other
  reason leaves it open), its subagents' ends (`subagentStop`, as Claude
  Code's SubagentStop), each tool's `duration`, a shell command's output as
  `{stdout}` — so its pull requests and pushed branches are found — and each
  file edit's old and new strings. `afterShellExecution` and `postToolUse`
  both report a command; they are keyed by generation and command, so it is
  one result.
- **A CLI chat has no Context reading.** No hook but `preCompact` carries a
  context figure (`context_tokens` of `context_window_size`), and that is
  the window just before Cursor summarizes it — the opposite of the size
  after — so it is kept on the compaction row and never shown as the
  current fill. The CLI's own `store.db` keeps its messages as
  content-addressed protobuf blobs, which are not read, and the owner's
  machine had no CLI chat to learn their shape from (2026-11-18). A CLI
  chat's Context tile says "no context reading yet".

## Cost

Cursor's own figure, never the table's.

- `usageData` is the only cost: per chat and model, carried as the difference
  between Cursor's totals and what Caprock holds, so a chat that gains usage
  later is reconciled (the Hermes pattern, [24-hermes.md](24-hermes.md)).
  On the owner's machine (2026-11-16) the imported total over 22 priced chats,
  eight models and 4,140 requests matched a direct sum of `usageData` to the
  cent.
- A chat without `usageData` is unpriced: its tokens are shown, with "Cursor
  recorded no cost", and stay outside every total. Pricing those tokens from
  the table was tried against the chats Cursor did price and was off by half
  to double: `tokenCount` is one request per turn and has no cache split.
  The summary names those models in `unpriced.cursor`, and the Partial cost
  note says them apart with why — Auto (`default`) does not say which model
  ran; `composer-1` and `code-supernova-*` have no per-token price on
  cursor.com/docs/models (read 2026-11-21) — so they do not read as models
  the table is missing. Every vendor name on the owner's unpriced chats
  (`claude-4-sonnet`, `claude-4.5-sonnet-thinking`, `claude-4-opus-thinking`,
  `gpt-5`, `o3`, `gpt-4.1`) already resolves to a table row through
  `modelclass.Family`; none was a missing price.
- The CLI's hooks carry no tokens and no cost, so a CLI chat shows turns and
  tools and no spend. Its replies are `cost_basis: "none"` with no tokens,
  so none counts as an unpriced turn; the session's `gaps` name both
  `tokens` and `cost` whenever a Cursor session has no tokens and no cost
  (`agentcat.Gaps`). Every figure of it the UI would draw — the Session
  screen's tiles, the Now card, the inspector's headline, lines, menus,
  Numbers and chart, the Live screen's rows — reads **—** with *Cursor CLI
  doesn't save token counts on this computer* or *Cursor CLI doesn't save
  what a chat costs on this computer*, never *0 tok* or *$0.00* (a user's
  report, 2026-11-23). A session with no token counts is named *Cursor CLI*
  in every gap sentence, since that is what a chat seen only through hooks
  is. Each of those dashes has a quiet info mark after it (`GapMark`) that
  says the sentence, *…, so there is nothing for Caprock to show.*, on hover,
  focus or a tap, so a user does not read the dash as Caprock broken (owner,
  2026-11-23).
- `pricing.json` has `cursor-composer-2.5` and `cursor-composer-2.5-fast`
  (cursor.com/docs/models, read 2026-11-16), the Grok 4.7, 4.6 and 4.5 rows
  (`cursor-grok-*`, with Fast and 500k variants) and `cursor-muse-wonder`
  (Meta's model at Cursor's listed price), read 2026-11-17, only to value the
  overhead below. Cursor's other models are third-party ones billed at their
  list price plus Cursor's Token Rate ($0.25 per 1M), which the table leaves
  out. `cursorFamilyIDs` (`internal/api/cursor.go`) maps a Cursor name to its
  row where the two differ: `grok-4.7` to `cursor-grok-4.7`, `gemini-3.1-pro`
  to `gemini-3.1-pro-preview`, the picker's `sonnet-4` to `claude-sonnet-4`.
  A Fast variant is valued at its base model's rate, because
  `modelclass.Family` drops `-fast`.

## Overhead

What Cursor sends that the person did not write — its system prompt, tool
definitions, rules and the context it attaches on its own. An estimate,
always labelled as one.

- **Cursor** (per chat, `context.overhead`): the first turn's measured request
  (`tokenCount.inputTokens`) minus everything readable before it in that turn
  — prompt, replies, thinking, tool arguments and results — at 4 bytes a
  token. The sample is *clean* when that readable part is at most a quarter
  of the request; only clean samples enter the medians. A chat whose first
  turn has no known model (billed to several) is a sample of the unnamed
  model rather than none: on the owner's machine 6 of 45 estimates
  (2026-11-17).
- **Claude Code** (per session, computed on read): the first priced main-thread
  request's `tokens_in + cache_read + cache_write` — exact, from the API —
  minus the first prompt at 4 bytes a token.
- Both are grouped by `modelclass.Family`, so Cursor's `claude-4-sonnet` and
  Claude Code's `claude-sonnet-4-20250514` share a row.

Measured on the owner's machine, 2026-11-16 (Cursor chats from 2025, clean
samples only), while a chat whose prompts named no model was still filed
under the model its picker showed, so the claude-4-sonnet row includes chats
billed to another model:

| Cursor model               | Chats | Clean | Median  | Smallest |
| -------------------------- | ----- | ----- | ------- | -------- |
| claude-4-sonnet            | 14    | 7     | 88,458  | 13,395   |
| claude-4.5-sonnet-thinking | 5     | 3     | 84,984  | 60,256   |
| gpt-5, gpt-5-fast          | 3     | 1     | 65,901  | 65,901   |
| o3                         | 1     | 1     | 146,767 | 146,767  |
| code-supernova-1-million   | 1     | 1     | 11,600  | 11,600   |
| gpt-4.1                    | 1     | 1     | 9,715   | 9,715    |
| unnamed model              | 2     | 1     | 7,208   | 7,208    |

composer-1 (9 chats), default and claude-4-opus-thinking had no clean sample.
The claude-4-sonnet figures are bimodal: the smallest clean one, 13,395, is
closest to Cursor's fixed prompt; the median includes files Cursor attached
by itself. Claude Code on the same machine, last 30 days, claude-opus-5-5:
8,278 sessions, median 30,848 tokens beyond the typed prompt (quartiles
29,667 and 31,999, smallest 22,255). There is no model both agents ran in
the same period on this machine, so no same-model comparison exists yet; the
Cost screen shows one when there is.

## Launch

`cursor-agent` (`agent` counts only when it resolves to `cursor-agent`: Grok's
binary has the same name; a `cursor-agent` that resolves to Grok's
`agent-host-…` does not count either: Grok Build's unified installer links
itself under that name where it is free, read 2027-01-01). Argv: `[--resume <chat id>] [--model <id>]
[--force] <prompt>`, every flag present in the 2025.09.12 `--help`
(`internal/agents/testdata`). *Bypass* is `--force`; plan and accept-edits
start Cursor as it is, because `--mode plan` is not in every CLI. Models are
typed: Cursor's list depends on the account and comes over the network
(`cursor-agent models`), so the picker offers the one in `cli-config.json`,
those recent CLI chats used, and the `--help` examples. **Continue** runs
`cursor-agent --resume <chat id>` when the CLI holds that chat for that
folder; an editor chat is continued in Cursor.

## 2nd Brain

With Caprock's Cursor hooks on, `sessionStart` is answered with the 2nd
Brain preamble as `additional_context`; the shim waits for the daemon on
that one hook and prints `{}` without an answer. `beforeSubmitPrompt`
cannot add context, so no per-prompt recall. Connect writes
`mcpServers.caprock` into `~/.cursor/mcp.json` (Cursor has no `mcp add`)
([ADR-115](08-decisions.md)).

## Safety

- The editor database is opened `mode=ro` with a busy timeout and one
  connection; `ItemTable` is never queried.
- Hooks are installed only from the Cost screen's button, never by the
  daemon or `caprock hooks install`. The installer merges into the file,
  keeps every other tool's entry (the owner's holds Orca's), is idempotent,
  saves the original once, and uninstall restores it byte for byte.
- Only events that decide nothing are registered: `beforeSubmitPrompt`,
  `afterAgentResponse`, `postToolUse`, `postToolUseFailure`, `stop`,
  `preCompact`, and for the CLI's chats `sessionStart`, `sessionEnd`,
  `subagentStop`, `afterShellExecution`, `afterFileEdit` and
  `afterAgentThought`. Each is answered `{}` (`{"continue":true}` for
  `beforeSubmitPrompt`), which asks Cursor for nothing: no environment, no
  context, no follow-up — except `sessionStart`, which is given the 2nd
  Brain preamble as `additional_context` while Memory between sessions is
  on (§ 2nd Brain). Permission hooks (`preToolUse`,
  `beforeShellExecution`, `beforeMCPExecution`, `beforeReadFile`,
  `subagentStart`) block the action when their answer does not parse, so a
  broken shim there would stop the user's work; they are never registered.
  An install from before the six were added shows them missing until the
  button is pressed again.
- `user_email`, on every hook, is never read: the payload has no field for
  it. Nor is a thought's text: `afterAgentThought` keeps only its duration,
  for its generation's stop.
- `caprock-hook cursor` prints Cursor's neutral answer before doing anything
  else and exits 0 on every path within the shim's budget (rule 3).

## Not read

- The CLI's `blobs` (protobuf), so a CLI chat started outside Caprock without
  hooks is not seen, and no CLI chat has tokens.
- `~/.cursor/projects/<slug>/agent-transcripts/*.txt`: the database has the
  same content with structure.
- Cursor's background agents, Bugbot and team usage, which live on Cursor's
  servers.
- Per-request tokens: Cursor keeps one request per turn locally.
- Which of several billed models ran a turn whose prompt names none.
- A tool call's own duration in an editor chat (no timing on tool rows; the
  CLI's `postToolUse` has one), and the live "waiting for approval": only
  the permission hooks see it, and they are never registered. A decision is
  read after the fact.
- What a compaction cost: Cursor records no usage for the summary, and the
  table never prices Cursor.
- The branch of an editor chat: only `subagentStart`, a permission hook,
  carries one.

## Verified on

- **Real data, read-only:** the editor reader, cost reconciliation, folders,
  the turn model, readings, tool results, pull requests, turn ends,
  compactions, legacy chats, tool names and paths, modes and both repairs of
  stored chats (into a copy of the owner's store, 2026-11-17, then a preview
  daemon on that copy), and the overhead figures
  above (`TestLiveEditorDatabase`, gated by
  `CAPROCK_CURSOR_LIVE=1`); the hooks installer on a copy of the owner's
  `hooks.json`.
- **Fixtures only:** the CLI's hooks, the six added on 2026-11-17 too
  (shapes from Cursor's docs, read that day), its `meta`
  reader, `--resume`, and launch with a fake `cursor-agent`. The owner is not
  signed in to the CLI and has no CLI chats.
