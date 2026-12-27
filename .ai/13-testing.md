# Testing — coverage, what it means, and where the gaps are

**Measured 2026-08-22** against master (after the bug-hunting pass) on macOS/arm64, Go 1.26.
Re-measure with `make test`; the per-package numbers below come from
`go test ./internal/... -cover`.

## The honest headline

**80.4% of `internal/` statements**, measured with the smoke tests included
(`go test -tags smoke ./internal/... -coverpkg=./internal/...`). A plain
`go test -cover` run reports lower, because the packages that need a running
daemon or a real subprocess are exercised by suites the default run skips.

## Per package

Numbers are from the default run. Where that understates a package, the "real"
column says what it is when the suite that actually covers it is included.

| Package            | Default | Real  | Notes                                                                                                                                                                                                                                                                                                         |
| ------------------ | ------- | ----- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `update`           | 91.4%   |       |                                                                                                                                                                                                                                                                                                               |
| `bus`              | 90.9%   |       |                                                                                                                                                                                                                                                                                                               |
| `opencode`         | 89.1%   |       | Fixtures from the real schema; live checks skip without it                                                                                                                                                                                                                                                    |
| `cost`             | 88.9%   |       |                                                                                                                                                                                                                                                                                                               |
| `shim`             | 88.7%   |       | Failure paths pinned; see below                                                                                                                                                                                                                                                                               |
| `gitdiff`          | 84.6%   |       |                                                                                                                                                                                                                                                                                                               |
| `loop`             | 84.3%   |       |                                                                                                                                                                                                                                                                                                               |
| `rollup`           | 82.6%   |       |                                                                                                                                                                                                                                                                                                               |
| `hooks`            | 82.3%   |       |                                                                                                                                                                                                                                                                                                               |
| `hookd`            | 81.9%   |       |                                                                                                                                                                                                                                                                                                               |
| `ptyman`           | 81.4%   |       | Windows path covered by the `ptyspike` job, not here                                                                                                                                                                                                                                                          |
| `termbuf`          | 97.0%   |       | Measured 2026-10-04                                                                                                                                                                                                                                                                                           |
| `ptyhost`          | 76.2%   |       | Measured 2026-10-04; the test binary plays holder and child, all three OSes                                                                                                                                                                                                                                   |
| `templates`        | 81.2%   |       | Measured 2026-10-15; a fake `gh` (`testdata/fakegh`), never the real one                                                                                                                                                                                                                                      |
| `relplan`          | 95.0%   |       | Measured 2026-10-15; a real clone in a temp dir, so all three OSes run git                                                                                                                                                                                                                                    |
| `remote`           | 80.8%   |       | Measured 2026-10-15; a real relay (`relaysrv`) and Host on loopback, phone and computer sides                                                                                                                                                                                                                 |
| `peers`            | 83.1%   |       | Measured 2026-10-15; a stand-in target behind a real Host; the real binary in the smoke                                                                                                                                                                                                                       |
| `cursor`           | 77.2%   |       | Measured 2026-11-16; a fixture chat redacted from the owner's real `state.vscdb` (every word, path and id replaced, every number kept), his `hooks.json` with the home path replaced, the real `cursor-agent --help`; `TestLiveEditorDatabase` reads the real database read-only when `CAPROCK_CURSOR_LIVE=1` |
| `hermes`           | 85.5%   |       | Measured 2026-10-15; fixture `state.db` from Hermes's own CREATE statements, no real rows; a drift check compares them with an installed Hermes                                                                                                                                                               |
| `hive`             | 81.2%   |       |                                                                                                                                                                                                                                                                                                               |
| `board`            | 81.0%   |       |                                                                                                                                                                                                                                                                                                               |
| `statusline`       | 80.6%   |       |                                                                                                                                                                                                                                                                                                               |
| `store`            | 80.3%   |       |                                                                                                                                                                                                                                                                                                               |
| `desktop`          | 78.9%   |       |                                                                                                                                                                                                                                                                                                               |
| `orchestrator`     | 78.1%   |       |                                                                                                                                                                                                                                                                                                               |
| `agents`           | 75.0%   |       |                                                                                                                                                                                                                                                                                                               |
| `narrate`          | 74.6%   |       |                                                                                                                                                                                                                                                                                                               |
| `api`              | 72.9%   |       |                                                                                                                                                                                                                                                                                                               |
| `config`           | 72.3%   |       |                                                                                                                                                                                                                                                                                                               |
| `ingest`           | 68.5%   |       |                                                                                                                                                                                                                                                                                                               |
| `service`          | 65.4%   |       | Pure file generation; the launchctl/systemctl layer is not shelled out in tests                                                                                                                                                                                                                               |
| `daemon`           | 22.8%   | 58.7% | `Run`/`newDaemon` are driven by the smoke suite on three OSes                                                                                                                                                                                                                                                 |
| `event`            | 0%      | —     | Type declarations only; no functions to test                                                                                                                                                                                                                                                                  |
| `version`          | 0%      | —     | A single version string                                                                                                                                                                                                                                                                                       |
| `cmd/caprock-hook` | 0%      | —     | Has its own suite that runs the built binary as a subprocess                                                                                                                                                                                                                                                  |
| `cmd/caprock`      | 27.9%   |       | CLI wiring; the commands it calls are covered in their packages                                                                                                                                                                                                                                               |

