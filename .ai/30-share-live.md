# Share live view: several people in one agent session

**Status: all three phases built.** Phases 2 and 3 need a team server that
signs passes (contract 1.4), a separate product; with an older one, or before
its admin has named a person's computer, that person can only watch. The decision is
[ADR-132](08-decisions.md#adr-132--a-session-is-shared-live-by-a-link-with-an-identity-of-its-own);
this file is its build plan and threat model.

The owner asked for it on 2026-12-24 (in Russian; translated: "let's finish
what is missing"), after Y Combinator's Requests for Startups, Fall 2026,
item 4: agent sessions with a shared URL, so that five people can watch a
long-running task, correct it, and hand it between them.

Caprock already reaches the owner's own devices: the phone sees and controls
sessions through an encrypted relay. What was missing is other **people**.

## Phases

- **Phase 1 — watch.** The owner makes a link to one session. Anyone with it
  opens it in a browser, types a name and watches, read-only. Free.
- **Phase 2 — correct.** The owner lets one viewer *suggest* (a message the
  owner sends or drops) or *control* (send a message, answer Yes or No).
  Every input carries a name. Team version.
- **Phase 3 — hand over.** One person drives at a time; the owner passes the
  driver's place and takes it back. Team version.

## Phase 1: what is built

- **Making a link.** *Share live view…* on a session's page and in the
  sidebar's row menus opens a sheet that says what others will and will not
  see before anything leaves. The owner picks when it ends (1 hour to 7
  days, 24 hours by default), whether what was said before now is included
  (on by default), and whether the cost is shown (off by default). *Make the
  link* is the act that shares; nothing does it alone.
- **Watching.** The link opens the phone's page (`m.caprock.dev`, or the
  owner's own) at `#/watch`. No install, no account. A name, then the
  conversation as it goes: the prompts, the replies, one line per tool call,
  the status and what the session waits for.
- **The owner's side.** The sheet lists who is watching and who left. *Remove*
  puts one person out; *Stop sharing* ends it for everybody. A pill on every
  screen says *Shared live · 2 watching* for as long as any link is out.

### How it works

- **Every link is its own machine to the relay.** `internal/liveshare` makes
  an Ed25519 id and an X25519 key for each link and runs a `remote.Host` for
  it while it lives. The computer's own relay id and key are never in a link.
  Stopping a link takes its id off the relay. Viewers use none of the
  connections the owner's phones need, and *access from anywhere* can stay
  off.
- **The handler is the whole surface.** A viewer's requests are answered in
  process (`inProcess`), never replayed onto the daemon's API. Three things
  can be asked: join, stream, an earlier page; phases 2 and 3 add three inputs,
  each refused without a right. There is no route to another
  session, a file, a setting or a keyboard.
- **The link** is `<page>/#/watch?r=<relay>&h=<id>&k=<key>&s=<secret>`. A
  browser never sends what follows `#`. The secret lets a new person in; the
  link's holder sees nothing before joining.
- **What a viewer is sent is chosen by name** (`internal/api/liveshare.go`):
  main-thread prompts and replies, one phrase per tool call, title, project
  folder's name, agent, model, status, the open question. Every text goes
  through `internal/redact` and loses the home folder's path. Never sent: tool
  output, file contents, the terminal, subagents, text Claude Code wrote into
  a prompt.
- **Links survive a restart** in `live-shares.json` (0600); a viewer's token is
  stored only as a hash. Ended links are dropped from it with their keys.

## Threat model

What is protected: the session's content, the machine, and the owner's
knowledge of who can see it.

- **The link leaks** (a forwarded chat, a screenshot). Whoever holds it can
  watch. Held by: read-only, one session, an end time, names shown to the
  owner, *Remove* and *Stop sharing*. Not held by: anything that proves who a
  viewer is; a name is what they typed. Only a team pass does (phase 2).
- **A secret in the conversation.** Redaction knows the shapes in
  `internal/redact` and no others. Tool output, where most secrets appear, is
  never sent. The sheet says plainly that not every secret is recognised.
- **The relay is hostile.** It sees a random id, sizes and times. It cannot
  read or answer for the computer, whose key is in the link (Noise NK). It can
  refuse service.
- **A hostile viewer.** Three routes, and three more that answer only a person
  with a right; bodies capped at 16 KB, 8 streams
  a connection, 50 names a link; the relay allows 32 connections a link.
- **A removed viewer still has the link.** Removing replaces the secret, so
  the old link lets nobody new in. Those already watching go on.
- **An ended link.** Refused by the handler before anything else happens,
  checked by the clock on every request and every frame, so a laptop that
  slept past the end shows nothing when it wakes. The page empties itself.
  What somebody already read or copied cannot be taken back.
- **The session attacks the viewer.** Text from an agent is drawn as elements,
  never HTML; no image is loaded; only `http(s)` links work.
- **The page's host.** Whoever serves the page could serve another. The same
  trust as the phone's page; `caprock remote --app` points at one's own.
- **Another program on this computer** can call the loopback API and share a
  session, as it can already read the transcripts. The pill makes a link
  visible.

## Phase 2: suggest and control, as built

- **Rights belong to a person the team server confirmed.** Everybody starts
  as a viewer. The owner raises one person at a time, on this link only. A
  typed name can never be given a right.
- **The pass.** The teammate pastes the link into their own Caprock (Settings
  → Teams → *Open a live link*). It asks the team server for a pass: the
  server's id and name for the person, signed with Ed25519, good for one link,
  once, 5 minutes. The server is sent a hash of the link's id and key, which
  names the link to nobody but its owner. The owner's computer checks the
  signature with the key from the server it joined itself
  (`teamapi/pass.go`, `internal/team/pass.go`). The name is the one the
  team's admin wrote beside that computer on the server: a Git email is what
  each laptop says of itself, so it proves nothing. With no name the server
  refuses, and Caprock says which machine number to give the admin.
- **Suggest.** At most 5 messages wait per person. *Send to the session* or
  *Don't send*; nothing reaches the session before that.
- **Control.** Whole messages through the queue the owner's phone uses, and
  Yes (once) or No to the one permission question on the screen, matched by
  its id. Never raw keys, never *don't ask again*. Yes is refused when any
  part of the question was redacted or cut for the viewer. The screen says
  that control means running commands on this computer.
- **Only sessions Caprock started** (rule 7), and never a shell.
- **Names.** A message arrives as `[Ana Pérez, by live link] …`, so the agent,
  the transcript and every viewer see who wrote it. It also means it can never
  start with `/` or `!`.

## Phase 3: hand it over, as built

- **One driver.** With the place at the owner, everybody with control may
  send. *Let drive* gives one person the only remote right to type; the
  others are told who drives. The driver can pass the place to somebody else
  with control, or give it back.
- **The owner is never locked out.** Typing at the computer always works.
  *Take back* is immediate. The place returns when the driver is removed or
  loses control.
- **The log.** `live_share_log` holds who joined, was given a right,
  suggested, wrote, answered, drove and was removed, on the owner's computer,
  for 90 days or until the session is removed. An input is written down before
  it is applied, and one that cannot be is refused.

## Threat model of phases 2 and 3

- **Somebody pretends to be a teammate.** They need a pass signed by the team
  the owner's computer joined. A pass caught by a relay or a page that passes
  itself off as the link is bound to the key it was asked for, so it opens
  nothing else. Caprock opens the pass on its own page, never on the page a
  pasted link names.
- **The team server is hostile or broken into.** It can sign a pass in any
  member's name. It still cannot open a link it was not given, nor give a
  right: the owner does that, by hand, for each link. Whoever runs the server
  is trusted with who is who.
- **A right taken back while a message is on its way.** The right is checked
  when the input is applied; a message still in the queue is withdrawn. One
  already typed cannot be.
- **The owner leaves the team.** A right counts only while this computer is in
  the membership that vouched for the person. Joining again brings none back.
- **A teammate leaves the team.** Their right on a link that is out stays until
  the owner takes it or the link ends, 7 days at most: the owner's computer
  does not ask the server again.
- **A teammate with control is hostile.** They can make the agent run
  commands. That is what control is; the owner is told, and the log names
  them.

## What is left

- Sending the log to the team server. Not built: it is new data leaving the
  computer, for the owner to decide. If it goes, names and actions only, never
  text (ADR-120).
- Telling the owner on the phone that a suggestion waits.
- Answering a multiple-choice question from the watch page.

## Open questions for the owner

Tracked as `OQ-39` in [12-risks.md](12-risks.md).

- **Price.** Phase 1 was released free on 2026-12-25. Phases 2 and 3 in the
  team version: the proposed amendment of ADR-022.
- **What was said before** is included unless unticked. Off is safer; on is
  what makes a link useful to someone who joins in the middle.
- **Should the owner let each person in** before they see anything?
- **Tool output** is never sent. Should an owner be able to include it?
- **The log at the team server**: should it get names and actions?
