# Bring an Obsidian vault into 2nd Brain

Open 2nd Brain → **Import from Obsidian…**. Choose the vault's folder in
the desktop app, or paste its full path on this computer, then **Import vault**.
The importer reads Markdown notes locally, without calling a model or writing
anything into the vault. It works with a Markdown folder without `.obsidian` too.
To go the other way — 2nd Brain's memories as notes in your vault — see
[A copy of 2nd Brain in your vault](#a-copy-of-2nd-brain-in-your-vault).

- Each file's name is its title. `[[links]]` join notes or memories with the
  same title or alias; a missing target makes no placeholder. Heading, block,
  folder and display-text suffixes are ignored when finding a target.
- Inline `#tags` and simple frontmatter `tags` become topics. Frontmatter
  `aliases` help match existing nodes. The importer reads scalars, comma-separated
  and bracketed lists, and simple block lists; it is not a full YAML interpreter.
- Matching a title or alias adds a source to the existing node, preserving its
  summary. Otherwise a new **Obsidian note** appears. Each source keeps its own
  excerpt; opening a node shows its vault and source file. Imported notes are
  diamonds in the graph; source labels also mark existing memories they join.
- A folder named like a Caprock project puts its notes under that project.
  Otherwise they appear under **Obsidian**. Notes are counted separately from
  memories extracted from agent sessions.

## Letting agents use notes

**Let agents use these notes** is off by default, separately for each vault.
Off, imported notes remain visible in Caprock, including its paired screens,
but are excluded from memory handoffs and [MCP](mcp.md) reads. Topics made by
that private import are excluded from the model's topic list too.

On, new sessions can receive the notes for their project, MCP clients can
read them, and automatic extraction can send their topic names to your model.
MCP results enter the agent's conversation and reach the model it uses. This
does not start a model call by itself.

When sources from several vaults share one note, all those vaults must allow
agent access before the note reaches an agent. For MCP, a private source also
hides an existing memory it joined, its search matches and links, until sharing
is allowed or the import is removed. The original session memory's own summary
can still be included in a handoff; the private source's excerpt is not added.
Turning sharing off stops future reads; it cannot retract text already sent to
a running agent or its model.

## Refreshing and removing

Caprock first checks saved vaults two minutes after it starts, then checks
again ten minutes after the previous pass finishes. Automatic checks read only
files whose size or modification time changed. **Refresh now** rereads every
note, including an edit that kept its size and timestamp, and resolves links
again. Edit and delete source notes in Obsidian; Caprock never writes them.

**Remove… → Remove import** removes the imported sources and their exclusive
nodes and links from 2nd Brain. Original memories and sources still used by
another vault stay. Your vault files stay on disk. Importing the folder again
is a fresh import.

The importer ignores dot folders, `node_modules`, symbolic links and
attachments. A vault is limited to 50,000 Markdown files, and only the first
4 MiB of each file is read; excerpts keep at most 400 characters. A folder
that cannot be scanned records an error and keeps the previous import.
An unreadable individual file keeps its previous source, if any. Correct the
folder or permissions and press **Refresh now** to try again.

Vault management is available on the computer running Caprock. A paired phone
can view the graph but cannot import a local folder or change sharing.

## A copy of 2nd Brain in your vault

Settings → **2nd Brain in Obsidian** lists your imported vaults, each with
**Keep a copy of 2nd Brain here**, off until you switch it on. Type another
folder's full path to keep a copy there instead. On, Caprock writes 2nd Brain
into one folder of its own, `Caprock 2nd Brain/`, and keeps it up to date
about three minutes after 2nd Brain changes; **Write now** does it at once.

- `Memories/` holds one note per memory: its title, summary, kind, keywords,
  and links to the memories it relates to, replaces or follows. A memory a
  newer decision replaced stays, marked *Superseded*, with a link to the
  newer one; a question that was answered links to its answer. The
  frontmatter carries `id`, `kind`, `project`, `date`,
  `keywords`, `topics`, `people`, `superseded_by` and `source_session`, so
  Dataview and Bases can query them.
- `Topics/`, `People/` and `Projects/` hold one note per topic, person and
  project, listing their memories; Obsidian's graph and backlinks connect
  the rest.
- File names are the titles, made safe for Windows, macOS and Linux; a
  memory's name ends in its number, so two memories never share a file.

**What Caprock touches.** Only files inside `Caprock 2nd Brain/` that it wrote
itself — they say `caprock: true` and carry a `caprock_hash` of their content.
Your notes elsewhere in the vault are never opened for writing. Inside the
folder:

- A file you edit is yours from then on: Caprock stops updating it and lists
  it as *left alone*. Delete it to get Caprock's version back.
- A file you add there without the marker is left alone and listed too.
- A memory deleted from 2nd Brain takes its file with it, unless you edited
  that file.

The import never reads the copy back: it skips the folder, and any note with
`caprock: true` wherever you move it. Memories from folders you labelled
Personal stay out unless you tick **Include memories from folders labelled
Personal** for that copy; memories of folders 2nd Brain never reads stay out
always. The copy is written on this computer only; nothing is sent anywhere,
though a vault you sync (iCloud, Obsidian Sync, Git) carries it as it carries
your notes.

**Remove copy…** asks first, then deletes only the files Caprock wrote and
nobody changed, and the folders that leaves empty. Edited and added files
stay. Switching the copy off keeps its files where they are.
