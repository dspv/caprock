//! The daemon supervisor (WP-02): use a running daemon, else start the bundled
//! one, and follow it through restarts. Rules it keeps (.ai/21-app.md
//! § Architecture):
//!
//! - One daemon per data directory. A running daemon always wins, whoever
//!   installed it (Homebrew, Scoop, `go install`, this app); the daemon's
//!   own `<data_dir>/caprock.lock` (and the configured port's bind) stops a
//!   second one, after waiting 5 s for a restarting one to let go.
//! - Never stop a daemon it did not start. Quitting the app leaves the daemon
//!   and every session running.
//! - Only a Homebrew `caprock` or the bundled one (from `<data_dir>/bin`)
//!   runs, with fixed arguments: `service install`, `service uninstall`, `up`.
//! - macOS only (ADR-040): the app's own daemon is the one that runs. It
//!   starts its bundled copy, never the formula's, and moves a running
//!   Homebrew daemon onto that copy once when its own is not older — a
//!   formula's binary lives at a new Cellar path every release, and every
//!   new path is one more "caprock" in Privacy & Security. A bundled app
//!   whose daemon differs from the one of its own that runs (a new release,
//!   a local build, or a step back to a release) puts its copy in place and
//!   restarts it the same way, once per launch.

use crate::discovery::{self, Found, Runtime, MIN_API_LEVEL};
use serde::{Deserialize, Serialize};
use std::path::{Path, PathBuf};
use std::process::{Command, Output};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

/// How long a daemon must be gone before the app says so. With a 500 ms
/// poll, a stop is shown in under 2 s (WP-02).
pub const STOPPED_AFTER: Duration = Duration::from_millis(1200);

const UPGRADING: &str = "Upgrading the database, which can take a minute";

/// How long a daemon that has upgraded its database has to answer, as long
/// as `caprock up` gives any start.
const STARTED_WITHIN: Duration = Duration::from_secs(10);

const EXE: &str = if cfg!(windows) {
    "caprock.exe"
} else {
    "caprock"
};

/// The terminal holder the daemon starts one of per terminal, shipped beside
/// it (cmd/caprock-pty-host, ADR-033). The daemon looks for it next to its
/// own binary and runs `caprock pty-host` when it is not there.
const HOLDER_EXE: &str = if cfg!(windows) {
    "caprock-pty-host.exe"
} else {
    "caprock-pty-host"
};

/// The small program Claude Code runs at every step, shipped beside the daemon
/// (cmd/caprock-hook). The daemon looks for it next to its own binary, copies
/// it into the data dir and registers it (hooks.EnsureShim); without it the
/// hooks run the whole daemon binary as `caprock hook`, which takes about
/// twice as long to start.
const SHIM_EXE: &str = if cfg!(windows) {
    "caprock-hook.exe"
} else {
    "caprock-hook"
};

/// Where Homebrew links the `caprock` formula's binary, by prefix.
const BREW_BINS: &[&str] = &[
    "/opt/homebrew/bin/caprock",
    "/usr/local/bin/caprock",
    "/home/linuxbrew/.linuxbrew/bin/caprock",
];

/// What the shell knows about the daemon; the fallback page renders it.
#[derive(Debug, Clone, Serialize, PartialEq)]
#[serde(tag = "state", rename_all = "snake_case")]
pub enum State {
    /// Launch: looking for a daemon.
    Searching,
    /// No daemon and the app has never started one: ask first (decision 7).
    FirstRun,
    /// Starting the bundled daemon; `step` says which part.
    Starting { step: String },
    /// A compatible daemon answers.
    Connected {
        port: u16,
        version: String,
        api_level: u32,
        ours: bool,
    },
    /// A daemon answers but is older than this app needs.
    TooOld {
        port: u16,
        version: String,
        api_level: u32,
        min_api_level: u32,
        ours: bool,
        /// The upgrade command for how it was installed, from `/v1/update`.
        command: String,
    },
    /// The daemon has been gone for `STOPPED_AFTER`; waiting for it.
    Stopped,
    /// Starting failed; `error` is what went wrong, verbatim.
    Failed { error: String },
}

/// The app's own choices, in `<data_dir>/app.json`. Its absence means the app
/// has never started a daemon here.
#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq)]
pub struct Settings {
    /// Run the daemon as a login service (on) or only while started (off).
    pub background: bool,
    /// macOS: run the app's own daemon, moving a Homebrew one onto it
    /// (ADR-040). `"own_daemon": false` in app.json keeps whichever runs.
    #[serde(default = "yes", skip_serializing_if = "is_yes")]
    pub own_daemon: bool,
}

impl Settings {
    pub fn new(background: bool) -> Self {
        Self {
            background,
            own_daemon: true,
        }
    }
}

/// The first launch's other answers, given on the fallback page's welcome
/// beside the background switch (owner, 2026-12-16: one screen, not three)
/// and handed once to the dashboard, which applies them: `updates` turns the
/// daemon's release check on, `link` opens *Connect a computer* to join
/// with its short code. Kept in memory only: a dashboard that never asks for
/// it asks its own welcome instead.
#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq)]
pub struct Welcome {
    pub updates: bool,
    pub link: bool,
}

fn yes() -> bool {
    true
}

fn is_yes(v: &bool) -> bool {
    *v
}

pub struct Supervisor {
    pub data_dir: PathBuf,
    /// The sidecar shipped next to the app's executable.
    bundled: PathBuf,
    /// The app runs as installed (a `.app` bundle, the NSIS install, an
    /// AppImage or a package), not from `cargo run`: only then is its sidecar
    /// the daemon it was shipped with, and only then does it replace a
    /// running daemon of its own (`make app` leaves it alone).
    in_bundle: bool,
    inner: Mutex<Inner>,
}

struct Inner {
    state: State,
    rt: Option<Runtime>,
    busy: bool,
    /// Set when a launch finds no daemon and the app has started one here
    /// before: the monitor starts it again the same way, with no question.
    autostart: bool,
    last_poll: Option<Instant>,
    /// The move of a Homebrew daemon onto the app's own has been tried in
    /// this run; it is tried once, whatever the outcome.
    adopt_tried: bool,
    /// When `upgrading.json` was last seen fresh.
    upgrade_seen: Option<Instant>,
    /// The welcome's answers, until the dashboard takes them.
    welcome: Option<Welcome>,
}

impl Supervisor {
    pub fn new(data_dir: PathBuf) -> Arc<Self> {
        let bundled = std::env::current_exe()
            .ok()
            .and_then(|p| p.parent().map(|d| d.join(EXE)))
            .unwrap_or_else(|| PathBuf::from(EXE));
        Self::with_bundled(data_dir, bundled)
    }

    /// A supervisor whose sidecar is `bundled`.
    pub fn with_bundled(data_dir: PathBuf, bundled: PathBuf) -> Arc<Self> {
        let in_bundle = installed_app(&bundled);
        Arc::new(Self {
            data_dir,
            bundled,
            in_bundle,
            inner: Mutex::new(Inner {
                state: State::Searching,
                rt: None,
                busy: false,
                autostart: false,
                last_poll: None,
                adopt_tried: false,
                upgrade_seen: None,
                welcome: None,
            }),
        })
    }

    /// Where the app keeps its copy of the daemon. Not inside the app bundle:
    /// an unsigned app may run translocated from a read-only random path, and
    /// a login service must keep working after the app moves or is deleted.
    pub fn bin(&self) -> PathBuf {
        self.data_dir.join("bin").join(EXE)
    }

