# From the command line

Reports, exports, the health check, starting sessions from a script, and the MCP server.

## Your numbers, ready to publish

`caprock report` prints what your captured usage comes to at API list prices,
in a form you can paste somewhere. When the total includes Codex, Gemini or
DeepSeek turns, the caveat names every vendor whose list was used and the
headline stops calling it all Claude Code:

```bash
caprock report              # a block for a post
caprock report --markdown   # the same facts as a table
caprock report --json       # machine-readable
```

```
$9,704 of Claude Code at API list prices on a $200/month plan — 41.6× the fee.
Priced from captured tokens at Anthropic list prices — what the same work would
have cost through the API. Not a bill, not a discount received, and not money
back: without the plan I would not have run this much.

2026-07-19 → 2026-08-22 · 33 active days
paid $233.33 over that window · same usage at API list $9,704
59,578 turns · 57 sessions · 26 projects
99% cache hit · 89% of input cost cut by cache
15,701,665,082 tokens read from cache · 128,597 fresh input
```

The caveat is part of the output, on every shape, because the number is not a
bill and not money saved — it is what the same work would have cost through the
API, and it is quotable enough to be worth making hard to quote without that.
The multiple compares your usage against the plan fee **for the window that was
measured**, so the report also prints the fee it divided by, with cents, so the
division checks out on sight. The raw token counts sit under the cache
percentages: they are what those percentages are computed from, and they are the
half of the cache story a reader can picture. Set your plan in
the dashboard header first; with no plan stated, `caprock report` says so and
shows no multiple rather than guessing one. The plain block and the table end
with a link to caprock.dev, tagged `?ref=cli-report`; `--json` carries none.

It reads from the running daemon and only issues GETs. Numbers move as you work,
so re-running it is the point — a figure you pasted last month is a figure about
last month.

## Is it Caprock?

`caprock doctor` prints what Caprock itself costs your machine — memory and
CPU of the daemon, the app and its window, and the terminal holders; the data
directory on disk; the daemon's own disk reads and writes — and flags a second
daemon, a second app, orphaned terminals and a nearly full disk. It works
with no daemon running and exits 1 when something is flagged. Orphaned idle
terminals and an oversized write-ahead log are cleaned up on their own, and the
report says when. Details: [doctor.md](doctor.md).

## Take the record out

Every agent Caprock reads — Claude Code, Codex, OpenCode, Gemini CLI, DeepSeek, Hermes, Cursor —
lands in the same tables with the same columns. `caprock export` writes one of
them out, for a spreadsheet, a notebook or your own warehouse:

```bash
caprock export --since 30d > events.tsv           # one row per turn and tool call
caprock export sessions --format csv --out s.csv  # one row per session
caprock export --agent codex --format jsonl       # one agent, as JSON lines
```

It reads the database read-only, so it works with the daemon stopped. The
columns, what each agent's source maps to, and what is deliberately left out are
in [`schema.md`](schema.md). The record also outlives the agents' own:
Claude Code removes its transcripts after 30 days by default, and Caprock
keeps what it read from them.

A session you do not want counted — a test run, say — comes out with *Remove
from Caprock* on its page, or in bulk from the terminal. It lists first and
removes only with `--yes`; a removed session is never read back in:

```bash
caprock sessions rm --cwd-prefix /private/tmp/scratch        # what would go, and its cost
caprock sessions rm --cwd-prefix /private/tmp/scratch --yes  # remove them
```

A script can start a session and hand you a link to it: `caprock new` starts
one in a folder, with a name and a first prompt, and prints a link that opens
it in Caprock on your phone (while access from anywhere is on), where you can
answer it. Post the link wherever you read on your phone; tapped there, it
opens the Caprock app, or the phone's page in the browser you paired.

```bash
caprock new --cwd ~/code/shop --name "Fix checkout" --prompt "The checkout test fails; fix it"
git diff | caprock new --cwd . --name Review --prompt-file - --json
caprock new --cwd . --name Docs --prompt "Update the README" --open
```

`--open` also makes it an open tab in the Caprock app on this computer, in the
background (the tab you are on stays in front), so it is under Continue on
your phone too; with no Caprock window open, the tab opens the next time one
does. `--json` prints `{session_id, name, cwd, link, local_link}`, and
`open_tab: true` with `--open`. Exit codes: 3 when
Caprock is not running, 4 when bypass mode still needs its one-time consent in
Caprock, 2 for a wrong flag or folder.

## Ask Caprock from your agents

`caprock mcp` is a read-only [MCP](https://modelcontextprotocol.io) server, so
the agent you are working with can look things up instead of you pasting them:
"did we decide this before?", "which session explained the SSO change?", "what
has this repository cost this week?", "is CI green?".

It is also a **Claude Code plugin**, from the plugin marketplace in this
repository:

```bash
claude plugin marketplace add dspv/caprock
claude plugin install caprock@caprock
```

Or add the server yourself:

```bash
claude mcp add caprock -- caprock mcp      # Claude Code
codex mcp add caprock -- caprock mcp       # Codex
```

It reads the running Caprock over loopback and opens no port; no tool can type
into a session, start or stop one, or change a setting. The tools, what each
returns and what is redacted are in [`mcp.md`](mcp.md); Settings →
2nd Brain → *Use Caprock from your agents* has the commands with a copy button.

**Building a product on Caprock?** The MCP tools, the pricing table and the
relay are versioned contracts with a deprecation promise:
[`building-on-caprock.md`](building-on-caprock.md).
