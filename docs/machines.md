# Run agents on another computer

Put Caprock on a second computer — a Windows PC, a Mac mini, a Linux box, a
server you reach over SSH — and drive it from your laptop: you start an
agent from the laptop, it runs on the other computer, and you watch it, type
into it and answer it from the laptop.

How it works, in one paragraph: each computer runs its own Caprock. The
computer that runs agents waits at a relay with *access from anywhere* on;
your laptop's Caprock dials that relay and talks to it through an end-to-end
encrypted channel. The relay sees that two computers talk, when and how
much — never what. Nothing reaches the computer that runs agents until you
press **Allow** there, by name, and you can remove the laptop at any time.
Linking computers is free and not counted.

Running agents on your team's laptops, not only your own?
[Caprock for Teams](https://caprock.dev/teams/?ref=gh-machines#pricing) puts
every one on one screen, in your own VPC.

## The quickest way: Connect a computer

One code, typed once: read the code on one computer and type it on the
other. That is all — the second computer's code is never needed.

1. **On the new computer:** install Caprock (macOS `curl -fsSL
   https://caprock.dev/mac.sh | sh`, Windows `irm https://caprock.dev/win.ps1
   | iex`, Linux `curl -fsSL https://caprock.dev/linux.sh | sh`) and open
   it. On its first open it asks *Is this your first Caprock?*: choose **I
   use Caprock on another computer**. It shows *This computer's code*, like
   `K7Q·4MZ·8PX`, and under it *Type this code on your other computer*.
   (Later, it is Settings → Devices → Computers → **+ Connect a computer**.)
2. **On your laptop:** press **+** beside *Computers* in the sidebar (or
   Settings → Devices → Computers → **+ Connect a computer**), press *The
   other computer is showing a code?*, type the new computer's code and
   press **Connect**. Done — nothing more is typed on the new computer.
   (It works the other way round too: type the laptop's code on the new
   computer instead. Either way, once.)
3. The two link by themselves: each says *Connected to <the other>*, your
   laptop shows each setup step, then the new computer's page, where you
   sign in to Claude there. To name the new computer right away, click its
   name in *Connected to <name>* on your laptop, type, and press Enter (Esc
   keeps the old name). The name is the computer's own: a rename here (or
   under its **More** → **Rename**) reaches that computer, the phones paired
   with it — before or after — and your other computers linked with it.

**Which one adds the other** is decided for you: a computer already linked
with others adds the new one; between two new ones, the one showing the
code does, unless the other was opened with *I use Caprock on another
computer*. If two computers cannot be connected this way — already
connected, or both already linked to others — both screens say what to do
in one sentence. *Set it up like this computer* under **Advanced** holds
the same ticks as the key below, all on except the bypass warning (the
terminal and cloud profiles ticks on when this computer has them); the
computer that adds the other uses its own.

The code works once, for 15 minutes; three wrong tries end it, and a new
one shows by itself. Only the two computers can use it: they meet at the
relay and check the code between themselves with a password-based key
exchange (CPace), so the relay — even one that is not honest — learns
nothing it could try codes against, and sees only encrypted bytes. If
Caprock on the other computer is too old to show or take a code, use a key
instead, below (*Use a key instead* under **Advanced** on the same screen).
A Caprock from before this screen can still type a code shown here, except
the code of a computer already linked with others: update it there, or use
a key.

Servers — a ready server, or one you bring over SSH — are under **Settings →
Servers**, apart from your own computers (below).

## The quick way: one key

1. **On your laptop:** Settings → Devices → Computers → **+ Connect a computer** →
   **Advanced**. First tick what the new computer needs (*Set it up like this
   computer*):
   - **Tools** — Git, Node.js, GitHub CLI, Python — installed for that
     computer's user only. On Windows nothing asks for an administrator:
     Git and Python come from winget's per-user packages; Node.js and the
     GitHub CLI from their makers' own archives (nodejs.org, github.com),
     each kept only when its SHA-256 matches the one the maker publishes,
     and added to that user's PATH.
   - **Sign in to GitHub and Git as me** — your Git name and email and your
     GitHub and GitLab sign-ins, through your end-to-end encrypted link
     (below), and an SSH key made there.
   - **Terminal like this one** and **Cloud CLI profiles** — shown only when
     this computer has them, and then ticked (below, *Your terminal and
     cloud profiles*).
   - **I accept Claude Code's bypass warning there** — unticked unless you
     tick it. Ticked, sessions there in Bypass run commands without asking
     first, and Claude Code does not stop the first one to ask.
   - **Repositories to clone there**, one per line, into its `dev` folder.

   Then **Add with a key**. It shows a key that works once, for 15 minutes,
   and how to use it on the new computer.
2. **On the new computer**, once:
   - **A Windows PC without Caprock:** paste the one line it shows into
     PowerShell. It installs Caprock and joins:
     `irm https://caprock.dev/win.ps1 | iex; & "$env:LOCALAPPDATA\Caprock\caprock.exe" join <key>`
   - **Anything else:** install Caprock if it is not there
     (macOS `curl -fsSL https://caprock.dev/mac.sh | sh`, Windows
     `irm https://caprock.dev/win.ps1 | iex`, Linux
     `curl -fsSL https://caprock.dev/linux.sh | sh`), then run `caprock join
     <key>` in a terminal, or, in the app there, paste the key in Settings →
     Computers → **Advanced** → **Join with a key**.

   It turns on access from anywhere there and lets your laptop in (no Allow
   to press). Then your laptop sets it up as you ticked, by itself: the
   terminal there prints one line per step as each ends, then *Done. You
   can close this window; the rest is on the main computer.* The tools are
   on the PATH of every terminal opened from then on; the window you ran
   the line in was opened before them, so open a new one to use them
   there.
