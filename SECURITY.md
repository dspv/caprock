# Security Policy

## Reporting a vulnerability

Please report privately via GitHub's **Report a vulnerability** button
(the repo's **Security** tab → **Advisories**). Do not open a public issue for
security bugs.

Caprock reads untrusted transcripts, writes to your Claude Code configuration
and can start processes, so reports are welcome. Include repro steps and your
OS + version.

## What leaves the machine

The daemon listens on `127.0.0.1` only. Integrations and services connect when
you enable or use them. One automatic availability check can contact caprock.dev
when this computer is short of memory; it sends no user data. The release check,
once you turn it on, asks caprock.dev too. The details are
listed below.

- **Release check** (`update_checks` in Settings, off until you turn it on)
  asks `caprock.dev`, which reads GitHub, for the latest release, every 15
  minutes and when you come back to the window. When caprock.dev does not
  answer, it asks `api.github.com` instead. The request is a plain GET: no
  body, no identifier, no version, nothing about you or your work.
  caprock.dev counts how many copies check each day: it keeps one hash a day
  of the IP address, under a random salt made for that day, deletes the hash
  and the salt after two days, never stores the address itself, and keeps
  only the day's count. Turn it off in Settings → Updates & privacy →
  Updates ([ADR-130](.ai/08-decisions.md)).
- **Gemini questions** go to `generativelanguage.googleapis.com` with your own
  key, only when you send one. This one carries content: the text you typed.
  The key is the one you enter on the dashboard, or `GEMINI_API_KEY` in the
  environment, which takes precedence ([ADR-025](.ai/08-decisions.md)).
- **The weekly report** sends a message to `api.telegram.org` through a bot you
  created. It carries figures you already see on the dashboard — never a
  prompt, a reply, tool output or a file path. With no bot token configured
  there is no timer at all ([ADR-024](.ai/08-decisions.md)).
- **What you send to caprock.dev with a click.** Each is one request, only
  when you press its button, and the screen says
  what goes first: a survey answer ([ADR-062](.ai/08-decisions.md)), a bug
  report you wrote ([ADR-073](.ai/08-decisions.md)), and a share card — the
  picture alone — when you press X, Threads or LinkedIn in a share sheet, so
  the post's link shows it ([ADR-086](.ai/08-decisions.md)). A shared
  picture can be removed from caprock.dev under Settings → Updates &
  privacy → Privacy; the
  social site may keep the preview it already fetched.
- **A ready server** (Settings → Servers → Get a ready server). When you
  press **Continue to payment**, `caprock.dev` receives the order's number,
  its size, monthly or yearly, and the new server's setup script, which holds a one-time key
  for it to join this computer; caprock.dev keeps the script encrypted until
  the server is created and deletes it then. While the order is listed in
  Settings, Caprock asks caprock.dev for its progress, by that number. Your
  sessions and files never go there. The server itself is ours, on our
  hosting account: we, and the hosting company, can read what is on it, as
  with any server you rent ([ADR-114](.ai/08-decisions.md)). Separately, only
  when this computer has been short of memory on 3 of the last 7 days and
  at most once a week, Caprock asks `caprock.dev` one plain question —
  whether ready servers are on sale — sending nothing with it.
- **2nd Brain Cloud** (paid: Settings → 2nd Brain, or the offer's
  *Subscribe*). Subscribing makes a random subscription token on this
  computer, kept in the login keychain (or a 0600 file), apart from the
  recovery key, and opens Stripe's payment page with only the first 32 hex
  characters of the token's SHA-256 as the reference. Stripe knows your
  email for billing. The backup server only checks that a subscription is
  paid; it never records which backups it belongs to: the site's records
  hold that hash, the plan and its dates, and nothing else, and each upload
  carries the token, which the server hashes and checks and does not keep.
  The owner gets a Telegram line on each purchase, renewal, cancellation
  and failed payment with the plan and price only. Then the backup itself:
  turning it on makes a recovery key on this computer, shown once and kept
  in the login keychain (or a 0600 file where there is none); nothing is
  uploaded until you confirm you saved it. After a change and at most
  every 6 hours, `caprock.dev` receives the brain's memories and links
  encrypted with XChaCha20-Poly1305 under a key derived from the recovery
  key, which is never sent, and keeps a copy for each of the last 30 days.
  Every few minutes each of your computers with the same key uploads its
  changes, sealed the same way, and takes in the others', so they stay one
  brain even when one is off; the paid token is kept there too, sealed, so
  your other computers use the same subscription. caprock.dev sees
  ciphertext, its size and time, and an account id that is a hash of a
  token derived from the same key: no email, no login, nothing that names
  you. Sessions, prose and Obsidian notes are never in it. Without the
  recovery key nobody, Caprock included, can read or restore it, and a
  lost key cannot be reset. If the subscription ends, sync stops and the
  copies stay readable at least 30 days and at most 90 days, then are
  deleted from the cloud only (your computers keep all of 2nd Brain); *Delete from the cloud* removes
  every copy at any time ([ADR-119](.ai/08-decisions.md)).
- **The voice model** (the desktop app on Windows and Linux) is downloaded
  from `huggingface.co` only when you press **Download voice model** in
  Settings → Look & input → Voice input: one public file, from the whisper.cpp project's
  repositories pinned to a commit, its SHA-256 checked against hashes built
  into the app before it is used. The request carries nothing about you,
  and your voice is recognised on the computer and never sent
  ([ADR-104](.ai/08-decisions.md)).
- **Omi**, once you connect it in Settings: `api.omi.me` only, every 30
  minutes, on **Read now** and right after connecting. It gets your sign-in
  or key and what to read: which page of memories, conversations and to-dos,
  since when, and which transcript when you or your agent opens one. Nothing
  is written to Omi, and what comes back stays on this computer
  ([docs/omi.md](docs/omi.md), [ADR-128](.ai/08-decisions.md)).
- **Pocket**, once you paste its API key in Settings:
  `public.heypocketai.com` only, on the same schedule. It gets the key,
  which page of recordings to list and which recording's summary to open,
  never a request for the transcript. Nothing is written to Pocket, and what
  comes back stays on this computer ([docs/pocket.md](docs/pocket.md),
  [ADR-128](.ai/08-decisions.md)).
- **Your own API for 2nd Brain**, once you give its address and model in
  Settings → 2nd Brain → *Read with* and choose it: that address only, with
  your key. It gets what 2nd Brain's reads otherwise send your own agent: a
  finished session's prompts and answers, and the memories they are compared
  with. *Check* sends it one short question with nothing of yours. A redirect
  is never followed, the key is kept in the login keychain or a file only you
  can read, and **Remove** deletes both
  ([ADR-138](.ai/08-decisions.md)).
- **Caprock Mail**, once you add an account: the mail servers of that
  account, with its password or sign-in, to read, send and file your mail.
  Pictures in a message load from their own addresses only when you press
  *Load images* or switch that on. With Mail's AI on, sorting sends the
  sender, subject and start of each conversation to the AI provider you
  chose, and a summary or a draft reply sends that conversation's text when
  you ask for one. None of it goes to Caprock
  ([docs/app.md](docs/app.md)).
- **Tools for a new computer**: when a join key you made asks for one, or
  you press Install for it — Node.js or the GitHub CLI on Windows, Codex on
  Linux or on a Mac without npm — Caprock on that computer downloads it from
  its maker only — `nodejs.org`, or `github.com` and GitHub's
  release-assets host — checks its SHA-256 against the checksum file the
  maker publishes beside it, and installs it for that user only. The
  requests carry nothing about you, and nothing is bundled into Caprock
  ([ADR-108](.ai/08-decisions.md), amended 2026-12-10).
- **Files you drop onto a session on another computer** of yours go to
  that computer only, through your end-to-end encrypted link, into that
  session's folder: only what you dropped, only when you drop it.
- **A session you continue on another computer** of yours goes there, or
  comes back from it, only when you press *Move* for that session, after the
  screen says what goes: its conversation, the commits of its branch that
  computer does not have, and its uncommitted changes, through your
  end-to-end encrypted link. Files git ignores, `.env` among them, stay.
  Caprock removes the packed copy on both computers when the move ends
  ([ADR-137](.ai/08-decisions.md)).
- **Your terminal and cloud CLI profiles, to another computer of yours**,
  only when you tick *Terminal like this one* or *Cloud CLI profiles* in a
  join key's plan or press **Bring** on that computer's page — never by
  itself — through your end-to-end encrypted link to that computer alone:
  your shell dotfiles (`.zshrc`, `.zprofile`, `.zshenv`, `.p10k.zsh`,
  `.aliases`) without the lines that look like keys unless you include them
  one by one, where each custom Oh My Zsh plugin and theme comes from (its
  git address and commit, or its files), iTerm2's preferences and dynamic
  profiles, and your AWS, Hetzner Cloud and Cloudflare Wrangler profile
  files. *What goes* names them, never a value; Caprock does not store or
  log their contents on either computer; that computer writes the profiles
  readable by you only, keeps any file it replaces as
  `<name>.caprock-backup`, and **Remove from <name>** puts them back. That
  computer then downloads Oh My Zsh and those plugins from their own git
  addresses, iTerm2 from `iterm2.com` and Nerd Fonts from `github.com`, the
  last two kept only when their SHA-256 matches the one their maker
  publishes; nothing about you is sent with those requests
  ([ADR-129](.ai/08-decisions.md)).
- **LAN access** (`caprock up --lan`, or the switch in the dashboard) opens a
  second listener on one private address of this machine, never `0.0.0.0`.
  See [Other devices](#other-devices).
- **Open on my phone** (phone mode, a local dev server's page) opens a
  listener for that one dev server on one private address, on a random port,
  until you stop it, 30 minutes pass unused, 8 hours pass, or Caprock quits.
  It sends nothing anywhere; it lets a phone on your network in, with the
  link. See [A dev server on your phone](#a-dev-server-on-your-phone).

- **Share live view** — only after *Make the link*, for one session at a
  time. People who open the link and give a name get, through the relay as
  end-to-end ciphertext: that session's prompts and replies past redaction,
  one line per tool call, what it waits for, its title, project folder's
  name, agent, model and status, and its cost if you allow it. Never tool
  output, file contents, the terminal, your home folder's path or another
  session. The link has relay keys of its own and ends
  after 24 hours unless you pick another time, on *Stop sharing*, or when
  access from anywhere is turned off. Redaction does not know every secret.
  Anyone with the link can watch, and a name on it is only typed. Nobody can
  type unless you let them, one person at a time, and only a person your
  Teams server confirmed: *Can suggest* (you send each message or not) or
  *Can control* (messages, and Yes or No to what the agent asks: that is
  running commands on this computer). Each input is kept with its author's
  name in a log on this computer for 90 days, sent nowhere. When you press
  *Confirm who I am* for a teammate's link, your Teams server is sent
  `link`, a hash of that link's id and key, and signs who you are. Threat
  model: [`.ai/30-share-live.md`](.ai/30-share-live.md)
  ([ADR-132](.ai/08-decisions.md)).
- **Caprock Teams** — only after `caprock team join <server>` with the
  address and token your team's admin gave you; until then nothing of Teams
  runs. The daemon then POSTs, every five minutes when something changed, to
  that server alone (https, or http to localhost), never to caprock.dev:
  per session, model and hour — agent, model, turns, token counts, cost at
  list price, unpriced turns, re-read cost, the hashes of commits made in
  that hour by your Git email, and loops by tool name with call count and
  re-read cost (never the command); and, per repository, the numbers and
  times of the pull requests merged into its default branch that hold those
  commits, which of the hashes went into each, which cloud agent (Claude,
  Codex, Copilot, Cursor, Devin or Jules) opened one when your GitHub
  connection shows it, and the default branch's tags
  with their commit hashes (a tag's name hashed when branch names are) — with the session id and times,
  the repository's web URL, the branch, the folder's name (never its path),
  the Git `user.email`, and a random id made at joining for this team only.
  At joining and with every report it also sends a random person code (16
  random bytes, no name or email in it) made on the first computer you join;
  your other computers join with the same code (`caprock team join
  --same-as <code>`, or `&person=<code>` on the join link) so the server
  counts them as one person. `caprock team status` shows it.
  `--hide-branch` and `--hide-dir` send those names hashed, `--hide-email`
  leaves the email out, `caprock team exclude` leaves a repository or folder
  out, and folders labelled Personal are never reported. The report has no
  field for a prompt, reply, tool input or output, command, file or commit
  message; `teamapi/fields_test.go` lists every field that may leave and fails
  on a new one. `caprock team preview` prints the next report byte for byte,
  `--last` the last one sent; Settings → Teams, which exists only after
  joining, shows the same and holds every switch. The machine secret is in the login keychain
  (else a 0600 file). `caprock team leave` asks the server to delete this
  computer's rows and forgets the server here
  ([ADR-120](.ai/08-decisions.md)). While *Receive* is on, the team's rules
  come down (`team-rules.json`, 0600) and are given to agents at session
  start as plain text in their context — written by your team's admin, so
  read them with `caprock team rules`; they are never synced to your other
  computers or backed up, Receive off removes them, and leave deletes them.
  The team's approved memories come down the same way (`team-memories.json`,
  0600) and agents find them when they search 2nd Brain, marked as the
  team's; `caprock team memories` lists them. Two things with words in them can
  go up, and only when you send them. One is a memory you propose, with *Propose to
  <team>…* on its card or `caprock team propose`. The form shows all of it
  first: kind, title, text, the repository's web address and, when you pick
  one, the team memory it would replace; and, when your own agent found that it
  contradicts one of the team's, which and why. The other is a rule: `caprock
  team rules import` shows each rule in your repository's CLAUDE.md, AGENTS.md
  and the like in full, and sends the ones you pick. Memories from folders labelled
  Personal, from what you excluded, and from Omi, Pocket or Obsidian cannot be
  proposed, and text that looks like a password or key is refused.

The licence key is checked offline; activating it calls nothing
([ADR-022](.ai/08-decisions.md)).

## What Caprock stores, and where

**Your prompts and the agents' responses are stored in cleartext** in the local
SQLite database at `<data_dir>/caprock.db`. That is what the product is: the
Memory screen searches the prose across every session, which is only possible
because the text is on disk in readable form. Nothing is encrypted, and the
sessions' own text is not redacted.

The practical consequence: **anything that appears in a prompt, a tool result,
or a response is written to that file** — including secrets that happen to pass
through a session, such as an API key echoed by a command or pasted into a
prompt. Caprock does not strip credentials from the recorded sessions. Treat
the database as being as sensitive as the sessions it recorded.

2nd Brain's memories are the exception, because they are handed on to
later sessions and, if you set it up, to agents over MCP: before a memory is
saved, and in the text sent to be read, API keys, tokens, private keys, card
numbers, IBANs and labelled passwords, secrets and bank account numbers are
replaced with a placeholder such as `[redacted: card number]`. MCP answers go
through the same filter. It catches values that look like these, not every
secret.

The rest of `<data_dir>`:

- `config.json` — settings, plus the licence key, the Gemini key and the
  weekly-report bot token when you set them. They are write-only over the API: never returned to
  the dashboard and never written into an error.
- `runtime.json` — the port and a random per-run token that local clients use
  to authenticate.
- `devices.json` — paired devices and their tokens.
- `trust-grants.json` — the folders Caprock marked as trusted, so they can be
  revoked (see below).
- `paste/` — images and files you paste or drop into a terminal on the
  dashboard.
- `chats/` — working folders for chats, sessions started to ask something rather than to work on a repository, and the files they write. The dashboard lists those files and serves them only from inside the chat's folder (symlinks resolved), with `nosniff` and a `sandbox` Content-Security-Policy, so a chat's HTML runs no script and has no origin; it is drawn in an iframe with `sandbox=""`. Deleting a chat deletes its folder.
- the log.

Where `<data_dir>` is per OS is documented in
[`.ai/08-decisions.md` § ADR-013](.ai/08-decisions.md).

### File permissions

On macOS and Linux, Caprock restricts the files it owns to the current user:

- the data directory itself is `0700`
- `config.json`, `runtime.json`, `devices.json` and the log are `0600`
- `caprock.db` and its `-wal` / `-shm` siblings are `0600`, applied on every
  daemon start — so a database created by an older version, which inherited the
  process umask (typically `0644`, world-readable), is tightened the next time
  the daemon opens it

On Windows there are no POSIX mode bits; access is governed by the ACL the files
inherit from the per-user data directory.

If Caprock cannot set these modes — a network share or a container volume that
does not support them — it logs a warning and keeps running rather than
refusing to start.

### Deleting your history

The database is a single file. Stop the daemon (`caprock down`) and delete
`caprock.db` along with its `-wal` and `-shm` siblings; Caprock recreates an
empty one on the next start.

## What Caprock changes outside its data directory

Everything here is reversible, and Caprock records what it did so it can undo
exactly that ([ADR-020](.ai/08-decisions.md)):

- **`~/.claude/settings.json`** — the hook entries for the shim and, if you
  install it, the status line. Your other hooks are untouched. A backup is kept
  before each change; `caprock hooks uninstall` removes Caprock's entries and
  `caprock hooks restore` puts a backup back.
- **`~/.claude.json`** — when Caprock starts a session in a folder, it marks
  that folder as trusted so Claude Code does not stop at the trust prompt. The
  file is edited in place, preserving order and everything else in it.
  `caprock hooks uninstall` revokes the grants Caprock made and never one you
  made yourself.

The shim never breaks a session: on any error it exits silently within a
second.

## What Caprock puts into a session

- **The handoff.** When a new Claude Code session starts in a repository,
  Caprock answers its `SessionStart` hook with the last substantial passage an
  agent wrote in that repository in the past 14 days, at most 1,200
  characters. That text comes from your own transcripts, so it is as
  trustworthy as they are — a session that read hostile content could carry it
  into the next one.
- **Typing.** The dashboard types only into sessions Caprock started. A session
  you started in your own terminal is never written into; continuing it starts
  a second process on the same history (`claude --resume`).
- **Orchestrated workers** run unattended with
  `--dangerously-skip-permissions`, inside their own git worktree, and stop at a
  budget — $5 when the task names none. Files a worker writes are treated as
  untrusted input: ids are validated before they become paths, and a worker's
  branch is never force-reset over your commits.

## The local API

The daemon serves its REST API and dashboard on `127.0.0.1` with no login,
because reaching it requires being on the machine. That boundary does **not**
hold against a web browser: any page you visit while the daemon runs can send
requests to `127.0.0.1`, and the same-origin policy stops the page reading the
response — it does not stop the request being sent, or stop what the request
does.

Since several endpoints are genuinely dangerous (`POST /v1/agents` starts a
process, `/v1/agents/{id}/input` types into a live session, `POST /v1/paste`
writes a file), every request to `/v1` must show it came from the dashboard or
from a local client: cross-site fetches are refused on every method, the `Host`
must name this machine, and a state-changing request needs a JSON body or the
per-run token. A missing `Origin` header is **not** treated as trusted. The
layers are described in
[`.ai/03-contracts.md` § Cross-site request protection](.ai/03-contracts.md).

## Other devices

With LAN access on, a phone or tablet on the same network gets in only by
pairing: a six-digit code shown on this machine, single-use, valid five minutes
and burned after five wrong guesses. Everything except pairing itself requires
the device token, sent as a header and never in a URL.

A paired device is a reader, not a second owner. It may make only the reads on
an explicit allowlist; starting, typing into or stopping a session, changing
settings, the licence and pairing more devices are all refused. Revoking a
device takes effect on its next request. The decision to listen is not saved:
a restarted daemon is back on loopback only. Details:
[`.ai/03-contracts.md` § Who may connect](.ai/03-contracts.md) and
[ADR-029](.ai/08-decisions.md).

## A dev server on your phone

*Open on my phone* forwards to the one local dev server you pressed it on and
to nothing else: no other port, host or Caprock route. The QR carries a link
with 32 random bytes; opening it sets a cookie for that listener and drops the
token from the address, and every request without the cookie is refused
before it reaches the dev server. Anyone on the same network who gets the
link sees what the dev server serves, so share it as you would the page
itself. It is plain http on the network, as a dev server's `--host` is; it
listens on one named address, never `0.0.0.0`, and is never remembered across
a restart. Details: [ADR-087](.ai/08-decisions.md).

## Supported versions

The latest release.
