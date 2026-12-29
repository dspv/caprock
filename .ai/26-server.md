# A server in one click

**Status: accepted 2026-11-28; P1 and I already have a server built (2026-11-28), a ready server built (2026-11-29, ADR-114, the site's switch off), P2–P4 not.** The decision is
[ADR-109](08-decisions.md#adr-109--a-server-in-one-click-on-the-users-own-provider-account);
this file is its build plan. The server is the user's own, rented on their
own provider account; Caprock writes its setup script, optionally calls the
provider on the user's token, and links it as any other computer
([ADR-067](08-decisions.md), [ADR-108](08-decisions.md)). User docs are in
[docs/machines.md](../docs/machines.md) (*A new server, with a script*).

**A machine already in use** (a work box, not a fresh server) has a lighter
script, with no root and nothing else changed: § Only install Caprock,
change nothing else ([ADR-133](08-decisions.md), built 2026-12-25 for Linux).

## What already exists

- **Linking** (ADR-067, ADR-108): `caprock join <key>` on the server, the
  rendezvous at the laptop's relay, the key's pre-approved Allow
  (`internal/peers/join.go`, `internal/remote`).
- **Running in the background** with nobody logged in: `caprock service
  install` writes a systemd user unit (`internal/service/linux.go`); it
  needs lingering, which today a person turns on by hand.
- **The checklist** (ADR-099): `GET /v1/setup`, its steps run from the
  laptop on a click (`POST /v1/setup/run`), a terminal tab on the other
  computer shown on the laptop.
- **Sign-in commands**: `claude auth login` and `codex login`
  (`internal/subs`), each in a configuration directory of its own for a
  second subscription (ADR-048).
- **Linux builds**: `.goreleaser.yaml` ships `caprock_<version>_linux_amd64`
  and `_arm64` archives (the daemon, the hook shim, the PTY host) with
  `checksums.txt`. Neither is signed yet; the desktop app's update bundle
  is, with minisign (ADR-042), and P1 signs the Linux archives with that
  key (OQ-32, decided 2026-11-28).

## Caprock native

What every server the script sets up has when it is done, on a server that
starts **blank** — nothing assumed preinstalled, not curl, not
ca-certificates, not sudo: the script installs every tool it uses before
it uses it (owner, 2026-11-28). The container test
(`internal/smoke/server_container_test.go`) asserts each item on every
image of the CI matrix:

- [x] Claude Code (`claude --version` as `caprock`), Codex (`codex
  --version`), Git and Node.js 20 or newer (Playwright 1.65 needs 20), installed and running.
- [x] The GitHub CLI (`gh --version`) from GitHub's signed package
  repository (`cli.github.com/packages`, its documented install: the
  `githubcli-archive-keyring.gpg` apt source on the Debian family,
  `gh-cli.repo` on EL; Fedora's own on Fedora), and the GitLab CLI (`glab
  --version`) from its release archive, `serverscript.GLabVersion`
  (1.128.0, of 2026-11-03), checked against the SHA-256 of that release's
  `checksums.txt` (read 2026-11-29; added 2026-11-29, ADR-113).
- [x] A headless Chromium for the agents at
  `/usr/local/bin/caprock-chromium`, rendering a page: the distribution's
  `chromium` (Debian, Kali) or `chromium-headless` (Fedora; EPEL with CRB
  on Rocky and AlmaLinux), and on Ubuntu, whose Chromium is a snap only,
  Playwright's headless shell (`playwright@1.65.1`, the version the
  dashboard's e2e pins) with the libraries Playwright installs from the
  distribution. The npm package is checked by the registry's integrity
  hash; the browser archive Playwright downloads over TLS carries no
  published checksum, the one download here without one.
- [x] The server joined and listed on the laptop as an online computer.
- [x] The `caprock` user service running, with lingering on.
- [x] No inbound port: every listening TCP socket on loopback (or sshd's
  ports, keys only, when SSH was chosen), and the firewall on. systemd-resolved's
  LLMNR and mDNS are turned off: Fedora's answered on 0.0.0.0:5355.
- [x] Unattended (Debian family) or automatic (Red Hat family) security
  updates on.
- [x] The server's Caprock the same version as the laptop's (`caprock
  version` there, and the version the laptop lists for it).

## Phases

Each phase is one small PR, green on the three-OS matrix, with its docs in
the same commit (rule 9) and a changelog fragment.

### P1 — the setup script and *Copy script*

- `internal/cloudinit` (name to taste): a pure function from {Caprock
  version, archive SHA-256 per arch, join key, whether an SSH key is
  expected} to a POSIX shell script that cloud-init runs as user data and a
  person can run as root over SSH. Ubuntu LTS and Debian stable first; any
  other distribution stops at the top with a line naming the two.
- The steps of ADR-109's *What the script does*, each idempotent and
  printed before it runs; a failed step stops the script with the step's
  name, which is what the provider's console log shows.
- The laptop fills in the archive's SHA-256 from that release's
  `checksums.txt` when the script is made, from GitHub, where releases are
  published, on that click.
- **Signed archives** (OQ-32, decided 2026-11-28): the release workflow
  signs each `caprock_<version>_linux_<arch>.tar.gz` with the minisign key
  the app updater uses (ADR-042) and publishes the `.minisig` beside it; the
  script carries the public key and verifies the signature before the
  checksum. If that key cannot be handed to goreleaser in CI, P1 ships
  checksum-only, the script's header and `docs/machines.md` say so, and
  signing is **P1b**, its own PR.
- `POST /v1/machines/server-script` (loopback only, never on a device
  allowlist): makes a join key with the 60-minute server lifetime (ADR-108
  amended by ADR-109) and returns the script. The key is in that one answer
  and nowhere else, as ADR-108 requires.
- UI: Settings → Servers (Computers → *Add a computer* until 2026-12-16) → **New server** → *I'll
  create it myself*: the script in full, **Copy**, the per-provider line on
  where to paste it, a countdown while the key is open, and the server's
  page once it joins. Contract in `03-contracts.md` in the same commit.
- `caprock machines server-script` prints the same, for a laptop over SSH.
- Tests: golden scripts per input; `shellcheck` on the output in CI; a run
  of the script in a Debian container on the Linux job with the downloads
  pointed at a local file server and a fake `claude`, ending in a join
  against a local relay (the smoke test's two-daemon setup); the key never
  in a log or file (walk the data directory, as ADR-108's smoke test does).

**As built (2026-11-28).** Where it differs from the plan above, or settles
what it left open:

- The package is `internal/serverscript` (`Render`, `FetchRelease`); the
  route's adapter is `internal/daemon/join.go`, the desk's
  `peers.JoinDesk.NewServer`. Contract: `03-contracts.md` § Join keys.
- **Signing landed in P1, not P1b.** The minisign key is reachable from
  `release.yml` (the app jobs already receive `TAURI_SIGNING_PRIVATE_KEY`),
  so a `linux-sign` job signs each Linux archive with `tauri signer sign`,
  checks the decoded `.minisig` with `minisign` against the public key in
  `tauri.conf.json`, and attaches it. The laptop asks for both `.minisig`
  files when it makes a script: present, the script checks the signature
  and then the SHA-256; absent (every release before the first one this
  job runs on, or a run without the secret), it checks the SHA-256 alone
  and its header says so. Not yet seen working: the first tagged release
  after this lands is its first run. Open: once a signed release exists,
  the laptop should require signatures for that version and later, so a
  missing `.minisig` cannot quietly downgrade a script to checksum-only.
- Supported systems (owner, 2026-11-28): the whole Debian family, found by
  `ID` or `ID_LIKE` in `/etc/os-release` naming `debian` or `ubuntu` —
  Debian 12 and 13, Ubuntu 22.04 and newer, Kali rolling and the systems
  built on them — any version; and the Red Hat family (the second branch
  of the same decision): `ID` or `ID_LIKE` naming `fedora`, `rhel`,
  `centos`, `rocky` or `almalinux`, with `dnf`, firewalld's `drop` zone,
  `dnf-automatic` (security updates, applied) and EPEL for `minisign` off
  Fedora; the user, lingering and SSH steps are the same. The agents need
  Node.js 20 or newer: the
  distribution's when its candidate is, otherwise NodeSource's signed
  repository with Node.js 22 (Ubuntu 22.04's own is 12, 24.04's and Debian 12's 18) on the Debian
  family, the `nodejs:20` module stream on the Red Hat family (EL 9
  defaults to 16), and the step
  stops naming itself if what is installed is still older. Not Arch,
  Alpine or macOS; a Mac server is *Ask for it* on the New server screen,
  a GitHub issue filled in for the user to submit. Kali's
  `unattended-upgrades` is installed and on, but its default origins name
  Debian's security archive, which Kali does not use.
- Codex is `npm install --global @openai/codex` (its documented install),
  not a GitHub release archive. Claude Code is `https://claude.ai/install.sh`,
  run as `caprock`.
- `caprock hooks install` takes no `--yes` (it never asks); the key reaches
  `caprock join` on standard input, so it is in no process's arguments.
- The firewall is `ufw`; with an SSH key it admits the ports `sshd -T`
  names, so a box on another SSH port is not locked out. Without an SSH
  key the script refuses to run over SSH (`$SSH_CONNECTION` set).
- **Tests.** Golden scripts (`internal/serverscript/testdata`, `-update`
  rewrites them); `shellcheck --severity=style` and `sh -n` on both shapes
  in `go test` wherever they are installed (the ubuntu runners have
  shellcheck); the public key held to `tauri.conf.json`'s. The join is the
  smoke test `TestTwoDaemonsJoinWithAServerScript` on all three OS: a
  script made with `caprock machines server-script` against a stand-in for
  GitHub, its key open for an hour, the join with that key on stdin as the
  script does it, and the key in no log or file. **The script run in a
  container is behind build tags** (`smoke servercontainer`, `make
  server-container-test`, Linux with Docker; `CAPROCK_SERVER_IMAGE` picks the
  image, `debian:12` when unset): Ubuntu 24.04 (Hetzner's and DigitalOcean's
  default), Ubuntu 22.04 (the NodeSource path), Debian 12 and 13, Kali
  rolling, Fedora, Rocky Linux 9 and AlmaLinux 9 (the module-stream
  path), each with systemd as
  PID 1 in a privileged container, the release served locally, the relay
  and file server reached through socat on the container's loopback, the
  agents installed for real and signed in to never, ending in the join and
  the § Caprock native checklist read back item by item.
  It is not in `make check` (minutes, a privileged container, package
  mirrors); CI runs it as `ci.yml`'s required `server-container` matrix
  (`ubuntu:24.04`, `ubuntu:22.04`, `debian:12`, `debian:13`,
  `kalilinux/kali-rolling`, `fedora`, `rockylinux:9`, `almalinux:9`) on
  ubuntu-latest when `internal/serverscript/`, `internal/peers/`,
  `internal/daemon/join.go`, `internal/api/serverscript.go`,
  `cmd/caprock/`, the test or `ci.yml` change, and on `workflow_dispatch`;
  plus `ubuntu:24.04` and `rockylinux:9` *over ssh* and *only Caprock* (below).
  Its first runs (#1117) found two gaps the script now closes: it starts
  `user@<uid>.service` itself after lingering (and prints its status and
  journal when that fails), and it installs `procps`, whose `sysctl` `ufw
  enable` runs and a minimal Debian lacks.
  On 2026-12-16 two `ubuntu:24.04` runs (#1442) failed on Ubuntu's mirrors
  mid-sync: a `404 Not Found` on a `python3.12` `.deb` a security update had
  just replaced, and a `Packages.gz` of the wrong size ("Mirror sync in
  progress?"). A user's server meets the same, so the script's `apt_get` tries
  each step three times, reading the package lists again before each retry,
  and the test's own container setup (`aptRetry`) does the same.

### I already have a server

The second path on New server (ADR-109, amended 2026-11-28), for a server
the user already has — the shape of a customer's email: *Address <IP>, user
root; ssh will ask for the password*.

- **The form**: Address (an IPv4 or IPv6 address or a host name), User
  (`root` by default; another user needs sudo), Port (22 when empty).
  `serverscript.SSHTarget.Check`, and the same check in the form, accept
  only letters, digits, `.`, `-` (an IPv6 address: hex digits and colons;
  no zone, no brackets), a Linux user name, and 1–65535: nothing a shell or
  ssh can read as anything else — no space, quote, `;`, `$`, backtick, `@`,
  or a leading `-` that ssh would take as an option.
- **Set up** is `POST /v1/machines/server-ssh`: the script made as
  `server-script` with `ssh_key: true` (SSH stays on, keys only), saved to
  `<data dir>/server-scripts/caprock-setup-*.sh`, mode 0600, and the command
  for this computer's shell, typed into a terminal tab in the home folder and
  not run (`SetupShell`, ADR-046's way; in a browser, the command to copy):
  - root, macOS and Linux: `ssh -p 22 root@<address> 'sh -s' < '<file>'`;
  - root, Windows (PowerShell, the shell tab there): `cmd --% /c ssh -p 22
    root@<address> "sh -s" < "<file>"` — OpenSSH's `ssh.exe` with `cmd`'s
    redirection, byte for byte, where PowerShell's pipe would rewrite line
    endings and encoding;
  - another user: `scp -P <port> '<file>' <user>@<address>:caprock-setup.sh
    && ssh -t -p <port> <user>@<address> 'sudo sh caprock-setup.sh; rm -f
    caprock-setup.sh'` (PowerShell: `; if ($?) { … }`), because sudo's
    password needs a terminal that ssh's standard input cannot be.
- The user presses Enter. ssh asks in that terminal for the host key, the
  password or a key's passphrase; Caprock sees none of it and stores no
  credential. The tab shows each step of the script as the server runs it.
- **Read whole, then run.** The script's steps are one `{ … } </dev/null`
  group, so `sh -s` reads them all before any runs and no step (apt, npm, an
  installer) can read the rest of the script from standard input.
- **Password login off.** With `CAPROCK_SSH_KEY=1` the script writes
  `/etc/ssh/sshd_config.d/01-caprock.conf` (no password, no
  keyboard-interactive, root by key only), which wins over a provider's
  later drop-in (`50-cloud-init.conf`), checks it with `sshd -T`, and
  *reloads* sshd, so the session it runs in stays; the firewall admits
  sshd's ports. The screen says beforehand and while waiting that password
  login is off afterwards: the way in is Caprock, or SSH with a key.
- **The wait outlives the panel** (`ui/src/lib/serverJoinWatch.ts`): the
  user is in the terminal tab, so the key is read every 2 s from there, the
  server's page opens once it joins, and Settings shows the wait again when
  the user comes back. Cancel withdraws the key.
- **The file goes** once its key is no longer waiting — joined, failed,
  withdrawn, replaced or expired (the daemon looks every 5 s) — and every
  such file is removed at the daemon's start.
- **Tests.** `internal/serverscript/ssh_test.go`: the injection list, the
  command per OS and per user, the steps surviving a step that reads
  standard input under `sh -s`. `internal/api/serverscript_test.go`: the
  route refuses a bad target before the daemon sees it, answers no key or
  script, and no device may ask. The two-daemon smoke test makes one, checks
  the 0600 file under the data directory, and sees it removed when the next
  key replaces its own. `ui/e2e/own-server.spec.ts`: the form, the refusal,
  the command as macOS, Windows and Linux spell it typed into a real shell
  tab, the wait back in Settings, the server's page. The container test with
  `CAPROCK_SERVER_VIA=ssh` is the email's flow on a real sshd: root with a
  password, the daemon's command run as it is (ssh's prompt answered through
  `SSH_ASKPASS`), the whole checklist, sshd still on, and the password
  refused afterwards.

### Only install Caprock, change nothing else

The second choice in that form (ADR-133), for a Linux machine somebody
already uses. `serverscript.RenderLight`, `testdata/light.sh`.

- **The form**: a name from `~/.ssh/config` or an address (`_` allowed);
  User and Port may stay empty, and are then ssh's own; root is refused. It
  says what will be put there before the command is made. A box, unticked:
  other people log in there too, and the user trusts them all.
- **The command**: `ssh [-p <port>] [<user>@]<host> 'sh -s' < '<file>'`
  (Windows: `cmd --% /c ssh … "sh -s" < "<file>"`). One login, no sudo. The
  key is inside the file, so in no command line.
- **The script**, as the user who logs in, stops with nothing installed when
  it is not Linux on amd64 or arm64, when it is root, when a tool it needs is
  missing, or when other people can log in and the box was not ticked. Then:
  the archive with its SHA-256 (and its signature where `minisign` is), the
  three programs into `~/.local/bin`, `caprock hooks install`, lingering for
  that user if the system allows it without a password, then `caprock service
  install`, or `caprock up` and the administrator's line; then `caprock join`
  with the key on standard input. A Caprock already running for that user is
  used as it is. It ends with the line that removes it all.
- **Afterwards** the computer is `by_hand` ([03-contracts.md](03-contracts.md)):
  its checklist runs nothing by itself.
- **Tests.** The golden script, shellcheck, and what must not be in it (`internal/serverscript/light_test.go`).
  `TestTheLightScriptOnALinuxMachine` (`CAPROCK_SERVER_VIA=light make
  server-container-test`; in CI on `ubuntu:24.04` and `rockylinux:9`): an
  ordinary user behind a name in an ssh config, with a second account on the
  machine. Refused, then trusted; still online after the ssh session ended;
  every file outside the home folder and the package list as before; run
  again; refused as root.

### Bringing sign-ins (2026-11-29, ADR-113)

The owner, 2026-11-29 (translated): "I want remote machines to set up
seamlessly, as much as possible", then "everything should happen by
itself; fewer clicks is a better experience". Built for every linked
computer, a server or not:

- **The page runs the checklist by itself** (`lib/remotesetup.ts`
  `nextAuto`, `components/RemoteSetup.tsx`): one step at a time, each once
  per open, after its prerequisites (an agent's npm install after Node.js,
  a sign-in after its CLI, the SSH key after a sign-in), waiting for the
  reads after each so two installs never overlap. Steps behind *More* and
  the person's steps never run by themselves.
- **What only the person can do** is *Needs you*: an agent's sign-in, the
  bypass warning, GitHub's device code when the laptop has none to bring.
  An agent's sign-in run now carries `url`, the https page it printed
  (`signInURL`: rows joined where the 120-column terminal wrapped, never a
  localhost callback); the laptop opens it once, on that click, and keeps
  **Open sign-in page on this computer**.
- **Bringing** (`internal/carry`, `internal/api/carry.go`,
  `internal/daemon/carry.go`): the laptop's offer is read from files
  (`readiness.GitIdentity`, `GHSignedIn` and `GHUser`, `GLabHosts`); a
  token is read only for one send (`gh auth token`, `glab config get
  token --host`), posted through `peers.Manager.Do` to `POST
  /v1/setup/carry`, and handed there to `gh auth login --with-token` +
  `gh auth setup-git`, or `glab auth login --stdin`, on standard input. The
  Git identity is `git config --global`. The SSH key is `ssh-keygen -t
  ed25519` there, added with `gh ssh-key add` and `glab api … user/keys`.
  `carried.json` on the laptop keeps what went (names, the computer's line,
  when, removed, the last automatic error) so an item is brought by itself
  once.
- **New checklist rows** (`readiness.BuildTools`): `git_identity`, `glab`,
  `glab_auth`, `ssh_key`; the server script installs gh and glab.
- **Tests.** `internal/carry` with a fake runner (argv, the token on stdin
  only and never in argv, redacted failures, the SSH key made once, a
  refusal named); `internal/readiness/forges_test.go` on fixture files;
  `internal/api/carry_test.go` through two API servers (the token in no
  answer or ledger, the automatic try skipped after a send, a failure or a
  Remove, refused while the switch is off, the receiving route a
  computer's alone) and the agent sign-in URL from fake wrapped output;
  vitest for the step model and the page; `ui/e2e/remote-setup.spec.ts`
  for the whole page. No test runs a real gh, glab, git, ssh-keygen,
  claude or codex.
- **Open.** A GitLab CLI that keeps its token in the system keyring
  (`use_keyring`) may print none for `glab config get token`: the row then
  says so and its sign-in is `glab auth login` there. Codex's `codex login`
  prints a URL whose callback is `localhost` on the computer it runs on:
  opened on the laptop, the last redirect cannot reach it; its device-code
  sign-in is the fix, when its flag is read from the installed version.

### A ready server

Decided in [ADR-114](08-decisions.md#adr-114--a-ready-server-caprock-sells-installs-caprock-and-joins-the-buyers-by-itself)
(2026-11-29): a server Caprock sells, created by the site's fulfilment
(caprock-web `docs/servers.md`) with the setup script the buyer's Caprock
wrote, joining it by itself. Built 2026-11-29; the site's switch is off.

- **The laptop's side** is `internal/serverorder` (sizes and their monthly
  and yearly prices, the
  caprock.dev client, the 0600 order file) and
  `internal/daemon/serverorder.go` (a join desk of its own whose keys live
  24 hours, `peers.OrderJoinTTL`, kept across restarts as
  `peers.KeptJoinKey` and reopened at start with `JoinDesk.Reopen`). The
  script is P1's with `serverscript.Input.Ready`: SSH off, the join tried
  every 30 s for 24 hours. Routes: `03-contracts.md` § Join keys, *A ready
  server*.
- **The site's side**: `POST /api/server-order` keeps the script sealed
  (bound to the order id, 25 hours unpaid); the Stripe webhook matches
  `client_reference_id=server-<size>-<order id>`, creates the Contabo
  instance with the script inside a `#cloud-config` user data, keeps no
  root password, emails nobody, and deletes the script after the create;
  `GET /api/server-order/<id>` answers the progress, the period and the stop
  date.
- **Monthly or yearly** (amended 2026-11-29): $39 / $59 a month or $390 /
  $590 a year, two months free; the order names `period`, the site opens
  that period's payment link with the same reference. Stops and the 3-day
  warning come from the subscription's own dates, whatever its length.
  Contabo stays monthly for a yearly customer; its 12-month term is a later
  cost optimisation.
- **The screen**: Settings → Servers (Add a computer until 2026-12-16) → **Get a ready server** (a *Monthly |
  Yearly* switch, two sizes with that period's Stripe price, the charge on
  the button), Stripe in the browser, then a row in Connected computers
  until the server joins (`ui/src/components/ReadyServer.tsx`). What runs
  after the join is the automatic setup of `feat/seamless-remote-setup`.
- **Which size, and when to suggest one** (owner, 2026-11-29, translated:
  "when the Mac is heavily loaded, offer to try a server with an
  interesting banner … and even without the banner, when someone opens Get
  a ready server, estimate their load and costs and recommend: give a
  choice of two, one cheaper and the one we recommend"). The daemon keeps a
  week of this computer's load, one reading a minute in ten-minute buckets
  (`internal/daemon/loadlog.go`, `<data dir>/load-history.json`): agents at
  once, their memory together, minutes memory ran short. The pure
  `serverorder.Advise` and `serverorder.Suggest` turn it into a size with a
  one-line measured reason and the banner's yes (memory short on 3 or more
  of the last 7 days, *Memory ran short on 4 of the last 7 days.*); the thresholds are in
  `advice.go` and `03-contracts.md` § *Which size, and the overload
  banner*. The screen always shows both sizes; the banner
  (`components/ReadyServerOffer.tsx`: the benefit with the recommended
  size, the measured reason and the price hook; **Details and price…**
  opening a short, large dialog whose *How it works and prices compared*
  opens `caprock.dev/servers` with the recommendation in the URL fragment;
  *Remind me later*, *Not now*)
  shows only while servers are on sale,
  which the daemon asks caprock.dev with a bare `GET /api/server-order`
  only when the banner would otherwise show and at most once a week, the
  answer kept for 7 days in `server-on-sale.json` (the owner, 2026-11-29,
  on a first draft's once a day: "too often"). The site answers that GET
  with `{"on_sale": true|false}` from `SERVERS_ENABLED`, cacheable for
  three hours and logging nothing of the requester (caprock-web
  `functions/api/server-order.ts`, branch `feat/ready-server-recommend`);
  until that is deployed it answers `405`, read as not on sale. The rule-4
  sentence for the call is in CLAUDE.md (owner, 2026-11-30).
- **Tests.** `internal/serverorder` (what is sent, the payment link held to
  Stripe and to the order, the status, the 0600 file), `internal/peers`
  (`TestAKeptServerKeyReopensAfterARestartAndStillJoinsOnce`),
  `internal/api/serverorder_test.go` (the routes, no device may use them),
  `internal/serverorder/advice_test.go` (the sizes and reasons over fixture
  weeks, too little history, the banner's 3-of-7-days threshold, OnSale),
  `internal/daemon/loadlog_test.go` (the buckets, the file, the gate),
  `internal/daemon/serveradvice_test.go` (no question while not
  overloaded, one when the banner would show, none again for 7 days and
  across a restart, no banner on off or unknown), `ui/src/components/ReadyServerOffer.test.tsx`,
  `ui/e2e/ready-server.spec.ts`,
  `internal/daemon/serverorder_test.go` (the status shown, when it is read
  again), the smoke test `TestAReadyServerJoinsAfterTheLaptopRestarts`
  (an order against a stand-in for caprock.dev, the daemon restarted, the
  join with the key from the script, the row reading joined, the key in no
  log or file), `ui/src/components/ReadyServer.test.tsx`,
  `ui/e2e/ready-server-yearly.spec.ts` (the period switch at 1440 and 390 px,
  the order sent with its period), and caprock-web
  `tests/servers/order.test.ts`.
- **Not yet seen working:** Contabo running the `#cloud-config` user data
  (its documentation shows only such examples and names no size limit; the
  script is about 16 KB), the whole order with real Stripe and Contabo, and
  the container test with the ready shape (`servercontainer` runs P1's
  shapes; the ready script differs only in its join retries and header).

### P2 — the Hetzner Cloud path

- `internal/provider` with one interface — prices and server types,
  create (type, location, image, user data, firewall), status, delete — and
  a Hetzner Cloud adapter. The API's request and answer shapes are read from
  its documentation when this is built, with the date, not from memory.
- The token: pasted in New server → *Create it with my Hetzner account*,
  checked with one read call, kept in `internal/secret`, removable. Never in
  `config.json`, an answer, a log, an event, Send secrets or the phone's
  routes; every provider route is loopback-only.
- The picker: types and locations as the API returns them, each with the
  provider's price, labelled *Hetzner's price, read <time>*, in its currency
  with its VAT treatment; nothing Caprock computes. Types the API marks
  unavailable in a location are shown as such, not hidden. The smallest
  available type with at least 16 GB of memory is pre-selected and labelled
  *suggested, not measured* (OQ-31, decided 2026-11-28); any type can be
  picked, and nothing says how many sessions a type holds.
- Create: the P1 script as user data, a provider firewall with no inbound
  rule, a name the user can change; then the server's status until it joins.
- **Delete server**: the typed-name dialog of ADR-109, Forget, then the
  provider's delete; a failure says what is left on the provider and links
  its console.
- The CLAUDE.md rule 4 sentence below, and the same in `00-index.md`'s copy
  of the rule, in this PR.
- Tests: a fake provider API (`httptest`) that records each request and
  answers create, status, delete and prices, including rate limits, an
  unavailable type, a bad token and a create that never boots; a test that
  the token appears in no answer, log or file but the secret store; a test
  that no request goes to the provider before a token is saved.

### P3 — signing in from the laptop, and readiness

- The server's page opens on its checklist right after the join. *Sign in
  to Claude Code* runs `claude auth login` in a terminal tab there (the
  ADR-099 #1088 path); the URL it prints is a link in that tab that opens
  the laptop's browser on a click; the user pastes the code back. Codex with
  its device-code sign-in, the same way. What a headless `claude auth login`
  prints and asks is read from the installed version when this is built.
- Readiness for a server adds: the systemd unit active, lingering on, the
  firewall on, SSH password login off, unattended upgrades on — each read,
  never changed, by the server's own daemon.
- *Then close your laptop*: one line once an agent runs there, saying the
  session goes on and the laptop reconnects when it wakes.
- Two optional rows during setup, off by default (OQ-33, decided
  2026-11-28):
  - *Pair your phone with this server too*: the laptop asks the server's
    daemon for an ordinary phone pairing code (never a computer code, never
    above the phone's role) and draws its QR; the phone lands in the
    server's device list, which the laptop shows. **Built 2026-11-30, and
    not during setup only:** a card on every linked computer's page (a
    ready server or any other) while the link is up, because the
    caprock.dev/servers FAQ tells buyers *Pair the phone with the server as
    well to follow the server's agents* (live since 2026-11-30), so it has
    to work after setup too (owner). The server still refuses it unless the
    request comes over the authenticated computer link from a computer
    allowed there with the controller role — the highest a device has; its
    own clients use Settings → Phone, and a phone of either role is refused
    (`GET /v1/pair/phones`, `POST`/`DELETE /v1/pair/phones/code`;
    [03-contracts.md § Who may connect](03-contracts.md),
    `internal/api/pairphone.go`).
  - *Move the Telegram bot here*: the bot token crosses the link as Send
    secrets carries a value, the server starts polling, and the laptop stops
    polling and switches to *Send through <server>* (ADR-047, #1100) in the
    same step, so one poller remains.
- *Update Caprock there* (OQ-34, decided 2026-11-28): shown when the two
  versions differ; it types the server install's upgrade command (as `GET
  /v1/update` names it there) into a terminal tab on the server, shown on
  the laptop, and the user presses Enter. No minimum version is enforced on
  the link; an older side answers 404 to a route it lacks.
- Tests: the readiness reads on fixtures of each file and command output;
  the sign-in path with a fake `claude` that prints a URL and waits for a
  code; nothing of the credential in any answer; the phone code is a phone
  code with the phone's role and is refused to anything but an allowed
  computer of the controller role through its link; the bot move
  leaves exactly one poller, and a failed move leaves the laptop polling;
  *Update Caprock there* types and never presses Enter.

### P4 — a browser for agents

- The headless Chromium itself is installed by the script on every server
  (§ Caprock native, 2026-11-28), not a switch.
- Making it the agent's browser (an MCP server or the agent's own browser
  setting) is a separate switch per agent, written as ADR-099's Claude in
  Chrome row writes its setting: every other key kept.
- Tests: the setting written through the ordered codec.

### One 2nd Brain across computers (2026-11-29, ADR-118)

A ready server or any linked computer the user chose gets a copy of the laptop's 2nd Brain
and sends back what its own sessions learn, every three minutes, through the
same link (`POST /v1/brain/sync`, in a computer's scope; contract:
[03-contracts.md § 2nd Brain across computers](03-contracts.md)). The laptop
drives it because the link is one-way; the server answers recall, the
handoff and the MCP tools from its own database. The user
ticks each computer once in Settings → Computers; linking shares nothing. Proven on two real daemons through a
relay on loopback (`machines_phase2_test.go`); not yet between a real laptop
and a real server.

## Rule 4

The draft sentence for `CLAUDE.md` rule 4, to land with P2 (not before: P1
adds no destination), after the voice-model sentence:

> And one provider, on the user's own token: with a Hetzner Cloud API token
> pasted in Settings → Servers → New server, Caprock calls that provider's
> API to list its prices, create a server with the setup script the screen
> shows, read its status and delete it, and sends it nothing else
> (ADR-109).

In `CLAUDE.md`, *ADR-109* links to `.ai/08-decisions.md` as the rule's other
ADRs do.

## Not in this plan

- A managed server Caprock runs (ADR-109 keeps it as a later paid option).
- Providers other than Hetzner Cloud on path B, until someone asks.
- A desktop or remote browser for the person on the server.
- The server's Caprock updating itself (*Update Caprock there* types the
  command; the user runs it).
