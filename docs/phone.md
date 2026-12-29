# Open it on your phone

Work with your agents from a phone or another computer.

Caprock answers only the machine it runs on. A phone reaches it **from
anywhere**, through an encrypted relay — on the home Wi-Fi and on mobile data
alike, with nothing to install on the phone.

This is for your own devices. To show one session to somebody else, see
[Share a session live](share-live.md).

### From anywhere, through an encrypted relay

For a phone on mobile data, a laptop at home, a Mac mini in a cupboard
running agents:

1. In the Caprock app on the computer: **Settings → Devices → Use on your phone**.
   Leave **It can control sessions** ticked under **Connect a phone** (the
   default) for a phone that should work on sessions; untick it for one that
   should only look.
2. Press **Connect a phone**. That press is what turns access from anywhere on,
   and it stays on until you turn it off. Over SSH, `caprock remote on` then
   `caprock pair` (which draws the QR in the terminal) do the same, for a
   phone that only looks.
3. Point the phone's camera at the code and open the link. The phone pairs
   and says it is ready: connected, and whether it can type. The first line
   of the panel on the computer turns to the phone's name and what it can do.
4. Optional: install the app. An iPhone keeps a home-screen app's storage
   apart from Safari's, so paste the link there once: *Copy link* under
   *How it works* while the code is up, then *+ Add a machine* on the phone.

A phone paired on a home-network address before this was the one way works
on that Wi-Fi only. Its row in Settings says *Works on your home Wi-Fi only*
with **Reconnect**, which pairs it once more through the relay, and the phone
itself says the same while it is on that link.

The phone can hold several machines and switch between them from the strip
along its top. It stays on across restarts until you turn it off.

How it works, and what it means for your data: your computer opens a
connection out to a relay (`wss://relay.caprock.dev`, or one of your own),
the phone connects to the same relay, and the relay passes bytes between them.
Those bytes are encrypted end to end with a key the phone read from the QR
code (Noise NK, X25519, AES-GCM), so the relay cannot read a session, a token
or a command, and cannot alter them without the phone hanging up. What the
relay does see is which machine a phone connects to, when, from which IP
address, and how many bytes pass; it stores nothing. The same pairing, device
tokens, viewer and controller roles apply as on the LAN, below.

To run your own relay, put `caprock remote relay --addr 127.0.0.1:8787`
behind TLS and point the machine at it: `caprock remote on --relay
wss://your.relay`. The phone's page can be yours too: build it with
`cd ui && npx vite build --mode remote`, serve `ui/dist-remote/` over https,
and add `--app https://your.page`. `relay/` holds the hosted relay, a
Cloudflare Worker, and `relay/m/` the hosted page at m.caprock.dev; either
deploys to your own Cloudflare account with `npx wrangler deploy --env
selfhost`. [`relay/README.md`](../relay/README.md) has the steps and the
protocol.

### All your computers on one phone

