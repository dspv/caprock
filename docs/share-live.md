# Share a session live

Let other people watch an agent work, in their browser, as it happens. They
need the link and nothing else: no Caprock, no account.

1. Open the session, or right-click it in the sidebar, and choose **Share
   live view…**.
2. Pick when the link ends, whether to include what was said before now, and
   whether to show the cost. Press **Make the link**.
3. Copy the link and send it.

Whoever opens it types a name and watches. You see the names, and who is
watching now. The link works while your computer is awake and Caprock is
running.

## What they see

- What you and the agent write.
- One line for each command or file the agent touches.
- Whether it is working, finished, or waiting for you, and for what.
- The session's title, the project folder's name, the agent and the model.

They don't see the terminal, what commands print, the contents of files, or
any other session. They can't type, answer or change anything, unless you
let a teammate do so.

**Look through the conversation before you send a link.** Caprock hides the
keys and passwords it recognises, and it can't recognise all of them.

## Let a teammate correct it, or take over

This is part of [Caprock Teams](https://caprock.dev/teams/). You and your
teammate both join your team's server, so Caprock knows who is typing; a name
typed on the page is not enough. Your team's admin does one thing first: on
the server's **Machines** page, writes your teammate's name beside their
computer. Until then your teammate can only watch, and their Caprock tells
them which machine number to give the admin. If the server is too old to
confirm people, Caprock says so.

Your teammate opens your link from their own Caprock: **Settings → Teams →
Open a live link**. In your list they are marked *your team*, and you choose:

- **Can suggest.** They write a message; you press **Send to the session** or
  **Don't send**.
- **Can control.** They send messages to the agent and answer Yes or No when
  it asks for permission. That means running commands on your computer, so
  give it to people you would lend your keyboard to.
- **Let drive.** One person at a time: while they drive, nobody else on the
  link can type. They can hand over to another person, or give it back. You
  can type at your computer at any time, and **Take back** ends it at once.

Every message shows who wrote it, to the agent too. **Who did what** in the
same window lists it all: who joined, wrote, answered and drove. That list
stays on your computer for 90 days. It works in sessions you started in
Caprock.

## Ending it

- **Stop sharing** ends the link at once for everybody.
- **Remove** puts one person out. The old link then lets nobody new in, since
  they still have it; copy the new one to invite someone else. The others go
  on watching.
- A link ends by itself after 24 hours, or the time you picked, up to 7 days.
- Turning access from anywhere off (Settings → Devices) ends every link.

While a link is out, Caprock says so on every screen: *Shared live · 2
watching*. Click it to see who, or to stop.

A name is what the person typed, not proof of who they are. Anyone you send
the link to can pass it on.

## How it is protected

The session goes from your computer to their browser through the same relay
[your phone](phone.md) uses, encrypted end to end. The key is in the part of
the link after `#`, which browsers don't send to any server, so the relay
passes on bytes it can't read. Each link has keys of its own: it is no way
into your computer, and it is useless once it ends.