    pub fn state(&self) -> State {
        self.lock().state.clone()
    }

    pub fn runtime(&self) -> Option<Runtime> {
        self.lock().rt.clone()
    }

    /// Records that the page asked for the state: a page that polls owns the
    /// "daemon stopped" banner, so the shell need not navigate away.
    pub fn touch_poll(&self) {
        self.lock().last_poll = Some(Instant::now());
    }

    pub fn page_polls(&self) -> bool {
        self.lock()
            .last_poll
            .is_some_and(|t| t.elapsed() < Duration::from_secs(3))
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, Inner> {
        self.inner.lock().unwrap_or_else(|e| e.into_inner())
    }

    fn set(&self, state: State) {
        self.lock().state = state;
    }

    pub fn settings(&self) -> Option<Settings> {
        let raw = std::fs::read(self.data_dir.join("app.json")).ok()?;
        serde_json::from_slice(&raw).ok()
    }

    fn save_settings(&self, s: Settings) -> std::io::Result<()> {
        std::fs::create_dir_all(&self.data_dir)?;
        let tmp = self.data_dir.join("app.json.tmp");
        std::fs::write(&tmp, serde_json::to_vec(&s)?)?;
        std::fs::rename(tmp, self.data_dir.join("app.json"))
    }

    /// One observation of the daemon, folded into the state. Returns the new
    /// state. `absent_for` is how long the daemon has been missing.
    pub fn observe(&self, found: Found, absent_for: Duration) -> State {
        let bin = self.bin();
        let mut g = self.lock();
        let next = match found {
            Found::Running { rt, status } => {
                let ours = discovery::is_ours(&rt, &bin);
                let port = rt.port;
                let rt_for_command = rt.clone();
                g.rt = Some(rt);
                if status.api_level < MIN_API_LEVEL {
                    let command = match &g.state {
                        State::TooOld {
                            command, port: p, ..
                        } if *p == port => command.clone(),
                        _ => upgrade_command(&rt_for_command),
                    };
                    State::TooOld {
                        port,
                        version: status.version,
                        api_level: status.api_level,
                        min_api_level: MIN_API_LEVEL,
                        ours,
                        command,
                    }
                } else {
                    State::Connected {
                        port,
                        version: status.version,
                        api_level: status.api_level,
                        ours,
                    }
                }
            }
            Found::Absent => match &g.state {
                _ if discovery::upgrading(&self.data_dir) => {
                    g.upgrade_seen = Some(Instant::now());
                    State::Starting {
                        step: UPGRADING.into(),
                    }
                }
                _ if g.busy => g.state.clone(),
                // The upgrade ended and no daemon answered in a start's time.
                State::Starting { step }
                    if step == UPGRADING
                        && g.upgrade_seen.is_none_or(|t| t.elapsed() >= STARTED_WITHIN) =>
                {
                    State::Stopped
                }
                State::Connected { .. } | State::TooOld { .. } if absent_for >= STOPPED_AFTER => {
                    State::Stopped
                }
                // A login service may be a moment away from listening; after
                // that, ask on a first run and start as before otherwise.
                State::Searching if absent_for >= Duration::from_millis(1500) => {
                    match self.settings() {
                        None => State::FirstRun,
                        Some(_) => {
                            g.autostart = true;
                            State::Starting {
                                step: "Starting the daemon".into(),
                            }
                        }
                    }
                }
                other => other.clone(),
            },
        };
        g.state = next.clone();
        next
    }

    /// Keeps the welcome's answers for the dashboard ([`Welcome`]).
    pub fn set_welcome(&self, w: Welcome) {
        self.lock().welcome = Some(w);
    }

    /// The welcome's answers, once: the dashboard applies them and they are
    /// gone, so a reload never applies them twice.
    pub fn take_welcome(&self) -> Option<Welcome> {
        self.lock().welcome.take()
    }

    /// Whether a launch asked for the daemon to be started as before; true
    /// once.
    pub fn take_autostart(&self) -> bool {
        std::mem::take(&mut self.lock().autostart)
    }

    /// Claims the supervisor for one start or update; false when another one
    /// is already running.
    fn claim(&self, step: &str) -> bool {
        let mut g = self.lock();
        if g.busy {
            return false;
        }
        g.busy = true;
        g.state = State::Starting { step: step.into() };
        true
    }

    /// Starts the daemon on a background thread: copy the bundled binary,
    /// register the login service when asked, and fall back to `caprock up`
    /// if the service did not bring it up.
    pub fn spawn_start(self: &Arc<Self>, background: bool) {
        if !self.claim("Starting the daemon") {
            return;
        }
        let sup = self.clone();
        thread::spawn(move || sup.start(background));
    }

    /// Updates an outdated daemon this app installed, on a background thread.
    pub fn spawn_update(self: &Arc<Self>) {
        if !self.claim("Updating the daemon") {
            return;
        }
        let sup = self.clone();
        thread::spawn(move || match sup.stop_for_update() {
            Ok(()) => sup.start(sup.settings().is_none_or(|s| s.background)),
            Err(error) => sup.finish(Err(error)),
        });
    }

    /// macOS (ADR-040): whether the running daemon should be replaced by the
    /// app's own copy, once per run and never when app.json says
    /// `"own_daemon": false`. Two cases:
    ///
    /// - macOS only: a Homebrew formula's daemon, when the bundled one is
    ///   not older (moved onto the app's own);
    /// - on every OS: the app's own daemon, when this bundle carries a different one —
    ///   another version, or the same version built differently. The bundle
    ///   is what that daemon was copied from, so it wins either way: a new
    ///   release, a local build (`make app-local`) and a step back to a
    ///   release all leave the daemon matching the app.
    ///
    /// `bundled` is the bundled daemon's `caprock version`, asked only when the
    /// rest holds.
    pub fn should_adopt(&self, bundled: impl FnOnce() -> Option<String>) -> bool {
        if self.settings().is_some_and(|s| !s.own_daemon) {
            return false;
        }
        let (rt, running, ours) = {
            let g = self.lock();
            if g.adopt_tried || g.busy {
                return false;
            }
            let (running, ours) = match &g.state {
                State::Connected { version, ours, .. } | State::TooOld { version, ours, .. } => {
                    (version.clone(), *ours)
                }
                _ => return false,
            };
            match &g.rt {
                Some(rt) => (rt.clone(), running, ours),
                None => return false,
            }
        };
        if ours {
            if !self.in_bundle {
                return false;
            }
            self.lock().adopt_tried = true;
            return match bundled() {
                Some(b) => {
                    version_of(&b) != version_of(&running) || !same_file(&self.bundled, &self.bin())
                }
                None => false,
            };
        }
        // Moving a Homebrew daemon is macOS's alone (ADR-040): elsewhere the
        // app starts a formula's daemon itself and leaves it to `brew`.
        if !cfg!(target_os = "macos") || !is_formula(&rt.exe) {
            return false;
        }
        self.lock().adopt_tried = true;
        match (bundled().as_deref().and_then(semver), semver(&running)) {
            (Some(ours), Some(theirs)) => ours >= theirs,
            _ => false,
        }
    }

    /// Puts the app's own daemon in place of the running one, on a background
    /// thread: the copy installed, a clean shutdown through the daemon's API
    /// (sessions live on in their pty-hosts, ADR-033), then a start as a login
    /// service when one was registered or chosen. Moves a Homebrew daemon
    /// onto the app's own, and replaces the app's own with the bundle's.
    pub fn spawn_adopt(self: &Arc<Self>) {
        let Some(rt) = self.runtime() else { return };
        let step = if discovery::is_ours(&rt, &self.bin()) {
            "Updating the daemon"
        } else {
            "Moving the daemon into the app"
        };
        if !self.claim(step) {
            return;
        }
        let sup = self.clone();
        thread::spawn(move || {
            let background =
                sup.settings().is_none_or(|s| s.background) || launch_agent_registered();
            let stopped = install_bin(&sup.bundled, &sup.bin()).and_then(|()| {
                let _ = discovery::request(rt.port, "POST", "/v1/shutdown", Some(&rt.token));
                let deadline = Instant::now() + Duration::from_secs(10);
                while Instant::now() < deadline && discovery::status(rt.port).is_some() {
                    thread::sleep(Duration::from_millis(200));
                }
                if discovery::status(rt.port).is_some() {
                    return Err("The running daemon did not stop; it keeps running.".into());
                }
                Ok(())
            });
            match stopped {
                Ok(()) => sup.start(background),
                Err(error) => sup.finish(Err(error)),
            }
        });
    }

    /// The bundled daemon's version, from `caprock version`.
    pub fn bundled_version(&self) -> Option<String> {
        let mut cmd = Command::new(&self.bundled);
        cmd.arg("version");
        no_console(&mut cmd);
        let out = cmd.output().ok()?;
        out.status
            .success()
            .then(|| String::from_utf8_lossy(&out.stdout).into_owned())
    }

    /// The start itself; the caller has claimed the supervisor.
    fn start(&self, background: bool) {
        let result = self.start_inner(background);
        self.finish(result);
    }

    /// Ends a start or update: releases the claim and records the outcome.
    fn finish(&self, result: Result<(), String>) {
        if let Err(error) = result {
            let mut g = self.lock();
            g.busy = false;
            g.state = State::Failed { error };
            return;
        }
        let found = discovery::find(&self.data_dir);
        self.lock().busy = false;
        self.observe(found, Duration::ZERO);
    }

    fn start_inner(&self, background: bool) -> Result<(), String> {
        self.save_settings(Settings {
            background,
            ..self.settings().unwrap_or(Settings::new(background))
        })
        .map_err(|e| format!("save app.json: {e}"))?;
        if matches!(discovery::find(&self.data_dir), Found::Running { .. }) {
            return Ok(()); // someone else started one meanwhile: use it
        }
        // macOS starts its own copy, at one path that never changes (ADR-040).
        let brew = if cfg!(target_os = "macos") {
            None
        } else {
            brew_daemon(BREW_BINS)
        };
        let exe = match brew {
            Some(exe) => exe,
            None => {
                self.set(State::Starting {
                    step: "Installing the Caprock daemon".into(),
                });
                install_bin(&self.bundled, &self.bin())?;
                self.bin()
            }
        };
        let mut service_err = String::new();
        if background {
            self.set(State::Starting {
                step: "Registering the background service".into(),
            });
            if let Err(e) = self.run(&exe, &["service", "install"]) {
                service_err = e;
            }
            if self.wait_up(Duration::from_secs(6)) {
                return Ok(());
            }
        }
        self.set(State::Starting {
            step: "Starting the daemon".into(),
        });
        // `up` itself waits up to 10 s for the daemon and says why it failed
        // (most often: the port is taken), so a failure needs no second wait.
        let up = self.run(&exe, &["up", "--no-open", "--no-hooks"]);
        let wait = if up.is_ok() {
            Duration::from_secs(10)
        } else {
            Duration::from_secs(1)
        };
        if self.wait_up(wait) {
            return Ok(());
        }
        if let Err(e) = &up {
            if is_lock_conflict(e) {
                return self.wait_for_lock_holder(e);
            }
        }
        let mut msg = up
            .err()
            .unwrap_or_else(|| "the daemon did not answer within 10 s".into());
        if !service_err.is_empty() {
            msg = format!("{msg}\n\nservice install: {service_err}");
        }
        Err(msg)
    }

    /// `caprock up` found another daemon holding this data directory's lock.
    /// That is most often the login service, started at login or by the
    /// service install a moment ago, still on its way up on a busy Mac (a
    /// user's report against 0.147.0: launchd and the app raced at login,
    /// and the app showed "could not start" with the daemon seconds away).
    /// It is waited for and used. One that holds the lock and never answers
    /// is the app's own login service hung: it is restarted through launchd
    /// (`kickstart -k`, macOS), never signalled directly. Only then is the
    /// start a failure, saying what to do.
    fn wait_for_lock_holder(&self, up_err: &str) -> Result<(), String> {
        self.set(State::Starting {
            step: "Caprock's daemon is already starting; waiting for it".into(),
        });
        if self.wait_up(HOLDER_WAIT) {
            return Ok(());
        }
        if cfg!(target_os = "macos") && launch_agent_registered() {
            self.set(State::Starting {
                step: "Restarting Caprock's background service".into(),
            });
            restart_launch_agent();
            if self.wait_up(HOLDER_WAIT) {
                return Ok(());
            }
        }
        Err(lock_conflict_message(up_err))
    }

    /// Prepares an update of an outdated daemon this app installed: the new
    /// binary in place, then a clean shutdown through the daemon's own API.
    fn stop_for_update(&self) -> Result<(), String> {
        let rt = self
            .runtime()
            .filter(|rt| discovery::is_ours(rt, &self.bin()))
            .ok_or("This daemon was not installed by the app: upgrade it with its own command.")?;
        install_bin(&self.bundled, &self.bin())?;
        self.set(State::Starting {
            step: "Restarting the daemon".into(),
        });
        let _ = discovery::request(rt.port, "POST", "/v1/shutdown", Some(&rt.token));
        let deadline = Instant::now() + Duration::from_secs(10);
        while Instant::now() < deadline && discovery::status(rt.port).is_some() {
            thread::sleep(Duration::from_millis(200));
        }
        Ok(())
    }

    /// Turns the login service on or off for whichever daemon binary runs
    /// (the running one's own `exe`, else ours), so a Homebrew daemon is
    /// registered as itself rather than swapped for the bundled copy.
    pub fn set_background(&self, on: bool) -> Result<(), String> {
        self.save_settings(Settings {
            background: on,
            ..self.settings().unwrap_or(Settings::new(on))
        })
        .map_err(|e| e.to_string())?;
        let exe = self
            .runtime()
            .map(|rt| PathBuf::from(rt.exe))
            .filter(|p| p.is_file())
            .unwrap_or_else(|| self.bin());
        if !exe.is_file() {
            return Ok(()); // nothing installed yet: the choice applies at start
        }
        let verb = if on { "install" } else { "uninstall" };
        self.run(&exe, &["service", verb]).map(|_| ())
    }

    fn wait_up(&self, timeout: Duration) -> bool {
        let mut deadline = Instant::now() + timeout;
        while Instant::now() < deadline {
            if matches!(discovery::find(&self.data_dir), Found::Running { .. }) {
                return true;
            }
            if discovery::upgrading(&self.data_dir) {
                self.set(State::Starting {
                    step: UPGRADING.into(),
                });
                deadline = Instant::now() + timeout;
            }
            thread::sleep(Duration::from_millis(200));
        }
        false
    }

    /// Runs the daemon binary with fixed arguments and this data directory.
    fn run(&self, exe: &Path, args: &[&str]) -> Result<Output, String> {
        let mut cmd = Command::new(exe);
        cmd.args(args).env("CAPROCK_DATA_DIR", &self.data_dir);
        no_console(&mut cmd);
        let out = cmd
            .output()
            .map_err(|e| format!("{} {}: {e}", exe.display(), args.join(" ")))?;
        if out.status.success() {
            return Ok(out);
        }
        let text = String::from_utf8_lossy(&out.stderr).trim().to_string();
        let text = if text.is_empty() {
            String::from_utf8_lossy(&out.stdout).trim().to_string()
        } else {
            text
        };
        Err(format!("caprock {} failed: {text}", args.join(" ")))
    }
}

/// How long a daemon that holds the data directory's lock gets to answer
/// before the app restarts its login service, and again after that. A Mac
/// that was swapping took tens of seconds to bring the daemon up.
pub const HOLDER_WAIT: Duration = Duration::from_secs(40);

/// Whether `caprock up` refused because another daemon holds the data
/// directory's lock (`daemon.AlreadyRunningError`).
pub fn is_lock_conflict(err: &str) -> bool {
    err.contains("already running for this data directory")
}

/// The failure shown when the lock's holder never answered, even after its
/// login service was restarted: what happened, then what to do.
pub fn lock_conflict_message(up_err: &str) -> String {
    format!(
        "Another Caprock daemon holds this data directory but does not answer.\n\n\
         Try again waits for it and restarts Caprock's background service. If \
         this stays, run `caprock down` in Terminal, then Try again.\n\n{up_err}"
    )
}

/// macOS: restarts the app's own login service through launchd, which stops
/// and starts its process (`launchctl kickstart -k`). The label is the one
/// the service was installed under. Best-effort.
fn restart_launch_agent() {
    #[cfg(target_os = "macos")]
    {
        // SAFETY: getuid has no preconditions and cannot fail.
        let uid = unsafe { libc::getuid() };
        let target = format!("gui/{uid}/{}", service_label());
        let mut cmd = Command::new("/bin/launchctl");
        cmd.args(["kickstart", "-k", &target]);
        let _ = cmd.output();
    }
}

/// The login service's label: `CAPROCK_SERVICE_LABEL` (a preview's own
/// install), else `dev.caprock.daemon`.
fn service_label() -> String {
    std::env::var("CAPROCK_SERVICE_LABEL")
        .ok()
        .filter(|l| !l.is_empty())
        .unwrap_or_else(|| "dev.caprock.daemon".into())
}

/// How to upgrade the daemon: its own answer (`/v1/update` names a command
/// only once it has seen a newer release), else the same inference from the
/// binary's path; empty when no package manager owns it.
fn upgrade_command(rt: &Runtime) -> String {
    #[derive(Deserialize)]
    struct Update {
        #[serde(default)]
        command: String,
    }
    let told = discovery::request(rt.port, "GET", "/v1/update", None)
        .ok()
        .and_then(|(_, body)| serde_json::from_str::<Update>(&body).ok())
        .map(|u| u.command)
        .unwrap_or_default();
    if !told.is_empty() {
        return told;
    }
    let exe = if rt.exe.is_empty() {
        discovery::exe_of_pid(rt.pid)
    } else {
        rt.exe.clone()
    };
    discovery::command_for_path(&exe).to_string()
}

/// The `caprock` formula's binary when Homebrew installed one: the first of
/// `candidates` that resolves into a Cellar. Starting it rather than the
/// bundled copy keeps one daemon on the machine, upgraded by `brew upgrade`.
/// A file there that Homebrew does not own is not used.
pub fn brew_daemon(candidates: &[&str]) -> Option<PathBuf> {
    candidates.iter().map(Path::new).find_map(|p| {
        let real = std::fs::canonicalize(p).ok()?;
        let owned = real.to_string_lossy().contains("/Cellar/");
        (owned && real.is_file()).then(|| p.to_path_buf())
    })
}

/// Whether the sidecar at `bundled` belongs to an installed app rather than to
/// `cargo run`: inside a macOS `.app` bundle; elsewhere anywhere but a cargo
/// `target/debug` or `target/release` directory (the NSIS install, the
/// AppImage's mount, `/usr/bin` of a package).
fn installed_app(bundled: &Path) -> bool {
    let p = bundled.to_string_lossy().replace('\\', "/");
    if cfg!(target_os = "macos") {
        return p.contains(".app/Contents/MacOS/");
    }
    !(p.contains("/target/debug/") || p.contains("/target/release/"))
}

/// Whether `exe` resolves into a Homebrew Cellar: the formula's daemon.
pub fn is_formula(exe: &str) -> bool {
    !exe.is_empty()
        && std::fs::canonicalize(exe)
            .unwrap_or_else(|_| PathBuf::from(exe))
            .to_string_lossy()
            .contains("/Cellar/")
}

/// The first `X.Y.Z` in `s` ("caprock 0.78.0 (darwin/arm64)", "v0.78.0"),
/// for comparing; `None` for a dev build.
pub fn semver(s: &str) -> Option<(u64, u64, u64)> {
    s.split(|c: char| !(c.is_ascii_digit() || c == '.'))
        .find_map(|tok| {
            let mut it = tok.split('.').map(|n| n.parse::<u64>().ok());
            match (it.next(), it.next(), it.next()) {
                (Some(Some(a)), Some(Some(b)), Some(Some(c))) => Some((a, b, c)),
                _ => None,
            }
        })
}

/// The version in what a daemon says about itself: "caprock 0.78.2 (darwin/arm64)"
/// from `caprock version`, or "0.78.2" from `/v1/status`; a leading "v" is
/// not part of it.
pub fn version_of(s: &str) -> &str {
    let s = s.trim();
    let s = s.strip_prefix("caprock ").unwrap_or(s);
    let s = s.split_whitespace().next().unwrap_or("");
    s.strip_prefix('v').unwrap_or(s)
}

/// Whether two files have the same bytes; false when either cannot be read.
///
/// Compared in small chunks, never read whole: the daemon is tens of
/// megabytes, and reading it (twice) into memory on every start left the
/// app's footprint that much higher afterwards.
fn same_file(a: &Path, b: &Path) -> bool {
    use std::io::Read;
    let (Ok(fa), Ok(fb)) = (std::fs::File::open(a), std::fs::File::open(b)) else {
        return false;
    };
    match (fa.metadata(), fb.metadata()) {
        (Ok(ma), Ok(mb)) if ma.len() == mb.len() => {}
        _ => return false,
    }
    let (mut ra, mut rb) = (std::io::BufReader::new(fa), std::io::BufReader::new(fb));
    let (mut ba, mut bb) = ([0u8; 64 * 1024], [0u8; 64 * 1024]);
    loop {
        let n = match ra.read(&mut ba) {
            Ok(n) => n,
            Err(_) => return false,
        };
        if n == 0 {
            return true;
        }
        if rb.read_exact(&mut bb[..n]).is_err() || ba[..n] != bb[..n] {
            return false;
        }
    }
}

/// macOS: whether a login service for this label is registered (its plist
/// exists), so a moved daemon comes back the same way.
fn launch_agent_registered() -> bool {
    let label = service_label();
    dirs::home_dir().is_some_and(|h| {
        h.join("Library/LaunchAgents")
            .join(format!("{label}.plist"))
            .is_file()
    })
}

/// Copies the bundled daemon to `dst` when it differs, and the terminal
/// holder and the hook program bundled beside it to beside `dst`, where the
/// daemon looks for them.
///
/// Those two go first, so a daemon started from `dst` finds them. They are
/// best-effort: without them the daemon holds terminals in `caprock pty-host`
/// and hooks run `caprock hook`, as before each shipped on its own, so a
/// failure to copy one is no reason to fail the daemon's install.
///
/// On macOS the Caprock Terminal helper (`Contents/Helpers/`, ADR-101) goes
/// beside them too, as a whole bundle, the same best-effort way: without it
/// the daemon starts the plain holder, as before.
pub fn install_bin(src: &Path, dst: &Path) -> Result<(), String> {
    if let (Some(from), Some(to)) = (src.parent(), dst.parent()) {
        for exe in [HOLDER_EXE, SHIM_EXE] {
            let bundled = from.join(exe);
            if bundled.is_file() {
                let _ = copy_bin(&bundled, &to.join(exe));
            }
        }
        if cfg!(target_os = "macos") {
            if let Some(contents) = from.parent() {
                let helper = contents.join("Helpers").join(HELPER_APP);
                if helper.is_dir() {
                    let _ = install_helper(&helper, to);
                }
            }
        }
    }
    copy_bin(src, dst)
}

/// The macOS helper app the terminal holder runs in (ADR-101): its own
/// bundle id, microphone usage string and signature, so what runs in a
/// Caprock terminal asks macOS in its name. The daemon stages a copy of
/// `<data_dir>/bin/Caprock Terminal.app` when it is there, and starts
/// holders from the copy.
const HELPER_APP: &str = "Caprock Terminal.app";

/// Puts the helper bundle `src` into `dir` when it differs from the one there.
///
/// The new bundle is assembled beside the old one, the old one is renamed
/// aside, the new one renamed in, and only then is the old one deleted. No
/// terminal runs from this bundle: the daemon copies it under
/// `<data_dir>/ptyhost/bin/helper-<hash>/` and starts holders from that copy
/// (`ptyhost.StageHelper`), because a holder whose bundle was deleted under
/// it fails macOS's signature check and loses the microphone (ADR-101,
/// amended 2026-11-26).
fn install_helper(src: &Path, dir: &Path) -> Result<(), String> {
    let dst = dir.join(HELPER_APP);
    if same_tree(src, &dst) {
        return Ok(());
    }
    std::fs::create_dir_all(dir).map_err(|e| format!("create {}: {e}", dir.display()))?;
    let tmp = dir.join(format!(".{HELPER_APP}.new"));
    let _ = std::fs::remove_dir_all(&tmp);
    if let Err(e) = copy_tree(src, &tmp) {
        let _ = std::fs::remove_dir_all(&tmp);
        return Err(e);
    }
    // Earlier installs' leftovers, from a run that stopped halfway.
    let aside_prefix = format!(".{HELPER_APP}.old");
    if let Ok(entries) = std::fs::read_dir(dir) {
        for e in entries.flatten() {
            if e.file_name().to_string_lossy().starts_with(&aside_prefix) {
                let _ = std::fs::remove_dir_all(e.path());
            }
        }
    }
    let nanos = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map_or(0, |d| d.as_nanos());
    let aside = dir.join(format!("{aside_prefix}.{nanos}"));
    let had = dst.exists();
    if had {
        std::fs::rename(&dst, &aside).map_err(|e| format!("move {} aside: {e}", dst.display()))?;
    }
    if let Err(e) = std::fs::rename(&tmp, &dst) {
        if had {
            let _ = std::fs::rename(&aside, &dst);
        }
        let _ = std::fs::remove_dir_all(&tmp);
        return Err(format!("install {}: {e}", dst.display()));
    }
    if had {
        let _ = std::fs::remove_dir_all(&aside);
    }
    Ok(())
}

/// Whether two directory trees hold the same files with the same bytes.
fn same_tree(a: &Path, b: &Path) -> bool {
    fn files(root: &Path, rel: &Path, out: &mut Vec<PathBuf>) -> bool {
        let Ok(entries) = std::fs::read_dir(root.join(rel)) else {
            return false;
        };
        for e in entries.flatten() {
            let Ok(ft) = e.file_type() else {
                return false;
            };
            let r = rel.join(e.file_name());
            if ft.is_dir() {
                if !files(root, &r, out) {
                    return false;
                }
            } else {
                out.push(r);
            }
        }
        true
    }
    let (mut fa, mut fb) = (Vec::new(), Vec::new());
    if !files(a, Path::new(""), &mut fa) || !files(b, Path::new(""), &mut fb) {
        return false;
    }
    fa.sort();
    fb.sort();
    fa == fb && fa.iter().all(|r| same_file(&a.join(r), &b.join(r)))
}

/// Copies the tree `src` to `dst`, which must not exist: directories, files
/// with their permissions (std::fs::copy keeps them), and symbolic links as
/// links, so a signed bundle's seal still matches.
fn copy_tree(src: &Path, dst: &Path) -> Result<(), String> {
    std::fs::create_dir(dst).map_err(|e| format!("create {}: {e}", dst.display()))?;
    let entries = std::fs::read_dir(src).map_err(|e| format!("read {}: {e}", src.display()))?;
    for e in entries {
        let e = e.map_err(|e| format!("read {}: {e}", src.display()))?;
        let (from, to) = (e.path(), dst.join(e.file_name()));
        let ft = e
            .file_type()
            .map_err(|e| format!("read {}: {e}", from.display()))?;
        if ft.is_dir() {
            copy_tree(&from, &to)?;
        } else if ft.is_symlink() {
            #[cfg(unix)]
            {
                let target = std::fs::read_link(&from)
                    .map_err(|e| format!("read {}: {e}", from.display()))?;
                std::os::unix::fs::symlink(target, &to)
                    .map_err(|e| format!("write {}: {e}", to.display()))?;
            }
        } else {
            std::fs::copy(&from, &to).map_err(|e| format!("write {}: {e}", to.display()))?;
        }
    }
    Ok(())
}

/// Copies `src` to `dst` when it differs, atomically (write a sibling, then
/// rename over: a running binary is never written in place).
fn copy_bin(src: &Path, dst: &Path) -> Result<(), String> {
    if !src.is_file() {
        return Err(format!(
            "read the bundled daemon {}: not a file",
            src.display()
        ));
    }
    if same_file(src, dst) {
        return Ok(());
    }
    let dir = dst.parent().ok_or("no bin directory")?;
    std::fs::create_dir_all(dir).map_err(|e| format!("create {}: {e}", dir.display()))?;
    let name = dst
        .file_name()
        .and_then(|n| n.to_str())
        .unwrap_or(EXE)
        .to_owned();
    let tmp = dir.join(format!(".{name}.new"));
    std::fs::copy(src, &tmp).map_err(|e| format!("write {}: {e}", tmp.display()))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(&tmp, std::fs::Permissions::from_mode(0o755))
            .map_err(|e| format!("chmod {}: {e}", tmp.display()))?;
    }
    #[cfg(windows)]
    {
        // A running .exe cannot be replaced, but it can be renamed aside.
        // The last update's copy may still run (a terminal holder outlives
        // the daemon, ADR-033) and then cannot be removed: set this one aside
        // under a name of its own.
        let old = dir.join(format!(".{name}.old"));
        let _ = std::fs::remove_file(&old);
        if dst.exists() && std::fs::rename(dst, &old).is_err() {
            let nanos = std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map_or(0, |d| d.as_nanos());
            let _ = std::fs::rename(dst, dir.join(format!(".{name}.old.{nanos}")));
        }
    }
    std::fs::rename(&tmp, dst).map_err(|e| format!("install {}: {e}", dst.display()))
}

