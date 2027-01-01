# Google Antigravity support

Caprock reads the sessions of Google's Antigravity — its CLI (`agy`), its IDE
and app, and the chats Orca runs on it — from the transcripts they write, and
shows them on the same screens as every other agent. It is read only: nothing
is installed into Antigravity, and Caprock does not start or continue its
sessions.

**How sure this is.** The format was read on 2027-01-01 from Orca's MIT source
at v1.4.329, which parses the same files, and tested on made-up transcripts. No
live Antigravity was at hand. Every field is optional in the reader: an
unexpected shape costs that record, never the session.

## Where its sessions are

A *home* is a folder with `brain/<conversation id>/` in it:

- `~/.gemini/antigravity`, `antigravity-cli`, `antigravity-ide` and
  `antigravity-acp`, the same on every OS. `CAPROCK_ANTIGRAVITY_DIR` names
  another `~/.gemini`; `off` reads nothing.
- Orca gives each of its Antigravity chats a home of its own:
  `<orca>/agy-sessions/<32 hex>` (`%APPDATA%\orca` on Windows), or
  `~/.gemini/sessions/<32 hex>` when Orca is on another drive. Those inside
  Orca's folder are not read while Settings → Sessions from other apps has Orca
  switched off.

A conversation found in two homes is one session: the copy written last.

In each conversation, `.system_generated/logs/` holds the transcript:
`transcript_full.jsonl`, else its shortened sibling `transcript.jsonl`, else
the files of `chunks/transcript_full/`, else `chunks/transcript/`, in natural
order.

## What is read from a record

One JSON line is one step: `{step_index, created_at, source, type, status,
content, tool_calls}`.

- **A prompt**: `source` `USER_EXPLICIT` or `USER`, `type` `USER_INPUT` or
  `REQUEST`. The text between `<USER_REQUEST>` tags, without the
  `<orca_context>` block Orca puts before it.
- **A reply**: `type` `PLANNER_RESPONSE`. One whose `status` is `RUNNING` is
  left until it is written again as done. `thinking` is never stored.
- **Tool calls**: `tool_calls[].name` and `args`. Known tools take the name and
  input fields Claude Code has for the same work (`run_command` is `Bash`), so
  the activity feed, the files and the kinds of work read them alike. Results
  are not read.
- **Tokens and model**: `model`, `input_tokens`, `cache_read_tokens` and
  `output_tokens` when a record has them, priced from Caprock's table. Where a
  version writes none, the session has no tokens and no cost and says so
  (`agentcat.Gaps`); nothing is estimated from the text.
- **The key** of an event is its step and `created_at`, so a file read again
  adds nothing, and a conversation taken back to an earlier step and continued
  adds its new steps.

A conversation another one started (its step 0 is a `SYSTEM_MESSAGE`) is a
subagent's and is not stored.

## Which folder it ran in

The transcript does not say. The home's own files do, in this order:
`history.jsonl` (`workspace` of the conversation's first prompt),
`cache/last_conversations.json`, `cache/conversation_metadata.json` (its only
`WorkspaceURIs` entry, or its `ProjectID` looked up in `cache/projects.json`),
`conversations/<id>.meta` (`cwd`), and for Orca's chats Orca's own record
([28-other-apps.md](28-other-apps.md)). Two that disagree, or several open
folders, name none.

A conversation younger than two minutes with no folder yet waits for one, since
the index is written after the transcript; an older one is stored without a
project. `summary.Title` becomes the session's title.

## How it runs

`internal/antigravity`, polled every five seconds while there are
conversations and every minute while there are none, so an Antigravity
installed later needs no restart. Only a transcript whose time or size changed
is read. `GET /v1/status` has `antigravity: {sessions, events, last_poll_ms}`
once there is one.

## Not covered

- Starting, continuing or messaging an Antigravity session.
- Subagents' own work, tool results, and `conversation_summaries.db`.
- Plan limits: Antigravity writes none in these files.
