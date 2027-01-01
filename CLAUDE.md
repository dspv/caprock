# Caprock — Context for AI Agents

## What this is

Caprock is a local, open-source mission control for Claude Code: a single static Go binary runs a loopback daemon that captures every `claude` session on the machine (Claude Code hooks via a tiny shim + transcript tailing), normalizes it into one event stream in SQLite, and serves a dense React dashboard — live activity, per-repo cost, token burn, loop alerts, the prose Claude actually wrote (searchable across sessions), spawning/typing into sessions, and a verified multi-agent orchestrator. Local-first, zero servers, Apache-2.0, free for solo use.

**Status: released.** All three phases are built and green on
the 3-OS CI matrix; Orchestrate = hive, tasks board, Stop-loop, orchestrator
agent, verification-before-done, approvals. The Phase 2 tag gate — a
real-`claude` unattended run with hooks — passed. Caprock is free for one
person, all of it, with no licence key; only cloud services are paid — the
ready server and 2nd Brain Cloud — and the team tier
([ADR-022](.ai/08-decisions.md), amended 2026-11-27 and 2026-11-30). Which version is current is what `git
describe`, the releases page and `CHANGELOG.md` answer — rule 9 below is why
this line does not. See `.ai/14-build-status.md`.

## Repository structure

- `.ai/` — full documentation, **source of truth**. Read before any task.
- Go-to-market (`.gtm/`) and user feedback (`.fdck/`) live in the private site
  repo `cybrixcc/caprock-web`, not here: this repo is public.