#[cfg(windows)]
fn no_console(cmd: &mut Command) {
    use std::os::windows::process::CommandExt;
    const CREATE_NO_WINDOW: u32 = 0x0800_0000;
    cmd.creation_flags(CREATE_NO_WINDOW);
}

#[cfg(not(windows))]
fn no_console(_: &mut Command) {}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::discovery::Status;

    fn sup(name: &str) -> Arc<Supervisor> {
        let d = std::env::temp_dir().join(format!("caprock-sup-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&d);
        Supervisor::new(d)
    }

    fn running(level: u32, exe: &str) -> Found {
        Found::Running {
            rt: Runtime {
                port: 1,
                token: "t".into(),
                pid: 1,
                version: "v".into(),
                api_level: level,
                exe: exe.into(),
            },
            status: Status {
                version: "v".into(),
                api_level: level,
            },
        }
    }

    // What `caprock up` prints when the login service holds the data
    // directory (daemon.AlreadyRunningError, through cmd/caprock's log scan),
    // verbatim from a user's 0.147.0 screen.
    const LOCKED: &str = "caprock up --no-open --no-hooks failed: error: daemon did not start: \
        another Caprock daemon (pid 651) is already running for this data directory \
        (/Users/a/Library/Application Support/caprock); `caprock status` shows it and \
        `caprock down` stops it";

    #[test]
    fn a_lock_held_by_another_daemon_is_told_from_other_failures() {
        assert!(is_lock_conflict(LOCKED));
        assert!(!is_lock_conflict(
            "caprock up failed: port 127.0.0.1 is already in use"
        ));
        let msg = lock_conflict_message(LOCKED);
        assert!(msg.starts_with("Another Caprock daemon holds this data directory"));
        assert!(msg.contains("caprock down") && msg.ends_with(LOCKED));
    }

    // The race itself: the login service holds the lock and answers only
    // later. The start waits for it and uses it instead of failing.
    #[test]
    fn a_daemon_that_holds_the_lock_and_answers_late_is_used() {
        use std::io::{Read, Write};
        use std::net::TcpListener;
        let s = sup("late-holder");
        std::fs::create_dir_all(&s.data_dir).unwrap();
        let ln = TcpListener::bind("127.0.0.1:0").unwrap();
        let port = ln.local_addr().unwrap().port();
        let dir = s.data_dir.clone();
        thread::spawn(move || {
            thread::sleep(Duration::from_millis(700));
            let rt = format!(r#"{{"port":{port},"token":"t","pid":1,"version":"0.147.0"}}"#);
            std::fs::write(dir.join("runtime.json"), rt).unwrap();
            for conn in ln.incoming().take(16) {
                let Ok(mut c) = conn else { continue };
                let mut req = Vec::new();
                let mut buf = [0u8; 512];
                while !req.windows(4).any(|w| w == b"\r\n\r\n") {
                    match c.read(&mut buf) {
                        Ok(0) | Err(_) => break,
                        Ok(n) => req.extend_from_slice(&buf[..n]),
                    }
                }
                let body = r#"{"version":"0.147.0","api_level":1}"#;
                let _ = write!(
                    c,
                    "HTTP/1.0 200 OK\r\nContent-Length: {}\r\n\r\n{body}",
                    body.len()
                );
            }
        });
        let started = Instant::now();
        assert_eq!(s.wait_for_lock_holder(LOCKED), Ok(()));
        assert!(started.elapsed() < HOLDER_WAIT);
        let _ = std::fs::remove_dir_all(&s.data_dir);
    }

    #[test]
    fn a_compatible_daemon_connects_and_an_old_one_is_refused() {
        let s = sup("levels");
        assert!(matches!(
            s.observe(running(MIN_API_LEVEL, ""), Duration::ZERO),
            State::Connected { .. }
        ));
        match s.observe(running(0, "/opt/homebrew/bin/caprock"), Duration::ZERO) {
            State::TooOld {
                ours,
                min_api_level,
                ..
            } => {
                assert!(!ours);
                assert_eq!(min_api_level, MIN_API_LEVEL);
            }
            other => panic!("expected too_old, got {other:?}"),
        }
    }

    #[test]
    fn a_daemon_that_goes_away_reads_stopped_after_a_moment() {
        let s = sup("stop");
        s.observe(running(MIN_API_LEVEL, ""), Duration::ZERO);
        assert!(matches!(
            s.observe(Found::Absent, Duration::from_millis(900)),
            State::Connected { .. }
        ));
        assert_eq!(s.observe(Found::Absent, STOPPED_AFTER), State::Stopped);
        assert!(matches!(
            s.observe(running(MIN_API_LEVEL, ""), Duration::ZERO),
            State::Connected { .. }
        ));
    }

    #[test]
    fn a_daemon_upgrading_its_database_reads_as_starting() {
        let s = sup("upgrade");
        s.observe(running(MIN_API_LEVEL, ""), Duration::ZERO);
        std::fs::create_dir_all(&s.data_dir).unwrap();
        std::fs::write(s.data_dir.join("upgrading.json"), "{}").unwrap();
        let upgrading = State::Starting {
            step: UPGRADING.into(),
        };
        assert_eq!(s.observe(Found::Absent, STOPPED_AFTER), upgrading);
        std::fs::remove_file(s.data_dir.join("upgrading.json")).unwrap();
        assert_eq!(s.observe(Found::Absent, STOPPED_AFTER), upgrading);
        s.lock().upgrade_seen = Instant::now().checked_sub(STARTED_WITHIN);
        assert_eq!(s.observe(Found::Absent, STOPPED_AFTER), State::Stopped);
    }

    #[test]
    fn no_daemon_on_launch_asks_before_starting_one() {
        let s = sup("first");
        assert_eq!(
            s.observe(Found::Absent, Duration::from_millis(200)),
            State::Searching
        );
        assert_eq!(
            s.observe(Found::Absent, Duration::from_secs(2)),
            State::FirstRun
        );
        assert_eq!(s.settings(), None);
    }

    #[test]
    fn same_file_compares_bytes_across_chunks() {
        let s = sup("same");
        std::fs::create_dir_all(&s.data_dir).unwrap();
        let p = |n: &str| s.data_dir.join(n);
        let (a, b, c) = (p("a"), p("b"), p("c"));
        let big: Vec<u8> = (0..200_000u32).map(|i| (i % 251) as u8).collect();
        std::fs::write(&a, &big).unwrap();
        std::fs::write(&b, &big).unwrap();
        let mut other = big.clone();
        other[150_000] ^= 1;
        std::fs::write(&c, &other).unwrap();
        assert!(same_file(&a, &b));
        assert!(!same_file(&a, &c));
        assert!(!same_file(&a, &p("missing")));
        std::fs::write(&c, &big[..1000]).unwrap();
        assert!(!same_file(&a, &c));
    }

    #[test]
    fn install_bin_copies_once_and_replaces_a_changed_binary() {
        let s = sup("bin");
        let src = s.data_dir.join("src-caprock");
        std::fs::create_dir_all(&s.data_dir).unwrap();
        std::fs::write(&src, b"v1").unwrap();
        install_bin(&src, &s.bin()).unwrap();
        assert_eq!(std::fs::read(s.bin()).unwrap(), b"v1");
        std::fs::write(&src, b"v2").unwrap();
        install_bin(&src, &s.bin()).unwrap();
        assert_eq!(std::fs::read(s.bin()).unwrap(), b"v2");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(s.bin()).unwrap().permissions().mode();
            assert_eq!(
                mode & 0o111,
                0o111,
                "the installed daemon must be executable"
            );
        }
        assert!(install_bin(&s.data_dir.join("missing"), &s.bin()).is_err());
    }

    #[test]
    fn install_bin_brings_the_terminal_holder_and_the_hook_along() {
        for exe in [HOLDER_EXE, SHIM_EXE] {
            install_bin_brings(exe);
        }
    }

    fn install_bin_brings(exe: &str) {
        let s = sup(exe);
        let bundle = s.data_dir.join("bundle");
        std::fs::create_dir_all(&bundle).unwrap();
        std::fs::write(bundle.join(EXE), b"daemon").unwrap();
        // An app from before it shipped on its own: the daemon alone.
        install_bin(&bundle.join(EXE), &s.bin()).unwrap();
        let installed = s.bin().parent().unwrap().join(exe);
        assert!(!installed.exists());
        std::fs::write(bundle.join(exe), b"program v1").unwrap();
        install_bin(&bundle.join(EXE), &s.bin()).unwrap();
        assert_eq!(std::fs::read(&installed).unwrap(), b"program v1");
        std::fs::write(bundle.join(exe), b"program v2").unwrap();
        install_bin(&bundle.join(EXE), &s.bin()).unwrap();
        assert_eq!(std::fs::read(&installed).unwrap(), b"program v2");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(&installed).unwrap().permissions().mode();
            assert_eq!(mode & 0o111, 0o111, "{exe} must be executable");
        }
        assert_eq!(std::fs::read(s.bin()).unwrap(), b"daemon");
    }

    /// A helper bundle laid out as the app ships it, its executable saying `v`.
    #[cfg(target_os = "macos")]
    fn helper_bundle(at: &Path, v: &[u8]) {
        let macos = at.join("Contents/MacOS");
        std::fs::create_dir_all(&macos).unwrap();
        std::fs::write(at.join("Contents/Info.plist"), b"<plist/>").unwrap();
        std::fs::write(macos.join(HOLDER_EXE), v).unwrap();
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let exe = macos.join(HOLDER_EXE);
            std::fs::set_permissions(&exe, std::fs::Permissions::from_mode(0o755)).unwrap();
        }
    }

    // The helper is a macOS bundle, installed only there; Windows also
    // refuses to rename a folder a test still holds open.
    #[cfg(target_os = "macos")]
    #[test]
    fn install_helper_replaces_the_bundle_only_when_it_changed() {
        let s = sup("helper");
        let (src, bin) = (
            s.data_dir.join("src").join(HELPER_APP),
            s.data_dir.join("bin"),
        );
        let exe = bin.join(HELPER_APP).join("Contents/MacOS").join(HOLDER_EXE);
        helper_bundle(&src, b"helper v1");
        install_helper(&src, &bin).unwrap();
        assert_eq!(std::fs::read(&exe).unwrap(), b"helper v1");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(&exe).unwrap().permissions().mode();
            assert_eq!(mode & 0o111, 0o111, "the helper must stay executable");
        }
        // Unchanged: left exactly as it is (the same file, not a new copy).
        let before = std::fs::metadata(&exe).unwrap().modified().unwrap();
        install_helper(&src, &bin).unwrap();
        assert_eq!(std::fs::metadata(&exe).unwrap().modified().unwrap(), before);

        // A terminal still running from the old bundle keeps reading its
        // own file after the next release's bundle goes in.
        use std::io::Read;
        let mut running = std::fs::File::open(&exe).unwrap();
        std::fs::write(src.join("Contents/Info.plist"), b"<plist v2/>").unwrap();
        helper_bundle(&src, b"helper v2");
        install_helper(&src, &bin).unwrap();
        assert_eq!(std::fs::read(&exe).unwrap(), b"helper v2");
        let mut old = Vec::new();
        running.read_to_end(&mut old).unwrap();
        assert_eq!(old, b"helper v1");
        // Nothing is left beside it but the bundle.
        let names: Vec<_> = std::fs::read_dir(&bin)
            .unwrap()
            .map(|e| e.unwrap().file_name().to_string_lossy().into_owned())
            .collect();
        assert_eq!(names, vec![HELPER_APP.to_string()]);
        // A file the new bundle no longer has is gone with the old one.
        std::fs::write(src.join("Contents/extra"), b"x").unwrap();
        install_helper(&src, &bin).unwrap();
        std::fs::remove_file(src.join("Contents/extra")).unwrap();
        install_helper(&src, &bin).unwrap();
        assert!(!bin.join(HELPER_APP).join("Contents/extra").exists());
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn install_bin_brings_the_terminal_helper_along_on_macos() {
        let s = sup("helper-bin");
        let contents = s.data_dir.join("Caprock.app/Contents");
        std::fs::create_dir_all(contents.join("MacOS")).unwrap();
        std::fs::write(contents.join("MacOS").join(EXE), b"daemon").unwrap();
        // An app from before the helper: the daemon and the holder alone.
        install_bin(&contents.join("MacOS").join(EXE), &s.bin()).unwrap();
        let helper = s.bin().parent().unwrap().join(HELPER_APP);
        assert!(!helper.exists());
        helper_bundle(&contents.join("Helpers").join(HELPER_APP), b"helper");
        install_bin(&contents.join("MacOS").join(EXE), &s.bin()).unwrap();
        assert_eq!(
            std::fs::read(helper.join("Contents/MacOS").join(HOLDER_EXE)).unwrap(),
            b"helper"
        );
    }

    #[cfg(unix)]
    #[test]
    fn brew_daemon_takes_only_a_binary_in_a_cellar() {
        let s = sup("brew");
        let cellar = s.data_dir.join("Cellar/caprock/1.0.0/bin");
        std::fs::create_dir_all(&cellar).unwrap();
        std::fs::write(cellar.join("caprock"), b"x").unwrap();
        let loose = s.data_dir.join("loose");
        std::fs::write(&loose, b"x").unwrap();
        let link = s.data_dir.join("caprock");
        std::os::unix::fs::symlink(cellar.join("caprock"), &link).unwrap();
        let (loose, link) = (loose.to_str().unwrap(), link.to_str().unwrap());
        assert_eq!(brew_daemon(&[loose, "/nonexistent/caprock"]), None);
        assert_eq!(brew_daemon(&[loose, link]), Some(PathBuf::from(link)));
    }

    #[test]
    fn settings_round_trip_and_mark_the_first_run_done() {
        let s = sup("settings");
        s.save_settings(Settings::new(false)).unwrap();
        assert_eq!(s.settings(), Some(Settings::new(false)));
    }

    #[test]
    fn the_welcome_is_handed_to_the_dashboard_once() {
        let s = sup("welcome");
        assert_eq!(s.take_welcome(), None);
        let w = Welcome {
            updates: true,
            link: true,
        };
        s.set_welcome(w);
        assert_eq!(s.take_welcome(), Some(w));
        assert_eq!(s.take_welcome(), None, "a reload never applies it twice");
    }
}

