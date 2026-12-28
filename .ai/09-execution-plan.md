# Caprock — Execution plan

The roadmap, the phase gates, and the task-by-task plans for Phases 0–2 with their definitions of done and acceptance criteria. Progress against this plan is tracked in [14-build-status.md](14-build-status.md) — this file says what "done" means, that file says what is done. Contracts referenced by tasks live in [03-contracts.md](03-contracts.md); orchestration formats in [05-orchestration.md](05-orchestration.md).

> **Status (2026-08-19): this plan is complete.** All of T0–T25 shipped; Phases 0–2 are released as v0.1.0 / v0.2.0 / v0.3.0. Phase 3 (Delight) has no plan by design. The task bodies below are kept as the record of what "done" meant for each; live per-track state is in [14-build-status.md](14-build-status.md).

## Roadmap

- **Phase 0 — Observe (2–3 weeks of evenings).** Go daemon: hookd + shim installer + transcript ingest + SQLite + web UI with **Now**, **Session Detail** (terminal read-only + diff — in Phase 0 that is the event timeline + live diff, because PTY bytes exist only for sessions Caprock spawns; the terminal tab arrives with `ptyman` in Phase 1), **Cost**. Works on sessions the user starts manually. *Ship this publicly — it's already a standalone product ("see what your Claude Code is really doing/costing").*
- **Phase 1 — Control.** ptyman: spawn/kill/type-back from UI; loop detector with auto-pause; History screen.
- **Phase 2 — Orchestrate.** Mailboxes + router + Stop-loop + orchestrator agent + Tasks board + verification runner + approvals.
- **Phase 3 — Delight.** Avatar/office render mode, packaging (Tauri/Wails or plain binary + `open localhost`), maybe TUI. Remains a one-paragraph roadmap item by design — it gets its own plan only if Phase 2 traction justifies it.

Each phase is independently useful and independently launchable (Reddit/PH posts per phase). **Phase gates:** Phase 0 ships publicly on its own (README, Reddit post) even if development continues straight into Phase 1 — it is a free launch artifact and an early feedback channel, not a stopping decision. "Properly working" for a solo dev = end of Phase 2.

### Cumulative picture

| Milestone | Version | Evenings (cum.) | You can honestly say                                                                                        |
| --------- | ------- | --------------- | ----------------------------------------------------------------------------------------------------------- |
| Phase 0   | v0.1.0  | ~15–20          | "See what every Claude Code session really does and costs; catches loops"                                   |
| Phase 1   | v0.2.0  | ~26–36          | "Run and control your sessions from mission control"                                                        |
| Phase 2   | v0.3.0  | ~43–58          | "A verified multi-agent team on your subscription" — the Munder Difflin use case, with the trust gap closed |

Estimates assume evening work with Claude Code doing the typing. They are the spec's estimates, unmeasured; actuals go in the build-status log.

### Bootstrap task M0 — spec migration (done 2026-08-18)

