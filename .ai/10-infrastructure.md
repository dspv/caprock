# Caprock — Infrastructure

Toolchain, versions, CI, release, and local development. What is decided here follows [ADR-012](08-decisions.md#adr-012--sqlite-via-moderncorgsqlite-pure-go-no-cgo-anywhere), [ADR-017](08-decisions.md#adr-017--toolchain-go-126-moderncorgsqlite-coderwebsocket-fsnotify-cobra-react-19--vite-8--typescript-7-native-tailwind-4-vitest), [ADR-018](08-decisions.md#adr-018--release-mechanics-goreleaser-tags-v0xy-three-static-binaries--the-shim-per-os). Rules that bind how code is written are in [06-engineering-rules.md](06-engineering-rules.md).

## Versions (verified 2026-08-18)

Checked against `go.dev/dl`, `proxy.golang.org`, and the npm registry on 2026-08-18. Bump deliberately; record the date when you do.

| Component                        | Version   | Notes                                           |
| -------------------------------- | --------- | ----------------------------------------------- |
| Go                               | 1.26      | `go.mod` says `go 1.26`; local toolchain 1.26.4 |
| `modernc.org/sqlite`             | v1.56.0   | pure Go, no CGO                                 |
| `github.com/fsnotify/fsnotify`   | v1.10.1   | + poll fallback for network/odd filesystems     |
| `github.com/coder/websocket`     | v1.8.15   | context-native WS                               |
| `github.com/spf13/cobra`         | v1.10.2   | CLI subcommands                                 |
| `github.com/aymanbagabas/go-pty` | v0.2.3    | T0 candidate; ConPTY on Windows                 |
| `github.com/shirou/gopsutil/v4`  | v4.26.9   | process CPU and memory (resource meter)         |
| Node.js                          | 22 LTS    | Vite 8 needs Node ≥22.12 (or ≥20.19)            |
| React / react-dom                | 19.2.x    |                                                 |
| Vite                             | 8.2.x     | `@vitejs/plugin-react` 6.x                      |
| TypeScript                       | 7.0.x     | native compiler; typecheck only                 |
| Tailwind CSS                     | 4.3.x     | tokens still live in `tokens.css`               |
| `@xterm/xterm`                   | 6.0.x     | Phase 1 terminal (+ `addon-fit`)                |
| Vitest                           | 4.1.x     | UI unit tests                                   |
| golangci-lint                    | latest v2 | pinned in CI by version                         |
| goreleaser                       | latest v2 | pinned in CI by version                         |
| Rust (desktop app)               | stable    | ≥ 1.90 (Tauri 2.12); added 2026-10-05           |
| Tauri                            | 2.12.x    | ≥ 2.11.1 (GHSA-7gmj-67g7-phm9); `app/`          |

## Repository layout

See [02-architecture.md § Repository layout](02-architecture.md#repository-layout). Two build roots: the Go module at the repo root and the npm project in `ui/`. The dashboard builds into `internal/api/dist/`, which **is committed** so `go install github.com/dspv/caprock/cmd/caprock@latest` embeds the real UI, and is written only by the `dist.yml` workflow on `master` — a pull request never carries it ([ADR-068](08-decisions.md#adr-068--the-dashboard-bundle-is-rebuilt-on-master-never-carried-by-a-pull-request)). A local `make ui` leaves it modified; don't commit that (`make dist-reset` undoes a commit that did). `internal/api/ui.go` embeds that directory via `//go:embed`, falling back to a `placeholder/` page only if `dist/` is somehow empty. The Vite build is deterministic (content-hashed filenames), so the committed output is stable across rebuilds.

## Make targets

```bash
make help        # list targets
make dev         # daemon with live reload + vite dev server proxied to :22776
make build       # ui build + go build → ./bin/caprock, ./bin/caprock-hook, ./bin/caprock-pty-host
make test        # go test ./... + ui tests
make lint        # golangci-lint + tsc --noEmit
make smoke       # the DoD scenario with the fake claude (what CI runs per OS)
make e2e         # the app's golden paths in Playwright's headless shell against a sandboxed daemon (§ E2E)
make docs-fmt    # tight-align markdown tables
make docs-check  # fail on unaligned tables
make docs-links  # fail on broken relative links
make pr-check    # before a PR: changed Go packages vet + test -race, changed tests -count=3, Windows vet + test compile, the whole UI suite, make e2e when ui/ or internal/api changed
make check       # docs gates + lint + test (what CI runs, minus the OS matrix)
make app         # the desktop app, debug build (app/README.md)
make app-test    # cargo fmt --check, clippy -D warnings, cargo test
make app-bundle  # release bundles; APP_BUNDLES=app,dmg|nsis|deb|rpm|appimage to choose
make app-release TAG=vX.Y.Z  # macOS: universal .dmg for the tag, checked, attached, cask rendered
make app-local   # macOS: this checkout's app (host arch) over /Applications/Caprock.app; app-local-revert undoes it
```

## CI (GitHub Actions)

- **`docs.yml`** — on push to `master` and on PRs that are not drafts: `make docs-check docs-links lang-check` (tables aligned, links and anchors resolve, no Cyrillic). The only workflow that runs before code exists.
- **`ci.yml`** — on push to `master`, by hand (`workflow_dispatch`), nightly on `master` (`schedule`, 02:41 UTC, everything, as by hand) and on PRs that are not drafts (a draft runs nothing; marking it ready runs CI once, [ADR-061](08-decisions.md)). A push to `master` runs only what the PR did not already run on the same tree: the macOS legs (`go`, `pty spike`, `app`), which a PR skips unless it touches macOS (below), so a darwin break shows minutes after the merge, and the cache writers (`go cache`, `app cache`, `app release cache`), which end in seconds when their cache is there. Every Linux and Windows job is skipped on a push: it repeated the PR's run and competed with PRs for runners (one `master` run took 65 minutes wall, by the 2026-12-03 audit). A commit pushed to `master` without a PR gets its Linux and Windows checks from the nightly run. The release commit's push runs no macOS job at all (`changes`, below). Jobs, all started at once, except that the code jobs wait the few seconds `changes` takes:
  - **`no-dist`** (PRs only): fails when the PR's merge commit changes `internal/api/dist` against its first parent, with the command that drops the change.
  - **`changes`** lists a PR's files (`gh api …/pulls/N/files`) and says whether the app jobs run: only when the PR touches `app/`, `Makefile`, `scripts/check-app-mic.sh` or `ci.yml` itself. It also says whether any code job runs at all (`code`). A **docs-only** PR — every file a Markdown file (`*.md`) anywhere outside `.github/`, `internal/`, `cmd/`, `ui/` and `testdata/` (so `README.md`, `docs/`, `.ai/`, `changes/` and `CHANGELOG.md`), anything under `changes/`, a picture under `docs/` (`docs/readme/` and the screenshots: `.svg`, `.webp`, `.png`, `.gif`), or the plugin manifest `plugins/caprock/.claude-plugin/plugin.json` (whose version `scripts/changelog.py` bumps; no test reads it, and `scripts/test_changelog.py` in `verify`'s `check-ui` tests the bump) — runs none of `ui`, `e2e build`, `e2e`, `go`, `server script`, `pty spike`, `make build (windows-latest)` or `app`; they show as skipped, `no dist in the PR` and `docs.yml` (tables aligned, links resolve, no Cyrillic, changelog fragments well formed) still run, and the push to `master`, the nightly run and the tag's `release.yml` `verify` check the commit as they check any other. A release PR, `chore/release-X.Y.Z`, is docs-only. Two Markdown files are code because a Go test reads them: `.ai/07-orchestrator.md` (`internal/orchestrator`) and `docs/building-on-caprock.md` (`internal/mcp` checks its generated tool list); so is any other file — `scripts/`, the `Makefile`, Go, `ui/`, `pricing/`, `testdata/`, `app/`, `.github/` (owner, 2026-12-16, translated: "when only documentation changes, we don't need to run every check"). This is a job-level `if`, not `paths-ignore`, on purpose: a workflow that never starts would leave any future required check pending forever, where a skipped job reports. A PR whose file list cannot be read runs everything; a push to `master`, the nightly run and a run by hand set every output true, and a push then runs what the paragraph above says. One exception: the **release commit's push** sets every output false, so `go`, `pty spike`, `app` and `app release cache` — on a push, macOS jobs alone — show as skipped and leave the scarce macOS runners to the tag's `release.yml` run, which starts about 0.2 minutes later (v0.214.0's macOS app build got no runner in 16.5 minutes while that commit's own `app` and `go` macOS jobs got theirs, and the release took 33.5 minutes from the tag instead of about 12). Both must hold: the head commit's message starts with `chore(release): ` (the release PR's squash-merged title), and every file the push changed (`gh api …/compare/{before}...{after}`) is docs-only as above, as every release commit's is (`CHANGELOG.md`, `changes/unreleased/*`, `.ai/14-build-status.md`, the plugin manifest). The message alone is a commit type anyone may use, and the file list alone would match every docs-only commit; a list that cannot be read, is empty or reaches the compare API's 300 files runs macOS. `go cache` and `app cache` still run. Skipping the macOS caches' writes there is safe: the release commit changes neither `go.mod`/`go.sum` nor `Cargo.lock`, so every key is the one the commit before it wrote. The app bundles `app/` plus a daemon the `go` jobs already compile on every OS; the dashboard is not in it (the window loads it from the daemon). A skipped app job shows as skipped, not failed. No branch protection or required check exists on `master` today; if one is added, require `ci verdict` (below) rather than matrix legs, because a required check on a skipped matrix job is reported under the unexpanded name and would wait forever.
    It also says whether a PR runs **macOS** (`macos`). GitHub's macOS arm64 runners are scarce: over the 14 days to 2026-12-01, 37 runs went red and 14 were re-run only because a macOS job was "not acquired by Runner of type hosted even after multiple attempts" (zero steps run), 28 of the 46 red `master` runs among them, while our own macOS tests almost never failed. So a PR runs the macOS legs of `go` and `pty spike` only when it touches what a Mac builds or runs differently:
    - **The app:** anything that sets `app` (the `app` job's macOS leg follows `app`, unchanged).
    - **Build-tagged Go:** a file named `_darwin`, `_unix`, `_bsd` or `_other` (`.go` or `_test.go`), which compiles on a Mac and not on Linux.
    - **Go that says darwin:** a changed `.go` file whose text, read at the PR's head, contains `darwin` (a build tag or a `runtime.GOOS` branch). More than 80 changed Go files, or one that cannot be read (a deleted file), runs macOS.
    - **The PTY layer and its fixtures:** `internal/ptyman/`, `internal/ptyhost/`, `testdata/fakeclaude/`.
    - **The build itself:** `Makefile`, `.github/workflows/ci.yml`, and the macOS bundle, signing and `.dmg` scripts (`scripts/app-*.sh`, `check-app-*.sh`, `macos-*.sh`, `terminal-helper.sh`, `dmg_*.py`/`dmg-*.py`).

    `go.mod`, `go.sum` and `.golangci.yml` are not on the list: they are not macOS-specific, and the `go` job's Ubuntu leg runs `GOOS=darwin go vet ./...` on every PR (CGO is off, so Linux type-checks every package and test file as a Mac would), which catches a dependency or a shared signature that no longer compiles for darwin. Otherwise the macOS legs are dropped from the matrices (a matrix `exclude`), not skipped, so they never queue. A push to `master` (except the release commit's, above), the nightly run and a run by hand always run macOS, so a darwin-only break the filter missed shows on `master` minutes after the merge. Windows and Linux legs are untouched by this. The iOS Simulator build (`ios.yml`, macOS) follows the same rule: on a PR it runs only for `ios-app/`, `ui/package.json` (the Capacitor plugin pins), `ui/public-remote/` (the pairing link's association file) and `ios.yml`; a push to `master` also runs it for the phone page's sources (`ui/src/remote/`, `ui/src/native/`, `ui/src/main.tsx`, `ui/vite.config.ts`, `ui/package-lock.json`), which a PR's `ui` and `e2e build` jobs already typecheck, test and build in remote mode on Linux.
  - **`ui`** (ubuntu; `npm ci`, typecheck, vitest — in two projects, most files in `vmThreads` sharing one jsdom per worker and a short `FORKS` list in processes of their own, [13-testing.md](13-testing.md) — the release-script tests, and a build whose output is discarded).
  - **`e2e`** (`ubuntu-24.04`, pinned: on `ubuntu-latest`, which became 26.04 on 2026-12-10, `playwright install-deps` asks for font packages that release no longer has and fails; `make e2e`, [§ E2E](#e2e-make-e2e)): the commit's dashboard against a sandboxed daemon in Playwright's headless shell. The go matrix already runs the daemon on three OS; what this adds is the page. Four shards side by side, `e2e (headless shell N/4)`, each `make e2e E2E_SHARD=N` with its own stand: as one job the suite took about 15 of a green PR's 17 minutes (one worker, 171 tests, 2026-12-01 to 12-03). Shards 1-3 run the spec files `ui/e2e/shards/N.txt` lists (`--test-list`), the slower ones balanced by time, and shard 4 every spec no list names (`--test-list-invert`), so a new spec always runs ([§ E2E](#e2e-make-e2e)); a spec passes in any shard, after any other. In CI a failed test is retried once (`retries: 1` when `CI` is set in `ui/e2e/playwright.config.ts`; a local `make e2e` keeps 0), and `ui/e2e/flaky-reporter.ts` names every test that passed only on its retry: a warning on the run and the PR, a list in the shard's job summary, and `ui/e2e/results/flaky.md`. A flake then no longer fails the PR, but it is listed so it gets fixed at the root ([13-testing.md](13-testing.md#tests-and-prs-that-survive-a-parallel-loaded-pipeline)). On a failure, or when `flaky.md` exists, a shard uploads its HTML report and traces (`e2e-report-N`, 7 days), the failed attempt's trace included. What each shard used to build for itself (1.5-2 min of each: the daemon, the fake claude, `looprelay`, the dashboard and its remote build) the **`e2e build`** job builds once (`make e2e-prebuild`) and hands over as `e2e-bin.tar` (a tar, since an artifact's zip drops the execute bits; 1 day); the shards unpack it and run with `CAPROCK_E2E_PREBUILT=$GITHUB_WORKSPACE/bin/e2e` ([§ E2E](#e2e-make-e2e)), so they set up no Go and restore no Go cache. The trade is runner minutes for a serial step: the shards start only after `e2e build` ends. The headless shell's system libraries come from apt on every shard, about 35 MB of `.deb` files (fonts, and mesa, drm and asound upgrades) that `azure.archive.ubuntu.com` sometimes served at 40-60 kB/s: a 4-minute shard took 13-19 minutes with its tests in their usual time (runs 47233509124, 47230450547 and 47259888875, 2026-12-03/04). So each shard first copies the `.deb` files `go cache` kept on `master` into `/var/cache/apt/archives` and then runs the same `install-deps`: apt resolves the same packages from the same fresh index, checks each file's hash against it and downloads only what the cache lacks; a miss is the old download.
  - **`go`** matrix (`ubuntu-latest`, `macos-latest` as `changes` says, `windows-latest`; on a push to `master` the macOS leg alone): `go vet`, `golangci-lint`, `go test`, `go build` for the OS, the smoke test, upload the binary. The Ubuntu leg also runs `GOOS=darwin go vet ./...` (32 s with an empty cache on a Mac limited to two processes, 1.4 s warm, 2026-12-04; `go cache` keeps it warm). Windows, the run's critical path (9.7 min median over ten green runs on 2026-10-28: about 1 min of setup and cache restore, 1.3 min vet and lint, 4.9 min `go test`, 1.6 min smoke), runs as four jobs side by side: `go lint+smoke (windows-latest)` (vet, golangci-lint — kept on Windows because it is the only leg that compiles the `_windows.go` files — the build, the smoke and the binary upload), `go test projects (windows-latest)` (the packages in the step's `HEAVY`, today `./internal/projects`, 2.5 min alone there), `go test slow (windows-latest)` (the step's `SLOW`, today `./internal/daemon` and `./internal/store`, 215 s and 187 s of the 6.5 min `go test` rest took with them on 2026-12-03) and `go test rest (windows-latest)` (`go list ./...` minus `HEAVY` and `SLOW`, so a new package always lands in a shard and none runs twice). It builds against master's committed `internal/api/dist`, which may be one merge behind `ui/`: no Go test reads the dashboard's bytes, and `make build (windows-latest)` builds the dashboard on Windows anyway.
  - **`server-container`** (ubuntu-latest, required; [26-server.md](26-server.md) P1): `make server-container-test`, the new server's setup script run with systemd in a privileged container, the agents and a headless Chromium installed for real (no sign-in), joining a daemon on the runner and checked against [26-server.md § Caprock native](26-server.md#caprock-native), a matrix over `ubuntu:24.04` (the providers' default image), `ubuntu:22.04` (Node.js from NodeSource), `debian:12`, `debian:13`, `kalilinux/kali-rolling`, `fedora`, `rockylinux:9` and `almalinux:9` (Node.js from the `nodejs:20` module stream) (`CAPROCK_SERVER_IMAGE`), plus `ubuntu:24.04` and `rockylinux:9` over ssh and with only Caprock installed (`CAPROCK_SERVER_VIA`). `changes` sets `server` only when a PR touches `internal/serverscript/`, `internal/peers/`, `cmd/caprock/`, `internal/smoke/server_container_test.go`, `internal/smoke/server_light_container_test.go` or `ci.yml`; the nightly run and `workflow_dispatch` run it, with everything else, and a push to `master` never does.
  - **`pty spike`** (informational, 3 OS; macOS as `changes` says; on a push to `master` the macOS leg alone) and **`make build (windows-latest)`**, the command a contributor runs (not on a push).
  - **`ci verdict`** (always, last; `actions: read`): lists this run attempt's jobs and fails on any that failed or was cancelled, with two exceptions, each a warning: `pty spike` legs (informational, ADR-006), and a macOS job cancelled with zero steps run, the runner GitHub never gave it. It reads both from the jobs API (`conclusion: cancelled`, an empty `steps`), not from `gh pr checks`, which reports that same job as `fail`. The job itself still shows as cancelled (`fail` in `gh pr checks`), and so does the run's own conclusion: GitHub has no way to mark a job neutral after the fact. `ci verdict` is the one check that answers "is this green", and the one to require if branch protection is turned on. A Windows or Linux job cancelled the same way still fails it. A job `changes` switched off (the release commit's macOS jobs among them) reports `skipped`, which passes. On `master`, `rerun-no-runner.yml` (below) re-runs such a run so the run itself turns green too.
  - **`app`** matrix (`macos-latest`, `windows-latest`, `ubuntu-22.04` — the image the release builds the Linux app on, so the two share a Rust cache; Go, Node and stable Rust, WebKitGTK 4.1 on ubuntu; `make app-test`, then `make app-bundle` — `.app` and `.dmg` on macOS, NSIS on Windows, `.deb` on Linux — and upload the bundles), gated by `changes`: a PR that touches none of `app`'s list is skipped whole, and `ui/` is not on it (the dashboard is not in the app). On a push to `master` the macOS leg alone. Every leg restores its Rust cache, a PR's included (`save-if` gates only the save): a PR's Windows leg on 2026-12-03 restored `app-windows-latest` as a full match, and still spent 2.2 min in `make app-test` and 4.1 min in `make app-bundle`, because cargo rebuilt `wry` and `tao`, everything that depends on them and `whisper-rs-sys` in both profiles, and the release profile ends in a fat LTO link. `wry` and `tao` are `[patch]` path crates. The cause (rust-cache v2.9.3's `save.ts` and `workspace.ts`): before saving, it deletes the build output of every package whose manifest lies under the workspace root, `app/src-tauri`, and the crates lived in `app/src-tauri/patched/`; and cargo judges a path crate by its files' times, which a fresh checkout makes new. Since 2026-12-04 they live in `app/patched/`, outside that root, so the cache keeps them; every job that uses the Rust cache first sets their files to one fixed time (*patched crates keep one file time*), and every Rust cache key carries `hashFiles('app/patched/**')`, so a changed patch starts a new cache instead of reusing the old build.
  - **`go cache`** (push to `master` and by hand; `ubuntu-24.04`, the e2e image, so its `.deb` files match, and `windows-latest`): writes the Ubuntu and Windows Go caches the `go` job's legs wrote on a push before a push stopped running them, and on Ubuntu the e2e headless shell's and the `.deb` files of its system libraries (what `playwright install-deps` fetched on that runner). A lookup first (`lookup-only`); on a hit the job ends in seconds. On a miss it starts from the newest older key and compiles what the `go` job compiles — `go vet` (on Ubuntu also for darwin), every package's test binary (`go test -c`), the smoke tests' and the `-trimpath` binaries — without running a test, then saves.
  - **`app cache`** (push to `master` and by hand; `windows-latest`, `ubuntu-22.04`): the same for the `app-windows-latest` and `app-ubuntu-22.04` Rust caches: a rust-cache lookup, and on a miss `make app-test` and `make app-bundle` as the `app` job makes them, with the same toolchain and `CARGO_*` variables so the key is the same.
  - **`app release cache (macos universal)`** (push to `master` but the release commit's, or by hand): fills the Rust cache `release.yml`'s macOS app build reads, which compiles for `aarch64` and `x86_64` where the `app` job builds the host's architecture only. A Rust cache lookup first; on a hit the job ends in seconds. On a miss (a new rustc or `Cargo.lock`, or an evicted cache) it runs `scripts/app-release.sh v0.0.0 --warm-cache` — the release's own `tauri build --target universal-apple-darwin`, unsigned, no `.dmg` — and saves the cache. By hand (`gh workflow run ci.yml --ref <branch>`) it skips the lookup and always compiles, so a branch that changes the release build can time it; the branch's save serves that branch only.
  - **The universal compile runs both architectures at once.** Tauri compiles a universal app one architecture after the other, calling its runner (cargo) once per target with the same arguments. `app-release.sh` gives it `scripts/app-universal-cargo.sh` as `--runner`: the first call starts both cargo builds at once with Tauri's arguments and environment (`TAURI_CONFIG`, the plugins' configuration, `MACOSX_DEPLOYMENT_TARGET`), and the second takes what the first built instead of calling cargo again — cargo would compile the app crate a second time, because tauri-codegen writes its assets into the crate's `OUT_DIR` (empty after a cache restore) during the compile. Two cargo processes in one target directory wait for each other's directory locks, so `x86_64` builds in `app/src-tauri/target/x86_64-parallel` and its binary is copied where Tauri's `lipo` reads it; the Rust cache saves the nested directory with the rest. Tauri's own lipo, bundling, signing and notarization are unchanged. `x86_64` starts once `aarch64`'s app build script has copied the capabilities into its `OUT_DIR`: tauri-build first writes them into the crate's shared `gen/schemas` (not in git, so fresh on every CI checkout), and two build scripts at once truncated and copied the same file, so v0.219.1's `x86_64` build read it empty ("failed to parse capabilities: EOF", 2026-12-06); after `aarch64`'s, `x86_64`'s finds the same content and writes nothing. On CI that wait is seconds, the dependencies coming from the Rust cache. Measured locally on 2026-12-04 (10-core Mac, app crate only): 3m43s one after the other, 1m56s at once; v0.215.0's release, before, compiled 3m33s then 3m11s on the 3-core runner, where cargo had nothing else to run beside each single-threaded LTO pass.
  - **Caches.** All of them are written only from `master`, because a cache written on a tag can be read by no other tag (GitHub scopes caches to the ref; every ref can also read the default branch's). The Go build and module cache is one key per OS and `go.mod`/`go.sum`, written on a `master` push only, by the `go` job's macOS leg and by `go cache` for Ubuntu and Windows (the `go` job's Windows test shards never wrote it), and read by every Go job, `release.yml`'s included (setup-go's own cache let whichever job finished first write the shared key, which left Windows with 28 MB of it; in `release.yml` it wrote about 1.5 GB per tag that nothing could read again). Rust uses `Swatinem/rust-cache` (`~/.cargo` registry and git, plus `app/src-tauri/target` with only the dependencies kept: the app crate, `incremental/`, bundles and the universal output are pruned before saving), keyed by a `shared-key`, the runner OS and arch, a hash of every rustc installed and the `CARGO*`/`RUST*`/`CC*` environment, and `Cargo.lock`/`Cargo.toml` — so the jobs that share a key must keep the same `CARGO_*` variables. The keys: `app-macos-latest`, `app-windows-latest` and `app-ubuntu-22.04` (the `app` job's debug and release profiles, written on a push by the `app` job's macOS leg and by `app cache` for the other two; the last two are what `release.yml`'s Windows and Linux builds read), and `app-macos-universal-parallel` (release profile, both macOS targets, `x86_64` in its own target directory; what `release.yml`'s macOS build reads; it replaced `app-macos-universal` on 2026-12-04, whose `x86_64` dependencies were where the release no longer looks). The release reads them with `save-if: false`; a stale or missing cache costs compile minutes, never a different binary — cargo's fingerprints decide what rebuilds, and signing, notarization and the updater signatures happen after the compile, on that run's output. Measured on 2026-10-21 (a throw-away branch running these jobs' steps, unsigned): the macOS universal compile took 9.0 min cold and 4.8 min warm (4.4 min warm on the same runner), and only the app crate rebuilt — its LTO link for two targets is what is left. The Linux release compile took 1.7 min warm, against 3.3 min cold in v0.142.0's release. The `app-macos-universal` cache is about 670 MB, `app-ubuntu-22.04` about 1.5 GB. macOS runners vary: v0.141.0 and v0.142.0 ran the same cold compile in 3.5 and 9.6 min. The keys match: v0.213.0's macOS build (2026-12-03) restored the `app-macos-universal` key `app-release-cache` wrote as a full match, and its *universal .dmg* step still took 8.6 min, two cargo builds of 2.7 and 3.0 min that rebuilt `wry`, `tao` and the Tauri crates above them for each target (the patched path crates, see `app` above; fixed 2026-12-04), then signing and notarization. The `e2e` job's headless shell (`~/.cache/ms-playwright`) is one key per `@playwright/test` version, written only from `master`, by `go cache`'s Ubuntu leg; on a hit `e2e` installs just the system libraries. Their `.deb` files (`~/.cache/playwright-debs`) are one key per runner image (`$ImageOS`, `$ImageVersion`) and `@playwright/test` version, written the same way; `e2e` falls back to the newest key of the same image OS, since apt uses only the files whose hash its index names and downloads the rest. The repository's limit is 10 GB, least recently used evicted first; `gh cache list` shows what is there.
  - **Concurrency.** A new push to a PR cancels the run it supersedes; a push to `master` never cancels another, so every `master` commit but the release commit gets its macOS legs and writes the caches PRs read.
  CI artifacts are disposable and retained for 3 days; release assets are published separately. Windows job red = task not done.
- **`dist.yml`** — on a push to `master` that touches `ui/` (or by hand, `gh workflow run dist.yml`): `make ui` and, when `internal/api/dist` differs, a `chore(dist): rebuild the dashboard for <sha>` commit pushed to `master` with `GITHUB_TOKEN` (retried from the new head when another merge wins the race). It cannot loop: the commit is outside its `paths`, a `GITHUB_TOKEN` push starts no workflow, and it skips the Actions bot. `master` has no branch protection; adding some means allowing this push.
- **`rerun-no-runner.yml`** — on `workflow_run` of `ci`, completed and not a success, on `master`'s own runs (push, nightly, by hand; not a pull request, not a fork), of `release` for a tag pushed in this repository, and of `ios-release` on a tag or by hand (its one macOS job is the app's build): re-runs the failed jobs (`POST …/actions/runs/{id}/rerun-failed-jobs`) when the only jobs that did not pass are macOS jobs GitHub never gave a runner — the 28 of 46 red `master` runs above. `scripts/rerun-no-runner.sh` decides from the attempt's jobs API (never `gh pr checks` text) and writes why in the job summary. A macOS machine is one asked for as `macos-…` or `xcode-…` (the iOS workflows). It re-runs only when:
  - **every** job that did not pass (a `skipped` job passed: the release commit's macOS jobs are never re-run) has a `macos-*` label, zero steps and conclusion `cancelled` or `failure`; one that ran steps and failed is a real failure and keeps the run red, and so does a Windows or Linux job without a runner (rule 2);
  - **one of them waited** at least ten minutes between start and end (GitHub gives up after about fifteen); one that ended sooner was more likely cancelled by someone;
  - **the attempt** is 1 or 2, so a run is re-run at most twice.

  Permissions: `actions: write`, `contents: read` (the checkout of the script). `scripts/test_rerun_no_runner.py` tests it on recorded runs ([13-testing.md](13-testing.md)). It overlaps the daemon's opt-in auto-rerun (`internal/github/autorerun.go`, Settings → GitHub), which re-runs the same runs once each, for any repository the user follows, but only while the user's Caprock is running with the switch on; this one runs on GitHub, for this repository's `master` and its releases only. Both may ask for the same run: a second request for a run already re-running is refused by GitHub, which the workflow logs as a warning. A re-run started with `GITHUB_TOKEN` may not trigger `workflow_run` again when it completes (GitHub starts no workflow from that token's events), in which case the second re-run never comes; the cap holds either way.
- **`ios-release.yml`** — the iPhone app to App Review, on `v*` tags (only when what the app carries changed since the last `ios/<version>` tag) and by hand; see [ios-app/README.md § Release](../ios-app/README.md#release).
- **`phone-page.yml`** — builds the phone's page and deploys `relay/m` to m.caprock.dev on `v*` tags and by hand, once `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` are set; without them it says so and does nothing.
- **`release.yml`** — on `v*` tags; goreleaser builds `caprock` + `caprock-hook` + `caprock-pty-host` for darwin/linux/windows × amd64/arm64 with `CGO_ENABLED=0`, plus a macOS **universal** binary, attaches `checksums.txt`, pushes a **Homebrew formula** to `dspv/homebrew-tap`, and **publishes** the GitHub release directly (`release.draft: false`, so the formula push is not skipped). A `-rc`/`-beta` tag is marked a prerelease and its formula push is skipped. goreleaser runs only after both halves of the in-workflow `verify` job pass — `verify (go)` runs `make check-go` (docs gates, `go vet` + golangci-lint, `go test`, smoke) and the Windows cross-build, `verify (ui)` runs `make check-ui dist-check` (typecheck, vitest, release-script tests, and the tag's committed dist equal to its `ui/` built, which is what `go install …@vX.Y.Z` embeds); `make check` is exactly those two — because a tag push does not re-run `ci.yml` (which fires on branches/PRs, not tags), so this job is what keeps a red commit from shipping. The desktop app (WP-17) is built from the same tagged commit **at the same time as `verify`**, since building publishes nothing: `app-macos-build` runs `scripts/app-release.sh --no-upload` (universal `Caprock_<v>_universal.dmg`, ad-hoc signed, checked for both architectures, the bundle id and the bundled daemon's version; both architectures compiled at once, reading the `app-macos-universal-parallel` Rust cache) and `app-other-build` builds the NSIS installer on `windows-latest` and the AppImage, `.deb` and `.rpm` on `ubuntu-22.04` (each reading the `app` job's `master` Rust cache for its OS), each handing its files on as an artifact. Every job here reads `master`'s caches and writes none ([§ Caches](#ci-github-actions)). Only after goreleaser has published do `app-macos` (attach the `.dmg`, push the rendered cask `Casks/caprock-app.rb` to `dspv/homebrew-tap` on a stable tag when `HOMEBREW_TAP_TOKEN` is set) and `app-other` (one leg per OS) attach them, so a red `verify` leaves nothing published. The app jobs are independent: a Windows or Linux failure does not hold up the `.dmg`. goreleaser publishes with `make_latest: false`; the last job, `app-latest` (`scripts/app-latest.sh`), attaches version-less copies of the app files (`Caprock-macOS.dmg`, `Caprock-Windows-setup.exe`, `Caprock-Linux.AppImage`/`.deb`/`.rpm`) for the site's `releases/latest/download/<name>` links, adds them to `checksums.txt`, and marks the release Latest only when all five are attached (otherwise the previous release stays Latest and the job fails). `app-latest` is skipped, not failed, when `app-macos-build` was cancelled: on 2026-12-03 v0.214.0's macOS build sat queued 16 minutes and GitHub cancelled it ("not acquired by Runner of type hosted even after multiple attempts", zero steps; not the job's 360-minute timeout and not the workflow's concurrency, which never cancels), and the `app-latest` that then failed made the run look like a real failure. Skipped, the macOS build is the run's only job that did not pass, and `rerun-no-runner.yml` re-runs it and its dependants (`app-macos`, `app-latest`) when the run ends, so a queue wait delays the `.dmg` instead of leaving the release without it. On a stable tag `mcp-registry` (after goreleaser, `continue-on-error`) builds `caprock.mcpb` with `scripts/mcp-bundle.py` (the `mcpb/` launcher, manifest and the plugin's icon, versioned from the tag, built byte-for-byte reproducibly), attaches it, and publishes `io.github.dspv/caprock` to the MCP Registry with `mcp-publisher` (pinned version, checked against a pinned SHA-256) logged in by GitHub OIDC (`id-token: write`, no secret); a failure there leaves the release green. `linux-sign` (after goreleaser, `continue-on-error`) signs each `caprock_<v>_linux_<arch>.tar.gz` with the app updater's minisign key (`TAURI_SIGNING_PRIVATE_KEY`, ADR-042) via `tauri signer sign`, checks the decoded `.minisig` with `minisign` against the key in `tauri.conf.json`, and attaches it; a new server's setup script verifies it (ADR-109), and without the secret nothing is signed and the scripts for that release check the SHA-256 only. When Actions is unavailable, `make app-release TAG=vX.Y.Z` then `make app-latest TAG=vX.Y.Z` on a Mac do the macOS part ([docs/RELEASING.md](../docs/RELEASING.md#the-desktop-app)).
- Every third-party action in these workflows is pinned to a full commit SHA, with the human-readable release retained in a comment. Dependabot (`.github/dependabot.yml`) checks GitHub Actions, the root Go module, and `ui/` npm dependencies weekly. Updates are grouped by ecosystem and capped at three open PRs per ecosystem, while npm major updates remain individually reviewable (except Capacitor and its plugins, which Dependabot never bumps: they are pinned in both `ui/` and `ios-app/` and `ios.yml`'s `check-versions.mjs` fails when the two differ — a plugin major needs the matching Capacitor major as a peer, and a patch bumped in `ui/` alone failed the check in #1471 — so every Capacitor upgrade is one hand-made PR across `ui/` and `ios-app/`), so a backlog does not flood the repository with one PR per package or silently bundle breaking changes.
- Secrets: CI needs none (the default `GITHUB_TOKEN`). The release job additionally needs **`HOMEBREW_TAP_TOKEN`** — a fine-grained PAT with `contents:write` on `dspv/homebrew-tap`, since the default `GITHUB_TOKEN` cannot write to another repository. Configured 2026-08-19; see [docs/RELEASING.md](../docs/RELEASING.md). Optional, for Mail's *Sign in with Google / Microsoft*: **`CAPROCK_MAIL_GOOGLE_CLIENT_ID`**, **`CAPROCK_MAIL_GOOGLE_CLIENT_SECRET`** and **`CAPROCK_MAIL_MICROSOFT_CLIENT_ID`**, which `release.yml` passes to goreleaser and both app build jobs and which are compiled into the daemon with `-X …/internal/mail/oauth.*`; unset, they are empty and the build still succeeds (Mail then offers app passwords). How to make them: [docs/mail-oauth.md](../docs/mail-oauth.md).

## Local development

```bash
git clone git@github.com:dspv/caprock.git && cd caprock
go mod download && (cd ui && npm ci)
make dev                 # http://localhost:22776
make pr-check            # before opening a pull request (scripts/pr-check.sh)
make test lint check     # before every push
```

`make pr-check` is cheap on purpose: it covers only what the branch changed
against `origin/master` and catches the three failure classes CI kept finding
in fresh agent pull requests (2026-10-14/15: 17 failed of about 118 runs) —
data races, which CI does not look for (it runs no `-race`); Windows-only
semantics (`filepath.IsAbs("/a/b")` is false there), caught by
`GOOS=windows go vet ./...` and compiling the changed packages' tests for
Windows; and tests that fail one run in three, caught by running the changed
tests `-count=3`. The dashboard is the exception to "only what changed": when
`ui/` changed it runs the typecheck and the whole vitest suite, because a
change to one component breaks tests it never touched (#705 broke
`SidebarClose.test.tsx` that way, 2026-10-16). The suite took 2 min 16 s
on a 10-core Mac (2026-10-16). `PR_CHECK_COUNT` and `PR_CHECK_BASE` override the count and
the base.

When `ui/` or `internal/api/` changed, `make pr-check` also runs `make e2e`;
on a machine without Playwright's headless shell it skips that step and prints
the install command, and `PR_CHECK_E2E=0` skips it by choice.

### E2E (`make e2e`)

The app's golden paths, driven in a real browser before CI sees them:
`ui/e2e/` (Playwright's test runner, `@playwright/test` pinned in `ui/`). One
stand per run, started by `ui/e2e/stand.ts`, and torn down after it:

- **The daemon** is `bin/caprock` from `make build-go`, started under `env -i`
  with a temp `HOME`, data directory and `TMPDIR`, `CAPROCK_SECRET_STORE=file`
  (no keychain, no OS dialog), its own `CAPROCK_SERVICE_LABEL`, a free loopback
  port, `--no-hooks --no-open`, update checks, notifications and keep-awake
  off, and a `PATH` whose `claude` is `testdata/fakeclaude` (built into the
  stand). Two projects under the temp `HOME`, one fake session each.
- **caprock.dev's 2nd Brain Cloud routes** are `ui/e2e/fake-site.ts`, a
  loopback server the stand starts and points the daemon at
  (`CAPROCK_BRAIN_BACKUP_URL`): the subscription status with test payment
  links, `402` for anything else, and `POST /__e2e/pay {hash}` for the test
  to play Stripe (`brain-cloud-subscribe.spec.ts`).
- **The page** is this checkout's `ui/`, built with `vite build --outDir` into
  the stand (about 3 s) and served by `vite preview`, whose proxy points at the
  stand's daemon (`CAPROCK_DAEMON_URL`, `ui/vite.config.ts`). The binary's
  embedded dashboard is not used: on a branch it is master's (ADR-068), and
  `internal/api/dist` is never written.
- **Built once, when CI asks.** With `CAPROCK_E2E_PREBUILT` set to an
  absolute path, `make e2e` skips `build-go` and every stand (the shared one,
  a spec's own, the Talks pair, `phone-offline`'s remote page) copies the fake
  claude, `looprelay` and the dashboard from there instead of building them
  (`testBinaries` and `dashboard` in `ui/e2e/stand.ts`). `make e2e-prebuild`
  fills it: `bin/` as `build-go` makes it, plus `bin/e2e/` with `bin/claude`,
  `bin/looprelay`, `ui/` and `ui-remote/` (the `--mode remote` build).
  Unset, as in a local `make e2e`, each stand builds its own as before.
- **The browser** is Playwright's own `chromium-headless-shell`, launched by
  the runner; never the system Chrome, never a running browser. Install it
  once with `cd ui && npx playwright install chromium-headless-shell`;
  `ui/e2e/has-browser.mjs` checks for it and prints that command.
- **What it kills** is only what it started: the daemon, `vite preview`, and
  the pty-hosts that daemon recorded in its own data directory.
- **Two people** (Talks, ADR-110): `ui/e2e/talks.spec.ts` starts its own
  pair with `ui/e2e/talks-stand.ts` — a relay on loopback
  (`testdata/looprelay`, which refuses any other interface; never the hosted
  relay), and two daemons set up as above, Dima's and Ana's, each with its
  own `vite preview`, both pointed at that relay with access from anywhere
  off until the invitation turns it on. It stops all five when the spec
  ends.

Every test gets a fresh page and fails on any console error, uncaught
exception or request that leaves the stand. It also fails when it leaves the
shared stand changed for the specs after it (`leftovers` in
`ui/e2e/fixtures.ts`): before each test the fixture lists what runs there
(`GET /v1/sessions?active=true`, `GET /v1/shells`), and after it waits up to
30 s until nothing that was not running before still runs, then fails naming
each session or shell left (id, name, folder) — "this test started it and
left it running — stop it in a finally" — and stops it, so the next test
starts clean; and it fails naming any of the stand's own sessions (alpha,
beta) the test ended. The specs run one after another on one stand, so
without it a leak failed whichever later spec met it (a hook-observed session
left live by `shell-agent-inspector.spec.ts` vanished in the middle of
`sidebar-drag.spec.ts`'s drag, 2026-11-21). A spec that starts something
stops it in a `finally`; one that needs to end a session starts its own.
`test.use({ mayEnd: ['e2e beta'] })` and `test.use({ mayLeaveRunning: true })`
are the opt-outs; no spec uses either. Before pushing a UI change, run the
whole suite (`make e2e`), not only the specs it touches: CI runs all of it
(in four shards, so a spec also runs after a different set of others there),
and a failure that shows up there costs a 40-minute round. The scenarios
(`ui/e2e/golden.spec.ts`): the dashboard and the app workspace load; a session
appears in the sidebar and its tab opens on its terminal; every open tab has a
row in the sidebar's Open, with its phase, in Tree and in Flat; typing reaches the pty (the fake claude
answers `you-said:<line>`); pasted text reaches it line by line; a native drop
(`caprock:drop-paths`, as the app's shell sends it) types the quoted path into
the terminal under the point, and a drop on the sidebar into the terminal
used last; the command palette
opens and runs a command; Settings opens and closes; 2nd Brain and Pipeline
render; the share dialog draws its card and closes. `ui/e2e/redraw.spec.ts`
runs after them: the fake claude's `agents [frames] [tag]` redraws a subagent
list in place as Claude Code's renderer does (relative moves in synchronized
updates, the viewport cleared on a resize; `testdata/fakeclaude/agents.go`),
and the terminal must show one copy of it, with the pixels xterm would draw
now, after the window was out of sight (no animation frames, past
`PAGE_HIDDEN_SUSPEND_MS`), after its tab was behind another past
`HIDDEN_HOLD_BYTES`, and after its WebGL context was lost, told, silently or
given back; and `box` draws Claude Code's input box, whose key hint must go
when the window loses focus. Each run carries a tag of its own and only its
own rows are counted: a page attaching is replayed the ring, which starts
mid-frame, and the fake idle at its prompt redraws nothing on the attach's
repaint (Claude Code clears its viewport on every resize), so an earlier
test's rows and its `agents-done` line can still be on screen — on the CI
runner, and on a Mac under a 6x CPU throttle (`REDRAW_THROTTLE=6`;
`REDRAW_DEBUG=1` prints the screen). `ui/e2e/tab-switch-kept.spec.ts`
switches between two tabs with every read about either session held back by the
page: the inspector must show the session's name and nothing "Reading…"
on the second frame after each click, and each terminal must be the same
xterm with nothing replayed into it (04-ui.md § The app workspace,
*Switching tabs*). `ui/e2e/settings-windows.spec.ts` opens
Settings in a page told it is Windows (`navigator.platform`, what
`isMacPlatform` reads) at 1100, 1280 and 1700 px and measures what the
browser laid out: the search field's Ctrl+Shift+F never over its
placeholder, long menu titles cut with an ellipsis inside the menu and
named in a tooltip, the menu ending above the status strip, and a section
scrolled to landing below the wrapped header (04-ui.md, Settings sections).
`ui/e2e/voice-restart.spec.ts` starts a session of its own, tells the page
the daemon is on macOS (`/v1/status` platform), has the fake claude print
Claude Code's voice failure words (`voice-silent`, `voice-denied`), presses
*Restart here*, and reads the new process's arguments (`argv`): `--resume
<id>`, in the same folder, the tab in the same place under the same title.
`ui/e2e/setup-checklist.spec.ts` starts a stand of its own with no project
and no session (`startStand({ bare: true })`), the page spelled as on
Windows, and walks the setup checklist (ADR-099 amendment): the first Sign
in opens its shell tab in front and keeps it there once the shell is listed,
with one shell started; an agent's switch is kept by the daemon; Projects
here is optional and its Clone opens Add project on Clone into `~/dev` in
full. `ui/e2e/sidebar-recent.spec.ts`: a
closed tab is listed under the sidebar's Recently closed and comes back on a
click and on ⇧⌘T; a helper session started in a temp folder outside every
project folds under Background · N, opened and remembered across a reload;
and an agent ended with its tab comes back from its row — read-only with its
reason, since the fake claude writes no transcript to `--resume` (a session
it starts for that, so beta stays for the specs after it). `ui/e2e/phone.spec.ts` walks the phone: a
phone profile (Pixel 7's, `isMobile` and `hasTouch`, so the layout viewport
widens to fit the widest element as Android Chrome's does) at 360, 390 and
430 px, over Home and its menus, the full dashboard, Chats, a chat with its
sheets, file viewer, its Keys open, a long line typed and queued, a
session's chat, views menu, details, End sheet, terminal and timeline,
Settings, Cost and History, with a transcript written into the stand's
`~/.claude/projects` that holds a long URL, a long path, a code block with a
long line, a nine-column table and long tool lines. On every one the page's
scroll width and layout viewport stay the screen's, no element's right edge
passes it unless a box inside the screen clips or scrolls it, no box but a
code block, table or terminal scrolls sideways, and no field's text is under
16px (iOS zooms in on those, § From a phone in 04-ui.md). Each screen is
opened once, at 430 px, and measured there, then at 390 and 360 by resizing
the open page, widest first so a box sized once at load shows as cut on the
narrower screen; a screen whose menu or sheet the resize shut (RowMenu,
PhoneEnd and GapMark close on resize) is opened again at that width, so
every width measures what a fresh page would. A fresh page per width took
3.6 min on a Mac and 3.2 min on a CI runner; this takes 1.7 min on the same
Mac (2026-12-03). Terminal text is read
from xterm's buffer through the bench hook (`ui/src/lib/benchhook.ts`). The
whole `make e2e` runs every spec on one worker, about 15 min on a CI runner
(2026-12-03), where `ci.yml` splits it into four shards: `make e2e
E2E_SHARD=N` runs shard N, the spec files `ui/e2e/shards/N.txt` lists for
1-3 (the slower ones, balanced on CI's per-file times) and, for 4, every
spec those lists leave, so a new spec always runs. Playwright's own
`--shard` splits by test count in file order, which put the phone and
redraw specs in one shard: 8.2 min against 1.9-3.8 for the others (run
47112803795). A list goes stale harmlessly (a renamed spec runs in shard 4);
rebalance it when one shard's tests run well past the others'. `E2E_ARGS` passes flags to
`playwright test` (`make e2e E2E_ARGS='-g palette'`); `CAPROCK_E2E_KEEP=1`
keeps the stand's directory for its logs.

What it cannot reach is the native shell itself: the drop the app's window
receives is checked in `app/src-tauri/src/main.rs`'s tests instead (the mock
runtime keeps no listeners, so those tests call the handler and check that
both the window's and the webview's drop events are registered and reach
it).

Data dir and `CAPROCK_DATA_DIR` override: [ADR-013](08-decisions.md#adr-013--data-dir-and-config-conventions). To develop against a throw-away data dir: `CAPROCK_DATA_DIR=$(mktemp -d) make dev`.

### Profiling the daemon

Release binaries are stripped, so `sample` and `footprint` on an installed
daemon show addresses, not Go frames. Measure a local build instead, against a
copy of a real database, with the opt-in profiling listener:

```bash
D=$(mktemp -d); mkdir -p $D/data $D/home
sqlite3 "$HOME/Library/Application Support/caprock/caprock.db" ".backup '$D/data/caprock.db'"   # never cp a live database
go build -o $D/caprock ./cmd/caprock
env -i HOME=$D/home CAPROCK_DATA_DIR=$D/data CAPROCK_PPROF=127.0.0.1:6391 PATH=/usr/bin:/bin \
  $D/caprock up --foreground --no-hooks --no-open --port 4391 --data-dir $D/data &
go tool pprof -top $D/caprock "http://127.0.0.1:6391/debug/pprof/profile?seconds=60"
go tool pprof -sample_index=inuse_space -top $D/caprock http://127.0.0.1:6391/debug/pprof/heap
```

`CAPROCK_PPROF` is off unless set, takes a loopback address only (anything
else, `localhost` included, is refused and logged), and serves Go's
`net/http/pprof` on a listener of its own — never on the API port, which a
paired phone can reach. The Go heap is not the whole footprint: SQLite's page
caches and sorter memory are allocated by the driver outside it, so compare
`footprint <pid>` with the heap profile's `HeapInuse`.

The same listener serves `/debug/caprock/mem`: JSON with the Go runtime's
own figures (`runtime/metrics`: everything it has mapped, live objects,
free and released heap, stacks, the memory limit) and SQLite's
(`sqlite_bytes`, from the driver's C allocator in `modernc.org/libc`). The
allocator counts only in a build with `-tags memory.counters`; anywhere
else `sqlite_bytes` is 0, meaning not counted.

**Memory under load, 2026-10-22.** A daemon built that way, on the stand
above plus four fake `claude` terminals at 20 lines a second, Playwright's
headless shell holding the app page and the Now screen, and six synthetic
Claude sessions replaying `testdata/transcripts/normal.jsonl` with
1–10 KB texts and tool results, one turn a second each with its hooks, a
fresh session every 150 turns: 9,676 turns, 66 sessions and 180 MB of
transcript in 30 minutes, then 10 minutes of viewers alone. Sampled every
minute; the live heap is the heap profile's in-use total after a forced
collection (a sampled figure):

| Minute | Footprint | Go mapped | Go heap live | SQLite allocator |
| ------ | --------- | --------- | ------------ | ---------------- |
| 0      | 25 MB     | 23 MB     | 9 MB         | 3 MB             |
| 10     | 90 MB     | 64 MB     | 19 MB        | 41 MB            |
| 31     | 138 MB    | 86 MB     | 22 MB        | 57 MB            |
| 40     | 152 MB    | 86 MB     | 19 MB        | 69 MB            |

- **No leak in the Go heap.** What is live after a collection was 19 MB at
  ten minutes and 19 MB at forty, with 66 sessions seen instead of 18: the
  per-session event cache (`recentCache`, at most 256 sessions), the
  terminal rings (256 KiB each) and the bus's replay ring. The goroutine
  count stayed at 53–70.
- **What grows is headroom and SQLite.** The Go runtime maps about four
  times its live heap under this load (the collector's goal is twice what is
  live, and the polled summaries allocate megabytes a second). SQLite's
  memory follows the database (100 MB at minute ten): page caches and
  sorters, bounded per connection by `cache_size` (16 MiB then, 4 MiB
  since 2026-11-24; eight connections; internal/store/store.go). It kept growing after the writes
  stopped, while the viewers' queries scanned the larger database. RSS
  jumped to 350–470 MB in the same minutes: clean pages of the mapped
  database, which the system takes back first and the footprint does not
  count.
- **The soft memory limit** (`SoftMemoryLimit`, 256 MiB on Go's memory
  unless `GOMEMLIMIT` is set; internal/daemon/memlimit.go) sits three times
  above the 86 MB this load reached, so it changed none of these figures;
  it is a ceiling for spikes, never a target.
- **After the fixes**, the same 40 minutes (9,806 turns) ended at 155 MB of
  footprint, 86 MB mapped by Go, 23 MB live and 82 MB in SQLite: the same
  within one run's noise. What was fixed grows over days (answer caches kept
  each past day's keys) or with crashed sessions (their kept tool inputs),
  which this run does not exercise; the unit tests do.

**SQLite's page cache, 2026-11-24.** The same kind of stand at the owner's
scale (`TestSeedLargeDB`, 1,180,119 events, 2.8 GB; eight fake `claude`
sessions, four hook-driven agents, a four-tab window in Playwright's
headless shell; sampled every 30 s for 9.5 minutes; steady = samples at
300 s and after). `cache_size` 16 → 4 MiB per connection:

- **Footprint:** 518 → 276 MB steady; SQLite's allocator 366 → 100 MB; Go
  mapped 199 → 203 MB (unchanged).
- **CPU:** 58.6 s over 573 s → 61.0 s over 572 s (10.2% → 10.7% of a core).
- **Endpoints,** 90 s after a fresh start, first call then warm:
  `/v1/sessions` 132/22 → 130/22 ms, `/v1/stats/summary?range=today` 205/1
  → 260/1, `/v1/history?range=7d` 3,671/1 → 4,171/1 (a cold read while the
  start-up jobs run), `/v1/week` 1,057/1 → 1,096/1, `/v1/glance` 1,677/0 →
  1,675/0, `/v1/work` 111/9 → 102/9; slow queries logged 25 → 24 there,
  21 → 28 over the 9.5-minute run (the extra ones writers waiting on the
  start-up jobs, `rollup writeTx` 3 → 7).
- **Reads:** the seed's one-time repairs read more with the smaller cache
  (`RepairForkedTurns` 0.1 → 1.7 GB, sorts spilling); they run once per
  database, and a database that has run them, as the owner's has, skips
  them. The last minute of the run read 253 MB before and 152 MB after.

**The Work board's cache, 2026-11-24.** `GET /v1/work` keeps each listed
session's newest 40 turn events and 30 main-thread events between reads
(`internal/daemon/workevents.go`), and kept them whole: written files, edit
strings, command output. It now keeps what its two readers look at (the
turn reading: a payload's `source` and `trigger`; the narration: tool
inputs without file bodies, and of a result only whether it failed —
`TestWorkEventsKeptReadTheSame` holds both to the whole events), and drops
a session the last read did not list instead of waiting for 256. On the
stand's database, 256 sessions: 18.3 → 0.02 MB (turn events) and 12.2 →
2.35 MB (main-thread events) of payload held. Releasing the Go heap after
start-up (`debug.FreeOSMemory` at 2, 6 and 15 minutes) was tried on the
same stand and dropped: the footprint fell 25 MB for a minute or two and
was back as soon as the live heap's churn under load (70–127 MB) refilled
it.

**On a copy of the owner's database, 2026-11-25.** After 0.196.0 the live
daemon read 5.2 GB an hour and held a 448 MB footprint (`GET /v1/footprint`,
read-only). The stand: a `.backup` copy of his 2.46 GB database (1.19M
events, 11,018 sessions, every one marked ended and its paths pointed away
from his home), a build with `-tags memory.counters` and the pty-host
sweep compiled out, `env -i`, a temp HOME, `CAPROCK_PPROF`; a throwaway
admin key so the Ops module's collections could be listed. Load, the same
in every run: four hook agents at two hooks a second, a window's polling
(lists, Work, glance, summary, three long sessions' events and calls),
and the Ops module's traffic as his showed it — a write to `mentions`
every 1.25 s on the two pages his last hour wrote, a tagless listing of
three collections every 5 s and a tagged one every 30 s. Eight minutes a
run; steady = samples from 240 s; three runs each, interleaved; median
(min–max):

- **Before:** footprint 308 MB (303–311); the Go runtime 272 MB mapped
  (265–278), pressed against its 256 MiB soft limit, for 103 MB live after a
  collection (102–113); SQLite's allocator 62 MB. Go allocated 30 MB a
  second (30–31), 82–84% of it listing module documents; 12.2% of a core
  (10.2–14.0), 1.8% of it the collector's marking; 7,865 `ListModuleDocs`
  reads an hour (7,803–8,086). Live heap by owner: the module list pages
  kept in memory (~22 MB, by design, 32 MiB at most), the summary parts
  (~27 MB, 8.5 MB of it repeated name strings), the session summaries' event
  cache (~18 MB), the payload encoder's history (8 MB, kept since the parts
  were compressed through it).
- **After** (pages re-read only when a write touches them; one copy of each
  name in the parts; the parts' own encoder): footprint 278 MB (265–286),
  Go 233 MB mapped (225–237), 91 MB live (79–100); Go allocated 10.2 MB a
  second (10.1–10.3); 8.6% of a core (7.1–10.0), 0.4% marking; 1,260
  `ListModuleDocs` reads an hour (1,219–1,274), −84%. No range overlaps the
  one before it.
- **Disk bytes** read on the stand moved with the machine's page cache
  more than with the build (the owner's agents ran meanwhile, load average
  up to 240), so the reads are counted as statements. Endpoint times were
  the same or shorter within each pair run under the same load (slow
  queries logged 19 and 18, 123 and 115, 46 and 51); a pair run while the
  load average passed 200 was discarded and run again below 20.
- **Tried, not kept: `GOGC=50`** on the after build (two runs): footprint
  235 MB (234–237), CPU 9.4% (7.7–11.1), marking 0.9% of a core. The collector's
  share doubles back towards where it was, and whether the reads got slower
  could not be told on a machine this loaded; the soft limit stays the only
  memory knob until it can.

**Round two, the same day.** The live footprint's hour (read-only) still put
1.36 GB of 5.5 GB under `unattributed`. His machine was short of memory (16
GB, 11 of 12 GB of swap in use, 4,194 pages free), and the daemon's reads
moved with its page-ins (`proc_pid_rusage`, sampled once a second from
outside: 440 MB over 7,780 page-ins in 100 s). The stand above, unevicted,
read 9.9 MB `unattributed` in eight minutes; with the stand's own copy of the
binary dropped from the OS cache every 2 s (`mmap` + `msync(MS_INVALIDATE)`
on that file alone), the new `paging (no read running)` source read 1,049 MB
in 288 s and `unattributed` too little to list. So the bulk was the system
paging the daemon's program back in while no statement ran; the footprint
now says so (`internal/diskio`, § Footprint in 03-contracts.md), and also
counts prepared statements, the pre-upgrade copy and the tailer's walk.
Three readers were cut, each answer unchanged (tests compare each with the
old read). The drive above gained a status-line post every 30 s, as working
agents send; three runs each, interleaved, load average at most 13; steady
window from 240 s; median (min–max), per hour:

| Reader                                 | Before            | After            |
| -------------------------------------- | ----------------- | ---------------- |
| `newestRestart` MB                     | 39.5 (16.9–48.1)  | 0.3 (0.1–0.9)    |
| `RateLimitPace` / `ReadPaceSamples` MB | 41.6 (15.8–185.5) | 0.0 (0.0–1.2)    |
| `unattributed` MB                      | 22.8 (17.0–30.7)  | 1.0 (0.6–26.7)   |
| `paging (no read running)` MB          | (not counted)     | 27.5 (11.4–27.7) |

- **Statements** stayed where they were (about 950 `newestRestart` and 190
  pace reads an hour on both builds; the agent split adds one events-mark
  read per call, 190 → 380 an hour); footprint 281.5 (273.0–284.0) → 280.0
  (274.0–282.5) MB and CPU 8.1 (7.9–8.7) → 7.9 (7.7–8.3)% of a core, the
  same within the spread.
- **The agent split** was not told apart on the stand: once its pages are in
  the OS cache a rebuild reads little either way (393 vs 154 MB an hour,
  ranges overlapping). On a cold copy, by SQLite's own page count, the
  all-time split read 111 MB and reads 36 MB once its sidechain marks are
  kept (`sqlite3 .stats`, two runs each, identical).
- **Not cut:** `LastPermissionMode` is one seek on its partial index, 0.5–9
  KB an ask on the stand; a cache would need a statement of its own to know
  the session moved, the same count. `BrainCandidates` scans `sessions` (9.9
  MB), but from the copy's first brain read on, 10,220 of its 11,074
  sessions are in its window, so an index on `last_event_at` would read as
  much. `readSessionCalls` and `UsualSince`
  are already kept and extended, or refreshed every 10 minutes.

**Disk reads with the window open, 2026-12-12.** The owner's daemon (0.227.1)
read about 25 GB an hour with the window open, the Mac crawling; `caprock
doctor` put the top of the hour on 2nd Brain's status (`BrainCandidatesBefore`
2.7 GB, `CountBrainMemories` 2.7 GB, `BrainReadSessions`, `BrainGraphCounts`,
`CountBrainUntagged`, `BrainNamesProgressOf`), `BrainMCPSessionsSince` 1.8 GB,
`ProjectActivityByDir` 946 MB, `readSessionInfos` 925 MB and
`SpendBySubscription` 472 MB, among others. Shares of an overlap are split
evenly (`internal/diskio`), so a cheap statement that runs beside a heavy one
takes part of its bytes; what each statement reads alone was measured
instead. The stand: `TestSeedLargeDB` (1.2M events, 2.9 GB) with a 2nd Brain
added by `TestMeasureReadCosts` (6,000 memories, 800 topics, a read of four
sessions in five), never a real database. Each call on its own connection
with an empty page cache and mmap off, counted by SQLite
(`SQLITE_DBSTATUS_CACHE_MISS` × page size): what it costs the disk when the
file cache does not hold the database, the owner's case.

| Statement, per call                 | Before   | After  |
| ----------------------------------- | -------- | ------ |
| `BrainMCPSessionsSince` (a week)    | 309.8 MB | 3.4 MB |
| 2nd Brain status, counted (one ask) | ≥ 52 MB  | 64 KB  |
| `ProjectActivityByDir`              | 2.5 MB   | 2.5 MB |
| `readSessionInfos`                  | 788 KB   | 788 KB |
| `SpendBySubscription` (7 days)      | 4.7 MB   | 4.7 MB |
| `ReadBrainVersion` (one read)       | —        | 32 KB  |

- **`BrainMCPSessionsSince`** picked the week's tool calls on
  `idx_events_kind_ts` and read each from the table, payload pages and all,
  to test its name; it now tests them on `idx_events_tool_dist` and reads
  only the matches. Kept 10 minutes already, so 6 an hour: 1.86 GB → 20 MB.
- **2nd Brain's status** counted everything on every ask: the older and the
  waiting sessions (a seek of each session's newest event), the reads, the
  re-tag and names progress (walks of the memories), the graph's size, and
  in the API the memory and project counts (`BrainGraphCounts` 15.0,
  `BrainNamesProgressOf` 10.3, `BrainCandidatesBefore` 6.5,
  `CountBrainMemories` 5.0 twice, `CountBrainUntagged` 5.0, `BrainCandidates`
  4.2 MB, 52 MB with the rest measured; the API's project and note counts
  were not). A kept ask reads the version twice, 64 KB. The sidebar, the
  2nd Brain screen and Settings each ask every 4 s while a build is going
  (`pending > 0`, which a reached daily limit keeps true all day) and on
  every brain frame: up to 2,700 asks an hour.
  Both halves are now kept by `store.ReadBrainVersion` (§ 2nd Brain in
  03-contracts.md) and counted again when it moves, the settings or the day
  change, or after 30 s: at most 120 counts an hour while nothing of the
  brain moves, against 2,700.
- **`ProjectActivityByDir`** was summed again on any new event; with agents
  working, every project frame (one per `.git` change) and every list did.
  It is now reused for `dirActivityKept`, 15 s, unless a session started or
  ended: at most 240 sums an hour.
- **`readSessionInfos`** read every session row for every summary, and
  today's is asked every two or three seconds; the rows are now kept for the
  parts' own throttle (15 s, `PartsCache.sessionInfos`): at most 240 reads an
  hour, from up to 1,800.
- **`SpendBySubscription`** is kept five minutes instead of one: 12 sums an
  hour, from 60.
- **Not cut:** `readSessionCalls` reads a session whole when its calls
  generation moves (a turn priced or its tokens written late);
  `countBySession` recounts a moved session's every event every 30 s;
  `SessionUnpricedTurns` and `SubagentsSpend` read 40 KB and 12 KB a call.
  A prose search that matches nothing (`SearchNotes`, the MCP tool
  `search_prose`) read 462 MB on the stand, 188 MB of it every prompt's
  row for the prompt prefilter and 137 MB the prose index: agents ask it,
  not the window, and an index of the prompts' text would take the first.

**What an open window makes the daemon do, 2026-12-26.** The stand: a copy of
a real database (76,000 events, 763 sessions), its transcripts copied beside
it, a temp HOME under `sandbox-exec` with no writes to the real one, a build
with the SQLite allocator counted; Playwright's headless shell on the
workspace with three sessions, each fed real transcript lines and hooks, 36
events in 25 s, after a 25 s warm-up. One of the sessions is on a branch with
a few hundred changed files. Two runs of each build, interleaved:

- **Footprint:** 189 and 157 MB → 98 and 100 MB. In earlier runs of the same
  stand the changes below alone gave 105–123 MB, and `GCPercent` 50 the rest.
- **CPU:** 2.6% of a core in all four.
- **The window's page,** in Playwright's WebKit instead (`footprint` of its
  WebContent process, four samples 30 s apart in each of two runs): 209 MB on
  average (177–256) → 153 MB (132–171), with the same 2,834 elements.
- **The session diff** (`GET /v1/sessions/{id}/diff`): 4.7 MB in about 450 ms
  → 58 KB in 190 ms. The window asked for every patch every 20 s to show names
  and counts, and kept the last eight answers. Patches are now read as files
  are opened, the diff is one `git diff` instead of four, and an untracked
  file costs no process.
- **git processes** in those 25 s: 28 → 22 or 23. What is left is `git status` for
  the projects being worked in, one per project about every 4 s; it now rests
  where it is slow (21-app.md § Projects, *Git state without polling*). A
  repository's address and branch (`gitremote.Lookup`, five processes) are
  asked of git once a minute only when its `HEAD`, settings or remotes'
  default branches changed, else every 15 minutes (`internal/api/repocache.go`).

**A window left open for five hours, 2026-12-27.** The owner's own app
(0.250.2, five sessions): 795 MB in the window's WebContent process and
321 MB in the daemon, against 345 and 210 MB on the stand above after four
minutes, where both had levelled off. What was found:

- **Date formatters.** `heap` on the live window counted between 2,100 and
  7,300 ICU date formatters, about 185 more a second between collections:
  `toLocaleTimeString([], {…})` and its two siblings build an
  `Intl.DateTimeFormat` for one string. In WebKit that is 31 µs and about
  13 KB each against 0.4 µs for a kept one. `dateWords`
  (`ui/src/lib/dateformat.ts`) keeps one per shape; its test fails on a
  direct call. On the stand the window's level did not move (345 → 340 MB,
  within noise): there the formatters are a small part of the garbage.
- **No leak in the page.** Chromium's heap snapshot after a collection:
  51 MB with every tab seen, 54 MB after twelve more tab switches, most of
  it terminal buffers. The rest is garbage WebKit has not collected.
- **Go cannot give memory back on macOS after it starts a process.** The
  runtime returns pages with `MADV_FREE_REUSABLE`. On pages resident at a
  `fork` and not written since, the call succeeds and does nothing: a
  program that freed 200 MB showed a 9–11 MB footprint, and 201–205 MB after
  running `/usr/bin/true` (three runs each, go1.27.5, macOS 27.3). The daemon
  runs git all day, so on a Mac its footprint keeps the height of its
  highest spike. Mapping the pages anew does return them, which only the
  runtime can do.
- **Tried and not kept: a soft limit of 128 MiB** instead of 256. It cut the
  spike, but the footprint was not steadily lower (146 MB against 136 and
  167) and the first minute's bursts cost up to twice the CPU.

**A hook's start,** the same day, 120 runs of each: the desktop app's
`caprock hook` 9.9 ms, the separate `caprock-hook` of the archives and
Homebrew 5.2 ms (median). An agent's step runs two. The app now ships
`caprock-hook` too, and an update moves the hooks to it. About 3.4 ms of the first
is package initialisation (`GODEBUG=inittrace=1`), most of it small; the one
large piece, 0.7 ms, was Pocket's key pattern and is gone. A pattern with a
large repeat (`{8,500}`) at package level costs every start: bound the length
in code instead.

**The sessions list,** the same day, on a copy of the owner's database
(385 MB, 93,000 events, 200 sessions listed): 190 ms on every request, of
which SQLite was a small part. 155 ms went on the names of sessions with
neither a name nor a title: each request looked for file paths in up to eight
whole first prompts of every one. The line found is now kept per session
(`recentEntry.promptLine`), and the prompts are not: 190 → 32 ms, and the live
sessions alone 14 → 3.4 ms (six requests, two alternating runs of each build,
the same 200 names). The first request after a start is as it was, 270 ms.
The CPU profile blamed `os.Stat` for half of it, which timed inside the daemon
was 12 ms: on macOS a profile over-counts system calls, so time the part
itself before fixing it.

SQLite itself was left alone: six statements over 300 ms in the owner's log in
twelve days, and most reads answer in 1 to 50 ms.

What these cost on Windows, where starting a process is dearer, was not
measured.

## Release checklist

Cadence: about one release a day bundling every merged pull request, an out-of-band patch only for breakage ([docs/RELEASING.md § How often to release](../docs/RELEASING.md#how-often-to-release-2026-11-24)).

1. `14-build-status.md` and README progress bars updated; changelog assembled from its fragments (`python3 scripts/changelog.py assemble X.Y.Z YYYY-MM-DD`, see [docs/RELEASING.md](../docs/RELEASING.md)).
2. `ci.yml` green on `master` including all Windows jobs.
3. `git tag vX.Y.Z && git push --tags` → `release.yml` builds and publishes the release and pushes the Homebrew formula.
4. Verify: `brew untap dspv/tap 2>/dev/null; brew install dspv/tap/caprock; caprock --version`.
5. The desktop app's `.dmg` is on the release and `Casks/caprock-app.rb` in the tap at the new version (`app-macos`, or `make app-release TAG=vX.Y.Z` by hand).
6. The plugin's mirror for Claude's directory: `scripts/sync-plugin-mirror.py` shows what it lacks; `--push` only on the owner's yes ([docs/RELEASING.md § The plugin's mirror](../docs/RELEASING.md#the-plugins-mirror)).
