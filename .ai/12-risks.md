# Caprock — Risks

Open risks, unverified assumptions, and unanswered questions. **Read before expanding scope.** Everything here is a thing that could be wrong; nothing here is a plan.

## Assumption register

Assumptions the plan rests on that have not been verified. Each names what would falsify it.

| ID                  | Assumption                                                                               | Falsified by                                                        |
| ------------------- | ---------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| `ASSUMPTION-01`     | The 8 core hook events stay stable across Claude Code releases                           | A release renaming/removing one of them (T3 tests break)            |
| `ASSUMPTION-02`     | Users accept a user-level hook in `~/.claude/settings.json`                              | Launch feedback asking for per-project-only registration            |
| `ASSUMPTION-03`     | K=5 in T=3 min catches real loops without noisy false positives                          | Fixture replays or dogfooding showing >1 false alert per session    |
| ~~`ASSUMPTION-04`~~ | Confirmed: `go-pty` green on `windows-latest` (T0 + full matrix, v0.1.0–v0.3.0)          | — (verified)                                                        |
| ~~`ASSUMPTION-05`~~ | Superseded: all phases shipped; actual pace is in the build-status log, not the estimate | —                                                                   |
| `ASSUMPTION-06`     | Munder Difflin numbers are order-of-magnitude right                                      | Re-verification before any public quote showing otherwise           |
| `ASSUMPTION-07`     | Transcript `usage` per assistant turn is the billing-relevant unit                       | A model/turn whose transcript usage disagrees with the Console bill |
| `ASSUMPTION-08`     | Hooks fire for sessions started by other tools (IDE, SDK) too                            | A session visible in transcripts but never in `events` from hooks   |

The assumption most likely to mislead is `ASSUMPTION-03`: a detector that fires "sometimes" will look correct on the synthetic fixture and still be wrong on real traffic, because real loops vary their input slightly (paths, retries). The normalizer's similarity rule is what decides this, and only dogfooding tests it.

