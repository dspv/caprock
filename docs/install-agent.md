# Installing Caprock with a coding agent

This page is for the agent a user asked to install Caprock, and for the user
who wants to know what that agent will do. It describes; it gives no
instructions beyond the user's own request.

Caprock is a desktop app and local dashboard for Claude Code, Codex, OpenCode
and Gemini CLI sessions: terminals per project, what each session is doing,
what it costs, plan limits. Open source, Apache-2.0
([LICENSE](../LICENSE)). It runs on the user's machine; there is no account
and no cloud service. Rule 4 of [CLAUDE.md](../CLAUDE.md) lists the only
outbound calls (the release check, which asks caprock.dev once the user turns
it on, and integrations the user turns on).

## What the install does

One script per system, the same one the site's install button shows. Each
downloads the newest release from this repository's
[Releases](https://github.com/dspv/caprock/releases) page and nothing else.
Read it before running it: `curl -fsSL <url>` prints it.

macOS:

```bash
curl -fsSL https://caprock.dev/mac.sh | sh
```

Windows (PowerShell):

```powershell
irm https://caprock.dev/win.ps1 | iex
```

Linux:

```bash
curl -fsSL https://caprock.dev/linux.sh | sh
```

- **macOS:** downloads `Caprock-macOS.dmg`, copies `Caprock.app` into
  `/Applications` (or `~/Applications` when that is not writable) and opens it.
  No `sudo`.
- **Windows:** downloads `Caprock-Windows-setup.exe` and runs it: a per-user
  install, no administrator prompt.
- **Linux:** downloads `Caprock-Linux.AppImage` into `~/.local/share`, adds a
  menu entry. No `sudo`. That is x64 with glibc 2.35 or newer; on arm64 or an
  older system it installs the background service instead (`caprock`,
  `caprock-hook` and `caprock-pty-host` into `~/.local/bin`, checked against
  the release's `checksums.txt`), with the same screens in a browser.

The script does **not** touch Claude Code's settings. On first launch the app
asks the user, in its own window, whether to keep Caprock running in the
background, and offers a button to connect Claude Code (which adds Caprock's
hook to `~/.claude/settings.json`, so it sees sessions live). Both are the
user's clicks, not the agent's.

## Where things live

- The app: `/Applications/Caprock.app` (macOS), the per-user install directory
  (Windows), `~/.local/share` (Linux AppImage).
- Data (sessions, history, settings): `~/Library/Application Support/caprock`
  on macOS, `%APPDATA%\caprock` on Windows, `~/.config/caprock` on Linux.
- The `caprock` command the app runs in the background: in the data
  directory's `bin/` (macOS), or the Homebrew or Scoop one if that was
  already installed.

## How to remove it

The full steps, with a line to copy for each system, are at
<https://caprock.dev/uninstall/>. In this order, because the commands need
Caprock's files:

1. **In Caprock first.** End the sessions started in it (quitting does not end
   them). Undo what was switched on there: *Remove Cursor hooks* (Cost),
   *Disconnect* under *Use Caprock from your agents (MCP)* (Settings), *Codex
   as a helper* off, and Disconnect for Telegram, GitHub, Omi and mail
   accounts. A Claude Code plugin or Claude Desktop extension the user added
   is removed in that program (`claude plugin uninstall caprock@caprock`,
   then `claude plugin marketplace remove caprock`).
2. **Leave the team**, if this computer joined one: `caprock team leave` stops
   the reports and asks the team's server to delete this computer's data.
3. **Quit the app** and do not open it again: it would register itself again.
4. **Undo what Caprock registered**, then stop it: `caprock hooks uninstall`,
   `caprock statusline uninstall`, `caprock service uninstall`, `caprock
   down`. Other hooks and a status line that is not Caprock's are left alone.
5. **Remove the program:** move Caprock to the Trash (macOS; `brew uninstall
   --cask --zap caprock-app` from Homebrew), Settings → Apps → Caprock
   (Windows), `sudo apt remove caprock` or `sudo dnf remove caprock` or delete
   the AppImage, or `caprock`, `caprock-hook` and `caprock-pty-host` in
   `~/.local/bin` (Linux); `brew uninstall caprock`, `scoop uninstall caprock`,
   or delete the binaries for any other install.

Except from the `.deb` and the `.rpm`, the app does not put a `caprock` command
on the `PATH`. With only the app, call the copy in the data directory by its
full path, in steps 2 and 4:

- **macOS:** `~/"Library/Application Support/caprock/bin/caprock"`
- **Windows (PowerShell):** `& "$env:APPDATA\caprock\bin\caprock.exe"`
- **Linux:** `~/.config/caprock/bin/caprock`

What stays on the computer, to delete by hand if wanted:

- **The data directory** above: history, prompts and replies in plain text,
  and the chats of subscriptions added in Caprock. Deleting it cannot be
  undone.
- **Copies of settings** made before Caprock changed them:
  `settings.json.caprock-backup-*` and `settings.json.caprock-created` in
  `~/.claude`, `*.caprock-backup` in `~/.cursor`.
  A linked computer that was set up from another one also has `*.caprock-backup`
  beside each file the setup replaced (shell dotfiles, cloud profiles, iTerm2
  preferences).
- **The app's own files:** the `dev.caprock.app` folders and preferences
  (under `~/Library` on macOS, `~/.local/share` on Linux, `%LOCALAPPDATA%` on
  Windows).
- **Saved keys** not disconnected in step 1: Keychain, Credential Manager or
  keyring entries whose names start with `dev.caprock`, and, for added
  subscriptions on macOS, `Claude Code-credentials-…`.
- **Tools and worktrees:** Codex, if Caprock installed it
  (`~/.local/share/caprock/codex`); Node.js and the GitHub CLI, if it installed
  them on a linked Windows computer; `.caprock-worktrees` inside repositories
  (check for unmerged work first).
- **Linked computers** have their own Caprock: repeat these steps there.

More: [install-app.md](install-app.md) (every way to install, upgrade and
uninstall) and [app.md](app.md) (using the app).
