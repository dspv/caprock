-- Memories read from a Limitless or Bee export the user picked (ADR-128,
-- amended 2026-12-18; 03-contracts.md § Wearable exports DDL). One row per
-- conversation or fact ever read, by the export's own id. node_id is the
-- memory it became (imported_from = source), NULL when it was skipped as
-- noise (skipped says why) or the user deleted it in Caprock (skipped ''),
-- which stays deleted when the file is read again. body is the whole summary,
-- kept only while there is a memory; what was said is never stored.
CREATE TABLE IF NOT EXISTS brain_imports (
  source        TEXT    NOT NULL,             -- 'limitless' | 'bee'
  item_id       TEXT    NOT NULL,
  node_id       INTEGER REFERENCES brain_nodes(id) ON DELETE SET NULL,
  body          TEXT    NOT NULL DEFAULT '',
  content_hash  TEXT    NOT NULL DEFAULT '',
  norm_hash     TEXT    NOT NULL DEFAULT '',
  skipped       TEXT    NOT NULL DEFAULT '',
  imported_at   INTEGER NOT NULL,
  PRIMARY KEY (source, item_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_brain_imports_node ON brain_imports(node_id) WHERE node_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_brain_imports_norm ON brain_imports(source, norm_hash) WHERE norm_hash != '';