Decompose the hand-off spec into `.ai/` with zero information loss, run the loss audit with parallel reviewer subagents (each walks its part section by section: every table row, code/DDL block, numeric default present or explicitly noted as moved), fix every MISSING/CHANGED finding, re-audit until green, commit the checklists, delete the spec. Record: [docs/migration-audit.md](../docs/migration-audit.md); layout decision: [ADR-016](08-decisions.md#adr-016--corpus-layout-numbered-ai-files-minimal-root-spec-deleted-after-audit).

---

## Phase 0 — Observe

**Scope:** observe-only mission control. No agent spawning, no orchestration.
**Outcome:** a user runs `caprock up`, opens `localhost:4173`, starts `claude` in any terminal as usual — and sees live activity, cost, and loop alerts.
**Interaction model:** the web UI is an observation window; the user keeps talking to Claude in the terminal; the shim is registered at user level so every session on the machine is captured ([02-architecture.md](02-architecture.md#components)).
**Architecture slice and components:** [02-architecture.md § Components](02-architecture.md#components) (`hookd`, `shim`, `ingest`, `store`, `rollup`, `api`, `ui`; no `ptyman`).

### Definition of Done (release gate)

Demo scenario that must work end-to-end on macOS, Linux, and Windows:

1. `caprock up` starts the daemon, installs/verifies the hook shim in `~/.claude/settings.json` (with user consent prompt), opens the dashboard.
2. User starts `claude` manually in any project and gives it a task.
3. Within 2s, the **Now** screen shows the session with human-readable activity ("editing `src/auth.go`", "running `go test ./...`").
4. Within 15s of each assistant turn, token usage and cost for the session update on **Now** and **Cost**.
5. Opening **Session Detail** shows the event timeline and a live `git diff` of the session's cwd (if it is a git repo).
6. A synthetic looping session (fixture: same Bash command 6× in 3 min) raises a loop banner on **Now**.
7. `caprock down` removes nothing from user data; restart restores history from SQLite.
8. All of the above passes in CI smoke tests on the three-OS matrix.

Non-goals for Phase 0: spawning agents, typing into sessions, tasks/kanban, mailboxes, approvals, avatars.

### Tasks

Order matters; each task ends green (`go vet`, tests, CI). Total: ~15–20 evenings ≈ 3–4 calendar weeks (the spec's rounded figure; the per-task ranges below sum to 15–23). **Cut line if it drags:** T9 ships in v0.1.1; T8 ships minimal (totals only).

#### T0 — ConPTY spike (1 evening)

Prove the chosen PTY wrapper (`aymanbagabas/go-pty` first candidate) spawns a process, streams output, and kills cleanly on macOS/Linux/Windows CI. *AC: spike branch with a passing matrix job; written go/no-go note in the PR. No production code depends on it yet.*

#### T1 — Repo bootstrap (1 evening)

Go module, `cmd/caprock`, CI matrix (test + lint + build on 3 OS), Apache-2.0, embedded React app skeleton served at `/`. *AC: `go build` yields one binary per OS in CI artifacts; opening `localhost:4173` shows a placeholder page.*

#### T2 — store + migrations (1 evening)

SQLite via `modernc.org/sqlite` (pure Go — keeps CGO off and cross-compile trivial), DDL v1, migration runner. *AC: unit tests for migrate-from-empty and idempotent re-run.*

#### T3 — hookd + shim + installer (2–3 evenings)

HTTP receiver, bearer token, `caprock-hook` binary, settings.json merge/uninstall with backup. *AC: integration test posts fixture payloads for all 8 events → correct rows in `events`; installer test on a fixture settings.json proves non-destructive merge and clean revert; shim exits 0 in <1s even with daemon down.*

#### T4 — ingest (2–3 evenings)

Discover `~/.claude/projects/**` transcripts, tail JSONL (fsnotify + poll fallback), parse per-turn usage, dedupe against hook events by session_id, tolerate unknown fields/lines. *AC: golden-file tests on fixture transcripts (normal, compacted, malformed line, unknown schema field); usage totals match fixture expectations; parser is schema-versioned.*

#### T5 — rollup + pricing (1–2 evenings)

Event → session_stats/daily_stats updates; cost calc from pricing.json (ported from Caprock-python, cross-checked against its output on the same fixture). *AC: cost is computed from the versioned `pricing.json` (Anthropic list prices); a golden-file test checks per-turn cost to within $0.001 on `testdata/transcripts` fixtures, and the cache-savings formula (ported from Caprock-python `_savings.py`) is unit-tested on its own numbers.* — Parity with Caprock-python was never a project goal, only spec AC phrasing; resolved in [OQ-01](12-risks.md#open-questions) / [ADR-015](08-decisions.md#adr-015--pricing-source-anthropic-first-party-pricing-page-versioned-the-legacy-repo-has-no-pricingjson).

#### T6 — api + live WS (1–2 evenings)

Endpoints from [03-contracts.md § HTTP API](03-contracts.md#http-api-daemon-loopback), WS fan-out of new events/alerts. *AC: httptest coverage per endpoint; WS delivers an event end-to-end in an integration test.*

#### T7 — UI: Now + Session Detail (3–4 evenings)

Session cards with narration (tool-event → human phrase map), health badges, live updates; detail view with timeline + diff tab (`git diff` via API). *AC: demo scenario steps 3 and 5 pass manually; narration map covered by unit tests.*

#### T8 — UI: Cost (1–2 evenings)

Burn now, today totals, model mix, per-project. Limit *forecast* explicitly deferred to Phase 1 (needs observed-throttle data model). *AC: demo step 4 passes.*

#### T9 — Loop detector (1–2 evenings)

Rule: ≥K tool.pre events with same tool + normalized-similar input within T minutes (defaults K=5, T=3, configurable). Emits `alert` frame + banner. *AC: fixture replay triggers exactly one alert; non-looping fixture triggers none.*

#### T10 — Release hardening (1–2 evenings)

`caprock up/down/status/hooks install|uninstall`, three-OS smoke test in CI = the Definition-of-Done scenario scripted with a fake `claude` (fixture process emitting hook calls + transcript), README quickstart, v0.1.0 tag + goreleaser binaries.

### Phase 0 launch checklist (when T10 is green)

- README with a 20-second GIF of the Now screen catching a loop.
- Post drafts: r/ClaudeCode ("I built a mission control that catches Claude Code burning your budget in a loop"), HN Show, PH later with Phase 1.
- caprock.dev: harness becomes the front page; python measurer moves to /stats with a banner.

---

## Phase 1 — Control

**Outcome:** Caprock is no longer read-only. You spawn Claude Code sessions from the UI, type into them, and Caprock protects your budget automatically.

### Definition of Done

Quoted from the spec verbatim; the mechanisms and defaults are owned by [05-orchestration.md](05-orchestration.md) and [02-architecture.md](02-architecture.md).

1. From the UI: "New session" → pick directory (and optionally a git worktree Caprock creates), pick model/permission-mode flags → a real `claude` process starts in a PTY and appears on **Now**.
2. Session Detail shows the live terminal (xterm.js over WS) and accepts typed input, including answering Claude's interactive prompts.
3. Kill/restart from the UI works; a killed session is marked `ended`, history preserved.
4. Loop detector gains **auto-pause** for **owned sessions only** (Caprock has the PID and the PTY): per-setting SIGSTOP (POSIX) / input-hold (Windows), one click to resume. Externally observed sessions stay alert-only — hooks don't give us process ownership, and we never signal a process we didn't start. Default: alert-only everywhere; auto-pause opt-in.
5. **History** screen works: per-project/day/model cost, tool distribution, session durations — the Caprock-python feature set, now live.
6. Externally started sessions remain fully supported (observe-only for them — we never write into a PTY we don't own).
7. Three-OS CI smoke: spawn fixture process via ptyman, stream, type, kill — green on macOS/Linux/Windows (this is where the T0 spike pays off).

### Contract additions

API endpoints and DDL: [03-contracts.md § Phase 1 additions](03-contracts.md#phase-1-additions) and [§ Phase 1 DDL additions](03-contracts.md#phase-1-ddl-additions) (`owned`, `worktree`, `throttle_observations`).

### Tasks (T11–T16) — estimate ~11–16 evenings

- **T11 — ptyman (3–4 evenings).** Interface + ConPTY/POSIX backends per T0 decision; spawn/stream/write/resize/kill; reconnect-safe WS bridge. *AC: three-OS CI smoke of DoD item 7.*
- **T12 — spawn flow UI (2 evenings).** New-session dialog, worktree creation (`git worktree add`), flag presets. *AC: DoD 1.*
- **T13 — terminal in UI (2–3 evenings).** xterm.js tab wired to `/term`, input, resize, scrollback. *AC: DoD 2–3.*
- **T14 — auto-pause (1–2 evenings).** Settingized loop response; safe on POSIX (SIGSTOP/SIGCONT) and Windows (input-hold + warning, no SIGSTOP). *AC: DoD 4 incl. Windows path.*
- **T15 — History screen (2–3 evenings).** Queries + UI; parity check vs Caprock-python reports. *AC: DoD 5.*
- **T16 — hardening + v0.2.0 (1–2 evenings).** Smoke script extension, docs, release.

---

## Phase 2 — Orchestrate

**Outcome:** the trust-gap answer. You give Caprock a task; an orchestrator decomposes and routes it to worker sessions; nothing is "done" until verification commands pass; only critical items interrupt you.

### Definition of Done

Quoted from the spec verbatim; hive formats, guards (N=10, R=3) and policies are owned by [05-orchestration.md](05-orchestration.md).

1. **Tasks board** works: create a task in UI (title, description, `done_criteria` commands, budget); it appears as `tasks/<id>.md` on disk and in the kanban.
2. Orchestrator (a normal `claude` session with Caprock's system prompt, spawned by ptyman) picks up inbox tasks, assigns to a worker (spawning one if needed, in its own worktree), and scribes status transitions.
3. **Mailbox round-trip:** worker finishes → writes result to `outbox/` → router delivers → orchestrator reads. Agents never run git on the hive repo; the router is the single committer.
4. **Stop-loop autonomy:** worker's Stop hook → hookd checks its inbox → non-empty ⇒ respond `{"decision":"block","reason":"process your inbox"}` forcing continuation; empty ⇒ allow stop. Hard guard: max N forced continuations per task (default 10), then escalate.
5. **Verification runner:** on worker's "done", Caprock executes `done_criteria` commands in the worker's worktree; all green ⇒ task → `done`; any red ⇒ task bounces to the worker with failing output attached (max R rounds, default 3, then escalate).
6. **Approvals queue:** tasks exceeding budget, matching a destructive-command policy, or exhausting guards land in `needs-you`; one-click approve/reject feeds back to the orchestrator.
7. End-to-end demo on a fixture repo: "add endpoint + tests" task → orchestrator → worker → failing verification once → bounce → green → done, with correct cost attribution per task. Scripted in CI with a fake agent; run manually with real `claude` before release.

### Contracts

Hive layout, task file, mailbox message, Stop-hook decision protocol: [05-orchestration.md](05-orchestration.md). API/DDL additions: [03-contracts.md § Phase 2 additions](03-contracts.md#phase-2-additions) and [§ Phase 2 DDL additions](03-contracts.md#phase-2-ddl-additions).

### Tasks (T17–T25) — estimate ~17–22 evenings

- **T17 — hive layer (2–3 evenings).** Dir layout, atomic file ops, single-committer git, ledger. *AC: unit tests for atomicity and rescan-rebuild.*
- **T18 — router (2 evenings).** outbox→inbox delivery, ledger append, WS `mail.*` events. *AC: DoD 3 with fixture agents.*
- **T19 — Stop-loop (2 evenings).** Decision protocol + forced-continue guard. *AC: DoD 4 incl. guard escalation, replayed in tests.*
- **T20 — task model + board UI (2–3 evenings).** Task files ⇄ SQLite mirror, kanban with drag between allowed states. *AC: DoD 1.*
- **T21 — orchestrator prompt + lifecycle (3–4 evenings).** System prompt (English, in `.ai/orchestrator.md` — now `.ai/07-orchestrator.md`, see [05-orchestration.md § Orchestrator prompt](05-orchestration.md#orchestrator-prompt)), spawn/respawn policy, scribing. *AC: DoD 2 on fixture repo with real `claude`.*
- **T22 — verification runner (2 evenings).** Command exec in worktree, timeouts, output capture, bounce flow. *AC: DoD 5.*
- **T23 — approvals (1–2 evenings).** Policy config (budget, destructive-command regex list), queue UI, feedback into mailbox. *AC: DoD 6.*
- **T24 — cost attribution per task (1–2 evenings).** Join events→task via assignment windows; task cards show spend vs budget. *AC: DoD 7 cost check.*
- **T25 — e2e + v0.3.0 (2 evenings).** Scripted fake-agent e2e in CI, manual real-run checklist, docs, release. *AC: DoD 7.*

**Cut line:** T24 can slip to v0.3.1; approvals policy can start budget-only.

---

## Phase 3 — Delight

Avatar/office render mode (only with cleanly licensed assets), packaging (Tauri/Wails or plain binary + `open localhost`), maybe TUI. No plan until Phase 2 traction justifies one.

---

## Backlog — post-v0.6.0

Candidate work, ordered by the value it adds for a solo user. Nothing here is
committed to a release yet; each item still needs its own DoD before it starts.

- **B1 — Projects on Now (DONE, v0.7.0).** Per-repo spend is the first thing a
  user recognises as their own money, and today it is buried in History. Surface
  a compact per-project cost roll-up on the landing screen. Data already exists
  (`ProjectShare` in `/v1/stats/summary`); the gap is placement plus "who is in
  this repo right now".
- **B0 — Claude's own words are captured but hidden (DONE 2026-08-20).** Reported by an early user, and confirmed against the data: `turn.assistant` events already carry the assistant's prose in `payload.text`, the store keeps it, and `/v1/sessions/{id}/events` returns it — but the Session timeline renders only the event label (`turn.assistant → Bash`), so the reasoning, the summaries, and the "what changed / what I still need from you" paragraphs are invisible. This is a presentation defect, not a missing feature.

  Why it matters more than it looks: for a large share of sessions the *code* is not the deliverable — the conclusion is ("this is done, but I could not verify X; ask the team and then we finish it"). Today that paragraph survives only in the terminal scrollback, so people copy it into a notepad or lose it and re-derive it in a fresh session. Caprock already stores it and is the natural place to find it again.

  Scope to settle before building: render assistant prose in the timeline (with a toggle, since some turns are long); make it searchable across sessions, because "which session was it where Claude explained the SSO thing?" is the actual question; and decide what a session-level summary view looks like. Content is per-session and never leaves the machine.

  **Audited 2026-08-20 against 12k events across 20 sessions and 16 projects.** Verdict: the data supports the feature, but four things must be handled, in order.

  - **The text is truncated far more aggressively than intended, and corrupts on the way** — `internal/ingest/parser.go` caps at 2000 **bytes** (`len(joined) > 2000`, `joined[:2000]`), not runes. Cyrillic is 2 bytes per character, so Russian prose is clipped at roughly 1000–1350 characters; one measured summary went from 1856 characters to 1349. Slicing mid-rune leaves a `U+FFFD` at the end of **22% of clipped rows** (confirmed independently: 15 of 53 in one session). Worst of all, the cap lands disproportionately on the **closing summary** — 8 of 12 sampled sessions had their final summary clipped, which is exactly the content this feature exists to show. Fix the cap on runes and raise it; note that payload shape is a contract, so this lands with `.ai/03-contracts.md` (rule 8), and historical rows stay clipped unless re-derived from the on-disk transcripts (`SchemaVersion` in the parser exists for that).
  - **`GET /v1/sessions/{id}/events` silently returns 500 rows** when `limit > 5000` (`internal/store/queries.go`). A consumer that does not paginate reads the *start* of a session and mistakes an early fragment for the ending. A dedicated "last assistant text" query is probably better than paginating 12k events client-side.
  - **45% of `turn.assistant` events are subagent sidechains**, so "the last thing Claude said" returns a subagent's words about half the time. `payload.sidechain` and `agent_id` agree perfectly across 12,111 events, so filtering is reliable — but it is mandatory.
  - **Roughly a quarter to a third of sessions end on a fragment**, not a summary (interrupted or still running). The feature must detect that rather than present "Let me check that" as the conclusion.

  **All four were fixed on 2026-08-20, and the UI shipped the same day** — see [04-ui.md § Answers](04-ui.md). The parser now clips on runes at 16000 (`ingest.MaxAssistantText`), `SchemaVersion` is 2, and a daemon started against a v1 database re-derives the damaged rows once from the transcripts on disk — on the author's database that took 452 corrupted rows to 3. `ListEvents` clamps to `MaxEventPage` instead of silently falling back to 500. `SessionNotes`/`SearchNotes` (and `GET /v1/sessions/{id}/notes`, `GET /v1/notes?q=`) exclude sidechains in SQL and flag short mid-thought notes as `fragment`, so no caller can get those two wrong by omission.

  On the author's database the repair takes 452 corrupted rows to **3** in a single startup, the remainder being turns still being written while it ran (they are picked up on the next start).

  Building the repair surfaced several things the audit could not have known: a session's recorded `transcript_path` is frequently **not** where its messages live — Claude Code records whichever file the last line arrived on, so main-thread turns end up under a subagent path and vice versa, and the sweep has to search the project directory in both directions. And `ParseLine` returns a `Line` whose `Message` pointer is nil for system lines; dereferencing it panicked the daemon on startup, which would have hit every user with a v1 database on upgrade.

  Two findings that make this cheaper than expected: the text comes **only from transcript tailing**, never from hooks, so it works identically for users who declined hooks (53 of 56 local sessions have no hooks and full prose); and **extended thinking is never stored at all** — only `type: "text"` blocks are read — so displaying captured prose cannot leak Claude's reasoning.

- **B2 — Update notifications (DONE, v0.8.1).** Tell the user in the UI when a newer version is
  published, with the exact upgrade command for their install method (`brew
  upgrade`, `scoop update`, `go install`). **Decided:** the check is opt-in —
  off until the user turns it on, offered once, revocable, throttled to once a
  day, and carrying no body, credentials or usage data. The opt-in is enforced
  by the daemon (`POST /v1/update/check` is 403 while off), not merely hidden
  in the UI. Rule 4 was rewritten to name the exception rather than leave a
  promise the code no longer kept. Caprock never installs the update itself:
  that would mean the daemon killing the process running its own upgrade, and
  running a package manager from a web page is a surface a local tool should
  not open.
- **B3 — Claude desktop app usage (DONE, cheap variant).** One line on the status screen — the two plan-window percentages and their age — rather than the stored, charted version first sketched. The full version was costed at 7-9 hours and rejected: the file carries no tokens and no cost, so a chart of percentages would answer a question nobody asked, and the samples are full of gaps because the app only writes while running. See [03-contracts.md](03-contracts.md).

  Original note kept for the reasoning: Requested by an early user who also uses
  the Claude desktop app for non-repo work. Feasibility check done: only
  `~/Library/Application Support/Claude/plan-usage-history.json` is readable —
  numeric plan-usage samples (roughly 5-minute granularity), **no tokens, no
  cost, no conversation content** (content lives in LevelDB and is out of
  scope). Any surface must be labelled as plan-usage level, never presented as
  tokens or dollars, or it breaks Rule 6.

- **B4 — The paid tier: a daily spend cap (shipped).** Payment is
  live on `caprock.dev/premium` — a Stripe product with two prices ($5/month,
  $30/year) and a page stating what the plan does. The point is to learn
  whether anyone pays *before* spending on traffic: buying an audience for a
  funnel that has never converted once is the expensive way to find out it
  does not.
  **Answered 2026-11-27: nobody paid.** The owner gave the keys away and
  withdrew the plan for one person; everything in it is free and the team
  tier is the only thing sold ([ADR-022](08-decisions.md) amended).

  What was sold, and therefore what has to be built: a daily cost threshold
  that **pauses the sessions Caprock spawned** when the day crosses it; a
  suggested threshold derived from the user's own history rather than guessed
  at; and an off-machine alert. Sessions the user started by hand are never
  touched (Rule 7 predates this and survives it).

  The alert is the part with a design constraint rather than an implementation
  one. A local-first product cannot email anyone about their spend without
  that spend leaving the machine, which is the promise the whole product rests
  on. **Resolved: the user configures their own channel** — their Telegram bot
  token or a webhook URL — and Caprock posts to it directly. Data leaves the
  machine to its owner, through a channel they control, and nothing reaches
  Cybrix. Routing it through us would mean shipping cost figures to a server,
  which is what people install this instead of.

- **B5 — Token-reduction plugins (idea, unscoped).** Owner's note, 2026-08-26:
  ship or integrate plugins that cut token consumption (the "caveman" style of
  terse prompting is the example given), offered as part of what a paying
  customer gets. Nothing costed, nothing designed, and it sits behind B4 —
  which has customers waiting on it.

---

## Open work

The roadmap (T0–T25) is complete, and the backlog above is shipped except B5.
This section is the one home for what is still open: every entry names what
would start it, and every buildable entry carries its definition of done, so
picking one up never re-litigates scope. Requests and their reasoning live in
`.fdck/01-ledger.md`; distribution lives in `.gtm/04-status.md` (both in
the private site repo). This file only says what "done"
would mean.

### Decisions that gate work

A call, not a task — none of these becomes code until it is decided. Each is
open in the ledger, which owns the reasoning.

- **Positioning: what paid adds that free cannot (FB-030, FB-029).** A week of
  real use demoted the headline feature: "convenient, but not exclusive", and
  "the stats stopped being the point" once someone else pays the bill. Deciding
  here decides what the Teams tier and the premium candidates below must
  actually be.
- **Pay for models from inside Caprock (FB-008).** Unscoped, and the resale
  margin was measured thin. Needs production traffic we can see; today we see
  only development.
- **Token optimisation, with a "tokens saved" figure (FB-031).** Held — the
  owner chose not to pursue it (too risky): the history is against it, and a
  number with nothing measured behind it is what rule 6 exists to prevent.
  Reopen only via a measured real-session number, whatever it is. The ledger
  row reads `declined`, with the reason recorded there.

### Buildable work

Each definition of done is new here; the shape and boundary of each item are
owned by the file linked, which is the home for the details.

- **A plan-window stop for Premium (owner decision, 2026-10-08) — SHIPPED,
  except the site entry.** Built in `internal/cap/window.go`; the contract,
  including the edge-case rules (once per window, manual resume respected,
  never on figures older than ten minutes), is in
  [03-contracts.md](03-contracts.md) under "The plan-window stop". The
  caprock.dev/premium `#window` entry goes in with the release that ships it.
  The daily
  cap is priced in list-price dollars, which a Pro or Max subscriber never
  pays, so it guards against a loss most users do not have. What they run out
  of is the plan window. Premium pauses the sessions Caprock started when the
  five-hour or weekly window crosses a share the user picks, and resumes them
  when the window resets. It reuses `internal/cap`'s pause path and the
  plan-limit figures the status line already reports. Done when:
  - Settings has one control: off (the default, like the daily cap), or a share of the window (80, 90, 95%);
  - at the threshold, every session Caprock started is paused and named in a
    notice with the reset time; a session the user started by hand is never
    signalled (rule 7);
  - after the reset the paused sessions continue without the user's help;
  - free users keep today's alert at 90%; only the pause is Premium;
  - the dialog in `PremiumModal.tsx` gets a `window` feature, and
    caprock.dev/premium an entry with the same id, in the release that ships
    it — not before (rule 11).

- **The desktop app.** Specified in [21-app.md](21-app.md) and decided in
  [ADR-038](08-decisions.md); milestones, work packages and the definitions of
  done for each package, the MVP release and phone v2 are owned by
  [22-app-plan.md](22-app-plan.md), which this list does not restate.
- **The iOS app (owner decision, 2026-10-21).** Decided in
  [ADR-083](08-decisions.md): the phone remote in a Capacitor shell around
  `ui/dist-remote`, free, Android later. The push payload is open
  ([OQ-24](12-risks.md#open-questions)) and must be decided before push
  ships. Done when:
  - a workflow on GitHub's macOS runners builds, signs and uploads the app to
    App Store Connect (`ios-release.yml`, by hand; 1.0 skips TestFlight,
    ADR-083 amended 2026-10-27);
  - the app pairs by scanning the computer's QR code with its own camera, and
    reaches the computer through the relay as `m.caprock.dev` does;
  - voice input works on the device in English and Russian, and says when a
    language is not available on the device;
  - Face ID can lock the app; pairing keys and tokens are in the Keychain;
  - in 1.1, not 1.0: "Claude is waiting for your answer" and "task done"
    arrive as push notifications while the app is closed, carrying nothing
    readable to Apple or Caprock (OQ-24 decided), switched on per phone on the
    computer;
  - a demo mode on bundled sample data opens from the first screen;
  - no purchase, price or buy link anywhere in the app;
  - `m.caprock.dev` on an iPhone offers **Get the app** and keeps working;
  - the owner has submitted 1.0 in App Store Connect.
- **Teams tier.** Shipped: [17-teams.md](17-teams.md) and
  [ADR-120](08-decisions.md), which changed some of what follows. The **DoD** as
  first written: a second mode (or a second binary)
  receives aggregate reports from more than one machine — session identity,
  totals, activity phrase, and never prompts, replies or tool output — stores
  them, and serves the existing dashboard with a person column; enrolment is a
  team token; cost per person and per repository is visible across machines.
  Out of scope for the first version, per 17-teams.md: SSO and roles, budget
  enforcement, a team task runner.
- **API-key hygiene (first premium candidate).** From
  [17-teams.md](17-teams.md): which keys and profiles a session used (variable
  names, never values), and a warning when a key literal appears in command
  output. **DoD:** a session names the key variables it touched; a key value in
  tool output raises a warning; Caprock never stores a key value.
- **OpenCode control.** Today read-only: sessions and cost are observed, but
  Caprock cannot start, steer or stop an OpenCode session, and the task runner
  does not work with it — `internal/agents` assumes the `claude` binary and its
  flags throughout ([16-opencode.md § Plan](16-opencode.md#plan), costed at
  around two days). **DoD:** spawn, type into, and kill an OpenCode session from
  the dashboard, and run one task end-to-end against OpenCode with the same
  verification-before-done as Claude Code, green on the 3-OS matrix. The first
  step is a feasibility check of OpenCode's own APIs; the DoD is the target only
  if they support it.
- **Tablet reach beyond LAN (FB-019).** *2026-10-13: superseded by access from
  anywhere (ADR-058), built.* LAN pairing shipped; the two routes past
  it were not built. **DoD:** a page explaining how to reach Caprock over a
  Tailscale or SSH tunnel — the address, an is-it-up check, a QR — with no relay
  of ours. Gated on someone actually asking for "from a café".
- **A free sample report (FB-027 leftover).** A reader wanted to try the weekly
  report before paying. **DoD:** a user generates and reads one report without a
  licence; every figure in it traces to measured data with its date.
- **Slack alert channel (FB-027 leftover).** The manager wanted Slack rather
  than Telegram. **DoD:** the report and alert channel accepts a Slack webhook
  the same way it accepts a Telegram bot; data still leaves only to the user's
  own channel.
- **Database payload compression (FB-023).** Declined with measurements;
  reopen only when someone actually runs out of space or the file grows faster
  than usage. **DoD (if reopened):** payloads compressed under a migration, the
  dictionary strategy decided, and full-text search still working; the contract
  and a version bump land in the same commit (rule 8).
- **Token-reduction plugins (B5, the one unshipped backlog item above).**
  **DoD:** not defined yet — before any code, measure on real sessions what a
  given plugin actually saves and publish the number, whatever it is.

### Distribution

- **X, LinkedIn, YouTube; the first video; the six-week content plan.** Owned by
  `.gtm/04-status.md` (private site repo) § Next actions — cross-linked here
  so the build plan and the distribution plan share one entry point. No code.

### Owner blockers, 2026-10-07

Found by the owner in a day of real use, in his priority order. The first is
the one that stops him moving to Caprock at all.

- **A bypass session still asks (blocker).** He starts a session on
  *Bypass · never asks* and is still asked on nearly every tool call.
  The cause was `permissions.blockReadsOutsideWorkingDirectories`, an opt-in
  perimeter that asks in every mode, bypass included (the two bypass flags
  are one mode — read in Claude Code 2.1.292 later the same day); and Caprock never passes
  `--add-dir` for the directories it writes to itself (pasted screenshots
  under the app-support `paste/`, the session's memory folder), so reads of
  Caprock's own files are outside every working directory. Any command whose
  paths are computed at run time — `gh`, a `cat` with a variable — cannot be
  checked against the block and becomes a question. **DoD:** a session started
  on bypass runs a `gh pr view`, a `cat` of a path outside the project and a
  read of a pasted screenshot without one prompt, on a machine with that
  setting on; what the mode does is stated in the dialog; new users get the
  same without editing `settings.json`.
- **`/exit` leaves a dead tab.** The pty's exit frame reaches `termv2.ts` and
  nothing listens: no component passes the `exit` callback. **DoD:** when the
  agent's process exits, the tab becomes a shell (`KindShell`) in the session's
  own cwd, and says so in one line.
- **Bring back the terminal's own question card.** The duplicate was removed in
  0.78.2 and the better-worded one went with it. **DoD:** the card is back with
  a working *Allow and never ask again*, and every action names its key; the
  keys work from the terminal without the mouse.
- **Seven `caprock` rows in Files & Folders.** Every unsigned dev build takes
  its own TCC identity, so the owner cannot tell which one is asking for what.
  **DoD:** one identity per installed app; the dev build is recognisably
  separate and named; a prompt says which binary asked.
- **Start a session without the mouse.** The New agent sheet is filled by
  pointing: the owner works in a terminal and wants the whole dialog on the
  keyboard. **DoD:** Tab and ⇧Tab move through every control in a stated
  order, each select changes with the arrow keys, ⌘↩ starts (already true for
  the first message) from anywhere in the sheet, Esc cancels, and the focused
  control is visibly focused; the keys are named in the sheet itself, not only
  in the docs.
- **The model list lies about which model you get.** The New agent sheet
  offers a hand-written list (`MODELS` in `ui/src/components/SpawnDialog.tsx`)
  that stopped at Fable 5, Opus 5, Sonnet 5 and Haiku 4.5. Opus 5.5, Sonnet 5.5
  and Fable 5.1 are released and priced in `pricing.json`, and are missing; the
  owner picked "Opus 5" believing it was the latest Opus and got the older
  model. A list typed from memory goes stale on every release. **DoD:** every
  option names the exact model it runs, version included; the newest model of
  each family is offered and Opus's is the default; a newer model of a family
  in `pricing.json` that the sheet does not offer fails the build (the id must
  still answer the real `claude` before it is added — a priced id is not a
  callable one, as Mythos shows); a session card shows the model the session
  actually ran, so a mismatch is visible.
- **Bypass is the default for a new session.** *Superseded 2026-10-08 by
  ADR-043: a new install starts on Accept edits, and a picked mode is kept.*
  The owner's decision,
  2026-10-07: the sheet starts on *Bypass · never asks*, not *Accept edits*.
  The confirmation for a bypass session started from a paired phone stays.
  **DoD:** a fresh sheet, with no saved preference, starts on bypass; a saved
  preference still wins; the docs say what the default is.
- **`/exit` must land in a working shell, verified in the app.** On
  2026-10-07 the owner typed `/exit` and was left on Claude's "Resume this
  session with: claude --resume …" line with no prompt. That was the installed
  0.78.2, which predates the working-tree fix — but the fix has never been
  seen working. **DoD:** in the built app, `/exit` in a Claude tab leaves a
  shell prompt in the same folder within a second, the tab says so, and typing
  a command runs it; the same for Ctrl-D and for a crashed agent.
- **Finish what is on disk.** The site's home branch belongs in
  `~/dev/caprock-web`, never in `~/dev/wt`; WP-21 auto-update (PR #249,
  conflicting), voice input, the drop/TCC fix are all unlanded worktrees.

**State at the end of 2026-10-07.** Landed and released: bypass spawned as
`--dangerously-skip-permissions` and the default, `--add-dir` for Caprock's
own folders, exact model versions (each id answered the real `claude`
2.1.292, with a test against `pricing.json`), `/exit` leaving a shell
(#257); the question card back under the terminal with Y/A/N (#258); the New
agent sheet on the keyboard alone (#259); the one-time bypass consent in
Caprock (#260, ADR-041). WP-21 app updates landed after the release (#249,
ADR-042). The owner's `permissions.blockReadsOutsideWorkingDirectories` was
turned off with his decision (backup at
`~/.claude/settings.json.bak-20261007`); it is opt-in in Claude Code, so new
users do not have it. Worktrees: everything merged or superseded was
removed. 0.80.0 shipped the update card (#265), the reload on upgrade
(#263; it was the stale-UI pill the abandoned worktree held) and the PTY
drain (#266). `/exit` was then seen with the real `claude` on 0.80.0: the
tab becomes a shell in the same folder; the same check found each window
starting its own shell, fixed by `replaces` (#268). `~/dev/wt` is empty:
the voice engine is parked on `feat/voice-input`, an unfinished cost-first
home page on caprock-web `feat/home-cost-first`. Still open: one TCC
identity, which the ad-hoc signature cannot give (each release is a new
cdhash; old rows stay in System Settings until removed there) and Developer
ID signing will; voice input in Caprock (engine only, no UI or spec —
Claude Code's own hold-space voice already works in its terminal).

**Owner asks, 2026-10-07 (evening).** Voice input: each agent's own (Claude
Code's hold-space works in Caprock's terminal, which passes every key);
Caprock's own engine stays parked, not built. Project instructions (Orca asks
for them when a project is opened; Vova asked for a fixed master prompt):
`defaults.system_prompt`, appended to every Claude Code session started in
the project — first version only, other agents and integrations later. The
Dock badge and the menu bar count everything waiting on you, not approvals
only, and the menu bar names a plan window only when it is nearly full. A
permission card whose question is gone can be closed.