- `cmd/`, `internal/` — Go daemon, CLI, hook shim (layout in `.ai/02-architecture.md`).
- `ui/` — React + Vite dashboard, embedded into the binary via `go:embed`.
- `app/` — the desktop app, a Tauri v2 shell around that dashboard (`app/README.md`).
- `editor/vscode/` — the VS Code extension: one status bar item, its own version (`docs/RELEASING.md` § VS Code).
- `pricing/` — versioned model pricing table. `testdata/` — fixtures, fake `claude`.
- `scripts/` — `align-tables.py`, `check-links.py` (docs gates); `shots.py`, `feature-shots.py`, `refresh-shots.sh` (the documented screenshots); `pace-chart.py` (the README's per-month chart).
- `docs/` — human-facing docs; the spec-migration audit record.
- `changes/unreleased/` — one changelog fragment per PR. **Never edit
  `CHANGELOG.md`'s `[Unreleased]`**: add `changes/unreleased/<slug>.md`
  (format in `changes/README.md`); the release assembles them with
  `scripts/changelog.py`.

## How to get context

Read `.ai/00-index.md` first — its table maps every doc to when you'd read it
(the one home for that map). Then read the one file your task needs, not the
whole corpus. Contributing? See [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Non-negotiable rules

1. **Phase order is the product: Observe → Control → Orchestrate.** Phase 0 must be useful on sessions the user starts themselves; control and orchestration are additive. Skipping ahead builds a runtime nobody adopts.

2. **No task is done with a red Windows CI job. No exceptions.** Cross-platform reliability is the moat.

3. **The shim never breaks a user's Claude session.** Every error path is silent `exit 0` within 1s.

4. **All data stays on the machine.** Loopback listeners only, no telemetry,
   nothing readable ever sent to Caprock. The only outbound calls are the
   release check and integrations the user turns on — Telegram, GitHub,
   Gemini, and access from anywhere, whose relay carries only end-to-end
   ciphertext ([ADR-058](.ai/08-decisions.md)): each off by default,
   revocable, to a destination the user chose, and saying where it is
   switched on what it sends ([ADR-047](.ai/08-decisions.md)). The release
   check asks caprock.dev, which reads GitHub, and GitHub itself when
   caprock.dev does not answer: a plain GET with no body, version or
   identifier. caprock.dev counts how many copies check each day by one hash
   of the IP address a day, under a random salt made for that day, hash and
   salt deleted after two days, the address itself never stored; only the
   day's count is kept ([ADR-130](.ai/08-decisions.md)). Three more,
   each only on the user's click, to caprock.dev, after the screen names
   what goes, and nothing sent automatically: a survey answer
   ([ADR-062](.ai/08-decisions.md)); a bug report or message the user
   wrote, with the screenshots they attached, an email or Telegram name if
   given, the version and the OS — to Caprock support, never GitHub
   ([ADR-073](.ai/08-decisions.md)); and
   the share card the user chose, the picture alone, when they press X,
   Threads or LinkedIn, so the post's link shows it — removable from
   Settings ([ADR-086](.ai/08-decisions.md)). And one download, on the
   user's click in Settings → Voice input on Windows and Linux: the voice
   model from huggingface.co, its SHA-256 checked against hashes built into
   the app, nothing sent with it ([ADR-104](.ai/08-decisions.md)). And
   tools a computer the user linked needs, only when a join key's plan the
   user ticked or an Install click asks for them, on that computer and for
   that user only: Node.js and the GitHub CLI on Windows, Codex on Linux and
   on a Mac without npm, each from its maker alone — nodejs.org, or
   github.com and its release-assets host — kept only when its SHA-256 is
   the one its maker lists, nothing sent with them and nothing bundled into
   Caprock ([ADR-108](.ai/08-decisions.md), amended 2026-12-10). And
   Talks, with a person the user invited or whose invitation they
   accepted: their two Caprocks exchange, through the relay as end-to-end
   ciphertext, only what the Talk lists as sent — the messages the user's
   agent wrote, past redaction, what the user typed or sent from a hold, the
   artifacts and outcome cards shared, and their side's cost total unless
   switched off — never their Second Brain, sessions or files themselves;
   Remove ends the link from either side ([ADR-110](.ai/08-decisions.md)).
   And to the user's own linked computer only, through that link as
   end-to-end ciphertext, while Settings → Computers says so (on by
   default): the Git name and email and the GitHub and GitLab CLIs' sign-ins
   on the computer they work on, handed to the same CLIs there, never
   stored or logged by Caprock, removable from that computer's page
   ([ADR-113](.ai/08-decisions.md)); and, the same way, the files and
   folders the user drops onto a session running on that computer, into
   that session's folder there — only what was dropped, only on the drop
   (issue #1346); and, the same way, only when the user presses *Move* for one session, after the
   screen says what goes: that session's conversation, the commits of its
   branch the other computer lacks and its uncommitted changes, to the
   computer the user picked or back from it — never files git ignores,
   another session or anything outside that checkout
   ([ADR-137](.ai/08-decisions.md)).
   And between the user's own computers only — those they ticked under *My
   computers*, both ways — through that link as end-to-end ciphertext: which
   sessions are live there, asked when an agent looks for one on them; a
   message one session leaves another, with the sender's name, repository and
   checkout path; and a task the user approved, with its reason, the prompt
   that led to it, and how it went ([ADR-123](.ai/08-decisions.md),
   [ADR-127](.ai/08-decisions.md), amended 2026-12-30).
   And to that same linked computer only, through that link as end-to-end
   ciphertext, only on the user's tick in a join key's plan or a click on
   that computer's page (off unless ticked; *Set it up like this computer*
   starts ticked for what this computer has): the shell dotfiles minus the
   lines flagged as secrets unless the user includes them, the sources of
   the Oh My Zsh plugins and themes (a git address and commit, or the
   files), iTerm2's preferences and dynamic profiles, and the AWS, Hetzner
   Cloud and Cloudflare Wrangler profile files — never stored or logged by
   Caprock, removable from that computer's page; that computer then fetches
   Oh My Zsh and those plugins from their own git addresses, iTerm2 from
   iterm2.com and Nerd Fonts from github.com, the last two kept only when
   their SHA-256 is the one their maker publishes, nothing sent with them
   ([ADR-129](.ai/08-decisions.md)).
   And a ready server, only on the user's click in Settings → Servers →
   Get a ready server: caprock.dev receives the order's number, its size,
   monthly or yearly, and the new server's setup script with a one-time key inside, keeps the
   script encrypted until the server is created and deletes it then, and is
   asked that order's progress while it is listed — never a session, file or
   prompt ([ADR-114](.ai/08-decisions.md)). And, only when this computer is
   overloaded and at most once a week, one question to caprock.dev — whether
   ready servers are on sale — with nothing sent ([ADR-114](.ai/08-decisions.md)).
   And 2nd Brain Cloud, the paid cloud service, once the user subscribes
   and confirms they saved the recovery key made on the machine: 2nd
   Brain's memories and links — a copy a day, kept 30 days, and the changes
   each of the user's computers passes the others through it — encrypted on
   the machine under that key, which never leaves it, go to caprock.dev,
   which keeps only ciphertext, its size and time, and keeps it at least 30
   days and at most 90 days after the subscription ends, then deletes it
   from the cloud — never sessions, prose or Obsidian notes.
   Each upload carries a random subscription token made on the machine:
   caprock.dev checks by its hash that a subscription is paid and never
   records which copies it pays for; Stripe knows the buyer's email for
   billing, and the owner is told of each purchase and cancellation by plan
   and price only. Delete from the cloud removes every copy
   ([ADR-119](.ai/08-decisions.md)).
   And a Caprock Teams server, once the user enrols this computer in it with
   the address and token their team gave them: per session and hour, the
   agent, model, tokens, cost, re-reads and loop alerts by tool name, with
   the repository remote, branch, folder name, commit hashes (and, per repository, the numbers and times of the pull requests merged into its default branch that hold them, which cloud agent opened one, and its tags, a tag's name hashed with the branch), a random id
   made for this team, a random person code made on the user's first
   computer and shared by their other computers (no name or email in it),
   and the Git email — the branch and folder name sent
   hashed, the email left out, or a repository excluded, when the user
   chooses — sent directly to that server, never to caprock.dev; and, only
   on the user's click for each one, a memory they chose to propose to the
   team, after the screen shows its text, with the team memories it
   contradicts and why, and the rules they picked from a repository's
   instructions files (CLAUDE.md, AGENTS.md and the like), after their text is
   shown. Never prompts, replies, tool input or output, commands, other files
   or commit messages. From the server come the team's rules and approved memories, given to agents here while that
   switch is on; `caprock team leave` stops both and removes them from this
   computer ([ADR-120](.ai/08-decisions.md)).
   And Omi, once the user connects it in Settings → Omi, signing in on Omi's
   own page or pasting an Omi MCP key: to api.omi.me only, the sign-in or key
   and what to read (which page of memories and, unless the user left or
   switched them off, of conversation summaries and to-dos: how many, where
   the last page ended, since when), every 30 minutes, on Read now and right
   after connecting; which conversation's transcript, when the user or their
   agent opens it — and the sign-in's code and hourly renewal. Back come the
   user's Omi memories, conversation summaries and to-dos, kept on this
   computer only, never passed to their other computers or 2nd Brain Cloud;
   a transcript is shown and not kept; nothing is ever written to Omi.
   Disconnect deletes the sign-in and offers to remove what came
   ([ADR-128](.ai/08-decisions.md)). An Omi to-do becomes a GitHub issue only
   on the user's click, with the title and text the form shows, in the
   repository they pick, through the GitHub connection they made.
   And Pocket, once the user pastes a Pocket API key in Settings → Pocket: to
   public.heypocketai.com only, the key and which page of recordings to list,
   and which recording to open for its summary (never its transcript), every
   30 minutes, on Read now and right after connecting. Back come the
   recordings' titles, summaries and action items, kept on this computer only,
   never passed to their other computers or 2nd Brain Cloud; nothing is ever
   written to Pocket. Disconnect deletes the key and offers to remove what
   came ([ADR-128](.ai/08-decisions.md), amended 2026-12-19).
   And the user's own API for 2nd Brain, once they give its address and
   model in Settings → 2nd Brain → Read with and choose it: to that address
   only, what 2nd Brain's reads send the user's own agent otherwise — a
   finished session's prompts and answers, and the memories they are
   compared with — with the user's key, and one word when they press
   Check; never chosen by Auto, no redirect followed, Remove deletes the
   address and the key ([ADR-138](.ai/08-decisions.md)).
   And a live link, only on the user's *Make the link* for one session, after
   the screen says what goes: to the browsers of the people who open it and
   give a name, through the relay as end-to-end ciphertext — that session's
   prompts and replies past redaction, one line per tool call, its title,
   project folder's name, agent, model and status, and its cost if allowed —
   never tool output, file contents, the terminal or another session, until
   it ends (24 hours unless changed), the user removes a viewer or stops
   sharing ([ADR-132](.ai/08-decisions.md)). And to the user's own Teams
   server only, when they press *Confirm who I am* for a teammate's live
   link: a hash that names the link to its owner alone, for a signed word on
   who they are.

5. **English only, in every file.** Code, comments, docs, data, commits, PR
   titles and descriptions: no Russian and no other language. A quote from a
   user or the owner is translated, with a note that it was. Drafts in other
   languages (a Habr article, a Telegram post) live outside the repo. Test
   input whose point is non-English text (rune clipping, case folding, width)
   uses Greek, Japanese, accented Latin or emoji — never Cyrillic, which
   `make lang-check` (in `make check` and CI) rejects outside the generated
   `internal/api/dist`. Conventional Commits with scope.

6. **No invented numbers anywhere public** — prices, costs, forecasts, performance claims. Measured or sourced with a date; otherwise an open question in `.ai/12-risks.md`. Forecasts are labeled estimates.

7. **We never signal or type into a process we did not start.** The one
   exception is the doctor's stop: a direct, per-item, confirmed user action,
   never automatic ([ADR-059](.ai/08-decisions.md)).

8. **Contracts, DDL, and pricing change only together with `.ai/03-contracts.md`, a migration, or a `pricing_version` bump — in the same commit.**

9. **Keep the docs current as you build.** A change to behaviour lands with its
   documentation change in the same commit.

   **Never write the current version into prose.** It was in three places, all
   of them saying "v0.1.0–v0.15.1 are all tagged and published" three releases
   after that stopped being true. A number that has to be synced is a number
   that will be wrong; `git describe`, the releases page and `CHANGELOG.md`
   already answer the question. Naming a version to date a decision — "the
   v0.17.0 audit found" — is a historical fact and stays.

10. **Every task ends green** (`go vet`, `go test`, lint, UI typecheck/tests, `make check`) locally before push and in CI on three OS. Ongoing changes are focused PRs to master (the T0–T25 build is complete; see [ADR-014](.ai/08-decisions.md)).

11. **No public page says a paid tier is a pilot, unbuilt or coming soon.** The
    team tier is presented as the product (owner decision, 2026-09-30). "Not
    built" in `.ai/` is internal build status — it never travels to the site,
    README, press kit or any copy. Rule 6 still holds: example figures are
    labelled as examples; the product is not.

12. **A shortcut change is checked on Windows and Linux in the same PR.** Every
    key shown goes through `keys()` in `ui/src/lib/appkeys.ts`; the *every
    listed shortcut, on every OS* test presses each `SHORTCUTS` row as
    Windows and Linux spell it. A new chord that collides off macOS with the
    terminal or another command gets its own spelling there, not a shrug
    (owner, 2026-10-11).

13. **Tests hold on a slow, loaded machine and in any order; PRs land one at a
    time.** No wall-clock asserts, every e2e spec owns its state, one golden
    file per item, small changes and small features in one batch PR, big features alone
    — see `.ai/13-testing.md` § Tests and PRs that survive a parallel, loaded
    pipeline.

## Dev commands

```bash
make help        # list targets
make dev         # daemon on :22776 + vite dev server on :5173
make test lint   # go + ui tests and linters
make smoke       # the Phase 0 DoD scenario with the fake claude
make docs-fmt    # tight-align all markdown tables (run after editing any table)
make check       # docs + lint + tests + smoke (the CI gate, minus the OS matrix)
```

## Tables

All markdown tables must be tight-aligned (each column padded to its longest value, separator exactly that width, no trailing whitespace). **Never align manually** — run after editing:

```bash
make docs-fmt
```

**Tables are for short enumerable values only.** If a cell needs a full sentence or more, do not use a table — rewrite it as a bulleted list with a bold lead-in per item. Wide prose-in-cells tables are unreadable in diffs and terminals.
