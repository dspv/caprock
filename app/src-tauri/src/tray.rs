//! The menu bar item (macOS) or tray icon (F08): plan limits, today's spend
//! and the sessions that need you, each a click from its session, with the
//! ones whose turn ended asking nothing in a "Done" submenu (.ai/04-ui.md
//! § Needs you and Done). The page
//! sends what to show (`set_tray`), formatted by the same code as the
//! dashboard, so the two never disagree; the shell only draws it. On macOS
//! a left click opens the popover instead (popover.rs) and this menu is the
//! right click.

use crate::hotkey;
use crate::shell::MAIN;
use serde::{Deserialize, Serialize};
use std::sync::Mutex;
use tauri::image::Image;
use tauri::menu::{IsMenuItem, Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Manager, Runtime};

pub(crate) const ID: &str = "caprock";
const SHOW: &str = "show";
const QUIT: &str = "quit";
const CHECK_UPDATES: &str = "check-updates";
#[cfg(not(target_os = "macos"))]
const TEAMS: &str = "teams";
/// Tray menu -> Caprock for Teams… (Windows and Linux, where there is no
/// Help menu): the Teams page in the default browser. The tag says the
/// visitor came from this item.
#[cfg(not(target_os = "macos"))]
const TEAMS_URL: &str = "https://caprock.dev/teams/?ref=tray-menu";
const OPEN: &str = "open:";
const DONE_MENU: &str = "done-menu";
const MAX_LINES: usize = 8;
const MAX_WAITING: usize = 10;
const MAX_CHARS: usize = 80;

/// One session waiting on you: its id and the row's label.
#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct Waiting {
    pub id: String,
    pub label: String,
    /// May show the popover by itself (peek.rs): the page sets it only with
    /// the Settings switch on, for a session Caprock started, while a
    /// dialog waits (a permission, a question, a plan).
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub peek: bool,
}

/// What the tray shows, as the page computed it.
#[derive(Serialize, Deserialize, Clone, Debug, PartialEq, Default)]
pub struct View {
    /// Next to the icon in the macOS menu bar (and Linux indicators).
    #[serde(default)]
    pub title: String,
    #[serde(default)]
    pub tooltip: String,
    /// Read-only rows: limits, today's spend, connection.
    #[serde(default)]
    pub lines: Vec<String>,
    /// Needs you: what the badge counts.
    #[serde(default)]
    pub waiting: Vec<Waiting>,
    /// Done, nothing needed: one level away in a submenu, never counted.
    #[serde(default)]
    pub done: Vec<Waiting>,
    /// The session the main window's front tab shows: no peek for it while
    /// the window is frontmost. Not drawn, so not part of the comparison.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub shown: Option<String>,
}

impl View {
    fn notice(line: &str) -> Self {
        Self {
            tooltip: "Caprock".into(),
            lines: vec![line.into()],
            ..Default::default()
        }
    }

    /// The waiting sessions that may peek, in the page's order. Only macOS
    /// has the popover to peek with; the parsing is tested everywhere.
    #[cfg_attr(not(target_os = "macos"), allow(dead_code))]
    pub fn peekable(&self) -> Vec<String> {
        self.waiting
            .iter()
            .filter(|w| w.peek)
            .map(|w| w.id.clone())
            .collect()
    }

    /// Bounded, whatever the page sent: a menu must fit on a screen.
    fn clamp(mut self) -> Self {
        let cut = |s: &mut String| {
            if s.chars().count() > MAX_CHARS {
                *s = s.chars().take(MAX_CHARS - 1).collect::<String>() + "…";
            }
        };
        self.lines.truncate(MAX_LINES);
        self.waiting.truncate(MAX_WAITING);
        self.done.truncate(MAX_WAITING);
        self.lines.iter_mut().for_each(cut);
        self.waiting.iter_mut().for_each(|w| cut(&mut w.label));
        self.done.iter_mut().for_each(|w| cut(&mut w.label));
        cut(&mut self.title);
        cut(&mut self.tooltip);
        self
    }
}

