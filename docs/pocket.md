# Bring your Pocket into 2nd Brain

[Pocket](https://heypocket.com) is a voice recorder that writes a summary of
each conversation it hears. Connected, Caprock reads those summaries into 2nd
Brain, so your agents know what Pocket knows: they find them with
`search_memories` like any other memory ([MCP](mcp.md)).

## Connect

1. In the Pocket app: Settings → Developer → API Keys → create a key. Give it
   read access only: Caprock never writes to Pocket. The key starts with
   `pk_`.
2. In Caprock: Settings → **Pocket**, paste the key, **Connect**.

Caprock checks the key with one small read before keeping it. Settings then
says **Connected**, and the first read starts at once; the count of Pocket
recordings in 2nd Brain grows as it goes.

Make the key under your own Pocket settings, not a workspace's: a workspace
key may also read recordings colleagues filed in shared folders.

## What Caprock sends, and where

Only to `public.heypocketai.com`, Pocket's documented Public API, only once
you connect:

- your key, and which page of your recordings to list (up to 100 a page);
- for a recording whose summary the list does not carry, which recording,
  with `include_transcript=false`: Caprock never asks for what was said.

Every 30 minutes, on **Read now**, and right after connecting. Caprock calls
nothing that changes your Pocket.

The key is kept in your macOS login keychain, or a file only your user can
read in Caprock's data directory elsewhere — never in Caprock's database,
`config.json` or a log.

## What arrives

Each recording with a summary becomes one 2nd Brain memory marked
**Pocket**, in its own project, **Pocket**, so it never looks like a memory
of one of your code projects: the summary's title (else the recording's) is
the title; Pocket's summary, and its action items, the text. When Pocket
writes a new summary, the memory is updated at the next read. One you delete
in Caprock stays deleted. A recording deleted in Pocket stays in 2nd Brain
until you delete it there.

Skipped as noise, and counted in Settings: a recording whose summary says too
little, one Pocket could not summarise or has not summarised a day after it
was made, and one that repeats another. A recording still being summarised
is read again at the next read.

Caprock never adds them to a coding session by itself, passes them to your
other computers or uploads them to 2nd Brain Cloud. Your agents find them
with `search_memories`, marked `"from": "Pocket"`, with a note that they are
personal context. A
[copy of 2nd Brain in your Obsidian vault](obsidian.md#a-copy-of-2nd-brain-in-your-vault)
holds them too.

## Plan

Pocket's API reference names no plan for its Public API; whether a free
Pocket account may make a key is Pocket's to say. If Pocket refuses the key,
Settings shows Pocket's answer.

## Disconnect

Settings → **Pocket** → **Disconnect** stops the reads and deletes the stored
key. It asks whether to keep the Pocket recordings already in 2nd Brain or
remove them. To take Caprock's access back at Pocket too, delete the key in
the Pocket app.
