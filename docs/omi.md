# Bring your Omi memories into 2nd Brain

[Omi](https://omi.me) is a wearable and app that listens to your
conversations and keeps memories about you. Connected, Caprock reads those
memories into 2nd Brain, so your agents know what Omi knows: a new session
finds them with `search_memories` like any other memory ([MCP](mcp.md)).

## Connect

Settings → **Omi** → **Connect Omi**. Your browser opens Omi's own page,
where you sign in to Omi if needed and allow Caprock to read your memories.
Omi then sends the browser back to Caprock on this computer, the tab says
*Omi is connected*, and Settings says **Connected**. The first read starts at
once; the count of Omi memories in 2nd Brain grows as it goes.

Connect on the computer Caprock runs on: Omi sends the browser back to
`127.0.0.1` there, which a phone or another computer cannot reach.

**Sign-in not working? Paste a key instead.** In the Omi app: Settings →
Developer Settings → MCP Server → API Keys → create a key (it starts with
`omi_mcp_`), then paste it there. Caprock checks it with one small read before keeping it.

## What Caprock sends, and where

Only to `api.omi.me`, only once you connect:

- **Reading:** your sign-in (or key), and which page of memories to read —
  how many (at most 100) and where the last page ended. Every 30 minutes,
  on **Read now**, and right after connecting. Caprock asks only for the
  `memories.read` permission and never writes, edits or deletes anything in
  Omi.
- **Signing in:** the sign-in itself (OAuth 2.1 with PKCE): Omi's page in
  your browser, then the one-time code and, every hour, the renewal of the
  sign-in.

The sign-in or key is kept in your macOS login keychain, or a file only your
user can read in Caprock's data directory elsewhere — never in Caprock's
database, `config.json` or a log.

## What arrives

Each Omi memory worth keeping becomes one 2nd Brain memory marked **Omi**, in
its own project, **Omi**, so it never looks like a memory of one of your code
projects: its first line is the title, the whole text its summary. A memory
you edit in Omi is updated at the next read. One you delete in Caprock stays
deleted. A memory deleted in Omi stays in 2nd Brain until you remove it
there: Omi offers no list of deleted memories.

### What is skipped as noise

Omi hears nearly everything, so Caprock leaves out what says little. A memory
is skipped when it is:

- **cut short by Omi** — Omi locked it and shows only its first 70
  characters;
- **removed in Omi** — you deleted, dismissed or rejected it in the Omi app;
- **no longer true** — Omi marked it outdated or replaced it with a newer one;
- **screen activity** — a log like *Focused on Slack for 12 minutes*, as Omi
  itself marks them;
- **too short** — fewer than 12 letters, or fewer than three words (a
  language written without spaces needs 20 letters instead), unless you
  wrote it yourself in Omi;
- **said twice** — the same words as another Omi memory already kept, once
  case, accents, punctuation and spacing are ignored.

Every Omi category is kept: most of what Omi knows about you is filed as
*system*, so dropping a category would drop the useful part. Settings → Apps & alerts → Omi
says how many were read and how many skipped (*1,250 read · 1,208 skipped as
noise*); point at that line for the reasons. Reading again changes nothing:
each Omi memory is decided once, and again only when Omi changes it. A
memory you dismiss in Omi later leaves 2nd Brain at the next read, unless you
pinned it in Caprock. One that was skipped and that you then edit in Omi
into something worth keeping arrives.

### How your agents see them

Omi memories are about your life, not your code, so Caprock never adds them
to a coding session by itself: not to what a new session is handed, not to
the memories a prompt calls up, and not to a Talk with another person. An
agent finds them when it searches 2nd Brain (`search_memories` searches every
project), and each one says `"from": "Omi"` and `"project": "Omi"`, with a
note that it is personal context heard by your wearable. When an Omi memory
and one of your own match a search equally well, yours comes first.

Omi memories stay on this computer. They are not passed to your other
computers ([One 2nd Brain across my computers](machines.md)) nor uploaded to
2nd Brain Cloud; a computer of yours connected to Omi reads them itself.

### In your Obsidian copy

If you keep [a copy of 2nd Brain in your Obsidian
vault](obsidian.md#a-copy-of-2nd-brain-in-your-vault), your Omi memories are
in it: each one is a note in `Caprock 2nd Brain/Memories/` with
`project: "Omi"` in its frontmatter, linked from `Projects/Omi.md`, and it
follows the memory when you edit or remove it. What syncs or publishes that
vault then carries them too. The copy has no switch that leaves only Omi
out: if you do not want them there, delete them in 2nd Brain, or keep the
copy off.

## Disconnect

Settings → Apps & alerts → Omi → **Disconnect** stops the reads and deletes the stored
sign-in or key, then asks whether to keep the Omi memories already in 2nd
Brain or remove them. To take Caprock's access back at Omi too, remove it in
the Omi app.

## For the site: Caprock's client document

Omi learns who Caprock is from a Client ID Metadata Document at
`https://caprock.dev/oauth/omi-client.json`, which Omi fetches over https
when it shows its consent page. It must be served with
`Content-Type: application/json`, without a redirect, under 16 KiB:

```json
{
  "client_id": "https://caprock.dev/oauth/omi-client.json",
  "client_name": "Caprock",
  "client_uri": "https://caprock.dev",
  "redirect_uris": ["http://127.0.0.1/v1/omi/oauth/callback"],
  "grant_types": ["authorization_code", "refresh_token"],
  "response_types": ["code"],
  "token_endpoint_auth_method": "none",
  "scope": "memories.read"
}
```

Omi matches a loopback redirect on any port (RFC 8252), so the one URI
covers every port Caprock's daemon runs on. `internal/omi.ClientMetadata`
holds the same document, and a test pins it.