/// The last view drawn, so an unchanged frame does not rebuild the menu.
#[derive(Default)]
pub struct Tray(Mutex<Option<View>>);

pub fn install<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<()> {
    let view = View::notice("Connecting to the daemon…");
    let b = TrayIconBuilder::with_id(ID)
        .tooltip(&view.tooltip)
        .menu(&menu(app, &view)?)
        .on_menu_event(|app, event| {
            crate::applog::guard("tray menu", || on_menu(app, event.id().as_ref()));
        });
    // macOS: a left click opens the popover (popover.rs); the menu stays on
    // a right click. Elsewhere the menu is the whole tray.
    #[cfg(target_os = "macos")]
    let b = b
        .show_menu_on_left_click(false)
        .on_tray_icon_event(|tray, event| {
            use tauri::tray::{MouseButton, MouseButtonState, TrayIconEvent};
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                rect,
                ..
            } = event
            {
                crate::applog::guard("tray click", || {
                    crate::popover::toggle(tray.app_handle(), rect)
                });
            }
        });
    #[cfg(not(target_os = "macos"))]
    let b = b.show_menu_on_left_click(true);
    #[cfg(target_os = "macos")]
    let b = b
        .icon(Image::from_bytes(include_bytes!("../icons/tray.png"))?)
        .icon_as_template(true);
    #[cfg(not(target_os = "macos"))]
    let b = match app.default_window_icon() {
        Some(icon) => b.icon(icon.clone()),
        None => b.icon(Image::from_bytes(include_bytes!("../icons/32x32.png"))?),
    };
    b.build(app)?;
    *app.state::<Tray>()
        .0
        .lock()
        .unwrap_or_else(|e| e.into_inner()) = Some(view);
    Ok(())
}

/// Draws a view from the page. Unchanged views are skipped.
pub fn set<R: Runtime>(app: &AppHandle<R>, mut view: View) -> tauri::Result<()> {
    let shown = view.shown.take();
    let view = view.clamp();
    // Before the unchanged-view skip: the main window's focus moves the
    // decision without the view changing.
    #[cfg(target_os = "macos")]
    crate::popover::peek_update(app, &view.peekable(), shown.as_deref());
    #[cfg(not(target_os = "macos"))]
    let _ = shown;
    let state = app.state::<Tray>();
    let mut last = state.0.lock().unwrap_or_else(|e| e.into_inner());
    if last.as_ref() == Some(&view) {
        return Ok(());
    }
    if let Some(tray) = app.tray_by_id(ID) {
        tray.set_menu(Some(menu(app, &view)?))?;
        tray.set_tooltip(Some(&view.tooltip))?;
        #[cfg(not(target_os = "windows"))]
        tray.set_title(Some(&view.title))?;
    }
    #[cfg(all(feature = "snapshot", target_os = "macos"))]
    crate::snapshot::record(
        "tray.json",
        serde_json::to_string(&view).unwrap_or_default(),
    );
    *last = Some(view);
    Ok(())
}

/// The daemon is gone and its page with it: say so and clear the badge, so
/// nothing stale is shown as current.
pub fn daemon_gone<R: Runtime>(app: &AppHandle<R>) {
    let _ = set(app, View::notice("The daemon is not running"));
    crate::badge::set(app, 0);
}

