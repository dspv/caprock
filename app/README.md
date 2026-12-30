# Caprock desktop app

A thin [Tauri v2](https://v2.tauri.app/) shell around the dashboard the Caprock
daemon already serves ([ADR-038](../.ai/08-decisions.md#adr-038--the-desktop-app-is-a-thin-tauri-v2-shell-around-the-existing-react-ui-and-xtermjs-on-the-go-daemon)).
The window loads `http://127.0.0.1:<port>/?app=1#/app` from the daemon, so the
UI and the API always come from the same release. The Rust side owns only the
window, finding or starting the daemon, and what a browser tab cannot do. The
product spec is [.ai/21-app.md](../.ai/21-app.md); the work packages are in
[.ai/22-app-plan.md](../.ai/22-app-plan.md).

## Build and run

You need Go, Node 22 and Rust (stable, via [rustup](https://rustup.rs)). On
Linux you also need WebKitGTK 4.1:
`libwebkit2gtk-4.1-dev libgtk-3-dev librsvg2-dev libxdo-dev libssl-dev`.

On Windows and Linux the app compiles whisper.cpp for voice input
([ADR-104](../.ai/08-decisions.md)), through `whisper-rs` (pinned in
`Cargo.toml`): that takes **CMake** and **libclang** (bindgen reads
whisper.cpp's header). Linux also needs the ALSA headers for the microphone.

- **Linux:** `cmake libclang-dev libasound2-dev` besides the above.
- **Windows:** CMake and LLVM (`winget install Kitware.CMake LLVM.LLVM`),
  then `LIBCLANG_PATH` set to LLVM's `bin` folder (`C:\Program Files\LLVM\bin`)
  if bindgen does not find it; the MSVC build tools Rust already needs do
  the rest.
- **macOS** builds none of it (Apple's recogniser answers there, ADR-102);
  `cargo clippy --features offline-voice` compiles the engine on a Mac
  for checking, and then needs CMake too.

Build with `make` on Windows (`make app-bundle`): it passes MSVC's
optimisation flags to whisper.cpp, which a bare `cargo build` leaves out, and
speech is then recognised many times slower.

The ggml CPU flags (`GGML_NATIVE=OFF`, AVX2, FMA, F16C) are set in the
repository's `.cargo/config.toml`, so a build runs on more processors than
the one it was built on.

```bash
make app          # debug build, run it: finds or starts a daemon
make app-test     # cargo fmt --check, clippy -D warnings, cargo test
make app-bundle   # release bundle(s) in app/src-tauri/target/release/bundle
make app-bundle APP_BUNDLES=app   # macOS: the .app only (the .dmg step drives Finder)
make app-release TAG=vX.Y.Z       # macOS: the universal .dmg for a release (docs/RELEASING.md)
```

Each target first builds the daemon from this checkout into
`src-tauri/binaries/caprock-<rust host triple>`, the terminal holder into
`src-tauri/binaries/caprock-pty-host-<rust host triple>` and the hook program
into `src-tauri/binaries/caprock-hook-<rust host triple>`, which Tauri bundles
as sidecars; the app installs all three into its data directory's `bin/`. Bundle id `dev.caprock.app`, minimum macOS 13. Local builds are
ad-hoc signed on macOS; releases carry the Developer ID (docs/RELEASING.md).

On macOS the targets also wrap the holder in **Caprock Terminal.app**
(`scripts/terminal-helper.sh`, sources in `src-tauri/helper/`): bundle id
`dev.caprock.terminal`, its own microphone usage string and audio-input
entitlement, signed before the bundler signs the app, which does not sign a
nested bundle. `bundle.macOS.files` puts it in `Contents/Helpers/`, and the
app copies it beside its daemon as `<data_dir>/bin/Caprock Terminal.app`
(the old bundle renamed aside, so a terminal running from it is not
disturbed). The daemon starts terminals in it, disclaimed, so whatever runs
in a Caprock terminal asks macOS for the microphone or a folder as Caprock
Terminal ([ADR-101](../.ai/08-decisions.md#adr-101--caprock-terminals-answer-to-macos-as-caprock-terminal-a-signed-helper-app)).

## The app icon

`app/icon-src/icon.svg` is the source: a bold white C on a near-black
squircle, with a green dot in its mouth — a session running. It is drawn on
the macOS icon grid (an 824 px tile with 100 px clear on every side of 1024)
so it sits the same size as its Dock neighbours, and it is a letter rather
than a shape so it reads at a glance among them (owner, 2026-10-13, after the
amber triangle got lost in the Dock). After editing it, run
`app/icon-src/render.sh` (needs `rsvg-convert` and `magick`); it writes every
PNG, `icon.icns` and `icon.ico` in `src-tauri/icons`, and the menu bar's
`tray.png` from `tray.svg`, all committed. The dashboard's favicon and
home-screen icons (`ui/public/favicon.svg`, `ui/icons/`) carry the same mark;
`scripts/make-icons.sh` renders their PNGs.

An in-app update replaces the bundle in place, and macOS keeps drawing the
icon it cached for the old one. So on macOS the app sets its own Dock tile
from the bundle's `icon.icns` on every launch, and the first launch of each
version (recorded in `<data_dir>/app-last-run-version`) touches the bundle
and re-registers it with LaunchServices (`lsregister -f`) in the background
(`src/dock_icon.rs`). It never restarts the Dock or Finder; a development
build (`cargo run`) does neither.

## Trying a change on your own Mac

`make app-local` builds this checkout's app and puts it in place of the one
in `/Applications`, without a release (`scripts/app-local.sh`):

```bash
make app-local          # build, install over /Applications/Caprock.app, relaunch
make app-local-revert   # back to the release: brew reinstall --cask dspv/tap/caprock-app
```

1. **Build.** The dashboard is rebuilt only when `ui/` changed since the last
   run; then the daemon, stamped `<last tag>-dev+<commit>` (with
   `.dirty.<time>` for uncommitted changes); then a release `.app` for this
   Mac's architecture only — no universal binary, no `.dmg`. Cargo keeps its
   own cache in `src-tauri/target/app-local` with fat LTO off and incremental
   compilation on, and runs 4 jobs (`CARGO_BUILD_JOBS`) so the build does not
   push a 16 GB machine into swap.
2. **Check.** Bundle id, version, the bundled daemon's `caprock version`, the
   ad-hoc signature, and no quarantine flag (a bundle built here has none).
3. **Install.** The new bundle is copied beside the old one, the running app
   is sent SIGTERM (it quits as with Cmd+Q, saving its window), and two
   renames swap the bundles. Only the app running from that folder is
   stopped.
4. **Relaunch** with `open -a`, then wait for the daemon: the app finds its
   own daemon at another version than the one it carries and puts its copy
   in place through `/v1/shutdown` and a start (ADR-040). Sessions keep
   running in their pty-hosts (ADR-033).

It prints how long each step took and the daemon's version before and after.
About Caprock and the status strip show the dev version; the update notice
offers only a release newer than the one the build was made after.
`make app-local-revert` quits the local build, reinstalls the released cask
and starts it, and the released app puts its daemon back the same way. A
daemon that applied a new migration leaves the database at that schema; the
older daemon runs on it, skipping the migrations it does not know.

Measured on an M1 Pro with 16 GB, 2026-10-06: the first run 6 min 50 s
(the cargo cache is empty); after that 33 s with nothing changed, 40 s for a
dashboard change, 32 s for a change to the shell's Rust. Each new daemon is
new ad-hoc-signed code, so macOS may ask for folder access again, as it does
after a release.

`APP_DIR` installs somewhere else; `APP_LAUNCH=exec` starts the executable
with `APP_LOCAL_ENV` (KEY=VALUE words) added to its environment instead of
going through LaunchServices, and `APP_LAUNCH=none` does not start it. Run
against a throw-away data directory the way the next section describes:

```bash
T=$PWD/.t; mkdir -p $T/home $T/data $T/bin
echo '{"port": 4517}' > $T/data/config.json
echo '{"background": false}' > $T/data/app.json
echo '{"accelerator": null}' > $T/data/app-hotkey.json
go build -o $T/bin/claude ./testdata/fakeclaude      # never the real claude
APP_DIR=$PWD/.apps APP_LAUNCH=exec CAPROCK_DATA_DIR=$T/data \
APP_LOCAL_ENV="HOME=$T/home CAPROCK_DATA_DIR=$T/data CAPROCK_SERVICE_LABEL=dev.caprock.apptest \
CAPROCK_APP_BACKGROUND=1 PATH=$T/bin:/usr/bin:/bin" make app-local
```

On Linux and Windows the target says it is macOS-only and does nothing.

## Finding the daemon

The supervisor (`src-tauri/src/supervisor.rs`) works on the data directory the
daemon uses (`$CAPROCK_DATA_DIR`, else `<user config dir>/caprock`):

1. It reads `runtime.json` and asks `/healthz` and `/v1/status`. A daemon that
   answers is used, whoever installed it — Homebrew, Scoop, `go install` or
   this app. One data directory never gets a second daemon: the configured
   port's bind is the lock.
2. A daemon whose `api_level` is below the app's `MIN_API_LEVEL` is refused
   with an upgrade screen: its package manager's command (copy button), or
   **Update** when the app installed it, which replaces the binary and restarts
   it through its own `/v1/shutdown`.
3. With no daemon on the first run, the app asks once, with the **Keep Caprock
   running in the background** switch on by default (decision 7). On macOS
   it always copies the bundled daemon to `<data_dir>/bin/caprock`
   (ADR-040). Elsewhere it uses
   the `caprock` formula's binary when Homebrew installed one (a
   `/opt/homebrew`, `/usr/local` or Linuxbrew `bin/caprock` that resolves into
   a Cellar), else copies the bundled daemon to `<data_dir>/bin/caprock`; then
   it runs `caprock service install` when the switch is on, and falls back to
   `caprock up`. The choice
   is stored in `<data_dir>/app.json`; later launches start the same way
   without asking. The macOS app menu keeps the switch afterwards.
4. It polls twice a second: `/healthz`, with `/v1/status` every 10 s while
   `runtime.json` names the same daemon; every 5 s while the window is hidden,
   and at once when it is shown again. A daemon found running is kept
   through a hiccup (`discovery::Watch`): refused, reset or garbled checks
   count as a stop only after 5 s of nothing but failures (`ERROR_GRACE`),
   and a daemon that takes the connection but answers late only after 20 s
   (`SLOW_GRACE`); one answer resets both. `/v1/status`, which runs database
   queries, decides nothing: when `/healthz` answers and it does not, the
   last status is kept. On the owner's Mac (2026-10-28) a daemon running for
   15 h was shown as stopped and back dozens of times a day before this. A
   real stop is still seen at once: `runtime.json` removed or naming another
   daemon, or, on macOS and Linux, its pid no longer alive (Windows has no
   pid check and relies on the 5 s). Then, gone for 1.2 s more, it is shown
   as stopped (the bundled page, with **Start it now**). Every such
   transition writes its reason to `app.log` (the error kind and message or
   the HTTP code, how many checks failed over how long); brief failures it
   recovered from are summed into one line per 10 minutes at most.
   When one answers again, on any port,
   the window returns to the dashboard at the route it was on.

The app never stops a daemon it did not install, and quitting it leaves the
daemon and every session running. One exception, on macOS only (ADR-040):
when the running daemon is a Homebrew formula's and the bundled one is not
older, the app installs its copy, shuts the formula's daemon down through
`/v1/shutdown` and starts its own (as a login service when one was
registered), once per launch; `"own_daemon": false` in `app.json` turns this
off. A formula's binary lives at a new Cellar path every release, and macOS
lists each path as another "caprock" under Privacy & Security. The same
move replaces the app's own daemon when the bundle carries a different one
— another version, or the same version built differently — so a new
release, a local build and a step back to a release each leave the daemon
matching the app. Only a bundled app does it: `make app` (`cargo run`)
leaves the running daemon alone.

SIGTERM quits the app as Cmd+Q does (`src-tauri/src/sigterm.rs`): the window's
size and place are saved and the daemon keeps running.

## When the window goes blank

A white (or empty) window comes back by itself; nobody has to quit the app
(`src-tauri/src/recover.rs`, `.ai/21-app.md` § A blank window recovers by
itself):

- **The WebView's content process ended.** macOS ends it under memory
  pressure, and Tauri leaves the view blank. On macOS the app reloads that
  webview — the main window, Mail, the popover or a browser tab's page — at
  once the first time, then after 2 s, 10 s and a minute when it keeps
  happening within ten minutes.
- **A load the shell asked for never finished** (the launch's first page, a
  move back to the dashboard, a reload after a daemon swap): a navigation cut
  off before anything arrived fires no event. While the daemon answers, the
  monitor loads the page again after 10 s, then 20 s, 40 s and every minute.
- **The page loaded but drew nothing** (a file of it did not load, or a throw
  before React drew): the page's own watchdog in `ui/index.html` shows
  *Reconnecting to Caprock…* with **Reload**, and reloads once `/healthz`
  answers, five times in ten minutes at most.

Each of these, and the dashboard's crash screen, writes one line to
`<data_dir>/app.log` (`src-tauri/src/applog.rs`; `app.log.1` keeps the
previous 256 KiB): the time in UTC, the window, and what happened. It is a
local file and nothing reads it but the user; an address in it keeps its
port and path, never the route or the query. Asked why a window went white,
read the lines around that time:

```bash
tail -n 50 ~/Library/Application\ Support/caprock/app.log
```

## What a page may call

Commands are granted per origin (`src-tauri/capabilities/`):

| Command                  | Daemon page | Bundled page | Popover | Mail window |
| ------------------------ | ----------- | ------------ | ------- | ----------- |
| `daemon_status`          | yes         | yes          | no      | no          |
| `open_external`          | yes         | yes          | no      | yes         |
| `pick_folder`            | yes         | no           | no      | no          |
| `notify`                 | yes         | no           | no      | no          |
| `withdraw_notifications` | yes         | no           | no      | no          |
| `start_daemon`           | no          | yes          | no      | no          |
| `update_daemon`          | no          | yes          | no      | no          |
| `set_background`         | no          | yes          | no      | no          |
| `set_tray`               | yes         | no           | no      | no          |
| `set_badge`              | yes         | no           | no      | no          |
| `set_zoom`               | yes         | no           | no      | no          |
| `hotkey_status`          | yes         | no           | yes     | no          |
| `register_hotkey`        | yes         | no           | no      | no          |
| `tray_open`              | no          | no           | yes     | no          |
| `tray_hide`              | no          | no           | yes     | no          |
| `tray_fit`               | no          | no           | yes     | no          |
| `app_update_status`      | yes         | no           | no      | no          |
| `app_update_check`       | yes         | no           | no      | no          |
| `app_update_install`     | yes         | no           | no      | no          |
| `app_update_asked`       | yes         | no           | no      | no          |
| `app_welcome`            | yes         | no           | no      | no          |
| `clipboard_image`        | yes         | no           | no      | no          |
| `capture_webview`        | yes         | no           | no      | no          |
| `read_dropped_image`     | yes         | no           | no      | no          |
| `read_dropped_text`      | yes         | no           | no      | no          |
| `open_mail_app`          | yes         | no           | no      | no          |
| `open_mail_window`       | yes         | no           | no      | no          |
| `browser_tab`            | yes         | no           | no      | no          |
| `app_log`                | yes         | no           | no      | no          |
| `dictation_status`       | yes         | no           | no      | no          |
| `dictation_start`        | yes         | no           | no      | no          |
| `dictation_stop`         | yes         | no           | no      | no          |
| `voice_model_status`     | yes         | no           | no      | no          |
| `voice_model_download`   | yes         | no           | no      | no          |
| `voice_model_cancel`     | yes         | no           | no      | no          |
| `voice_model_remove`     | yes         | no           | no      | no          |
| `voice_model_reveal`     | yes         | no           | no      | no          |

A page on any other origin gets nothing; `cargo test` checks each refusal.
The `dictation_*` commands are voice input in the chat (ADR-102 on macOS,
ADR-104 on Windows and Linux, `src-tauri/src/dictate.rs`); the
`voice_model_*` ones are Settings → Look & input → Voice input on Windows and Linux
(`src-tauri/src/voicemodel.rs`): the model's state, its download from
huggingface.co on a click (SHA-256 checked against hashes compiled in),
cancel, delete, and show in the file manager. On a Mac every
`voice_model_*` command but the status refuses.
A browser tab's page (`browser-<id>`, the in-app browser, ADR-075) is a
window no capability names, so it gets nothing either, even on
`127.0.0.1`. `browser_tab` (`{id, act}`, `src-tauri/src/browser.rs`) is how
the dashboard opens, places, shows, hides, navigates, pauses, measures and closes
those windows; it is never called while the in-app browser is off.
The `app_update_*` commands are the app's updater (F20, `src-tauri/src/updater.rs`,
ADR-042): the state (`{version, supported, blocked?, asked, phase, …}`), a
check of `latest.json`, the signed install and restart, and the first-launch
question; every change also arrives as `caprock:app-update` in the page. The
updater plugin's own commands are granted to no page. `clipboard_image`,
`capture_webview` and `read_dropped_image` are the feedback form's
screenshots (`src-tauri/src/capture.rs`): a PNG onto the OS clipboard, the
app's own page as a PNG, and an image file from the last drop on the window;
the clipboard manager plugin's own commands are granted to no page.
`app_log` (`{message}`) adds one line to the app's own log on this machine
(`<data_dir>/app.log`, § When the window goes blank): the crash screen and
the page's start-up watchdog say why they showed. A message is one line of
at most 600 characters, and a run takes 200 at most.
`read_dropped_text` reads a `.md` or `.txt` file (at most 1 MiB, UTF-8) from
the last drop the same way, for the brief of New project from a template.
`open_external` opens `http`, `https` and `mailto`, plus `tg:` only when an
app on the machine is registered for it (`open` on macOS, the registry on
Windows, `xdg-mime` on Linux), else it refuses so the page falls back to
t.me (the share sheet's *Send to someone in Telegram*); a Cmd/Ctrl+click on
a link in a terminal goes through it (`ui/src/lib/termlinks.ts`), and so
does the default browser picked in the chooser a ⇧⌘-click (Ctrl+Shift+click)
opens. Another browser picked there is opened by the daemon
(`POST /v1/browsers/open`), not by the shell: the shell has no command that
names a browser.
`open_mail_app` and `open_mail_window` open Mail in a window of its own, never
as a tab in the workspace (`src-tauri/src/mail.rs`, `ui/src/lib/mailwindow.ts`).
The page asks `open_mail_app` first: on macOS it launches or brings forward
the installed Caprock Mail preview ([`mail-mac/`](mail-mac/README.md)) —
`/Applications/Caprock Mail.app` or `~/Applications/Caprock Mail.app`, only a
bundle whose Info.plist names `dev.caprock.mail.preview` — with `open`, off
the main thread, and answers `true`; elsewhere, or with no such app, `false`.
Then `open_mail_window`: a second window of the app, labelled `mail` and
titled *Caprock Mail*, on the daemon's `/?mail=1`, focused when it is already
open; `false` with no daemon to load it from. That window has the main
window's link rule (`shell::allow_navigation`: the daemon's own pages stay,
any other link opens in the browser), saves downloads the same way, follows
a daemon that moved port or was replaced, and may call `open_external` alone
(`capabilities/mail.json`). Only when both answer `false`, or the shell is
older than these commands, does the page open `/?mail=1` in the system
browser: Caprock's window has no Mail tab since 2026-12-10 (ADR-057).
`notify` shows one OS notification (`{title, body, id?, sessionId?,
promptId?, actions?, machine?}`); the page decides when (`ui/src/lib/notify.ts`,
WP-09). On macOS, inside the `.app`, it goes through UNUserNotificationCenter
(`src-tauri/src/notify_macos.rs`): an approval with `actions`
`["allow","deny"]` carries **Approve** and **Deny**, one with `["deny"]`
**Open in Caprock** and **Deny**. The shell answers a button itself with
`POST /v1/agents/{sessionId}/permission` `{id: promptId, choice}` to the
loopback daemon it is connected to, so the window stays where it is; a 409
is followed by an "Already answered" notification. With `machine` (a prompt on
another computer this one reaches, ADR-067) the same button posts to
`/v1/m/{machine}/v1/agents/{sessionId}/permission` instead, answered there
through the daemon's link, and a click opens `#/m/{machine}/session/{sessionId}`
through `caprock:open-route`. A click on the body opens the session as the
tray does. macOS asks for permission on the first
notification. `withdraw_notifications` (`{ids}`) removes delivered ones by
their notify id: the page calls it when a session's prompt goes away, so a
prompt answered in the terminal or on the card leaves no Approve button behind
(macOS; a no-op elsewhere). Everywhere else, and from `cargo run` (no bundle), the official
`tauri-plugin-notification` shows a title and body only. The window turns WKWebView's background throttling off (macOS 14+),
or a hidden or covered page would not hear the frame until brought forward.
Every show from the menu bar, tray or hotkey first dispatches `caprock:shown`
in the page, so it is not taken for a click on a notification.

## Contract with the UI (`ui/`)

- **Detection.** `window.__TAURI_INTERNALS__` exists, and the shell sets
  `window.__CAPROCK_SHELL__ = {app, platform, titlebarInset, trafficLightsInset}`
  before any page script runs.
- **Entry route.** `APP_ROUTE` in `src-tauri/src/shell.rs` is `/?app=1#/app`,
  matching `APP_ROUTE` and `APP_QUERY` in `ui/src/lib/appmode.ts`.
- **Title bar.** On macOS the title bar is transparent and the traffic lights
  sit over the page's top-left corner. Until the page sets
  `data-caprock-chrome` on `<html>`, the shell pads `body` by 28 px and adds a
  draggable strip. A page that sets it lays out around
  `--caprock-titlebar-inset` and `--caprock-traffic-lights-inset` itself and
  marks its own drag areas with `data-tauri-drag-region`.
- **Daemon gone.** A page that calls `daemon_status` at least every 2 s owns
  the "daemon stopped" state (its own banner, no reload); otherwise the shell
  switches to its bundled page and back.
- **Tray and badge.** The page computes what the menu bar or tray shows
  (`set_tray`: title, tooltip, read-only lines, waiting sessions) with the
  dashboard's own formatting, and the badge count (`set_badge`); the shell
  only draws them (`ui/src/lib/tray.ts`). A waiting session clicked in the
  tray brings the window up and dispatches
  `CustomEvent('caprock:open-session', {detail: <session id>})` on `window`.
  The page opens that session's tab; a notification's click does the same.
- **Links and files.** `target="_blank"`, `window.open` and any navigation off
  the daemon's origin open in the system browser; a download asks where to
  save. While the daemon restarts (an update), a page on its address is the
  window reloading itself and is refused without opening a browser tab.

## Menu bar, badge and global hotkey

- **Menu bar / tray** (`src-tauri/src/tray.rs`): Claude's and Codex's 5-hour
  and 7-day windows with their reset clocks, today's spend, and the sessions
  waiting for your approval, each opening its session. macOS shows the 5-hour
  figure and the waiting count beside the icon. When the daemon stops, the
  menu says so and the badge clears. After a live `reset` (frames lost),
  the summary is asked again and every live owned session's prompt is
  re-read, so a missed `permission` frame cannot leave the badge stale. Linux needs
  `libayatana-appindicator3-1` (a `.deb` dependency); clicks on the icon
  itself are not delivered there, the menu is.
- **Badge** (`src-tauri/src/badge.rs`): the number of sessions waiting for
  approval on the Dock icon; a dot overlay on the Windows taskbar; the count
  on Linux docks that implement the Unity launcher API. Gone when none wait.
- **Global hotkey** (`src-tauri/src/hotkey.rs`): ⌃⌥⌘C on macOS, Win+Alt+C on
  Windows and Linux by default, changed or turned off in Settings → Global
  shortcut and kept in `<data_dir>/app-hotkey.json`. Pressed with the window
  in front it hides it; otherwise it brings it up. ⌥⌘C was not taken: it is
  Finder's Copy as Pathname and the browsers' inspector. Ctrl+Alt+C was not
  taken: Ctrl+Alt is AltGr on Windows, which types a letter with C on
  Polish, Czech and Hungarian layouts. A shortcut the system refuses is
  shown in Settings with its reason and the previous one stays.
- **Wayland.** Compositors do not give an app a global key: the shortcut is
  registered through X11 and works only under XWayland while an X11 window
  has focus, if at all. Settings says so in a Wayland session; the tray's
  **Show Caprock** still works.
- **Menu bar popover (macOS)** (`src-tauri/src/popover.rs`): a left click on
  the menu bar icon shows a 380 px borderless window under it (popover
  vibrancy, on top, on every Space) with the daemon's `/?app=1#/tray` page:
  sessions waiting for you first, with Approve only when the whole request is
  shown, then Deny and Open; then running sessions; today's spend and the
  Claude and Codex windows with their reset countdown. It is made on the
  first click (or the first peek), not when a daemon answers: a popover
  nobody opened held a second WebKit content process for the life of the
  app. A first click shows the panel at once with a small loading mark
  (`ui/index.html`, the `#/tray` route only) until the page draws; once made
  it is kept. Closing it again after a while crashed the app (WebKit's
  window observer cannot be removed after the panel's class swap), so it is
  not done. It hides on blur or Escape.
  Its page may call only `tray_open` (hide it and show the window, on a
  session when named), `tray_hide`, `tray_fit` (its height, clamped 140–640
  px) and `hotkey_status` (capability `tray`). A right click keeps the native
  menu. The shell dispatches `caprock:tray-shown` and `caprock:tray-hidden`
  in the page; the page asks the daemon only while shown. It is a
  non-activating `NSPanel` (the window Tauri builds changes class to a panel
  subclass laid out like Tao's window, through objc2 — no extra crate):
  opening it, typing in it and closing it leave the app you were in active
  and the main window where it was; only *Open* brings Caprock forward. The
  `snapshot` dev feature can toggle it and report whether the app activated
  (`src/snapshot.rs`), which is how this was checked without input on a
  shared desktop.
- **The peek (macOS)** (`src-tauri/src/peek.rs`, off by default: Settings →
  Desktop notifications → *Show the menu bar panel when an agent needs
  you*): the page marks the waiting rows of `set_tray` that may peek
  (`peek: true` — the switch on, a session Caprock started, a dialog
  waiting) and names the session its front tab shows (`shown`). The shell
  then orders the popover in under the icon with `orderFrontRegardless`
  and never makes it key, so it takes no keystroke; the page hears
  `caprock:tray-shown` with `{peek: true, session}`. A click into it
  (`accept_first_mouse`, so the first click presses Approve) makes it an
  ordinary popover. A global mouse-down monitor (`NSEvent`, no permission:
  only a key monitor would ask for Accessibility) hides it on a click in
  another app; the main window gaining focus, the session no longer
  waiting, 15 s untouched, or `tray_hide` hide it too. `tray_hide`
  takes `answered` (after Approve or Deny), which starts no quiet minute;
  every other dismiss starts 60 s without peeks. Once per session per
  waiting episode, never over a popover the user opened, never for the
  session in the frontmost main window. Windows and Linux have no popover,
  so the shell ignores the fields there.
- **Closing the window.** On macOS it hides the window and the app stays in
  the menu bar (Cmd+Q or **Quit Caprock** quits; the Dock icon reopens it).
  On Windows and Linux closing still quits, because a tray may not be shown
  at all and a second launch would start a second app.

## Checking it on a machine someone is using

Point everything at a throw-away data directory, port and service label, and
launch without taking focus:

```bash
D=$(mktemp -d); mkdir -p $D/data
echo '{"port": 4517}' > $D/data/config.json
HOME=$D CAPROCK_DATA_DIR=$D/data CAPROCK_SERVICE_LABEL=dev.caprock.apptest \
CAPROCK_APP_BACKGROUND=1 src-tauri/target/release/bundle/macos/Caprock.app/Contents/MacOS/caprock-app
```

`CAPROCK_SERVICE_LABEL` keeps `caprock service install` away from the real
`dev.caprock.daemon` login agent. Write `{"accelerator": null}` to
`$D/data/app-hotkey.json` first, or the test app takes ⌃⌥⌘C.
`CAPROCK_APP_NOTIFY_LOG=<file>` appends each notification to that file as a
JSON line (with its session, prompt and buttons) instead of showing it. To
see real macOS notifications from a test build without touching
`dev.caprock.app`'s permission, copy the bundle, give the copy another
`CFBundleIdentifier` with `plutil`, re-sign it with `codesign --force --deep
-s -`, and start it with `open -g -n --env …`: macOS refuses notifications to
a bundle LaunchServices has not registered at that path (`lsregister -f`
registers one, `-u` forgets it). A build with `--features snapshot` (never
shipped) also reads `CAPROCK_APP_SNAPSHOT_DIR`: a name written to
`<dir>/request` captures the window to `<dir>/<name>.png`, a script written to
`<dir>/eval` runs in the page, and page loads are logged to `<dir>/loads.txt`.
The capture includes the in-app browser's page windows shown over the main
one, and `<dir>/<name>.json` gives every window's frame, so a page drawn past
its tab or the window shows as one; `W H [X Y]` written to `<dir>/size`
resizes (and moves) the main window, and a script in `<dir>/page-eval` runs in
every page window, its answers appended to `<dir>/page-eval.out`. Run the
copy under its own bundle id (as `bench/run-macos.sh` makes one), and move the
window all but 2 px off the display with `size` once it shows: macOS pulls a
restored window back on screen.
For the benchmarks ([bench/README.md](../bench/README.md)): `<dir>/init.js`,
when present at launch, runs before every page's scripts and keeps the window
painting while covered or off screen (WebKit's occlusion detection and App
Nap off); an empty `<dir>/hide` hides the window and turns both back on.
Afterwards: `caprock service uninstall` and `caprock down` with the same
environment.