Linked your computers with each other ([machines.md](machines.md#your-own-computers-all-linked-with-each-other))?
Your phone can reach every one of them with nothing more to scan. On the
computer your phone is connected to, open **Settings → Devices → Use on your
phone** and press **Reach all my computers** beside the phone. It is off until
you press it, and only a phone that can control sessions has it.

- The phone then lists all your computers under **New agent** and where it
  switches computers, and starts an agent on any of them. It connects to each
  directly, so one keeps working while the others sleep.
- A computer that is off stays in the list, grey, and says why.
- A computer you link later appears on the phone by itself.
- **Only this computer**, **Take control away** or **Remove** beside the phone
  ends it on the others too. One that was off is named: remove the phone there.
- **Forget** a computer on the phone, and it does not come back until you
  connect to it again.

### From another of your computers

One Caprock can work on another's sessions — a MacBook on the agents running
on a Mac mini — through the same encrypted relay, chosen by the computer
being reached. From a terminal on each:

1. On the computer to be reached (over SSH is fine): `caprock pair
   --computer`. It turns access from anywhere on if it is off and prints a
   link, valid five minutes, once.
2. On the other computer: `caprock machines add '<that link>'`.
3. Back on the first, allow it by name: answer the question in the terminal
   that printed the link, press **Allow** on the card its screen shows, or
   run `caprock machines allow <name>`. Until then it reaches nothing.

In the app it is the same, with fewer commands: **Settings → Devices → Computers**
takes the pasted link and lists the steps for the other computer; with no
computer linked yet, the sidebar's **+ Add a machine** opens it. Once a
computer is allowed, the sidebar lists the sessions running on it, tagged by
its name, and opens one — its conversation and its terminal — through this
Caprock. **New agent** starts one there too: pick the computer, a folder on
it, the agent and a first message; it runs there and opens here
([machines.md](machines.md)).

An allowed computer can start, type into and stop sessions there, open shells
and run tasks — never that computer's settings, pairing, updates or the
doctor's stop, and only the sessions that computer's Caprock started. Pairing
is one way: reaching back is a second pairing. `caprock machines` lists both
directions; `caprock machines revoke <name>` on the reached computer, or
**Remove** in its Settings, ends it at once, open terminals included;
`caprock machines forget <name>` on the other drops it from both. On Linux, a
computer that should stay reachable with nobody logged in needs `loginctl
enable-linger <user>` once; `caprock service install` and `caprock pair
--computer` say so when it is off.

### Without internet: on the same network (advanced)

The app no longer offers this — a link that works on one Wi-Fi only left a
phone dead on mobile data with nothing saying why. It is still there from a
terminal, for a machine with no way out to the internet:

1. `caprock up --lan` listens on this machine's private Wi-Fi address too
   (and its Tailscale one, when Tailscale is up). With access from anywhere
   off, `caprock pair` then draws a QR for that address, with the six digits
   to type on a phone without a camera.
2. The phone, on the same Wi-Fi (or on Tailscale, which also works from
   mobile data), opens the address and pairs. It appears in Settings under
   *Your devices*, with a *Remove* button; while that
   listener is on, Settings shows it with a *Turn off*.

The QR code is drawn locally; nothing is sent anywhere to make it.

**Put it on the home screen.** On an iPhone, Share → *Add to Home Screen*; on
Android, Chrome's menu → *Add to Home screen*. It opens full-screen with the
Caprock icon, in your light or dark theme, clear of the notch. An iPhone keeps
a home-screen app's storage apart from Safari's, so the first time you open it
from there it asks to pair again: press *Connect a phone* on the computer and type
the six digits (scanning would open Safari, not the app). The machine lists it
as a second device, "iPhone · home screen".

Over a plain `http://` address — your Wi-Fi or a Tailscale `100.x` address —
the browser treats the page as not secure, which costs three things and
nothing you need to work:

- **No offline copy.** Caprock registers no service worker, on purpose: every
  figure is live and must never come from a cache. Without the computer, the
  app shows nothing rather than something stale.
- **Android adds a shortcut, not an installed app.** Chrome installs a web app
  only over HTTPS; *Add to Home screen* still works and opens Caprock.
- **No push notifications.** Web Push needs HTTPS (and, on an iPhone, the
  home-screen app). Alerts that a session needs you go through your own
  Telegram bot instead (Settings → Apps & alerts → *Telegram*, ADR-036).

That is the whole setup — no account, no tunnel, nothing on anybody's server.
The other device is talking to your machine.

A few things worth knowing about the network listener, because it is the one
place Caprock stops being loopback-only:

- **Nothing gets in without pairing.** Every request from the network is
  refused until a device has traded a code for a token. Devices are listed in
  settings and can be removed one by one, which takes effect on the next
  request.
- **A paired device reads, unless you let it control sessions.** It sees
  sessions, costs, answers, changes and the task board. *It can control
  sessions*, ticked under *Connect a phone* (the default), or *Allow control*
  beside a device afterwards, lets that phone also start a session in
  any folder under your home directory with any agent the phone lists —
  each coding agent Caprock knows that is installed on the computer, not a
  custom one — in
  any permission mode (Bypass asks once first, and the computer's one-time
  bypass consent has to have been given at the computer), type into it (a big input
  field plus Esc, Tab, arrows, Enter and Ctrl+C buttons; `/` and `@` pick a
  command or a file, and a message sent while the agent works waits in a queue
  the computer holds and goes in when the turn ends), answer approvals and
  stop it. *Start work* on Home also lets it clone a repository, make a new
  project or a worktree, and start an agent there, opening on the session's
  chat. It can start a plain chat in one tap, with no folder to pick, and
  archive or delete chats. That is as much power as a shell in your home directory, so grant it
  only to your own phone. *Take control away* undoes it at once, including in a
  terminal already open on the phone. Changing settings or pairing, custom
  commands and folders outside home stay on the machine Caprock runs on — the
  daemon refuses them from anywhere else.
- **It is off again next time.** Not a stored setting: a laptop opened
  somewhere you do not trust should not be carrying a decision you made at
  home. What survives a restart is the list of devices, so you do not walk back
  to the tablet.
- **Its own addresses, not all of them.** The extra listeners bind the
  machine's private Wi-Fi address and, when it is up, its Tailscale one —
  never every interface — so a VPN or a container bridge coming up later does
  not quietly widen it.
- **A LAN address is same-network only, and the screen says so.** A tablet on
  mobile data, or on a network that separates its clients from each other, will
  never reach it — no setting here changes that, because the packets do not
  arrive. For anywhere else, install [Tailscale](https://tailscale.com/kb/1017/install)
  on both devices: Caprock then shows its address instead, and it works from
  mobile data. The traffic goes directly between your own machines, with
  nothing of ours in between. Tailscale's 100.x address is used only when it is
  on Tailscale's own interface: the same range is carrier-grade NAT, and on
  your Wi-Fi it would be shared with strangers.

### Hear about it on your phone — and answer from Telegram

Settings → Apps & alerts → *Telegram* sends a message from a bot you own when a session is
**waiting for approval** (at once) or **has finished** (after a minute with
nothing new) — every session on the machine, from any terminal, each kind with
its own switch. Free. Make a bot with `@BotFather`, paste its token (Caprock
checks it with Telegram), and send the bot the six-digit code Settings shows:
that pairs your chat, and the bot ignores every other.

Every message opens with whose it is — *🟠 Claude Code · caprock · Fix the
cache test* — then what happened (*✅ Finished*, *⏳ Needs approval*), the
folder and branch, and for a dialog the command or file it asks about; for a
finished run, how long it worked since your last prompt, what it cost, its tool
calls, the files it changed and the first line of its reply. Under it: *Mute
this session*, and *Open on phone* when phone access is on.

**Talk back.** Reply to a session's message and Caprock types it
in and presses Enter; the answer comes back in the chat as soon as the turn
ends. *Approve* and *Deny* answer a question the way the app's card does.
`/sessions` lists what is running, `/new caprock fix the flaky test` starts
Claude Code in a project (Bypass asks first), `/stop 2` stops one. Only
sessions Caprock started are typed into; one in your own terminal is watched.
Off until you switch it on. Free, like the alerts.

It goes from your machine straight to Telegram, which can read it; nothing
passes a server of ours, and nothing on your computer listens for Telegram — it
works on mobile data too. Code and tool output are not sent unless you switch
code on. Setup, commands, what is sent and troubleshooting:
[telegram.md](telegram.md). Today alerts cover Claude Code; Codex and
OpenCode do not report an approval or a finished turn that Caprock can read.
