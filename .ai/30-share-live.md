# Share live view: several people in one agent session

**Status: phase 1 built 2026-12-24; phases 2 and 3 designed here, for the
team version.** The decision is
[ADR-131](08-decisions.md#adr-131--a-session-is-shared-live-by-a-link-with-an-identity-of-its-own);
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
  can be asked: join, stream, an earlier page. There is no route to another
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
  viewer is; a name is what they typed. That is phase 2's team identity.
- **A secret in the conversation.** Redaction knows the shapes in
  `internal/redact` and no others. Tool output, where most secrets appear, is
  never sent. The sheet says plainly that not every secret is recognised.
- **The relay is hostile.** It sees a random id, sizes and times. It cannot
  read or answer for the computer, whose key is in the link (Noise NK). It can
  refuse service.
- **A hostile viewer.** No route but three; bodies capped at 16 KB, 8 streams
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

## Phase 2: suggest and control

- **Rights belong to a proven team member, not to a link.** Everybody starts
  as a viewer. The owner raises one person at a time, for this session only.
  A typed name can never be given a right.
- **Identity from the team server.** The viewer's computer, already joined to
  the team ([ADR-120](08-decisions.md)), asks the team server for a short-lived
  pass signed by the server: who, which team, for which link and for which
  viewer. The owner's computer checks the signature against the key of the
  team it joined itself. A pass for one link is worthless on another.
- **Suggest.** A message waits on the owner's screen under the person's name;
  the owner sends it or drops it. Nothing reaches the session until then.
- **Control.** Whole messages, through the same queue the phone uses, and Yes
  or No to the prompt on the screen, matched by its id. Never raw keys: each
  input is a thing somebody can be named for. *Control means running commands
  on the owner's computer*, and the screen that grants it says so. Only for
  sessions Caprock started (rule 7).
- **Names.** Each input is recorded with the person, the time, the link and
  what was done: kept on the owner's computer, shown in the session. The
  agent is told who wrote a message.
- **Taking it back** is checked at the moment an input is applied, not when it
  was sent.

## Phase 3: hand it over

- **One driver.** The owner by default. Passing the place gives one person
  with *control* the only remote right to type; the others' input is refused
  with the driver's name.
- **The owner is never locked out.** Typing at the computer always works, and
  *Take back* is immediate. The place returns to the owner when the driver
  leaves, is removed or loses the right, or the link ends.
- **Audit log.** Who joined, was given a right, suggested, sent, answered,
  drove and was removed. On the owner's computer first. What of it goes to
  the team server is counters and names, never the text of a message, in
  line with ADR-120's *no content by construction*.

## Open questions for the owner

Tracked as `OQ-39` in [12-risks.md](12-risks.md).

- **Price.** Phase 1 free, phases 2 and 3 in the team version: the proposed
  amendment of ADR-022.
- **What was said before** is included unless unticked. Off is safer; on is
  what makes a link useful to someone who joins in the middle.
- **Rule 4's sentence** in `CLAUDE.md` and [00-index.md](00-index.md).
- **Should the owner let each person in** before they see anything?
- **Tool output** is never sent. Should an owner be able to include it?