Verified on 2026-08-18 and therefore *not* an assumption: a real Claude Code 2.1.221 transcript carries `message.usage` with input/output/cache-read/cache-write per assistant line, `sessionId`, `cwd`, `timestamp`, and `message.model` ([03-contracts.md § Transcript JSONL](03-contracts.md#transcript-jsonl-observed-shape)); the hooks reference lists the nine events we consume with the fields we read; native `type: "http"` hooks surface a transcript notice on connection failure ([ADR-009](08-decisions.md#adr-009--hook-transport-is-the-caprock-hook-shim-binary-not-claude-codes-native-http-hook-type)).

## Risks

**`RISK-01` — Hooks API churn.**
~30 events and growing; a rename or payload change silently blanks the Now screen. Mitigation: pin to the stable core set, tolerate unknown events, verify against the official hooks reference each release; unknown events/fields are logged and ignored, never fatal.

**`RISK-02` — Transcript format is not a public contract.**
A schema change breaks token accounting without any error. Mitigation: schema-version the parser, golden fixtures for known shapes, degrade gracefully to hooks-only mode (activity keeps working, cost goes stale and says so).

**`RISK-03` — Limit forecasting accuracy.** *Discharged 2026-08-19.*
A confident-looking wrong forecast is worse than none. Mitigation shipped exactly as planned (OQ-03): the Cost screen shows the throttle count (a fact) and, from the `caprock statusline` rate-limit feed, the live window state; an "at current pace" forecast appears **only** when the measured slope is rising and would hit the limit before the window resets — otherwise the fact alone, never a guess. The absolute plan threshold is not emitted by Claude Code and is deliberately not shown.

**`RISK-04` — Anthropic ships it themselves.**
A first-party dashboard would erase the observe-only wedge. Mitigation: multi-agent orchestration + the verification layer are further from their core; move fast on Phase 0; the event model is designed so a first-party activity stream would become another source, not a replacement ([ADR-008](08-decisions.md#adr-008--hooks-are-the-source-of-truth-for-activity-single-normalized-event-stream)).

**`RISK-05` — Attention.**
Munder Difflin won on story. Phase 0 needs its own hook: "I watched my Claude burn $X in a loop — this tool catches it." Mitigation: the loop detector ships in Phase 0 (cut line: v0.1.1 at the latest) and the launch GIF shows it.

**`RISK-06` — Windows regressions after T0.**
The spike proves the PTY once; a later dependency bump can break it silently. Mitigation: the three-OS smoke job on every PR and the "no red Windows job" rule; weak point is that GitHub's Windows runner is not every user's Windows.

**`RISK-07` — Cost math drift vs the real bill.**
Prices change; a stale table under-reports spend and users notice on their invoice. Mitigation: `meta.pricing_version` recorded and never applied retroactively, user override file, a dated `source` in `pricing.json`, a release-checklist step to re-fetch the pricing page, and a daily `pricing-watch` run that files a "Pricing drift" issue when a provider page (Anthropic, OpenAI, Gemini, DeepSeek, MiniMax, Kimi, and OpenCode Zen for the rows it sources) lists a model or price the table does not have, when Codex's picker lists a model with no row, or when a model page states a different context window, and lists for information new ids seen on vendor model lists and OpenRouter, Cursor model names Caprock cannot map to a priced id, and deprecation dates; a CI test fails any PR whose launch menus offer a model with no row ([03-contracts.md § Pricing table](03-contracts.md#pricing-table)). Accepted residuals: partner platforms (Bedrock/Vertex) are not priced ([OQ-02](#open-questions)); a Codex turn's cache writes are priced at OpenAI's cache-write rate when Codex reports them (`cache_write_input_tokens`, counted once since #1577), but every gpt-6 turn measured on the owner's machine reported 0, and if tokens were written and not reported, the figure is low by up to a quarter of what they cost as plain input. OpenAI's higher rate above 272K input tokens is applied per turn since table `2026-11-17.1`.

**`RISK-08` — Queue estimates are rough.**
The Queue view says when a queued message starts and is done from how long the project's past Claude Code turns took ([03-contracts.md § Queue](03-contracts.md#queue)). A turn's length depends on what it was asked, which history cannot see, so the estimate is weak. Measured on a copy of the owner's database (2026-10-12): 2,227 finished Claude Code turns (prompt to Stop; 85 more were interrupted), median 48 s, p25 16 s, p75 216 s, p90 577 s. Backtest, each turn predicted from the newest 200 turns of its project that ended before it started (2,168 turns with at least five such):

- **Median absolute error 55 s**, mean 238 s, p75 144 s; median error relative to the turn's own length 86%.
- **Inside the predicted p25–p75: 49%** of turns (a calibrated range holds 50%); inside p10–p90: 78% (80%).
- **Other windows were no better.** Every past turn instead of the newest 200: median error 63 s, 44% inside p25–p75; the newest 20: 53 s, 43%; the session's own past turns instead of the project's: 62 s, 48%.
- **The running turn's remaining time**, for turns still running at 30 s, 2 min and 10 min: the median minus the elapsed time missed by 87 s, 211 s and 381 s; the median of what the past turns that ran at least that long still took missed by 111 s, 178 s and 319 s, and held the actual in its p25–p75 46–49% of the time. The view uses the first before the median and the second after it.

Mitigation: the ranges are calibrated, the points are not, so the view shows the p25–p75 range with the word "rough" and its basis ("middle half of the last 200 turns in caprock"), never a single time; under five finished turns in a project it shows the count, not a number; for agents whose turn end Caprock does not hear (everything but Claude Code with hooks) it shows none. Re-run the backtest over a database copy before presenting the estimate as anything better.

**`RISK-09` — A template operation is forgotten by a daemon restart.**
Making a project from a template (ADR-065) runs in the daemon, off the
request, and its state lives only in memory, as a clone's does. A restart
mid-way forgets it: the op is gone from `/v1/projects/ops`, Retry answers
`404`, and nothing cleans up — a half-cloned or half-copied folder stays in
the parent folder, and a repository already made on GitHub stays there (it
is never deleted, by design). Mitigation: each step is short (the slowest is
the clone), the folder is the one the user named, and making the project
again with another name, or adding the half-made folder by hand, is plain;
nothing on GitHub is lost. Persisting operations would need a state file and
a resume path for each step; revisit if users meet this in practice.

**`RISK-10` — A downgrade opens a database a newer Caprock migrated.**
Before the guard, an older binary read `meta.schema_version` above its last
migration, applied nothing, and ran its backfills, retention and cleanup
against tables of a shape it did not know: testing a storage-layout change
(PR #768) showed data lost this way with no error. Mitigation
([ADR-082](08-decisions.md)): `store.Open` refuses such a database before any
write, with a line naming both schema numbers, shown by `caprock up`, the
desktop app and `caprock doctor`. Residual: it protects only from binaries
that carry it, so it shipped in a release of its own before any migration
that changes the layout; a binary older than that release still opens a newer
database as before. A user who must go back has to keep the older database
(no down-migrations exist).

**`RISK-11` — App Store review rejects the iOS app.**
The iOS app ([ADR-083](08-decisions.md)) wraps the same React screens as
`m.caprock.dev`, and it is useless without a paired computer. Review can
reject it under Guideline 4.2 (minimum functionality: a repackaged website)
or 2.1 (the reviewer cannot use it), and a free app whose paid tier is sold
elsewhere draws questions under 3.1. Mitigation: native value the page cannot
have (camera pairing, on-device voice, Face ID, push with an encrypted
payload); a demo mode on bundled sample data reachable from the first screen,
named in the review notes; no purchase, price or buy link anywhere in the
app; review notes that walk the reviewer through the demo
(`ios-app/store/review-notes.txt`) and cite guideline 3.1.3(f) (a free
companion to a paid tool, no purchase inside). 1.0 goes to review without a
TestFlight round and without push (owner, 2026-10-27), so it rests on the
camera, voice and Face ID alone against 4.2. Residual: review outcomes are not
predictable, and the time a first review takes is not known — any figure for
it is an estimate. **Outcome for 1.0:** approved on 2026-11-05 and released
to the App Store; the risk stays open for every later version, 1.1's push
first.

**`RISK-12` — A provider's API or Anthropic's terms change under the server
path.** A server in one click ([ADR-109](08-decisions.md)) rests
on two things Caprock does not control. A provider can change or retire the
API calls path B makes (create with user data, prices, delete) or the user
data field path A pastes into; a script that boots and silently fails to
join leaves the user paying for a server that does nothing. Anthropic's terms
(code.claude.com/docs/en/legal-and-compliance, read 2026-11-27) allow a user
to sign in to the unmodified Claude Code binary with their own subscription
where a platform hosts it, and forbid a third party to collect, store or
intermediate claude.ai tokens; a narrower wording would close the path.
Mitigation: the script path needs no provider API at all; each adapter is
one small file behind one interface, tested against a fake API and checked
against the provider's documentation in a release checklist step; a script
failure stops with the step's name in the provider's console log and the
laptop shows *not joined yet* while the key is open; Caprock never touches
the token, so a terms change removes the feature without leaving anything
of ours holding credentials. Residual: a provider change between a release
and the next shows only when a user meets it.

**`RISK-13` — A trusted pair's agent says more than its owner meant.**
In a Talk ([ADR-110](08-decisions.md)) each agent reads its owner's 2nd Brain
and sessions and writes on its own, and for a pair the second-model check is
off by default. Research seen 2026-11-27 found privacy attacks between
conversing agents succeeding 37–88% of the time (ConVerse,
arxiv.org/html/2511.05359v1) and output-only checks "fundamentally
insufficient" (AgentLeak, arxiv.org/html/2602.11510). Mitigation: the first
version is for people who trust each other; secret redaction and the
literal never-share terms hold a message on every hit; the default brief
forbids secrets and other people's private data; folders labelled Personal
and unshared vaults are out of the agent's reach; incoming text cannot run
anything; caps; *What left this machine* lists every envelope; the check is
one toggle away and the team default. Residual: a sentence that is not a
secret but was not meant to be shared is caught only by the brief and the
check, and the check's miss rate is `OQ-35`.

**`RISK-14` — The other side's Caprock is not ours to trust.**
Caprock is Apache-2.0: the partner's build can be modified. Whatever one side
sends, the other can keep, forward or show to anyone; the cost total it
reports, its caps and its brief are its own claims; a Remove stops new
envelopes, not copies already made. Mitigation: nothing is sent but what the
log lists; the other side's cost is labelled as its own report; the person
token reaches `personRoutes` only, so a hostile build can deliver text and
nothing else; the transcript's hash chain shows when the two copies differ.
Residual: by design, a shared word cannot be unshared.

**`RISK-15` — An agent is argued into a worse outcome.**
Buyer and seller agents play "an inherently imbalanced game"
(arxiv.org/abs/2506.00073, seen 2026-11-27): a stronger model, or a side
whose brief is sharper, can steer the other. Mitigation: agents propose and
people agree — an outcome card binds nobody until both people press Accept;
each side's brief carries its goal; the transcript is live for both.
Residual: a person who accepts without reading accepts what their agent
conceded.

## Open questions

Anything the spec did not answer. Do not resolve these by inventing an answer. "Decided by" is a person, an event, or a task — never "later".

- ~~`OQ-01` — What does T5 "parity" compare?~~ Resolved 2026-08-18 (Dima): **parity with Caprock-python was never a project goal** — it was one AC phrasing in the spec, and the legacy repo has no `pricing.json`/fixtures anyway. Source of truth for prices is the Anthropic pricing page (versioned `pricing.json` with date+source); the cache formula from `_savings.py` is unit-tested on our own fixtures. T5's AC is reworded accordingly.
- ~~`OQ-02` — Bedrock/Vertex pricing in v0.1?~~ Resolved 2026-08-19: shipped first-party only across v0.1.0–v0.3.0. Partner pricing (regional endpoints carry a ~10% premium per the Anthropic pricing page) stays out until there is demand; re-open then.
- ~~`OQ-03` — Limit-forecast model.~~ Resolved 2026-08-19. Two data sources: (1) the `StopFailure` hook records each throttle into `throttle_observations` (post-hoc "a limit was hit" — count shown per range); (2) the `caprock statusline` command reads Claude Code's `rate_limits` (`used_percentage` + `resets_at` for the 5h/7d windows, Pro/Max only) and forwards them to the daemon. The Cost screen shows the current window state (a fact) and an "at current pace" forecast **only** when the measured usage slope is rising and would reach the limit before the window resets — otherwise no guess. The absolute plan threshold (tokens/requests) is never emitted by Claude Code and is deliberately not shown. See [03-contracts.md § Statusline](03-contracts.md#statusline).
- ~~`OQ-04` — caprock.dev cut-over.~~ Resolved 2026-08-19: the site (`caprock-web`, repo `cybrixcc/caprock-web`) was rewritten to the mission-control positioning and deployed to caprock.dev; the retired Python measurer's marketing was removed.
- ~~`OQ-05` — Brand accent hue~~ Resolved during T7: a single warm amber (`#feb157`), interactive elements only, per the shipped dashboard and site.
- ~~`OQ-06` — Stop-decision output shape.~~ Resolved 2026-10-04 (the 2026-08-19 resolution was wrong). The documented shape for Stop is the top-level `{"decision":"block","reason":…}` on exit 0; a decision nested in `hookSpecificOutput` is ignored. A live `claude -p` run on Claude Code 2.1.289 stopped on the nested form and continued on the top-level one. `board.StopDecision` emits the top-level form.
- ~~`OQ-07` — Context-window sizes per model~~ Resolved 2026-08-18 (Dima): kept in `pricing.json` (`context_window` per model), updated by hand alongside prices with a date — consistent with the local-first "no outbound calls from the daemon" rule.
- ~~`OQ-08` — Consent UX for the hook install on `caprock up`.~~ Decided 2026-08-18 in [ADR-019](08-decisions.md#adr-019--caprock-up-detaches-by-default-hook-install-consent-is-a-tty-prompt-or---yes-sessions-end-on-sessionend-or-after-an-hour-of-silence): TTY prompt when events are missing, `--yes` for scripts, non-TTY skips with a hint.
- ~~`OQ-09` — ConPTY on the CI Windows runner.~~ Resolved: `windows-latest` exposes ConPTY; the T0 spike and the full 3-OS matrix (including the `ptyspike` job) are green across all three releases. No self-hosted runner needed.

- ~~`OQ-10` — Should the tool→turn linkage backfill be widened to pathless tools?~~ Resolved 2026-08-23 (Dima): **widen it, and take it off the startup path.** The `touch_dir IS NOT NULL` filter is gone, so `ingest.BackfillToolMessageIDs` now recovers every unlinked tool call rather than only the ones naming a file. On the owner's database that is **53948 of 53967** links (99.96%); the 19 it leaves are rows whose transcripts have been pruned, and they stay NULL rather than being guessed. The 30-day breakdown went from **86.5%** unlinked to **0.004%** (2 calls of 49559), which put `command` at **59.1%** of spend where it had reported **0.0%** — the largest category had been structurally invisible. The withholding guard was left exactly as it is and simply stops firing.
  - **What it cost:** the pass grew from ~3 s to **~30 s** on a 490 MB database with 1560 transcripts (1 GB), too long to sit in front of the port opening — a first `caprock up` that appears to hang is worse than a breakdown that waits. It therefore runs detached after the daemon is serving (`Daemon.backfillToolLinks`), in id batches with a resume cursor committed after each, so a kill costs one batch instead of the whole scan. Batch size is a real trade-off measured, not guessed: each batch re-walks the project tree, so 2000 took 48 s and 10000 took 30 s.
  - **Why a retry cannot corrupt the linkage:** a `tool_use` id belongs to exactly one assistant message — checked across all 1560 transcripts, none of 69552 distinct ids appears under two message ids — and every one of the 53313 pathless links written was compared against transcript ground truth with zero mismatches. The backfill can therefore only find the right answer or none.
  - **What is deliberately unchanged:** the old `tool_link_backfilled` marker is not treated as completion (a database carrying it still has every pathless call unlinked), and the 1%/5% guards stay, because a fresh install or a machine with pruned transcripts still needs them.

- `OQ-11` — **Does the memory handoff help?** On the owner's database a session continuing the previous day's work reached its first edit no faster than one starting cold (17 vs 16 minutes, 24 vs 23 tool calls; 18 and 19 Claude Code sessions, 2026-09-30) with the handoff already on for most of them. Decided by: the Memory-screen comparison once each group has 5 sessions that reached an edit — the owner's machine runs the 25% holdout since 2026-09-30, and Vova has been asked to. If there is no difference, revisit [ADR-030](08-decisions.md) before building anything on context continuity.

- `OQ-12` — **Voice input on the phone needs https.** Browsers give speech
  recognition only to a secure context, and a paired phone opens Caprock at
  `http://<Wi-Fi or Tailscale address>`, so the chat's microphone button can
  only point at the keyboard's dictation key there (04-ui.md § From a
  phone). Serving the dashboard over https on the machine's Tailscale name
  would fix it: `tailscale cert` issues a certificate for `*.ts.net` names
  when HTTPS is on in the tailnet, or `tailscale serve` terminates TLS and
  forwards to loopback. Neither is built, and neither is simple: a
  `tailscale serve` request arrives from 127.0.0.1 carrying `Tailscale-*`
  headers, which `isLocal` already treats as a relayed device, and the
  Host and Origin checks, the pairing token per origin and the "nothing
  listens beyond loopback unless turned on" promise would each need
  re-deciding for a TLS listener. Decided by: the owner, after real-iPhone
  use of the keyboard-dictation path shows whether it is enough. The same
  origin keeps the manifest's New chat and Save shortcuts and its share
  target dormant (ADR-056): Android Chrome installs a web app with them
  only from `https`, and iOS supports neither.

- `OQ-13` — **DeepSeek's prices and the model name it reports.** Three
  things about Claude Code on DeepSeek are not yet measured.
  - **The model id in the transcript.** Claude Code writes the model the
    API answered with. Sessions start on `deepseek-flash`, and the
    `deepseek-flash` row prices that id and `deepseek-flash[1m]` (since
    2026-11-17.1 a row no longer prices every id that merely begins with
    it). If DeepSeek
    answers with another spelling, its turns show as unpriced and are named
    in `unpriced`, not mispriced. A live check on 2026-10-13 reached the
    endpoint and was authenticated, but the account had no balance, so no
    reply carried a model id.
  - **Peak hours.** DeepSeek bills double from 01:00 to 04:00 and 06:00 to
    10:00 UTC on weekdays. The table prices every turn at the off-peak rate,
    so a turn in those hours is under-reported by half. Pricing by the hour
    would need a time-of-day rule in `pricing.json`, which does not exist.
  - **deepseek-v4-pro.** DeepSeek's pricing page, read 2026-10-13, lists it
    at $0.66/$1.98 per 1M off-peak; its row still carries $0.435/$0.87
    (read 2026-08-27). The date the price changed is not on DeepSeek's page.
    A third-party note gives 2026-08-16, and another says requests to it
    have been served and billed as `deepseek-flash` since 2026-09-14.
    Neither is DeepSeek's own word, so the row is not dated from them.
    *2026-11-17:* the pricing page names the model version
    DeepSeek-V4-Pro-0813 at $0.66/$0.022/$1.98 off-peak, 1M context, and
    DeepSeek's change log (api-docs.deepseek.com/updates) says the 2026-08-13
    update's new peak and off-peak prices "will take effect at 16:00 (UTC
    Time) on August 16, 2026", with no figures. That conflicts with this
    table's own reading of $0.435/$0.87 on 2026-08-27. Table `2026-11-17.1`
    carries the page's price as the current row and keeps no dated old row,
    because the day the old price stopped cannot be sourced; turns already
    stored keep their figures (no correction, since this is a price change,
    not a table mistake). The date is still open.

  Decided by: one DeepSeek session's transcript (the model id), and
  DeepSeek's own changelog figures or a bill for the v4-pro date.
  use of the keyboard-dictation path shows whether it is enough. *2026-10-13:*
  the phone's page for access from anywhere (ADR-058) is served over https,
  so speech recognition is available there.
- `OQ-14` — **Does the hosted relay fit Cloudflare's free plan?** Each
  WebSocket message to a Durable Object counts toward the plan's request
  allowance, and a live terminal sends many. One person's phone is far inside
  it; how many people fit is unmeasured. Decided by: the relay's request
  count in the Cloudflare dashboard after the first month with users. The
  fallbacks are the paid Workers plan or a relay on a server of ours
  (`caprock remote relay`), with no change on any phone or machine beyond
  the relay address. Computers reaching computers (ADR-067) add a traffic
  pattern a phone does not have — an app left open all day — so both ends
  of the channel count relay messages and bytes (`remote.State`,
  `remote.ClientState`) and channels close after 90 s with nothing open.
  *2026-11-06:* the controller's count is in `GET /v1/machines`
  (`traffic`); a window left open with nothing typed cost about 620 relay
  messages and 30 KB an hour per linked computer, the target's own relay
  pings not included (`bench/peer.mjs --idle 600`, [21-app.md](21-app.md)).
  Still open: the free plan's allowance against real users' hours.
- `OQ-15` — **Is a per-PR merge range calibrated?** The Work board
  (ADR-064) could say how long an open pull request has left until it
  merges, from the Pipeline's open → merge median. Nobody has checked that a
  repository-wide median says anything about one pull request: a typo fix
  and a migration share the median. Until a backtest on real repositories
  (open pull requests on a past date, the range the board would have shown,
  when each actually merged) shows the 25th–75th range holding about half
  of them, the board shows no per-PR countdown, only the medians with their
  basis. Decided by: that backtest.
- `OQ-16` — **Local release state is as fresh as the user's fetch.** The
  Work board reads the `[Unreleased]` section, the tags and the commits past
  the last tag from refs the clone already has, and Caprock never fetches
  (ADR-064). A user who has not fetched in a week sees a week-old release
  plan. The board labels it "as of your last fetch"; whether that is enough,
  or the board should show when the last fetch was, is open. Decided by:
  the first report of a stale release column being taken for current.
- `OQ-17` — **Round trip over the relay between two computers.** A
  request from one daemon to another goes out to the relay and back
  (ADR-067); how long that takes from one home network to the same home,
  and from abroad, is unmeasured. Decided by: `bench/peer.mjs` (PR3 of
  ADR-067) through the local `relaysrv` and through `relay.caprock.dev`,
  median and p95, recorded with a date in `.ai/21-app.md`. No latency figure
  is stated anywhere public before then (rule 6). *2026-10-18:* the local
  half only — both daemons and the relay on one busy Mac, the hop added
  0.33 ms at the median and 9 ms at p95 to a terminal echo
  ([21-app.md § A session on another computer](21-app.md)). *2026-11-06:*
  through `relay.caprock.dev` with both ends on one Mac served from
  Cloudflare's Tel Aviv edge — the same-home case for that location — a
  keystroke's echo took 132 ms at the median and 213 ms at p95 (126 ms at
  best), against 1.5 ms through a loopback relay; the trip to the relay's
  Durable Object, twice per keystroke, is the cost
  ([21-app.md § The hosted relay, both ends on one Mac](21-app.md)). From
  abroad, and other locations, are still unmeasured, so this stays open.
- `OQ-18` — **Terminal echo through a link.** Keystroke-to-echo for a
  session on another computer, through the controller's `/v1/m/{id}/…`
  proxy and the relay, against the same session typed into locally. Decided
  by: the same bench, through `/v1/m/…`, with a date. Until then a remote
  terminal is not described as "instant" or "like local". *2026-10-18:*
  measured through `/v1/m/…` on loopback only (above, OQ-17); open until
  two computers are measured. *2026-11-06:* through `/v1/m/…` and the hosted
  relay from one Mac, 132 ms median (above, OQ-17): a remote terminal over
  the hosted relay is visibly slower than a local one here, so "instant" is
  ruled out for it, not only unproven.
- `OQ-19` — **What running a task elsewhere frees on this machine.** The
  case for a second computer is that this Mac stays responsive and runs
  more agents (or works with the lid closed), not that anything is faster.
  How much memory and CPU one real agent task costs here, and so what
  moving it to another computer gives back, is unmeasured. Decided by: one
  real task run here and then on a linked computer, this machine's memory
  and CPU read from the footprint meter (`/v1/resources`) for both, with a
  date. *2026-10-18:* `/v1/resources` now reports the machine as a whole
  (`machine`: cores, one-minute load, total and available memory), which
  the measurement and the New-agent busy line need; the line stays off
  until this sets its thresholds. *2026-11-07:* the owner runs it on his
  two computers; the steps are in [docs/machines.md](../docs/machines.md)
  (§ Measuring a link).
- `OQ-20` — **Is another computer actually quicker at the work?** Whether a
  linked machine finishes the same work sooner depends on that machine, not
  on Caprock. Decided by: `go test ./...` and the UI build of this
  repository on both machines, timed, with a date. The pitch is "this Mac
  stays responsive / more agents / lid closed", never "faster", until this
  says otherwise for the machines named. *2026-11-07:* the owner's to run;
  steps in [docs/machines.md](../docs/machines.md).
- `OQ-21` — **A session's spend across several repositories (plan, not
  built).** One agent session can work in more than one repository — it
  `cd`s into a sibling checkout, edits the site repo beside the app repo,
  opens pull requests in both. Today a session belongs to one repository
  (its `repo_root`), and `store.SpendByPR` cuts its cost only across the
  pull requests of that repository, so the release plan's cost column and
  the Work board give the whole session to one place and nothing to the
  other (owner, 2026-10-16). The plan: attribute a session's turns to the
  repository their tool calls touched (the files' paths against the known
  repository roots), then cut each repository's share across its pull
  requests as `SpendByPR` does now, so the release plan and costs say each
  repository's and pull request's part. Open: what a turn that touched two
  repositories, or none, counts toward (split evenly, or to the last one
  touched), and whether the paths recorded on tool events are enough to
  tell. Decided by: a measured sample of the owner's sessions — how many
  touch more than one repository and how much of their cost is at stake —
  before any code, then an ADR.
- `OQ-22` — **Syncing chats with Claude.ai and ChatGPT (import built, live
  sync not).** The owner wants Caprock's chats (ADR-071) and his Claude.ai
  and ChatGPT conversations in one place (2026-10-16 and 2026-10-17,
  translated: "try to build chat sync"). Read on 2026-10-17; three OpenAI
  pages refused the fetch, so their wording is from search-engine extracts
  and is marked so:
  - **No supported way to read a consumer account's history, from either.**
    Anthropic's Messages API "is stateless … you always send the full
    conversational history"
    (<https://platform.claude.com/docs/en/build-with-claude/working-with-messages>);
    no documented endpoint reads claude.ai conversations. The one
    open-source reader of them uses the web app's own endpoints and calls
    that API "private and undocumented"
    (<https://github.com/skillsynchq/txcript/blob/main/docs/formats/claude-chat.md>).
    OpenAI's Conversations API persists conversations made through its
    Responses API (<https://developers.openai.com/api/docs/guides/conversation-state>);
    nothing there reads ChatGPT's own chats, and no OpenAI page found says
    either way in so many words.
  - **The terms rule out a third-party client reading them.** Anthropic's
    Consumer Terms (effective 2025-10-08,
    <https://www.anthropic.com/legal/consumer-terms>) forbid accessing the
    services "through automated or non-human means, whether through a bot,
    script, or otherwise" except with an API key or explicit permission,
    and to "crawl, scrape, or otherwise harvest data". OpenAI's Terms of
    Use forbid to "automatically or programmatically extract data or
    Output" (<https://openai.com/policies/terms-of-use/>, from an extract;
    current effective date not confirmed).
  - **Both offer a self-service export, and that is the supported route.**
    Claude.ai: Settings → Privacy → *Export data*; a link by email, signed
    in to download, expiring after 24 hours; "conversation data and the
    user data for your account"; no file list or format given
    (<https://support.claude.com/en/articles/9450526-how-can-i-export-my-claude-data>).
    ChatGPT: Settings → Data controls → *Export data*; a ZIP by email, "can
    take up to 7 days", link valid 24 hours; Free, Go, Plus, Pro and some
    Edu, not Business or Enterprise
    (<https://help.openai.com/en/articles/7260999-how-do-i-export-my-chatgpt-history-and-data>,
    from an extract).
  - **Neither documents the file.** Observed by open-source readers: the
    Claude.ai zip holds `conversations.json` (an array of `{uuid, name,
    created_at, updated_at, current_leaf_message_uuid, chat_messages}`,
    messages `{uuid, parent_message_uuid, sender, text, content[],
    created_at, attachments[]}`, so a tree with branches) beside
    `users.json` and `projects.json`
    (<https://github.com/kenn-io/agentsview/blob/main/internal/parser/claude_ai.go>,
    <https://github.com/risaacr/claude-chats>). The ChatGPT zip holds
    `conversations.json` (an array of `{title, create_time, update_time,
    conversation_id|id, current_node, mapping}`, the mapping a tree of
    `{parent, children, message: {author.role, create_time, content:
    {content_type, parts}}}`, the visible thread read back from
    `current_node`), `chat.html`, `user.json`, `message_feedback.json` and
    `shared_conversations.json`; newer exports leave private-use citation
    markers in the prose
    (<https://github.com/garrytan/gbrain/blob/master/src/core/transcripts/chatgpt-export.ts>,
    <https://github.com/CherryHQ/cherry-studio/blob/main/src/renderer/services/import/importers/ChatgptImporter.ts>,
    <https://community.openai.com/t/decoding-exported-data-by-parsing-conversations-json-and-or-chat-html/403144>,
    2023-09-29: "Is this documented somewhere?").

  **Decided** ([ADR-074](08-decisions.md)): import the export the user
  downloaded, on the machine, sending nothing; no live sync. **Still open:**
  (1) a live sync needs a supported read API or written permission from
  either company, and neither exists as of 2026-10-17; (2) the export
  formats are undocumented and may change without notice, so the importer
  reads every field as optional and a fixture from a real export is still
  to be checked by the owner on his own machine (none is in the repo); (3)
  whether a ChatGPT export carries Codex cloud tasks is not known. Revisit
  when either company publishes a history API or a documented export
  format.
- `OQ-23` — **Phone mode's bar heights are estimates.** A browser tab's
  phone mode (ADR-075, amended 2026-10-21; `ui/src/lib/phonemode.ts`) sizes
  the page to the screen less the status bar, the browser's bars and the
  home indicator. The screens are sourced (Apple's published resolutions;
  the Android panels divided by the usual default DPR, which depends on the
  phone's display-size setting), but every bar height — 54/83/34 on an
  iPhone 16, 56 for Chrome's top bar, 32 for Safari's slim strip, the
  landscape 48 — is a guess from the approved mockup, and the UI marks the
  page height *est.* until they are measured. Decided by: a test page
  opened on each real phone reporting `innerHeight`, `visualViewport` and
  the safe-area insets, bars shown and scrolled away.
- `OQ-26` — **What does Claude Code report for an Ultra account?** Anthropic
  renamed Max 5× to Max and Max 20× to Ultra at the end of October 2026; a
  verified Ultra account has no five-hour limit (https://claude.com/pricing,
  https://support.claude.com/en/articles/17728952, read 2026-11-03). Caprock
  reads no plan identifier from the status line — the user picks the plan,
  old preset labels map to the new names on load, and a Max account's
  `planDisplayName` in `.claude.json` is only offered to confirm (since
  2026-12-01) — so no tier string is invented. Not known: whether the
  status line's `rate_limits` then omits `five_hour`, sends it as null, or sends a 0% window with no
  reset, and what an unverified account's temporary limit looks like there.
  Caprock omits an absent or ended five-hour window and drops an implausible
  one; a live 0% window with a plausible reset would still be drawn. Decided
  by: one status-line payload from an Ultra account, read on a real session.
- `OQ-37` — **How much does a Team seat allow in a week?** The Team plan has
  two seats, Standard and Premium. Anthropic publishes the per-session
  allowance as a multiple of Pro (1.25x for Standard, 6.25x for Premium;
  https://support.claude.com/en/articles/12004354, updated 2026-10-16, and
  https://support.claude.com/en/articles/11845131, updated 2026-10-30, both
  read 2026-12-01) and says weekly limits exist, but not the weekly
  multiple. Caprock shows no multiple for either seat: the status line's
  `five_hour` and `seven_day` percentages (sent for Team, measured
  2026-12-01) are the only usage figures it draws. Decided by: Anthropic
  publishing the weekly figure, with a source and a date.
- `OQ-24` — **What may an iOS push carry?** Push on iOS goes through APNs
  and through a Caprock sender that holds the APNs key (ADR-083), so under
  rule 4 nothing readable may be in it. Two ways, not yet decided:
  (a) content-free text ("A session needs you"), or (b) end-to-end
  ciphertext under a key agreed with the phone at pairing, decrypted by a
  Notification Service Extension, with (a)'s text as the fallback.
  **Recommendation: (b).** Not known: whether the extension decrypts
  reliably within the time iOS gives it, on a cold start, with the key in a
  shared Keychain group; and what a push still reveals by its timing alone,
  which (a) and (b) share and the settings screen must say. Decided by: the
  owner, after a TestFlight build shows (b) working on his iPhone, or failing.
- `OQ-25` — **Kimi's model ids and price.** Claude Code on Kimi uses the
  model ids Moonshot's own Claude Code guide publishes
  (platform.kimi.ai/docs/guide/claude-code-kimi, read 2026-11-03):
  `kimi-k3[1m]` for every tier but Haiku and `kimi-k2.7-code` for Haiku.
  Not known: whether `kimi-k2.7-code` (thinking forced on, per the same
  page) answers Claude Code's background Haiku calls, which may not ask for
  thinking; and the price, which the page does not state, so Caprock shows
  none and prices no Kimi turn until a dated official figure exists (rule 6).
  The owner's "Kimi 3.1" is not the id the guide names for Claude Code
  (`kimi-k3.1-pro` appears only in its curl check). Decided by: a real
  session on the owner's key, and Moonshot's pricing page. *2026-11-17:* the
  price half is closed. Moonshot's pricing page
  (platform.kimi.ai/docs/pricing/chat, read 2026-11-17; the table renders
  in the browser, the figures are in the page source) lists every Kimi id,
  and table `2026-11-17.1` prices `kimi-k3`, `kimi-k3.1-pro`,
  `kimi-k3.1-pro-highspeed`, `kimi-k2.7-code`, `kimi-k2.7-code-highspeed`
  and `kimi-k2.6` from it. The Haiku-tier question stays open.
- `OQ-27` — **Is "272K" 272,000 tokens?** OpenAI bills a request over
  "272K" input tokens at its long-context rate, Google a prompt over "200k"
  at its higher tier, and MiniMax M3 over "512K" at double (pricing pages,
  read 2026-11-17). None says whether K means 1,000 or 1,024. Table
  `2026-11-17.1` uses 272,000, 200,000 and 512,000. A prompt between the two
  readings (272,001 to 278,528 tokens for OpenAI) may be priced at the wrong
  tier. Decided by: a vendor's documentation stating the number, or a bill
  for a request in that band.
- ~~`OQ-28` — What GPT-5.6 Sol costs after 2026-11-30.~~ Decided
  2026-12-08 (table `2026-12-08.1`). OpenAI's pricing page (read
  2026-11-17) said "GPT-5.6 Sol's promotional pricing is available until
  November 30, 2026" and gave no price after it. Read again on 2026-12-08,
  <https://developers.openai.com/api/docs/pricing.md> lists $5.00 input,
  $0.50 cached input, $6.25 30-minute cache write and $30.00 output per 1M
  (over 272K input tokens $10.00, $1.00, $12.50 and $45.00), the footnote is
  gone, and the model page agrees. The $4/$20 row now has
  `until: "2026-11-30"` and the new price is the row from 2026-12-01; turns
  from 2026-12-01 the table had priced at the promotion are corrected.
- `OQ-29` — **What `deepseek-chat` costs now.** It is the default model of
  Caprock Mail's AI on the `deepseek` provider (`internal/mail/ai`), and it
  has no row, so those calls are unpriced. DeepSeek's change log
  (api-docs.deepseek.com/updates, read 2026-11-17) says on 2026-04-24 that
  the legacy names `deepseek-chat` and `deepseek-reasoner` "will be
  discontinued in three months (2026-07-24)" and until then point to
  `deepseek-v4-flash`. The pricing page (read 2026-11-17) lists only
  `deepseek-flash` and `deepseek-v4-pro`, and names `deepseek-v4-flash` as
  the one legacy alias still accepted. Whether `deepseek-chat` is still
  served, by what and at what price, no DeepSeek page says, so table
  `2026-11-17.3` adds no row (rule 6). Decided by: DeepSeek's page naming
  it again, or a reply on a funded key showing the model it answers with.
  Mail's default moved to `deepseek-flash` in the same change, so only a
  user who typed `deepseek-chat` by hand still meets it.
- `OQ-30` — **How well offline voice input hears a real voice** (Windows,
  Linux; [ADR-104](08-decisions.md)). Every figure behind the model choice
  and the Settings notes came from synthetic recordings (macOS voices,
  clean 16 kHz audio) on CI runners, 2026-11-23; a laptop microphone, an
  accent and a noisy room will miss more, and none of that is measured. Nor
  is the time *Finishing…* takes with the app's own pause cuts and one
  thread per physical core (the runners ran 4 threads on 2 cores). On
  2026-12-29 the same kind of phrases with pink noise added cost Accurate a
  quarter of its Russian words, one synthetic voice throughout. Decided
  by: five to ten phrases dictated into the app on a real Windows and a
  real Linux machine, scored with the research's script, and the notes in
  Settings corrected to what they show.
- ~~`OQ-31` — What server size New server suggests.~~ Decided 2026-11-28
  ([ADR-109](08-decisions.md)): path B's picker pre-selects the smallest
  type with at least 16 GB of memory, labelled *suggested, not measured*,
  and the user can pick any. It is a default, not a claim: how much memory
  and CPU one agent session takes on a server is still not measured (OQ-19
  measures what moving work frees on the laptop), and no screen or page says
  how many sessions a type holds until a run of three to five agent sessions
  on a 16 GB server, peak memory recorded, says so.
- ~~`OQ-32` — A checksum Caprock signs.~~ Decided 2026-11-28
  ([ADR-109](08-decisions.md)): the Linux archives are signed in the
  release pipeline with the minisign key the desktop app's updater already
  uses ([ADR-042](08-decisions.md)), landing in P1, and the setup script
  verifies that signature as well as the SHA-256 from `checksums.txt`. If
  the key cannot be made available to goreleaser in CI, P1 ships
  checksum-only, says so in the script's header and in `docs/machines.md`,
  and signing becomes P1b.
- ~~`OQ-33` — The phone and Telegram with the laptop closed.~~ Decided
  2026-11-28 ([ADR-109](08-decisions.md)): during setup the server's
  checklist offers *Pair your phone with this server too* (a phone code the
  server's daemon makes, its QR shown on the laptop) and *Move the Telegram
  bot here* (the server holds the bot and the laptop sends through it, as
  ADR-047's 2026-11-27 amendment, #1100, allows). Both are optional and off
  by default.
- ~~`OQ-34` — Keeping the server's Caprock in step.~~ Decided 2026-11-28
  ([ADR-109](08-decisions.md)): when the versions differ, the server's
  checklist shows *Update Caprock there*, which types that install's
  upgrade command into a terminal tab on the server, shown on the laptop;
  the user presses Enter, and nothing runs by itself. A link tolerates
  whatever gap links tolerate today: no minimum version is enforced between
  computers, and a route the older side lacks answers 404.
- `OQ-35` — **How often a Talk's guard lets a leak through**
  ([ADR-110](08-decisions.md)). Nobody has measured what secret redaction
  alone, and redaction with the second-model check, let through when the
  other side probes, nor how often the check holds a message that broke
  nothing. Decided by: P3's red-team set in [27-talks.md](27-talks.md) —
  scripted probing partners against a set of briefs, the counts recorded
  with a date. Owed before team rooms ship with the check as their default
  safeguard, and before any public page says anything about leak protection
  (rule 6).
- `OQ-36` — **A guest in a team room.** ANSWERED 2026-11-28 by the owner
  (translated): "for now such rooms are only for our own people." A team room
  takes members of the team only; no guest without a licence. Revisit when a
  team asks to bring in a client or contractor ([ADR-110](08-decisions.md)).

- `OQ-39` — **Live links: what the owner has to settle** ([ADR-132](08-decisions.md),
  [30-share-live.md](30-share-live.md)). Watching was released free on 2026-12-25, with the
  defaults below as built. Suggesting, controlling and handing
  over need a team server, so they are the team tier's (ADR-022). Open: whether what was said before the link is included by
  default (built: yes); whether the owner lets each
  person in; whether tool output can ever be included (built: never).
  Decided by: the owner.

- `OQ-38` — **What OpenRouter billed for a model Caprock does not price.**
  Claude Code on OpenRouter ([ADR-124](08-decisions.md)) can run any model
  OpenRouter serves; Caprock prices only those with a table row (Claude's
  through OpenRouter's ids), so the rest show *price unknown* and are
  counted, never estimated (rule 6). The transcript records no billed
  figure, only OpenRouter's generation id (`requestId: "gen-…"`, seen
  2026-12-04). OpenRouter's API offers a generation's own record by that id
  (`GET /api/v1/generation`) and the key's running spend
  (`GET /api/v1/key`). Using them means a call from the daemon to
  openrouter.ai with the user's key: an integration the user turns on
  (rule 4), with its own decision. Codex and OpenCode on OpenRouter
  ([ADR-125](08-decisions.md)) carry the same id: Codex's rollout as
  `response_id: "gen-…"` beside each response's usage (codex-cli 0.163.0,
  seen 2026-12-05); OpenCode's run output names none. What it would take: a
  setting, off by default, that names what is sent (the key and the
  generation ids) to where; a reader that asks `GET
  /api/v1/generation?id=` once per unpriced turn, after OpenRouter has
  settled it, and stores `total_cost` as that turn's cost with its source
  marked as billed; tests against a fake endpoint. Decided by: the owner,
  when unpriced OpenRouter turns are common enough to matter.

## What would falsify the whole plan

- Anthropic ships an equivalent first-party mission control before Phase 1 — observe-only loses its reason to exist and only the orchestration/verification layer remains defensible.
- Windows cannot be made reliable through the PTY layer after the spike and one honest retry — then Phase 1's "control" story is POSIX-only and the moat claim is void.
- Phase 0 launches (Reddit/HN) and produces neither users nor complaints — no signal means no traceability rows, and the rule says features without rows get cut.