## What the number does not mean

**Coverage says a line executed, not that it was checked.** Six tests written
during the 2026-08-20 pass were green while proving nothing, and each was found
the same way — by breaking the production code on purpose and watching the suite
stay green:

- the shim's panic test passed with `recover()` deleted;
- the paused-write test asserted only the returned `(n, err)`, which a `Write`
  that forwards straight to the PTY also satisfies;
- the kill test waited on `Wait()`, but closing the PTY ends a POSIX child in
  ~100ms by itself;
- `TestRingSnapshotIsACopy` passed with the copy removed, because `write`
  rebuilds the slice with `append` rather than editing in place;
- the wildcard test searched for `100%`, where `100` already narrows the result
  to one note and the leak cannot show;
- the page-cap test ran at the endpoint with fewer rows than the cap, where
  every limit looks identical.

**The working rule: a test is finished when removing the code it covers turns it
red.** Not when it passes.

Two more ways the number misleads, both found on 2026-08-21.

**A linter can guard what no test can reach.** Three loops ignored `rows.Err()`, so a truncated scan passed for a complete one. `QueryContext` fails on the context before iteration begins, so the path is not reachable from a test at all; `rowserrcheck` in `.golangci.yml` is what keeps the check in place. Coverage of those lines was already 100%.

**Test setup can be weaker than the product.** In-memory databases ran with `foreign_keys` off while the on-disk one has always enforced them, so a test wrote `session_stats` for a session that did not exist and passed. Green tests were describing a database Caprock never ships.

The inverse also happens: a test can fail for a reason it creates itself. The
tailer's live-pickup test timed out for twenty seconds and read exactly like a
product bug, until a probe showed the cause was the test polling `GetStats`
every 10ms — `:memory:` SQLite has a single writer, and the read loop starved
the ingest it was waiting for. It now polls the tailer's own counter and passes
in 1.4s. Before reporting a red test as a defect, check that the test is not the
thing breaking it.

## Where a bug reaches the user, not just Caprock

Three packages carry a different class of risk, and their tests are written
accordingly — failure paths first, happy path left to the smoke suite.

- **`shim`** runs inside every hook of every Claude Code session on the machine.
  A panic or a stall here breaks the user's session, not a dashboard panel
  (rule 3). Covered: no daemon, a stale `runtime.json` pointing at a dead port,
  a corrupt one, malformed and oversized stdin, a hung daemon, a non-200, a
  non-JSON reply, and a panic inside `Run`. Two invariants are explicit —
  nothing but valid JSON ever reaches stdout, and an ordinary hook returns well
  inside its budget even when the daemon never answers.
- **`ptyman`** owns the processes Caprock spawns. Covering it found two real
  defects: a data race on `pty.Close()` between the `Wait` goroutine and an
  explicit `Close()` (four races per run under `-race`), and a clean exit
  reported as `file already closed`.

- **`templates`** makes repositories on the user's GitHub account and folders
  in their projects folder. Its tests run `testdata/fakegh`, built in
  `TestMain` (Go, so it runs on Windows), against local bare repositories,
  with `HOME`, `USERPROFILE` and `GIT_CONFIG_GLOBAL` pointed at temporary
  ones — never the real gh, the real home or the user's git identity.
  Covered: a clone failing after the repository was made (the folder Caprock
  made removed, the remote untouched, no `delete` ever called, Retry clones
  without making it again), GitHub's empty first clone, an empty folder the
  user made emptied but kept, a non-empty one never touched, a brief path
  through a link out of the project, no git identity, the local copy from a
  repository's last commit and from a plain folder (links, `node_modules`,
  the limits), `op_id` idempotency, and in `api` the phone's `403` and the
  2 MiB body limit.

## Obsidian imports

`internal/obsidian` tests use synthetic vaults in temporary folders and an
in-memory or throwaway on-disk database. They cover Markdown parsing, merge
and alias rules, shared sources, edge ownership and removal, automatic
metadata refresh, forced rereads, renamed/deleted/missing files, cancellation,
agent handoff/topic consent and rooted reads refusing symlink escapes. The
extraction test verifies that a model cannot create the reserved imported-note
kind from a session.
`internal/store/brainquality_test.go` (2026-12-27) asks 2nd Brain's search 47
questions whose answers are known, over 40 memories written by hand
(`internal/store/testdata/brain-search/`): titles, keywords, synonyms, typos,
Greek, Japanese and French, replaced decisions, whole questions. Every answer
must be among the first five, and 44 of them first; two known gaps are marked
`misses` and the test says when one closes. Five prompts say what recall must
and must not bring. It catches a change that makes the search worse; it does
not say how good the search is on somebody's own memories.
`internal/store/brainvault_test.go` checks migration 0062 keeps existing nodes,
edges and weights, accepts the new kind, and retains foreign-key cascades.

