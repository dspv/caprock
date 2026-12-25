# Installing the Caprock desktop app

The app is one window for your agent terminals, projects and the dashboard
([app/README.md](../app/README.md)). Each release carries it for macOS,
Windows and Linux on the same
[Releases](https://github.com/dspv/caprock/releases) page as the daemon, and
each build bundles the daemon from the same tag. You do not need to install the
daemon separately.

- **macOS:** `brew install --cask dspv/tap/caprock-app`, or
  [Caprock-macOS.dmg](https://github.com/dspv/caprock/releases/latest/download/Caprock-macOS.dmg).
- **Windows:** run [Caprock-Windows-setup.exe](https://github.com/dspv/caprock/releases/latest/download/Caprock-Windows-setup.exe).
- **Linux:** the `.AppImage`, `.deb` or `.rpm` ([below](#linux)).

Each link above always fetches the newest release. Every release also carries
the same files with the version in the name (`Caprock_<version>_universal.dmg`,
`Caprock_<version>_x64-setup.exe`, …) and lists both in `checksums.txt`.

Minimum versions: macOS 13, Windows 10 22H2, and a Linux with WebKitGTK 4.1
(Ubuntu 22.04, Debian 12, Fedora 38 or newer). The Mac build is universal
(Apple silicon and Intel); Windows and Linux are x64.

## macOS

```bash
brew install --cask dspv/tap/caprock-app
```

Then open **Caprock** from Applications or Spotlight.

The app is signed with Caprock's Apple Developer ID and notarized by Apple,
so it opens like any other app, from the cask or the `.dmg`.

**From the `.dmg`.** Download [Caprock-macOS.dmg](https://github.com/dspv/caprock/releases/latest/download/Caprock-macOS.dmg)
(the newest release; `Caprock_<version>_universal.dmg` on
[Releases](https://github.com/dspv/caprock/releases) is the same file), open it and drag
Caprock to Applications. macOS checks the notarization the first time you
open it and asks once whether to open an app downloaded from the internet;
click **Open**.

**Older releases** were not notarized. If macOS refuses one as being from an
unidentified developer:

- **macOS 15 and newer:** click **Done**, open **System Settings → Privacy &
  Security**, scroll to *"Caprock" was blocked*, click **Open Anyway** and
  confirm with your password.
- **macOS 13 and 14:** right-click Caprock in Applications, choose **Open**,
  then **Open** again.

macOS remembers the choice; later launches open directly. The terminal
equivalent of either is
`xattr -dr com.apple.quarantine /Applications/Caprock.app`.

**Upgrade:** the app updates itself from its status strip
([app.md § Updates](app.md#updates)). An app from before that existed:
`brew upgrade --cask caprock-app`, or drag the new `.dmg`'s Caprock over the
old one, once.
**Uninstall:** `brew uninstall --cask caprock-app`, or move Caprock to the
Trash.

## Windows

Download [Caprock-Windows-setup.exe](https://github.com/dspv/caprock/releases/latest/download/Caprock-Windows-setup.exe)
(or `Caprock_<version>_x64-setup.exe` from
[Releases](https://github.com/dspv/caprock/releases)) and run it. It installs
for your user only, with no administrator prompt, and fetches Microsoft's
WebView2 runtime if Windows does not have it yet.

The installer is not code-signed yet, so SmartScreen may show *"Windows
protected your PC"*: click **More info**, then **Run anyway**.

**Upgrade:** run the newer installer over the old one. **Uninstall:** Settings →
Apps → Caprock.

## Linux

Pick one — [Caprock-Linux.AppImage](https://github.com/dspv/caprock/releases/latest/download/Caprock-Linux.AppImage),
[Caprock-Linux.deb](https://github.com/dspv/caprock/releases/latest/download/Caprock-Linux.deb) or
[Caprock-Linux.rpm](https://github.com/dspv/caprock/releases/latest/download/Caprock-Linux.rpm) (the newest release; the versioned
names are on [Releases](https://github.com/dspv/caprock/releases)):

```bash
# AppImage: any distribution with WebKitGTK 4.1
chmod +x Caprock-Linux.AppImage && ./Caprock-Linux.AppImage

# Debian, Ubuntu
sudo apt install ./Caprock-Linux.deb

# Fedora, RHEL
sudo dnf install ./Caprock-Linux.rpm
```

The `.deb` and `.rpm` pull in WebKitGTK 4.1 and the tray library themselves.
**Upgrade:** install the newer package the same way, or replace the AppImage.
**Uninstall:** `sudo apt remove caprock` or `sudo dnf remove caprock`, or
delete the AppImage.

## The first launch

The app looks for a Caprock daemon before it starts one, so it never runs two:

- **A daemon is already running** (Homebrew, Scoop, `go install`, an earlier
  app): the app uses it and opens on your terminals.
- **None is running:** the app shows one welcome screen: **Keep Caprock
  running in the background** (on), **Check for updates** (on: every 15
  minutes Caprock asks caprock.dev for the newest version number; nothing
  about you or your work is sent, and caprock.dev counts how many copies
  check each day without keeping your IP address), and *Is this your first Caprock?* —
  **This is my first Caprock**, or **I use Caprock on another computer**,
  which then shows a short code to type on that computer. Either answer
  starts Caprock, and nothing more is asked that day beyond which agent
  sessions it found and how you heard of Caprock. On macOS it installs its bundled daemon into the data
  directory and starts that. On Linux it starts the `caprock` formula's
  daemon if Homebrew installed one (so `brew upgrade caprock` keeps it
  current), and otherwise its bundled one.
- **On a computer new to Caprock** (no project, no session it started), the
  first screen is one question, **What should we work on?**, and a message
  box: type a task and press Enter, and an agent starts on it in a chat, in
  a folder Caprock makes for it. *Work in a folder…* under the box starts
  one in a folder of yours instead. After that a small **Start here**
  checklist in the sidebar ticks itself as you go (start an agent, send it a
  message, run two at once, connect your phone); *Hide*
  puts it away for good.
- **macOS, a Homebrew daemon is running:** the app moves it onto its own
  bundled daemon once, unless the bundled one is older. Sessions keep
  running through the switch, and the `caprock` command keeps working. The
  reason is macOS's privacy list: Homebrew puts every release at a new path,
  and macOS lists every path as another "caprock"
  ([macOS privacy prompts](app.md#macos-privacy-prompts)). To keep the
  Homebrew daemon instead, add `"own_daemon": false` to `app.json` in the
  data directory.

Quitting the app leaves the daemon and every session running. Uninstalling the
app leaves the data directory (your sessions and history) and any Homebrew or
Scoop daemon untouched; `caprock service uninstall` then removes the
background service if you want it gone too.

Next: [using the app](app.md) — the window, the shortcuts, notifications
and pairing your phone.
