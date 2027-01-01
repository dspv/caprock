# Caprock — Decisions

The ADR log: decisions that are closed, with the reasoning that closed them. **Check this file before reopening anything.** A decision reversed without a new ADR is not a decision, it is drift.

Format: what was decided, what it rules out, and what would justify revisiting it. ADR-001…008 and ADR-010…012 were settled in the spec (resolved 2026-08-18; ADR-012 comes from task T2's wording). ADR-009 and ADR-013…018 were made while preparing this repo for development on 2026-08-18 and are **marked "repo-prep decision"** — Dima can overrule any of them.

---

## ADR-001 — Name: Caprock, hosted at caprock.dev

**Date:** 2026-08-18 · **Status:** accepted

The brand, the domain, and the "honest measurement" reputation from the Python measurer carry over; the launch story is "Caprock's big brother", not a cold start.

**Rules out:** fortem.dev (off-topic SEO authority, brand mixing with the ECS product); any new name.

**Revisit if:** open-core happens and an org-level brand is needed — even then caprock.dev stays as product domain or redirect.

---

## ADR-002 — License: Apache-2.0

**Date:** 2026-08-18 · **Status:** accepted

Consistent with the existing Caprock, and carries a patent grant.

**Rules out:** MIT (the corpus template's default LICENSE was MIT and was replaced), AGPL/BSL/source-available.

**Revisit if:** the open-core decision ([ADR-005](#adr-005--monetization-free-oss-through-phases-01-open-core-deferred-solo-mode-free-forever)) requires a different license for a paid tier — the solo/local core stays Apache-2.0 regardless.

---

## ADR-003 — UI stack: React + Vite, embedded in the Go binary via `go:embed`

**Date:** 2026-08-18 · **Status:** accepted

Single-binary distribution is preserved: `go build` yields one file per OS that serves the SPA at `/`. The only thing Electron buys is bundling Chromium; a Go daemon + browser tab gives the same UI with zero ABI pain, one `go build` per platform, and the option of a TUI later.

**Rules out:** Electron; a separately deployed frontend; native-addon dependencies of any kind.

**Revisit if:** a desktop wrapper is wanted for Phase 3 — Tauri/Wails is a *packaging* decision layered on top, not an architecture change.

*Amended 2026-10-05 by [ADR-038](#adr-038--the-desktop-app-is-a-thin-tauri-v2-shell-around-the-existing-react-ui-and-xtermjs-on-the-go-daemon):*
the wrapper is now wanted, and is that packaging decision: a Tauri v2 window
around this same UI, still served by the binary.

---

## ADR-004 — Observe-only for externally started sessions: yes, it is the Phase 0 wedge

**Date:** 2026-08-18 · **Status:** accepted

The much larger population runs `claude` in a terminal today and wants to see what it's doing and costing without adopting a runtime (traceability #7). The user-level hook shim + transcript tailing captures every session on the machine.

**Rules out:** requiring sessions to be spawned by Caprock to be visible; per-project-only hook registration as the default.

**Revisit if:** the user-level registration proves too intrusive in launch feedback — a per-project mode would be added, not substituted.

---

## ADR-005 — Monetization: free OSS through Phases 0–1; open-core deferred; solo mode free forever

**Date:** 2026-08-18 · **Status:** accepted, and its condition has since been met — see [ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more)

> Read the "Rules out" below with its scope: it forbade paid surfaces **in
> Phases 0–1**, and the revisit condition — Phase 2 shipping with measurable
> pull — is what happened. Paid plans on an offline licence key are live. Solo
> mode is still free forever, which is the part this entry says is never
> revisited.

Adoption friction is the enemy at launch; the trust story is "local-first, zero servers, runs on the subscription you already pay for". The open-core (team/cloud tier) decision waits for post-Phase-2 traction.

**Rules out:** paywalls, license keys, telemetry, or "phone home" of any kind in Phases 0–2; any pricing page before traction exists.

**Revisit if:** Phase 2 ships and there is measurable pull for team/cloud features. Solo/local mode stays free permanently — this part is not revisited.

---

## ADR-006 — PTY backend: ConPTY-capable wrapper behind our own `ptyman` interface

**Date:** 2026-08-18 · **Status:** accepted (backend candidate pending T0 spike)

`creack/pty` is POSIX-only. First candidate is `aymanbagabas/go-pty` (delegating to `creack/pty` on POSIX, ConPTY on Windows) behind our own `ptyman` interface so the backend is swappable; a one-day spike (T0) confirms it builds and passes a smoke test on all three OS. Windows startup failure is exactly where the incumbent bleeds users.

**Rules out:** shipping any PTY code that has not passed the Windows matrix job; a POSIX-only Phase 1.

**Revisit if:** the T0 spike fails on Windows — then evaluate ConPTY directly via `golang.org/x/sys/windows`; the `ptyman` interface stays.

---

## ADR-007 — The harness *is* Caprock: new Go codebase in `dspv/caprock`; Python measurer frozen

**Date:** 2026-08-18 · **Status:** accepted

Python is wrong for a long-running daemon owning PTYs and the Headroom dependency ties the roadmap to an upstream built for a different purpose; a mission-control daemon must own its ingest path. The brand, cost/cache math, and JSONL knowledge port over (rewrite, not wrap). Personal profile for the launch story and portfolio visibility; transferable to an org later if open-core happens. The Python repo is archived read-only; published PyPI versions keep working.

**Rules out:** pivoting Caprock-python in place; wrapping the Python code; carrying Headroom.

**Revisit if:** never for the language choice; the repo location moves to an org only if open-core happens.

---

## ADR-008 — Hooks are the source of truth for activity; single normalized event stream

**Date:** 2026-08-18 · **Status:** accepted

Two data planes (terminal bytes, hook events) plus transcript accounting all normalize into one `Event` type consumed by the UI, stats, orchestrator, and any future avatar skin. Hooks are real-time and tool-level; transcripts lag but carry token usage; PTY bytes are the last-resort fallback.

**Rules out:** parsing PTY output to infer activity when hooks are available; per-consumer event shapes.

**Revisit if:** Anthropic ships a first-party structured activity stream that supersedes hooks — then it becomes another source feeding the same `Event`.

---

## ADR-009 — Hook transport is the `caprock-hook` shim binary, not Claude Code's native http hook type

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision (verified against the hooks reference the same day)*

Claude Code now supports `{"type":"http","url":…}` hooks that POST the same JSON directly. That would remove one binary — but on connection failure (daemon not running) Claude Code surfaces a `<hook name> hook error` notice in the user's transcript on every event. Caprock's trust contract says a stopped daemon must be invisible to the user's session; only a shim that swallows failures and exits 0 delivers that. The shim also gives us the Phase 2 Stop-decision request-response with a hard 5s budget and stdout control.

**Rules out:** registering `type: "http"` hooks in `~/.claude/settings.json` in v0.x.

**Revisit if:** Claude Code adds a "silent on failure" option for http hooks, or the shim's install/uninstall proves to be a support burden.

---

## ADR-010 — Hive state lives in files; the router is the single git committer; the Stop hook is the autonomy engine

**Date:** 2026-08-18 · **Status:** accepted

Plain files over cleverness: mailboxes and task state are markdown/JSON on disk, inspectable with `cat`; SQLite mirrors them for the UI and is rebuildable by rescan. Agents never run git on the hive repo — one writer avoids merge conflicts and gives a clean ledger. Forcing continuation via the Stop hook (`decision: block`) uses a mechanism Claude Code already honours, with a hard loop-guard.

**Rules out:** database-only task state; agents committing to the hive; a bespoke agent API for orchestration.

**Revisit if:** file-based mailboxes hit a concurrency or scale wall in real use (many agents, high message rate).

---

## ADR-011 — One server, one port (default 22776), per-run bearer token; loopback only

**Date:** 2026-08-18 · **Status:** accepted · **Amended:** 2026-09-11 (default port), 2026-10-05 (relayed loopback)

`/v1/hook`, the REST API, the WebSocket, and the UI share one listener on `127.0.0.1:22776`; `runtime.json` carries `{port, token}` for the shim. Unix sockets are not portable to Windows; a single loopback listener with a random per-run token is the same code on all OS and keeps everything local.

**2026-09-11 amendment — the default moved to 22776.** `4173` is Vite Preview's
default port, so a developer running `vite preview` beside Caprock hit a bind
collision on the very machine Caprock is built for. A fresh install now defaults
to **22776** (unassigned by IANA, spells CAPRO on a phone keypad, below the
common ephemeral range). An existing install that never wrote `config.json`
keeps its old `4173` origin — the presence of `caprock.db` is the durable
evidence it predates the change, and a port is part of a browser origin, so
silently moving it would strand bookmarks and LAN-pairing tokens held in
localStorage. The one-server-one-port shape is unchanged; only the default
number moved.

**2026-10-05 amendment — loopback is the machine only when nothing relayed it.**
"Loopback only" was read as "a loopback peer is the owner", and the kernel
names only the last hop. A tunnel or reverse proxy on the Mac — cloudflared,
ngrok, Caddy, `tailscale serve`, `ssh -R` — connects from 127.0.0.1 for a
visitor from anywhere, so that visitor got every right the owner has with no
token: a `curl` through the tunnel with `Content-Type: application/json` passed
the CSRF layers and could `POST /v1/agents`. ADR-036 had already named this for
`tailscale serve`. A loopback request now counts as from the machine only when
it carries no proxy header and its `Host` names loopback; otherwise it is a
device under ADR-029/ADR-034 — a paired token and its role, or `401`, and with
network access off simply `401`. Headers are read for presence only, which is
safe in this direction: a caller can add one to lose rights, never to gain
them. `Host` is compared by hostname, not port, so `ssh -L` on another local
port (the owner's own forward) and Vite's dev proxy keep working, and a TCP
relay that adds no header is still caught by the name the visitor typed. Not
covered: a relay configured to strip every marker and rewrite `Host` to
localhost — only the owner can set that up, and it is indistinguishable from a
local client. Contract: `.ai/03-contracts.md`, *Who may connect*.

**Rules out:** Unix-domain-socket hook transport; binding non-loopback interfaces; a separate hook port; trusting a loopback peer that a proxy or tunnel relayed.

The choice was checked against the boundary cases that prompted the report.
`4173` is Vite Preview's default and is registered by IANA (TCP Reserved; UDP
`mma-discovery`), so it is a poor default for a tool commonly developed beside
Vite. Ports 80/443 require privileged binding or certificates; 49152–65535 are
IANA's dynamic/private range and Windows' default dynamic range; Linux commonly
uses 32768–60999 for ephemeral client ports. “Pretty” alternatives such as
41717 or 42424 therefore risk colliding with ordinary outbound connections.
Random-port fallback was rejected because the stable origin is part of browser
bookmarks, localStorage, LAN pairing, and installed-service arguments. **22776**
is unassigned in the IANA registry, below those ephemeral ranges, and spells
`CAPRO` on a phone keypad. It is a stable, loopback-only default, not a claim
that the number is reserved forever; an explicit `config.json` or `--port`
still wins.

Sources: [Vite preview options](https://vite.dev/config/preview-options),
[IANA service-name registry](https://www.iana.org/assignments/service-names-port-numbers/service-names-port-numbers.csv),
[Chromium restricted ports](https://chromium.googlesource.com/chromium/src/+/master/net/base/port_util.cc),
[Linux IP sysctl documentation](https://kernel.org/doc/html/v6.1/networking/ip-sysctl.html),
and [Microsoft's Windows dynamic-port guidance](https://learn.microsoft.com/en-us/troubleshoot/windows-server/networking/service-overview-and-network-port-requirements).

**Revisit if:** a remote/team mode is ever built (post open-core decision) — that would be a new listener with real auth, not a change to this one.

---

## ADR-012 — SQLite via `modernc.org/sqlite` (pure Go); no CGO anywhere

**Date:** 2026-08-18 · **Status:** accepted

Keeps CGO off and cross-compilation trivial: one runner builds static binaries for three OS. A CGO SQLite would reintroduce the toolchain/ABI failure class we are explicitly avoiding.

**Rules out:** `mattn/go-sqlite3`; any dependency that requires a C toolchain.

**Revisit if:** a measured performance problem in the event write path cannot be solved with batching/WAL — unlikely at Caprock's write rates.

---

## ADR-013 — Data dir and config conventions

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision*

Data dir = `os.UserConfigDir()/caprock` (macOS `~/Library/Application Support/caprock`, Linux `~/.config/caprock`, Windows `%AppData%\caprock`), overridable via `CAPROCK_DATA_DIR`. It holds `caprock.db`, `runtime.json` (0600), the installed `caprock-hook` binary, an optional user `pricing.json` override, and `config.json` (loop-detector K/T, auto-pause opt-in, port). Chosen because it is what the Go standard library resolves per OS with no extra dependency, and it keeps everything a user might want to delete in one place.

**Rules out:** dotfiles scattered in `$HOME`; writing anything into the user's project directories except the hive (Phase 2, explicitly registered by the user).

**Revisit if:** users ask for XDG-strict paths on macOS — a `CAPROCK_DATA_DIR` override already covers it.

---

## ADR-014 — Commit to `master` directly until Phase 0 T6, then PRs

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision*

The spec's "every task = one PR" rule is right once there is a running product to protect. During bootstrap (docs migration, T1 scaffold, T2 store, T3 hookd/shim, T4 ingest, T5 rollup, T6 api) there is one contributor, no users, and CI is being built at the same time; PR ceremony would only slow the loop. From **T7 (first UI slice) onward** every task lands as a PR referencing its task ID with the AC checklist, because from that point a broken build is user-visible and reviewable diffs matter. Dima asked the agent to pick the line; this is it, and it is earlier than the "after Phase 2" ceiling he allowed.

**Rules out:** force-pushes to `master` at any time; direct commits after T6.

**Revisit if:** a second contributor arrives before T7 — then PRs start immediately.

---

## ADR-015 — Pricing source: Anthropic first-party pricing page, versioned; the legacy repo has no `pricing.json`

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision*

The spec says to copy `pricing.json` from Caprock-python; on inspection the legacy repo has no such file — it priced via Headroom/litellm and hard-coded Sonnet 4.5 Bedrock list prices in one measurement script, and stored only cache-savings token-equivalents. `pricing/pricing.json` is therefore authored fresh from the Anthropic first-party pricing page (per-MTok base input, 5m/1h cache write, cache read, output; fetched 2026-08-18) with `source` and `fetched_at` recorded, and versioned. The T5 parity test compares against the *formula* ported from `_savings.py` on our own fixtures, not against a legacy artifact that does not exist.

**Rules out:** inventing or "remembering" prices; unversioned in-place edits to the table.

**Revisit if:** the legacy transcript fixtures are found somewhere else, or Bedrock/Vertex pricing is added ([OQ-02](12-risks.md#open-questions)).

---

## ADR-016 — Corpus layout: numbered `.ai/` files, minimal root, spec deleted after audit

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision*

The spec proposed `.ai/product.md`, `.ai/architecture.md`, … and told us to adjust to the template's conventions, never the other way around. The template fixes `00/01/08/12/14`; free slots are used as `02-architecture`, `03-contracts`, `04-ui`, `05-orchestration`, `06-engineering-rules`, `09-execution-plan` (roadmap + all phase plans in one file), `10-infrastructure`. Root holds `README.md`, `LICENSE`, `CLAUDE.md`, `AGENTS.md` (the template's accepted duplicate entry point) and nothing else; the corpus template's own `TEMPLATE.md`/`CONTRIBUTING.md` are removed. The audit checklist the spec wants as `.ai/migration-audit.md` lives at `docs/migration-audit.md` (human-facing, archival — `docs/` is that place in this template) and may be pruned after Phase 0 ships. `CaprockV2-SPEC.md` is deleted after a green loss audit, as the spec itself and Dima instructed, rather than archived.

The orchestrator system prompt the spec places at `.ai/orchestrator.md` takes the free numbered slot `.ai/07-orchestrator.md` when T21 creates it.

**Rules out:** unnumbered `.ai/` files; extra root markdown files; keeping the spec around as a shadow source of truth.

**Revisit if:** the corpus template changes its numbering convention.

---

## ADR-017 — Toolchain: Go 1.26, `modernc.org/sqlite`, `coder/websocket`, `fsnotify`, `cobra`, React 19 + Vite 8 + TypeScript 7 (native), Tailwind 4, Vitest

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision*

Latest stable of everything, verified against the registries on 2026-08-18 ([10-infrastructure.md § Versions](10-infrastructure.md#versions-verified-2026-08-18)). `coder/websocket` over `gorilla/websocket`: context-native API, actively maintained, no wsutil boilerplate. `cobra` for the CLI because `up/down/status/hooks install|uninstall` wants real subcommands, help, and completions. TypeScript 7 (the native Go-based compiler) is used only for typechecking — Vite transpiles — so a regression there costs one config line to fall back to 6.x.

**Rules out:** `gorilla/websocket`, `mattn/go-sqlite3`, `urfave/cli`, CRA/Next.js for the UI, CSS-in-JS runtimes.

**Revisit if:** any of these blocks the Windows job or the T0 spike; the swap cost is local to one package.

---

## ADR-018 — Release mechanics: goreleaser, tags `v0.x.y`, three static binaries + the shim per OS

**Date:** 2026-08-18 · **Status:** accepted · *repo-prep decision*

The spec names goreleaser for T10 (v0.1.0 tag + binaries). Each release ships `caprock` and `caprock-hook` for darwin/linux/windows × amd64/arm64 (windows/arm64 included because ConPTY is architecture-neutral), built with `CGO_ENABLED=0`, `-trimpath`, and the version stamped via `-ldflags`. Homebrew tap / winget / `go install` come after v0.1.0 based on demand.

**Rules out:** hand-built release artifacts; releases without a green three-OS smoke job.

**Update 2026-08-19:** shipped with v0.1.0. Each release also produces a macOS **universal** binary and pushes a **Homebrew formula** to `dspv/homebrew-tap` (`brew install dspv/tap/caprock`), which needs a `HOMEBREW_TAP_TOKEN` PAT — see [10-infrastructure.md § CI/release](10-infrastructure.md) and [docs/RELEASING.md](../docs/RELEASING.md). A CLI binary ships as a formula, not a cask — casks are for GUI `.app` bundles, and a formula also installs on Linux Homebrew. **Update 2026-08-20:** a Scoop bucket (`dspv/scoop-bucket`, Windows) is pushed on release too, and the built dashboard is committed under `internal/api/dist/` so `go install …/cmd/caprock@latest` embeds a real UI (a CI `dist-check` keeps it in sync). winget still deferred (needs a PR into `microsoft/winget-pkgs` + their review) until there is Windows demand.

**Update 2026-08-20 — the `brews` deprecation is refused on purpose.** goreleaser marks `brews` deprecated and points at `homebrew_casks`. That is not a rename and we are not taking it: casks are macOS-only, and Homebrew on Linux raises `"This cask requires macOS"` unless the cask declares `supports_linux?` — which a goreleaser-generated cask over darwin archives does not. Adopting it would break `brew install dspv/tap/caprock` on Linux, which the README promises and the shipped formula delivers (it carries `on_linux` amd64/arm64 blocks), and would reverse the cask → formula move made the previous day.

The trade is a warning against a broken install, so the warning stays. Measured on 2026-08-20 against goreleaser 2.17.1 — the current latest — `goreleaser release` and `goreleaser build` succeed and only warn (v0.9.8 shipped through that path); only `goreleaser check` exits non-zero. Upstream removes deprecated options on major versions only, so `brews` holds for all of v2.

**Revisit if:** goreleaser v3 ships and actually removes `brews` — at which point Linux likely needs a hand-maintained formula in the tap beside the generated cask, and `brew install dspv/tap/caprock` has to keep resolving for both. Or the desktop wrapper (Phase 3) needs installers — goreleaser stays for the binaries.

---

## ADR-019 — `caprock up` detaches by default; hook-install consent is a TTY prompt (or `--yes`); sessions end on `SessionEnd`, or after an hour of silence

**Date:** 2026-08-18 · **Status:** accepted, except for session lifetime — **that part is superseded by [ADR-028](#adr-028--a-session-ends-when-its-process-does)** · *repo-prep decision (made while building T1–T6; resolves OQ-08)*

> **The timeouts below are history.** A session no longer ends after an hour, or
> after any period of silence: it ends when its process does. The "Revisit if"
> at the foot of this entry asked for exactly the evidence that arrived —
> 44 sessions paused for more than an hour and then continued — so the sweep is
> now a backstop for sessions with no known pid, and `SessionEnd` no longer ends
> a session either, because it also fires on `/clear` and Escape. Read ADR-028
> for what replaced this.

`caprock up` re-executes itself as a detached background process logging to `<data_dir>/caprock.log` and returns once `runtime.json` appears; `--foreground` keeps it attached (dev, CI, service managers); `caprock down` asks the daemon to stop over `POST /v1/shutdown` with the per-run token (works identically on Windows, no signals). Hook install: when any of the registered events is missing and stdin is a TTY, `up` explains what it will write and asks `Install now? [Y/n]`; `--yes` answers for scripts; a non-TTY without `--yes` skips with a hint (transcript tailing still works). Session lifecycle: `active` → `idle` after 5 min → `ended` after 12 h without events, so the Now screen shows what is running today rather than every session ever ingested (superseded by the 2026-08-31 update below). The `caprock-hook` binary is copied from beside the `caprock` executable into the data dir; if absent, `<caprock> hook` (a hidden subcommand over the same `internal/shim` code) is registered instead, so a single-binary install still works.

**Update 2026-08-20:** `caprock up` also offers to register the **statusLine** (`caprock statusline`, which feeds Pro/Max plan-limit windows to the Cost screen) under the same consent contract — a TTY prompt, `--yes` for scripts, and a hint when skipped. It is written to the same `~/.claude/settings.json` (backed up once), never clobbers a statusLine the user already set to something else, and can be managed explicitly with `caprock statusline install|uninstall`. Without it the dashboard still works; only the plan-limit view needs it. Also: on a detached-start timeout `up` now surfaces the real cause from `caprock.log` (most often "port already in use → try `caprock status`/`caprock down`, or `--port`") instead of a bare "did not report ready" message.

**Update 2026-08-31 (session end is an event, and the sweep is only a backstop):** the shim now also registers **`SessionEnd`**, and it ends the session the moment the user leaves it. The 12-hour sweep was never a lifecycle signal — it was the *only* signal, because nothing consumed the one hook that says a session is over. The visible cost was that the Now screen counted a whole day's finished sessions as live (14 sessions, 0 active) and the live pulse drew a row per known session, so a day in one repository became six identical rows over six flat hairlines. With a real end event the sweep drops to **1 hour** and becomes what it should always have been: the case where the hook never fired — `kill -9`, a closed terminal, a dead host. Ending early is cheap because it is not a tombstone: the session upsert revives an ended session on its next event, which is the same rule that already stopped a daemon restart from burying a working agent.

**Rules out:** blocking prompts in non-interactive runs; a Unix-signal-only `down`; keeping every historical session in the active list; inferring the end of a session from silence alone when the agent reports it.

**Revisit if:** users want `up` to stay attached by default, or a service-manager integration (launchd/systemd) replaces the detach; or an hour of silence proves too short for a workflow that keeps a session open across a long break *and* loses its `SessionEnd` (the pair is what would make it wrong).

---

## ADR-020 — Untrusted-writer boundaries: hive paths are validated, worker branches are never force-reset, and Caprock's writes to the user's files are reversible

**Date:** 2026-08-23 · **Status:** accepted · *security audit of v0.17.0*

A security audit found five defects sharing one root cause: **Caprock treated files written by a worker Claude session as trusted input.** A worker runs with `--dangerously-skip-permissions` and is the *designed* author of mailbox messages and task files, so no external attacker is needed — a confused or prompt-injected worker is enough. The decisions taken:

- **Every id that becomes a path is validated at the point of use, not only at creation.** `Send` validated its `to`; `Deliver` re-parsed the message from disk and did not, so `to: ../../../x` made `MkdirAll` + write land anywhere on the machine — `~/.zshrc` or `~/.claude/settings.json` with partly-controlled content is code execution as the user. `CreateTask` validated its id; `GetTask`/`UpdateTask` did not, and `ListTasks` reads the id from *inside* a task file, so a hand-written file was a traversal primitive on the next write. `validID` now runs in all of them, backed by a `withinRoot` containment check as a second layer that survives a future weakening of `validID`.
- **A refused message is quarantined, not dropped and not fatal.** It moves to the sender's `rejected/` and is ledgered as `mail.rejected`. Dropping it would erase the evidence that a worker misbehaved; leaving it in the outbox would retry it forever; failing the whole pass would let one poisoned file wedge every other agent's mail.
- **A worker's branch is never worth a user's commits.** `git worktree add -B` force-reset an existing branch, and since worker names are predictable and nothing removed branches, a second run silently dropped the user's commits to the reflog. It now reattaches to the worktree it already owns, and otherwise refuses with an error naming the branch and the fix. `-b` replaces `-B` so the failure is loud even if the checks are bypassed.
- **Worktrees and branches are deliberately NOT auto-removed.** Removing a worktree on task completion would delete unmerged commits — exactly the data loss this ADR closes — and it would contradict [05-orchestration.md § the visible-output rule](05-orchestration.md), which requires a `done` card to show *where the work is* and *how to take it*, with landing left to the user. Accumulating worktrees is a housekeeping cost the user can see and undo; deleting their work is neither. A future `caprock worktree prune` that removes only worktrees whose branch is fully merged would be the safe form of cleanup.
- **What Caprock writes into the user's files, Caprock can put back.** `~/.claude.json` is read and written through the ordered-JSON codec, because a `map[string]any` round-trip sorted the user's 200KB config alphabetically and truncated integers past 2^53. Folder-trust grants are recorded in Caprock's own data dir so `hooks uninstall` revokes exactly what Caprock granted and never a folder the user trusted themselves. The `settings.json` backup refreshes when the content changed instead of being taken once and going stale for months, keeps the oldest (pre-Caprock) snapshot plus the most recent few, and `caprock hooks restore` exists to use them.

**Rules out:** trusting any field parsed out of a hive file to be a safe path component; force-resetting a branch under any circumstance; deleting a worktree that may hold unmerged work; whole-file rewrites of a user's config through an order-losing codec; one-way changes to files Caprock does not own.

**Revisit if:** the hive gains a legitimate need for hierarchical agent ids (then `validID` needs a defined grammar rather than a character denylist, and `withinRoot` becomes the primary guard); or worktree accumulation becomes a real complaint, in which case the merged-only prune above is the shape to build.

## ADR-021 — The team tier is self-hosted, and the free product is not carved up

**Decided 2026-08-25.** What the product is: [17-teams.md](17-teams.md); the laptop's half: ADR-120.

A team version aggregates what the single-machine product already computes:
cost per person and per repository across every machine, one live screen, loop
alerts anyone can see. Three decisions fix its shape.

**Self-hosted only.** The team runs the server on a box they control. Caprock's
whole premise is that a binary reading every transcript on a developer's disk
sends nothing anywhere; a hosted tier would mean shipping prompts, replies and
tool output to us, and no engineering leader signs that off for a cost
dashboard. The privacy promise is the product, not a feature of it.

**The free product stays whole.** Everything Apache-2.0 today remains so and
unchanged. What is paid is the cross-machine aggregation, which cannot be had
by running the free binary harder — so nothing is removed from anyone to
manufacture a reason to pay.

**The reporter cannot leak prose.** It sends session identity, totals and the
activity phrase. Prompts, replies and tool output are absent from the payload
by construction rather than by configuration, so a misconfiguration cannot
send one.

Deliberately excluded from a first version: SSO, roles, budget enforcement that
stops someone else's session, a cross-machine task runner. Each is a real
request that is cheaper to add once asked for than to guess at now — and
killing a colleague's session from a dashboard is the kind of feature that gets
a tool banned rather than adopted.

## ADR-022 — The licence key is an offline string with an expiry, and nothing more

**Decided 2026-08-26.**

Paid features unlock when a key is present. The key is a plain string carrying
its own expiry, pasted into the dashboard's settings, checked locally. No
signature, no online validation, no machine binding.

**No online check, ever.** [Rule 4](../CLAUDE.md) is not a feature of this
product, it is the argument for it: `/teams/` says counters leave a machine and
content never does, and that sentence is what turns a security review into a
conversation. A licence call home would be the first mandatory outbound request
in a tool sold as local-first, and it would break in exactly the situations
where a paying customer is least forgiving — on a plane, behind a corporate
proxy, on an air-gapped machine.

**No cryptography either.** The binary is Apache-2.0. Anyone who wants the
features can delete the check and rebuild in five minutes; an Ed25519 signature
would raise that to fifteen. That is not defence, it is a week of work spent
producing the *feeling* of defence. The key is a convenience for people who
want to pay, not a lock against people who do not — and it is the same thing
Ubuntu Pro's `pro attach` is, minus the servers that make theirs enforceable.

**The real risk is the opposite one.** With zero paying customers, the failure
worth engineering against is not theft; it is someone paying and not receiving
the feature. Everything above optimises for that: a key that works offline
cannot fail to work.

**Seven days of grace after expiry.** Features keep running for a week with a
warning. A card that did not go through, a bank holding a renewal, a changed
address — none of those are the customer choosing to stop paying, and an angry
email from someone cut off by their bank's timing costs more than a week of
features given away.

**When to revisit.** If a key is published somewhere public and we see it, add
revocation. Not before, and not because someone might. That is an open question
in [12-risks.md](12-risks.md), not a promise of future work.

**A paid feature must be one that does not exist yet.** The free product is the
whole product for one person, and the moment a lock covers something that used
to work, the free tier becomes a hostage and every promise on the site reads as
a sales tactic. `ui/src/components/Paywall.test.tsx` enforces it by reading the
screens: a lock may only wrap a feature marked unbuilt, it may never wrap a
panel that reads live data, and every feature we charge for must be visible
somewhere so people can see what they would be buying.

It has already been decided against us twice. The cap's locked preview showed
today's real spend behind glass — a figure the same screen gives away for free
at the top, so a user would have seen their own number blurred and read it,
correctly, as something taken away. And third-party pricing was going to be
paid until the prices turned out to be cheaper to add than to gate: DeepSeek
and MiniMax now cost out for everyone, and the feature was removed from the
paid list rather than kept as a claim.

**Amended 2026-10-04: the tool drill-down is gated on the server.** The
drill-down's Premium half — output, failure rate and trend per group, and the
hints — is new: the per-tool totals stay free in Breakdown and Lifetime, and
nothing that used to be shown is now locked. Its gate goes further than
[ADR-023](#adr-023--gemini-runs-on-a-key-caprock-never-holds-read-from-the-environment)
drew it, which kept server checks for features that spend money or reach the
network. A drill draws a panel, but its paid half *is* the response: a gate
that only blurs the page hands every figure to anyone who opens the network
tab. So `GET /v1/tools/drill` removes those fields without an active licence
and sends one hint in full as the teaser, and the UI's blur is placeholder
glyphs over nothing. A feature whose paid part is a computation gets this
server gate; a feature whose paid part is a control, like the spend cap,
keeps the page gate.

**What this constrains.** Paid features must be things the local binary can
switch on. Anything that needs our infrastructure — cross-machine aggregation,
the weekly report's delivery — is enforced by that infrastructure and needs no
key at all, which is the tier boundary [ADR-021](#adr-021--the-team-tier-is-self-hosted-and-the-free-product-is-not-carved-up)
already draws.

**Amendment 2026-12-24: live links.** Its first half is accepted (the owner had
watching released, 2026-12-25). The second ships as written here, since only
a team server can confirm a person; its price is the team tier's. A read-only
live link ([ADR-132](#adr-132--a-session-is-shared-live-by-a-link-with-an-identity-of-its-own))
is free, for everybody; suggesting, controlling and handing over a session
belong to the team tier. Nothing above forbids the free half: watching runs on
the user's own machine and our relay already carries it for phones, and each
link shows Caprock to a coworker, which is how it spreads inside a company.
The paid half needs what only a team has: people a team server vouches for,
rights that belong to them, and a log of who did what. The owner
can still change it.

**Amended 2026-11-30: only cloud services are paid** (owner decision
2026-11-29). Caprock is free for one person, all of it; only cloud services
are paid — the ready server ([ADR-114](#adr-114--a-ready-server-caprock-sells-installs-caprock-and-joins-the-buyers-by-itself))
and 2nd Brain Cloud ([ADR-119](#adr-119--2nd-brain-backs-up-to-the-cloud-end-to-end-encrypted-under-a-key-made-on-the-machine),
amended 2026-11-30). Neither needs a licence key: Stripe's payment and the
site's check of it are the gate. The amendment of 2026-11-27 below stands
for everything that runs on the user's own machine.

**Amended 2026-11-27: no paid plan for individuals.** The owner (translated):
"nobody paid, I gave everyone keys free; good time." Caprock is free for one
person, all of it: the daily spend cap, the plan-window pause, the weekly
report, Ask Gemini and the tool drill-down join subscriptions, custom
agents, Telegram and Second Brain (ADR-046, ADR-047, ADR-048 and ADR-063,
amended the same day for parity with Orca). Paid is the team tier
([ADR-021](#adr-021--the-team-tier-is-self-hosted-and-the-free-product-is-not-carved-up))
only. What changes:

- **Every gate goes.** `POST /v1/gemini/ask` never answers `402`, the weekly
  report sends without a key, the plan-window stop pauses without one, and
  `GET /v1/tools/drill` sends the whole drill (`locked` and `teaser` are
  gone). `GET /v1/gemini` and `GET /v1/window-stop` drop `licensed`.
- **Nothing is sold in the dashboard.** No lock, no Premium dialog, no *Get
  premium* chip in the header or the status strip, no Premium banner, hint
  or nudge, and no licence field in Settings (renamed *Plan*); an admin key
  for private modules (ADR-076) is set with `caprock license set` and only
  its state is shown. `Paywall.test.tsx` now fails if any of it comes back.
- **The licence code is kept for teams.** `internal/license`, `caprock
  license` and `GET /v1/premium` (the licence state alone) stay, unused by
  the dashboard, so a team licence can reuse the same offline key. The old
  personal prices, `internal/premium` and `TestPricingMatchesTheSite` were
  removed on 2026-11-28, when the site dropped them. A key already issued keeps
  working; it unlocks nothing that is not already free.

The rules above about the key itself — offline, no cryptography, seven days
of grace — stand for the team licence.

---

## ADR-023 — Gemini runs on a key Caprock never holds, read from the environment

**Decided 2026-09-01.** *Second paid feature.*

A user can point Caprock at Google's Gemini through their own Google AI Studio
key. Caprock makes the call; the user pays Google directly. Two decisions shape
it, and both exist to keep the product's foundation intact.

**Caprock never stores the key.** It is read from `GEMINI_API_KEY` in the
daemon's environment, the way every CLI tool on the machine already does it —
never written to `config.json`, never accepted by `PUT /v1/settings`, never
returned by `GET /v1/settings`. This is the direct answer to the objection
recorded in [17-teams.md](17-teams.md) § Not a secret store: *"a bug in Caprock
shows a wrong number, and with a vault a bug in Caprock leaks credentials."*
A key held in the environment cannot leak from a database Caprock does not
write. It also rules out the alternative — an OS keychain across three
platforms — which is real work, a Windows CI surface, and still leaves Caprock
custodian of somebody's credential.

The cost is honest and worth naming: the user sets an environment variable
before starting the daemon, which is a worse first run than pasting a key into
a field. That is the price of not being a secret store, and it is the right
trade for a tool whose whole argument is that it holds nothing.

**Rule 4 gains its second exception, and it is opt-in per call.** [Rule
4](../CLAUDE.md) says all data stays on the machine, with the release check as
the only exception — an outbound call that carries nothing about the user. A
Gemini call carries both a credential and the user's own content, which is
categorically further than that exception reaches, so it is written down here
rather than assumed. What keeps it inside the spirit of the rule: nothing is
sent unless the user asks a question in that turn, no background call is ever
made, the destination is Google's documented endpoint and nowhere else, and
with the variable unset the feature does not exist — there is no default-on
path to disable. Caprock still sends nothing about the user to Caprock.

**The gate is checked on the server, unlike the spend cap.** [ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more)
made the licence a convenience rather than a lock, and the spend cap follows
that: its paywall is a React component, and a free user who sets the threshold
by curl gets a working cap. Copying that here would be wrong. The cap spends
nothing; a Gemini call spends the user's quota and opens an outbound
connection, so an unpaid caller is not merely reading a screen they did not pay
for. `license.Parse(...).Active` is therefore checked in the handler before the
request leaves, which is a new precedent in this codebase and deliberately
narrow: it applies to features that spend money or reach the network, not to
features that draw a panel.

**Usage is counted from the response, not from Google.** There is no per-key
billing API — Google's own answer is that per-key breakdowns "can't be done via
AI Studio usage dashboards", and the console reports per *project*. So the
figures come from `usageMetadata` on each response (`promptTokenCount`,
`candidatesTokenCount`, `cachedContentTokenCount`, `thoughtsTokenCount`),
priced through the same `pricing/` table as everything else and stamped with
the same basis. Two consequences are stated on screen rather than hidden: the
history starts when the feature is first used, because nothing before that
passed through Caprock, and the total is what Caprock sent, not what Google
billed.

**Rules out:** storing the key in `config.json` or any Caprock-managed store;
an OS keychain; reading Google's usage dashboard; any background or speculative
call; presenting a Caprock-side total as the user's Google bill.

**Revisit if** Google ships a per-key usage API (then the numbers can be
reconciled rather than only counted), or if setting an environment variable
proves to be the thing that stops people using the feature — in which case the
question is a better handoff, not a key Caprock keeps.

---

## ADR-024 — The weekly report holds a bot token, and only reports what a baseline supports

**Decided 2026-09-01.** *Third paid feature; amends the scope of [ADR-023](#adr-023--gemini-runs-on-a-key-caprock-never-holds-read-from-the-environment).*

A weekly message saying what moved, sent to the user's own Telegram bot. Three
decisions, and the first one walks back a line drawn yesterday.

**The bot token is stored, and the Gemini key still is not.** ADR-023 said
Caprock never holds a credential, and that remains true of the thing it was
written about. A Google AI Studio key and a Telegram bot token are not the same
object: the key is attached to a billing account and can spend real money, while
the token drives a bot the user created for this one purpose, which can send
messages to the chats it was invited to and nothing else. Leaking the first
costs money; leaking the second costs a stranger the ability to message you.
That difference is large enough to price differently.

The deciding argument is what the alternative does to the feature. Putting the
token in the environment means: talk to BotFather, find the chat id, edit a
launchd plist or a systemd unit, reinstall the service, restart the daemon — on
Windows, worse. The premium page promises "about two minutes", and a setup that
long would not be dishonest so much as unused. A feature nobody finishes setting
up is not a feature.

It is stored the way the licence key already is: `config.json`, mode `0600`,
inside a `0700` data dir (amended 2026-10-14, below: no longer). It never appears in an error either: a network
failure's text carries the request URL, which carries the token, and that text
was logged and shown on the Settings screen until 2026-10-01 —
`weekly.Sender.Send` now reports the cause without the URL. It is **write-only over HTTP** — accepted by
`PUT /v1/settings`, never returned by `GET /v1/settings`, which is a new pattern
in this codebase and exists because the settings response is read by the
dashboard on every render and by `caprock report`. What comes back instead is
whether a token is set, which is all any screen needs to know.

**A finding needs a baseline and a floor, or it is not reported.** The premium
page says "the repository that cost 3× its usual week". Two weeks compared give
a ratio, not a finding: a repository that cost $2 and then $6 is 3× and means
nothing. "Usual" is therefore the median of the preceding four weeks, not last
week, and no movement is reported at all unless the change also clears an
absolute floor — a few dollars, not a few cents. Below that the message says the
week was ordinary, which is a true and useful thing to say.

This follows what `assembleWork` already does in `caprock report`: withhold a
breakdown whose linkage is too weak rather than publish a confident wrong
ranking. A weekly message is worse than the dashboard for this, because the
reader cannot click into it to check.

**It is the first background outbound call, and that is the part to be careful
with.** ADR-023 ruled out "any background or speculative call" for Gemini, and
that stands for Gemini: it spends the user's money per call. This spends
nothing, goes only to Telegram's documented API, and carries figures the user
already sees on their own screen — no prompts, no replies, no tool output, no
file paths, on the same rule as the Gemini context. It sends only when the user
has configured a bot, which is the opt-in; with no token there is no timer and
nothing to disable.

**Scheduling is a comparison, not a countdown.** A laptop is closed at
weekends, so a ticker anchored to Monday 09:00 fires for nobody. The daemon
instead checks hourly whether the ISO week of the last sent report is behind the
current one, and sends on the first tick after the send time — which means a
machine opened on Wednesday gets Monday's report on Wednesday, labelled with the
week it covers. The marker lives in the `meta` table beside the tool-link
cursor, because an in-memory marker sends a second copy after every restart:
that is exactly the bug `cap.Guard.firedOn` has, tolerable for a cap and not for
a message.

**Rules out:** a token in the environment; a report that names a mover without a
baseline behind it; a fixed weekly timer; an in-memory sent-marker; sending
anything the dashboard does not already show the user.

**Revisit if** a user asks for a second channel (a webhook is the same shape with
a different URL), or if the token turns out to be worth more than this decision
assumes — a bot added to a company Slack-style group chat is a wider blast radius
than a personal one, and that would be the signal to move it out of the file.

---

**Amended 2026-10-14: the token, and the DeepSeek key, live in the secret
store, not `config.json`.** The owner asked how a user is reassured the
DeepSeek key (ADR-048 amendment, 2026-10-13) is safe, and the honest answer
was that it sat in plain text in `config.json` — the file Time Machine copies,
support bundles carry and dotfile syncs publish — while the GitHub token
(ADR-039) and Mail passwords already lived in the keychain. The precedent
had moved; this decision had not.

- **One store, `internal/secret`,** factored out of `internal/github`
  unchanged: the macOS login keychain through `/usr/bin/security` with the
  value as an argument and the keychain file named explicitly (no dialog,
  ever), else a `0600` file in the data directory, and the store says which.
  The GitHub token keeps its service, account, label, file and notes.
- **Moved once, at start.** A value in `config.json` goes to the store and
  out of the file in one atomic write. A store that refuses leaves it where
  it was and still used: a start must never lose a key.
- **Write-only stays.** `GET /v1/settings` still never returns either; it
  says whether one is set, a hint, and now where it is kept.
- **The DeepSeek key is read at spawn,** so one deleted in Keychain Access is
  gone for the next session too.
- **Settings shows it** in one secure field (lock, masked monospace, an eye
  only while typing, a locked pill once saved) with an (i) that says where it
  is, what it is sent to, how backups treat it, and how to revoke it.

**Mail's passwords, on macOS only, moved after** (2026-10-14): one item
per account in the login keychain through this store's `security` call,
which names the keychain file, with Mail's `0600` file
(`mail-secrets.json`) behind it. The items keep `go-keyring`'s service
(`dev.caprock.mail`) and account (`account-<id>`), and a value `go-keyring`
wrote base64-encoded is decoded, so a password saved by an earlier build is
found where it is. On Windows and Linux they stay on `go-keyring` (Credential
Manager, Secret Service), so nothing there changes place. The store is built
on the first password read or write: an unused Mail runs no process. The
Gemini key (ADR-025) is unchanged here.

## ADR-025 — Keys go in the interface, stored write-only, because a key nobody can enter is a feature nobody uses

**Decided 2026-09-01.** *Supersedes the storage half of [ADR-023](#adr-023--gemini-runs-on-a-key-caprock-never-holds-read-from-the-environment).*

ADR-023 kept the Gemini key out of Caprock entirely: read from `GEMINI_API_KEY`
at the moment of the call, never stored. The reasoning was sound and the outcome
was not.

**What the environment actually costs.** The owner's own machine runs the daemon
as a login agent, and a login agent inherits nothing from a shell profile — so
`export GEMINI_API_KEY=…` does nothing at all for him, and the honest
instruction is "edit this XML, then reinstall the service." Anyone who ran
`caprock service install`, which the product recommends, is in the same
position. A setup step that hard turns a paid feature into one nobody finishes
switching on, and an unused feature protects no credential: it just fails to
exist.

**What changes, and what does not.** Keys are entered in the dashboard and
stored in `config.json`, mode `0600` inside a `0700` data dir — the same posture
as `~/.claude` and `~/.aws`, which hold exactly this class of secret on the same
disk. The environment variable keeps working and takes precedence, so a machine
already set up that way is untouched and a CI runner can still inject one
without writing a file.

Every stored key is **write-only over HTTP**: accepted by `PUT /v1/settings`,
never returned by `GET`, which reports only whether one is set. That is the
pattern [ADR-024](#adr-024--the-weekly-report-holds-a-bot-token-and-only-reports-what-a-baseline-supports)
introduced for the Telegram token, and the two decisions are now one rule rather
than two positions on the same question — which is the second reason to make this
change. Holding a bot token and refusing an API key was a distinction the code
could state but nobody could feel.

**The objection in [17-teams.md](17-teams.md) still stands, and this is not a
vault.** That passage warns against becoming a secret store — competing with
1Password, putting every buyer's security review in front of a two-person
product. Storing the credentials for the features Caprock itself calls is a
different thing from offering to keep the user's secrets in general. The line
this holds is: Caprock stores a key **only** when Caprock is the one making the
call, and never as a service to the user.

**What it buys, beyond setup.** A key entered in the interface is a key Caprock
can account for. The product's whole subject is where the money went, and "which
key spent what" is the same question one layer out — which is not possible at
all for a value it can only read and never name.

**Rules out:** returning any stored key over HTTP; storing a credential for
something Caprock does not itself call; an OS keychain (three platforms of work
for a file-permission difference on one of them); removing the environment
variable as an option.

**Revisit if** a user asks Caprock to hold a key it does not use — that is the
line, and the answer is no.

## ADR-026 — Gemini CLI is a session Caprock starts, not a chat panel it owns

**Date:** 2026-09-02 · **Status:** accepted

> **The key is stored now.** Reading it only from the environment made a
> feature nobody could reach; [ADR-025](#adr-025--keys-go-in-the-interface-stored-write-only-because-a-key-nobody-can-enter-is-a-feature-nobody-uses)
> reverses the storage decision below. Everything else here still holds.

[ADR-023](#adr-023--gemini-runs-on-a-key-caprock-never-holds-read-from-the-environment)
put a Gemini key to work answering questions *about* Caprock's own data — a
panel on the Cost screen that composes a prompt from today's spend and returns
prose. That is a real feature and it stays. It is not what somebody who has a
Gemini key wants it for. They want to work with the model: ask it things, have
it write code, start a session. The panel answers questions about the tool
instead of doing the job, and the gap only became visible when a user with a key
went looking for where to start a session with it and found a chat box about his
own bill.

**The decision.** Gemini CLI is a third agent in the New Session dialog,
alongside Claude Code, and everything downstream of the spawn is unchanged: same
PTY, same terminal, same directory picker, same row in the sessions list, same
cost stream. Caprock passes `GEMINI_API_KEY` into the child's environment when
the ambient environment does not already set one, so the key entered once under
[ADR-025](#adr-025--keys-go-in-the-interface-stored-write-only-because-a-key-nobody-can-enter-is-a-feature-nobody-uses)
works in every shell without being exported into any of them.

**The flags are not the same, so the picker is not cosmetic.** Claude Code takes
`--model` and `--permission-mode`; Gemini CLI takes `-m` and `--approval-mode`,
whose four values (`default`, `auto_edit`, `yolo`, `plan`) cover the same ground
as Claude's six. Two of Claude's — `manual` and `dontAsk` — have no counterpart
that is not a guess, and are left off so Gemini falls back to asking. Both
accept `--session-id`, so Caprock's id is passed to either and the row in the
sessions list names the same session the agent thinks it is in. The picker
appears only when a `gemini` binary is on the daemon's PATH — a choice that
fails on click is worse than no choice.

**Gemini must be told the directory is trusted, or it does not start.** It
refuses to run in an untrusted folder and waits for confirmation, which inside a
PTY nobody is watching is an invisible hang rather than an error — the same trap
Claude Code's folder-trust dialog sets, which Caprock already pre-accepts.
Caprock passes `--skip-trust`, and the thing that makes that sound rather than
reckless is that Caprock only ever launches a directory the user chose in the
dialog: the click *is* the consent the prompt is asking for.

**This section is a correction.** Its first version claimed Gemini had neither
`--session-id` nor permission modes, and shipped a model list with two ids that
do not exist. All four claims were written from memory rather than from
`gemini --help`, and none survived ten minutes with the real binary installed.
The models offered are now checked against both the CLI and `pricing.json`, so a
session cannot open a terminal and then die on a model name Caprock invented.

**Rule 7 is not bent by this.** "We never signal or type into a process we did
not start" is about processes Caprock finds; this is a process Caprock starts,
on an explicit click, and it is subject to every rule that already governs a
spawned session — the daily cap pauses it, graceful shutdown waits for it,
`caprock down` does not orphan it.

**The key never travels through the browser.** `GeminiKey` on the spawn request
is `json:"-"`: it cannot be supplied by a client and is filled server-side from
config. A dashboard that could hand a key to a process it spawns is a dashboard
where a page can exfiltrate one.

**Rules out:** a Gemini chat panel *replacing* the terminal; asking the user to
re-enter the key per session; passing a key when the environment already has
one (an exported variable stays the source of truth); shipping the picker on
machines without the CLI.

**Revisit if** a third coding CLI arrives — two special cases in one switch is
fine, four is a table.

## ADR-027 — Gemini is observed through the telemetry it already writes

**Date:** 2026-09-02 · **Status:** accepted

[ADR-026](#adr-026--gemini-cli-is-a-session-caprock-starts-not-a-chat-panel-it-owns)
made Gemini a session Caprock starts. It said nothing about seeing what that
session does, and the answer for two releases was: nothing. A live Gemini
session sat in the list with zero turns, zero tokens and no cost, under a line
admitting Caprock could not measure it. Starting an agent you cannot see is
half a feature in a product whose whole subject is where the money went.

**Claude Code has two sources and Gemini has neither.** Hooks call a shim on
every event; the transcript is a JSONL file with `usage` on every reply. Gemini
CLI has no hook Caprock can install and writes no transcript in a format
anything else reads. What it does have is OpenTelemetry, and
`GEMINI_TELEMETRY_OUTFILE` makes it write that to a file we name — which is
the same shape as the transcript: something the agent writes for its own
reasons that Caprock is allowed to read.

**The decision.** A spawned Gemini session gets four variables in its
environment: telemetry on, target local, outfile inside Caprock's data
directory, prompts off. The file is per-session and named by Caprock's session
id, so the ingester needs no correlation step — the file name *is* the join
key. A tailer reads each file from a remembered offset every three seconds and
records `user_prompt`, `api_response` and `tool_call` as `turn.user`,
`turn.assistant` and `tool.post`.

**Why the file rather than the terminal.** The bytes flowing through the PTY
are a picture of a terminal, and a TUI redraws its whole box constantly. A
parser over that would be guessing at token counts from rendered text and would
break on Gemini's next release. The telemetry is structured, versioned by
Google, and carries exactly the fields Caprock already stores.

**The file lives in Caprock's data directory, not the project.** A telemetry
file appearing inside somebody's repository is a file they have to gitignore,
and one they might commit.

**Prompts are turned off, and that was verified rather than assumed.**
`GEMINI_TELEMETRY_LOG_PROMPTS=false` leaves `prompt_length` and drops the
prompt text. Checked on a live session, because the flag existing in the bundle
would not have proved it worked — the same class of assumption that made
[ADR-026](#adr-026--gemini-cli-is-a-session-caprock-starts-not-a-chat-panel-it-owns)
wrong twice.

> **Amended 2026-10-01: prompts are on.** Off was a caution from before Memory
> existed, and no reason beyond it was recorded. Once Memory kept the prompts
> and replies of Claude Code, Codex, OpenCode and DeepSeek Harness, Gemini was
> the one agent whose question could not be found. The telemetry file sits in
> the same `0700` data directory as their transcripts. Spawned sessions now set
> `GEMINI_TELEMETRY_LOG_PROMPTS=true`; on a live Gemini CLI 0.58.0 session the
> `gemini_cli.user_prompt` record then carries `prompt`, which lands in
> `turn.user` `payload.prompt` and is searched like every other agent's. What
> Gemini *replied* was not verified — that session's key was rejected by the
> API — so Gemini replies are not read yet.

**Cache writes stay zero.** Gemini reports what it read from cache and has no
counterpart to Claude's cache-write figure. The column means "we do not know",
and inventing a number for it would break rule 6 on the screen whose entire
promise is that its figures are measured.

**Rules out:** parsing the terminal; an OTLP collector (a second process to
install, for a file read); reading Gemini's own session files (undocumented,
and the telemetry answers the question); writing telemetry into the user's
project.

**Revisit if** Gemini ships hooks Caprock can install, which would make this
the fallback rather than the mechanism.

## ADR-028 — A session ends when its process does

**Date:** 2026-09-02 · **Status:** accepted

Caprock decided a session was over because it had been silent for a while, and
every number chosen for "a while" was wrong for somebody. Twelve hours left the
day's work marked live at midnight. One hour closed a session while its owner
was at lunch — an hour *is* lunch, and the comment justifying it said the
opposite. Eight hours was the same guess with a safer margin and would have
failed anyone leaving a session over a weekend.

**Every one of those was a guess about a person's day standing in for a fact
about a process**, and the fact was available the whole time. Caprock records
the pid of every session it spawns, and for a session started in a terminal the
shim knows its own parent — the Claude Code that ran it — and now reports it as
`X-Caprock-Ppid`.

**The decision.** The sweep asks whether the session's process is alive. A
session with a live pid stays open however long it has been quiet; one whose
process is gone ends on the next sweep with no threshold involved. Measured on
a real database before changing anything: 44 sessions had paused for over an
hour and then carried on, 86 of those pauses between one and three hours. The
interruption this used to punish is the normal shape of a working day.

**A header, not a body field.** The hook body belongs to Claude Code and the
shim forwards it verbatim; the shim's first rule is to never be the reason a
session breaks, and adding a field to somebody else's payload is a way to break
one.

**Two exceptions.** Agents Caprock only observes — OpenCode today — are judged
by the clock alone: their rows come out of another tool's database, arrive
months old, and have no process of ours behind them. The first cut of this
missed that and filled the Now screen with 97-day-old sessions marked live.
And sessions with no pid at all keep a 24-hour staleness sweep, because there
is nothing to verify.

**Amended 2026-10-14: the disk is a fact too.** A test script wrote nine
synthetic transcripts under `~/.claude/projects` and deleted them; the nine
pid-less sessions read from them sat in the sidebar as working and would have
stayed a day. A session with no pid whose transcript (one actually read) or
directory no longer exists now ends on the next sweep. Observed agents stay on
the clock alone.

**Separately, the Now screen filters by recency.** Status cannot tell a quiet
session from imported history, so anything silent for two days is not shown
there whatever its status — two days rather than one so a Friday evening
session survives to Monday morning. Anything *working* shows regardless of age.

**Windows needs its own check.** `Signal(0)` errors for every pid there,
including live ones, so the unix probe would have declared every session dead —
the exact failure this exists to prevent. `OpenProcess` plus
`GetExitCodeProcess` instead.

**Known unsoundness, accepted:** pid reuse. Detecting it means comparing
process start times across three platforms, for a case requiring a wrap of the
pid space between two sweeps. Its cost is a stale row; the cost of not doing
this at all was a session vanishing while somebody worked in it.

**A blind spot found later: two sessions can share one live process.** `/clear`
does not end a session and does not reuse its id — Claude Code keeps the
process and starts a **new** session id inside it. The old row's process is
therefore not merely alive, it is the very process now serving its replacement,
so this sweep could never retire it: one editor showed on the dashboard as two
working sessions, the stale one frozen at the moment it was cleared with its
whole cost and a 95%-full context still presented as current.

The rule holds — a process that runs one conversation at a time makes a sibling
on the same pid finished by definition — but liveness alone cannot see it,
because the signal is shared. The replacement is recorded explicitly instead,
keyed off the `SessionStart` whose source is `clear` (the only one of the two
hooks that names the session meant to survive; the `SessionEnd` beside it
carries the id being replaced). See
[03-contracts.md § Hook shim](03-contracts.md#hook-shim).

Deliberately **not** extended to closing such sessions in bulk after the fact.
Retiring a session whose process is running is the failure this ADR exists to
prevent, and one left over from before the fix ages to `idle` on its own and
closes when its process exits.

**Rules out:** any silence threshold as the primary rule; killing a session
because the daemon restarted.

**Revisit if** pid reuse is ever observed in practice, which would make start
times worth the three platforms of code.

---

## ADR-029 — A second device gets in over the LAN, with a code, or not at all

**Date:** 2026-09-03 · **Status:** accepted

Reaching Caprock from a tablet needs the daemon to answer something other than
loopback, and that is a real reduction in safety rather than a feature with a
caveat. Bound to loopback, being on the machine *was* the authorisation. Bound
to the network, every device on it can open the socket — the guest on the home
wifi, the stranger in the coworking space — so the premise has to be replaced
rather than stretched.

The replacement is one rule: **a request that did not come from this machine
must carry a device token.** Loopback is unaffected, so nothing about the local
experience changes and no existing client needs anything. From the network,
three paths are open before a token exists and no others: `POST /v1/pair`, the
dashboard's own files (they carry no figures), and nothing else — every other
`/v1` path is closed by default, so a route added next year is private until
someone decides otherwise.

**Three decisions inside it are worth stating, because each had an easier
wrong answer.**

- **Not a stored setting.** Storing it would mean a laptop opened in a
  coworking space carries a decision made at home on a trusted network. The
  *devices* persist — walking to the tablet again after every restart would be
  its own punishment — but the open door does not.

  It is switchable at runtime (`POST /v1/pair/lan`, loopback-only) as well as
  by `--lan` at startup. Requiring a restart made the feature reachable only
  from a terminal on the machine, and the person who wants it is usually
  holding the tablet. The rule that matters is "off unless switched on, and off
  again next start", not "only settable before the process exists".
- **One named address, never `0.0.0.0`.** The wildcard accepts on every
  interface the machine has now or acquires later: a VPN coming up, a container
  bridge, a tethered phone. None of those is what anyone agreed to. One
  address is a promise that can be shown on screen and checked, and it is the
  address the pairing panel displays.
- **The DNS-rebinding defence is widened by exactly one host.** `checkOrigin`
  refuses a browser request whose `Host` is not loopback, which is what stops a
  name an attacker controls from resolving to an address we answer on.
  Admitting the whole private range would leave that door open for every
  address in it; admitting the single address the user chose costs exactly the
  feature and nothing around it.

The pairing store itself (`internal/pairing`) was built and tested a fortnight
earlier and is unchanged: six-digit single-use codes, five-minute expiry,
burned after five wrong guesses, constant-time comparison, a full-length token
that does not expire, and per-device revocation that takes effect on the next
request.

**The token travels as a header, and as a WebSocket subprotocol.** A cookie
would ride along on requests the user did not make, which is what makes CSRF
possible, and this API starts sessions and runs commands. A browser's
`WebSocket` constructor cannot set headers, so `/v1/live` takes the token as
`caprock.device.<token>` and echoes it back — not as a query parameter, which
would write it into every access log and browser history entry on the device.

**A token makes a device a reader, not the owner** (added 2026-10-01). As
shipped, the token was the whole check: past the gate a paired phone could
start a command (`POST /v1/agents`), type into a session, kill it, change
settings, approve a task or start the orchestrator — the "second control room"
this ADR rules out, built by omission. The gate now holds an allowlist of
method and route that a paired device may use, all of them reads, and answers
anything else with 403; a route added later is closed to it until someone names
it. Read-only rather than "reads plus pause and kill": nothing in this ADR, the
contracts, the README or the changelog ever gave a paired device a control, and
a kill from a tablet is still a kill. The terminal socket is excluded although
it is a `GET`, because every frame it receives is typed into the session.

*Amended 2026-10-04 by [ADR-034](#adr-034--a-phone-the-owner-chooses-can-work-on-sessions-and-nothing-else):*
reading stays the default, and the owner can make one paired device a
controller, on the machine, revocably. *ADR-034 amended 2026-10-14:* the
owner may make that choice when showing the code, and the dashboard's box
for it starts ticked; a code issued without a role still pairs a reader.

*Amended 2026-10-05 by [ADR-011](#adr-011--one-server-one-port-default-22776-per-run-bearer-token-loopback-only):*
"loopback is unaffected" means this machine's own clients; a request a proxy
or tunnel relays onto loopback is a device here, token and role included.

*Amended 2026-10-14 by [ADR-060](#adr-060--phone-access-may-stay-on-across-restarts-when-the-owner-ticks-it):*
"not a stored setting" holds by default; the owner can tick *Keep on after
Caprock restarts*, and turning access off clears it.

*Amended 2026-10-14 by [ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)
(the one way in):* the dashboard no longer offers this listener; it is
started from a terminal (`caprock up --lan`, `caprock pair`) for a machine
without internet, and Settings shows it, to turn off, only while it is on.
The gate, the codes and the roles here are unchanged.

**Rules out:** a relay of ours (sessions would pass through a machine we run,
which contradicts rule 4 and three sentences on the site) — *superseded
2026-10-13 by [ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext):
a relay that carries only end-to-end ciphertext, off by default*; binding the wildcard
address; a stored "LAN on" setting; pairing from a device that is already
paired — a tablet is somewhere to read figures, not a second control room, so
issuing codes and revoking devices stay loopback-only.

**Revisit if** somebody needs this from outside their own network. That is a
different decision with different costs (see FB-019), and the honest answer
today is Tailscale, which people already install for Claude Code.

---

## ADR-030 — A session opening known ground is handed what was left there

**Date:** 2026-09-03 · **Status:** accepted

Caprock's first settled user, asked why free tools were unusable, did not say
"no stats" — he said they **lose context**. We had built the stats. The gap
between his complaint and our headline is where this comes from.

**Measured before building, on the owner's own database.** 120 of 151 sessions
(79%) open in a repository that already had sessions; 36 of those resume after
more than a day. Claude Code keeps only the user's own prompts across projects
(19k entries, 4.1 MB) and prunes transcripts after 30 days; Caprock holds what
the *agent* said — 48k turns, 28.4 MB, since May, across 31 repositories.

**Recency beats retrieval, and that was a surprise.** The first design searched
prior prose by the terms of the opening prompt. It helped in 4 of 15 resumed
sessions and missed the clearest case there is — *"remind me what we were looking
into last time"* (asked in Russian), 384 candidate passages, no term overlap, because an opening question
shares no words with its own answer. Taking the **last substantial passage**
instead answers 12 of 19. The cheap thing works better than the clever one, so
the clever one is not built.

**The channel already existed.** The shim has returned a reply into a live
session since Phase 2 — that is how the orchestrator's Stop decision reaches
the agent. `SessionStart` uses the same path with a different payload, in the
shape Claude Code documents and we verified against a live session before
writing any of it:

```json
{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"…"}}
```

Verifying first mattered: the payload field is `source`, not the
`startup_reason` the documentation also names, and guessing it would have
produced a feature that silently did nothing.

**Rule 7 is untouched.** We do not type into a process we did not start; we
answer a question the session asked of its own hook.

**Four bounds, each for a reason:**

- **Only `source == "startup"`.** SessionStart also fires on resume, `/clear`
  and after compaction. A resume already holds the conversation, and
  re-injecting the same passage after every compaction turns a note into noise
  that grows with the session. (Since 2026-11-28 `/clear` and compaction get
  2nd Brain's short preamble, never the passage: ADR-063, amended; since
  2026-12-27 compaction gives back 2nd Brain's memories too: ADR-111,
  amended.)
- **1,200 runes.** Claude Code documents no limit and there are reports of an
  oversized reply being dropped silently, so this stays well short of any
  plausible cap — and costs a returning session a couple of hundred tokens
  rather than a page of its window.
- **400 runes minimum.** "Done." is true and says nothing about where the work
  stood.
- **Fourteen days.** Beyond that the last thing said is usually not what you
  are returning to, and presenting it as context misleads.

The text says where it came from — *"the user has not said this to you, and it
may be stale"* — because an agent handed an unattributed paragraph treats it as
an instruction.

**Rules out:** searching by prompt terms (measured worse); injecting on resume
or after compaction; anything that types into a session.

**Revisit if** the handoff is switched off in practice, which is the honest
signal — or if a distilled summary measurably beats the last passage, which
requires the same kind of measurement rather than an argument.

## ADR-031 — Codex and OpenCode are started like Claude Code, and linked to what they write

**Date:** 2026-10-04 · **Status:** accepted (owner approved 2026-10-04)

[ADR-026](#adr-026--gemini-cli-is-a-session-caprock-starts-not-a-chat-panel-it-owns)
put Gemini CLI in the New session dialog and said to revisit when a third CLI
arrived: "two special cases in one switch is fine, four is a table". Codex and
OpenCode are the third and fourth. Both are observed already; a user who works
in them had to leave Caprock to start one.

**The decision.** Both are agents in the dialog, started as their own TUI in a
PTY with everything downstream unchanged — terminal tab, pause and kill, the
daily cap, graceful shutdown. The dialog offers only agents whose binary is
found and remembers the viewer's last choice. The argv is a table of one
builder per agent, each written from that CLI's own `--help` and exercised
before it shipped; the flags and the versions they were read from live in
[19-codex.md](19-codex.md) and [16-opencode.md](16-opencode.md). A permission
mode an agent has no honest counterpart for is left to the agent's own config
and the dialog says so.

**Neither CLI can be told an id, so the session has to be linked.** Codex names
its thread itself; OpenCode creates its session on the first message. Without a
link one session is two rows. `internal/sessionlink` makes it:

- **OpenCode exactly.** The TUI runs a server on a port Caprock chose; its
  `session.created` frame names the session it made.
- **Codex by a heuristic, said to be one.** Same folder, written by the TUI,
  thread started within two minutes of the spawn. Codex stamps a thread at TUI
  start, measured, which is what makes the window tight. The failure modes are
  in [19-codex.md](19-codex.md).

The link is stored on the session (`native_id`, migration 0032) and the
importers file the agent's events under Caprock's id. Rejected: keeping two
rows and joining them on screen (every total and list would have to know about
the pair), and renaming the Caprock row to the agent's id once known (the
terminal's URL and websocket are keyed on the first id).

**Continuing is resuming, never forking.** `codex resume <id>` and `opencode
--session <id>` take the agent's own id. Both CLIs' forks copy history with its
cost, which Caprock would count twice, so a session that is still running is
offered nothing until it ends.

**Rule 7 is not bent.** Every process typed into is one Caprock started on an
explicit click. Reading the event stream of the OpenCode server Caprock started
is reading, on a port it chose. Nothing is written into either tool's config:
Codex's folder trust is a per-run `-c` override, OpenCode's ask-before-commands
an environment variable for the child.

**Rules out:** a model list written into Caprock for Codex (it reads Codex's own
catalog); Claude Code's `~/.claude.json` trust grant for agents that are not
Claude Code; claiming "bypass" for OpenCode, whose overrides cannot remove its
own asks.

**Revisit if** Codex gains a way to name a new thread, which would make its
link exact, or OpenCode a way to pre-create a session.

## ADR-032 — Continue in another agent is a new session with a brief, said to be one

**Date:** 2026-10-04 · **Status:** accepted (owner approved 2026-10-04)

A session's work sometimes has to move: to another agent (Codex is free this
week, Claude Code is out of quota), or to a fresh session when continuing the
old one cannot work (its transcript is gone, its agent is not one Caprock
resumes). No agent can load another's conversation, and none of them can be
handed one.

**The decision.** "Continue in… ▾" on the session page starts a **new** session
in the chosen agent, in the same folder, whose first message is a brief Caprock
writes locally (`internal/relay`): the last substantial passage the agent wrote
(recency beats retrieval — the SessionStart handoff's measured finding, and its
clip, reused), the working tree as it is now, and the PRs the session opened.
The brief is shown in full and editable before anything is sent; the user's
click sends it. The dialog's first sentence says it is a new session with a
summary, not the same conversation. The two sessions name each other
(`sessions.relay_from`, migration 0036).

**The brief goes on the command line, not into the terminal.** All four CLIs
take a first message as an argument (read from their `--help` on 2026-10-04:
claude `[prompt]`, codex `[PROMPT]`, opencode `--prompt`, gemini
`--prompt-interactive`). Typing it into a TUI that may not have drawn its
input yet would be a race, and a brief of many lines through a terminal
depends on each TUI's newline handling. Rule 7 holds either way: the process is
one Caprock starts for this purpose.

**What it does not claim.** No PRs are listed for agents that do not record
them; command text is not mined for URLs. The git section is the folder now,
not what the old session saw. Through a Windows batch shim the brief arrives
as one line.

**Rejected:** injecting the brief as hidden context (the SessionStart route) —
it works only for Claude Code and hides from the user what the new agent was
told; and a model-written summary, which would spend money and tokens before
the user has agreed to anything.

**Amended 2027-01-01.** The brief also gives the earlier session's id and the
MCP tools that read more of it (`session_prose`, `session_summary`), for an
agent connected to Caprock. It is said as an *if*: Caprock does not check
that the new agent has them. The user can delete the line like any other.

**Revisit if** an agent gains a way to import another's history, which would
make a real continuation possible.
---

## ADR-033 — An owned session outlives the daemon: its terminal lives in a pty-host

**Date:** 2026-10-04 · **Status:** accepted

A session Caprock started died whenever Caprock stopped. The daemon held the PTY
master, so an upgrade — `brew upgrade`, then `launchctl kickstart -k` — ended
it: the owner's `claude` exited with 143, SIGTERM from the daemon's own
shutdown, which sent it on purpose so Claude Code could flush its transcript.
That was the gentlest available way to lose the session, and it was still
losing it. He expected to come back after a restart, find the session running,
and type into it. A tool that watches your work must not be the thing that ends
it, least of all when the user did nothing but update it.

**The decision.** Each owned session runs under its own small process,
`caprock pty-host` (same binary, hidden subcommand). The holder starts the
agent, owns the PTY master and a 256 KiB scrollback ring with terminal-mode
tracking (`internal/termbuf`, shared with the daemon), and serves one client —
the daemon — over a loopback TCP socket guarded by a per-session random token.
It is started detached from the daemon: its own session on POSIX (`setsid`),
its own process group and hidden console on Windows, outside the daemon's job
object when the job allows it. Its registry entry,
`<data_dir>/ptyhost/<session>.json` (`0600`), says where it listens and the
token it wants. The daemon is a client: on shutdown it closes the connection
and the holder carries on; at startup it reads the registry, reconnects, and
the holder's snapshot repaints the terminal. The contract is in
[03-contracts.md § Terminal holders](03-contracts.md#terminal-holders-caprock-pty-host).

**Every agent Caprock starts, not only Claude Code.** Codex, OpenCode and
Gemini sessions are spawned through the same path
([ADR-031](#adr-031--codex-and-opencode-are-started-like-claude-code-and-linked-to-what-they-write)),
so they get a holder too. What the daemon tracks about them beyond the process
— which agent it is, and the port an OpenCode TUI's own server listens on —
travels in the registry entry's `meta`, and on reattach the daemon resumes what
a spawn had set up: it follows an OpenCode session's stream again (learning its
id first if the last run had not), expects a not-yet-linked Codex thread again,
and tracks a Gemini session's telemetry again.

**Why a holder of our own and not tmux.** tmux would do the holding on macOS
and Linux, where it is often installed, and not at all on Windows, where rule 2
says a feature is not done. It would also be a second path with its own failure
modes — the user's `.tmux.conf`, their key bindings, a server shared with their
own sessions — to keep working beside the PTY path we already have and test on
three systems. The holder is the existing `ptyman` backend moved one process
over: go-pty on POSIX, ConPTY on Windows, the same code the session ran on
before. No external dependency, nothing to install, one behaviour everywhere.

**Why loopback TCP and not a Unix socket or a named pipe.** It is the one
transport that is the same code on all three systems. Any local account can
connect to a loopback port, so the token is what keeps them out: 32 random
bytes, compared in constant time, sent in the first frame; the holder refuses
anything else within five seconds. The token travels to the holder on its
stdin, never in argv (which every local process can read) and never in a file
other than the `0600` registry entry in the `0700` data directory.

**Upgrades.** A holder started by one release must keep working with the daemon
of the next, so the protocol is versioned (`proto`, in the hello and the
registry entry) and additive: frame types are never renumbered or repurposed,
an unknown frame is ignored, and a change that cannot be additive raises
`proto`, after which the daemon keeps speaking every older version while a
holder of it can still be running. Old holders run their child until it exits
whatever release the daemon is. On Windows the holder runs from a hash-named
copy of the binary in the data directory: Windows will not replace an
executable a process runs from, and a long session would otherwise make the
next `scoop update` refuse.

**What the service managers do, and what we changed.** launchd, when a job
stops, kills what is left in the job's **process group** unless
`AbandonProcessGroup` is set; the holder has left that group by `setsid`, and
the plist now sets the key as well, as a second lock. systemd's default
`KillMode=control-group` kills everything in the unit's **cgroup**, whatever its
process group, so the unit now sets `KillMode=process`. Both are template
changes: an existing install keeps its old file until `caprock service install`
rewrites it (`caprock service status` already reports the difference). On
macOS the `setsid` alone keeps sessions alive meanwhile; on Linux an old unit
still takes them on a service restart. Windows' Startup-folder script starts the
daemon with `start /b` and no job object, so nothing reaches the holder there.
The launchd behaviour is from its documented semantics and was not exercised
against a real `launchctl` in this change — the rule for this work was not to
touch the owner's launchd. The CI test stops the daemon the way a service
manager does (SIGTERM on POSIX, a hard kill on Windows) and then kills it
outright, and the session survives both.

**What stays the same.**

- **Rule 7.** A holder signals and types into exactly one process: the child it
  started. Pause, resume, kill and resize from the dashboard go through it.
- **Rule 3** is untouched: the shim does not know holders exist.
- **[ADR-028](#adr-028--a-session-ends-when-its-process-does)**: the session's
  pid is the agent's, not the holder's, so liveness still asks the right
  process. A holder exits when its child does and removes its registry entry;
  an exit nobody heard is left as `<session>.exit` for the next daemon to
  record. A registry entry whose port answers nothing is a holder that died,
  and the next daemon deletes it.
- **`caprock down` stops the daemon, not the sessions** — that is the same act
  as the restart this exists for. A session ends when the user ends it (exit,
  or kill from the dashboard).

**What remains of the "terminal went with that run" panel.** Two cases: a
session started by a release from before this one (it was in the daemon's PTY,
so the upgrade that installs this still ends it — there is no way to hand a PTY
master to a process that did not exist when it was opened), and a session whose
holder died with its child surviving the hangup. The panel now says so in plain
words — *"This session's terminal was closed when Caprock restarted. The
conversation is saved — Continue it here resumes it in a new terminal."* —
with continue as the primary action and a copy (`--fork-session`) as a
secondary one that says it leaves the old process running. Continue under the
same id would put two processes on one transcript while the terminal-less one
lives, so the daemon stops it first: SIGTERM, then SIGKILL after five seconds,
and only when the row says Caprock started it and the recorded pid is alive.
That is a process Caprock started, which is what rule 7 permits.

**Fallback.** If a holder cannot be started, the session starts in the daemon's
own PTY as before and a warning is logged: a session that ends with the daemon
beats no session. A child that cannot start (a missing binary) is the spawn's
own error and is not retried.

**Rules out:** tmux or screen as the holder; a daemon shutdown that signals
sessions held by pty-hosts; restarting or resuming a session on the user's
behalf after a restart (the process simply never stopped); signalling a
leftover process the store does not mark as Caprock's.

**Amendment (2026-10-05, terminal protocol v2, WP-03).** The holder counts the
offset of every byte its child printed and reports it in `W` with its ring's
start; a resuming `H` may ask `since` an offset and gets the missed bytes; and
two new frames, `J` (sequenced input from a named client) and `K` (its
answer), let the holder apply each client's input once, keeping the table
120 s, so the guarantee survives a daemon restart. All of it is additive under
this ADR's rule — still `proto` 1: an older daemon ignores the new fields and
never sends `J`, and a holder from before it is met by a daemon that
deduplicates itself and counts that holder's offsets from its own clock.
[03-contracts.md § Terminal holders](03-contracts.md#terminal-holders-caprock-pty-host).

**Amendment (2026-10-11, the holder ships as its own binary).** A local
benchmark against another terminal manager found Caprock's memory growing
fastest per terminal, one holder each. A Go process pays for every package its
binary links before `main` runs, and `caprock` links the whole daemon. The
largest single cost is the SQLite driver's pure-Go libc, which reads
`/etc/services` and `/etc/protocols` into tables at start-up on macOS: a holder
built with nothing but `internal/ptyhost` measured 4.45 MB physical footprint,
the same with that libc linked 9.09 MB, and the full `caprock pty-host` about
11 MB (M1 Pro, macOS 27, 2026-10-11, a login shell in each, median of three).
Freeing those tables after start-up gave nothing back: on that system the Go
runtime's release of freed heap did not lower the footprint (50 MB of garbage
freed with `debug.FreeOSMemory` took the footprint from about 56 MB to
49–52 MB in two runs), and neither did
`GOGC`, `GOMEMLIMIT` or `GOMAXPROCS` for the holder. So the holder became
`cmd/caprock-pty-host`, a separate binary over the same package, which the
daemon prefers when it sits beside `caprock`; releases, the Homebrew formula
and the desktop app ship it. Through a preview daemon opening four login
shells, three runs, median per holder: 11.2 MB before, 4.7 MB after (resident
20.3 MB → 10.9 MB). It is invoked as `caprock-pty-host pty-host`, so the sweep
for orphaned holders, which goes by `argv[1]`, finds both kinds; the protocol,
registry and lifecycle are this ADR's unchanged. A missing holder binary falls
back to `caprock pty-host`, so a single-binary build loses nothing but the
saving.

**Revisit if** a holder is ever seen orphaned without a registry entry (a leak
the cleanup cannot see), if a service manager is found that kills detached
processes by some other grouping (a launchd coalition, a Windows job without
breakaway), or if the protocol needs a non-additive change — which is the
moment the daemon's multi-version support has to be written, not before.

---

## ADR-034 — A phone the owner chooses can work on sessions, and nothing else

**Date:** 2026-10-04 · **Status:** accepted

The owner's top request: leave the desk and keep working — start a session in a
project, pick the agent, type into it, answer what it asks, stop it — from the
phone. ADR-029 made every paired device a reader on purpose, because a token
had silently been a second control room. This keeps that default and adds one
deliberate exception.

**The decision.** A paired device holds a role: `viewer` (what pairing always
gives) or `controller`. The owner grants it per device, on the machine, in
Settings — **Let it control sessions** — and takes it away with one button.
The role lives beside the token in `devices.json`; a file written before roles
existed reads as all viewers, which is what those devices were. The gate checks
the role on every request, and the terminal socket re-reads it before every
frame a device sends, so taking control away stops the next keystroke on a
terminal already open (the socket closes with 1008).

**What a controller may do is an allowlist, like ADR-029's:** start a session,
type into one (socket and `input`), pause/resume/kill one, paste a file into
one, read the recent projects, folder listing (under home), models and relay
brief the start form needs, and approve or reject a task. Rule 7 is unchanged and enforced below the API: the
agent manager only types into or signals processes Caprock started.

**Four narrower choices, each with an easier wrong answer:**

- **A phone starts a coding agent under home, not a command anywhere.**
  The dashboard on the machine may name any binary, arguments or folder,
  because whoever sits there already can. From a device the spawn request may
  not carry `command`, `args` or `chat`, and its folder must be under the home
  directory — checked after `EvalSymlinks`, so `~/link-to-/etc` is outside.
  The first cut's "a folder a session has already run in" is gone, so a
  project outside home (`/private/tmp`, a volume) is started on the machine.
  `create` may make one new folder, and only
  when its parent resolves inside home. `/v1/browse` is open to a controller,
  rooted at the owner's browse root when that lies inside home and at home
  otherwise, so a phone's picker never lists anything above it.
- **Bypass is allowed from a phone** (owner decision, 2026-10-04, reversing the
  first cut of this ADR the same day). The first cut refused
  `permission_mode: "bypassPermissions"` from a device: a phone is used when
  nobody watches the machine, and its token is a bearer secret. The owner's
  goal is to *fully work from the phone*, and the refusal bought nothing: a
  controller can already run any command by typing `!cmd` into a session, so
  controller already equals shell access in that folder. The real guard is who
  holds the role — granted only on the machine, taken away there with one
  click that holds on the next keystroke, and reachable only on the owner's own
  network (Wi-Fi or Tailscale, no relay). The phone's dialog offers bypass
  again and asks once, inline, before starting it: "The agent won't ask before
  running commands or editing files. Start?"
- **The machine stays the machine's.** Settings, pairing (codes, roles,
  revocation, network access), the hive and orchestrator, creating or verifying
  tasks (verify runs commands), hooks install, shutdown, outbound calls, and
  `open-terminal` (a window on the Mac's screen) remain loopback-only whatever
  the role. A controller cannot promote another device or itself.
- **No relay.** It works where the phone can reach the daemon — the same Wi-Fi,
  or Tailscale — and nowhere else. Nothing leaves the machine (rule 4); a phone
  on mobile data without Tailscale cannot reach it, and the pairing panel
  already says which kind of address it shows.

**Rules out:** control granted by pairing (a code read off a screen is proof of
presence, not of intent to hand over a keyboard) — *narrowed 2026-10-14
(below): the intent is now stated by the owner on the machine, with the
code, and the code only carries it*; a global "phones may control"
switch (control is a property of one device, so losing one phone costs one
button); typing into sessions Caprock did not start.

**Revisit if** a controller token is ever reachable off the owner's network
(the bypass and folder decisions lean on that), if an owner needs control
without either network (that is the relay
ADR-029 rules out), or if a controller needs one of the machine-only actions —
each would be its own decision, added to the allowlist by name.

*Amended 2026-10-05 (WP-05, WP-08; [21-app.md](21-app.md) decision 8):* a
controller may also start work, not only sessions — add, create or clone a
project (`POST /v1/projects`), rename, pin or unlist one (unlisting deletes
nothing), and create or remove a worktree (`POST`/`DELETE
/v1/projects/{id}/worktrees…`). The folder rule is this ADR's: the path, or
the parent a project is created or cloned in, resolves under home, and the
worktree routes refuse a project outside it. A clone takes an `https://` or
`user@host:path` address only, so it cannot name a local path or a
transport that runs a command. Removing a worktree never forces and refuses
one with any change. A viewer may read the projects list, its worktrees and
the clones in flight. **Shell tabs stay off the phone** (P1, owner decision
8): `/v1/shells` is not on the list, and a shell's terminal, input and
signal are refused to every device in the handler, although those routes are
a controller's for a session.

*Amended 2026-10-06 (WP-15, the phone's start-work screens):* the four
start-work actions are named controller actions — **add** and **create**
(`POST /v1/projects` with `path` or `create`), **clone** (`POST /v1/projects`
with `clone`) and **worktree** (`POST /v1/projects/{id}/worktrees`) — and a
viewer is refused each with `403` (tests in `internal/api/startwork_test.go`).
From a phone a clone address must also start with `https://` or `git@`: the
machine's wider `user@host:path` is narrowed to what a hosting service hands
out, and anything else is `400` before git runs. A clone or new project never
lands on an existing name, a dangling link included. The listener rule of
"one named address" becomes **at most two named addresses**, one of each
kind: when the machine has both a LAN and a Tailscale address, LAN access
listens on both (still never `0.0.0.0`), and the origin check admits those two
and the Tailscale address's MagicDNS name, read once from `tailscale status
--json` (read-only; Tailscale's configuration is never written). Without
Tailscale nothing changes: a phone off the Wi-Fi cannot reach the daemon, and
nothing is relayed.

*Amended 2026-10-06 (Changes: commit and push without a terminal):* a
controller may also finish the work — stage and unstage files or hunks,
discard unstaged changes (two calls, the second quoting the first's token),
commit, push, pull and fetch (`POST /v1/projects/{id}/changes/…`) — in a
worktree that resolves under home. A viewer may read the status and the
diffs, as it reads a session's diff, and is refused every write with `403`.
The narrower choices: a push is never forced and goes only to the branch of
the same name; a pull only fast-forwards; discard never touches staged work
or follows a link out of the worktree; hooks always run. A controller could
already run `git push --force` by typing it into a session, so this grants
nothing a controller lacked — it removes the reason to.

*Amended 2026-10-06 (WP-19, GitHub; [ADR-039](#adr-039--github-the-daemon-talks-to-the-api-with-the-gh-login-a-pasted-token-or-a-device-flow-token-that-never-leaves-it)):*
a viewer may read GitHub's state — `GET /v1/github` (the account, never
the token), `/v1/github/owners`, `/v1/github/repos`, `/v1/github/prs` and
`/v1/projects/{id}/github` — so the phone shows checks, reviews and the clone
picker. A controller may also open a pull request from a worktree
(`POST /v1/projects/{id}/github/pr`, which pushes first like the Changes
push) and ask for a re-read (`…/github/refresh`). Connecting, the device
flow, disconnecting, the notification switch and creating a repository stay
the machine's: they change where Caprock talks to and what it holds.

*Amended 2026-10-14 — control chosen with the code.* The owner (translated):
"The phone integration instructions are crap. I see the QR code, scan it
with the phone, install the app, go in — and I can't do anything, and say
I've already left the house. So the steps must be spelled out clearly + add
integration statuses and what's left, e.g. allow typing from there." Pairing
made a viewer, and control was a second click on the machine that nobody
remembers to make before walking out — and once out, there is no machine to
click on.

- **The owner states the role when showing the code.** Beside **Show a
  code**, **This phone can type and start agents**, ticked by default (the
  person pressing the button is the owner, at the machine) and remembered on
  that computer. `POST /v1/pair/code` takes `{role}`, loopback-only like
  every pairing route; the code carries it and the device that redeems it
  gets it. Unticked, the phone pairs as a viewer, as before.
- **Still a decision on the machine, never from the phone.** The phone's
  redeem names no role and anything it sends is ignored; a code issued with
  no role (`caprock pair`, `caprock remote`, an older dashboard) pairs a
  viewer. The code stays single-use, five minutes, five guesses: what it
  proves is presence, and the tick is the intent this ADR asked for.
- **Nothing else moves.** **Let it control sessions** and **Take control
  away** stay beside each device; taking control away still holds on the
  next keystroke; a controller's allowlist and the machine-only actions are
  unchanged.
- **The panel says what is done and what is left**, live: access from
  anywhere, the phone paired (by name), whether it can type — with the one
  button that fixes it — and whether it runs as the installed app (the
  phone reports it, `GET /v1/pair/me?app=1|0`, stored as a label in
  `devices.json`, never an authorisation). The phone opens on a short
  **Ready** card saying the same, and where on the computer to fix a
  view-only pairing.

The risk taken: a code shown with the box ticked and scanned by someone
else's camera hands over a keyboard, not only a screen. It was already the
case that a code admitted whoever scanned it in five minutes; the owner
judged a phone that cannot type once he has left the house the worse
failure, and one click removes either.

*Amended 2026-10-17 by [ADR-073](#adr-073--report-a-bug-on-a-click-to-caprockdev-never-github-the-sheet-names-every-field):*
a controller may also send a bug report (`POST /v1/support`). It acts on no
session and changes nothing on the machine; a viewer still cannot.

*Amended 2026-10-21 by [ADR-076](#adr-076--private-modules-a-slot-opened-by-a-signed-admin-key-holding-nothing-of-its-own):*
a controller may also open the private modules the machine's admin key opens
— their pages and their own document store — and read whether the key is on.
The key itself, and installing a module, stay on the machine; a viewer gets
nothing of modules.


---

## ADR-035 — A permission prompt is answered with a button, found by its hook

**Date:** 2026-10-04 · **Status:** accepted

The owner wants to work fully from the phone. The phone's terminal already had
Esc, arrows and Enter (ADR-034), and answering a Claude Code permission prompt
with them works — on a five-inch screen, reading a menu drawn for a terminal,
counting rows to the one wanted. The prompt is the most common thing a session
waits on, so it gets buttons: **Yes**, the second option when Claude Code
offers one (*Yes, and don't ask again*, *Yes, allow all edits this session*),
and **No**, under the command or file being asked about. They show on the
machine's dashboard too.

**Found by Claude Code's `PermissionRequest` hook, not by reading the screen.**
The hook fires as the dialog is drawn and carries the tool, its input and
`permission_suggestions` — what the second option would add. The screen holds
the same facts as cursor moves between words (Ink writes
`Do\x1b[5Gyou\x1b[9Gwant`), so reading it means emulating a terminal, and its
wording changes between releases. The hook is registered like the other nine,
fire-and-forget, and nothing is stored: it is a moment, not an event.

**Answered with the keys a person would press**, measured on Claude Code
2.1.289 against three real prompts (Bash with a rule, Bash outside the
project, Write): `1` picks Yes at once, `2` picks the suggestion's option, Esc
is No. The menu is not always the same length — Bash adds *switch to auto
mode*, so No is `4` there and `3` for Write — which is why No is Esc rather than
a digit. The second button is offered only when the first suggestion is a kind
seen on a real prompt (`addRules`, `addDirectories`, `setMode acceptEdits`),
never for `ExitPlanMode`, and `AskUserQuestion` gets no buttons at all, because
its menu is the question's answers and `1` would pick one. (Amended
2026-11-16 by [ADR-096](#adr-096--jarvis-v2s-core-a-question-answered-from-its-card-a-log-of-what-caprock-did-on-its-own-and-a-session-resumed-after-its-usage-limit-resets):
those answers are now buttons on Jarvis's decision card, each pressing the
option it names.)

**Rules out the hook's own decision output.** `PermissionRequest` may answer
`{"behavior":"allow"}` itself, and that would need no keys. But it has to be
printed before the hook exits, and the shim exits within a second (rule 3) —
long before anyone has looked at a phone. Holding the hook open for a person
would put Caprock in front of every prompt on the machine, including in
sessions nobody is watching from a phone.

**A button cannot answer a question it did not show.** Each prompt gets a
random id, and `POST /v1/agents/{id}/permission` presses a key only while that
id is still waiting. A prompt is cleared by whatever answers it: a button; a
single Enter, Esc, Ctrl+C or digit typed into the terminal (arrow keys move
through the menu and do not); its own tool's `PostToolUse`; the next prompt or
`Stop`; the session ending.

**Rule 7 is untouched:** only sessions Caprock started get buttons, the agent
manager refuses the rest below the API, and a viewer phone sees the prompt
(the live socket already carries tool inputs) but gets 403 on the answer.

**Codex and OpenCode get no buttons.** Neither reports an approval prompt in a
structured way (Codex's `notify` fires at the end of a turn; OpenCode has no
hook), and the screen is the only signal — the reading this decision rules out
for Claude Code. Their prompts are still answered with the keys bar.

**Revisit if** Claude Code renumbers its menu (the three captured prompts in
the tests would no longer match a real one), if the hook's decision output can
be given after the hook returns, or if Codex or OpenCode report approvals in a
structured way.

*Amended 2026-10-04 by [ADR-036](#adr-036--a-phone-hears-that-a-session-needs-it-through-the-owners-own-telegram-bot):*
the hook is also stored, as a `permission.prompt` event for every session, so
Now can say *waiting for approval* and the phone can be told.

*Amended 2026-10-05:* the prompt an owned session waits on is no longer held in
memory only. The dialog outlives a daemon restart on the session's screen
(ADR-033), so its buttons do too: the prompt is stored (migration 0039) and
restored on reattach under the same id. A prompt whose session recorded
anything since that means it moved on is dropped instead — a missing button
costs a tap in the terminal, a stale one would type `1` into a prompt.

*Amended 2026-10-06:* the desktop app's macOS notification answers the prompt
too, with the same `prompt_id`. It offers Approve only when its text shows the
whole request; a clipped or multi-line command, or a tool whose input it does
not show, gets Deny and a link to the card. Never "always" from a
notification. See [21-app.md § Notifications](21-app.md#notifications).

*Amended 2026-10-06:* a new prompt is stored before its hook is answered, not
after. Written in the background, it was lost when the daemon was killed in
the moment after the hook returned — what Windows CI's hard stop did to the
restart smoke test, intermittently — and the dialog came back without its
buttons. A crash must not lose an open dialog on any OS. Clearing a prompt
stays in the background: a lost clear is caught by the events on restore.

*Amended 2026-10-06 (owner):* in the desktop app the card is not drawn for the
session whose terminal is in front. The terminal's own menu is the answer
surface there — Enter answers it — and a card beside it read as the question
asked twice, sometimes for a different request (a subagent's) than the one on
screen. The card shows when the chat or a Changes view covers the terminal,
says *↵ Enter in the terminal = Yes*, and never takes focus; the Inbox, the
menu bar, the notification and the phone keep their buttons. See
[21-app.md § What the user sees](21-app.md#what-the-user-sees).

*Amended 2026-10-07 (owner), reversing the above:* the card is drawn under the
session's terminal again. He lives in the terminal and wanted the card's
wording and its "don't ask again" by key; the mouse is the wrong instrument
there. What made two surfaces read as two questions is answered by keys, not
by hiding: `Y`, `A` and `N` answer the card from that session's own terminal
and are kept from it, which is safe because Claude Code shows a menu, not an
input, while a permission question waits; Enter and Esc stay with that menu,
where they already mean Yes and No. The subagent mix-up was the queue, fixed
since (below).

*Amended 2026-10-06 (the owner lost work to it all day):* **a button reads the
menu off the screen before it types, and prompts queue.** The fixed keys were
wrong on a real menu: in auto mode the classifier's dialog ("This command
requires approval") is `1. Yes  2. No`, while the hook still carries the
suggestion that used to mean `2` = *don't ask again*, so **Yes, for the rest of
this session** typed `2` and rejected the call. And one prompt per session,
overwritten by every `PermissionRequest` (a subagent's included), let a card
name one request while its key landed in another's dialog. Now:

- **The key comes from the screen.** When a button is pressed, the session's
  recent output (the ring the pty-host keeps, so it holds across a daemon
  restart) is replayed onto a screen by a small emulator (`termbuf.Screen`:
  printing, cursor moves, erases, both buffers; colours and modes ignored),
  and the menu at its bottom is read: numbered options, one marked `❯`, an
  option starting *No*, and at most a footer under it. Yes is the option
  whose text is just *Yes*; the always button is an option starting *Yes,* (or
  *Yes and*) that says *session*, *don't ask* or *allow*; No is Esc. No menu,
  or no such option, and nothing is typed: `422`, *that option is not on the
  prompt — answer in the terminal*, shown on the card. Esc too needs a menu:
  with none it interrupts the turn. This undoes the first paragraph's "not by
  reading the screen" for answering only; finding the prompt is still the
  hook's job.
- *Amended 2026-10-08:* **when the whole ring shows no menu, the bytes since
  the prompt's hook are read alone.** After an app restart the ring began
  mid-frame, and the renderer's relative cursor moves laid the dialog over
  stale rows; every button on the owner's card answered *not on the prompt*.
  The dialog is drawn after its hook as new rows, so on a blank screen those
  bytes show it whole. Up to six rows may sit under a waiting menu (footer,
  status line, a background-task line), not four.
- **Prompts queue per call.** Claude Code queues dialogs and shows the oldest;
  so does Caprock (`tool_use_id` when the hook sends one, `agent_id` for a
  subagent's). The card shows the oldest and how many wait behind it, a later
  hook never overwrites an earlier one, and a button for a queued prompt is a
  `409`. Each is cleared by what answers it: Enter or a digit in the terminal
  answers the oldest, Esc or Ctrl+C clears them all (it rejects and
  interrupts), a `PostToolUse` its own call, a `SubagentStop` that subagent's,
  `Stop`, the next prompt or the session ending all of them. Stored one row
  per prompt (migration 0042), still committed before the hook is answered.
- **Keys on the card.** With a card in view and focus outside a text field or
  the terminal, `Y` or Enter is Yes, `A` the always option (when offered), `N`
  or Esc is No; the buttons say so. A focused terminal keeps every key.

*Amended 2026-10-09 (the owner pressed Y and was unsure what he had
approved):* **a button answers only a prompt that is alone, and every prompt
says who asks.** Subagents running in parallel inside one session — the
owner's normal case now — ask at once, and "Claude Code shows the oldest" was
an assumption no hook confirms: on the owner's database, prompts outstanding at
the same time finished in either order, and no event records which dialog was
in front. Pressing Yes on the card for the oldest could type `1` into a newer
one the reader never saw. Now:

- **One outstanding: buttons, as before. Two or more: none.** The card lists
  every outstanding prompt with who asks ("Subagent (general-purpose): Bash
  `rm -f $C/*`", "Claude: Edit …") and offers **Open terminal** instead of Yes
  and No; its keys are off. The API refuses `allow`, `always` and `deny` while
  more than one is outstanding (`422`, nothing typed), including when a second
  arrives while the screen is being read. `dismiss` types nothing, so it may
  take any of them. The menu bar popover drops Approve and Deny the same way,
  and a notification carries no `prompt_id`, so no actions.
- **A key typed into the terminal clears a prompt only when one is
  outstanding.** With several, it answered whichever was in front, which
  Caprock cannot name. Each goes by its own call instead.
- **A prompt is tied to its call.** `PermissionRequest` carries no
  `tool_use_id` (0 of 283 stored on the owner's database); the id is taken
  from the newest `PreToolUse` by the same agent with the same tool and input,
  so the call's `PostToolUse` clears its own prompt and not another subagent's
  running the same command.
- **Who asks.** The hook's `agent_id` and `agent_type` travel with the prompt
  (`agent_type` stored by migration 0043): the card, the cockpit's Now line,
  the popover and the notification body say "Subagent (general-purpose) wants
  to run Bash". A subagent's dialog is drawn in the parent's terminal; unnamed,
  it read as the parent's own request.

**Revisit if** Claude Code renames its options (the menus in
`internal/agents/permmenu_test.go` would stop matching), or its dialog stops
being the last thing on the screen; or if a hook or the screen ever says which
of several queued dialogs is in front — then the one in front can have its
buttons back.

*Amended 2026-11-29 (owner: "sometimes permissions are not mirrored by the
card"):* **the screen is a second source, and the main thread's end no longer
clears a subagent's prompt.** In a bypass session a background subagent's
Bash call hit Claude Code's shell-parsing safety check (*Claude Code can't be
sure it read this command the way the shell will, so it can't rule out a
dangerous removal*), which asks even under `--dangerously-skip-permissions`.
The subagent's row said *waiting on you* — its newest event was the
`permission.prompt` — but there was no card: the prompt was dropped by the
main thread's `Stop`, which cleared every prompt, a background subagent's
still on the screen included. Now:

- **The main thread's `Stop` and next prompt clear its own prompts.** A
  subagent's is kept and checked against the screen: it goes when a read
  finds no menu.
- **A dialog no hook reported is read off the screen** of a Claude Code
  session Caprock started: a *Do you want to proceed?* question over a menu
  with a plain *Yes* and a *No* at the bottom, while nothing is queued,
  becomes a prompt marked `from_screen` (who asks unknown; the card says it
  was read off the terminal). Reads are scheduled by output carrying
  `proceed?` — the word the line draws whole, though Ink writes it word by
  word — at most every 400 ms, and by any output while such a prompt is
  outstanding, so a session with no dialog is never replayed. A
  `PermissionRequest` replaces it; it is never stored. This is the screen
  reading the first paragraph ruled out as the *source* of a card; it stays
  the fallback, since the hook still names the call and who asks.
  A dialog drawn before the last answer — a button, Telegram or a key typed
  into the menu — is the one just answered, still on the screen until
  Claude Code redraws after the key: a read finds a new dialog only when
  `proceed?` was drawn after that answer (2026-11-30; on Windows the read
  raced the redraw and brought an answered prompt back). The pty-host's
  replay of the screen after a reattach counts as already seen: a dialog in
  it was answered before a crash or restored from the store, never new
  (2026-11-30, a crash right after an answer brought its card back).

---

## ADR-036 — A phone hears that a session needs it through the owner's own Telegram bot

**Date:** 2026-10-04 · **Status:** accepted (owner, 2026-10-04)

*PR #189 carries the proposal this accepts, under the number it had there;
the options weighed are summarised here, and the owner's answers to its open
questions are the decision.*

The phone can do the work (ADR-034) and answer a permission prompt with a
button (ADR-035), but it only knows a session is waiting if someone opens it.
The most common request of the 2026-10 interface panel was the same: tell me
when an agent is waiting.

**The signal is the `PermissionRequest` hook ADR-035 registered, now also
stored.** It fires as the dialog is drawn, for every session on the machine.
ADR-035 keeps it in memory for owned sessions only, because only those can be
answered; an alert needs every session, so the hook is also stored as a
`permission.prompt` event. Now and the session page say *waiting for
approval* with the *waiting on you* badge, which they could not before:
"waiting" meant only "the last event was `Stop`". Claude Code's `Notification`
hook was the first candidate and is not registered: its `permission_prompt`
says what `PermissionRequest` already says, and its `idle_prompt` repeats the
`Stop` before it. One hook, one detector.

**Delivery: Telegram, through the bot the weekly report already uses**
(ADR-024). Weighed against Web Push (needs HTTPS, so a Tailscale certificate
with its renewal, a new origin and re-pairing — about three times the work),
a self-signed or local CA (a certificate profile on every phone — ruled out)
and ntfy (a second app, no better on privacy). Telegram reaches a phone on
mobile data with no Tailscale and no HTTPS, and its token, chat, sender and
write-only field exist. The tap opens Telegram, not Caprock; the message
carries the link.

**What leaves the machine** — rule 4 is kept the way ADR-024 kept it. Telegram
reads the text, so the text is the project's folder name, the status, the
agent and a link to the session on the LAN or Tailscale address (omitted when
phone access is off). Never a prompt, a reply, a tool, a command, a file name
or a path. Nothing is sent until the owner has set up a bot.

**The owner's answers:**

- **Free.** The weekly report stays paid; alerts are not, so the bot is set
  up in Settings outside the report's lock, and the daemon checks no licence.
- **Every session**, not only those started from the phone, with one switch
  per kind in Settings; both on by default once a bot is set. *Amended
  2026-10-05 (owner):* both are off until switched on, so a bot set up for
  the weekly report does not start sending alerts on its own.
- **Waiting for approval at once; finished after a minute** with nothing new,
  so an owner replying at the keyboard is never paged.
- **No spam:** one message per dialog, one alert of a kind per session in 3
  minutes, 20 an hour across all sessions (the twentieth says the rest are
  held), and an event more than 2 minutes old pages nobody, so re-reading
  transcripts after a restart stays quiet. A failed send is shown in Settings
  and never retried: a late "waiting for approval" is worse than none.

**Codex and OpenCode alert nothing yet.** Neither reports an approval prompt
or a turn end in a structured way Caprock reads, so neither records a
`permission.prompt` or an `agent.stop`. The rules run over every stored event
from every source, so an agent that starts reporting either gets alerts with
no change here.

**Rules out:** a relay of ours; a self-signed or local-CA certificate;
`tailscale serve` in front of the daemon (it made every phone look
local and bypass pairing; since the ADR-011 amendment of 2026-10-05 a relayed
request needs a device token instead, but the dashboard's origin checks still
refuse a browser on the `ts.net` name); sending anything beyond project, status, agent and
link.

**Revisit if** Caprock serves HTTPS on Tailscale for another reason, or an
owner refuses Telegram — then Web Push reuses the hook and the rules and swaps
the sender.

*Amended 2026-10-05 (owner):* the message carries more than "What leaves the
machine" above allowed, because the first version said too little to act on —
the owner got "Caprock · caprock has finished / Claude Code / link" and could
not tell which session it was or what had happened. It is his own bot, and he
chose usefulness. A message is now Telegram HTML, every session-derived string
escaped, and its first line — what a lock screen shows — says what happened and
which session: *✅ Finished · <title>*, *⚠️ Stopped: rate limit · <title>*,
*⏳ Needs approval · <title>*, *❓ Needs your answer · <title>*. The title is
the name Now shows: the agent's own title, or the first prompt that says
something. Then:

- **Where:** the session's folder with the home directory as `~`
  (`~/Downloads/caprock`, since several folders share a name), its git branch,
  and the agent unless it is Claude Code.
- **A dialog:** the tool and what it asks about, clipped to 100 characters — a
  Bash command's first line, a file path relative to the session's folder, a
  URL, or AskUserQuestion's question.
- **A finished run** (since the owner's last prompt): how long it took, what
  it cost, the tool calls, how many files it changed with the first three
  names, and, while *Include the last reply's first line* is on (the default),
  up to 120 characters of the final reply. A StopFailure (rate limit,
  overload, billing) now ends a turn for the alert as a Stop does, and says so.

Telegram reads all of it: titles, paths, branches, commands and that reply
line. Code, diffs and tool output are still never sent, and nothing is sent
until a bot is set up. This replaces the list under "What leaves the machine"
and the "sending anything beyond project, status, agent and link" in *Rules
out*; the rules of when an alert fires are unchanged.

*Amended 2026-10-10 by [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine):*
the first line is now whose the message is — the agent's mark and name, the
project and the session's title — and what happened moves to the second
(*✅ Finished*, *⏳ Needs approval*). Each alert carries *Mute this session*
and, with phone access on, *Open on phone*; both free. The chat is paired
with a one-time code instead of a typed chat id.

---

## ADR-037 — A session can be removed, for good, from the machine

**Date:** 2026-10-05 · **Status:** accepted

Test runs left about thirty sessions in the owner's database — their folders
under `/private/tmp/claude-501/…/scratchpad` — and they showed in Recent
projects and every total. Nothing could take them out.

**The decision.** `POST /v1/sessions/remove`, *Remove from Caprock* on the
session page (two clicks, the second on a line naming the cost) and
`caprock sessions rm` (by id or `--cwd-prefix`, a dry run unless `--yes`)
delete a session's events and everything counted from them, take its turns
back out of each day's totals, and record a tombstone in `removed_sessions`.
The recorder stores nothing for a tombstoned session, so the transcript still
on disk is never recorded again. Contract in
[03-contracts.md](03-contracts.md) (*Removing sessions*).

**Delete with a tombstone, not a `deleted_at` column.** A soft delete on
`sessions` would keep every row and leave every screen to filter it out:
dozens of queries over `sessions` and `events`, several on covering indexes a
new filter column would uncover (as `internal = 0` did, migration 0026). A missed filter is a total that silently still counts the
session — the failure this exists to fix. With the rows gone there is nothing
to filter. It follows the repository's own precedent: the Codex repair
deletes imported threads' rows and takes them out of the rollups the same way
(`internal/codex/repair.go`).

**What it costs.** It cannot be undone from the dashboard. The tombstone keeps
the folder and the cost for the record, and the transcript is untouched, so a
restore would be deleting the tombstone and re-reading the file — not built.
Hook events are not in any file and would not come back.

**The machine only.** A phone gets `403` whatever its role (ADR-029,
ADR-034): removing history is not working on a session. A session still
running — held by Caprock, or `active` — is skipped, because every event it
went on to send would be dropped.

**Verified** on a copy of the owner's database (2026-10-05): removing the 31
sessions under `/private/tmp/claude-501` took Lifetime, the all-time summary
and the daily totals down by exactly $24.5953297, their summed session cost,
and the session counts by 31. One day row had been filed under a project name
the folder no longer resolves to (`repo`, now `hive2`); a row of that day and
model holding exactly the session's tokens and cost is taken as its own.

**Revisit if** a removed session is wanted back, or removal is wanted from a
phone.


---

## ADR-038 — The desktop app is a thin Tauri v2 shell around the existing React UI and xterm.js, on the Go daemon

**Date:** 2026-10-05 · **Status:** accepted (owner, 2026-10-05)

**Context.** The owner wants people to *live* in Caprock: an installed app in
the dock or taskbar, terminal-first, across many projects, with the monitoring
Caprock has and a phone that can start work. The reference app (Orca) has that
shape and fails on freezes, dropped phone connections, a jumping chat scroll,
hidden GitHub errors and hanging terminals. He needs macOS, Windows and Linux,
and a mobile app later from the same code; speed to market matters. Developers
use the app; managers use the Caprock Teams web dashboard; the app is free and
teams pay.

The first plan (2026-10-04) was a Swift app with SwiftTerm, macOS only. Its
spike (PR #180, branch `spike/macos-app`) measured, on one Apple Silicon Mac:
native echo 5–6 ms p50 against 12–19 ms for the web terminal, opening a
session in about 0.1 s against 0.25–1.1 s, and 34–53 MB against 280–440 MB for
a Chrome tab. **That plan is superseded by this decision; its numbers stand**
and are the baseline in [21-app.md](21-app.md#performance-budgets). The spike
also found that echo latency is not where native wins — up to a frame of the
web figure is vsync alignment, and neither stalled at 1,000 lines a second —
while opening, memory and focus are.

**The decision.**

- **Tauri v2** is the app shell on all three desktop OS: Rust, kept minimal —
  the window, tray or menu bar, OS notifications, global hotkey, badge, update
  notice and starting the bundled daemon. Nothing else is written in Rust.
- **The existing React UI (`ui/`)** is the app's interface, loaded from the
  daemon's loopback URL so the UI and the API it calls always come from the
  same release. It gains an app layout (sidebar, terminal tabs) when it
  detects the shell.
- **xterm.js** stays the terminal, behind the tab component, so a native
  renderer can replace it without touching the rest.
- **The Go daemon stays the only engine**: sessions, pty-hosts (ADR-033), the
  store, hooks, pricing, pairing and the phone's roles (ADR-034 to ADR-037),
  alerts. The app is one more client of its API, beside the browser and the
  phone.
- **Mobile later from the same codebase** (Tauri v2 targets iOS and Android);
  until then the phone is the web dashboard, made resilient. *Amended
  2026-10-21 by
  [ADR-083](#adr-083--a-native-ios-app-the-phone-remote-in-a-capacitor-shell-with-native-pairing-voice-face-id-and-push):
  the iOS app shares `ui/`, not the shell — it is Capacitor.*

**Alternatives, and why not.**

- **Swift with SwiftTerm (the first plan).** Best measured latency and memory,
  macOS only. Windows and Linux would each need another app, and rule 2 says a
  feature is not done until it works on Windows.
- **Native per OS, three times** (SwiftUI, WinUI, GTK). The best feel, three
  codebases and three terminal integrations to keep equal; months before the
  first release on all three.
- **Rust with gpui and alacritty_terminal.** One native codebase and a fast
  GPU terminal, but every screen Caprock has would be rewritten in a young UI
  toolkit, and the phone would still need web.
- **Electron.** The UI as is, Chromium's rendering everywhere, but a
  bundled Chromium in every install (the reference app's `app.asar` alone is
  126 MB, measured 2026-10-05), a Chromium process tree per window, and the
  reference app's freezes come from this shape. ADR-003 ruled it out.
- **Flutter.** One codebase including mobile, but every screen rewritten in
  Dart and no mature terminal widget at xterm.js's level.
- **Qt** (C++ or QML). Native-feeling and fast, but a rewrite of the UI, C++
  or a binding, and licensing to read.
- **Wails** (Go and a system WebView). The same WebView as Tauri and Go
  instead of Rust, but no mobile targets, a smaller ecosystem for tray,
  notifications and updates, and the shell would tempt logic into the app
  process the engine already owns.
- **Rewrite the engine** in Rust inside the app. Throws away a released,
  three-OS-tested daemon and the pty-host work, and the phone and browser
  would lose the server they talk to.

**Why Tauri, in short.** It reuses every screen that exists, runs on the system
WebView (no bundled Chromium), targets the three desktops and both phones, and
keeps the native part small enough that the engine stays in Go. The one cost
is that the terminal is xterm.js in a WebView, which the spike says costs
latency we can afford and saves everything else.

**Consequences.**

- `ui/` serves three layouts (browser, app, phone) from one codebase; the
  app's surfaces are switched on by detection, never forked.
- The daemon grows what the app needs, and the phone benefits from all of it:
  `api_level`, terminal protocol v2 (byte offsets, resume, exactly-once
  input), projects (migration 0041), shell tabs, the `notify` live frame and
  `/v1/live` replay. The specs are in [21-app.md](21-app.md); each lands in
  [03-contracts.md](03-contracts.md) with its work package.
- Releases ship two artefacts from one tag: the binaries and the app, which
  bundles the daemon it was built with.
- A new toolchain (Rust, Tauri's bundler, per-OS signing) joins CI; the app
  is built and tested on all three OS like the daemon.
- The app keeps rule 4: no telemetry, outbound calls only when switched on.

**Rules out:** Electron; a native app per OS for the MVP; business logic in
the Rust shell; a UI bundled in the app that can disagree with the daemon's
API (until mobile, which brings `api_level` into force); a second terminal
backend beside the pty-host.

**Revisit if** echo latency or typing comfort draws complaints that a budget
in [21-app.md](21-app.md#performance-budgets) confirms on any OS — then a
native terminal view per OS via libghostty behind the same tab interface (F23)
is the next step, not a new shell; if WebKitGTK cannot meet the budgets on
Linux with any xterm.js renderer; if Tauri's mobile targets cannot host the
phone UI acceptably when F22 starts; or if the Rust shell passes its line
budget because something belongs in it that the daemon cannot do.

---

## ADR-039 — GitHub: the daemon talks to the API with the gh login, a pasted token or a device-flow token that never leaves it

**Date:** 2026-10-06 · **Status:** accepted (WP-19, decided without the owner;
he may overrule it)

F14 needs a GitHub token. The reference app shells out to `gh` and hides what
fails. Decision 4 in [21-app.md](21-app.md#decisions-owner-2026-10-05) named the OAuth device
flow; WP-19's brief put three sources in order of how little the user has to
do, and this records that order and where each token lives.

**The decision.**

- **The daemon calls `api.github.com` itself** (`internal/github`), over
  `net/http`, with no new library. The token is sent only there (and the
  device flow's two calls to `github.com`); the client refuses any other
  host, and no endpoint, frame, log line or config field carries it. The UI
  sees the account, the scopes and the token's kind (by prefix), never the
  value.
- **Three sources, one at a time, the easiest first:**
  1. **The GitHub CLI's login.** `gh auth token --hostname github.com`, run
     with the login shell's environment when a call needs it, cached in
     memory for 10 minutes and re-read once on a 401. Caprock never writes
     it down; disconnecting stops using it and leaves `gh` alone.
  2. **A pasted token** (fine-grained or classic), checked with `GET /user`
     before it is kept. On macOS it goes to the user's **login keychain**
     through `/usr/bin/security` with argv (no shell), naming the keychain
     file explicitly — `<home>/Library/Keychains/login.keychain-db`, the home
     read from Directory Services for the process's uid, not `$HOME`. When
     that file is missing or `security` fails, the token goes to a `0600`
     file in the data directory and Settings says why. On other OS it is the
     `0600` file. Never in SQLite, `config.json` or a log.
  3. **The OAuth device flow**, offered only when `github_client_id` is set
     in `config.json` (a Caprock OAuth app's public client id; no secret on
     the machine). The user approves on github.com; the token is kept like
     a pasted one. Scopes asked: `repo read:org`.
- **Disconnect removes only what Caprock stored** (the keychain item or the
  file); a `gh` login is untouched.
- **No dialog, ever.** A keychain call without an explicit keychain file
  falls back to the user's default-keychain search, and when that is missing
  macOS shows "Keychain Not Found" with a **Reset To Defaults** button. That
  happened during WP-19 under a test daemon with a throwaway `$HOME`. So the
  Keychain backend refuses to run without a file path, the path comes from
  the OS user record, the store is read at startup only when a stored token
  is the chosen source, `CAPROCK_SECRET_STORE=file` forces the file (tests
  and throwaway daemons set it), and no test runs the real `security` — the
  backend is tested by the argv it builds.
- **Polling is polite.** A repository with a followed pull request is read
  at most once a minute, doubling to 8 minutes while nothing changes; every
  read is conditional (`If-None-Match`, a `304` costs no rate limit), a rate
  limit pauses that resource until `Retry-After` or the reset, and a push
  through Caprock asks for a re-read (at most every 10 s). Changes reach the
  UI as `github` live frames; CI failing or a review landing is a `notify`
  frame (kinds `ci`, `review`), switchable in Settings.
- **Rule 4.** Nothing is sent to GitHub until the user connects; the
  connection is the switch, and Settings → Privacy names it.

**Rules out:** depending on `gh` (it is one source, not a requirement);
shelling out to `gh api` (its errors are what the reference app hides);
a client secret on the machine; keeping the token in the database; a
keychain library or CGO; polling faster than a minute; a keychain call that
can raise a system dialog.

**Revisit if** GitHub ships a device flow that needs no registered app (then
it can be on by default), if Windows or Linux users ask for their OS
keychain (a pure-Go backend behind the same `TokenStore`), or if `security`
ever prompts for an explicit, unlocked login keychain.

---

## ADR-040 — On macOS the app's own daemon runs, from one path, and nothing isolated touches the guarded folders

**Date:** 2026-10-06 · **Status:** accepted (decided without the owner; he
may overrule it)

**Context.** macOS asked the owner for "Files and Folders" access, and
System Settings → Privacy & Security → Files and Folders listed many
"caprock" entries, none with an icon. TCC (the privacy database) remembers
an answer per program and checks it against the program's *designated
requirement* (DR): "macOS solves this problem by recording your app's DR in
its database … Each time your app tries to access the microphone, macOS
checks that this version of the app satisfies the original DR", and "Ad hoc
signed code … has a DR but it's tied to that specific version of the code"
([TN3127](https://developer.apple.com/documentation/technotes/tn3127-inside-code-signing-requirements),
read 2026-10-06). Every Caprock binary is ad-hoc signed (no Apple account):
`codesign -d -r-` on the 0.78.0 formula binary prints `designated => cdhash
H"…"`, so every release is new code to TCC and asks again.

The *number* of entries is the other half. A command-line binary with no
bundle is listed under its file name, which is why each reads "caprock" with
no icon; the entries are separate because they are separate programs to TCC
— inferred from what the list shows, since TCC.db is not readable without
Full Disk Access. What the machine runs, measured 2026-10-06:

- The Homebrew daemon is launched as `/opt/homebrew/bin/caprock`, but that
  is a symlink and the process's executable is
  `/opt/homebrew/Cellar/caprock/0.78.0/bin/caprock` (`lsof` `txt`): **a new
  path every release.**
- The daemon is a launchd agent, so it is its own responsible process, and
  every `caprock pty-host` it starts — and every `claude` or `codex` under
  one — is attributed to it. An agent working in `~/Documents` asks in
  Caprock's name. (No longer: since ADR-044 every session starts
  responsible for itself.)
- The app's bundled daemon, when it runs, runs from
  `<data_dir>/bin/caprock`: one path, copied there by the app.
- Agents' test and preview daemons run from their own builds (worktrees,
  scratchpads): one more path each. One that copies the real database knows
  the real projects, and watches them and runs `git` in them.

**The decision.**

- **macOS: the app's own daemon is the one that runs.** The app starts its
  bundled copy at `<data_dir>/bin/caprock`, never the formula's, and when it
  finds the formula's daemon running (its executable resolves into a Cellar)
  it moves it onto its own once per launch — the copy in place, a clean
  `/v1/shutdown` (sessions live on in their pty-hosts, ADR-033), then a
  start as a login service when one was registered or chosen. It does not
  when the bundled daemon is older than the running one, or when app.json
  says `"own_daemon": false`. This amends ADR-038's "a running daemon always
  wins" and the supervisor's "never stop a daemon it did not start", for
  this one case: the result is one daemon path that never changes, so one
  entry instead of one per release. The `caprock` CLI from Homebrew keeps
  working as a client. Linux and Windows keep the old rule; they have no
  TCC.
- **An isolated daemon stays out of the guarded folders.** A daemon whose
  HOME is not the account's own (every test, stand and preview sets a
  temporary HOME) refuses the account's Desktop, Documents and Downloads in
  the projects watcher and every `git` it runs (`internal/tcc`), whatever its
  database says. `bench/stand.sh` refuses to put a stand there.
- **No stable identifier on ad-hoc builds.** `codesign -s - -i
  dev.caprock.daemon` sets the identifier and leaves the DR a cdhash, so it
  changes nothing TCC checks. An explicit DR of `identifier
  "dev.caprock.daemon"` on ad-hoc code would be satisfied by anything
  signed with that string, so a binary swapped in at that path would
  inherit the user's grant silently; TN3127 also says not to write DRs by
  hand. Not done.
- **Spawned agents keep Caprock's responsibility.** Disclaiming it (the
  private `responsibility_spawnattrs_setdisclaim`) would make each `claude`
  its own TCC client: an entry per agent binary and version (Claude Code
  installs each version at its own path), prompts naming a program the user
  did not knowingly start, and a private API the pure-Go daemon (no CGO)
  cannot call through `os/exec` anyway. Attributed to Caprock, the prompt
  names the program that started the session, as Terminal's does for what
  runs in it. The cost: access granted for one agent's work extends to
  every session Caprock runs.

**What needs the Apple account.** A Developer ID signature gives a DR of
the form `anchor apple generic and identifier "…" and certificate
leaf[subject.OU] = "<team>"` (TN3127), which every later release satisfies:
one entry, no re-asks after updates. With it, the daemon should ship inside
the app as a helper registered with `SMAppService`, so it carries the app's
name and icon; that attribution is to verify on a signed build, not
claimed here.

**Rules out:** a CLI identifier or hand-written DR to fake continuity;
disclaiming responsibility for spawned agents; a test daemon with the
user's real HOME.

**Revisit if** the Apple account exists (sign, bundle the helper, measure
the list again), or if moving a Homebrew daemon onto the app's surprises a
user who runs both.

**Amended 2026-10-06 (`make app-local`).** The move above covered only a
formula's daemon, so an app upgraded to a new release kept running its own
daemon at the old version until that fell below `MIN_API_LEVEL`. The same
move now also replaces the app's *own* daemon, once per launch, when the
bundle carries a different one: another `caprock version`, or the same
version with other bytes (`<data_dir>/bin/caprock` against the sidecar).
The bundle wins in both directions, because the app's daemon is a copy of
it: a new release, a local build (`<last tag>-dev+<commit>`) and a step
back to a release each leave the daemon matching the app. Only an app
running from a `.app` does it; `make app` (`cargo run`) leaves the running
daemon alone. `"own_daemon": false` still turns all of it off.

**Amended 2026-10-07 (the page follows the swap).** After `brew upgrade
--cask` to 0.78.2 the app loaded its window from the 0.78.1 daemon still
running, replaced that daemon two seconds later, and never reloaded: the
owner ran 0.78.1's UI for the rest of the run, with no reload command to
recover. The replacement is now decided at launch, before the window loads
anything; when the app replaces the daemon, the window waits on the fallback
page and goes to the dashboard once the new daemon answers. A swap that
still happens under a loaded page (a daemon that came up after launch)
reloads the main window and the popover once the new daemon answers,
keeping the route. Independently of the shell, the daemon writes its version
into the page it serves and the page reloads itself when the live link comes
back to a different version — once, never in a loop, and not under an open
sheet with typed text, where it offers a one-click reload in the status strip
instead (a terminal's input lives in its pty-host, so a reload is safe
there). The app gains View → Reload (⌘R); F5 elsewhere. Details in
[21-app.md § Updating the daemon](21-app.md#updating-the-daemon).

## ADR-041 — The first bypass session asks for consent in Caprock, never in a screen whose default is "No, exit"

**Context.** Bypass became the default for a new session on 2026-10-07 and
is spawned as `--dangerously-skip-permissions`. Claude Code shows a one-time
warning the first time it runs that way ("WARNING: Claude Code running in
Bypass Permissions mode", *Yes, I accept* / *No, exit*), with focus on
*No, exit*, unless `skipDangerousModePermissionPrompt` is true in the user's
settings. The owner had it set, so he never saw it; a new user pressing Enter
was dropped from the session into a shell, and a session started from a
phone sat on a screen no card shows (it is not a hook).

**Decision (owner, 2026-10-07).** Caprock shows the warning itself, once per
machine, in the dialog the user is already in: a note above the start
button, which reads *Accept and start*. Pressing it writes the key Claude
Code writes on *Yes, I accept* (`POST /v1/claude/bypass-consent`), then
starts. The daemon refuses a bypass start without it (409 `bypass_consent`),
which the dialogs turn into the same note, so a stale page or a script
cannot reach the warning screen. A paired device cannot give the consent:
it is given at the machine.

**Rejected.** Passing `--settings '{"skipDangerousModePermissionPrompt":true}'`
on every start: with bypass the default, users would run without asking
having agreed to nothing. Leaving Claude Code's screen with a hint: the
Enter trap and the stuck phone session remain.

**Amended 2026-11-26 (#1086): another computer of the owner's may give it.**
New agent on another computer (ADR-067) never asked that computer, so two
starts in Bypass on the owner's Windows PC ended about 8 s later on Claude
Code's own warning, with nothing said. That sheet now reads the computer's
`/v1/status.claude_bypass_accepted` before the first start and shows the same
note and *Accept and start*, which posts `/v1/claude/bypass-consent` there:
the route is a computer's (`computerRoutes`), since a computer is the owner
at another desk and may already start any session there. A phone still
cannot. A start that ends at once is said wherever it was started from
(03-contracts.md § Session exits).

**Amended 2026-11-27 (#1095): every start is checked, not only the API's.**
The 409 covered `POST /v1/agents`; a start Caprock made itself — a
continue-on, the orchestrator, attempts — and a session on a subscription
whose own settings lacked the key still reached the warning, where the
first message Caprock types is the Enter that picks *No, exit*. The agent
manager now refuses a Claude Code start in Bypass without the key in the
settings that session reads (`agents.ErrBypassConsent`), and the start
routes answer it as 409 `bypass_consent`, which New agent here and on a
linked computer turns into the warning with *Accept and start*. Nothing is
accepted on the user's behalf.

**Amended 2026-12-10 (#1095, the owner's pick of variant A, "one command
does everything"): accepted for a new computer from the key that sets it
up, on the user's own tick.** Add a computer lists *I accept Claude Code's
bypass warning there — sessions there in Bypass run commands without asking
first*, unticked by default, beside the other things the new computer needs
([ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow),
amended the same day). Ticked, the key's plan carries `accept_bypass`, and
once that computer has joined the issuing daemon posts
`/v1/claude/bypass-consent` there, the route a computer already had since
#1086. Why: the user who makes the key is the owner at the machine, reading
the same words the warning says, before anything runs; asking again on the
new PC is what variant A removes — the owner never goes back to it. Still
never given by itself: nothing ticks it, `caprock machines key` needs
`--accept-bypass` typed, a plan without it has no such step, and the driver
refuses the step for a plan that lacks it (tested). A phone still cannot
give it, nor make a key.

## ADR-043 — A new install asks before running commands; the mode picked is kept

**Date:** 2026-10-08 · **Status:** accepted (owner, 2026-10-08; amends the
bypass default of 2026-10-07 that ADR-041 starts from)

**Context.** From 2026-10-07 a new session started in bypass unless Settings
named another mode, so a first session on a stranger's work laptop never
asked before running a command. Anthropic's permission docs keep bypass for
isolated environments. A visitor audit of the site (2026-10-08) put this
first: a reader expects a session to ask, as Claude Code does.

**Decision.** With no saved preference the New agent sheet and the spawn
dialog open on *Accept edits · asks first*. A mode the user picks in either
is saved as `spawn_permission_mode` once the session has started, so picking
bypass once is picking it until something else is picked. A paired device
never changes the machine's preference. The ADR-041 consent and the phone's
bypass confirmation are unchanged. Installs that relied on the old default
now get Accept edits until they pick bypass once; the owner's preference was
saved as bypass before the change.

**Rejected.** Keeping bypass as the default with a louder note: the reader
the audit worried about never opens the sheet's fine print. Asking on every
start: the owner's point that a session you leave must not keep stopping is
kept by the remembered pick.

## ADR-042 — The app updates itself in one click: a minisign-signed bundle, one channel, checked only when the release check is on or the user asks

**Date:** 2026-10-06 · **Status:** accepted (owner asked for it: "no
convenient seamless app update" was what bothered him most, translated) ·
**Amended:** 2026-10-15 (hourly checks, Update automatically; below), 2026-10-16 (every 15 minutes and on focus; below)

**Context.** Until now the app named the command for how it was installed
(F12) and never replaced itself: a Homebrew user ran `brew upgrade --cask`,
everyone else downloaded the release again. WP-21 (F20) is opt-in
auto-update. There is no Apple Developer ID yet (expected within days), so
the macOS build is ad-hoc signed and not notarized; whatever is built now
must keep working when notarization is added.

**The decision.**

- **tauri-plugin-updater, with our own minisign key.** Every release
  attaches, beside the installers, a signed update bundle per platform:
  `Caprock_<v>_universal.app.tar.gz` (macOS), the NSIS installer (Windows)
  and the AppImage (Linux), each with a `.sig`. The app verifies the
  signature against the public key in `tauri.conf.json`, and the version
  the signature was made for (`requireSignedVersion`), before anything is
  written; a manifest pairing a new version with an old bundle is refused.
  The private key and its password live only in GitHub secrets
  (`TAURI_SIGNING_PRIVATE_KEY`, `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`) and the
  maintainer's machine; losing the key means the next app must be
  installed by hand once, with a new public key.
- **One channel: the Latest release.** The app reads
  `https://github.com/dspv/caprock/releases/latest/download/latest.json`.
  `scripts/app-latest.sh` writes it from the attached `.sig` files and
  attaches it before it marks the release Latest, so the manifest never
  names a file that is not there, and a prerelease (never Latest) never
  reaches it. No server of ours, no per-user URL.
- **When the app asks the network.** Finding out that a release exists is
  still the daemon's release check (`/v1/update`, at most every 6 hours, off
  until the user turns it on; on its first launch the app asks once, in the
  app, Yes highlighted). The app itself fetches `latest.json` and the
  bundle only when the user clicks **Update to vX.Y.Z — Restart**, **Check
  for Updates…** (macOS app menu, the tray menu) or *Check for updates* in
  the palette. Those requests carry the plugin's `User-Agent`
  (`tauri-plugin-updater/<version>`) and an `Accept` header: no cookie, no
  identifier, no version in the URL. GitHub learns an address asked for the
  latest Caprock app, as with the release check (rule 4).
- **Where it cannot update itself, it says so and never tries.** A
  development build, a `.deb` or `.rpm` install (told to install the new
  package with its package manager; `latest.json` has no `linux-x86_64` or
  `-deb`/`-rpm` key, only `linux-x86_64-appimage`), and a macOS app run from
  the disk image or a translocated copy (told to move it to Applications).
  Those keep F12's command.
- **The daemon follows the app.** The new bundle carries the new daemon. The
  relaunched app finds its own daemon (`<data_dir>/bin`, ADR-040) older than
  the bundled one and moves it over once, the way it adopts a Homebrew one:
  the copy in place, a clean `/v1/shutdown`, a start. Sessions live on in
  their pty-hosts (ADR-033). A daemon a package manager owns is never
  touched.
- **macOS without notarization.** The updater downloads with its own HTTP
  client and unpacks the bundle itself, so the new `Caprock.app` carries no
  `com.apple.quarantine` attribute and Gatekeeper does not stop it on the
  next launch — verified on a real update between two local builds
  ([14-build-status.md](14-build-status.md), 2026-10-06). TCC still treats
  each ad-hoc release as a new program (ADR-040).
- **The cask says `auto_updates true`**, so `brew upgrade` leaves an app
  that updates itself alone unless asked with `--greedy`, and the two do not
  fight.

**What changes with the Developer ID.** Signing and notarization slot into
the same bundle step (the Apple variables for `tauri build` that
[RELEASING.md § The desktop app](../docs/RELEASING.md#the-desktop-app)
lists): the `.app` inside the
update tarball is then Developer ID signed and notarized like the `.dmg`,
the minisign layer stays as the update's own check, and the cask's
quarantine step goes. Nothing in the app changes.

**Rejected.**

- *Sparkle* (macOS only, and a second signing scheme beside Tauri's).
- *A server of ours answering per version* (`{{current_version}}` in the
  URL): a request that says which version a user runs, and a service to
  keep up, for nothing a static file does not do.
- *Downloading in the background before the click*: an outbound transfer
  the user did not ask for. The download starts on the click and shows its
  progress.
- *Installing deb/rpm through the plugin* (pkexec): a privilege prompt from
  an app, for a file the package manager should own.

**Revisit if** the Apple account exists (sign and notarize the bundle,
measure that an update still opens without a prompt), a second channel
(beta) is wanted, or GitHub's `releases/latest/download` redirect stops
serving release assets.

**Amended 2026-10-15: checked hourly, and Update automatically is a
choice.** The owner asked (translated): "the product should check for a new
version a bit more often. And add an option — either turn on auto-update,
or ask the user right now." Releases now ship several times a day, so a
six-hour throttle meant most of them were announced after the next one was
out.

- **The release check is due hourly** (`update.Interval`), on a five-minute
  tick measured on the wall clock, so a check that fell due while the Mac
  slept runs within minutes of waking; after a failure the next unforced
  try waits 15 minutes. It is the same conditional request to the same
  endpoint (an unchanged release is a `304` with no body), still off until
  switched on. Nothing new is sent. Settings → **Updates** holds the
  switch, when it last asked, and **Check now**.
- **Settings → Updates, in the desktop app where it can replace itself:
  Ask me (the default) / Update automatically** (`app_update` in
  `/v1/settings`). Ask me is everything above, unchanged. Update
  automatically reverses one rejected option above, *downloading in the
  background before the click*, because now the user asked for it: once
  the daemon reports a newer version, the app fetches `latest.json` and the
  bundle — the same two requests a click makes, with the same signature
  and version checks — and holds the verified bytes (`app_update_download`,
  phase `ready`). Choosing it also switches the release check on.
- **It restarts only when it is safe:** no session working or waiting on a
  permission prompt (`GET /v1/update/busy`, the keep-awake count; a count
  that cannot be read counts as busy), the page left alone for two minutes
  (no key, click, pointer move or scroll), and nothing typed into a text
  field on the page. Otherwise it looks again every 30 seconds. Then a
  ten-second notice, *Updating to vX in 10 s*, with **Not now** (holds that
  version back an hour) and **Restart now**; a key or a click elsewhere
  calls it off until the next quiet moment. After the restart one line
  says *Updated to vX · What's new*.
- **Sessions and tabs come back as on any update** — the path is the one a
  click on Update takes: each session's terminal lives in its pty-host,
  which outlives the app and the daemon (ADR-033; the daemon's restart
  tests, `TestSessionSurvivesItsDaemon`, `TestAPromptSurvivesADaemonRestart`),
  and the page keeps tabs, splits and scroll in its storage. What is typed
  in a terminal is in the session's process and survives; a draft in a
  page field would not, hence the rule above.
- **The update card offers *Always update automatically*** as a secondary
  action that flips the setting; it does not restart there and then.
- **Unchanged:** the daemon never overwrites its own binary, and a
  Homebrew, Scoop, `go install` or downloaded daemon is still told the
  command (F12). Only the app's own minisign-verified bundle installs
  itself, and only the app's page acts on `app_update`; a `.deb`, `.rpm`,
  development or translocated app still cannot update itself and shows no
  choice.

**Amended 2026-10-16: every 15 minutes, and on focus.** The owner asked
(translated): "why isn't the update highlighted when there is an update?"
— 0.124.0 had been published for twelve minutes and his 0.123.1 app said
nothing, because the hourly check had not fallen due. The background check
is now due every 15 minutes (`update.Interval`), and when the main window
gains focus or is shown the page asks for one more
(`POST /v1/update/check?soon=1`), run only if the last check is ten minutes
old (`update.SoonInterval`, held by the page and by the daemon, on one
shared last-checked time). Unforced checks therefore never exceed one per
ten minutes; **Check now** and **Check for Updates…** are still forced. It
is the same conditional request (an unchanged release is a `304` with no
body, not counted against GitHub's rate limit), still off until switched on,
and nothing new is sent. The answer to any check is said in the status
strip beside the version, where the owner looks for it, not in a banner at
the top (04-ui.md § Update notice).

**Amended 2026-11-23: the app re-checks `latest.json` while it lags the
release.** The owner's version panel said *v0.190.0 is out* over **Update
to v0.189.1**, and never looked again: the daemon sees a release as soon as
GitHub publishes it, the release workflow uploads `latest.json` minutes
later, and the app had fetched it in between. While the daemon knows a
newer release than the updater offers (after the updater has answered at
least once), the page fetches `latest.json` again every two minutes, at
most eight times per release, and when the version panel opens (at most
once in 20 seconds), stopping as soon as the two agree; the older bundle is
not offered meanwhile, and install and download carry the daemon's version
so the shell never installs an older one in its name. Same URL, same
headers, only while the release check is on: no new destination (rule 4).
Details and the measured delays: 21-app.md § Updates.

**Amended 2026-12-23 by [ADR-130](#adr-130--the-release-check-asks-caprockdev-which-counts-the-copies-that-ask-github-is-the-fallback):**
the daemon's release check asks caprock.dev, which reads GitHub's latest
release, and GitHub when caprock.dev does not answer. The app's own updater
(`latest.json` and the bundle) still reads GitHub alone, and still nothing
says which version a user runs.

## ADR-044 — Sessions answer for themselves to macOS privacy prompts; background reads skip every guarded place

**Date:** 2026-10-09 · **Status:** accepted (decided without the owner; he
may overrule it)

**Context.** The owner kept being asked, in Caprock's name, for "files on a
network volume" (`kTCCServiceSystemPolicyNetworkVolumes`) and for "your
music, video activity, and media library" (`kTCCServiceMediaLibrary`),
"periodically". The `tccd` log (`log show --predicate 'process == "tccd"'`,
read 2026-10-09; it reached back about twelve hours) holds every prompt
shown in that window: eight, all with the installed daemon as the
responsible process and none from the daemon's own code. The accessing
binary was `claude` seven times and an OpenCode binary once. Matched to the
events table by time: 10:52 an agent ran `ls ~/Desktop/*.png
~/Downloads/*.png` (Desktop, Downloads); 11:32 a subagent ran `find /
-maxdepth 6 -name playwright` (Documents, Media Library twice, Network
Volumes twice); 01:44 `opencode debug agents` scanned from a scratch home
(Network Volumes). The log also shows why it repeats: "Failed to match
existing code requirement for subject …/caprock/bin/caprock" — the earlier
answer belonged to an earlier ad-hoc build (ADR-040).

macOS names a process's *responsible* program, inherited down the tree from
the app or launchd job that started it, unless a parent disclaims it when
spawning the child. iTerm2 (`iTermPosixTTYReplacements.c`) and Chromium
(`base/process/launch_mac.cc`) do, through the private but long-stable
`responsibility_spawnattrs_setdisclaim` on a `posix_spawn` attribute (macOS
10.14+); iTerm2 with `POSIX_SPAWN_SETEXEC`, in place of an exec. Go's
`os/exec` forks, so the attribute cannot be set there, and
06-engineering-rules forbids cgo.

**The decision.**

- **Every process Caprock starts for the user runs through a re-exec
  trampoline on macOS.** `disclaim.Wrap` turns `prog args` into `caprock
  __disclaim-exec <abs prog> <argv0> args`; the binary's `main` calls
  `disclaim.Main` first, which calls `posix_spawn` with `SETEXEC`,
  `SETSIGDEF` (all signals), an empty `SETSIGMASK` and the disclaim
  attribute. The process keeps its pid, descriptors, session and controlling
  terminal; only the program and its responsibility change. libSystem is
  called the way `golang.org/x/sys/unix` calls it (dynamic imports,
  assembly trampolines, `syscall.syscall6`), so the build stays
  `CGO_ENABLED=0`; the private symbol is looked up with `dlsym`, so a macOS
  without it loads the binary and falls back to a plain exec. Wrapped:
  PTY sessions (`ptyman`, in the pty-host and the in-process fallback), the
  login-shell read (`userenv`), verify commands (`board`). Not wrapped: git
  and other fixed helpers, which the daemon runs for itself and which are
  kept out of guarded places instead. Cost: one start of the caprock binary
  per spawn, about 19 ms measured on the owner's M-series Mac.
- **Background reads skip every guarded place** (`tcc.Guarded`): the
  account's Desktop, Documents, Downloads, `Library/Mobile Documents`,
  `Library/CloudStorage`, Music, Movies, Pictures, and `/Volumes`, for `$HOME`
  and the account's home. Symlinks are followed one component at a time and
  each prefix is checked before it is read, so a link in `~/dev` to a share
  is recognised from the link. It replaces the textual `protectedDir` of
  2026-10-07 and now also covers the folder picker (`/v1/browse`,
  `/v1/recent-dirs`). A read the user asked for (opening a session, a file
  tab, a folder) is unchanged.
- **A session's own folder is walked in Desktop, Documents and Downloads,
  never in the rest** (`tcc.GuardedBeyondWork`, for ingest's
  `store.findRepoRoot` and `store.ProjectWorthListing`). The first user
  keeps every project in `~/Documents`; labelling those sessions by folder
  instead of repository would break his sidebar. A session there means the
  user works there, the walk reads only the folder's own ancestry (never its
  siblings), and one prompt per release for that folder is legitimate until
  releases are Developer ID signed. Music, Movies, Pictures, iCloud Drive,
  cloud storage and `/Volumes` stay untouched: a session there keeps its
  folder's name.

**Verified.** Without a dialog: macOS checks the Developer Tools service
silently whenever a new unsigned binary starts, and logs the attribution.
A fresh binary started directly from a session was logged with
`responsible_path=…/caprock/bin/caprock`; the same binary started through
`caprock __disclaim-exec` had no separate responsible process — the subject
was the binary itself (2026-10-09). Tests cover pid, directory, environment,
exit status and a PTY shell remaining its terminal's foreground group.

**Consequences.** A prompt now names `claude` (`com.anthropic.claude-code`,
Developer ID signed, so the answer survives Claude Code's updates and
Caprock's), `codex`, or the user's shell (a shell binary under `/bin` is
Apple's, and macOS may attribute it further; untested). A session in a media
library, cloud storage or on a share is labelled by its folder rather than
grouped under its repository, since finding the repository would mean
reading there; the user can still add such a project by hand. Caprock itself
may still ask once per release for Desktop, Documents or Downloads when a
session runs there.

**Revisit if** Apple removes or changes the attribute (the fallback is a
plain exec, so the symptom would be prompts in Caprock's name again), or
Caprock ships as a Developer ID app whose own grants should cover its
sessions.

*Amended 2026-11-22 by [ADR-101](#adr-101--caprock-terminals-answer-to-macos-as-caprock-terminal-a-signed-helper-app):*
the consequence above did not hold for `claude` — TCC keyed its grant on the
per-version binary's path, so each Claude Code update lost the microphone,
and a shell could not prompt at all. With the app installed, a terminal's
programs now answer as Caprock Terminal, a Developer ID signed helper the
daemon starts disclaimed; the disclaim stays for everything else here, and
for terminals wherever the helper is absent.

## ADR-045 — The app and its daemon may ask for the microphone

**Date:** 2026-10-10 · **Status:** accepted (decided without the owner; he
may overrule it)

**Context.** Claude Code's voice mode in a Caprock terminal said "No audio
detected from microphone", and macOS showed no prompt. The `tccd` log
(`log show --predicate 'process == "tccd"'`, read 2026-10-10) holds every
request: the accessing binary was `claude` itself, the responsible program
was the app's daemon at `<data_dir>/bin/caprock`, and each request ended
with

> Prompting policy for hardened runtime; service: kTCCServiceMicrophone
> requires entitlement com.apple.security.device.audio-input but it is
> missing for responsible=… caprock/bin/caprock … Policy disallows prompt …
> access to kTCCServiceMicrophone denied

(`authValue=0, authReason=5`). The daemon is the bundler's universal
sidecar, signed `flags=0x10002(adhoc,runtime)` with no entitlements; the
app is signed the same way. Under the hardened runtime a program without
`com.apple.security.device.audio-input` is refused the microphone without a
prompt, and CoreAudio hands the recorder silence. The Homebrew formula's
binary is only linker-signed (`flags=0x20002(adhoc,linker-signed)`, no
runtime), so this gate does not apply to it.

The failing session had started on 2026-10-07, before ADR-044, under a
pty-host that does not disclaim, which is why the daemon was responsible.
A session started since ADR-044 is responsible for itself, and `claude`
(Developer ID, hardened runtime) carries the entitlement; the daemon is
still responsible wherever the disclaim does not happen (sessions from an
older pty-host, a macOS without the private call, anything the daemon starts
unwrapped), and the app is responsible for a daemon it starts with `caprock
up` rather than through launchd.

**The decision.**

- **The app and the daemon it bundles are signed with
  `com.apple.security.device.audio-input`** (`app/src-tauri/Entitlements.plist`,
  `bundle.macOS.entitlements`). The bundler signs the sidecar with the
  same options as the app, and the app copies the sidecar byte for byte to
  `<data_dir>/bin/caprock`, so the launchd daemon carries it too.
- **The app's Info.plist gains `NSMicrophoneUsageDescription`**
  (`app/src-tauri/Info.plist`, merged by the bundler): the sentence macOS
  shows when the app is the responsible program.
- **Checked at build time.** `scripts/check-app-mic.sh`, run by CI's macOS
  app job and by `scripts/app-release.sh`, fails when the app, the daemon or the terminal holder (`caprock-pty-host`, ADR-033) lacks the entitlement or the Info.plist lacks the
  string.
- Nothing else is asked for: no camera, no other entitlement.

**Rejected.**

- *Running the daemon from `Caprock.app/Contents/MacOS/`* so the bundle
  answers for it: the copy outside the bundle exists because an unsigned
  app may run translocated from a random read-only path and a login service
  must outlive the app being moved or deleted (ADR-040). The entitlement is
  needed either way, since the bundle's binaries run with the same hardened
  runtime.
- *An Info.plist linked into the Go binary* (`-sectcreate __TEXT
  __info_plist`): external linking, so a C toolchain for every darwin
  build, for a purpose string that the log shows is not what refused the
  request; the formula's binary has no runtime gate to pass.
- *Signing without the hardened runtime*: the entitlement is the narrower
  change, and a Developer ID build has to be notarized, which requires the
  runtime and then this entitlement anyway.

**Consequences.** When the daemon or the app is the responsible program, a
recording agent now gets macOS's one-time prompt, naming "caprock" (the
daemon) or Caprock (the app), and works after Allow. Being ad-hoc signed,
the answer lasts until the next release (ADR-040). A Homebrew-only install
has no runtime gate; its prompt names "caprock".

**Unverified.** That the prompt appears and recording then works needs a
person at the microphone; no test here may raise a privacy dialog. Also
unverified: that a session whose responsible program is a daemon binary
replaced on disk since it started is judged by the new file (tccd's log
reads the responsible program's static code from its path, which suggests
so).

**Revisit if** Caprock is Developer ID signed (keep the entitlement; the
daemon as an `SMAppService` helper may change who is responsible), or an
agent needs another device.

## ADR-046 — The agent pickers list every agent with what it lacks; Grok Build is a sixth agent; custom agents are free

**Date:** 2026-10-10 · **Status:** accepted

The owner, 2026-10-10 (translated): "When you create a new session or chat
there's a model choice, and OpenCode there is empty — either give buttons to
connect it or remove it"; "Gemini is missing — I think it was on the paid
tier; in any case we need to finish this part"; "I also want to add Grok";
"I'd also let people add new agents themselves, but in Premium (Pro)."

**What was wrong.** The pickers knew one fact per agent: whether its binary
was found. OpenCode was offered with *OpenCode default* and nothing else even
on a machine with no provider connected, so it had nothing to run on. An agent
that was not found was hidden, so the way to get it was nowhere — which is how
Gemini CLI, installed under nvm, read as "missing". Gemini CLI as an agent was
never paid ([ADR-026](#adr-026--gemini-cli-is-a-session-caprock-starts-not-a-chat-panel-it-owns)
is free); the paid Gemini feature is *Ask Gemini* on the Cost screen
([ADR-023](#adr-023--gemini-runs-on-a-key-caprock-never-holds-read-from-the-environment)),
and that stays as decided.

**The decision: one catalog.** `GET /v1/agents/catalog` lists every agent
Caprock knows — Claude Code, Codex, OpenCode, Gemini CLI, Grok and the user's
custom ones — with installed, ready, the models its own files list, whether
Caprock reads its sessions, and, when something is missing, a sentence, the
command that fixes it and the agent's own docs page (`internal/agentcat`). It
reads files the agents already wrote and the login shell's environment, and
runs nothing: `opencode models` and `grok models` fetch catalogs over the
network, and rule 4 forbids a call the user did not switch on.

- **OpenCode** is connected when a provider has a credential
  (`<data>/opencode/auth.json`), an entry in its config, or one of its
  environment variables set — the three sources `opencode providers list`
  shows (opencode 1.15.10). Its models are those providers' models from the
  models.dev catalog OpenCode cached (`<cache>/opencode/models.json`), as its
  own `provider/model` ids. Nothing connected: *no provider connected*, with
  `opencode auth login`.
- **Not installed**: the agent stays in the list, after the installed ones and
  marked, never the default; picked, it shows the official install command.
- **The fix is typed, never run.** *Install in a shell tab* / *Connect a
  provider* opens a Caprock shell tab with the command at the prompt
  (`POST /v1/shells` `type`), after the shell has drawn its prompt, without
  Enter and with anything after a line break cut off. The user reads it and
  runs it. A copy button and the docs link stand beside it, and the
  dashboard's dialog, which has no tabs, offers those only. Rule 7 holds: the
  shell is one Caprock started.

  *Amended 2026-12-24* (owner approved; a non-developer, translated: "the app
  asked me to install Claude and Codex through a terminal so I could pick
  them in selectors and I didn't understand why"). An agent that is not
  installed also says why in one line — *Caprock runs the agents you install
  on this computer; it doesn't include them.* — and, in the browser on this
  computer (never a paired device or a machine page), leads with
  **Install**: one click asks this computer's own setup checklist to run
  that agent's install, `POST /v1/setup/run {step: "agent", agent}`, the
  route a linked laptop's Install already used
  ([ADR-099](#adr-099--adding-a-computer-is-a-checklist-on-the-computer-that-runs-agents-and-the-laptop-reads-its-readiness),
  [ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow)).
  The command is the checklist's own, never the page's: Claude Code's
  official installer from claude.ai, Codex with npm or `caprock setup install
  codex` (OpenAI's standalone build from github.com, kept only when its
  SHA-256 is the one the release lists), the others' official commands. It
  runs in a shell tab here, where its output can be read; the click is the
  user's asking, as the laptop's Install is. A row switched off answers 409
  and is switched on first (`PUT /v1/setup/agents/<id>`). Copy and the
  typed-not-run tab (*Type it in a terminal instead*) stay beside it. No
  route, contract or outbound call is new: the same commands, from the same
  makers, on the same click a person could already make in the checklist.
- **Binaries under nvm, Volta, `~/.npm-global` or bun** are found even when
  the login shell's PATH does not carry them.

**Grok Build.** xAI ships an official terminal coding agent, `grok`
(docs.x.ai/build/overview, read 2026-10-10). Its argv was read from the real
`grok --help` (grok 0.2.114) and is Claude-shaped: `--session-id <uuid>`,
`--resume`, `--fork-session`, `--model`, `--permission-mode` with Claude
Code's own mode names, `--rules` for appended instructions, and the first
message as a positional prompt. It is launch-only: its sessions are written to
`~/.grok/sessions/<cwd>/<id>/` (`updates.jsonl`, `signals.json` with token
usage), but Caprock does not read them, because a cost would need Grok prices
in `pricing.json` that nobody has sourced (rule 6). The session row, terminal
and tab are there; turns and cost are not, and the pickers say so. Details and
traps in [23-grok.md](23-grok.md). Its glyph is a neutral one of ours: no
xAI mark is licensed for use here.

**Custom agents (Premium until 2026-11-27; free since, see the amendment
below).** In Settings → Custom agents a licensed user adds
an agent by name, command, arguments (one per line; `{prompt}` is the first
message, `{model}` the model; an argument whose placeholder has no value is
left out with the flag before it) and optional models. It is stored in
`config.json` (`custom_agents`), listed in the catalog as `custom:<id>`, and
started in a Caprock terminal like the built-ins. Rules:

- **Gated on the server, on the existing offline licence**
  ([ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more)):
  `PUT /v1/agents/custom` answers 402 without an active licence, and a spawn of
  a custom agent is refused without one. The list is kept when a licence
  lapses (the catalog marks those agents locked), so renewing restores them.
  Free users see the section behind the Premium lock with the upgrade path,
  as the daily cap and the window stop are shown.
- **The command comes from the config, never from the request.** The browser
  names `custom:<id>`; the daemon looks it up, resolves the binary like an
  agent's, and fills the template. Each argument stays one argument — nothing
  passes through a shell. A paired phone may neither set nor start one
  (ADR-034: a phone starts only the agents Caprock knows).
- **No observation, no mapped flags.** Caprock does not know a custom agent's
  flags, so no permission mode is mapped and no session is resumed; it reads
  no turns or cost for it, and the Settings section and pickers say so.

**Rules out:** running an install or sign-in for the user; asking an agent's
CLI over the network for its models; inventing Grok prices to show a cost;
custom agents as a shell string; letting a request carry a custom command.

**Revisit if** Grok's session files are priced (a Grok entry in
`pricing.json` with a source), which would make Grok observed like Codex; or
OpenCode moves its credentials out of `auth.json`.

**Amended 2026-11-27 (owner: parity with Orca): custom agents are free.**
The owner (translated): "we must be no worse than Orca: if Orca has no limits, we
have none; whatever Orca gives free, we give free." Orca (orca.dev, MIT, no
paid tier) gives free with no cap: any number of Claude and Codex accounts
with usage per account, any CLI agent, agent memory, and bots from Slack,
Linear and GitHub. So custom agents
need no licence: `PUT /v1/agents/custom` never answers `402`, a spawn of
`custom:<id>` is not refused for a licence, the catalog drops `licensed` and
each entry's `locked`, and Settings shows the section live, with no Premium
lock. Everything else above — the command from the config, one argument per
argument, no observation — is unchanged. `agents` is no longer a
`PaidFeature`.

---

## ADR-047 — The owner talks to his agents through his own Telegram bot; integrations he turns on may leave the machine

**Date:** 2026-10-10 · **Status:** accepted (owner, 2026-10-10)

*Builds on [ADR-024](#adr-024--the-weekly-report-holds-a-bot-token-and-only-reports-what-a-baseline-supports)
(the stored bot token), [ADR-036](#adr-036--a-phone-hears-that-a-session-needs-it-through-the-owners-own-telegram-bot)
(the free alerts) and [ADR-035](#adr-035--a-permission-prompt-is-answered-with-a-button-found-by-its-hook)
(answering a prompt). Amends rule 4's wording.*

The owner wants to chat with his agents from Telegram instead of opening the
phone app (translated): every message must say which agent it came from —
agent, project and session — and replying should reach that session. He
expects people to buy Caprock for it, and wants it on the site.

**The decision.** The bot the alerts already use becomes two-way. Each user
creates their own bot with `@BotFather`; there is no Caprock server. The
daemon reads what the one paired chat sends with `getUpdates` long polling, so
nothing on the machine listens and a laptop on mobile data is reached the same
way as one on the office Wi-Fi — the reachability ADR-034 cannot give without
a relay. Every message the bot sends opens with a header naming the agent
(with a coloured mark), the project and the session's title — *🟠 Claude Code
· caprock · Fix the cache test* — and the status moves to the second line.

**Setup is guided, and the chat is paired, not typed.** Settings → Telegram:
paste the token, Caprock checks it with `getMe` and keeps it only when
Telegram knows it, then shows a six-digit code and a `t.me/<bot>?start=<code>`
link. The first **private** chat to send the code within ten minutes becomes
the only chat the bot listens to; a group is refused, five wrong codes end the
pairing, and every message from any other chat is dropped without an answer.
This replaces the chat-id field (open `getUpdates` in a browser, copy
`chat.id`). A chat id typed in before keeps working, for the alerts and the
weekly report, and is shown as set by hand.

**The token.** Stored where ADR-024 put it: `config.json`, `0600` in a `0700`
data directory, write-only over HTTP. The screen shows `••••••` and its last
four characters with the bot's `@name`. It never appears in a log line, an
error or a response — a transport error carries the request URL, which carries
the token, so the URL is dropped before an error leaves the client. What the
bridge learns as it runs (the bot's name, the paired chat's name, the update
offset, which message was about which session, mutes) is `telegram.json` in
the same directory, also `0600`. **Keychain and Credential Manager later:**
once the app is Developer-ID signed, the token moves to the OS store; with
ad-hoc signing every update would ask for access again.

**Free and Premium** (until 2026-11-27; all free since, see the amendment
at the end). Alerts stay free, as ADR-036 decided, and gain two
buttons that need no licence: *Mute this session* and *Open on phone* (when
phone access is on). Talking back is Premium, checked on the server with the
offline licence of ADR-022 — it reaches the network and controls sessions, the
class ADR-023 gated in the daemon — **and** a switch, *Let my paired chat talk
to sessions*, off until turned on even with a licence, because it is control
of the machine from outside it. Premium covers: a reply to a session's message
types into it and presses Enter; `/sessions`, `/new <project> <message>`,
`/stop <n>`; Approve and Deny under a question. Without a licence (or with
the switch off) the chat hears one short line saying so, at most once a day,
and never "coming soon" (rule 11).

**Rule 7 below the bridge.** A reply is typed only into a session Caprock
started and is running; for any other the answer is *I can only watch this
one*, and the daemon's typing path refuses it again whatever the bridge asks.
`/stop` is the same. A session waiting on a permission prompt is not typed
into: text in a menu would answer it.

**Approve and Deny are the card's answer, not a second one.** They call
`AnswerPermission`, which reads the menu off the session's screen and presses
the matching option's key — the path fixed in 0.78.2 after a card typed `2`
into a Yes/No menu and rejected calls the owner meant to approve. They appear
only when the prompt is the only one outstanding (ADR-035, amended
2026-10-09), and are replaced by the outcome once pressed.

**A conversation answers at once.** The alert waits a minute after a Stop so
that someone at the keyboard is not paged. A session the owner typed into from
Telegram, or started there, is answered there for an hour: its questions go
at once, every time, and its reply the moment its turn ends — the whole reply
up to 3,000 characters, inline code and bold kept, each fenced code block a
one-line note (*[go, 12 lines]*) unless *Send code blocks in replies* is on.
The rules' own alerts skip that session meanwhile.

**`/new` and Bypass.** `/new` starts Claude Code in a listed project (exact
name, else the only one it starts, else the only one containing it) in the
owner's default mode. When that is Bypass, the bot asks first (*Start in
Bypass* / *Ask first instead* / *Cancel*), and the one-time consent of ADR-041
still applies.

**Telegram's limits.** One message a second to the chat; a 429's
`retry_after` is waited out (up to ten seconds in the call, the queue held for
longer ones); more than three plain messages waiting are joined into one; an
alert not out within thirty seconds is dropped rather than sent late, as
ADR-036 never retries.

**Rule 4, reworded.** It said the release check was the single exception.
That stopped being true with Gemini (ADR-023), the weekly report (ADR-024),
the alerts (ADR-036) and GitHub (ADR-039), each argued in its own ADR. The rule
now says what all of them share: loopback listeners only, no telemetry,
nothing ever sent to Caprock, and the only outbound calls are the release
check and **integrations the user turns on — off by default, revocable, to a
destination the user chose, and saying where they are switched on what they
send**. `CLAUDE.md`, `.ai/00-index.md` and `.ai/06-engineering-rules.md` carry
the same wording. What Telegram is sent: the alert text ADR-036 describes,
the replies above, the session list, and nothing while no bot is set up or
nothing needs answering — no update is read then either.

**Rules out:** a relay or server of ours; a webhook (an inbound port);
answering any chat but the paired one; pairing a group; typing into a session
Caprock did not start; a digit typed blind into a menu; sending code unless
the owner switches it on; logging or returning the token.

**Revisit if** the app is Developer-ID signed (move the token to the OS key
store); a user asks for a second chat (a family or team group needs per-person
rules, which this one-chat design does not have); Telegram changes what a bot
may read; or Codex and OpenCode report turns and prompts, which would make
their replies flow here with no change to the bridge.

*Amended 2026-10-14 by [ADR-062](#adr-062--caprock-may-ask-a-question-and-the-user-may-send-the-answer-to-caprockdev):*
besides the integrations the user turns on, one survey answer may go to
caprock.dev, only on the user's click, after the card names every field.

*Amended 2026-10-17 by [ADR-073](#adr-073--report-a-bug-on-a-click-to-caprockdev-never-github-the-sheet-names-every-field):*
one bug report may go to Caprock support at caprock.dev the same way — on
the user's click, after the sheet names every field.

*Amended 2026-10-19 by [ADR-081](#adr-081--messages-forwarded-to-the-telegram-bot-go-to-a-session-as-one-message-after-one-question):*
messages forwarded to the bot are asked about once and go to a session
Caprock started, or a new chat, as one message through the message queue.

*Amended 2026-11-27 — one bot for all the owner's computers (issue #1100).*
The owner moves work between computers and wants to keep one bot; Telegram
lets one process at a time read a bot's updates, so a second computer
could only make a second bot or take the first one's away. Decided, without
asking him (he asked for concrete answers to be picked):

- **One computer holds the bot.** It is the computer where the bot is set
  up, exactly as above; nothing about it changes. Every other computer that
  *reaches* it (ADR-067: it pasted the holder's link and the holder's owner
  allowed it) may **send through** it instead of having a bot: Settings →
  Telegram there lists the computers it reaches that hold one and offers
  *Send through <name>*. The holder needs no step: a computer it allowed
  already has full control there, which is wider than posting to its chat.
  The direction is the link's — the sender calls the holder, never the
  reverse — so a laptop that reaches the Mac mini sends through the Mac
  mini's bot with no second pairing. Rejected: an automatic holder (a
  machine choosing where its messages go is the user's choice, rule 4), and
  holders that call their senders (pairing is one-way by decision, ADR-067).
- **What crosses the link**, end-to-end encrypted (ADR-058's channel): each
  message as it would have been sent — its text, its buttons as *approve*,
  *deny*, *mute* or a URL — under an id of the sender's; back, each press or
  Telegram reply under one of its messages, and the outcome the sender
  reports. The holder posts every one under a first line naming the
  computer, *🖥 MacBook*, taken from its own device record of that computer,
  never from the request. Nothing goes to Telegram that would not have gone
  from the sender's own bot, and no new destination exists.
- **The asking computer decides.** A press or a reply is handed back to the
  computer that asked, and it acts with its own rules: Approve and Deny need
  a licence and two-way chat switched on *there* and go through its own
  `AnswerPermission`; a reply is typed there as above; rule 7 is its agent
  manager's. The holder asks no licence for them and never touches a
  session of another computer. The holder's own commands (`/sessions`,
  `/new`, `/stop`, forwards) still reach only the holder's sessions.
- **Holder offline: queued on the sender, said on the sender.** Messages
  wait in the sender's database (migration 0096), oldest first, at most 200
  and none older than a day, and go when the holder is back, marked *N min
  late*. Settings → Telegram on the sender says *N messages wait for <name>:
  delivery resumes when it is back*, with why. The 30-second expiry of a
  local alert does not apply to them: the owner asked for nothing to be lost
  silently, and a late question's buttons are refused by its prompt id
  there, as any stale answer is (ADR-035). A press is handed over once; one
  lost on the way is lost rather than acted on twice.
- **Moving the holder without a new bot.** *Make this computer the holder*
  (on a sender) or *Move the bot here* asks the holder for its token, chat
  and update offset; the holder forgets the bot as Disconnect does, stops
  reading and says where it went; the new holder keeps them as its own, so
  the paired chat keeps working, and says so in the chat. The token crosses
  only the encrypted link. When the old holder reaches the new one (its
  `machines.json` holds the computer the token was bound to), it sends
  through it from then on by itself. This is a settings change made on the
  holder by another computer — the class ADR-067 keeps for the machine — and
  it is allowed for this one route because the computer already has full
  control there (it can run a shell), the bot keeps going to the chat the
  owner paired, and the move is said in that chat.
- **Unchanged:** one paired chat; the weekly report still needs a bot on
  the machine that sends it; a phone never sends through (it has no alerts
  of its own to send).

*Amended 2026-12-30 — files.* The owner asked an agent for a report as one
PDF in this chat; the bot could send words and a share card only. `POST
/v1/telegram/document` sends one file when asked, to the same one paired chat,
and from a computer with no bot through the one that holds it. A message goes
through for any computer allowed on the holder; a file only for one the owner
ticked under *My computers*, so a work server cannot put a file in their chat.
Naming the computer in the request sends one file and does not make this
computer send its alerts there: that stays a choice in Settings.

The wire, the queue's bounds and the status fields are in
[03-contracts.md § One bot for all computers](03-contracts.md); the screens
in [04-ui.md § Settings](04-ui.md).

**Amended 2026-11-27 (owner: parity with Orca): talking back is free.**
The owner (translated): "we must be no worse than Orca: if Orca has no limits, we
have none; whatever Orca gives free, we give free." Orca (orca.dev, MIT, no
paid tier) gives free with no cap: any number of Claude and Codex accounts
with usage per account, any CLI agent, agent memory, and bots from Slack,
Linear and GitHub. So the
two-way half of the bridge needs no licence: a reply, `/sessions`, `/new`,
`/stop`, Approve and Deny, and forwards (ADR-081) work for anyone who ticks
*Let my paired chat talk to sessions*, which stays off until ticked, because
it is still control of the machine from outside it. With the switch off the
chat hears where it is, at most once a day. The host interface drops
`Licensed()`, a computer sending through a holder acts on its own switch
alone, and `telegram` is no longer a `PaidFeature`. The weekly report sent
through the same bot stays Premium.

---

## ADR-048 — Several sign-ins per agent, each in a config directory of Caprock's; as many as you use, free

**Date:** 2026-10-10 · **Status:** accepted

The owner, 2026-10-10 (translated): "make subscription management so several
subscriptions can be authorised and you can work through them." Decided with
it: three subscriptions per agent kind are free, a fourth and more are
Premium. Orca, a competitor, offers it free; parity is the reason it is not
paid outright. (ADR-047 is the Telegram bridge.)

**What the agents document, read 2026-10-10.**

- Claude Code: "To stay signed in to multiple accounts at once … give each
  account its own configuration directory … Each directory has its own
  settings, session history, and claude.ai login or API key", and with
  `CLAUDE_CONFIG_DIR` set it "keys the macOS Keychain entry to that directory
  too, so a session with a different `CLAUDE_CONFIG_DIR` reads a different
  entry" (code.claude.com/docs/en/authentication). The path must be absolute
  (code.claude.com/docs/en/env-vars). `claude auth login` is the sign-in
  (code.claude.com/docs/en/cli-reference).
- Codex: "Codex stores its local state under `CODEX_HOME`"; `file`
  credentials are `auth.json` under it (developers.openai.com/codex/auth,
  /codex/config-advanced). Its keyring entry is keyed by a hash of the
  `CODEX_HOME` path — `compute_store_key` in
  github.com/openai/codex `codex-rs/login/src/auth/storage.rs` — so a second
  directory is a second entry there too. `codex login` is the sign-in.

No real sign-in was run to check this: it opens a browser and, on macOS, the
Keychain, and that is the owner's to do.

**The decision.**

- **A subscription is a directory**: `<data dir>/profiles/<id>/`, stored as
  `{id, label, agent, created_at}` in `config.json`. The user's normal
  sign-in is the **Default** subscription — never stored, always listed,
  `''` on a session.
- **Caprock never signs anyone in.** Adding one makes the directory and types
  the agent's own sign-in, pointed at it, into a shell tab, not run; the user
  presses Enter. Whether a directory is signed in is read from what the
  agent wrote (`oauthAccount` in its `.claude.json`, `.credentials.json`,
  Codex's `auth.json`) — nothing is run, no secret is kept, the Keychain is
  never touched.
- **A new Claude Code directory gets Caprock's hooks and status line**, the
  same entries `caprock hooks install` writes into `~/.claude/settings.json`,
  because a new `CLAUDE_CONFIG_DIR` is a new `~/.claude` and a session in it
  would otherwise be invisible. The user's acceptance of the bypass warning
  is carried over (ADR-041: it is the user's consent, not an account's).
  Nothing else is copied: settings, plugins and MCP servers start at the
  agent's defaults, and the page says so. One exception since 2026-11-30
  (ADR-078 amended): while the user's own Claude Code has Caprock's
  `caprock` MCP server connected, Connect, Disconnect and adding a
  subscription register or remove that one entry in each Claude Code
  directory too, by `claude mcp add`/`remove` with `CLAUDE_CONFIG_DIR`
  pointing there — still no other server, permission, hook or secret.
- **A session runs on the one picked**, in New agent and Quick chat, shown
  only when an agent has more than one, remembered per project. The daemon
  sets `CLAUDE_CONFIG_DIR` or `CODEX_HOME`; the request names an id, never a
  path. A continued session runs on the one it ran on. Sessions record it
  (`sessions.subscription`, migration 0044); the session's card, inspector
  and page name it, and Settings shows each one's last seven days.
- **Plan windows are per subscription**, stored under `sub:<id>:` and never
  over the Default one's. The near-limit note (≥ 90% of a current window on
  the chosen subscription) names one with room, and a click picks it for the
  next session only. **Never a switch of a running session, never an
  automatic rotation**: the providers' terms do not allow working around a
  plan's limits, so the product offers a choice the user makes and its copy
  says "you choose which subscription this session uses", nothing about
  avoiding limits. The plan-window stop watches and pauses the Default
  sign-in's sessions only.
- **Three per agent free, the Default one included** (until 2026-11-27; no
  cap since, see the amendment at the end); the daemon refused a fourth
  without a licence (402) and the page opened the Premium dialog.

**Rejected.** Copying `~/.claude` into each directory (it would copy the
user's credentials file on Linux and Windows, and settings drift apart from
the copy); rotating to the subscription with room when one fills (terms, and
a session's conversation lives in its own directory); running `claude auth
status` to read a sign-in (it is a process reading the Keychain, from a
daemon, on a timer).

**Revisit if** Claude Code or Codex add a documented account switch that does
not move the whole configuration directory, or stop keying credentials to it.

**Reconfirmed 2026-11-18: manual choice, no Auto.** The owner weighed an
*Auto* subscription option — start each session on the sign-in with the most
left — in mockups (branch `mock/subscription-pool`) and chose against it
(translated): "manual choice only, no Auto option." What shipped instead is
information for that choice: the Plan limits panel lists every sign-in with
what is left of each window, and the Subscription select, Quick chat and the
phone's *Who works* say how much is left of each option's tightest window.
Nothing preselects by headroom; the default stays the remembered or default
subscription, and the copy stays "you choose which subscription this session
uses".

**Amended 2026-10-12: Make default and a plan per account.** A tester could
not change which account new sessions use without signing the default in
again, and had one plan picker for accounts on different plans. The own
sign-in stays what `claude` uses with no variable; *Make default* is
Caprock's choice of directory for the sessions it starts when none is
picked (`default_subscription` in `config.json`) — moving or rewriting
`~/.claude`'s credentials was rejected: it would touch the Keychain and the
user's own terminal sessions. A running session still never changes
account; the inspector offers a relay (ADR-032) onto another. Each added
account may carry its own plan; the main plan stays the own sign-in's and
the fallback, so nothing already stored moves and no migration is needed —
it all lives in `config.json`.

**Amended 2026-10-13: Claude Code on DeepSeek is an entry in the same
picker.** The owner, 2026-10-13 (translated): "in sessions you should be
able to use DeepSeek" — a user wants to start Claude Code from Caprock on
DeepSeek's models, not DeepSeek Harness. Free, decided with it. DeepSeek
publishes an Anthropic-compatible endpoint and the variables Claude Code
needs (api-docs.deepseek.com/quick_start/agent_integrations/claude_code,
read 2026-10-13), and Claude Code documents that a credential variable
replaces the saved claude.ai login for the process and that the
subscription's limits then do not apply (code.claude.com/docs/en/llm-gateway,
read the same day).

- **It is offered as a subscription, `id: "deepseek"`,** because the
  question it answers is the picker's: which account pays for this session.
  Its sessions record it in `sessions.subscription` (no migration), so the
  rules above carry over unchanged — their plan windows, if any, never land
  on the Default one's, the plan-window stop leaves them alone, the card
  names it, a relay can start one. It has no directory: the session uses the
  user's own `~/.claude`, so its settings, hooks and history are the user's.
  It is not a sign-in, so it does not count toward the free three, and it
  cannot be renamed, made the default or removed there; the key is removed
  in Settings, where it is pasted.
- **The key is the user's, write-only, and goes only into the child's
  environment** as `ANTHROPIC_AUTH_TOKEN` — not `ANTHROPIC_API_KEY`, which
  Claude Code makes the user approve once in the session. Caprock makes no
  call with it (rule 4: the session talks to DeepSeek, as a session already
  talks to Anthropic), and Settings and the launcher say what the session
  sends where before one starts.
- **Never offered as the way past a Claude limit.** The near-limit note
  names only sign-ins: a different provider is a different model, not more
  room on the same plan, and steering a user to it is not Caprock's call.

**Rejected:** a new agent kind (`claude-deepseek`): every Claude Code
surface — hooks, transcripts, resume, permission modes — would need it
taught; and a model entry in the launcher's Model list: the provider
changes the credential and the endpoint, not only the model, and a model
list cannot say where the work goes.

**Amended 2026-10-18: a folder isolates a sign-in only when nothing in the
environment outranks it.** The owner confirmed the request again
(2026-10-18): several sign-ins, free up to three, the user picks, never an
automatic rotation. Re-checked read-only that day against the installed
agents, without signing in or opening the Keychain:

- **Claude Code 2.1.302.** Its bundle names the Keychain item
  `Claude Code-credentials` with no `CLAUDE_CONFIG_DIR`, and with one
  `Claude Code-credentials-` plus the first eight hex digits of SHA-256 of
  the directory (NFC), account `$USER`; `.credentials.json` sits in the
  same directory. So a profile's sign-in is its own, as the docs say — but
  `CLAUDE_SECURESTORAGE_CONFIG_DIR`, which Claude Code sets for the
  teammates it starts, replaces that directory for both. And the docs'
  *Authentication precedence* ranks `ANTHROPIC_AUTH_TOKEN`,
  `ANTHROPIC_API_KEY`, `apiKeyHelper`, `CLAUDE_CODE_OAUTH_TOKEN`, a named
  `ANTHROPIC_PROFILE` or the federation variables, and a cloud provider
  switch above the directory's `/login` (code.claude.com/docs/en/
  authentication, read 2026-10-18). The same page says a Console sign-in
  without an API key is stored outside the configuration directory.
  `claude --help` documents none of this.
- **Codex 0.161.0.** `compute_store_key` still keys the keyring entry
  (service `Codex Auth`) to `cli|` and sixteen hex digits of SHA-256 of the
  canonical `CODEX_HOME`, and `auth.json` lives under it; `CODEX_API_KEY` and
  `CODEX_ACCESS_TOKEN` take precedence over both; `OPENAI_API_KEY` is not
  read by its auth loading (github.com/openai/codex,
  `codex-rs/login/src/auth/storage.rs` and `manager.rs`, read 2026-10-18).

**Decided.**

- **A session on an added subscription runs without those variables**
  (`subs.CredentialEnv`), so it runs on the sign-in the user picked rather
  than on a key the shell exports. A session on the own sign-in keeps them,
  as the user's terminal does. `CLAUDE_SECURESTORAGE_CONFIG_DIR` is a
  nesting marker and no session or shell tab Caprock starts inherits it.
  `OPENAI_API_KEY` stays: tools a session runs may want it.
- **Settings names, never shows, what is set aside** (`ignored_env`), and
  says the Console-without-a-key case is not kept apart by folders.
- **Removing names what stays behind.** `DELETE` removes the folder; a
  Keychain item or keyring entry is not in it, and Caprock still never
  touches either. The confirm names the macOS Keychain item and offers
  **Sign out first**, which types the agent's own `claude auth logout` or
  `codex logout`, pointed at the folder, into a shell tab for the user to
  run.

`apiKeyHelper` and managed settings are not the environment and are not
changed: a profile's `settings.json` is Caprock's and carries none, and a
machine's managed settings are its administrator's. A fake binary in the
tests proves the environment handed over, not what the agent does with it;
that rests on the sources above.

**Rejected:** clearing the variables for the own sign-in too (it would
change how a user's existing sessions authenticate); deleting the Keychain
item on Remove (the Keychain is never Caprock's to touch); a check that
runs `claude auth status` per profile (a process reading the Keychain, from
the daemon, as rejected above).

**Amended 2026-11-27 (owner: parity with Orca): no cap, free.** The owner
(translated): "we must be no worse than Orca: if Orca has no limits, we
have none; whatever Orca gives free, we give free." Orca (orca.dev, MIT, no
paid tier) gives free with no cap: any number of Claude and Codex accounts
with usage per account, any CLI agent, agent memory, and bots from Slack,
Linear and GitHub. So the three-per-agent
limit is gone: `POST /v1/subscriptions` never answers `402`, the list drops
`licensed` and `free_per_agent`, `subs.FreePerAgent` is removed, and the add
form (Settings and the one in New agent and Quick chat) adds a fourth and a
tenth like the first. `subscriptions` is no longer a `PaidFeature`.
Everything else here — a folder per sign-in, the user's own choice per
session, never an automatic switch — is unchanged.

## ADR-049 — Caprock keeps the computer awake while agents work; on by default

**Date:** 2026-10-11 · **Status:** accepted

An agent left on a long task overnight stops when the Mac idles to sleep, and
the morning finds half a run. Orca, a competitor, offers *on / while working /
off*. Caprock already knows which sessions are working, of every agent and
whoever started them, so it is the right place to hold the machine awake.

**Decision.**

- **Three modes**, `keep_awake` in `config.json`: *Off*, *While agents work*
  and *Always* (while Caprock runs). Settings → *Keep awake*.
- **Idle system sleep only, never display sleep.** The screen still dims and
  locks, and a laptop's lid still sleeps it. macOS: `caffeinate -i -w <daemon
  pid>`, a child that exits with the daemon, crash included. Windows:
  `SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)` from one OS
  thread kept for the purpose; Windows drops it when the process exits.
  Linux: `systemd-inhibit --what=idle:sleep --mode=block` around a shell loop
  that ends once the daemon's pid is gone; without `systemd-inhibit` the
  setting says it cannot, rather than pretending.
- **Working** means a session, of any agent, whose turn is in progress: the
  main thread mid-turn, subagents still at work after it, or a permission
  dialog waiting for an answer — the machine must stay reachable for an
  approval sent from the phone. A finished turn waiting for the next prompt
  does not count. Thirty minutes of silence ends it whatever the last event
  said: a tool call in flight sends nothing until it returns, so a long
  build is believed for half an hour, and a session whose process died
  mid-turn stops holding the machine after that.
- **The daemon checks every 15 seconds** and on a changed setting at once,
  takes the assertion when wanted and releases it when not, and on exit.
- **Nothing here may break anything.** The OS call sits behind an interface;
  a helper that will not start is logged once, reported on the setting, and
  tried again after five minutes; one that dies on its own counts as a
  failure, not a hold. A failed query counts as nothing working, so a
  broken check lets go rather than holding forever. Tests never run the
  real helpers; the smoke run and in-process test daemons get no holder.
- **Default: *While agents work*.** It is safe because it is narrow: idle
  sleep only, released within a check of the last agent stopping, bounded by
  the half-hour silence rule, never across a closed lid, and costing one
  sleeping child process (none on Windows) only while held. Off by default
  would leave the feature where nobody finds it until a night's run is lost,
  which is the complaint it answers. A status-strip mark (*awake*, a cup)
  says when it is holding, so the machine staying up is never unexplained.

**Not rule 7.** Nothing is signalled or typed into an agent: the only
process Caprock stops here is the helper it started.

**Rejected.** IOPMAssertion through cgo (the binary is static and
cgo-free; `caffeinate` does the same through the same API); holding display
sleep too (a screen left on all night is a battery and a privacy cost the
user did not ask for); counting a session waiting at the prompt as working
(it would hold the machine for as long as a terminal stayed open).

**Revisit if** users report the machine staying up when nothing visibly
works, or ask for the display to stay on as well.

## ADR-050 — A new copy is ready to run: .worktreeinclude files come along, and a project's setup command runs in the agent's terminal first

**Date:** 2026-10-11 · **Status:** accepted

A fresh worktree is a checkout of what git tracks and nothing else: no `.env`,
no `node_modules`. An agent started in one fails on its first test run, or
spends its first minutes installing what the main checkout already had. Claude
Code's own `--worktree` and Orca copy the git-ignored files a repository lists
in `.worktreeinclude`; Orca also runs a per-project setup command. (ADR-049
is keeping the computer awake, decided the same night in its own change.)

**Decision.**

- **`.worktreeinclude`**, with Claude Code's semantics: gitignore patterns in
  a file at the repository root, and a file is copied only when it matches one
  **and** git ignores it — a tracked file is already in the worktree, and an
  untracked file nobody ignores is work in progress. Git decides both (`git
  ls-files --others --ignored --exclude-from=.worktreeinclude`, then `git
  check-ignore`), so the semantics are git's own. Applied to every worktree
  Caprock makes: a New agent copy and the sidebar's new copy (`POST
  /v1/projects/{id}/worktrees`, which reports it in `copied`).
- **The copy never leaves the worktree.** No path with `..`, never an
  overwrite (the worktree's own file wins), a directory resolved through
  symlinks must still be inside the worktree, and a symlink is recreated only
  when it is relative and points inside the repository; anything else is
  skipped and counted. At most 5000 files and 256 MB; past that the copy stops
  and says so.
- **A setup command per project**, `defaults.setup_command` (no DDL change:
  the column is already JSON). It runs only in a worktree created for the
  agent being started, never in one reattached to, never in the main
  checkout.
- **In the agent's own terminal, before the agent.** The session's process
  is `caprock worktree-setup -- <agent> <args…>`: it prints what was copied,
  runs the command through `/bin/sh -c` (`cmd.exe /d /s /c` on Windows) with
  no input, prints how it went, then **becomes the agent** — `exec` on macOS
  and Linux, so the pid Caprock recorded, signals and watches is the agent's;
  on Windows it starts the agent and waits, inside a kill-on-close job so
  stopping the session stops both. The command and its limits travel in the
  environment and are removed before the agent starts.
- **Never blocks for long.** Ten minutes at most, then the whole process tree
  is stopped (its own process group; `taskkill /T` on Windows); Ctrl+C skips
  it; a failure is shown in red and the agent starts anyway. A first message
  that is typed into an agent (OpenCode) waits for the wrapper's marker, so
  it is never typed into the setup.
- **Set on the machine.** A paired controller may start agents but may not
  set or change a project's setup command (`403`): it is a command this
  machine runs, and shells are not a phone's either (ADR-034).
- **Nothing here can stop a spawn.** A failed copy is logged and said in the
  terminal; a daemon with no Caprock binary to run the wrapper from (an
  in-process test) starts the agent without the command and logs why.

**Rejected.** Running the command in the daemon and blocking the start
request on it (minutes with no output, and a request that outlives its
caller); a shell wrapper around the agent (`sh -c 'setup; exec claude'`: no
timeout without job control, and no `exec` on Windows); copying every ignored
file (a `node_modules` per copy, gigabytes, for a repository that did not ask);
a separate setup tab (two places to look, and the agent would start before the
setup ended).

**Revisit if** Claude Code changes `.worktreeinclude`'s semantics, or users
want a per-project timeout or a teardown command when a copy is removed.

## ADR-051 — Saved prompts and commands: kept by the daemon, used anywhere, changed on the machine

**Date:** 2026-10-11 · **Status:** accepted

People type the same things into their agents many times a day — "run the
tests and fix what fails", "commit and open a PR" — and the same shell lines
— `pnpm dev`. On a phone each one is a paragraph typed on glass. Orca has
Quick Commands: saved shell commands and agent prompts, global or per
project, run from the tab bar and synced to its phone app.

**Decision.**

- **Two kinds, one list.** A *prompt* is text for an agent; a *command* is
  one shell line. Each has a name and is for every project or for one. The
  daemon keeps them (`saved_prompts`, migration 0045), not the browser, so
  the phone, the app and a browser tab see one list.
- **A prompt goes only to a session Caprock started** (rule 7), through the
  input path the keyboard uses: the text with line breaks as ESC CR, then
  Enter on its own. On the desktop, ⌘K and the tab strip's + → *Run saved…*
  send it to the session in front when that is a running session Caprock
  started; otherwise New agent opens with it as the first message, never
  into anything else.
- **A command runs in a new shell tab**, in the folder in front — the focused
  session's worktree, else the project's root — typed and then Enter
  (`POST /v1/shells` gained `run`). One line only, so what runs is what was
  shown. Never in an existing shell: something may be running there.
- **The phone gets prompts as chips** above the message field, in the chat and
  the terminal's keys bar, for every project and the session's own. A tap
  puts the prompt in the field and does not send it: one more tap, with a
  chance to add a file name, and no prompt sent by a stray touch. The phone
  gets no commands: shells are not a phone's (ADR-034, ADR-050).
- **Changed on the machine only.** A paired device reads the list and may
  not add, change or delete one (`403`): a command is something this machine
  runs, and Settings are the machine's (ADR-029). Settings → *Saved prompts
  and commands* edits them.
- **Small.** A name of 80 characters, a prompt of 8 KiB, a command of 1 KiB,
  200 rows in all: these are shortcuts, not documents.

**Rejected.** Browser storage (the phone would not see what the Mac saved);
the daemon's `config.json` (a list people add to daily is data, and Settings
writes would race the editor); sending a chip's prompt at once (one stray tap
sends a paragraph to an agent with permissions skipped); commands from the
phone (a shell is not a phone's, and a command saved on the Mac would run on
the Mac from the phone); running a command in an existing shell (it may be in
the middle of something).

**Revisit if** people want variables in a prompt (`{file}`, `{branch}`), a
key per saved prompt, or commands from the phone once shells are.

## ADR-052 — One prompt, N attempts: separate copies from one commit, compared by what they changed and what they cost

**Date:** 2026-10-11 · **Status:** accepted

Asking an agent once is a sample of one. Orca's headline flow runs the same
prompt in several worktrees, one agent each, and lets the user pick. What
Orca cannot show is what each attempt cost; Caprock prices every session it
reads, so the comparison can say it.

**Decision.**

- **In New agent, under a new copy of a branch**: *Attempts*, 1 to 4, default
  1 and not remembered. Two or more need a first message (it is what each one
  works on). One request, `POST /v1/agents` with `attempts`; the daemon starts
  the same agent with the same message, model, mode and sign-in N times, each
  in its own copy (`caprock/<name>-1` … `-N`), through the ordinary spawn — so
  `.worktreeinclude` and the project's setup command (ADR-050) apply to each.
- **The same starting code.** The base is fetched once, for the first copy;
  the others start from the commit the first copy started from, not from the
  branch name again, which may have moved or may differ from its remote.
- **Grouped, not merged.** Each session records its group, its number and the
  total (`attempts`, migration 0046) and is titled *attempt 2/3 · …* in tabs,
  the sidebar and ⌘K. All N open as tabs, the first in front.
- **Compare** (⌘K *Compare attempts: …*, or *Compare* in the inspector of an
  attempt) lists them side by side: state, files changed and lines added and
  removed since the shared commit (committed, uncommitted and new), cost so
  far from the session's own pricing (the cheapest marked), and time, with
  *Open* and *Review changes* (the copy's Changes view) on each. Read again
  every five seconds while open.
- **The user picks.** Nothing is merged, committed, stopped or removed by
  Caprock: the one kept is committed or opened as a pull request from its
  Changes view, the others stay until the user removes their copies.
- **A failure stops the rest** and is said beside the ones that started; the
  group's total is what started.
- **At most four.** Each attempt is a folder, a setup run and an agent's
  spend; four is already a lot of all three on one machine.

**Rejected.** Different agents per attempt in the first version (one more
choice per row in a sheet that is already full; the same agent is what the
gap analysis asked for, and a mix can come later); starting the copies in
parallel (git's worktree list is one file per repository and concurrent
`worktree add` races on it); measuring changes against the trunk as the
Changes panel does (a base other than main would count the base's own
commits as the attempt's); picking a winner automatically (tests and taste
are the user's; cost alone is not quality).

**Revisit if** people want different agents or models per attempt, a test
command whose result the comparison shows, or a one-click *keep this one*
that removes the other copies.

## ADR-053 — Queued messages: the daemon holds what the chat sends mid-turn and types it in when the turn ends, one per turn

**Date:** 2026-10-11 · **Status:** accepted

Typing the next instruction while the agent works is how people use Claude
Code, and on the phone it is the only way: the chat field typed straight into
the running turn, and the only queue was the phone's own while it was offline
(*Will send when connected*). Orca queues messages in its chat; the gap
analysis of 2026-10-11 ranked it phone first. With it come the `/` and `@`
pickers, because typing a command name or a path on a phone keyboard is the
other half of the same complaint.

**Decision.**

- **The daemon decides, not the page.** The chat field sends to `POST
  /v1/agents/{id}/queue`; the daemon types the text in at once when the
  session sits at its prompt with nothing queued, and holds it otherwise.
  Held in SQLite (migration 0047), so the phone and the Mac show one queue,
  it outlives a phone going to sleep and a daemon restart, and every change
  is a `queue` frame.
- **Delivered on the turn's end and nothing else.** The end of a turn is the
  session's own `Stop` hook, on the main thread, recorded, and not answered
  "keep going" by the task runner's Stop-loop. After 700 ms the daemon reads
  the state again and types the oldest message only if the session is still
  at its prompt with no permission prompt and no question on the screen.
  Not on silence (a long build is silent), not on `StopFailure` (a rate
  limit would eat the queue one message at a time), never into a menu.
- **One message per turn, in order.** Not "send all as one". Each message
  was written against what the user saw when they wrote it; delivered one
  per turn, the agent finishes one before it reads the next, and the user
  can still edit or cancel the later ones after seeing the first answer.
  Joining them would make one prompt of two decisions and take that chance
  away. The cost — N turns for N messages — is what the user asked for by
  sending N messages.
- **Send now** on a bubble types that one in regardless of the turn — the
  way out when no `Stop` is coming (a turn interrupted with Esc may not
  send one) — and is refused while a prompt or a question is on
  the screen.
- **Only where the turn can be read.** Claude Code with its hooks
  recording. Codex, OpenCode, Gemini and Claude Code without hooks say
  nothing when a turn ends, so their messages are typed in at once, as
  before: a queue that never drains is worse than none.
- **Only Caprock's sessions** ([rule 7](../CLAUDE.md)): the manager types,
  and a session that ends loses its queue, whatever ended it. *Superseded
  by the amendment of 2026-10-27: the queue is kept as not delivered.*
- **The keys bar under the terminal is not queued.** What is typed there
  answers what is on the screen, a menu or a question included; a queue
  there would hold the answer. The pickers are in both fields.
- **Pickers read the disk, read-only.** `/` lists the agent's built-ins and
  the `.claude/commands` and `.claude/skills` of the session's folder, its
  repository root and `~/.claude` (Codex: its built-ins and
  `~/.codex/prompts`); `@` lists the folder's files as the file tab does. A
  pick puts text in the field; nothing is sent until Send.

**Rejected.** A browser-side queue (the Mac would not see what the phone
queued, and a sleeping phone would not deliver); delivering when the
session goes quiet (a quiet minute is not the end of a turn); joining the
queue into one message; typing into the running turn and letting Claude
Code hold it (it does, but nothing on the phone would show it, and it lands
in a permission menu as an answer); queueing raw keys (an Esc a minute late
answers a different question — WP-13's rule stands).

**Revisit if** Claude Code reports an interrupted turn in a hook (then Esc
can deliver too), another agent gains a turn-end signal, or people ask to
reorder the queue.

**Amendment, 2026-10-17 — a message goes as a paste, and its Enter is
checked.** The owner (translated): "I clicked *Tell agent*, then Dismiss,
and then I found the message in the chat — typed but not sent." The session
was a Codex one Caprock started (`codex-cli 0.161.0`); its turn ended at
21:19:28, and the heads-up reached Codex's transcript as a prompt only at
21:24:21, five minutes later, with nothing logged by the queue in between —
it had been typed at once (Codex has no turn-end signal) and sat in the
composer until an Enter came from somewhere else. The text and its Enter
were already two writes 200 ms apart, but a pause between writes is not a
pause between reads: Codex's composer has a paste-burst detector
(`tui/src/bottom_pane/paste_burst.rs` in its binary, a
`disable_paste_burst` setting), which keeps an Enter that comes in a fast
run of characters as a line break, and an agent busy redrawing reads the
text and the Enter together. Dismiss was not the cause: it only hides the
card and sends nothing.

- **A paste where the session takes one.** When the session's output has
  turned bracketed paste on (`ESC[?2004h`, which the terminal ring already
  tracked for late-attaching tabs), the text is sent wrapped in
  `ESC[200~` … `ESC[201~`, so the TUI knows where the paste ends whatever
  the timing, and the `\r` after it is a key. This is how Claude Code itself
  types a reply into another Claude Code's terminal (2.1.302: the paste,
  then `\r` 10 ms later). A session that never turned it on is typed into
  as before (line breaks as ESC CR).
- **A longer pause for a longer message.** 200 ms plus 25 ms per 256 bytes,
  at most 1 s.
- **Checked once.** 1.5 s after the Enter the daemon reads the session's
  screen; when the prompt still holds the text and nothing else could take
  an Enter — no hook since (the turn did not start), no permission prompt,
  no menu on the screen — it presses Enter once more. A wrong guess costs
  one Enter at an empty prompt, which does nothing.
- **Every path.** The chat field, the phone, *Tell the agent*, a delivery at
  the end of a turn, Send now and a Telegram reply all type through the
  same function.

Not verified on a real Claude Code or Codex TUI from the daemon's side:
whether either ever loses the Enter after a closed paste, and whether the
screen check reads their input boxes on every layout. Rejected: retrying
until the text leaves the prompt (a message the user is editing would be
sent), and a fixed longer pause alone (no pause survives a TUI that reads
late).

**Amendment, 2026-10-27 — what a session never got is kept, and a /clear
takes the queue with it.** The owner (translated, "very important, priority
1"): a message waiting in the queue is lost when its session ends; keep it,
show it was not delivered, and give a button to send it to a new session.
Reading the code found it worse than the report: the queue was dropped on
any `SessionEnd` hook from a session Caprock still ran, and Claude Code
sends one on `/clear` and on Escape too, so a `/clear` (including one the
queue itself typed in) threw away every message behind it. And the rows
were keyed by the id they were sent under, so a queue that survived a
`/clear` sat under the replaced id, where no `Stop` would ever deliver it.

- **Only the process ending ends a queue.** A `SessionEnd` hook changes
  nothing. The manager's exit (`OnExit`), a read of a session that no longer
  runs, and the start-up sweep for a session that did not survive mark the
  waiting rows *not delivered* (`undelivered_at`, migration 0075) — kept
  with their text, time and order on the ended session. Not for a session
  being restarted under its own id in another mode (ADR-054): its new
  process carries the queue on.
- **A /clear moves the queue.** When the recorder links the new session to
  the one it replaced in the same process (`OnClear`, the same hand-over the
  terminal follows), the waiting rows move to the new id in order, and the
  oldest is typed in once the new session's `SessionStart` has settled
  (1.5 s): after a `/clear` the session is at its prompt with no turn to
  end. A compaction that names a new id moves them too, but nothing is typed
  until that turn's `Stop`. Every request is keyed by the id the process
  runs now, so a page still naming the replaced id reaches the same queue
  and the same lock.
- **In the chat, under the conversation, where they were.** Each one stays
  as a dimmed outgoing bubble with *Not sent: the session ended* and three
  actions: **Send to a new session**, **Copy**, **Delete**; with several,
  **Send all N to a new session**. The same component on the desktop, the
  app's chat view and the phone (`ChatView`). Send to a new session starts
  the same agent in the same folder through the ordinary start path and its
  checks — continuing the ended conversation with `--resume` under its own
  id when it can be continued here (the agent then has the context the
  message was written against), else a fresh session — and the messages wait
  in that session's queue: the first goes in once it has started, the rest
  one per turn, as this ADR says. A session started for them that sends
  no hook within 20 s gets them typed in at once, in order, as any session
  whose turns cannot be read: a queue that never drains is worse than none. A session that is running again takes them
  back into its own queue (*Send here*).
- **Kept 7 days, then deleted by the daemon** (on start and hourly). Long
  enough to come back after a weekend; the product cleans up after itself
  and never asks the user to.
- **No notification.** The alert rules decide on hook events and their own
  kinds, each with its own switch in Settings and on Telegram; a session's
  process ending is not one of their events, and the user is usually the
  one who ended it. A line in the chat is where the messages are and where
  they can be sent; a new alert kind is not worth its switch for that.

**Rejected.** Typing the messages into the new session as its first prompt,
joined (the one-per-turn rule above); sending them to a new session by
itself on exit (a session that ended was often ended on purpose); keeping
them forever (a queue nobody looks at again is litter on the machine);
re-arming them on any resume of the conversation (a resume days later would
type old instructions nobody asked for again — only the button and an
ADR-054 restart do).

**Amendment, 2026-12-12 — in the app's terminal pane a held message is a
chip at the corner, never a block under the terminal.** The owner
(translated): "never under the terminal; simplify." A hand-over held for the
turn's end was drawn under the terminal as a chat bubble: a third of the
pane, opening on the daemon's first line for the agent (*Assignment from me
(the user) … verify_assignment …*), and cut off before its Edit / Cancel /
Send now.

- **One chip, then a popover.** While the daemon holds anything for a
  session the app's pane shows one small chip at the terminal's top-right
  corner, where the connection state sits — *1 message waits for the turn*,
  *2 messages wait for the prompt* — and a click opens a popover with the
  messages, each at most three lines (the whole text on hover), with Edit,
  Cancel and Send now as in the chat. Nothing is drawn under the terminal,
  and the terminal keeps its size.
- **A hand-over shows as a label.** *Hand-over 15 · from <session>* over the
  task, in the chat, the phone and the popover; the first line is on the
  label's hover. Display only: what is typed in is the whole text, which the
  receiver checks with `verify_assignment` (ADR-127).
- **Delivery is unchanged.** Typing a message into the running turn and
  letting Claude Code hold it was considered again and stays rejected: the
  daemon types a paste and, 200 ms to 1 s later, the Enter, and a permission
  prompt or a question that comes up in between takes that Enter as its
  default answer ("Yes", or the first option). A guarded Enter (read the
  screen first) depends on a screen check never verified on a real Claude
  Code.
- **The phone and the dashboard's Terminal tab keep the list under the
  terminal**, above the keys bar: there the keys bar, not a corner, is where
  the thumb is.

**Amendment, 2026-12-12 — the queue is the user's.** The owner (translated):
"make agent-to-agent correspondence not land in the queue so disgustingly;
it should just go in right away." The queue holds what a person sent: the
chat field, the phone, Telegram. An approved hand-over (ADR-127) to a Claude
Code session at work no longer waits here: it reaches the session at its
next hook, as a neighbour's note does (ADR-123), or is typed in at the
prompt when the turn ends before another step. Only a hand-over to an agent
with no hook channel (Codex and the rest) still goes through the queue.

**Amendment, 2026-12-13 — a message never waits at an idle prompt.** The
owner (translated): messages sent from the phone "get queued, hang there, and
in the end are never sent". The queue typed a message in on exactly one try,
a settle pause after the turn's `Stop`; a try that found the turn still
running (or a `Stop` no daemon heard) left the message waiting while the
session sat at its prompt, where no `Stop` comes — and every message sent
after it queued behind it. Two backstops, the one-per-turn rule unchanged:

- **The next send takes it in.** A message sent to a session at its prompt
  while older ones still wait types the oldest in at once and queues behind
  it.
- **A sweep every 30 s** types the oldest waiting message into each session
  Caprock runs that sits at its prompt by its hooks, as a turn's end would. A
  session no hook has come from yet is left to its `SessionStart` and the
  20 s rule above.

## ADR-054 — The permission mode changes in a running session: Shift+Tab typed in, or the same conversation restarted in the new mode

**Date:** 2026-10-11 · **Status:** accepted (owner asked for it, translated:
"I need to be able to change the approval scheme — ask, bypass and so on —
in an already running session; this is very, very important")

**Context.** The mode was chosen once, at the start, and the only way to
change it was the terminal. What Claude Code allows was read from 2.1.296
itself — `claude --help` and the bundled source — not from memory:

- Shift+Tab (`chat:cycleMode`, sent as `ESC [ Z`; `meta+m` only on
  Windows under a Node runtime outside 22.17–22.x and 24.2+; the native
  build takes Shift+Tab) cycles a live session: default →
  acceptEdits → plan → bypassPermissions → auto → default. Bypass is in the
  cycle only when the process was started with
  `--dangerously-skip-permissions`, `--allow-dangerously-skip-permissions`
  or `--permission-mode bypassPermissions` (`isBypassPermissionsModeAvailable`);
  auto only when the account's auto-mode gate is open. Setting bypass in a
  process without it is refused: "the session was not launched with
  --dangerously-skip-permissions".
- The footer names the mode: `⏸ manual mode on` (the default is titled
  *Manual* in 2.1.29x), `⏸ plan mode on`, `⏵⏵ accept edits on`,
  `⏵⏵ bypass permissions on`, `⏵⏵ auto mode on`, `⏵⏵ don't ask on`.
- Every hook payload carries `permission_mode`, but no hook fires when the
  mode changes, so only the screen confirms a switch.
- `--allow-dangerously-skip-permissions` shows the one-time bypass warning
  at start exactly as `--dangerously-skip-permissions` does, unless
  `skipDangerousModePermissionPrompt` is already set.

**Decision.**

- **A chip says the mode** in the session header and the agent cockpit: the
  footer read now, else the newest hook or Caprock's own switch, else the
  command line. For a session Caprock did not start it is read-only and its
  tooltip says Shift+Tab in that terminal (rule 7). Other agents show none.
- **Switching in the session is typing Shift+Tab**, one press at a time,
  reading the footer after each, until it shows the mode asked for. It stops
  when a press changes nothing (Shift+Tab rebound, a footer hidden) or the
  cycle comes round without the mode (auto on an account without it), and
  says where the session was left. Never while a permission prompt or a
  question is on the screen, and never mid-turn on a way that passes through
  bypass.
- **A mode the process cannot reach is "Restart in …"**: confirmed first,
  only with the agent at its prompt, the process is stopped and the same
  conversation resumed under its own id with the new flag, the model it had
  and the size of its terminal. The terminal keeps the tab: its exit frame
  says `restart` and it reconnects to the new process. A restart into
  bypass asks for the ADR-041 consent like any bypass start.
- **New Claude Code sessions get `--allow-dangerously-skip-permissions`
  where the bypass warning was already accepted**, in the settings the
  session reads (a subscription's own, ADR-048), so bypass is a Shift+Tab
  away without a restart. Without the consent the flag is not added: it
  would open the session on the warning whose default is *No, exit*, which
  is what ADR-041 exists to prevent. Consent is never written for the user.

**Rejected.**

- **Always adding the allow flag.** A new user would meet Claude Code's
  warning on every start; silently writing the consent to avoid it is the
  path ADR-041 rejected.
- **Counting presses from a table instead of reading the footer.** Whether
  auto is in the cycle depends on the account, and a user can rebind the
  key; a count would land in a mode nobody chose and report success.
- **Setting the mode through a hook's `setMode` permission update.** It
  answers a permission request, so it exists only while one is open — the
  moment the switcher refuses to act.
- **Restarting mid-turn.** It cuts off the work in flight; the menu waits for
  the turn to end instead.

## ADR-055 — Multi-repo projects: a folder of repositories is one project, its members named, its agents given each other repository

**Date:** 2026-10-12 · **Status:** accepted (owner asked for it, translated:
"It must be easy to create new projects or open projects — both monorepo and
several repos. This is very important and must be done carefully.")

**Context.** A project was one git repository (a monorepo already got its
per-directory cost) or one plain folder. A person whose work is `~/work/api`,
`~/work/web` and `~/work/infra` had three rows, three costs to add up, and
agents that could reach only the repository they started in. Adding
`~/work` itself listed a folder with no git state and no split.

What the agents allow was read from their own `--help`, not from memory:

- Claude Code 2.1.296: `--add-dir <directories...>`, "Additional directories
  to allow tool access to". It is **variadic**: its option parser (commander,
  read in the binary) keeps taking words after `--add-dir a` until the next
  option, so a first message passed as the positional prompt after it became
  a directory. `--add-dir=a` takes exactly one value. Caprock already passed
  its paste and chat folders as `--add-dir a`; a start with a first message
  and no project instructions lost the message to that.
- codex-cli 0.161.0: `--add-dir <DIR>`, "Additional directories that should
  be writable alongside the primary workspace", one per flag.
- Gemini CLI: `--include-directories`, an array option.
- OpenCode and Grok Build: no such flag.

**Decision.**

- **Adding a folder that holds two or more repositories asks once** —
  two levels deep at most, never inside a repository, hidden folders and
  dependency trees (`node_modules`, `vendor`, …) skipped, the walk capped:
  *One project of N repositories* (the default) or *N separate projects*,
  each repository a checkbox. A folder inside one repository asks nothing.
- **A multi-repo project is the folder plus named members**
  (`project_repos`, migration 0050). A repository is a member of one
  project; a repository listed on its own is folded in (unlisted, its
  sessions now count here). A member's sessions never list it again.
- **Attribution is by containment, the closest match winning**: a
  session's repository root (else its cwd) goes to the longest project root
  or member that holds it, a member winning a tie. The project's sessions and
  today's spend sum its members and the folder; each member has its own
  share. Monorepos are unchanged.
- **Agents start in the folder** and so already reach every member below
  it. One started inside a member (or in a worktree, or with a member outside
  the folder) gets each other member: `--add-dir=<repo>` for Claude Code,
  `--add-dir <repo>` for Codex, `--include-directories=<repo>` for Gemini.
  OpenCode and Grok start without them. Every `--add-dir` is now written in
  the `=` form, which also fixes the swallowed first message.
- **Git per member, never watched.** A member's `git status` runs once on
  add, edit and daemon start, after an agent edits in it (2 s debounce), and
  when the project page asks (at most every 30 s). No fsnotify tree per
  member and no timer; `GET /v1/projects`, polled every minute by the app,
  never runs git for members. Open pull requests per member are read only
  when the project page opens (`GET /v1/projects/{id}/repos`), one
  conditional GET per repository, kept 60 s.
- **Editing**: rename; tick or untick members; *Rescan* the folder for new
  repositories; merge repository projects in; split into one project per
  member (an absorbed project comes back with its old name and settings).
  Nothing deletes a file. Scan, split and merge are the machine's; a paired
  controller may add or edit members under home.

**Not chosen.**

- **A chosen primary repository to start agents in.** Starting in the
  folder reaches every member without a flag; a primary is a later choice
  if the folder proves wrong for someone.
- **Watching every member like a repository project.** A folder of twelve
  repositories would be twelve more fsnotify trees for state that matters
  when someone looks.
- **A new project kind.** The table's `kind` CHECK would need a rebuild;
  members are a property of a folder project, and an empty member list makes
  it an ordinary one again.
- **Merging projects that share only the home folder.** An agent started in
  home reaches everything; the merge is refused with the reason.

## ADR-056 — The phone home and the Inbox: a home-screen web app that starts chats and saves, and a controller phone may write the Inbox

**Date:** 2026-10-13 · **Status:** accepted (owner picked the layout)

**Context.** The owner (translated): "I really miss a Caprock app on the
phone with quick access — to start new chats, save stuff, and so on." The
phone already had chat, start work and pairing (Phone v2 Phase A), but it
opened on the desktop's Now screen, starting a chat was three screens deep,
and there was nowhere to put a thought for later. A native app is P2 (F22)
and needs store approval.

**Decision.**

- **The web app becomes the phone app.** At phone width `#/` is the phone
  home (04-ui.md § The phone home): what waits on you, Continue, Saved, and
  a field docked at the bottom with **Save** and **Start chat**. The full
  Now screen is `#/now`. Two layouts were drawn at 390×844; the owner chose
  the docked one over tiles at the top.
- **The Inbox is its own table** (migration 0053, 03-contracts.md § Inbox),
  not saved prompts: a saved prompt has a name and is changed only on the
  machine (ADR-051), while an Inbox item is unnamed, may carry photos, and
  is written from the phone.
- **A controller may save to and delete from the Inbox** (`POST
  /v1/inbox`, `DELETE /v1/inbox/{id}` join `controllerRoutes`); a viewer
  reads it. Saving types nothing into any session — a chat starts from an
  item only when the user starts one — so it is less than what a controller
  may already do (start a session with a first message).
- **Files are the daemon's.** Photos are written through the paste path's
  checks into `<data_dir>/inbox`, kept until their item is deleted, and
  served back as images only, so a saved HTML file never runs as the
  dashboard.
- **Shortcuts and Share are declared, not promised.** `manifest.json` names
  New chat and Save shortcuts and a GET share target; they work only in an
  installed web app on an `https` origin, which Caprock does not serve yet
  (OQ-12), and the user docs say they do nothing today.

**Amended 2026-12-10 (owner).** The field has left the phone home (it had
moved into the folded Chats section on 2026-10-19). Translated: "when
opening a new chat there are duplicate New chat buttons, and the input
field is tiny and awkward … choosing the model before starting is not
necessary if it can be chosen once the chat screen is open". *New chat*
opens a screen of its own, `#/chats/new`, with the model chip in its bar
and the chat's composer, whose **+** holds *Save to Inbox*; *New session*
beside it opens *Start in a project*; the home's Chats lists only the
running chats, with *Earlier* to the rest (04-ui.md § The phone home, §
Chats).

**Amended 2026-12-16 (owner).** Translated: "On my phone I can't start an
agent session, only a chat — that's very, very bad; I barely use chats.
Let the choices there be fewer and simpler, but this must be done." The
small *Session* pill and its *Start in a project* sheet, whose button read
*Start chat in …*, read as one more way to start a chat. The home now has
one full-width **New agent** button above Chats; its sheet asks the
computer (only with two or more paired), the project (searchable), Claude
Code or Codex and an optional first message, keeps folders, sign-ins and
subagents under one *More*, starts with the computer's own defaults, and
opens the new session on the phone. A phone that may only watch sees it
off with one line saying where control is granted. Same API as before
(`POST /v1/agents`, a controller's under home, ADR-034); New chat is
unchanged (04-ui.md § The phone home, *New agent*).

**Not chosen.**

- **A native app now.** Store review and signing for both platforms, for
  what the web app does once on the home screen.
- **Reusing saved prompts.** It would have opened a machine-only table to
  phone writes and forced a name onto a note.
- **A service worker for the share target's POST.** No service worker can
  register on an `http://` origin, and figures must never be served stale
  (04-ui.md § From a phone).

## ADR-057 — Caprock Mail: an IMAP client inside the daemon, off until the user adds an account

**Date:** 2026-10-13 · **Status:** accepted

**Context.** The owner asked for a mail client to replace Apple Mail as an
experiment: one inbox for every account, fast, local, with AI from a model on
the machine. The alternatives each lack one of those — Gmail's web client
dislikes foreign accounts, Thunderbird is slow, Apple Mail is neither fast nor
searchable. Caprock already has the pieces: a loopback daemon, SQLite, a
dashboard and a desktop app on three OSes.

**Decision.**

- **Inside the daemon, beside it in storage.** `internal/mail` is a separate
  package tree with its own database, `mail.db` in the data directory, so mail
  never shares a migration chain, a vacuum or a lock with the event store.
  It is served under `/v1/mail/*` behind the same pairing gate and CSRF guard
  as every other route, and drawn by a lazily loaded screen at `#/mail`.
- **Off until used (ADR-047).** Before the first account nothing is opened:
  no database file, no goroutine, no connection; `GET /v1/mail/state` answers
  from nothing. Adding an account is the switch, removing the last one ends
  the traffic. Once on, Caprock talks only to the IMAP and SMTP servers the
  user typed in, and — only when AI is turned on in Mail's settings and the
  user runs an AI action — to the AI provider chosen there (amended
  2026-10-15, below) — and, for an account signed in with Google or
  Microsoft, to that provider (below) — and, on the user's confirmed
  click on *Unsubscribe*, to the one address the message's own
  List-Unsubscribe header names (amended 2026-11-29, below). Nothing is
  sent to Caprock. The add-account form says so.
- **Passwords in the OS keychain**, a 0600 file only where there is none
  (Linux without a Secret Service). iCloud has no OAuth for mail, so an
  app-specific password stays the only way there; any IMAP host takes a
  password.
- **Sign in with Google or Microsoft** (added 2026-10-14). The installed-app
  OAuth flow (RFC 8252): authorization code with PKCE (S256) in the user's
  browser, redirected back to the daemon's own loopback port. What is sent
  where, all only after the user clicks the button: the browser goes to
  accounts.google.com or login.microsoftonline.com and the user approves
  there; the daemon then sends the authorization code and the PKCE verifier
  (with the client ID, and for Google the desktop client's non-confidential
  "secret") to that provider's token endpoint — oauth2.googleapis.com or
  login.microsoftonline.com — and from then on the refresh token to the same
  endpoint for a new access token, about hourly while Mail syncs. The access
  token goes only to the provider's own IMAP and SMTP servers (imap.gmail.com
  and smtp.gmail.com; outlook.office365.com and smtp.office365.com) inside
  SASL XOAUTH2. The refresh token lives where passwords live — the OS
  keychain item of the account — and the access token only in memory. The
  scopes are mail only (`https://mail.google.com/`; Microsoft's
  `IMAP.AccessAsUser.All` and `SMTP.Send`, `offline_access`) plus `openid
  email` for the address. Revoking: remove the account in Mail (deletes the
  token here), and at the provider — Google at myaccount.google.com/permissions,
  a personal Microsoft account at account.live.com/consent/Manage, a work
  account at myapps.microsoft.com or by its Entra admin. Since 2026-10-18
  removing a Google account also sends its refresh token to Google's
  revocation endpoint (oauth2.googleapis.com/revoke, RFC 7009) — the one more
  call, to the provider the user chose, and on the user's own click — so the
  grant ends there too; at Google that is the whole grant, so another install
  of the same build signed in to that account must sign in again. Microsoft
  offers apps no revocation endpoint (only Graph's revokeSignInSessions,
  which would sign the user out of every app), so nothing is sent and the
  confirmation names the page above. The client IDs are
  the Caprock owner's app registrations, compiled in or given by environment
  ([docs/mail-oauth.md](../docs/mail-oauth.md)); without one the button is not
  offered and nothing else changes. The callback is the one `/v1` route the
  CSRF guard admits as a cross-site GET, on a loopback Host only, with the
  single-use state as its protection.
- **Import, not retype.** On first use Mail offers the accounts the user
  already has in another client. `GET /v1/mail/import` reads only that
  client's own local files under the user's home and opens nothing else.
  Thunderbird is read in full: servers from `prefs.js`, passwords decrypted in
  pure Go from `logins.json` + `key4.db` (NSS: PBKDF2-SHA256 + AES-256-CBC key
  wrap, then a 3DES or AES login blob — no cgo, no NSS library); a profile with
  a primary password imports settings only. Apple Mail is read from
  `~/Library/Accounts/Accounts4.sqlite` (the keyed-archiver property store) for
  server settings only — its passwords live in the login keychain under items
  that cannot be matched to an account, so the user types the password once;
  and because that path is TCC-protected, without Full Disk Access the answer
  is `needs_permission: "full_disk_access"` with how to grant it. Nothing read
  for import ever leaves the machine and no password is ever put in an HTTP
  answer (rule 4): on `POST /v1/mail/import` the sources are re-read so the
  decrypted password goes straight to the user's own IMAP/SMTP server and
  nowhere else. *Import everything* (amended 2026-10-14, owner request)
  lists every account found once, merged by address across the apps,
  Apple's Internet Accounts (Google, iCloud, Exchange) included, and walks
  the ticked ones one at a time through the single step each still needs:
  nothing for a saved password, the browser sign-in for Google and
  Microsoft (an app password when the build has no client ID), an
  app-specific password for iCloud, the server's password otherwise. A
  source it cannot read is not shown at all, and each shown source says
  when its profile was last used. Apple Mail without Full Disk Access is
  the exception (amended 2026-10-22): hidden, the owner's iCloud account in
  Apple Mail was simply missing with no reason given, because the launchd
  daemon is its own responsible process, has no Full Disk Access, and macOS
  never prompts for it. It now says *Caprock can't read Apple Mail's account
  list* with a button that opens the Full Disk Access pane and shows the
  daemon's file in Finder, and offers iCloud's app-password form in its
  place.
  Outlook for Mac is not read: its profile is
  in another app's group container, behind an OS prompt Caprock does not
  raise, and its accounts are mostly Microsoft 365, which sign-in covers.
- **Headers are read whole.** The list is built from `BODY.PEEK[HEADER]`,
  parsed locally, never from ENVELOPE or `HEADER.FIELDS`: iCloud has sent
  ENVELOPEs with unescaped quotes in the Message-ID (one bad answer fails
  the whole FETCH, and clients stop syncing) and has answered HEADER.FIELDS
  with another message's lines. A batch whose answer cannot be read is split
  until the one message is found, which is stored without its body structure;
  a folder never stops on one message.
- **Sync shape.** The newest 500 messages per folder first, older history in
  steps of 500 per full pass up to 20,000; text parts fetched by IMAP part
  path, attachments only on demand; IMAP IDLE on INBOX for new mail, a poll
  where the server has none; "All Mail"-style virtual folders are not synced.
- **HTML mail never acts.** Scripts, frames, refreshes and event handlers are
  stripped, and the body renders in a sandboxed iframe under a CSP with no
  script and no network; remote images (tracking pixels) load only when the
  user allows them.
- **A local junk filter, on by default** (amended 2026-10-15; the owner,
  translated: "there's a lot of spam in my inbox — every mail client filters
  this"). Many IMAP hosts leave junk in INBOX and the user's previous client
  hid it locally. `internal/mail/spam` does the same with no AI and no
  network: the receiving server's own verdict and its SPF/DKIM/DMARC results
  from the header, a few cheap rules, and a naive-Bayes classifier in
  `mail.db` taught by the Junk folder and the user's Spam / Not spam. It is
  global rather than per account — one person's idea of junk does not
  change with the address it reached, and a newly added account starts
  with what the others taught. The verdict only hides inbox mail; nothing
  is moved or deleted on the server unless the user presses Spam, and
  anyone the user wrote to or vouched for is never junk. AI triage, when
  turned on, builds on it rather than replacing it. Details in
  [03-contracts.md](03-contracts.md) § Mail.
- **The screen polls a change counter** every 4 s while it is open and the
  page is visible, rather than adding frames to the live socket.
- **Offered once.** A *Mail* item marked *new* sits last in the dashboard's
  screen row (not in the app's project sidebar), and one banner offers it
  through the nudge system after two days of use, only while no account
  exists; opening Mail or dismissing it answers it. (Superseded 2026-12-10,
  below: neither is shown any more.)

- **AI through the provider the user picks** (amended 2026-10-15; the
  owner, translated: "Why only Ollama — just let the user authorise any
  subscription they want, like Caprock does now"). Until then the
  assistant spoke only to an OpenAI-compatible server on the machine. Now
  *Summarise* and *Draft reply* go to one provider chosen in Mail's
  settings: the user's own logged-in coding CLI — Claude Code, Codex or
  Gemini CLI, run headless with no tool, no hooks, no session file and the
  thread on stdin (the Second Brain pattern of ADR-063) — an API with the
  user's key (Anthropic's Messages API; OpenAI, OpenRouter or DeepSeek
  through the OpenAI-compatible API), or the local server as before.
  *Automatic*, the default, takes the first of claude → codex → gemini →
  local that this computer has, so with `claude` installed nothing needs
  setting up beyond turning AI on. What is sent where: the last eight
  messages of the thread (sender, date, subject, text), the user's
  instruction for a draft, and the account's name, to that CLI's vendor
  through the CLI's own login (Anthropic, OpenAI, Google), or to
  api.anthropic.com, api.openai.com, openrouter.ai (which passes it to the
  model's vendor), api.deepseek.com or the local address — only when the
  user clicks an AI action, never in the background. The settings panel
  states the destination for the chosen provider under the picker. Keys
  go through `internal/secret` (the macOS login keychain, else a 0600 file
  in the data directory), never `mail.db`, `config.json` or a log, and no
  route returns one. Mail content is fenced as data between nonce lines
  the instructions name, and no CLI is given a tool, so a message cannot
  make the model act. Turning AI off, or picking the local server, stops
  it; a key is removed from the same panel.

- **AI triage in the background, while AI is on** (amended 2026-10-15; the
  owner, translated: "there is no proper spam filtering, my inbox is a
  mess … I want the AI connected right away and have it sort my mail").
  This replaces "never in the background" above for one purpose: with AI
  on, the daemon sorts inbox conversations into important, updates,
  newsletter and spam with a one-line summary, the newest 200 once and new
  mail after each sync, 8 conversations per call. What is sent: for each
  conversation its newest three messages — sender, date, subject and up to
  600 characters of stored text — to the same provider and only that one,
  fenced as data the same way; nothing is fetched from the server for it.
  The turn-on line above the inbox and the settings paragraph say so before
  it starts. The answer is untrusted (validated against the four
  categories, clipped to one line) and only labels: nothing is moved or
  deleted on the server — spam goes to Junk only on the user's `!`, and
  *Not spam* is remembered per conversation and per sender. Failures pause
  it silently with a growing wait; turning AI off stops it. Results live in
  `mail.db` (`triage`, `triage_senders`). The local junk filter (the
  amendment above) is the always-on base: its flag and this sorter's spam
  label are one Spam — one list, one count, one *Not spam* that clears
  both and teaches both — and a conversation the filter caught is never
  sent to the AI, which saves calls and keeps obvious junk away from any
  provider. This sorter adds no header heuristics of its own. The language summaries are written in is a setting (`ai_language`,
  a fixed set).

- **Unsubscribe, the way every mail client offers it** (amended
  2026-11-29; the owner, translated: "Caprock Mail has no handy unsubscribe
  link in the letter; everyone else has one"). A message whose header has
  `List-Unsubscribe` (RFC 2369) shows *Unsubscribe* under the subject and in
  the toolbar (`l`); spam does not, since a click there only proves the
  address is read. The ways, in order: with `List-Unsubscribe-Post:
  List-Unsubscribe=One-Click` and an https URL (RFC 8058) the daemon sends
  one POST of `List-Unsubscribe=One-Click` to that URL — no cookies, no
  credentials, no redirect followed, never to a loopback, private,
  link-local or CGNAT address; else a `mailto:` target becomes the
  unsubscribe mail it asks for, shown in full with its recipient and the
  account it goes from, sent over that account's SMTP like any mail the
  user writes (filed in Sent, its address not made a contact); else the
  https page opens in the user's browser and nothing is sent from Caprock.
  Each needs the user's click and, for the first two, a confirmation in the
  page that names the host or shows the message; nothing is ever sent
  automatically, and the target is always the stored header's, never one a
  request supplies. Rule 4: this is the user's own mail action, like a
  reply or a link clicked in a letter, to the address the sender put in
  the letter for exactly this — so it extends this ADR's list of
  destinations, not CLAUDE.md rule 4's (Mail itself is the integration the
  user turned on). Afterwards the screen offers to archive that sender's
  other inbox mail, one click, nothing moved without it. In the sample
  mailboxes the POST is not sent.

- **A separate app on the same local backend** (amended 2026-12-10; owner,
  2026-12-10, after a first-time user's review: Mail out of Caprock's
  window entirely, kept as an application of its own, with a direct link
  between the two). Caprock's window no longer shows Mail: no dashboard nav
  item, sidebar footer row, Mail tab, palette entry, ⇧⌘M, or *New: Caprock
  Mail* strip; a workspace stored with the Mail tab restores without it.
  Mail is the page `/?mail=1` on the same daemon, which the Caprock Mail
  preview (`app/mail-mac`) and the desktop app's *Caprock Mail* window
  (`open_mail_window`) load; `#/mail` draws the same page alone, or in the
  app layout opens it outside and goes back. The link between the two:
  Settings → *Caprock Mail* → *Open Caprock Mail* (the preview app, else
  the app's Mail window, else a browser window), and the morning summary's
  *Open mail* (ADR-092), unchanged. Mail itself links to nothing in
  Caprock. Nothing moves: `internal/mail`, `/v1/mail/*`, `mail.db`, the
  keychain items, the AI triage, the morning summary's digest and every
  rule above stay as they are, so a user's accounts and mail are untouched.
  **For now** Mail stays in this repository and this binary. A full split
  into its own repository is a later step, and needs: a daemon of its own
  on its own loopback port and `runtime.json`, with `internal/mail` as its
  only package tree; its own pairing gate and CSRF guard (or a token
  Caprock's daemon hands it), and the OAuth redirect moved to that port in
  both providers' registrations; its own release pipeline — signing,
  notarization, the updater feed, Homebrew and the three-OS CI matrix;
  a one-time import of the existing `mail.db` from Caprock's data
  directory, and of the account passwords, OAuth refresh tokens and AI
  provider keys from Caprock's keychain service (or the 0600 secret file)
  into its own; and the morning summary reading Mail's digest across that
  boundary, or dropping its mail section.
- **Adding an account is an address and a password.** Server settings come
  from a table of about 40 consumer and hosting services, each entry citing
  the provider's own settings page (QQ Mail, NetEase, Naver and Spectrum are
  left out until one can be read); then the domain's MX against that table;
  then RFC 6186 SRV records; then the domain's own autoconfig file; then the
  `imap.` / `smtp.` convention. Discovery asks only the user's own domain,
  never Mozilla's ISPDB or any other directory, so an address goes nowhere
  but where its mail already lives (rule 4).

**Consequences.** One more outbound path exists, to destinations the user
chose (the mail servers, the AI provider while AI is on, and a list's own
unsubscribe address on the user's click); the binary
grows by the IMAP, SMTP and MIME libraries. Not built:
server-side drafts, notifications, rules, mail on a paired phone
(attachments and the iframe's images need the device token, which plain URLs
do not carry).
## ADR-058 — A phone reaches the machine from anywhere, through a relay that carries only ciphertext

**Date:** 2026-10-13 · **Status:** accepted (owner, translated: "I want someone
without an App Store app to use Caprock running on their machine, local or
remote — a laptop or a Mac mini for agents — reliably, through a relay over the
internet, for when I'm out walking the dog. Make it mobile first."). Amends
[ADR-029](#adr-029--a-second-device-gets-in-over-the-lan-with-a-code-or-not-at-all),
which ruled out "a relay of ours", and rule 4 in `CLAUDE.md`.

**Context.** A phone could reach the daemon only on the same Wi-Fi or over
Tailscale, which needs an app from the App Store on the phone — the thing the
owner is avoiding until Apple approves the developer account. A machine at
home sits behind a router, often behind carrier NAT too, and accepts no
connection from the internet. The only route that works behind any router is
two outbound connections meeting at a public address.

**Decision.**

- **Off by default, on by a decision on the machine** (Settings → Phone →
  *From anywhere*, or `caprock remote on`), and **remembered**: unlike the LAN
  listener, the machine this is for is the one nobody sits at. It cannot be
  turned on, or the relay changed, from a phone.
- **The daemon dials out** to the relay (`wss://relay.caprock.dev` by default,
  any relay by `--relay`) at `/v1/host/<id>`; the id is its Ed25519 public key,
  and it proves it with a signature over the relay's nonce. No inbound port, no
  account, no database on the relay.
- **The phone dials the same relay** at `/v1/c/<id>`, and the relay splices
  the two, one Durable Object per machine on Cloudflare (`relay/`), or
  `internal/remote/relaysrv` (`caprock remote relay`) for a relay of one's own.
- **End to end: Noise_NK_25519_AESGCM_SHA256.** The QR carries the machine's
  static X25519 key; the phone runs NK against it, so a relay — ours or
  anyone's — forwards bytes it cannot read or alter, and a reply from anything
  but that machine fails the handshake. Go side `internal/remote/noise.go`,
  phone side `ui/src/remote/noise.ts`, held to the same bytes by
  `testdata/remote/noise-vector.json`.
- **Inside the channel, the phone's dashboard runs unchanged.** Its `fetch()`
  and `WebSocket` for `/v1/…` become streams (`internal/remote/proto.go`), and
  the daemon replays each onto its own loopback marked `Via: 1.1
  caprock-remote` — so the gate treats it as a paired device: the same pairing
  code, device token, viewer and controller roles and revocation as on the LAN,
  not a second set. Browser headers (Origin, Sec-Fetch-*, cookies) are dropped
  inside the channel; paths that could leave loopback are refused.
- **The phone's page is static**, built with `vite build --mode remote` and
  served over https (`m.caprock.dev` by default, any by `--app`). It keeps
  several machines, one at a time, each with its relay, pinned key and token.
  https gives what a plain LAN address could not: an installable app on
  Android, and later Web Push.

**What the relay sees.** Which machine id a phone connects to, when, from which
IP address, and how many bytes pass. Not a session, a token, a command or a
figure.

**Consequences.**

- Rule 4 now reads "nothing readable is ever sent to Caprock": the relay is a
  Caprock service, carries ciphertext only, and is optional.
- The phone's page is code we serve; whoever controls it could read what the
  phone shows. It is the same trust as any web app, stated here, and the page
  can be self-hosted (`--app`).
- The free plan's limits on Durable Object requests are an open question for
  many users (`.ai/12-risks.md`); `caprock remote relay` is the way out.

**Rules out:** relaying plaintext or terminating TLS for the user; an account
on the relay; turning remote access on from a phone; storing anything on the
relay.

*Amended 2026-10-14 — the one way in.* The owner's Android phone was paired
at 15:11 while only the network listener was on
(`http://10.100.102.7:4173`); *From anywhere* went on at 15:12. The phone
kept the Wi-Fi link, reached nothing on mobile data, and nothing said why
(translated): "the phone opens a link with IP 10.100 on the local network, no
online, no internet… maybe I didn't finish setting it up — there are
different settings for remote vs your own Wi-Fi." His decision (translated):
"I'd remove every option except the normal online one — who cares about
working only inside your own Wi-Fi; everyone wants to work online."

- **The pairing panel offers the relay alone.** No Wi-Fi / Tailscale switch,
  no Wi-Fi step, no *Keep on after Caprock restarts* box. **Show a code** on
  the machine turns access from anywhere on when it is off, and a line under
  the button says so: pressing it is the decision on the machine this ADR
  requires, and it is remembered as before. A click that only arrives at the
  section (the sidebar's *phone*, the palette) shows a code only when the
  relay is already on — it never turns it on.
- **The network listener stays, off the screen.** `caprock up --lan` and
  `caprock pair` (which draws the listener's QR while the relay is off) keep
  it for a machine without internet. Ripping it out would cost the
  no-internet case, the Tailscale path and ADR-029/ADR-060's tested gate for
  nothing the owner asked; hiding it costs one footer line — while it is on,
  Settings shows its address with **Turn off**. A build without the relay
  still pairs over it.
- **Each device says how it reaches the machine.** The gate records `via`
  per device — `relay` (a request on loopback carrying `Via: 1.1
  caprock-remote`), `tailscale` (from 100.64/10) or `lan` — in
  `devices.json`, saved when it changes. It is a label, never an
  authorisation. Settings shows *anywhere*, *anywhere with Tailscale* or
  *Wi-Fi link*; a Wi-Fi link gets one line with **Show the code**, the relay
  QR the phone pairs with once more. `GET /v1/pair/me` answers `via` and
  `anywhere`, and a phone on the Wi-Fi link shows a strip naming the app and
  the path to the code.

*Amended 2026-10-14 — a phone that never waits silently.* The same evening
the owner's phone sat on *Connecting…* with nothing after it (translated:
"On the phone I now have 'Connecting' and nothing … apparently some
duplication with installing Caprock"). A computer that went to sleep left its
relay connection open on paper; the relay spliced the phone to it and the
handshake went nowhere, and the phone had no deadline. Separately, Chrome
reinstalled the app from its own prompt in a browser tab.

- **The relay drops a machine unheard for 75 s** (three missed pings): a
  phone arriving or sending is told 4404 at once. No new state on the relay;
  the hosted one reads the runtime's ping timestamp.
- **The phone gives up an attempt after 10 s and says why**, checks the
  machine itself, not only the relay, while connected, retries on its own
  with backoff, and names the problem after 5 s with **Retry** and **Pair
  again** (`.ai/04-ui.md` § From anywhere; Pair again only for a refused
  pairing since 2026-10-21, below).
- **Installing is the page's button, once.** Chrome's automatic prompt is
  held for an **Install the Caprock app** button that exists only while
  Chrome says the app is not installed. The manifest `id` stays `/`, so a
  new build is the same app. Existing pairings are untouched.

*Amended 2026-10-14, later — a paired phone stays paired.* Right after the
page and the relay were redeployed, the owner's phone told him to pair again
(translated: "my connection to Caprock dropped and it asks me to go to
Caprock settings again. It has to never drop — hold firm and for a long
time"); his computer still listed it as a controller. Three faults,
reproduced on a stand with a v0.117.0 daemon, the local relay and the page:

- **A phone hanging up mid-answer took the machine off the relay.** The
  daemon wrote each frame with the phone's context, and the WebSocket
  library closes the whole connection when a write's context ends part-way:
  every other phone dropped with it. Writes are now bounded by the relay
  connection's own context; a phone that has gone sends nothing more
  (`internal/remote/host.go`, the same in `relaysrv`).
- **The hosted relay reused a phone's number at once.** It gave a new phone
  the lowest free number, while frames for the phone that had just left
  were still on their way from the machine; the newcomer read one as its
  handshake reply. It now draws a random unused 32-bit number — no storage,
  survives hibernation. `relaysrv` already counted up.
- **The page believed one bad answer.** A message that did not finish the
  handshake was `wrong-machine`, and one 401 anywhere was `removed`, both
  for good. Now a stray message is skipped while the real reply comes;
  `wrong-machine` is three refused handshakes in a row; `removed` is
  `GET /v1/pair/me` saying 401 on two separate connections. Behind either
  screen the page checks once a minute and recovers by itself.

**No new daemon answer for "revoked".** Telling a revoked token from an
unknown one would need the daemon to keep revoked tokens (or their hashes),
new state in `devices.json`, and would still not help a phone talking to
v0.117.0. The confirmation above reads only what every daemon already says,
and lanauth's one 401 for both stays. The page needs nothing new from the
daemon at all: an older daemon answers a newer page's new routes 403 or
404, never 401 (`TestAPhonesTokenIsOnlyDisownedByA401`, which v0.117.0
passes too).

*Amended 2026-10-15 — a paired phone finds its way back.* Vova, our first
user (translated): "yesterday I opened the phone app, then closed the tab;
in Caprock the device shows as paired; today I want to open the app again
but I don't remember the link — and that's it … But even then I can't work
— the link doesn't load; maybe it's some restrictions, my VPN isn't working
well right now." The phone's token was already kept on the page's origin,
so the plain address reconnects; nothing said so, anywhere.

- **The address is the way back, and it carries nothing.** Settings shows,
  beside every paired device, *Already paired — just open m.caprock.dev on
  that phone*, a QR of that address alone and the Add to Home Screen tip.
  The QR pairs nothing: no code, no machine key, no token.
- **Sent to Telegram only where the owner already sends.** *Send the link
  to my phone* (`POST /v1/pair/send-link`, loopback-only) posts the address
  to the chat of the bot the owner connected (ADR-047), through the same
  path as the alerts, and the button says so. No new destination; a phone
  cannot ask for it.
- **The page says which of three things failed**: it cannot reach the relay
  (its connection, a VPN), the relay has no computer (the computer), or the
  computer removed it (pair again), with a folded *Details* of the last
  error, its close code and the times. A browser with no token says *This
  browser isn't paired* and where to pair, not an error.
- **The page asks the browser to keep its storage** (`storage.persist()`)
  once paired: the token is the pairing.

Not done: a service worker that would show the page's shell when
m.caprock.dev itself cannot be reached. A cached shell that then reaches
nothing says little more than the browser's own error, and a stale shell is
a risk of its own.


*Amended 2026-10-21 — a bad network is not a lost pairing.* The owner
(translated): "When the phone loses network while Caprock is open, I see
'Retry' and 'Pair again'. I don't think 'Pair again' belongs there — the
connection is just bad sometimes … Pair again is a pain: it means pairing
with the computer all over again." The problem screen offered **Pair again**
under every failure, timeouts included.

- **Pair again only on the computer's own answer.** It shows for `removed`
  and `wrong-machine` (both confirmed on separate connections, as above) and
  for nothing else: never for a timeout, a network error, a relay that is
  down or a computer that is asleep.
- **No internet is told apart from the relay.** The browser's `offline`
  hangs the channel up at once; a drop while the browser is offline is
  `no-internet`; and when the relay does not answer, the page's own origin
  is asked (a HEAD for its icon) — if that fails too, it is the phone's
  network, not the relay. Nothing new leaves the phone: the page asks the
  address it was loaded from.
- **Large and calm, with the last screen kept.** A full-width notice names
  the cause, says it reconnects by itself and when the next try is; Retry
  is small. The dashboard stays under it, dimmed and inert, with how old it
  is (`.ai/04-ui.md` § From anywhere, *Why it cannot reach the computer*).

*Amended 2026-12-12 — the hosted relay bounds its wait and says why.* On
2026-12-11, from 14:51 to 14:53 UTC, one machine's Durable Object stopped
answering (Cloudflare's analytics for the Worker): the machine's WebSocket
upgrades reached the Worker and hung 60 to 100 s, ending as
`clientDisconnected` when the daemon gave up, while the object's request
rate for that machine fell from about 800 to about 165 a minute; it
recovered by itself at 14:53:41. No exception was logged in that window,
and the 143 `scriptThrewException` of the week before had no log to say
why, as Workers observability was off.

- **A 5 s deadline.** The Worker waits at most 5 s for the machine's object
  to answer an upgrade (`relay/src/forward.ts`); a healthy one answers in
  milliseconds. After that, or when the object throws, it answers `503`
  with `Retry-After: 1`. 5 s is under the daemon's 8 s dial and the phone's
  10 s attempt, so each hears a reason before giving up on its own. The
  daemon treats it as a failed dial and retries after 1 s, doubling to
  10 s; the phone treats it as a relay it could not open and retries on its
  backoff. Neither reads it as a removed phone or a wrong machine. An
  answer that comes after the deadline has its socket closed (1013), so the
  object holds no socket nobody forwards to. The wait does not make a stuck
  object answer sooner; it turns a minute-long hang into a prompt, logged
  retry.
- **Workers Logs on, per-request lines off.** `relay/wrangler.toml` turns
  on observability with `invocation_logs = false`: the only lines are the
  Worker's own, written on those failures — the event, whether a machine or
  a phone asked, the milliseconds, and for a failure the error's name and
  message with anything shaped like a host id replaced. No line names a
  host id or an address, and none holds a byte of what is carried, which
  is end-to-end ciphertext in any case: the relay still carries only
  ciphertext and keeps nothing of it (rule 4). A self-hosted relay
  inherits the same setting, logging to its own account.
- **The binary is unchanged.** `internal/remote/relaysrv` holds every
  machine in one process, with no object to wait on, and never answers
  `503`.

It takes effect when the hosted relay is deployed (`npx wrangler deploy`
from `relay/`).

## ADR-059 — The doctor lists processes that look abandoned, and stops one only on a direct, confirmed click (rule 7 amended)

**Date:** 2026-10-14 · **Status:** accepted (owner approved, 2026-10-14)

**Context.** The owner asked (2026-10-13, translated): "I'd like to be able
to monitor such orphans, including Claude's orphans. Maybe also an
additional cleanup — an advanced mode." On his Mac were a 7-day-old
`caprock pty-host` from an old Homebrew install, a `caprock up` that another
tool had started from a job's temporary directory hours earlier, leftover
preview holders from agent tests, and, he suspected, `claude` processes and
node MCP servers that outlived their sessions. Caprock already stopped its
own reapable terminal holders on its own; everything else it only named, and
rule 7 ("we never signal or type into a process we did not start") kept it
from offering more — a person had to find each pid and run `kill` by hand.

**Decision.**

- **Monitoring anything is allowed.** Reading the process table — parents,
  start times, terminals, argv, environment — signals nothing. The footprint
  gains `orphans`: other Caprock daemons, terminal holders no Caprock will
  reattach to, any other caprock command whose parent is gone, a `claude`
  whose session ended in Caprock's history or whose parent is gone, an MCP
  server whose parent is gone, and what a Claude Code session started
  (`CLAUDECODE` in its environment) that outlived its parent. Each is listed
  with why. The heuristics are conservative: a process with a controlling
  terminal, in a live session's tree, of another user, younger than two
  minutes or inside a macOS app bundle is never listed. The list is taken on
  demand (the open doctor, `caprock doctor`); the 10-minute sweep keeps a
  count for the status strip; there is no new polling.
- **Signalling a process Caprock did not start is allowed only as a direct,
  per-item, confirmed user action from the doctor** — the panel's Advanced
  mode (off by default, on the machine itself: never from a paired phone)
  with a confirmation, or `caprock doctor --stop <pid>` with a prompt (`--yes`
  skips it). The request names pid and start time; the daemon takes the list
  again and signals only a process that list holds with that start time,
  re-checking the start time before SIGTERM and before SIGKILL five seconds
  later (Windows: TerminateProcess). Only that pid is signalled, never its
  children.
- **Never automatic, never by the orchestrator or an agent, never typing.**
  No sweep, rule, cap or agent stops a process Caprock did not start; nothing
  is ever typed into one. Caprock's own reapable holders keep being stopped on
  their own, as before (§ Resources).

**Rules out:** an automatic cleanup of non-Caprock processes; a "stop all"
without a per-item list the user saw; stopping a process tree; the stop on a
paired device's route list.

**Revisit if:** a listed process turns out to be one a user needed and the
heuristics cannot tell it apart — narrow the heuristics before widening
anything.

**Amended 2026-10-15 (owner: the doctor must say what is wrong in one line
and fix it with one button).** The Advanced checkbox is gone: on the machine
itself the doctor shows **Clean up** and a **Stop** per row by default. Each
opens one confirmation that lists every process it would stop on its own line
with its own checkbox, the safe ones ticked (test copies of Caprock in a
temporary folder or worktree, terminals the daemon reaps itself, ended
claudes, MCP servers, Claude Code leftovers, caprock commands outside an app
bundle) and the rest shown unticked with why. One click on *Stop N* then
stops the ticked ones. This is read as satisfying "a direct, per-item,
confirmed user action": the person sees each item, can untick each, and
nothing is signalled before that click; a stop-all that does not show the
items stays ruled out. Unchanged: never automatic, never from a paired
device, never the orchestrator or an agent, pid and start time re-checked by
a fresh scan. Considered and not done: stopping test copies on their own
after N minutes without a client (a Settings toggle, off by default) — that
is an automatic stop of a process Caprock did not start and needs its own
ADR.

**Amended 2026-10-18 (owner, 2026-10-13, confirmed 2026-10-18, translated:
"I'd like to monitor orphans, including Claude's orphans; maybe also an
advanced mode to clean them").** On his Mac a `/opt/homebrew/bin/caprock
pty-host` from 2026-10-06 was still running twelve days later, from a
Homebrew install he had left for the app; the doctor said it only as a count
of "terminal holders from another install, all still in use", with no row,
no age and no way to stop it there. The decision above already covers
processes Caprock did not start; this amendment widens what is listed and
narrows how a stop signals:

- **More is listed, by the same rule.** Kind `codex` — a Codex CLI judged
  exactly as a `claude` is (parent gone, or its pid the latest ended session
  in Caprock's history, no terminal); `codex app-server`, the Codex desktop
  app's managed daemon, is a service and never listed. Kind
  `caprock_old_holder` — a terminal holder this Caprock still lists but whose
  executable lies outside the answering daemon's install directories: a
  session that outlived a move between installs. Something still runs in it,
  so it is said (a row of its own, never a warning), never stopped on its own
  and never ticked in Clean up; its `why` names the install, its age, whether
  that program file is gone and whether a live session runs in it. With no
  daemon to compare installs with, no holder is judged by its executable.
- **Each item carries what a person needs to decide:** age, CPU, memory, and
  the command line (`cmd`, cut to 160 characters, credentials hidden). The
  strip says *3 orphans*; the doctor says *Orphans: 3 · 410 MB*.
- **Still cheap.** The 10-minute sweep keeps the count; the open doctor's
  10-second asks are answered from a scan up to 30 s old; Check now,
  `caprock doctor` and every stop take one at once.
- **A stop sends one signal, then reports.** SIGTERM, a 5-second wait, and a
  process still there is reported *still running* — nothing more is sent.
  SIGKILL is a second, separate click (**Force stop N**, listing each process
  again) or `caprock doctor --stop <pid> --force`. Previously SIGKILL followed
  SIGTERM on its own after five seconds; a person who chose a polite stop now
  sees that it did not work before anything harsher happens. Windows has only
  TerminateProcess, so its first stop already ends the process.
- **Unchanged:** never automatic, never from a paired device, never the
  orchestrator or an agent; every stop is per item, the item seen and
  confirmable one by one (a *Stop N* lists each on its own line with its own
  checkbox, nothing bulk without that list); pid and start time re-checked by
  a fresh scan before each signal; only the named pid, never its children.

**Amended 2026-10-25 (owner, translated: "a button: clean everything that can
be cleaned and is safe"; "I don't understand how safe ending idle agents is —
I want it fully safe and to understand it").** That day Clean up offered two
*Test copies of Caprock* (626 MB) that were preview daemons of agents still
running and using them. Clean up and the memory popover's *End N idle agents*
become one **Free up memory**, the same component in both places, opening the
same per-item confirmation in two groups — Leftovers and Idle agents — each
line with its own checkbox and size. Safety is tightened, not loosened:

- **A test copy is offered only once what started it is gone.** The daemon
  marks a listed Caprock daemon `hold` while its parent chain runs, while
  `CLAUDE_PID` or `CLAUDE_CODE_SESSION_ID` in its environment names a running
  claude or a live session, while the session its scratchpad path names runs,
  or while a live session works in the repository of the worktree it runs
  from. A held one is never ticked nor counted; its row's Stop still lists it
  with the reason, and Free up memory's stop names `skip_held`, so one held
  between the list and the click is refused.
- **An idle agent is offered only** when Caprock started it, it has been idle
  15 minutes (the popover still calls it idle after 2), nothing but its own
  helpers (MCP servers, `caffeinate`, the agent itself below its launcher)
  runs under it, it is not the tab in front, and it is not the orchestrator
  or a worker; the daemon judges each again at the click and says `why` for
  each it leaves running.
- **Unchanged:** nothing automatic; the confirmation lists every item; a
  session started in the user's own terminal is never offered; row Stop and
  Force stop stay the expert's path.

**Amended 2026-12-28 (owner, on a screenshot).** *Leftover helpers* listed a
web server an agent had started six minutes earlier as left by a finished
session, and Free up memory offered to stop it, while that session was at
work. Helpers and MCP servers were judged by their parent alone, and the
shell an agent starts a server from exits at once. They are now asked what a
test copy is asked, whether the agent named in their environment still runs,
and are not listed while it does. Cleaning up without a click was considered
the same day and not done: the owner chose this fix only.

## ADR-060 — Phone access may stay on across restarts, when the owner ticks it

**Date:** 2026-10-14 · **Status:** accepted

**Context.** The owner (2026-10-14, translated): "Is it normal that we still
have this feeling that there's no connection with the phone such that you can
reach it from different networks?" His panel said *Phone access is off — It
switches off whenever Caprock restarts*, with Tailscale folded under *Then:
…*, and the only paired device was a Mac last seen 41 days earlier. Two
things made the phone feel disconnected: every restart (an update, a reboot)
closed the door until someone at the Mac turned it on again, and the panel did
not say, until a code was on screen, that "anywhere" needs Tailscale on both
devices. ADR-029 made the listener deliberately not a stored setting.

**Decision.**

- **A stored opt-in, `lan_keep_on` in `config.json`, off by default.** When
  true, the daemon turns phone access on at start as `--lan` would. It is set
  only with `POST /v1/pair/lan {on: true, keep: true}` — the checkbox *Keep
  on after Caprock restarts*, offered beside **Turn on** and under the panel
  while access is on — and **turning access off always clears it**: an "off"
  that comes back at the next start is not off. Existing installs keep
  ADR-029's behaviour until someone ticks it.
- **Why that is safe enough.** Only paired devices get in: every `/v1` route
  but `POST /v1/pair` refuses a request without a device token, codes are
  issued only from the machine, are six digits, single-use, five minutes and
  burned after five wrong guesses, and pairing itself is unchanged. What the
  setting keeps open on the network is the pairing page and the dashboard's
  static files on one named address (or two: LAN and Tailscale), never the
  wildcard. The residual risk ADR-029 named — a laptop opened in a coworking
  space still listening — is that a stranger on that Wi-Fi sees the pairing
  page and cannot get past it. A Tailscale address is reachable only from the
  owner's own tailnet.
- **Where the phone works is said first.** `GET /v1/pair/state` reports
  `tailscale: true` when the machine has a Tailscale address now (read from
  the interface list, listened on or not, while access is off too), and the
  panel leads with *Works on this Wi-Fi only* or *Works anywhere (Tailscale)*.
  Without Tailscale it gives the one step (install it on this computer and
  the phone, same account) with the three downloads. The panel polls the
  state every 5 s while visible, so installing Tailscale flips it without a
  restart.
- **Tailscale that appears while access is on is listened on.** `POST
  /v1/pair/lan {on: true}` while already listening now also opens the
  Tailscale listener when one is missing, leaving the first listener alone;
  the panel sends it once when it sees `tailscale` without a Tailscale
  address. The old "turn phone access off and on" is gone.
- **A new code prefers the Tailscale address** when there is one and the
  owner has not picked another: a phone's token is per address, so one paired
  on the Wi-Fi address works on that Wi-Fi only.

**Rules out:** keep-on by default; keep-on surviving Turn off; any relay in
this decision (that is ADR-058's question, not this one's).

**Revisit if:** a paired device is ever let in without a token, or the
unauthenticated surface grows past `POST /v1/pair` and static files — keep-on
would then be keeping that open too.

*Amended 2026-10-14 by ADR-058 (the one way in):* the checkbox, the
*Works on this Wi-Fi only* / *Works anywhere (Tailscale)* card and the
address choice left the panel with the listener itself. `lan_keep_on` is
still read at start, and **Turn off** in the footer (shown while the
listener is on) still clears it.

## ADR-061 — Draft pull requests run no CI; contributors check locally, CI runs once when a PR is ready

**Date:** 2026-10-14 · **Status:** accepted

**Context.** The owner (2026-10-14, translated) asked for a way for anyone to
contribute by handing their own coding agent one prompt, "with conditions that
tests run locally, so contributors don't hammer our CI/CD — CI should only be
hit by the final PR." Every push to a pull request ran the full three-OS matrix
(ci.yml) and the docs gate (docs.yml), and an agent that pushes to see what CI
says can push many times. `make check` already runs everything CI runs except
the OS matrix.

**Decision.**

- **CI skips draft pull requests.** `ci.yml` and `docs.yml` listen to
  `pull_request` types `opened, synchronize, reopened, ready_for_review`, and
  every job carries `if: ${{ !github.event.pull_request.draft }}` (the app
  builds already depend on `changes`, so they skip with it). Marking a PR
  ready runs the full gate once; pushes after that run it again as before.
  Pushes to `master` are unchanged.
- **Contributors iterate as drafts, with `make check` locally.** The flow and
  the prompt for an agent are in `docs/contributing-with-ai.md`, linked from
  the README's top and from CONTRIBUTING.md: fork, read AGENTS.md, CLAUDE.md
  and the `.ai/` index, `make check` (and `make app-test` for `app/`) until
  green, `gh pr create --draft` with the summary pasted, `gh pr ready` last.
- **A non-draft PR runs exactly as before.** The maintainer's own agents open
  ready PRs and get every job on every push; nothing here needs a label or a
  manual trigger. `master` has no required status checks, so a skipped run on
  a draft blocks nothing.
- **Fork runs still need a maintainer's approval.** The repository's setting
  for workflows from forks was `first_time_contributors` on 2026-10-14; the
  recommendation is `all_external_contributors`, so a ready PR from a fork
  costs CI only after a person has looked at it. A repository setting, not
  code: the owner changes it in Settings → Actions.

**Rules out:** a CI run per push while a contributor iterates; a
label-triggered or `workflow_dispatch`-only gate that the maintainer's own PRs
would also have to pass through.

**Revisit if:** drafts start landing un-run (a PR merged while still a draft
would have no CI result — GitHub refuses to merge a draft, so this needs a
manual mistake), or required status checks are turned on for `master`, which
would need the skipped jobs reported as passing.

---

## ADR-062 — Caprock may ask a question, and the user may send the answer to caprock.dev

**Date:** 2026-10-14 · **Status:** accepted (owner, 2026-10-14)

*Amends [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine)
and rule 4's wording.*

**Context.** The owner (2026-10-14, translated): "Caprock is a local
utility; we don't see our users and can't talk to them. So we talk through
banners inside the app and extra pages. Right now I'd like to test an
offer: 'Want to earn money watching ads?' — a short question: how many
hours do you work a day, then roughly what share of that you spend in
Caprock. Or even better — 'want to watch YouTube?', somewhere on the left.
That's the second variant to test. We just collect sign-ups." And later
the same day (translated): "I'd try to sell Second Brain first. Show a
Second Brain banner a couple of times, and it sells just the subscription
(the usual Premium step). It's local. Cloud backups are separate money —
we'll study that too. For now we study demand with super-short forms going
to my Telegram through our bot." Rule 4 said nothing is ever sent to
Caprock, and every outbound call so far is an integration the user switches
on. A survey answer is neither: it is one message the user writes to us.

**Decision.**

- **A user-initiated, disclosed submission to caprock.dev is allowed.** A
  survey card (`OfferStrip.tsx`) sends one answer through `POST /v1/offer`
  to `https://caprock.dev/api/offer`, and only when the user presses
  **Send**. Under the button the card says, word for word, what goes and
  where: *Sends these answers, and your email if you add one, to
  caprock.dev. Nothing else.* The site stores it in KV and posts one line to
  the owner's Telegram through the site's own bot — the answers and whether
  an email came, never the address.
- **What is sent is fixed by the daemon, not the page.** Which offer, the
  one-click answers to its two questions, and the email only when typed —
  not even the version, because the card does not say it. The body is
  rebuilt from per-offer enums in `internal/api/offer.go`, so no identifier,
  install id, path or usage figure can ride along. There is no install id at all: two answers from one
  machine are indistinguishable from two machines.
- **A small list of offers, each with its own copy and show rule**
  (`ui/src/lib/offer.ts`; the copy is the owner's): two surveys —
  *Hugging Face models on this computer* (what first; what machine) for
  every install at most twice on different days, and a pair drawn once per
  install at random, locally, *short ads to earn money* or *YouTube while
  agents work*, asked once.
- **Second Brain is sold, not surveyed** (owner, later the same day,
  translated: "a short banner leading to a modal that explains how it works.
  Then it's simply available in Premium: you buy Premium and you'll have it
  in three days"). A strip and a dialog that says how it works, then the
  usual Premium purchase step. It is a **dated pre-order with a refund
  promise**, worded exactly: *Second Brain comes to Premium on 18 October
  2026. If it doesn't, write to us for a full refund.* A licence holder is
  told *It's included in your Premium — it arrives on 18 October 2026.*
  This is not "coming soon" (rule 11): it names the date and what happens if
  the date is missed. It sends nothing to us (a purchase already notifies
  through the existing Stripe flow, tagged `app-second-brain`), it is tried
  first, at most twice on different days, and it stops on 18 October 2026 or
  as soon as the build sets `SECOND_BRAIN_BUILT`. If the date slips, the
  wording is changed before it, never left standing. *Superseded
  2026-10-14:* Second Brain shipped and was made free (ADR-063, § Free), so
  the sale, its dialog and its pre-order line are gone from the product;
  the `second-brain` id stays only so the answers installs already keep
  stay valid.
- **Dismissing sends nothing.** *Not interested* and × record locally that
  the question was answered, and that card never returns. Nobody who says
  no is counted; the test measures who answers and what they say.
- **Calm, and never stacked**: after two days with sessions, one offer a day
  at most, once the keyboard has been still for 20 s, never while a session
  waits on a permission prompt, never on a paired phone, one banner at a
  time (`lib/nudges.ts`). Wording is a question, not a promise — *We're
  considering…*; never "coming soon" (rule 11's spirit).

**Rules out:** anything automatic — an impression count, a "seen" ping, a
"no" sent home, a retry in the background; a stored identifier of any kind;
reusing this route for anything but a card the user answers.

**Revisit if:** an offer is wanted that sends more than one-click answers
and an optional email, or anyone proposes sending something the user did
not see on the card. Adding an offer of the same shape is a row in the
three schemas, not a new decision.

*Amended 2026-12-04 (#1180, owner-approved design):* one offer keeps the
same shape but not the calm rule — the first-run question `found-via`,
*How did you find Caprock?* Word of mouth is invisible without telemetry,
and asking on day two misses the moment the answer is fresh. It is asked
from the first open, ahead of the setup strip, until answered, and never
at phone width; it has one one-tap question and no email field (the
daemon and the site refuse one), and its card says *Sends this one answer
to caprock.dev. Nothing else.* Send is still the only thing that sends;
Skip and × send nothing and retire it for good. Nothing else of this
decision changes.

*Amended 2026-12-20:* a second card of the one-press shape, `first-size`,
*How many developers on your team run coding agents?* The question for
teams asks two things and has no way to say "only me". This one is asked
once, of someone who sent the first-run question, on a later day, by the
calm rule above, before the team cards, which it replaces for that install.
No email field (the daemon refuses one). For an answer of two or more its
thanks links to the Teams page with `ref=first-size`. Send is still the only
thing that sends.

*Amended 2026-12-20:* the thanks to the question for teams (`team-needs`,
`team-invite`, `team-steady`, `team-spend`) stays until closed and links one
step by the size sent: the free server's install page for 2–5, the Teams page
for more, both with `ref=team-answered`. It closed after four seconds, so a
team the free server covers was told of neither.

## ADR-063 — Second Brain: the sessions' decisions and findings, kept as a graph on this machine; free

**Date:** 2026-10-14 · **Status:** accepted (owner, 2026-10-14)

*Builds the product ADR-062's in-app offer pre-sells.*

**Context.** The owner sells "Second Brain" in Premium with a date on it, 18
October 2026, and described it (translated): "On the left a collapsible block
where my second brain is constantly being built — a knowledge graph. Like in
Hogwarts they pulled memories out with a wand and put them in the Pensieve —
here ideas get put into the graph: everything done, researched, etc." Caprock
already keeps every answer Claude wrote (`/v1/notes`, about 30,000 notes on
the owner's machine); what it lacks is a place where the few worth keeping
are kept as conclusions, linked to each other, rather than found again by
searching prose.

**Decision.**

- **Memories and the entities they hang off.** A node is a memory — an
  *idea*, *decision*, *finding* or *question* — or an entity: a *topic*,
  *person* or *project*. A title is a line (80 characters), a summary a
  paragraph (400). Every memory records where it came from: the session, the
  event (an assistant note), the moment and the project, so it links back to
  the place in the record. An entity exists once per normalised title (lower
  case, spaces collapsed, punctuation at the ends dropped), so "SQLite" and
  "sqlite." are one topic. Edges are *relates*, *follows*, *contradicts* and
  *part_of*, one per pair and kind, weighted (dropping the same link again
  adds to it, capped at 10). Three tables in the daemon's own database
  (migration 0055): `brain_nodes`, `brain_edges`, and `brain_runs`, which
  the automatic extraction records each read in.
- **Dropped in by hand.** *Drop into brain* under any answer on the Memory
  screen, in a session's Notes and in the chat view sends only the answer's
  event id; the daemon reads its text, session, time and project from the
  record. The quick capture (⇧⌘H, Ctrl+Shift+H off macOS, or ⌘K *Add to
  brain…*) takes a line or a paragraph, a kind and topics. The first line
  that says something, without its Markdown, is the title; the passage,
  flattened, is the summary. A memory hangs off its project and its topics
  from the first drop, so the graph clusters without any model.
- **Free, all of it** (owner decision, 2026-10-14, amending the first
  version of this ADR). As built first, twenty memories dropped in by hand
  were free, the twenty-first was refused by the daemon (`402`) and the
  automatic build needed a licence. The owner then said (translated): "I'm
  not Premium myself. Either we try to convert users to Premium, or give it
  free — we offer it, the user uses it, and later we offer to host this
  Second Brain in the cloud for a subscription. Maybe something cooler goes
  into Premium." So Second Brain is free: no cap on the memories kept by
  hand, and the automatic build for everyone who says yes — it runs on the
  user's own `claude`, which costs Caprock nothing. No route in it answers
  `402`, and a licence, present or lapsed, changes nothing in it. The yes
  first (below) is unchanged. Anyone who bought Premium on the pre-order
  (ADR-062) keeps that licence exactly as it is; Premium keeps every other
  feature it had. A paid add-on around the brain, if one is ever built, is
  its own decision; nothing public names one (rule 11).
- **On this machine.** Everything above is local: the graph is the daemon's
  SQLite file, served on loopback, readable by a paired device and written
  only on the machine.
- **Reads that stay fast.** The graph read takes the newest memories that
  pass the filter (pinned first), the entities linked to them and every edge
  between what it returns, without summaries unless asked; a large selection
  scans the edge table once instead of walking it per node. On a test graph
  of 5,000 memories, 200 topics and 15,000 edges the whole-graph read took
  45–50 ms on the development Mac under load and a project's 20 ms
  (`TestBrainGraphReadsFiveThousandNodesQuickly`, 2026-10-14).

- **Built automatically, only after a yes.** The
  Brain screen asks everyone once — *Build it from your sessions automatically?* —
  and Settings → Second Brain holds the switch afterwards. Until the user
  answers, nothing runs (`brain.auto` in `config.json` is absent, not
  false). The brief asked for it to be on by default; rule 4 lets an
  outbound call exist only when the user turned it on and the place it is
  switched on says what it sends, and this one sends the user's transcripts.
  So it is one click, asked in the place the feature lives, with the line
  that says where the prose goes: to the user's own `claude`, which sends it
  to Anthropic under the user's login — where the session already went —
  and nothing to Caprock. Turning it on reads from that moment; *Build from
  my last 30 days* reads the past month, after showing an estimate of how
  many sessions and tokens that is.
- **How a session is read** (`internal/brain`). A session is read once it
  has ended or been quiet for ten minutes, and again only when it has new
  prose; at most four reads per wake, a wake every five minutes and one at once
  when it is turned on, one at a time, off the request path. A wake that
  read a full four is followed by the next three seconds later, so a
  backfill reads straight through within the daily limit instead of four
  sessions per five minutes (2026-10-15: the screen that shows the build
  as it happens sat still between wakes). A read with fewer than 300
  characters of agent prose and fewer than 200 of the user's prompts is
  recorded as skipped and never sent. The read is the
  session's prompts and answers (main thread only, at most 24,000
  characters), the project's name and the topics
  already in the brain, sent on stdin to `claude -p --output-format json
  --tools "" --no-session-persistence --setting-sources local --settings
  <{"disableAllHooks": true}> --model haiku --system-prompt … --json-schema
  …`: no tools, no transcript written, none of the user's hooks or plugins
  loaded — so the read neither appears as a session in Caprock nor runs the
  user's hooks. The flags were read off `claude --help` (2.1.299) and one
  call made by hand on 2026-10-14; skipping the user's settings cut the
  fixed cost of a call from 16,637 input tokens to 4,318. A Windows `.cmd`
  shim cannot carry JSON on its command line, so there the instructions and
  schema go on stdin too.
- **A long session is read in chunks** (2026-10-22). A session with more
  unread prose than one read sends is read oldest first: each read sends
  the oldest unread passages that fit in the 24,000 characters (and at
  most 400 passages), and its `through_event_id` is the last passage it
  sent, so the next read goes on from there. Until then a read kept the
  newest 24,000 characters and moved the cursor past the whole session,
  and the older part was never read: on a copy of the owner's database
  (2026-10-22), 43 of 1,210 reads were over budget, in 25 sessions, and
  left about 5.9 million characters of main-thread prose unread — about
  273 reads at today's budget to recover, which no backfill has done. A
  session's chunks run back to back within a wake, each one of the wake's
  four calls; what is left waits for the next wake, three seconds later,
  so the per-read cost, the calls per wake and the daily limit are
  unchanged. The instructions also say to keep an explicit decision or
  standing rule the user states ("from now on", "rule:") as a decision,
  and a read with little agent prose is still sent when it carries 200
  runes or more of the user's prompts, where such decisions are mostly
  said; only a read with neither is skipped. "User" turns that start with
  a machine tag (a background task's notice, a reminder, a slash
  command's echo, a message from another session: a known list, or any
  kebab-case tag) are not the user's words and are left out of the read
  and of that count; `<pasted_content>` stays. With that room freed, a
  prompt is clipped at 2,000 characters instead of 600, which cut a
  third of the prompts in the owner's last 30 days; the 24,000 per read
  is unchanged.
- **What was skipped is caught up, for everyone** (2026-10-22). The span a
  past read never sent is recomputable: re-running the old cut against the
  stored events gives the oldest passage it sent, and everything after its
  `from_event_id` before that is the gap. Almost every user who read a long
  session has one, so the catch-up is automatic, not a button: migration
  0068 lists the past reads, the first wake measures them, and the gaps are
  read with the same chunks and prompt, oldest first, only when no session
  waits and within the same daily limit and four calls per wake, so it
  never delays a new session or spends more than the user set. On a copy of
  the owner's database (2026-10-22) the measure found 42 gaps in 24
  sessions, 5.8 million characters, 245 reads, in 16 seconds once. The
  prompt says a gap is an earlier part of a session already read, which is
  all the model needs to avoid repeating its later part. The status says
  how far it is (`catch_up`), with the days left labelled an estimate.
- **A short open tail waits** (2026-10-22). A read with too little to say
  used to be recorded as skipped and move the cursor, so a short exchange
  at the end of a session was never read even when the session went on: the
  audit counted 58 such windows, about 5,800 characters, in 56 sessions.
  Now a short window at the end of a session that has not ended is held:
  the cursor stays, the session is left alone until it has newer events,
  and the held prose is read with them. A session that has ended with a
  short tail has it marked read, so nothing waits forever.
- **What is kept, and its limits.** Each memory records the read it came
  from (`brain_runs`: model, tokens, cost, status) and the passage it
  cites, so its source link opens the moment it was said; it hangs off the
  project and its topics, with *relates* and *contradicts* between memories
  of one read. A daily token limit (100k, 300k by default, or 1M, in a
  rolling 24 hours, counted from what `claude` reports) stops reads until
  the day rolls over. A failed read is recorded and retried after 15
  minutes, doubling, and given up after four failures until the session has
  new prose.
- **New sessions draw on it.** A served handoff (SessionStart, the memory
  between sessions) adds up to five of the repository's memories, pinned
  first, in a budget of 700 characters of its own — so sessions started
  after this change in the handoff experiment's served group receive
  slightly more than before.
- **Drawn, and in the sidebar.** The `#/brain` screen opens on the graph —
  memories and the topics and projects they hang off, laid out by a
  force simulation written for it (`ui/src/lib/forcegraph.ts`: Barnes–Hut
  repulsion, springs, a pull to the centre), the list one click away
  (amended 2026-10-16, owner: the screen now leads with what a new session
  is handed and the recent memories, and the graph is a card that opens in
  a near-full-screen dialog; 04-ui.md § Second Brain). The
  edges, nodes and labels are drawn into a cached layer only when they
  change; panning and zooming scale that layer and redraw it when the
  view rests. On a preview stand with 3,011 memories, in the headless
  Chromium the screenshots use (software rendering, so slower than a
  real window), a frame took a median 9.2 ms while the layout settled and
  8.4 ms while zooming (2026-10-14); before the cached layer, stroking every
  edge every frame took 225 ms. The app's sidebar has a Brain block below
  the projects: a small graph of the newest thirty memories, where one that
  is kept drops in from above with a ring where it lands (none with
  prefers-reduced-motion), the three newest titles and the count. Unfolded
  by default for everyone, with *How it works*, a short explainer that
  opens the Brain screen.

- **Not every session is worth reading** (amended 2026-10-24; owner,
  translated: "this is very, very bad; accumulate only important and
  necessary data, not everything including junk"). Measured on his machine
  that day: a scheduled scout the ops jobs start every 15 minutes made 140
  Codex sessions in a week, and the extraction read them all — 120 reads,
  188 memories of run chatter ("Chrome connection dropped mid-scout run",
  "Activity feed had no replies inside the scout cutoff window"), eight
  rewordings of the same "decision" that the title dedupe did not catch,
  a sixth of the week's memories and a fifth of its tokens. The filter
  belongs before the read, where nothing has been sent: a session a job
  starts says so (`automation: true` on `POST /v1/agents`) and is never a
  candidate, never pending and never handed anything; and Settings → Second
  Brain takes a list of folders never read (`brain.exclude`), whose sessions
  are recorded as skipped with the folder and whose projects stay out of the
  graph, search and the handoff unless opened by name. Nothing already kept
  is deleted: the user can open the project and judge it. The instructions
  also say to skip what is true only of this run, a nudge behind the two
  filters. The mark is a `brain_runs` row, not a session column — the
  extraction is its only reader, and the next migration number was spoken
  for. Considered and not built: a stronger dedupe (reworded titles), which
  risks merging real memories for a symptom the first filter removes; and
  skipping every owned one-job session, which would skip the owner's own
  scripted work that is worth reading.
  The same day a third filter followed (owner decision): a session whose
  working directory is the filesystem root or the home folder itself is
  never read. launchd and cron start a scheduled `claude -p` in `/`, and no
  such job says `automation: true`; on the owner's machine 975 sessions ran
  there, 832 were read into 87 memories of run chatter and 143 waited on
  the daily limit. Nobody keeps a project in `/` or in the home folder
  itself, and `brain.exclude` refuses both because they hold everything, so
  the extraction skips them on its own, marked in `brain_runs` like the
  automation mark; folders under the home are read as before.

**Rules out:** an embedding index or a vector store (a dependency and a model
for what titles, topics and links do); a graph library in the dashboard
(the layout is under 300 lines we can read); a server of ours; an API key of
Caprock's or a model call made any way but the user's own `claude`; running
the extraction before the user says yes; storing the graph
anywhere but the daemon's database; locking a user out of memories already
kept.

**Revisit if:** people keep far more than a few thousand memories (the graph
read returns at most 5,000 and the screen would need clustering on the
daemon); or the brain's cost to the machine — the database, the reads —
turns out to need a limit of its own.

**Reaffirmed 2026-11-27 (owner: parity with Orca).** The owner
(translated): "we must be no worse than Orca: if Orca has no limits, we
have none; whatever Orca gives free, we give free." Orca (orca.dev, MIT, no
paid tier) gives free with no cap: any number of Claude and Codex accounts
with usage per account, any CLI agent, agent memory, and bots from Slack,
Linear and GitHub. Second Brain was
already free with no cap (§ Free, above, 2026-10-14); the check confirmed no
route answers `402`, no `PaidFeature` names it, and the drop and capture
open no Premium dialog. A test in `Paywall.test.tsx` now fails if any of
subscriptions, custom agents, Telegram or Second Brain is sold again.

**Amended 2026-11-28: every session is told it can search** (owner). An
agent answered "never heard of" a product while Second Brain held memories
of it from another project: it had never searched, because nothing told it
the memory exists, spans every project, and is searched with a tool. The
handoff carried only this repository's memories, and nothing at all reached
a repository with no history, a held-back session, or a session after
`/clear` or compaction.

- **A preamble opens every handoff** (`store.BrainPreamble`, about 90
  tokens): the session runs in Caprock; 2nd Brain is one shared memory
  across every project and agent; before saying it does not know a name,
  product, person or earlier decision, or deciding again what was settled,
  it searches with `search_memories` (every project unless `project` is
  set), reads with `get_memory`, and looks in `search_prose`; memories may
  be stale. It goes to every new session, a repository with no history
  included, and alone after `/clear` and compaction.
- **The holdout keeps the passage and the memories, not the preamble.**
  Both groups of the handoff experiment get the preamble, so they still
  differ by the handoff alone and the comparison is unchanged.
- **The headings name the tools**: the decisions' says to read one with
  `get_memory` and its `#id`; the memories' that `search_memories` finds
  more, in every project.
- **Codex and Grok** get the same preamble after the project's
  instructions (`developer_instructions`, `--rules`; ADR-031, ADR-046):
  they have no SessionStart hook. Claude Code gets it from the hook alone.
  Other agents' flags for this were not verified, so they get none.
  (Amended 2026-11-29 by
  [ADR-115](#adr-115--2nd-brain-reaches-every-agent-each-through-its-own-clis-mechanism):
  Gemini CLI, OpenCode, Hermes and Cursor get it too, each through its own
  documented mechanism.)
- **Still nothing** with Memory between sessions off, for a scheduled job's
  session, or in the filesystem root, home or temp directory.

Contract: [03-contracts.md § SessionStart handoff](03-contracts.md#sessionstart-handoff).

**Amended 2026-11-28, later the same day: the prompt brings what it names**
([ADR-111](#adr-111--a-prompt-that-names-something-2nd-brain-knows-brings-the-memories-it-names)).
The preamble says to search; a prompt naming a rare keyword, person,
project or topic now also brings up to three of the memories it names, on
Claude Code's `UserPromptSubmit` hook. The handoff experiment's held-back
group is held back from that too, so the two groups still differ by 2nd
Brain's memories alone.

**Amended 2026-11-28, third: names, long pastes, Cyrillic queries**
([ADR-112](#adr-112--2nd-brain-remembers-names-keeps-long-pastes-and-finds-a-cyrillic-querys-latin-keywords)).
A read also returns the people, products, companies, projects and services
it names, kept as entities with their other spellings and linked to the
memories that mention them; a prompt is clipped at 12,000 characters and a
read keeps up to 15 memories; a read is shown what other projects keep
about the names in its chunk; and a Cyrillic search word is also looked
for in Latin letters.

**Amended 2026-12-01: conflicting decisions are surfaced** (owner decision
2026-12-01, issue #1194, the personal part; the team parts — a team view,
resolving by a Maintainer or Admin, the team server — are left for Teams).
A read supersedes only what it was told the session changed, and links a
contradiction only within one answer or to an id it was shown. Two
decisions that clash and nobody marked — "all API errors return 400" in
one session, "validation errors return 422" in another — both stay
current, and an agent handed both picks one or mixes them.

- **A check after the reads.** After each wake's reads, one call at most:
  each current decision kept since the last check — by a read, by hand or
  on another computer — against at most 10 current decisions of its
  project that share a topic or a named entity with it (the registry a
  read supersedes from, narrowed by overlap), at most 8 new decisions a
  call. The reader in use, with its model (Haiku by default), classes each
  pair: *same*, *updates*, *contradicts* (with a one-line reason) or
  *unrelated*. Same and updates supersede the older, as a read's
  supersedes do; contradicts with a reason is an open conflict; nothing
  else is kept. Only decisions are compared: keeping one memory of a pair
  supersedes the other, and only a decision can be superseded.
- **Bounded.** It counts toward the daily token limit and shows in the
  token line with the re-tag and names batches; it is never one of a
  wake's four calls; it is retried and given up like a re-tag batch.
  Decisions kept before the change are not checked: a backfill over every
  pair of an existing brain is cost nobody asked for.
- **A record with three states.** Open; resolved (*Keep A* or *Keep B*:
  the kept one supersedes the other; any supersede of either memory closes
  it too); dismissed (not a conflict, with an optional note). A pair keeps
  its row whatever the state, so a dismissed pair is never compared or
  raised again. *Write a new rule* replacing both came with the third
  amendment, below.
- **Where it shows.** A calm *Conflicts* panel with the count on the
  2nd Brain screen, only while one is open; a *Conflicts with …* line on
  each memory in the list and in the opened memory; and in
  `search_memories` and `current_decisions`, the other memory beside each
  one in conflict and a note telling the agent to ask the user instead of
  picking.
- **Nothing new leaves the machine** (rule 4): the pairs go to the same
  agent, the same way, as the reads; the conflicts live in the daemon's
  database and are not carried to other computers or the cloud backup.

Contract: [03-contracts.md § 2nd Brain](03-contracts.md#2nd-brain),
*Conflicts*; DDL in § 2nd Brain conflicts DDL (migration 0104).

**Amended 2026-12-01, second: only recent sessions are read** (owner
decision 2026-12-01; translated, he agreed to "read only fresh sessions,
leave old ones" rather than raise the daily limit). The reads already took
sessions newest first, but everything since the yes or the backfill was the
queue: on his machine about 6,462 sessions waited, the daily limit never
reached the end, and the screen showed a backlog that looked like a
failure.

- **A recent window of 14 days** (`brain.RecentWindow`, one constant). A
  session is read only when its last event is within it, newest first.
  Two weeks: it is the span the catch-up already measures a read's mean
  cost over; what a new session is handed is about the work in hand; and
  at the default limit of 300k tokens a read's measured fixed cost alone
  (4,300 tokens, 2026-10-14) caps a day at about 69 reads, so a longer
  window is a queue the limit cannot finish.
- **Older sessions are left, not failed.** They are not read, not
  pending, not in the build's *N of M*; the status counts them apart
  (`older`), and the 2nd Brain screen says so in one quiet line — *6,462
  older sessions not read · Read them too* — with no warning tone.
- **Read them too is opt-in and remembered** (`brain.read_older`, off by
  default; also a switch in Settings → 2nd Brain). On, the older ones
  follow the window's, newest first, within the same daily limit. A
  backfill asked for past the window (Settings' *Build from my last 30
  days*) turns it on; *Start building* now asks for the window, 14 days,
  not 30.
- **Nothing new leaves the machine** (rule 4): fewer reads, the same
  agent, the same way. No migration: the window is a bound on the query.

Contract: [03-contracts.md § 2nd Brain](03-contracts.md#2nd-brain),
*The recent window*.

**Amended 2026-12-01, third: a new rule for a conflict, and old decisions
checked on use** (decided by a council of three agents set up as users;
the owner delegated it, 2026-12-01). The first amendment left two gaps:
a conflict could only be closed by keeping one side, though the answer is
often a rule that holds a bit of each; and decisions kept before the check
began were never compared, while sweeping every older pair is cost nobody
asked for.

- **Write a new rule.** Next to *Keep A*, *Keep B* and *Dismiss*, a
  conflict offers *Write a new rule*. The editor opens at once; a draft
  that merges both decisions is asked of the reader in use, with its model
  — the extraction's own path — within the same daily limit, recorded as a
  `brain_runs` row of its own (`caprock:rule`) and counted in the token
  line. The user saves it in one click or edits it inline first. Saving
  keeps a new decision of the project, by hand, on both decisions' topics,
  project and named entities with their keywords; it supersedes both
  (`BrainSupersede`, the existing link — no parallel mechanism), which
  closes this conflict and every other open one of either, `kept` the new
  rule. With the extraction off, no reader, the limit reached or the call
  failing, the editor opens empty with both decisions quoted and says why:
  never a wait, never a block.
- **Old decisions are checked when used, not swept.** A current decision
  about to reach an agent — handed to a new session, brought to a prompt,
  or returned by `search_memories`, `current_decisions` or `get_memory` —
  is queued in memory (a map under a lock of its own, at most 200; the
  handoff and the MCP answer never wait). At the end of a wake that had
  calls to spare, one call at most every 30 minutes, and only while under
  80% of the daily limit (what is left above is the reads'), the queued
  decisions, oldest used first, are compared with the newer current
  decisions of their project on a shared topic or named entity, as the
  check after the reads classes pairs. What it finds is an ordinary
  conflict card. Its calls are `brain_runs` rows `caprock:conflicts-use`.
- **Each pair is asked about once.** Every pair a check classes — after
  the reads or on use — is recorded with both memories' `updated_at`
  (`brain_conflict_checks`, migration 0107) and not asked about again
  until one of the two changes.
- **One or two at a time.** The screen shows at most two open conflicts,
  the oldest used first (`used_at`: when the use that queued its old
  decision happened, else when it was found); the rest wait their turn,
  counted in one line. Agents are still told about every open one.
- **Nothing new leaves the machine** (rule 4): the draft and the checks go
  to the same agent, the same way, as the reads.

Contract: [03-contracts.md § 2nd Brain](03-contracts.md#2nd-brain),
*Conflicts*; DDL in § 2nd Brain conflict checks DDL (migration 0107).

**Amended 2026-12-27: an open question closes once it is answered** (owner
ask, 2026-12-27). A question was kept and stayed open for good, though its
answer was often kept days later, in another session: agents were told of
questions long settled.

- **An answer is a `supersedes` edge**, from the decision or finding to the
  question: no new edge kind and no migration, and everything that already
  leaves out what no longer holds does so here too. The memory says
  *answered* and *answered by*, and *Undo* opens it again.
- **Found where it is said, at no extra call.** A read is shown the open
  questions its passages are about and names those its new decision or
  finding settles.
- **The ones from before, slowly.** Every question is checked once, three
  days after it was kept, against what was said later on its topic, from
  what the daily limit leaves, at most eight a call and one call every 30
  minutes.
- **In doubt, it stays open.** A question wrongly closed is lost; one left
  open only waits.
- **Rejected:** closing by age (an old question is not an answered one), and
  closing on word overlap alone (it cannot tell progress from an answer).

---

## ADR-064 — The Work board: a branch is the unit of work, columns derived and never stored, estimates only with a measured basis

**Date:** 2026-10-15 · **Status:** accepted (owner ask, 2026-10-15)

*Number note: taken as the next free one on 2026-10-15. If another ADR
lands as 064 first, this one is renumbered in the same PR that merges
second.*

**Context.** The owner asked (translated): "I'm missing project vision in
Caprock — something like a kanban: what is in work, release plans, roughly
the time until done, who works on what and what it costs." Caprock already
records everything such a board needs except a plan: every session, its
turns and their lengths (the Queue's estimates, RISK-08), the agent's own
task list, the pull requests a session's own commands opened or merged
(`session_prs`), the task runner's tasks, the queued messages, and — from
the Pipeline (PRs & CI) — each pull request's stage, CI and the releases.
What is missing is one view that puts them side by side per piece of work.

**Decision.**

- **A branch is the unit of work.** A card is a repository and a branch, in
  the furthest stage it has reached (planned → in work → pull request →
  merged → released); the live sessions on that branch attach to it. A
  session on the default branch is its own card.
- **Columns are derived, never stored.** They are computed on each read
  from what Caprock already records — sessions, turns, todos,
  `session_prs`, the task runner's tasks, queued messages — and the
  Pipeline's pull request board. Nothing is written; there is no new task
  store and no DDL. *Planned* is only the task runner's tasks and queued
  messages: things someone actually asked an agent to do.
- **One local answer.** `GET /v1/work` (03-contracts.md § Work) answers the
  sessions, tasks, queue, repositories and totals; it never calls GitHub.
  The pull request stages come from the Pipeline's own board, whose reads
  are already kept; the page joins the two by branch.
- **An estimate appears only with a measured basis, and its basis is
  stated.** Allowed: the running turn's range from the project's finished
  turns (`internal/eta`, RISK-08); the medians the Pipeline measures — CI,
  open → merge, merge → release — and the median gap between releases
  (`release_gap_median_ms`, from the releases already read, at least three
  gaps); the median gap between local tags; a lane clearing at its recent
  pace, only above stated thresholds of history. Never: a task's
  completion time, a per-PR merge countdown, or a clock time for the next
  release.
- **Release plans are read locally.** The `[Unreleased]` section of
  `CHANGELOG.md` at the remote's default branch (and, since 2026-10-15, the
  changelog fragments in `changes/unreleased/` there), the newest tags and the
  commits past the last one come from `git show`, `git for-each-ref` and
  `git rev-list` against refs the clone already has. Caprock never runs
  `git fetch` for this; the board labels it "as of your last fetch". Every
  git spawn goes through `internal/hidewin`.
- **A session is tied to a pull request two ways only:** the pull requests
  its own commands recorded, or its branch when that is not the default.

**Rules out:** a local free-text task list (a second, unsynced backlog
beside the issues and the task runner); predicting release times; guessing
which session made which pull request by title similarity; polling GitHub
beyond what the Pipeline already keeps; running `git fetch` in the
background.

**Revisit if:** a per-PR merge range is shown — only after a backtest says
it is calibrated (12-risks.md); people want a plan item that no agent was
asked to do yet (then the task runner's inbox is the place, not a new
store); or the board's reads stop being cheap (measured 9 ms warm on the
owner's database, 2026-10-15).

---

## ADR-065 — A project can start from a template: copied, briefed and handed to an agent, through the user's own gh

**Date:** 2026-10-15 · **Status:** accepted (owner, 2026-10-15)

**Context.** The owner keeps a public template repository on GitHub, Corpus
(`dspv/corpus`): a `.ai/` documentation skeleton whose `TEMPLATE.md` tells an
agent how to build the project's corpus from a spec dropped in
`docs/source-spec.md`. He asked (translated, 2026-10-15): "I have a public
template repo on GitHub, Corpus. I create a new repository from it, feed it
to an agent with a brief of the project, and it builds it — docs and
research first, as the template says. Build this harmoniously into Caprock
so I use it and it doesn't get in other people's way." Today that is four
tools: GitHub's *Use this template* button, a terminal to clone, an editor
for the brief, and Caprock to start the agent.

**Decision.**

- **A template is the user's, and there are none until they add one.** A
  GitHub template repository (`owner/name`), a folder on this machine, or
  both, with the path the brief is written to and the first prompt
  (`{brief}` its only variable) and, optionally, the agent. Kept in
  `<data_dir>/project-templates.json`, at most 50, written atomically; a
  corrupt file is set aside as `.bad-<ts>` and logged. No DDL. Nobody who
  does not add a template sees anything change.
- **GitHub only through the user's own gh, only on a click.** Making the
  repository is `gh repo create <login>/<name> --template <owner/name>
  --private|--public`, then `gh repo clone`; reading a template to fill in
  the form is `gh repo view` and `gh api` for its `TEMPLATE.md` and README.
  Whether gh is ready is read from gh's own config (`gh config get -h
  github.com user`), on this machine. Caprock never reads or stores the gh
  token and adds no GitHub client of its own for this: the outbound calls
  are gh's, to GitHub, on the user's click, for the repository they named
  (rule 4).
- **Without gh, a local copy — never chosen by the daemon.** The local path
  copies the template folder's last commit (`git archive HEAD`, unpacked by
  the daemon), or its files when it is not a repository, into a new
  repository with one commit. The request names the path (`via`); a request
  for GitHub with gh missing or signed out is `409`, not quietly turned into
  a local copy, so the user is never surprised by where the project lives.
  The copy keeps ADR-050's limits: 5,000 files, 256 MB, links only relative
  and inside.
- **The brief is committed, never pushed.** It is written at the template's
  path inside the new project (symlinks resolved; a link that leads out is
  refused) and committed alone as "Add the project brief". Without a git
  identity the files stay uncommitted and a note says how to set one; the
  project is still made.
- **A failure cleans up only what Caprock made on this machine.** A folder it
  created is removed; an empty folder the user had made is emptied and kept.
  A repository made on GitHub is never deleted — the operation says it is
  kept and can be retried, and Retry clones it rather than making another.
  GitHub fills a repository made from a template a moment after it exists,
  so an empty first clone is tried again (six tries, 2 s apart).
- **The agent starts as any other.** The daemon makes and lists the
  project; the app then starts the agent with the existing `POST
  /v1/agents` and the template's prompt. One way to start a session, not
  two.
- **The machine's, and free.** Every route is refused to a paired device: a
  phone does not create repositories on the user's GitHub account. Nothing
  is gated.

**Rules out:** a built-in list of templates (Caprock does not recommend
anyone's repository); Caprock's own GitHub token or API client for this; a
silent fall-back from GitHub to a local copy; deleting a remote repository,
ever; pushing the brief; creating a project from a phone.

**Revisit if:** people want templates hosted somewhere other than GitHub
(GitLab, a plain git URL), which would need a path that is not gh; or
operations lost to a daemon restart mid-way (`RISK-09`) turn out to matter
in practice.

## ADR-066 — When GitHub cannot be read, the daemon asks GitHub's status page whose fault it is; watching it is opt-in

**Date:** 2026-10-15 · **Status:** accepted (owner, 2026-10-15)

**Context.** A GitHub read that timed out said *Couldn't refresh: could not
reach GitHub (api.github.com): context deadline exceeded. Check the
connection; Caprock tries again later · showing data from 17:27*. The owner
could not tell from it whether GitHub was down or his connection was, and
asked for a shorter line that answers that, plus an optional informer while
GitHub has an incident. Caprock already reads `www.githubstatus.com`'s
public summary for Now's CI/CD section, under the GitHub integration.

**Decision.**

- **Same destination, same integration, one more moment.** After a GitHub
  read fails on the network or with a 5xx (`isReachFailure`), the dashboard
  asks `GET /v1/github/statuspage` and the daemon reads the status page —
  the existing `github.StatusPage`: a plain GET of the public summary, no
  token, no cookie, nothing about the user, kept five minutes, and nothing
  while GitHub is not connected. A refused token, a spent rate limit or a
  missing repository asks nothing: the status page cannot explain them.
- **The summary, not `status.json`.** It carries the indicator and
  description `status.json` has, plus the incident's name and link the line
  shows, and it is already the one read and kept; a second URL would be a
  second request for less.
- **Watching is opt-in and the viewer's.** *Watch GitHub Status*, ticked in
  that line, asks every five minutes while GitHub is connected and shows a
  status-bar dot only while GitHub reports an incident. Off by default,
  kept in the viewer's browser storage; the daemon's five-minute keep bounds
  the outbound reads whatever the number of windows.
- **Said where it is switched on** (rule 4, ADR-047): Settings → GitHub
  says that Caprock also checks githubstatus.com when GitHub can't be
  reached, and every five minutes with the tick; `docs/app.md` and
  `03-contracts.md` § GitHub list it with the other destinations.

**Rules out:** the browser calling githubstatus.com itself; asking it while
GitHub is not connected; polling it without the tick.

**Revisit if:** GitHub's status page moves or changes its API, or a user
wants the watch to drive a notification rather than a dot.

## ADR-067 — Your computers reach each other through the same relay; the local daemon speaks for the others

**Date:** 2026-10-15 · **Status:** accepted (owner, 2026-10-15, translated:
"yes, let's go", on the plan's defaults). Amends
[ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)
(a daemon is now a relay client as well as a host) and
[ADR-034](#adr-034--a-phone-the-owner-chooses-can-work-on-sessions-and-nothing-else)
(a third kind of paired device, a computer, with its own scope).

**Context.** The owner works on a MacBook and keeps agents running on a Mac
mini, and wants to see and type into the Mac mini's sessions from the MacBook
the way a phone already can (ADR-058). Later the same should reach a Windows
box, a Linux VM, or a hosted machine. Two shapes were weighed. *A*: the
dashboard or app opens a relay channel to each machine itself. It was
rejected: the UI is built for one daemon and switches machines by reloading,
tokens and pinned keys would sit in each window's browser storage, every
window would open its own channels, and nothing outside the page (the CLI,
Telegram, the app's notifications, cost totals) could see another machine.
*B*, chosen: **federation** — each daemon is a relay client to the user's
other daemons, and the dashboard and app only ever talk to their own daemon.

**What a machine is.** One Caprock daemon with its own identity:
`remote.json` (0600) holds its Ed25519 key, which is its id on a relay, and
its X25519 static key, which every handshake pins (ADR-058). A future hosted
box is just another machine. To be reached, a machine has *access from
anywhere* on — the one switch that exists today. Its relay is its own choice
and travels in its pairing link, so two machines may use different relays.

**Decisions on the plan's open questions** (the plan's defaults, as approved):

- **Pairing is one-way per link.** Pairing the MacBook to the Mac mini lets
  the MacBook reach the Mac mini and nothing back; the reverse is a separate
  pairing. Three computers that all reach each other are six pairings, each
  revocable on its own. A "my computers" group was rejected: it widens what
  one stolen machine reaches.
- **Control is granted at pairing time, on the target, with the computer's
  name shown.** The target's owner shows a code *for a computer* (Settings,
  or `caprock pair --computer` over SSH on a machine with no screen). The
  controller redeems it, and the target then shows *"MacBook wants to
  control this computer"* with **Allow** / **Deny** — on its screen, or as a
  prompt in the terminal that ran `caprock pair --computer`. **On a headless
  target the command line is the screen:** `caprock machines allow <name>`
  (and `caprock machines deny <name>`), run on the target over SSH, counts
  as Allow, exactly as the button does; `caprock machines pending` lists
  what waits. Run on the target, by whoever holds a shell there, it is the
  owner's decision on the machine. Until the owner
  allows it the token reaches nothing but `GET /v1/pair/me`, which answers
  `pending`; nothing is read before the owner has seen the name. The kind
  travels with the code, never with the redeeming request: a device cannot
  call itself a computer to get a computer's rights, exactly as it cannot
  name its own role (ADR-034, amended 2026-10-14).
- **A computer has full controller scope** — the work surface of the
  machine itself, not the phone's limits: any folder (not only under home),
  `command`, `args` and `chat` on `POST /v1/agents`, shell tabs and their
  terminals, tasks, the hive and the orchestrator. It is still an allowlist
  (`computerRoutes`, a superset of `controllerRoutes`), so a route added later
  is closed until named. **What stays the machine's own**, whatever the
  role — and here the code decides, not taste:
  - *Pairing, roles, codes, access from anywhere and the LAN switch.* A
    computer that could mint itself a second token would survive its own
    revocation; revoke on the target has to be final.
  - *Settings writes.* They hold the licence key and the tokens of the
    integrations the owner turned on (Telegram, GitHub, Gemini); a paired
    computer that could repoint them could send the target's data somewhere
    its owner never chose (rule 4, ADR-047).
  - *The doctor's stop* (ADR-059 rules it out for any paired device),
    shutdown, update and restart, hooks install, and the routes that open a
    window on the target's own screen (`open-terminal`, the editor).
  Rule 7 is unchanged: a computer starts, types into or signals only what
  Caprock started **on that machine, through that machine's daemon** — the
  agent manager there enforces it as it does for the dashboard.
- **Revocable from the target at any time.** Devices → **Remove** there kills
  the token on the next request, and from PR2 also closes that device's open
  sockets (`/v1/live` kept streaming to a revoked device until it reconnected;
  the terminal already re-read the role per frame and closed with 1008).
  On the controller, **Forget** deletes the token here and asks the target,
  best effort, to drop it too (`DELETE /v1/pair/me`).
- **Connected on demand.** A channel opens when a view, a request or a
  command needs that computer, stays up while anything is open on it (a
  terminal can be open for hours), and closes after 90 s with nothing open.
  A computer added and never looked at costs the relay nothing. Phase 3's
  merged session list holds one channel per computer only while a dashboard
  is open.
- **Pairing input is the link.** The target shows a link (and the QR the
  phone uses); `caprock pair` prints it for a headless box. The controller
  pastes the whole link or only the part after `?`. A six-digit code alone
  is not enough — it cannot say which relay, which machine or which key to
  pin — and making it enough would need a password-authenticated
  rendezvous on the relay: new cryptography and a relay change, so not in
  this decision.

**The pairing flow.**

1. On the target: *Let another computer in* (or `caprock pair --computer`)
   turns access from anywhere on if it is off — pressing it is that decision
   on the machine (ADR-058, amended 2026-10-14) — and shows the link, valid
   five minutes, once. Since 2026-10-20 the screen calls the target
   *Connects to another* and the button *Show the link*; the controller is
   *The main one* ([04-ui.md § Other computers](04-ui.md)); since
   2026-11-20 *Run agents for another computer* and *This is where I work*,
   with the target's steps a setup checklist ([ADR-099](#adr-099--adding-a-computer-is-a-checklist-on-the-computer-that-runs-agents-and-the-laptop-reads-its-readiness)).
   A label on the screen only: the daemon has no such mode.
2. On the controller: Settings → Computers → *Add a computer*, paste.
   Its daemon parses the link, dials the target's relay, runs Noise NK
   against the pinned key, and redeems the code through the channel with
   `POST /v1/pair` and its own name.
3. On the target: the owner allows it, by name — the button, the prompt,
   or `caprock machines allow <name>` over SSH. The device is stored with
   `kind: "machine"` and the controller role.
4. The controller keeps `{id, key, relay, name, token, device_id,
   added_at}` in `machines.json`, 0600, beside `remote.json` and
   `devices.json`. The token never leaves that file except inside the
   channel to that one computer.

**Trust model.**

- *The target's owner decides everything about the target*: whether it can
  be reached, which computer, with what role, and for how long.
- *Not transitive.* A phone paired with the MacBook never reaches the Mac
  mini through it: the controller's computer routes (`/v1/machines`,
  `/v1/m/{id}/…`) are loopback-only and on no device allowlist, and a test
  asserts that a device gets 401/403 there.
- *A compromised relay* — ours or self-hosted — sees machine ids, IP
  addresses, timing and sizes (keystroke cadence included), and that a
  long-lived daemon-to-daemon link exists. It can drop, delay or refuse
  connections. It cannot read or alter traffic (AES-GCM under Noise,
  nonce-ordered), impersonate the target (pinned key), impersonate the
  controller (the token is inside the ciphertext), or register the
  target's id (challenge and Ed25519 proof).
- *A compromised controller* holds its tokens to every target that let it
  in, with full scope there. The cure is **Remove** on each target. Binding
  the token to the controller's own key (a signature over the handshake hash
  in the first frame) is Phase 4 hardening; Go-only, phones unaffected —
  built 2026-11-07, bound with no step by the owner (amendment below).
- *No hosted code in the path.* Federation runs inside the two daemons; the
  desktop window still loads only `127.0.0.1`, and `m.caprock.dev` is a
  phone-only concern.

**What crosses the relay.** Exactly what crosses it for a phone (ADR-058):
one WebSocket per controller, Noise ciphertext inside, the frame protocol of
`internal/remote/proto.go`. Nothing new is sent anywhere (rule 4): the relay
is the one the target chose; the controller dials it only after the user
pasted that target's link, which is the switch, off until then and undone by
Forget; and the Computers panel says what it sends and to which relay
(ADR-047). Both sides count relay messages and bytes each way (`Host.State`,
`Client.State`), so what a computer costs the relay is measured (OQ-14), not
guessed.

**Failure modes.**

- *The target is offline* (asleep, off the internet, Caprock not running,
  access from anywhere off): the relay closes the controller with 4404, and
  the computer reads *offline* with the reason. A failed attempt backs off
  from 1 s to 30 s, during which a request is answered at once with the last
  failure; a user's retry skips the wait. The target's sessions keep running
  there (pty-host, ADR-033); an open terminal closes (1006) and reopens on a
  new channel, resuming from its byte offset with term v2 (PR3).
- *The relay is down or unreachable:* the same, worded as the relay.
- *The target reset its keys or is another machine:* it hangs up on the
  handshake; the computer reads *refused* and has to be paired again.
- *The controller was removed there:* `GET /v1/pair/me` answers 401 through
  a channel only that machine can speak on, so it is the target's word, not
  a relay's; the computer reads *revoked*, stays listed until forgotten, and
  comes back by itself if a later check is answered.
- *A slow reader:* each stream has its own queue of 512 frames; a reader
  that falls that far behind loses its stream, never the channel.
- *Version skew:* the Welcome carries the target's version. A target from
  before PR2 pairs as an ordinary device with a phone's limits — the link it
  shows is a phone's — which still works; the Computers panel says *update
  Mac mini for full control*.
- *Clock skew:* nothing depends on two clocks agreeing. Codes expire on the
  target's clock, tokens do not expire, Noise carries no timestamps, and
  `last_seen` is the clock of whichever machine records it. Times from
  another computer are shown as that computer stated them; the merged list
  (Phase 3) orders by them and does not correct them.

**A headless target.** A Mac mini in a cupboard, a Linux VM or a box at a
provider has no screen: everything the target's owner does goes through
SSH — `caprock remote on`, `caprock pair --computer` (prints the link),
`caprock machines allow|deny <name>`, and **Remove** as `caprock
machines revoke <name>` (all new in PR2). It must keep running with
nobody logged in. On macOS the launchd
agent (`caprock service install`) runs while the user's session exists,
which on a Mac mini with automatic login is always. On Linux the systemd
**user** unit stops when the user's last session ends unless lingering is
on: `loginctl enable-linger <user>` (once, as root or with polkit). From
PR2, `caprock service install` and `caprock pair --computer` on Linux say
so when lingering is off; they never run it. Without it the target goes
offline the moment the SSH session that set it up closes.

**The Windows host.** A Windows machine is a target like any other: the
Host, the relay client and Noise are plain Go, and sessions run under
ConPTY in the pty-host. `machines.json`'s 0600 is not enforced there; the
file lives in the user's own profile directory, as `devices.json` does. A
daemon started from the Startup folder runs only while that user is logged
in, so such a target is offline when nobody is. Paths on a target are its
own (`C:\Users\…`) and are passed through as strings, never interpreted by
the controller; the folder picker reads them from the target (Phase 2).
Phase 2's smoke adds a Windows target to the matrix.

**Phases.**

- **Phase 1 — from the MacBook, see and type into the Mac mini's sessions.**
  Three pull requests:
  - *PR1 — the Go relay client, the stream layer and the peers store* (this
    ADR's pull request). `internal/remote/client.go`: `Client` with
    `RoundTrip` (an `http.RoundTripper` over streams) and `OpenWS`,
    on-demand with idle close, backoff, state and counters; `ParsePairLink`,
    `PairLink`'s inverse. `internal/peers`: `machines.json` and a `Manager`
    that pairs by link, carries requests and sockets as the paired device,
    checks `GET /v1/pair/me`, renames and forgets. Relay message counters
    on `Host`. Unit tests on a real relay (`relaysrv`) and Host, and a
    smoke in which the real binary is the target in its own home and data
    directory, on a relay in the test on loopback. No route, no UI, no
    daemon wiring.
  - *PR2 — computers in the daemon.* The target side: codes for a computer
    (`kind` on the code, `kind: "machine"` in `devices.json`), the pending
    state and **Allow** / **Deny** (the screen, the prompt of `caprock pair
    --computer`, and `caprock machines pending|allow|deny|revoke <name>` for
    the computers that reach this one),
    `computerRoutes` and the lifted spawn limits, `DELETE /v1/pair/me`, and
    sockets closed on revoke and demotion. The controller side:
    `internal/daemon` wiring, `GET/POST /v1/machines`, `PATCH/DELETE
    /v1/machines/{id}`, the `/v1/m/{id}/{path…}` proxy (HTTP through
    `httputil.ReverseProxy` on the peer's channel, WebSockets bridged, the
    device subprotocol never echoed, `503 offline`, `404` unknown), all
    loopback-only, and `caprock machines ls|add|forget` for the computers
    this one reaches. The smoke grows to
    two real daemons, the controller's routes included.
  - *PR3 — other computers in the app.* Sessions tagged by computer in the
    sidebar, the Session view and terminal through `/v1/m/{id}/…`,
    Settings → Computers, offline and revoked states, and `bench/peer.mjs`
    measuring keystroke-to-echo through the local relay and the hosted one,
    recorded with a date (no latency figure is stated before that, rule 6).
    And the **install hook** — the owner's goal (2026-10-15, translated):
    "encourage installing Caprock on their other computers":
    - *With no computer linked*, one quiet sidebar row, **+ Add a machine**,
      opening Settings → Computers with the steps for the other machine
      (install, `caprock remote on`, show the link). No badge, no modal.
    - *When this machine is loaded and a linked one is not*, the New-agent
      sheet says once — *"This Mac is busy — run it on Mac mini (12 GB
      free)?"* (figures here are examples) — with the machine picked by one
      click (the picker itself is Phase 2; until then the line opens that
      computer's sessions). Shown once per load episode, dismissible, never
      when the other machine is offline. "Loaded" and "free" are read, not
      guessed: `/v1/resources` gains machine-wide `cpus`, `load1`,
      `mem_total` and `mem_available` (a contract change in that PR, with
      `.ai/03-contracts.md`), read on each machine and fetched from the
      other through `/v1/m/{id}/v1/resources`. The thresholds are set from
      OQ-19's measurement, not before.
  - *PR3 status (2026-10-18): built.* The sidebar's computers and their
    sessions, tagged; a computer's screen and its sessions in a frame of the
    dashboard whose `/v1/…` is rewritten to `/v1/m/{id}/…` (the machine
    page, [04-ui.md § Other computers](04-ui.md)); Settings → Computers with
    add, rename, forget, check, the steps for the other computer and a link
    for another computer to reach this one; offline, pending, revoked and
    refused said in words; *+ Add a machine* with none linked.
    `/v1/resources` carries `machine` (`cpus`, `load1`, `mem_total`,
    `mem_available`), but **the busy line is not drawn**: OQ-19 is
    unmeasured, so there are no thresholds. `bench/peer.mjs` was run
    through the local relay only (2026-10-18, [21-app.md](21-app.md));
    the hosted relay and two real computers are still OQ-17/OQ-18.
- **Phase 2 — start and finish work on another computer:** a Machine picker
  in New agent (projects, folders, models and agents read from the target;
  offline ones disabled); permission buttons, the queue, Changes, diff and
  PR for a remote session; a Windows target in the smoke. A shortcut, if
  any, goes through `keys()` and is checked on Windows and Linux (rule 12).
  - *Amended 2026-10-28 — Phase 2 as built.* The owner's goal (2026-10-27,
    translated): "put Caprock on a desktop at home and drive it from the
    laptop — agents run on the home machine"; he approved Phase 2 ("we must
    do it") and can test it only weeks later, so it is proven without him.
    His plan moved the merged list and the remote notifications (Phase 3's)
    into Phase 2; what was decided:
    - *The Machine picker* is New agent's first field, drawn only with a
      computer linked. Another computer's start is a sheet of its own
      (`RemoteAgentSheet`) whose every choice is read from that computer
      through `/v1/m/{id}/…` — its projects and recent folders, whether a
      typed folder is there (`GET /v1/browse/stat`), its agent catalog — and
      whose Start is its `POST /v1/agents`, so rule 7 holds unchanged: the
      daemon that starts the agent is the one that owns it. New copies,
      GitHub items, attempts and subscriptions are left to that computer for
      now; the short path (where, agent, mode, first message) is what the
      goal needs. No new route on the target, no new scope.
      *Amended 2026-12-22:* New agent opened with no project or folder
      named (the New agent button, ⌘N) stands Machine on the computer the
      last agent was started on, while it is still linked, with *as last
      time* beside the field; before any start, on a linked computer when
      this one has no project, with *your projects are there*. One pick of
      Machine changes it and the next start remembers that
      (`machineToOpen`, `localStorage` `caprock.newAgent.machine`). A
      project's or a folder's own New agent still opens here. Why: the
      first person moved off Orca works on a station from her Windows PC
      and was offered only that PC's agents; she installed Claude there and
      never found the station (2026-12-22). The owner chose remembering the
      last choice, changeable at once, over asking every time.
    - *One list, read once.* `GET /v1/machines/sessions` on the controller
      reads every computer's running sessions through its channel and keeps
      each answer 10 s for every window and screen, instead of each window
      asking each computer every 15 s. A computer that cannot be read lists
      no sessions — not the ones it had — with its state and `last_ok`.
    - *Pushed, not polled, and only what is needed.* While a client of the
      controller's own holds `/v1/live` (and 90 s after), the controller
      holds one `/v1/live?types=notify,permission` per computer: the new
      `types` filter means a prompt there costs the relay one frame, not
      every event of every session (frame coalescing stays Phase 4). Its
      notify frames are re-published locally with `machine` and
      `machine_name`, and a `machines` frame says which computer changed, so
      lists re-read at once.
    - *Never transitive.* Everything another computer said is a **local
      only** frame (`bus.Frame.LocalOnly`): a phone or computer paired with
      the controller never receives it on `/v1/live`, and the controller's
      watch socket on a target is itself a device's, so it never receives
      the target's own local-only frames.
    - *Notifications name the computer and answer nothing here.* The app
      shows another computer's notification with *· on <name>*, without the
      session, prompt or buttons the shell would answer on this machine; the
      click opens the session there, whose prompt card answers it. Approve
      and Deny on the notification itself for a remote session stay Phase 3.
    - *Proof without the owner:* `internal/smoke/machines_phase2_test.go`,
      in the smoke suite on all three OS in CI (about 6 s on a Mac):
      two real daemons, "home" and "laptop", in their own homes, data
      directories and ports, paired through relaysrv on loopback (the code
      `caprock remote relay` and the hosted relay run), the fake claude;
      pair and allow, the one list, home's folders and a missing one, a
      start on home from the laptop, typing and the echo, home's permission
      prompt reaching the laptop's `/v1/live` tagged with home and the list
      showing it needing its owner, and home stopped — offline on the live
      socket, in the list, and to a start. A tester's script is
      [docs/machines.md](../docs/machines.md).
    - *Not done in Phase 2:* a Windows *target* in the smoke (the smoke runs
      on Windows, so a Windows controller and target pair there, but no two
      OS are mixed); permission buttons, the queue, Changes, diff and PR for
      a remote session are reached through the machine page (the ordinary
      Session view) rather than anything new.
- **Phase 3 — one view across computers:** one upstream `/v1/live` per
  computer, re-published locally with `machine`; `?machines=all` on the
  session list and the cost summary, summing what answered and naming what
  did not (never counting it as $0, rule 6), each computer priced by its own
  `pricing_version`; Approve/Deny on a remote session's notification (the
  merged session list and the notifications themselves came in Phase 2).
- **Phase 4 — capacity and hardening:** frame coalescing, the token bound to
  the controller's key (built 2026-11-07, below), and whatever OQ-14's
  measurements call for (a relay of one's own is already `caprock remote
  relay`).
- *Audit, 2026-11-06:* what each phase promised against master, the fixes
  it led to (the watch resuming a restarted computer, Allow noticed
  unasked, the one list not keeping a read a word overtook, relay
  `traffic` in `GET /v1/machines`) and what is next with and without the
  owner: [14-build-status.md, 2026-11-06](14-build-status.md).
- *Amended 2026-11-07 — Phase 3 and the token binding, the owner's picks.*
  He chose variant A of each question on a clickable prototype (translated:
  "all variant A"):
  - *Approve and Deny on a remote notification.* The app's notification for
    a prompt on another computer carries the buttons a prompt here gets, and
    they answer **there**: the shell posts to its own daemon's
    `/v1/m/{id}/v1/agents/{sid}/permission` with that prompt's id, so a
    stale one is refused there (ADR-035) and rule 7 holds — the daemon that
    started the agent is the one that types the answer. No new route on the
    target, no new scope: answering was already in `controllerRoutes`.
    Rejected: buttons in the sidebar's remote row (B) and leaving it to the
    prompt card (C). Telegram is unchanged, and a phone paired with the
    controller still never hears the other computer (not transitive): the
    phone has no notification with actions to extend, and passing it the
    other computer's prompts would make access transitive.
  - *Cost: a This Mac / All computers toggle on Cost* (A), not rows without
    a total (B) or waiting for the team tier (C). `?machines=all` on the
    summary and on the session list as this ADR's Phase 3 said: what
    answered is summed, what did not is named with why and has no figure —
    never $0 — and the total says how many of how many it holds. Each
    computer prices its own sessions with its own `pricing_version` and the
    row names it; nothing is re-priced here. Each answer is kept 30 s in
    memory: still nothing about another computer in SQLite, so still no
    migration.
  - *The hosted relay's latency* is documented, not engineered around: the
    measured figure of 2026-11-06 (both ends on one Mac, 132 ms median)
    and how and when to run one's own relay (`caprock remote relay`) are in
    [docs/machines.md](../docs/machines.md). No "faster" claim: a
    self-hosted relay between two real computers is unmeasured.
  - *The token bound to the controller's key, automatically* (Phase 4's
    item, brought forward). A controller proves its relay key on every
    channel (a signature over the handshake hash, the first frame); the
    target binds the computer's token to the first key it is proven with —
    on pairing, or for a computer paired before, on its first request once
    both ends run this — and refuses the token from any other channel. No
    step for the owner. The cost of *trust on first use* for an old pairing:
    a token stolen before the controller's first proven request could be
    bound to the thief's key first; the real controller then reads
    *removed there*, which is visible and cured by pairing again — no worse
    than the unbound token it replaces. A controller whose keys are reset
    (`caprock remote reset`) pairs again with each computer.
  - *Left open, by decision:* OQ-19 and OQ-20 need two real computers and
    are the owner's to run; the steps are in
    [docs/machines.md](../docs/machines.md), and the New-agent *busy* line
    stays undrawn until they are measured.
  - Proof without the owner: `internal/smoke/machines_phase2_test.go` grew
    to answer home's prompt through the link as the button does (and a
    stale id refused there), read both `?machines=all` views, see home's
    device list say `bound`, and name home *offline* in the cost across
    computers once it is gone.

**What is claimed, and what it costs.**

- **Measure before any public claim** (rule 6). Four open questions in
  `.ai/12-risks.md` gate the copy: the round trip over the relay (OQ-17),
  terminal echo through a link (OQ-18), the memory and CPU a real task
  frees on this machine when it runs elsewhere (OQ-19), and whether the
  other machine is actually quicker at `go test` and the UI build (OQ-20).
  **The pitch is not "faster".** It is *this Mac stays responsive*, *more
  agents at once*, *work goes on with the lid closed* — and each of those is
  said with a measured figure or not at all.
- **Free, with no limit on machines, for now.** Linking computers is not a
  paid feature and is not counted. A hosted or resold machine (a VPS we run
  for the user) is **parked**: it would put the user's code and sessions on
  a server of ours, which rule 4 does not allow as things stand, and its
  only selling point would be speed nobody has measured (OQ-20).

No migration in Phases 1–3: nothing about another computer is stored in
SQLite.

**Rules out:** the dashboard or app holding relay channels or tokens; access
that is transitive or symmetric by default; a computer naming its own kind
or role; a computer managing the target's pairing, settings or the doctor's
stop; typing into or signalling anything the target's Caprock did not start;
a change to the relay for this; stating a latency, capacity or speed figure
before it is measured; selling "faster"; a limit on linked machines or a
hosted machine of ours, for now.

**Revisit if:** the hosted relay's limits (OQ-14) are reached by computers
rather than phones; a user needs a computer that may manage the target's
pairing (a fleet); or a short typed code turns out to be needed — that is a
PAKE on the relay and its own decision.

*Amended 2026-11-27 by [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine)
(one bot for all computers):* a computer's scope gains the Telegram hub's
five routes (`/v1/telegram/hub…`), so a computer with no bot sends its
alerts through the bot of the computer it reaches, takes back the presses
under them, and may move that bot to itself — the one settings change a
computer may make on the target, argued there. Still one-way: the target
never calls the computer.

*Amended 2026-11-29 by [ADR-118](#adr-118--one-2nd-brain-across-the-users-own-linked-computers)
(one 2nd Brain across computers):* the controller is the brain's home and
sends each computer it links a copy of its memories, taking back theirs,
through this channel (`POST /v1/brain/sync`, in a computer's scope). Those
memories are stored in SQLite on both sides; nothing else about another
computer is. Still one-way: the target never calls the computer.

**Amended 2026-12-29 — *My computers*: the owner ticks theirs once, and each
reaches every other** (owner, translated: "I want a circle of my computers:
M5, M1, my PC1"; nobody else). Six pairings by hand for three computers left
the PC reaching nobody. The group rejected above was one where trust passes
along; this one has none. The computer the owner clicks on already has full
control of each, so it asks one to let another in and hands that one the link.
Every pair stays an ordinary one-way link, listed and removable on both ends.
- *What one stolen computer reaches* does grow, to the ticked ones, and the
  owner chose that for those alone. A linked computer left unticked learns of
  no other and is reached by none.
- *Removal stays final.* The link a computer gives at another's word works
  only for the relay key it was asked for, and the device it lists carries who
  introduced it (`Device.By`): removing the introducer removes those too. This
  is why a computer may now cause a pairing here, which it could not before.
- *Disconnect* on one of the ticked removes it from all of them, both ways;
  one that does not answer is named, not guessed at.
- An introduced computer gets nothing by itself: no memories (ADR-118), no
  sign-ins or setup (`by_hand`) until the user asks for it.
- A phone still reaches only the computers it paired with (changed the next
  day, below).

**Amended 2026-12-30 — a phone the owner ticks reaches all of *My computers***
(owner, translated: "linked a computer once, and it is seen from all my
computers and from the phone, with no separate pairing of each"; a computer
that is off stands grey with the reason). Scanning a code per computer left a
phone knowing one of three, and the others simply missing from its lists.
- *The consent is the owner's, at a computer*: **Reach all my computers**
  beside the phone (`Device.Computers`), off for every phone, a controller's
  only, and never asked for or given from a phone.
- *Nothing passes along.* That computer already controls the others and could
  already ask each for a phone code (OQ-33). It asks for one made for this
  phone and hands over the link; the phone redeems it on its own channel, so
  the token exists on the phone and that computer alone.
- *It ends everywhere.* The phone there carries who let it in and as whom
  (`Device.By`, `Device.Ref`). Removing the phone, taking its control or the
  tick away at home removes it on each; one that did not answer is named.
  Removing the home computer from another takes the phones it brought too.
- *Rejected:* the phone reaching the others through the home computer's link.
  It would work only while that one is on, which is when a phone needs it least.

## ADR-068 — The dashboard bundle is rebuilt on master, never carried by a pull request

**Date:** 2026-10-15 · **Status:** accepted (owner, 2026-10-15)

**Context.** `internal/api/dist`, the built dashboard, is committed so `go
install github.com/dspv/caprock/cmd/caprock@latest` embeds a real UI without
Node, and CI failed every pull request whose copy differed from a fresh
build. So every PR that touched `ui/` carried a rebuilt bundle, and the
bundle's file names are content hashes: two such PRs always conflicted in
`dist` (a modified `index.html`, one deleted and one added asset each),
whatever else they changed. Of the last 30 merged PRs on 2026-10-15, 23
carried `dist` (429 file changes between them); #663, #667, #669 and #670
were hand-merged that day, some twice, only to rebuild it, and the CI panel
was a column of red *Conflict*.

**Decision.**

- **A pull request never changes `internal/api/dist`.** `ci.yml`'s `no dist
  in the PR` job diffs the PR's merge commit against its first parent and
  fails with the command that drops the change (`make dist-reset`, or
  `git checkout origin/master -- internal/api/dist` after a rebase).
  `make check` runs the same test locally (`dist-untouched`, against the
  branch's merge base with `origin/master`).
- **Master rebuilds it.** `.github/workflows/dist.yml` runs on every push to
  `master` that touches `ui/`: `make ui`, and when the output differs, a
  `chore(dist): rebuild the dashboard for <sha>` commit pushed to `master`
  with `GITHUB_TOKEN`. A lost push race rebuilds from the new head (three
  tries). It cannot loop: the commit is outside the workflow's `paths`, a
  `GITHUB_TOKEN` push starts no workflow, and the job skips the Actions bot.
  `master` has no branch protection and no rulesets (checked 2026-10-15), and
  `contents: write` is granted per job, so the push is allowed as is.
- **Go CI keeps building against the committed copy.** It may be one merge
  behind `ui/`, but no Go test reads the dashboard's bytes; the `ui` job
  still proves the bundle builds, and `make build (windows-latest)` builds it
  on Windows. Adding `make ui` to the three go legs would cost an `npm ci` on
  each for nothing a Go test can see.
- **A tag holds its own UI, built.** Release `verify (ui)` and `make
  release-ready` run `dist-check` (fresh build equals the committed copy), so
  `go install …@vX.Y.Z` and `@latest`, which read the tag's tree, embed the
  tag's dashboard. The releaser tags after master's rebuild commit lands.
  goreleaser keeps building the UI from the tag's `ui/` before it compiles.

**Rules out:** carrying `dist` in PRs with a merge driver (`.gitattributes`
drivers are not run by GitHub's merge, so the panel stays red); not
committing `dist` at all (`go install` would embed the placeholder page);
letting a release build its UI and ship with a stale committed copy (the
release binaries would be right and `go install @latest` silently wrong);
a bot opening a rebuild PR per merge (a second queue to land, for a commit
nobody reviews).

**Revisit if:** `master` gets branch protection that blocks the Actions push
(then the rebuild needs a bypass allowance, or arrives as an auto-merged PR),
the Vite build stops being deterministic across machines (then `dist-check`
cannot gate a tag), or `go install` stops being a supported install path.

---

## ADR-069 — Hermes Agent is read from its own database, priced by Hermes, with its background runs shown apart; Caprock can start it

**Date:** 2026-10-15 · **Status:** accepted (owner, 2026-10-11, translated:
install Hermes, test it, and ship Hermes support in Caprock if it works; a
user asked for it). Details and the source lines it rests on:
[24-hermes.md](24-hermes.md).

**Context.** Hermes Agent (Nous Research) keeps every conversation — its CLI
and TUI, its cron jobs, chats through its gateway — in one SQLite database,
`<hermes home>/state.db`, with per-session token counters and its own cost.
It also has shell hooks and signed outbound webhooks, but cost is only in the
database. Read from Hermes 0.21.6's source and `--help`, not from a session
run against an API.

**Decisions.**

- **Observe by reading the database, read-only, as OpenCode's is.** Opened
  `mode=ro` with a busy timeout and one connection; never `immutable=1`, which
  in WAL mode misses the WAL. Polled every five seconds; a locked or missing
  database skips a pass and never fails startup. A column an older Hermes
  lacks reads as NULL. No hook or webhook is installed into Hermes.
- **Hermes's figure, never ours.** Its turns are not priced from Caprock's
  table (`event.SourceHermes`, like `SourceOpenCode`). The provider's figure
  when Hermes says it is real (`cost_status = 'actual'` or a provider billing
  `cost_source`), its estimate otherwise, $0 on a subscription route, and no
  cost — unpriced — when Hermes has none (rule 6). Each usage event says which
  in `cost_basis`, and the Cost screen labels the two kinds separately.
- **Usage is reconciled per session.** Hermes stores usage on the session
  row, not on messages, so each pass records the difference between Hermes's
  counters and what Caprock holds — on the newest new reply, or on a
  `usage_only` turn keyed by the counters — so totals equal Hermes's and a
  re-read adds nothing.
- **Subagents by Hermes's own markers.** A child with `_delegate_from` is a
  subagent filed in its parent (`agent_id`, `sidechain`); a branch, a reset
  and a compression continuation are sessions of their own. Rows are summed,
  not rolled up: Hermes folds a child's cost into its parent in memory only.
- **Background is Hermes's definition.** Every source outside Hermes's
  `ATTENDED_SOURCES` (`cli`, `tui`, `desktop`, `acp`) — cron, gateway chats,
  one-shot runs — is background, shown as its own figure, by source, inside
  the total.
- **Liveness.** Hermes records no process per session: an observed session
  goes by the clock, like the other imported agents, and ends when Hermes
  writes `ended_at`.
- **Launch.** `New agent → Hermes` runs `hermes chat` (`-m`, `--yolo` for
  Bypass, `-q` for the first message, `chat --resume <id>` to continue; no
  fork). Hermes cannot be told a session id, so the row is linked to the
  spawn by folder and the start time Hermes's id carries (`sessionlink`'s
  heuristic match, as Codex's). Caprock-started sessions are controllable;
  observed ones are not (rule 7). When no model is configured the catalog
  offers the user's own `hermes model` as the step, typed in a shell tab,
  never run; Caprock only checks whether the key is set and never enters a
  credential.
- **The mark is ours.** No Nous Research logo is licensed for use here, so
  Hermes gets a glyph drawn in the repo (a winged H) and a teal of our own.

**Rules out:** installing Hermes shell hooks or webhooks for cost (the
database is the only place it is); pricing Hermes's tokens with Caprock's
table; writing to `state.db` in any way; folding background runs out of the
total.

**Revisit if:** Hermes starts writing usage per message (the reconciliation
can go); Hermes gets a flag that names a session's id (the link becomes
exact); a user runs several Hermes profiles (read each profile's database); or
a figure is found where Caprock's and Hermes's own `insights` disagree.

## ADR-070: A Page tab — withdrawn (2026-10-16)

**Status: withdrawn.** 0.123.0 shipped a Page tab: a web page in a native
child webview of the main window, which needed Tauri's `unstable` feature.
On macOS 27 the app then crashed twice in eight minutes (0.124.0, the
owner's machine): a WebContent process was killed by WebKit's pasteboard
check (`WebPasteboardProxy::determineDataOwner`, an `EXC_GUARD` in namespace
WEBKIT) and the UI process faulted in `WebProcessProxy::shutDown`. Drops also
stopped arriving once the dashboard became a child webview, and ⌘-click
opened links inside instead of in the user's browser, which the owner
rejected: the default browser stays the default (owner, 2026-10-16). 0.124.1
removes the Page tab and the `unstable` feature. A return needs the crash
understood first, and links stay in the default browser unless the user
chooses otherwise.

*Followed by [ADR-075](#adr-075--the-in-app-browser-returns-as-a-window-of-its-own-over-the-tab-off-until-the-user-turns-it-on)
(2026-10-17): the crash traced, and the browser back as a window of its own,
off until the user turns it on.*


---

## ADR-071 — Chats are a kind of session: marked, listed apart, started in one tap, read as a conversation

**Date:** 2026-10-16 · **Status:** accepted (owner, 2026-10-16, translated:
"everyone asked for it, me too" — plain chats on the phone that are stored,
with the files they produce viewable; Quick chat is one button with at most a model choice; chats stored
separately, marked, counted, hideable and searchable; sync with Claude and
ChatGPT later). Screens: [04-ui.md § Chats](04-ui.md#chats); routes and DDL:
[03-contracts.md § Chats](03-contracts.md#chats-http).

**Context (the audit, before this change).**

- **Quick chat** (⌥⌘N, the sidebar, the + menu, the palette in the app; the
  Now screen's button in the browser) sent `POST /v1/agents {chat: true}`. The
  daemon made one folder per chat, `<data_dir>/chats/<YYYY-MM-DD-HHMMSS>[-N]`
  (`agents.newChatDir`), and passed `chats/` as `--add-dir`. In the app it
  opened a vendor/model chooser first (QuickChatSheet, last choice in
  `caprock.quickchat`); the chat then opened as a **terminal** tab under
  "Outside projects", titled "Quick chat · <model>".
- **The `chats/` folder** was swept of empty folders after 24 hours with no
  session. Nothing in the database said a session was a chat: the store
  labelled the project `chat · <date>` and the UI recognised one by its path
  (`isQuickChat`).
- **The phone home's composer** ("Ask, or jot something down… / Start chat")
  always started in a project; an empty field opened the New chat sheet, which
  required one. A controller was refused `chat` (ADR-034's spawn rule), so a
  phone could not start a plain chat at all.
- **ChatView** (WP-14) was the conversation view of any session: the Session
  screen's Chat tab, the app's Chat toggle, an observed pane.
- **Session lists** (`GET /v1/sessions`: Now, the sidebar, the phone's
  Continue) mixed chats in with work. There was no list of chats, no count,
  search or archive, and removal was machine-only (ADR-037).

**Decisions.**

- **A flag on the session, and an archive time.** Migration 0059 adds
  `sessions.chat` and `sessions.archived_at` and backfills `chat` from the
  folder name, so chats from before the change are chats. `Spawn` marks a
  session whose folder is one of Caprock's chat folders (`IsChatDir`: a direct
  child of `chats/`), including a chat resumed in place. The path check stays
  in the UI for a row the daemon has not marked yet.
- **Listed apart.** `GET /v1/chats` lists chats newest first, with a search,
  an archived view and the counts; `GET /v1/sessions?chats=exclude` is the
  work list (Now, the phone's Continue), and the sidebar shows a chat only
  while it has a tab or waits on the user. A chat is titled by its name, else
  its first message.
- **One tap.** Quick chat starts at once on the remembered model (or the
  default), wherever it is offered: ⌥⌘N, the sidebar, the phone home's empty
  field, the Chats screen. A compact model chip (vendor · model) changes the
  remembered choice; the app keeps "Quick chat with…" for the full chooser.
  This replaces the 2026-10-12 decision that Quick chat opens the chooser first.
- **A chat is read as a conversation, never a terminal.** `#/chats/<id>` is
  ChatView with a messenger's field; in the app a chat tab opens on ChatView
  (the Terminal toggle stays). An ended chat can be continued in place
  (`--resume` in its own folder).
- **Files.** `GET /v1/chats/{id}/files` lists the chat folder (no dot names,
  no `node_modules`, no symlinks, at most 500); `GET /v1/chats/{id}/file`
  serves one, at most 50 MB, only inside the folder after symlinks are
  resolved. Everything but PDF is served with `nosniff` and a CSP of
  `default-src 'none'` plus `sandbox`; the viewer renders Markdown with the
  dashboard's reader, HTML in an iframe with `sandbox=""` (no scripts, no
  same origin) and the same CSP in its `srcdoc`, PDF in the browser's own
  viewer, images as images. Every file can be downloaded.
- **Amends ADR-034 (the phone).** A controller may start a chat (`chat: true`
  with no folder: the daemon picks it) and continue one in its own chat
  folder. `command` and `args` stay refused, and a chat with any other folder
  is refused.
- **Amends ADR-037 (removal).** For chats only, a controller may archive
  (`PUT /v1/chats/{id}/archived`) and delete (`DELETE /v1/chats/{id}`).
  Delete is confirmed in the UI, stops the chat's process only when Caprock
  started it (rule 7: a live chat Caprock does not hold is a 409), tombstones
  the row as ADR-037 does, and removes the chat's folder when no other session
  uses it. Work sessions stay machine-only.

**Rules out:** a separate table for chats (a chat is a session, and every
screen that reads sessions keeps working); telling a chat by its path alone
(a moved data dir or a renamed folder would lose it); serving a chat's HTML
with scripts or the dashboard's origin; deleting a chat folder another
session still uses; syncing with Claude.ai or ChatGPT now (an open question,
[OQ-22](12-risks.md)).

**Revisit if:** users want chats in a project folder of their choosing (then
the flag is set on spawn, not derived from the folder); a chat's files need
scripts to be useful (an opt-in per file, never by default); or the sync in
OQ-22 is decided.

*Amended 2026-11-05 by [ADR-091](#adr-091--new-chat-asks-who-works-and-where-a-chat-may-run-in-a-folder-the-user-picked-marked-by-the-request-and-a-folder-may-be-labelled-work-or-personal):*
a chat may run in a folder the user picked; the flag is then set on spawn
(`chat: true` with a `cwd`), as *Revisit if* above foresaw, and a
continuation of a chat inherits it.

*Amended 2026-10-17 by [ADR-074](#adr-074--chats-from-claudeai-and-chatgpt-are-imported-from-an-export-the-user-downloaded-never-synced):*
a chat may also be a conversation imported from a Claude.ai or ChatGPT
export — a session with no folder and no process, read-only.

---

## ADR-072 — AI;DR: one answer squeezed by the user's own agent CLI, on a tap, cached

**Date:** 2026-10-17 · **Status:** accepted (owner, 2026-10-17). Route and
DDL: [03-contracts.md § AI;DR](03-contracts.md#aidr).

**Context.** On the phone an agent's answer is often a screen or more of
prose, read standing up. The owner asked for a button under an answer,
"AI;DR", that squeezes it to at most two short sentences. Caprock already
knows which events are answers (`/v1/notes`, a brain drop) and already
calls the user's own `claude` headlessly for Second Brain (ADR-063), with
hooks off and no session written.

**Decision.**

- **A separate call, never the session.** `POST /v1/events/{id}/tldr` runs
  Second Brain's runner (`brain.ClaudeRunner`, the flags in ADR-063) as a
  plain-text request: no `--json-schema`, the AI;DR instructions as the
  system prompt, the answer on stdin, Haiku (the cheapest model Second
  Brain uses). Nothing is typed into the session, its transcript is not
  read or written, and `--no-session-persistence` leaves no transcript of
  the call, so ingest never sees it as a session.
- **Only on a tap.** No answer is squeezed in the background or ahead of
  time; the call happens when the user presses the button, and only for
  that answer.
- **The prompt.** The answer's own language, at most two sentences and 220
  characters, decisions, numbers and the next action kept, no preamble. An
  answer under 280 runes is its own TL;DR and makes no call. One over
  12,000 runes is sent as its first 4,000 and last 8,000: an agent says
  what it did first and its result and next step last, and the middle is
  the detail a TL;DR drops.
- **Kept, and called once.** The reply is kept in `event_tldr` (migration
  0060) with the model and the cost claude reported, so a second tap makes
  no call; taps on the same answer while its call runs share it. A failure
  keeps nothing. A kept row goes with its event.
- **Which agent CLI.** Claude Code, found as Second Brain finds it; without
  it the route answers `503` and says so. Second Brain reads with claude
  only, so AI;DR does too.
- **The phone.** A paired controller may call it (amends ADR-034's
  `controllerRoutes`): it reads an answer the phone already shows and
  writes only Caprock's own cache. A viewer may not, because each tap spends
  the user's claude.
- **Rule 4.** The answer goes to the user's own `claude`, that is to
  Anthropic under the user's own login, where the session that wrote it
  already went. Nothing is sent to Caprock, and nothing leaves without the
  user's tap.

**Rules out:** typing a "summarise that" into the live session (it would
cost the session's context and change its transcript); squeezing answers
ahead of time (spend nobody asked for); a model of Caprock's or an API key
of its own (the user's login is the only one); sending the answer anywhere
but the user's own agent CLI.

**Revisit if:** users want AI;DR from another agent's CLI (Codex, Gemini),
which would mean Second Brain's runner learning it first; the two-sentence
form proves too short for the answers people squeeze; or Claude Code's
`-p` flags change in a way the runner's checks in ADR-063 no longer cover.

**Amended 2026-10-21:** the phone's AI;DR button went with the latest
answer's card (owner: unused and in the way). The endpoint and its cache
stay; no screen calls them now.

---

## ADR-073 — Report a bug: on a click, to caprock.dev, never GitHub; the sheet names every field

**Date:** 2026-10-17 · **Status:** accepted (owner, 2026-10-17)

*Amends [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine),
[ADR-034](#adr-034--a-phone-the-owner-chooses-can-work-on-sessions-and-nothing-else)
and rule 4's wording; follows [ADR-062](#adr-062--caprock-may-ask-a-question-and-the-user-may-send-the-answer-to-caprockdev).*

**Context.** The owner, 2026-10-17 (translated): a bug report the user can
type or dictate with the phone keyboard, attach a few screenshots, and send
to Caprock support — not a GitHub issue, because it may contain personal
data; an optional email so we can reply, and those emails later make a list
of customers. Until now the only way to report was *Send feedback*, which
composes a GitHub issue the user submits in public (04-ui.md § Feedback), and
a phone had no way at all. Rule 4 allowed one message to caprock.dev, a
survey answer (ADR-062); a bug report is the second of the same kind: one
message the user writes to us and sends with a click.

**Decision.**

- **A bug report goes to Caprock support at caprock.dev, never to GitHub.**
  The sheet (`components/BugReportSheet.tsx`) sends through `POST
  /v1/support` to `https://caprock.dev/api/support`, only when the user
  presses **Send to support**. The site keeps it privately; nothing about it
  is public.
- **The sheet names every field before the button**, word for word: *Sent to
  Caprock support (caprock.dev), not GitHub: your text, the screenshots you
  attached, your email if given, Caprock version and OS. Nothing else — no
  transcripts, no logs.*
- **What is sent is fixed by the daemon** (`internal/api/support.go`): the
  text (1–8,000 characters), up to three PNG, JPEG or WebP screenshots (each
  at most 4 MB, 8 MB together, the type checked against the bytes), the
  email when typed, and the two fields the sheet names that the daemon adds:
  the version and `GOOS/GOARCH`. The body is rebuilt from those fields, so
  nothing else the page might add rides along. No identifier, path,
  transcript or log.
- **Screenshots are made small on the device.** Each is drawn at most 1600 px
  on the long side and re-encoded as JPEG at 0.85 before it is sent, so a
  report from a phone on mobile data is hundreds of kilobytes, not
  megabytes.
- **Allowed for a paired phone that controls, and the machine** (amends
  ADR-034): the phone is where a bug is often met and its keyboard is where
  it is dictated. It acts on no session and changes nothing on the machine.
  A viewer cannot send one.
- **The email is optional and only what was typed.** It is how support
  replies, and the owner keeps those addresses as a customer list; the sheet
  says the email goes, and leaving it empty sends none.
- **Offered** from the phone bar's **+** menu and, on a computer, from ⌘K
  *Report a bug…* (no new shortcut). *Send feedback* stays as it is for a
  public GitHub issue. *Amended 2026-10-21:* the phone bar and its **+**
  menu were removed (owner: unused and in the way); ⌘K is the one entry,
  and `POST /v1/support` still takes a controller phone's report.
  *Amended 2026-12-06 (#1293, #1294):* *Send feedback* no longer only opens
  a public GitHub issue. Its dialog, *Message the developer*, chooses
  between *Message Dima*, the default, which sends through this same route
  — the words with their kind in front, the screenshots attached, and an
  email in `email` or a Telegram name as a last line of the text, only if
  typed — and *GitHub issue*, which opens one as before. Nothing new
  leaves the machine: the line above its button names what goes. In about
  200 installs a month nobody outside had filed an issue, and the owner
  wanted people to be able to write to him directly.

**Rules out:** filing it as a GitHub issue (public, and a report may hold
personal data); attaching anything the user did not pick — a transcript, a
log, a crash dump, a session id; a background retry or an offline queue (a
failure is shown and the form kept); logging the text, email or images on
the daemon; reusing this route for anything but a report the user typed and
sent.

**Revisit if:** support needs diagnostics a report cannot carry today (then
each is a named line on the sheet the user can untick, as Feedback's
*Include diagnostics* is, and a new decision); reports arrive that the site
cannot keep private; or the limits stop fitting real screenshots.

---

## ADR-074 — Chats from Claude.ai and ChatGPT are imported from an export the user downloaded, never synced

**Date:** 2026-10-17 · **Status:** accepted (built on the owner's ask,
2026-10-16 and 2026-10-17, translated: Caprock's chats and his Claude.ai and
ChatGPT conversations in one place — "try to build chat sync"). Amends
[ADR-071](#adr-071--chats-are-a-kind-of-session-marked-listed-apart-started-in-one-tap-read-as-a-conversation).
Research and sources: [OQ-22](12-risks.md). Contract:
[03-contracts.md § Chats](03-contracts.md#chats-http); screen:
[04-ui.md § Chats](04-ui.md#chats).

**Context.** A sync needs something to read the conversations from. As of
2026-10-17 neither Anthropic nor OpenAI offers a supported API that reads a
consumer account's chat history: the Claude API is stateless, and OpenAI's
Conversations API holds conversations made through its own Responses API.
The only programs that read claude.ai chats use the web app's private,
undocumented endpoints, and both companies' consumer terms forbid exactly
that — Anthropic's any access "through automated or non-human means"
without an API key or explicit permission, OpenAI's to "automatically or
programmatically extract data". What both do offer is a self-service
export: the user asks, the service emails a link, the user downloads a zip
whose `conversations.json` holds every conversation. Neither documents that
file; open-source readers agree on its shape.

**Decisions.**

- **Import, not sync.** *Import from Claude.ai or ChatGPT…* on the Chats
  screen takes the export's .zip, or the conversations.json from inside
  it, and `POST /v1/chats/import` reads it on this machine
  (`internal/chatimport`). Nothing is sent anywhere and no account is
  signed in to (rule 4); the user fetched their own data from the service
  themselves, by the route the service offers.
- **An imported conversation is a chat** (ADR-071: a chat is a session):
  `chat = 1`, ended, not Caprock's, no folder, its service as `agent`
  (`claude.ai`, `chatgpt`) — so the list shows the service's mark and
  name, the search, archive, rename and delete work unchanged, and a
  paired phone reads it as it reads any chat. Its messages are `turn.user`
  and `turn.assistant` events, so the conversation view and the session
  search read them as they read Caprock's own.
- **Read-only.** Nothing can be typed into it and it cannot be continued
  here: the conversation lives on the service, and the copy says to carry
  it on there. It has no *Files*.
- **Counted by nothing.** No tokens, no cost, no `session_stats` or daily
  row, and its events are `internal`, the flag every aggregate already
  leaves out. A conversation held on claude.ai is not work done on this
  machine, and a 2024 chat must not move a 2024 day's activity.
- **Deduplicated by the service's ids.** The session id is the source and
  the service's conversation id; each event's key is the service's message
  id. Importing a newer export adds only the new messages; one the user
  deleted in Caprock keeps its tombstone and is not imported again.
- **The branch the service shows.** Both exports keep edited and retried
  messages as a tree; the import reads the path to the current message
  (`current_leaf_message_uuid`, `current_node`), not the abandoned
  versions. Thinking, tool calls, system and tool messages are left out;
  an attachment is named, an image is `[Image]`.
- **No migration.** `agent`, `native_id`, `chat` and `events.internal`
  already say everything; 0061 was reserved and is not used.
- **Machine only.** An export holds every conversation of an account; a
  paired device reads imported chats but cannot import.
- **Codex.** Codex CLI sessions on this machine are already observed from
  their rollout files ([19-codex.md](19-codex.md)). A Codex session started as a chat (Quick
  chat on Codex) is already a chat; a Codex session started in a project
  is work, and stays in the work lists. Showing every Codex session in
  Chats would mix work into a list for asking things, so they are not
  copied there. Codex cloud tasks are not on this machine; whether a
  ChatGPT export carries them is not known (OQ-22).

**What a live sync would need later.** A supported, documented read API for
consumer conversations, or written permission from the company, before any
code; then an integration the user turns on, off by default, revocable,
saying what it reads and where it goes (rule 4, ADR-047), with the account's
credential kept as other integrations keep theirs. Writing a Caprock chat
back to the service is a separate question with the same precondition.
Until then a newer export imported again is the way to bring a list up to
date.

**Rules out:** reading claude.ai or chatgpt.com through their web apps'
private endpoints, a browser session's cookies or a scraper (the terms
forbid it, and it breaks without notice); sending the export anywhere;
treating an imported conversation as spend or activity; a new table for
imported chats.

**Revisit if:** either company publishes a history API or a documented
export format; an export's shape changes so that real exports stop
importing (the fixtures in `testdata/chatimport` are synthetic); or users
want an imported conversation continued in Caprock (then a new chat seeded
with it, never a write to the service).

---

## ADR-075 — The in-app browser returns as a window of its own over the tab, off until the user turns it on

**Date:** 2026-10-17 · **Status:** accepted (owner's wishlist, 2026-10-16/17) · beta

*Follows [ADR-070](#adr-070-a-page-tab--withdrawn-2026-10-16), which withdrew
the Page tab after two crashes on macOS 27; that decision asked for the crash
to be understood first. It is, as far as two crash reports and WebKit's
source allow, below.*

**Context.** The owner wants a web page inside Caprock again (2026-10-16/17,
translated): ⌘-click keeps opening the default browser; a chooser of
installed browsers on another chord offers *Open in Caprock*; *New browser
tab* in the app's menu, marked as a browser; ⌥← ⌥→ between tabs; a new tab
starts in an address box, and plain words search DuckDuckGo unless another
engine is chosen; switching away and back keeps the page exactly where it
was; a link that opens a new window opens a new Caprock tab; the clipboard
works in pages and key combinations reach them. 0.123.0's Page tab did most
of this in a child webview of the main window and was withdrawn in 0.124.1.

**Root cause of the 0.124.0 crashes (evidence).** Two incidents on the
owner's machine, 2026-10-16 15:09:08 and 15:17:24 (macOS 27.0.1, 26A434;
`~/Library/Logs/DiagnosticReports/Retired/`, read only). Each is a pair of
reports from the same second:

- `ExcUserFault_caprock-app-…ips`, a *simulated* fault (`is_simulated: 1`):
  `EXC_GUARD`, `GUARD_TYPE_USER`, namespace 31 (`WEBKIT`), from
  `os_fault_with_payload` in `WebPasteboardProxy::determineDataOwner`, called
  by `WebPasteboardProxy::getPasteboardChangeCount`, a synchronous message
  from a WebContent process (`WebProcessProxy::didReceiveSyncMessage`).
- `caprock-app-…ips`, the real one: `EXC_BAD_ACCESS` (`SIGSEGV`) at address
  0 on the main thread, in a reply handler being cancelled:
  `WebProcessProxy::didClose` → `processDidTerminateOrFailedToLaunch` →
  `WebProcessProxy::shutDown` → `AuxiliaryProcessProxy::shutDownProcess` →
  `IPC::Connection::invalidate` → `cancelAsyncReplyHandlers` → the
  `sendMessageImpl` reply lambda → a null dereference.

WebKit's `determineDataOwner` (Source/WebKit/UIProcess/Cocoa/
WebPasteboardProxyCocoa.mm) looks the page id up with
`WebProcessProxy::webPage(pageID)` and fails a `MESSAGE_CHECK` — which
terminates the web process — when "the incoming web page ID doesn't
correspond to any page currently known to the UI process". So the chain is:
a WebContent process asked about the pasteboard on behalf of a page the UI
process had already let go of; WebKit killed that process; and the UI
process — Caprock's own — crashed cancelling a reply still pending for it.
The first fault is WebKit doing what it is built to do; the second is a
crash in WebKit's own clean-up path, inside our process.

The page the UI process no longer knew was, by every sign, a Page tab's
webview being closed: 0.124.0 closed a page five minutes after its tab went
behind, on its tab's close, and on every dashboard reload, while its
WebContent process could still be running script (a pasteboard change count
is asked on focus, selection and editing). The incidents came 12 and 8
minutes after launch, both past that five-minute timer. This is the most
likely trigger, not a proven one: the reports carry no Caprock frame (the
binary is stripped) and the WebKit message ring buffer holds message numbers
without names. What is certain is the shape — a page closed or replaced
under a live WebContent process takes the whole app with it, because every
webview's UI-process side lives in Caprock's process.

The lost drops had their own cause, already fixed in 0.124.1: with a child
webview the dashboard is a child of the window, and Tauri reports a drop as
the webview's event, which no one heard (shell.rs `listen_for_drops` now
hears both).

**Decision.**

- **A window of its own per page, never a child webview.** Each browser tab's
  page is a separate top-level `WebviewWindow`, `browser-<id>`
  (`app/src-tauri/src/browser.rs`), borderless, without shadow or taskbar
  entry, laid over the tab's content box. On macOS it is a child *window* of
  the main one (`addChildWindow`, through Tauri's `parent`), so it moves with
  it; on Windows an owned window and on Linux a transient one, which the
  shell moves when the main window moves or resizes. Tauri's `unstable`
  feature stays off, the main window keeps exactly one webview (found by
  `get_webview_window`, its drops heard where they always were), and the
  dashboard draws the tab, its toolbar and the address box.
- **Never close a busy page.** A page is closed only with its tab, when the
  in-app browser is turned off, or when a reloaded dashboard no longer has
  its tab — never on a timer — and then it is hidden, sent to `about:blank`,
  and closed 1.5 s later (`DRAIN`), so its WebContent process has finished
  with the page before the UI process lets go of it. A dashboard reload only
  hides the pages; the tabs that come back show theirs again, at the same
  place, and the dashboard's `retain` closes the rest.
- **Off by default.** Settings → *In-app browser (beta)*. Until it is on, no
  page window is ever created: *New browser tab* says where to turn it on,
  and a link asked for in Caprock opens in the default browser.
- **⌘-click is the default browser's.** Unchanged (ADR-070's amendment). The
  link chooser (`feat/link-open-chooser`) adds *Open in Caprock* through two
  names from `ui/src/lib/browsertab.ts`: `caprockEntry()` (null while off)
  and `openInCaprock(url, sessionId?)`.
- **Opened from** File → *New Browser Tab* (macOS; a globe, `NativeIcon::
  Network`, no key — ⌘T is New shell), ⌘K and the + menu (*New browser
  tab*), an address typed into ⌘K, and a page's own new window (target=_blank,
  `window.open`), which becomes another browser tab instead of a popup.
- **A new tab starts in its address box.** Enter goes to an address, or
  searches anything else with the engine chosen in Settings: DuckDuckGo by
  default, or Google, Bing, Brave Search, Startpage.
- **Keys.** While a browser tab is in front, ⌥← ⌥→ step to the tab before
  or after, outside a text field, where they stay word jumps; off macOS
  Alt+← → are every browser's Back and Forward, so the keys there are
  Ctrl+PageUp and Ctrl+PageDown, as in Chrome, Edge and Firefox (rule 12;
  `keys()` spells them so). ⌘L (Ctrl+L) puts the cursor in the address box,
  ⌘W closes the tab. Every other key reaches the page while it has the
  keyboard. The page reads the browser keys through one script of the
  shell's (`KEYS_SCRIPT`), which hands each over as a navigation to
  `caprock-browser:<key>` that the shell refuses and passes on; the
  dashboard reads the same keys (`browserKey`) when it has the keyboard.
- **The page stays where it was.** Switching tabs hides the window and shows
  it again; it is never reloaded or unloaded behind.
- **The clipboard** is the window's own WebKit/WebView2 clipboard with the
  app's Edit menu (⌘C ⌘V ⌘X ⌘A), and `navigator.clipboard` works as in a
  browser window, since the page is the key window's only webview.
- **A stranger to Caprock**, as before: no capability names `browser-*`, so
  every command is refused to it even on `127.0.0.1` (`cargo test` checks
  each); its data store is non-persistent and its own (no cookie shared with
  the dashboard, nothing on disk, so no login survives a quit); it follows
  only http, https and the documents a page makes for itself; a download
  goes into Downloads and is never opened.
- **An agent waiting on you** while a browser tab is in front gets a strip
  over the page naming it with *Go*, and whatever plays in the page is
  paused (Settings, on by default). This is #618's *watch YouTube while
  agents work* idea for any page; the YouTube-only tab is not built.

**Rules out:** child webviews (`Window::add_child`, the `unstable` feature);
closing a page on a timer; ⌘-click opening anything but the default browser;
a page reaching any Caprock command; turning the in-app browser on for
anyone who did not.

**Not verified.** No real Tauri run of a browser tab was made for this
decision: the app cannot be driven headless here, and the owner's installed
app is not touched. The Rust and UI tests cover the commands, the ACL, the
keys and the tab's behaviour; that a child window follows the main window
on Windows and Linux, that Wayland honours the position (it may not: a
Wayland client cannot place its windows), and that `navigator.clipboard`
and drops behave in the page's window are to be checked by hand before the
beta label goes.

**Revisit if:** a crash with the same shape recurs with the in-app browser
on (then pages move to a helper process of their own, out of Caprock's UI
process, and lose the overlay: a window in another process cannot be a
child of ours); people need to stay signed in to sites (a persistent store
of the browser's own, kept apart from the dashboard's); or Wayland users
find the page beside the tab rather than over it.

**Amended 2026-10-21 — Phone mode.** Asked for a front-end developer who
checks a local site the way a phone shows it (the mockup's variant A,
approved by the owner; the grid of several devices and *open on my phone*
are not built). A **Phone** button on the browser tab's toolbar, and ⌥⌘R
(Safari's own Responsive Design Mode key; Chrome's ⇧⌘M is Mail here) —
Ctrl+Alt+Shift+D off macOS, since Ctrl+Alt+Shift+R is GNOME's screencast and
Ctrl+Shift+M is Mail (rule 12; a browser tab's key, never an app chord, so a
terminal keeps it):

- **The page's own window is the device's page area,** not a scaled
  picture: the dashboard draws a simple frame (status bar, the browser's
  bars, the home indicator) and lays the page's window over the area they
  leave, at the device's size in logical pixels, so media queries,
  `innerWidth`/`innerHeight` and `100dvh` read the device. When the phone
  does not fit the tab, the page area alone is drawn in a thin rim; when even
  that does not fit, it ~~keeps its size and runs past the tab's edge with a
  line saying so. It is never scaled~~ is drawn smaller to fit and the page
  zoomed out by the same factor, so it still lays out at the device's width
  (amended 2026-10-23: a native window is not clipped by the tab, and the
  true-size page area drew over the status bar and the Dock). Checked the
  same day in the real macOS app: the shell, too, shows a page window only
  while its box is inside the main window and once the page has something
  to show, so neither a shrinking window nor a new tab on a dead address
  flashes a page past the window or a white rectangle (21-app.md § When a
  page window shows).
- **Devices:** iPhone 16 (393×852 @3), iPhone SE 3rd gen (375×667 @2),
  Pixel 9 (412×923), Galaxy S24 (360×780), and a custom W×H page. The
  screens are sourced; every bar height is an estimate, marked *est.* in the
  UI and open in [OQ-23](12-risks.md#open-questions). Rotate swaps the sides;
  *Bars scrolled away* is a second, hand-picked size.
- **User agent** per device (iOS Safari's, or Chrome on Android's reduced
  one), changed in place — WKWebView `customUserAgent`, WebView2
  `Settings.UserAgent` (its own read first, to give back), WebKitGTK
  `user-agent` — and the page reloaded. Not a new window: a rebuilt page
  would lose its non-persistent store, and with it a login.
- **Touch** (`TOUCH_SCRIPT`, in every page, dormant until a phone's agent or
  the shell turns it on): the mouse becomes touch-type pointer events aimed
  at the element pressed, the real mouse events are kept from the page, and
  a drag over something that scrolls on that axis (and whose `touch-action`
  lets it) becomes a scroll with momentum after a `pointercancel`; a tap is
  a click, a drag is not; `maxTouchPoints` reads 5. Approximate on every OS:
  no TouchEvents, `:hover` still applies, the momentum is the script's. On
  Windows WebView2's own DevTools emulation would be truer and is not wired
  yet.
- **Not emulated, and said so** behind the bar's **?** per OS:
  `devicePixelRatio`, the engine, meta viewport and pinch zoom, safe-area
  insets (`env()` reads 0), the on-screen keyboard.

Still beta and off by default. Verified: Rust and UI tests, the frame and
the rectangle handed to the shell in a headless browser, and the touch
script driven by a real mouse in headless Chromium and WebKit. Not verified:
a real Tauri run of the page window at the device size, and the agent change
on Windows and Linux (compiled in CI only).

**Amended 2026-10-22 — Phone preview in one click.** Phone mode took four
steps (the setting, a new browser tab, the address, *Phone*), too many for a
front-end developer who wants her local site as a phone shows it (the owner's
approved mockup). A local dev server's address printed in a terminal now gets
*Preview on phone*, and ⌘K has *Preview on phone…*; either opens the page in
a pane split beside the terminal, in Phone mode with Touch on. Two rules of
this ADR bend for that pane alone, marked `preview: true`: it **may be
split** (beside a terminal, never another page), and it **shows with the
setting off** — the click on a page the user's own terminal printed is the
consent, as picking *Caprock browser* in the link chooser is. The setting is
not turned on: every other way to a page still needs it. Only local
addresses get the button (rule 4: nothing is fetched that the user did not
point at; nothing is probed or stored). Verified: UI tests, and the button
and the split in a headless dashboard with the shell stubbed; not verified:
a real Tauri run of the preview's page window.

**Amended 2026-10-22 — Side by side.** The same local page on three phones
at once (iPhone SE, iPhone 16, Pixel 9; the owner's approved mockup), so a
front-end developer sees every width after one save. Each phone is a page
window of its own rather than three frames in one: an iframe in the
dashboard would put a stranger's page inside the dashboard's origin and
webview, which this ADR exists to avoid, and one window cannot hold three
layouts. The cost is a WebContent process per extra phone (about 16 MB on a
small page, measured), so the two extras exist only while the toggle is on.
The phones are drawn smaller than life; the page window is zoomed out by the
same factor so the page still lays out at the phone's CSS width — zoom, not
a smaller viewport. The *cut off* mark comes from a read-only script the
shell evaluates with a callback (`measure`), never from the page calling
the shell, so it adds no way for a page to reach Caprock and fakes nothing
but its own mark. Not verified in the app: the zoom and the callback on each
engine.

*Amended 2026-10-27 by [ADR-087](#adr-087--a-local-dev-server-opens-on-a-real-phone-on-the-same-wi-fi-through-a-one-origin-proxy-behind-a-link):*
*open on my phone*, not built when phone mode was, is built: a button on the
device bar shares a local dev server's origin on the Wi-Fi behind a link,
shown as a QR.

---

## ADR-076 — Private modules: a slot opened by a signed admin key, holding nothing of its own

**Date:** 2026-10-17 · **Status:** accepted (built on the owner's ask,
2026-10-17, translated: tools of his own should run inside the Caprock app,
open only to an admin key, and never be published or put in a public
repository). Contract: [03-contracts.md § Private modules](03-contracts.md#private-modules-v1admin-xid-v1xiddocs);
DDL: [§ Module documents DDL](03-contracts.md#module-documents-ddl-migration-0061);
screen: [04-ui.md § Private modules](04-ui.md#private-modules).

**Context.** The owner wants private tools inside the app: screens of his own,
with their own data, drawn as one more Caprock screen. This repository is
public and Apache-2.0, so whatever is in it is everybody's, and a check in
it can be deleted by anyone who builds it. A private tool therefore cannot
be *in* the build behind a check; the build can only carry a generic way to
host one that is installed separately. Such a slot is also something a team
could use to run private screens of its own.

**Decisions.**

- **The slot holds no module.** The public build verifies a key, installs a
  module from a local folder, serves its pages and gives it a store. It names
  no module, ships none and downloads none. Patching the key check out of the
  public code opens nothing, because there is nothing to open: the key decides
  who may install and open a module; not having the files decides the rest.
- **An admin key is signed, unlike the Premium key.** `CRA1.<payload>.<sig>`:
  `payload` is base64url (no padding) of `{"v":1,"sub":…,"role":"admin",
  "modules":[…],"iat":"YYYY-MM-DD"}`, `sig` is base64url of an Ed25519
  signature over the ASCII bytes of `payload`. The raw public key is compiled
  in (`internal/modules`); the private key is never in this repository, its
  CI or any file. The Premium key stays unsigned ([ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more)):
  the two are stored apart and neither grants the other.
- **One field takes both keys.** Settings → License, and `caprock license
  set`, recognise the `CRA1.` prefix and store the key as `admin_key` through
  `PUT /v1/admin`, which refuses a key that does not verify. There is no field,
  tab, row or hint for modules anywhere until a valid key is stored; then the
  licence field says so, with a way to remove it.
- **Install is from a folder on this machine.** `caprock module install <dir>`
  copies a folder holding `module.json` (`id`, `name`, optional `version`) and
  `index.html` into `<data dir>/modules/<id>/`, replacing an older copy whole.
  The key must name the module. Links inside the folder are refused, and the
  daemon serves the files through `os.Root`, so nothing outside the module's
  folder is ever served as part of it. `caprock module` is hidden from help.
- **Shown as a screen with the app's theme.** Each installed module the key
  names gets a sidebar row in the app and a nav pill in the browser, opening
  `#/x/<id>`: a frame on `/x/<id>/`, served by the daemon on the dashboard's
  origin. The host puts `data-theme`, `color-scheme` and every `--color-*` and
  `--font-*` token on the frame's `<html>` and posts them as a
  `caprock:theme` message, on load and on every palette change; the page's
  URL carries `?theme=light|dark` for the first paint.
- **A small store, refused without the key.** `/v1/x/<id>/docs/{collection}`
  and `…/{docId}`: get, list, set, update (top-level merge, null removes) and
  delete JSON objects up to 1 MB in `module_docs` (migration 0061). Every
  route answers 403 unless the stored key verifies and names `<id>`.
  Removing a module's files keeps its documents.
- **Same origin is deliberate.** A module is the key holder's own code,
  installed by them; on the dashboard's origin it calls the API the app
  itself uses (for instance to start an agent in a project) with no token of
  its own. A module is as trusted as the person who installed it.
- **The machine's alone.** `/x/` is outside `/v1`, which the pairing gate
  serves to anyone as the dashboard's files, so every module handler checks
  `isLocal` itself; `/v1/admin` and the store are not paired-device routes.
  A paired device sees no module and cannot set a key.
- **No expiry in the key.** The issuer re-issues a key to change what it
  names; a key is revoked on a machine by removing it there.

**Rules out:** a module in the public repository or its releases; downloading
a module from anywhere; an unsigned admin key; a locked tab or teaser shown
without a key; a module reachable from a paired device (*amended 2026-10-21,
below: from a controller, it is*).

**Revisit if:** a module must be reachable from the phone (it would get its own
paired-device decision — *taken 2026-10-21, below*), a module from someone
else's hands needs isolation (a sandboxed, cross-origin frame and a scoped
token), or keys need to expire.

**Amended 2026-10-21: a controller phone works in a module.** The owner's ask
(2026-10-21, translated): *"I really want my private module to display
correctly on my phone, so I can do approvals and reviews from the phone
too."* The decisions:

- **Who.** A paired device the owner made a controller
  ([ADR-034](#adr-034--a-phone-the-owner-chooses-can-work-on-sessions-and-nothing-else))
  may read `GET /v1/admin` (the state the machine sees, which never carries
  the key), load `/x/<id>/…` and use `/v1/x/<id>/docs/…`, for the modules the
  key opens, over the network listener and through the relay alike. A viewer
  gets `403` on all of it and is never shown a module; a device that has not
  paired gets `401` on `/x/` too, which is no longer served to strangers as
  the dashboard's files. `PUT` and `DELETE /v1/admin` and `caprock module`
  stay on the machine whatever the role. The gate decides (`controllerRoutes`,
  and `deviceMay` for `/x/`), and every module handler checks again
  (`moduleCaller`): the machine, or a controller that is not waiting to be
  allowed. A request a proxy relays onto loopback is a device, as before.
- **How the page runs on a phone: built by the dashboard, in a sandboxed
  frame, through a bridge** (`ui/src/lib/modulebridge.ts`). A frame cannot add
  the device token to its own loads, and through the relay `/x/<id>/` on the
  page's origin is the relay page's server, not the machine. So the dashboard
  fetches the module's files with its own fetch (the token, and the relay
  channel where there is one) and builds one document: stylesheets and
  scripts as `data:` URLs, ES modules through an import map with their
  relative specifiers made whole, the theme on `<html>`, and a bootstrap first
  in `<head>`. The frame is `sandbox="allow-scripts …"` **without
  `allow-same-origin`**: its origin is opaque, so the module cannot read the
  dashboard's storage, where the device token is, or reach into its page.
  The page's `<base>` is `caprock-module:/x/<id>/`, a scheme nothing loads, so
  a relative URL still names the module's file and none leaks to the network
  or the relay page's server. The bootstrap answers the page's `fetch()` and
  `<img>` sources by `postMessage` to the dashboard, signed with a secret
  made for that frame; the dashboard forwards only the module's own paths — a
  `GET` under `/x/<id>/`, and its store — and answers anything else `403`
  without sending it, the rest of the API included.
- **Why not smaller.** A frame on `/x/<id>/` with the token in the URL would
  put a bearer credential in history and logs, and would still not reach the
  machine through the relay. A frame on the dashboard's origin could read the
  token. A service worker does not run in an opaque origin. Rewriting nothing
  and proxying every load is what the bridge is; the build only does once what
  the browser cannot route by itself (script and stylesheet sources, imports).
- **What a module gives up on a phone**, in the contract: other API routes
  (on the machine it may start an agent; on a phone it may not), `?theme=` on
  its URL (it reads `<html data-theme>` or the `caprock:theme` message),
  `localStorage`, navigating the dashboard, and import specifiers built at run
  time.

**Rules out (2026-10-21):** a module on a viewer; the admin key or install
from a device; a phone frame with the dashboard's origin; forwarding a module's
request to any route but its own.

**Amended 2026-10-22: a module may message the owner, through what Caprock
already has.** The owner's ask (relayed 2026-10-22): a private module sends
him messages through his existing Caprock bot, with buttons and replies, and
shows desktop notifications from the app. The decisions:

- **No second bot.** Telegram lets one reader call `getUpdates` per bot,
  and the bridge ([ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine))
  is that reader. So `POST /v1/x/<id>/telegram` hands the message to the
  bridge, which sends it to the **owner's own paired chat** — no other chat
  can be named — with the module's name on the first line, so the owner
  always knows which module is speaking. `/mute all` holds it back (409).
  It needs no licence or alert switch: the module is already behind the
  admin key.
- **Answers go back to the module, not to a session.** A button press or a
  text reply to a module's message is written into that module's own store
  (`telegram/<message_id>-<n>`), and the module reads it as it reads any
  document. It is never typed into a session, so rule 7 is untouched. An
  answer for a module the key no longer names is not kept.
- **Reading only as long as needed.** The bridge reads updates while a
  module message under a day old can be answered, as it does while an alert
  or two-way chat is on.
- **A notification is the app's own.** `POST /v1/x/<id>/notify` publishes a
  `notify` frame (kind `module`), which only the desktop app shows, under the
  owner's desktop notification switches (either on), titled with the module's
  name; a click opens `#/x/<id>`, a route the shell accepts only in that
  shape. The default banner style stays (owner, 2026-10-22); the
  notification stays in Notification Center like the app's others.
- **A module may tidy what it sent** (relayed owner feedback, 2026-10-22:
  approving a batch of drafts, he could not tell which cards were done).
  `PATCH /v1/x/<id>/telegram/<message_id>` changes the text or the buttons
  of a message **that module sent**, and `reply_to_message_id` on `POST`
  threads a new one under it; any other message is `404`, the same answer
  as an unknown one, so a module learns nothing about the chat beyond its
  own messages. Which module sent which message is the bridge's record in
  `telegram.json`, so it survives a restart. Presses on edited buttons go to
  the module's store like any other. A module may also **pin** one of its
  messages (`pin` on `POST` and `PATCH`, silently): it holds at most one
  pin, pinning another unpins its previous one, and it never touches a pin
  the bridge, another module or the owner made; its pin is kept in
  `telegram.json` too.
- **What is sent** (rule 4): to Telegram, the module's name and the text and
  button labels the module wrote, to the chat the owner paired, through the
  bot token he gave, as everything else the bridge sends; nothing else.
  The notification never leaves the machine.
- **What waits on the owner, inside the module's sidebar row and nowhere
  else.** The owner's ask (2026-10-22, translated): *"Not where the project
  list is. On the left there is the Ops chip with its keyboard shortcut, and
  Second Brain sits above it. One expands while the other collapses. Inside
  the Ops chip, a microscopic informer, and from there I can jump in. Nothing
  more."* So `PUT /v1/x/<id>/attention` `{count, items}` (at most eight,
  each a short label and a `#route` inside the module, never a URL) is drawn
  as *2 waiting* in the warn colour inside that row; a click unfolds the
  items, and an item opens the module at its route. The row and Second Brain
  fold as an accordion. Same callers and key as the messages above. It
  survives a restart (kept under a collection the module's own store cannot
  name, so no migration) and stops showing a day after the last report, so a
  module that stopped reporting does not keep a count up. Nothing of it
  leaves the machine; the live frame that says it changed carries nothing,
  so a viewer learns nothing of a module.

**Rules out (2026-10-22):** a module choosing a chat or a bot; a module's
answer reaching a session; a notification route other than the module's own
screen; a module's attention anywhere but its own sidebar row (no badge on
the project list, Home or the Dock), or an item opening anything but the
module.

**Amended 2026-11-30: a module is a button beside Settings, not a row.** The
owner, of a screenshot where 2nd Brain's card ran onto the *Ops ⇧⌘1* row
under it (translated): *"look how crooked this renders"*, *"Ops should move
somewhere"*. Each module is now a small square button at the end of the
sidebar footer's Settings row — its initial on an accent tile, *Ops · ⇧⌘1*
(Ctrl+Alt+Shift+1 off macOS) in its tooltip, marked while its screen is in
front — and a column of the folded footer. What waits in it stays inside its
own control: a count on the button's corner, and with items named a click
lists them in a small menu above the button, each opening the module at its
route. The accordion with 2nd Brain went with the row. Still no badge
anywhere else (04-ui.md § Private modules).

**Amended 2026-12-07: a module may publish documents to the user's agents.**
The owner's Ops module keeps a summary written for agents (`geo/summary`,
with details by date in `geo-run` and `seo-geo-analysis`), and agents had no
way to read it: `caprock mcp` had a fixed tool set and the module store
answers only the module's own screen. Now:

- **The module declares what is readable.** `module.json`'s optional
  `agents: {collections: [...], about}` names store collections by exact
  name — no wildcards, validated like the id, a bad one refuses the
  manifest. Nothing undeclared is readable, so a collection holding Telegram
  answers or anything else private stays the screen's.
- **Two read-only MCP tools, always listed** (ADR-078): `module_docs` lists
  a collection's ids, newest first, at most 100; `module_doc` reads one,
  cut at 32 KiB so the answer stays whole JSON. With no module or no
  collection, either lists the modules that publish. Every answer goes
  through the server's redaction like the rest.
- **Only what is open now.** The daemon answers for a module that is
  installed and named by the stored admin key at the moment of the call;
  every other — unknown, removed, its key absent — is the same "not found",
  so an agent on a computer without the key learns nothing of the module.
- **The machine's alone, read-only.** `GET /v1/agent-docs…` on loopback, in
  no paired device's route list; it reads the same store the screen writes
  and writes nothing. No network (rule 4): the answer goes only into the
  agent's own conversation, as every MCP answer does.

**Rules out:** an agent writing a module's documents; wildcards or "every
collection"; reading a module on a phone or linked computer through these
routes; a module listed to agents without a declaration.

## ADR-077 — A project of chosen repositories: no folder of its own, the first one is home

**Date:** 2026-10-18 · **Status:** accepted (owner, 2026-10-18, translated: "I
still can't understand how to make multi-repo projects."). Amends
[ADR-055](#adr-055--multi-repo-projects-a-folder-of-repositories-is-one-project-its-members-named-its-agents-given-each-other-repository).
Contract: [03-contracts.md § Projects and shells](03-contracts.md), *Multi-repo
projects*; screen: [04-ui.md § New project](04-ui.md).

**Context.** ADR-055 made a multi-repo project out of a folder: Continue on
`~/dev` scanned it and offered every repository there as a card. The owner
was looking at the New project dialog with `~/dev` in the field and its
thirty repositories listed under *Inside ~/dev — a click picks one*, and could
not see how to put `app-crm` and `app-notary` together: a click on a row made
that one repository a project, and the way to the cards was to press
Continue on the folder without clicking anything. Had he found it, the
project would have been worse than his intent:

- Its root would have been `~/dev`, so every agent started there reached all
  thirty repositories, not the two picked.
- `projects.root` is `UNIQUE`: `~/dev` could hold one multi-repo project, so
  `ai-advision` with `ai-foo` could not become a second one.
- Merge did the same: two repository projects in `~/dev` merged into a new
  project at `~/dev`, and two in different folders were refused unless they
  shared one below home.

**Decision.**

- **A project of repositories picked one by one has no folder of its own.**
  Its root is the first repository picked, its *home repository*, and every
  repository picked — the home one included — is a member in
  `project_repos`. It is an ordinary repository project (`kind = 'repo'`)
  that has members, so the home repository keeps its git state, its
  worktrees, its Changes and its copies as before. No column, no kind and no
  migration were added; `roots` as a new list was not needed, because
  `project_repos` already is that list.
- **Picked where?** The New project dialog's Folder step has a visible
  switch, *Put several repositories in one project*, with one line under it.
  It turns the rows into checkboxes (a folder that is not a repository is
  still gone into), keeps the picks while the field moves between folders,
  shows them as chips with the home one marked, and its button reads *Tick
  two or more*, *1 selected · tick one more*, *2 selected · Continue*. The
  second step shows the picks as cards, a Name field (the home repository's
  name when left empty) and the instructions box, and creates with
  `POST /v1/projects {repos, name?}`.
- **A folder project is every repository the folder holds.** Continue on a
  folder still offers its repositories as cards, all ticked: with all of them
  (those already in another project aside) the folder is the project, as in
  ADR-055. Untick some and it becomes a project of the ones left, with no
  folder: the first ticked is home, and the folder stays free.
- **Later, from the project's menu**: *Add a repository…* opens a sheet with
  the same folder list and checkboxes; it sends `PATCH repos` with the
  project's repositories and the ticked ones. On a plain repository project
  its own root joins the members. The project page's Repositories section
  has *Add…* beside *Edit*.
- **Merging** repository projects keeps the first one and makes its
  repository home; the others are members. Projects in different folders now
  merge.
- **Splitting** a project with a home repository lists each other member on
  its own and keeps the project itself, as that repository, under its name.
  A repository project left with only its own root after a member moved away
  is a plain project again.
- **New agent** in a project of several repositories asks *Repository*: the
  home repository first (or, for a folder project, the folder, which reaches
  every repository), then each other one. The agent starts there and gets
  the others as `--add-dir` (ADR-055, unchanged). A copy (worktree) of a
  repository that is not the home one starts from what it has checked out:
  the branch list is the home repository's.
- **The sidebar adds no rows.** Each session row names its repository where
  the branch goes (`app-notary · fix-login`). Repository rows with sessions
  under them were asked for, and are the shape the owner turned down twice:
  the sidebar mirrors the tabs, one row per session (owner, 2026-10-09 and
  2026-10-14). The project page's Repositories section is the per-repository
  view.
- **CI and the Pipeline** list each member repository on GitHub as a row of
  its own under its project (`GET /v1/repos/ci`); the release plan was
  already per repository, read from the sessions, and stays so.

**Not chosen.**

- **A new `roots` column or table.** `project_repos` already names a
  project's repositories; a second list would need a migration and a second
  attribution rule for the same thing.
- **A synthetic root** (no path, or a path under Caprock's data folder). The
  root is where agents start, where the Changes panel reads and what dozens of
  screens key a project by; a repository the user picked is a real place to
  start.
- **Making a folder project of the common parent**, as merge did. It is what
  led here: an agent in `~/dev` reaches everything, and the folder can hold
  one such project.

**Revisit if:** someone wants agents to start in a folder holding only the
picked repositories (that would be a folder Caprock makes, which this
decision avoids), or the home repository proves the wrong default and a
*Make home* action is asked for.

## ADR-078 — `caprock mcp`: a read-only MCP server on stdio, answered from the daemon's loopback API

**Date:** 2026-10-18 · **Status:** accepted (owner, 2026-10-18, after
reading how ScreenMind lets agents query it over MCP); amended 2026-10-22
(registration on an explicit click, below); amended 2026-12-03 by
[ADR-123](#adr-123--sessions-in-one-checkout-see-and-message-each-other-across-subscriptions-through-caprock):
the server's one write, `tell_session` (and `inbox`, which marks one's own
messages read), POSTs to exactly those two routes; every other tool stays
read-only. Contract:
[03-contracts.md § MCP server](03-contracts.md#mcp-server); screen:
[04-ui.md § Settings](04-ui.md#settings), *Use Caprock from your agents
(MCP)*; user docs: [docs/mcp.md](../docs/mcp.md).

**Context.** Caprock knows what the user's agents did — Second Brain's
memories, every session and the prose written in it, spend per repository,
CI, loop alerts — but an agent working in a repository cannot ask. The one
channel was the SessionStart handoff: a few paragraphs, once, at the start.
An agent that later wonders "did we decide this before?" or "which session
explained the SSO change?" has nowhere to look, and the user copies from the
dashboard into the chat. MCP is how Claude Code, Codex and the other agents
take tools from outside.

**Decision.**

- **`caprock mcp` is an MCP server on stdin/stdout.** The user's agent
  starts it (`claude mcp add caprock -- caprock mcp`; Codex's
  `[mcp_servers.caprock]` in `~/.codex/config.toml`). It opens no listener:
  each tool call is answered from the running daemon over its loopback API,
  found through `<data_dir>/runtime.json` on every call, so a daemon started
  or restarted after the agent is found. With no daemon, every tool answers
  with an error that says how to start one; the protocol itself never
  fails.
- **Read-only, by construction.** The client can only issue `GET`, and only
  to the endpoints its tools name; nothing it offers can type into a session,
  start or stop one, or change a setting (rule 7). Each tool is annotated
  `readOnlyHint: true`.
- **Eleven tools**: `search_memories`, `get_memory`, `memory_topics`,
  `next_session_handoff`, `recent_sessions`, `session_summary`,
  `session_prose`, `search_prose`, `cost`, `ci_status`, `loop_alerts`. A
  tool that is about "this repository" defaults to the directory the agent
  started the server in, resolved the way the daemon groups sessions
  (`store.RepoFromCwd`: a linked worktree counts as its repository).
  Amended 2026-10-22: a twelfth tool, `current_decisions`, reads the
  registry of decisions nothing supersedes from a new read,
  `GET /v1/brain/decisions` (03-contracts.md § Second Brain, *Current
  decisions*).
- **No new endpoint.** Every tool is an existing read: `/v1/brain`,
  `/v1/brain/nodes/{id}`, `/v1/brain/status`, `/v1/brain/handoff`,
  `/v1/sessions`, `/v1/sessions/{id}`, `/v1/sessions/{id}/notes`,
  `/v1/notes`, `/v1/stats/daily`, `/v1/sessions/{id}/ci` and `/ci/main`.
  `GET /v1/status` gained `executable`, the binary's path in the form that
  survives an upgrade, for the Settings command.
- **Trimmed and redacted.** Answers are rebuilt from a whitelist of fields
  (no transcript paths, spawn commands, pids or tokens), lists are bounded
  (10 by default, 50 at most), prose and summaries are clipped, the whole
  text is capped at 48 KiB, and credential-shaped strings (`sk-…`, GitHub,
  Slack, AWS, Google, Stripe and Telegram tokens, JWTs, bearer values, PEM
  private keys) are replaced with `[redacted]` before they leave.
- **Free.** Second Brain and everything else it reads are free (owner,
  2026-10-14); a read of them through MCP is too.
- **Rule 4.** Nothing new leaves the machine on Caprock's account: the
  server is a child of the user's agent and talks to loopback. What a tool
  returns enters the agent's conversation, and so reaches the model that
  agent uses — the user's own choice when they add the server, and the
  Settings section says so in its first paragraph. `ci_status` reads GitHub
  only through the connection the user already made in Caprock, as the CI
  panel does; it is marked `openWorldHint: true`.
- **A hand-written JSON-RPC server, not the official Go SDK.** go.mod had
  no MCP dependency. The server needs `initialize`, `ping`, `tools/list` and
  `tools/call` over newline-delimited JSON; that is under 300 lines in
  `internal/mcp/server.go` with a protocol test, against a dependency tree
  (and its release cadence) in a binary whose moat is being small and
  building on three OSes. It answers protocol versions 2024-11-05 through
  2025-11-25, echoing the client's when known.

**Not chosen.**

- **An HTTP (streamable) MCP endpoint on the daemon.** It would be a new
  listener surface — and any local process could read the user's history
  through it without the user adding anything. Stdio puts the decision in
  the agent's own config.
- **Write tools** (drop a memory, start a session). Useful, but they would
  let a model act on Caprock unprompted; reads first, and a write tool gets
  its own decision.
- **Resources and prompts.** Tools cover the questions; `resources/list` and
  `prompts/list` answer empty so a client that asks is not refused.

**Amended 2026-10-22: registration on an explicit click** (owner
approved). An audit found no agent had called `caprock mcp` in seven days:
nobody registers it, because the one route was a command to copy from
Settings. So the Second Brain screen leads with *Let your agents ask Second
Brain* and a button per installed agent, and Settings shows the same
status above the copy commands (which stay as the fallback).

- **The agent's own CLI writes its config.** Connect runs `claude mcp add
  -s user caprock -- <executable> mcp` or `codex mcp add caprock --
  <executable> mcp`; Disconnect runs their `mcp remove`. Caprock never
  edits `~/.claude.json` or `config.toml` itself: the agents own those
  formats, and `~/.claude.json` is rewritten by every running Claude Code.
- **Only on a click, only at the machine.** Nothing registers on start,
  upgrade or any other event. A paired device — a phone or an allowed
  computer — is refused (403) and not shown the row: this changes the
  machine's agent config, like a custom agent's command (ADR-046).
- **User scope, an absolute path.** User scope so every project has it,
  which is what "let your agents ask" means. The path is `/v1/status`'s
  `executable` — a Homebrew keg path given as its `bin` link, the desktop
  app's daemon at its own copy in the data directory (ADR-040) — and a path
  that will vanish (App Translocation, a mounted disk image, `go run`) is
  refused rather than written.
- **Status is read from the files, not from `claude mcp get`.** That
  command starts Node and health-checks the server by starting it, which on
  every screen open would launch a `caprock mcp` under Claude Code. The two
  keys are documented and the reads are tolerant; a registration whose
  command is not this caprock shows *Update path*.
- **Rule 4.** The click changes a file on this machine; nothing is sent
  anywhere. What the agents later ask is the condition stated in Settings'
  first paragraph, unchanged.

**Amended 2026-11-06: a Claude Code plugin** (owner approved). Plugin
catalogs crawl public marketplaces, and a user who never opens Settings
should still find Caprock there and add it with one command. So the
repository is a marketplace (`.claude-plugin/marketplace.json`) holding one
plugin, `plugins/caprock/`, whose manifest declares the same `caprock mcp`
server; `claude plugin marketplace add dspv/caprock`, then
`claude plugin install caprock@caprock`.

- **A launcher, not a bare `caprock`.** The desktop app puts no `caprock`
  on PATH, so a bare command fails for the most common macOS install with
  Claude Code's generic "failed". `scripts/caprock-mcp` (sh) and
  `scripts/caprock-mcp.cmd` try PATH, then the app's copy in the data
  directory (ADR-040), Homebrew, `~/.local/bin`, Scoop, WinGet and Go's
  bin, and otherwise print where to install Caprock on stderr and exit 1.
  No network. Claude Code starts stdio servers through cross-spawn, which
  on Windows resolves the extensionless command to the `.cmd` by PATHEXT.
  The folder is `scripts/`, not `bin/`, because claude.ai refuses a plugin
  with a `bin/` directory.
- **Its version is the release's.** Claude Code keeps a user on the cached
  plugin until `version` changes, and `claude plugin validate --strict`
  wants one, so `scripts/changelog.py assemble` writes X.Y.Z into the
  manifest with the changelog; nobody edits it by hand.
- **Plugin or Connect, not both.** Each adds a server and Claude Code would
  start two; docs/mcp.md says so. Connect's status reads only
  `~/.claude.json`, so the plugin shows as *not connected* there.
- **Codex** reads this marketplace too (`codex plugin marketplace add`
  lists and installs it), but whether it expands `${CLAUDE_PLUGIN_ROOT}` in
  an MCP command was not verified, so Codex keeps `codex mcp add` and
  Connect.

**Amended 2026-11-28: a standing rule, match quality, and additive only**
(owner). An agent never searched before answering "never heard of", and a
search for "Werk" returned 180 near spellings of "work" that read as hits.

- **The server's instructions are a rule**: one shared 2nd Brain across
  every project; search it before answering that a name, product, person or
  earlier decision is unknown, retry once in the user's language or another
  spelling, then search the prose; guessing costs more than a search. Each
  tool's description says when to call it, not how it ranks.
- **A search says how it matched.** Each memory carries `match` (`exact` or
  `close`) and `matched_words`; the answer carries each word's exact and
  close counts; a word no memory has exactly gets a hint to treat the
  results as not found unless one plainly fits. From the daemon's graph
  read, which gained `matched` and `term_hits` for it.
- **An unknown project is an error naming the known ones**, not an empty
  list that reads as "nothing was decided".
- **`cost` says its `pricing_version` and whether it is `partial`** (some
  tokens of a model the table has no price for), from `/v1/stats/summary`:
  a second existing read.
- **MCP tools change additively only.** Agents, prompts and scripts read
  these names and keys, and nothing tells them one went away. A rename is a
  new tool name; the old one stays. `internal/mcp/testdata/contract.json`
  and `TestMCPContract` hold the line.

**Amended 2026-11-29: the Jarvis reads** (owner: Jarvis is one main agent in
one window, across projects, that sees every session and what each waits
for). Five read-only tools, additive: `whoami` (which session the server
serves, matched by its parent process against the pid the shim reports,
then the directory; a new `?pid=` filter on `GET /v1/sessions`), `fleet`
(`GET /v1/jarvis`, ADR-094, short by default), `project_state` (decisions,
open questions, the newest passage, live sessions and CI for one project),
`limits` (`GET /v1/stats/limits`) and `session_plan`
(`GET /v1/sessions/{id}/todos`). The instructions name `fleet` and
`project_state` in one line. Writing — answering a wait, typing into a
session — is not in this step: a write tool still gets its own decision,
and `controllable` only says where the person could.

**Amended 2026-11-30: added Claude Code subscriptions get it too.** A
session on a subscription from Settings → Subscriptions (ADR-048) runs on
its own config directory, `<data dir>/profiles/<id>`, whose `.claude.json`
held no `caprock` entry, so outside a launch that carries the server itself
(ADR-115) it had no 2nd Brain while the user's own sign-in did.

- **The same CLI, pointed at the profile.** Connect for Claude Code, after
  the user's own registration, runs `claude mcp add -s user caprock --
  <executable> mcp` once per added Claude Code subscription not yet
  connected, with `CLAUDE_CONFIG_DIR` set to that subscription's directory
  (a stale entry is removed first, as for the user's own). Disconnect runs
  `claude mcp remove -s user caprock` in every subscription that has an
  entry, whether or not the user's own does. Connect on a user's own
  registration that is already connected still catches up the
  subscriptions that lack it, so *Connect Work* on the row brings an older
  subscription along.
- **Adding a subscription follows the user's own.** When a Claude Code
  subscription is added and the user's own Claude Code reads as
  `connected`, the same add runs for the new directory, in the background
  of that click; a failure is logged, and Connect retries it. A status of
  anything else adds nothing.
- **Still only on a click.** Nothing runs at daemon start-up, on upgrade or
  when a subscription's directory is re-prepared: the clicks are Connect,
  Disconnect and Add subscription. A removed subscription's directory is
  not made again by a registration.
- **One entry, nothing else copied.** The profile gets the `caprock` entry
  the CLI writes, and nothing from the user's own config: no other MCP
  servers, permissions, hooks, environment or secrets. A user who wants
  another server on a subscription adds it there with that subscription's
  `CLAUDE_CONFIG_DIR`.
- **Status per subscription** is read the same way, from each profile's
  `.claude.json`, and shown beside Claude Code's *Connected ✓*. Codex
  subscriptions are not followed yet.
- **Rule 4** is unchanged: a file on this machine changes; nothing is sent.

**Revisit if:** an agent needs to write into Second Brain from a session
(a `remember` tool), a client that only speaks HTTP matters, or the SDK
becomes a dependency for another reason.

## ADR-079 — Obsidian vaults are local read-only sources in Second Brain; sharing with agents is per vault and off by default

**Date:** 2026-10-18 · **Status:** accepted (owner's Obsidian import handoff,
2026-10-18). Supersedes the provisional ADR-078 references in the paused branch;
ADR-078 belongs to MCP. Contract: [03-contracts.md § Obsidian vaults](03-contracts.md#obsidian-vaults);
user guide: [docs/obsidian.md](../docs/obsidian.md).

**Context.** The owner wants existing Obsidian notes in the same graph as
session memories, with an explicit choice about giving them to agents. The
paused implementation already supplies parsing, source tracking and migration
0062; the integration must preserve personal notes and avoid a database stall.

**Decision.**

- Import a user-chosen absolute folder on this machine, reading Markdown
  only. Never write into a vault, follow a symlink out of it, read attachments
  or call a model to import it. Sources keep their own excerpts. *Amended
  2026-11-29 by [ADR-117](#adr-117--caprock-writes-a-copy-of-2nd-brain-into-the-users-vault-only-into-its-own-subfolder-only-when-switched-on):
  the import still writes nothing, but a copy of 2nd Brain may be written
  into a subfolder Caprock owns when the user switches it on; the import
  skips it.*
- A filename or alias matching an existing memory or note adds a source,
  preserving the existing memory's summary. Otherwise create kind `note`.
  Wikilinks are graph links, tags are topics, matching project folders group
  notes; unmatched folders use the Obsidian cluster. Imported notes are edited
  in Obsidian, not converted into session memories in the dashboard.
- Source rows and edge claims track ownership. Refresh and removal release
  only the import's own material; existing memories, manual edges and other
  vaults' sources remain. Migration 0062 rebuilds the node-kind CHECK while
  preserving existing nodes and edges.
- **Agent sharing defaults off per vault.** Handoff excludes private note
  nodes; extraction excludes entities created by a private vault. MCP uses
  `agents=1` reads: it excludes any node with a private source, including an
  existing memory joined by one, so source excerpts cannot leak through
  search. Its related nodes and project lists obey the same boundary. A
  shared note requires consent from every contributing vault. Turning the
  switch off changes future reads, without retracting previous model context.
- Management endpoints are machine-only. Paired screens can still read the
  graph, as the user's own screens did before; the agent switch governs
  agent access, not the owner's paired devices.
- Check saved vaults after two minutes, then ten minutes after each pass.
  Automatic refresh stats files and reads changed metadata only; manual
  refresh rereads all notes. A failed walk preserves the previous import.
  Files are read before the write transaction; one scan runs at a time.
- The existing limits are 50,000 notes and 4 MiB read per note. First measure
  5,000 synthetic notes on a throwaway disk database; split writes if that
  import holds the database for more than five seconds. Record measurements
  with the final validation, not as a universal performance promise.

**Not chosen.** Two-way sync (would write personal files), an always-on file
watcher per folder, model-based ingestion, or automatic permission to send
private notes to a model. The importer needs none of these.

**Revisit if:** measured imports exceed the write-lock budget, title-only link
resolution proves too ambiguous, or the user asks for two-way sync with an
explicit conflict policy.

## ADR-080 — Codex keeps its original glyph and character; ChatGPT uses the OpenAI Blossom

**Status:** Accepted (owner, 2026-10-18).

**Context:** The owner rejected ChatGPT's generic speech-bubble icon and
confirmed that the earlier Codex design was correct. Replacing Codex's own
identity with OpenAI's company mark made the two products harder to tell apart.

**Decision:** Restore Codex's `C` in a rounded square and its cream terminal
character. Use the existing, unchanged OpenAI Blossom asset for ChatGPT
imports, in black or white. DOM and canvas use the same Codex stroke path.
Other agents and the user's Claude character choices remain as they are.

**Revisit if:** the owner chooses a different identity for either product.

## ADR-081 — Messages forwarded to the Telegram bot go to a session as one message, after one question

**Date:** 2026-10-19 · **Status:** accepted (owner, 2026-10-19). Builds on
[ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine)
(the bridge), [ADR-053](#adr-053--queued-messages-the-daemon-holds-what-the-chat-sends-mid-turn-and-types-it-in-when-the-turn-ends-one-per-turn)
(the message queue) and [ADR-071](#adr-071--chats-are-a-kind-of-session-marked-listed-apart-started-in-one-tap-read-as-a-conversation)
(chats). Contract: [03-contracts.md § Telegram bridge](03-contracts.md)
and § Queued messages.

**Context.** The owner reads things in Telegram — a colleague's message, a
screenshot, a link, a voice note — that an agent should act on. Copying them
into Caprock by hand is the friction; forwarding them to the paired bot is
one gesture he already makes. Asked how several forwards should arrive, he
answered (translated): "if I forward three, all three go to the agent."

**Decision.**

- **What is gathered.** In the paired chat only, any forwarded message, and
  any photo, file, voice note, audio or video sent there. Telegram delivers
  a multi-forward and an album as one update per message, so they are
  gathered until the chat has been quiet for two seconds; then the bot asks
  once: *Where to? (3 messages, 1 photo)*. Plain text typed while the burst
  gathers, just before it (a comment typed with a forward arrives first), or
  after the question is up, is the owner's own words and goes first. A plain
  message with no forward after it is answered as before.
- **The choice.** One button per session, as the phone's Continue list picks
  them: waiting for you, then working, then the rest, newest first, quiet
  ones only for two days, at most six; each reads *● name · waiting*,
  *working* or *2h ago*. Then **+ New chat**, **Cancel**, and **Reply here:
  off/on**. Only sessions Caprock started and that are running are offered
  (rule 7); observed sessions and chats are not.
- **One message.** On a tap the agent gets the words, then each item as a
  quote block: *Forwarded from <name>* when Telegram says who wrote it
  (*Forwarded message* when it hides that), then its text or caption. A
  photo, file or voice note is fetched with `getFile` (10 MB at most) into
  the paste folder with the paste endpoint's checks — voice notes and audio
  also allowed here, never through the browser — and named by its quoted
  path, as the phone names a photo. A voice note says *(not transcribed)*:
  nothing transcribes it. A file of a type Caprock does not keep is named as
  not saved.
- **Through the queue.** The message is sent as the app's chat field sends
  one: typed in when the session is at its prompt, otherwise held and typed
  in when the turn ends. The question becomes *✓ Sent to <name>*, or *⏳
  <name> is busy — will send when it finishes* and then *✓ Sent*. **+ New
  chat** starts a chat (ADR-071) with the message as its first turn, in the
  owner's default mode; Bypass asks first, as `/new` does, and still needs
  ADR-041's consent.
- **The mark.** A held row keeps `via: "telegram"` (migration 0064), and the
  prompt the message becomes carries `via` in its event payload, so the
  queue and the chat show *from Telegram* under it.
- **Replies.** *Reply here* is off by default and remembered. On, the answer
  to that one turn goes back to Telegram when its Stop arrives — as a
  conversation's reply is sent (ADR-047), with *Open on phone* when phone
  access is on — and the rules' own finished alert about it is held back so
  it is not said twice. Off, the answer stays in Caprock.
- **Premium.** Typing into a session from Telegram is the class ADR-047 made
  Premium with its switch; a forward is no different. Without them the chat
  hears the once-a-day line and no question is asked.

**What leaves the machine.** Nothing new is sent to Telegram but the
question, its buttons and the outcome, and — only with *Reply here* on — that
turn's answer, under the rules ADR-047 set for replies. What is fetched
comes from Telegram's own file server, the host the bridge already talks to.

**Rules out:** transcribing a voice note (no transcription exists, and one
would be another outbound call); a session Caprock did not start; one
message per forward; sending the answer back unless asked; files over 10 MB
or of types the paste folder refuses.

**Revisit if:** a local transcription is built (then a voice note is
transcribed before it goes); the owner wants forwards to go somewhere by
default without asking; or Telegram changes how a multi-forward arrives.

## ADR-082 — A database a newer Caprock migrated is refused, untouched

**Date:** 2026-10-21 · **Status:** accepted (owner, 2026-10-21). Contract:
[03-contracts.md § SQLite schema](03-contracts.md); risk: `RISK-10` in
[12-risks.md](12-risks.md).

**Context.** PR #768 will change the storage layout through a migration.
Testing it showed that a user who then goes back to an older Caprock loses
data with no error: the older binary read `meta.schema_version` above its own
last migration, applied nothing, and went on to run its backfills, retention
and cleanup against tables it did not know. A guard only protects from the
binaries that carry it, so it has to be out before the migration is.

**Decision.**

- **Refuse before writing.** `store.Open` reads `meta.schema_version`
  through a separate read-only connection before it sets a pragma (the
  normal DSN sets `journal_mode(WAL)`, which rewrites a header). Higher than
  the highest migration embedded in the binary: no migration, no backfill,
  no write, no delete, and the open fails with `store.SchemaTooNewError`.
  `migrate` checks again before its loop. Equal or older opens as before.
- **One line, both numbers, what to do.** *the database <path> is from a
  newer Caprock (schema 67; this Caprock knows up to 66): install the newer
  Caprock to open it — nothing was changed.* The daemon returns it
  unwrapped; `caprock up` lifts it from the log, the desktop app shows `up`'s
  error, and `caprock doctor` says it as `database_newer` in place of
  `daemon_not_running`.
- **Its own release first.** It ships before any layout-changing migration,
  so the installs that could downgrade already carry it.

**Rules out:** opening read-only and serving what can be read (an older
binary cannot tell which tables still mean what they meant); down-migrations
(they would have to ship in the older binary, which predates them); a
schema-version check that only logs.

**Revisit if:** migrations become non-sequential (branches, skipped numbers)
— the single number then stops being enough and the applied set has to be
recorded.

## ADR-083 — A native iOS app: the phone remote in a Capacitor shell, with native pairing, voice, Face ID and push

**Date:** 2026-10-21 · **Status:** accepted as a direction (owner,
2026-10-21); the push payload is open (`OQ-24` in
[12-risks.md](12-risks.md)). Amends the mobile bullet of
[ADR-038](#adr-038--the-desktop-app-is-a-thin-tauri-v2-shell-around-the-existing-react-ui-and-xtermjs-on-the-go-daemon)
("mobile later from the same codebase", via Tauri). Builds on
[ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)
(the relay and the phone's page) and
[ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine)
(what an integration that leaves the machine must say).

**Context.** The phone reaches the machine through `m.caprock.dev`, the page
`vite build --mode remote` makes (`ui/dist-remote`), paired by a QR code the
phone's camera app opens. The Apple developer account (CYBRIX LLC) is live and
has signed the Mac app since 2026-10-21, which removes the reason ADR-058
avoided the App Store. A web page on an iPhone cannot do what the owner uses
the phone for most: it hears nothing while it is closed (iOS delivers Web Push
only to a page added to the Home Screen), its speech recognition is Safari's
and needs the page in front, and it cannot lock behind Face ID. The owner's
decision (translated): build a native iOS app now; Android later, and Android
users keep `m.caprock.dev`.

**Decision.**

- **The free iOS app is the phone remote** — what `m.caprock.dev` does, the
  same React screens built from `ui/` with `--mode remote`, bundled in the app
  rather than fetched — **plus what only a native app can do**:
  - **pairing by the camera:** a QR scanner inside the app reads the same
    pairing link the page reads today, so no step goes through Safari;
  - **voice in any language, on the device:** Apple's speech recognition with
    on-device recognition requested, Russian included where the device
    supports it; when on-device is not available for a language the screen
    says so before anything is sent to Apple;
  - **Face ID unlock:** an optional lock in front of the app; the pairing
    keys and the device token live in the Keychain;
  - **safe areas and the keyboard handled natively,** so the composer never
    sits under the keyboard or the home indicator;
  - **later, widgets and Live Activities** ("Claude is waiting", a running
    task) — not in the first version.
- **The first version ships with push notifications:** "Claude is waiting for
  your answer" and "task done". Push on iOS goes through APNs, so it leaves the
  machine through Apple and through a Caprock sender that holds the APNs key.
  Under rule 4 and ADR-047 the payload must carry nothing readable; which of
  the two ways below satisfies that is **open** (`OQ-24`), with a
  recommendation:
  - **(a) content-free text** — every push says only "A session needs you" or
    "A task finished", and the app fetches the rest over the relay when
    opened. Simple; still tells Apple and the sender *when* something
    happened.
  - **(b) end-to-end ciphertext** — the daemon encrypts the alert (agent,
    project, session title, the question's first line) with a key agreed with
    the phone at pairing, inside the Noise channel; the push carries
    `mutable-content: 1` and ciphertext; a Notification Service Extension on
    the phone decrypts it with the key from a shared Keychain group and
    replaces the text. If decryption fails or runs out of time, the phone
    shows the generic text of (a).
  - **Recommendation: (b), with (a) as its fallback text.** It is the
    ADR-058 shape applied to push — the sender and Apple forward bytes they
    cannot read — and it is what makes a lock-screen alert useful. Either
    way: push is off until the user allows notifications on the phone **and**
    turns it on for that phone on the machine; the machine's settings say what
    each push carries and who forwards it (Apple, and Caprock's sender); the
    sender keeps no database and logs no payload — only the device token,
    machine id, time and size pass through it.
- **No in-app purchase and no buy links.** Premium stays on the Mac with its
  offline licence
  ([ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more));
  the app neither sells it nor points to where it is sold. A Premium feature
  the paired machine has unlocked works on the phone as it does on
  `m.caprock.dev`.
- **A demo mode with sample data,** reachable from the first screen ("Try it
  without a Mac"), so Apple's reviewer — and anyone curious — can use every
  screen without pairing. It answers from a bundled fixture through the same
  transport interface the relay uses (the site stand's fixture,
  `scripts/demo-fixture.py`, is the starting point), never from a server, and
  is marked as sample data on every screen.
- **Release path:** TestFlight to the owner only for 3–5 days (an estimate,
  the owner's), then the App Store. `m.caprock.dev` stays; opened on an
  iPhone it offers **Get the app** once, dismissible, and keeps working.
- **Accounts and clicks:** CYBRIX LLC's developer account, the one that signs
  the Mac app. Creating the app record, the agreements, the privacy
  questionnaire and pressing Submit in App Store Connect are the owner's.
- **Builds run on GitHub's macOS runners,** never on the owner's Mac: a
  workflow builds `ui/` in remote mode, syncs it into the iOS project, signs
  with secrets held in a repository environment, and uploads to TestFlight.
- **Android later,** from the same project when it is started; until then
  Android is `m.caprock.dev` as an installed web app.

**Shell: Capacitor, not Tauri v2 (spike, docs read 2026-10-21).** The app is
a WebView around `ui/dist-remote` with a handful of native features, so the
choice is about the plugins and the Xcode project, not the UI. Sources: the
Tauri plugin list (v2.tauri.app/plugin) and its notification plugin page,
the Capacitor push-notifications and keyboard API pages (capacitorjs.com, v8
docs), and the plugin repositories named below. Nothing was built.

- **Camera QR scan.** Tauri: official `barcode-scanner` plugin (iOS,
  Android). Capacitor: official `@capacitor/barcode-scanner`, and
  Capawesome's ML Kit scanner. Both fine.
- **On-device speech recognition.** Tauri: no official or maintained plugin
  found; it would be a Swift plugin of our own around `SFSpeechRecognizer` /
  `SpeechAnalyzer`. Capacitor: `@capacitor-community/speech-recognition` and
  its maintained fork `@capgo/capacitor-speech-recognition`, which exposes an
  on-device path (iOS 26 `SpeechAnalyzer`, falling back to
  `SFSpeechRecognizer`) and `isOnDeviceRecognitionAvailable()` per locale.
  Capacitor ahead.
- **Biometrics.** Tauri: official `biometric` plugin. Capacitor: community
  (`@aparajita/capacitor-biometric-auth`, Capawesome Biometrics). Both fine;
  Tauri's is official.
- **APNs push and a Notification Service Extension.** Tauri: the official
  `notification` plugin documents local notifications only; remote push is
  community (`tauri-plugin-mobile-push`, `tauri-plugin-notifications`), which
  inject handlers into Tauri's AppDelegate at runtime. Capacitor: the
  official `@capacitor/push-notifications` returns the raw APNs token on iOS
  (no Firebase there). The extension is an extra Xcode target either way;
  Capacitor's `ios/` is an ordinary Xcode project kept in the repository,
  where adding the extension, a Keychain group and later a widget or Live
  Activity target is routine. Tauri's `gen/apple` project is generated from
  `project.yml`, so each extra target has to survive regeneration. Capacitor
  clearly ahead.
- **Safe areas and the keyboard.** Both run WKWebView, so
  `env(safe-area-inset-*)` works in either. Capacitor has an official
  `@capacitor/keyboard` plugin with resize modes (`body`, `native`, `none`)
  and keyboard events; Tauri has no official keyboard plugin. Capacitor
  ahead.
- **Build and CI.** Tauri's iOS build cross-compiles a Rust core for device
  and simulator on every run, and the phone app has no Rust to run — the
  engine is the daemon on the machine. Capacitor's build is `xcodebuild` on
  the synced web assets. Capacitor lighter on the macOS runners.

**Recommendation and decision: Capacitor** for the iOS app, in a directory of
its own (`mobile/`, `webDir` pointing at `ui/dist-remote`). *Amended
2026-10-22, at phase 1: the directory is `ios-app/` (owner's brief), with the
Xcode project in `ios-app/ios/`; Android, when it is started, decides its
own.* Push and its
extension — the one feature the first version cannot ship without — are
official and plain on Capacitor and community-only on Tauri; speech has a
maintained plugin; the Xcode project is ours to add targets to. What it costs:
the phone does not share the desktop shell's Rust, which it would not use,
and ADR-038's "mobile from the same codebase" now means the same `ui/` code,
not the same shell. The desktop app stays Tauri.

**Alternatives, and why not.**

- **A wrapper only** (a WebView pointed at `m.caprock.dev`, nothing native).
  App Store Review Guideline 4.2 (minimum functionality) rejects apps that are
  a repackaged website, and it would add nothing the page lacks: no push while
  closed, no on-device voice, no Face ID.
- **PWA only** (stay on `m.caprock.dev`, add Web Push). iOS delivers Web Push
  only to a page the user has added to the Home Screen, with no Notification
  Service Extension to decrypt a payload, no Keychain, no Face ID and no
  native speech; most users never add the page. It stays the Android path.
- **Tauri v2 iOS** — weighed above: the right shell on the desktop, behind on
  push, the extension target and speech on iOS.
- **A SwiftUI app.** The best native feel, but every screen of the phone
  remote rewritten and kept equal with the web page by hand, and Android
  would need a third client.

**Consequences.**

- `ui/` remains the one phone UI; the native features enter through a small
  bridge in `ui/src/remote/` that does nothing on the web page, so
  `m.caprock.dev` keeps working unchanged.
- The daemon gains a push path (a per-device switch, the APNs device token in
  `devices.json` and, under (b), a per-device push key) and a section in
  [03-contracts.md](03-contracts.md) when it is built.
- A push sender is a new Caprock service beside the relay: it holds the APNs
  key, which cannot ship inside every binary, and must say what it sees, as
  ADR-058 does for the relay.
- The App Store privacy questionnaire must match this ADR: no tracking, no
  data collected by Caprock, speech on device, push tokens used only to
  deliver the user's own alerts.

**Rules out:** an in-app purchase or a link to buy; a push whose text Apple
or Caprock's sender can read; building iOS on the owner's Mac; Android in
this round.

**Amended 2026-10-27 (owner):** 1.0 ships without push to reach the store;
push follows in 1.1. The first version is the remote, camera pairing,
on-device voice, Face ID and the demo; it asks for no notification
permission, registers for no remote notifications and carries no
`aps-environment` entitlement (the App ID's Push Notifications capability
may stay ticked; it is unused until 1.1, which adds the entitlement, the
sender and `OQ-24`'s answer together). The release path skips TestFlight:
the owner's decision is to go straight to App Store review, so the "3–5 days
on TestFlight" step above does not apply to 1.0. The upload runs on GitHub's
macOS runners from a manual workflow (`ios-release.yml`) with the App Store
Connect API key in the `ios-release` environment; submitting for review stays
the owner's click. Export compliance: the channel implements standard
algorithms in the app (Noise_NK_25519_AESGCM_SHA256, `@noble`, not Apple's
crypto), so the build is not exempt; `ITSAppUsesNonExemptEncryption` is left
out of `Info.plist` (`true` without an approved code is refused at upload,
ITMS-90592), App Store Connect asks the questions on each build, and France
is out of 1.0 until a French encryption declaration is accepted (owner,
2026-10-28; ios-app/README.md § Export compliance).

*Amended 2026-12-17 (owner):* submitting for review is no longer the
owner's click. `ios-release.yml` sends the build to App Review itself with
the same App Store Connect API key (`ios-app/scripts/asc-submit.mjs`):
waits for processing, gives the build the app's approved encryption
declaration from the earlier hand-answered builds, creates the version,
chooses the build, fills *What's New* and submits; its *submit* input can
stop before that. It also runs on every release tag, and there builds only
when the phone's page built at the tag differs byte for byte from the one at
the last `ios/<version>` tag, or the native project changed
(`ios-app/scripts/ios-decide.sh`): a desktop-only release makes no App Store
version. The reason: a phone fix shipped in a release waited on a
sign-in to App Store Connect from a phone, at an airport.

**Revisit if:** Apple rejects the app under 4.2 or 2.1 despite the native
features and the demo mode (`RISK-11`); the Notification Service Extension
cannot decrypt reliably within its time budget, which would leave (a) as the
answer; or Tauri's mobile push becomes official and its iOS project stops
being regenerated, which would let the phone and the desktop share a shell
again.

## ADR-084 — A cost also says what it was of the plan: plan dollars and a share of the week, per sign-in

**Date:** 2026-10-25 · **Status:** accepted (owner's request, 2026-10-25).
Builds on [ADR-048](#adr-048--several-sign-ins-per-agent-each-in-a-config-directory-of-caprocks-as-many-as-you-use-free)
(subscriptions and their plans) and rule 6.

**Context.** Every cost Caprock shows is the API-list-price equivalent of
the tokens it recorded. On a flat plan that is not a bill, and the owner
asked to see, beside it, what the work was in subscription terms — *$50 at
API · ≈$5 of plan · ≈8% of a week* — on the Pipeline's most expensive pull
requests and releases, its other cost figures, the Cost screen and the
session card.

**Decision.**

- **Two rates per sign-in, computed once in the daemon** (`internal/planshare`,
  `GET /v1/plan-share`; [03-contracts.md § Plan figures](03-contracts.md)):
  plan dollars per API dollar = the plan's price over the trailing 30 days /
  the API-equivalent spend recorded on that sign-in in those days; a week's
  percent per API dollar = the points of the weekly limit used over a
  measured stretch of one weekly window / the spend recorded over the same
  stretch. A figure carries its cost split by sign-in and is priced part by
  part, in one client function, so every screen says the same number.
- **The trailing 30 days, not the calendar month,** so the rate does not
  jump on the first.
- **The weekly window: the latest completed one** (ended within 35 days),
  measured from its start to the first sample at its highest percentage,
  restarted at an early reset (a fall of 20 points or more). The current
  window stands in only while no completed one qualifies. A stretch needs at
  least 10 points and $1 of spend: the status line reports whole
  percentages, so fewer points would carry a rounding error over a twentieth
  of the figure.
- **Never a guess (rule 6):** no plan dollars for a metered plan (the API
  figure is the bill), for no plan stated, or a price of 0; no week share
  without an observed weekly window. **A Codex sign-in has plan dollars only
  when a plan is stated on it:** the main plan is how the user pays for
  Claude Code, and its price says nothing about Codex. A figure partly on an
  unpriced sign-in shows its plan dollars as a floor (`+`); under half
  covered, none. Week shares of two sign-ins are never added.
- **Codex samples are now kept in `rate_limit_history`** (no DDL change), so
  a completed Codex week can be calibrated; before, only the latest was kept.

**Consequences.** Both figures run a little high, because use outside
Caprock — claude.ai chats, another computer — draws on the same plan and
limit without being recorded here; every explanation says so. A sign-in
with no recorded work in 30 days has no plan factor. A month's total on the
Cost screen can be several hundred percent of a week, and is shown so.

## ADR-085 — Compact context is a free button that types Claude Code's own `/compact`

**Date:** 2026-10-27 · **Status:** accepted (owner's decisions, 2026-10-24 and
2026-10-27, translated). **Supersedes** the context-tax Stage 0 decision that
"compaction is the first paid intervention"
([notes/context-tax.md § What Stage 0 decided](notes/context-tax.md), item 2):
compacting is free. Builds on [ADR-053](#adr-053--queued-messages-the-daemon-holds-what-the-chat-sends-mid-turn-and-types-it-in-when-the-turn-ends-one-per-turn) (the message queue) and
rule 7.

**Context.** A long session re-reads its whole context on every call, and
the cockpit already says how full it is and what each call now costs to
re-read. The owner asked for the obvious next step beside that figure: a
button that compacts the context and lets the session carry on where it
was, free, with the saving shown honestly.

**Decision.**

- **Claude Code's own `/compact`, never `/clear`.** `/compact` replaces the
  conversation with a summary in the same process and the same session;
  `/clear` throws the conversation away. Nothing of Caprock's own summarises.
- **Free**, not Premium: the Stage 0 plan to sell compaction is withdrawn.
- **Where.** In the cockpit's Context section: a *Compact context* button in
  the full look, and a small icon at the end of the collapsed line once the
  context is 60% full. Hidden under 100k tokens of context, where there is
  little to gain. One click, no confirmation, no field for instructions (not
  now).
- **How it is typed.** Through the message queue (`POST
  /v1/agents/{id}/compact`, [03-contracts.md § Compact context](03-contracts.md)):
  at once at the prompt, else when the turn ends (its Stop hook), typed as
  every message is — the text, then a bare CR, which submits. Only a Claude
  Code session Caprock started (rule 7). A session another terminal holds
  gets the command to type there and *Continue here*, never a keystroke.
- **The saving, measured, never promised (rule 6).** Before the press: what
  usually stays, with its source on screen — this machine's own compactions
  once five are measured (median and 90th percentile of the share kept),
  and until then the owner's measurement, labelled as one machine's: **70
  automatic compactions, 2026-09-29 to 2026-10-25, kept a median 15% of the
  context (90th percentile 25%), median 467,121 → 64,388 tokens**; "kept" is
  the first real main-thread turn after each `compact_boundary` against the
  boundary's `preTokens`. After the press: that session's own boundary,
  *Compacted: 41.4k → 10.1k tokens* — its `postTokens` when Claude Code
  writes one (newer versions do, so the after shows at once, and the
  machine's own figure is measured from it too), else the next turn's
  prompt, which waits for the next reply, since a compaction at an idle
  prompt makes no call. No cost of the next call is shown.
- **Boundaries are ingested** as `context.compacted` (parser v5), with a
  one-time background backfill from the transcripts on disk, so the
  machine's own figure exists from the day of the upgrade.

**Amendment (2026-10-30, owner, translated: "I want to understand the cost
of each compaction and how much it saves, and it must be written as a stat
— it matters for the history").** Each main-thread compaction gets a row in
`compaction_stats` (migration 0077, [03-contracts.md § Compaction stats
DDL](03-contracts.md)) with its **estimated** cost and saving, kept current
each minute and filled once for every stored boundary. The Agent panel shows
the newest one's (*cost ≈ $x*, a small curve to *saved ≈ $y*), and Cost and
Week a period's count, cost, saving and net (`GET /v1/stats/compactions`).
Every figure is an estimate from the pricing table and says so (≈), because:

- **The transcript has no usage for the summary call** (Claude Code docs,
  2026-10-30: only the OpenTelemetry `api_request` with `query_source:
  "compact"` has its exact cost, and Caprock does not read OTel). The cost
  is `pre_tokens` at the cache-read price when the cache was warm, else at
  the input price, plus the summary (its characters / 4) at the output
  price.
- **The compacting model is not documented**: the session's own is assumed
  (its last main-thread call before the boundary).
- **Warm or cold** is decided by the gap between that call and the start of
  the compaction against the cache TTL — an hour when the session writes
  the 1-hour cache, five minutes otherwise. A summary request after a longer
  gap reprocesses the whole context as uncached input, which is when a
  compaction costs dollars rather than cents.
- **The saving** is the dropped context (`pre_tokens − post_tokens`) priced
  as a cache read for every main-thread call after the boundary until the
  next one: what those calls did not re-read. It assumes each would have
  read all of it from the cache — the floor; a call after a cache expiry
  would have paid more. A compaction also changes what the model remembers,
  which no figure prices.
- **A fork's copy of a boundary is not a compaction**: `--fork-session`
  copies the parent's lines, the boundary among them, and the compaction was
  made and paid for once.

On a copy of the owner's database (2026-10-30, estimates): 88 compactions
from 2026-09-30, about $16.27 in total (median $0.19), saving about $1,617
(median $16.55); all 88 were warm. The summary is the larger part of a
typical cost: a median of about 4,800 output tokens against a warm read of
the context.

**Consequences.** The share kept depends on what the summary keeps, which
Claude Code decides, so a session can keep more or less than the median;
the line says "usually" and names its source. The reference figure is one
machine's and mostly automatic compactions at a large context; a manual one
at a smaller context may keep a larger share. Until the next reply the
cockpit's meter still shows the size before (it is measured from the last
turn); the after line gives the new size when the boundary carries it, and
on an older Claude Code says it comes with the next reply.

## ADR-086 — A shared post links to the chosen card on caprock.dev, uploaded on the press of X, Threads or LinkedIn

**Date:** 2026-10-27 · **Status:** accepted (owner, 2026-10-27, translated:
"do both" — the card link on the computer, the share menu on the phone).
*Amends rule 4's wording and [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine);
follows [ADR-062](#adr-062--caprock-may-ask-a-question-and-the-user-may-send-the-answer-to-caprockdev)
and [ADR-073](#adr-073--report-a-bug-on-a-click-to-caprockdev-never-github-the-sheet-names-every-field).*

**Context.** The share sheet's X, Threads and LinkedIn buttons open a web
post box, and a web post box can be handed words and a link, never an image.
So the card went on the clipboard and a box of steps said to press ⌘V — the
owner expected the card in the post and did not know to paste it
(2026-10-25). A link was left out on purpose: a caprock.dev link made X and
Threads draw the site's own dark preview in place of the paper card he had
chosen. A link whose preview *is* the chosen card removes both problems: the
post shows the card, and nothing is pasted. That needs the picture on a
public address, which is a message to caprock.dev — the third of the kind
rule 4 already allows twice (a survey answer, a bug report).

**Decision.**

- **Only on the press of X, Threads or LinkedIn.** The daemon uploads the
  exact PNG the sheet drew (`POST /v1/share/card` → `POST
  https://caprock.dev/api/card`, the raw PNG as the body,
  `internal/api/sharecard.go`) and the post opens with the returned page,
  `caprock.dev/c/<id>`: X's `url` parameter, appended to the text on Threads
  and LinkedIn. Share…, Copy image, Save image and My Telegram never upload.
- **The picture and nothing else.** No post text, no version, no OS, no
  identifier: the body is the PNG bytes, checked to be a PNG of at most
  2 MB before anything is sent. What the card shows is what the person saw
  in the sheet (the Week card is totals only; the Pipeline card is anonymous
  unless *Show repo name* was ticked for that share).
- **Said where it happens, briefly** (the owner hated a cluttered sheet):
  each of the three buttons' tooltips — *Uploads this picture to caprock.dev
  so the post shows it, then opens … with the post text and the link* — the
  box after posting (*This card is on caprock.dev: caprock.dev/c/…*), and
  the sheet's footer (*Drawn on your machine; only X, Threads and LinkedIn
  upload it, to caprock.dev.*), which said *uploaded nowhere* until now.
- **Through the daemon, not from the page.** Every call Caprock makes to
  caprock.dev stays in one package beside the survey's and the report's,
  where a review of outbound calls finds it; the desktop app's webview needs
  no new origin and the site no CORS; and the delete token the site answers
  with never reaches the page. `CAPROCK_SHARE_URL` replaces the site for a
  preview stand or a test, which must never upload to the real one.
- **Taking it down.** The token is kept on the machine (`shared_cards`,
  migration 0074), and `DELETE /v1/share/cards/{id}` asks the site to delete
  the picture (`DELETE /api/card/<id>`, `X-Delete-Token`) before the row
  goes. *Remove the shared picture* is in the box after posting, and
  Settings → Privacy lists every shared picture with Remove. Both say the
  social site may keep the preview it already fetched: deleting from
  caprock.dev cannot reach X's copy.
- **When the upload fails** — offline, 413, 415, 429, anything — the sheet
  does what it did before: the card on the clipboard (else in the downloads),
  the post opened with the words, the ⌘V steps, and one line first saying the
  upload failed and why. No retry, no queue.
- **Machine-only.** A paired phone gets `403` (the route is not on a device's
  list), and the dashboard on a paired device does not try: it keeps the
  paste. The phone has its own way instead: **Share your week** on the phone
  home draws the same Week card and hands the PNG to the operating system's
  share menu (`navigator.share({files})`), where an iPhone lists Threads and
  X with the card attached — nothing is uploaded on that path.

**Rules out:** uploading on any other button, on opening the sheet or in the
background; sending the post's words, a version or an identifier with the
picture; the page calling caprock.dev directly; keeping the delete token
anywhere the page can read; a link in the post when no card was uploaded.

**Later (owner, 2026-10-28: every dashboard block can be shared).** A
dashboard panel's picture, from the share icon in its header, leaves by the
same sheet and the same three buttons: the menu's Copy image, Save PNG and
Copy as text never upload, and the sheet shows the picture before any
button. No new call: it is the same `POST /v1/share/card` with a PNG, and the
picture has project, session, branch and folder names replaced — also where
they show in part (a folder's last segment, a slug's halves), and an activity
line's file names and paths — unless the person turned *Hide project names*
off (.ai/04-ui.md § Share, "Any panel").

**Revisit if:** the site has to keep anything beside the picture; the social
sites stop drawing a link's preview from its page; or people ask for the
upload to be switched off as a setting rather than chosen per press.

---

## ADR-087 — A local dev server opens on a real phone on the same Wi-Fi, through a one-origin proxy behind a link

**Date:** 2026-10-27 · **Status:** accepted (owner, 2026-10-27: option A,
*Open on my phone* with a QR; option B, from anywhere through the relay, is
backlog and not built). Amends [ADR-075](#adr-075--the-in-app-browser-returns-as-a-window-of-its-own-over-the-tab-off-until-the-user-turns-it-on)
(phone mode's *open on my phone*, listed there as not built) and leans on
[ADR-029](#adr-029--a-second-device-gets-in-over-the-lan-with-a-code-or-not-at-all)'s
reasoning about a socket on the network. Contract:
[03-contracts.md § A dev server on a phone](03-contracts.md#a-dev-server-on-a-phone-v1devshare);
screen: [04-ui.md](04-ui.md) § Phone mode, *Open on my phone*.

**Context.** Lena builds mobile-first sites. Phone mode and Side by side
show her page at a phone's size on the Mac, and say plainly what they cannot
emulate: the engine, the real touch, the on-screen keyboard, safe areas,
`devicePixelRatio`. The only true test is the phone in her hand. Her dev
server (Vite, Next, webpack) listens on `localhost`, so the phone on the
same Wi-Fi cannot reach it, and the usual fixes — `--host`, `0.0.0.0`,
editing `allowedHosts` — put the server on every interface with no guard at
all and are a step most people do not know.

**Decision.**

- **One button, one origin.** *Open on my phone* on the phone-mode device
  bar, only for a tab whose address is local by `devUrlOf`'s rules
  (localhost, `*.localhost`, 127.x, `[::1]`; 0.0.0.0 and `[::]` as
  localhost). The click is the consent, as *Preview on phone*'s is: nothing
  is shared that the user did not point at, and nothing is probed.
- **A proxy in the daemon, on demand** (`internal/devshare`). The click asks
  `POST /v1/devshare` (loopback only, never a paired device or the relay),
  and the daemon opens a listener of its own for that one origin:
  - on **one named private address** (`lan.Addresses`: the first RFC 1918
    one, a Tailscale one only when there is no other), on a **random port**,
    never `0.0.0.0` and never the daemon's own port — ADR-029's two rules
    for a socket on the network, for the same reasons;
  - **at most three** at once, one per origin; asking again for an origin
    already shared gives the same link back;
  - forwarding to **that origin and nothing else**: the scheme, host and
    port are fixed when the share starts; a request names only a path, an
    absolute-form request line cannot change the host, `CONNECT` is
    refused, the dialer reaches only loopback (`127.0.0.1` then `[::1]` for
    a name, since a Node server on macOS often listens on `::1` alone), and
    no environment proxy is used. The target cannot be the daemon's own
    port, and every forwarded request carries `Via: 1.1 caprock-share`, so a
    share of a Caprock port would be a stranger to the API's gate anyway.
- **An unguessable link, then a cookie, never an open port.** The QR holds
  `http://<ip>:<port>/__caprock/open/<token>`, 32 random bytes. That path,
  compared in constant time, sets `caprock_share_<id>=<token>` (HttpOnly,
  SameSite=Lax, `Path=/`, the share's longest life) and redirects to the
  page's own path with `Referrer-Policy: no-referrer`, so the page's address
  bar and its requests never carry the token. Every other request needs the
  cookie; without it, or with a wrong one, the answer is a short `403` page
  that says only to scan the QR again. The cookie is removed before the
  request reaches the dev server. A request whose `Host` is not the share's
  own address is refused (DNS rebinding, as `checkOrigin`).
  The token is in the URL once, by design: a QR can carry nothing else, and
  the token dies with the share, unlike ADR-029's device token, which never
  expires and therefore never travels in a URL.
- **Off by itself.** A share ends on **Stop sharing**, after **30 minutes**
  with no request or WebSocket traffic from a phone that has the cookie
  (traffic without it does not keep a share alive), after **8 hours**
  whatever happens, and when the daemon stops. It is never remembered across
  a restart, as the LAN listener is not (ADR-029). Ending closes the
  listener and every connection it accepted, open WebSockets included.
- **Shown while on.** The device bar's button reads *On my phone* with a
  live dot while its origin is shared, and a browser tab not in phone mode
  shows a strip naming the address with **Stop sharing**. The sheet says
  the phone must be on the same Wi-Fi, and what to try when it does not
  load: a guest network or the router's client isolation keeps devices
  apart, and a VPN on either side can too.
- **What a dev server needs, rewritten; the rest said.** `Host` becomes the
  target's (`localhost:5173`), which is what Vite's `allowedHosts` and
  Next's checks read; an `Origin` or `Referer` naming the share becomes the
  target's, which is what Vite's WebSocket and Next's `allowedDevOrigins`
  read. WebSocket upgrades are forwarded (Vite's HMR, Next's
  `webpack-hmr`), as are streaming answers (an EventSource). A redirect's
  `Location` naming the target is turned back into the share's address; a
  cookie's `Domain=localhost` and `Secure` are dropped so the phone keeps
  it. A text answer (HTML, JavaScript, CSS, JSON) up to 4 MB has absolute
  spellings of the target origin (`http://localhost:5173`, `ws://…`,
  `//127.0.0.1:5173`) replaced by the share's; to read them, the proxy asks
  the dev server for an uncompressed answer, which costs bytes on the Wi-Fi
  and nothing else. **Not handled, and documented:** a page that calls a
  *second* local origin (an API on `localhost:3001`) — that origin is not
  shared and the phone cannot reach it; a `Content-Security-Policy` naming
  localhost; `SameSite=None` cookies (they need `Secure`, which plain http
  on the phone cannot keep); a service worker or anything else that needs a
  secure context (`http://192.168…` is not one); an `https` dev server is
  reached over https from the proxy, with its certificate unchecked because
  it is loopback and usually self-signed, and served to the phone as plain
  http.
- **No "Send to my phone".** No channel exists that opens a URL on a paired
  phone: the phone page shows the dashboard, and *Send the link to my
  phone* posts Caprock's own phone page to Telegram. Sending this link
  through Telegram would put a working token on a third party's server, so
  it is not offered; the QR and the address, for typing, are the way.

**Not a setting, and not the LAN listener.** The share does not need
`caprock up --lan` and does not turn it on: it serves one dev server and no
part of Caprock, under a token of its own, and ADR-058 took the LAN
listener off the screen. Requiring it would hide the feature behind a
terminal command for no safety it adds.

**Rules out:** binding `0.0.0.0` or more than one address per share;
forwarding to anything but the one origin chosen; a share without a token;
a token in a cookie set for any other path or host; a share that survives a
restart or outlives its 8 hours; starting one from a paired device or
through the relay; reaching the phone from outside the network (option B,
backlog: it would ride ADR-058's relay and is a different decision).

**Revisit if:** people need the second local origin (an API beside the
front end) — then a share names a small set of origins, each on its own
port; a router's client isolation turns out to be the usual case, which
would make option B the default rather than the backlog; or browsers start
treating a private address as a secure context.

---

## ADR-088 — Positioning: the ledger of agent work; the team view counts work units, not people, by default

**Date:** 2026-10-27 · **Status:** accepted (owner, 2026-10-27, translated:
"everything sounds and looks very, very right, I fully agree with this
approach"). *Amends [17-teams.md](17-teams.md); follows
[ADR-021](#adr-021--the-team-tier-is-self-hosted-and-the-free-product-is-not-carved-up)
and [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine).*
The research behind it lives in the private site repository (`.gtm/`), per
rule 9 of [00-index.md](00-index.md); this entry records what the product
commits to.

**Context.** Caprock began as "mission control for Claude Code" and grew a
cockpit (terminal, worktrees, phone) beside its observe plane. In 2026 the
cockpit became a free feature of every vendor's own app — Claude Desktop
with Remote Control, the Codex app with Codex Remote, Cursor's Agents
window — each showing the sessions it started, for its own agent. What none
of them shows, by their own documentation, is any other vendor's agent, a
session they did not start, usage routed through Bedrock, Vertex or Foundry
("Claude Code does not send metrics from your cloud back to Anthropic",
code.claude.com/docs/en/costs, read 2026-10-27), usage inside a seat plan in
dollars, a stuck or looping agent, or cost per pull request. The products
that sell measurement to engineering leaders read vendor admin APIs from a
cloud and identify people; the one with a laptop daemon states it "doesn't
allocate tokens or cost to individual commits or pull requests". Companies
answered the gap in 2026 with blunt per-person caps, and the per-person
leaderboards they tried were gamed and withdrawn.

**Decision.**

- **What Caprock is, in one line:** *the ledger of agent work — every coding
  agent on every machine, what it is doing now, what it cost per pull
  request however you pay, kept on machines you own.* The observe plane —
  sessions recorded whether or not Caprock started them, priced at write
  time from the versioned table, joined to the repository, PR, CI run and
  release — is the product; the cockpit is how a developer lives with it.
  The free product leads with attention and limits (who is waiting on you,
  who is stuck, how close each subscription is to its limit, across every
  agent); the team tier leads with cost per pull request however the
  company pays.
- **The team view counts work units, not people, by default.** The team
  server reports cost, sessions and stuck-session counts per repository,
  per pull request, per release and per week. A per-person dimension is an
  explicit, documented switch, never the default and never silent, so a
  works council can see it and a team can refuse it. Chargeback does not
  need the person: it goes to the project or team.
- **The developer sees what the lead sees.** A developer's own dashboard
  shows the same team aggregates the lead sees, and lists what left the
  laptop. There is no view of a person that the person cannot open.
- **The payload has no field for content** (unchanged from
  [17-teams.md](17-teams.md)): session identity, totals, activity phrase,
  work unit; never prompts, replies or tool output. A misconfiguration
  cannot leak what the schema cannot carry.
- **Public claims follow rule 6.** Every dollar is a list-price estimate,
  said as such beside the plan-dollars line; cloud and CI sessions are not
  observed and no page says "everything"; no ROI figure, no certification,
  no competitor number restated as Caprock's own.

**Consequences.** The "cost per person" line in the team spec becomes "per
repository, PR and release", with the person dimension moved behind a
switch. The one-liner in [01-product.md](01-product.md) stays as the
mechanism; the positioning above is what the site, README and outreach say
about it. Nothing in the free product changes.

**Revisit if:** the first discovery conversations show buyers run a single
seat plan and call the vendor's dashboard enough; security reviews reject a
transcript reader on laptops outright (then at-rest encryption of the store,
secret redaction before aggregation and binary pinning come first); buyers
prefer a cap to the number; or a vendor prices Bedrock and seat usage per
pull request across agents in its own dashboard.

## ADR-089 — Files: a two-panel file manager over a project's checkout and its worktrees, trash-only, read-only from a device

**Date:** 2026-10-28 · **Status:** accepted (owner, 2026-10-28: the
mockup's variant C, "agent-aware", as the product, and variant A's classic
Norton Commander look as a selectable look; variant B not built).
Contract: [03-contracts.md § Files tab](03-contracts.md#files-tab-two-panels-over-a-checkout-and-its-worktrees);
screen: [04-ui.md § Files tab](04-ui.md#files-tab).

**Context.** An agent works in a worktree; the person reviews it in a diff
(Changes) or opens files one at a time (file tabs). Neither answers "what
is different between my checkout and the agent's, folder by folder", and
neither moves a file across. The owner asked for "Norton Commander in our
themes". A file manager inside a daemon that agents and paired devices
also reach is a filesystem-write API, so its scope is the decision.

**Decision.**

- **A tab kind of its own, `files`, one per project.** Two panels, Norton
  Commander's keys (Tab, arrows, Enter, Backspace, Insert/Space, F3–F8),
  with ⌥3–⌥8 (Alt+3–8) beside the F-keys because a Mac's top row is media
  keys without fn. → and ← expand and fold a folder in place, as
  Finder's list view does (owner, 2026-10-29); Enter still goes into it.
  Opened by ⇧⌘X (Ctrl+Shift+X), the palette and the
  project menu; on the dashboard at `#/files`.
- **Agent-aware.** Left the checkout, right an agent's worktree; *Compare*
  marks what differs and what is on one side only, from git's view of the
  two checkouts plus a byte comparison of the candidates; *What <agent>
  changed* filters to the worktree's changes since its merge base; View
  shows a unified diff left → right.
- **Confined to roots Caprock already tracks.** A path is relative to the
  project's folder or one of its linked worktrees (by git's name), clean,
  and resolved with every symlink followed inside that root's real
  location; anything else is refused. There is no route to the rest of the
  disk. A write acts on the named item itself, never through a link at its
  end. `.git`, and a folder holding a `.git` (a nested repository or a
  worktree), are never copied, moved or trashed.
- **Delete is the OS Trash, never a permanent delete.** macOS
  `NSFileManager trashItemAtURL` through purego (no cgo, no Apple Events
  prompt); Windows `SHFileOperationW` with `FOF_ALLOWUNDO`, refused off a
  fixed local drive and over 1 GB, where the Recycle Bin would delete
  instead; Linux and the BSDs the freedesktop.org home trash by rename,
  refused across file systems. Where the Trash cannot take an item the
  call is refused with the reason; there is no fallback to `rm`.
- **No git in v1.** Copying from a worktree into the checkout is a plain
  file copy, said so in its confirm; it lands as an uncommitted change. A
  copy that would replace asks first; a move never replaces.
- **No mutation from another device.** The reads (list, compare, changed,
  diff) are open to paired devices as the file tab's are; copy, move,
  mkdir and trash are this machine's only — not a viewer's, not a
  controller's, not another computer's — refused at the gate and in the
  handler. So nothing over the relay or the LAN changes a file.
- **Two looks.** Caprock's, from the palette's tokens, and *Norton*'s, the
  CGA palette on this view only, kept per viewer.

**Consequences.** A new package `internal/trash` and
`internal/projects/fsops.go`; eight routes under `/v1/projects/{id}/fs/`;
no migration. The component fills whatever box hosts it and has a
one-panel layout under 720px, so the planned right-side drawer on a
session's page (the owner's open question, 2026-10-28) can host it
unchanged.

**Revisit if:** people want Copy into the checkout to apply the agent's
change as git does (a one-file cherry-pick), or mutation from the phone; or
a platform's Trash proves unreliable for the items people delete (then
disable Delete there, never `rm`).

## ADR-090 — At a usage limit, a session continues on another provider or sign-in: the same conversation where it can be, a summary where it cannot

**Date:** 2026-11-03 · **Status:** accepted (owner, 2026-11-02 and
2026-11-03, translated: "on a rate limit switch right there to Codex,
DeepSeek or Kimi with the context; more choice is better", then "of course,
do it all"; UI variants V1, a one-line strip under the terminal, as the
default "Ask me", and V3, Settings → *When a limit is reached* with an
automatic order, a return after the reset and a toast with Undo, picked
2026-11-03). Amends ADR-048 (a resume stays on its
subscription). Contract: [03-contracts.md § Continue on another
provider](03-contracts.md#continue-on-another-provider), § Session limit
DDL (migration 0078), § Limit returns DDL (migration 0081).

**Context.** When a Claude plan's five-hour or weekly window runs out,
Claude Code ends the turn with a synthetic "You've hit your … limit" line
and the session sits idle until the reset — hours, or days for the weekly
one. The user may have another way to run the same work: an added Claude
sign-in (ADR-048), DeepSeek on their own key, now Kimi on theirs, or Codex.
Until now each was a fresh start, and ADR-048 kept a resumed session on the
subscription it ran on, because its conversation is in that directory and
nowhere else.

**Decision.**

- **The limit is read from the transcript.** The synthetic line carries the
  structured refusal (`error: "rate_limit"`, `quotaLimits.resetsAt`,
  `rateLimitType`), not only its text; Caprock stores it on the session
  (`limit_hit`) and clears it at the next real reply. Not the status line's
  windows: they are per sign-in, sampled, and say nothing about which
  session was refused.
- **Same directory, same conversation: a fork.** DeepSeek and Kimi run
  Claude Code itself, so `claude --resume <id> --fork-session` in the
  directory the conversation is in, with the provider's environment, carries
  the whole context. A fork, not a resume under the old id: the new session
  is its own row, on its own subscription and spend, with `parent_session`
  the original, and the original's history stays where it was.
- **Another Claude sign-in: copy the transcript, never move it.** Claude
  Code finds a conversation only under the configuration directory's
  `projects/<encoded folder>/`. The transcript is copied there under a new
  id (the `sessionId` fields rewritten as bytes, nothing re-encoded) and
  resumed. Copying under the old id was rejected: the target's tailer would
  read a second transcript of the same session and, since a session's
  subscription is set once, could file the original's history under the
  target. The copy's turns are priced once by the cross-session check that
  forks already need.
- **Codex: a summary, and it says so.** Codex cannot read a Claude Code
  conversation, so it gets the relay brief (ADR-032) as its first message,
  and every answer says `same_conversation: false` and "not the same
  conversation".
- **The original is stopped, only if it is ours.** Caprock started it, so
  ending its idle process is within rule 7; a session Caprock did not start
  was `409`, never signalled (until 2026-12-01: now carried on and left
  running, see the amendment below). The original ends only after the new
  process has started.
- **Automatic only when asked.** `limit_action` is `"ask"` by default; with
  `"auto"` the first available target of an ordered list takes the session,
  once per limit, and the app is told so it can show the move and Undo
  (continue-on back). The optional return after the reset runs only when the
  moved session is not mid-turn. It was held in memory at first; since
  2026-11-06 it is kept in `limit_returns` (migration 0081) and read back
  after a restart, and one due more than an hour before the restart is
  dropped rather than moving work later by a stale plan.
- **Kimi is DeepSeek's twin,** on Moonshot's published Claude Code variables
  and model ids (platform.kimi.ai, read 2026-11-03), with no price shown
  (rule 6).

**Consequences.** A conversation can now leave its subscription, which
ADR-048 forbade for a plain resume; it still cannot through `POST
/v1/agents`. A moved conversation exists twice on disk (the original and
the copy or fork); neither is deleted. Continue-on is a machine-only write:
a phone or another computer cannot move a session to another account. The
plan-window stop is untouched: it pauses below 100% to keep a turn alive,
which is a different job from carrying on after a turn has already failed.

**Amended 2026-12-01: a session Caprock did not start is carried on too,
and left running.** The inspector now moves a conversation to another
Claude Code sign-in by hand, from any session (04-ui.md § the agent
cockpit), and the owner wanted the move for every session, not only those
Caprock started (coordinator decision, 2026-12-01). Rule 7 forbids
signalling or typing into a process Caprock did not start; it does not
forbid reading its transcript and starting a new process of Caprock's own.
So for such a session continue-on no longer answers `409`: it copies or
forks the transcript, or sends the brief, exactly as for its own, and never
stops, signals or types into the original — the answer says
`left_running: true` (with `stopped_original: false`) and its note says the
original keeps running where it was started. Sessions Caprock started keep
the rule above: the original ends once the new process runs. The two copies
of the conversation then both run until the user ends the original; each is
its own row and spend. The automatic move and the return after the reset
are unchanged (they act only on sessions Caprock holds), and Undo of such a
move continues the copy — Caprock's own — back and ends it, the original
untouched.

**Amended 2026-12-02: what the continuation keeps, and what the move costs.**
The owner asked that a moved session come back as the one he left (and
"show what it costs"). The new session keeps: the **name** the user gave
the original (`sessions.name`, any target), so its tab and sidebar row read
the same; the **permission mode** the original last ran in, read from its
hooks (`bypassPermissions` starts as `--dangerously-skip-permissions`, so a
bypass session does not come back asking), exactly as reported — `default`
stays default, the spawn preference only when no mode was ever reported
(the next amendment); on another Claude Code sign-in the **model** (a `claude-` id) and,
new, the **effort** the original last ran at (`sessions.effort`, from its
hooks). Effort is not carried to DeepSeek or Kimi, whose models are not
Claude's, nor to Codex, whose levels differ. The move's question in the
inspector says what the first reply on the new sign-in costs, since the
prompt cache does not cross accounts: the context's tokens at the model's
pricing-table cache-write rate (`context.cold_call_usd`), labelled an
estimate at API prices (rule 6). It gives no share of the plan's limit:
Anthropic does not publish how many tokens a window holds (.ai/12-risks.md).

**Amended 2026-12-02: a moved session keeps its own mode, and the automatic
move never silently stops background work.** Two owner decisions the same
day (translated):

- **"Better keep the session's mode if possible."** Claude Code reports its
  ordinary mode as `default`, which `--permission-mode` does not take, and
  continue-on read that as "no mode" and fell back to the spawn preference —
  so a session that asked for permission could come back in bypass. Now the
  continuation runs in exactly the mode its hooks last reported: `default`
  starts with no flag (Claude Code's own default), every other mode as
  reported, and the spawn preference applies only to a session that never
  reported one.
- **"A warning and two options: finish now or wait."** Moving ends the
  original's process, and with it every background subagent, shell and
  monitor it started; the automatic move did that silently (it waited for
  nothing), and the return after the reset waited only for subagents. Now
  both count the work the app shows — subagents, background shells,
  monitors — and with any, the move is held, not made: the session's limit
  strip warns *Dspv hit its limit. Moving to Zen would stop: 2 shells, 1
  monitor.* with **Move now** and **Wait**, and the desktop app gets a
  notification (the existing notify frame, no new outbound call, rule 4).
  Move now moves at once. Wait — and no answer at all, which is the same —
  leaves it to the daemon, which moves once the work has ended and the
  session is between turns. A session with no background work moves exactly
  as before. Rejected: moving anyway and warning after (the work would
  already be gone), and asking with no default (an unattended session would
  sit at its limit for good). Held moves live in memory; after a restart
  the watcher finds the limit or the stored return again and holds it again,
  so no migration. Contract: 03-contracts.md § Continue on another provider
  (`pending_move`, `POST /v1/sessions/{id}/pending-move`).

---

## ADR-091 — New chat asks who works and where: a chat may run in a folder the user picked, marked by the request, and a folder may be labelled Work or Personal

**Date:** 2026-11-05 · **Status:** accepted (owner approved the mockup,
2026-11-05: on the phone New chat becomes three steps — who works, where,
the chat — with Work / Personal labels on folders). Amends
[ADR-071](#adr-071--chats-are-a-kind-of-session-marked-listed-apart-started-in-one-tap-read-as-a-conversation)
(and, for chats, ADR-034's spawn rule). Screens: [04-ui.md §
Chats](04-ui.md#chats); routes and DDL: [03-contracts.md § Chats
(HTTP)](03-contracts.md#chats-http), § Folder labels DDL (migration 0079).

**Context.** A chat always ran in a new folder of Caprock's own
(`chats/<stamp>`), so asking about a repository meant opening it as a work
session, read as a terminal and listed with the work. ADR-071 named the way
out in its *Revisit if*: "users want chats in a project folder of their
choosing (then the flag is set on spawn, not derived from the folder)". The
provider choice that ADR-090 added for a limit (DeepSeek and Kimi on the
user's key, Codex, other sign-ins) was not offered at the start of a chat.

**Decision.**

- **The flag comes from the request.** `POST /v1/agents {chat: true, cwd}`
  runs a chat in that folder and marks the session a chat; with no `cwd` it
  makes a chat folder as before. A session that continues a chat (`resume`)
  is marked too (`store.CarryChat`), since the folder can no longer tell.
  The path check stays for the chats workspace and for rows from before.
- **A phone may name the folder.** A controller's `chat: true` with a `cwd`
  is held to the rule every start from a phone is: an existing folder under
  home. Without a `cwd` it is unchanged.
- **Deleting such a chat never deletes its folder.** The folder is removed
  only when it is a chat folder (unchanged code); the confirm says *its
  folder stays*.
- **Who works reuses the limit strip's availability** (`continueChoices`,
  ADR-090): Claude on the own sign-in and any other signed-in one, DeepSeek
  and Kimi only while their keys are set, Codex when installed, then the
  other agents Caprock starts. A provider runs as `claude` with the
  provider's environment from the secret store, exactly as `subscription:
  "kimi"` always has; no key goes anywhere but that process's environment.
- **Labels are a small table, not settings.** Settings writes are the
  machine's only (ADR-067), and labelling is done from the phone, so
  `folder_labels` (migration 0079) has its own route that a controller may
  write for a folder under home and every device may read. A label covers
  the folders under it.
- **The desktop keeps one tap.** *New chat* still starts at once there;
  *In a folder…* beside it opens the same steps as a dialog.
- **The context line is true to rule 4.** The chat says which folder the
  agent sees and that only its model's provider gets what it reads — not
  "nothing leaves your Mac", since the agent sends what it reads to its
  model.

**Rules out:** a separate kind of session for project chats (a chat is a
session, ADR-071); labels in settings (a phone could not set them); labelling
a project-less chat (its folder is Caprock's; a label covers folders the user
chose); a model picker inside the steps (the model chip stays beside New
chat).

**Revisit if:** users want labels beyond Work and Personal, or on
project-less chats; or a chat in a project folder should show with the work
as well as in Chats.

## ADR-092 — A Morning summary: one Telegram message a day, off until switched on, from data Caprock already holds

**Date:** 2026-11-05 · **Status:** accepted (owner approved the mockup,
2026-11-05). Builds on [ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine)
(the bot, the paired chat) and [ADR-057](#adr-057--caprock-mail-an-imap-client-inside-the-daemon-off-until-the-user-adds-an-account)
(Caprock Mail and its AI triage). Contract: [03-contracts.md § Morning
summary](03-contracts.md#morning-summary).

**Context.** The owner starts the day by opening three screens — Mail, Home,
History — to learn what came in and what ran overnight. Every figure he
reads there is already in the daemon. A single message in the chat he
already reads in the morning answers the question before he reaches the
computer.

**Decision.**

- **One message, three sections, each left out when empty.** A header *Good
  morning · Thursday*; **Mail** — *N important of M new*, then up to five
  `Sender: subject` lines, newest first; **Agents overnight** — per project,
  the sessions that ended since the last summary, with how many stopped at a
  usage limit or exited with an error; **Waiting for you** — the live
  sessions Home shows under Needs you (permission, question, plan, an error
  stop, an ask) and the tasks in the board's needs-you column. Nothing at
  all is one line: *Nothing new since the last summary.*
- **No new judgement, and no model call.** Mail's "important" is the label
  its triage already stored; the section is left out when Mail has no
  account, shows its sample inbox, or its AI sorting is off. "Finished" is a
  session row ended in the window with work that day (`daily_sessions`
  leads, so the query never reads all of `sessions` or `events`). "Exited
  with an error" is an exit code from 1 to 127: 128 and above, and -1, are a
  signal — a stop someone asked for — and are not called failures. "Waiting"
  is the Home screen's own reading (`api.Server.WaitingSessions`). Every
  number is a count from those rows (rule 6).
- **Off until switched on, at a time the owner picks.** Settings → Telegram,
  under the alerts: a switch, a time (08:00 local until chosen), the
  sentence of what is sent, and *Send a test summary now*. Free, like the
  alerts: it reads nothing the free product does not already show.
- **Once a day, and late rather than never — but not in the afternoon.** The
  daemon asks every minute whether it is due: switched on, a bot and chat
  set up, not sent today, and now inside today's window — from the set time
  to noon, or four hours for a time set at noon or later. A Mac asleep at
  08:00 sends on waking that morning; opened after noon it sends nothing
  that day. The day is written (`meta.morning_day`) before the send, as the
  weekly report's week is, so a failing network or a restart costs at most
  that morning's message and never sends two. "Since the last summary" is
  the last one's time, a day back at most. A test send counts for neither.
- **Through the bridge's outbox, under `/mute all`.** The message goes at
  Telegram's pace with the alerts; `/mute all` holds it back and Settings
  says so. Never `getUpdates`: only the existing poller reads the bot.
- **Buttons only where they open something.** *Open mail* (when the mail
  section is there), *Answer agents* and *More* open `#/mail`, `#/` and
  `#/history` on the phone's page: m.caprock.dev (or the owner's own) while
  access from anywhere is on, else the dashboard's Wi-Fi or Tailscale
  address while phone access is on, else no buttons.

**Rule 4.** Not a new destination and not a new integration: the message
goes to the Telegram chat the owner paired, through the bot he created —
the integration rule 4 already names, off by default, revocable, to a
destination he chose. What is new is the content: the sender names and
subjects of mail the triage marked important. ADR-047 asks that the switch
say what it sends, so the Settings row names exactly that — sender names and
subjects, project names, session counts — and that a mail's body and what an
agent wrote are never sent. CLAUDE.md's rule 4 paragraph is unchanged.

**Not built.** Failed CI and pull requests waiting for the owner's review:
the daemon holds no stored review requests and reads CI from GitHub on
demand, so either would be a new call on a schedule. A later version can
add them under the GitHub integration's own switch.

## ADR-093 — Older tool output is stored zstd-compressed in the background, off until switched on, with no dictionary

**Date:** 2026-11-06 · **Status:** accepted (owner, 2026-11-06: "do the
compression ourselves, but so that other users don't suffer", translated);
off by default in its first release. Proposed by SergeAx in
[#672](https://github.com/dspv/caprock/issues/672); stage 1, moving the
fields the Tools screen reads out of the payload, was #798, and #768 gave
events an integer session key. Contract: [03-contracts.md § Compressed tool
payloads](03-contracts.md#compressed-tool-payloads-migration-0080).

**Context.** Keeping every session is the product, so deleting history is
not the answer to a growing file. On the owner's database (2.5 GB, 886,532
events, 2026-11-06) the payloads are 1.6 GiB, and tool calls and their
results 1.4 GiB of it; the prose is under 0.2 GiB.

**Decision.**

- **Only `tool.pre` and `tool.post`, only older than a day.** The prose stays
  plain, so prose search, Second Brain and the handoff read exactly what they
  read before and cost what they cost. A row that would not shrink by a tenth
  stays plain.
- **zstd in pure Go, no dictionary.** `klauspost/compress/zstd` (already a
  dependency, no cgo), level 3. On 10,000 of the owner's newest tool rows a
  64 KiB dictionary trained on 20,000 of that install's own older rows gave
  3.07×, against 2.40× without (2026-11-06): about 130 MiB more on that file.
  It would cost a training step, a table of dictionaries every compressed row
  names, and a single row whose loss makes every compressed payload
  unreadable; a copied database would need its dictionary to be read outside
  Caprock. A dictionary trained on other people's rows and shipped in the
  binary is ruled out by rule 4: it is made of their strings. The library's
  next level (`SpeedBetterCompression`) gave 2.42×, for a fifth less speed.
- **A JSONB string around a standard frame, in the same column.** `0xEA`,
  four bytes of length, the frame. SQLite's JSON functions read it as a
  string with no fields, so a statement that does not decompress gets NULL,
  never an error that fails the query. That is what lets the prose readers
  stay bare and free; the readers of tool rows go through `store.ZPayload`,
  where a plain row never leaves SQLite. A test fails on any statement that
  reads the column bare without a stated reason.
- **Only while idle, never at start or on the write path.** After 30 quiet
  minutes, 500 ids a step, each step's writes and cursor in one short
  transaction, resting twice as long as the step took, stopping at the first
  write. Turned off, the same job restores every row, when the disk has room.
- **The space comes back.** Incremental vacuum returns the freed overflow
  pages; after a pass that saved 256 MiB or more, one VACUUM under the
  existing free-disk rule packs the rest. Measured on the copy: 2,524 MiB →
  1,945 MiB with incremental vacuum alone → 1,511 MiB after the VACUUM.
- **An older Caprock refuses the database.** Migration 0080 moves the schema
  version, so ADR-082's guard refuses it with its one-line message instead
  of an older binary reading compressed rows as empty — or overwriting one
  through a repair's `json_set`.
- **Off by default, and Storage says what it would do.** The switch is under
  Status → Storage with the saving on the user's own database: measured from
  the frame headers once something is compressed, and before that an
  estimate from 2,000 of their own tool rows compressed in memory, labelled
  as one. The owner turns it on first; the default changes in a later
  release, after it has been measured on his machine.

**Rules out:** compressing on the write path (the owner's condition, and it
would slow every hook a little for a saving that waits a day anyway);
compressing the prose (search would read through a decompression for about
a tenth more saving); a dictionary, for the reasons above; a new column or
table for the compressed form (a rewrite of `events`, which #768 just did).

**Revisit if:** the saving measured on the owner's database falls well short
of the estimate; the Week screen or a session's events become noticeably
slower on compressed weeks; or a per-install dictionary is wanted for the
last 130 MiB — the format leaves room for one (the frame names it).

**Amended 2026-11-07: the steps run while agents work; the pack is the
user's.** Status: accepted (owner, 2026-11-07). The setting was on all night
on the owner's machine and compressed nothing (`payload_zstd_cursor` 0): his
agents run around the clock, 300 to 700 events an hour overnight, the longest
gap 11 minutes, so "after 30 quiet minutes" never came — and, he says, more
and more users keep agents running all day.

- **The short steps need a pause, not idleness.** Compression (and restoring),
  the base64 compaction and incremental vacuum run one step at a time after
  5 s with no write (`calmFor`). In his last 24 hours (25,197 events) gaps of
  5 s or more left 14.7 hours to work in; gaps of 30 minutes, none. A step is
  short — 27 ms on average, 98 ms at most for 500 rows of compression, 96 ms
  median for 4 MiB of incremental vacuum, on a copy of his database — and it
  **yields**: it runs on a context the write gate cancels, so a hook or a
  transcript line that wants the database interrupts it, SQLite rolls it
  back, and it is done again at the next pause. After each step the job rests
  **nine times** as long as the step took, so it uses at most a tenth of one
  core (it rested twice as long before, a third). 5 s rather than 2: a turn's
  hooks come within a second or two, and 5 s still leaves most of the day.
- **The VACUUM stays off the background path** unless the real 30 minutes
  come: it holds the write lock for about a minute on a 2 GB file. Measured on
  the copy after compression and incremental vacuum: 2,001 MiB to 1,559 MiB
  in 49 s and in 56 s; 2,595 MiB to 2,477 MiB in 108 s uncompressed.
- **"Pack database" is offered in the window's status strip** once compression has
  caught up and a pack would free at least 256 MiB, with an estimate of the
  time (used size over the rate of the last pack on this machine, or 24 MiB/s,
  the slowest measured) and of the saving (a sample of 4,000 pages; 387–397
  MiB estimated where 442 were freed, 115–125 where 118 were). The user
  starts it (`POST /v1/storage/pack`).
- **During the user's pack, events wait instead of interrupting it.** The
  recorder — the one path every hook event, transcript line and import takes
  — is held from just before the VACUUM until it commits; what arrives is
  kept in memory and written after, on a context nothing cancels. The shim
  still exits 0 within its budget (rule 3): a session never waits, and loses
  only an answer that comes after the write (a task runner's Stop decision,
  a SessionStart handoff). Other writes wait SQLite's 5 s and may get a 503
  the dashboard retries; the strip's popover says new events wait before
  the user starts. The log is folded back after the recorder is let go, by checkpoints
  that never hold a writer up for more than 200 ms.
- **Progress is measured, not timed**: the temporary copy's size, then the
  log's, then the bytes written while folding, a third each; where the OS
  gives no reading (Windows, for the first and last), the bar moves with the
  phases only.

**Rules out:** buffering hook events on disk in the shim during a pack (a
second write path, for a minute the recorder already covers in memory);
running the VACUUM in the background step by step (SQLite has no such
VACUUM); a timer-driven progress bar.

**Revisit if:** steps measurably slow a session's hooks (the recorder's write
latency rises while compression runs); a pack's hold proves too long for
someone's agents (then: `VACUUM INTO` a copy while events flow, and a swap);
or the estimate of the saving errs high on someone's database.

## ADR-094 — Jarvis V1: a deterministic digest, no model

**Date:** 2026-11-15 · **Status:** accepted (owner approved, 2026-11-15).
Builds on the Now screen's narration (§ Needs you and Done in
[04-ui.md](04-ui.md)) and the Work board
([ADR-064](#adr-064--the-work-board-a-branch-is-the-unit-of-work-columns-derived-and-never-stored-estimates-only-with-a-measured-basis)).
Contract: [03-contracts.md § Jarvis](03-contracts.md#jarvis).

**Context.** A person running five to ten agent sessions at once switches
between projects to learn which of them wants something and what the rest
are doing. Every fact that answers it is already in the daemon: the
session list's narration says who waits on a permission dialog or a
question, the loop detector says who is stuck, the agent's own task list
says how far its plan is, and the events say what it cost today.

**Decision.**

- **One read, `GET /v1/jarvis`, for one screen.** A headline (working,
  waiting on you, stuck, live; sessions and spend today), the items that
  need the person — permission dialogs, questions, the task runner's
  approvals, loops, most urgent first — every live agent with what it is
  doing now and its plan, and the projects with live sessions.
- **Deterministic, no model, zero tokens.** Every field is read or folded
  from what is stored or held in memory, the same way the screens that
  already show it read it: the state and the needs from the session
  summary's narration (`api.Server.summarize`, as the Home screen and the
  Morning summary read them), "now" from the newest main-thread call as the
  cockpit names a subagent's, the plan from `store.SessionTodos`, cost from
  the priced events. Nothing is guessed that the Now screen does not
  already guess (an ended turn that reads as a question is still marked a
  guess there). A summary written by a model is a later version's call,
  under its own switch.
- **Cheap enough to poll.** The screen reads it every two seconds while
  open and on live frames, so the digest only reads live sessions, reuses
  the session list's per-generation cache for each one's events and task
  list, and sums today's spend from covering indexes.
- **Controllable is rule 7, not a preference.** An item or agent is
  `controllable` only when Caprock started the session and holds its
  terminal; the screen offers to answer or type only there.

**Not built.** Detection of what a session started by hand without hooks
is asking: it reads as the Now screen narrates it, no better. The task
runner's approvals name no session.

## ADR-095 — Cursor is read from its own database, at Cursor's own cost, its CLI through opt-in hooks; its overhead is estimated beside Claude Code's

**Date:** 2026-11-16 · **Status:** accepted (owner asked for it, 2026-11-16).
Follows [ADR-069](#adr-069--hermes-agent-is-read-from-its-own-database-priced-by-hermes-with-its-background-runs-shown-apart-caprock-can-start-it).
Details: [25-cursor.md](25-cursor.md). Contract: [03-contracts.md § Cursor](03-contracts.md#cursor).

**Context.** The owner asked for Cursor support complete enough that someone
working in Cursor can use Caprock instead, with every model Cursor offers
counted, and — if it can be caught — the size of the prompt Cursor adds,
because Claude on Cursor felt slower and costlier than Claude Code. Cursor
keeps its editor chats in a 6.6 GB SQLite file beside the user's sign-in,
records a cost for some chats and not others, keeps one request's token count
per turn, and gives its CLI hooks that carry no tokens. Its permission hooks
block the action when their answer does not parse.

**Decision.**

- **Editor chats are read from `state.vscdb`, read-only, by key.** Only the
  `cursorDiskKV` rows for chats and messages; never `ItemTable`, which holds
  the sign-in. Polled every 10 s and skipped while the file is unchanged.
- **Cost is Cursor's, or none.** `usageData` per chat and model is carried
  as recorded, reconciled as totals change. A chat without it is unpriced,
  its tokens shown and named, never priced from the table: tried against the
  chats Cursor did price, the table's figure over Cursor's token counts was
  off by half to double, because one request per turn is recorded and there
  is no cache split.
- **The CLI is observed through Cursor's hooks, installed only on the user's
  click**, merged into `~/.cursor/hooks.json` beside other tools' entries,
  and removable byte for byte. Only events that decide nothing are
  registered; the shim answers Cursor's neutral reply before anything else
  and exits 0 on every path (rule 3). A hook for a chat the editor database
  holds is dropped.
- **Caprock starts and continues `cursor-agent`** with `--model`, `--force`
  for bypass, and `--resume <chat id>`. Models are typed, because Cursor's
  list depends on the account and comes over the network.
- **Overhead is an estimate with its method beside it.** Per chat: the first
  measured request minus everything readable before it, at 4 bytes a token,
  counted only when that readable part is at most a quarter of the request.
  Claude Code's comparable figure is its first request's exact prompt size
  minus the typed prompt. Both are grouped by model family and shown
  together on the Cost screen, and Cursor's on the chat's own page.

**Consequences.** A Cursor chat with no recorded cost leaves the Cost
screen's total partial, said so on the screen. A CLI chat shows turns and
tools but no tokens. The owner's Cursor history (2025) and Claude Code
history (2026) share no model, so the side-by-side comparison has no common
row on his machine yet. Cursor's background agents and team usage live on
Cursor's servers and are not read.

## ADR-096 — Jarvis V2's core: a question answered from its card, a log of what Caprock did on its own, and a session resumed after its usage limit resets

**Withdrawn 2026-11-16** by [ADR-098](08-decisions.md): reverted in 0.178.1.

**Amended 2026-12-07** (owner, translated: "in this case it's like I can't
do anything from the phone. Fix it"): answering a question from its card
returns, on the session chat's question card rather than Jarvis's, as `POST
/v1/agents/{id}/answer` ([03-contracts.md § Answer a
question](03-contracts.md#answer-a-question)). Only that mechanism comes
back — the keys, the screen read before typing, 409 and 422, rule 7, a
controller phone only — with its safety rules below unchanged; the keys were
read again in Claude Code 2.1.337, which can hide the Other row, so a text
answer now also needs the empty Other row on the screen. The Handled log,
the resume after a limit reset and the V2 screen stay withdrawn.

**Date:** 2026-11-16 · **Status:** accepted (owner approved the Jarvis V2
mockup, 2026-11-16). Builds on
[ADR-094](#adr-094--jarvis-v1-a-deterministic-digest-no-model), the
permission buttons ([ADR-035](#adr-035--a-permission-prompt-is-answered-with-a-button-found-by-its-hook)) and the moves at a usage limit
([ADR-090](#adr-090--at-a-usage-limit-a-session-continues-on-another-provider-or-sign-in-the-same-conversation-where-it-can-be-a-summary-where-it-cannot)).
Contract: [03-contracts.md § Jarvis](03-contracts.md#jarvis), § Jarvis
handled DDL (migration 0082), § Continue on another provider (*Resumed
after the reset*). The Jarvis brain (a model on the user's own
subscription) is the next ADR.

**Context.** Jarvis V1 says what needs the person; it cannot answer any of
it. The commonest item is an agent's question dialog with two to four
options, one marked recommended — a choice the person makes in one tap, if
the tap could reach the terminal. Meanwhile Caprock already acts on its
own — moves a session at its limit and back, ends one when done or idle,
sends the morning summary — and nothing shows the person, on their
return, what was done for them. And a session that a usage limit stopped
sits stopped after the window reopens until someone types "continue".

**Decision.**

- **A question dialog is answered from its card, in a session Caprock
  started.** Until now AskUserQuestion got no buttons at all (ADR-035:
  its options are answers, not Yes and No). It now gets them, as an
  explicit per-item action of the person, through `POST
  /v1/jarvis/answer` — never on its own (the brain's auto-answers, under
  their own switch and policy, are the next ADR's). The keys are the ones
  Claude Code itself reads: read from the bundled JavaScript of the
  installed Claude Code 2.1.325, read-only, nothing run. A digit picks an
  option and one question is submitted on the pick; the Other row is
  focused by its digit, typed into and submitted with Enter; the preview
  view takes the digit as focus and Enter as the pick. A test pins the
  table and names the build it came from.
- **Nothing is pressed blind.** As for a permission button, the screen is
  read first: the numbered options at its bottom must start with the
  dialog's labels in order, with the selection marker on one; otherwise
  `409` and nothing typed. Several questions in one dialog and a
  multi-select are left to the terminal (`422`): their keys differ and a
  wrong one submits a half answer. Only Claude Code: Codex has a question
  tool (`request_user_input`), but Caprock does not observe it as a need,
  and OpenCode's reads as one but is not typed into.
- **Handled for you is a log, not a notification.** Every action Caprock
  takes on its own is written to `jarvis_handled` with one line of what and
  why — a move at a limit (with its Undo: continue back where it came
  from), a move back after the reset, a resume after the reset, an end when
  done, an idle end, the scheduled morning summary, and the brain's
  auto-answers — and announced as a `jarvis` live frame. Rows older than 30
  days are deleted as new ones are written. One writer,
  `Daemon.RecordHandled`, so the brain's items are the same shape.
- **A session a usage limit stopped is continued once the limit resets —
  on by default.** The reset time is already on the session
  (`limit_hit.resets_at`, ADR-090). A minute after it, "continue" goes
  through the session's message queue as Jarvis's Continue button sends
  it: typed at its prompt, or queued behind what waits. Once per limit;
  not for a session someone set going again since, one moved elsewhere,
  one mid-turn, or one whose reset is unknown or more than six hours past.
  Never for a session Caprock did not start (rule 7). It is on by default
  because the person who left an agent at its limit wanted the work
  finished, and the one action is the one they would take; Settings → When
  a limit is reached switches it off (`limit_auto_resume`).

**Rules out.** Pressing keys for a dialog the card did not describe;
answering a multi-question or multi-select dialog by tap; resuming a
session Caprock did not start; a notification per handled item (the log is
read when the person comes back).

**Revisit if:** a Claude Code release changes the dialog's keys (the pinned
test and the screen check are the alarm: read the bundle again); people
want multi-question dialogs answered from the card (a review step per
question would be needed); or resumes after a reset fail often enough that
a second "continue" is wanted.

## ADR-097 — Jarvis V2's brain: the person's own agent, headless and without tools, routes plain speech and answers routine questions

**Withdrawn 2026-11-16** by [ADR-098](08-decisions.md): reverted in 0.178.1.

**Date:** 2026-11-16 · **Status:** accepted (owner approved the Jarvis V2
plan, 2026-11-16: "let it run on the subscription the user picks, Claude by
default", translated). Builds on
[ADR-094](#adr-094--jarvis-v1-a-deterministic-digest-no-model) (the digest)
and ADR-096 (the Jarvis V2 core: decision cards, the answer path, the
Handled log). Contract: [03-contracts.md § Jarvis
thread](03-contracts.md#jarvis-thread). What leaves the machine:
docs/jarvis-brain.md (doc removed in 0.178.1).

**Context.** Jarvis V1's command line took `@project text` and nothing
else, worked out in the browser. A person talking to Jarvis — typed, or
held-to-talk on a phone — says "tell the caprock one to rebase", "what is
stuck?", "pick the recommended one in web". That needs a model. Caprock has
no model of its own and sends nothing readable to a server of its own (rule
4); the person already pays for Claude Code or Codex, signed in on this
machine, often on more than one sign-in (ADR-048).

**Decision.**

- **One thread, stored locally.** Every message to Jarvis and every reply
  is a row of `jarvis_thread` (migration 0083), read by `GET
  /v1/jarvis/thread` and pushed on the live socket. A message is
  `POST /v1/jarvis/say`.
- **Deterministic routing is the floor.** With no brain chosen, the brain
  off, signed out or failing, a message is routed the way V1's command
  line routed it, now in the daemon: the project given, else the
  `@mention`, else the most recently active project; its most recently
  active agent Caprock started gets it through the queue, else a new agent
  starts in its folder. The reply says what happened in plain words, and a
  failed run says that it failed and that the message was routed without
  it.
- **The brain is the person's own agent, on the sign-in they choose.**
  `jarvis_brain: {agent: claude|codex|off, sub?, auto_answer}`; absent until
  the person chooses once (the screen's first-use card names what is sent
  where, Claude preselected). It runs `claude -p` or `codex exec` headless,
  with no tool, no MCP server, no hook, no settings or memory files and no
  session written, from an empty folder of Caprock's, with
  `CLAUDE_CONFIG_DIR` or `CODEX_HOME` pointed at the chosen sign-in. Claude
  Code runs `--model sonnet`: routing and a routine choice need no more,
  and it weighs on the person's plan less than their default. Never an API
  key of Caprock's, and never DeepSeek or Kimi (an API key is not a
  sign-in). This is the footing of Second Brain's extraction (ADR-063),
  AI;DR (ADR-072) and Mail's summaries: the person's own agent calling its
  own provider, which their sessions already do, not a call of Caprock's —
  so rule 4 holds by the setting saying what is sent and where (ADR-047),
  and nothing runs until it is chosen.
- **It is given the message and the digest's summary, nothing else.** The
  message, the project it was addressed to, each need's kind, project,
  session id, title and options, each live agent's session id, project,
  title, state, now-line and whether Caprock may type into it. No
  transcript, file, folder path or code. For an auto-answer: the question,
  its options, the project and the agent's title.
- **Its answer is a fixed JSON schema, and every action is checked.**
  `send` only to a session Caprock started and holds (rule 7), `start` only
  in a known project with a known folder, `answer` only on an answerable
  question need; what could not be done is said in the reply. 90 s per run,
  at most two at once, one per message.
- **Auto-answer is narrow, and has a guard the model cannot talk past.**
  Only a single single-select question dialog in a session Caprock started,
  on screen 5 s, never a permission, a plan or prose. A deterministic list
  of deny words (push, merge, deploy, release, publish, delete, pay,
  credential, token, send, email, production, migrate, …) over the question
  and every option keeps it from even asking the model; the model must call
  the choice routine, preferring the agent's recommended option. Each
  answer is a Handled item with its reason and a thread line. On by default
  once the brain is on (`auto_answer: "routine"`), switched off by `off`.
- **Its cost is shown in Jarvis, not as the person's work.** A run writes
  no transcript and fires no hook, so it is never a session on Now or Cost;
  the cost Claude Code reports is kept on its thread row and summed into
  the digest's `brain.spent_today_usd`. Codex reports none.
- **"Done:" closes the loop.** An agent Jarvis gave work to is watched
  until it has worked and stopped, and the thread says so with its last
  words.

**Not built.** Verified only with fake `claude` and `codex` binaries that
check the flags; the real CLIs' flags were read from their `--help` (Claude
Code 2.1.325, codex-cli 0.163.0, 2026-11-16) and never run against an
account. Codex reports no cost, so its runs count without one. A Codex
signed in through the OS keyring leaves no `auth.json` and reads as signed
out. The brain sees only live sessions; it cannot read what an agent wrote.
Scheduled work and reviving stuck agents (the rest of the competitor's
"master agent") are later versions' calls.

## ADR-098 — Jarvis V2 is withdrawn; the screen goes back to V1

**Status:** accepted 2026-11-16.

**Context.** Jarvis V2 (decision cards with answers, Handled for you, a
chat, hold to talk and a model behind it) shipped in 0.178.0. The owner
tried it the same day and found it hard to understand next to V1, which
was clear (owner, 2026-11-16, translated). It was checked on a preview
with a fake `claude`, never on a live session.

**Decision.** Revert V2 whole: the screen, the answer and chat endpoints,
the brain, the Handled log and the automatic continue after a limit reset.
Jarvis is the V1 digest again ([ADR-094](08-decisions.md)). The two tables
V2 created stay, unused, because an applied migration cannot be taken back.

**Consequences.** Anything new on Jarvis comes back one piece at a time,
shown to the owner on a live screen before it ships.

**Amended 2026-12-07** (owner): the owner had disliked the V2 screen, not
its answer mechanism. Answering a question dialog by tapping an option
returns on the session chat's question card ([ADR-096](08-decisions.md),
amended the same day); nothing else of V2 comes back with it.

## ADR-099 — Adding a computer is a checklist on the computer that runs agents, and the laptop reads its readiness

**Date:** 2026-11-20 · **Status:** accepted (owner, 2026-11-20, variant A of
the mockup, with the scope widened the same day to computers reached over
SSH). Builds on [ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others)
(other computers) and [ADR-046](#adr-046--the-agent-pickers-list-every-agent-with-what-it-lacks-grok-build-is-a-sixth-agent-custom-agents-are-free)
(the fix is typed, never run). Contract: [03-contracts.md § Setup
checklist](03-contracts.md#setup-checklist); screens:
[04-ui.md § Other computers](04-ui.md#other-computers).

**Context.** The owner's first real two-computer test — a MacBook driving a
Windows PC — got lost in five places: the role cards (*The main one* /
*Connects to another*) did not say which to pick for the computer that runs
agents; *Turn on access from anywhere* read as opening the computer to the
internet; nothing said the PC lacked Git and Claude Code, and Claude Code on
Windows needs Git for Windows; after linking, the laptop showed the PC and
nothing said whether it was ready or what came next; and a computer could
not be renamed from the sidebar. He asked the same day (translated) for "a
very convenient, simple and clear process for connecting machines, both
local and remote" — remote meaning a VPS or VM with no screen, set up over
SSH.

**The decision.**

- **One readiness route.** `GET /v1/setup` answers this computer's readiness
  for running agents as five items in order — `git`, `agent`, `signin`,
  `project`, `link` — each `ok`, `missing`, `unknown` or `not_needed`, with
  a label, a sentence that says what to do, and, where one command does it,
  that command (`internal/readiness`, gathered by the daemon). It is read
  only and names no token or account, and no path but the two the steps
  need (amendment below). A linked computer may read it
  (`computerRoutes`), so the laptop asks `/v1/m/{id}/v1/setup`.
- **Three faces of the same list.** Settings → Computers on the computer
  that runs agents (the cards now read **Run agents for another computer**
  and **This is where I work**; the stored values are unchanged), a compact
  version on Home while that role is chosen and something is missing (no
  first-run modal: most people have one computer), and `caprock setup` in a
  terminal, with `--link` ending on `caprock pair --computer`'s link and
  Allow prompt. Every item says the next thing to do; one that no button can
  fix (Git on Linux, a project over SSH) says exactly what to run.
- **Install and Sign in stay typed commands** (ADR-046): a shell tab opens
  with the command at the prompt and the person presses Enter. The owner
  accepted it for this (translated: "if it is really needed, ok"). Running
  an installer from a daemon would hide what runs, would need the
  administrator prompt Windows shows for Git anyway, and would make Caprock
  the author of changes to the person's machine. The commands: Git for
  Windows through `winget install --id Git.Git -e --source winget`, the
  Command Line Tools through `xcode-select --install` on macOS, nothing on
  Linux (the package manager is the distribution's; the sentence names
  apt, dnf and pacman); the agents' own install and sign-in from the
  catalog.
- **Found without restarting Caprock.** A program installed after the daemon
  started is not on the daemon's PATH. Git and the agents are looked for on
  the user's PATH as it is now: on Windows the system and user `Path` from
  the registry (`HKLM\…\Session Manager\Environment`, `HKCU\Environment`),
  expanded, read again at most every two seconds, which sessions and shell
  tabs started afterwards get too; on macOS and Linux the login shell's
  environment, refreshed in the background once a minute old. Claude Code
  not found at start is looked for again on each check. Where the PATH
  cannot be read fresh, Git's sentence ends *Restart Caprock to see it*.
- **Git is looked for, never run.** On a Mac `/usr/bin/git` is Apple's stub
  that opens the Command Line Tools installer when run; it counts only when
  the tools or Xcode are installed. Git for Windows' own folders count even
  when its installer left them off the PATH.
- **Sign-in is read by presence, never content**, as ADR-048 reads a
  subscription: Claude Code's `oauthAccount` in `.claude.json` or its
  `.credentials.json`, Codex's `auth.json`, any of Caprock's subscriptions,
  or a credential variable the login shell exports. Claude Code writes
  `oauthAccount` whenever it signs in, so its absence is `missing`. Codex may
  keep its sign-in in the system keyring and write no file, so its absence
  is `unknown`: offered with Sign in, never ticked. The Keychain is never
  touched and nothing is run.
- **The link** is `ok` when access from anywhere is on and a computer is
  allowed here; else it names the computer waiting for Allow, or says that
  access from anywhere is off. Beside Turn on, one line: *End-to-end
  encrypted. The relay sees that your computers talk, never what. Nothing
  reaches this computer until you press Allow here.*
- **The laptop reads readiness**, never asks the other computer to change:
  chips for online, the agent, signed in, the number of projects, the OS and
  memory (from `/v1/resources`), and **Start an agent there**, which opens
  New agent on that computer; or *<name> needs one more step: … Open
  Caprock on it and finish its checklist, or run `caprock setup` there over
  SSH.* A computer running a Caprock from before this answers 404 and shows
  nothing new.
- **Rename from the sidebar**: the computer's row has the row menu
  (right-click, Shift+F10, the context-menu key) with Open and Rename, on
  the existing `PATCH /v1/machines/{id}`.

**Rejected.** Installing from the laptop (variant B of the mockup): Git's
administrator prompt and the sign-in's browser open on the other computer's
screen, so from the laptop it reads as "pressed and nothing happened".
Installing without a terminal: slower to build and opaque. Only fixing the
words (variant C): the PC would still not say it lacks Git.

**Not detected.** Whether Codex is signed in when it uses the keyring
(`unknown`); whether a Claude Code sign-in has since expired (the file stays
after a token lapses); Git installed somewhere neither the PATH nor its
installers' folders name.

**Amendment, 2026-11-20 (owner's Windows PC, the same day).** Three things
the first real run found, and two design changes he picked from the mockup
(*Agents in the checklist*, variant A2 and the one marked "To be"):

- *The first Install opened no tab.* On a computer with no project the
  shell tab was filed under no project (`''`); as soon as the shell reached
  the session list, Outside projects became the project in front, with no
  tab of its own, and the workspace showed its empty page while the shell
  ran unseen. The second click worked because Outside projects existed by
  then. A shell in the home folder is now filed under Outside projects,
  where the sidebar lists it, and a workspace stored with a tab under `''`
  is restored under Outside projects, so that shell shows and closes. The
  same opener serves Install, Sign in (Settings → Subscriptions) and the
  agent picker's setup note.
- *Where a clone goes.* The owner (translated): "I don't understand where
  projects will be cloned; I'd choose ~/dev by default". The Add project
  sheet's Clone field starts on the folder set as default, else on the `dev`
  folder in the home folder, written in full (`C:\Users\dima\dev`), with
  *Projects are cloned into this folder; change it here.* under it; the
  clone makes the folder. The wizard's *Clone, or start an empty folder…*
  opens on Clone, and the checklist's project item names that folder (below).
  A phone offers `~/dev` only
  when it exists: its clone never makes a folder on the way, which keeps a
  link out of home from being walked into.
- *Installed, but terminals can't find it.* Claude Code's own Windows
  installer ended with "Native installation exists but
  C:\Users\dima\.local\bin is not in your PATH. Add it by opening: System
  Properties → Environment Variables → …", which he did not understand.
  Caprock found `claude` there, so the item ticked while his terminals and
  Caprock's shell tabs — where the sign-in is typed — could not run it. The
  `agent` item is now `missing` when an installed agent is in `~/.local/bin`
  and that folder is not on the PATH a terminal gets (never counting the
  daemon's own), with *Add to PATH*: a typed command that adds that one
  folder to the user's PATH, idempotent, run by the person's Enter as
  everything here. It ticks on the next read. The response therefore names
  two folders (where a clone goes; the agent's folder); a linked laptop
  reading them is the owner's own computer, trusted with full scope there
  already (ADR-067). On Windows the command goes through .NET's
  `SetEnvironmentVariable`, which reads and writes the user `Path` as text,
  so a `%VAR%` entry in it may be written back as its value: the price of
  the one call that also tells Windows the environment changed. Not yet
  run on a real Windows profile; a test runs its logic in PowerShell on the
  Windows CI job with the two registry calls swapped out.
- *Agents are switches.* One *Sign in to Claude Code* line left no way to set
  up Codex or another agent. The `agent` and `signin` items became one
  *Agents* item with a row per agent Caprock can start that is installed or
  has an install command, each with an on/off switch: on, the row walks its
  own steps (Install → Add to PATH when it applies → Sign in → ready); off,
  it is grey and not counted. Defaults: installed is on, Claude Code is on
  on a fresh computer, the rest off. The item is ok when one is switched on,
  none switched on is left with a step, and one is ready (a sign-in Caprock
  cannot read holds nothing up beside a ready agent). The switches are kept
  by the daemon (`setup_agents` in `config.json`), so the laptop's readiness
  and `caprock setup` (`--agent codex on`) see the same; a switch writes
  that setting and nothing else, never an uninstall. The `signin` item is no
  longer sent; the `agent` item keeps its key and carries the first step
  left, so an older laptop still says what to do. *Rejected:* a line per
  agent (the list grows with every agent), chips in one line (a Codex
  sign-in hides in a chip), and a folded row (A1: less to see, the same
  work).
- *A project is optional.* Agents start in any folder picked in New agent,
  so *A project to work in* read as an unfinished step that kept the list
  from turning green. It is now *Projects here*, last, a dashed circle,
  *Optional. Clone a repository here into C:\Users\dima\dev, or from New
  agent on your laptop.* with **Clone**, `not_needed` while
  there is none — never a step left, and the computer is Ready without it,
  on the laptop too (an older laptop treats `not_needed` as done). New agent on the laptop clones onto that computer
  too (*Clone a repository* there, the same day).

**Amendment, 2026-11-26 (issue #1088; the owner's pick, variant A of the
mockup, *checklist on the computer page*): the laptop sets the other
computer up, each step run there on a click.** That day the owner walked to
his Windows PC five times: to accept Claude Code's one-time bypass warning
(#1086), to install Node.js and the GitHub CLI, to sign the CLI in through a
browser there, and to turn on Claude in Chrome by default, install its
extension and sign in to sites in that Chrome. He asked to set a linked
computer up entirely from the main one.

- **What changed from the decision above.** *Rejected: installing from the
  laptop* (variant B of 2026-11-20) is reversed for what a command can do
  unattended: the laptop's page now runs each step there, on its click. The
  reasons it was rejected still bound it: an administrator prompt (winget's
  machine-wide installers) still appears on that computer's own screen, so
  the row says *Windows may ask for an administrator on that PC's own
  screen*, and **Show output** opens the run's shell as a tab here so
  nothing runs unseen. *Install and Sign in stay typed commands* still holds
  on the computer itself: its own checklist is unchanged.
- **The command is never the laptop's.** `POST /v1/setup/run {step, agent?}`
  names a row of that computer's own checklist, and the daemon runs that
  row's command (`setupStepCommand`), in a shell tab it starts in the home
  folder, typed and run (`RunAtPrompt`). A linked computer could already
  open shell tabs and type into them (`computerRoutes`, ADR-067), so this
  widens nothing it could not do; it narrows what the button does to the
  checklist's own commands. Rule 7 holds: it types only into a shell it
  started.
- **New rows, never items** (`tools` in `GET /v1/setup`): Node.js, the
  GitHub CLI, its sign-in, the bypass warning and Claude in Chrome on by
  default. A computer is ready without them, so `Ready` never counts them
  and every reader from before sees what it saw. Node.js and the CLI are
  found as Git is, never run; the CLI's sign-in is read by presence, a
  `github.com:` line in its `hosts.yml` or a token variable, never the
  token.
- **The GitHub sign-in is the device flow, the code shown here.** `gh auth
  login --web` there; the daemon reads the one-time code off that shell's
  screen (`GET /v1/setup/runs`) and answers the CLI's two questions with
  their defaults — Git uses the sign-in, and Enter, after which it polls
  GitHub. The laptop shows the code in a dashed box with **Copy and open**,
  which opens github.com/login/device here, on that click only. The row
  says before the click that Git there uses the same sign-in.
- **Claude in Chrome on by default** is the one setting written rather than
  run: `claudeInChromeDefaultEnabled: true` in Claude Code's global config,
  what its `/chrome` dialog writes for *Enabled by default* — read from the
  Claude Code 2.1.332 bundle on 2026-11-26, whose own dialog schema says
  `The "Enabled by default" setting (claudeInChromeDefaultEnabled in the
  global config)`. Written through the ordered codec, every other key kept,
  a file that does not parse never written. Claude Code ignores it for a
  session it counts as remote or Cowork (its log line says so); that a
  session Caprock starts there is not one of those is not verified yet.
- **What only its screen can do** — installing the Chrome extension, signing
  in to sites in that Chrome — is said plainly under *Needs <name>'s own
  screen*, each with **Done there**, a mark kept on the laptop
  (`machines.json` `setup_done`), never checked. Passwords never pass
  through Caprock.
- **Every step runs only on its click, per step**; nothing runs when the page
  opens, and a second click while a step runs answers the same run.

*Not verified on a real Windows PC yet:* whether winget's Node.js LTS and
GitHub CLI installers ask for an administrator there (both are machine-wide
MSIs, so likely), what `gh auth login` prints in a ConPTY shell, and whether
the foreground program read of a shell (`fgproc`, its child process on
Windows) follows winget to its end.

## ADR-100 — An agent session that ends and nobody asked it to says so in its tab, with Resume, and goes on Recently closed

**Date:** 2026-11-20 · **Status:** accepted (owner, 2026-11-20: "do it right
away", translated). Contract: [03-contracts.md § Session
exits](03-contracts.md#session-exits); screens: [04-ui.md](04-ui.md) (the
shell fallback; Recently closed).

**Context.** A Claude Code session Caprock started, "ops", died when the
owner quit Google Chrome: service.log said `owned session exited … code=-1
err="exit status -1"` and, the same second, `started a shell` in its
folder. Caprock had not stopped it; a signal had. Its tab silently became a
shell called *Shell 1*, and the session was nowhere he looked — not in
Recently closed, which lists only tabs closed by hand. Two other owned
sessions ended the same way that day. He was furious (translated).

**Decision.**

- **The rule, in the daemon** (`agents.Unexpected`,
  `internal/agents/exitreport.go`): an owned agent session ended
  unexpectedly when its program exited with a non-zero code or was killed
  by a signal (code -1), Caprock did not end it — Stop, closing its tab,
  freeing memory, a permission-mode restart, a shutdown all set the
  session's `stopped` — and it did not end at once (an early exit has its
  own panel). A clean exit 0 — `/exit`, Ctrl+D — is the user's own and says
  nothing. It is kept with the exit (`ExitReport.unexpected`,
  `session_exits.unexpected`, migration 0086), so a daemon restarted since
  still answers it.
- **The tab.** The shell that takes the tab over keeps the session's name
  and shows one line at its top: *ops ended unexpectedly at 19:58 (killed by
  a signal)* — or *(exited with code N)* — with **Resume** and a ×. Resume
  continues the same conversation under its own id in that tab, in the
  permission mode it last ran in, as *Continue here* and a Recently closed
  row do (`POST /v1/agents` with `resume`), and ends the shell when it is
  idle; one running a program is left, and the session opens in a tab of its
  own. The × hides the line; the name stays. What the line says is stored
  on the shell's tab target, so a reload keeps it.
- **Recently closed** lists the session though no tab closed, with
  *ended unexpectedly*, its project and the time; reopening it resumes it,
  in the shell's tab while that still shows the line.

**Rejected.** Reopening the agent on its own (it may have been killed for a
reason — memory, a hung tool); a notice for every exit (a typed `/exit`
would nag); reading Chrome's quit as the cause (the daemon cannot see why a
process was signalled, only that it was); the exit code as the only word
(code -1 means nothing to a person — *killed by a signal* does).

**Amended 2026-12-20** (issue #1405). A clean exit within 5 minutes of a move
to another subscription does say so. The owner's session moved at 01:51 on
2026-12-13; `/exit` was entered in the moved session 45 seconds later, and
the tab became a nameless shell with no way back. The line reads *closed at
01:52, just after it moved to another subscription*, with the same Resume.

**Amended 2026-12-22** (owner, translated: "many sessions were closed, even
their Claude, but they did not go from the left menu"). A dozen sessions on
one computer were killed together on 19 Dec (exit code 143, SIGTERM); three
days later each was still an empty shell under its session's name, listed
under *Open*. The tab of an end nobody asked for now closes, with a toast
naming the session, the time and the cause, and the session stays on
Recently closed, where reopening it resumes it. A shell left by the earlier
rule closes when the app loads if nobody used it: its line neither answered
nor dismissed, no program running in it. The owner chose this over keeping
the tab marked as ended with a *Close N ended* button, and over closing even
a shell somebody had used. The line stays for a clean exit just after a move
(above).

**Revisit if** an agent exits non-zero on a normal quit, which would make
the line nag after a typed `/exit`: that agent's quit code then counts as
clean.

## ADR-101 — Caprock terminals answer to macOS as Caprock Terminal, a signed helper app

**Date:** 2026-11-22 · **Status:** accepted (owner, 2026-11-22). Amends
[ADR-044](#adr-044--sessions-answer-for-themselves-to-macos-privacy-prompts-background-reads-skip-every-guarded-place)
for the terminals' programs; [ADR-045](#adr-045--the-app-and-its-daemon-may-ask-for-the-microphone)
and [ADR-040](#adr-040--on-macos-the-apps-own-daemon-runs-from-one-path-and-nothing-isolated-touches-the-guarded-folders)
stand. Contract: [03-contracts.md § Terminal holders](03-contracts.md#terminal-holders-caprock-pty-host).

**Context.** Claude Code's voice mode in a Caprock terminal kept saying "No
audio detected from microphone". The `tccd` log on the owner's Mac
(2026-11-22) shows why ADR-044's promise did not hold for it. Every program
a Caprock terminal starts is disclaimed (the pty-host's
`disclaim.Enable`, `internal/ptyman`), so macOS asks the program itself.
For `claude` that is the per-version binary
`~/.local/share/claude/versions/<version>`, and TCC keyed the grant on that
path with the attributed bundle null — not on `com.anthropic.claude-code`
as ADR-044's consequences assumed. Every Claude Code auto-update is a new
path, so it loses the microphone; a session started before the grant keeps
recording silence. In a shell tab the responsible process is `/bin/zsh`,
which has no usage string and cannot prompt at all, so `rec` or anything
else that records from a shell is refused silently.

**The decision.**

- **A helper app holds the terminals on macOS.** `Caprock Terminal.app`
  (bundle id `dev.caprock.terminal`, `LSBackgroundOnly`, the app's icon,
  `NSMicrophoneUsageDescription`), whose executable is the holder-only
  binary `caprock-pty-host`, signed with the hardened runtime and
  `com.apple.security.device.audio-input`
  (`app/src-tauri/helper/`, assembled and signed by
  `scripts/terminal-helper.sh`). The app carries it in
  `Contents/Helpers/` (`bundle.macOS.files`) and installs it beside its
  daemon at `<data_dir>/bin/Caprock Terminal.app`.
- **The daemon starts the helper disclaimed**, through its own disclaim
  trampoline (`ptyhost.holderCommand`), so the helper is its own
  responsible process. `ptyhost.Binary` prefers the helper beside the
  daemon over the plain `caprock-pty-host`.
- **The helper does not disclaim its children** (`ptyhost.EnableDisclaim`):
  when its executable is the helper's and the kernel says it answers for
  itself (`responsibility_get_pid_responsible_for_pid`, read-only, looked up
  with `dlsym` like the disclaim attribute), the shell, `claude`, `codex`,
  `rec` and everything under them are attributed to Caprock Terminal. A
  helper that was started plainly (a macOS without the attribute) disclaims
  its child as every other holder does.
- **One answer for all of them.** The release signs the helper with the
  Developer ID, so its designated requirement names the team; one Allow
  survives Caprock's updates and the agents' (a new `claude` path changes
  nothing, it is not the one asked).
- **Signing.** The bundler signs the app and its sidecars but not a nested
  bundle, and signing the app fails on unsigned code inside it, so
  `scripts/terminal-helper.sh` signs the helper first with the identity the
  app gets: in release.yml it imports `APPLE_CERTIFICATE` into a temporary
  keychain of its own for that one signature and deletes it before `tauri
  build` imports the certificate again; the self-signed SHA-1 and ad-hoc
  as before. `make app-sidecar`, `scripts/app-local.sh` and
  `scripts/app-release.sh` build it; `scripts/check-app-mic.sh` and
  `scripts/check-app-signature.sh` check its Info.plist, entitlement,
  identifier and requirement with the rest.
- **Without the helper nothing changes.** A Homebrew or `go install`
  daemon has no helper beside it, so it starts `caprock-pty-host` plainly
  and the holder disclaims its child, as ADR-044 says. Windows and Linux
  never look for it.
- **No session is lost to an update.** Holders already running keep
  running as they are: a daemon from this release reattaches them through
  the unchanged registry and protocol, and only terminals opened after it
  start in the helper. Holders run from a staged copy of the helper, never
  from the bundle the app installs and replaces (amended 2026-11-26,
  below). A holder in the helper counts as this install's in the doctor
  and the footprint (`installDirs`).

**Why the prompts may name Caprock now.** ADR-044 moved every prompt away
from Caprock because Caprock was ad-hoc signed: a new program to TCC at
every release, so an answer to "caprock" lasted until the next update and
named nothing the user recognised. Since 2026-10-20 releases carry the
Developer ID ([21-app.md § Privacy prompts on
macOS](21-app.md#privacy-prompts-on-macos)), whose requirement is the same
for every build, and Caprock Terminal is a bundle with a name and an icon.
The reason against is gone; the reason for — one stable answer instead of
one per agent version, and shells that can ask at all — is measured. The
cost ADR-040 named returns for the terminals: a folder or the microphone
allowed to Caprock Terminal is allowed to every program in a Caprock
terminal, as with Terminal.app or iTerm2. Folder prompts from a terminal
now name Caprock Terminal rather than `claude`; answers given to `claude`
before stay in System Settings but cover no new session, which asks once
as Caprock Terminal.

**Rejected.**

- *Keep disclaiming and wait for Claude Code to install at one path.* Not
  ours to fix, and it leaves shells unable to prompt.
- *Disclaim only the agents, keep shells with the helper.* Two names for
  one terminal, and `claude` started inside a shell tab would be the
  helper's anyway.
- *The app (`Caprock.app`) as the responsible program.* The daemon runs
  from `<data_dir>/bin`, outside the bundle, so it would have to start its
  holders through LaunchServices or live in the bundle (ADR-045 rejected
  the latter); a helper beside it needs neither.
- *A versioned helper path per release.* TCC keys a signed bundle by its
  identifier and requirement, not its path; one path keeps one entry in
  System Settings. Withdrawn by the 2026-11-26 amendment: the one path was
  the bug, and the identifier and requirement, which do not change, are
  what keeps one entry.

**Unverified.** That macOS shows the prompt naming Caprock Terminal and
recording then works needs a person at the microphone, on a Developer ID
build; no test may raise a privacy dialog. Also to see on the first signed
release: that notarization accepts the nested helper, that the helper shows
no Dock icon (`LSBackgroundOnly`), and that a holder whose bundle was
replaced under it is judged by the new bundle (same team, so it should
pass). Measured without a dialog (`internal/ptyhost/helper_darwin_test.go`,
2026-11-22): a shell started in the helper is answered for by the helper,
and the helper by itself; a shell in the plain holder answers for itself; a
holder from before the helper and one in the helper both survive the
helper's reinstall and are reattached and typed into, and a terminal opened
after is the helper's.

**Amended 2026-11-26 — holders run from a staged copy of the helper.**
After 0.197.0 the owner's `/voice` said "No audio detected from microphone"
again. Measured read-only on his Mac: the session's holder had been started
before the update, and `codesign -v <pid>` on every such holder answered
"No such file or directory", while holders started after it were "valid on
disk, satisfies its Designated Requirement". The app's reinstall renamed the
old bundle aside and deleted it; the running holder kept its file, but macOS
could no longer check the signature of the program it holds responsible and
refused the microphone without asking. The Unverified item above ("a holder
whose bundle was replaced under it is judged by the new bundle") is
answered: it is not judged at all. Every update broke the microphone, and
likely every other privacy grant, for every terminal still open.

- **The daemon stages the helper.** At start, when `ptyhost.Binary` picks
  the helper, `ptyhost.StageHelper` copies its bundle byte for byte (one
  `clonefile`, copy-on-write on APFS; a plain copy of files, links and
  permission bits if that fails) to
  `<data_dir>/ptyhost/bin/helper-<16 hex>/Caprock Terminal.app`, named by a
  SHA-256 of the tree, and starts holders from that copy. An unchanged
  helper reuses its copy. The app's install of `<data_dir>/bin/Caprock
  Terminal.app` is unchanged; no holder runs from it any more.
- **Same bundle id, same signature.** The copy is the signed bundle, so its
  identifier and designated requirement are those the Allow was given to.
- **A copy is deleted only when nothing runs from it.** At daemon start and
  10 s after a held session ends, every `helper-*` copy other than the one
  new holders use is deleted unless a running process named
  `caprock-pty-host` was executed from inside it (`kern.procargs2`, the
  whole process table, so a holder of any daemon or an orphan keeps its
  copy). If the table cannot be read, nothing is deleted. Holders on every
  copy count as this install's (`ptyhost.StagedHelperDirs`).
- **Before this, nothing is repaired.** A terminal opened before the update
  that ships this keeps the old holder; the voice strip's **Restart**
  (04-ui.md, the permission-mode restart of ADR-054) gives it a new holder
  from the staged copy.

*Rejected:* the app installing versioned bundles itself with a pointer file
(two writers to one directory, and the app cannot tell which copies a
running holder uses); renaming the old bundle aside instead of deleting it
(whether macOS follows a running program's renamed path is not documented,
and the leftovers would still need the daemon to prune them).

*Unverified,* needs a Developer ID build: that `codesign -v <pid>` on a
holder started before an update still says "valid on disk" after it, and
`/voice` keeps recording in that terminal; that System Settings keeps one
Caprock Terminal row as the copy's path changes.

**Revisit if** Apple changes how a disclaimed process's children are
attributed, or Caprock's daemon moves into the app bundle as an
`SMAppService` helper (ADR-040), which might let the app answer instead.

## ADR-102 — Voice input in the desktop chat: Apple's recognition on the Mac only, through the app, for every agent

**Date:** 2026-11-23 · **Status:** accepted (owner, 2026-11-23: the mockup
with *Hold to talk*). Stands beside
[ADR-045](#adr-045--the-app-and-its-daemon-may-ask-for-the-microphone) and
[ADR-101](#adr-101--caprock-terminals-answer-to-macos-as-caprock-terminal-a-signed-helper-app),
which are about agents recording in a terminal; the phone's voice
([ADR-083](#adr-083--a-native-ios-app-the-phone-remote-in-a-capacitor-shell-with-native-pairing-voice-face-id-and-push),
`lib/speech.ts`) is unchanged.

*Extended 2026-11-23 by [ADR-104](#adr-104--voice-input-on-windows-and-linux-whispercpp-in-the-app-a-model-downloaded-on-a-click):*
Windows and Linux get the same microphone, recognised by whisper.cpp in the
app from a model the user downloads in Settings → Voice input. *Where it
shows* below and the rejected *local speech model* hold for the Mac only.

**Context.** The owner wants to dictate into the chat on his Mac rather
than rely on Claude Code's `/voice`, which has failed in Caprock terminals
more than once (ADR-101) and exists for Claude Code alone: Codex, Cursor
and the rest have none. The browser's Web Speech API is no answer in the
app: WKWebView does not offer it, and where a browser does, it sends the
audio to Apple or Google (rule 4).

**The decision.**

- **The app listens, not the page.** A microphone button in the chat
  field (`TerminalKeys`) and in the composer under a terminal (`Composer`),
  `components/DeskVoice.tsx`. It calls three shell commands
  (`app/src-tauri/src/dictate.rs`): `dictation_status`, `dictation_start`
  (a BCP-47 language, an id back) and `dictation_stop` (finish, or cancel);
  the words come back to the same page as `caprock:dictation` events —
  partial, final, end with a reason. Granted to the daemon's dashboard page
  alone (`capabilities/daemon.json`): not the popover, Mail, a browser tab
  or any other origin.
- **On this Mac only.** `dictate_macos.rs` feeds the microphone
  (AVAudioEngine) to `SFSpeechRecognizer` with
  `requiresOnDeviceRecognition = true`. A language with no on-device model
  here is refused before anything is recorded — the line reads *Ukrainian
  isn't available on this Mac without sending audio to Apple* — and there
  is no fallback to Apple's servers. Caprock gets only the text; nothing is
  stored or sent, so rule 4 gains no outbound call.
- **Hold to talk, or click.** Press and hold, speak, release: the words are
  in the field, after anything typed, and not sent. A press shorter than
  350 ms is a click: it starts listening, and the next click stops it.
  Enter or Space on the focused button toggles. The words show in the
  field as they are heard; the field is read-only while it listens, and
  Enter sends what it shows and drops what comes after.
- **First use and long dictation** (coordinator, 2026-11-23). A hold
  released while macOS shows its permission prompts does not end the
  dictation: once allowed it listens in click mode and says *click the mic
  to stop*. A request Apple ends by itself (a pause, its time limit) while
  the user still holds or toggled on is replaced by a new one on the same
  microphone, the words heard kept in front; only the user's release,
  click, Enter or Esc ends it (at most 40 restarts, three empty in a row
  end it, as the phone's dictation does).
- **The language is the phone's choice** (`lib/speechlang.ts`): a chip
  beside the mic cycles through the viewer's languages and opens the long
  list, remembered per viewer.
- **Permissions name Caprock.** The app's Info.plist carries
  `NSSpeechRecognitionUsageDescription` (without it the request ends the
  process) and a microphone string that names the chat; macOS asks once for
  each, on the first press, for Caprock.app — not Caprock Terminal, which
  answers only for what runs in a terminal. A refusal says where to allow
  it. Outside an app bundle (`cargo run`, tests) the status says
  unsupported, so nothing asks.
- **Where it shows.** The Mac app only. Windows and Linux shells answer
  unsupported, an older app has no such command, and a browser tab has no
  shell: the button is hidden in each. No shortcut.

**Why not `/voice`.** It is Claude Code's alone, it records in the agent's
own process (where macOS attributed the microphone to a per-version binary
until ADR-101), and its text goes straight into the prompt with no chance to
read it first. Dictating into Caprock's field works for every agent, is
read before Send, and fails with a line in Caprock rather than silence in a
terminal.

**Rejected.**

- *The Web Speech API in the webview.* Not offered by WKWebView, and a
  server round-trip where it is offered.
- *A local speech model in the daemon* (Whisper or the like). Hundreds of
  megabytes, a second recogniser to keep, and the daemon would hold audio;
  Apple's on-device recogniser is already on every Mac.
- *SpeechAnalyzer (macOS 26).* Newer, but the app supports macOS 13, and
  the Objective-C bindings the repository uses expose
  `SFSpeechRecognizer`; it can replace the recogniser behind the same three
  commands later.
- *Server recognition as a fallback for a missing language.* Rule 4.

**Revisit if** Windows or Linux gain an on-device recogniser worth binding,
or Apple retires `SFSpeechRecognizer`'s on-device mode.


## ADR-103 — 2nd Brain reads with whichever coding agent the user has: Claude Code, Codex, Cursor or Gemini CLI

**Date:** 2026-11-23 · **Status:** accepted (owner, 2026-11-23: "2nd Brain
must work through whatever agent the user has and is signed in to").
Extends [ADR-063](#adr-063--second-brain-the-sessions-decisions-and-findings-kept-as-a-graph-on-this-machine-free),
which read through `claude` only.

**Context.** A user who moved from Claude Code to Cursor kept getting his
Cursor sessions recorded, but 2nd Brain had stopped ten days earlier: it
asked `claude`, which no longer worked on his machine, and the screen went
on saying when it last built. The reads failed per session and were given
up, and nothing said why.

**Decision.**

- **Four readers behind one interface.** `brain.Runner` gains
  `CodexRunner`, `CursorRunner` and `GeminiRunner` beside `ClaudeRunner`.
  Each finds its CLI as the launcher does (`Manager.AgentBinary`, the
  login-shell PATH and the installers' folders), runs with the user's
  login-shell environment, from an empty folder of its own created for the
  call and removed after it, bounded to three minutes, with the prompt on
  stdin. For all but claude the instructions and the answer's JSON shape
  go into the prompt too (as for claude through a Windows `.cmd` shim),
  and the memories are read from the first JSON object of the answer's
  text: no CLI is given JSON on its command line. The flags, each from the
  CLI's own documentation (read 2026-11-23) and, for Codex and Gemini CLI,
  the set Mail's assistant already passes (read from codex-cli 0.161.0's
  and Gemini CLI 0.62.0's `--help` on 2026-10-15, `internal/mail/ai/cli.go`):
  - **Codex** (developers.openai.com/codex, *Non-interactive mode*):
    `codex exec --json --ephemeral --skip-git-repo-check
    --ignore-user-config --ignore-rules --sandbox read-only --color never
    -c web_search=disabled --disable <each tool feature> [-m model] -o
    <file> -`. `--sandbox read-only` and every tool feature off leave
    nothing that can run, write or fetch; `--ephemeral` writes no session
    file, so Caprock's ingest never sees the call; the user's config.toml
    and rules are not loaded, the login is. `--json` makes stdout JSON
    Lines whose `turn.completed` carries `usage`; `-o` writes the final
    message. `--output-schema` is not used: Codex holds a schema to
    OpenAI's strict rules, which the memories' schema does not follow.
  - **Cursor** (cursor.com/docs/cli: *Parameters*, *Output format*,
    *Headless*, *Overview*): `cursor-agent -p --output-format json --mode
    ask --trust --workspace <the call's folder> [--model model]`. *Ask* is
    the documented "Read-only exploration without making changes"; never
    `--force`, so anything needing approval — a command, an MCP tool, a
    web fetch — is rejected. Print mode reads the prompt from stdin when
    stdin is not a terminal (cursor-agent 2025.09.12's bundle). That CLI
    has no `--mode`, `--trust` or `--workspace` and refuses them as
    unknown options; the runner then makes the call again without them and
    remembers, still in the call's own empty folder.
  - **Gemini CLI** (google-gemini/gemini-cli `docs/cli/cli-reference.md`
    and `headless.md`): `gemini -p "Answer as instructed above." -o json
    --approval-mode plan --skip-trust -e none --allowed-mcp-server-names
    caprock-none [-m model]`, with a system settings file
    (`GEMINI_CLI_SYSTEM_SETTINGS_PATH`) that turns hooks, skills and every
    built-in tool off. `-p` is appended to stdin, where the prompt is;
    `plan` is its read-only mode.
- **Read with.** A setting, `brain.reader`: *Auto* (the default) or one
  agent; only installed agents are offered. Auto takes, among the
  installed agents, the one with the most sessions active in the last 30
  days (`sessions.agent`), Claude Code first on a tie (then Codex, Cursor,
  Gemini CLI). A model per agent is optional: Claude Code keeps `model`
  (haiku or sonnet); the others take `models.<agent>`, empty for the CLI's
  own default, since their accounts decide what models exist.
- **What is reported, and the cap.** claude reports tokens and a cost;
  Codex and Gemini CLI tokens and no cost; Cursor neither — its JSON
  result has "no token usage or cost fields". What a reader reports is
  recorded as before; what it does not is recorded as 0 with
  `brain_runs.no_usage = 1` (migration 0092), never estimated (rule 6).
  The daily cap must still hold, so it has two limits, either of which
  stops the reads until the day rolls over: the reported tokens against
  `daily_tokens`, as before, and the calls with no reported usage against
  `daily_reads` (default 40, 4–400). A failed call of a reader that
  reports no tokens counts as such a call too. This is the safe option:
  counting calls bounds a reader whose spend is unknown without inventing
  a figure for it, and a reader that reports tokens is not held to a read
  count it does not need. 40 is a limit Caprock chose, not a claim about
  tokens or cost.
- **Honest status.** With no agent to read with — none installed, or the
  chosen one missing — a wake tries nothing, so no session is failed and
  given up for want of an agent, and the stage is `no_reader`. A reader
  whose last three calls all failed (the newest within six hours) is
  `failing`: a wake then makes one call, not four, and Auto passes it over
  for another installed agent that is not. Either way the status carries
  one sentence naming what is needed (`reader_problem`), which the
  screen, the start banner and Settings show in place of the last build's
  date; the screen and Settings name the reader (*Read with Cursor*), and
  the disclosure under the switch names where that agent sends what it
  reads (rule 4: OpenAI for Codex, Cursor for Cursor, Google for Gemini
  CLI, Anthropic for Claude Code).

**Rejected.**

- *Detecting a sign-in by reading each CLI's credential files.* Their
  places and formats are the vendors' and change without notice; the
  call's own failure says it reliably, and its words are what the status
  repeats.
- *Estimating Cursor's tokens from the prompt's length.* Rule 6; and a
  figure shown beside reported ones would be read as measured.
- *Falling back to another agent inside one read.* A read that goes to a
  second vendor the user did not choose sends the session somewhere the
  disclosure did not name; Auto changes reader between wakes, visibly.
- *`--output-schema` for Codex, `--json-schema`-like flags elsewhere.*
  Not every CLI has one, and Codex's strict mode rejects the schema; one
  path (the shape in the prompt) for all three is simpler to test.

**Revisit if** Cursor's output starts reporting usage (then it joins the
token cap), a CLI gains a no-tools flag stronger than its read-only mode,
or the reads limit proves too tight or too loose in practice.

## ADR-104 — Voice input on Windows and Linux: whisper.cpp in the app, a model downloaded on a click

**Date:** 2026-11-23 · **Status:** accepted (owner, 2026-11-23: "do it as
proposed", on the research page with its Settings mockup, translated).
Extends [ADR-102](#adr-102--voice-input-in-the-desktop-chat-apples-recognition-on-the-mac-only-through-the-app-for-every-agent)
to the two systems it left without a microphone; the Mac is untouched.

**Context.** Windows and Linux have no on-device dictation to bind. Windows'
free dictation (the dictation grammar, Win+H) runs on Microsoft's servers —
its documentation says the recognition "is performed by a remote web
service" — and with online speech recognition off only phrase lists and
grammars remain; Linux has no system recogniser at all. A local model is
the only way to keep ADR-102's promise there: no audio and no text leave
the computer.

**Measured** (2026-11-23, GitHub Actions; the research page and its data,
`scored.json`, are the owner's). Windows: Windows Server 2025, AMD EPYC
9V45, 2 cores / 4 threads, 16 GB. Linux: Ubuntu, AMD EPYC 9V74, 2 cores / 4
threads, 16 GB. whisper.cpp v1.9.5 CLI, CPU only, 4 threads; four
synthetic recordings (macOS voices, 16 kHz mono, 10–14 s, Russian and
English) plus two short phrases of 2.3–2.5 s.

- **small q5_1** (190 MB file): peak memory 465–484 MB; word error rate 4%
  English, 4–6% Russian, 7–9% on the technical phrase; a 10–14 s phrase took
  5.3 s (Windows) and 7.2 s (Linux) with the full 30 s window, 3.1 s and
  4.3 s with the window cut to the phrase (`-ac`).
- **base** (148 MB): 286–305 MB; 5% English, 23% Russian, 19% technical;
  1.5 s and 2.3 s full window, 1.0 s and 1.6 s cut.
- Cutting the window did not cost accuracy, but three of eight short runs
  with it ran longer than without (the decoder retried): the cut needs a
  floor. Loading a model took 0.1–0.3 s, so it need not stay in memory.
- Rejected on the same runs: tiny (35% Russian), full small (the same
  accuracy as q5_1 at 488 MB and 753–772 MB of memory), large-v3-turbo q5_0
  (15–23 s per phrase), Vosk small (33–35% Russian, about half of the
  technical phrase).

These are synthetic, clean recordings; a laptop microphone and a real voice
will miss more ([12-risks.md](12-risks.md) OQ-30).

**The decision.**

- **Engine: whisper.cpp in the app's process**, through `whisper-rs`
  0.16.0 (codeberg.org/tazz4843/whisper-rs, pinned with `=`; it bundles
  whisper.cpp 1.8.3), CPU only, `app/src-tauri/src/dictate_whisper.rs`.
  Built on Windows and Linux only; ggml is compiled with `GGML_NATIVE=OFF`
  and AVX2, FMA and F16C (`.cargo/config.toml`), and the app checks the
  processor for them before it offers voice input (`cpu-unsupported`), so a
  build made on a CI runner never crashes an older machine.
- **The microphone through cpal** 0.18.2 (WASAPI; ALSA, which PulseAudio
  and PipeWire serve), not the webview's `getUserMedia`: WebKitGTK refuses
  it unless the app handles its permission request, and WebView2 shows a
  prompt of its own. Any rate and channel count is averaged to mono and
  resampled to 16 kHz in the app (`dictate_offline.rs` `Resampler`).
- **The page sees what the Mac's sends.** The same three commands and the
  same events (`asking` is never sent; `listening`, `partial`, `final`,
  `end`). Hold to talk or click, the language from the chip — passed to
  whisper, never detected. `dictation_status` gains `engine` (`apple`,
  `whisper`) and three reasons: `no-model`, `downloading`,
  `cpu-unsupported`. With `no-model` or `downloading` the mic is still
  shown and a press says *Voice input needs a voice model. Download it in
  Settings → Voice input* with **Open Settings**.
- **Words at pauses.** whisper has no honest partial words. Every 150 ms the
  app moves what the microphone heard into a buffer; once 0.4 s more is in,
  whisper.cpp's Silero detector (`ggml-silero-v5.1.2.bin`) finds the speech
  in it, and a pause of at least 0.6 s ends a piece (`next_cut`; 20 s with
  no such pause cuts at the widest gap; never more than 28 s). Each piece
  is transcribed at once with `audio_ctx` cut to its length — at least 512
  positions (about 10 s), the floor the retries above asked for — and the
  words so far go to the page as `partial`. The release turns the
  microphone off and transcribes the last piece while the line says
  *Finishing…*; the page waits up to 60 s for it rather than Apple's 3 s.
  Decoding is the CLI's default the research measured (beam search of 5),
  one thread per physical core, at most 8.
- **The model only while it is used.** Loaded on the press, kept 60 s after
  the last dictation, then dropped; nothing runs while idle but that one
  sleeping timer. Remove ends a dictation and unloads it first.
- **The model, on a click.** Settings → Voice input (Windows and Linux
  only; `components/VoiceInputSetting.tsx`, `src/voicemodel.rs`) offers
  *Accurate · small* (`ggml-small-q5_1.bin`, the default) and *Fast · base*
  (`ggml-base.bin`, with the plain note that it misses more Russian words),
  one installed at a time. **Download** fetches the model and the 0.9 MB
  detector from huggingface.co, from the official repositories pinned to a
  commit (`ggerganov/whisper.cpp` at `5359861c…`, `ggml-org/whisper-vad` at
  `9ffd54a1…`; Hugging Face hands the bytes over from its CDN). Each file
  is written to `<file>.part`, hashed as it arrives, and renamed only when
  its size and SHA-256 match the values compiled into the app, read from
  those repositories' LFS pointers on 2026-11-23:
  - `ggml-small-q5_1.bin` — 190,085,487 bytes,
    `ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb`;
  - `ggml-base.bin` — 147,951,465 bytes,
    `60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe`;
  - `ggml-silero-v5.1.2.bin` — 885,098 bytes,
    `29940d98d42b91fbd05ce489f3ecf7c72f0a42f027e4875919a28fb4c04ea2cf`.

  A mismatch deletes the file and says so; a broken connection says that
  instead; Cancel deletes what came. The block shows progress, the
  installed file's path with *Show in folder* and *Remove voice model*.
  Files live in Tauri's `app_local_data_dir`:
  `%LOCALAPPDATA%\dev.caprock.app\voice\` and
  `~/.local/share/dev.caprock.app/voice/`.
- **Rule 4.** The download is the only outbound call voice input makes: a
  GET for a public file, on the user's click, never in the background or
  again by itself, nothing sent with it. The line beside the button — kept
  visible with the page's explanations hidden — says where it comes from,
  that the SHA-256 is checked, that nothing else is sent and that the voice
  never leaves the computer. Settings → Privacy names it.
- **Granted to the dashboard page alone**, as ADR-102's commands:
  `voice_model_status`, `_download`, `_cancel`, `_remove`, `_reveal`
  (`capabilities/daemon.json`; the shell's tests check every refusal).
  On a Mac each but the status refuses and the block is not drawn.

**Amended 2026-12-29: the Windows build was not optimised, and a cancel
never reached whisper.cpp.** A user on Windows found it slow. Measured on
GitHub's `windows-latest` and `ubuntu-latest` runners through the app's own
code: nine synthetic phrases of 1.4–12 s in Russian and English, two rounds,
the mean time for a phrase.

- **Windows, as shipped:** base took 8.8 s, against 0.8 s on Linux. The
  `cmake` crate sets MSVC's release flags itself and leaves `/O2` out.
- **Windows, with `/O2 /Ob2`:** base 0.8 s, small 3.3 s; Linux 0.8 s and 3.2 s.
  `make` sets the flags, and `make app-bundle` fails when the build lacks them.
- **The cancel.** `set_abort_callback_safe` in whisper-rs 0.16.0 passes the
  callback a pointer to one type and reads it as another. A cancel was never
  seen, and a chance byte in memory could end a transcription as cancelled:
  once in 43 on one runner. The app sets the plain callback now. It is asked
  between whisper's passes, so a cancel waits for the pass under way.
- **Tried and left alone.** Flash attention was slower on Linux with every
  model. Greedy decoding saves about a fifth, but over 25 more phrases, clean
  and noisy, it missed slightly more Russian words with this model (13% against
  11% clean, 28% against 26% noisy). small q8_0 was not faster on Windows (3.6 s)
  and is 75 MB more to download.

**Rejected.**

- *Windows' own dictation.* Microsoft's servers (above).
- *Vosk.* Faster and with real partial words, but its small models missed a
  third of Russian words and half of the technical phrase.
- *tiny, full small, large-v3-turbo.* Above.
- *Auto-detecting the language.* The chip already says it; detection costs
  a pass and guesses wrong on short phrases.
- *The model bundled with the app.* 190 MB in every installer for a feature
  many never use.
- *`whisper-stream`'s sliding window* (0.5 s steps over 5 s). It re-reads
  the whole window every half second; with small on 4 threads it cannot
  keep up.

**Revisit if** a real voice on a laptop microphone misses far more than the
synthetic recordings did, or Windows ships an offline dictation API.

---

## ADR-105 — After a transient API error, Caprock types "continue" into a session it started: three tries, backing off, stopping when the user acts

**Date:** 2026-11-26 · **Status:** accepted (owner, 2026-11-25, translated:
"It would be great to detect and catch situations like this [`API error ·
retrying… attempt 2/10`] so Caprock retries on its own: I shouldn't have to
check later and ping or restart the session myself; it should handle it and
I should know it happened, if possible."). Within rule 7; a new kind of
automatic typing beside the message queue (ADR-053) and the compact button
(ADR-085). Contract: [03-contracts.md § Session API error DDL (migration
0095)](03-contracts.md#session-api-error-ddl-migration-0095); screens:
[04-ui.md § The API-error line](04-ui.md#the-api-error-line).

**Context.** Claude Code retries a failed API call itself — ten attempts,
the screen saying "API error · retrying… attempt N/10". When they are all
spent it writes the error into the transcript as a synthetic assistant line
(`isApiErrorMessage`, `error`, `apiErrorStatus`, the text "API Error: 529
Overloaded.") and ends the turn with the `StopFailure` hook. The session then
sits at its prompt until someone types "continue". An overload or a
gateway error usually clears in minutes; the owner found out hours later.

**Decision.**

- **Detected from the transcript, after Claude Code gave up.** The synthetic
  line is the signal (`ingest.APIErrorLine`), stored on the session
  (`api_error_*`, migration 0095) and cleared at the next real reply, as the
  usage limit is (ADR-090). While Claude Code still retries there is no such
  line and the turn is running, so nothing acts on "attempt N/10".
- **Only a transient error is retried.** Retryable: `server_error`, a 5xx
  or 529 status, 408, and text that says overloaded, internal server error,
  bad gateway, service unavailable, timed out, connection error, network,
  socket hang up. Never retried: a usage limit (ADR-090's flow owns it, and
  `LimitHit` claims the line first), `rate_limit`, `authentication_failed`,
  `billing_error`, `invalid_request`, `max_output_tokens`, any other 4xx,
  and text about a prompt or context that is too long, an API key, a login,
  billing or a permission — those words win over a 5xx. Anything this
  cannot place is not retried: a "continue" into a session that cannot go
  on only fails again.
- **Only a session Caprock started, at its prompt (rule 7).** The session
  must be held by this daemon's agent manager, be Claude Code, have no
  permission dialog or question open, no running turn by the queue's own
  reading (ADR-053) and nothing waiting in its queue. "continue" is typed
  the way the chat field types (`typeLocked`: the text, Enter, a second
  Enter if the prompt still holds it). This is typing into a process
  Caprock started, which rule 7 has always allowed; what is new is that no
  click asked for it, so the setting says so and is one switch away.
- **Backoff and a cap.** A minute after the error, then five minutes after
  the next one, then fifteen; three tries per incident. A fourth error after
  the third try is a give-up. A real reply ends the incident.
- **The user wins.** A message the user sent after the error (any prompt
  not marked as Caprock's), or a key typed into the session's terminal in
  Caprock (`agents.Manager.Key`, not focus or mouse reports, not Caprock's
  own typing), hands the session back: nothing more is typed for that
  error. A prompt from the user after a try makes a later error a new
  incident with three tries of its own.
- **Telling the user, with what exists.** Each try is the prompt event it
  becomes, marked `via: "auto_resume"`, so the chat shows "sent by Caprock
  after an API error" under it and the history keeps it. A line under the
  session's terminal says "resumed automatically · try 1 of 3", then "it
  went on", or "gave up after 3 automatic tries". The failed turn's alert
  (desktop notification, Telegram when the user already has finished alerts
  on there) is held while Caprock is answering the error and goes for the
  give-up, saying "Resumed automatically 3 times after API errors; gave
  up." No new outbound call, no new alert switch.
- **On by default** (Settings → After an API error → *Resume after API
  errors*). Off, nothing is typed and every failed turn alerts as before.

**Rejected.**

- *Acting on the `StopFailure` hook alone.* It names a category
  (`server_error`) but not the status or the text that tell a 529 from a
  prompt that is too long; the transcript line has all three.
- *Restarting the process (`--resume`).* The session is alive at its
  prompt; a restart costs a cold start and loses nothing a "continue" does
  not already keep.
- *Retrying on Claude Code's "retrying… attempt N/10" screen.* Claude Code is
  still at it; typing then would land in a running turn.
- *More tries, or no cap.* An outage that outlasts twenty minutes of
  backoff is one the user should hear about, not one to keep typing into.
- *Sessions Caprock did not start.* Rule 7.

**Revisit if** Claude Code starts resuming a failed turn itself, or writes
the retryable flag into the line.

## ADR-106 — A session refused a guarded folder: say which switch, copy dropped images, give the helper its folder strings

**Date:** 2026-11-26 · **Status:** accepted (decided without the owner; he
may overrule it). Builds on
[ADR-101](#adr-101--caprock-terminals-answer-to-macos-as-caprock-terminal-a-signed-helper-app)
and [ADR-044](#adr-044--sessions-answer-for-themselves-to-macos-privacy-prompts-background-reads-skip-every-guarded-place);
how sessions are spawned is unchanged. Contract: [03-contracts.md § Session
privacy](03-contracts.md).

**Context.** On 0.197.0 the owner and a second user found that Claude Code
sessions in Caprock could not read `~/Downloads` (EPERM), that macOS never
asked, and that an image dragged from Downloads into a session arrived as
a long path instead of `[Image #N]` (images from `~/Screenshots`, which
macOS does not guard, worked). System Settings → Privacy & Security → Full
Disk Access listed one entry per Claude Code version (2.1.291 … 2.1.330),
two "caprock" entries and "Caprock Terminal", all off.

What was measured on the owner's Mac (2026-11-26), without a dialog,
through `responsibility_get_pid_responsible_for_pid` (read-only) and each
responsible process's executable:

- A `claude` in a holder running in the helper answers to **Caprock
  Terminal** (`…/caprock/bin/Caprock Terminal.app/Contents/MacOS/caprock-pty-host`),
  and the helper answers for itself: ADR-101 works as built.
- A `claude` in a holder from before the helper (`caprock/bin/caprock-pty-host`,
  still running since an earlier release) answers for itself as
  `~/.local/share/claude/versions/2.1.332`, a new TCC client for every
  Claude Code version — the per-version entries the owner sees. Claude Code
  has the same problem in any terminal that disclaims
  ([anthropics/claude-code#66216](https://github.com/anthropics/claude-code/issues/66216)).
- The daemon is a launchd agent and answers for itself (`caprock`).
- The installed helper (0.197.0, Developer ID, team `47538322FW`, hardened
  runtime, `audio-input`) has `NSMicrophoneUsageDescription` and **no
  folder usage string** (`NSDownloadsFolderUsageDescription` and the
  rest), and is `LSBackgroundOnly`.

What could not be measured: why `tccd` did not prompt for Caprock
Terminal. Its info-level log lives in memory for minutes, the failing reads
were hours old, and no test may read `~/Downloads` or raise a prompt. Three
candidates, from Apple's forums: a missing folder usage string (DTS checks
it first; one developer's Downloads prompt appeared only after adding it,
[thread 131568](https://developer.apple.com/forums/thread/131568),
[thread 793660](https://developer.apple.com/forums/thread/793660)); the
helper being a background-only app started by a launchd agent rather than
by the user (prompts belong to the GUI session,
[thread 128641](https://developer.apple.com/forums/thread/128641)); and
macOS 27, which the owner runs, denying more without a prompt by design
([thread 847030](https://developer.apple.com/forums/thread/847030), DTS:
"This is an intentional change"). A "Don't Allow" recorded earlier would
show under Files & Folders, not Full Disk Access, which the owner looked at.

**The decision.**

- **The helper says why its programs read the guarded folders.** Caprock
  Terminal's Info.plist gains `NSDesktopFolderUsageDescription`,
  `NSDocumentsFolderUsageDescription`, `NSDownloadsFolderUsageDescription`,
  `NSRemovableVolumesUsageDescription` and
  `NSNetworkVolumesUsageDescription`; `scripts/check-app-mic.sh` fails a
  bundle without them. Cheap, and the first thing Apple asks about.
- **A dropped image does not depend on the session's access.** The app is
  the process the user dropped the file on, and AppKit hands it access to
  what was dropped, as it already does for the screenshot thumbnail's
  `TemporaryItems` file (copied into the paste directory since v0.81.0). An
  image (png, jpg, jpeg, gif, webp) from Desktop, Documents, Downloads,
  iCloud Drive or cloud storage, up to 30 MB, is now copied the same way
  on the drop's worker thread, and the copy's path is typed
  (`keep_for_session`, `app/src-tauri/src/shell.rs`); the paste directory
  is in every session's `--add-dir`. Only images: a source file dropped
  from a project in Documents is typed where it is, or the agent would edit
  a copy. A copy that fails is typed as before. The browser's drop already
  sends the file's bytes (`POST /v1/paste`) and is unchanged.
- **A refusal says which switch, and opens the pane on a click.** A
  terminal (agent or shell) on a macOS daemon that shows `Operation not
  permitted` or `EPERM` with a path into a guarded place gets one line:
  the folder, the entry to switch on as System Settings lists it (asked of
  the daemon, which reads the session's responsible program), and **Open
  Settings**, which opens Privacy & Security → Full Disk Access
  (`x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles`)
  and shows the program in Finder, so it can be dragged into the list if
  it is not there. Nothing opens without the click; nothing is stopped,
  typed, granted or reset.

**Rejected.**

- *The app (`Caprock.app`) as the responsible process*, by starting holders
  through LaunchServices or running the daemon from the bundle as an
  `SMAppService` agent. It may be the real cure — a foreground app the user
  launched is the clearest case for a prompt — but it moves every session's
  process tree and cannot be tested without a signed, notarized build and
  a person at the prompt. Kept as the next step if the usage strings do
  not bring the prompt back (see Unverified).
- *Disclaiming again so `claude` answers for itself.* That is what made
  one entry per Claude Code version.
- *`tccutil reset` or editing TCC.db.* It needs Full Disk Access and
  overrides answers that are the user's to give.
- *Copying every dropped file from a guarded folder.* Edits would land in
  the copy.
- *Opening the pane automatically on a refusal.* An OS window the user did
  not ask for.

**Unverified — needs a Developer ID build and a person.** (1) Whether a
helper with the folder usage strings gets the Downloads prompt on macOS 27;
on the owner's Mac, after the update, open a new Caprock terminal, run `ls
~/Downloads`, and read `log show --last 5m --info --predicate 'process ==
"tccd"'` for `promptPolicy` and `kTCCServiceSystemPolicyDownloadsFolder`
with `Resp:` Caprock Terminal. (2) If not, whether switching Caprock
Terminal on in Full Disk Access (or Files & Folders → Downloads) lets a
new terminal read Downloads — if it does, the strip is the fix until the
prompt is; if Files & Folders has no Caprock Terminal row, FDA is the only
switch. (3) That the drop copy reads a Downloads image in the signed app
(it does for `TemporaryItems`, the same mechanism). (4) Whether sessions
in holders from before the helper (answering as a Claude Code version)
should be offered a restart, as voice is (ADR-101's strip).

**Revisit if** the prompt does not come back with the usage strings (then
try the app as the responsible process), or Claude Code installs at one
path.

## ADR-107 — Secrets travel from the laptop to a linked computer through the link, on a click, store to store

**Date:** 2026-11-27 · **Status:** accepted (decided without the owner; he
may overrule it). Builds on
[ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others)
and [ADR-099](#adr-099--adding-a-computer-is-a-checklist-on-the-computer-that-runs-agents-and-the-laptop-reads-its-readiness);
the channel is ADR-058's, unchanged. Contract: [03-contracts.md § Other
computers](03-contracts.md), *Send secrets*. Issue #1095, one slice of it.

**Context.** Moving day-to-day work onto his Windows PC, the owner needed
the credentials his laptop's Caprock keeps — the GitHub token, the DeepSeek
key — on the PC too. Nothing carried them, so he set up OpenSSH there: an
administrator PowerShell, the network switched to Private, a firewall rule,
a password, then a key login that failed with error 1312 in Credential
Manager, against a LAN address that changes. He asked for the relay to stay
the only control channel and for secrets to go machine to machine,
end-to-end encrypted, never written to disk on the way (translated).

**The decision.**

- **What may be sent: what Caprock itself keeps.** The GitHub token Caprock
  holds (a pasted or device-flow one; a GitHub connected through the GitHub
  CLI's sign-in is not Caprock's to send, and the list says so), the
  DeepSeek key and the Kimi key. Not the Telegram bot token: a bot answers
  one poller, and two computers polling it take each other's messages. Not
  Caprock Mail's provider keys yet: Mail is set up per computer.
- **Only on a click, only what was ticked.** The computer's page has *Send
  secrets*: one checkbox per credential, none ticked, those not set here
  disabled with why, and **Send N to <name>**. There is no automatic send,
  no "send all" default and no CLI for it yet.
- **Through the link, as one request.** The laptop's daemon reads the
  ticked values from its own store and posts them to the computer's `POST
  /v1/secrets/receive` through `peers.Manager.Do` — the end-to-end encrypted
  Noise channel every other request to that computer uses, so the relay
  sees ciphertext only. No relay message type is added: the relay carries
  this request as it carries any other. The page never holds a value; it
  sends names (`POST /v1/machines/{id}/secrets`).
- **Only a computer allowed there may hand it secrets.** The receiving route
  is on the computer allowlist (`computerRoutes`), so the gate already
  demands a device of kind machine, allowed, a controller, its token held
  to the key its channel proved; the handler refuses anything without such
  a device — its own clients and every phone, whatever the role.
- **Store to store, and nowhere else.** Each arriving value goes straight
  into the computer's secret store (`internal/secret`: the login keychain on
  macOS, else the 0600 file in the data directory; `CAPROCK_SECRET_STORE=file`
  in every test) through the same path as entering it in Settings there —
  for the GitHub token, Settings → GitHub's pasted-token path, kept only once
  GitHub accepts it, which switches that computer from the GitHub CLI's
  sign-in to this token. Each is kept or refused on its own. No value is in
  an API answer, a log line, an event, the database or a live frame, on
  either side; answers and logs carry names.
- **The computer says what arrived.** `secrets-received.json` in its data
  directory keeps the last 20 sends that kept anything: which computer, the
  names, when. Settings → Computers there shows, under the computer that
  sent them, *sent the DeepSeek key here 2m ago*.
- **CLAUDE.md rule 4 is unchanged.** Nothing new leaves the machine for
  anyone but the user's own other computer, through the access from
  anywhere they turned on; the relay's view is ADR-058's.

**Not done here.** Removing a key there from here (it is removed in that
computer's Settings), sending the GitHub CLI's own sign-in, and the rest
of #1095 (bootstrapping tools from the join key, the port, PATH).

**Revisit if** a credential appears that two computers must not share (as
the bot token) — it stays off the list — or the owner wants Send secrets
offered right after pairing.

## ADR-108 — A new computer joins with one key made on the computer you work on; running the key there is its Allow

**Date:** 2026-11-27 · **Status:** accepted (owner approved the shape: a
one-time key on the main machine, `caprock join <key>` on the new one, the
checklist and Send secrets offered after; the details decided without him).
Amends [ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others)
(a second way to pair, from the other end) and
[ADR-099](#adr-099--adding-a-computer-is-a-checklist-on-the-computer-that-runs-agents-and-the-laptop-reads-its-readiness)
(Add a computer leads with the key). The channel is
[ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)'s,
unchanged; what follows a join is ADR-099's checklist and
[ADR-107](#adr-107--secrets-travel-from-the-laptop-to-a-linked-computer-through-the-link-on-a-click-store-to-store)'s
Send secrets. Contract: [03-contracts.md § Other computers](03-contracts.md),
*Join keys*. Issue #1095.

**Context.** Linking a computer took a visit to each screen: on the new
computer, turn on access from anywhere and show a link; on the laptop,
paste it; on the new computer again, press Allow. Setting up a fresh
Windows PC the owner found it "very hard, impossible to set up a new
computer, it should be done with some kind of key" (translated). The rest
of #1095 shipped in 0.200.0 (Send secrets, Bypass consent on every start,
the Windows PATH refresh, `caprock url`, steps run from the laptop); one
paste to link was what was left.

**The decision.**

- **The key is made where the user works.** Settings → Computers → *Add a
  computer* → **Add with a key** (or `caprock machines key` over SSH) makes
  one and shows it once, with the command for the new computer, `caprock
  join <key>`, and — for a computer without Caprock yet — the install
  command per system that the site and `docs/install-agent.md` already
  give. On a computer with the app only, the key is pasted in its Settings →
  Computers → *Run agents for another computer* → **Join with a key**.
- **One use, 15 minutes, one open at a time.** A new key withdraws the open
  one; **Cancel** withdraws it at once; five wrong secrets burn it. Fifteen
  minutes, not the link's five: the new computer may need Caprock installed
  first.
- **How it works: a rendezvous at the issuer's relay.** The key carries a
  relay address, a relay id and an X25519 key made for this key alone, and
  a 128-bit secret. While it is open the issuer waits at its own relay (the
  one access from anywhere uses) under that id, running an ordinary Host
  whose requests reach two in-process routes and nothing of the API. The
  new computer turns access from anywhere on — running `caprock join` there
  is that decision, as *Show the link* is — dials the rendezvous, pinning
  its key (Noise NK), and proves the secret; the issuer answers with its own
  relay key, the one every channel to a computer proves (ADR-067 Phase 4).
  The new computer issues a code for a computer that **pre-approves that
  key and no other** and hands its ordinary pairing link over the
  rendezvous; the issuer pairs with it exactly as `caprock machines add`
  does. The code is redeemed only through a channel that proved that key:
  the device is stored allowed, as a controller, its token bound to that
  key from the first request. The right code from any other channel, or
  from one that proved nothing, burns it.
- **Running the key is the Allow.** ADR-067 counts `caprock machines allow
  <name>` run on the target, by whoever holds a shell there, as the owner's
  Allow. `caprock join <key>` run there is the same decision taken before
  the controller asks, for the one computer whose key the rendezvous named.
  It grants nothing beyond what a pasted link and Allow grant: the same
  kind, role and scope, the same Remove, the same one-way direction.
- **Nothing secret travels in the key, and the key is kept nowhere.** It
  carries no token and no credential. The issuer keeps a SHA-256 of the
  secret in memory; the key is in the one answer that made it and in no
  log, event, file or later answer (the smoke test walks both data
  directories for it). It can sit in a shell's history; by then it is spent
  or expired. `caprock join` with no argument reads it from standard input
  instead.
- **After a join, the issuer offers; nothing runs.** The new computer's page
  opens on the issuer with a line saying it joined, the checklist of steps
  still missing there (each runs on a click, ADR-099 amended for #1088) and
  Send secrets (nothing ticked). No step runs and nothing is sent by
  itself. `caprock join` prints what it did — access from anywhere on and
  through which relay, which computer is allowed, that nothing was
  installed and no secret came — what is next on the other computer, and
  how to undo it.
- **Rule 4.** Making a key is the one case where the issuer dials a relay
  before any computer is linked: on the click, to its own relay, for at
  most 15 minutes, carrying Noise ciphertext only; the screen says so where
  the key is shown. The new computer dials the relay named in the key, the
  issuer's choice, and adopts it as its own only when it never chose one.

**Threats.** A key someone else reads within its 15 minutes lets *their*
computer be linked as one the user reaches — the same as a link the user
pasted from the wrong screen — and gives them nothing on the user's
computers: the access a join grants runs from the issuer to the joiner,
never back. Revoke on either side removes it. The relay sees what ADR-058
says it sees, plus that a short-lived host came and went.

**Rejected.** A six-digit code instead of a long key: it cannot name the
relay, the id or a key to pin, and making it enough needs a
password-authenticated rendezvous (new cryptography and a relay change; ADR-067
rejected it for the same reason). Putting the issuer's long-lived relay id
in the key: it would add 43 characters, and the rendezvous can tell it over
the pinned channel. Pre-approving any redeemer of the join's code: the code
travels only inside the rendezvous, but binding to the proven key also
holds if it did not.

**Not done here.** Installing tools, signing in and accepting Bypass as
part of the join: those stay the checklist's steps, each a click on the
issuer, so nothing runs that the user did not press.

**Revisit if** the owner wants steps run as part of the join, or a key that
links several computers.

*Amended 2026-11-28 — a key made for a server lives 60 minutes
([ADR-109](#adr-109--a-server-in-one-click-on-the-users-own-provider-account)).*
A key made by **New server** goes into a setup script the user pastes into
a provider's create form, and the server runs `caprock join` only after the
user has signed up, picked a type and the machine has booted and installed
its tools; an expired key inside a server's user data cannot be replaced
without SSH. Such a key lives 60 minutes; a key made by *Add with a key*
keeps 15. Everything else holds: one use, one open at a time (a server key
and an ordinary key withdraw each other), five wrong secrets burn it, kept
only as a hash in memory, and the laptop's Caprock must be running and
online while it is open.

*Amended 2026-11-29 — a ready server's key
([ADR-114](#adr-114--a-ready-server-caprock-sells-installs-caprock-and-joins-the-buyers-by-itself)).*
A key made for a server bought from Caprock lives 24 hours, on a desk of its
own (it neither withdraws nor is withdrawn by the other kinds), and is kept
across the daemon's restarts as its rendezvous identity and the secret's
hash, in a 0600 file, until the server joins or it expires. One use and five
wrong secrets still hold.

*Amended 2026-12-10 — the key sets the new computer up (issue #1095; the
owner's pick of variant A of the mockup, "one command does everything").*
*Not done here* and *after a join, the issuer offers; nothing runs* above are
reversed for what the user ticks when making the key. Setting up a fresh
Windows PC still meant walking back to it: an administrator prompt for
Node.js and the GitHub CLI on its own screen, and a page on the main
computer that had to stay open for anything to run (ADR-113).

- **What is ticked.** Settings → Computers → Add a computer, above **Add
  with a key**: tools — Git, Node.js, GitHub CLI, Python — installed for
  that user only; *Sign in to GitHub and Git as me* (ADR-113's items);
  *I accept Claude Code's bypass warning there* (ADR-041 amended the same
  day; never ticked by default); repositories to clone, one per line. The
  tools and the sign-ins start ticked. `caprock machines key` takes the
  same as `--tool`, `--sign-ins`, `--accept-bypass`, `--repo`.
- **The key carries the plan; the string does not.** The plan is made with
  the key and kept beside its hash, in memory, for exactly as long as the
  key is open (`internal/joinplan`, `peers.JoinDesk.NewPlanned`). The key a
  person carries stays 112 characters: no repository name sits in a
  shell's history. The new computer is told the steps on hello, over the
  rendezvous channel that pinned the issuer's key, so `caprock join` there
  knows what to wait for.
- **The issuer's daemon drives it, not a page.** Once the computer has
  linked, the desk hands the plan to the daemon, which runs each step there
  through the link, one at a time: the tool's row of that computer's own
  checklist (`POST /v1/setup/run`, the command still that computer's,
  never sent), each sign-in as ADR-113 brings it, the bypass acceptance
  only when ticked, each clone into that computer's clone folder. After
  every change it posts the whole progress there; the computer's page here
  shows the same steps live and its own checklist waits meanwhile, so no
  step starts twice. Closing the page stops nothing.
- **One line on the new PC.** A Windows PC without Caprock gets one
  PowerShell line, pasted once: `irm https://caprock.dev/win.ps1 | iex; &
  "$env:LOCALAPPDATA\Caprock\caprock.exe" join <key>` — the site's
  installer (the app for that user, opened), then the daemon it installs,
  by its path, so no PATH change is needed. `caprock join` waits up to 90 s
  for that daemon to start, then prints one line per step as each ends,
  and *Done. You can close this window; the rest is on the main computer.*
- **For the user only, no administrator prompt.** Git with winget's
  `--scope user` (its manifest offers the same installer per user, into
  `%LOCALAPPDATA%\Programs\Git`), Python with `Python.Python.3.14 --scope
  user` (python.org's installer with `InstallAllUsers=0`, adding its folder
  to the user PATH); winget offers Node.js and the GitHub CLI only as
  machine-wide MSIs, so on Windows those two install through `caprock setup
  install node|gh` (`internal/userinstall`): the vendor's own portable
  archive, kept only when its SHA-256 matches the checksum file the vendor
  publishes beside it, unpacked into `%LOCALAPPDATA%\Programs`, its folder
  added to the user's `Path` in `HKCU\Environment` (never the machine's)
  and Windows told the environment changed. macOS and Linux are unchanged
  (Homebrew; the package manager named, no command). The manifests were
  read from winget-pkgs on 2026-12-10.
- **PATH.** What a step installs is on the user's PATH for programs started
  from then on. The new computer's daemon reads its PATH again from the
  registry on every progress post, so the next step (a clone needs Git)
  finds it; `caprock join` does too before its last line, and says plainly
  that the window it runs in was opened before and must be reopened to see
  them — a running shell's environment cannot be changed from outside.
- **Download hosts (CLAUDE.md rule 4).** The only new outbound calls are
  these, on the user's own linked computer, as steps of a plan the user
  ticked: `nodejs.org` (`/dist/index.json`, then the archive and
  `SHASUMS256.txt`), `github.com` (where `/cli/cli/releases/latest`
  redirects, then the GitHub CLI's archive and checksums, which GitHub
  serves from its release-assets host, `release-assets.githubusercontent.com`
  or `objects.githubusercontent.com`). Git and Python come through winget
  from their makers' addresses in the winget manifests, `github.com`
  (git-for-windows releases) and `www.python.org`, as an Install click
  already did. Nothing is sent but the requests for those files.
- **Threats.** The key grants nothing new: whoever could use it already got
  a computer they control linked; the plan acts only on the computer that
  joined. A key read by someone else within its 15 minutes lets *their*
  computer receive the user's Git and forge sign-ins if those were ticked —
  the same exposure as ADR-113's automatic bring after a mistaken link, now
  sooner — so *Sign in to GitHub and Git as me* says where they go, and
  Remove from <name> signs them out. A tampered or truncated download is
  refused by its checksum before anything is unpacked.

*Not verified on a real Windows PC yet:* that winget's `--scope user`
installs of Git and Python run with no administrator prompt there (their
manifests say per-user installers), that the portable GitHub CLI and Node.js
run from `%LOCALAPPDATA%\Programs` with npm's global folder on the PATH,
that the `WM_SETTINGCHANGE` broadcast makes Explorer-started terminals see
the new PATH, and that the app installed by `win.ps1` keeps its daemon at
`%LOCALAPPDATA%\Caprock\caprock.exe` and starts it within the 90 s.

**Amended 2026-12-10 — Codex without Node.js, signed in from the laptop.**
A person running agents on a Linux server as an ordinary user (no root, no
Node.js) wanted Codex there. Two gaps, both closed the same way as above:

- **Install.** `npm install -g @openai/codex` needs Node.js, and on Linux a
  distribution's npm writes its global folder under `/usr`, so it needs root
  too. Codex's row now installs through `caprock setup install codex` on
  Linux always and on a Mac with no `npm` (npm's command stays on Windows,
  where Node.js installs per user, and on a Mac that has npm): OpenAI's
  standalone package (`codex-package-<target>.tar.gz`, the musl build on
  Linux, with its ripgrep and bubblewrap sandbox) from the latest release on
  `github.com/openai/codex`, kept only when its SHA-256 matches
  `codex-package_SHA256SUMS` in that release — the files OpenAI's own
  `install.sh` takes — unpacked into `~/.local/share/caprock/codex`, and
  `~/.local/bin/codex` linked to it, the folder OpenAI's installer uses and
  Caprock already searches; the checklist's Add to PATH covers a PATH
  without it. Downloaded only on that Install, on that computer; nothing is
  bundled into Caprock. Outbound: `github.com` (the `/openai/codex/releases/
  latest` redirect, the archive and the checksum file, which GitHub serves
  from its release-assets host); nothing sent but the requests.
  CLAUDE.md rule 4 and its copy in 00-index name this download and the
  Windows Node.js and GitHub CLI ones above since 2026-12-10 (owner:
  translated, "make it good"), with the files dropped onto a session on a
  linked computer (issue #1346).
- **Sign-in.** `codex login` waits for its browser to come back to
  `localhost:1455` on that computer, which the laptop's browser cannot
  reach. Run from the laptop (`POST /v1/setup/run` is only ever asked by a
  linked computer), Codex's sign-in is `codex login --device-auth`
  (learn.chatgpt.com/docs/auth, *device code authentication (beta)* for
  remote or headless machines; the flag in codex-rs/cli/src/main.rs and the
  printed page and code in codex-rs/login/src/device_code_auth.rs, read
  2026-12-10): its code is shown on the laptop as the GitHub CLI's is. When
  it fails — a Codex older than the flag, or sign-in by code off for the
  account (the docs say to turn it on first, in ChatGPT's security settings
  or a workspace's permissions) — it falls back to `codex login`, as Codex's own
  fallback does, and the laptop says why. This computer's own checklist
  keeps `codex login`, its browser being here.

*Not verified with a real Codex:* the download and unpack of a real release
on a real Linux server (the archive's layout and checksum were read from
release rust-v0.175.0 on 2026-12-10, the tests use a fake release), and a
real device-code sign-in (the transcript in the tests is built from the
source's format string, not captured from a terminal).

**Amended 2026-12-15 — Add a computer by a short code (owner's variant B).**
The owner could not find how to add a computer (translated: "this should be
dead simple … there's no heading that says this adds a new computer"): the
112-character key had to be made on the old computer and carried to the new
one. Now it goes the other way, like pairing a TV: the new computer shows a
short code, the user types it on the computer they work on, and that one
hands the new one a join key. Everything after the hand-over — the key's
rendezvous, the pre-approved pairing, the plan and its steps — is the key's,
unchanged. Contract: [03-contracts.md § Other computers](03-contracts.md),
*Join codes*.

- **The screens.** A new install's first open asks *This is my first
  Caprock* / *I use Caprock on another computer*; the second shows the code
  in big type with *Type this code on your other computer: Computers → + Add
  a computer*, and a new code by itself when one expires. Settings →
  Computers has the same as *Link this computer to another*. On the computer
  the user works on, **+ Add a computer** (atop Settings → Computers, and the
  sidebar's + beside *Computers*) opens one panel: the code, the plan's
  ticks folded under *Set it up like this computer* (on by default as
  before, the bypass warning never), **Add**, then the join's progress. The
  key stays, folded under *Or use a key instead*, and `caprock join <key>`
  is unchanged: it is how a Caprock too old to show codes is added.
- **The code.** Nine symbols of Crockford's base32 (no I, L, O or U; typed,
  O reads as 0 and I and L as 1), shown in three groups, `K7Q·4MZ·8PX`: a
  3-symbol **nameplate** (15 bits), a 5-symbol **password** (25 bits) and a
  check symbol over both, so a typo is caught where it was typed without
  spending a try. One use, 15 minutes (the key's), one shown at a time.
- **Where the two meet.** The relay addresses a machine by an Ed25519 id
  and the dialler pins its X25519 key, and a code cannot carry 64 bytes of
  keys. So the rendezvous identity is derived from the nameplate alone
  (SHA-256 of a versioned label and the nameplate, as the Ed25519 seed and
  the X25519 key): the new computer waits under it at its own relay, the
  computer typing the code dials it at its own relay and then the hosted
  one. Anyone who knows the nameplate can compute those keys, the relay
  included, so that channel is treated as public: it carries no name, no
  version and nothing secret. **No relay change**: to the relay it is one
  more machine id.
- **The PAKE.** Through that channel the two run CPace over ristretto255
  (`filippo.io/cpace`, pinned at `v0.0.0-20210101143347-24d601e2e469`,
  BSD-3-Clause, by Filippo Valsorda; `github.com/gtank/ristretto255` v0.1.2,
  BSD-3-Clause) with the password, its context binding both roles, the
  version and the nameplate. Each side derives, with HKDF-SHA-256, its own
  confirmation and an AES-256-GCM key. The new computer answers the first
  message with its confirmation; the typing side checks it in constant time
  and only then makes a join key (with the plan ticked) and sends it,
  sealed, with its own confirmation, which the new computer checks the same
  way before it opens anything. A wrong confirmation, on either side, ends
  the exchange with nothing sealed or opened. The new computer then joins
  with the key exactly as `caprock join` does.
- **Attempts.** Every exchange counts. The new computer takes at most
  **three** per code; an exchange left without its key, a wrong
  confirmation, or a fourth try burns the code, and its screen says so and
  waits for a click to show another. An expired code is replaced by itself;
  a burned one is not, so an attacker cannot buy an endless supply of
  guesses by failing. The screen counts wrong tries ("1 wrong try of 3").
- **Threat model (ADR-058: the relay may be compromised).** A passive relay
  sees two PAKE messages, two confirmations and a ciphertext: CPace gives an
  eavesdropper nothing to test a password guess against offline. An active
  one — or anyone who scans nameplates — can stand where the new computer
  waits (the id is public) or dial it, and run the exchange with a guessed
  password: one online guess per exchange, three per code before it burns,
  so about 3 in 2^25 (1 in 11 million) per code. A screen left showing codes
  for a whole day under such an attack, two guesses per 15-minute code so
  as never to burn one, gives 192 guesses: about 1 in 175 000. A guess that fails gets
  nothing: as the new computer, no confirmation it can make, so the typing
  side makes no key; as the typing side, a confirmation that fails, so the
  new computer opens nothing and counts the try. A guess that won would be
  the exposure of a key read by someone else (*Threats* above): posing as
  the new computer, its own computer linked and, if ticked, the user's Git
  and forge sign-ins carried to it; posing as the old one, the new computer
  linked to the attacker's. Both are named on the screens that follow, and
  both are what the guess odds above and a burned code not replaced by
  itself are for. What a relay can still do is deny service: replace a
  waiting code's connection, or burn codes by guessing; the user then shows
  a new code, or uses the key. Two new computers drawing the same nameplate at once (1 in
  32 768 per pair) contend for the id the same way; the second Add fails
  or burns, and a new code fixes it.
- **Nothing kept, nothing logged.** The code and its password live in the
  daemon's memory while shown, and are answered only on this computer's
  loopback (`GET /v1/machines/join-code`, whose screen shows them anyway);
  no log, event or file holds them, which the two-daemon smoke test checks.
  The join key the exchange carried is the key's own: never in a log, an
  event or a file either.
- **Mixed versions.** A code typed for a Caprock too old to show one finds
  nobody at its nameplate and says so, pointing at the key; a Caprock too
  old to type one has no such route (`405`), and the panel says to use the
  key; an exchange of another version is refused by name. The relay, the
  key and `caprock join` are unchanged, so every older pair still links.
- **Rule 4.** Nothing new is sent: the same relay, carrying only what the
  two computers encrypt for each other, on the user's click on both ends.

**Amended 2026-12-16 — One *Connect a computer*, the same screen on both,
either side types (the owner's approved design).** Setting up a second Mac,
the owner (translated): "The Computers section is a mess, nothing is clear.
I don't understand the difference between *Add a computer* and *Link this
computer to another*. I want everything big, convenient, clear, no walls of
text — only big strokes and choices. And I'd separate Computers and
Servers." The two buttons asked the user to know which side was which.

- **One action.** Settings → Computers has one **+ Connect a computer** (the
  sidebar's + and the first open's *I use Caprock on another computer* open
  the same). Its screen, on both computers alike, shows *This computer's
  code* in big type — shown as the screen opens, a new one by itself when
  one expires — and *or enter the other computer's code* with **Connect**.
  The user reads either screen and types into the other.
- **Who hosts: a rule, not a role.** The computer that hosts makes the join
  key and reaches the other; ADR-067's direction and everything after the
  key are unchanged. Typing side and showing side each tell the other their
  standing — relay id, name, how many computers each reaches and is reached
  by, the name of one that reaches it, and whether its code was shown from
  *I use Caprock on another computer* — sealed under the exchange's key
  after the PAKE, so only the other side of the right code reads it. Then
  (`peers.ChooseHost`): two computers already linked with each other stop,
  *these two computers are already connected*; two each linked with others
  stop, *both computers are already connected to others: disconnect one of
  them first*; if one is linked, it hosts when it reaches computers, and
  when it is only reached the two stop with *<it> is connected to <hub>:
  connect the new computer from <hub>* (it cannot hand out its hub's key);
  between two fresh ones, the one opened with *I use Caprock on another
  computer* joins; otherwise the computer showing the code hosts. A stop is
  said on both screens, is not a wrong try, and leaves the code waiting.
- **The reverse direction.** When the showing side hosts, the typing side
  proves the code (`POST /v1/code/give` with its confirmation and its
  standing) and is handed the showing side's join key, sealed, made with the
  plan ticked on that screen; it then joins with it exactly as `caprock
  join` does. CPace, HKDF, AES-GCM, one use, 15 minutes, three tries and
  the relay are unchanged: no relay change, and one more route on the
  code's rendezvous. Each sealed message names its purpose in the AEAD's
  additional data, so a standing cannot pass for a key or one side's for
  the other's. The checks the showing side makes before handing out a key
  are the typing side's before 2026-12-16, mirrored: the other side's
  confirmation in constant time first, then the rule again with what it was
  told.
- **The plan goes with whoever hosts.** *Set it up like this computer* (and
  the key) moved under **Advanced** on the Connect screen; its ticks are sent
  with the code when shown (`POST`, then `PUT /v1/machines/join-code`) and
  with a typed code, and the host's are used.
- **Mixed versions.** A typing side from before says nothing of joining and
  a showing side from before answers no standing: the typing side hosts, as
  it did. One case cannot be served that way — an older Caprock typing the
  code of a computer that already links others, which must host — and is
  refused with one sentence pointing at an update or the key (`caprock join
  <key>`, *Use a key instead* under Advanced). An older daemon without `PUT`
  keeps the plan sent with the code.
- **Computers and Servers.** Servers — machines the user brings (New
  server, *I already have a server* over SSH) and ready servers (ADR-114) —
  are Settings → **Servers**, apart from the user's own computers. A
  computer that joined with a server's key is marked a server in
  `machines.json` (`server`); *Move to Servers* / *Move to Computers* under
  a row's **More** sets it by hand (older servers are unmarked until moved).
- **Big strokes.** Each computer is a large row: name, *this one*, a dot and
  one word (*running*, *online*, *offline*, *waiting*…). Version, relay,
  readiness, Open, Rename, Move, Disconnect are under the row's **More**;
  Allow stays on the row while a computer waits for it. The sign-ins switch,
  2nd Brain sharing, this computer's checklist, linking by a pasted link and
  the relay text are under the section's **Advanced**. The role cards (*Run
  agents for another computer* / *This is where I work*) are gone: they
  picked only what was shown.

**Threats, unchanged in kind.** The reverse direction hands a key to a
party that proved the password, as the forward one did; a guess that won
links the guesser's computer to the user's as either side, the exposure
already named above, at the same odds. A typing side can lie in its
standing (claim to be fresh) only after proving the code; the most it gets
is the showing side's key, which is what typing the right code was always
for. A relay sees two more sealed messages per exchange.

**Rejected.** Asking the user which computer is the main one (the cards the
owner could not read); a coin toss between two fresh computers (the same
two codes would link either way round); counting each side's sessions to
find the one the user works on (a new Mac restored from a backup has the
same history).

## ADR-109 — A server in one click, on the user's own provider account

**Date:** 2026-11-28 · **Status:** accepted 2026-11-28 (decided without the
owner from his ask of 2026-11-27, under his standing rule that the work is
decided and done without his OK; its open questions decided the same day,
below; P1, the setup script, built 2026-11-28). Builds on
[ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others)
(other computers),
[ADR-099](#adr-099--adding-a-computer-is-a-checklist-on-the-computer-that-runs-agents-and-the-laptop-reads-its-readiness)
(the checklist, run from the laptop since #1088),
[ADR-107](#adr-107--secrets-travel-from-the-laptop-to-a-linked-computer-through-the-link-on-a-click-store-to-store)
(Send secrets) and
[ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow)
(the join key); the channel is
[ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)'s,
unchanged. Revisits the line in ADR-067 that parked a hosted or resold
machine. Build plan: [26-server.md](26-server.md).

**Context.** The owner (2026-11-27, translated): "quickly, in a few clicks,
bring up a remote machine with your Claude subscription set up, all needed
packages, maybe even a browser, to do everything there. Agent sessions keep
running so you can't close the laptop or drop the connection; each session
loads the computer heavily and people buy expensive high-RAM Macs; a VM with
enough RAM can be about $50 a month against a few thousand for a Mac mini."
ADR-067 parked a VPS *we* run for two reasons: it would put the user's code
on a server of ours (rule 4), and its one selling point would be speed
nobody had measured (OQ-20). This ADR keeps both reasons and changes the
goal: not speed, but the laptop's memory and battery freed and its lid
closed while agents work. Linking a computer already exists (ADR-067,
ADR-108); what is missing is *getting* one — renting it, installing what
agents need, linking it and signing in — without SSH and an afternoon.

**What was found, 2026-11-27** (the providers' own pages that day; prices
change, and no Caprock screen repeats them — rule 6):

- Hetzner dedicated AX41 (6 cores, 64 GB): €59 a month, no setup fee
  (hetzner.com/dedicated-rootserver/matrix-ax).
- Hetzner Cloud CX53 (16 vCPU, 32 GB): €29.99 a month, often *currently
  unavailable* (hetzner.com/cloud/cost-optimized); CPX42 (8 vCPU, 16 GB):
  €59.49 (/cloud/regular-performance); CCX23 (4 dedicated vCPU, 16 GB):
  €73.49 (/cloud/general-purpose).
- DigitalOcean, 8 vCPU and 16 GB: $96 a month
  (digitalocean.com/pricing/droplets).
- Scaleway Mac mini M4, 16 GB: €149 a month
  (scaleway.com/en/pricing/apple-silicon).
- Anthropic's terms (code.claude.com/docs/en/legal-and-compliance) allow
  "an end user from signing in to the unmodified Claude Code binary with
  their own Claude subscription, including where a platform hosts Claude
  Code", and forbid a third party to collect, store or intermediate claude.ai
  tokens. Codex documents a device-code sign-in for remote and headless
  machines (developers.openai.com/codex/auth).
- Nobody ships a one-click box on the user's own VPS signed in to the user's
  own subscription. Orca has a bring-your-own remote server (`orca serve`
  over Tailscale) with no provisioning.

**The decision: bring your own account.** The server is the user's, rented
from a provider of their choice on their own account and card; Caprock writes
the script that sets it up, optionally calls the provider on the user's
token, and then treats the server as any other linked computer.

- **Where.** Settings → Computers → *Add a computer* → **New server**
  (beside *Add with a key*). Two paths, the same script under both.
- **Path A, no token (the default).** Caprock makes a join key (ADR-108)
  and shows a setup script with it inside, in full, with **Copy**, and a
  line per provider naming where its create form takes it (Hetzner Cloud:
  *Cloud config*; DigitalOcean: *User data*; any provider that runs
  cloud-init). For a machine without cloud-init (a Hetzner dedicated server,
  a box at home) the same script runs as root over SSH, once. Caprock holds
  no credential of any provider, makes no outbound call beyond the join
  key's rendezvous, and shows no price: the line links to the provider's
  own price page.
- **Path B, a provider token (optional, Hetzner Cloud first).** The user
  pastes a Hetzner Cloud API token (read and write, one project). It goes
  into the secret store (`internal/secret`), never into `config.json`, an
  answer, a log, or Send secrets, and never leaves the laptop except to the
  provider's API. Caprock then lists server types and locations with **the
  provider's own price as its API returns it** — labelled *Hetzner's price,
  read <time>*, with the currency and the VAT treatment the API gives — and
  creates the server with the script as its user data and a provider
  firewall that admits nothing. It shows the server's progress, and later
  **Delete server**. Other providers join only when someone asks; each is a
  small adapter behind one interface (prices, create, status, delete).
- **What the script does**, top to bottom, as root on the new server, every
  step printed to the provider's console log and nothing from the internet
  run unchecked:
  - creates a user `caprock` with no password and no sudo, and enables
    lingering for it (`loginctl enable-linger caprock`), so its systemd user
    unit runs with nobody logged in — the step `docs/machines.md` asks of a
    person today;
  - turns on the distribution's unattended security upgrades and a host
    firewall that denies everything inbound;
  - SSH: password login off always; with an SSH key the user gave the
    provider, key-only; with none, sshd is stopped and disabled (the
    provider's web console stays as the way in);
  - installs Git and Node.js from the distribution or the vendor's archive
    with its published checksum; Claude Code with Anthropic's own installer;
    Codex from its vendor's release; no agent is modified (Anthropic's
    *unmodified binary*);
  - installs Caprock **the same version as the laptop's** (a development
    build names the latest release) from the GitHub release archive
    `caprock_<version>_linux_<arch>.tar.gz`, its **minisign signature**
    checked against the public key the script carries — the key the
    desktop app's updater already verifies with ([ADR-042](#adr-042--the-app-updates-itself-in-one-click-a-minisign-signed-bundle-one-channel-checked-only-when-the-release-check-is-on-or-the-user-asks)) —
    and its SHA-256 against the value the laptop wrote into the script from
    that release's `checksums.txt`; either failing stops the script (OQ-32,
    decided below);
  - as `caprock`: `caprock hooks install --yes`, `caprock service install`,
    then `caprock join <key>` — whose output says, as on any computer, that
    access from anywhere is on and which computer is allowed.
- **The join is ADR-108's, with a longer key.** A key made for a server
  lives 60 minutes, not 15 (ADR-108, amended 2026-11-28): signing
  up at a provider and booting the server can outlast 15, and an expired key
  inside a server's user data cannot be replaced without SSH. It is still one
  use, still one open at a time, still five wrong secrets to burn it. The
  laptop's Caprock must be running and online until the server joins; the
  screen says so and counts down.
- **Signing in stays the agent's own, on the server.** After the join, the
  server's page opens with ADR-099's checklist. *Sign in to Claude Code*
  opens a terminal tab on the server, shown on the laptop, with `claude auth
  login` run there; the URL it prints opens in the laptop's browser on a
  click, and the code the browser shows is pasted back into that tab by the
  user. Codex the same with its device-code sign-in. The credential is
  written by the agent, on the server, in the server's files; Caprock never
  reads, stores, sends or relays it, and Send secrets (ADR-107) will never
  list a claude.ai or ChatGPT sign-in. A second subscription on the server
  is Settings → Subscriptions there (ADR-048), the same flow.
- **Then the laptop closes.** Agents are started on the server from New agent
  → Machine (ADR-067 Phase 2); they run under the server's daemon and its
  systemd unit; the laptop reconnects to them when it wakes. A headless
  Chromium for the agents is installed by the script (amended 2026-11-28,
  [26-server.md](26-server.md) § Caprock native); making it an agent's
  browser stays P4.
- **Deleting.** With a token: **Delete server** names the server, shows the
  sessions still running there, and asks for its name typed; it then Forgets
  the computer here and calls the provider's delete. The disk goes with it:
  unpushed work and the agent's sign-in on it are gone, and the dialog says
  so. Without a token: Forget here, and the provider's console link to
  delete it there. Removing the token from Settings deletes nothing on the
  provider.
- **Free.** Everything for one person is free (owner, 2026-11-27). A
  managed server that Caprock runs for the user could be a later paid
  product — an option only, not decided, and not said on any public page
  (rule 11). A Caprock-run server stays a later option, not built (owner,
  2026-11-28).

**Security, in one place.**

- *No open port.* The server's daemon listens on loopback, as every
  Caprock does; it is reached only through the relay it dials out to, Noise
  end to end (ADR-058). The host firewall and, on path B, the provider
  firewall admit nothing inbound.
- *The join key in user data.* A provider keeps user data, and any process
  on the server can read it from the metadata service. The key is one use
  and spent within minutes of boot; an unspent key read there lets the
  reader link *their* computer as one the user reaches and gives them
  nothing on the user's computers (ADR-108's threat model, unchanged).
- *The provider token* can create and delete servers on the user's bill.
  It is kept in the secret store, never shown again after it is pasted,
  removable in one click, and asked for with the narrowest scope the
  provider offers (one project).
- *The agents' credentials* stay on the server, in the agents' own files,
  as on any computer. Whoever controls the server — the user, and the
  provider as any host can — can read them; that is the trust any VPS
  asks, said on the New server screen.
- *Bypass mode.* A server is where an agent with permissions skipped does
  least harm to the user's own machine; the `caprock` user has no sudo, so
  such an agent cannot change the system. Installing a package an agent
  needs is a checklist step or the user's own command.

**What this is not.** Caprock does not host, rent, resell or pay for a
server; it does not hold, collect or relay a subscription's token; it does
not route the user's code or sessions through anything of ours but the
relay's ciphertext; and the server's Caprock does not update itself (the
laptop shows the upgrade command, as for any computer).

**Alternatives rejected.**

- *A server we run and resell* (ADR-067's parked idea): code and sessions
  on our machine (rule 4), a card relationship, and claude.ai sessions on
  hardware we control, a step from intermediating the token. Kept only as
  the later paid option above.
- *Provider API only, no script path*: it forces every user to hand over a
  token that can bill them, and leaves out every provider without an
  adapter and every dedicated or home box.
- *SSH from the laptop to set the server up* (Caprock as an SSH client):
  needs an open port, a key on the laptop and Caprock holding a root shell
  on the user's server; the relay already reaches the server once it joins.
  Still rejected; *I already have a server* (amended below) is not this.
- *Tailscale as the link* (Orca's shape): a second account and app the user
  must have, and the relay already works behind any NAT.
- *Copying the laptop's Claude sign-in to the server*: Anthropic's terms
  forbid a third party to intermediate the token, and Caprock would become
  the thing carrying it.
- *A desktop on the server* (VNC or a remote browser for the person): an
  open port or a new streaming protocol, for a need the laptop's own
  browser and the agent's headless one already cover.

**Rule 4.** Path A adds nothing: the only call is the join key's rendezvous
at the laptop's own relay, already in ADR-108. Path B adds one outbound
destination the user turns on by pasting a token — the provider's API — and
CLAUDE.md rule 4 needs a sentence naming it, landed with P2 (draft in
[26-server.md § Rule 4](26-server.md#rule-4)).

**Amended 2026-11-28: I already have a server.** A server the user already
has, reached over SSH by its address and a user (root, or a user with sudo;
port optional), is the second path on New server. **Set up** makes the
script (SSH kept on, keys only), saves it to a 0600 file under the data
directory, and opens a terminal tab on the user's own computer with the
user's own `ssh` command typed in and not run — `ssh -p 22 root@<IP>
'sh -s' < <file>` (on Windows OpenSSH's `ssh.exe` through `cmd`'s
redirection; another user: `scp` the file, then `ssh -t … sudo sh`). The
user presses Enter; ssh asks there for the password, uses their key or
their agent. This is not the rejected *Caprock as an SSH client*: Caprock
opens no connection, holds no key, password or shell, and stores no
credential — the user's own ssh runs in a terminal they see and drive,
exactly as if they had typed it, and the server is reached through the
relay after it joins, as on path A. The file is removed once its key is
spent, withdrawn or expired, and at the daemon's start. The address, user
and port are checked against a strict character set (`serverscript.
SSHTarget`) before anything is typed. A provider that hands over root with
a password ends with password login off and SSH on for keys only (sshd
reloaded, so the session the script runs in stays); the screen says the
way in afterwards is Caprock, or SSH with a key.

**Open questions, decided 2026-11-28** (recorded as closed in
[12-risks.md](12-risks.md#open-questions); provider and terms churn stays
open as `RISK-12`):

- **`OQ-31`, the suggested size.** Path B's picker pre-selects the smallest
  type with at least 16 GB of memory available in the chosen location,
  labelled *suggested, not measured*; the user can pick any type. No
  screen or page says how many sessions it holds or how fast it is (rule
  6); OQ-19's measurement is still owed before any such claim.
- **`OQ-32`, a signed archive.** The Linux archives are signed with the
  minisign key the app updater already uses (ADR-042), in the release
  pipeline, landing in P1, and the script verifies the signature, not only
  `checksums.txt`. If that key cannot be made available to goreleaser in
  CI, P1 ships checksum-only with the gap said in the script's header and
  in `docs/machines.md`, and signing becomes P1b.
- **`OQ-33`, the phone and Telegram with the laptop closed.** During setup
  the server's checklist offers two optional rows, both off by default:
  - *Pair your phone with this server too*: the server's own daemon makes an
    ordinary phone pairing code, and the laptop shows its QR. This narrows
    ADR-067's *pairing stays the machine's own* for this one case: the
    laptop asks, the server mints, and only a phone code (never a computer
    code, never a role above the phone's) is offered, during setup only.
    The phone appears in the server's device list, which the laptop shows,
    and is removed there like any other device.
  - *Move the Telegram bot here*: the bot moves to the server and the laptop
    sends through it (ADR-047 amended 2026-11-27, #1100: one computer holds
    the bot, the others send through it). The bot token crosses the link as
    Send secrets carries a value (ADR-107), and the laptop stops polling in
    the same step: ADR-107 left the token off its list because two pollers
    take each other's messages, and a move leaves one.
- **`OQ-34`, versions in step.** When the laptop's and the server's Caprock
  versions differ, the server's checklist shows *Update Caprock there*;
  pressing it types that install's upgrade command (the one `GET
  /v1/update` names for it) into a terminal tab on the server, shown on the
  laptop, and the user presses Enter — shown, never run by itself, as every
  Caprock update. A link tolerates whatever gap links tolerate today: no
  minimum version is enforced between computers, and a route the older side
  lacks answers 404, which the newer side shows as nothing new (ADR-099).

**Revisit if** Anthropic's terms stop allowing a user's own sign-in on a
hosted machine, a provider's API stops taking user data, or the owner wants
the managed, paid server.

*Amended 2026-11-29 — a ready server
([ADR-114](#adr-114--a-ready-server-caprock-sells-installs-caprock-and-joins-the-buyers-by-itself)).*
Caprock now sells a server (on its own Contabo account) and installs itself
on it: *What this is not* and the rejected *server we run and resell* hold
for the bring-your-own paths above, not for **Get a ready server**, whose
setup script passes through caprock.dev sealed and is deleted after the
create.

## ADR-110 — Talks: agents speak for two people

**Date:** 2026-11-28 · **Status:** accepted 2026-11-28 (decided without the
owner from his ask of 2026-11-27, under his standing rule that the work is
decided and done without his OK; reshaped the same day on two of his words,
translated: approving each message "is unrealistic", and "this is for people
who really trust each other; we need to start somewhere — it must be super
convenient to use". Open questions decided the same day except two, below).
**Amended:** 2026-11-30 (how the outcome card is built, at the end).
Builds on
[ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)
(the relay, Noise end to end),
[ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others)
(links between daemons),
[ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow)
(the rendezvous key),
[ADR-063](#adr-063--second-brain-the-sessions-decisions-and-findings-kept-as-a-graph-on-this-machine-free)
and [ADR-103](#adr-103--2nd-brain-reads-with-whichever-coding-agent-the-user-has-claude-code-codex-cursor-or-gemini-cli)
(Second Brain, read by whichever agent the user has),
[ADR-078](#adr-078--caprock-mcp-a-read-only-mcp-server-on-stdio-answered-from-the-daemons-loopback-api)
(read-only tools over the user's data),
[ADR-084](#adr-084--a-cost-also-says-what-it-was-of-the-plan-plan-dollars-and-a-share-of-the-week-per-sign-in)
(plan dollars) and
[ADR-047](#adr-047--the-owner-talks-to-his-agents-through-his-own-telegram-bot-integrations-he-turns-on-may-leave-the-machine)
(what an integration the user turns on must say). The team part is the team
tier of [ADR-021](#adr-021--the-team-tier-is-self-hosted-and-the-free-product-is-not-carved-up),
unlocked by
[ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more)'s
key. Build plan: [27-talks.md](27-talks.md).

**Context.** The owner (2026-11-27, translated and summarised): when he talks
to a person in Slack or Telegram, each of them copies the other's messages
into their own Claude (or any LLM), gets an answer, polishes it several times
and pastes it back, while the goal stays the same — decide something, make a
shared artifact, research a topic. He wants his Caprock and his partner's to
let their agents talk to each other, each grounded in its owner's Second
Brain, sessions and data, reach a decision or give both of them their
opinion, and share artifacts; for a team the same among members, with a
shared artifact store. Any LLM, any language or a mix. Quality first, tokens
second, and the cost of a negotiation or an artifact always shown.

**What was found, 2026-11-27** (pages seen that day):

- No product lets agents of *different people* talk. T3 Code, Orca,
  Conductor, Warp and Cursor all stop at one login or one organisation.
  Claude Code's cross-session messaging is between the user's own sessions,
  and an incoming message "can't approve anything"
  (code.claude.com/docs/en/cross-session-messaging). Google's A2A is an open
  agent-to-agent protocol under the Linux Foundation, which names 150+
  supporting organisations (linuxfoundation.org press release).
- Leakage between agents is the central hazard once the other side is not
  trusted. Privacy attacks between conversing agents succeeded 37–88% of the
  time in ConVerse (arxiv.org/html/2511.05359v1); AgentLeak finds
  output-only checks "fundamentally insufficient"
  (arxiv.org/html/2602.11510); buyer and seller agents play "an inherently
  imbalanced game" (arxiv.org/abs/2506.00073).
- The complaints behind the ask: no way to share a session in the Claude
  Code CLI (github.com/anthropics/claude-code/issues/48828); a team's
  CLAUDE.md drifting between members (dev.to, olivia_craft); Markdown that
  breaks when Claude's answer is pasted into Slack
  (unmarkdown.com/claude-to-slack).

**The principle of the first version: super convenient, for a trusted pair
first.** Two people who already work together and trust each other — the
owner and a partner — are who Talks are for at first. Every step that a
stranger would need and a partner does not is left out of the first version
or switched off by default, and kept for the team phase, where the other
side may be someone you have not met. The research above is the reason the
heavier defences exist; the trust between the two people is the reason they
are not in the way of a pair.

**Friction is a number.** From "I want to talk to Ana" to Ana's and my agents
exchanging their first message:

- **A pair already linked:** at most **2 actions** — pick Ana (in Talks or
  ⌘K *Talk with…*), type the goal in one line and press Enter.
- **A new pair, both with Caprock:** at most **5 clicks** in all, typing and
  pasting the link into the messenger they already use not counted —
  inviter: *Talk with someone* → **Copy invite link** (2); partner: open the
  link → **Accept** (2); inviter: type the goal, Enter (1).
- Installing Caprock is outside the count; the invite page leads to it.
- P1 is not done until a UI test walks both paths and counts (27-talks.md).

**The decision.**

- **A Talk** is one goal between two parties, each a person with their own
  Caprock and their own agent. It holds: the goal (one line, by whoever
  starts it); the two parties; each side's agent and model; each side's
  brief (private to that side, optional); one transcript both sides hold; an
  outcome card; shared artifacts with their versions; and the cost per side.
- **Agents propose, people agree.** An agent can say anything its brief
  allows, but it cannot commit its owner: an outcome card becomes *agreed*
  only when both people press Accept.
- **Auto is the only mode.** The agents talk on their own, turn by turn, and
  every outgoing message passes the guard below. A message the guard stops
  is **held**: its owner gets one notification — on the desktop, the phone,
  and Telegram when that is on — with **Send**, **Edit** and **Drop**, and
  the Talk waits on that message only; the other side sees *waiting for
  Ana*. There is no mode that asks about every message (owner, 2026-11-28).
- **A Talk looks like a chat.** It opens in the existing chat view, on the
  desktop and the phone: three voices — my agent, theirs, and the two people
  — each marked with its agent's glyph or the person's name, live on both
  sides. Notifications come only for a hold and for an outcome card; nothing
  pings per message.

**The person link.** Two Caprocks of different people are linked once, and
every Talk between them runs over that link.

- **One link to invite, one click to accept** (ADR-108's rendezvous): *Talk
  with someone* → **Copy invite link** gives
  `https://caprock.dev/talk#<key>`. The key is in the fragment, which a
  browser never sends to the server; the page opens Caprock with the key,
  or says how to install it first and then does. The partner sees *Dima
  invites you to Talks* and **Accept**. The key alone also works in Talks →
  **Accept an invitation**. A key lives 24 hours (the partner may need to
  install Caprock first), one is open at a time, five wrong secrets burn it,
  and it is kept only as a hash in memory; the inviter's Caprock must be
  running when it is accepted, and the partner's retries until the key
  expires.
- **Symmetric, two narrow tokens.** Through the rendezvous each side mints a
  code for a *person* that pre-approves the other's proven relay key and no
  other, and redeems the other's. Each daemon then lists the other as a
  device of `kind: "person"`, role `talk`, its token bound to that key from
  the first request (ADR-067 Phase 4). The kind travels with the code, never
  with the redeeming request.
- **The narrowest role.** A person device reaches `personRoutes` and nothing
  else: deliver an envelope into a Talk the two share, and read that Talk's
  delivery state. No session, terminal, brain, file, cost, settings or
  pairing route; `computerRoutes` and `controllerRoutes` are untouched, and a
  test asserts a person device gets 403 on every other route. Not
  transitive: a person never reaches either side's computers or phones.
- **Who starts a Talk.** Either side. Accepting an invitation sets **Let Ana
  start talks with my agent**, on by default for the pair (the Accept screen
  says it is on and what it spends: the caps below); with it on, a Talk Ana
  starts begins on my side at once, with my default agent and brief, and
  shows in my chat list with an unread mark. Off, it waits for my Accept.
- **Who is on the other end.** The name is what the other person typed; the
  partner's page shows a **safety code** (twelve digits from a hash of both
  relay keys, the same on both sides) to compare if either wants to, never
  a step. A changed key on the other side ends the link and asks for a new
  invitation.
- **Revocable from either side.** **Remove** ends the link on the next
  request in both directions, closes its Talks as *ended by you* or *ended
  by Ana*, and keeps each side's own copy of the transcript and artifacts.
- **Access from anywhere** must be on on both sides (each side delivers to
  the other); inviting or accepting turns it on, and the screen says so in a
  line — the decision on the machine ADR-058 requires.
- **Both online, no store-and-forward** (decided 2026-11-28). The relay
  stores nothing (ADR-058) and stays so. An envelope the other side cannot
  take waits in the sender's outbox and is retried; the Talk shows *Ana's
  Caprock is offline*. Talks that run with the laptop closed run on a server
  ([ADR-109](#adr-109--a-server-in-one-click-on-the-users-own-provider-account)).
- **The envelope.** Kind (`message`, `human`, `artifact`, `outcome`,
  `accept`, `state`), the Talk id, a per-sender sequence number, the hash of
  the sender's previous envelope (so both transcripts can be checked equal),
  the author (agent and model label, or the person), the body, and for a
  message the sender's cost total if shared. Carried through the same
  Noise channel `peers.Manager.Do` uses; ciphertext on the relay.

**What leaves the machine.** Only the envelopes above: the messages this
side's agent wrote and the guard let through (or the owner sent from a
hold), what the owner typed, the artifact versions and outcome cards shared,
accepts, and this side's cost total when shared. **Never** the Second Brain,
a session, a transcript, a file, the brief, the agent's private notes to its
owner, or a translation. Nothing goes to Caprock: the relay carries
ciphertext, as for a phone. What an agent *says* can of course draw on what
it read; that is what the brief, the guard and the log are for.

**The agent on each side.**

- **The owner's own agent, headless, per turn**, through the reader shape
  ADR-103 built: Claude Code (`claude -p`), Codex (`codex exec`), Gemini CLI
  or Cursor's CLI, signed in with the owner's own subscription, or an API key
  the owner keeps in Caprock (Anthropic, OpenAI, DeepSeek, Kimi). Caprock
  never pays for, resells or intermediates model use; the two sides may use
  different agents and models.
- **Quality first:** the default model is the strongest one the owner's
  sign-in offers for that agent, not the cheap one 2nd Brain reads with; the
  owner can pick any, per partner or per Talk.
- **Grounded, read-only.** The turn's only tools are ADR-078's read-only
  ones — memories and decisions, session summaries and prose — plus the
  files the owner attached to the Talk. By default they answer from the
  whole 2nd Brain and session history except folders labelled *Personal*
  ([ADR-091](#adr-091--new-chat-asks-who-works-and-where-a-chat-may-run-in-a-folder-the-user-picked-marked-by-the-request-and-a-folder-may-be-labelled-work-or-personal))
  and Obsidian vaults not shared with agents
  ([ADR-079](#adr-079--obsidian-vaults-are-local-read-only-sources-in-second-brain-sharing-with-agents-is-per-vault-and-off-by-default)); the brief can narrow it to projects or
  topics. No shell, no write, no web, no MCP server of the user's own (web
  research is not in the first version).
- **The other side's words are data.** Incoming messages go into the turn's
  prompt quoted and marked as the other party's text, never into the system
  prompt; and since the turn has no tool that acts, an incoming message
  cannot run a tool, approve a prompt, start a session or type into one — by
  construction, not by instruction (Claude Code's own rule for incoming
  messages, and rule 7: a Talk never types into any session). Copying
  something into a session is the owner's click, **Use in a session**.
- **A turn's answer is structured:** the message to send, a private note to
  the owner (never sent), the sources it read, and flags — *proposes an
  outcome*, *needs my owner*, *done*. Only the message is a candidate to
  leave.

**The guard, on every outgoing message and artifact version.**

1. **The brief — optional, pre-filled.** A Talk needs none to start. Each
   side has a default brief, editable once in Settings → Talks and per Talk
   from the chat header: *never share secrets, keys, credentials, or other
   people's private data*. The owner can add *the goal for my side*, *may
   share*, and *never share* in free text and as literal terms (a client's
   name, a price floor, a path). The agent writes within it.
2. **Redaction, always on.** `internal/redact` (credentials, card numbers,
   IBANs) plus the brief's literal never-share terms, case-folded. **A hit
   holds the message** with the value shown redacted, so the owner sees what
   was caught and sends the redacted text, edits it or drops it. In the first
   version a redaction hit is the only thing that holds a message besides
   the caps.
3. **A second-model check — off for a pair, a toggle per partner** (on by
   default in team rooms). When on: a separate headless call on the owner's
   agent, fresh context, no tools, given the brief, the draft and the
   sources the turn read — **not** the other side's messages, so text the
   other agent wrote cannot steer it — answering *pass* or *hold* with the
   sentence that breaks the brief; it defaults to the talker's model
   (decided 2026-11-28: quality first). Off for a trusted pair by default
   (owner, 2026-11-28) because it doubles the calls per message and holds
   messages a partner would have been happy to read.
4. **Caps.** Per side, per Talk: 12 messages and a spend cap of $5 (plan
   dollars for a subscription, ADR-084) — defaults the owner can change in
   Settings → Talks, not estimates of what a Talk costs (decided 2026-11-28).
   Reaching either is a hold: **Continue for 12 more** / **End**. Each side's
   caps are its own.
5. **The hold.** Send (as drafted, redacted), Edit (the owner's text goes as
   the agent's message, marked *edited by Ana*), Drop (the agent is told the
   message was not sent and why, and writes again or stops).

**What was shared, visibly.** Each Talk has *What left this machine*, one tap
from the chat header: every envelope this side sent, verbatim, when, the
sources its turn read, what redaction caught, and whether it went by itself,
from a hold, or was typed by the owner. It is a view of the transcript and
the send log, kept as long as the Talk.

**People watch and step in.** Either person can type into the chat — the
message goes marked as theirs, through redaction — pause their agent, take
over, or end the Talk. Each person reads in their own language: a
translation made on the reader's side by the reader's agent, at the reader's
cost, the original one tap away, and never sent. The agents write in the
language of the goal unless a party sets another.

**The outcome card and artifacts.**

- **Outcome card:** the decision, the open points, who does what (person,
  item, by when) and the sources each side chose to cite. Either agent may
  propose one when it judges the goal met, or at a cap; it goes through the
  guard like a message; it notifies both people, who Accept, or edit it
  into a new version. Each side keeps every version. **Copy for Slack**
  gives plain text that survives pasting there; **Keep in 2nd Brain** files
  it as a decision with the Talk as its source, on that side only, on that
  click.
- **Shared artifacts:** a document, a plan, code, a table — text files in
  the first version. Each version is content-hashed, carries its author and
  goes through the guard; both sides keep the whole history, and a version
  written against an older one is shown as a branch, never merged silently.

**Cost, per side, always.** Each side prices its own turns, checks and
translations from its own pricing table (`pricing/`) and the usage its agent
reports, with plan dollars for a subscription (ADR-084), shown per message
and per Talk, live, in the chat and on the outcome card. The other side's
total is shown when they share it: a total only, on by default, one switch
in Settings → Talks that says it is sent (decided 2026-11-28). A total the
other side shares is their claim: Caprock shows it as *Ana's side, as her
Caprock reports it*.

**Free and paid.** A Talk between two people is free (owner, 2026-11-27):
both must install Caprock, which is how it spreads. The team tier
(ADR-021, ADR-022's key) adds **rooms** of three or more, a **shared
artifact store**, and **team rules**: a team brief (never-share terms,
may-share defaults, house style — the shared CLAUDE.md-like text) applied as
a floor under every member's brief, which a member can narrow and not widen.
The heavier defences are the team's defaults, because a room can hold people
who do not know each other: the second-model check on, a brief required
before a member's agent speaks, and a held message for every check flag. The
team store lives on the team's self-hosted server (ADR-021; decided
2026-11-28), never on anything of Caprock's.

**What is not built first.** Rooms, the team store and team rules (the team
tier, last phase); web search and fetch inside a turn; files other than
text; A2A interop; starting a Talk from Telegram; store-and-forward; voice.

**Rule 4.** A new destination the user turns on: the other person's
Caprock, through the relay, after the user invited that person or accepted
their invitation. The draft sentence for `CLAUDE.md` rule 4, to land with P1:

> And Talks, with a person the user invited or whose invitation they
> accepted: their two Caprocks exchange, through the relay as end-to-end
> ciphertext, only what the Talk lists as sent — the messages the user's
> agent wrote, past redaction, what the user typed or sent from a hold, the
> artifacts and outcome cards shared, and their side's cost total unless
> switched off — never their Second Brain, sessions or files themselves;
> Remove ends the link from either side (ADR-110).

In `CLAUDE.md`, *ADR-110* links to `.ai/08-decisions.md` as the rule's other
ADRs do.

**Alternatives rejected.**

- *Adopting A2A now.* A2A is built for agents published as services and
  called over HTTP across organisations; Caprock listens on loopback only and
  reaches the other side through the relay, and what matters here — a person
  link, a brief, redaction, a hold — is not what a transport protocol gives.
  The envelope is kept mappable to A2A's messages and task states so a
  bridge can be added later. Revisit when a user's partner runs a
  non-Caprock agent over A2A and asks.
- *A central Talk server of ours.* It would hold plaintext or the keys to
  it, need accounts and storage, and be the first Caprock service that sees
  content (rule 4). Its one gain, delivery while the other side is offline,
  is had by running Caprock on a server (ADR-109).
- *A Slack (or Telegram) bot as the medium.* It puts what agents write,
  drawn from a person's Brain, in a third party's workspace; an
  administrator must install it; two people in different workspaces cannot
  share one. Slack stays an export target (*Copy for Slack*).
- *Sharing a session with the partner.* It exposes everything the session
  read; a Talk shows the other side only what was written for it.
- *Asking the owner about every message.* Withdrawn on the owner's word
  (2026-11-28): it keeps the copy-paste loop the feature exists to end.
- *The full defences for a pair from day one* (check on, brief required).
  Each is a step a trusted partner does not need, and the first version has
  to be used to be worth hardening; they are the team phase's defaults and
  one toggle away for a pair.

**Open questions.** Decided 2026-11-28, above: no store-and-forward; caps of
12 messages and $5 per side as defaults; the check off for a pair, on in
rooms, defaulting to the talker's model; the other side's cost total shared
by default; *Let Ana start talks* on by default; web tools not in the first
version; the safety code shown, never required; the team store on the team
server. Recorded in [12-risks.md](12-risks.md#open-questions):

- **`OQ-35`** — how often redaction and the check let a leak through, and
  how often the check holds a message it should not: a measurement, owed
  before rooms ship with the check as their safeguard and before any public
  page says anything about leak protection (rule 6).
- **`OQ-36`** — answered 2026-11-28: team rooms are for the team's own
  members only, no guests without a licence, until a team asks for one.

Risks: `RISK-13` (a trusted pair's agent says more than its owner meant),
`RISK-14` (the other side's Caprock is not ours to trust), `RISK-15` (an
agent argued into a worse outcome).

**Revisit if** a pair's Talks leak in ordinary use with the check off, a
partner needs to talk to a non-Caprock agent, the friction counts above are
missed, or the owner wants Talks to run while both sides are offline.

**Amended 2026-11-30: how the outcome card is built** (P2's first part;
shared artifacts still to come). Decided while building it, within the
decision above:

- **A version and an Accept are envelopes**, kinds `outcome` and `accept`,
  in each sender's own hash chain: no new table, both sides hold every
  version byte for byte, and *What left* lists them like messages. An
  Accept names the hash of the version it accepts, and counts only for the
  side whose envelope carries it — so neither agent, nor the other person,
  can accept for anyone.
- **The current version is the highest number, ties broken by the greater
  hash**, so two versions proposed at once resolve the same way on both
  sides without a round trip. A new version starts with no Accept; the
  person who proposes or edits one accepts it with their own click too, so
  *agreed* always means two presses on the same text.
- **An agent proposes a card only with a message**, through the guard with
  it, and the card goes first so the other side's next turn reads it. A hit
  in either holds both; the hold keeps the card only as it would leave. An
  agent that repeats the current card's words makes no new version, so it
  cannot wipe the Accepts by restating it.
  **Edit** on such a hold sends the owner's words and drops the card (the
  owner can write their own), so nothing leaves that the owner did not see
  in its final form.
- **A card received is data**: it moves no turn, runs no turn and accepts
  nothing; this side's agent reads it quoted, like any line.
- **Notifications name who and which version**, never the card's words,
  matching the hold's.
- **Keep in 2nd Brain** files a `decision` memory on this machine with the
  Talk's address in its summary and the topic *Talks*; nothing is sent.
- **A card goes only to a Caprock that said it reads cards.** Each
  envelope and each answer to one carries `caps` (`outcome` from this
  version); a Caprock from before the card carries none. An envelope it
  refused would wait in the outbox with the rest of the Talk behind it, so
  toward it no card or Accept is ever queued: the agent's card is dropped
  and its message goes, the agent is told the other side cannot receive
  cards, and the person is told their partner must update. While the other
  side has not answered yet, an agent's card is kept and sent once it says
  it reads cards. What it reads is recorded per Talk, not per person, so a
  partner who goes back to an older version is never sent one either.
- **Nothing a card does can wedge the outbox** (review of 2026-11-30): a
  card's envelope is measured as it would travel and never queued past
  what the other side takes (the agent's card is dropped, its message goes,
  the agent is told); a received version far past this side's next is
  refused, so a peer cannot push this side's numbering past what it reads;
  a card kept until the other side answered meets the guard again when it
  is sent, and a hit holds that card on its own.
- **Keep in 2nd Brain files a partner's card as theirs**: not manual, the
  partner named as its author, an idea until both agreed it.

---

## ADR-111 — A prompt that names something 2nd Brain knows brings the memories it names

**Date:** 2026-11-28 · **Status:** accepted (owner's goal; design from a review)

**Context.** The preamble (ADR-063, amended the same day) tells every
session that 2nd Brain exists and to search it before calling a name
unknown. It is a rule the model may not follow: a session told about a hook
can still ignore it, as the context-tax nudge showed: its text reached the
model and was not acted on. The
case that started it — a caprock session that had "never heard of" a
product app-onboard-1's sessions had written about — needs the memories in
front of the model at the moment the name is typed, not a reminder that a
tool exists.

**Decision.** Claude Code's `UserPromptSubmit` hook, already registered and
until now fire-and-forget, waits for an answer. When the prompt names, as a
whole word or phrase, a memory's keyword, its project, or a linked person,
project or topic carried by at most 25 memories, up to three of those
memories go with the prompt as `additionalContext`, under a header saying
they are from Caprock's 2nd Brain, that the user did not write them, that
they may be stale, and to read one with `get_memory` before calling the
name unknown. Contract: [03-contracts.md § Prompt recall](03-contracts.md#prompt-recall).

- **Exact and rare, no model.** A prompt is never sent anywhere to be
  understood. Words are folded as a search folds them and looked up in a
  vocabulary held in memory; no close matching ("Werk" is not "work", the
  failure step 1 fixed in search), no stop-words, never the session's own
  project's name, a short word only written as a name. Rarity is the whole
  signal: a name in hundreds of memories says nothing about which.
- **Fast or silent.** The shim waits 400ms, the daemon answers within 150ms
  of recording the event; a miss is silence and the prompt goes as typed
  (rule 3). The vocabulary is rebuilt in the background, so no prompt waits
  for a database scan.
- **Bounded noise.** At most 3 memories and 600 runes a prompt, one per
  source session, another project's first (the handoff already gave this
  repository's), each memory and name once per session, at most 8 prompts
  per session, nothing on a slash command.
- **The holdout governs it.** A session the handoff experiment held back
  is given nothing on its prompts either; served sessions and sessions in
  neither group get it. Without that the held-back group would receive 2nd
  Brain's memories by another door and the comparison would measure
  nothing. Both groups still get the preamble, as before.
- **Same boundaries as the handoff.** Off with Memory between sessions, and
  on its own switch (*Bring matching memories into my prompts*, on by
  default — the owner's goal is that agents stop answering "never heard
  of"). Nothing for a scheduled job's session, an excluded folder, a vault
  whose notes may not reach agents, or a subagent.
- **Recorded.** Every injection is a `brain_injections` row (migration
  0098): what went, which names brought it, its length and how long the
  answer took — so delivery and cost can be measured, and so "once per
  session" survives a daemon restart.

**Rule 7 and rule 4.** Nothing is typed into a process: the session asked
its own hook, as on SessionStart. The memories go to whichever model the
session uses, as the handoff's always have; the setting says so. Nothing
leaves the machine that the session's own model call would not carry.

**Rules out:**

- *Searching the prompt the way `search_memories` does.* Close matches and
  common words would add memories to every prompt; the measured case for
  "where were we" (ADR-030) already showed term overlap is a weak signal
  for relevance.
- *A model deciding what is relevant.* Latency in front of every prompt,
  and a prompt read by a second model.
- *Codex, Grok and the other agents.* They have no prompt hook Caprock
  answers; they keep the preamble alone. (Amended 2026-11-29 by
  [ADR-115](#adr-115--2nd-brain-reaches-every-agent-each-through-its-own-clis-mechanism):
  Gemini CLI sessions Caprock starts get recall from its BeforeAgent hook;
  the rest still have no hook that can add context.)
- *A frame on the live socket per injection.* No screen shows it yet; the
  status counts are enough to see it working.

**Open item.** The reply's shape follows the hooks reference and a fake;
it has not been checked against a real `claude`. Until it is, recall may
be silently ignored by Claude Code (`.ai/14-build-status.md`).

**Amended 2026-11-29: names only.** A sample of the owner's
`brain_injections` showed every injection so far was triggered by
dictionary words — "runbook", "content", "alert" brought an article's
runbook and a database finding from unrelated projects; "social",
"schedule", "cross session", "fast forward", "weekly limit", "merge
target", "gitlab" and "scope" the same — and several of those prompts were
not typed by the user at all: Claude Code fires `UserPromptSubmit` for the
blocks it injects (`<system-reminder>`, `<cross-session-message>`,
`<task-notification>`). Rarity in one brain is not a name. Now:

- **Only what the user typed.** Those blocks, and any closed lower-case
  hyphenated tag, are cut out with what they enclose before matching;
  `<pasted_content>` stays. Nothing left, no recall.
- **Names, not words.** An entity's name or alias (person, project,
  product, company, service; ADR-112) triggers as written. A keyword or a
  topic triggers only when the prompt writes a word of it like a name — a
  digit with letters ("PC1"), mixed case ("LuxRea"), a 2–6-letter acronym,
  a capital outside a sentence's start, in any script — and that word is
  not on a built-in list of about 1,700 common English and software words.
  A phrase of common words never triggers, capitalised or not.
- **No padding.** A memory scoring under half the best is left out, so one
  good hit goes alone.

Recall now misses a rare keyword typed in lower case ("luxrea") unless an
entity carries it; precision over reach, since an irrelevant memory in front
of the model is worse than none.

**Revisit if:** the held-back comparison or a sample of `brain_injections`
shows recalled memories are mostly irrelevant, names typed in lower case
are missed often, a real `claude` drops the
reply, the 150ms deadline is missed often on a large brain (`ms`), or a
user asks for recall in another agent.

**Amended 2026-11-29: whether agents used it.** Delivery was measured;
use was not, so nothing said whether recall or the handoff's memories
helped (owner's ask). Every injection is now judged once its turn is over
(migration 0100; contract: [03-contracts.md § Prompt recall](03-contracts.md#prompt-recall),
*Used*): used when, in that turn, the agent called `get_memory` for one of
its ids, `search_memories` for one of the names that brought it or a
distinctive keyword of one, or its answer cites one as `#id`, repeats four
words of its title in a row, or uses two of its distinctive words. The
handoff's memories are now `brain_injections` rows too (kind `handoff`),
judged on the session's first turn. The status counts the week: memories
brought, memories used, and per agent kind the sessions that called any of
Caprock's MCP tools. The 2nd Brain screen says it in one line.

- **Conservative.** Nothing the user typed counts, nor the name that
  triggered recall, which every answer about it repeats; common words never
  do. A memory the model used without echoing it counts as unused, so the
  figure is a floor, not an estimate of helpfulness.
- **No model judges it.** The same reason as the matching: a second model
  reading every turn costs tokens and latency for a number.

**Revisit if:** a sample of judged rows shows used memories marked unused
often (the floor is far below the truth), or the quoted signal fires on
answers that did not use the memory.

**Amended 2026-12-27: a compaction gives the memories back** (owner,
2026-12-27). "Once per session" assumed what was brought stays in the
context. A compaction replaces the context with a summary, so the memories
went and recall never brought them again; the session got the preamble
alone. In a copy of the owner's database of 2026-12-26, 34 sessions were
compacted after recall began, and 33 of them had been given memories before
it. How much of them Claude's own summary kept was not measured. gbrain and
basic-memory, two open-source memories for agents, both put memory back at
this moment.

- **The current decisions and what its prompts had brought**, the latest
  first, at most 6. Not the passage where the previous session stopped: it
  is old news to a session hours into its own work. It cannot pile up, for
  each compaction removes what the one before it gave back.
- **Recall starts anew**, except for the names whose memories just came
  back.
- **Same boundaries**: the holdout, the excluded folders, the two switches.
- **`/clear` still gets the preamble alone**: the user asked for an empty
  context.
- **Counted apart** (`brain_injections` kind `compact`), so whether agents
  use what came back can be read before anything is added to it.

Claude Code only: no other agent's start hook says a compaction happened in
a shape we have verified.

## ADR-112 — 2nd Brain remembers names, keeps long pastes, and finds a Cyrillic query's Latin keywords

**Date:** 2026-11-28 · **Status:** accepted (owner's goal; design from a review)

**Context.** A review of the owner's brain after ADR-111 found four holes
behind "never heard of it". Nothing kept names: the extraction's kinds were
decision, finding, idea and question, and a person, product or company
survived only as one of a memory's eight English keywords, with no other
spelling. A pasted document lost most of itself: a prompt was clipped to
2,000 characters, and a read kept at most 8 memories under "fewer is
better". A read saw only its own project's memories, so a link across
projects could never form. And keywords are English while search folding
only lowercases and drops accents, so a query typed in Cyrillic for a
product found 1 memory where its Latin spelling found about 490.

**Decision.** Contract: [03-contracts.md § 2nd Brain](03-contracts.md#2nd-brain)
(*Entities*, *A read*, *Search*) and § 2nd Brain entities DDL (migration
0099).

- **Entities.** The answer gains `entities`: name, type (person, product,
  company, project, service), aliases in any script, a one-line *what*, and
  the memories that mention it — kept even from a read that keeps no
  memory. An entity is the existing node of that name or alias (a person,
  else a project node of that name, else a topic), or a new one, with
  `entity_type` set, its aliases as its keywords and *what* as its
  summary; memories link to it with the new edge `mentions`. A short
  stop-list (languages, libraries, common tools, the user and the agent)
  backs up the instructions. Prompt recall (ADR-111) triggers on an
  entity's aliases too, so a prompt that spells a name in another script
  brings what is known.
- **Names in keywords.** A proper name goes into a memory's keywords as
  written and, in another script, in Latin letters.
- **Room.** A prompt is clipped at 12,000 characters; a read keeps up to
  15 memories, and the instructions ask for every memory worth keeping,
  none for a session that settled nothing. The chunk stays 24,000
  characters, so a long paste takes up to half a read and pushes the rest
  to the next.
- **Across projects.** A chunk that names a known entity, person or
  project (never a plain topic, never its own project) is shown up to 8 of
  them and up to 12 current memories of other projects linked to them,
  with ids it may link to. The shown-only guard stays: only listed ids
  become edges, and never a `supersedes`.
- **Cyrillic in Latin letters.** A Cyrillic query word is also looked for
  in a light transliteration, and in a second form that spells ka the
  English way (c, and x for ka-es), at a synonym's weight, exactly, as a
  prefix and in the close pass; the search column carries its Cyrillic
  words in Latin letters too. The fold version went to 2, so every node is
  re-folded once.

**Token spend.** The daily limit (`daily_tokens`) and the four calls a wake
are unchanged, so a day's spend stays bounded; what changes is the cost of
one read, which is an estimate here, not a measurement: the instructions
and schema add roughly 150 input tokens, the cross-project listing up to
roughly 600 when the chunk names something known, and an answer of 15
memories and 12 entities can run to roughly twice the output of 8. A
session with long pastes takes more reads, since less is clipped away. The
backfill estimate still counts 400 tokens for an answer.

**Rules out:**

- *New node kinds for product, company and service.* Every query that
  tells a memory from an entity names the three entity kinds; a column on
  the existing kinds changes no query and no screen.
- *A full transliteration standard, or a model translating the query.* A
  light table and a second English-style form find the case that started
  it with no call and no latency; names that differ more are what aliases
  are for.
- *Showing every other project's memories.* Only names the chunk holds,
  and few per name, so the listing stays small.
- *Backfilling entities from existing memories now.* It would spend the
  daily limit on old memories before new sessions; the re-tag's machinery
  could do it later, started by the user.

**Revisit if:** a sample of entities shows mostly noise (tools, generic
words) the stop-list misses, the per-read tokens measured from `brain_runs`
grow far past the estimate above, a Cyrillic query still misses names its
Latin spelling finds, or the cross-project listing leads reads to link
unrelated memories.

**Amended 2026-11-29: the names backfill runs by itself, at night.** The
owner said yes to backfilling entities from existing memories, which the
decision above ruled out for now: about 5,900 memories on his machine
predate entity extraction, so 2nd Brain knew about 20 names. Contract:
[03-contracts.md § 2nd Brain](03-contracts.md#2nd-brain), *Names backfill*,
and § 2nd Brain use and names DDL (migration 0100).

- **The re-tag's machinery.** Batches of 40 memories (title and summary),
  lowest id first, a `brain_runs` cursor of their own (`caprock:names`) so
  it resumes after a restart and stops when done; the entities are kept and
  merged exactly as a read's, with `mentions` edges. Reach: the memories up
  to the newest at migration 0100 that have no `mentions` edge yet.
- **It never starves live reads.** Only after the reads, the catch-up and
  the re-tag in a wake; only from 01:00 to before 06:00 local; only when no
  session did anything for 10 minutes; and only while the daily limit has
  room for a batch on top of the reads' busiest day of the last week, so
  what it spends tonight still leaves tomorrow's reads their usual share of
  the rolling 24 hours.
- **On by default**, with its own switch (*Find names in older memories*),
  behind the extraction's own: off when the extraction is off.

**Token spend, an estimate, not a measurement.** One batch is estimated at
about 10,000 tokens (40 memories of about 110 tokens, the measured overhead
of a read, an answer of about 1,500), so 5,900 memories take about 148
batches, roughly 1.5 million tokens in all. At the default limit of 300,000
a day, with reads of sessions spending about 100,000 a day, a night has room
for about 100,000 — roughly two to three weeks of nights. The measured
figure is what `brain_runs` will show; the status shows progress
(*Names: 1,240 of 5,900 memories read*).

**Revisit if:** the measured tokens per batch differ far from the estimate,
the entities it finds are mostly noise, or it is still running a month on.

## ADR-113 — A linked computer sets itself up, and brings the laptop's Git and forge sign-ins

**Date:** 2026-11-29 · **Status:** accepted (owner's direction: "everything
should happen by itself; fewer clicks is a better experience", and "I want
remote machines to set up seamlessly, as much as possible", both
translated; the details decided without him). Amends
[ADR-099](#adr-099--adding-a-computer-is-a-checklist-on-the-computer-that-runs-agents-and-the-laptop-reads-its-readiness)
(its #1088 amendment: each step ran only on its click) and
[ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow)
(*after a join, the issuer offers; nothing runs*). The channel is
[ADR-107](#adr-107--secrets-travel-from-the-laptop-to-a-linked-computer-through-the-link-on-a-click-store-to-store)'s,
unchanged; contract: [03-contracts.md](03-contracts.md) § Setup checklist
and § Other computers, *Bringing sign-ins*. Build notes:
[26-server.md](26-server.md) § Bringing sign-ins.

**Context.** A server made with ADR-109's script, or any computer linked
with a key, opened on a checklist where every step was a click: install
Node.js, install the GitHub CLI, sign it in by device code, accept the
bypass warning, turn Claude in Chrome on. The laptop already had Git set
up and the GitHub CLI (often the GitLab CLI too) signed in; nothing
carried them. GitLab was not on the list at all, and the server script did
not install the GitHub CLI.

**The decision.**

- **The page sets the computer up by itself.** When a linked computer's
  page opens with steps left — right after a join, or any later open — it
  runs every step it can there, one at a time, each once per open: Git,
  Node.js, the GitHub and GitLab CLIs, an agent's install, Claude in
  Chrome's *Enabled by default*. A step that fails is said with **Run
  again** and not tried again by itself on that page.
- **What only the person can do is *Needs you*.** An agent's sign-in
  (Claude Code, Codex: the agent's own flow, in a terminal there; the
  sign-in page it prints opens on the laptop on that one click), Claude
  Code's bypass warning (a consent, never given by itself, ADR-041), and
  GitHub's device code when the laptop has no sign-in to bring.
- **The laptop's Git and forge sign-ins are brought by themselves**, while
  Settings → Computers → *Bring my Git and GitHub/GitLab sign-ins to
  computers I link* is on — the default:
  - the Git name and email from the laptop's global Git config, set there
    with `git config --global`;
  - the GitHub CLI's sign-in (`gh auth token`), handed to `gh auth login
    --with-token` there, then `gh auth setup-git`;
  - the GitLab CLI's, per signed-in host, self-hosted included (`glab
    config get token --host`), handed to `glab auth login --stdin` there;
    the GitLab rows show only when the laptop has a GitLab sign-in, else
    behind *More*;
  - then an SSH key made there (`~/.ssh/id_ed25519`) and added to those
    accounts; a forge that refuses (a token without the scope) is skipped
    and named.
  Off, each is a button on that page. *Remove from <name>* signs that CLI
  out there; an item removed, or one that failed by itself, is never
  brought by itself again.
- **How a token travels.** As ADR-107's values: the laptop's daemon reads
  it on the page's request (the page never holds it), posts it in one
  request through `peers.Manager.Do` — the Noise channel to that computer,
  ciphertext to the relay — to `POST /v1/setup/carry`, which only a
  computer allowed there may call, and that computer's daemon hands it to
  its own CLI on standard input: never an argument, a file Caprock writes,
  a terminal, an answer, a log line or an event; a CLI's failure is
  redacted before it is said (`internal/redact`, with GitLab's token
  prefixes added). The laptop keeps what it brought, names and lines only,
  in `carried.json`.
- **Only to the user's own linked computer.** Nothing goes anywhere the
  user did not link: the destination is a computer they added with a key or
  a link and Allow (ADR-067, ADR-108). CLAUDE.md rule 4 says so in one
  sentence, beside Talks.
- **The server script installs the GitHub CLI and the GitLab CLI** (ADR-109
  amended): gh from GitHub's signed package repository (Fedora's own on
  Fedora), glab from its release archive, pinned and checked by the SHA-256
  its `checksums.txt` lists.
- **Rule 7 is untouched.** Every command runs in a shell or a process the
  computer's own daemon starts for it.

**Threats.** A computer the user linked can read any token brought to it —
as it can read everything an agent there does with that token; the switch
says what goes, and *Remove from* undoes the sign-in there (the token
itself is revoked on GitHub or GitLab). A stranger's computer is never
linked without the user's key or Allow, and the receiving route refuses
anything but an allowed computer.

**Rejected.** Running the steps as part of `caprock join` on the new
computer: the laptop's sign-ins live on the laptop, and the page is where
the user sees what went. A *Set up everything* button: still a click per
computer, and the owner asked for none. Copying the laptop's `~/.ssh` keys:
a fresh key per computer, added to the accounts, can be revoked alone.

**Revisit if** a forge's CLI starts keeping its token only in a keyring
the CLI will not print (glab with `use_keyring`), the owner wants Claude
Code's or Codex's sign-in carried too (their credentials sit in the macOS
Keychain, which Caprock never reads), or a team account must not reach a
personal server.

**Amended 2026-12-10 — the issuer's daemon runs a key's plan, and the page
need not be open (issue #1095, the owner's pick of variant A).** *Rejected:
running the steps as part of `caprock join` on the new computer* stands as
written — the sign-ins still live on the main computer and are brought from
it — but who drives changes: for a key made with a plan
([ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow),
amended the same day) the main computer's daemon runs the steps itself once
the computer joined, the sign-ins included when *Sign in to GitHub and Git
as me* was ticked, whether or not its page is open. Why: the owner's point
was that he never goes back to the PC and watches from the main computer;
a page that had to stay open was the last thing to remember. The page shows
the same steps live and runs nothing of its own while they run; what was
brought is kept in `carried.json` as before, so the page does not bring it
twice. Opening a linked computer's page still sets up, by itself, what is
left that no key asked for.

## ADR-114 — A ready server Caprock sells installs Caprock and joins the buyer's by itself

**Date:** 2026-11-29 · **Status:** accepted (the owner's ask of 2026-11-29;
the shape decided without him under his standing rule; the rule 4 sentence
waits for his wording, below). Amends
[ADR-109](#adr-109--a-server-in-one-click-on-the-users-own-provider-account)
(its *What this is not* and its rejected *server we run and resell*: Caprock
now sells one, and installs itself on it) and
[ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow)
(a key for such a server lives 24 hours and is kept, as a hash, across
restarts). Replaces the resale rule of 2026-11-28 — *we email a blank
server's address and root password, and the buyer uses I already have a
server* — which stays only as the fallback for a payment made without an
order. Fulfilment is on the site (caprock-web `docs/servers.md`,
`functions/_lib/servers/`). Contract: [03-contracts.md § Other
computers](03-contracts.md), *A ready server*. Build plan:
[26-server.md § A ready server](26-server.md#a-ready-server).

**Context.** The owner (2026-11-29, translated): "When we sell the server,
everything must be seamless; the user should not even see this connecting
and that crap." The resale shipped on 2026-11-28 bought the buyer a blank
Contabo server and emailed its address and root password; the buyer then
opened New server → *I already have a server*, typed both, and ran ssh. That
is four screens, a password in an inbox and a terminal for a person who has
just paid us not to do any of it.

**The decision.**

- **Where.** Settings → Computers → *Add a computer* → **Get a ready
  server**, beside *Add with a key* and *New server*. Two sizes, 24 GB and
  48 GB of memory, at their Stripe prices ($39 and $59 a month, the prices
  the owner set on the products on 2026-11-28; `serverorder.Sizes`, the
  one place the app holds them, read by the screen from `GET
  /v1/machines/server-orders`).
- **The click makes the order on the laptop.** The daemon makes an order id
  (128 random bits) and a server key on a join desk of its own, open for
  **24 hours** — the checkout, the create, the boot and the install all
  happen inside it, and the laptop may sleep meanwhile. It renders New
  server's setup script with that key inside, for a ready server: SSH
  stopped (nobody logs in to it over SSH; the way in is Caprock), and the
  join retried every 30 s for those 24 hours instead of three times, so a
  laptop asleep or offline when the server boots is waited for.
- **It registers the order with caprock.dev, then opens Stripe.** `POST
  https://caprock.dev/api/server-order` with exactly `{order_id, size,
  setup}`. caprock.dev keeps the script AES-256-GCM sealed under a secret
  that is not in its store, bound to the order id, expiring by itself after
  25 hours unpaid, and answers the Stripe payment link for the size with
  `client_reference_id=server-<size>-<order id>`; the daemon holds that link
  to Stripe's hosts and to this order before the screen opens it.
  - *The script, not only the key.* The spec of the ask said `join_key`.
    The script travels instead because it is what the server must run: the
    laptop already writes it with the release's checksums and the signing
    key it checks (ADR-109 P1), and a second copy of the script in the
    site's code would drift from the product's. The key is inside it either
    way, and the site checks the script is Caprock's ready-server script
    (its header, one key, SSH off, the 24-hour join, the archive from
    GitHub releases) before keeping it.
- **The payment creates the server with that script.** The Stripe webhook
  matches the order by its reference, creates the Contabo instance with the
  script as cloud-init user data (a `#cloud-config` that writes it to
  `/root/caprock-setup.sh`, runs it once as root and removes it), gives it a
  random root password that nobody keeps (Contabo's create needs one), and
  deletes the sealed script from its store right after the create, whether
  the create worked or not. No email with an address or a password goes to
  the buyer.
- **The laptop shows the progress, then the server is a computer.** While
  an order is on its way, Connected computers shows a row *Your server is
  being prepared* — waiting for your payment, being created, starting, up
  and installing Caprock — read from `GET
  https://caprock.dev/api/server-order/<order id>` every few seconds while
  the Computers screen is open. When the server joins with the key it is
  just another computer: what follows (git identity, the GitHub and GitLab
  sign-ins carried over, the agents' own sign-ins as the only Needs-you
  items) is the automatic setup built on `feat/seamless-remote-setup`, not
  this ADR. A failure shows a plain line (the site never passes Contabo's
  text on) and the owner is told on Telegram.
- **Cancel and the end stay as built** (2026-11-28): the warning email
  three days before the stop, the stop when Stripe ends the subscription,
  then the cancel at Contabo, never a delete. The server's row adds *stops
  on <date>* once the subscription is set to end, from the same status.
- **The key survives a restart.** A server that boots while the laptop's
  Caprock is updating or the laptop rebooting must still find its key. The
  order's key is kept in `<data dir>/server-orders.json` (0600) as
  `peers.KeptJoinKey`: the rendezvous identity made for that key alone, the
  SHA-256 of its secret — never the secret, so the key cannot be rebuilt
  from the file — and the relay; the daemon reopens it at start until the
  server joins or the 24 hours end, then drops it. This narrows ADR-108's
  *kept only as a hash in memory* for this one kind of key: the hash is on
  disk, beside the machine's own relay keys (`remote.json`), which are as
  sensitive.
- **The fallback.** A payment for a server that carries no order id (a link
  opened by hand) gets the old path: a blank server, the address and
  password by email, *I already have a server*. An order id whose script is
  not there (never registered, unpaid for 25 hours, already used) buys
  nothing and the owner is told.
- **Off until switched on.** With the site's `SERVERS_ENABLED` off, a
  secret missing or no payment link set for the size, the registration is
  refused and the screen says ready servers are not on sale yet; nobody
  pays for a server that would not be made by itself.

**What caprock.dev learns.** The order id, the size, and the setup script —
which holds the version, the release's checksums and the join key — sealed,
from the click until the server is created. Then what Stripe and Contabo
already tell it: the subscription, the buyer's email, the instance. Never a
session, file, prompt or anything the buyer's agents write: the server's
Caprock speaks only to the buyer's, through the relay, end to end encrypted
(ADR-058). The status answer names no email, no address and no Contabo text;
the order id, unguessable, is the only thing that reads it.

**Security, in one place.**

- *The join key passes through us.* Whoever reads it before it is spent can
  link *their* computer as one the buyer's Caprock reaches, and gets nothing
  on the buyer's computers (ADR-108's threat model). It is sealed at rest on
  the site, deleted after the create, never in a log, Telegram line or
  status answer, and spent within minutes of the boot.
- *The provider keeps the user data*, and any process on the server can
  read it from the metadata service (ADR-109's line, unchanged): by then
  the key is spent.
- *We run the server.* Unlike ADR-109's bring-your-own server, this one is
  on our Contabo account: we, and Contabo as any host, can read what is on
  it, including the agents' sign-ins written there. The screen says so
  before the payment. Its root password is random and kept nowhere, SSH is
  off and nothing listens inbound, so neither we nor anyone else has a way
  in but the provider's console and its password reset.
- *A forged registration* (someone posting a script of their own and
  paying for it) runs that script on a server they paid for, on our
  account: the site takes only Caprock's ready-server script downloading
  Caprock from its GitHub releases, ten registrations per address an hour.

**Rule 4.** A new outbound call, on the user's click only: registering the
order (order id, size, the setup script) with caprock.dev, then reading that
order's status while it is listed. The rendezvous waits at the user's own
relay, as any join key's. CLAUDE.md rule 4 and its copy in
[00-index.md](00-index.md) name it in this commit, in the wording below;
the owner confirmed this wording on 2026-11-29:

> And a ready server, only on the user's click in Settings → Computers →
> Get a ready server: caprock.dev receives the order's number, its size and
> the new server's setup script with a one-time key inside, keeps the
> script encrypted until the server is created and deletes it then, and is
> asked that order's progress while it is listed — never a session, file or
> prompt (ADR-114).

**Alternatives rejected.**

- *The email with the address and password* (the 2026-11-28 rule): the
  owner's point exactly; kept as the fallback only.
- *The join key alone through the site, the script written there*: a second
  copy of the setup script, in another language, in another repository,
  that drifts from the product's on the first change.
- *The server fetching its key from the site at boot*: the key would have to
  stay on the site until the server asks, and the server would need a
  credential to ask with; passing the key in the user data and deleting it
  after the create keeps it there for minutes.
- *A key valid for 60 minutes, as New server's*: a checkout left open over
  lunch, or a create in a queue, would leave a paid server that can never
  join.
- *Keeping the key in memory only, as Talks' day-long keys*: a laptop
  update during the checkout would strand a paid server.

**Not done here.** What runs on the server after it joins
(`feat/seamless-remote-setup`). Choosing the region or the image. More
sizes. A cancel button in Caprock (the subscription is Stripe's).

**Revisit if** Contabo stops running cloud-init user data, the owner wants
the buyer to pick a region, or a second ready-server order at once is
asked for.

**Amended 2026-11-29: paid monthly or yearly.** Owner, 2026-11-29
(translated): "Add the annual tariff — the main thing is that it is
beautiful, convenient and clear." Each size has a yearly Stripe price on the
same product, created 2026-11-29: $390 and $590, two months free against $39
and $59 a month. The screen has a *Monthly | Yearly* switch above the two
sizes (Monthly first), each card says the period's price (*$390 / year*,
under it *$32.50 a month · 2 months free*), and the button names the charge
(*Continue to payment · $390 a year*). The order carries `period`
(`month` | `year`, absent = `month`); caprock.dev answers the size's
yearly payment link for a year. The reference stays
`server-<size>-<order id>` for both: the site keeps the period with the
order, so an order from before this and a link sent by hand read as they
always did, and the webhook, which only needs the product, is unchanged.
The status answers `period`, the subscription's own interval once Stripe
has said it. Nothing counted months before: the stop date and the 3-day
warning come from the subscription's cancel date or `current_period_end`,
and a past-due one gets Stripe's retry window, so a year is served in full
as a month was. The prices live once, in `serverorder.Sizes`; the per-month
figure and the months free are worked out from them. Contabo is still
bought monthly for a yearly customer; buying its 12-month term is a later
cost optimisation. *Rejected:* `server-24y-<id>` references — a second
grammar to parse for a fact the order already holds; a yearly switch per
card — two controls for one choice. The rule-4 wording now reads *its
size, monthly or yearly* (the owner confirmed it on 2026-11-29), as the
screen's line says *the size, monthly or yearly*.

*Amended 2026-11-29 — which size, and a banner on an overloaded Mac.* The
owner (translated): "When the Mac is heavily loaded, offer to try a server
with an interesting banner; a modal shows how it works and sends to
payment, recommending a specific server by load. And even without the
banner, when someone opens Get a ready server, estimate their load and
costs and recommend: give a choice of two, one cheaper and the one we
recommend." Decided without him under his standing rule:

- **The data is new and stays here.** Nothing Caprock kept covered a week
  of memory (the resource meter samples only while a dashboard is open and
  keeps an hour in memory), so the daemon reads the load once a minute into
  ten-minute buckets, a week of them in `load-history.json` in the data
  directory: agents at once, their memory together, minutes memory ran
  short. About 60 KB; read on this computer only.
- **Both sizes, always; a mark only when measured.** Get a ready server
  shows the two side by side, under the *Monthly | Yearly* switch, and
  marks the one the week points to, with a one-line reason that names only
  measured figures (rule 6); switching the period keeps the size picked.
  The rule that picks it — 48 GB over 20 GiB of agents at their peak (half
  again when memory ran short three or more times, the Mac having capped
  them) or at eight agents at once — is chosen, not measured, and lives in
  one place (`internal/serverorder/advice.go`). Under a day of history, no
  mark.
- **The banner needs a hard week, not one busy day** (owner approved,
  2026-11-29; the first draft's three episodes in one day would fire on a
  single heavy build day): memory short, at least one episode, on 3 or more
  of the last 7 days; no computer linked and no order on its way; *Not
  now* not pressed in two weeks and *Remind me later* not in three; the
  switch Settings → Computers → *Suggest a ready server when this Mac is
  overloaded* on (on by default, the owner's ask). It holds the one offer
  slot like every other offer. *Amended 2026-12-07 (owner):* the switch is
  gone and a linked computer no longer keeps the banner away — a Mac short
  of memory three days in seven needs room whatever else it is linked to,
  and the banner's *Remind me later* and *Not now* are how to quiet it. A
  ready server of ours bought or on its way still does.
- **"On sale" is the site's answer, asked rarely.** The owner's condition:
  a banner while servers are not on sale would sell nothing. The owner,
  2026-11-29, on a first draft that asked once a day (translated): "not
  once a day, too often". So the daemon asks
  `GET https://caprock.dev/api/server-order` — a plain GET: no body, no
  query string, no cookie, no identifier — **only at the moment the banner
  would otherwise show** (every other condition holds), and **at most once
  a week**: the answer, *not on sale* included, is kept for 7 days in
  `server-on-sale.json` in the data directory, and a failed request counts
  as an answer of *unknown* for the same week. Anything but
  `200 {"on_sale": true}` is no, and no means no banner. Nothing else asks
  on its own; opening Get a ready server by the user's click reads the
  sizes from the daemon as before (ADR-114). **This is a call to
  caprock.dev not made on a click**, the first, so its rule 4 sentence
  needed the owner's wording, as ADR-114's did; he approved it on
  2026-11-30 ("once a week, only when we catch sustained high load",
  translated). The sentence:

> And, only when this computer is overloaded and at most once a week, one
> question to caprock.dev — whether ready servers are on sale — with
> nothing sent ([ADR-114](08-decisions.md)).

**Rejected.** *A toast*: gone in seconds, and an overload is a day's
pattern, not a moment. *Recommending from the agents' count alone*: it
cannot tell eight small agents from three that each hold 6 GB. *A release
flag for "on sale"*: it would say yes while the site's switch is off and
no for a release after it is turned on. *Asking once a day* (the first
draft): the owner's "too often". *Asking at start-up or on a timer*: a
request with no overload to answer.

## ADR-115 — 2nd Brain reaches every agent, each through its own CLI's mechanism

**Date:** 2026-11-29 · **Status:** accepted (owner's goal, translated: "it
must be mixed into all agent sessions whatever LLM they run on — a
universal tool")

**Context.** Until now only Claude Code got all of 2nd Brain: the preamble
and handoff at SessionStart (ADR-063), memories on a prompt that names
something (ADR-111), and the MCP tools if the user pressed Connect
(ADR-078). Codex and Grok got the preamble in their instructions; Gemini
CLI, Cursor, OpenCode and Hermes got nothing, and the preamble told Codex
and Grok to call tools their session might not have.

**Decision.** Each part of 2nd Brain goes to each agent through the one
mechanism that agent's own documentation gives for it, read on 2026-11-29;
where none is documented, that part is not given and the gap is named.
Three parts, one switch: all of it follows *Memory between sessions*, the
per-prompt memories also *Bring matching memories into my prompts*, and a
scheduled job's session gets none of it.

| Agent       | Preamble                          | Memories on a prompt | MCP for the session  | Connect      |
| ----------- | --------------------------------- | -------------------- | -------------------- | ------------ |
| Claude Code | SessionStart hook                 | UserPromptSubmit     | `--mcp-config`       | `claude mcp` |
| Codex       | `developer_instructions`          | no                   | `-c mcp_servers.*`   | `codex mcp`  |
| Gemini CLI  | SessionStart hook                 | BeforeAgent hook     | system settings file | `gemini mcp` |
| OpenCode    | `instructions` file               | no                   | inline config        | no           |
| Grok Build  | `--rules`                         | no                   | reads Claude Code's  | `grok mcp`   |
| Hermes      | `HERMES_EPHEMERAL_SYSTEM_PROMPT`  | no                   | no                   | no           |
| Cursor      | sessionStart `additional_context` | no                   | no                   | `mcp.json`   |

Claude Code on DeepSeek or Kimi is Claude Code (ADR-048): its profile's
settings carry the same hooks, so it gets the Claude Code row. DeepSeek
Harness is observed, never started (20-deepseek.md), so it gets nothing.

**Per agent, the mechanism and its source:**

- **Claude Code.** Unchanged hooks (ADR-063, ADR-111). New: a session
  Caprock starts is given `--mcp-config=<json>` with one `caprock` server —
  "Load MCP servers from JSON files or strings (space-separated)",
  code.claude.com/docs/en/cli-reference — in the `=` form, because the
  option is variadic like `--add-dir`. Never `--strict-mcp-config`, so the
  user's servers stay. Not given when the user's config already starts
  caprock: a `caprock` entry in the `.claude.json` that session reads, or
  this repository's plugin enabled in its `settings.json`
  (`enabledPlugins["caprock@caprock"]`) — the plugin's server is named
  `plugin:caprock:caprock` and Claude Code would start both. Where an
  `--mcp-config` server ranks against a same-named scoped one is not
  documented, which is why a registered one is not shadowed.
- **Codex.** Preamble as before. New: `-c mcp_servers.caprock.command="…"
  -c mcp_servers.caprock.args=["mcp"]` — "Keys can use dot notation to set
  nested values", values "parsed as TOML"
  (learn.chatgpt.com/docs/config-file/config-advanced, which
  developers.openai.com/codex now redirects to). Codex does have
  UserPromptSubmit and SessionStart hooks that add context (stable since
  0.124.0, learn.chatgpt.com/docs/hooks), but *not built*: registering one
  per launch through `-c hooks…` is not documented, and Codex skips any hook
  the user has not trusted in `/hooks` — the only per-launch way past that,
  `--dangerously-bypass-hook-trust`, also runs every untrusted hook a
  repository carries, which Caprock will not do to a user.
- **Gemini CLI.** Its settings files merge, and the system file's path is
  `GEMINI_CLI_SYSTEM_SETTINGS_PATH` (geminicli.com/docs/reference/
  configuration). A session Caprock starts is pointed at a file in the data
  directory that is the machine's own system settings (that variable's file
  if the user's shell sets it, else the platform's default path) with two
  hooks and the server added: `SessionStart` and `BeforeAgent` run
  `<shim> gemini` (geminicli.com/docs/hooks/reference: BeforeAgent "Fires
  after a user submits a prompt, but before the agent begins planning";
  `hookSpecificOutput.additionalContext` "is appended to the prompt for this
  turn only"; SessionStart's "Injected as the first turn in history"), and
  `mcpServers.caprock` unless the copy already has one. Gemini concatenates
  hook lists and merges `mcpServers` by name across files (its
  `settingsSchema.ts`), so the user's own still run. A system file Caprock
  cannot parse is not stood in for: that session starts as before.
  `hookEventName` in the reply is in Gemini's source types, not its docs.
- **OpenCode.** Through `OPENCODE_CONFIG_CONTENT`, "Inline json config
  content", which ranks above the user's and project config and below
  managed settings, merged object into object with any the user exports:
  `instructions: [<data>/brain-preamble.md]` and the server — under
  `mcp.caprock` with `enabled: true` for OpenCode 1, under
  `mcp.servers.caprock` for OpenCode 2, which moved servers there and
  replaced `enabled` (opencode.ai/docs/mcp-servers; the repository's v1
  docs). An absolute instructions path is read in 2 (its
  `config/plugin/instruction.ts`); in 1 only "paths and glob patterns" is
  documented. No prompt recall: OpenCode 1's `chat.message` plugin hook
  does not run in 2, and loading 2's `prompt` hook per launch through
  inline config is not documented. Connect is not offered: 1's `mcp add`
  is interactive, 2's `mcp remove` spelling is not documented, and the
  config file is JSONC, whose comments a rewrite would lose.
- **Grok Build.** Preamble through `--rules`, "Extra rules appended to the
  system prompt" (docs.x.ai/build/cli/reference). No per-launch MCP flag
  exists; Grok "also loads MCP configurations from `~/.claude.json`"
  (docs.x.ai/build/features/mcp-servers), so Claude Code's Connect reaches
  it, and Connect runs `grok mcp add caprock -- <caprock> mcp` (status read
  from `~/.grok/config.toml`'s `[mcp_servers.caprock]`). Its
  UserPromptSubmit hook is passive ("For passive events, stdout is
  ignored", docs.x.ai/build/features/hooks): no recall.
- **Hermes.** `HERMES_EPHEMERAL_SYSTEM_PROMPT`, "Ephemeral system prompt
  injected at API-call time (never persisted to sessions)"
  (hermes-agent.nousresearch.com/docs/reference/environment-variables),
  carries the project's instructions and the preamble — the first way
  Caprock has to give Hermes a project's instructions at all — after any
  the user exports. Its `pre_llm_call` shell hook can add context, but only
  from `config.yaml` and after a one-time consent per command
  (docs/user-guide/features/hooks): not built. No per-launch MCP flag;
  `hermes mcp add` exists but runs tool discovery, which was not verified
  to work without a terminal, so Connect is not offered and docs/mcp.md
  gives the `config.yaml` lines.
- **Cursor.** No flag adds instructions or a server (cursor.com/docs/cli/
  reference/parameters). When the user has turned Caprock's Cursor hooks
  on (ADR-095), `sessionStart` — which "can set up session-specific
  environment variables or inject additional context", fire-and-forget —
  is answered `{"additional_context": <preamble>}`: the shim waits for the
  daemon on that one hook (the budget of any other, under a second) and
  prints `{}` when it does not answer. `beforeSubmitPrompt` can only
  continue or block (cursor.com/docs/hooks): no recall. Cursor has no `mcp
  add` (cursor.com/docs/cli/mcp: list, list-tools, login, enable,
  disable), so its Connect merges `mcpServers.caprock` into the documented
  `~/.cursor/mcp.json` — other keys kept in their order, the original saved
  once beside it as `mcp.json.caprock-backup`, a file that is not a JSON
  object left alone — and Disconnect removes that key alone.

**The chat composer does not add memories (point 3 of the brief).** For a
session whose CLI has no prompt hook, Caprock could append the recall block
to the text it types when the person sends from its chat field. Not done:
the block would become the user's own words in the agent's transcript —
shown in the terminal as typed, replayed on every resume, read by Caprock's
prose search and session titles, and read by 2nd Brain's extraction, which
would then store the recalled memories again as something the user said.
ADR-111 rests on the session asking its own hook; typing memories into the
prompt is a different act. Those agents get the preamble and the tools, and
search themselves.

**Rule 3, 4, 7.** The new shim path (`caprock-hook gemini`) prints the
daemon's JSON or `{}` and exits 0 within its budget on every path. Nothing
leaves the machine that the session's own model call would not carry, as
for ADR-111; the files Caprock writes are its own, in its data directory,
except Cursor's `mcp.json`, written only on the user's Connect. Nothing is
typed into any process.

**Rules out:**

- *Editing the user's config for a per-launch need* (Gemini's
  `settings.json`, Codex's `config.toml`): every CLI above that has a
  per-process mechanism is given 2nd Brain through it.
- *`GEMINI_SYSTEM_MD`*: "a full replacement, not a merge" of Gemini's own
  system prompt.
- *`--dangerously-bypass-hook-trust` for Codex*: see above.

**Open items** (`.ai/14-build-status.md`): every reply shape above was built
from the docs and tested against fakes; none has been checked against the
real CLI. Cursor also loads Claude Code's own hooks from
`~/.claude/settings.json` by default (cursor.com/docs/reference/
third-party-hooks) and Grok reads them too (docs.x.ai/build/features/hooks),
so Caprock's Claude Code shim may already fire inside their sessions; what
those payloads look like to hookd is not measured.

**Revisit if** Codex documents per-launch hooks or a trust that one launch
can give one hook, OpenCode 2 documents plugins in inline config, Grok's or
Cursor's prompt hook learns to add context, or a real CLI drops a reply.

## ADR-116 — Caprock's integration surface is a versioned contract

**Date:** 2026-11-29 · **Status:** accepted (approved by the owner
2026-11-29). *Numbered 116: ADR-115 (2nd Brain for every agent) landed
on master first.* Amends
[ADR-078](#adr-078--caprock-mcp-a-read-only-mcp-server-on-stdio-answered-from-the-daemons-loopback-api)
(the MCP tools' additive rule gains a published version and a deprecation
floor) and [ADR-015](#adr-015--pricing-source-anthropic-first-party-pricing-page-versioned-the-legacy-repo-has-no-pricingjson) (the pricing table gains a format
version). Public guide:
[docs/building-on-caprock.md](../docs/building-on-caprock.md); relay
protocol: [relay/README.md](../relay/README.md); contract:
[03-contracts.md § MCP server](03-contracts.md#mcp-server) and
[§ Pricing table](03-contracts.md#pricing-table).

**Context.** Other products want to build on Caprock rather than beside it:
an assistant whose own agent asks Caprock about memories, decisions, cost,
sessions and the fleet; tools that price tokens with Caprock's table; a
vendor that runs its own copy of the relay for access from anywhere. Each
of those already worked — `caprock mcp`, `pricing/pricing.json` and
`caprock remote relay` were public — but nothing said which parts a
consumer could rely on, how a breaking change would be announced, or how
another implementation could check itself. An integrator that guesses
builds on whatever field it saw first, and a quiet rename breaks it with
no symptom on our side.

**The decision.**

- **Three contracts, each versioned.** MCP: `serverInfo.contract_version`
  in the `initialize` answer (`mcp.ContractVersion`, equal to
  `internal/mcp/testdata/contract.json`'s `contract_version`). Pricing
  table: a top-level integer `schema` (`cost.Schema`); a file without one
  is schema 1, a file with a higher one fails to load instead of being half
  read. Relay: the Noise prologue `caprock-remote-v1`, the proof context
  `caprock-relay-host-v1` and the handshake's `v`.
- **The promise.** Additions — tools, optional arguments, answer keys,
  pricing rows, optional fields, frame kinds — may come in any release, and
  consumers must ignore what they do not know. Nothing is renamed or
  removed without a deprecation period: marked deprecated in the tool's
  description and under *Deprecated* in CHANGELOG.md, then kept for at
  least two minor releases and at least 60 days, whichever is longer. The
  version rises only at that removal. ADR-078's own rule — never remove,
  a rename is a new name — stays the practice; this is the floor promised
  to people outside.
- **It cannot drift.** The guide's MCP tool reference is generated from
  `contract.json` and `TestIntegrationDocTools` fails when they differ;
  `TestMCPContract` already fails on a removed or retyped tool, argument or
  key. The relay's wire is pinned by known-answer vectors,
  `testdata/remote/relay-vector.json` (`TestRelayVector`) beside the
  existing `noise-vector.json`, for another implementation to test against.
- **The relay deploys without our names.** `relay/wrangler.toml` and
  `relay/m/wrangler.toml` keep Caprock's hosted deployment at the top level
  (unchanged, `npx wrangler deploy`) and add `[env.selfhost]` with
  `routes = []`, so `npx wrangler deploy --env selfhost` puts it on the
  deployer's account at its `workers.dev` name. Without `routes = []` an
  environment inherits the top-level route and would try to claim
  `relay.caprock.dev` (wrangler warns exactly that). The relay has no
  secrets, variables or account id to configure.
- **Reusable packages are named, not promised.** `internal/redact`,
  `internal/loop` and `internal/ingest/apierror.go` are listed with how to
  vendor them under Apache-2.0. Go's `internal/` rule means they are
  copied, not imported, and they carry no compatibility promise: a vendored
  copy is the vendor's.

**Rejected.**

- *An HTTP form of the MCP server.* It would be a port, which `caprock mcp`
  deliberately does not open (ADR-078); a program spawns the stdio server.
- *Semantic versioning of the pricing table's `version`.* It is a dated
  edit counter that every reader already stores beside its costs; the
  format question is `schema`'s.
- *Moving the reusable packages out of `internal/` now.* That makes every
  exported name a promise for code nobody outside has asked to import; it
  waits for a consumer who needs a module rather than a copy.
- *Making the Worker's top level the self-hosted one.* The owner's release
  step deploys `relay/m` with a bare `npx wrangler deploy`; changing what
  that does risks moving `m.caprock.dev`. The self-hoster types one flag
  instead.

**Revisit if** a consumer needs one of the reusable packages as an
importable module, an HTTP MCP transport is asked for by a client that
cannot spawn a process, or a deprecation is ever needed (then the
procedure above runs for the first time and is checked against reality).

## ADR-117 — Caprock writes a copy of 2nd Brain into the user's vault, only into its own subfolder, only when switched on

**Date:** 2026-11-29 · **Status:** accepted (owner, 2026-11-29: "Write 2nd
Brain into my Obsidian vault"). Amends [ADR-079](#adr-079--obsidian-vaults-are-local-read-only-sources-in-second-brain-sharing-with-agents-is-per-vault-and-off-by-default),
whose "never write into a vault" now reads "never write a note of the
user's". Contract: [03-contracts.md § 2nd Brain copies](03-contracts.md#2nd-brain-copies);
user guide: [docs/obsidian.md](../docs/obsidian.md#a-copy-of-2nd-brain-in-your-vault).

**Context.** The owner reads and links his notes in Obsidian and wants 2nd
Brain there too, beside them, without opening Caprock. ADR-079 kept the
vault read-only and rejected two-way sync because it would write personal
files. A one-way copy that writes only files Caprock owns gives him the
graph in Obsidian without that risk.

**Decision.**

- **Export, not sync.** Per folder — an imported vault's, or one the user
  types — a switch *Keep a copy of 2nd Brain here*, off by default. On,
  Caprock writes one subfolder it owns (default `Caprock 2nd Brain/`): a
  Markdown file per memory (idea, decision, finding, question; imported
  notes are already the user's files and are not copied), with frontmatter
  (id, kind, title, project, date, keywords, topics, people,
  superseded_by, source_session), the title, the summary, and the related
  memories, topics, people and project as `[[wikilinks]]`; one index note
  per topic, person and project.
- **Only its own files.** Nothing outside the subfolder is opened for
  writing; file access goes through `os.Root` on the chosen folder. Every
  file Caprock writes carries `caprock: true` and `caprock_hash:`, the
  SHA-256 of the file without that line. Inside the subfolder a file is
  rewritten or removed only when it has the marker and its hash still
  matches; a file without the marker, or one the user edited, is left
  alone and listed. A deleted memory's file goes under the same rule; a
  superseded memory's file stays, marked.
- **No loop.** The import skips every copy's subfolder, and any note whose
  frontmatter says `caprock: true` wherever it is: a copy never comes back
  in as Obsidian notes.
- **Incremental, atomic, cheap.** Written three minutes after 2nd Brain
  changes (one write for a burst), two minutes after the daemon starts, and
  on *Write now*. A file whose content, size and time are what this daemon
  last wrote is not read; a changed one is written to a temporary file and
  renamed over. File names are stable and safe on every OS: the characters
  Windows refuses and the ones that break a wikilink become spaces, no
  leading or trailing dot or space, at most 96 bytes, reserved Windows
  names prefixed, every script kept; a memory's name ends in its id.
- **Personal stays out** unless the user includes it per copy: memories
  from sessions in folders labelled Personal (ADR-091), and always those
  of folders excluded from 2nd Brain. Agent sharing (ADR-079) does not
  apply: the copy is the user's own, on the same disk.
- **Remove copy** deletes only marked, unchanged files and the folders that
  leaves empty, after an in-page confirm, and forgets the setting.
- Machine-only routes; nothing leaves the computer (rule 4 is untouched).

**Not chosen.** Two-way sync (edits in the copy flowing back into 2nd
Brain): a conflict policy nobody asked for, and the first write of a
personal file. Writing beside the user's notes or into one big file. A
manifest table of written files: the marker and hash in each file answer
"is this mine and unchanged" without one, and survive a database reset.
Copying imported notes back out.

**Revisit if** the owner wants edits made in Obsidian to reach 2nd Brain,
a vault on a sync service shows conflicting copies of the files, or a
brain large enough makes the full render on every change measurable.

## ADR-118 — One 2nd Brain across the user's own linked computers

**Date:** 2026-11-29 · **Status:** accepted (owner approved one memory
across his computers on 2026-11-29; the details decided without him).
Amends [ADR-063](#adr-063--second-brain-the-sessions-decisions-and-findings-kept-as-a-graph-on-this-machine-free)
(the brain is no longer only this machine's) and
[ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others)
(*nothing about another computer is stored in SQLite* no longer holds for
2nd Brain). The channel is ADR-067's, unchanged. Contract:
[03-contracts.md § 2nd Brain across computers](03-contracts.md#2nd-brain-across-computers)
and § 2nd Brain across computers DDL (migration 0102).

**Context.** Each computer had a brain of its own. An agent on a linked
Windows PC or a ready server (ADR-114) did not know what the Mac's brain
knew — the "never heard of it" ADR-111 and ADR-115 set out to end, moved
one computer over — and what the PC's sessions learned never reached the
Mac.

**The decision.**

- **The controller is the home.** The computer that linked the others
  keeps the brain; each linked computer is a reader. A link runs one way
  (ADR-067: the target never calls the computer), so the home drives every
  exchange — the reader never reaches it. A reader that more than one
  computer links picks one in Settings → Computers (*This computer's
  brain lives on*); by default the first allowed. A computer may be a home
  to some and a reader of another (a MacBook links a Mac mini that links a
  PC): what reaches the middle one goes on, each memory keeping its origin.
  To make an always-on server the home, link this computer *from* the
  server.
- **A copy on every reader, not calls to the home.** The brief offered
  calls from the reader to the home with a short timeout, or a local cache
  of the home's names for the matcher. Neither fits: the reader cannot call
  the home, and a cache of names alone recalls a name whose memories are
  not there. Instead each reader holds the home's memories in its own
  database (`origin` names where each came from) — so the SessionStart
  handoff, prompt recall (ADR-111) and the MCP tools (`search_memories`,
  `get_memory`, `current_decisions`, `next_session_handoff`,
  `memory_topics`) answer from the local database, exactly as on the home,
  and recall's 150 ms is never spent on a network.
- **A round every three minutes, both ways in one request.** The home posts
  `POST /v1/brain/sync` to each linked computer through its channel: the
  home's changes since the cursor the reader reported, and the cursor of
  the reader's changes it took last; the answer is the reader's next page.
  Pages of 200 changes, at most 25 each way per round, so a first round
  with a large brain is spread over a few rounds. Settings' *Sync now*
  (`POST /v1/brain/sync/now`) runs one at once.
- **The log is the queue.** `brain_changes`, kept by triggers on
  `brain_nodes` and `brain_edges`, holds one row per node (its newest
  change) and one per deleted memory. What a reader learns while its home
  is asleep waits after the cursor the home last took and goes on the next
  round; each side keeps the other's cursor (`brain_sync_peers.received`)
  in the same transaction as the page it took in, so an answer lost after
  the reader acted is sent again and taken once.
- **Idempotent by a stable id.** Every node has a `uid` made once; a memory
  keeps it on every computer. Memories match by uid and the newer content
  wins (`changed_at`, the clock of the computer that changed it); entities
  match by name, as a read's do (ADR-112), gaining only what they lack;
  edges keep the larger weight; a memory deleted on any computer is deleted
  on the others and never brought back. A change is never sent back to the
  computer it came from.
- **What never moves**, applied by the computer that holds it: notes from
  an Obsidian vault (and any node a vault's import made), memories of
  folders excluded from 2nd Brain (by project), and memories whose session
  ran in a folder labelled Personal (ADR-091). Memories from another
  computer were scoped there.
- **When the home is offline**, the reader answers from its copy — the
  home's memories as of the last round, plus everything learned there
  since — and says so: every brain tool's answer carries `brain_home`
  (`name`, `last_synced`, `offline`, `note`), offline after 10 minutes
  without a round; the 2nd Brain screen reads *Home: MacBook · offline,
  answering from this computer's copy (synced 2h ago)*.
- **One switch, on by default, on both sides.** Settings → Computers → *One
  2nd Brain across my computers* names what moves and what never does. Off
  on either computer, nothing moves between them; the home's row for that
  computer says *off*, and one that takes another home says which.
- **The screen, minimal.** One line under 2nd Brain's tagline: *Home:
  <name> · synced 2m ago* on a reader, *Also learning from: PC1, server*
  on the home.

**Rule 4.** Nothing new goes anywhere but the user's own linked computers,
through the link they made, as end-to-end ciphertext the relay cannot read
(ADR-058); nothing goes to caprock.dev. The switch says what moves.
**Rule 7** is untouched: no process is typed into or signalled.

**Cost.** One request per linked computer every three minutes while the
home runs, which opens the channel each time (ADR-067's channels close
after 90 s idle): an estimate, not a measurement — the relay counters in
`GET /v1/machines` (`traffic`) show the real figure. A page of 200
memories with their links is tens of kilobytes; the owner's brain of about
6,000 memories is a first round of a few megabytes, spread over rounds.

**Proof without the owner.** `internal/brainsync` tests a home and a reader
on two databases through a fake link (one round makes one brain; a reader
offline queues; a lost answer is taken once; another home or the switch
off exchanges nothing; recall's match and read stay under 150 ms through a
round of 1,200 memories); `internal/store` tests idempotence, newer-wins,
deletes that stick and what never leaves; the two-daemon smoke
(`machines_phase2_test.go`) shares a memory each way through a real relay
on loopback and reads the home's name on the other.

**Rules out:**

- *The reader calling the home.* It would need the reverse of a one-way
  link: a second pairing, or a channel the target could speak back on —
  both a change to ADR-067's trust model for one feature.
- *A remote search with a fallback.* Even a reachable home would put a
  network round trip, or a timeout, in front of every prompt.
- *A cloud copy as the meeting point.* Rule 4; and an end-to-end backup is
  a separate decision.

**Not done:** an edge removed on one computer (an undone *supersedes*, an
unlink) stays on the others until the node is deleted; edits to a memory
carry, an unlink does not. A future migration that rebuilds `brain_nodes`
or `brain_edges` (as 0062, 0069 and 0099 did) must recreate the triggers.
Two real computers (OQ-17/OQ-18's setup) have not run it.

**Revisit if** the relay traffic of rounds is noticeable on the counters,
the owner wants a server as home without linking back, unlinks that do not
carry confuse, or a reader's copy outgrows its disk.

**Amended 2026-12-29 — a computer holds the brain only once the user chose
it** (owner, translated: "memory is copied only to the computers I turned this
on for myself; a linked computer does not get it by being linked"). The switch
was on for every link, so a work stand linked for its agents received the
owner's whole memory, and agents there answered from it. Now each linked
computer has its own tick, off at linking. The tick on the home is enough:
the home already has full control there, and a second tick on a headless
server would be a step nobody could see was missing. Links from before the choice wait for it too: that two computers
exchanged was never the user's word for it, and the stand would have kept
receiving. Both screens say sharing is paused and ask. Nothing is lost
meanwhile: each side's cursor stays, and the first round after the tick
carries what was missed. Unticking stops the exchange and deletes nothing: a deletion travels
between brains that share, and one made on the far copy must never come back.

**Amended 2026-12-29 — computers with one brain exchange directly, and a
restart forgets nothing.** On the owner's three computers nothing moved for
five days. The home had restarted, and what a link is (`kind`) lived in the
daemon's memory until a screen asked, so its rounds skipped every computer;
nobody sat at it. The other two linked it and each other, and each answered
that its home was another. Now `machines.json` keeps `kind`, a round asks
when it is unknown, and Settings says which computer nothing moves with and
why. A reader also takes rounds from a computer it is itself the home of,
and from one its home names (`family`), so the rest stay level while the
home is off. *Taking a round from every computer allowed here* was refused:
on a server two people reach it would pour one person's memories into the
other's. A brain's id is its caller's own word, so a computer with full
control here that read a named id could claim it; it could already read the
database.

**Amended 2026-12-30 — one picture on every computer.** The owner
(translated): *"is it normal that the miniature differs on the M5 and the PC
though the number of memories is the same?"* The memories were the same;
their links were not. Compared link by link on the three computers, two
causes: a name was a topic on one, a project on another and both on a third,
depending on which came first; and a reader matched the home's names through
aliases, so what the home linked to *caprock.dev* a reader linked to
*caprock-web*. The miniature also picked its memories by local row ids. Now a
reader keeps the home's names as they are, a topic and a project of one name
are drawn as one, and the sample is picked by the id all computers share.
Decided: the doubles are folded when drawn, not merged in the database, since
a merge cannot be undone and nobody asked for one; the home keeps matching
aliases, since that is where names are tidied. A name a reader made itself,
which the home keeps under another, can still differ by that one circle.

## ADR-119 — 2nd Brain backs up to the cloud end-to-end encrypted, under a key made on the machine

**Date:** 2026-11-29 · **Status:** accepted (the owner approved the cloud
backup on 2026-11-29; the shape decided without him under his standing
rule; the owner confirmed the rule 4 wording, below, on 2026-11-29).
Written as ADR-115 and renumbered to 119 when ADR-115 to ADR-118 landed
first. Builds on
[ADR-063](#adr-063--second-brain-the-sessions-decisions-and-findings-kept-as-a-graph-on-this-machine-free)
(the brain it copies) and borrows its stance from
[ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext)
(a server that carries only ciphertext). Free under
[ADR-022](#adr-022--the-licence-key-is-an-offline-string-with-an-expiry-and-nothing-more) as amended on
2026-11-27: no licence gate — superseded by the amendment of 2026-11-30
at the end (2nd Brain Cloud, paid). Contract: [03-contracts.md § 2nd Brain cloud
backup](03-contracts.md). The server is caprock-web
`functions/_lib/brainbackup.ts`, `docs/brain-backup.md`.

**Context.** 2nd Brain lives in one SQLite file on one computer. A new
laptop, a dead disk or a second machine starts it from nothing, and the
owner's brain holds months of decisions. Earlier decisions kept in the
brain itself set the bounds: cloud for 2nd Brain is Cloudflare R2 only,
and only encrypted; individuals get everything free.

**The decision.**

- **Where.** Settings → 2nd Brain → *Back up 2nd Brain to the cloud
  (encrypted)*, off by default. The line under the switch says what goes
  where, always on screen (rule 4).
- **The recovery key is made on the machine.** Turning it on makes 32
  random bytes, shown once in the page as 56 characters in groups of four
  (Crockford base32 and a checksum, so a typo is told from a wrong key),
  with Copy and *I saved it*. Nothing is uploaded until that click. The key
  is kept in the OS secret store (the login keychain on macOS, else a 0600
  file), so the backup runs unattended and *Show recovery key* can show it
  again on this computer. It is never sent.
- **No account, no login.** From the key, HKDF-SHA256 derives an
  encryption key and an auth token, and the account id is a hash of the
  token. The server allows a request when the token hashes to the account
  in its path, so it stores nothing about an account and has no email, no
  password and no list of users. Losing the key loses the backups: there is
  no reset, by construction.
- **What goes.** The brain's memories and entities and the edges between
  them (`brain_nodes`, `brain_edges`), compressed and sealed with
  XChaCha20-Poly1305 under a versioned header that, with the account id, is
  the additional data. Not Obsidian notes: the vault is the user's own
  folder, the copy of record, which re-adding the vault reads again, and a
  backup would carry a second, stale copy and this disk's paths. Not
  `brain_runs`, `brain_gaps` or `brain_injections`: bookkeeping about this
  computer's reads, not memories. Never sessions, prose or events; a memory
  keeps only the session id and time it came from.
- **When.** Checked every 15 minutes, uploaded only when the brain changed
  since the last upload and that one is at least 6 hours old: at most four
  a day, none on a day without change. An unchanged brain is never sent
  again, which would push older versions out of what is kept.
- **What the server keeps.** The newest backup of each of the account's 7
  most recent days, and the newest of each of the 4 weeks before them,
  pruned on every upload. At most 25 MiB a file and 300 MiB an account; 24
  uploads a day an account; 120 requests an hour and 300 MiB a day from one
  address. R2 bucket bound as `BRAIN_BACKUPS`; the switch
  `BRAIN_BACKUP_ENABLED` is off until the owner sets it to `1`, and until
  then every call answers `not_enabled`, which the app shows as "not open
  yet; nothing was sent". The server sees ciphertext, sizes and times; an
  address only as a salted hash inside a rate-limit counter.
- **Restore.** Settings → 2nd Brain → *Restore 2nd Brain from the cloud*:
  type the key (or use this computer's), list the backups it opens, pick
  one, choose *merge* (add what is missing, keep everything here) or
  *replace* (the brain here becomes the backup; Obsidian notes stay), and
  confirm in the page. The daemon first writes the brain as it is to a
  local file in the data directory. On a computer with no key of its own,
  *Keep backing up this computer with this key* (on by default) carries on
  the same account from there.
- **With one brain across computers** ([ADR-118](#adr-118--one-2nd-brain-across-the-users-own-linked-computers)).
  A backup carries each memory's uid and origin and the id of the brain it
  was taken from, and a restore keeps them: merge finds a memory by uid
  first, and a memory restored on another computer is filed under the
  computer it came from, so a linked computer sees the same memory, not a
  second one. Each computer backs up its own brain under its own key.
- **Delete from the cloud.** One button, with an in-page confirm, deletes
  every backup of the key from the server and then forgets the key here.
  Turning the switch off only stops uploading.

**Rule 4.** A new outbound call, off by default, revocable (the switch, and
Delete from the cloud), to caprock.dev, saying under its switch what it
sends. Added to CLAUDE.md rule 4, its copy in [00-index.md](00-index.md)
and SECURITY.md's list of outbound calls; the owner confirmed this wording
on 2026-11-29:

> And 2nd Brain's backup, once the user turns it on in Settings → 2nd Brain
> and confirms they saved the recovery key made on the machine: its
> memories and links, encrypted on the machine under that key, which never
> leaves it, go to caprock.dev, which keeps only ciphertext, its size and
> time — never sessions, prose or Obsidian notes; Delete from the cloud
> removes every copy (ADR-119).

**Alternatives rejected.**

- *A passphrase the user picks*: people pick weak ones, and the server
  holds the ciphertext forever, so a weak passphrase is an offline attack
  waiting to happen. A random key needs no stretching and no salt policy.
- *24 BIP-39 words*: as strong, but a 2048-word list in the binary and in
  the site for no gain over a checksummed base32 string that copies into a
  password manager in one click.
- *An email login*: a second secret to lose, a list of users on our side,
  and a way for whoever holds the server to tie a backup to a person.
- *Keeping the key only on paper*: the backup could not run unattended,
  and every scheduled upload would ask for it.
- *Backing up the whole database (store.BackupPath, the SQLite online
  copy)*: it would carry sessions, prose and screenshots, which must never
  leave the machine, and is gigabytes on the owner's computer.
- *Client-side retention*: a client that stops pruning (an old version, a
  lost machine) would grow the account without bound; the server prunes on
  every upload.
- *AES-256-GCM as the relay uses*: a random 96-bit nonce per file is fine
  at this rate, but XChaCha20-Poly1305's 192-bit nonce removes the question
  for good, and `golang.org/x/crypto` was already in the module graph.

**Not done here.** Reading the brain from anywhere (a phone or the web
opening a backup) — restore on a computer running Caprock is the only
reader. Backing up the Obsidian vault itself. Sharing a backup between two
people. A server-side view of anything but ciphertext, sizes and times.

**Revisit if** a backup grows near 25 MiB, the owner wants the vault's
notes in it, a reader other than a Caprock restore is asked for, or the
rate limits refuse a real user.

**Amended 2026-11-30: 2nd Brain Cloud, a paid subscription** (owner,
2026-11-29, translated: "the program is free; only cloud services are
paid"; $4 a month or $36 a year, no free tier, no trial, no bonuses; the
offer and its privacy line approved 2026-11-30). **Status:** built; the
rule 4 sentence below approved by the owner 2026-11-30 ("OK — what matters
is that caprock.dev keeps only ciphertext and deletes it 30 days after the
subscription ends, safely", translated), which made deleting fail-safe:
never on a store's doubt, and not before 30 days after the period paid
for — 90 days since the amendments of the same day below. Contract:
[03-contracts.md § 2nd Brain cloud backup](03-contracts.md) and § 2nd Brain
Cloud. The server is caprock-web `functions/_lib/brainbackup.ts`,
`functions/_lib/brainsync.ts` and `functions/_lib/braincloud.ts`.

- **Paid, not free.** Uploads and cloud sync need an active subscription;
  without one the switch, the key and Restore stay, and Settings shows the
  offer where the backup's last upload would be. ADR-022's *free for one
  person, all of it* is amended the same day: only cloud services are paid.
- **Payment never learns which backups it pays for.** Subscribe makes a
  random subscription token on the machine (32 bytes, hex), kept in the
  secret store item `dev.caprock.braincloud`, apart from the recovery key,
  and opens Stripe's payment link with `client_reference_id=brain-<the
  first 32 hex of SHA-256 over the token>`. The site's webhook keeps only
  that hash, the plan, its status and its period end in KV — no email, no
  account id. Every upload and sync request carries the token in
  `X-Caprock-Brain-Cloud`; the server hashes it, checks it is paid (with
  Stripe's 14-day retry window as grace on a failed payment) and never
  stores the token beside an account. The privacy line, the owner's: *Stripe
  knows your email for billing. The backup server only checks that a
  subscription is paid; it never records which backups it belongs to.*
  The offer dialog says it shorter since 2026-11-30: *caprock.dev keeps only
  ciphertext and never links it to your payment.*
- **One subscription per 2nd Brain.** The paid token is also kept in the
  account sealed under the recovery key (`CPBT`), so the user's other
  computers with the same key, and a new laptop restoring from it, adopt
  it; the server cannot read it.
- **30 days of daily copies.** The server keeps the newest backup of each
  of the account's 30 most recent days (the weeks tier is gone), so the
  user can roll back to any day of the last 30. **No size limit, fair use:**
  the 300 MiB account cap is gone; a 10 GiB abuse guard per account and
  25 MiB per upload remain.
- **Sync through the cloud, as well as the link.** Each computer of the
  same account uploads ADR-118's batches of its changes, sealed (`CPBS`),
  and takes in the others' past ADR-118's own cursor with ADR-118's merge
  rules (uid, newer `changed_at` wins, deletes stick, the same scope), so
  two computers that are never on together stay one brain. A round every
  five minutes; a computer with 64 segments uploads a full one and the
  server drops its older ones. ADR-118's direct sync is unchanged, and its
  switch stops both.
- **When it ends.** Copies stay readable (list, restore, adopting the
  subscription) for 90 days after the later of the last paid request on
  the account and the period it paid for, then the server deletes them
  from the cloud only — the user's computers keep all of 2nd
  Brain — lazily on the next request and in a daily sweep. Uploads and
  sync need an active subscription throughout. Delete from the cloud stays
  allowed at any time. Users are promised at least 30 days. (Was 30 days
  until the amendments below.)
- **The owner hears of money, not people.** A Telegram line on each new
  subscription, renewal, cancellation, end and failed payment: the plan,
  the price and Stripe's subscription id — no email, no account.

**Rule 4,** approved by the owner 2026-11-30, replacing the backup's sentence:

> And 2nd Brain Cloud, the paid cloud service, once the user subscribes
> and confirms they saved the recovery key made on the machine: 2nd
> Brain's memories and links — a copy a day, kept 30 days, and the changes
> each of the user's computers passes the others through it — encrypted on
> the machine under that key, which never leaves it, go to caprock.dev,
> which keeps only ciphertext, its size and time, and keeps it at least 30
> days and at most 90 days after the subscription ends, then deletes it
> from the cloud — never sessions, prose or Obsidian notes.
> Each upload carries a random subscription token made on the machine:
> caprock.dev checks by its hash that a subscription is paid and never
> records which copies it pays for; Stripe knows the buyer's email for
> billing, and the owner is told of each purchase and cancellation by plan
> and price only. Delete from the cloud removes every copy
> ([ADR-119](08-decisions.md)).

**Amended 2026-11-30: copies are kept 90 days after a subscription ends,
and users are promised at least 30.** The owner first decided (2026-11-30,
translated: "if a person stops paying for the cloud sync, DO NOT delete —
keep it at least 6 months; the user can be told it will then be deleted
from the cloud only"), then changed it the same day (translated: "not 6
months, three; and to the user we say that to not lose the data in the
cloud and for sync to work they need to pay… keep three months but tell the
user thirty days, just in case, leave a margin"). So:

- **The server keeps 90 days.** The site's `KEEP_AFTER_MS` (the paid mark
  and the newest object's age) and `READ_AFTER_END_S` (the status view's
  `restore_until`, the real server date, used internally) are 90 days after
  the later of the last paid request and the period it paid for. All that
  time the copies can be listed and restored; then they are deleted from
  the cloud only, and the user's computers keep all of 2nd Brain. Uploads
  and sync still need an active subscription, the 30 daily copies a paid
  account keeps are unchanged, and deleting stays fail-safe.
- **Users are promised the minimum.** The app, the offer and the FAQ say
  *at least 30 days*: the status view's `restore_promised_until` is
  `ended_at` + 30 days and is the date Settings shows. They also say that
  the subscription must stay paid to keep the copies in the cloud and the
  sync, and that sync stops when it ends.
- **Every place that describes deletion states the maximum.** The privacy
  page, SECURITY.md, rule 4, the contracts and the site's docs say *at
  least 30 days and at most 90 days after the subscription ends, then
  deleted from the cloud*. So no line ever says something untrue: 30 is a
  floor the server always meets, and 90 is the ceiling it never passes.

The rule 4 sentence above was changed the same day from "deletes it 30 days
after the subscription ends" to "keeps it at least 30 days and at most 90
days after the subscription ends, then deletes it from the cloud". The owner
approved the sentence on 2026-11-30, and the change is his own decision, so
it needs no new approval.

**Not done:** the subscription moves between computers only through the
cloud (the sealed token), not over ADR-118's link; a computer with a key of
its own and its own paid token does not merge two subscriptions.

## ADR-120 — Caprock Teams on the laptop: inert until joined, counters up, a contract the server pins

**Date:** 2026-12-01 · **Status:** accepted (owner, 2026-12-01: the team
channel's shape, *receive* on at joining, no activity phrase in the first
version, and the rule 4 sentence below — first approved with "each of the
last four hideable or left out", which was wrong for the machine id, and
approved again as below the same day). Follows
[ADR-021](#adr-021--the-team-tier-is-self-hosted-and-the-free-product-is-not-carved-up)
(self-hosted, no content by construction, no SSO or roles first) and
[ADR-088](#adr-088--positioning-the-ledger-of-agent-work-the-team-view-counts-work-units-not-people-by-default)
(work units, not people). Contract: [03-contracts.md § Teams channel](03-contracts.md#teams-channel).
Code: `teamapi` (the contract), `internal/team`, `cmd/caprock/team.go`.

**Context.** The owner (2026-12-01, translated) asked for the team version
built for real, on top of open-source Caprock as an add-on that never breaks
it — and: "the main thing is that it concerns ONLY Teams, and that this is
clear." The Caprock Teams server is a separate, closed product; this ADR
records the half that lives here: what the laptop runs, sends and shows.

**The decision.**

- **Inert until joined.** Nothing of Teams runs, shows or calls out until
  `caprock team join <server>` stores an enrolment (`team.json` in the data
  directory). No screen, Settings row, banner or background task exists for
  a computer that has not joined; `team.Controller` starts the reporter only
  while `team.Enrolled` is true. The dashboard's routes (`/v1/team…`) answer
  404 until then, and `/v1/status` carries `teams` only after joining, which
  is what makes Settings show its **Teams** section. One loopback route,
  `POST /v1/team/reload`, answers only the local CLI's token: `caprock team
  join` and `leave` call it so the daemon starts or stops reporting without a
  restart, and on a computer that never joined it starts nothing.
  `internal/team/inert_test.go` and `internal/api/team_test.go` hold it.
  Every command, screen, log line and error says *Teams*.
- **Joining is a command, not a screen.** `caprock team join` takes the
  server address and the team token (or a join link carrying both), asks
  the server's `hello`, shows what the first report would send and asks
  before sending anything. The token is traded once for a per-machine secret
  kept in the login keychain (else a 0600 file). `caprock team preview`
  prints the next report byte for byte (`--last`: the last one accepted);
  `caprock team status`, `set`, `exclude`, `include` and `leave` do the rest.
  Before Caprock has read the computer's sessions (no database, or a running
  daemon whose first read is not done) there is no preview. Join refused
  there from 2026-12-16; since 2026-12-29 it waits: it offers to start
  Caprock when none runs (a terminal only), says it is reading, and shows the
  preview once every agent's sessions are read. After ten minutes, or when the
  daemon stops, fails or does not say, it refuses as before. Nothing is sent
  while it waits. `--yes`, which asks for no preview, joins at once and says so. `caprock
  team preview` says the same there instead of "Nothing new to send."; its
  JSON is unchanged. A join that fails on the way to the server ends
  with one more line on stderr: the page about joining and the developer's
  public address. It names no server, link or token, and sends nothing.
- **The laptop always calls; the server never does.** HTTPS to the address
  the user gave (plain http only to localhost), optional company CA file,
  never through caprock.dev or its relay. The server answers with data and
  its capabilities, never a setting: every switch and exclusion is on the
  laptop, so a server cannot widen what leaves.
- **What goes up: counters and named identifiers.** Per session, model and
  UTC hour: turns, token counts by type, cost at list price, unpriced turns,
  re-read cost; the session id and times; the repository's web URL, the
  branch, the folder's base name (never its path), the Git `user.email`, and
  a random id made at joining for this team only — not the relay identity,
  the 2nd Brain id or a hardware id. Branch and folder can be hashed (salted
  with that id), the email left out, repositories or folders excluded;
  folders labelled Personal (ADR-091) are never reported. The first report
  reaches back five weeks, which Team week compares against; after that, a
  round every five minutes re-sends each (session, hour) that gained a turn,
  in full, and the server replaces it, so a late turn is counted once.
- **No field for content.** The upward types in `teamapi` carry no prompt,
  reply, tool input or output, command, file or commit message, and no
  activity phrase (it is built from tool input). `teamapi/fields_test.go`
  compares every upward field with an allowlist and fails on a new one until
  the allowlist, SECURITY.md and the contract all name it.
- **Commits and loops, rebuilt from what is on disk.** A bucket carries the
  hashes of the commits its session's author made in that hour (`git log
  --all --no-merges --author=<git email>` in the repository, by commit time;
  nothing when the email is unknown) and the loops that began in it — tool
  name, calls, and the calls' re-read tax, the figure the live alert shows.
  The live alerts live only in the daemon's memory, so the loops are
  replayed from the stored tool calls by the detector's own rule
  (`store.SessionLoops`): `caprock team preview` must show what a round
  sends, and both read only the database and git.
- **One versioned contract, both directions of compatibility.** `teamapi`
  is a public, dependency-free package; the server imports it at a pinned
  version. Paths carry the major (`/team/v1/…`); an optional field is a new
  minor that both sides ignore when unknown; a server keeps answering an
  older major while any machine reports it. A laptop shows and uses only the
  features `hello` announces. Caprock never imports the server.
- **Coming down: team rules (contract 1.1, built 2026-12-01).** While
  *Receive* is on (on at joining, refusable there), each round asks
  `GET /team/v1/rules` with the last version as an ETag and keeps the answer
  in `team-rules.json` (0600), cut to the laptop's own limits whatever the
  server sends. They are given to agents at session start — Claude Code's
  SessionStart (startup, /clear, compaction), Gemini CLI's and Cursor's start
  hooks, the system prompt of Codex, Grok and Hermes sessions Caprock starts
  — in the repositories each rule names (all, when it names none), never in
  an excluded one, under a cap of 2,000 runes of whole rules; the rest are
  named as left out and the `team_rules` MCP tool, registered only on a
  computer in a team, lists them all. They are their own opt-in, so they
  reach agents with Memory between sessions off. Which rules each session
  was given is kept on the laptop (`team-rules-given.json`, newest 500).
  Never passed on by ADR-118's sync or backed up by 2nd Brain Cloud
  (ADR-119); Receive off removes them, and leave deletes both files.
  Team memories and proposals are contract 1.6 (amended 2026-12-29, below).

**Rule 4.** A new outbound destination the user turns on. The sentence, as
in CLAUDE.md rule 4, its copy in [00-index.md](00-index.md), SECURITY.md and
[06-engineering-rules.md](06-engineering-rules.md):

> And a Caprock Teams server, once the user enrols this computer in it
> with the address and token their team gave them: per session and hour,
> the agent, model, tokens, cost, re-reads and loop alerts by tool name,
> with the repository remote, branch, folder name, commit hashes (and, per repository, the numbers and times of the pull requests merged into its default branch that hold them, which cloud agent opened one, and its tags, a tag's name hashed with the branch), a random
> id made for this team and the Git email — the branch and folder name sent
> hashed, the email left out, or a repository excluded, when the user
> chooses — sent directly to that server, never to caprock.dev; and, only
> on the user's click for each one, a memory they chose to propose to the
> team, after the screen shows its text. Never prompts, replies, tool input
> or output, commands, files or commit messages. From the server come the
> team's rules and approved memories, given to agents here while that
> switch is on; `caprock team leave` stops both and removes them from this
> computer (ADR-120).

**Rules out:** a Teams screen or Settings row before joining (a solo user
would see a team product); the relay or caprock.dev as the meeting point;
one payload type with optional text fields; the server choosing the cadence,
fields or exclusions; the relay identity or 2nd Brain id as the machine id.

- **Settings → Teams, after joining.** The team and server, last report and
  last error; the switches (report, hashed branch and folder names, email
  left out, receive) each saying what it sends; repositories and folders
  never reported; *What the next report sends* with the exact JSON; *Leave
  this team…* with an in-page confirm.

**Not done:** rewritten turns (a repricing, a merge) are re-sent only when
their hour also gains a new turn; two sessions of one author working the
same repository in the same hour both list that hour's commits (the server
joins by hash, so a commit is counted once there).

**Revisit if** a security review rejects an identifier in the report, a
team asks to join from the dashboard, or the five-minute round shows on a
server's load.


**Amended 2026-12-11 (contract 1.2): merges and tags.** A report's first page
also carries, per repository its buckets name, the pull requests merged into
the default branch within the backfill window that hold this computer's
reported commits — the number, the merge commit's hash and time, and which of
those commit hashes went in — and the default branch's tags with the commit
each points at. The laptop reads them from its own git (a merge commit's
range, GitHub's and Bitbucket's "Merge pull request #N", GitLab's "See merge
request !N", or a squash commit's "(#N)" title and the subjects it lists);
nothing parsed from a message but the number leaves, and no title. A tag's
name is hashed under the branch switch; an excluded repository or Personal
folder sends none. Why: cost per pull request and per release without the
server calling GitHub — measured on the maker's machine, git alone links as
much spend to merged PRs as GitHub's own PR commit lists
(cybrixcc/caprock-teams docs/plan.md § 0). Rules out: PR titles or authors
from the laptop; the branch name parsed out of a merge message.

**Amended 2026-12-29 (contract 1.5): a merge's cloud agent.** A merged pull
request in the report names the cloud agent that opened it, when the laptop's
GitHub connection already told it one did (ADR-136). Why: the server prices a
pull request by what laptops reported, and an agent in its vendor's cloud
reports nothing, so its figure was short with nothing saying so. One of six
fixed names; rules out sending who else opened a pull request.

**Amended 2026-12-29 (contract 1.6, issue #1193): team memories, proposed by a
person and approved by a person.** A developer proposes one 2nd Brain memory
from its card or with `caprock team propose`; the form shows every word that
goes and to which server, and can be edited. A maintainer on the team's server
approves, edits or rejects it. Approved memories come down while Receive is on
and agents find them in `search_memories` and `current_decisions`, in a field
of their own that names the team. Why not automatic: one agent that misreads
one session would tell every other agent on the team the same wrong thing. Why
a layer of its own: leaving the team must remove every trace, and a memory
merged into the user's own would be synced and backed up. Why not at session
start: rules hold that space. Rules out: a proposal without a click; sending a
session, a link to it or who the person is; proposing what came from Omi,
Pocket, Obsidian or a Personal folder. Rule 4's Teams sentence already said
this and is unchanged by it.

**Amended 2026-12-29 (contract 1.6, issues #1194 and #1195): contradictions,
and rules from the files a team has.** Two team memories that contradict each
other tell agents two things at once. The proposer's own agent reads the
memory beside at most 10 of the team's that share its words, in one call within
2nd Brain's daily limit; what it contradicts, and why, is shown in the form and
goes with the proposal. A maintainer says which holds, or that both do; left
open, agents get both and are told to ask the user. Why on the laptop: the
server calls no model and makes no outbound connection. Its limits: a memory
written on the server by hand, and two proposals that wait at the same time,
are compared by nobody. `caprock team rules import` splits a repository's
instructions files at their headings, and proposes the rules the user picks,
to be approved like a memory: a team starts from the rules it has instead of
an empty page. Rules out: importing without a person's pick, reading a file
that a link takes out of the repository, changing those files, and settling a
contradiction by itself. A session shows which team rules it was given from
the record this computer already kept. Rule 4 names both.

**Amended 2026-12-12 (contract 1.3): one developer, several computers.** The
first `caprock team join` on a computer makes a random person code (16 bytes
from `crypto/rand`, base64url, 22 characters) and keeps it in `team.json`;
the user's other computers join with the same code (`--same-as <code>`, or
`&person=<code>` on the join link), and every enrolment and report carries
it, so a server counts one person's laptop and remote VMs as one person
rather than several. Nothing about the person goes into it: no name, no
email, no hardware id, and it is not the machine id, the relay identity or
the 2nd Brain id. `caprock team status` and Settings → Teams show it; leave
deletes it with the rest of the team settings. Why: without it a developer working on a
laptop and remote machines is several machines with nothing joining them
when the Git email is left out or differs between them. Rule 4's
Teams sentence now names the code (owner approved changing rule 4 for this,
2026-12-12): "a random id made for this team, a random person code made on
the user's first computer and shared by their other computers (no name or
email in it), and the Git email". Rules out: deriving the code from the
email or a sign-in; the server minting the code (it would then link
computers the user did not link).

## ADR-121 — A `codex exec` run hangs under the Claude Code session that started it

**Date:** 2026-12-01 · **Status:** accepted (the owner approved the feature
and its mockup on 2026-12-01, translated: "agreed on every point"; the
linking was decided without him under his standing rule).

**Context.** The owner ran a translation with one Claude Code session: a
background subagent started `worker.sh 0…3` with a background Bash
command, and each worker looped `codex exec -s workspace-write -C <dir>
"<prompt>"`, 43 runs on four workers in an hour. Caprock read every run —
each `codex exec` is one Codex rollout whose `session_meta.originator` is
`codex_exec` — and listed 43 Codex sessions beside the one that drove them,
with nothing saying they belonged to it. Translated: "I want to see a
Claude session driving many Codex workers, in the same place as the
subagents." The command the Claude session ran was `worker.sh 0`, not
`codex exec`, so the link cannot come from the command text.

**The decision.**

- **The run's process first.** When the Codex importer reads a `codex
  exec` run it has not linked (`codex.Ingester.OnExec`,
  `internal/codexexec`), it reads the process table once (`procstat`,
  read-only, rule 7) for processes named like `codex` that started within
  10 seconds of the run's `session_meta` timestamp, and walks each one's
  parents (at most 64) to the nearest pid a live Claude Code session has
  recorded (ADR-028: the session's own process, or the shim's
  `X-Caprock-Ppid`). Several workers start in the same second, so among
  candidates the one whose session's directory holds the run's wins. The
  run's pid and start are kept, so a run whose process is gone with no
  ending written reads as failed.
- **Else the parent's running Bash command.** With no process to follow —
  the table unreadable, a run over before it was read, a daemon that was
  down — the run belongs to the Claude Code session, among those that had
  started and not gone quiet, whose directory is the run's or holds it
  (once symbolic links are resolved: `/var` is `/private/var` on macOS) and
  that had a Bash command running when the run started: a foreground call
  with no `PostToolUse` yet, or a background one (`backgroundTaskId`) no
  task notification had ended, within 12 hours. The newest such command
  wins.
- **The subagent is the one whose Bash command was running.** Hooks fire
  inside subagents with their `agent_id`, so whichever way the session was
  found, the newest running Bash command's `agent_id` names the subagent
  (empty for the main thread).
- **Stored, not recomputed.** `codex_exec_runs` (migration 0105) keeps the
  link, how it was made (`process` or `bash`), the run's directory, a hash
  of its first prompt, its start, newest record, end and outcome. A run
  linked once keeps its parent; each later read of its file updates only
  what the file says.
- **Outcome from the file.** `done`: a `task_complete` with a final answer
  (its `last_agent_message`, or prose the request wrote). `failed`: a
  `turn_aborted`, an `error` event with nothing after it, or a
  `task_complete` with no answer; and, read at request time, a run whose
  process is gone (30 seconds after its newest record) or, with no process
  known, silent 15 minutes (the subagents' quiet limit). Queued is not
  knowable — a run not yet started has no file — so a run is `running`,
  `done`, `retried` or `failed`.
- **Batches.** A parent's runs from one directory under one agent, in start
  order, are one batch until 10 minutes pass with none at work. A failed run
  whose prompt a later run of the batch ran again is `retried`, not failed
  (a done run run again is not: a worker loop may give every run the same
  prompt). Parallelism is the most runs at work at once; each run gets the
  first worker lane free at its start, which uses exactly that many lanes.
- **Where they show.** `GET /v1/sessions/{id}/codex-runs` returns the
  batches; Now's subagent tree draws one *Codex × N · K in parallel* row
  under the subagent (or at the root for the main thread's). A linked run
  is left out of the session list — sidebar, Home, Work, every
  `ListSessionsQuery` — and is still in every cost total, which reads the
  rollups. Removing either side removes the link, and a removed parent's
  runs come back as sessions of their own.

**Limits.** Runs read before this version are not linked (their files are
not read again). A run whose process could not be followed and whose
parent had no hooks (no Bash call recorded) stays a session of its own. Two
Claude Code sessions in the same directory both running Bash when a run
starts are told apart by process only; by Bash the newer command wins. A
run whose launching script exited before the run was read has been handed
to the OS's first process, so it links by Bash alone.

**Rules out:** matching the Bash command text (it was `worker.sh`); asking
the user to tag runs; environment variables passed down (Caprock does not
start these processes, rule 7); signalling or attaching to any process;
showing an ETA with fewer than three finished runs.

**Revisit if** Codex records its parent process or a caller id in
`session_meta`, or Claude Code's hooks report child processes.

## ADR-122 — Project instructions drafted by 2nd Brain's reader, suggested after a session, never applied

**Date:** 2026-12-03 · **Status:** accepted (the owner asked for it on
2026-12-03; the variant was decided without him under his standing rule).

**Context.** The owner, translated: "Each project has Caprock's own extra
instructions besides the standard files. I'm too lazy to write them, but
every time I start a session I think: it would be great to update it. A
button or a checkbox to keep this instruction current — 'Generate': an
agent studies the project and writes short recommended instructions there.
Or a checkbox so that before a session starts, the first step is this check
and update." 2nd Brain already holds what the project decided, and already
writes a rule's draft with the user's chosen reader (`rule.go`).

**The decision.**

- **Draft / Update on the row.** One read with the reader 2nd Brain reads
  with, its model and its daily limit — the rule draft's machinery, not a
  new way to run an agent — from the current instructions, the
  repository's own `CLAUDE.md`/`AGENTS.md` (so nothing they say is
  repeated), the project's current decisions and newest memories, bounded
  to 30,000 runes. The answer is at most 20 lines plus a line of why per
  change; the screen shows it as a review with a diff and the cost the
  reader reported. Without a reader the row says so and links to the
  setting; none is picked for the user.
- **Suggested after a session, not checked before one.** With *Suggest
  updates* on, a draft is written when a 2nd Brain read of a finished
  session keeps a decision of the project, at most once a day per project,
  and only when there is a decision newer than the last draft, save or
  dismiss saw. A check at every session's start was the other idea: it
  would delay every start by a read and spend tokens on each, mostly to
  learn nothing changed. After a read, the new decision is the reason to
  look, and the start is untouched.
- **Never applied.** A draft waits, one per project, as *Update suggested ·
  Review* until Save or Discard. It lives in `meta`
  (`project_instructions:<id>`): no table, no migration.
- **Machine only, no new destination.** The read goes to the user's own
  reader as every 2nd Brain read does (rule 4); the routes are closed to
  paired devices.

**Rules out:** writing the instructions by itself; a pre-start step; a
reader of its own; estimating the cost of a reader that reports none.

**Revisit if** the owner wants drafts from the phone, or suggestions prove
too frequent or too rare at once a day.

## ADR-123 — Sessions in one checkout see and message each other across subscriptions, through Caprock

**Date:** 2026-12-03 · **Status:** accepted (the owner asked for it and named
the shape: "design and implement an efficient mechanism … remember 2nd Brain
may be useful here"; the design was decided under his standing rule).
Contract: [03-contracts.md § Neighbours](03-contracts.md#neighbours);
screens: [04-ui.md § Neighbours](04-ui.md#neighbours); user docs:
[docs/mcp.md](../docs/mcp.md).

**Context.** The owner, 2026-12-03 (translated): "Claude sessions see each
other when they work on the same subscription — that's great. But when they
work on different subscriptions, even in the same folder, they don't see
each other." Claude Code's own cross-session messaging (`ListAgents`,
`SendMessage`, `/peers`; code.claude.com/docs/en/cross-session-messaging,
read 2026-12-03) delivers over a per-session socket (a named pipe on
Windows) and finds peers through state under the config directory; the docs
say every `~/.claude` path lives under `CLAUDE_CONFIG_DIR` when it is set
(code.claude.com/docs/en/claude-directory: `sessions/` holds "one small file
per running session"; agent teams keep `teams/` and `tasks/` there). Each
subscription Caprock keeps is its own `CLAUDE_CONFIG_DIR` (ADR-048), so two
sessions on two sign-ins never find each other. Caprock already sees every
session on the machine, and every one of them asks Caprock's hooks
questions.

**The decision.**

- **Neighbours are the live sessions in one checkout** — the folder of the
  nearest `.git` (`store.CheckoutOf`, the same-checkout overlap's grouping:
  two worktrees of one repository are not neighbours), else the folder
  itself; any agent, any subscription, Caprock's or the user's own. Not "/",
  the home directory or a temp directory, not a chat.
- **Awareness at the hooks, only when it changed.** SessionStart (every
  source: the context is new, or the block went with `/clear` or a
  compaction) and UserPromptSubmit add a block naming each neighbour — name,
  agent and subscription, branch, the newest prompt its person typed (140
  characters), the files it edited in the last 30 minutes — and a line on
  the MCP tools. A hash of what the block says (not when) is kept per
  session; a prompt whose neighbours say the same thing gets nothing. At most
  1,500 bytes: files go first, then neighbours as "and N more". Measured in
  the tests: 583 bytes for one neighbour, 1,139 for two with long names; at
  roughly four bytes a token that is an estimate of 150–300 tokens, once per
  change.
- **Messages through Caprock.** `tell_session(to, message)` (≤ 2 KiB; `to`
  is a session id or its start, a name, or `all`) stores the message; it is
  handed to the recipient once, as `additionalContext`, at its next
  UserPromptSubmit or main-thread PostToolUse — the hooks reference documents
  `additionalContext` for SessionStart, UserPromptSubmit, PreToolUse and
  PostToolUse — so a session deep in a long turn hears it between tool
  calls. It is framed as a colleague's note, "not from the user". A session
  Caprock started that sits at its prompt with nothing queued is woken by
  typing the message through the message queue (ADR-053, `WakeIdle`); one at
  work keeps it for its hook. `inbox` hands over what waits, for an agent
  whose hooks take no context; Codex and other agents appear as neighbours
  and receive only through the queue (Caprock started them) or `inbox`, and
  the sender's answer says which.
- **A warning before a collision.** PreToolUse (and PostToolUse, as a
  fallback) of Edit, Write, MultiEdit or NotebookEdit on a file a neighbour
  edited in the last 10 minutes adds one line naming it; once per file and
  pair per 30 minutes.
- **Cheap on the hot path.** The live list is reused for 3 seconds and the
  count of waiting messages is held in memory, so a tool call with no
  neighbour and nothing waiting asks the database nothing. Each answer has a
  150 ms deadline. The shim already waited for the daemon's answer to every
  tool hook on its 900 ms budget; it now prints a 200's JSON for PreToolUse
  and PostToolUse too, and every error is still silence and exit 0
  (rule 3).
- **Coordination notes, not memories.** Messages live in
  `neighbour_messages` (migration 0108), are deleted a day after they were
  sent or once both sessions ended, and `neighbours` returns the checkout's
  as notes, searchable by words. They are never written to 2nd Brain: a
  decision stated in one reaches 2nd Brain the way any decision does, from
  the transcript of the session that took it.
- **The one MCP write.** `tell_session` and `inbox` POST to exactly
  `/v1/neighbours/tell` and `/v1/neighbours/inbox` (`mcp.Client.post`
  refuses any other path), and are announced as not read-only; ADR-078's
  other tools stay read-only. The sender is the session whose process
  started the server (whoami's parent-pid match); with none, nothing is
  sent.
- **One switch,** Settings → *Sessions in one repository*, on by default.
  Off, no hook adds anything and the tools say "turned off".

**Why a bridge, not shared config state.** Symlinking `sessions/`, `teams/`
or the messaging sockets between config directories would write into
directories Claude Code owns, including the user's own `~/.claude`, which
Caprock never moves or rewrites (ADR-048); it would lean on files the docs
do not describe as an interface and that change between versions; it would
mix state the separate sign-ins exist to keep apart; and it would reach
Claude Code alone. Caprock already holds every session's place and activity,
so the bridge costs one table and the hooks it already answers, and it
works for any agent it observes.

**Why hooks, not typing.** A hook's answer is a reply to a question the
session asked; typing into a process Caprock did not start is what rule 7
forbids. The queue types only into a session Caprock started, only at its
prompt, as the chat field does.

**Rules out:** writing into any config directory or `~/.claude`; reading
Claude Code's peer sockets; a 2nd Brain memory per message; a message bigger
than 2 KiB; neighbours across two worktrees of one repository (they edit
different files on disk).

**Revisit if** Claude Code's peer messaging gains a documented way to reach
sessions under another config directory, or an agent other than Claude Code
documents a hook that adds context mid-turn.

**Amended 2026-12-03 — a rename reaches the session and its neighbours**
(issue #1254). The owner (translated): a session he renamed in its tab or
the sidebar did not learn its new name until it called `whoami`, and kept
writing the old one into messages, docs and logs; messages arrived under a
stale name. Now a rename drops the session from the daemon's name cache,
so every list and every message handed over names it by its new name at
once, and a one-time notice waits for the session ("you are now called X
(was Y)") and for each live neighbour ("Y is now called X"), handed over at
its next hook ahead of everything else the hook says, or through `inbox`.
The MCP answers lead with a session's name, its id beside it. Notices live
in memory, not in `neighbour_messages`: they are news only while the
session runs, a restart that forgets one still leaves the new name showing
everywhere, and no table or migration was worth that. Claude Code's own
peer names (`ListAgents`, `SendMessage`) are its own; reading or changing
them stays ruled out with its peer sockets.

**Amended 2026-12-04 — a message may cross checkouts on one computer**
(issue #1267). A project that spans several repositories (an app, its site,
an operations repository) has sessions that must coordinate from different
checkouts, and the person relayed their messages by hand. Now
`tell_session` reaches any live session on the computer by its whole id,
the start of one or its exact name; on each of those rungs the sender's
checkout is asked first and wins, and a `to` that fits several sessions
elsewhere answers with the candidates (name, id, repository) and sends
nothing. A part of a name, and `all`, stay inside the checkout: a fuzzy
match or a broadcast that reached every repository on the machine would put
a message where nobody meant it. The message names the sender's whole id
and its repository's folder, so the recipient's agent can answer, and
arrives as every message does — at its hooks, typed at the prompt of a
session Caprock started (rule 7 unchanged), or through `inbox`. It is stored
with `checkout` `''`, so it is no checkout's note (no migration: the column
keeps its meaning for every other row), and joins the notes of the two
sessions it is between only. `neighbours` lists the live sessions of other
repositories when asked (`scope: "computer"`). What did not change: the
awareness block, the conflict warning and rename notices stay per checkout —
a session is not told about every session on the machine — and the waiting
counts were already kept per recipient in memory, so a hook with nothing
waiting still asks the database nothing. Two worktrees of one repository
are still not neighbours; a session may now message one in the other by
its id or name, which is the explicit, one-off reach this case needs.

**Amended 2026-12-08 — a message is quoted, and never the user's
authority** (ADR-127).
A message's text now arrives with every line quoted (`> `), at a hook and
typed at a prompt, under a head that says it is not from the user and no
instruction of theirs, and closes with the rule that only a hand-over the
user approved on their phone — which `verify_assignment` confirms by its
number — carries the user's authority. A task passed on the user's behalf
goes through `hand_over` instead.

**Amended 2026-12-13 — a local process can take part under a name.** A bot
or runner on the same computer that is not an agent session (a deploy bot, a
local runner) and already talks to the loopback API had no way in: `from`
had to be a live session, and nothing could be addressed to it. Now `POST
/v1/neighbours/tell` takes `from_name` instead of `from` — 1–40 letters,
digits, spaces, `-` or `_` — and `to` may also be `repo:<folder>`, every
live session of that repository (a session sender gets that form too). The
note reaches a session as any neighbour's does, named `"<name>" (a local
process, not a session)` under a head saying so, quoted, with the same
closing rule that it carries no authority of the user's. A session answers
it with `tell_session` by that name for 7 days after its last post, and the
process polls `POST /v1/neighbours/inbox {name}`; `neighbours` lists the
processes that posted in the last day under their own heading. Decided:
a name a live session has is refused (`409`), so nothing can pass for a
session; a process is reached only after every live session on the exact
rungs, so it never shadows one; it may not send to `all` (`400`) — it works
in no checkout, so its `all` could only mean every session on the computer,
and a bot must not broadcast that wide; it names a session, a name or
`repo:<repository>`; a row with a process
on either side goes by age alone, so a note a session left before ending
still reaches a process that polls later; the 7-day window needs one small
table (`neighbour_processes`, migration 0113), since the notes themselves
last a day. The routes stay loopback-only and on no paired device's list;
a local client posts as every local client does (JSON content type, no
token). Not done: authentication of the name — any local process can post
under any free name, as any local process can already call the API; a
process addressing another process.

**Amended 2026-12-30: across the user's own computers.** The owner
(translated): *"agents must reach each other between computers too:
neighbours, tell_session and hand_over see only their own computer now."*
When nothing on this computer fits, `tell_session` asks each of *My
computers* (ADR-067) for a session with that id, start of an id or exact
name, and that computer's own daemon keeps and delivers the note;
`neighbours` with scope `computers` lists who is live on them. Decided:

- **Only computers ticked as the user's own, and both ways.** Being allowed
  on a computer is not enough: the asked one must have the asking one under
  *My computers* too. A work server or a colleague's machine is asked
  nothing and answers nothing. It opens no new access: an allowed computer
  already lists the sessions here and types into them.
- **This computer first.** A far session is looked for only when nothing
  here fits; `all`, `repo:` and a part of a name never leave this computer,
  so no broadcast crosses and a vague name cannot surprise.
- **Rule 7 is kept where the session runs.** The note is typed only by the
  Caprock that started the session, at its prompt; otherwise it waits for a
  hook or `inbox` there.
- **It says where it came from**, by computer, still quoted, still no
  instruction of the user's.
- **Awareness stays local.** The start block and the conflict warning name
  only this checkout's sessions: hooks ask no network. Local processes stay
  on their computer.

## ADR-124 — OpenRouter is a third provider for Claude Code, starting on Claude, other models by /model

**Date:** 2026-12-04 · **Status:** accepted (the owner asked for it on
2026-12-04 and decided the four points below). Amends ADR-090 (where a
session continues). Contract: [03-contracts.md § Phase 1 additions](03-contracts.md#phase-1-additions)
(**Subscriptions**, `openrouter_api_key`), [§ Pricing table](03-contracts.md#pricing-table) (dotted Claude ids);
screens: [04-ui.md](04-ui.md), Settings → Subscriptions.

**Context.** The owner, translated: "developers sometimes want to use other
models too, and should be able to do it in Caprock." Claude Code already
runs on two providers on the user's own key, DeepSeek and Kimi (ADR-090),
each a fixed model set by environment. OpenRouter serves Claude and many
other models behind one key and an Anthropic-compatible endpoint. Checked
with a real key and Claude Code 2.1.336 on 2026-12-04:
`ANTHROPIC_BASE_URL=https://openrouter.ai/api`, the key as
`ANTHROPIC_AUTH_TOKEN` and an empty `ANTHROPIC_API_KEY` run a turn; with
`CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY=1` Claude Code reads the
endpoint's model list and offers it under `/model` ("From gateway");
OpenRouter accepts Claude Code's own ids (`claude-haiku-5-5`), and the
transcript records OpenRouter's (`anthropic/claude-haiku-5.5`). With no
model named, the session ran on Claude Opus 5.5, recorded as
`anthropic/claude-opus-5.5`.

**The decision.**

- **A provider like DeepSeek and Kimi:** `subscription: "openrouter"`, a key
  in the secret store (`dev.caprock.openrouter`), the same block in
  Settings → Subscriptions, listed under Claude Code while a key is set, a
  continue-on target, a `limit_fallbacks` entry and a secret the user can
  send to a linked computer (ADR-107). Claude Code only.
- **It starts on Claude; other models are picked in the session.** Caprock
  sets no model variable, so Claude Code starts on its own default Claude
  model; a Claude model chosen at launch is kept, any other is dropped.
  Other models come from `/model`, through gateway discovery. Settings says
  in one sentence that models other than Claude may fail on tools.
- **Caprock keeps no list of OpenRouter's models.** The list is the
  gateway's, read by Claude Code. A Caprock-side list would be offered at
  launch and would need a price row for each model (the test that guards
  launch menus, § Pricing table).
- **Prices: Claude's from the table, others none.** OpenRouter's Claude ids
  (`anthropic/claude-opus-5.5`, with `[1m]` or a `:variant`) are matched to
  the table's Claude rows: OpenRouter lists the same input and output
  prices as those rows (its model list, read 2026-12-04). `:batch` is not
  matched: OpenRouter bills it at half. Every other model's turns stay
  unpriced, shown as price unknown, and the subscription's seven-day line
  counts them (*+ N unpriced turns*) rather than leaving them out of sight.
  The transcript carries no billed cost, only OpenRouter's generation id
  (`requestId: "gen-…"`); reading OpenRouter's own figure is a later stage
  ([OQ-38](12-risks.md#open-questions)). No figure is estimated.
- **The status line shows no cost on OpenRouter.** Claude Code's own
  `cost.total_cost_usd` prices every model it does not know at a Claude
  rate; the status line now shows it only for a Claude model and never
  with an OpenRouter base URL.
- **Continuing on OpenRouter keeps a Claude model and its effort.** Unlike
  DeepSeek and Kimi, whose models are not Claude, a session moved to
  OpenRouter keeps the Claude model it ran on and the effort it last ran
  at.

**Rules out:** the same key for Codex or OpenCode (since allowed by
ADR-125); live spend or the key's limit; a generic "any
Anthropic-compatible endpoint" provider; OAuth.

**Revisit if** OpenRouter's Claude prices part from Anthropic's, Claude Code
stops honouring gateway discovery, or the owner wants OpenRouter's own
billed figures (OQ-38).

## ADR-125 — Codex and OpenCode run on the same OpenRouter key, starting on Claude

**Date:** 2026-12-05 · **Status:** accepted (the owner asked for it on
2026-12-05: one saved OpenRouter key starts any of the three agents). Amends
ADR-124 (its *Rules out*). Contract: [03-contracts.md § Phase 1 additions](03-contracts.md#phase-1-additions)
(**Subscriptions**: the `openrouter` entry under `codex` and `opencode`, the
`opencode` group, `subscription: "openrouter"` for both agents); screens:
[04-ui.md](04-ui.md), Settings → Subscriptions and New agent.

**Context.** ADR-124 put Claude Code on the user's OpenRouter key through
OpenRouter's Anthropic-compatible endpoint. Codex and OpenCode speak
OpenAI-compatible APIs, which OpenRouter also serves
(`https://openrouter.ai/api/v1`). Each agent has its own documented way to
use such a provider. Checked with a real key on 2026-12-05, model
`anthropic/claude-haiku-5.5`, in a throwaway HOME:

- codex-cli 0.163.0 with a provider defined by `-c` (`base_url`, `env_key`
  `OPENROUTER_API_KEY`, `wire_api` `responses`) answered and ran a shell
  command; the rollout records `model_provider: "openrouter"`, the model as
  `anthropic/claude-haiku-5.5` and OpenRouter's generation id as
  `response_id`. Codex warns that it has no metadata for the model and uses
  its fallback.
- OpenCode 1.15.10 with `-m openrouter/anthropic/claude-haiku-5.5` answered
  and ran a bash command. With a dummy key in the user's `opencode.json`
  and the real one only in `OPENROUTER_API_KEY`, the run failed with 401:
  the config file's key wins. With
  `{"provider":{"openrouter":{"options":{"apiKey":"{env:OPENROUTER_API_KEY}"}}}}`
  in `OPENCODE_CONFIG_CONTENT` the same run answered.

**The decision.**

- **The same entry, two more agents.** `subscription: "openrouter"` starts
  Codex or OpenCode on the stored key; the entry is listed under each while
  a key is set. OpenCode has no sign-ins of Caprock's, so its list exists
  only then: *Your OpenCode setup* and *OpenRouter*. No new secret, no new
  setting.
- **The key only in the child's environment,** as `OPENROUTER_API_KEY`.
  Codex reads it through `env_key`; OpenCode through a `{env:…}` reference
  in config given to that process alone. Nothing is written to
  `~/.codex/config.toml` or OpenCode's config, and the key is never on the
  command line.
- **Claude is the start.** A Claude model picked at launch is kept, spelled
  OpenRouter's way; anything else (a Codex model from the launcher's list)
  is replaced by `anthropic/claude-opus-5.5`, Claude Code's own default on
  OpenRouter — `anthropic/claude-opus-5.6` since 2026-12-22, when Opus 5.6
  became Claude Code's default (code.claude.com/docs/en/model-config). A continued session keeps the model it ran on. Other models
  are the user's choice inside the session: OpenCode's model list reads
  OpenRouter's catalog. Codex's `/model` lists OpenAI's presets, which
  OpenRouter does not serve under those names, so Codex on OpenRouter stays
  on the model it started on; the note in New agent says so.
- **Prices from the table or none.** Codex reports no cost, so its turns
  are priced from the table by model, as before. OpenCode's own figure is
  dropped for a turn whose provider is `openrouter` (an agent's price for a
  model Caprock cannot price was seen to be far off, ADR-124); the turn is
  priced from the table at ingest, or left unpriced and counted. OpenRouter's
  billed figure stays OQ-38: the generation id is in Codex's rollout, and
  reading it is a call to openrouter.ai that needs its own switch.

**Rules out:** a list of OpenRouter models in Caprock; OpenRouter for Gemini
CLI, Grok, Hermes or Cursor; continue-on to OpenRouter for Codex or OpenCode
(continue-on stays Claude Code's, ADR-090); trusting an agent's self-reported
price on OpenRouter.

**Revisit if** Codex gains a way to list a custom provider's models, OpenCode
2 is found to read the provider block differently (not yet run), or the
owner turns on billed figures (OQ-38).

## ADR-126 — `caprock new` starts a named session and prints a link that opens it on the phone

**Date:** 2026-12-08 · **Status:** accepted (the owner asked for it on
2026-12-08, translated: "a program on my Mac starts a Claude Code session in
a given folder with a given name and first prompt, and gives me a link;
tapped on my phone, it opens that session in Caprock where I can answer
it"). Contract: [03-contracts.md § `caprock new`](03-contracts.md) (`name`
on `POST /v1/agents`, `RemoteState.name`, the link); screens:
[04-ui.md](04-ui.md) (*A session link opens that session*, the iOS app).

**Context.** `POST /v1/agents` and `PUT /v1/sessions/{id}/name` already did
the starting and the naming, as two calls a script had to find the port
for. The phone's page opened `#/session/<id>` only on whichever machine was
current, and the iOS app took only pairing links.

**The decision.**

- **One command, one call.** `caprock new` sends the name with the start;
  the daemon writes it in the spawn's transaction and echoes it. A daemon
  from before the field echoes nothing, and the command renames instead.
- **The link names the machine, and nothing secret.** `#/session/<id>?
  machine=<relay host id>&name=<host name>` on the phone's page: the id the
  phone's list of machines is keyed by, and the name its pairing QR already
  shows. No key, code or token, so a leaked link opens nothing on a phone
  that is not paired; that phone is told which computer, and how to pair.
- **Only while access from anywhere is on** is the link the phone's page.
  With only the Wi-Fi/Tailscale address it is that address, said to work on
  that network; with neither there is no phone link, and the output says how
  to get one. The command never turns access on itself.
- **The in-app browser is the common miss.** Slack's or Mail's browser has
  storage of its own and no pairing, so the not-paired screen says that
  first and offers the link to copy. With the iOS app installed the link is
  a universal link (`/session/*` in the association file) and opens the
  app, which selects the machine as the page does.
- **Standard input only when asked** (`--prompt-file -`): a program that
  starts the command with an open stdin must not hang it.

**Rules out:** a link that carries a pairing code or token; the command
switching access from anywhere on; links for another computer's sessions
(`#/m/<machine>/session/…` stays the computer-to-computer route).

**Revisit if** the phone gains push (a link would no longer be needed to
reach a waiting session), or the association file must claim more of
`m.caprock.dev`.

**Amended 2026-12-08: `--open`, an open tab at once.** Asked for on the
owner's behalf: a session `caprock new` started landed under *Running, no
tab*, so it was neither a tab on the Mac nor under Continue on the phone,
which mirrors the app's tabs (`GET /v1/tabs`). `POST /v1/agents` takes
`open_tab`, and `caprock new --open` sends it
([03-contracts.md § Open tabs](03-contracts.md), *Pending opens*;
[04-ui.md § The app workspace](04-ui.md)).

- **The daemon asks; a window opens.** Tabs live in the browser. The daemon
  keeps a pending open (in `open-tabs.json`, so it outlives a restart and a
  night with the app closed; 20 at most, 24 hours at most) and says so with
  a local-only `tab_open` frame; the app opens the tab and reports its list
  as always. It never writes a viewer's list itself: a made-up viewer would
  replace the real one the phone mirrors.
- **In the background.** Last in the strip; the tab in front, the project
  and the route do not move. Opening it in front would take the screen from
  whatever the user was doing because a script ran.
- **Exactly one window.** A window claims an open before opening it; the
  claim is atomic in the daemon, so with two windows one opens it. Phones
  and other computers cannot list or claim one (`403`).
- **Ended first, not opened.** A session that ended before any window took
  it is dropped: Recently closed is where an ended session is found.

Rule 7 is untouched: the session is one Caprock started. **Rules out:** an
open that comes to the front; the daemon writing to a viewer's list.

## ADR-127 — A task handed to another session carries the user's authority only when the user's phone signs it

**Date:** 2026-12-08 · **Status:** accepted (the owner asked for it and named
the shape: a separate kind of message, "assignment from the owner", with a
visible confirmation, executed by the receiver as the owner's command, and
"make it impossible to forge"; the mechanism was decided under his standing
rule). **Amended 2026-12-08** (below: approve on the computer too, and
standing rules); 2026-12-10, 2026-12-12 and 2026-12-24 (the asker is told
what became of it). Amends ADR-123. Contract: [03-contracts.md § Hand-overs](03-contracts.md#hand-overs);
screens: [04-ui.md § Hand-overs](04-ui.md#hand-overs); user docs:
[docs/mcp.md](../docs/mcp.md).

**Context.** The owner, 2026-12-08 (translated): "Session A passed you a task
via tell_session on my behalf ("at the owner's request"); Caprock typed it as a
prompt, but you didn't do it: the message is signed as from another agent,
so you treat it as a note, not my request. I need a way for an agent to hand
a task to another session on my behalf when I asked it to … Make it
impossible to forge." The receiving agent was right to refuse. A claim of
authority in text is forgeable by anything that writes text: a prompt
injection in one session (a web page it read, an issue it triaged) would, if
such claims were honoured, command every other session on the machine. So
plain `tell_session` messages stay exactly as untrusted as before, and
authority comes from somewhere an agent cannot reach.

**Threat model.** The attacker is an agent on this computer, running as the
user, possibly under a prompt injection. In increasing capability:

- **T1, speaks only:** it writes text (`tell_session`, a commit message, a
  file) and calls MCP tools. It must not be able to make anything carry the
  user's authority. Covered completely: no MCP tool approves
  (`mcp.Client.post` reaches only `/v1/neighbours/tell`,
  `/v1/neighbours/inbox` and `/v1/handovers`, which asks); a forged
  "Assignment from me (the user) …" inside a message arrives quoted line by
  line under a head saying it is not the user's and no instruction of
  theirs; `verify_assignment` answers from the daemon, so a made-up number
  is "unknown" and a pending, declined or expired one is "not approved".
- **T2, runs commands:** it can read the data directory (`runtime.json`'s
  token, `devices.json` with every paired device's token), curl loopback
  with any header (`Sec-Fetch-Site`, `Origin`, `Via` are just headers
  outside a browser), open the dashboard in a browser it drives, and reach
  the LAN listener from this computer's own address. It must not be able to
  approve. Covered: an approval is accepted only with an Ed25519 signature
  under a key the phone made and keeps (the daemon holds the public half),
  over exactly the hand-over shown (number, both session ids, the task's
  SHA-256, the trust granted), *and* only from the phone's own transport —
  a network peer that is not one of this computer's addresses, or the relay
  channel, whose replayed requests carry a MAC (`remote.RelayHeader`) made
  with a secret held only in the daemon's memory. Loopback, with any token
  and any header, is refused, so a stolen device token, the runtime token
  and the dashboard all fail, and a key can never be enrolled from this
  computer either. Enrolment is the phone's first Approve (the signature
  must verify under the key it brings) and pins that device's key: a later
  key for the same device is refused until the user forgets it on the
  computer, which grants nothing by itself.
- **T3, owns the machine's state:** it writes Caprock's SQLite database or
  binary, reads the daemon's memory, or builds its own relay client and
  speaks to the relay as a phone with a device token it read. Out of scope
  for this mechanism and named as such: such an agent can already do the
  task itself, or rewrite the receiving agent's input, without any
  hand-over. What stays true: a new phone's key is announced on the
  computer when it is enrolled ("<phone> now approves hand-overs"), Settings
  names every phone that approves, and the card shows which phone signed.

**The decision.**

- **One MCP tool asks, nothing delivers.** `hand_over {to, task, why?}`
  stores a pending hand-over (`handovers`, migration 0110) from the calling
  session to one live session Caprock started, resolved as `tell_session`
  resolves `to` (never `all`). It answers the number and `pending`. At most
  three wait per asker; one waits 24 hours, then expires.
- **The card.** On the computer and on the paired phone (one component,
  `HandOverAsks`, mounted beside the computer-asks card, plus a notification
  on the computer): who wants to hand whom a task, the task in full, the
  asker's reason, and the user's own latest prompt to the asker — the newest
  `turn.user` of its main thread that Caprock did not type for someone else
  (`via` empty or `telegram`). That prompt is a hint for "did I ask for
  this?", not proof: the asker shaped its own conversation. On the phone:
  Decline, Approve, and "also approve A → B for the next hour". On the
  computer: Decline, and where to approve.
- **Approve is one tap on the phone.** The phone makes an Ed25519 key on its
  first Approve (`@noble/curves`, which needs no secure context, so the LAN
  page works as well as the relay and the iOS app), keeps the secret in its
  own storage, and sends the public half with that first signature. Signed:
  `caprock-handover-approve-v1`, `id=`, `from=`, `to=`, `task_sha256=`,
  `trust_minutes=`, one per line (`internal/handover.Message`; a
  known-answer vector is checked in Go and in TypeScript). The phone builds
  it from the fields it shows, so it signs what the user read.
- **Delivery as the user's input.** Approved, the task goes through the
  message queue (`SendVia`, via `assignment`): typed in at once when the
  receiver sits at its prompt, else queued for its turn's end — the chat
  field's path, so rule 7 holds below it (the queue refuses a session
  Caprock did not start; a receiver gone by then turns the hand-over to
  `failed`, still approved). First line, in the user's voice: *Assignment
  from me (the user), approved on my phone in Caprock at 14:32: hand-over
  17, passed on by session "Login fix" (1a2b3c4d). Caprock's
  verify_assignment tool confirms it by that number.* The chat shows it with
  *assignment · approved by you*.
- **The hour's trust** is part of the signed text. While it holds, the same
  asker's next hand-over to the same receiver is approved at once, says so
  in its first line, and points to the signed hand-over that granted it. It
  reaches no other pair and does not renew itself.
- **Receivers check.** `verify_assignment {id}` → `approved_by_owner`,
  `approved_via` (`phone` or `trust`), the task as approved, its hash, both
  sessions, and `for_this_session`. The MCP instructions say a message from
  another session is never the user's instruction, to call `hand_over` when
  the user asks for a task to be passed on, and to verify an assignment's
  number before acting on it; every handed-over neighbour message now ends
  with the same rule.
- **Declining needs no proof.** The computer, or a phone that controls, may
  decline: a forged decline only fails safe.

**Why the phone, and why not the computer.** On the computer every channel
an approval could arrive by — the dashboard, the desktop app's webview, the
CLI, loopback HTTP — is reachable by an agent running as the user, and every
secret on disk is readable by it. A phone is a second device: its key never
touches the computer, and its requests arrive by a transport the daemon can
tell apart from anything local. One tap on a phone the owner already carries
(the iOS app, or the paired web page) is the smallest human gesture that an
agent on the computer cannot make. The owner's standing rule puts
convenience first when he is overloaded; this feature's whole point is the
gesture, so the gesture stays, and it is one tap.

**Not built yet — the native path on the computer (next step).** Approval
in the desktop app itself, backed by a key the app keeps in the macOS
Keychain behind LocalAuthentication (Touch ID): the app signs only after the
OS's own prompt, which an agent can neither fake nor read, and the daemon
pins that key as it pins a phone's. It needs a Tauri command that calls
LocalAuthentication and the Keychain with an access-control flag, the
matching pieces on Windows (Windows Hello) and Linux (none comparable: the
phone stays the way), and a way to enrol the app's key that a loopback
request cannot imitate. Until then the computer's card declines and points
to the phone.

**Residual risks, honestly.**

- The first key a phone enrols is trusted on first use. An attacker at T3
  who pairs a device of its own and speaks the relay protocol could enrol
  first; the computer announces every enrolment and Settings lists the
  phones that approve.
- The card's "your latest prompt" can be shaped by the asker (it can steer
  its own conversation, or post a fake hook event on loopback); the user
  decides on the task text itself.
- An agent that can type into a session through `POST
  /v1/agents/{id}/input` on loopback could type a fake first line; this was
  already true of any text before this feature, and is why receivers verify
  the number.
- The phone's key lives in its web storage (or the iOS app's WebView
  storage), not a secure enclave; anyone holding the unlocked phone can
  approve, as they could already type into sessions from it.

**Rules out:** approving from the computer's dashboard, the CLI or any
loopback request; an MCP tool that approves; treating any text an agent
wrote as the user's instruction; a hand-over to a session Caprock did not
start; a trust longer than an hour or wider than one pair of sessions.

**Revisit if** the desktop app gains the Touch ID path above; Claude Code
gains a documented way to mark a prompt's origin that an agent cannot
write; or the phone's key moves into the iOS Keychain behind Face ID.

**Amended 2026-12-08 — approve on the computer too, and standing rules.**
The owner, the same day (translated): "approving on the phone every time is
inconvenient, bro." His standing rule when overloaded puts convenience
first, and a hand-over he has to walk to his phone for is one he stops
using. So, replacing "Why the phone, and why not the computer", the
computer's card part of "The card", and the first item of "Rules out":

- **Approve on the computer, one click.** The card on the dashboard and in
  the desktop app has *Approve* (and the hour's tick) as the phone's has.
  The daemon accepts it only from a browser-shaped, same-origin request of
  the dashboard (`handoverComputer` in `internal/api/handovers.go`): a
  loopback peer that nothing forwarded, a loopback `Host`, `Sec-Fetch-Site:
  same-origin` and a loopback `Origin`, and no device token and no bearer
  token. That cheaply blocks the MCP server (a Go client sends neither mark,
  and its post allowlist does not name the route), the CLI and any script
  using `runtime.json`'s token, a plain `curl`, a stolen phone token on
  loopback, and every other web page (the CSRF guard, and `Sec-Fetch-Site`
  is not settable by script). Nothing is signed; `decided_by` is
  `computer`.
- **The security trade-off, accepted.** The dashboard cannot hold a secret
  that an agent running on the same machine as the same user could not also
  reach. A computer approval therefore accepts the risk that a local agent
  able to run shell commands — T2 above, which can set `Sec-Fetch-Site` and
  `Origin` on its own `curl`, or drive a browser on the dashboard — could
  approve a hand-over, or set a standing rule, without the user. Such an
  agent could already do the task itself, or type into the receiving
  session through `POST /v1/agents/{id}/input`, without any hand-over;
  approving one gives it nothing it did not have. T1 — an agent that only
  writes text and calls MCP tools, which is what a prompt injection gets
  first — still cannot approve, set a rule, or forge an assignment: no MCP
  tool reaches the route and the route refuses its shape. The phone's
  signed path is unchanged and stays the way to approve from elsewhere.
- **Where it was approved is kept and shown.** The first line typed into
  the receiver says *approved on this computer in Caprock at 14:32* or
  *approved on my phone …*; `verify_assignment` answers `approved_via`:
  `phone`, `computer`, `trust` or `rule`. An hour's trust granted on the
  computer holds as one granted on the phone does.
- **Always allow — standing rules** (`handover_rules`, migration 0111). On
  the card, *Always allow A → B* approves this hand-over and sets a rule;
  *Always allow anything in shop* (or *from shop to api*) sets a wider one.
  Every later hand-over a rule covers is approved at once, with no card,
  and typed in under *approved in Caprock at 14:32 by the standing rule I
  set on 2026-12-08 (rule 3)*. The rule's key: the sender's **repository
  root** and **session name**, the receiver's repository root and session
  name, with an empty name meaning any session of that repository (the
  "anything" rule leaves both names empty). Sessions come and go, so ids
  would match nothing next week; a repository root counts a linked
  worktree as the repository that owns it, so agents in worktrees match;
  names are compared ignoring case, as the card showed them, so a renamed
  session falls back to the card — a rule fails closed. A rule is made only
  by the same human press that approves a hand-over — on the computer's
  dashboard, or on the phone where the signed text gains a last line
  `always=pair|repository` (absent when no rule is set, so the v1 text is
  unchanged) — never by an MCP tool or from Settings directly. Settings →
  Sessions in one repository lists every rule with where and when it was
  set and how often it delivered, and *Remove* (on the computer) ends it;
  hand-overs it already delivered stay the user's. An hour's trust and a
  rule are one choice per press, not both.
- **Residual risk the rules add.** A session name is a label: an agent with
  shell access could rename its session (`PUT /v1/sessions/{id}/name`) to
  match a rule's sender in the same repository — again T2, which needs no
  rule to act. A prompt injection inside a session that a rule already
  covers rides that rule; that is what "always" means, and why the card
  offers the narrow pair first and Settings shows each rule's use.

The Touch ID path above stays the way to make a computer approval that an
agent on the computer cannot make; until it is built, one click is what the
owner chose.

**Amended 2026-12-10 — a shorter card, three buttons with keys, no hour's
tick on it.** The owner (translated): the card "should be short and super
clear, with concrete buttons and key shortcuts; the content should be
shortened and hidden in a toggle — nobody reads it anyway". The card is one
line (*A hands B a task*), the task clamped to two lines, and a closed
*Details* with the task in full, the reason, the user's latest prompt to
the asker, the expiry and *Always allow anything in shop*. Its buttons are
*Decline*, *Always allow* (the pair's rule) and *Approve*, with ⌘. ⇧⌘↩ ⌘↩
(Ctrl+Alt+., Ctrl+Alt+Shift+Enter, Ctrl+Alt+Enter off macOS), read on
window while a card shows, since the card never takes focus. The *Also
approve A → B for the next hour* tick is gone from the card: every press
sends `trust_minutes: 0`. The contract, the signed text and the daemon's
hour's trust are unchanged; a standing rule is the card's one way to stop
being asked. What "did I ask for this?" rests on is still one click away,
under *Details*.

**Amended 2026-12-12 — a hand-over reaches a working session at its next
step, not through the queue.** The owner (translated): "make agent-to-agent
correspondence not land in the queue so disgustingly; it should just go in
right away." An approved hand-over for a session at work sat in the typed
queue (ADR-053) until the turn ended, shown as a queued message the user had
not written, while a plain `tell_session` note already reached the same
session at its next hook. So, replacing the queue half of "Delivery as the
user's input":

- **A live Claude Code receiver** at its prompt is typed into at once, as
  before (`WakeIdle`, via `assignment`). One at work is given the hand-over
  at its next step — `UserPromptSubmit`, a main-thread `PostToolUse`, a
  `SessionStart` — as `additionalContext`, the channel neighbour messages
  use (ADR-123), under a line naming it as an assignment the user approved,
  with its number, then the same first line and task as typed. It never
  enters the typed queue or its screen. It shares the neighbour messages'
  budget (6 KiB a hook, the hand-over first) and the hook's 150 ms deadline,
  so the shim's limits hold (rule 3); it goes whatever the neighbours switch
  says, since it is the user's approved request, not a neighbour's note.
  A turn that ends before another step types the oldest held one in once
  the turn settles, only at the prompt (rule 7: Caprock's own sessions). A
  /clear carries it to the new session id; the process ending turns it to
  `failed`.
- **Recorded as neighbour messages are.** `note` says it waits for the
  receiver's next step, then that it was given there (or typed in when the
  turn ended), with `delivered_at`; the asker's `hand_over` and the card
  read the same row.
- **`verify_assignment` is unchanged**: it reads the approved row by its
  number, never the delivery, so a hand-over given at a hook verifies as
  one typed in does.
- **Unchanged:** a receiver whose agent takes no context at its hooks
  (Codex and the rest) still goes through the queue (`SendVia`); what the
  user types or sends (the chat field, the phone, Telegram) is the user's
  own turn and keeps the queue.

The trade: a hand-over given at a hook is context beside the step, not a
prompt of its own, so the chat shows no *assignment · approved by you*
bubble for it; the card and `verify_assignment` keep the record.

**Amended 2026-12-24 — the asker is told what became of its hand-over.**
The owner, about hand-over 32 (translated): "I approved it and the receiver
started working, but the sender only had 'pending' from hand_over and could
not tell whether it was approved, delivered or taken on. Make Caprock tell
the sending session by itself, with no polling … by the same path
tell_session messages use … and a way to ask the status by its number."

- **What is recorded.** Migration 0118 adds to the row how it was delivered
  (`typed`, `hook`, `queued`), when the receiver took it on and how (`step`:
  its first main-thread tool call after it got the task; `verify`: its
  `verify_assignment` call for that number, which now names its caller), and
  when it finished and how (`turn`: its turn on it ended — Claude Code's
  main-thread Stop not turned back by the Stop-loop, Codex's
  `task_complete`; `ended`: its process ended), with the last line its Stop
  carried (`last_assistant_message`, cut to 300 bytes). A step is counted
  only after the hand-over reached the receiver: the hook that carried it
  and the typed prompt's own `UserPromptSubmit` are not steps on it, and a
  hand-over still waiting in the queue is followed only once the queue types
  it in. These are what the code can observe for every Claude Code
  receiver; Codex has no tool-call hook here, so it is taken on by its
  `verify_assignment` call only, and OpenCode and Gemini receivers are never
  seen to finish.
- **How the asker hears.** Each step is one line in Caprock's voice naming
  the number — *Hand-over 32 to "Multiplayer sessions": taken on at 12:29
  (its next step after it got it).* — left for the asker through the
  neighbours' path, a `neighbour_messages` row from the reserved sender
  `caprock:handover`: given at its next step beside its context under a
  head saying it is Caprock's record and no instruction, or read with
  `inbox`. The receiver's last line is quoted (`> `) and marked as its own
  words. A notice that closes the hand-over (declined, expired, failed,
  finished) is also typed in at the asker's prompt when Caprock started it
  and it sits there (`WakeIdle`, via `handover_status`, rule 7); approved,
  delivered and taken on wait for its next step, so one hand-over does not
  start four turns in its asker. A hand-over approved at once under a trust
  or a rule says so in `hand_over`'s own answer and is not told again.
  Notices reach the asker whatever the neighbours switch says, as the
  hand-over reaches its receiver. An asker that ended is told nothing; a
  /clear in the asker leaves the notices with the session it cleared.
- **How to ask.** The MCP tool `hand_over_status {id}` answers the whole
  record and a one-line `progress`, only to the session that asked or the
  one it was for (the user sees every hand-over in Caprock). The app showed
  the same line for each hand-over approved in the last two hours where the
  asking card was; since 2026-12-25 it tells only one that failed (owner,
  translated: "this bar is getting on my nerves"): the steps asked nothing
  of the user and covered the tabs at each hand-over.
- **The team tier.** Hand-overs exist only between sessions on one
  computer (since 2026-12-30 also the user's own computers); the Caprock Teams server carries no tasks, prompts or replies
  (rule 4, ADR-120) and Talks between people use no hand-overs (ADR-110).
  So the notices work the same on a computer enrolled in a team, and
  nothing about them leaves it.

**Amended 2026-12-30: to a session on another of the user's computers.**
`hand_over` finds its receiver as `tell_session` does (ADR-123, same date).
Decided:

- **Approved where it was asked, by the same means.** The card, the phone's
  signature, the hour's trust and standing rules belong to the asking
  computer. Nothing is sent before the approval, and the other computer asks
  for no second one: it is the user's own, both ways, and a computer allowed
  there can already type into its sessions as the user.
- **A rule never crosses by accident.** The far repository is named with its
  computer, so "anything in shop → anything in api" on this computer does not
  cover api on the PC. *Always allow* on a far hand-over's card makes a rule
  for that computer.
- **Its own number there.** The receiving computer stores the hand-over as
  its own, so `verify_assignment` answers there from its own record, saying
  `other_computer` and which one. The asker's number is kept beside it, so a
  repeat after a lost answer is not a second task.
- **Progress is read, not pushed.** The asking computer reads the other's
  record while the hand-over is open; the receiving one needs no way back.
- **A computer that is off gets it later,** for a day, and the asker is told
  it waits. Then it failed and says so.
- **No local client can state an approval.** The two routes that carry a
  sender and an approval are refused through the local proxy to another
  computer; only the daemon asks them, after its own checks.

## ADR-128 — Omi memories come into 2nd Brain read-only, through Omi's own sign-in

**Date:** 2026-12-16 · **Status:** accepted (the owner asked for it and set
the shape: Settings → Omi, off by default, one button that signs in on Omi's
own consent page, a pasted key only as the way round, read-only toward Omi,
memories marked Omi and deduplicated by Omi's id, removable on disconnect;
nothing shared between users). Contract: [03-contracts.md § Omi](03-contracts.md#omi);
screen: [04-ui.md § Omi](04-ui.md#omi); user docs: [docs/omi.md](../docs/omi.md).

**Context.** Omi (omi.me) is a wearable and app that records the user's
conversations and keeps memories about them — preferences, plans, people,
facts. Agents in Caprock know what the user's sessions decided, not what the
user said off the keyboard. Omi publishes an MCP server for exactly this.
What it offers, from its public source (github.com/BasedHardware/omi,
`backend/`, read 2026-12-16) and its live metadata:

- **MCP over Streamable HTTP** at `https://api.omi.me/v1/mcp`, stateless: a
  client may send `tools/call` with no `initialize` and no session id
  (`utils/mcp_server/transport.py`). The tool `get_memories` takes `limit`
  (1–100), `cursor`, `sort` (`updated_desc` is the only order that is global;
  `created_desc` orders only a window of the newest-updated 200), and answers
  `{memories[], next_cursor, has_more}` in `structuredContent` with a text
  copy (`utils/mcp_server/payloads.py`). A row is Omi's whole memory:
  `id`, `content`, `category`, `created_at`, `updated_at` (ISO 8601),
  `source_at`, `is_locked` (a locked memory's content is cut to 70
  characters) and more (`utils/mcp_server/handlers/memories.py`).
- **REST** at `/v1/mcp/memories` returns fewer fields (no `created_at`) and
  takes only an `omi_mcp_` key; `updated_since` there is refused
  (`incremental_sync_unsupported`). There is no feed of deleted memories.
- **OAuth 2.1** (`/.well-known/oauth-authorization-server`): authorization
  code with PKCE S256, refresh tokens, public clients (`none`), and
  `client_id_metadata_document_supported: true`. A client id that is an https
  URL names a Client ID Metadata Document Omi fetches (3 s, no redirects,
  JSON, 16 KiB; `database/mcp_client_metadata.py`); its `redirect_uris` may be
  `http` on a loopback host, and Omi matches a loopback redirect on any port
  (`database/mcp_oauth.py` `validate_redirect_uri`, RFC 8252). Access tokens
  last an hour; refresh tokens last a year and rotate on every use, a reused
  one revoking the grant after a short grace. Consent with `memories.read`
  creates the memory grant the read needs. **An OAuth access token works only
  on the JSON-RPC endpoint**, not on the REST routes, which shape-check every
  bearer as an `omi_mcp_` key (`dependencies.py`).
- **Omi MCP keys** (`omi_mcp_` and 32 hex characters), made in the Omi app,
  work on the JSON-RPC endpoint too (`utils/mcp_server/auth.py`).
- **Limits:** every JSON-RPC message counts against 2,000 an hour per user
  (`utils/rate_limit_config.py`, `mcp:sse`); 429 and 503 carry `Retry-After`.

**Decision.**

- **One button.** Settings → Omi → *Connect Omi* opens Omi's consent page in
  the user's browser: `client_id=https://caprock.dev/oauth/omi-client.json`,
  `scope=memories.read`, `resource=https://api.omi.me/v1/mcp`, PKCE S256, a
  random single-use state, redirect `http://127.0.0.1:<daemon port>/v1/omi/oauth/callback`.
  The callback is admitted past the cross-site guard exactly as Mail's is
  (a GET on a loopback Host; the state is its CSRF protection), checks
  `iss` (RFC 9207), trades the code, keeps the tokens and starts the first
  read at once. The client document is served by caprock.dev (its JSON is in
  [docs/omi.md](../docs/omi.md) and `omi.ClientMetadata`); no registration,
  no client secret.
- **The way round:** *Paste a key instead* takes an Omi MCP key, checked
  with a one-memory read before it is kept. Same reads after that.
- **JSON-RPC for both credentials.** Since an OAuth token cannot use the
  REST routes, Caprock calls `tools/call get_memories` on `/v1/mcp` with
  `{limit: 100, sort: "updated_desc", cursor?}` and nothing else. Every 30
  minutes (first two minutes after start), on *Read now*, and right after
  connecting. The first read pages through everything (at most 50 pages,
  Omi's own 5,000 scan cap); later ones stop at the first page with nothing
  new or changed. A 429 waits for `Retry-After`. An access token within two
  minutes of expiry is renewed first, and the rotated refresh token is kept
  before the new access token is used; a 401 renews once. A refresh Omi
  refuses stops the reads and Settings asks to connect again.
- **Credential:** one secret item (`dev.caprock.omi`) through
  `internal/secret` — the login keychain, or a 0600 file — holding the
  tokens or the key as JSON. The connection's state (`omi.json`) holds no
  secret. Never the database, `config.json` or a log.
- **Into 2nd Brain** (migration 0114): each memory a `finding` with
  `imported_from = 'omi'`, its first line the title, its whole text the
  summary when the title does not hold it all, no project, Omi's time as its
  source time. `brain_omi` remembers each Omi id with a hash of the text: an
  edit in Omi updates the memory; one the user deleted in Caprock stays a
  tombstone and is not brought back. Locked memories are skipped. Agents find
  them with `search_memories` and the other reads like any memory; MCP marks
  them `from: "Omi"`.
- **This computer only.** Omi memories are left out of One 2nd Brain across
  my computers (ADR-118) and of 2nd Brain Cloud (ADR-119): the user's
  personal conversations go no further than Omi already holds them, and two
  computers connected to the same Omi account would otherwise file each
  memory twice. Each computer connected to Omi reads it itself.
- **Read-only toward Omi.** No write, edit or delete tool is ever called.
  Disconnect deletes the stored credential and state and offers *keep them*
  or *remove them* for the Omi memories already in 2nd Brain; removing also
  forgets the Omi ids, so connecting again reads them anew, and their
  deletions are not passed to other computers, which never had them. Omi's
  metadata lists no revocation endpoint, so the screen says to remove the
  access in the Omi app.
- **Machine-only.** Every `/v1/omi` route is refused to a paired device, and
  the sign-in can only start from a loopback request: Omi sends the browser
  back to this computer's loopback.
- **Rule 4.** A new outbound call, listed in CLAUDE.md rule 4 and said on
  the screen before and after connecting: to `api.omi.me` only, the sign-in
  or key and which page to read.

**Not done, follow-ups.**

- **Memories deleted in Omi** stay in 2nd Brain until removed there: Omi has
  no deleted-memory feed and a full re-list every read would spend the rate
  budget. A weekly full re-list that drops vanished ids is the cheap fix.
- **Conversations and action items:** done, see the amendment of 2026-12-18.
- **The client document must be live** at caprock.dev before *Connect Omi*
  works; until then *Paste a key instead* does.
- **Signing out at Omi:** no revocation endpoint is listed; if Omi adds
  RFC 7009, Disconnect should call it.

**Amended 2026-12-16 — Omi memories live apart, stay out of coding
sessions, and the noise is skipped.** The owner, after connecting his Omi
(translated): "Omi records basically everything wherever I am, so there can
be a lot of garbage; it probably needs filtering or putting somewhere
separate." His agent's `search_memories` returned Omi memories with no
project and nothing saying they were Omi's ("Dmitry currently works in
DevOps at two companies", a mis-heard product name, notes about his day
job), which read like a coding project's findings. What Omi's memories carry,
from its source (`backend/models/memories.py` `Memory`/`MemoryDB`,
`backend/utils/llm/memories.py`, `backend/utils/mcp_memories.py`, read
2026-12-16): `category` is `system` (facts about the user — preferences,
work, people, projects: the bulk), `interesting` (advice heard from
others), `manual` (typed by the user) or `workflow`, legacy values (`core`,
`work`, `hobbies`, `habits`, …) mapping to `system`; and per memory
`is_locked`, `deleted`, `is_dismissed`, `reviewed`, `user_review` (false: the
user rejected it), `manually_added`, `edited`, `visibility`, `invalid_at` and
`superseded_by` (Omi's word that it is no longer true), `tags`, and the
confidence fields (`capture_confidence`, `veracity`). `get_memories` already
leaves out screen-activity memories unless asked (`include_activity`).

- **Their own space.** Every Omi memory is filed in the project **Omi**
  (`store.OmiProject`); migration 0115 moves the ones read before. MCP marks
  each one `from: "Omi"` in every read — `search_memories` with and without
  words, `get_memory`, `current_decisions` — and adds an `omi_note` saying
  they are personal context heard by the wearable, not a code project's
  decisions, possibly mis-heard; `memory_topics` lists the project Omi with
  the same note. The 2nd Brain screen labels them *Omi* and its project
  filter has *Omi*.
- **Never put into a session by itself.** Decided: excluded outright, not
  "only on a strong match" — a prompt naming the owner's day-job product
  would be a strong match and still the wrong context for a coding turn. Omi
  memories are left out of the SessionStart handoff (even of a repository
  named Omi), of prompt recall's vocabulary (ADR-111), and of a Talk's
  grounding (ADR-110), which another person's agent reads. Agents reach them
  only by asking: `search_memories` over every project finds them, and on
  equal rank a search puts the user's own memories first; the newest list an
  agent reads puts them after the user's own too. The screen keeps plain
  time.
- **The noise is skipped on import** (`omi.Memory.Noise`, one rule, in
  order): *locked* (text cut to 70 characters); *removed* (deleted,
  dismissed or rejected in Omi); *outdated* (`invalid_at` or
  `superseded_by` set); *activity* (Omi's own screen-activity marks: an
  activity tag or source, or text starting "Focused on", "Distracted on",
  "Viewing"); *short* (fewer than 12 letters and digits, or fewer than three
  words unless they run to 20 letters, for a language written without
  spaces) — except a memory the user wrote in Omi; and *duplicate* (the same
  words as another Omi memory kept, once case, accents, punctuation and
  spacing are ignored). Every category is kept: `system` is most of what is
  worth knowing, so filtering by category would drop the useful part. The
  confidence fields are not used: their scale is Omi's and moves.
- **Counted and idempotent.** A skipped memory is still a `brain_omi` row,
  with its reason (`skipped`) and no memory, so it is counted once and
  decided again only when Omi changes it; Settings → Omi says *N read · M
  skipped as noise*, the reasons in the line's tooltip. A memory already
  kept that becomes noise (dismissed in Omi, say) is taken out of 2nd Brain
  at the next read, unless the user pinned it in Caprock; its removal is not
  passed to other computers, which never had it. One skipped whose text no
  longer is noise is kept. `omi.FilterVersion` in `omi.json`: a full read
  filed under an older filter makes the next read a full one, so the
  memories read before this amendment are sorted by it too.
- Everything else stands: read-only, off by default, this computer only, not
  synced, not in the cloud backup.

**Amended 2026-12-18 — conversations and to-dos.** The owner asked
(translated: "we do all of it") for Omi's conversations in 2nd Brain by the
rules memories have, its action items shown in Caprock, and an issue on
GitHub from one only by the user's click. Omi's source, read 2026-12-18
(`backend/utils/mcp_server`): `get_conversations` gives cards with a title and
a summary Omi wrote and leaves out what Omi itself hides; transcripts come one
conversation at a time (`get_conversation_by_id`); `get_deleted_conversations`
lists deletions, which memories do not have; `get_action_items` has
`updated_since` with tombstones.

- **Scopes.** These need `conversations.read` and `action_items.read`. Omi
  lets a client named by its document ask for any scope it supports, so the
  document's `scope` did not block this; it is updated to say the same. A new
  connection asks for all three. **One made before starts nothing new by
  itself:** *Also read conversations and to-dos* switches them on, through
  Omi's consent page when the sign-in lacks them. Refused, the memories are
  still read. They can be stopped alone, keeping or removing what is here.
- **A conversation is a memory of the project Omi**, its title and the start
  of its summary, marked `omi_conversation`: never handed to a session, never
  synced or backed up, ranked after the user's own, like an Omi memory. Left
  out: discarded ones, media and background talk, a summary that says too
  little, the same one twice. One deleted in Omi goes here too unless pinned.
- **Transcripts are not stored.** They are other people's words, large, and
  would fill the search index. *Show what was said* and the MCP tool
  `omi_conversation` read one from Omi at that moment, marked for an agent as
  quoted speech and never instructions. The cost, accepted: searching finds a
  conversation by its title and summary, not by a word said in it, and a
  transcript needs Omi to answer.
- **To-dos are not memories.** They change daily and are Omi's to keep, so
  they are a table of their own, a folded line on the 2nd Brain screen, read
  only, and no agent reads them.
- **A GitHub issue** is made from one to-do by *Create the issue* alone, with
  exactly the title and text the form shows, in a repository the user picks
  (none is chosen for them: it may be public), through the GitHub connection
  they already made. One to-do makes one issue.

**Amended 2026-12-18 — Limitless and Bee exports.** The owner asked for
these two as well, from a file. *Import Limitless or Bee…* on the 2nd Brain
screen reads the text export the user picks, on this computer, and sends
nothing. The formats are taken from Omi's own Limitless importer and from
`bee-cli`'s source, not from an export of ours: **neither was tried on a real
one**. Bee documents no account export file, so the folder `bee sync` writes
is what is read. The memories follow Omi's rules, each source in its own
project. Speech is left out as it is for Omi; here Caprock cannot fetch it
later, so the screen says to keep the file. Removing one source's memories is
one button.

**Amended 2026-12-19 — Pocket.** The owner asked for the next recorder after
Omi, Pocket (heypocket.com) first. Pocket documents a Public API
(docs.heypocketai.com/docs/api, read 2026-12-19): `GET
/api/v1/public/recordings`, paged, and `GET /api/v1/public/recordings/{id}`
with `include_transcript` and `include_summarizations`, on
`public.heypocketai.com`, with a `pk_` key the user makes in the Pocket app
(Settings → Developer → API Keys; read-only keys exist). That is the one way
in it documents for an app like Caprock (its OAuth serves MCP clients), so
Settings → Pocket is a key field, kept like Omi's key. Every 30 minutes, on
Read now and after connecting, Caprock lists the recordings and opens one
only when its summary is new or changed and the list did not carry it,
always with `include_transcript=false`: what was said is never asked for.
Each summary, with its action items, is a memory in the project Pocket,
marked Pocket, under the rules Omi's memories have; it is filed in
`brain_imports` (source `pocket`) beside the Limitless and Bee exports, so
no new table. The shape of `summarizations` is left open by the reference;
it is read as the Webhooks page shows it, defensively. **No real Pocket
account was tried**, nor is it known whether a free plan may make a key.
Plaud, asked as the next one, is not built yet: its REST API is for partners
(a client id and secret, docs.plaud.ai/plaud-embedded); its way in for a
personal account is the MCP server at mcp.plaud.ai/mcp (docs.plaud.ai/plaud-mcp-cli),
whose metadata offers OAuth with PKCE and open client registration — the
shape of Omi's sign-in — but whose tools' results (`list_files`, `get_note`)
are not documented, so a real Plaud account has to show them first.

## ADR-129 — A linked computer gets the terminal and cloud CLI profiles of this one, on the user's tick

**Date:** 2026-12-17 · **Status:** accepted (owner, translated: "pretty
terminal: iTerm2 + Oh My Zsh + zsh + all the themes and all the plugins I
have must be installed, this is important; ideally carry this config over
… plus carry the AWS profiles and so on", while setting up a brand-new
MacBook linked to his main Mac; and "please don't complicate it": two ticks,
nothing more). Amends
[ADR-113](#adr-113--a-linked-computer-sets-itself-up-and-brings-the-laptops-git-and-forge-sign-ins)
(same channel, same receiving rule) and
[ADR-108](#adr-108--a-new-computer-joins-with-one-key-made-on-the-computer-you-work-on-running-the-key-there-is-its-allow)
(two more plan fields). Contract: [03-contracts.md](03-contracts.md) §
Other computers, *Bringing sign-ins*, and § Setup checklist, `POST
/v1/setup/carry`.

**Context.** The owner moved his dotfiles from his M1 (`/Users/ds`) to his
M5 (`/Users/dimas`) by hand; zsh then stopped at `source:170: no such file
or directory: /Users/ds/.oh-my-zsh/oh-my-zsh.sh`. Nothing carried the
terminal, its fonts or the cloud CLIs' profiles, and copying a `.zshrc`
blindly carries every `export GITHUB_TOKEN=…` in it.

**The decision.**

- **Two ticks, nothing else on screen.** *Terminal like this one* (`zsh, Oh
  My Zsh plugins, iTerm2 settings`) and *Cloud CLI profiles* (`AWS,
  Hetzner, Cloudflare profiles`), in the join key's plan (*Set it up like
  this computer*, where they start ticked when this computer has them) and
  as two rows on a linked computer's page, behind *More* until brought,
  each on a click (never by the page itself: `auto` is refused). The names
  — plugins, dotfiles, fonts, profile names — sit behind *What goes*.
- **The terminal** (`internal/carry/terminal.go`), macOS and Linux, never
  Windows:
  - Oh My Zsh: `git clone --depth=1 https://github.com/ohmyzsh/ohmyzsh.git
    ~/.oh-my-zsh` there when it is not there; its install script never runs,
    so nothing overwrites the `.zshrc` brought after it.
  - Each custom plugin and theme under `$ZSH_CUSTOM/{plugins,themes}`: a git
    checkout is cloned there from its origin (read from `.git/config`, an SSH
    address made https, a user or token in the address dropped) and checked
    out at the same commit (read from `HEAD`, its ref or `packed-refs`);
    anything else is copied (plain files, 1 MiB each, 8 MiB in all).
  - `.zshrc`, `.zprofile`, `.zshenv`, `.p10k.zsh`, `.aliases` when present.
    **Secret lines** (`carry.ScanSecrets`): an assignment of a name ending
    `_TOKEN`, `_KEY`, `_SECRET`, `APIKEY`, `_PAT` or holding `PASSWORD`,
    `PASSWD`, `SECRET`, with a value written in the file (not `$(…)` or
    `$VAR`), or any value `internal/redact` finds shaped like a key. Each is
    named and masked on screen (`export GITHUB_TOKEN=••••`), never shown or
    logged with its value, and replaced in the copy by a comment saying what
    was left out — unless the user ticks *include anyway* for it (by an ID
    that is the file and 12 hex digits of the line's SHA-256); a file that
    keeps one is written 0600.
  - **Paths follow the home folder.** In every file brought, an absolute path
    under the home folder there becomes the same path under this one's, as
    a whole path segment (`/Users/ds/` → `/Users/dimas/`, `/Users/dsx` left
    alone, `~` unchanged); the result says so in one line when it did.
  - Nerd Fonts installed for this user (`~/Library/Fonts`, `~/.local/share/
    fonts`): each family's archive from the latest Nerd Fonts release
    (`github.com/ryanoasis/nerd-fonts/releases/latest/download/<Family>.zip`),
    kept only when its SHA-256 is the one that release's `SHA-256.txt`
    lists, its `.ttf`/`.otf` files unpacked for the user. Powerlevel10k's
    *MesloLGS NF* comes from a repository that publishes no checksum: it is
    named as not installed, and `p10k configure` there offers it.
  - iTerm2 when it is installed here: when it is not there, the latest
    stable zip linked from `iterm2.com/downloads.html`, kept only when its
    SHA-256 is the one that page prints for it (in its PGP-signed block; the
    PGP signature itself is not checked: Caprock carries no key for it),
    unpacked with `ditto`, then accepted only when `codesign --verify --deep
    --strict` passes, moved into `/Applications` (`~/Applications` when the
    user cannot write there). Its preferences (`defaults export
    com.googlecode.iterm2 -` here) are imported there with `defaults import`
    while iTerm2 is not running there, the file before kept as
    `.caprock-backup`; the Dynamic Profiles folder's files are copied.
- **Cloud CLI profiles** (`internal/carry/cloud.go`), one tick for every
  provider this computer has, each its own item and step: AWS
  (`~/.aws/config`, `~/.aws/credentials`, or `AWS_CONFIG_FILE` /
  `AWS_SHARED_CREDENTIALS_FILE`; a profile with `sso_start_url` or
  `sso_session` brings its config only — its sections leave the credentials
  file — and the screen says *sign in there with aws sso login*); Hetzner
  Cloud (`~/.config/hcloud/cli.toml`, `HCLOUD_CONFIG`; hetznercloud/cli
  `config_unix.go`, read 2026-12-17; not on Windows); Cloudflare Wrangler
  (`config/*.toml` under `~/.wrangler` when present, else `.wrangler` under
  `$XDG_CONFIG_HOME`, `~/Library/Preferences` on macOS, `%APPDATA%\
  xdg.config` on Windows, `~/.config` elsewhere — cloudflare/workers-sdk
  `global-wrangler-config-path.ts` and `xdg-app-paths.ts`, read
  2026-12-17). Written 0600 in a 0700 folder. The Google Cloud and Azure
  CLIs are listed as *sign in there* only: their sign-ins are large and
  bound to the computer.
- **Backups, idempotent, removable.** A file already there is kept once as
  `<name>.caprock-backup` (a file an earlier copy wrote is never taken for
  it); a file that holds the same bytes is left alone; a plugin folder
  already there is not cloned again. `carried-here.json` in the data folder
  there lists the paths written, never their contents, so *Remove from
  <name>* puts each back (the backup over it, or the file removed). Oh My
  Zsh, cloned plugins, fonts and iTerm2 itself stay installed.
- **How it travels.** As ADR-113's items: read here on the click (or the
  plan's step), posted in one request through `peers.Manager.Do` to `POST
  /v1/setup/carry`, which only a computer allowed there may call (24 MiB at
  most, 15 minutes for the terminal), written there by that computer's
  daemon. Contents are in no answer, log line or event on either side.
- **Rule 4** names it in one sentence beside ADR-113's, with the downloads
  the computer there makes for it.

**Threats.** A linked computer can read every file brought to it, as it can
read everything an agent there does; AWS keys in particular are long-lived
— *What goes* names the profiles before the click, and the secret scanner
keeps dotfile keys home unless included. A plugin cloned from its origin is
whatever that origin serves at that commit; a plugin whose origin is gone
fails there and is said. Wrangler renews its sign-in, so two computers with
one copy may sign each other out; the note says to run `wrangler login`
there.

**Rejected.** Copying `~/.oh-my-zsh` whole (megabytes of a repository that
git fetches faster, and stale). Running Oh My Zsh's install script (it
rewrites `.zshrc`). Bringing MesloLGS NF unchecked. One tick per provider
(the owner: two ticks only). Bringing by itself like the sign-ins: files a
person chooses to share are chosen, not assumed.

*Not verified on a real second Mac:* the iTerm2 download, `ditto` and
`codesign` on a real release (the tests use a fake page, zip and runner),
`defaults import` of a real iTerm2 preferences file, and a 15-minute request
through the hosted relay.

## ADR-130 — The release check asks caprock.dev, which counts the copies that ask; GitHub is the fallback

**Date:** 2026-12-23 · **Status:** accepted (owner, translated and
paraphrased: "we cannot tell how many people really use Caprock; route the
release check through caprock.dev so we can count living copies, as long as
it does not break our no-telemetry rule"). Amends
[ADR-042](#adr-042--the-app-updates-itself-in-one-click-a-minisign-signed-bundle-one-channel-checked-only-when-the-release-check-is-on-or-the-user-asks).

**Context.** Downloads say how often a file was fetched, not how many copies
are alive. The release check is a request a living copy already makes, on the
user's word, so counting it needs nothing new from the machine.

**The decision.**

- **Where it goes.** `GET https://caprock.dev/api/release/latest`
  (`update.LatestURL`), which reads GitHub's latest release and answers its
  `tag_name` and `body`, with the tag as `ETag`.
- **What goes.** The same request as before: no body, no cookie, no
  identifier, no version, `User-Agent: caprock`. Still off by default, asked
  once, revocable; when it runs is unchanged.
- **What caprock.dev keeps.** One hash a day of the IP address, under a random
  salt made for that day. Hash and salt expire after two days, the address
  itself is never stored, and only the day's count is kept. Nothing else of
  the request is.
- **GitHub is the fallback** (`update.GitHubURL`): a network error, any status
  but `200` or a `304` to our own `ETag`, or a body without `tag_name` sends
  the same check to GitHub at once, so an outage of caprock.dev never stops
  release checks. An `ETag` is sent back only to the address that gave it.
- **The screens say it**, where the check is switched on and in Settings: it
  asks caprock.dev, and caprock.dev counts how many copies check each day
  without keeping the IP address.
- **Only release checks are counted.** *New server* on a development build
  reads the latest release on a click that works with release checks off, so it
  asks GitHub alone (`Checker.LatestFromGitHub`). The app's updater is
  unchanged. Tests never reach either address.

**Why this is not telemetry.** Nothing new leaves the machine: no usage, no
identifier, no version. What changes is who answers, and that the answerer
counts. A copy with checks off is never seen.

**What the count means.** Copies with release checks on that asked that day,
by address: copies behind one address count once, and copies with checks off
or answered by GitHub not at all, so it is read as a lower bound. One laptop
that asks from two networks in a day counts twice. It cannot say who came
back: the salt changes daily.

**Rules out:** an install id, a version or an OS in the request; a hash that
outlives its day's salt; making the check run with the switch off.

**Rejected.** *An install id*: an identifier, which rule 4 forbids. *A
separate ping*: a call that serves only us. *Sending the version*: useful, but
it says something about the user's machine, and ADR-042 already refused it.

**Not asked again:** someone who switched the check on when it named GitHub is
not shown the question a second time. The changelog and Settings → Updates
say where it goes now, and the switch there turns it off.

**Revisit if** the count is needed per version or platform (a new question to
the user, not a header), or caprock.dev's answers lag GitHub's enough to delay
the update card.

---

## ADR-131 — A project's Team: the user says which agent does what; the lead starts its teammates

**Date:** 2026-12-24 · **Status:** accepted (owner approved building it the
same day). A non-developer's request, translated: "I have projects where both
Claude and Codex work; I write each of them instructions separately and
babysit each separately. It would be great to write in one window that Codex
is responsible for data scraping and content, and Claude for building and
deploying landing pages."

**Context.** Project instructions (ADR-122) are one text for
every agent in a project; they cannot say that one agent owns one part and
another the rest. Starting the second agent, and telling it what the first
one did, was the user's own job. Caprock already had the pieces: it starts
agents with a first message and a system prompt, it knows which sessions run
in a project, and agents reach each other with `tell_session` (ADR-123).

**The decision.**

- **The Team is per project, set on its page** (`components/ProjectTeam.tsx`):
  rows of an installed built-in agent and what it is responsible for, in the
  user's words, one row per agent, one of them the lead (the first unless
  another is picked). Kept in `project_team` (migration 0119), on this
  computer only.
- **Every session started in the project knows it.** The roster — each row,
  the reader's own part, the team sessions running now with their ids, and
  how to start or message a teammate — follows the project's instructions in
  the system prompt of each Claude Code, Codex, Grok and Hermes session
  Caprock starts there (`projteam.Roster`). A team's Claude Code, Codex or
  OpenCode session is given the caprock MCP server when 2nd Brain gave it
  none, so the tools below are there with Memory between sessions off.
- **One box: *Give the team a task*.** It starts the lead in the project's
  folder with the task as written, then the team and the instruction: do your
  part, and for each part that is a teammate's, start that teammate with a
  clear, self-contained sub-task.
- **The lead starts teammates with `start_teammate {agent, task}`**, a caprock
  MCP tool posting `POST /v1/team/start`. The daemon starts the teammate, so it
  is a session Caprock owns like any other — rule 7 holds — named for its part
  (*Codex · data scraping, content*) in the sidebar under the project, in the
  caller's folder and permission mode, told who gave it the part and to report
  back with `tell_session`.

**Why the lead delegates, not the daemon.** Deciding which part of a task
belongs to whom is reading the task, which is a model's work. The daemon has
no model of its own (Gemini is an opt-in on the user's key, ADR-047), and a
keyword router would split "deploy the scraped prices" wrongly in ways the
user cannot see. The lead already reads the task and the roster, and its
delegation is visible: the teammate's first message is the sub-task it wrote,
shown in the sidebar like any session. Its cost is one more model turn on the
lead's side, which the lead's session shows.

**Limits.**

- Only an agent on that project's team, never the caller's own; the caller
  must be a live session in the project.
- One level: a teammate cannot start another; it asks the session that
  started it.
- Each teammate once per asking session while it runs (more work goes by
  `tell_session` to its id), and at most four live teammates per project
  (`projteam.MaxLiveTeammates`).
- Not phone-reachable: every team route is the machine's.
- `hand_over` is not used for this: it carries the user's authority after a
  phone approval (ADR-127). A teammate's part is the lead's request, not the
  user's, and is presented as such.

**Rules out:** routing a task to agents inside the daemon; a teammate starting
teammates; an MCP tool that starts any agent anywhere; sending any of it off
the computer (rule 4 — the team, the briefs and the messages stay local).

**Not Caprock Teams** (ADR-120, `internal/team`): that is people sharing rules
and memories through a server. Here *team* is agents in one project on one
computer; the code calls it the project team (`internal/projteam`).

**Revisit if** users want two rows of one agent (two Claude Codes with
different parts — today one row per agent, `start_teammate` names an agent),
a teammate in its own worktree, or the lead's split proves wrong often enough
that a confirm step before teammates start is worth a click.

---

## ADR-132 — A session is shared live by a link with an identity of its own

**Date:** 2026-12-24 · **Status:** accepted 2026-12-25: the owner had
phase 1 released, then asked for phases 2 and 3 to be finished (translated:
"yes, I want to finish it"). Design and threat model: [30-share-live.md](30-share-live.md).
Contract: [03-contracts.md § Live links](03-contracts.md#live-links-v1live-shares).
Code: `internal/liveshare`, `internal/api/liveshare.go`, `ui/src/remote/watch`.

**Context.** The owner (2026-12-24, translated: "let's finish what is
missing") asked for sessions several people can watch, correct and hand over.
Pairing ([ADR-058](#adr-058--a-phone-reaches-the-machine-from-anywhere-through-a-relay-that-carries-only-ciphertext))
is for the owner's own devices: a paired device reads everything on the
machine, so it cannot be what a coworker gets.

**The decision.**

- **One link, one session, read-only**, made by the owner on the machine it
  runs on, each time. It ends by itself (24 hours unless changed, 7 days at
  most), and at once on *Stop sharing*. Turning access from anywhere off ends
  every link too.
- **A link has its own relay id and keys**, never the machine's, and exists at
  the relay only while it lives.
- **A viewer reaches a handler of three routes, in process.** Not the API with
  a narrower allowlist: a route added to the API later can never become
  reachable by a link through an oversight.
- **What is sent is an allowlist of fields**, redacted: words and one line per
  tool call. Never tool output, file contents or the terminal.
- **Removing a person replaces the link's secret**, because they still have
  the link.
- **A typed name is not an identity.** No right beyond watching is ever given
  to one; rights (phases 2 and 3) belong to members the team server vouches
  for.

**Rejected.** *A third device role behind the API's gate*: one mistake in an
allowlist would open the machine to strangers. *The machine's own relay id in
the link*: a coworker would keep an address for the machine after the link
ends, and viewers would share the phones' connections. *Mirroring the
terminal*: it shows whatever a command prints. *Hosting sessions on
caprock.dev*: rule 4.

**Revisit if** redaction misses a kind of secret in practice, or owners ask
for viewers to be let in one by one.

**Amended 2026-12-24: suggesting, controlling and handing over** (proposed;
built on this side). The handler gains three inputs, refused without a right.

- **A right is given by the owner to a person, never to a link or a typed
  name.** The person is confirmed by a pass their team's server signs, for one
  link, once, for minutes (contract 1.4,
  [ADR-120](#adr-120--caprock-teams-on-the-laptop-inert-until-joined-counters-up-a-contract-the-server-pins)).
  The server learns that a member opens some live link, and a hash that names
  it to its owner alone.
- **Inputs are whole and named**: a message through the queue under its
  author's name, or Yes once or No to the question shown complete. No raw
  keys, no *don't ask again*, no slash command.
- **One driver at a time**, the owner by default, who can always type and
  always take the place back.
- **The log is written before an input is applied**, and stays on the owner's
  computer.

**Rejected.** *An email address or a sign-in with GitHub to prove who a viewer
is*: another party, and a person outside the team would pass. *Mirroring the
keyboard*: a key press cannot be named, logged or refused in words. *Sending
the log to the team server now*: new data leaving the computer, which the
owner has not decided.

---

## ADR-133 — No mode without Caprock on the other computer; Caprock installs itself there over SSH in one step

**Date:** 2026-12-25 · **Status:** accepted (the owner handed the decision
over that day: "do it or not"); the smallest first step built that day
(*As built*, below). Builds on
[ADR-067](#adr-067--your-computers-reach-each-other-through-the-same-relay-the-local-daemon-speaks-for-the-others),
ADR-108 and
[ADR-109](#adr-109--a-server-in-one-click-on-the-users-own-provider-account).

**Context.** To run agents on another computer, Caprock must be on it. A
comparison made that day counted it against us that Orca and herdr "need only
SSH". Should there be a mode that needs only SSH too?

**What was found, 2026-12-25** (their own documentation, read that day):

- **Neither works without its own program there.** Orca: "On first connect,
  Orca sets up its own server on the host", pinned and kept up to date by
  Orca; where that server cannot run, the connection fails, with no fallback
  (onorca.dev/docs/ssh). herdr runs its server on every machine too;
  its setup offers to install or update it over SSH after a yes
  (herdr.dev/docs/connecting-machines, /persistence-remote).
- So what people like is not the absence of a program. It is **one step, from
  the computer they sit at, with the SSH access they already have**.
- **Ours is nearly that, for a new server only.** *I already have a server*
  (ADR-109) types the user's own `ssh` command into a terminal tab and the
  server joins. But its script needs root or sudo, creates a user, turns off
  password login and puts up a firewall: right for a fresh server, wrong for
  a work box or a Mac mini somebody already uses. For those the way is
  several commands typed there by hand, and on a current Linux the one-line
  installer brings the desktop app to a machine with no screen.

**Decision.**

1. **No agentless mode.**
2. **Caprock over SSH in one step**: the user names a host, Caprock is
   installed for that user alone and the computer joins. Nothing else on it
   is changed, and it needs no root.

**What a mode without Caprock there would lose.**

- *Sessions that outlive the connection.* The process that holds a session
  (`caprock-pty-host`) is on that computer. Without it a dropped connection
  ends the agent, unless tmux is there, which is again a program of ours to
  drive.
- *The phone with the laptop shut.* The phone talks to the computer that runs
  the agent; here it would have to go through a sleeping laptop.
- *Cost, alerts and permission questions.* They come from hooks and
  transcripts read where the agent runs. Over a bare terminal Caprock would
  see characters, not a session.
- *One behaviour.* Every screen would need a second, poorer path, and each
  would have to say what is missing there. That is far more work than the
  installer, for a worse result.

**How the one step works.**

- **The user's own `ssh`**, in a terminal tab, typed and not run, as in
  ADR-109. Keys, passwords, codes, security keys, jump hosts and names from
  `~/.ssh/config` work because it is their `ssh`. Caprock opens no
  connection and holds no credential, so ADR-109's rejection of *Caprock as
  an SSH client* stands.
- **A second, short script**: the release archive for that system at the
  laptop's version, checked as the server script checks it (SHA-256, and the
  signature where there is one), into `~/.local/bin`; the hooks and the
  background service for that user; then `caprock join` with a one-use key.
  The key travels inside the script on standard input, never in a command
  line, where other users of the machine could read it.
- **After that it is an ordinary linked computer**: the relay, the checklist,
  sign-ins made there by the agents themselves.

**Security.**

- The screen says before the command what will be put there, that the hooks
  are added to that user's Claude Code settings, and that this laptop will be
  able to start agents as that user. Removing the link ends that.
- **A machine several people log in to is refused at first.** Caprock takes
  any local connection as its owner
  ([ADR-011](#adr-011--one-server-one-port-default-22776-per-run-bearer-token-loopback-only),
  `isLocal`), so another account on the same machine could start agents as
  the one who installed it, and two people's Caprocks would want the same
  port. The script stops when it finds other people's accounts and says why;
  the user can go on only by saying the others are trusted. Lifting this
  needs a check of who is connecting, which is a decision of its own.
- The script makes no change as root. Where the system ends a user's programs
  at logout, it prints the one line an administrator runs (`loginctl
  enable-linger`) instead of asking for a password.

**Free and Teams.** Linking is free and stays so; this is the same linking.
For Teams the same step prepares a developer's work machine, and enrolling it
stays the separate `caprock team join` with its own preview. It is one
developer with one more computer. A single account shared by several
developers is not supported: the team's figures would show them as one person.

**The smallest first step.** One choice in the form that exists, *I already
have a server*: **Only install Caprock, change nothing else**. Linux, a user
without root, a name from `~/.ssh/config` accepted with no user or port
needed. It reuses the form, the terminal tab, the key and the download check;
new are the short script and its test in a container. One pull request.

**As built, 2026-12-25** (that step; where it says more than the above):

- **Nothing is set up there by itself afterwards.** Opening a linked
  computer's page normally installs Git, Node.js and the CLIs there and
  brings this computer's Git identity and sign-ins (ADR-108, ADR-113). That
  is the opposite of *change nothing else*, so the key marks the computer
  `by_hand` before any page can open on it: each step waits for a click, and
  the daemon refuses an automatic try. A full setup of the same computer
  later clears the mark.
- **Lingering is tried first.** Many systems let a user turn it on for
  themselves; the script asks with `--no-ask-password`, so where an
  administrator is needed it is told no at once. Then Caprock runs from
  `caprock up` until the machine restarts, and the script prints the
  administrator's line and what to run after it.
- **The signature is checked only where `minisign` is.** Installing it needs
  root. The SHA-256, read by the laptop, is always checked, and the script
  says which checks it made.
- **Root is refused**, in the form and by the script (a name in
  `~/.ssh/config` can hide it).
- **Other people** are the accounts with a login shell at or above
  `UID_MIN`, and the owners of home folders and running processes; logins
  from a company directory count as other people, since they cannot be
  listed.
- **A Caprock already running for that user is used as it is**, never
  replaced.

**Next, in this order, each only if the first is used:** a Mac reached over
SSH (its background service needs a logged-in user, to be checked on a real
one), a picker of the hosts in `~/.ssh/config`, updating from the laptop,
then Windows.

**What it does not cover.** A machine that SSH reaches but that cannot itself
connect out to the relay. Orca and herdr can show a session there and we
cannot. Carrying our channel inside the SSH connection would solve it; it
waits until somebody with such a machine asks.

**Rejected.** *Agents over a bare SSH terminal*: above. *tmux on the other
side*: still a program to require, on Windows absent, and it holds the
session without telling us anything about it. *Installing silently on first
connection, as Orca does*: a program that lets another computer start agents
is put there only after the screen says so.

**Revisit if** users say they may not install anything on the machine they
work on, or a machine without a way out to the relay is a common case.

---

## ADR-134 — The work report is a picture made on the computer, with the same words as text

**Date:** 2026-12-25 · **Status:** accepted

**Context.** Developers use Caprock free and ask for Caprock Teams at work
themselves. They need something to show the person who pays: what the agents
did and what it cost (owner, 2026-12-25, translated: "at the press of one
button, a short page about their work with agents over a period … how many
pull requests merged, what one cost on average … how much of the spend is
tied to no pull request").

**Decided.** *Work report*, a button in the Pipeline's head, opens one page
for the last 7, 30 or 90 days. It is handed over as a **PNG** (Copy image,
Save image), and the same report is offered **as text** for a message or a
document. Behaviour: [04-ui.md § Work report](04-ui.md#work-report); figures:
[03-contracts.md § The work report](03-contracts.md#the-work-report-get-v1work-report).

**Why a picture.** It opens in a chat or an email where it is pasted, with no
file to download and nothing to install; it is exactly the page the person
approved; and Caprock already draws pictures on the computer in the browser
and in the desktop app, so nothing new is needed. What a picture cannot do,
be searched or carry a link that opens, the text does.

**Rejected.** *A link*: the figures would have to leave the computer, for a
page that names repositories. *A PDF*: printing from the desktop app's
window differs by system, or a PDF library joins the bundle, for the same
page. *An HTML file*: chats show it as an attachment, and mail filters
distrust it. *The share cards' X, Threads and LinkedIn buttons*: those cards
name nothing; this one names repositories, for one reader.

**What it holds to.**

- **Nothing is sent.** The daemon counts it from what is on the computer and
  does not serve it to paired devices. As the share card does, it has GitHub's
  missing pull requests of the period read through the connection the user
  made.
- **The person sees all of it first** and can untick repositories and pull
  request titles; every total is counted from what is left. The choice is
  remembered on that device: it only ever takes things out. The page says
  nothing of what was taken out; the sheet does.
- **No prompts, code or commands** are read for it.
- **It is about the work.** No person is named, ranked or compared. A pull
  request counts only when an agent session on this computer worked on it, so
  teammates' merges are not in it.
- **Honest figures.** Costs are said to be estimates at API list prices, not a
  bill. The page says when Caprock has recorded less than the period, when
  fewer than five pull requests make the average thin, and what is not
  counted (replies with no list price). A repository not on GitHub is never
  said to have spend tied to no pull request: its merges are not known.
- **One calm line at the foot** names Caprock Teams; a computer already in a
  Teams server has *Made with Caprock* instead. No reminder or pop-up points
  to the report.

**Revisit if** people ask for a PDF by name, or for merge requests on GitLab
to be counted.

## ADR-135 — A running session's model changes through Claude Code's own menu, for that session only

**Date:** 2026-12-26 · **Status:** accepted (owner asked for it, translated:
"sometimes I want to change the model right from here, is there an option?")

**Context.** The model was chosen at the start; changing it later meant
typing in the terminal. Measured with Claude Code 2.1.358 against a local
stand-in for its API, so nothing was spent and no setting of the user's was
touched:

- `/model <name>` and `/effort <level>` switch at once and **also save the
  pick as the default for every new session**.
- `/model` alone opens a menu whose `s` is *use this session only*; it holds
  the effort too (←/→). It opens during a turn as well.
- Leaving a model the conversation is cached for asks *Switch model?*: the
  next reply re-reads all of it.
- `claude --resume <id> --model … --effort …` does it as well, in a new
  process.

**Decision.** Caprock drives the menu, one key at a time, reading the screen
after each, as it does for the permission mode (ADR-054), and takes the pick
with `s`. It answers *Switch model?* with Yes, because its own menu says what
that costs before the pick. Anything unexpected is Escape and a sentence.
Text waiting in the prompt is never sent or lost: `/model` typed after it is
taken back.

**Not chosen.** *Typing `/model sonnet`*: a click on one session would change
every session started later. *Restarting with `--model`*: it ends what runs in
the background and waits for the turn. *Models outside the four families*: Claude Code's menu does
not name them.

**Amended 2026-12-28: Codex too** (a user looked for Codex's reasoning level
where Claude's is). Measured with Codex 0.178.0 against a local stand-in:

- `/model` lists the models, then the chosen one's levels; Max and Ultra stand
  behind *More reasoning…*. It opens during a turn.
- `s` on a level takes model and level for the session: *Model changed to … for
  this session only*, `config.toml` untouched. Enter on a level may save it for
  every new session, so Caprock never presses it there.
- Escape leaves one menu. With none open it interrupts the turn, so it is
  pressed only while a menu is on the screen.
- *Not chosen:* Alt+. and Alt+, step the level at once, but say the result only
  in a status line the user can take out or rebind. *Ultra* is not offered: it
  puts several agents to work, which is more than a level.
- A Codex session can now change model midway, so each turn is priced at the
  model its own `turn_context` names, never at the session's last.

**Revisit if** Claude Code takes a session-only model by a command or an API,
or its menu changes and the switch starts answering `stuck`.

## ADR-136 — A pull request an agent opened from the cloud says its cost leaves that part out

**Date:** 2026-12-26 · **Status:** accepted (owner agreed to the proposal)

**Context.** Caprock's promise is what each pull request cost, across every
agent. An agent in a vendor's cloud or in GitHub Actions leaves no session on
a computer Caprock runs on, so its pull request showed a dash, or only the cost
of the fix-ups made here, and read as cheap.

**Decision.** Mark the pull request, never estimate the missing part. Who
opened it is read from the list GitHub already sends: the login of a known
agent's bot, or, under a person's own login, the signature in the description.
Nothing more is asked of GitHub, and the description is not kept.

**Measured** on public pull requests merged 18 to 25 December 2026:

- A cloud Claude Code signs *Generated by [Claude Code](https://claude.ai/code)*
  and its commits are written by Claude. A local one signs *Generated with
  [Claude Code](https://claude.com/claude-code)*, often beside a
  `claude.ai/code/session_` link, so the link alone is not a sign.
- Cursor's cloud agent links `cursor.com/agents/bc-`.
- With the rule as built: 53 of 60 on `claude/` branches and 59 of 60 on
  `cursor/` branches were marked, 60 of 60 by Copilot, none of 60 signed by a
  local Claude Code and none of 60 by Dependabot.

**What it holds to.**

- The mark says *not counted*, not how much.
- No mark is no proof: Codex in the cloud opens a pull request under the
  person's name with nothing to tell it by, and an agent asked to push to a
  person's pull request is not seen. The docs say the first.
- Another bot's description counts for nothing: it quotes other people's.

**Not chosen.** *The branch's name* (`claude/`, `codex/`): local agents use the
same. *Each pull request's commits*: one more request a pull request, for the
few the description misses. *The vendors' billing APIs*: they need an
organisation's admin key and do not give a cost per pull request.

**Revisit if** a vendor gives a cloud session's cost by pull request, or a
signature changes.

## ADR-137 — A session continues on another of the owner's computers: git and the transcript travel, a new worktree receives them

**Date:** 2026-12-26 · **Status:** accepted (owner, translated: "this must be
done, I think it is cool and important")

**Context.** A session is tied to the computer it began on: a laptop that has
to close cannot hand its work to the server beside it. ADR-090 already moves a
conversation between sign-ins on one computer, and ADR-067 links computers. The
missing part is the checkout.

**Decided.**

- **What travels.** The conversation, the commits the other computer lacks,
  and the staged, unstaged and untracked changes. Never files git ignores.
- **As git objects.** The changes are written as two trees over the branch's
  commit and packed together with the missing commits as one thin pack, made
  in a scratch object folder with a copied index. The repository it leaves is
  only read.
- **Always a new worktree** on the other computer. The branch is used as it is
  when it is absent there, or free and behind; when it is checked out or has
  commits of its own, a new `caprock/moved-<branch>`. No branch there loses a
  commit and no other checkout is touched.
- **One runner, two ends.** The daemon the user clicked on runs the move; each
  end is itself or a computer it links to. Links go one way (ADR-067), so this
  is how a session also comes back, or goes from one server to another.
- **The conversation under a new id**, with only the session id and folder of
  each line rewritten. Everything else is byte for byte, because Claude checks
  that its thinking stands where it stood.
- **The original ends last**, once the new one has stayed up, only when Caprock
  started it (rule 7), and only when nothing was said in it meanwhile. When the
  link drops while the other computer is starting it, nothing is ended and the
  window says to look there first.
- **Counted once.** The replies it brought are recorded on the other computer
  as paid for elsewhere (migration 0122).
- **The other computer trusts no path.** It finds its own copy of the
  repository by remote, or by first commit when there is none.
- **Permissions are not carried past consent.** A session that skips
  permission questions does so there only when that computer agreed to it.

**Measured** with Claude Code 2.1.358 against a stand-in API, nothing spent: a
conversation written to another folder under a new id resumes with its history
whole, and Claude Code itself tells the model the new folder. Text given by
`--append-system-prompt` on a resume does **not** reach the model, because the
conversation keeps the system prompt it began with; a `SessionStart` hook's
context does. So what stayed behind is said through the hook.

**Not chosen.** *Pushing a temporary branch to the forge*: it publishes
unfinished work and needs a remote. *Copying the folder*: gigabytes of
installed packages for the wrong system, and `.env` with it. *Resuming in the
other computer's open checkout*: it would mix with what is being done there.

**Not built.** Codex and the other agents, folders without git, and several
sessions at once.

**Revisit if** Claude Code gets a way to move a session itself, or `.env` is
asked for: *Send secrets* (ADR-107) is where that would go.

## ADR-138 — 2nd Brain can read with the user's own API, and only when they choose it

**Date:** 2027-01-01 · **Status:** accepted. Extends
[ADR-103](#adr-103--2nd-brain-reads-with-whichever-coding-agent-the-user-has-claude-code-codex-cursor-or-gemini-cli).

**Context.** Every reader of ADR-103 is a coding CLI, so 2nd Brain's reads
spend the same plan the user works on. A user asked for DeepSeek or any
OpenAI-compatible address instead.

**Decided.**

- **A fifth reader, `api`**: an address, a model there and a key
  (`brain.APIRunner`). One request with no tools, the answer's shape in the
  instructions as for the CLIs. Only `model`, `messages` and `stream` are
  sent, because servers that speak this API refuse different ones of the rest.
- **Auto never picks it.** It may bill by the token, and it is somewhere the
  sessions did not already go. Only the user's own choice sends reads there,
  and when it has no address nothing else reads in its place.
- **The key belongs to its host.** It is in the secret store, never in
  config.json, the status or a log. An address on another host drops it, and
  a redirect is an error, so neither the key nor a session reaches a host the
  settings do not name.
- **`https`, or `http` nearby**: this computer, a private address, a `.local`
  name. A model server at home rarely has a certificate.
- **Checked when saved.** One fixed question, nothing of the user's in it: a
  wrong key is said at once and not when the next session ends.
- **Tokens, no price.** The server's `usage` counts against the daily limit.
  Without it the read counts against the daily reads limit. Caprock knows no
  price for an arbitrary address and shows none (rule 6).

**Not chosen.** *A list of providers, each with its own key field*, as Mail
has: one address covers them all. *Using the DeepSeek key of Settings →
Subscriptions*: it was given for sessions, not for this. *Talks through it*:
a turn there is an agent's.

**Revisit if** people ask for it for AI;DR or Talks, or a provider needs a
header of its own.