`internal/api/obsidian_test.go` covers the full import/refresh/remove lifecycle,
source-file preservation, default sharing, enabling and revoking it, filtered
search, known-id and neighbour reads, mixed private sources and machine-only
configuration. `internal/mcp/tools_test.go` reads through the actual MCP tool
path with sharing off/on/off; a local graph read alone would not catch a
client forgetting `agents=1`.

`internal/obsidian/export_test.go` covers copies of 2nd Brain (ADR-117):
only the subfolder is written and a note beside it is byte-identical after;
an unchanged brain writes nothing, also for a fresh daemon; a file the user
edited and an unmarked file in the subfolder are kept and reported, also
where a memory's file would go; a deleted memory's unchanged file goes;
superseded memories are marked; Personal-labelled and excluded folders stay
out until included; *Remove copy* leaves edited and added files; the import
ignores the subfolder and a marked note moved elsewhere; Windows-reserved,
forbidden-character, overlong, dotted and non-Latin names; folded name
collisions and a stable render; the marker and hash check.
`internal/api/braincopies_test.go` covers the routes' lifecycle, errors and
that they are machine-only; `BrainObsidianCopy.test.tsx` the switch off by
default, the disclosure line, *Write now*, pausing, Personal, another folder
and the confirmed removal.

`ObsidianVaults.test.tsx` covers explicit consent, refresh, confirmed removal
and recoverable errors; `BrainScreen.test.tsx` covers notes without session
memories or automatic extraction. The headless-browser golden path imports a
synthetic vault, changes and revokes consent, reads its source marker, removes
the import and checks that its file stayed unchanged.

2nd Brain's privacy filter: `internal/redact/redact_test.go` holds
fake positives of every kind (keys, tokens, a PEM block, test cards, the
example IBANs, labelled passwords, secrets and accounts, Russian labels as
escapes) and the negatives it must leave alone (commit SHAs, UUIDs,
versions, prices, Unix times, phone numbers, Luhn and IBAN checksum
failures, placeholders, variables, paths, URLs, identifiers, environment
variable names, a docs example key). `internal/store/brainredact_test.go`
covers the write paths and the one-time scrub of nodes and note excerpts
(idempotent); `internal/brain/scrub_test.go` the prose sent to the model
and the meta mark.

`CAPROCK_OBSIDIAN_MEASURE=1 go test ./internal/obsidian -run
'^TestMeasureFiveThousandNotes$' -count=1 -v` measures a 5,000-note synthetic
vault on disk, its idle and one-edit refresh and removal. Run it alone after
other builds/tests finish; record the final result in build-status. It does
not establish performance on a user's vault or on another OS.

## Omi memories