3. **Back on your laptop:** the new computer's page opens by itself and
   shows the same steps live under **Setting up <name>** — one card, the
   key's steps and the computer's checklist in the same rows — with a progress
   bar, as your laptop's Caprock runs them — it runs on that computer by
   itself, so you can switch tabs or close the page. Then it sets up what is
   left that the key did not ask for (an agent, Claude in Chrome's setting),
   one step at a time. What only you can do is one short, numbered **Needs
   you** list at the top: an agent's sign-in (one click opens its sign-in
   page on your laptop), and Claude Code's bypass warning if you did not
   tick it. **Send secrets** sends only the keys you tick.

### A brand-new Mac

A Mac fresh out of the box has neither Apple's Command Line Tools (which
carry Git) nor Homebrew (which Node.js and the GitHub and GitLab CLIs
install with). That is the usual start, not an error, and two steps on that
Mac are yours; the page says them once, numbered, at the top of **Needs
you**:

1. **On <name>: click Install in the Command Line Tools window (5–10
   min).** Caprock asks for the tools there, and macOS opens its own
   window on that Mac's screen; the page says so only once that Mac reports
   the window opened.
2. **On <name>: install Homebrew, paste this in Terminal there** — the
   one line from brew.sh, with **Copy**. It asks for your Mac password
   there. Caprock never installs Homebrew itself.

Every step that only waits for one of these stays grey — *Waits for
Homebrew*, *Waits for Git*, *Waits for the GitHub CLI* — with no button and
no error, and runs by itself once what it waits for is there: your Git name
and email after Git, your GitHub sign-in after the GitHub CLI, the SSH key
after the sign-ins. Nothing is brought before the tool it needs. The
key's setup and the computer's own checklist are one card, **Setting up
<name>**, with one bar: if the key's setup ends with steps left, the same
rows finish them as each one's need appears, and the card never says *is
set up* while a step is open.

Claude Code's installer puts `claude` in `~/.local/bin`, which a new Mac's
terminal does not look in yet: its row reads *Installed. Next its folder
goes on the PATH there…*, and that step runs by itself too.

### Pair your phone with that computer too

To follow a server's agents from your phone while your laptop sleeps, open
that computer's page on your laptop (Settings → Devices → Computers → **Open**) and
press **Connect a phone to <name>** under *Pair your phone with <name> too*.
Your laptop asks that computer, through your end-to-end encrypted link, for
an ordinary phone code and shows its QR; scan it with your phone's camera.
The phone then connects to that computer directly, and the card lists it
under *Phones paired with <name>*.

It works any time the link is up, not only during setup. The code is a
phone's, view only or able to control sessions as the tick says, never one
that links a computer. The computer gives one only to a computer you
allowed there; removing a phone, or giving it control later, is done on
that computer's own Settings → Devices → Use on your phone.