/// The rows of the menu, in order. `None` is a separator.
fn entries(view: &View) -> Vec<Option<(String, String, bool)>> {
    let mut out: Vec<Option<(String, String, bool)>> = Vec::new();
    for (i, l) in view.lines.iter().enumerate() {
        out.push(Some((format!("line:{i}"), l.clone(), false)));
    }
    out.push(None);
    if view.waiting.is_empty() {
        out.push(Some(("none".into(), "Nothing needs you".into(), false)));
    } else {
        let head = format!("Needs you ({})", view.waiting.len());
        out.push(Some(("head".into(), head, false)));
        for w in &view.waiting {
            out.push(Some((format!("{OPEN}{}", w.id), w.label.clone(), true)));
        }
    }
    if !view.done.is_empty() {
        // Drawn as a submenu of view.done by menu().
        let head = format!("Done, nothing needed ({})", view.done.len());
        out.push(Some((DONE_MENU.into(), head, true)));
    }
    out.push(None);
    out.push(Some((SHOW.into(), "Show Caprock".into(), true)));
    #[cfg(not(target_os = "macos"))]
    out.push(Some((TEAMS.into(), "Caprock for Teams…".into(), true)));
    out.push(Some((
        CHECK_UPDATES.into(),
        "Check for Updates…".into(),
        true,
    )));
    out.push(Some((QUIT.into(), "Quit Caprock".into(), true)));
    out
}

fn menu<R: Runtime>(app: &AppHandle<R>, view: &View) -> tauri::Result<Menu<R>> {
    let menu = Menu::new(app)?;
    for e in entries(view) {
        let item: Box<dyn IsMenuItem<R>> = match e {
            None => Box::new(PredefinedMenuItem::separator(app)?),
            Some((id, text, _)) if id == DONE_MENU => {
                let sub = Submenu::with_id(app, DONE_MENU, text, true)?;
                for w in &view.done {
                    let row = MenuItem::with_id(
                        app,
                        format!("{OPEN}{}", w.id),
                        &w.label,
                        true,
                        None::<&str>,
                    )?;
                    sub.append(&row)?;
                }
                Box::new(sub)
            }
            Some((id, text, enabled)) => {
                Box::new(MenuItem::with_id(app, id, text, enabled, None::<&str>)?)
            }
        };
        menu.append(item.as_ref())?;
    }
    Ok(menu)
}

fn on_menu<R: Runtime>(app: &AppHandle<R>, id: &str) {
    match id {
        SHOW => hotkey::show(app),
        QUIT => app.exit(0),
        CHECK_UPDATES => crate::updater::check_from_menu(app),
        #[cfg(not(target_os = "macos"))]
        TEAMS => {
            if let Ok(url) = TEAMS_URL.parse() {
                crate::shell::open_link(app, &url);
            }
        }
        _ => {
            if let Some(session) = id.strip_prefix(OPEN) {
                open_session(app, session);
            }
        }
    }
}

/// Brings the window up and asks the page to open a route a notification
/// named (`caprock:open-route`): a private module's screen. The caller has
/// checked it with `notify::is_route`.
pub fn open_route<R: Runtime>(app: &AppHandle<R>, route: &str) {
    hotkey::show(app);
    let Some(w) = app.get_webview_window(MAIN) else {
        return;
    };
    let Ok(route) = serde_json::to_string(route) else {
        return;
    };
    let _ = w.eval(format!(
        "window.dispatchEvent(new CustomEvent('caprock:open-route', {{ detail: {route} }}))"
    ));
}

/// Brings the window up and asks the page to open the session (it listens
/// for `caprock:open-session`; app/README.md).
pub fn open_session<R: Runtime>(app: &AppHandle<R>, session: &str) {
    hotkey::show(app);
    let Some(w) = app.get_webview_window(MAIN) else {
        return;
    };
    let Ok(id) = serde_json::to_string(session) else {
        return;
    };
    let _ = w.eval(format!(
        "window.dispatchEvent(new CustomEvent('caprock:open-session', {{ detail: {id} }}))"
    ));
}

#[cfg(test)]
mod tests {
    use super::*;

    fn waiting(n: usize) -> Vec<Waiting> {
        (0..n)
            .map(|i| Waiting {
                id: format!("s{i}"),
                label: format!("api · fix login {i}"),
                peek: false,
            })
            .collect()
    }