`internal/omi/omi_test.go` runs the service against a fake Omi in
`httptest` that behaves as Omi's source does (JSON-RPC `get_memories` with
a cursor, `updated_desc`, a token endpoint that checks the PKCE verifier and
rotates refresh tokens). It covers a pasted key (shape, a refused key, the
hint), the first read over two pages, a second read that stops after one
page, an edit in Omi, a memory deleted in Caprock staying deleted, a locked
memory skipped, a multi-line memory's title and summary, and that only
`limit`, `sort` and `cursor` are sent; the sign-in's URL, a foreign `iss`,
a reused state, the exchange, the read asked for on connect, renewal an
hour later with the rotated refresh token kept, a dropped access token
renewed once, revocation setting *sign in again*; a refused consent and a
refused grant; disconnect keeping and removing memories (no tombstones
left); Omi memories absent from `SnapshotBrain` and `ExportBrainChanges`
and present, marked, in a search; an SSE answer; a 429's `Retry-After`;
time parsing; and the client document. `internal/api/omi_test.go` covers
the routes, the loopback-only start, the callback admitted cross-site while
`GET /v1/omi` is not, and that every route is refused to a paired device.
`internal/omi/sorting_test.go` holds the noise rule row by row (every
reason, every category kept, a short memory the user wrote, accented Latin,
Greek and Japanese text), a read that files the useful ones under the
project Omi and counts each skip reason, a second read changing nothing, a
dismissal in Omi taking a kept one out (no tombstone), a pinned one staying,
an edit bringing a skipped one in, and an older filter making the next read
a full one. `internal/store/brainomi_test.go` covers an Omi memory ranking
under the user's own on a tied search and in an agent's newest list (not
the screen's), a Talk's grounding without it, the handoff (even of a
repository named Omi) and prompt recall never carrying it, migration 0115's
move to the project Omi, and the folded-words hash.
`internal/mcp/omi_test.go` checks `from: "Omi"`, `project: "Omi"` and
`omi_note` in `search_memories` (with and without words), `get_memory` and
`memory_topics`, and no note on other memories.
`e2e/omi-connect.spec.ts` connects through the fake site playing
api.omi.me (`CAPROCK_OMI_URL`), whose memories include three of noise, sees
the useful ones arrive in the project Omi, *N read · M skipped as noise*
before and after *Read now*, disconnects, and connects again with a pasted
key. Conversations and to-dos: `internal/omi/more_test.go` (noise, updates,
deletions in Omi and in Caprock, pins, the daily full list of to-dos, Omi
refusing them while memories are still read, switching off, consent asked
again, a transcript never stored), `internal/api/omi_test.go` (one to-do
makes one issue), `OmiTasks.test.tsx` (nothing sent before *Create the
issue*), and the e2e spec opens a conversation's transcript. Not covered:
the real api.omi.me.

## Pocket

`internal/pocket/pocket_test.go` reads from a fake of Pocket's Public API as
its reference documents it: a key checked before it is kept, two pages, a
recording opened only while new or changed and never with its transcript, a
summary arriving later, noise skipped, a new summary updating its memory, a
memory deleted in Caprock kept deleted, 429 and a revoked key, Disconnect
keeping or removing, the key never in the state or database, and the
memories left out of sync and the cloud backup. `internal/api/pocket_test.go`
covers the routes and that a paired device is refused;
`PocketSetting.test.tsx` the screen. Not covered: the real
public.heypocketai.com.

## Wearable exports

`internal/wearimport/wearimport_test.go` reads Limitless and Bee files written
as the two sources above write them: a second import changing nothing, a
retitle, a deletion kept, a Mac archive's `._` twins, and speech and places
never stored. `internal/api/brainimports_test.go` covers the routes and that a
paired device is refused. Not covered: an export from a real account.

## Agents reading Caprock over MCP

The MCP tests use temporary directories, an in-memory store and a loopback
`httptest` server backed by Caprock's real API. They do not query the user's
running daemon or start a real coding agent.

- **`internal/mcp/server_test.go`:** initialization and protocol-version
  negotiation, tool listing and annotations, calls and tool errors,
  notifications without replies, unknown methods, malformed and oversized
  input, CRLF input and the final line without a newline, bounded output
  and credential-shaped text redaction.
- **`internal/mcp/tools_test.go`:** all the tools through the real HTTP
  handlers: memory search and links, current decisions and a superseded
  memory ranked last, topics and handoff, repository-scoped
  sessions, summaries and prose, search, cost totals, missing CI data and
  loop alerts. Assertions cover selected output fields, redaction, limits
  and missing-daemon errors; the HTTP client exposes only GET.
- **`internal/mcp/fleet_test.go`:** the five Jarvis reads: `whoami` by a
  parent pid (a launcher between), the directory fallback when the pid is
  unknown and nothing known at all; `fleet` short, long, one project and an
  unknown one; `project_state` for this repository, a named project and an
  unknown one; `limits` and `session_plan` against a fake daemon
  (`fakeDaemon`), and a 150-agent fleet cut to the page and, with long
  lines, between whole items under the 48 KiB cap.
- **`cmd/caprock/mcp_test.go`:** Cobra command wiring with stdin/stdout,
  discovery through a temporary `runtime.json`, repository defaults and
  protocol-only stdout, plus the startup guidance with no daemon.
- **`ui/src/components/McpSetting.test.tsx`:** setup commands, full-path
  selection, Windows path quoting in shell commands and TOML, the disclosure
  of where answers go, all tool names and Settings search.
- **`internal/daemon/executable_test.go`:** a Homebrew path resolves to the
  stable binary path, while other installation paths stay unchanged.

These are protocol, API integration and component checks, not a live
Claude Code or Codex MCP-client compatibility run. Real-client setup,
including commands pasted into Windows shells, still needs that check.
The contract is [03-contracts.md § MCP server](03-contracts.md#mcp-server).

## Reading another agent's database

`internal/opencode` is tested twice over, for a reason peculiar to it: the code
reads a file written by a program we do not control.

**Portable fixtures** build an OpenCode database from the schema copied
verbatim out of a real installation — including columns the reader never
touches, so an accidental dependency fails in the suite rather than on a user's
machine. This is what CI runs, and it is what took coverage of this package
from 2.3% to 89%: before it, both tests needed OpenCode installed, so the code
shipped exercised on one developer's laptop.

**Live checks** run against whatever OpenCode database is on the machine and
skip where there is none. A fixture invented from the same understanding as the
code proves only that the code agrees with itself; the live check is what says
the understanding matches OpenCode.

Both were verified by mutation rather than by coverage alone: removing the
agent tag, dropping OpenCode's cost, removing tool-name normalisation or
re-enabling the pricing table each turns the suite red. Two defects that had
already shipped were found by writing them (see
[16-opencode.md](16-opencode.md)).

## The Work board

`GET /v1/work` (ADR-064) is tested in three layers, all on fakes: no real
`claude`, no real HOME, the store in memory.

- **`internal/relplan`** parses `[Unreleased]` (missing and empty sections,
  nested bullets and continuation lines dropped, CRLF, a heading with a
  suffix, more than 30 entries), changelog fragments (front matter skipped,
  CRLF, none at all) and the tag gaps (fewer than three gaps give
  no median), then reads a real clone made in a temp dir with fixed commit
  dates: the default branch from `origin/HEAD`, the CHANGELOG and the
  `changes/unreleased/` fragments from that branch rather than the work
  tree, the tags and the commits past the last one.
- **`scripts/test_changelog.py`** (`make test-scripts`) covers the fragment
  format (every rejection `check` makes, Cyrillic included), `assemble`'s
  Keep a Changelog grouping, its refusals (no fragments, a version already
  there, a bad date) leaving every file untouched, `preview` writing
  nothing, and the order within a kind in a real temp repository: when git
  first added each file, a slug reused after a release by its newest
  addition, uncommitted files last by name. It runs git, so it runs on all three OSes.
- **`scripts/test_rerun_no_runner.py`** (`make test-scripts`; skipped
  without `bash` and `jq`) runs `scripts/rerun-no-runner.sh`, the decision of
  `rerun-no-runner.yml` ([10-infrastructure.md § CI](10-infrastructure.md#ci-github-actions)),
  against jobs-API answers recorded from real `master` runs in
  `testdata/rerun-no-runner/`: macOS jobs with zero steps re-run; a job that
  ran steps and failed, attempt 3, a Windows job with zero steps (rule 2),
  a macOS job cancelled before it waited ten minutes, a green run and
  unreadable JSON never re-run; two `--paginate` pages read as one list.
- **`internal/daemon/workboard_test.go`** drives the board with the agent
  manager faked: a Caprock-started and a hand-started Claude Code session
  each get a running turn's range from the project's history; a permission
  dialog and a question have no range; another agent gets a note; a turn
  over with a subagent still at work reads `background`; a shell is left
  out; queued messages are folded together and clipped; today's spend
  leaves yesterday out; each kind of link (`recorded`, `branch`, `none`)
  appears; tasks are absent with the runner off and listed with it on. The
  git reads are a stub there, and their 60-second keep is checked.
- **`internal/store/workspend_test.go`** and **`internal/api/work_test.go`**
  cover the grouped sum (internal work and other sessions left out) and the
  wire shape (absent fields left out, `501` without a board);
  `prboard_test.go` covers the release gap.

## The UI on older iPhones

Caprock for iPhone installs on iOS 15 ([ios-app/README.md](../ios-app/README.md)),
whose WebKit cannot parse regex lookbehind: one in a chunk fails the whole
chunk. `ui/src/noLookbehind.test.ts` fails on a lookbehind in any UI source
outside tests, and `scripts/check-no-lookbehind.py` on one in the built
dashboard and phone page (`make e2e-prebuild`, so CI's e2e build, and the iOS
release). `ui/src/lib/notAfter.test.ts` checks each rewrite against its old
lookbehind version, on fixed edges and random text. Nothing runs the page on
a real iOS 15 device or Simulator.

## Known gaps, and why they are open

- **The QR encoder (`ui/src/lib/qr.ts`) is decoded by hand, not in CI.** Its
  vitest checks structure — version for a given length, finder squares, timing
  lines, format bits that say level M with a valid BCH remainder, determinism.
  Whether a scanner actually reads it was checked on 2026-10-04 by rendering
  codes for versions 1, 4, 6, 8, 9 and 10 (the version-information block starts
  at 7) and decoding them with `zbarimg` and Chrome's `BarcodeDetector`: every
  one round-tripped. No decoder is a dependency, so CI does not repeat it;
  rerun that check after touching the encoder.
- **Tailscale binding is tested on interface lists, not on a tailnet.**
  `internal/lan`'s `choose` is a pure function over names and addresses, and
  the cases cover Tailscale on macOS (utun + `fd7a:115c:a1e0::/48`), Linux and
  Windows, and the CGNAT addresses that must be refused. No machine in CI or
  the owner's has had Tailscale up while it was verified, so a real phone over
  a tailnet has not been seen to connect.

- **`cmd/caprock` at 27.9%** is the largest remaining gap, and what is left is
  `main`, `detach` and `openBrowser` — functions that spawn processes and
  launch a browser. Testing those would be testing the operating system. What
  could be covered now is: `ensureShim` (the binary that runs inside every
  hook, so rule 3 depends on it being installed and current), `confirm` (which
  must never take a script for a yes), and `daemonAlive` (a false positive
  refuses to start, a false negative starts a second daemon on one data dir).
- **`daemon`'s uncovered remainder** is adapter plumbing: one-line methods
  forwarding to `board` and `agents`, already exercised through those packages.
  A test there would assert that a forwarding call forwards.
- **`event` and `version` at 0%** are type and constant declarations. There is
  nothing to execute.
- **`service`'s uncovered remainder is deliberate**, and it is the whole reason
  the package is split the way it is. Everything that produces a file — the
  plist, the systemd unit, the Startup script, the install/uninstall/idempotency
  logic — is a pure function of a `Plan` and is tested for all three platforms
  from whichever OS runs the suite. What is left uncovered is `Load`, `Unload`
  and `Registered`: the three functions that shell out to `launchctl` and
  `systemctl`. Covering them means registering a real login agent on the
  machine running the tests, which on a CI runner is state left behind for
  somebody else's job — the exact way rule 2 gets broken. They are kept small
  enough to read instead.

## Platform boundaries, stated rather than implied

Some assertions cannot hold on every OS, and pretending otherwise produces
tests that pass by skipping the interesting case.

- **PTY tests are POSIX-only**, gated in `spawn()`. Under ConPTY a short-lived
  command races its own console teardown — `cmd.exe` paints a preamble, the
  process exits, the PTY closes — and on the Windows runner that took the test
  binary down rather than failing an assertion. Windows coverage of `ptyman`
  lives in the **`ptyspike`** job, which drives spawn → stream → write → resize →
  kill with a child kept alive for the duration, on all three OSes.
- **`WriteFileAtomic`'s torn-file test is POSIX-only.** Windows cannot rename
  over a file another process holds open, so the function first waits out a
  reader's handle (about two seconds at most) and then degrades to
  remove-then-rename — documented in the code as "not atomic but the best
  available". The test asserts the guarantee where it exists rather than
  lowering the bar everywhere.
- **Delete a file another goroutine may be reading with `config.RemoveFile`,
  not `os.Remove`.** Go opens files without `FILE_SHARE_DELETE`, so on Windows
  a delete fails with "being used by another process" while any `os.ReadFile`
  of it is in flight. `RemoveFile` and `WriteFileAtomic` retry only that
  error, only on Windows. Why: `TestControllerFollowsTheEnrolment` failed on
  Windows (2026-12-07) when the Teams reporting goroutine read `team.json` as
  the test left the team; `caprock team leave` from the CLI races the daemon
  the same way.
- **Permission-bit assertions skip on Windows**, which does not model them.
- **Opening a native terminal is tested as argv, not as a window.**
  `internal/nativeterm` builds each terminal's command as data and the tests
  compare it per terminal per OS, on every OS; the shell quoting is proved by a
  real `/bin/sh` (POSIX only). Nothing in CI opens a window: Terminal.app and
  iTerm2 were run by hand on the owner's Mac (2026-10-04), and the rest are
  written from their documentation — see
  [02-architecture.md § Native terminals](02-architecture.md#native-terminals).

## What runs, and when

| Suite                      | Command                        | Where                              |
| -------------------------- | ------------------------------ | ---------------------------------- |
| Unit                       | `go test ./...`                | `make test`, CI on 3 OSes          |
| Race detector              | `make pr-check`                | Before a PR, changed packages only |
| Smoke (real daemon)        | `go test -tags smoke ./...`    | `make smoke`, `make check`         |
| Join with a key            | `make smoke` (below)           | CI, its own step on 3 OSes         |
| PTY spike (real processes) | `go test -tags ptyspike ./...` | CI, informational job              |
| UI                         | `npm test` in `ui/`            | `make test`, CI                    |
| E2E (headless browser)     | `make e2e`                     | Before a UI push; CI, 4 shards     |
| Everything (the gate)      | `make check`                   | Locally before every push          |
| Query plans                | `make plans`                   | CI, Ubuntu leg of the go job       |
| Performance budgets        | `bench/run-macos.sh` (per OS)  | By hand, on a quiet machine; WP-16 |

"CI on 3 OSes" means Ubuntu and Windows on every pull request that touches
code and the nightly run, and macOS on a push to `master`, the nightly run, a
run by hand, and a pull request that touches what a Mac builds or runs
differently (the list is in
[10-infrastructure.md § CI](10-infrastructure.md#ci-github-actions)); a pull
request that skips macOS still vets every package for darwin on Linux. A
push to `master` runs the macOS legs and the cache writers only: the pull
request already ran Ubuntu and Windows on the same tree. The release
commit's push (a `chore(release): ` message and only the files a release
changes) runs no macOS job, so the tag's app build gets the macOS runner;
the commit before it ran them on the same code. A macOS job GitHub
never gave a runner fails nothing: `ci verdict`, the run's one pass/fail
check, excuses it with a warning, and master's next run covers it.

A docs-only pull request runs no test at all: when every file is Markdown
outside the code trees (`README.md`, `docs/`, `.ai/`, `changes/`), a picture
under `docs/`, or the plugin manifest a release bumps, `changes` sets
`code=false` and every job that builds or tests shows as skipped, while
`docs.yml` (tables, links, no Cyrillic, changelog fragments) and `no dist in
the PR` still run. Skipped is a result: `ci verdict` passes it, and so do
`rerun-no-runner.yml` and Caprock's own PR checks, which read `skipped` as
done, never as pending. That is why it is a job-level `if` and never a
workflow-level `paths-ignore`, which would leave a required check pending
forever. A Markdown file a test reads (`.ai/07-orchestrator.md`,
`docs/building-on-caprock.md`) counts as code, and a new test that reads a
doc adds its file to `not_docs_re` in `ci.yml` in the same commit. The push
to `master` and the nightly run test the commit as usual
([10-infrastructure.md § CI](10-infrastructure.md#ci-github-actions)).

In CI a failed e2e test is retried once; locally (`make e2e`) never. A test
that passed only on its retry is flaky: `ui/e2e/flaky-reporter.ts` lists it
as a warning on the pull request and in the shard's job summary, and the
shard uploads its report and the failed attempt's trace. It does not fail
the pull request, and it is still a bug (below).

Two suites are split so that no one job holds the run: Windows `go test`
runs as three shards (`projects`, `slow`, `rest`; every package in exactly
one, `rest` being whatever the other two lists leave), and the e2e suite as
four Playwright shards, each with its own stand, the same way: shards 1-3
are lists of the slower spec files balanced by time (`ui/e2e/shards/N.txt`)
and shard 4 is every spec they leave. They read the daemon, the fake claude
and the dashboard one `e2e build` job built
([10-infrastructure.md § CI](10-infrastructure.md#ci-github-actions)).

The UI suite runs in two vitest projects (`ui/vite.config.ts`). `vm`, almost
every file: `pool: 'vmThreads'`, each file in its own VM context on a worker
that keeps one jsdom, so files stay isolated from each other but jsdom is not
built again for each of them, which was 46-51% of the suite's time. `forks`,
the files listed in `FORKS` there: one process per file, as before, for a
test that needs a real global — it redefines `document`, deletes `location`,
spies on Node's `performance`, sets `process.env.TZ`, or runs fake timers
through code a VM context times differently. A test that passes alone but
fails only in `vm` goes on that list. On a Mac with `--maxWorkers=2` the
whole suite (512 files) took 194 s in forks and 73 s split this way, and
passed with its files in a shuffled order (`--sequence.shuffle.files`)
(2026-12-03).

The join check is how a new computer joining with one key (ADR-108) is
proved on Windows without a person at a Windows PC. The go job runs it as
its own step, *join a new computer with a key*, on every pull request that
touches code, on Ubuntu, the Windows `checks` shard and (as above) macOS, before the
rest of the smoke (which skips it). `internal/smoke/join_key_test.go` starts
a relay on loopback and two real daemons, each with its own throwaway home,
data directory and, on Windows, `APPDATA` and `LOCALAPPDATA`; neither has
a fake `claude` built for it, and the new computer starts with access from
anywhere off and no relay chosen. It then runs the built `caprock` binary
and checks:

- **Not a key:** text that is no key is refused before anything is switched
  on, and `caprock join` does not claim to be joining.
- **The join:** `caprock join <key>` succeeds and says what it did and what
  is next; the main computer lists the new one, online, with no Allow
  pressed.
- **Refusals:** the spent key and an expired one are refused, each saying
  to make a new key; a key with a mistyped secret is refused by the
  computer that made it, which says it did not accept it. An expired key is
  stood in for by a withdrawn one, which ends the rendezvous the same way.
- **No leak:** no key, and no secret inside one, appears in either daemon's
  log, in any `caprock join` output, or in any file under either home or
  data directory.

It took 3–5 seconds on a Mac (2026-11-30), plus building `caprock`. What it cannot prove: two real computers on
two networks, the hosted relay, and an installer run (winget, PowerShell
execution policy, the firewall), which stay manual.

The query plan check keeps every statement on its index. CI's Ubuntu leg
records each statement its `go test` runs, outside test files, then explains
them on an empty database at the latest schema. With no ANALYZE statistics,
SQLite plans the same there as on a user's database. Each statement keeps its
plan in its own file under `internal/store/testdata/query-plans/`, named
`<verb>-<table>-<hash>.txt` from the statement's text, so two pull requests
that each add a query add two files and never conflict over one. A plan that
differs from its file fails, as does a statement with no file and a file no
statement matches any more; so does a step that reads every row of `events`
unless `scanAllowed` in `plans_test.go` says why. The file's first line, its
callers, is kept current but not compared. A change that adds, removes or
moves a plan runs `make plans`, which writes and deletes the files, and
commits them, so the review sees the new plan. Statements the tests never run are not covered, nor is
`caprock export`, which opens the database read-only on its own connection.

The budgets of [21-app.md § Budgets](21-app.md#budgets) are measured by
`bench/` ([bench/README.md](../bench/README.md)), not by CI: CI runners are
too noisy for latency. A package that touches the terminal, live or render
path runs it and stays within every budget (definition of done, item 7).

## Tests and PRs that survive a parallel, loaded pipeline

Several sessions and agents push branches at once, CI runners are slow and
shared, and the owner's Mac runs tests under load. On 2026-12-01 the same few
causes turned several unrelated PRs red. These rules stop them:

- **No wall-clock bounds.** Assert an ordering or a property ("the write lands
  by the second window"), never "within N s"; if timing cannot be avoided,
  measure it against a baseline taken in the same test. Why: on 2026-12-01 the
  rollup `TestAnotherWriter*` tests failed on Windows in three PRs, and the
  brainsync recall budget and a talks test failed the same way.
- **Every e2e spec sets the shared state it reads, and restores it.** The tab
  strip, settings and sign-ins included; never rely on what an earlier spec
  left. Why: on 2026-12-01 `phone.spec` went sideways on state another spec
  left behind. CI runs the suite in four shards, so a spec runs after a
  different set of others there than in `make e2e`.
- **Generated or golden data is one file per item.** Query plans live one file
  per statement under `internal/store/testdata/query-plans/`; never add a new
  single shared golden file. Why: on 2026-12-01 the one `query-plans.txt`
  broke three PRs, each red or in conflict once another SQL PR merged.
- **Numbered things collide: migrations and ADRs.** Before pushing, fetch
  `origin/master` and take the next free number; if another branch took it
  first, renumber before CI. Why: on 2026-12-01 migration 0105 was taken by
  both #1201 (`codex_exec_runs`) and the phone typed-messages branch (#1206),
  which was renumbered to 0106; ADR-120 was taken by both #1198 (Teams) and
  #1201, whose Codex ADR became ADR-121.
- **Merge `origin/master` before opening a PR, and again right after any other
  PR lands, before its CI.** Why: on 2026-12-01, after #1198 and #1202 merged,
  #1201 and #1203 went red on `TestQueryPlans`; after #1203 and #1206 merged,
  #1205 and #1207 both conflicted in `outgoing.ts`, `ChatView.tsx` and
  `Cockpit.tsx`.
- **A test that fails on a branch that does not touch its code is fixed at the
  root the same day.** One rerun to confirm the flake, never two; an e2e test
  CI lists as flaky (passed only on its automatic retry) counts the same. Why:
  on 2026-12-01 reruns hid the timing tests above until they blocked three
  PRs.
- **At most three open PRs, and no two open branches edit the same UI
  files.** Name them in the branch's plan: `Cockpit.tsx`, `ChatView.tsx`,
  `lib/outgoing.ts`, `PlanLimitRows.tsx` are the usual ones; queue the work
  instead. Why: on 2026-12-01 #1205 (CI block) and #1207 (subscription in the
  header) both edited `Cockpit.tsx`, `ChatView.tsx` and `lib/outgoing.ts`
  while #1206 did too, and #1201 conflicted with master on a `Cockpit.tsx`
  import line.
- **Small changes ship as one batch PR; features ship alone.** Copy fixes,
  removed controls, key hints, small layout tweaks and other nits each live on
  their own branch, pushed without a PR, and are then collected into one PR
  titled `chore: batch — …`, one commit per change. Small features that go
  out together batch the same way: three nudges, prompts or settings rows
  that share files (say `nudges.ts`) are one PR, one commit each, not three
  PRs that conflict with each other (owner, 2026-12-04, translated: "three PRs
  for such small things, given our CI, is shameful"). A PR of its own is for a
  feature big enough to revert on its own, or anything that touches the
  schema, a contract, pricing or CI. Before opening a PR, ask whether
  another open or planned branch could ride in it. Push to an
  open PR once, when it is complete. Why: CI runs only on a push to a branch
  with an open PR and on a push to master, never on a commit or on a branch
  without a PR, and a full run is about 15–20 minutes on three operating
  systems. Five nits in five PRs cost five full runs and five merges, and each
  merge moves master under the other open PRs (the conflicts above). One batch
  costs one run and one merge. A push to an open PR cancels its running CI and
  starts over: the 2026-11-17..12-01 audit counted 13 runs cancelled that way.
  A big feature stays alone so it can be reverted and bisected on its own. The
  cost of a batch is that one failing test holds every change in it, which
  the root-fix rule above keeps rare.