To put all your own computers on one phone at once, link them with each other
(below) and press **Reach all my computers** beside the phone
([phone.md](phone.md#all-your-computers-on-one-phone)).

### Your Git and GitHub/GitLab sign-ins come with you

With Settings → Devices → Computers → *Bring my Git and GitHub/GitLab sign-ins to
computers I link* on (the default), a computer you link gets, through your
end-to-end encrypted link and nothing else:

- your Git name and email (`user.name`, `user.email` from your global Git
  config), set there with `git config --global`;
- the GitHub CLI's sign-in on your laptop (`gh auth token`), handed to the
  GitHub CLI there (`gh auth login --with-token`, then `gh auth setup-git`
  so `git push` uses it);
- the GitLab CLI's sign-in for each host it is signed in to, self-hosted
  ones included (`glab config get token`), handed to `glab auth login
  --stdin` there; a token glab keeps in the system keyring is not read;
- then an SSH key made there (`~/.ssh/id_ed25519`, no passphrase) and added
  to those accounts (`gh ssh-key add`, GitLab's `user/keys`); an account
  whose token may not add keys is skipped, and said.

A token goes on the CLI's standard input there and nowhere else: Caprock
does not store or log it on either computer. The computer's page says what
was brought, one line each, with **Remove from <name>** for a GitHub or
GitLab sign-in (signs that CLI out there; it is not brought back by
itself). Turned off, each is a button on that page. A laptop with no
GitHub sign-in leaves the GitHub CLI's device code on that page instead.

### Your terminal and cloud profiles, on a tick

Two ticks, in *Set it up like this computer* and as two rows on a linked
computer's page — rows of the same **Setting up <name>** card when a key
ticked them, otherwise behind **More** until brought, each on its
**Bring**:

- **Terminal like this one** — *zsh, Oh My Zsh plugins, iTerm2 settings*.
  On a Mac or a Linux computer (not Windows) it installs Oh My Zsh (a `git
  clone` of the official repository; its install script never runs, so
  your `.zshrc` is not overwritten), clones each custom plugin and theme
  from its own git address at the same commit (copies it when it is plain
  files), copies `.zshrc`, `.zprofile`, `.zshenv`, `.p10k.zsh` and
  `.aliases`, installs your Nerd Fonts from the Nerd Fonts release, and
  iTerm2 from iterm2.com with its settings and dynamic profiles. iTerm2 and
  the fonts are kept only when their SHA-256 is the one their maker
  publishes, and iTerm2 only when macOS's `codesign` accepts it.
  Powerlevel10k's own *MesloLGS NF* has no published checksum, so it is not
  installed there: `p10k configure` there offers it. Quit iTerm2 there
  first, or its settings wait for the next **Bring**.
- **Cloud CLI profiles** — *AWS, Hetzner, Cloudflare profiles*: `~/.aws/
  config` and `credentials`, `hcloud`'s `cli.toml`, Wrangler's sign-in
  (`config/default.toml` in its folder), written there readable by you
  only (0600). A profile that signs in with AWS SSO goes as config only:
  run `aws sso login` there. Google Cloud and Azure CLIs are listed as
  *sign in there*. Wrangler renews its sign-in, so if it stops working on
  one computer, run `wrangler login` there.

**What goes** under each tick names the plugins, files, fonts and profiles,
never a value. Lines in your dotfiles that look like keys — `export
*_TOKEN=…`, `*_KEY`, `*_SECRET`, `*PASSWORD*`, or a value shaped like a key
— stay on this computer: one quiet line says *2 lines that look like keys
stay here · show*, and **show** lists them masked, each with *include
anyway*. In the copy, each one left out is a comment saying so.

Paths under your home folder follow it: a `.zshrc` from `/Users/ds` with
`export ZSH="/Users/ds/.oh-my-zsh"` reads `/Users/dimas/.oh-my-zsh` on a Mac
whose user is `dimas`, and the result says so. A file already there is kept
once as `<name>.caprock-backup`; bringing again changes only what changed;
**Remove from <name>** puts back the files it wrote (Oh My Zsh, plugins,
fonts and iTerm2 stay installed). `caprock machines key --terminal --cloud
aws,hcloud,wrangler` puts the same in a key (lines that look like keys stay
here).

The key carries no secrets and grants nothing a pasted link and Allow do
not. While it is open your laptop waits for the new computer at its relay;
only end-to-end ciphertext passes through. **Cancel** withdraws it. The
steps below are the same thing by hand, with a link.

### Your own computers, all linked with each other

A link runs one way: linking the PC from the laptop lets the laptop reach the
PC. To have your laptop, desktop and PC all see each other, link the others
from one of them, then in Settings → Devices → Computers, under **My
computers**, tick the ones that are yours and press **Link them with each
other**. Each then lists every other and runs agents on it; nothing to do at
their screens. It turns access from anywhere on here if it was off, since they
are to reach this one too.

- Leave out a work server or somebody else's computer: it learns of none of
  the others, and none of them of it.
- A computer that was offline is named. Press the button again once it is on;
  pairs that are linked stay as they are.
- Every pair is an ordinary link: listed on both ends, through your end-to-end
  encrypted relay. Memories are a separate choice, below.
- Agents on them reach each other too: one can [message a session or hand it a
  task](mcp.md) on another of these computers. A task still waits for your
  approval.
- **Disconnect** one of them, and it leaves all your computers, both ways. If
  one was off at that moment, the screen names it: disconnect it there too.
- Removing a computer from the list of a computer it was let into also removes
  those it brought there, so a lost laptop leaves nothing behind.

### One 2nd Brain across your computers

Your agents on another computer of yours can know what your laptop's 2nd Brain
knows, and your laptop learns from them. You choose each computer: linking one
shares nothing with it. In Settings → Devices → Computers, under *One 2nd Brain
across my computers*, tick it at *Share it with*:

- The computer that linked the others is the brain's **home**. Every few
  minutes it sends each computer you ticked a copy of its memories — title,
  summary, keywords, project, the names they mention and their links — and
  takes back the memories that computer's own sessions produced. Through your
  end-to-end encrypted link and nowhere else.
- Computers that hold the same brain and are linked with each other exchange
  directly too, whichever links which. With the home off, they stay level, and
  it catches up when it is back.
- On the other computer, a new session's handoff, the memories a prompt that
  names something brings, and the MCP tools (`search_memories` and the rest)
  answer from that copy, as fast as on the laptop.
- When the home is asleep or offline, the other computer answers from its
  copy as of the last round, plus what it learned since, and says so: the 2nd
  Brain screen reads *Home: MacBook · offline, answering from this computer's
  copy*, and every brain tool's answer carries `brain_home` with the same.
  What it learns meanwhile is sent on the next round; nothing is lost or
  taken twice.
- **Never moved:** notes from an Obsidian vault, and memories from folders
  excluded from 2nd Brain or labelled Personal.
- The 2nd Brain screen says *Home: <name>* on the other computer and *Also
  learning from: <computers>* on the home. A computer that several others
  link picks its home in Settings → Devices → Computers. To make an always-on server
  the home, link your laptop *from* the server.
- Untick a computer and nothing more goes there; the copy it has stays on it.
  Turn the switch off on either computer and nothing moves between them. When nothing
  moves with a linked computer for another reason, a line under the switch says
  which one and why.
- A server two people reach keeps one brain: its home's. The other person's
  computer is refused, so your memories and theirs never meet there.

## A ready server, from Caprock

The quickest way to a computer that runs agents with your laptop closed:
Caprock sells one and sets it up for you.

1. **On your laptop:** Settings → **Servers** →
   **Get a ready server**. Pick *Monthly* or *Yearly* (two months free),
   then 24 GB or 48 GB of memory — $39 or $59 a month, or $390 or $590 a
   year — and press **Continue to payment**, which names the charge:
   Stripe's page opens in your browser.
2. **Pay.** That is all. Back in Settings → Devices → Computers, a row *Your server is
   being prepared* says where it is — paid, being created, starting,
   installing Caprock — and once the server joins it is an ordinary computer
   in the list. Your laptop's Caprock may restart or sleep meanwhile: the
   server keeps trying to join for 24 hours.

**Which size.** Both sizes are always there, side by side. After a day of
use Caprock marks the one that fits what this computer actually carried
over the last week — how many agents ran at once, how much memory they held
together, how often memory ran short — as *Recommended for you*, with that
reason in one line. The other size is still one click. Caprock reads the
load once a minute and keeps a week of it on this computer; it goes
nowhere.

**When your Mac is overloaded.** If memory ran short on 3 or more of the
last 7 days and you have no ready server yet, a banner at the bottom says so,
names the size that fits and the lowest price, and offers a ready server;
**Details and price…** opens a short dialog with the two sizes that
continues to the same payment; its *How it works and prices compared*
opens caprock.dev/servers. The recommended size, the most agents at once
and the days memory ran short ride in that link's `#` part, which your
browser keeps to itself: caprock.dev's server never receives it, and the
page uses it only to mark the size for you. *Remind me later* hides the
banner for three days, *Not now* for two weeks.
Only at that moment, and at most once a week, Caprock asks caprock.dev —
sending nothing — whether ready servers are on sale, and keeps the answer
for the week; it never shows while they are not, or while the answer is
unknown. To quiet it, use the banner's own *Remind me later* or *Not now*.

The server is an Ubuntu machine in the EU, set up by the same script as the
next section's (Git, Node.js, Claude Code, Codex, a headless Chromium, a
firewall that admits nothing inbound) with SSH off: the way in is Caprock.
Its root password was random and is kept nowhere. You sign in to your agents
there from your laptop once it has joined.

What leaves your laptop, and only on that click: caprock.dev receives the
order's number, the size, whether you pay monthly or yearly, and the
server's setup script, which holds a
one-time key; it keeps the script encrypted until the server is created and
deletes it then. While the order is listed, Caprock asks caprock.dev how it
is going. Your sessions and files never go there. The server runs on our
hosting account, so we and the hosting company can read what is on it, as
with any rented server. If the subscription is cancelled, the computer's row
says on which date it stops; you get an email three days before.

## A new server, with a script

A server you rent on your own provider account — so agents keep working
with your laptop closed — is set up by one script Caprock writes.

1. **On your laptop:** Settings → **Servers** →
   **New server**. Tick *I log in with an SSH key* if you gave the provider
   one or will run the script over SSH; otherwise SSH is stopped on the
   server and the provider's web console is the way in. **Make the
   script**.
2. **At your provider:** create the server (a Debian-family system —
   Debian, Ubuntu, Kali and the systems built on them — or a Red Hat-family
   one: Fedora, Rocky Linux, AlmaLinux, CentOS Stream, RHEL) and paste the whole
   script where its form takes
   one — Hetzner Cloud: *Cloud config*; DigitalOcean: *User data*; any
   provider that runs cloud-init: its user data. On a machine without
   cloud-init (a dedicated server, a box at home), save it as
   `caprock-setup.sh` and run `sudo sh caprock-setup.sh` there once.
   `caprock machines server-script [--ssh-key] > caprock-setup.sh` on the
   laptop prints the same script.
3. **Wait.** The server boots and runs it; your laptop's Caprock must stay
   running and online until it joins (the key inside works once, for 60
   minutes). Then the server's page opens on the laptop, with the sign-ins
   still to do there.

**A server you already have** (reached over SSH): in Caprock, Settings →
**Servers** → **New server** → *I already have a server*.
Enter its address (an IP or a host name) and the user — `root`, or a user
with sudo — and the port if it is not 22, then **Set up**. A terminal tab
opens on your computer with your own `ssh` command typed in, for example

```sh
ssh -p 22 root@203.0.113.7 'sh -s' < '/path/to/caprock-setup-….sh'
```

Press Enter there. ssh asks for the server's password (or uses your key);
Caprock never sees it and stores nothing of it. The tab shows the script's
steps as the server runs them, and the server's page opens when it has
joined. The script file on your computer is deleted once its key is used or
expires. **When it is done, password login to that server is off**, SSH
stays on for keys only, and the way in is Caprock, or SSH with a key you
add (from Caprock's terminal on the server, or your provider's console).
On Windows the command is spelled for PowerShell, with Windows' own
OpenSSH (`ssh.exe`).

**A Linux machine you already use** (a work box, not a fresh server): on the
same form choose **Only install Caprock, change nothing else**. Enter its
name from your `~/.ssh/config`, or its address; leave the user and the port
empty to use ssh's own. Press **Make the command**, then Enter in the
terminal tab. It needs no root, and does this for the user you log in as:

- puts Caprock in `~/.local/bin`, its SHA-256 checked;
- adds Caprock's hooks to `~/.claude/settings.json`;
- starts Caprock in the background, and keeps it running after you log out
  where the system lets a user do that. Where it does not, the script prints
  the one line an administrator runs;
- links it to your laptop, which can then start agents there as that user.
  Removing it from the list ends that.

If other people can log in to that machine, the script stops and installs
nothing: any of them could start agents as you. If you trust them all, tick
the box that says so and make the command again. On that computer's page
nothing is installed or brought by itself; every step waits for your click.
The script's last line says how to remove it all.

The full setup's script, as root, printing each step and stopping at the first that
fails, with its name in the provider's console log:

- creates a user `caprock` with no password and no sudo, and turns on
  lingering for it, so its services run with nobody logged in;
- turns on unattended security upgrades (`unattended-upgrades`, or
  `dnf-automatic`) and a firewall (`ufw`, or firewalld's `drop` zone) that
  admits nothing inbound but SSH when SSH stays on;
- SSH: password login off, keys only; or, without a key, SSH stopped;
- installs Git from the distribution, Node.js 20 or newer from the
  distribution or, when its own is older, NodeSource's signed repository
  (Debian family) or the distribution's `nodejs:20` module stream (Red Hat
  family),
  Claude Code with Anthropic's own installer, Codex from npm, the GitHub
  CLI from GitHub's signed package repository (Fedora's own on Fedora), the
  GitLab CLI from its release (pinned, SHA-256 checked), and a
  headless Chromium for the agents (the distribution's, or Playwright's
  headless shell on Ubuntu, whose own Chromium is a snap);
- installs Caprock at your laptop's version from its GitHub release, its
  SHA-256 checked against the one your laptop read from that release's
  `checksums.txt`, and — for a release whose Linux archives are signed —
  its minisign signature against the key the desktop app's updater uses.
  Releases from before signing are checked by the SHA-256 alone, and the
  script's header says so;
- as `caprock`: `caprock hooks install`, `caprock service install`, then
  `caprock join` with the key.

The key carries no token or credential. The agents' sign-ins are made on
the server, by the agents themselves, and stay in their files there;
whoever controls the server — you, and the provider, as any host can — can
read them.

## 1. Install Caprock on both computers

- **Windows:** the installer from the
  [releases page](https://github.com/dspv/caprock/releases), or `scoop
  install caprock`.
- **macOS:** the app, `brew install --cask dspv/tap/caprock-app`, or the
  command line only, `brew install dspv/tap/caprock`.
- **Linux:** the archive from the releases page.

Then start it on each: open the app, or run `caprock up`.

## 2. On the computer that runs agents: its checklist

**Settings → Devices → Computers → Advanced → Run agents here for another computer.** It lists what
this computer still needs, in order, each with one button, and ticks each
item by itself a few seconds after it is done:

1. **Git** (Windows and macOS). On Windows Claude Code needs it. **Install**
   opens a terminal tab with `winget install --id Git.Git -e --source
   winget` typed; press Enter, and Windows asks once for an administrator.
   On macOS it opens Apple's installer for the Command Line Tools.
2. **Agents.** A row for each agent Caprock can start — Claude Code, Codex,
   OpenCode, Gemini CLI, Cursor and the others it can install — each with a
   switch. Switch on the ones you want on this computer: Claude Code starts
   on, and so does any agent already installed. A switched-on agent shows
   its one next step:
   - **Install** types its installer into a terminal tab. Codex on Linux,
     and on a Mac without npm, is `caprock setup install codex`: no Node.js
     and no root. It downloads OpenAI's standalone Codex from its latest
     release on github.com/openai/codex — only then, on that click, on that
     computer — keeps it only when its SHA-256 is the one the release lists,
     unpacks it into `~/.local/share/caprock/codex` and links
     `~/.local/bin/codex` to it. (A distribution's Node.js needs root for
     `npm install -g`, which a server's user often lacks.) Elsewhere Codex
     installs with npm.
   - **Add to PATH**, when the installer left its folder (`~/.local/bin`,
     `C:\Users\<you>\.local\bin` on Windows) off your PATH: it types the
     command that adds that one folder to your user PATH; press Enter, and
     terminals you open afterwards find `claude`.
   - **Sign in** types `claude auth login` (or `codex login`, or the agent's
     own); the browser opens. Caprock cannot tell whether Codex is signed in
     when it keeps the sign-in in the system keyring: it shows **?**, stays
     offered, and does not hold the list up beside a ready agent.
   - **Codex from your laptop:** `codex login` finishes only in a browser on
     this computer (it waits for the page to come back to `localhost:1455`
     here). Pressed on the laptop's *Set up this computer* (under **More ·
     Sign in to Codex** while Caprock cannot tell), Codex signs in by a
     one-time code instead, `codex login --device-auth`: the laptop shows
     the code, as it shows the GitHub CLI's, with **Copy and open**, which
     opens OpenAI's sign-in page on the laptop; sign in there and enter the
     code. Sign-in by code must be on for the ChatGPT account (its security
     settings; a workspace's admin turns it on for a workspace). A Codex too
     old for it, or an account with it off, falls back to the browser
     sign-in, and the laptop says why.

   Then it reads *Signed in. Ready.* A switched-off agent is grey and not
   counted; switching changes only that setting and never uninstalls
   anything. Over SSH: `caprock setup --agent codex on`.
3. **Link to your laptop:** **Turn on** access from anywhere, then **Show
   the link**. The link is valid five minutes, for one use.
4. **Projects here** (optional). Agents can start in any folder you pick in
   New agent on your laptop, so this never counts as a step left. **Clone**
   clones a repository here; the sentence names where: the `dev` folder in
   your home folder (`C:\Users\<you>\dev` on Windows), made when missing,
   unless you set another default folder. The Clone field shows it in
   full; change it there.

Caprock never installs anything by itself: every button types the command
and you press Enter. Something you install shows as done without
restarting Caprock. When Git, the agents and the link are done it says
*Ready. Start agents from your laptop.* Until then, Home shows what is left.

## 3. On your laptop: add the computer

**Settings → Devices → Computers → Advanced → Add one with a link it shows**, paste the link and press
**Add**. Or, in a terminal: `caprock machines add '<link>'`.

The other computer now shows a card: *"MacBook wants to control this
computer"*. Press **Allow** there. Its checklist ticks *Link to your laptop*.

## 4. On your laptop: start an agent there

In Settings → Devices → Computers the computer reads *ready*, with what it has
(*online · Claude Code · Codex · 2 projects · Windows · 32 GB*: each agent
switched on there and ready, and its projects when it has any), and
**Start an agent there**: New agent opens on it. Under *Folder* are that
computer's projects and a browser of its folders, opening in its `dev`
folder; click one, or type a path. With no projects there yet it says so
and offers **Clone a repository** (paste the address; it clones into that
computer's `dev` folder and picks the new folder) and **Pick a folder**.
Then the agent and a first message, and **Start**. A tab opens with the session's
terminal; it runs on the other computer.

If something is still missing there, the laptop says which: *Home PC needs
one more step: Claude Code is not signed in there. Open Caprock on it and
finish its checklist, or run `caprock setup` there over SSH.*

In the app's sidebar, under **Computers**, each computer takes two lines:
its name, with how many agents run there in a badge, and under it *macOS ·
36 GB · 2 running* — or, greyed, *offline · seen 3d ago*. Click one for its
page: its system, memory, cores and Caprock version, bars for the memory in
use and the processor (Windows gives no load, so there it says *No
figure*), what is ready there, the agents running, and **Start an agent
there**. **All N**, beside the heading, opens **All computers**: one card
each with the same bars.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="computers-light.webp">
  <img alt="A computer's page in the app: the sidebar lists three computers on two lines each, and the MacBook Pro's page shows online, macOS, 36 GB memory, 12 cores and its Caprock version, Start an agent there, memory 78% used, processor 43%, Claude Code signed in and two agents running" src="computers.webp">
</picture>

*Example figures.*

To rename a computer on the laptop, right-click it in the sidebar →
**Rename**.

The mic in such a chat is your laptop's: the laptop listens and recognises, and
only the words go to the other computer.

### Give that session files and folders from your laptop

Drag files or folders from Finder or Explorer onto the session's terminal.
They are sent to the other computer, into the session's folder there under
`dropped/` (`dropped/report.pdf`; when a file of that name is already there,
`dropped/report-2.pdf` — nothing there is overwritten), and their paths there
are typed at the prompt, as dropping on a session on this computer types the
path here. A folder keeps its structure; links inside it are left out.

- **How much:** up to 1 GB and 10,000 files at a time.
- **While it goes:** the terminal's corner says *Sending 3 files to the
  session's folder · 42%*. The terminal keeps working meanwhile.
- **If it fails:** a yellow line in the terminal says why. *Update Caprock on
  Home PC* means that computer's Caprock is too old to take dropped files.
- **What travels:** the files you dropped, through the same end-to-end
  encrypted link the session's terminal uses, to your own computer and
  nowhere else.
- **In the chat**, drag them onto the conversation or use **Attach**, which
  takes any file there, archives included: one of a kind Caprock keeps, up to
  10 MB, is saved in Caprock's own folder on that computer; anything else goes
  into `dropped/` as above.
- **Paste** (⌘V) takes one file of up to 10 MB, kept in Caprock's own folder
  on that computer.

### Continue a session on another computer

Started on the laptop, finished on the server: right-click a Claude Code
session in the sidebar → **Continue on <name>…**, or open the account name
beside its title. A window says what goes and what stays; **Move** does it.
To bring one back, right-click it under that computer → **Continue on this
computer…**.

**What goes:**

- the conversation, with its full history: the agent remembers everything;
- the branch it is on, with the commits that computer does not have, pushed
  or not;
- what is not committed yet: changed, staged and new files, as they were.

**What stays:**

- files git ignores: `.env`, installed packages, build output. What the
  other computer's own copy lists in `.worktreeinclude` is copied from there,
  and the project's setup command runs, as for any new worktree. The agent is
  told what did not come;
- edits in files you told git to take as unchanged (`--assume-unchanged`,
  `--skip-worktree`): the window counts them;
- the original: its files, branch and conversation are left as they are. If
  Caprock started the session, it ends once the new one runs; otherwise it
  stays open and you close it.

**Where it lands:** a new worktree of the same repository there, never the
folder you have open. If that branch is already open there, or has commits of
its own, the session works on `caprock/moved-<branch>` instead and the window
says so. If the repository is not on that computer, the window offers to clone
it first.

**When it cannot:** in the middle of a turn or while subagents work, it waits
and tries again by itself. During a merge or a rebase, with changes inside a
submodule, with Git LFS files not pushed, or when the other computer lacks more
than 100 MB of commits and changes, it says so and nothing is moved. A folder without git does not move. If
anything fails on the way, the session here keeps running. A project's setup
command can make the start take minutes: close the window, it goes on by
itself. If the other computer stops answering just then, the window says to
look there first, and the session here is left alone.

**What travels** goes through the same end-to-end encrypted link as the
session's terminal, between your own two computers. What was spent before the
move stays counted where it was spent. Both computers need a Caprock that can
do this; the window says which one to update.

## Over SSH (a VPS, a Mac mini with no screen)

Everything above has a terminal form. On the computer that runs agents:

```bash
caprock up                 # or: caprock service install, to keep it running after you log out
caprock setup              # the same checklist: [ok] or [  ], and the command for each missing step
caprock setup --link       # then: access from anywhere on, a one-time link, and Allow by name
caprock setup --agent codex on   # switch an agent on (or off) in the checklist
```

Or link it with one key instead of the link and Allow. On your laptop,
`caprock machines key` prints a key (one use, 15 minutes) and the command
for the other computer; there:

```bash
caprock join cj1-…         # access from anywhere on, your laptop allowed; it says what it did
```

`caprock join` with no key reads it from standard input, so the key stays
out of your shell history.

The key can carry what the new computer needs, as the ticks do:

```bash
caprock machines key --tool git,node,gh,python --sign-ins --repo https://github.com/you/app
caprock machines key --accept-bypass   # you accept Claude Code's bypass warning there
```

`caprock join` then waits and prints each step as your laptop runs it.
`caprock setup install node` (or `gh`) is the per-user install on Windows
by itself; `caprock setup install codex` installs Codex for you alone on
Linux or macOS, with no Node.js and no root.

`caprock setup` prints each item with what to do and `run: <command>` for
the ones a command fixes; run it, then `caprock setup` again. `caprock
setup --link` ends by printing the link for your laptop (paste it in
Settings → Devices → Computers, or `caprock machines add '<link>'` there) and waits
to ask *"MacBook" wants to control this computer. Allow? [y/N]*. Later,
`caprock machines pending` lists who waits and `caprock machines allow
<name>` allows one.

**Linux:** keep it running with nobody logged in — `caprock service install`,
and once `loginctl enable-linger $USER` (as root or with polkit), or Caprock
stops when your SSH session ends. `caprock setup` reminds you when lingering
is off. Install Git with the package manager (`sudo apt install git`,
`sudo dnf install git`, `sudo pacman -S git`). A project over SSH:
**Clone a repository** in New agent on the laptop, or `git clone` it there
and pick its folder.

## What to check

Tick each one, and note anything that is not true.

- [ ] **One key.** **Add with a key** on the laptop, then `caprock join
  <key>` (or **Join with a key**) on the new computer: it joins within a
  minute with no Allow pressed, the laptop opens its page, and the same key
  a second time is refused.
- [ ] **The checklist.** On a fresh computer every missing step is named,
  each with a button (or, on Linux and over SSH, the command), and it ticks
  without a restart once done.
- [ ] **Ready on the laptop.** The computer reads *ready* with its chips,
  and **Start an agent there** opens New agent on it.
- [ ] **Folders come from that computer.** The list shows its projects with
  their full paths (backslashes on Windows), Browse opens its `dev` folder,
  and a path that is not there says *not there*.
- [ ] **A fresh computer.** With no projects it says *No projects on <name>
  yet.*; **Clone a repository** shows where it lands, shows progress, and
  picks the new folder when done.
- [ ] **Typing.** Type into the terminal on the laptop; the agent answers.
  Note roughly how the delay feels (instant, noticeable, annoying).
- [ ] **One list.** The session is in the laptop's sidebar under that
  computer, tagged with its name, and on Home under *On other computers*.
- [ ] **Needs you.** Ask the agent to do something that needs permission (in
  the default mode: "create a file hello.txt"). On the laptop, within a few
  seconds the session moves to the top with an amber dot, and the desktop
  app notifies you, ending *· on <name>*. On macOS and Linux the
  notification carries **Approve** and **Deny**; on Windows a click opens
  the session, whose prompt card answers it.
- [ ] **Cost across computers.** **Cost → All computers** adds a row for
  each computer and *Total (2 of 2)*.
- [ ] **It goes away and comes back.** Quit Caprock there: within a minute
  the laptop shows it *offline* with why, and never $0 for its cost. Start
  it again: it comes back by itself.
- [ ] **Remove.** On the computer that runs agents, Settings → Devices → Computers →
  **Disconnect** the laptop (or `caprock machines revoke <name>`). The
  laptop says *removed there* at once.

## How to report

- **In the app:** **Send feedback**, near the bottom of the sidebar. Say
  which step, what you expected and what happened, attach a screenshot, and
  leave your email or Telegram if you want an answer. **Send to Dima** takes
  it to Caprock support at caprock.dev and nowhere else; the note above the
  button says what is sent.
- **On GitHub:** an issue at
  [github.com/dspv/caprock/issues](https://github.com/dspv/caprock/issues),
  if you prefer it public.

Include, for both computers: the operating system, `caprock version`, and
whether each one is the app or the command line. On the computer that runs
agents, `caprock setup` says how it stands; on the laptop, `caprock
machines` says how each computer stands.

## The relay: how long a key takes, and running your own

Everything between the two computers goes through a relay — by default
`wss://relay.caprock.dev`, a Cloudflare Worker, or one you run. The relay is
the other computer's choice: the laptop dials the relay named in the link it
pasted.

What it costs, measured: on 2026-11-06, with both ends on one Mac in Israel
(Cloudflare served it from Tel Aviv), a keystroke's echo through
`relay.caprock.dev` took 132 ms at the median and 213 ms at p95, against
1.5 ms through a relay on the same machine ([.ai/21-app.md § The hosted
relay, both ends on one Mac](../.ai/21-app.md)). The time is the trip to the
relay and back, twice per keystroke, not Caprock's own work. Two computers
on one home network reach the hosted relay the same way, so they pay about
the same. From another country, or another Cloudflare location, nobody has
measured it yet.

**Run your own when** your computers are usually on one network or one
private network (Tailscale, a VPN) and the delay in a remote terminal
bothers you, or when you want nothing of yours, not even ciphertext and
timing, to pass through a server Caprock runs. It is not worth it for
reading sessions, answering prompts and the cost view, which send little.
Nobody has measured a self-hosted relay between two real computers yet, so
there is no figure for what you would gain; measure it with the steps under
*Measuring a link*, below.

1. **Start it** on a machine both computers reach — the other computer itself
   is fine:

   ```bash
   caprock remote relay --addr 127.0.0.1:8787
   ```

   It listens without TLS on that address. On a private network only (your
   LAN, Tailscale) you can listen on that network's address instead:
   `--addr 100.x.y.z:8787` (the other computer's Tailscale address), and use
   `ws://100.x.y.z:8787` below. Anywhere else, put it behind TLS — Caddy
   (`your.relay.example { reverse_proxy 127.0.0.1:8787 }`) or a load balancer
   — and use `wss://your.relay.example`. Keep it running with your service
   manager, as Caprock's own service is.
2. **Point the computer that runs agents at it:** `caprock remote on --relay
   wss://your.relay.example` (over SSH is fine). Phones already paired with
   the other computer through the old relay need pairing again.
3. **Show a new link there** (`caprock pair --computer`, or *Show the link*)
   and on the laptop **Disconnect** the other computer, then **Add** the new
   link and allow the laptop there again: the relay travels in the link, and
   the laptop keeps using the one it was paired with until then.
4. Check: `caprock machines` on the laptop names the relay host for that
   computer, and the Computers panel says *through <your relay>*.

The relay sees the same as the hosted one: which machines talk, their IP
addresses, when and how much — never what (end-to-end encrypted, Noise NK).
It stores nothing.

## Measuring a link, and what moving work frees (for the owner)

Three open questions need two real computers; nothing below may be quoted
until it has been run ([.ai/12-risks.md](../.ai/12-risks.md) OQ-17 to OQ-20).
Use throwaway copies where it says so, never your working Caprock's data.

**OQ-17 / OQ-18 — the link between two computers.** `bench/peer.mjs` puts
both of its throwaway daemons on one computer, so it measures the trip to a
relay and back from where that computer is — the relay's share of a link,
not a link between two machines. Run it on the laptop once per relay:

```bash
go build -o /tmp/peer/caprock ./cmd/caprock && go build -o /tmp/peer/claude ./testdata/fakeclaude
node bench/peer.mjs --bin /tmp/peer/caprock --claude /tmp/peer/claude --relay wss://relay.caprock.dev --out hosted.json
node bench/peer.mjs --bin /tmp/peer/caprock --claude /tmp/peer/claude --relay wss://your.relay.example --out own.json
```

For the two computers themselves nothing is automated yet: in a session on
the other computer, typed into from the laptop, note how the delay feels
(instant, noticeable, annoying) on each relay. Send both files with the
date and where you were.

**OQ-19 — what running a task on the other computer frees on this one.**
Pick one real task you would give an agent (the same prompt, the same
repository at the same commit on both computers). On the laptop:

```bash
URL=$(caprock url)  # the configured port: 22776, or 4173 on an older install
# Here: start the task on This Mac, then sample every 10 s until it ends.
while sleep 10; do curl -s "$URL/v1/resources"; echo; done > oq19-here.jsonl
# Elsewhere: start the same task on the other computer (New agent → Machine),
# then sample the laptop again until it ends.
while sleep 10; do curl -s "$URL/v1/resources"; echo; done > oq19-there.jsonl
```

Stop each loop with Ctrl+C when the task ends. Each line holds the laptop's
one-minute load, available memory and every session's CPU and memory
(`machine`, `sessions`). Send both files, the task, and both computers'
model, cores and memory.

**OQ-20 — is the other computer quicker at the work?** On each computer, in a
clean clone of this repository at the same commit, three times each:

```bash
time go test ./...
time (cd ui && npm ci && npm run build)
```

Send the six `real` times per computer with its model, cores, memory and OS,
and the date. Until these come back, no page says the other computer is
faster, frees anything, or that a link is instant.

## What it does not do yet

- Continue on another computer moves Claude Code sessions only, one at a
  time, and only in a git repository.
- New copies (worktrees), GitHub issues and attempts from the laptop's sheet:
  set those up on the other computer.
- A phone paired with the laptop does not see or answer the other computer's
  sessions: access is never passed on. Pair the phone with the other computer
  itself.
- Windows notifications carry no buttons (the system's plugin reports none):
  a click opens the session, whose prompt card answers it.
- 2nd Brain across computers: unlinking two memories on one computer (an
  undone *supersedes*) is not carried to the others; deleting or editing a
  memory is.
- After `caprock remote reset` on the laptop (new keys), every computer it
  reached refuses it, because its access there is bound to the old key: add
  each again with a new link.