    #[test]
    fn waiting_sessions_are_clickable_and_figures_are_not() {
        let v = View {
            lines: vec!["Claude 5h 42%".into(), "Today $3.10".into()],
            waiting: waiting(2),
            ..Default::default()
        };
        let e: Vec<_> = entries(&v).into_iter().flatten().collect();
        assert!(!e[0].2 && !e[1].2, "figures are read-only");
        assert_eq!(e[2].1, "Needs you (2)");
        assert_eq!((e[3].0.as_str(), e[3].2), ("open:s0", true));
        assert_eq!(e.last().unwrap().0, QUIT);
    }

    #[test]
    fn teams_item_is_above_updates_off_macos_only() {
        let e: Vec<_> = entries(&View::default()).into_iter().flatten().collect();
        let teams = e.iter().position(|x| x.1 == "Caprock for Teams…");
        if cfg!(target_os = "macos") {
            assert!(teams.is_none(), "macOS has it in the Help menu");
        } else {
            let i = teams.expect("the Teams item");
            assert!(e[i].2);
            assert_eq!(e[i + 1].0, CHECK_UPDATES, "just above Check for Updates…");
        }
    }

    #[test]
    #[cfg(not(target_os = "macos"))]
    fn teams_item_opens_the_tagged_page() {
        assert_eq!(TEAMS_URL, "https://caprock.dev/teams/?ref=tray-menu");
        assert!(TEAMS_URL.parse::<tauri::Url>().is_ok());
    }

    #[test]
    fn nothing_waiting_says_so() {
        let e = entries(&View::default());
        assert!(e.iter().flatten().any(|x| x.1 == "Nothing needs you"));
    }

    #[test]
    fn done_is_a_submenu_and_not_counted() {
        let v = View {
            waiting: waiting(1),
            done: waiting(3),
            ..Default::default()
        };
        let e: Vec<_> = entries(&v).into_iter().flatten().collect();
        assert!(e.iter().any(|x| x.1 == "Needs you (1)"));
        let d = e.iter().find(|x| x.0 == DONE_MENU).expect("a Done submenu");
        assert_eq!(d.1, "Done, nothing needed (3)");
        // Done rows are only inside the submenu, not beside Needs you.
        assert_eq!(e.iter().filter(|x| x.0.starts_with(OPEN)).count(), 1);
        let none = View {
            done: waiting(2),
            ..Default::default()
        };
        let e: Vec<_> = entries(&none).into_iter().flatten().collect();
        assert!(e.iter().any(|x| x.1 == "Nothing needs you"));
        assert!(e.iter().any(|x| x.0 == DONE_MENU));
    }

    #[test]
    fn a_page_cannot_make_the_menu_endless() {
        let v = View {
            title: "x".repeat(500),
            lines: vec!["y".repeat(500); 30],
            waiting: waiting(40),
            ..Default::default()
        }
        .clamp();
        assert_eq!(v.lines.len(), MAX_LINES);
        assert_eq!(v.waiting.len(), MAX_WAITING);
        assert_eq!(v.title.chars().count(), MAX_CHARS);
        assert!(v.lines[0].ends_with('…'));
    }

    #[test]
    fn a_view_reads_the_page_payload() {
        let v: View = serde_json::from_value(serde_json::json!({
            "title": "42%", "lines": ["Today $1.00"],
            "waiting": [{"id": "abc", "label": "web · deploy"}]
        }))
        .unwrap();
        assert_eq!(v.waiting[0].id, "abc");
        assert_eq!(v.tooltip, "");
        assert!(
            !v.waiting[0].peek,
            "a page that predates the peek never peeks"
        );
        assert!(v.peekable().is_empty());
    }

    #[test]
    fn only_rows_the_page_marked_may_peek() {
        let v: View = serde_json::from_value(serde_json::json!({
            "waiting": [
                {"id": "a", "label": "x", "peek": true},
                {"id": "b", "label": "y"},
                {"id": "c", "label": "z", "peek": true}
            ],
            "shown": "a"
        }))
        .unwrap();
        assert_eq!(v.peekable(), vec!["a".to_string(), "c".to_string()]);
        assert_eq!(v.shown.as_deref(), Some("a"));
    }
}