#[cfg(test)]
mod adopt_tests {
    use super::*;
    use crate::discovery::Status;

    fn sup(name: &str) -> Arc<Supervisor> {
        let d = std::env::temp_dir().join(format!("caprock-adopt-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&d);
        Supervisor::new(d)
    }

    /// A fake formula daemon: a file in `<tmp>/Cellar/caprock/<v>/bin`.
    fn formula(s: &Supervisor) -> String {
        let dir = s.data_dir.join("Cellar/caprock/0.78.0/bin");
        std::fs::create_dir_all(&dir).unwrap();
        let exe = dir.join("caprock");
        std::fs::write(&exe, b"x").unwrap();
        exe.to_string_lossy().into_owned()
    }

    fn connect(s: &Supervisor, exe: &str, version: &str) {
        s.observe(
            Found::Running {
                rt: Runtime {
                    port: 1,
                    token: "t".into(),
                    pid: 1,
                    version: version.into(),
                    api_level: MIN_API_LEVEL,
                    exe: exe.into(),
                },
                status: Status {
                    version: version.into(),
                    api_level: MIN_API_LEVEL,
                },
            },
            Duration::ZERO,
        );
    }

    #[test]
    fn versions_are_read_from_what_the_binaries_say() {
        assert_eq!(semver("caprock 0.78.0 (darwin/arm64)"), Some((0, 78, 0)));
        assert_eq!(semver("v0.79.1"), Some((0, 79, 1)));
        assert_eq!(semver("dev"), None);
        assert!(semver("0.79.0") > semver("0.78.9"));
    }

    // Homebrew paths are POSIX; there is no Cellar on Windows.
    #[cfg(unix)]
    #[test]
    fn a_formula_path_is_one_in_a_cellar() {
        let s = sup("formula");
        assert!(is_formula(&formula(&s)));
        assert!(!is_formula(&s.bin().to_string_lossy()));
        assert!(!is_formula(""));
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn macos_moves_a_homebrew_daemon_once_when_its_own_is_not_older() {
        let s = sup("once");
        let exe = formula(&s);
        connect(&s, &exe, "0.78.0");
        assert!(s.should_adopt(|| Some("caprock 0.78.0 (darwin/arm64)".into())));
        // Tried once per run, whatever came of it.
        assert!(!s.should_adopt(|| Some("caprock 0.78.0".into())));
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn macos_leaves_a_newer_homebrew_daemon_and_any_other_daemon_alone() {
        let s = sup("newer");
        let exe = formula(&s);
        connect(&s, &exe, "0.79.0");
        assert!(!s.should_adopt(|| Some("caprock 0.78.0".into())));

        let s = sup("dev");
        connect(&s, "/Users/me/dev/wt/caprock/caprock", "dev");
        assert!(!s.should_adopt(|| panic!("not asked for a daemon that is not a formula's")));

        let s = sup("unknown");
        let exe = formula(&s);
        connect(&s, &exe, "0.78.0");
        assert!(!s.should_adopt(|| None));
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn macos_keeps_the_homebrew_daemon_when_app_json_says_so() {
        let s = sup("refused");
        s.save_settings(Settings {
            background: true,
            own_daemon: false,
        })
        .unwrap();
        // A later choice of background keeps the refusal.
        s.set_background(false).unwrap();
        assert_eq!(s.settings().map(|x| x.own_daemon), Some(false));
        let exe = formula(&s);
        connect(&s, &exe, "0.78.0");
        assert!(!s.should_adopt(|| Some("caprock 0.79.0".into())));
    }

    #[test]
    fn an_installed_app_is_anything_but_a_cargo_build() {
        assert!(!installed_app(Path::new(
            "/src/app/src-tauri/target/debug/caprock"
        )));
        assert!(!installed_app(Path::new(
            r"C:\src\app\src-tauri\target\release\caprock.exe"
        )));
        if cfg!(target_os = "macos") {
            assert!(installed_app(Path::new(
                "/Applications/Caprock.app/Contents/MacOS/caprock"
            )));
            assert!(!installed_app(Path::new("/usr/local/bin/caprock")));
        } else {
            assert!(installed_app(Path::new(
                r"C:\Program Files\Caprock\caprock.exe"
            )));
            assert!(installed_app(Path::new(
                "/tmp/.mount_CaprXy/usr/bin/caprock"
            )));
        }
    }

    #[test]
    fn version_of_reads_both_ways_a_daemon_says_it() {
        assert_eq!(
            version_of("caprock 0.78.2-dev+abc1234 (darwin/arm64)\n"),
            "0.78.2-dev+abc1234"
        );
        assert_eq!(version_of("v0.78.1"), "0.78.1");
        assert_eq!(version_of("0.78.1"), "0.78.1");
        assert_eq!(version_of(""), "");
    }

    /// A supervisor running from an installed app whose sidecar holds `sidecar`, with
    /// its own daemon installed as `installed` and connected at `running`.
    fn own(name: &str, sidecar: &[u8], installed: &[u8], running: &str) -> Arc<Supervisor> {
        let d = std::env::temp_dir().join(format!("caprock-own-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&d);
        let app = if cfg!(target_os = "macos") {
            d.join("Caprock.app/Contents/MacOS")
        } else {
            d.join("Caprock")
        };
        std::fs::create_dir_all(&app).unwrap();
        std::fs::write(app.join(EXE), sidecar).unwrap();
        let s = Supervisor::with_bundled(d.join("data"), app.join(EXE));
        std::fs::create_dir_all(s.bin().parent().unwrap()).unwrap();
        std::fs::write(s.bin(), installed).unwrap();
        connect(&s, &s.bin().to_string_lossy(), running);
        assert!(matches!(s.state(), State::Connected { ours: true, .. }));
        s
    }

    #[test]
    fn it_replaces_its_own_daemon_when_the_bundle_carries_another() {
        // A local build over a release, and a release back over a local build.
        let s = own("newer", b"new", b"old", "0.78.1");
        assert!(s.should_adopt(|| Some("caprock 0.78.2-dev+abc1234 (darwin/arm64)".into())));
        assert!(
            !s.should_adopt(|| Some("caprock 0.78.3".into())),
            "once per run"
        );
        let s = own("back", b"rel", b"dev", "0.78.2-dev+abc1234");
        assert!(s.should_adopt(|| Some("caprock 0.78.1 (darwin/arm64)".into())));
        // Same version, other bytes: a rebuild of the same commit.
        let s = own("rebuilt", b"two", b"one", "0.78.2-dev+abc1234");
        assert!(s.should_adopt(|| Some("caprock 0.78.2-dev+abc1234 (darwin/arm64)".into())));
    }

    #[test]
    fn it_keeps_its_own_daemon_when_it_matches_the_bundle() {
        let s = own("same", b"same", b"same", "0.78.1");
        assert!(!s.should_adopt(|| Some("caprock 0.78.1 (darwin/arm64)".into())));
        // A sidecar that does not run is no reason to stop a daemon that does.
        let s = own("broken", b"x", b"y", "0.78.1");
        assert!(!s.should_adopt(|| None));
        // `cargo run` is not a bundle: `make app` leaves the daemon alone.
        let s = sup("cargo");
        std::fs::create_dir_all(s.bin().parent().unwrap()).unwrap();
        std::fs::write(s.bin(), b"x").unwrap();
        connect(&s, &s.bin().to_string_lossy(), "0.78.1");
        assert!(!s.should_adopt(|| panic!("not asked outside a bundle")));
    }

    #[cfg(not(target_os = "macos"))]
    #[test]
    fn elsewhere_a_homebrew_daemon_is_never_moved() {
        let s = sup("other");
        let exe = formula(&s);
        connect(&s, &exe, "0.78.0");
        assert!(!s.should_adopt(|| Some("caprock 0.79.0".into())));
    }
}
