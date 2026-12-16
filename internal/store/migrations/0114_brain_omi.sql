-- Omi memories in 2nd Brain (ADR-128; 03-contracts.md § Omi DDL). Once the
-- user connects their Omi account in Settings → Omi, the daemon reads their
-- Omi memories (read-only) and files each one as a 2nd Brain memory.
--
-- 1. brain_nodes.imported_from: where a memory was imported from outside
--    Caprock, 'omi' for an Omi memory, '' for everything else. Such a memory
--    stays on this computer: it is not sent to the user's other computers
--    (ADR-118) nor to the cloud backup (ADR-119); each computer connected to
--    Omi reads it there itself.
ALTER TABLE brain_nodes ADD COLUMN imported_from TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_brain_nodes_imported ON brain_nodes(imported_from) WHERE imported_from != '';

-- 2. brain_omi: one row per Omi memory ever read, by Omi's own id, so a read
--    never files one twice. node_id is the memory it became, NULL once the
--    user deleted that memory in Caprock: the row stays as a tombstone, so it
--    is not imported again. content_hash is the SHA-256 of the text last
--    filed, so an edit in Omi updates the memory and nothing else does.
CREATE TABLE IF NOT EXISTS brain_omi (
  omi_id        TEXT    PRIMARY KEY,
  node_id       INTEGER REFERENCES brain_nodes(id) ON DELETE SET NULL,
  category      TEXT    NOT NULL DEFAULT '',
  source_at     INTEGER NOT NULL DEFAULT 0,  -- unix ms, Omi's own time for it
  content_hash  TEXT    NOT NULL DEFAULT '',
  imported_at   INTEGER NOT NULL             -- unix ms
);
CREATE INDEX IF NOT EXISTS idx_brain_omi_node ON brain_omi(node_id) WHERE node_id IS NOT NULL;
