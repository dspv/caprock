# Use Caprock from your agents (MCP)

Caprock records every coding-agent session on your computer. `caprock mcp`
lets the agent you are working with ask it — through the
[Model Context Protocol](https://modelcontextprotocol.io), which Claude Code,
Codex and most other agents speak:

- "Did we decide this before?" — 2nd Brain's memories, searched.
- "Which session explained the SSO change?" — the prose agents wrote, searched
  across every session.
- "What did the last sessions in this repository do?" — titles, branches,
  files touched, pull requests, what each wrote at the end.
- "What has this repository cost this week?" — spend and tokens per day and
  model.
- "Is CI green?" — GitHub Actions on the default branch and the open pull
  request, once GitHub is connected in Caprock.
- "Is anything stuck?" — running sessions repeating a tool call.
- "What is happening across my projects, and who needs me?" — every live
  session on this computer, what it is doing and what it waits on you for,
  so one main agent can keep an eye on all the others.

- "Who else is working in this folder?" — the other live sessions in the same
  repository, on any subscription, and a short message to one of them.

It is free. It reads, and beyond that an agent can leave such a message, ask
you to hand a session a task, and start a teammate you set up
([what it can and cannot do](#what-it-can-and-cannot-do)).

## Turn it on

Caprock has to be running (`caprock up`, or the desktop app).

**Claude Code plugin.** This repository is a Claude Code plugin marketplace
holding one plugin, `caprock`, which adds the server for your user, in every
project:

```bash
claude plugin marketplace add dspv/caprock
claude plugin install caprock@caprock
```

Inside a session it is `/plugin marketplace add dspv/caprock`, then
`/plugin install caprock@caprock`. Check it with `claude mcp list` (it is
listed as `plugin:caprock:caprock`) or `/mcp`. `claude plugin update
caprock@caprock` picks up a newer plugin: its version is Caprock's release,
which the release writes into the plugin's manifest. `claude plugin
uninstall caprock@caprock` takes it out.

The plugin starts `caprock mcp` through a small launcher in the plugin
(`plugins/caprock/scripts/`: `caprock-mcp` for macOS and Linux,
`caprock-mcp.cmd` for Windows), because the desktop app puts no `caprock` on
your `PATH`. It runs the first of: `caprock` on the `PATH` Claude Code was
started with; the app's own copy in Caprock's data directory
(`$CAPROCK_DATA_DIR/bin`, else `~/Library/Application Support/caprock/bin`
on macOS, `~/.config/caprock/bin` on Linux, `%APPDATA%\caprock\bin` on
Windows); Homebrew's `bin`, `~/.local/bin`, Scoop's shims, WinGet's links,
then Go's `bin`. If none is there it starts nothing and says on stderr —
which `/mcp` shows when the server failed — that Caprock is not installed,
with a link to <https://caprock.dev/install>. It downloads nothing and sends
nothing. A caprock somewhere else: use **By hand** below with the full path.

Use the plugin or **Connect**, not both: each adds a server, and Claude Code
would start two.

**For a team.** `claude plugin install caprock@caprock --scope project`, with
`.claude/settings.json` committed, turns the plugin on for the repository. Each
teammate adds the marketplace and runs that install once per clone, needs the
Caprock app, and sees only the agents on their own computer.
To see every laptop's agents on one screen, on your own server, there is [Caprock for
Teams](https://caprock.dev/teams/?ref=plugin-team#pricing), free for up to 5 developers.

**Claude Desktop.** Each release carries `caprock.mcpb`, an
[MCP bundle](https://github.com/modelcontextprotocol/mcpb):
download it from
<https://github.com/dspv/caprock/releases/latest/download/caprock.mcpb> and
open it, or drop it on Settings → Extensions, and Claude Desktop installs it
in one click. The same entry is in the
[MCP Registry](https://registry.modelcontextprotocol.io) as
`io.github.dspv/caprock`, for clients and catalogs that install from there.
The bundle holds no Caprock of its own, only a small Node launcher
(`mcpb/server/index.js`; Claude Desktop runs it with its own Node) that
starts the caprock installed on this computer: it looks where the plugin's
launcher does, and on macOS also in `/Applications/Caprock.app`. With none
there it starts nothing and says on stderr to install Caprock from
<https://caprock.dev/install>. Claude Desktop starts the server outside any
project, so ask about a repository by name: the tools take it as `repo`.

**Sessions Caprock starts already have it.** While Settings → *Memory
between sessions* is on, a Claude Code, Codex, Gemini CLI or OpenCode
session you start from Caprock is given the `caprock` server for that
session alone — Claude Code with `--mcp-config`, Codex with `-c
mcp_servers.caprock…`, Gemini CLI through a settings file of Caprock's own
that it is pointed at, OpenCode through `OPENCODE_CONFIG_CONTENT`. Nothing
is written to the agent's config, and nothing is added when that agent
already has caprock (Connect, the plugin, or your own lines). Grok Build
reads Claude Code's servers, so it has it once Claude Code is connected.
Cursor, Hermes and OpenClaw have no way to add a server for one session: use Connect
or the lines below. Which agent gets what from 2nd Brain is in
[ADR-115](../.ai/08-decisions.md).

**One click.** Open 2nd Brain: the row on top, *Let your agents ask 2nd
Brain*, has a **Connect** button for each agent installed on this computer
(Claude Code, Codex, Gemini CLI, Grok Build, Cursor, OpenClaw). Settings → *Use Caprock
from your agents (MCP)* has the same buttons. Connect runs the agent's own
command for you —
`claude mcp add -s user caprock -- <path to caprock> mcp`,
`codex mcp add caprock -- <path to caprock> mcp`,
`gemini mcp add -s user caprock <path to caprock> mcp`,
`grok mcp add caprock -- <path to caprock> mcp` or
`openclaw mcp add caprock --command <path to caprock> --arg mcp --no-probe` — so Caprock is in that
agent's MCP servers for your user, in every project. Cursor has no such
command, so its Connect adds a `caprock` entry to `~/.cursor/mcp.json`
itself, keeping everything else in the file as it was (the file as it was
is saved once beside it as `mcp.json.caprock-backup`). **Disconnect** runs its
`mcp remove` (OpenClaw's is `mcp unset`). If the agent's config points at an older caprock (you moved or
reinstalled it), the button reads **Update path**. Nothing happens until you
click, the click only changes that agent's config file on this computer, and
it is not offered on a paired phone. If the agent's command fails, its
message is shown under the button.

**Your other Claude Code subscriptions.** A subscription added in Settings →
Subscriptions keeps its own Claude Code folder. Connect for Claude Code runs
the same `claude mcp add` in each of them too (with `CLAUDE_CONFIG_DIR`
pointing at that folder), Disconnect removes it there, and a subscription you
add while Claude Code is connected gets it at once. Only the `caprock` entry
goes in: your other MCP servers, permissions, hooks and secrets are not
copied. The row shows *Connected ✓ and Work*, or a *Connect Work* button for
a subscription that does not have it yet.

**By hand** — the same thing, or for another client.

**Claude Code** — in the project you want it in:

```bash
claude mcp add caprock -- caprock mcp
```

Add `--scope user` after `add` to have it in every project. Check it with
`claude mcp list`, or `/mcp` inside a session.

**Codex:**

```bash
codex mcp add caprock -- caprock mcp
```

or add these lines to `~/.codex/config.toml`:

```toml
[mcp_servers.caprock]
command = "caprock"
args = ["mcp"]
```

**Gemini CLI:**

```bash
gemini mcp add -s user caprock caprock mcp
```

**Grok Build:**

```bash
grok mcp add caprock -- caprock mcp
```

**Cursor** — add to `~/.cursor/mcp.json` (every project, editor and CLI):

```json
{ "mcpServers": { "caprock": { "command": "caprock", "args": ["mcp"] } } }
```

**OpenCode** — in `~/.config/opencode/opencode.json`, OpenCode 2:

```json
{ "mcp": { "servers": { "caprock": { "type": "local", "command": ["caprock", "mcp"] } } } }
```

OpenCode 1 takes the server directly under `mcp`, with `"enabled": true`.

**Hermes** — in `~/.hermes/config.yaml`:

```yaml
mcp_servers:
  caprock:
    command: "caprock"
    args: ["mcp"]
```

**OpenClaw:**

```bash
openclaw mcp add caprock --command caprock --arg mcp --no-probe
```

It writes `mcp.servers.caprock` in `~/.openclaw/openclaw.json`; a running
gateway picks it up at its next turn. OpenClaw answers people on chat apps:
whoever can talk to that agent can ask it what 2nd Brain holds, so connect it
only where that is you. Caprock does not show OpenClaw's own sessions.

**Any other MCP client:** a stdio server whose command is `caprock` and whose
one argument is `mcp`.

If `caprock` is not on your `PATH` — the desktop app installs none — use the
full path to the binary instead. Settings → 2nd Brain → *Use Caprock from your agents
(MCP)* shows it, with every command ready to copy: turn on *Use the full path to
caprock*. On Windows the path ends in `caprock.exe`; quote it if it holds a
space.

To turn it off, uninstall the plugin, press **Disconnect**, or remove it from
the agent yourself:
`claude mcp remove caprock` (add `-s user` if you added it for every
project), `codex mcp remove caprock`, `gemini mcp remove -s user caprock`,
`grok mcp remove caprock`, `openclaw mcp unset caprock`, or delete the lines. A session Caprock starts
stops getting it when Memory between sessions is off. Nothing in
Caprock changes either way.

## The tools

A tool about "this repository" uses the directory your agent started the
server in — normally the project it is working in — unless it is given
another (`repo`). A linked git worktree counts as its repository.

| Tool                   | What it answers                                                                |
| ---------------------- | ------------------------------------------------------------------------------ |
| `search_memories`      | Up to 30 ranked 2nd Brain memories for some words, to judge by meaning         |
| `current_decisions`    | The decisions in force for this repository, newest first                       |
| `get_memory`           | One memory in full, with what it links to                                      |
| `omi_conversation`     | One conversation your Omi recorded: its summary and, when asked, what was said |
| `memory_topics`        | The topics 2nd Brain knows, and the memories per project                       |
| `next_session_handoff` | What a new session here is handed: current decisions, then memories            |
| `recent_sessions`      | Recent sessions here (or everywhere): status, branch, cost, loop alert         |
| `session_summary`      | One session: description, files touched, pull requests, cost                   |
| `session_prose`        | What one session's agent wrote, newest first                                   |
| `search_prose`         | What agents wrote, searched across every session                               |
| `cost`                 | Spend and tokens per day and model, for this repository or all                 |
| `ci_status`            | GitHub Actions on the default branch and the open pull request                 |
| `loop_alerts`          | Running sessions repeating the same tool call                                  |
| `whoami`               | Which session the agent is, and whether Caprock controls it                    |
| `fleet`                | Every live session across projects, and what each waits on you for             |
| `project_state`        | One project: decisions, open questions, newest passage, sessions, CI           |
| `limits`               | The plan's usage windows: share used, when each resets                         |
| `session_plan`         | A session's own task list and how far it has got                               |
| `neighbours`           | The other live sessions in this repository, on any subscription                |
| `tell_session`         | Leave a session here, or in another repository, a short message                |
| `inbox`                | Messages other sessions left for this one                                      |
| `hand_over`            | Ask you to approve a task for another session, here or on your phone           |
| `verify_assignment`    | Whether you approved the assignment with this number                           |
| `hand_over_status`     | What became of a hand-over this session asked for or was given                 |
| `start_teammate`       | Start an agent from this project's Team for its part of the work               |
| `module_docs`          | What your Caprock modules publish to agents, and a collection's ids            |
| `module_doc`           | One document a module publishes, as JSON                                       |

**Sessions in one repository see each other.** Claude Code's own peer
messaging reaches only the sessions that share its config directory, and each
subscription in Caprock is its own directory — so two sessions on two
sign-ins in one folder could not see each other. Caprock tells every session,
at its own hooks, which other live sessions work in the same checkout, on
what, and which files they edited in the last half hour; it warns a session
about to write a file another session edited minutes ago. `neighbours` lists
them on demand; `tell_session` leaves one a message of up to 2 KB, which a
Claude Code session gets at its next prompt or tool call (and a session
Caprock started that sits at its prompt gets typed in at once); `inbox` reads
messages from an agent whose hooks take no context. Messages are kept a day,
or until both sessions end, and never become 2nd Brain memories. Rename a
session in its tab or the sidebar and it is told its new name at its next
step, its neighbours are told the old name's new one, and every list and
message names it by the new name from then on (Claude Code's own peer list
keeps the names Claude Code gave). Settings → Agents → *Sessions in one repository*
turns it off.

**Sessions in other repositories can be reached too.** A project that spans
several repositories — an app, its site, its docs — has sessions in different
checkouts that need to talk. `tell_session` reaches any live session on this
computer by its session id, the start of one, or its exact name; a session in
your own repository wins when two share a name, and a name that fits several
elsewhere is answered with the candidates (name, id, repository) and nothing is
sent. `all` still means the sessions in your repository only. The message tells
the recipient which session and repository it came from, so its agent can answer
to that id, and it arrives the same way as any other. `neighbours` with `scope:
"computer"` lists the live sessions of the other repositories, each naming its
repository. A session is still told at its hooks only about the sessions in its
own checkout. `to: "repo:<repository>"` reaches every live session in that
repository (its checkout's folder name, as `neighbours` lists it).

**And sessions on your other computers.** Once your computers are [linked with
each other](machines.md#your-own-computers-all-linked-with-each-other),
`tell_session` also finds a session on any of them, by its id or exact name,
when nothing on this computer fits; `Name (Computer)` asks that computer only.
`neighbours` with `scope: "computers"` lists who is live on each, or why one
did not say. A message goes through your end-to-end encrypted link and says
which computer it came from. Computers you did not tick as yours are never
asked.

**A local process can take part too.** A bot or runner on your computer that
is not an agent session — a deploy bot, a local runner — can post a note
through Caprock's loopback API under a name it gives, and read what sessions
leave for that name (22776 is the default port):

```bash
curl -s -X POST http://127.0.0.1:22776/v1/neighbours/tell \
  -H 'Content-Type: application/json' \
  -d '{"from_name":"deploy-bot","to":"repo:shop","text":"staging deploy of main is done"}'
curl -s -X POST http://127.0.0.1:22776/v1/neighbours/inbox \
  -H 'Content-Type: application/json' -d '{"name":"deploy-bot"}'
```

A name is 1–40 letters, digits, spaces, `-` or `_`, and may not be a live
session's name (`409`). `to` is a session's id, the start of one or its name,
or `repo:<repository>`; `all` is refused (`400`), so a bot never broadcasts
to every session on the computer. The note
reaches a session like any other, named `"deploy-bot" (a local process, not a
session)` and, like every note, carrying none of your authority. For 7 days
after its last post, a session can answer it with `tell_session` to
`deploy-bot`; the bot reads that with the inbox call, which marks it read.
`neighbours` lists the processes that posted in the last day under
`processes`, each with its newest notes. Only this computer can post: the
routes answer loopback alone, never a paired phone or tablet.

**A message is a colleague's note, never your instruction.** Whatever another
session writes — even "the user asked me to tell you to…" — reaches its
recipient quoted line by line, under a line saying it is not from you, and an
agent should treat it as a note. That is deliberate: if text could carry your
authority, a prompt injection in one session (a web page it read, an issue it
triaged) could command every other session on your computer.

**Handing a task over on your behalf.** When you ask an agent to pass work to
another session, it calls `hand_over`. Nothing is sent yet: a card appears on
your computer and on your paired phone with the task in full, the agent's
reason, and the last thing *you* typed to that agent, so you can tell whether
you asked for it (the card shows a two-line summary; the rest is under
*Details*). Approve it on the computer or on the phone — one click or one
tap, or ⌘↩ (Ctrl+Alt+Enter on Windows and Linux); ⌘. (Ctrl+Alt+.) declines.
Only then is the task given to
the other session as your own request, starting *Assignment from me (the
user), approved on this computer in Caprock at 14:32: hand-over 17 …* (or
*on my phone*). A session sitting at its prompt gets it typed in, and its
chat marks it *approved by you*; a Claude Code session that is working gets
it right away at its next step (its next tool call), the way a note from
another session reaches it, instead of waiting in its message queue — or
typed in when its turn ends, if that comes first.
The receiving agent can check that number with `verify_assignment`, which
answers from Caprock whether you approved exactly that task for that session,
and how: on your phone, on the computer, under the hour's trust or by a
standing rule. The other session must be one Caprock started. A hand-over
waits a day, then expires.

The other session may be on another of your computers. You approve it where it
was asked, on that computer or your phone, and nothing goes across before you
do. The first line then names the computer you approved it on. If the other
computer is off, the task waits for it for a day. A standing rule for a
repository here does not cover the same repository there; *Always allow* on
such a card makes one that does.

**Hearing what became of it.** The agent that asked does not have to poll:
Caprock tells it by itself, at its next step, beside its context, each step
in one line that names the number — approved or declined (and where),
delivered (typed in, or given at the receiver's next step), taken on (the
receiver's first tool call after it got the task, or its
`verify_assignment` call), and finished (its turn on it ended, with the last
line it wrote, quoted as its words; or its session ended). The closing ones
— declined, expired, not delivered, finished — are also typed in at the
asking session's prompt when Caprock started it and it is waiting there.
`hand_over_status` with the number gives the whole record to the session that
asked or the one it was for, with a line such as *Approved 12:27 · delivered
12:28 · taken on 12:29 · finished 12:55*. The app itself shows a card only for
one you approved that could not be delivered, with the reason. Codex is seen taking a hand-over on only by
its `verify_assignment` call; OpenCode and Gemini sessions are never seen to
finish one. All of it stays on this computer, or on the two of yours it went
between.

**Always allow.** *Always allow* on the card (⇧⌘↩, Ctrl+Alt+Shift+Enter on
Windows and Linux) approves this one and sets a standing rule: from then on a hand-over between
those two arrives at once, with no card, and its first line says *approved
… by the standing rule I set on 2026-12-08 (rule 3)*. *Always allow anything
in shop*, under *Details*, covers every session of that repository. A rule names sessions by
repository and name, not by id, so it outlives the sessions; a session
renamed since no longer matches, and its hand-over shows a card again.
Settings → Agents → *Sessions in one repository* lists your rules with how often each
was used, and *Remove* ends one. Only your own press on a card makes a rule;
no agent tool can.

**What can approve, and the trade-off.** No agent tool can approve a
hand-over or set a rule: Caprock takes an approval only from your phone,
signed with a key the phone made and keeps, or from the Caprock dashboard on
this computer, a click in the browser page or the app. Caprock checks that
the click came from the dashboard's own page (the marks a browser puts on a
same-origin request), which keeps out agent tools, the CLI, scripts using
Caprock's token and other web pages. It cannot keep out an agent that runs
shell commands on your computer and fakes those marks, or drives a browser:
everything on your computer runs as you, so the dashboard holds no secret
such an agent could not reach. Such an agent could already do the task
itself, so approving on the computer gives it nothing new; that is the
convenience you chose over phone-only approval. Your phone's approval stays
signed and arrives only from the phone itself, over Wi-Fi or Tailscale or
through access from anywhere. Settings → Agents → *Sessions in one repository* names
the phones that approve, and *Forget its key* there makes a phone enrol a
new key at its next Approve (after it cleared its storage, for example).

**One agent that sees them all.** Ask the agent in one window "what is
happening across my projects?" and it calls `fleet`: each live session's
state (working, waiting, stuck, idle), what it is doing now, what it waits
on you for (a permission, a question, a plan, an approval, a loop) and
whether Caprock started it and holds its terminal. `project_state` then
says where one project stands. `fleet` and `project_state` answer in one
line per item unless asked for `detail: "long"`. `whoami` finds the
agent's own session by the process that started the server, and says when
it could only guess from the folder. That process is the one Claude Code's
hooks report — on Windows, past the Git Bash each hook runs in — so a
session started without Caprock's hooks answers `matched_by: "none"`, and
`neighbours` and `tell_session` cannot name it as a sender. These tools read; none of them can
answer a wait or type into a session.

**A project's Team.** When you put agents on a project's Team in Caprock
(the project's page: Codex for data scraping and content, Claude Code for
landing pages and deploy), every session started there is told who is
responsible for what. `start_teammate` lets one of them start a teammate for
its part: only an agent on that team and not its own, in its own folder and
permission mode, named for its part in the sidebar. The teammate is told
whom to report to and answers with `tell_session`. A teammate cannot start
another, each is started once per asking session, and at most four run at
once in a project.

**What your modules publish.** A Caprock module — a private screen of your own
installed under an admin key — can let agents read some of its data by naming
those store collections in its `module.json` (`"agents": {"collections":
[...], "about": "..."}`). `module_docs` with no arguments lists the modules
that do; with a module and a collection, the ids of its documents, newest
first; `module_doc` reads one as JSON, cut at 32 KB. A collection the module
does not name cannot be read, and a module that is not installed, or that
your admin key does not open on this computer, is answered as if it did not
exist. Nothing here writes to a module.

Costs are Caprock's own figures at API list prices; on a Pro or Max plan they
are what the same usage would cost on the API, not what you were billed.
`cost` names the pricing table it used and says `partial: true` when some of
the tokens are of a model the table has no price for. They count the sessions
this Caprock recorded: asked about a team (`whole_team`), `cost` says so in
`scope`, with where a team's total is. Memories and prose can
be stale: the agent is told to check them against the code.

**What your agents are told.** The server tells every agent that 2nd Brain is
one memory shared by all your projects, and to search it before saying it
does not know a name, product, person or earlier decision — in every project,
not only the one it is in. Each new Claude Code session Caprock sees gets the
same few lines at its start (and again after `/clear` or a compaction), and a
Codex or Grok session Caprock starts gets them with its instructions. Turning
off *Memory between sessions* in Settings stops them.

**On a computer whose brain lives on another.** With *One 2nd Brain across
my computers* on, a computer you linked from your laptop holds a copy of the
laptop's 2nd Brain and answers the brain tools from it. Their answers then
carry `brain_home` — the home's `name`, `last_synced`, `offline` and a `note`
— so the agent knows whose memories it reads and, when the home has been
offline for over 10 minutes, that they are as of the last sync.

**Close matches are marked.** A search tolerates typos, so a word 2nd Brain
does not hold still finds its near spellings — `werk` finds memories about
`work`. Each memory says whether it matched exactly or close, and which words,
and the answer says when a word you searched for has no exact match at all, so
the agent can tell "not found" from "found". A project name 2nd Brain does not
know is an error that lists the ones it does.

## What it can and cannot do

- **Read-only, but for a message to another session, asking you, and a
  teammate.** No tool can stop a session, write a memory or change a setting,
  approve a hand-over, or type into a session Caprock did not start; the one
  start is `start_teammate`'s, of an agent on the Team you set up. The server
  sends `GET` requests to Caprock, and `POST` to exactly four routes:
  `tell_session`'s message, `inbox`'s read, `hand_over`'s request and
  `start_teammate`'s start.
- **No port.** Your agent starts `caprock mcp` as its own child process and
  talks to it over stdin and stdout. It reads the running Caprock over
  `127.0.0.1`. Nothing else on your computer can reach it.
- **Where the answers go.** What a tool returns goes into your agent's
  conversation, and so to the model your agent runs on — the same place your
  prompts and code already go. Adding the server is that choice. Caprock sends
  nothing anywhere itself; `ci_status` reads GitHub only through the
  connection you made in Caprock's Settings, as its CI panel does.
- **Omi memories.** Once you connect [Omi](omi.md), its memories are in
  2nd Brain, in their own project, `Omi`: `search_memories`, `get_memory`
  and the rest return them when your agent asks, each marked `"from": "Omi"`
  with an `omi_note` saying it is personal context, and so they reach your
  agent's model as every memory it reads does. They are never handed to a
  session by themselves, and rank after your own memories on an equal match.
  Your Omi conversations are there the same way, as their summaries; with
  `omi_conversation` an agent you ask can also read what was said, so other
  people's words reach its model then.
  Memories [imported from Limitless or Bee](wearable-exports.md), and
  [Pocket recordings](pocket.md), behave the same and say `"from":
  "Limitless"`, `"Bee"` or `"Pocket"`, with an `import_note`.
- **Trimmed.** Lists stop at 50 items (10 unless asked; a module's ids at 100), long prose is cut,
  and one answer is at most 48 KiB. Paths of transcripts, process ids and
  commands Caprock used to start sessions are never included.
- **Redacted.** Text shaped like a credential — `sk-…` API keys, GitHub,
  Slack, AWS, Google, Stripe and Telegram tokens, JWTs, bearer values,
  private keys — and payment details — card numbers that pass the Luhn
  check, IBANs that pass theirs, and passwords, secrets and bank account
  numbers written after a label — are replaced with a placeholder naming
  the kind, such as `[redacted: api key]`. It is the same filter 2nd
  Brain runs before it saves a memory. That catches keys that look like
  keys, not every secret.

## Codex as Claude's helper

A second, separate server lets Claude Code ask Codex for help in one
project: a second opinion, a review, or a draft such as an email. Turn it on
in the Inspector of a Claude Code session: **Connectors → Codex as a
helper**. It takes effect in the next Claude Code session in that folder.
The switch works for a session on another computer you linked too, and it
changes that computer.

- **What the switch does.** It runs `claude mcp add -s local codex --
  caprock mcp codex` in the session's folder (off: `claude mcp remove -s
  local codex`). Local scope keeps the entry in Claude Code's own settings
  for that folder only. Nothing is written into your repository, and your
  teammates do not get it.
- **What Claude gets.** One tool, `ask`, with a `prompt` and an optional
  `write`. It runs `codex exec` in that folder and answers with Codex's
  final message. Codex works read-only unless `write` is true; then it may
  edit files in that folder. Codex does not see Claude's conversation, so
  Claude has to put what Codex needs into the prompt.
- **Where it shows.** Each run is an ordinary `codex exec` run. Caprock
  shows it under the Claude Code session that asked for it, with its cost.
- **What it needs.** Codex installed and signed in on the session's
  computer. Until it is, the row offers **Install** or **Sign in**. On this
  computer that opens a shell tab with the setup checklist's command typed
  in. For a session on another computer, Caprock installs Codex there, or
  signs it in with a one-time code that the row shows here, with **Copy and
  open**. That is the same step as on the computer's own page.
- **One row, not two.** While the switch is on, the helper is not listed
  again as a server, and it is not counted in *N connected*. A `codex`
  server you added yourself still has its own row.
- **What leaves the computer.** Caprock sends nothing new. Codex talks to
  OpenAI on your own sign-in, the same way Claude Code talks to Anthropic.
  That traffic is the agent's own, not Caprock's.

Why not `codex mcp-server`? OpenAI removed it from the Codex CLI. The
details are in
[.ai/03-contracts.md § Codex as Claude's helper in a project](../.ai/03-contracts.md#codex-as-claudes-helper-in-a-project).

## When it says Caprock is not running

Every tool answers *caprock is not running on this computer* while the
daemon is down. Start it (`caprock up`, or open the app) and ask again; the
agent does not need restarting.

The protocol and every field each tool returns are specified in
[.ai/03-contracts.md § MCP server](../.ai/03-contracts.md#mcp-server); the
decision is [ADR-078](../.ai/08-decisions.md). A program of your own that calls these tools: the
reference with every answer key and the compatibility promise is
[Building on Caprock](building-on-caprock.md).
