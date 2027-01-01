# Using the Caprock desktop app

The app is where you run your coding agents: a terminal for every project,
the sessions that are waiting on you, and the cost and plan limits Caprock
already measures, in one window. It talks to the same local daemon as the
browser dashboard and the phone, so a session started in one is live in the
others. Installing it: [install-app.md](install-app.md).

![The app: today's spend, the plan windows and the projects with their sessions on the left; on the right a Claude Code session with a shell split below it](shot-app.png)

*Demo projects and sessions, made up for this picture.*

<details>
<summary>Light theme</summary>

![The same window in the light theme](shot-app-light.png)

</details>

## The window

- **Sidebar.** *New agent* (⇧⌘N), the accent-outlined button at the top, starts an
  agent in the project in front; *Quick chat* (⌥⌘N) and *Add project* (⌘O)
  sit under it. Under
  them, *Today*: what every agent has spent today, how many agents are
  running (the dot is green while one is working) and how many wait on
  you, then your Claude plan's 5-hour and weekly windows — the share used
  and when each resets. Click the spend for Cost, a window for the plan
  limits, *Running* for Home, *Waiting* for the session that has waited
  longest. On API billing there are no windows, so there are no bars. Then,
  only while something waits, *Waiting on you*: sessions blocked on a
  permission prompt, then sessions whose turn has ended, oldest first. A
  turn that ended more than 12 hours ago folds under *Older* and is left out
  of the count, the badge and ⌘J; when only such turns are left, the block
  is not shown at all (they stay on the Dashboard). Then the projects, one line each: the
  name, a green dot with how many sessions and shells run in it, and how
  many wait on you. Under each project is every agent session in it —
  working, waiting or idle — one 38-pixel row each, and nothing hides
  behind a *+N more* line. Shells and open files have no rows (they are
  in the tab strip), an ended session drops off, and a row you hide is
  gone until you show it again from *More…*. A row reads the session's
  title (the agent is in its tooltip; a branch shows only when it is not
  the project's own). Click another project to make it
  current: its last tab comes to the front, or its own page when it has
  none. The one selected row in the sidebar — tinted, with a solid edge
  at its left and a bold title — is the tab you are looking at; the
  current project's name is bold; a session row with a tab shows that
  tab's key (⌘1, ⌘2 …), and a click on a project opens its page. Muted, come the sessions Caprock started
  in the project that still run with no tab; click one to open it as a tab.
  Sessions started in another terminal come last. Each row shows its
  state as a small sign at its right, so the title keeps its room: a
  spinning green ring *working*, an amber *!* when it needs you, a blue
  check *done*, a grey point *idle*, a red × *failed*. Point at the sign
  for the word. In the *Tabs* list a row does not draw
  its project's name — hover it to see it. The *Today* card above the list
  folds to one line with its chevron; right-click it to hide it, and turn
  it back on in Settings → Look & input → Appearance (while it is hidden, the list's
  heading counts what waits on you).
  **Rows keep their places**: in the order the
  sessions started, so picking a row, opening it as a tab, bringing it to
  the front or a change of state never moves it, and
  a new one appears at the end. Drag a row onto another to put it there,
  or focus it and press ⌥⇧↑ / ⌥⇧↓ (Ctrl+Shift off macOS); that order is
  kept, also after a restart. An ended session is
  on the project's page (*Recent*) and in ⌘K. Pinned projects come first,
  then the rest by name, and clicking a project never moves it. Hover a project for *New agent* (its tooltip says it starts an agent in that project's folder) and *New terminal*. Sessions in a
  folder that is not a repository sit under *Outside projects*, and so does a
  quick chat.
- **Projects or Tabs.** A switch beside the sidebar's heading says both
  ways in words. **Projects** lists the sessions under their projects,
  each row with its tab's key (⌘1, ⌘2 …), so the numbers do not run in
  order down the tree. **Tabs** is one list headed *Sessions* of the
  sessions open in tabs, in the tabs' order, each with its tab's key and
  its project's short name in the project's colour; sessions running with
  no tab come after them under a quiet *Running, no tab* line, without a
  key. That line keeps the sessions you started yourself, with a title,
  active in the last day; the rest — sessions in a temporary folder, ones
  another tool started with a long scripted brief, untitled ones, ones idle
  for a day — fold into one row at the bottom, *Background · N*, which
  opens on a click and stays as you left it. Runs a script started — a
  `codex exec` or `claude -p` run, one per language from a translation
  script, say — are one row per project while they run, *7 background
  runs · caprock-web*, with a spinner while any works; a click shows them.
  Each leaves the list as it finishes; History and search keep it. The
  Projects list folds them the same way under their project. Dragging a row there (or ⌥⇧↑ ↓
  on it) moves its tab in the strip. The same choice is in Settings →
  Appearance → *Sidebar*; the app remembers it. If you used Caprock before
  and never chose, you keep Projects; a first visit starts on Tabs.
- **Recently closed.** The last five tabs you closed, newest first, each
  with how long ago (*2 min*, *1 h*): in the Tabs list above *Running, no
  tab*, in the Projects list after the projects. Click one to bring the
  conversation back in a tab — its own tab again while the agent still
  runs, or continued where it stopped once it ended. **⇧⌘T** reopens the
  newest, as in a browser (Ctrl+Alt+Shift+T on Windows and Linux).
  Each is named as its tab was, or by its project and the time when it had
  no title yet (*caprock · 15:42*). Only tabs you closed (or whose agent
  ended while it had a tab) and rows you put away are listed — never a
  session a timer, script or another tool ran on its own. *Show all closed
  tabs* opens the page with every kept one, where a click reopens it too.
  Shells are not listed: closing a shell's tab ends it. The list is kept across restarts. A session that
  **ended unexpectedly** is listed too, with *ended unexpectedly*, its
  project and the time; clicking it resumes the conversation.
- **When an agent ends.** Type `/exit` and the agent's tab becomes a shell
  in the same folder. If the agent ended without you asking — killed by a
  signal, say when another app quit, or crashed with an error code — the
  shell keeps the session's name and says so on one line at its top: *ops
  ended unexpectedly at 19:58 (killed by a signal)*. **Resume** continues
  the same conversation in that tab; **×** hides the line and leaves the
  shell.
- **Closing things: ×.** Hover a tab under the project — or look at the
  one in front, where it always shows — for its **×**: it closes the tab
  exactly as ⌘W and the tab strip's × do. An agent Caprock started that is
  idle ends with its tab, without a question, and Caprock says so: the
  conversation is saved, and you reopen it from History or the sidebar.
  One that is still working or waiting on you gets one sentence and two
  equal buttons, each with a line under it saying what it does: **Keep it
  running** (in focus, so ⌘W then Enter) closes only the tab and leaves it
  working in the background — it moves to the muted rows, under *Running,
  no tab* in the Tabs list — and **Stop it** ends it and closes the tab;
  Escape cancels. Each button shows its key: Return (Enter on Windows and
  Linux) keeps it running, ⌘⌫ (Ctrl+Backspace on Windows and Linux) stops
  it, and Esc, shown beside the ×, cancels. Either way the conversation is saved and can be
  continued. Settings → Agents → *Closing a tab* can make it always keep the agent
  running or always end it, or, with **Always ask before closing an
  agent's tab**, ask the same question about an idle agent too. An agent you started in your own terminal is never ended from
  Caprock: its tab just closes. A shell closes for real, as in any
  terminal app: an idle one ends with its tab; one running a program asks
  first — *Shell 1 is running claude. Close and stop it?* — with **Stop and
  close**, **Keep running, close tab** and **Cancel**. A project's **×**
  (*Close project*) closes all its tabs and its shells, tab or no tab — an
  idle shell at once; when any runs a program, one question lists them
  (*alpha: Shell 1 is running claude, Shell 2 is running npm. Stop them and
  close?*) with **Stop and close**, **Keep them running, close tabs** and
  **Cancel** — and hides it (*More…* shows it again). If an agent still runs or
  waits in it, or a shell you kept running, only its tabs close and it
  stays, with its green dot, since hiding it would lose live work. Its
  agents are never stopped. To stop an agent or a shell Caprock started, hover
  its muted row (no tab) for **■**, or right-click its tab for *Stop the
  session…* / *Stop the shell…*; either asks first, as the cockpit does.
  A session started in another terminal has no stop — Caprock never
  signals a process it did not start. Right-click a tab for *Close tab*
  and, when there is one, *Stop…*. Delete and Backspace close nothing.
- **Naming a session.** Double-click an agent's tab in the tab strip, or
  its row in the sidebar, or right-click the row for *Rename…*: the name
  becomes a field. Enter or clicking away saves it, Esc keeps the old one,
  and an emptied field gives the session back the name Caprock made for
  it. The new name shows at once in the tab, the sidebar, ⌘K and Home, in
  this window and every other one, and it stays after a restart; a
  session's own title from the agent never overwrites it. Until you name
  one, a session is called by the agent's own title, or else by a few
  words of your first message — *Fix the login bug* for "can you please
  fix the login bug in auth.go". Shells are numbered, not named.
- **A project's menu.** Click the ⋯ on its row (it shows on hover), right-click the row, or press Shift+F10
  on it: *Hide from the sidebar* (or *Show in the sidebar again*), *Close
  its tabs* — every tab and split of that project; the sessions and shells
  in them keep running — *Open in* each editor found, and *Remove from
  Caprock…*, which asks first and takes the project off the list without
  touching its folder, its files or its sessions; *Add project* lists it
  again. ↑ ↓ move through the menu, Esc closes it.
- **Keeping the list short.** With more than eight projects, the ones with
  nothing running, no tab open and no pin leave the list; with eight or
  fewer, every project shows. A project you close with its × or hide from
  its menu, and a session row you hide, leave it too. One quiet *More…*
  row at the end of the list opens all of them: click another project to
  open it, a hidden project or session to show it again. A project shows
  in the list again while something runs or waits in it, or while it is
  the one in front, hidden or not.
- **Dashboard.** At the bottom of the sidebar, *Dashboard* (⌘D, or ⌘0) opens Home,
  Cost, Lifetime and the other screens in a *Dashboard* tab pinned at the
  left of the tab strip; your terminals stay in the strip beside it, one click
  away, and the tab brings back the screen you left it on until you close it —
  scrolled where you left it, with the rows you opened still open. Each
  dashboard screen keeps its own place too, so Home → Cost → Home lands
  where Home was. ⌘D (or ⌘0) again, with the dashboard in front, goes to
  Home at its top; on Home's top it goes back to your terminals.
  The Dashboard tab is its icon and its key, ⌘0 (⌘, while it shows
  Settings); its × shows while it is in front.
  On the Dashboard's *Today*, each figure has a faint line of your last 14
  days under it and one word: *usual*, *above usual +38%*, *below usual
  −20%*, or *not enough history* in your first days. It compares with your
  own median by the same time of day; hover it for the figures behind it.
  Under *Dashboard*, one row in two halves: **Pipeline ⌘P** and the theme,
  named too, with ⌥⌘P, which opens the theme picker from anywhere. A key
  shows where it fits beside the name and is in the tooltip either way. On
  Windows and Linux each takes a row: *Pipeline Ctrl+Shift+P*, the theme
  Ctrl+Alt+Shift+P.
  A click on *Pipeline* opens the Pipeline, a page of the Dashboard; from
  it, a click goes back to where you were. The button
  is in the accent while the Pipeline is in front.
  **Caprock Mail** is an app of its own, no longer in this sidebar, its
  tabs or its keys: **Settings → Apps & alerts → Caprock Mail → Open Caprock Mail** opens it
  with nothing of Caprock around it — on a Mac with the Caprock Mail preview
  app (`app/mail-mac`) in Applications, that app; otherwise a second Caprock
  window titled *Caprock Mail*, brought to the front when it is already
  open; in a browser, a browser window of its own. Your accounts and mail
  are the same as before. With no mail
  account yet it opens straight on a sample inbox — two made-up accounts on a
  server inside Caprock, nothing real read or sent — with a line on top and
  *Add account*: Google, Microsoft, iCloud, Other, or import from Apple Mail
  or Thunderbird. Adding your account leaves the sample; *Exit sample* goes
  to the ways to start.
  **Import everything** lists the mail accounts Caprock can read on the
  computer — Thunderbird, and Apple Mail (including the Google, iCloud and
  Exchange accounts in System Settings › Internet Accounts) when macOS lets
  Caprock read it — each address once, under the app it came from and when
  that profile was last used. macOS keeps Apple Mail's account list behind
  Full Disk Access and never asks for it, so until you allow it the screen
  says *Caprock can't read Apple Mail's account list*: *Open Full Disk
  Access* opens that list in System Settings and shows Caprock's program in
  Finder — turn on **caprock** (or drag the file in), come back, and the
  accounts appear. *Add iCloud with an app password instead* skips that. Accounts from a profile unused for 90 days
  start unticked. Tick the ones to bring over and press *Import*: accounts whose password Thunderbird
  saved connect by themselves, then Caprock asks for each other account's
  one sign-in in turn — *Sign in with Google* or *Microsoft* in your browser,
  an app-specific password for iCloud (three steps on screen: sign in at
  account.apple.com, Sign-In and Security → App-Specific Passwords → +,
  name it Caprock, paste the code), or the
  account's password. A list below shows each account connected, waiting or
  failed with the reason and *Retry*; *Skip for now* moves on and *Come
  back* returns to it. Outlook for Mac's accounts are not read — add them with
  *Sign in with Microsoft*.
  **Junk stays out of the Inbox**, as in other mail apps, even when your
  provider leaves it there. Caprock's own filter runs on your computer — no
  AI, nothing sent anywhere, on from the start: it reads what your mail
  server wrote into each message (whether the sender's domain vouches for
  it, the server's own spam verdict), checks for a brand name on an
  unrelated address, replies going to a free mail address and links hidden
  behind shorteners, and learns from your Spam folder and from every
  *Spam* (`!`) and *Not spam* (`n`) you press. Mail from anyone you have
  written to, or said *Not spam* for, is never junk. What it hides waits
  under *Caprock thinks these are junk* in Spam (`g !`), with the reason in
  the message; nothing moves on the server until you press Spam yourself.
  **AI sorting.** With AI turned on in Mail's settings (or *Turn on* on the
  line above the inbox), Mail sorts your newest 200 inbox conversations, and
  then new mail as it arrives, into Important, Updates, Newsletters and Spam,
  each with a one-line summary in place of the snippet; *Reply* marks one that
  waits on your answer. Keys `1`–`5` pick All (everything but spam),
  Important, Updates, Newsletters and Spam. Spam is one list and one count
  whoever found it: the junk filter's catch first, then the AI's, each with a
  single *Spam* label, and the message says why. Mail the junk filter caught
  is never sent to the AI. Nothing is moved on the server: `!` sends a
  conversation to your Junk folder, `n` says it is not spam — for the filter
  and the AI at once, and for that sender from then on. Sorting sends the sender, subject and the
  start of each conversation to the AI provider you chose in Settings › AI —
  the line under the inbox and every summary name it, with *change* to pick
  another — and nowhere else. Settings › AI also sets the language summaries
  are written in.
  The arrow beside *Send feedback* folds that bottom block to one row of
  icons and back; the app remembers which way you left it. Folded, on a
  Mac each icon has its key drawn small above it; on Windows and Linux,
  where the keys are longer, an icon's key shows when you point at it.
  The sliders beside it open Settings (⌘,) in the same tab: a large *Find a
  setting* field (⌘F; Ctrl+Shift+F on Windows and Linux) that finds any
  setting by the word you would use — *sleep*, *theme*, *Telegram* — and six
  cards: **Agents** (how agents start, sign-ins, limits, projects),
  **Devices** (your phone, computers, servers, keep awake), **Apps &
  alerts** (Telegram, GitHub, Omi, Mail, Talks, Teams), **2nd Brain**,
  **Look & input** (theme, terminal, shortcuts, voice) and **Updates &
  privacy**. Under them, five shortcuts to the settings people change most,
  and *All settings A–Z*, every setting on one page. On a card, the × or Esc
  goes back to the cards; on the cards, it closes Settings as the tab's × does. *Send
  feedback*, the row above *Dashboard*, or ⇧⌘F from anywhere, opens one box:
  type what's wrong, drop or paste (⌘V) up to four screenshots anywhere on it,
  and press *Send* (⌘↩). The first line is the issue's title. *Details*
  holds the rest — Bug, Idea or Question, the diagnostics it adds, *Choose
  image…* and, on macOS and Windows, *Capture window* for a picture of the
  app itself (not your screen; no permission is asked). Esc closes it and
  keeps what you typed. *Send* opens a prefilled GitHub issue in your
  browser, which you read and submit yourself, and puts the first screenshot
  on your clipboard: press ⌘V in the issue, then *Copy next* for the rest.
  Nothing is uploaded by Caprock — GitHub takes what you paste.
- **Dialogs.** Every dialog — Quick chat, New agent, Add project, the
  palette, Share and the rest — closes with the × in its corner, a click
  outside it, or Esc. In the app,
  Home keeps its figures — today, plan limits, the pulse, the repos, all
  time, at a glance, *What happened* — and leaves the session cards and the
  projects panel to the sidebar, which lists the same sessions; the browser
  dashboard shows both. **Plan limits** on Home, for a Claude sign-in on a
  Team seat, ends with a line saying these limits are your own and linking to
  Caprock for Teams; *Hide* puts it away for 90 days. **Repos**, under the pulse, has a row for each
  repository a session runs in: commits a day over two weeks, today's and the
  week's, lines added and removed, files not committed, from the
  repository's own git; with GitHub connected, its open pull requests, red
  runs, median CI time and newest release, as the Pipeline last read
  them. Fold it and it reads nothing. **CI/CD**, under Repos, needs GitHub
  connected: GitHub's own status (from githubstatus.com), and for each
  repository the Actions minutes GitHub billed this month (with the token's
  Plan (read) permission, or Administration (read) for an organization), the median CI time and its trend, the share of
  red runs, runs stuck far past their usual time or waiting for a runner,
  the newest release, the five pull requests the agents spent most on this
  week with their tokens beside the cost, and who opened them, face and
  name. Costs are at API list price; a session that worked on several pull
  requests is split between them and marked *shared*. Only repositories
  with a session in the last 14 days are read; older ones, and any you hide
  from a block's ⋯ menu, fold into one line (*3 older repositories · 1
  hidden — show*) and are not read from GitHub until you show them. When
  GitHub is slow it says so in one grey line and tries again. Fold it and
  it reads nothing.
- **Live pulse.** One row per running session, led by the session's name,
  with the project, branch and short id under it. Rows keep their places:
  the order sessions started in (tabs follow the tab strip among
  themselves), a new one last; drag a row, or press ⌥⇧↑ ⌥⇧↓ (Ctrl+Shift on
  Windows and Linux) on it, to move it. Two sessions working in the same
  folder of a repository (not separate worktrees) each get a chip naming
  the other; when both edited the same files in the last 30 minutes it
  turns amber, *N files touched by both*, the files on hover. *Move to a
  worktree…* opens New session on a new copy of the folder, named after the
  newer session; the running one keeps going until you stop it. The
  cockpit beside that session shows the same chip. Click a row to open it:
  today's figures for the project with Terminal, Open repo and Open session
  as quiet links at the end of the line, then each live session in it with
  what it is doing on the left and, on the right, what it has cost, its
  last hour, how long it has run, its context, its branch with lines added
  and removed, and its pull request with CI. The legend under the rows
  hides with *Hide*; the **?** in the panel's header brings it back.
- **Quick chat.** Ask something without picking a folder: ⌥⌘N, or *Quick
  chat* in the sidebar, the + menu or the palette, starts a chat at once on
  the agent and model you used last, in a tab called *Quick chat* with its
  model. The tab shows the conversation, not the terminal (the Terminal
  toggle still has it). *Quick chat with…* in the + menu and the palette
  shows the agents installed here first — Claude Code, Codex, OpenCode,
  Gemini CLI, Grok and your custom agents, each with its models: click a
  model to start on it, Enter for the one picked, Esc to cancel. Every chat
  is listed on the **Chats** screen (the palette's *Chats*, the nav's
  *Chats*), apart from your projects: newest first, searchable, renamable,
  with archive and delete, and the files each chat wrote open in a viewer
  there. A line above the chat says how to leave it
  (⌘W closes the tab, /exit ends the chat; × hides the line for good), and
  when the chat ends its tab offers *Close tab* and *Start again*. OpenCode
  lists the models of the providers you connected; with none connected it
  says so, and *Connect a provider* opens a shell tab with `opencode auth
  login` typed for you to run. The agents that are not installed are named
  underneath, each one click from its install command.
- **Subagents run on.** For Claude Code, *New agent* asks which model its
  subagents use: *Same as the session* (the default), *Haiku*, *Sonnet* or
  *Opus*. A pick starts the session with `CLAUDE_CODE_SUBAGENT_MODEL` set, which
  is what Claude Code reads for it. The last choice is kept for each project,
  the phone's *New agent* sheet has the same row under *More*, and the session's
  header shows *subagents: Haiku* when one was chosen. On the Week screen, when
  your subagents ran on a pricier model than Haiku and the difference is a
  dollar or more, a note puts their cost beside the same tokens on Haiku, as an
  estimate at list prices.
- **Agents that are not set up.** Caprock runs the agents you install on
  this computer; it doesn't include them. In *New agent*, Quick chat and a
  project's *Start an agent here*, an agent that is not installed is listed
  after the others, marked *not installed*, and never picked for you. Choose
  it and you see that line, the official install command and **Install**:
  one click runs that command in a terminal tab on this computer (the same
  install Settings → Computers' checklist has: Claude Code's installer from
  claude.ai, Codex with npm or OpenAI's own build from GitHub, checked
  against the checksum OpenAI publishes), and the agent can be picked once it
  is found, without a reload. *Type it in a terminal instead* opens a new
  terminal tab with the command typed at the prompt, not run — read it and
  press Enter. Copy and the agent's docs are beside it; a paired phone gets
  the command to copy. Grok (xAI's `grok`) is started like the others, but Caprock
  does not read its turns or cost, and says so.
- **Custom agents** (free). Settings → Agents → *Custom agents* adds any terminal
  coding agent by name, command and arguments, one per line, with `{prompt}`
  where the first message goes and `{model}` where the model goes, plus the
  models to offer. It then appears in New agent and Quick chat and opens in a
  tab. Caprock keeps its sessions in your list but does not read their cost.
- **Claude Code's status line.** Settings → Agents → *Status line* picks what
  Caprock's line at the bottom of Claude Code shows. *Full* (the default)
  is everything: model, context, cost, turns, steps and your plan limits.
  *Short* is model, context and plan limits, with the reset time only once
  the 5-hour window reaches 80% — the cockpit already has the rest.
  *Hidden*, the one we recommend, shows no line at all, so Claude Code gets
  its row back, and your plan limits still reach Caprock. *Off* removes
  Caprock's line from Claude Code; Claude's plan limits then stop reaching
  Caprock. When Claude Code has no status line yet, the page says so and
  *Turn on* adds Caprock's. A status line you set yourself is never changed.
- **Subscriptions: more than one sign-in.** Settings → Agents → *Subscriptions* keeps
  several Claude Code or Codex accounts side by side — a work account and
  your own, say. *Add subscription* makes a folder for it and opens a shell
  tab with the agent's own sign-in typed (`CLAUDE_CONFIG_DIR='…' claude auth
  login`, or `CODEX_HOME='…' codex login`); press Enter there and sign in
  with the account you want. Caprock never sees a password or token. Each
  one is listed with the account it is signed in to, its 5-hour and weekly
  windows and its last seven days. With more than one, *New agent* and
  *Quick chat* show a *Subscription* picker, remembered per project; the
  session runs on it, and its card and inspector say which. When the chosen
  one is at 90% of a window or more, a note says so and names one with room
  — a click picks it for that session only; a running session never moves,
  and Caprock never switches on its own. A new subscription starts with the
  agent's defaults: your model, permissions, plugins and servers are not
  copied. For Claude Code, your language, theme and voice settings are.
  Add as many as you use, free. *Remove* deletes the folder after asking.
- **Claude Code on DeepSeek.** Under Claude Code in Settings →
  *Subscriptions*, paste your DeepSeek API key and *Save key*. *New agent*
  and *Quick chat* then offer **DeepSeek · your API key** in the
  *Subscription* picker; a session started on it is Claude Code in your
  usual setup, talking to DeepSeek's models on your key instead of to
  Anthropic, so your Claude plan and its limits are not used. The note under
  the picker says what it sends to api.deepseek.com; Caprock itself sends
  nothing, and the key reaches only that session. Its card says *DeepSeek*
  and its cost is priced at DeepSeek's list price. Free. *Remove key* turns
  it off.
- **Claude Code on OpenRouter.** The same, with an OpenRouter key:
  **OpenRouter · your API key** starts Claude Code on Claude through
  openrouter.ai, and `/model` inside the session picks any other model
  OpenRouter serves (models other than Claude may fail on tools). Claude
  turns are priced as Claude's; other models show no price, and the 7-day
  line in Settings counts their turns as unpriced.
- **The tab strip.** Only the tab in front looks selected: an accent top
  edge, the panel's colour and a bold title, and room for about 16
  characters of it; the others are shaded tabs of their own. A tab reads the session's name, then its
  project's name in the project's colour; when room runs short the
  session's name is shortened first, and a project name that still does
  not fit scrolls into view while you point at the tab. The tooltip has
  both in full. The amber + (its tooltip: *New terminal* ⌘T, Ctrl+Shift+T
  on Windows and Linux) opens a menu: New agent, Quick chat, New terminal, Run
  saved…, Open file, Add project, each with its key.
- **A new shell says what to do.** Under the prompt of an empty new shell
  one dim line reads *Run claude, codex or any command · ⌘W closes this tab*
  (Ctrl+Shift+W on Windows and Linux). Caprock draws it over the terminal;
  nothing is typed into the shell. It goes at the first key you type, and a
  tab that already has output never shows it.
- **Several attempts at once.** In *New agent*, choose *New copy from a
  branch* and set *Attempts* to 2, 3 or 4, then write the first message. The
  same agent gets the same message in that many separate copies
  (`caprock/<name>-1`, `-2`, …), all from the same commit, each with your
  `.worktreeinclude` files and setup command. They open as tabs named
  *attempt 1/3 · …*, the first in front. *Compare attempts* — in ⌘K, or
  *Compare* in the inspector of any of them — shows them side by side: what
  each is doing, how many files and lines it changed since that commit, what
  it has cost so far (the cheapest is marked) and how long it has run, with
  *Open* and *Review changes* on each. Nothing is merged or removed for you:
  review the one you want, commit it or open a pull request from its
  changes, and remove the other copies when you are done.
- **Saved prompts and commands.** Settings → Agents → *Saved prompts and commands*
  keeps what you type over and over, each with a name, for every project or
  for one: a *prompt* such as *Run the tests and fix what fails*, or a
  *command*, one shell line such as `pnpm dev`. ⌘K lists the ones for the
  project in front under *Saved*; + → *Run saved…* lists only them. A prompt
  goes to the agent in the tab in front, typed as if you had typed it, then
  Enter — when Caprock started that agent and it is running; otherwise
  *New agent* opens with the prompt as its first message. A command opens a
  new shell tab in the folder in front (the agent's copy, else the project)
  and runs there. Up to 200, a prompt up to 8 KiB, a command one line.
- **A past session** opens on its chat, with one button: *Resume in a tab*
  (*Branch into a tab* while it still runs elsewhere) and the permission mode
  beside it. Continuing in another agent, opening it in your own terminal and
  copying the resume command are under *More*.
- **After `/clear` or a fork.** A `/clear` makes Claude Code start a new
  session id in the same process, and a fork starts one from a copy of the
  conversation. Caprock links the new id to the one before — only from that
  fact, never by guessing from the folder or branch — so the conversation stays
  one card, which says *continues N earlier sessions* with each earlier part as
  a link. That record is for you, not memory for Claude: after a `/clear` the
  model does not remember what came before, and Caprock does not hand it a
  summary — the note on where the last session left off goes only to a
  session that starts fresh. If Claude needs the earlier part, tell it what
  matters, or resume that earlier session instead of clearing.
- **The permission mode, while it runs.** A chip beside the agent's name in
  the inspector, and in the session's header, says the mode a Claude Code
  session is in — *asks first*, *accept edits*, *plan mode*, *bypass*. For a
  session Caprock started it is a menu: the modes under *In this session* are
  reached by Shift+Tab, typed in for you and checked on the session's own
  footer; *Restart in …* stops the process and resumes the same conversation
  in a new one, in the same tab, after you confirm, and only when the agent
  is at its prompt. Bypass is in the session once you have accepted Claude
  Code's bypass warning on this computer; before that it is a restart that
  asks for it. A session started in your own terminal shows its mode without
  the menu: change it there with Shift+Tab.
- **The model, while it runs.** The model in the inspector (*Opus 5.6 · high*),
  and the same words in the chat's message field and in the composer, are a
  menu for a Claude Code or Codex session Caprock started: pick another model
  or another effort and the session goes on with it, conversation and all. It is
  for that session only; new sessions start as before. You can do it while
  the agent works: the reply under way ends on the old model. On another
  model the next reply re-reads the whole conversation, so that one costs
  more. If there is unsent text in the session's prompt, Caprock leaves it
  and asks you to send or clear it first. A session started in your own
  terminal changes there, with `/model`.
- **Tab names.** A tab is named after its agent, with *+N* for the panes
  split beside it.
- **New project.** ⌘O, *Add project* at the top of the sidebar, or *New
  project…* beside the Project field in New agent opens three big steps.
  Pick the folder: type it, click a place such as `~/dev` and then the
  folder in the list, or press *Choose…* in the desktop app for the
  system's folder picker. Caprock looks inside and says what it found: *One
  repository* (a repository or a monorepo; a folder inside a repository is
  that repository), *3 repositories* as cards, all ticked, to make one
  project of them (or one project each), or *A plain folder*. It also says
  whether the repository already has a `CLAUDE.md` or `AGENTS.md` for its
  agents, with *Show* to read it, and offers a box for instructions every
  agent here should get (optional). Then *Start an agent here*, or *Just
  add*. Enter moves on at every step and Esc closes. Cloning and a new empty
  folder are under *Clone, or start an empty folder…* in its footer.
- **New project from a template.** *From a template…* in New project's
  footer, or *New project from a template…* in ⌘K. A template is your own:
  a GitHub template repository or a folder on this computer — Caprock has
  none built in. Add one with *+ Another template*: type `owner/name` (or
  paste its link) and *Look up* reads its `TEMPLATE.md` and README with your
  own `gh` login to fill in where the brief goes and the agent's first
  message; tick *Save as a template* to keep it. Name the project, pick
  where it lives and whether the repository is private (the default) or
  public, then paste the brief or drop a `.md` or `.txt` file on the field.
  The box under it says exactly what *Create* (⌘↩) will do: `gh repo
  create … --template …`, the clone, the brief written and committed (never
  pushed), the agent started — and what is sent to GitHub: the name and
  visibility only. Without `gh`, a template with a folder is copied here
  instead and nothing leaves the computer; with `gh` signed out, Caprock
  waits for you — *Check again* after `gh auth login`, or *Make it
  locally*. The progress shows in the footer; Esc hides it and the agent
  still starts when the project is ready, in its own tab. If the clone
  fails after the repository was made, *Try the clone again*; Caprock never
  deletes a repository on GitHub. Change or remove templates in Settings →
  Project templates.
- **Projects.** Caprock lists the repositories your sessions ran in. The Add
  project sheet adds a folder, makes a new one
  (`git init` optional) or clones a repository with git's progress shown.
  The folder starts at your default folder — your home folder until you set
  one in Settings → Agents → Projects (*Where you keep your code*: it limits nothing,
  every folder you run an agent in or add is a project wherever it is) or
  with *Set as default* beside the field — and
  a line under it says what is there as you type: *will be created*, *exists,
  empty — will clone here*, *exists — not empty, clone will fail*, *already in
  Caprock*. Typing a name lists the projects, recent folders and repositories
  under the default folder that match it (↓ and Enter pick one); *no such
  folder* appears only when nothing matches, with the nearest names offered
  (*Did you mean ~/dev/caprock-web?*). *Browse* walks folders (double-click or Enter to go in, *Choose*
  to pick); *Recent* leaves out temp and scratch folders. Paste a repository
  URL and the destination fills in as `git clone` would name it — the
  default folder plus the repository's name; folders that do not exist yet
  are made, and `~` works. With no default folder set, a clone goes into
  the `dev` folder in your home folder, shown in full (`/Users/you/dev`,
  `C:\Users\you\dev`) with *Projects are cloned into this folder; change it
  here.* beside the field; *Clone, or start an empty folder…* in the New
  project wizard opens the sheet on Clone. Keys: ⌘↩ adds, Esc cancels, ⌘1–3 the modes, ⌘B
  Recent or Browse. A
  *First task* starts an agent on the new project as soon as it is added. Branch, changed files and ahead/behind follow commits
  and checkouts made anywhere, the terminal included. Removing a project from
  the list never touches its files.
- **Project instructions.** Give a project instructions for its agents as you
  add it, or later from the New agent sheet: every Claude Code session
  started in it gets them appended to its system prompt
  (`--append-system-prompt`), and every Codex session as its developer
  instructions (`-c developer_instructions=…`), a resumed one too. OpenCode
  and Gemini do not get them yet. New agent and the project's page show,
  in their own block, whether they are set (*Set · 12 lines* or *None*) and
  whether the repository has its own `CLAUDE.md` or `AGENTS.md` (a
  multi-repo project's members' too); *Show* reads either, *Edit* changes
  Caprock's. Under the Project field, a multi-repo project names its
  repositories (*3 repos: api, web, infra*).
- **A project's Team.** On the project's page, *Team → Set up a team* says
  which agent is responsible for what: Codex for data scraping and content,
  Claude Code for landing pages and deploy. One agent is the lead (the first,
  unless you pick another). Every Claude Code, Codex, Grok and Hermes session
  started in the project is then told the team, its own part and which
  teammates are running, after the project's instructions. *Give the team a
  task* takes one task in one box: Caprock starts the lead in the project's
  folder with it; the lead does its own part and starts each teammate for its
  part (the caprock MCP tool `start_teammate`, given to the team's sessions
  even with Memory between sessions off). Each teammate appears in the sidebar
  under the project named for its part (*Codex · data scraping, content*) and
  tells the lead when it is done. Caprock starts only agents on that team, in
  the same folder and permission mode, one level deep (a teammate cannot start
  another) and at most four at once; nothing leaves your computer.
- **New copies are ready to run.** When *New agent* makes a new copy of a
  branch (a git worktree), the ignored files your repository lists in
  `.worktreeinclude` — `.env`, local config — are copied into it from the
  project's folder, the way Claude Code's own `--worktree` does. Under
  *Setup* in the same sheet you can give the project a command such as
  `npm install`: it runs in the agent's terminal before the agent starts, and
  you watch its output there. Ctrl+C skips it; if it fails or runs past ten
  minutes, the agent starts anyway. It never runs in a copy that already
  exists. A paired phone can see the command but not change it.
- **A project with no tab open** leads with one button, **Start an agent
  here**, and an Agent choice beside it (Claude Code, Codex, any other you
  installed): one click starts a new session of that agent in the project's
  folder, in a tab, ready for you to say what to do. *More options…* opens
  New agent on the project for a separate copy, a model, a first message or
  another computer; *New terminal* (⌘T) and *Add a project* (⌘O) are small
  links under it, and *New terminal* is left out while *Start here* is
  guiding you. Every action there explains itself on hover. Below are the
  project's recent agent sessions: what they cost and when they were last
  worked on. *Continue* carries an ended one on in a new tab, in the permission mode
  it was last running in; *Open* goes to a running one. The sidebar lists only
  what is running, so this is where yesterday's work is.
- **Tabs.** One strip holds every open tab of every project, in the order
  you opened them — an agent session, a shell or a file each — and each tab
  is named by its session, with its project's short name after it in the
  project's colour; hover it for the agent and the branch. A tab has no
  status dot: it is marked only when it needs you — an amber dot before
  its title while the session waits on you, a red one when it loops or
  failed. Never a bar: that is the tab you are in. The Dashboard tab is its icon
  and ⌘0, and the inspector's button shows ⌘I beside it.
  Picking
  another project never takes a tab out of the strip: the project's own
  tabs are listed under it in the sidebar, under the same names, or its
  page shows when it has none. Picking a tab makes its project current.
  ⌃Tab and dragging run along the whole strip. The strip is in the order
  you opened the tabs: a new tab goes at the end and gets the next number,
  except a shell you open yourself (⌘T), which opens right after the tab
  in front; a new agent (⇧⌘N) goes at the end; otherwise the numbers change only when you close
  a tab or drag one; they are the same after a restart. Closing the tab in
  front takes you back to the tab you were on before it. A shell's tab
  is just a faint `>_`, with its name or what runs in it (`ssh`, a tunnel)
  beside it; the project and key are in its tooltip. ⌘1–⌘9 still reach it. ⌘1–⌘9 bring the Nth tab to the front, and
  every tab shows its number, the one in front too, as does its row in the
  sidebar. Past nine, hold ⌘ and type both digits: ⌘ with 1, then 2, is the
  twelfth tab (Ctrl+Shift with the digits on Windows and Linux). With fewer
  than nine tabs ⌘9 is the last. "+N ▾" at the strip's end lists the tabs
  the strip cuts off, what waits on you first, and "N waiting · ⌘J" beside it jumps to the next one waiting. A tab reads its session's name (double-click to
  rename it) and, after it, its project's dot and short name. ⌥⌘↓ / ⌥⌘↑ go to the next / previous session of
  that project and ⌥⌘→ / ⌥⌘← to the next / previous tab in the strip —
  agents, shells, pages and the Dashboard alike, in the order shown — both
  round the end. Option+← → stay word jumps in the terminal, and ⌘↑ ↓ stay the
  terminal's. Tabs come back when
  you reopen the app. Closing a tab (⌘W) treats its agent as *Closing
  things* above says — an idle one ends, its conversation kept; a working
  one asks — a shell's tab closes the shell, and the tab beside it comes to
  the front; *Stop the session…* in the inspector stops one, after asking.
- **Split panes.** ⌘E opens a new shell beside the terminal in front, ⇧⌘E
  below it; ⇧Enter on a session in the palette opens it there. Up to four
  panes a tab. Click a pane or press ⌘[ ⌘] to move between them; drag the
  divider, or focus it and use the arrow keys. ⌘W closes the focused pane: an
  agent or a shell in it is treated as its tab would be.
- **Command palette** (⌘K). Sessions waiting on you come first, then actions,
  tabs, sessions and projects, best match first; past sessions are searched
  as you type and listed under *History*. *Keyboard shortcuts* lists every
  key. Type a task that matches
  nothing — "Add rate limiting to the API" — and Enter opens *New agent* with
  it as the first message, in a new worktree named after it.
- **A new copy from a branch.** In the New agent sheet, *Where* offers
  *New copy from a branch*, *This folder* (the project's own checkout, on its
  current branch) and each *Existing copy* by its branch. A new copy is a git
  worktree: a separate folder on a new `caprock/<name>` branch, so the agent
  does not collide with others. *From branch* searches the repository's
  branches, the main ones first (the default branch on top), and *Pull the
  latest … first* (on unless you untick it) fetches it from the remote so the
  copy starts from what the server has now. Caprock remembers that you start
  from a new copy. The branch is named after the first message
  unless you type a name, and `.caprock-worktrees/` is kept out of the main
  checkout's changes.
- **Clean up copies.** A project's ⋯ menu (or ⌘K → *Clean up copies…*)
  lists every git worktree of the project — the main checkout, Caprock's
  copies and any you made yourself — with its branch, when it was last
  committed to, its size on disk and badges: *merged* (every commit is in
  the default branch), *pushed* or *N unpushed*, *N changes* (uncommitted),
  *live* (a session or shell runs in it). Sizes are counted in the
  background; *…* means still counting, and *≥* that a very large copy was
  counted only up to a limit. Tick some — *Select merged and clean* picks
  the ones that lose nothing — and *Remove*. Only copies Caprock made can
  be removed here; the main checkout and your own worktrees never are, and a
  copy with a session or shell running in it says so and stays. When a copy
  has uncommitted changes or commits no remote has, Caprock asks again and
  lists exactly that for each one. Removing deletes the copy's folder,
  ignored files such as `node_modules` included; its branch stays unless you
  tick *Also delete merged branches*, which deletes only a branch whose every
  commit is already in the default branch. *Recently removed* at the bottom
  lists what went, when and how much it freed, with *Restore* for 7 days.
  A copy with no commit for 14 days and no pull request is tagged *stale* —
  a hint, never removed for it.
- **Finished copies clean themselves up.** When a copy Caprock made is
  merged (or its pull request is), pushed, has no uncommitted or untracked
  file and nothing runs in it, the project's page says *3 copies done · 2.1 GB · Clean up*. *Clean up* asks once on the
  same line and removes exactly those; *Review* opens the copies list with
  them ticked. Settings → Agents → Worktrees chooses *Off*, *Ask* (the default) or
  *Auto*, which removes a finished copy a day after it finished. Afterwards
  the line offers *Undo* for a day, and the branch is kept for 7 days so a
  copy can be restored. The main checkout, worktrees you made yourself and
  unmerged branches are never touched.
- **Terminal.** A real terminal for every session Caprock started and every
  shell, and it keeps running when the app or the daemon restarts. Scrolled
  up, new output never moves what you are reading; a "↓ N new lines" pill
  takes you back down. Drop a file or folder on it from Finder, Explorer or
  your file manager and its path is typed at the prompt, quoted, as in any
  terminal; the agent works on that file, not a copy. Drag a tab along the
  strip to reorder it.
- **A tab after `/clear`.** `/clear` makes Claude Code carry on in the same
  process under a new session id, and the tab goes with it: the terminal
  stays attached, the field keeps typing into it, and the chat shows the
  part before the clear above a line that says *Context cleared — Claude no
  longer remembers the part above*, the new part under it. The earlier part
  keeps its own page. A fork is a separate process and never takes the
  original's tab.
- **Chat.** An agent tab switches between its terminal and its chat with
  one quiet icon at the right of the tab strip: over the terminal it is a
  chat bubble (*Show as chat*), over the chat a terminal glyph (*Show as
  terminal*); one click flips the view, and each session keeps its own. The
  chat: your prompts, what the agent wrote, and each tool call on
  one line that opens. The agent keeps running meanwhile; what it prints in
  the terminal is there, drawn at once, when you go back. The field under it types into the
  session. Send while the agent is still working and the message waits as
  a dashed *Queued* bubble; Caprock types it in when the turn ends, one
  message per turn, and never into a permission prompt. **Edit**,
  **Cancel** and **Send now** sit on each bubble, and the phone sees the
  same queue. Type `/` at the start of the field for the agent's commands
  (its own, your project's `.claude/commands` and skills, and yours in
  `~/.claude`), or `@` for a file in the session's folder: ↑ ↓ and Enter
  pick, Esc closes. Picking only fills the field.
- **Agent cockpit** (⌘I). Open beside an agent's terminal unless you close
  it: the agent's portrait with its state and permission mode under it,
  three figures beside it that you pick —
  its burn rate in large type, its tokens and what it has cost on two
  short lines under it, or any of cache hit rate, turns, time working, the
  last call and tool calls (click a figure's ▾), and under the big one how
  it compares with your own last 30 days (*▲ 38%*, *≈ usual*, *▼ 55%*;
  amber only in your top fifth; hover for the whole sentence) — what it
  is doing this second and for how long, right under that how full its
  context is and your plan's 5-hour and weekly windows — one line each,
  *62% · 124.0k / 200.0k* and *5h 41% · 05:40  Week 24% · Mon 13:00*; click
  *Context* or *Plan* for the full meter, what every call now pays to
  re-read the context and each window's bar and forecast, remembered —
  then its spend: whose — *session | all* — and over when — *since start*
  of the session, today, 7 or 30 days — each tab on *since start* until
  you pick (both picks stay in that tab; the label says both, *Today ·
  this session*, *30 days · all sessions*; folded, a chip says *session*,
  *today · session* or *today · all*), as a chart or as three more figures you choose
  (*Chart | Numbers*; the chart's ▾ switches its bars between cost, burn
  rate — dollars per hour you actually worked in each stretch — tokens and
  turns, and a faint dashed line marks your pace: your usual burn rate, or
  the period's average stretch, so hovering a bar says *38% above your
  usual*; fold it to a strip of the same bars and three figures if you
  like), the task list the agent keeps for itself (each task with a spinner, a
  check or an empty circle, and *3 of 7 done* above them; not there when
  the agent kept none), its subagents (a chip per subagent under the
  agent, in groups of five so you can count them at a glance, on up to
  two lines and smaller squares when there are many, and a row each below
  that leads with its type's letter and what
  it is doing now in words, up to two lines, from the description Claude
  gave its latest command, else its tool and file, else its task; the rows
  keep the order the subagents started in, a finished one dimmed with a ✓
  where it stood, and *Show* above them picks which of calls, cost, model
  and time each row carries, cost and time until you choose: click one to open it in place and read the
  task it was given, every call it makes as it makes them, what it
  answered and what it cost), its last tool calls — each with the file it
  touched (relative to the project) or the program a command ran, how it
  ended (a quiet ✓, *exit 1* or *error* in red, the time it took when it
  was slow, the clock running for the one running now) and how long ago,
  the same call repeated in a row shown once with *×3* — the uncommitted
  changes in its checkout, and a warning when
  it is repeating the same call. Every section — Now, Subagents, Tasks,
  Recent tools, Changes, CI, Processes — folds to one line on its label,
  like Context and Plan, and stays as you left it. In CI, hover a pull
  request's checks for a moment to list them all beside the panel;
  *PRs*, *Ring* and *By OS* switch what it shows (*By OS*: the newest pull
  request's checks on Linux, macOS and Windows, each with its state and
  time).
  **Connectors** (Claude Code sessions) lists the session's MCP servers and
  claude.ai connectors as `claude mcp list` on its computer reports them,
  each with a coloured dot and *connected*, *needs sign-in*, *pending*,
  *failed* or *disabled*; its heading says *3 connected*, or what needs
  you (*1 needs sign-in*, *1 failed*), with ↻ to check again. It stays
  folded while everything is connected and opens by itself when something
  is not. **Connect** on a claude.ai connector opens claude.ai's
  connectors page in your browser — connect it there, then start a new
  session; on any other server it opens a shell tab on the session's
  computer with `claude mcp login "<name>" --no-browser` typed, for you to
  press Enter, open the link it prints, sign in and paste the address you
  land on back into that tab. **Why** on a failed one shows what Claude
  Code said. Under the list, **Codex as a helper** lets Claude ask Codex,
  on your own ChatGPT sign-in, for help in that project — a second opinion,
  or a draft such as an email; it takes effect in a new session
  ([mcp.md § Codex as Claude's helper](mcp.md#codex-as-claudes-helper)).
  While Codex is not installed or not signed in on the session's computer,
  the row offers **Install** or **Sign in** instead.
  To put the sections in another order, drag a section by the small grip
  that shows at its top left when you point at it, or focus the grip and
  press ⌥⇧↑ ⌥⇧↓ (Ctrl+Shift+↑ ↓ on Windows and Linux); click the grip for
  *Move up*, *Move down*, *Move to top* and *Reset order*. *Arrange
  sections* under the last one does it too: each section gets ↑ and ↓,
  *Reset to default order* puts them back, and *Done* (or Esc) returns.
  Nothing moves by dragging a heading, so it never happens by accident,
  and the order is kept for you on this computer. **Release** shows the
  repository's next release: the version its changelog entries call for
  (a feature makes a minor release, fixes a patch; hover it for how it was
  counted) and a progress bar per pull request and agent on its way
  there, a segment per step. The permission prompt and its buttons sit
  at the top while one waits. Click a changed file to read it in a tab
  (in a folder that is not a git repository, it opens in your editor at
  its first change). Beside a shell tab it shows the folder and its
  changes.
- **A loop alert.** When an agent runs the same thing over and over, a red
  card says so in one sentence — *caprock ran the same command 5 times in
  3 minutes (python3 …/p2e.py)*, the whole command on hover — on Now, in
  the cockpit and on the session's page. **Tell the agent** asks once,
  *Tell the agent? Confirm · Cancel*, the way Fix CI does; **Confirm**
  sends a short heads-up, marked *[Caprock]* and signed as sent by
  Caprock's loop alert, not by you (the exact words on hover), into that
  session's queue, typed in when the turn ends like any queued message,
  and the card says *Sent to the agent* or *Will send when it
  finishes this turn* — or *Not sent:* and why. It is offered only on sessions Caprock started: one you started
  in your own terminal gets **Open session** instead, because Caprock never
  types into it. **Dismiss** puts the card away until the loop starts
  again, and never sends anything; its ▾ menu has *Don't warn about this command again in this
  session* and *Set a spending cap…*.
- **Claude's faces.** Claude's little character comes in eight looks — the
  hard hat, a beanie, headphones, a crown, a wizard's hat, a tuft of hair,
  a bandana and a propeller cap. Each session gets one at random and keeps
  it everywhere it shows, on your phone too; click the portrait in the
  cockpit to give a session another. Settings → Look & input → Appearance → *Claude's
  face* picks the default: a face per session, or the same one for all.
  There are rubber ducks too, for rubber-duck debugging: eight of them —
  classic, debugger, on call, party, pirate, hacker, sleepy and rainbow —
  on the *Ducks* tab of the same menu. Sessions only get a random duck if
  you ask for it in Settings (*A duck per session*, or *Faces and ducks*);
  now and then an idle Claude asks "try a duck?" beside its portrait —
  click it to see them, or × it, and after two ×s it stops asking.
  Remembered in this browser only. Other agents keep their own marks.
- **Pull requests and CI, on the right.** The session deck that used to sit
  under the agent's terminal (⌘B) was removed on 2026-10-20; what it showed
  is in the cockpit and on the Pipeline page. The cockpit on the right has a **CI**
  block. Its *PRs* view is the repository's pull requests as thin progress
  bars toward a release — the four steps Open → CI → Merged → Released, the
  step each one is on coloured (CI in its check colour: red, amber, green)
  — each with its number, title and how long it has been on that step; in
  flight first, then merged, then released. The list scrolls inside the
  block; *Expand* makes the block taller (remembered), *Pipeline →* opens
  the page. A row of the session's own pull request also offers the one
  thing it needs, as a small button — *Resolve conflict* when it conflicts
  with its base, *Update branch* when it is behind, *Fix CI* when its CI
  failed (*Re-run* when no agent can be reached to fix it). Any other open
  pull request of the repository offers *Resolve conflict* and *Fix CI* too,
  whichever session opened it, and so does the folded line. A click asks
  once in the row, in one line (*Ask to fix #42 CI?* · Confirm · Cancel,
  the whole sentence on hover), then the row says what it is doing until
  GitHub shows it done; a grey line says what agents spent on it and who
  worked on it. A check that failed outside GitHub Actions — Cloudflare
  Pages, Vercel, Netlify — says why in a line of its own, *✗ Cloudflare
  Pages: Build failed*, with *Open log ↗* to its build log, and *Fix CI*
  hands the agent that check, its reason and its log's link. Under the list one link: *#42 log in Pipeline →* while a
  pull request fails, opening the Pipeline on it with its failed job's log
  and *Investigate*, else *Pipeline →*. A list drawn from a copy kept from
  before is faint, *as of 25 min ago*, until GitHub is read again — at
  once when the window or the tab comes into view. Its other views are one ring with *10/11 · 5m*
  or the jobs by OS, switched in its label.
  ⌘P, *Pipeline* at the foot of the sidebar, *Open Pipeline* in the palette
  or *Pipeline →* in the cockpit
  opens the **Pipeline**, a page of the Dashboard like Cost and Week —
  *Pipeline* in the Dashboard's menu beside *Week* and *Open Pipeline →* on
  Home open it in place too. Pressed again, it takes you back to where you
  were. Want it in a tab of its own, as before? **Pin as tab** at the end of
  its head puts it right after the Dashboard tab, drawn like it — its glyph
  and ⌘P (Ctrl+Shift+P on Windows and Linux), its × while it is in front —
  and it stays there after a restart until you close it. A Pipeline tab
  saved by an earlier version, which every visit opened, is not restored.
  It shows one repository's pull requests, the agent in front's, else the
  one you looked at last — switch repository with the buttons beside its
  title. Above, how fast work flows,
  in the Dashboard's figure tiles: in flight, needing a fix, ready, merges a
  day, the CI median, opened → merged, merged → released as an estimate,
  agent cost; hover a figure (or focus it) for what it means, in a card
  under it. Under them, **Next release**: the version this repository's
  changelog entries call for (a feature makes a minor release, fixes a
  patch) with the bump and why beside it, the release's stages as pills —
  *merged → release PR → CI → tag → builds → published → site*, done ones
  ticked, the current one filled, one nothing read can place (the site,
  always) dotted with a *?*; a tag already pushed and still building sits
  above as *releasing* — then a progress bar per pull request merged since the last tag,
  open, or agent still at work — a segment per step, named on hover, the
  bar growing with the panel — with its step in a word (a landing-queue
  label such as *landing: queued* when it has one) and, as the width
  allows, what it waits for now (*CI on Windows · 6m*, *needs a rebase*,
  *fix: go (windows-latest)*), the agent cost recorded on it (at API list
  price; *—* where no session was), a dot per OS its checks ran on, how
  long its CI took against the usual, and how long ago it was opened; under
  them, the last release, when, its file count and a link. Then one list, a row per pull request: its number, its whole
  title, its labels, and the four steps as pills — *Open → CI → Merged →
  Released* — a step done ticked, the step it is on filled in its colour (a
  ✗ on *CI red*, a turning ring on *CI running*; *Conflict*, *Changes
  requested*, or the release's tag on *Released*), a step still ahead
  outlined, then how long ago and its *agent cost* (what Caprock recorded
  agents spending on it, at API list price — not a bill). The rows in
  flight come first — needing a fix, CI running, ready, draft — then merged
  and not yet released, then released: ten of those, and *Show N more
  released* for the rest. *This session*, *Repository* and *Open* choose
  which pull requests are listed. Below, each recent release with the pull
  requests it shipped and what the agents spent on them. Click a row for
  its detail beside the list (under it in a narrow window) — state, review, merge state and
  diff size, its actions (fix a conflict or CI with an agent, re-run the
  checks, update the branch), its jobs by runner OS against each one's
  usual time, the jobs on a timeline, and a failed job's steps and log with
  *Investigate*; × or Esc closes it. Where a cost was recorded on it,
  *Copy cost for this PR*, under *GitHub ↗*, puts one Markdown line on the
  clipboard — the cost at API list price (not a bill), the sessions and
  agents behind it, and a *Counted by Caprock* link — for you to paste into
  the pull request; hover it to read the exact line first. Caprock posts
  nothing to GitHub itself. *+ cloud* beside a cost means an agent in the cloud
  (Claude, Codex, Copilot, Cursor, Devin or Jules) opened the pull request: what
  it spent there is not in the figure, because Caprock sees only the computers it
  runs on. Codex in the cloud under your own name leaves no trace, so it is not
  marked. When the listed pull requests are by two or
  more people and one of them has no cost on any row, a line under the list
  says why — a dash means no agent cost on this computer — and links to
  Caprock for Teams; *Hide* puts it away for 90
  days. Its header always says how current
  what you see is: *Updated just now*; *Saved 5 h ago · refreshing…* with a
  faint pulse while a copy kept from before is read again (its rows drawn
  faint until the fresh answer lands); and *Couldn't refresh: <why> ·
  showing data from 15:02 · Retry* when GitHub or the daemon could not be
  read. The CI/CD section on Home says the same in its header, and shows
  the Pipeline's first five figures at its top with *Open Pipeline →*.
  At the foot of the page, **Default branch**: the newest run of each
  workflow on it, its jobs as dots, its time and runner cost, what GitHub
  billed for Actions this month, and a failed job's step and the end of its
  log with *Investigate*.
  **Back** in its top-right corner, ⌘P again or *Pipeline* in the sidebar
  go back to where you were. It reads GitHub only while it is in front.
  ⇧⌘B, its key before, still works; ⌘B is no longer the app's (the Add
  project sheet keeps its own).
- **Jarvis.** Jarvis in the Dashboard's menu, or ⇧⌘J (Ctrl+Alt+Shift+J on
  Windows and Linux), or ⌘K, shows every agent on the machine on one screen: what
  needs you, with its action right there (the permission card, a reply,
  Approve or Deny, Stop), one row per agent, and a command line at the
  bottom — `@project what to do` sends it to that project's agent, or
  starts one there when none runs. A project's × hides it on this screen
  until you click it again. ⇧⌘J again goes back to where you were.
- **Work.** *Work*, second in the Dashboard's menu, or ⇧⌘W, lists every
  piece of work on your machine on its way to a release: a row per branch
  at its furthest step — agent, pull request, CI, merged, released — with
  the agents on it, grouped *Next release*, *In review*, *In work*,
  *Planned* and *Released* (or as Kanban columns, or as *Release*: each
  repository's next version with a progress bar per piece of work, drafts
  and idle agents under *Later*). Home shows its headline
  and the first rows that need you or are working, above the Live pulse,
  with *Open Work →*. A session row brings that session's tab to the
  front; a pull request's title opens it in the Pipeline, its detail open.
  ⇧⌘W again goes back to where you were.
- **Changes.** *Review and commit* in the inspector, or "Review changes" in
  the palette. The files are listed as *Staged*, *Changes* and *Conflicts*;
  the one selected shows its diff, unified or side by side (**v**). Hover a
  file to stage, unstage or discard it, or press **s**, **u**, **d**;
  **j**/**k** move between files. A diff's *Stage hunk* takes one hunk.
  Discarding throws away a file's unstaged edits, or deletes a new file,
  and asks first; staged work is kept. Write a message (*Use the agent's
  summary* starts one from what the agent said last), then *Commit* (⌘↵) —
  the staged files, or every change when nothing is staged — or *Commit &
  Push* (⇧⌘↵). *Push* publishes a new branch and tracks it, and never
  forces; *Pull* only fast-forwards; *Fetch* refreshes ahead and behind.
  Your git hooks run, and when one refuses, what it printed is shown. The
  commit is made as the author your git config names. **o**, the ↗ on a
  file's row or its name above the diff opens the file itself in a tab.
- **Review notes for the agent.** In the Changes view, click a line number
  of the diff to write a note on that line; ⇧-click another line number to
  stretch it over a range. Enter keeps the note under its line (⇧Enter for
  a new line, Esc cancels); *Edit* and *Delete* sit on each note. Notes
  stay with the worktree until you send them, through tab switches and
  restarts. The bar under the diff counts them (*Show* lists them; click
  one to go to it) and **Send to agent** (⇧⌘↵) types them all into the
  agent working in that worktree as one message: each note with its file
  and lines, and the code it is on. Caprock types only into a session it
  started that is still running, and not while that session waits on a
  permission prompt — answer it first. With no such session the button
  reads **New agent with the notes…** and opens New agent in that worktree
  with the notes as the first message. The notes are cleared once they
  are sent or the new agent starts.
- **Fix with agent.** Where the Changes view shows something that failed,
  **Fix with agent** hands it to the agent working in that worktree, with
  a short instruction to find the cause and fix it: a commit or push your
  git hook refused (with the end of what the hook printed), files left in
  conflict by a merge, rebase or stash (the list of them), and the pull
  request's failing checks (by name and link) or its conflicts with the
  base branch. It goes where review notes go — typed into the session
  Caprock started there, or, with none running, **Fix with a new agent…**
  opens New agent in that worktree with it as the first message. The agent
  is asked to leave committing, pushing and finishing a merge to you.
- **Files.** Read any file of a project without leaving the app, in a tab
  named after it (hover for its path). ⌘K → *Open file…* lists the files of
  the worktree you are in — what git tracks and new files it does not
  ignore — and narrows them as you type. Markdown is shown formatted, with
  a *Source* switch; a link to another file in the project opens it in a
  tab, a web link opens in your browser, and an image shows as its
  description. Any other text is shown with line numbers, wrapped unless
  you switch *Wrap* off; ⌘F finds in it. The tab is read-only and reads
  the file again when you come back to it or an agent changes it. A binary
  file, or the part of a file past its first megabyte, is left to your
  editor (*Open in …*).
- **Find** (⌘F). A find bar over the terminal you are in: matches light up
  as you type, Enter and ⇧Enter step through them, **Aa** matches case and
  **.\*** takes a regular expression. Esc closes it and you are back in the
  terminal.
- **Open in your editor.** A project's menu (its ⋯, or a right-click) opens
  it in VS Code, Cursor, Zed or a JetBrains IDE — whichever
  are installed; the palette and the inspector have *Open in …* too.
  Settings → Look & input → *Editor* picks the default. Only this computer can do this; a
  paired phone cannot open an editor here.
- **Themes.** Eight, picked from the sun/moon button under *Dashboard* at
  the foot of the sidebar or Settings → Look & input → *Appearance*: Dark Pastel (a neutral graphite with
  soft, muted colours, the default dark one), Dark Warm, Dark Cold and
  Dark Side; Light, Light Cold, Book (the default light one) and Light Side. Until
  you pick one, the app follows your system's light or dark setting. Point at one to try it on the
  whole window, click to keep it. Dark Side and Light Side add a soft glow to
  the focused field, the primary button and the tab in front.
- **Terminal look.** Settings → Look & input → *Terminal*: the colours (*Match app*,
  Dark Warm, Dark Cold, Dark Pastel, Book, Light Cold, Light Side, Dark Side, Catppuccin
  Mocha, Tokyo Night, Solarized Dark), the font (JetBrains Mono,
  or SF Mono, Menlo, Fira Code and other monospace fonts you have), size,
  line height and cursor, with a preview. Every open terminal changes as you
  choose. *Match app*, the default, follows the app's theme: each theme's
  own terminal colours on the window's own colour, so the terminal reads as
  part of the window; a palette you pick stays whatever the app shows. The font defaults match the JetBrains IDE terminal: JetBrains
  Mono, 13 px, line height 1.2, no ligatures.
- **Highlight where you type.** Claude Code's input box sits on a faint band
  in the terminal, and the chat field carries a hint of the accent. Settings
  → *Terminal* → *Highlight where you type* turns both off or on, *Subtle*
  (the default) or *Stronger*; ⌥⌘G (Ctrl+Alt+Shift+G on Windows and Linux)
  does the same from anywhere, in every open terminal at once, and is
  remembered. Point at the input box and the key shows on its top edge.
- **Permission mode.** A new install starts sessions in *Accept edits · asks
  first*: the agent edits files on its own and asks before running a command.
  *Bypass · never asks* is one pick away in the New agent sheet, and the mode
  you pick there is kept for the next agent. The first time bypass is picked
  on a computer, the New agent sheet shows what bypass means and its
  button reads *Accept and start*; that answers Claude Code's own one-time
  warning for good. A paired phone cannot give that consent — accept it once
  at the computer. Settings → Agents → *New sessions* → *Start in* picks the mode
  a new session starts in. Continuing a session keeps the mode it was last
  running in — a session you ran with permissions skipped carries on that
  way. The mode shows next to the continue button, where you can change it.
- **Status strip.** Whether the daemon is live, the front terminal's size,
  and a newer Caprock when one is out ([Updates](#updates)). With the
  sidebar hidden (`⌘\`) it also shows the 5-hour and 7-day plan windows and
  today's spend, which the sidebar's *Today* carries while it is open.

### Files

A two-panel file manager, in the spirit of Norton Commander, that knows
about your agents. Open it with ⇧⌘X (Ctrl+Shift+X on Windows and Linux),
⌘K → *Open Files*, or *Files* in a project's menu in the sidebar. It
opens on the project in front: your checkout on the left and, when an
agent works in a worktree, that worktree on the right. Each panel's
header has a menu to put it on the checkout or any of the project's
worktrees.

- **Moving around.** ↑ ↓, PageUp, PageDown, Home and End move; Enter opens
  a folder (or the quick view on a file); Backspace goes up; Tab switches
  panels; Space or Insert marks a file, and the actions then act on every
  marked one.
- **Compare** tints a file that differs between the two folders amber and
  one that is on one side only green, and a folder holding a difference
  amber too. While it is on, opening a folder in one panel opens it in the
  other. Folders git ignores (`node_modules`, `build`) are not walked.
- **What <agent> changed** keeps only the files that worktree changed since
  it left its base branch — committed or not — in both panels.
- **Actions.** View (⌥3 or F3) shows the file under the panels, and with
  Compare on its diff from the left panel to the right with + and −
  counts; Edit (⌥4) opens it in your editor; Copy (⌥5) and Move (⌥6) go to
  the other panel's folder (Move also renames); New folder (⌥7); Delete
  (⌥8). On a Mac the F-keys are media keys unless you hold fn, so the ⌥
  digits are the everyday keys; F3–F8 work wherever the keyboard sends
  them. Every action names the files in a dialog before it does anything.
- **Delete moves to the Trash** (the Recycle Bin on Windows), where you can
  put the files back; nothing is deleted for good. Where the Trash cannot
  take an item — a drive with no Recycle Bin, an item over 1 GB on
  Windows, another disk than your home folder's on Linux — Files says so
  and leaves it.
- **Copying from an agent's worktree into your checkout is a plain file
  copy**: the file arrives as an uncommitted change, and no git command
  runs. A copy that would replace a file asks first; a move never
  replaces.
- **Only your projects.** Files reaches the project's folder and its
  worktrees, nothing else on the disk, and it never touches `.git` or
  removes a worktree (that is *Clean up copies*).
- **The Norton look.** *Norton* at the top right paints the Files tab in
  the classic blue, cyan frames, yellow marks and the F-key bar; *Caprock*
  goes back to your theme. The rest of the window keeps your theme.
- **From the phone or another computer** Files is read-only: you can browse,
  compare and view, but copy, move, new folder and delete happen only on
  the computer Caprock runs on. In a browser it is at `#/files`.

### The in-app browser (beta)

Off until you turn it on: Settings → Look & input → *In-app browser (beta)*. Then *New
browser tab* (File menu on macOS, ⌘K, the + menu) opens a tab after your
agents' tabs with the cursor in its address box: type an address, or words
to search with DuckDuckGo (or the engine you pick in the same setting). An
address typed into ⌘K opens there too, and *Open in Caprock* appears where
you choose how a link opens. ⌘-click on a link still opens your default
browser.

A browser tab keeps its page exactly where it was while you work in other
tabs. ⌥← ⌥→ (Ctrl+PageUp, Ctrl+PageDown on Windows and Linux) step to the
tab before or after, outside a text field; ⌘L puts the cursor in the
address box; ⌘W closes the tab. Every other key goes to the page. A link
that opens a new window opens another browser tab. When an agent starts
waiting on you, a strip over the page names it with *Go*, and a playing
video is paused (you can turn the pause off).

**Phone mode.** *Phone* on a browser tab's toolbar, or ⌥⌘R
(Ctrl+Alt+Shift+D on Windows and Linux), shows the page the way a phone
does: pick iPhone 16, iPhone SE (3rd gen), Pixel 9, Galaxy S24 or your own
width × height, rotate it, and choose whether the browser's bars are shown
or scrolled away. The page itself is resized to the phone's page area and
sent the phone browser's user agent, so media queries, `innerHeight` and
`100dvh` read the phone's numbers; with *Touch* on, the mouse acts as a
finger — drag to scroll, swipe, pull a sheet. Page heights marked *est.*
are estimates of the phone's bars. The **?** beside it lists, for your
system, what is real, what is approximate and what is not emulated at all
(the screen's pixel ratio, the browser engine, the on-screen keyboard).

**Side by side.** *Side by side* on the phone bar shows the same page on an
iPhone SE, an iPhone 16 and a Pixel 9 in a row, each at its real width (375,
393 and 412) and drawn smaller together to fit the pane. Reload reloads all
three, your dev server's hot reload reaches each, and each scrolls on its
own. A phone whose page is wider than its screen gets a red *cut off*. If
the pane is too narrow the row scrolls sideways rather than shrink the
phones past readable; click a phone's name to go back to that one phone.
Caprock remembers the choice. Each extra phone is one more page in memory
while side by side is on, and is closed when you turn it off.

**Phone preview, in one click.** When a terminal prints a local dev
server's address — Vite's `Local: http://localhost:5173/`, Next's, webpack's,
`127.0.0.1`, `0.0.0.0`, `[::1]` or `*.localhost` — a small *Preview on
phone* appears after it. Click it and the page opens beside that terminal,
split, already in Phone mode on the device you used last (iPhone 16 the
first time) with *Touch* on. It needs no setting: the click is enough, and
Settings → Look & input → *In-app browser (beta)* still governs every other page. Your dev
server's hot reload reloads it as usual; the same address clicked again
brings its preview forward. ⌘K → *Preview on phone…* lists the local
servers your terminals have printed in this window, newest first, then
*Preview a URL on phone…* for any other address; typing an address into
either list previews it. The preview's × closes it and leaves the terminal.
While the terminal beside it has the keyboard, every key stays the
terminal's (Ctrl+L still clears it on Windows and Linux); click the
preview's toolbar to give it ⌥⌘R and the rest. An address elsewhere on the
network, a file path or a remote site gets no button. On macOS the page is
drawn by WebKit, the engine iPhone Safari uses, so an iPhone preview comes
close to the phone; the **?** still lists what is not the phone's.

Pages share no cookies with Caprock or with each other, keep nothing once
the app quits (so you are signed out of sites each time), and can call
nothing of Caprock's. A download goes to your Downloads folder and is never
opened.

### Keyboard

On macOS:

| Keys        | Does                                                                                |
| ----------- | ----------------------------------------------------------------------------------- |
| ⌘T          | New terminal in the folder of the tab                                               |
| ⇧⌘N         | New agent session                                                                   |
| ⌥⌘N         | Quick chat, at once on the model used last                                          |
| ⌘O          | Add a project: one repository or several (clone, new: in its footer)                |
| ⌘1–9        | The Nth tab, as its number says; past nine both digits, 1 then 2 for the twelfth    |
| ⌥⌘↓, ⌥⌘↑    | Next and previous session of the project in front                                   |
| ⌥⌘→, ⌥⌘←    | Next and previous tab in the strip, shells and the Dashboard among them             |
| ⌥⇧↑, ⌥⇧↓    | Move the focused sidebar or Live pulse row, or right panel section grip, up or down |
| ⌃Tab, ⇧⌘[ ] | Next and previous tab                                                               |
| ⌥←, ⌥→      | In a browser tab (beta): the tab before and after, outside a text field             |
| ⌘W          | Close the tab or pane (an idle agent ends, a working one asks); Dashboard: nothing  |
| ⇧⌘T         | Reopen the last closed tab: its conversation back in a tab                          |
| ⌘E, ⇧⌘E     | Split: a new terminal beside, below                                                 |
| ⌘[ ]        | Previous and next pane                                                              |
| ⌘J          | Next session waiting on you                                                         |
| ⇧⌘H         | Add to 2nd Brain: keep a line of your own                                           |
| ⌘F          | Find in the terminal or the file; with Settings in front, search Settings           |
| ⌥⌘G         | Highlight where you type: on or off, in every terminal                              |
| ⌘-click     | A link in the terminal: open it in your default browser                             |
| ⇧⌘-click    | A link in the terminal: choose the browser to open it in, or copy it                |
| ⌘K          | Command palette                                                                     |
| ⌘,          | Settings                                                                            |
| ⇧⌘F         | Send feedback                                                                       |
| ⇧⌘X         | Files: two panels over the project and its agents’ worktrees                        |
| ⌥3–⌥8       | In Files: view, editor, copy, move or rename, new folder, delete to the Trash       |
| ⌘+ ⌘− ⇧⌘0   | Interface size: bigger, smaller, default                                            |
| ⌘I          | Agent cockpit (the inspector)                                                       |
| ⌘P          | Pipeline, in the Dashboard; there, back to where you were                           |
| ⇧⌘W         | Work on the dashboard; there, back to where you were                                |
| ⇧⌘J         | Jarvis: every agent, what needs you, one command line; there, back                  |
| ⌘\          | Hide or show the sidebar                                                            |
| ⌘D, ⌘0      | Dashboard tab, where you left it; again: Home, at its top                           |
| ⌥⌘P         | Theme: open the picker                                                              |
| ⌥⌘R         | In a browser tab (beta) or a phone preview: Phone mode on or off                    |
| ⌘R          | Reload the window (View → Reload)                                                   |

On Windows and Linux each is Ctrl+Shift with the same letter or arrow
(Quick chat is Ctrl+Alt+Shift+N and the input highlight Ctrl+Alt+Shift+G; Send feedback Ctrl+Alt+Shift+F, Work
Ctrl+Alt+Shift+W and Reopen closed tab Ctrl+Alt+Shift+T, since Ctrl+Shift+F, W and T
are Find, Close and New terminal; the theme is Ctrl+Alt+Shift+P; the Dashboard is Ctrl+Shift+D, never Ctrl+D,
which stays the shell's end of input; tabs are
Ctrl+Shift+1–9, both digits in a row past nine; Add to 2nd Brain is Ctrl+Shift+H; Files is Ctrl+Shift+X and
its actions Alt+3–Alt+8 (F3–F8 too); a link opens on
Ctrl+click and its browser chooser on Ctrl+Shift+click). The arrow
chords are Alt+Shift there (Alt+Shift+↓ ↑ sessions, Alt+Shift+→ ←
projects), since Ctrl+Shift+← → are
PowerShell's select-by-word, and moving a sidebar row is Ctrl+Shift+↑ ↓;
a browser tab's ⌥← ⌥→ are Ctrl+PageUp and Ctrl+PageDown, since Alt+← → are
a browser's Back and Forward there, and its Phone mode is Ctrl+Alt+Shift+D,
since GNOME takes Ctrl+Alt+Shift+R for a screencast;
in a text field the arrow chords stay the field's. Ctrl+Shift+C
and Ctrl+Shift+V stay the terminal's copy and paste. Reload is F5 there:
Ctrl+R stays the shell's history search, and F5 in a focused terminal goes
to the program running in it. The terminal's own keys (Ctrl+C, Ctrl+W,
Option as Meta) always reach the terminal.

On Windows and Linux the key hints beside the sidebar's rows, the tabs and
the Inspector stay out of the way until you want them: a row shows its
key while the pointer is on it, and holding Ctrl for a moment shows every
key at once, the tabs' Ctrl+Shift+1–9 among them. On macOS they are always
shown.

⌘W closes the tab in front, never the window: the macOS menu's File →
Close Tab holds it, and asks first about a running agent or shell just as
the tab's × does. With the Dashboard in front it does nothing. Window →
Close Window (no key), the window's red button, ⌘H and ⌘M still put the
window away. Off macOS Close is Ctrl+Shift+W, since Ctrl+W is the shell's
delete-word.

**Composer (optional).** Settings → Look & input → Terminal → *Composer: type in a box
under the agent* puts a message box under the terminal of every agent
Caprock started. Enter sends the message (several lines arrive as one),
Shift+Enter starts a new line, Esc goes back to the terminal, and ↑ ↓ on an
empty box bring back what you sent before. `/` and `@` open the command and
file pickers, *Saved* puts a saved prompt in the box, and a pasted image goes
into the agent's prompt as in the terminal. While the agent works, a message
waits in the queue and the box says so; the waiting messages show above the
box, with Edit, Cancel and Send now, as in the chat; when the agent asks for permission,
the box tells you to answer in the terminal. It is off by default, and with
it off nothing about the terminal changes; the box's ⋯ menu turns it off
again. Sessions started in another terminal never get one.

The interface size lives in Settings → Look & input → Appearance (100, 110, 125 or 140%),
and the app opens at 110%. It zooms the whole window natively, terminal
included, so text stays sharp and clicks land where they should. In a
browser the browser's own zoom does the same job, so the setting is the
app's alone.

### After an update

When the daemon is updated while a window is open — the app replaces its
daemon after an upgrade, or `brew upgrade` restarts it under a browser tab —
the page reloads itself onto the new version as soon as it reconnects, on
the screen it was showing. What you typed in a terminal is kept: it lives in
the session, not in the page. If a sheet is open with text in it, the page
does not reload under you; *Reload — Caprock was updated* appears in the
status strip (in a browser, in the header) instead, for when you are done.

The *New agent* sheet needs no mouse. It opens on the Project search, with
the current project first: Enter keeps it and a second Enter starts. Type any
part of a name and the list narrows to your projects, the folders you worked
in recently and the repositories under your default folder, two levels deep;
↑ ↓ and Enter pick, Esc closes the list (a second Esc the sheet). A folder or
repository that is not a project yet is added when you pick it. Tab and
⇧Tab walk Project, Where, Agent, Model, Permissions, First message, Cancel
and Start; ↑ and ↓ change a choice in place (Space still opens the list);
⌘↩ (Ctrl+Enter off macOS) starts from anywhere in the sheet, the selects
and the first message included, and Esc cancels. The footer names these
keys, and the Start button carries its own. Focus moves only when you move
it: nothing that updates behind the sheet takes it from the field you are in.

## Outside the window

- **Menu bar** (a tray icon on Windows and Linux). On macOS a click on the
  icon opens a small panel under it without leaving the app you are in: what
  needs you first (a permission prompt with **Approve** when the whole
  request fits on the panel, else **Deny** and *Review in Caprock*; then
  sessions whose turn ended), then what is running with its cost, today's
  spend, and the Claude and Codex 5-hour and 7-day windows with when they
  reset. Click a session to open it in the window; Escape or a click
  elsewhere closes the panel. Sessions whose turn ended asking nothing are
  listed apart under *Done · nothing needed*. A right click shows the menu:
  the same figures, the sessions that need you (each with why: *permission*,
  *question*, *plan*, *error*, or *question?* when Caprock guessed it from
  the last message), a *Done, nothing needed* submenu, *Show Caprock* and
  *Quit*. On Windows and
  Linux the menu is the whole tray. On macOS the sessions waiting on you
  are named beside the icon (*2 waiting*), and a plan window joins them,
  named, once it is 80% full (*2 waiting · 5h 86%*).
- **Badge.** The Dock icon (a dot on the Windows taskbar) counts the sessions
  that need you — a permission prompt, a question, a plan to approve, a turn
  that stopped on an error, or a last message that asks you something: the
  popover's *Needs you* — and clears when none do. A session that finished
  and asks nothing is *Done* and is never counted.
- **Global shortcut.** ⌃⌥⌘C on macOS, Win+Alt+C on Windows and Linux, brings
  the window up from any app, and hides it when it is already in front.
  Change it or turn it off in Settings → Look & input → *Global shortcut*. Wayland does not
  give apps global shortcuts; the tray's *Show Caprock* still works there.
- **Folding dashboard panels.** Click a panel's title (the arrow beside it)
  to fold it down to the title, and again to bring it back; Caprock remembers
  each one. On Home, *fold to icons* turns the agents' cards into one line of
  characters with their shares.
- **The version in the status bar.** Click it to see whether an update is
  out and when Caprock last checked, update in one click (sessions keep
  running) or copy the command, read the first lines of what changed, or
  check now. An accent dot beside the version means an update is out.
- **Keeping the computer awake.** While an agent is working or waiting for
  your approval, Caprock stops the computer from falling asleep for
  inactivity, and lets it sleep again once nothing works (or after half an
  hour without a word from a session). The screen can still turn off, and
  closing a laptop's lid still sleeps it. In the status
  bar *awake* with a cup, in colour, says it is happening, and *may sleep*,
  faint, that it is not; click it to see why and to switch the mode. Settings → Devices → *Keep awake* turns it off or keeps the
  computer awake for as long as Caprock runs. On Linux it needs
  `systemd-inhibit`.
- **Closing the window.** On macOS Caprock stays in the menu bar; ⌘Q quits.
  On Windows and Linux closing quits. Quitting never stops the daemon or a
  session.

## 2nd Brain

The few answers worth keeping, kept as a graph: ideas, decisions, findings
and open questions, each linked to its project and topics and to the moment
in the session it came from. It remembers what your agents learn and hands
it to your next Claude Code session; other agents can read it through
[`caprock mcp`](mcp.md). Open it from *2nd Brain* in the dashboard's screen row, or from
the 2nd Brain block in the app's sidebar.

- **Drop an answer in.** Under any answer on the Memory screen, in a
  session's Answers tab, or under a reply in the chat view, press **Drop into
  2nd Brain**. Caprock reads the answer from its own record, so the memory knows
  its session, project and time; its first line becomes the title.
- **Add a line of your own.** ⇧⌘H (Ctrl+Shift+H on Windows and Linux), or ⌘K
  → *Add to 2nd Brain…*: type it, pick Idea, Decision, Finding or Question, name
  topics if you like, and ⌘↩.
- **See it as a graph.** The 2nd Brain screen opens on the graph: your memories
  and the topics and projects they hang off. Drag to move, scroll to zoom,
  double-click to fit, click a dot to open it; *List* shows the same as
  rows. In the app's sidebar, the 2nd Brain block below your projects is
  one quiet row with what it is doing; unfolded, it shows your newest thirty
  memories as a small copy of the screen's graph (a new memory flashes at
  its place as it is kept), so opening the screen shows the same picture,
  larger. While it is empty it is a small card with
  **Start building**, which asks in place before anything is read (your own
  `claude`, on this computer, within the daily limit, starting with your
  last 14 days of sessions; **Turn on** to say yes), and once on it says what it is doing — how many sessions are
  waiting, or that it is reading — until the first memories arrive.
- **Find and tidy.** Search, pick a project or a span; open a memory to edit
  its title and summary, pin it, link it to a topic, jump to the session it
  came from, or delete it.
- **Let it build itself.** The 2nd Brain screen asks
  once whether to build it automatically; Settings → 2nd Brain switches it
  later. When a session has been quiet for ten minutes, Caprock asks your own
  `claude` (a small model, Haiku) to pick out what it decided and found, and
  keeps those as memories linked back to the moment they were said. Short
  sessions are skipped, reads stop at a daily token limit you choose (100k,
  300k or 1M), and *Build from my last 30 days* shows an estimate of how many
  sessions and tokens that is before it starts. Only sessions from the last
  14 days are read, newest first; older ones are left unread, and the
  2nd Brain screen counts them in one line with **Read them too** (also a
  switch in Settings) for reading them as well, within the same daily
  limit. These reads use your Claude
  plan like any other `claude -p` call; they do not show up as sessions and
  do not run your hooks.
- **Choose what reads.** Settings → 2nd Brain → *Read with* picks the agent:
  Auto, Claude Code, Codex, Cursor or Gemini CLI. Or **Your own API**, so the
  reads spend none of your coding plan: any OpenAI-compatible address
  (DeepSeek, OpenRouter, a model server on this computer), a model there and
  your key. *Save and read with it* checks at once that it answers. The daily
  token limit holds there too; what those tokens cost is between you and the
  provider, and Caprock shows no price for them. Auto never picks it.
- **Not everything is worth keeping.** A session a scheduled job starts
  through Caprock's API can say so (`"automation": true` on
  `POST /v1/agents`): 2nd Brain never reads it and hands it nothing.
  Settings → 2nd Brain → *Never read these folders* does the same for
  every session in a folder you name — it is skipped unread, and that
  folder's project stays out of the graph, search and what new sessions are
  handed unless you open the project yourself. Nothing already kept is
  deleted.
- **New sessions draw on it.** When Claude starts in a folder and is handed
  where the last session left off, it also gets up to five of that
  repository's memories, pinned ones first.
- **Free.** All of it: every memory you keep, and the automatic build once
  you say yes. No licence is needed for any of it.

**Privacy.** 2nd Brain lives in Caprock's database on this computer, and
nothing in it is sent to Caprock. Dropping memories in by hand sends nothing
anywhere. Building it automatically is off until you say yes: then a finished
session's prompts and answers go to your own `claude`, which sends them to
Anthropic under your login, the place the session itself already went. With
another agent or your own API chosen under *Read with*, they go there instead;
the line under the switch names the place.

## Notifications

When an agent stops on a permission prompt, the app shows a notification
naming the project, the session and what it wants to do: `Bash: go test
./...`, the file an edit would change, or the question it asked. Nothing is
shown for the session you are already looking at. A turn that ended on a
question reads *❓ Needs your answer*, one that failed *⚠️ Stopped: rate limit*;
a turn that ended asking nothing is *Done* and shows no notification. One
switch in Settings, *When a session needs you*, covers them all.

A permission prompt in an agent Caprock started that nobody has answered
after 2 minutes is shown once more, as *⚠️ Still needs approval*, in place of
the first. Answer it anywhere and the reminder does not come.

On macOS the notification carries buttons:

- **Approve** answers *yes* to that prompt, without bringing Caprock forward.
  It is offered only when the notification shows the whole request, on one
  line and uncut. A longer command offers **Open in Caprock** instead, so you
  read it in the session's terminal before answering.
- **Deny** answers *no*.
- A click on the notification opens the session. Its terminal shows Claude
  Code's own prompt, and Caprock's approval card sits under it, naming the
  tool and the full command.

The card answers from the keyboard, with focus in that session's terminal
too: **Y** for *yes*, **A** for the "don't ask again" option when the prompt
has one, **N** for *no*. In the terminal, Enter and Esc answer Claude Code's
own menu, which means the same *yes* and *no*; with focus off the terminal
they press the card's buttons. Before pressing anything, Caprock reads the menu on the
session's screen and picks that option's own number. If the option is not on
the prompt, it types nothing and asks you to answer in the terminal. When
several prompts wait — a subagent's among them — the card shows the one on
screen and how many more are waiting.

A notification never offers "always allow", because that would write a rule
to your settings. If the prompt was answered in the meantime — in the
terminal, on the card, from the phone — the button does nothing and says
*Already answered*, and the notification is taken away when the prompt goes.
macOS asks once whether Caprock may send notifications.

On Linux the notification has Approve and Deny too where the desktop's
notification server draws actions, and a click opens the
session. On Windows a notification has no buttons; a click opens the session
with its Yes and No buttons.

Settings → Devices → *Desktop notifications* has that one switch, on until you turn
it off. It is separate from the Telegram alerts in
[Phone alerts](phone.md#hear-about-it-on-your-phone--and-answer-from-telegram), which stay off until
you turn them on.

With the plan-window stop on (Settings → Agents → *Pause at the plan limit*), a
notification names the sessions it paused and the time they resume, and a
second one says when they have. These come whenever the stop acts; there is
no switch for them. See [Costs and limits](costs.md#spend-controls-gemini-and-the-weekly-report).

## GitHub

Settings → **GitHub** connects your account. Caprock then talks to
`api.github.com` from the daemon; the token never reaches the page or your
phone. Nothing is sent to GitHub until you connect. Besides
`api.github.com`, and never with your token: when you open a failed CI job
on the Pipeline page, the job's log is downloaded from the signed address
GitHub points to on its log storage; while Home's CI/CD section is open, the
daemon reads `www.githubstatus.com`'s public status at most every five
minutes; when GitHub can't be reached, it reads the same status page to say
whether GitHub or your connection is at fault, and every five minutes if you
tick *Watch GitHub Status* in that line; and the Pipeline and the CI/CD section show pull request
authors' pictures from `avatars.githubusercontent.com`, loaded by the page
with no referrer.

**Connecting**, easiest first:

- **Use my GitHub CLI login.** If `gh` is installed and logged in, Caprock
  asks `gh auth token` whenever it needs the token and never writes it down.
  Disconnecting leaves your `gh` login alone. Missing a scope? Run
  `gh auth refresh -s repo,read:org`.
- **Paste a token.** A fine-grained token with *Contents* and *Pull
  requests* read and write, and *Commit statuses*, *Checks* and *Metadata*
  read, on the repositories you want; or a classic token with `repo` and
  `read:org`. Caprock checks it with GitHub before keeping it — in your
  macOS login keychain, or a file in the data directory only you can read
  (on Windows and Linux, or when the keychain is unavailable; Settings says
  so).
- **Sign in with GitHub**, once a Caprock OAuth app is configured (below):
  Caprock shows a code, you enter it on github.com and approve.

Connected, the section shows the account, the scopes, a health line (when
GitHub last answered, requests left this hour, a rate-limit pause, the last
error word for word), *Tell me when CI fails or a review arrives*, and
**Disconnect**, which removes only the token Caprock kept.

**What it does:**

- **Clone from your repositories.** ⌘O → *Clone*, and *Start work → Clone*
  on the phone, list your repositories and your organizations'; search by
  name, pick an owner, *More…* for the next page. Picking one fills the
  address; you can still paste any other.
- **Put a project on GitHub.** In a project with no remote, the Changes view
  offers **Create a GitHub repository…**: private unless you untick it,
  under you or an organization, set as `origin`, and pushed.
- **Open a pull request.** In a worktree's Changes view, **New pull
  request…** fills the title and description from the branch and its
  commits (or the agent's summary), against the default branch, with a
  *Draft* switch. A branch not on GitHub yet is pushed first, with your own
  git credentials. Then the link.
- **Follow it.** The Changes view shows the pull request's checks (the
  failing ones by name), reviews and whether it can be merged; the sidebar
  shows a pull-request icon on the worktree, green, amber or red. Caprock
  reads each repository at most once a minute, less often while nothing
  changes, and right after you push. With the switch on, the app notifies
  you when a check fails or a review arrives. Failing checks and a pull
  request that conflicts with its base have **Fix with agent** (see
  [Fix with agent](#the-window) above).
- **Start an agent from an issue or a pull request.** In *New agent*, for a
  project on GitHub, click *From a GitHub issue or pull request…* (or ⌘K →
  *New agent from issue…*) and pick one of the open ones; type to search by
  number, words, author or label. An issue fills in a new copy named after
  it (`issue-123-short-slug`) and a first message with its title, link and
  text. A pull request does the same and starts the copy at the pull
  request's latest commit, fetched with your own git credentials — from a
  fork too — so the agent can review it or carry on. Change anything before
  *Start*; attempts, `.worktreeinclude` and the setup command work as
  usual. The copy is on a branch of its own (`caprock/pr-13-…`): pushing it
  opens a new branch on GitHub, not the pull request's, so to add to that
  pull request push to its branch yourself.
- **From the phone** you can read all of it; a phone you let control
  sessions can also open a pull request. Connecting, disconnecting and
  creating repositories happen on the computer.

### Turning on "Sign in with GitHub" (for the maintainer, about 5 minutes)

The device flow needs an OAuth app registered once; its client id is public
and there is no secret on anyone's machine.

1. On github.com: **Settings → Developer settings → OAuth Apps → New OAuth
   App** (or the organization's *Developer settings*, to own it there).
2. *Application name* `Caprock`, *Homepage URL* `https://caprock.dev`,
   *Authorization callback URL* `https://caprock.dev` (the device flow does
   not use it, but the form requires one). **Register application**.
3. On the app's page tick **Enable Device Flow** and **Update application**.
   Do not generate a client secret; Caprock does not use one.
4. Copy the **Client ID** (`Ov23…` or `Iv1.…`).
5. Put it in the data directory's `config.json` (`~/Library/Application
   Support/caprock` on macOS unless you moved it) as
   `"github_client_id": "<client id>"`, then restart the daemon
   (`caprock down && caprock up`, or quit and reopen the app). To ship it to
   everyone, make it the default in `internal/config` instead.

Settings → Apps & alerts → GitHub then shows **Sign in with GitHub**. The app asks for
`repo` and `read:org`. An organization with OAuth app restrictions must
approve the app before its private repositories show up.

## Where your keys are kept

Caprock keeps four kinds of credential, and none of them is in
`config.json`, its database or a log. Settings shows only a hint (`sk-…1a2b`)
and says under each field where it is; the (i) beside it explains the rest.

- **DeepSeek and OpenRouter API keys, Telegram bot token, a pasted GitHub
  token.** On macOS, your login keychain (items `dev.caprock.deepseek`,
  `dev.caprock.openrouter`, `dev.caprock.telegram`, `dev.caprock.github`; you
  can see them in Keychain Access). On Windows and Linux, or if the keychain
  refuses, a file only your user can read in the data directory:
  `deepseek-api-key`, `openrouter-api-key`, `telegram-bot-token`,
  `github-token`.
  The data directory is `~/Library/Application Support/caprock` on macOS,
  `%AppData%\caprock` on Windows and `~/.config/caprock` on Linux.
- **Mail passwords.** Your system keychain: the macOS login keychain, Windows
  Credential Manager, or the Secret Service on Linux; without one,
  `mail-secrets.json` in the data directory, readable by you only.
- **What each is sent to.** The DeepSeek key goes only to `api.deepseek.com`,
  from the environment of a session you start on DeepSeek; the OpenRouter key
  only to `openrouter.ai`, the same way. The bot token goes
  only to `api.telegram.org`. The GitHub token goes only to `api.github.com`.
  A mail password goes only to the mail servers you entered. With Mail's AI
  on, mail text goes only to the AI provider chosen in Mail's settings.
  Nothing goes to Caprock.
- **Backups.** Time Machine backs up the login keychain encrypted; it reaches
  iCloud Keychain only if you move an item there yourself. A key in a file is
  backed up like any other file in your home folder.
- **Removing one.** Remove (Disconnect for Telegram and GitHub, Remove
  account for Mail) deletes it from the keychain or the file. To make a key
  useless everywhere, revoke it where it was made: DeepSeek's API keys page,
  `/revoke` to @BotFather, GitHub's token settings, your mail provider's app
  passwords.

A key that an older Caprock wrote to `config.json` is moved to the keychain
or the file the next time the daemon starts, and removed from `config.json`.

## Updates

When a newer Caprock is out, a card in the bottom-right corner says so,
once per version: **Update and restart**, *What's new*, or **Later**. The
status strip keeps **Update to vX.Y.Z — Restart** for when you are ready. One click downloads it (with progress, while you keep working),
checks its signature, installs it and restarts the app. Everything comes
back as it was: every session keeps running (their terminals live outside
the app, and the app moves its daemon onto the new version without ending
them), the same tabs in the same order with the same one in front, splits
and their sizes, the sidebar, the window's size and place, each terminal
scrolled where you left it, and anything you had half typed into an agent. The ▾ beside it
shows what is new, or **Not now** to hide that version.

The card folds away: the chevron in its corner, or Esc while you are in it,
hides it and the download goes on in the status strip as a short item —
*↓ 0.149.0 · 22%* with a thin bar, then *0.149.0 ready · Restart*, or the
failure in the warning colour. Click the item to bring the card back; it does not come
back by itself, and a newer version starts with the card open again.

For a few minutes after a release, Caprock can know a new version is out
before the app's own update for it is published. Then the version panel says
*vX is being prepared* rather than offering an older update, looks again by
itself every couple of minutes, and offers **Update to vX** once it is
ready.

- **Checking.** On its first launch the app asks once, on its welcome
  screen: **Check for updates**, on unless you switch it off (an app that
  found Caprock already running asks *Check for updates automatically?*
  instead). With it on, Caprock asks caprock.dev, which reads GitHub, for
  the newest version number (or GitHub itself, when caprock.dev does not
  answer) every 15 minutes, soon after the computer wakes, and when you
  come back to the window if it last asked ten minutes ago or more — so a
  new release shows within minutes. Nothing about you or your work is
  sent; caprock.dev counts how many copies check each day, without keeping
  your IP address. Settings →
  *Updates* turns it off again and has **Check now**. With it off, nothing
  is checked until you ask: **Caprock → Check for Updates…** on macOS,
  **Check for Updates…** in the tray menu, *Check for updates* in the
  command palette (⌘K), or **Check now** in Settings → Updates & privacy → *Updates*. A check
  you ask for always answers at the bottom right, beside the version:
  *Checking for updates…*, then *Caprock is up to date* (gone after a few
  seconds), **Update to vX — Restart** in amber, or, when GitHub could not
  be reached, *Couldn't check for updates* with **Retry**. The check in the
  background says nothing unless there is a new version.
- **Ask me, or Update automatically.** Settings → Updates & privacy → *Updates* → *New version*
  chooses what happens when one is out. **Ask me** (the default) is the card
  above. **Update automatically** — also *Always update automatically* on
  the card — downloads it in the background and restarts into it only when
  no agent is working or waiting for your answer in any tab, you have left
  Caprock alone for two minutes, and nothing you typed into a text field is
  waiting to be sent. Until then it waits and looks again. Ten seconds
  before the restart a card says *Updating to vX in 10 s*, with **Not now**
  (that version waits an hour) and **Restart now**; pressing a key or
  clicking anywhere else also calls it off until the next quiet moment.
  After the restart one line says *Updated to vX · What's new*. Sessions and
  tabs come back exactly as after a click on Update.
- **What is sent.** The automatic check asks GitHub which release is the
  latest. *Update* and *Check for Updates…* also fetch the release's
  `latest.json` and, when you update, the new app from GitHub's release
  downloads; with **Update automatically**, the app fetches those two by
  itself once the check finds a newer version. None of these carries anything about you or your work: no
  account, no identifier, not even your version.
- **What is checked.** Every update is signed with Caprock's release key,
  and the app installs nothing whose signature or version does not match.
  If something fails, the strip says *Update failed* and why, with **Try
  again** and the release page; the running version is left as it was.
- **Where the app updates itself.** The macOS app (from the `.dmg` or
  Homebrew), the Windows installer and the Linux AppImage. On macOS, move
  Caprock to Applications first: run from the disk image it cannot replace
  itself and says so. A Homebrew cask install updates itself too, and `brew
  upgrade` leaves it alone.
- **Where it does not.** The `.deb` and `.rpm` packages belong to your
  package manager: download the new `Caprock-Linux.deb` or
  `Caprock-Linux.rpm` from the
  [release page](https://github.com/dspv/caprock/releases/latest) and
  install it the way you installed the first. The app tells you which.
- **The daemon from Homebrew or Scoop** keeps its own upgrade command
  (`brew upgrade caprock`, `scoop update caprock`); the app never replaces a
  daemon it did not install.

## A question from Caprock

Caprock cannot see who uses it, so after you have used it on two different
days it may show one short strip at the bottom of the window: a question
about a feature it is considering (running Hugging Face models on your
computer, or one other). At most one a
day; it waits until you stop typing, never appears while a session is
waiting for a permission answer, and never covers a terminal.

- **2nd Brain.** The strip used to offer it ahead of its arrival; it
  has arrived, free for everyone (see [2nd Brain](#2nd-brain)), so
  the strip no longer shows it.
- **Answering a question.** Two one-click questions and an optional email,
  if you want to hear when it is ready.
- **What is sent, and when.** Nothing, until you press **Send**. Then
  Caprock sends your two answers, which question they answer, and your email
  if you added one, to caprock.dev. Nothing else: no identifier, nothing
  about your sessions, projects or usage, not even Caprock's version.
- **Saying no.** *Not interested* or × sends nothing.
- **How often.** An answered strip never comes back. The Hugging Face
  question is shown at most twice, the others once.

## macOS privacy prompts

macOS asks before a program reads your Desktop, Documents or Downloads
folder, your Music or Photos library, or a network or removable volume
(System Settings → Privacy & Security). With the app, a program in a
Caprock terminal — Claude Code, Codex, a shell — asks as **Caprock
Terminal**, the helper app Caprock's terminals run in, the way a program in
Terminal asks as Terminal. It is signed with Caprock's Apple Developer ID,
so one answer covers every terminal and lasts across updates of Caprock and
of the agents. (Claude Code installs each version at its own path, and
macOS forgot an answer given to `claude` at every update.) With Homebrew
alone each program asks in its own name, such as "claude". Caprock itself
asks only for a folder you open in it, and for
Desktop, Documents or Downloads when a session runs there (it reads up that
folder to group the session under its repository). It never reads your Music
or Photos library, cloud storage or a volume in the background.

- **What to allow.** Allow the folders your projects live in, or the ones
  you ask an agent to read. Saying no does not break Caprock; that session
  just cannot read that folder.
- **A session refused a folder without asking.** macOS does not always
  ask: in 0.197.0 sessions were refused Downloads with "Operation not
  permitted" and no prompt. When a terminal shows that refusal for
  Desktop, Documents, Downloads, iCloud Drive, cloud storage or a drive, a
  line under it names the folder and the entry to switch on, as System
  Settings lists it (usually **Caprock Terminal**), and **Open Settings**
  opens System Settings → Privacy & Security → Full Disk Access and shows
  that program in Finder, so you can drag it into the list if it is not
  there. Switching on its Downloads (or other folder) entry under **Files &
  Folders** is the narrower choice when it is listed there. Nothing opens
  until you click.
- **An image dragged from a guarded folder** (Downloads, Desktop,
  Documents, iCloud Drive) into a terminal in the app is copied into
  Caprock's paste folder first, so Claude Code attaches it as `[Image #N]`
  even when the session itself may not read that folder. Other files are
  typed where they are, so an agent edits your file, not a copy.
- **Sessions started before this change** keep asking the way they did
  (as `claude`, the shell, or "caprock" for the oldest) until they end.
- **Asking again after an update.** The app is signed with Caprock's Apple
  Developer ID, which stays the same from release to release, so updates
  keep your microphone and folder answers. macOS stores each answer with the
  signature of the program that got it, and the first release signed this
  way does not match the self-signed certificate earlier releases used: on
  its first launch Caprock asks one last time for the microphone and for
  each folder it was allowed before (as the switch to Caprock's own
  certificate did earlier; the oldest releases asked after every update).
  Answers you gave `claude` or `codex` are theirs and stay; notifications
  and the passwords Caprock keeps in your keychain are not affected. The
  `caprock` Homebrew formula's daemon, when it is the one running, still
  asks once per release.
- **Why there are several "caprock" entries without an icon.** Each entry
  is a `caprock` binary at a different place: older Homebrew releases
  (Homebrew keeps each version at its own path), the app's daemon, and
  development builds. The app now runs one daemon from one place
  ([details](install-app.md#the-first-launch)), so a new release replaces
  its entry instead of adding one. Old entries do no harm; to tidy them,
  select one and press **−** under the list. If a session asks again, allow
  it.

### Dictating into the chat

In the app, the chat's message field and the composer under a terminal have
a microphone. **Hold it, speak, and let go**: what you said is in the field,
not sent yet — read it, fix a word, press Enter. A quick click starts
listening instead, and a second click stops it. The words appear as you
speak. It works the same for every agent: Claude Code, Codex, Cursor and
the rest.

The chip beside the microphone (**EN**, **RU**…) is the language it listens
for; click it to switch, or to pick another. On a Mac, recognition runs
with Apple's on-device speech recognition: no audio or text leaves it. A
language your Mac cannot recognise by itself is refused with a line that
says so, rather than sent to Apple; adding it under System Settings →
Keyboard → Dictation may make it available.

You can talk for as long as you like: it keeps listening through pauses
until you let go or click. **Esc** cancels: the field goes back to what it
held before, and *Put the words back* returns them if you did not mean to.

The first time, macOS asks whether Caprock may use the microphone and
speech recognition. If you let go of the button while it asks, Caprock
starts listening once you allow it and keeps going until you click the
microphone. If you said no, allow Caprock in System Settings →
Privacy & Security → Microphone and → Speech Recognition. A browser tab
does not have this microphone.

#### On Windows and Linux

Windows and Linux have no speech recognition that works without the
internet, so the app brings its own: [whisper.cpp](https://github.com/ggml-org/whisper.cpp),
running inside Caprock on your processor. It needs a voice model, which
you download once under **Settings → Look & input → Voice input**:

- **Accurate** (small, 191 MB, recommended) is the one to pick for
  Russian and English.
- **Fast** (base, 149 MB) finishes sooner and uses less memory, but misses
  more words, Russian ones most.

**Download voice model** fetches the file from huggingface.co, where the
whisper.cpp project publishes its models, and checks its SHA-256 against
the copy built into Caprock; a file that does not match is deleted.
Nothing else is sent, before or after, and your voice never leaves the
computer. The download shows how far it is and can be cancelled; once
installed, the same place shows where the file is (`%LOCALAPPDATA%\dev.caprock.app\voice\`
on Windows, `~/.local/share/dev.caprock.app/voice/` on Linux), with **Show
in folder** and **Remove voice model**. Until it is in, the microphone in
the chat says so and links there.

Then the microphone works as on a Mac, with one difference: the words
arrive a sentence at a time, after each pause, rather than word by word.
When you let go, the line reads *Finishing…* for a few seconds while the
last sentence is recognised. The model is loaded when you press the
microphone and dropped a minute after you last used it. If Windows says
Caprock may not use the microphone, allow it in Settings → Privacy &
security → Microphone. Voice input needs a processor with AVX2 (Intel from
2013, AMD from 2015); on an older one the microphone is not shown.

### Voice mode and the microphone

An agent's voice input (Claude Code's `/voice`) records from the
microphone, and macOS asks once before it can. With the app, the prompt
names **Caprock Terminal**, the small helper every Caprock terminal runs in:
choose **Allow** once and every program in a Caprock terminal — Claude
Code, Codex, a recorder you run in a shell tab — can record, and the answer
stays across updates of Caprock and of Claude Code. Terminals run from a
copy of the helper that an update leaves in place, so a terminal left open
through an update keeps its microphone. A terminal opened before the update
that brought this (or before the helper itself) can still lose it: restart
that session, or open a new one, for voice. With Homebrew alone (no app),
the prompt names the program itself, such as `claude`.

If an agent says "No audio detected from microphone" and no prompt
appeared:

- **Update Caprock.** Releases before this fix signed the app and its daemon
  without the right to ask for the microphone, so macOS refused silently.
  After updating, open the app once so it moves its daemon onto the new
  build.
- **Start a new session** for voice. A session that was already running
  keeps the program that started it; a new one runs in Caprock Terminal.
- **Check System Settings → Privacy & Security → Microphone.** If Caprock
  Terminal, `claude`, `caprock` or Caprock is listed and switched off,
  switch it on. The first
  update to a release signed with Caprock's certificate asks once more;
  after that your answer stays across updates
  ([why](#macos-privacy-prompts)).
- **Homebrew without the app.** The formula's `caprock` is not signed with
  the hardened runtime, so nothing stops the prompt; it names "caprock".

## Your other computers

Agents can run on another computer — a Windows PC, a Mac mini, a server —
while you start and watch them from this one. **Settings → Devices → Computers**
lists your computers, one big row each — its name, *this one* for this
computer, a dot and one word (*running*, *online*, *offline*, *waiting*) —
with the rest of each under its **More**.

- **+ Connect a computer** opens one screen, the same on both computers:
  *This computer's code* in big type, like `K7Q·4MZ·8PX`, and under it
  *Type this code on your other computer*. One code, typed once: read it on
  one computer and type it on the other (there, *The other computer is
  showing a code?* opens the field), and press **Connect**; each then says
  *Connected to <the other>*. A computer already linked with others adds the
  new one; between two new ones, the one showing the code does, unless the
  other was opened with *I use Caprock on another computer* (its first-open
  answer, which opens this same screen). The two check the code between
  themselves, so the relay cannot use it; it works once, for 15 minutes,
  three wrong tries end it, and a new one shows by itself. The **+** beside
  *Computers* in the sidebar opens the same screen.
- **Each linked computer** says under **More** whether it is ready —
  online, its agent, signed in, its projects, OS and memory — with **Start
  an agent there**, or the one step it still needs, and **Open**, **Rename**,
  **Move to Servers** and **Disconnect**.
- **Advanced**, at the section's foot: bringing your Git and GitHub sign-ins,
  one 2nd Brain across your computers, and **Run agents here for another
  computer** — a checklist of what this computer still needs (Git, Claude
  Code or Codex, its sign-in, a project, the link), each with one button.
  **Install** and **Sign in** open a terminal tab with the command typed;
  you press Enter, nothing installs by itself. The list ticks itself and
  Home shows what is left until then. Linking by a pasted link is there too.
- **Settings → Devices → Servers**, right under it, holds servers apart from your own
  computers: **Get a ready server**, **New server** (your own provider, or
  *I already have a server* over SSH), and the servers you linked.
- **Or with one key** (*Use a key instead* under the Connect screen's
  **Advanced**, for a
  Caprock too old to show a code), on your laptop: tick what the new
  computer needs — Git, Node.js, the GitHub CLI and Python, installed for
  that user only (no administrator prompt on Windows); your Git and GitHub
  sign-ins; *I accept Claude Code's bypass warning there*, only if you tick
  it; repositories to clone — then **Add with a key**. On a Windows PC you
  paste one PowerShell line once: it installs Caprock and joins. Your
  laptop then sets the PC up by itself; the PC's terminal prints each step
  and ends *Done. You can close this window; the rest is on the main
  computer.*, and the PC's page on your laptop shows the same steps live.
  A terminal already open there needs reopening to see the new tools.

Right-click a computer in the sidebar to **Rename** it. Over SSH, `caprock
setup` prints the same checklist and `caprock setup --link` the link. The
whole walk-through, what to check and how the relay works:
[Run agents on another computer](machines.md).

## Use Caprock on your phone

Your phone opens the same Caprock in its browser and keeps it on the home
screen like an app — on any network, Wi-Fi or mobile data, with nothing to
install. On an iPhone you can use the app instead: Caprock for iPhone is
free on the App Store (<https://apps.apple.com/app/caprock/id6827747312>;
the same link is under **Connect a phone** in Settings → *Use on your
phone*), and it scans the code from **Pair with your Mac**. Either way the
phone reaches this computer through an encrypted relay that passes bytes it
cannot read
([how it works](phone.md#from-anywhere-through-an-encrypted-relay)).

1. **Open it.** In the app, click **phone** beside *Settings* in the
   sidebar (or open Settings → Devices → *Use on your phone*). The first line answers
   whether a phone is connected: *iPhone · Safari is connected and can
   control sessions · seen 2 min ago*, or *No phone connected yet.* When
   something is in the way it says so there, with the one button that fixes
   it.
2. **Connect a phone.** Press **Connect a phone**. The tick under it, *It
   can control sessions*, is on by default and remembered on this computer:
   the phone can then start agents, type into sessions, approve and stop
   them as soon as it connects. Untick it for a phone that should only look.
   With access from anywhere off, a line under the button says the press
   turns it on for this computer and keeps it on (the off switch is under
   **How it works**). A QR code appears with one line: *Scan with your
   phone's camera. Works once, 4:43 left.* Point the phone's camera at it
   and tap the link: Caprock opens and connects by itself. **New code** and
   **Cancel** sit under it.
3. **Check the first line.** It turns from *Waiting for your phone to scan
   the code…* to the phone's name and what it can do; a phone that can only
   view gets **Allow control** beside it. The phone opens on a
   short **Ready** card: connected to this computer, whether it can type
   (and, if not, where on the computer to fix it — the card notices by
   itself), the install button, and **Open sessions**. The card comes back
   only while the phone cannot type, until you close it.
4. **Optional: install the app, once.** On Android, in Chrome, press **Install the
   Caprock app** on the page (or **Install** on the line under the
   machine's name); the button is there only while Chrome says Caprock is
   not installed, so it never adds a second copy. Opened in a browser tab
   later, the page says *Caprock is on your home screen* instead. A new
   version of the page updates the installed app in place. On an iPhone, in
   Safari: **Share** → **Add to Home Screen**; the home-screen app keeps
   its own storage there, so paste the link into it once (**Copy link** is
   under **How it works** while the code is up). On
   Android the app and Chrome share the pairing.

**When the phone cannot reach the computer**, it never just says
*Connecting…*: the page says why and what to do — at once when the phone
has no network or its pairing was refused, after five seconds otherwise —
and keeps trying by itself (after 1, 2, 4, 8, 15, then every 30 seconds,
and at once when the phone comes back to the page or onto a network). Under
the headline a line counts down to the next try (*Next try in 8 s · attempt
4*), and **Retry now** under it tries at once:

- **No internet on this phone**: the phone has no network at all. It
  reconnects by itself when the network is back.
- **Can't reach the relay**: the phone has a network but cannot reach
  relay.caprock.dev or m.caprock.dev. A VPN, or a network that blocks
  either address, is the usual cause.
- **Your computer isn't answering**: the relay has no connection from the
  computer (asleep, off the internet, or Caprock not running: wake it and
  open Caprock), or reached it and got no reply, the usual sign of a
  computer that went to sleep or a Caprock restarting.
- **This phone was removed** (in Settings → Devices → Use on your phone) or **Pair
  this phone again** (the computer's keys were reset): the only two that
  offer **Pair again** instead of a countdown.

**Details**, folded under each of these, lists the last error with the
relay's code, when it happened, the last try and the last time the phone
was connected: worth a screenshot when asking for help.

**Getting back to a paired phone.** Closed the tab, and do not remember the
address? Open **m.caprock.dev** on the same phone, in the same browser: it
is still paired and connects by itself. Settings → Devices → Use on your phone → **How
it works** says so, and **Show the address as a code** shows a QR code of
the address (the address only, which pairs nothing) — and, with a Telegram
bot set up, **Send the link to my phone** sends it to your Telegram chat
through your own bot. To keep it one tap away: Share → **Add to Home
Screen** on an iPhone, ⋮ → **Install app** in Chrome on Android. A browser
that holds no pairing — cleared storage, another browser, an iPhone's
home-screen app before you paste the link once — says *This browser isn't
paired* and where to pair.

A paired phone stays paired. A dropped connection, a restarting computer or
relay, the phone asleep or offline, or a computer on an older Caprock never
send it back to pairing: the page says *Pair again* only once the computer
has turned the phone away on two separate connections (removed), or refused
its handshake three times in a row (new keys after `caprock remote reset`).
Even then it keeps checking once a minute and comes back by itself if that
was wrong.

**Retry** tries at once; **Pair again** shows the three steps and a box for
a copied link. Opening a pairing link whose code was already used (the
camera, then the app) goes straight back to the pairing that worked.

The phone appears under *Your devices*, one row each: its name, *Can
control* or *View only*, when it was last seen, and two small buttons
(**Allow control** or **Take control away**, and **Remove**). Hover the name
for when it was connected and how it reaches this computer. Devices not seen
for 30 days fold into *N old devices · not seen for 30+ days*, with **Remove
all**, which asks once. A phone paired on this computer's home-network
address before access from anywhere was the one way works on that Wi-Fi
only; its row says *Works on your home Wi-Fi only* with **Reconnect**: scan
that code with the phone and it pairs once more, through the relay. The phone says the same on its own screen while it is on that link:
*This is the old Wi-Fi link: it works only on your home Wi-Fi. Use the
Caprock app from m.caprock.dev instead: in the Caprock app on your computer,
Settings → Devices → Use on your phone → Connect a phone, and scan it. Then remove this one
from your home screen.* It no longer offers to put the Wi-Fi link on the home
screen, so a phone does not end up with two icons named Caprock.

**Advanced: no internet.** The Wi-Fi listener is still in Caprock for a
machine that cannot reach the relay, from a terminal only: `caprock up --lan`
listens on the private Wi-Fi address (and Tailscale's, when it is up), and
`caprock pair`, with access from anywhere off, draws a QR for it. While that
listener is on, Settings shows its address with a **Turn off** under **How
it works**. See
[Without internet](phone.md#without-internet-on-the-same-network-advanced).

A phone paired with the box unticked can look but not change anything
until you press **Allow control** beside it; **Take control
away** undoes either at once, and holds on the phone's next keystroke. The rest of what pairing allows, and
why, is in [Open it on your phone](phone.md).

### The phone home

What the phone opens to:

- **Waiting on you** at the top, when a session Caprock started waits on a
  permission prompt: answer it there, or **Open** the session.
- **Continue**: the sessions of the last two days, waiting and working ones
  first. Tap one to open its chat. Plain chats are not here; they have their
  own list.
- **Chats**: your newest chats that are still running, and **Earlier** for
  the rest — the Chats screen, with the ended ones, where you search,
  rename, archive and delete them. A chat
  opens as a conversation; **Files** lists what it wrote, and each file opens
  in a viewer (Markdown, a web page with its scripts off, PDF, images) with
  **Download**.
- **New chat**, beside Chats, opens an empty chat: pick the model on the
  chip at the top (it is remembered), then type or dictate in the field at
  the bottom, as in a messenger. Your first message starts the chat. **+**
  beside the field attaches photos or files, and **Save to Inbox** there
  keeps what you typed and attached instead.
- **New agent**, the wide button above Chats, starts a real agent
  session — Claude Code or Codex working in a project on your computer, the
  same as *New agent* on the computer — and opens it on the phone, where you
  watch it, type to it, or switch to its Terminal. Pick the project (type
  to search when you have more than six), the agent (only the ones
  installed; it remembers the last one), and an optional first message,
  then press **Start**. With more than one computer paired, **Computer**
  at the top switches to the one you tap and reopens the sheet there.
  Everything else uses your computer's own defaults: the permission mode
  from Settings → Agents → *New sessions* → *Start in*, the agent's default model,
  no worktree. **More** holds the rest: **New folder…** (a name; the folder
  is made on your computer when the session starts), **Other folder…**
  (walk your computer's folders and press **Use this folder**), other
  installed agents, a second subscription or DeepSeek on your own key, and
  which model subagents run on. A phone you let only watch shows New agent
  greyed out, with a line saying where to allow control.
- **Saved**: what you saved, newest first. It shows in *Quick chat with…*
  on the computer under *Saved*, where **Start a chat** turns it into a
  first message, its photos included, and **Delete** removes it.
- **Full dashboard**, the last row, or **⋯** at the top right, opens
  everything else: a new session, all projects and sessions, Settings,
  and Feedback.

On Android, holding the icon also offers **New agent**, **New chat** and **Save**, and
**Share** from another app can send text or a link to Caprock's Save. Both
need Caprock to be served over `https`, and today it is served over
`http://` on your network, so for now neither does anything: Android Chrome
adds a plain shortcut to an `http://` page, and iPhones offer neither
feature at all. Everything else on this page works on both.

### Working from the phone

A phone you let control sessions can:

- **Start work.** *+ Start work* on the full dashboard offers **Clone** (an `https://` or
  `git@` address, into a folder under your home — `~/dev` when you have
  one), **New project** and
  **Worktree**. Then **Start an agent here** starts a session and opens its
  chat. A clone runs on the computer: lock the phone or lose the signal
  halfway and the page catches up when it is back, without cloning twice.
- **Read a session.** A session on the phone has one thin bar on top: back,
  its title, a dot for its state, and **Chat | Terminal** with **···** for
  Changes, Timeline and Answers. Tap the title for the rest — the project,
  the permission mode, the model, pause and stop, the folder and links.
  Scroll down in the chat and the bar slides away so the conversation has
  the screen; scroll up, or tap the top edge, and it is back.
- **Chat with a session.** On a phone a session opens on its chat. Type into
  the field and send (the field glows softly while it has the focus); **Attach** adds a photo, or a file such as a
  Markdown note, a PDF or a spreadsheet (Choose File on an iPhone), and the
  agent reads it by its path. A file Caprock does not keep, or one over
  10 MB, is refused with the reason under the field. The keys bar has Esc, Tab, the arrows, Enter and Ctrl+C for the
  agent's menus. Your saved prompts — the ones for every project and for
  this session's project — are chips above the field: tap one to put it in
  the field, then **Send**. They are added and changed on the computer, in
  Settings; saved commands stay on the computer.
- **Queue the next message.** Send while the agent works and the message
  waits under the conversation as *Queued*; it goes in when the turn ends,
  one per turn, in the order you sent them — the computer holds them, so
  locking the phone loses nothing. Tap **Edit** to change one, **Cancel** to
  drop it, or **Send now** to send it without waiting. The Terminal tab shows
  the same queued messages under the terminal, with the same three buttons.
  While a permission prompt is on the screen nothing is typed in; answer the
  prompt first.
- **Typing.** The field uses your phone keyboard as any message field does:
  autocorrect, capitals at the start of a sentence and spelling.
- **Dictate.** The microphone beside **Send** turns speech into text in the
  field; nothing is sent until you press **Send**. The chip beside it says
  the language it listens for (**EN**, **RU**…): your browser cannot guess
  it, so tap the chip to move through your phone's languages and then to a
  list of common ones. The choice is remembered on that phone.
- **Pick a command or a file.** Type `/` at the start of the field for the
  agent's commands and skills, or `@` for a file in the session's folder,
  and tap one: it goes into the field, ready to send.
- **Answer a permission prompt** with the buttons on the prompt card.
- **Commit and push.** A session's *Changes* tab starts with what is
  uncommitted in its worktree. Tap files to commit only those (nothing
  ticked commits everything), write a message or take the agent's summary,
  then **Commit** or **Commit & Push**; **Pull** and **Fetch** sit under
  them. Only in a project under your home folder. A phone that can only
  look sees the list and no buttons.

It reconnects by itself. Through the relay, the name of your computer shows
along the top only while something is wrong (*Connecting…*, *Computer
offline*) or, with several computers paired, outside a session; inside one,
switching computers is in the title's sheet. The header says where it stands — *Live*,
*Catching up…*, *Reconnecting*, *Offline since* — and says *Live* only when
the computer answered in the last 25 seconds. A message sent while offline
waits as *Will send when connected* and goes when the connection is back
(on a session's chat it joins the queue, so it never lands in a permission
prompt; on the Terminal tab it stays as a draft while a prompt waits). Keys like Esc and Ctrl+C are never held back to be sent later.
